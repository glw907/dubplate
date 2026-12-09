package intake

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/glw907/dubplate/internal/engine/autotag"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake/gate"
	"github.com/glw907/dubplate/internal/store"
)

// Probe is what the match probe needs from the binary's wiring.
type Probe struct {
	// Client is the process's one MusicBrainz client, whose pace every
	// probe shares.
	Client *musicbrainz.Client
	// Tunables are the matcher settings every probe scores under.
	Tunables matcher.Tunables
	// Unavailable, when set, is why no probe can run, such as a missing
	// transliteration table: each probe then ends in match_unavailable,
	// logged at error with this error.
	Unavailable error
	// Deadline bounds one album's probe.
	Deadline time.Duration
}

// matchCandidate is the proposal's top candidate as match_candidate
// stores it. It holds no release metadata: the import fetches the
// release again by mb_release_id.
type matchCandidate struct {
	ReleaseID string             `json:"release_id"`
	Distance  float64            `json:"distance"`
	Penalties map[string]float64 `json:"penalties"`
	// Pairs pairs each kept audio file, by its index in rel_path order,
	// with the release track it matched, by that track's position.
	Pairs []matchPair `json:"pairs"`
}

type matchPair struct {
	Item  int `json:"item"`
	Track int `json:"track"`
}

// probeOutcome is what one probe commits from matching.
type probeOutcome struct {
	// to is accepted, pushed_back, or match_unavailable. A move to
	// accepted runs accept, which may turn it to rejected.
	to        state
	releaseID string
	candidate *matchCandidate
	at        time.Time
}

// probe matches matching submission sub against MusicBrainz and commits
// the outcome. A cancelled ctx commits nothing, so the submission stays
// matching for the next start; a store fault leaves it for the next
// wake, until the backstop in giveUpMatch stops it.
func (in *Intake) probe(ctx context.Context, sub id.ID) {
	log := in.cfg.Log.With("submission", sub.String())
	out, err := in.match(ctx, sub, log)
	if ctx.Err() != nil || errors.Is(err, errWrongState) {
		return
	}
	err = in.subs.commitProbe(ctx, sub, out)
	if err != nil && !errors.Is(err, errWrongState) {
		log.Error("intake: commit a match", "error", err)
		in.giveUpMatch(ctx, sub, err, log)
		return
	}
	in.failures.clear(sub)
	if err != nil {
		return
	}
	if err := in.cleanSubmission(ctx, sub); err != nil {
		log.Error("intake: clean up after a match", "error", err)
	}
}

// giveUpMatch counts err, a failed probe commit, against matching
// submission sub. Once the count reaches its limit, it moves sub to
// match_unavailable, where the member's retry probes again over the
// bytes matching kept. It never uses check_unfinished: from matching on,
// an archive's staged bytes are its members, and that state stages the
// archive itself.
func (in *Intake) giveUpMatch(ctx context.Context, sub id.ID, err error, log *slog.Logger) {
	if !in.failures.failed(sub, err) {
		return
	}
	log.Error("intake: a match failed to commit too often; it is unavailable")
	if err := in.subs.commitProbe(ctx, sub, probeOutcome{to: stateMatchUnavailable}); err != nil {
		log.Error("intake: record a match that could not commit", "error", err)
	}
}

// match runs the probe for sub and returns the outcome to commit,
// logging why when it is match_unavailable. Its only error wraps
// errWrongState, for a submission no longer matching.
//
// A panic in the probe, on a member's tags or MusicBrainz's answer, is
// match_unavailable: it would otherwise end the process, and the next
// start would probe the same album to end it again.
func (in *Intake) match(ctx context.Context, sub id.ID, log *slog.Logger) (out probeOutcome, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("intake: a probe panicked", "panic", r, "stack", string(debug.Stack()))
			out, err = probeOutcome{to: stateMatchUnavailable}, nil
		}
	}()
	return in.matchUncontained(ctx, sub, log)
}

func (in *Intake) matchUncontained(ctx context.Context, sub id.ID, log *slog.Logger) (probeOutcome, error) {
	p := in.cfg.Probe
	unavailable := probeOutcome{to: stateMatchUnavailable}
	why := p.Unavailable
	if why == nil && p.Client == nil {
		why = errors.New("no MusicBrainz client")
	}
	if why != nil {
		log.Error("intake: no album can be matched", "error", why)
		return unavailable, nil
	}
	items, err := in.probeItems(ctx, sub)
	if errors.Is(err, errWrongState) {
		return probeOutcome{}, err
	}
	if err != nil {
		log.Error("intake: read an album to match", "error", err)
		return unavailable, nil
	}

	evalDate := in.cfg.Now()
	pctx, cancel := context.WithTimeout(ctx, p.Deadline)
	defer cancel()
	proposal, err := autotag.Album(pctx, p.Client, items, p.Tunables, evalDate)
	switch {
	case ctx.Err() != nil:
		return probeOutcome{}, nil
	case errors.Is(err, musicbrainz.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		log.Warn("intake: MusicBrainz did not answer a match", "error", err)
		return unavailable, nil
	case err != nil:
		log.Error("intake: a match failed", "error", err)
		return unavailable, nil
	}

	out := probeOutcome{to: statePushedBack, at: evalDate}
	if len(proposal.Candidates) > 0 {
		out.candidate = candidateOf(proposal.Candidates[0])
	}
	if proposal.Action == matcher.ActionApply {
		out.to, out.releaseID = stateAccepted, out.candidate.ReleaseID
	}
	return out, nil
}

// candidateOf is c as match_candidate stores it.
func candidateOf(c matcher.Candidate) *matchCandidate {
	mc := &matchCandidate{ReleaseID: c.Info.AlbumID, Distance: c.Dist.Distance(), Penalties: c.Dist.PerKey(),
		Pairs: make([]matchPair, len(c.Assignment.Pairs))}
	for i, p := range c.Assignment.Pairs {
		mc.Pairs[i] = matchPair{Item: p.Item, Track: c.Info.Tracks[p.Track].Index}
	}
	return mc
}

// probeFile is one kept audio file of a matching album.
type probeFile struct {
	name string
	// length is the stream's length in seconds, from the gate's row.
	length float64
}

// probeItems reads matching submission sub's kept audio files, in
// rel_path order, and projects each one's tags and stream length into
// the matcher's fields. A file's tags are read under the intake caps
// the gate read them under.
func (in *Intake) probeItems(ctx context.Context, sub id.ID) ([]matcher.ItemFields, error) {
	files, err := store.QueryAll(ctx, in.cfg.Store, func(rows *sql.Rows) (probeFile, error) {
		var f probeFile
		var file id.ID
		var container gate.Container
		if err := rows.Scan(&file, &container, &f.length); err != nil {
			return f, err
		}
		f.name = uploadName(file)
		if container == gate.ContainerZip {
			f.name = path.Join(extractDir(sub), file.String())
		}
		return f, nil
	}, `SELECT f.id, s.container, coalesce(CAST(f.samples AS REAL) / f.sample_rate, 0) FROM submission_files f
		JOIN submissions s ON s.id = f.submission_id
		WHERE s.id = ? AND s.state = ? AND f.role = ? AND f.verdict IS NULL ORDER BY f.rel_path`,
		sub, stateMatching, roleAudio)
	if err != nil {
		return nil, fmt.Errorf("read audio files: %w", err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: %s holds no matching album", errWrongState, sub)
	}
	lim, err := in.cfg.Settings.limits(ctx)
	if err != nil {
		return nil, fmt.Errorf("read intake limits: %w", err)
	}
	bounds := tagio.Bounds{TagBytes: lim.policy.MaxTagBytes, PictureBytes: lim.policy.MaxPictureBytes}

	items := make([]matcher.ItemFields, len(files))
	for i, f := range files {
		c, err := tagio.ParseBounded(filepath.Join(in.root.Name(), filepath.FromSlash(f.name)), bounds)
		if err != nil {
			return nil, fmt.Errorf("read tags: %w", err)
		}
		items[i] = itemFields(c.Tags(), f.length)
	}
	return items, nil
}

// itemFields projects one file's tags and its length in seconds into
// the matcher's fields. An absent tag is the field's zero value, and a
// file carries no data source.
func itemFields(ts tagio.TagSet, length float64) matcher.ItemFields {
	return matcher.ItemFields{
		Artist:        deref(ts.Artist),
		Album:         deref(ts.Album),
		AlbumArtist:   deref(ts.AlbumArtist),
		Year:          deref(ts.Year),
		DiscTotal:     deref(ts.DiscTotal),
		MBAlbumID:     deref(ts.MBAlbumID),
		Label:         deref(ts.Label),
		Barcode:       deref(ts.Barcode),
		CatalogNum:    deref(ts.CatalogNum),
		Country:       deref(ts.Country),
		Media:         deref(ts.Media),
		AlbumDisambig: deref(ts.AlbumDisambig),
		Title:         deref(ts.Title),
		Track:         deref(ts.Track),
		MBTrackID:     deref(ts.MBTrackID),
		Disc:          deref(ts.Disc),
		Comp:          deref(ts.Comp),
		Length:        length,
	}
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// commitProbe writes out for matching submission sub in one Update: the
// match columns an outcome stores, then the move. A submission that left
// matching meanwhile fails the move, and none of it lands.
func (s *submissions) commitProbe(ctx context.Context, sub id.ID, out probeOutcome) error {
	var candidate any
	if out.candidate != nil {
		b, err := json.Marshal(out.candidate)
		if err != nil {
			return fmt.Errorf("encode match candidate: %w", err)
		}
		candidate = string(b)
	}
	return s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if out.to != stateMatchUnavailable {
			if _, err := tx.Exec(ctx, `UPDATE submissions SET mb_release_id = ?, match_candidate = ?,
				match_evaluated_at = ? WHERE id = ? AND state = ?`,
				nullable(out.releaseID), candidate, out.at.UnixMicro(), sub, stateMatching); err != nil {
				return fmt.Errorf("write match: %w", err)
			}
		}
		to, reason := out.to, ""
		if to == stateAccepted {
			var err error
			if to, reason, err = accept(ctx, tx, sub); err != nil {
				return err
			}
		}
		return move(ctx, tx, sub, at, to, reason, stateMatching)
	})
}
