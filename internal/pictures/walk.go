package pictures

import (
	"bytes"
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/tokens"
)

// The size rule of a walked picture, on its shorter side as the source
// answered it: a cover of coverKeep px or more is kept at once, and
// failing one, the largest of coverFloor px or more; a photo of
// photoFloor px or more is kept at once.
const (
	coverKeep  = 1000
	coverFloor = 500
	photoFloor = 300
)

// maxCandidates is the most candidates a walk takes from one source.
const maxCandidates = 4

// A step is one source of a walk, by its settings name.
type step struct {
	name string
	src  source
}

// A kept picture is the one a walk keeps, normalized, with the source
// that answered it and that source's credit, license, and page.
type kept struct {
	pic    normalized
	source string
	cand   candidate
}

// A walkResult is what one walk found: the picture it kept, or nil,
// and the sources that failed along the way. A walk that kept nothing
// and has no failure is final.
type walkResult struct {
	kept   *kept
	failed []string
}

// A walker runs walks (record 0069): it reads the sources each walk asks
// afresh and builds them over the process's one fetcher.
type walker struct {
	plan  planner
	fetch *fetcher
	log   *slog.Logger
}

// newWalker returns the walker over s's settings, the tokens leaf
// beside its pictures leaf, and the process's one fetcher.
func (s *Store) newWalker(log *slog.Logger) walker {
	return walker{plan: newPlanner(s.h, tokens.Leaf(s.stateDir())), fetch: s.processFetcher(), log: log}
}

// processFetch is the process's one fetcher, which every walk shares, so
// each host is paced across them all as the decode slot is shared. It is
// made on first use, on the clock of the Store that first asks.
var (
	processFetchMu sync.Mutex
	processFetch   *fetcher
)

func (s *Store) processFetcher() *fetcher {
	processFetchMu.Lock()
	defer processFetchMu.Unlock()
	if processFetch == nil {
		processFetch = newFetcher(s.now)
	}
	return processFetch
}

// steps builds the sources a walk of k asks, in order.
func (w walker) steps(ctx context.Context, k kind) ([]step, error) {
	plan, err := w.plan.sources(ctx, k)
	if err != nil {
		return nil, err
	}
	steps := make([]step, 0, len(plan))
	for _, p := range plan {
		build, ok := adapters[p.name]
		if !ok {
			continue
		}
		steps = append(steps, step{name: p.name, src: build(sourceDeps{fetch: w.fetch, values: p.values, log: w.log})})
	}
	return steps, nil
}

// walk asks steps in order for t's picture and keeps the first that
// passes the size rule, through ids MusicBrainz linked alone: a photo
// whose artist has no stored link asks no source. A source that fails
// is skipped and named in the result. A candidate that is no image, or
// that normalize refuses, is passed over. It returns an error only when
// ctx ends.
func walk(ctx context.Context, t target, steps []step, log *slog.Logger) (walkResult, error) {
	var res walkResult
	if t.kind == kindPhoto && len(t.links) == 0 {
		return res, nil
	}
	keep, floor := coverKeep, coverFloor
	if t.kind == kindPhoto {
		keep, floor = photoFloor, photoFloor
	}
	type held struct {
		name  string
		cand  candidate
		short int
	}
	var fallbacks []held
	for _, st := range steps {
		cands, err := st.src.find(ctx, t, modeWalk)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if err != nil {
			log.Warn("picture source failed", "source", st.name, "error", err)
			res.failed = append(res.failed, st.name)
			continue
		}
		// A source answers at most maxCandidates, so a walk holds a
		// bounded number of images.
		for _, c := range cands[:min(len(cands), maxCandidates)] {
			short, ok := shorterSide(c.data)
			switch {
			case !ok:
				log.Info("picture walk passed over a candidate that is no image", "source", st.name)
			case short >= keep:
				k, err := keepCandidate(ctx, st.name, c, log)
				if err != nil || k != nil {
					res.kept = k
					return res, err
				}
			case short >= floor:
				fallbacks = append(fallbacks, held{name: st.name, cand: c, short: short})
			}
		}
	}
	// The stable sort keeps the earlier source first among equals.
	slices.SortStableFunc(fallbacks, func(a, b held) int { return cmp.Compare(b.short, a.short) })
	for _, h := range fallbacks {
		k, err := keepCandidate(ctx, h.name, h.cand, log)
		if err != nil || k != nil {
			res.kept = k
			return res, err
		}
	}
	return res, nil
}

// keepCandidate normalizes c. A refusal of the image is logged and
// answers nil; only ctx's error is returned.
func keepCandidate(ctx context.Context, name string, c candidate, log *slog.Logger) (*kept, error) {
	n, err := normalize(ctx, c.data)
	switch {
	case err == nil:
		// The source's bytes are done with once normalized, and its text
		// is outside input, kept only when it passes.
		c.data, c.credit, c.license, c.sourceURL = nil, cleanText(c.credit), cleanText(c.license), cleanURL(c.sourceURL)
		return &kept{pic: n, source: name, cand: c}, nil
	case ctx.Err() != nil:
		return nil, err
	}
	log.Info("picture walk passed over a candidate", "source", name, "error", err)
	return nil, nil
}

// maxTextBytes and maxURLBytes bound a stored credit or license and a
// stored source page.
const (
	maxTextBytes = 300
	maxURLBytes  = 2048
)

// cleanText returns s when it is plain text of at most maxTextBytes,
// and empty otherwise, so a source's bad credit is dropped rather than
// stored or allowed to fail the row's write.
func cleanText(s string) string {
	if len(s) > maxTextBytes || !plainText(s) {
		return ""
	}
	return s
}

// cleanURL returns s when it is plain text of at most maxURLBytes and
// an absolute https URL with a host and no userinfo, and empty
// otherwise.
func cleanURL(s string) string {
	if len(s) > maxURLBytes || !plainText(s) {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return s
}

// plainText reports whether s is valid UTF-8 with no control character
// or bidi control, the rule an entered name keeps.
func plainText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Bidi_Control, r) {
			return false
		}
	}
	return true
}

// shorterSide reads the shorter side of data's image from its header,
// and reports false for bytes that are no accepted image.
func shorterSide(data []byte) (int, bool) {
	c, ok := codecs[http.DetectContentType(data)]
	if !ok {
		return 0, false
	}
	cfg, err := c.config(bytes.NewReader(data))
	if err != nil {
		return 0, false
	}
	return min(cfg.Width, cfg.Height), true
}

// stateDir is the state directory that holds s's pictures leaf.
func (s *Store) stateDir() string { return filepath.Dir(s.dir) }
