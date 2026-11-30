package grade

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/harness/subsonic/session"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

var (
	// errStaleRow marks an active row that matched no finding in the
	// session it names.
	errStaleRow = errors.New("ledger row matches no finding")
	// errVersionMismatch marks an active row adjudicated against an
	// oracle version other than the one the session recorded.
	errVersionMismatch = errors.New("ledger row version differs from the session's")
	// errInvalidLedger marks a ledger the loader refuses; the error
	// carries every problem found.
	errInvalidLedger = errors.New("invalid ledger")
)

// class says why a difference is accepted, and so what a row suppresses.
type class string

const (
	// classByConstruction: an oracle cannot grade this surface. It
	// suppresses every oracle-tier kind in its scope.
	classByConstruction class = "by-construction"
	// classUnoracled: no oracle covers this surface. It suppresses the
	// same kinds as classByConstruction.
	classUnoracled class = "unoracled"
	// classContract: one source's response violates the OpenAPI document.
	// It suppresses the contract kind for that source alone.
	classContract class = "contract"
	// classVolatile: the value varies per run or per server. It
	// suppresses the value kind only, so type and presence still compare.
	classVolatile class = "volatile"
)

// state says whether a row can match yet.
type state string

const (
	// stateActive rows match findings in a recorded session.
	stateActive state = "active"
	// stateOwed rows describe behavior whose test a later slice builds;
	// they match nothing and are counted by slice.
	stateOwed state = "owed"
)

// pattern selects the findings a row covers: one endpoint, one format
// ("json", "xml", or "any"), and a field path. A "*" segment stands for
// exactly one array-index segment; no other wildcard exists.
//
// A volatile or contract row covers the one field its path names, so a
// row written for a parent never hides a difference in a child. A
// by-construction or unoracled row covers its path and everything
// beneath it, since it names a surface no oracle can grade rather than a
// field.
type pattern struct {
	Endpoint string `json:"endpoint"`
	Format   string `json:"format"`
	Path     string `json:"path"`
}

// ledgerRow is one adjudicated divergence.
type ledgerRow struct {
	ID   string `json:"id"`
	Area string `json:"area"`
	// Class is the machine class, required of an active row and absent
	// from an owed one: the suppression it grants is chosen against a
	// recorded session.
	Class class `json:"class,omitempty"`
	// Divergence is one of [divergences]: why dubplate differs. An owed
	// row requires it.
	Divergence string `json:"divergence,omitempty"`
	// Sources names the servers the row concerns. An owed row names
	// dubplate and each oracle the record's row names, up to three; an
	// active row names the pair it was adjudicated on.
	Sources  []string `json:"sources"`
	Oracle   string   `json:"oracle"`
	Dubplate string   `json:"dubplate"`
	Evidence string   `json:"evidence"`
	// Test is the test the row owes, required of an owed row.
	Test string `json:"test,omitempty"`

	State state `json:"state"`
	// Source names, for a contract row, the source whose response
	// violates the document; it is one of Sources.
	Source string `json:"source,omitempty"`
	// Slice names, for an owed row, the slice whose plan builds its test.
	Slice string `json:"slice,omitempty"`
	// Pattern, Session, and Versions are required of an active row:
	// the findings it covers, the committed session that exercises it,
	// and the serverVersion of each non-dubplate source it was
	// adjudicated against.
	Pattern  pattern           `json:"pattern,omitzero"`
	Session  string            `json:"session,omitempty"`
	Versions map[string]string `json:"versions,omitempty"`
}

// divergences are the classes of difference a row may record.
var divergences = []string{
	"declared: folder view", "declared: apiKey path", "by-design", "contract-deviation", "oracle-wrong",
	"oracle-lenient", "oracles-disagree", "feature-absent", "no-oracle", "unspecified-shape",
}

// ledger is the loaded divergence ledger.
type ledger struct {
	Rows []ledgerRow
}

// loadLedger reads and validates the ledger at path. An active row's
// session must be a directory under sessionsDir. Every problem found is
// reported in one error.
func loadLedger(path, sessionsDir string) (*ledger, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read ledger: %w", err)
	}
	var rows []ledgerRow
	if err := json.Unmarshal(raw, &rows, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("decode ledger %s: %w", path, err)
	}
	var problems problemList
	seen := make(map[string]bool, len(rows))
	for i, r := range rows {
		at := label("row", i, r.ID)
		if r.ID != "" && seen[r.ID] {
			problems.add("%s: duplicate id", at)
		}
		seen[r.ID] = true
		for _, p := range r.problems(sessionsDir) {
			problems.add("%s: %w", at, p)
		}
	}
	if err := errors.Join(problems...); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errInvalidLedger, path, err)
	}
	return &ledger{Rows: rows}, nil
}

func (r ledgerRow) problems(sessionsDir string) []error {
	var ps problemList
	ps.requireSet("",
		field{"id", r.ID}, field{"area", r.Area}, field{"oracle", r.Oracle},
		field{"dubplate", r.Dubplate}, field{"evidence", r.Evidence})
	maxSources := 2
	if r.State == stateOwed {
		maxSources = 3
	}
	if n := len(r.Sources); n < 1 || n > maxSources || slices.Contains(r.Sources, "") || hasDuplicate(r.Sources) {
		ps.add("sources %q must be one to %d distinct names", r.Sources, maxSources)
	}
	switch {
	case r.Class == classContract && r.Source == "":
		ps.add("contract row names no source")
	case r.Class == classContract && !slices.Contains(r.Sources, r.Source):
		ps.add("contract source %q is outside the sources %q", r.Source, r.Sources)
	case r.Class != classContract && r.Source != "":
		ps.add("source %q on a %s row", r.Source, r.Class)
	}
	if r.Pattern != (pattern{}) {
		ps = append(ps, r.Pattern.problems()...)
	}
	switch r.State {
	case stateOwed:
		if r.Slice == "" {
			ps.add("owed row names no slice")
		}
		if !slices.Contains(divergences, r.Divergence) {
			ps.add("owed row has divergence %q, want one of %q", r.Divergence, divergences)
		}
		if r.Test == "" {
			ps.add("empty test")
		}
		if r.Class != "" {
			ps.add("owed row carries class %q", r.Class)
		}
		if !slices.Contains(r.Sources, sourceDubplate) {
			ps.add("owed row sources %q lack %s", r.Sources, sourceDubplate)
		}
	case stateActive:
		ps = append(ps, r.activeProblems(sessionsDir)...)
	default:
		ps.add("unknown state %q", r.State)
	}
	return ps
}

func hasDuplicate(names []string) bool {
	s := slices.Clone(names)
	slices.Sort(s)
	return len(slices.Compact(s)) != len(s)
}

func (p pattern) problems() []error {
	var ps []error
	if p.Endpoint == "" {
		ps = append(ps, errors.New("pattern has no endpoint"))
	}
	if !slices.Contains([]string{"json", "xml", "any"}, p.Format) {
		ps = append(ps, fmt.Errorf("pattern format %q is not json, xml, or any", p.Format))
	}
	if p.Path == "" {
		return append(ps, errors.New("pattern has no path"))
	}
	for seg := range strings.SplitSeq(p.Path, "/") {
		if seg == "" {
			ps = append(ps, fmt.Errorf("pattern path %q has an empty segment", p.Path))
		}
		if seg != "*" && strings.Contains(seg, "*") {
			ps = append(ps, fmt.Errorf("pattern path %q uses * inside segment %q", p.Path, seg))
		}
	}
	return ps
}

func (r ledgerRow) activeProblems(sessionsDir string) []error {
	var ps []error
	switch _, known := classRules[r.Class]; {
	case r.Class == "":
		ps = append(ps, errors.New("active row names no class"))
	case !known:
		ps = append(ps, fmt.Errorf("unknown class %q", r.Class))
	}
	if r.Divergence != "" && !slices.Contains(divergences, r.Divergence) {
		ps = append(ps, fmt.Errorf("unknown divergence %q", r.Divergence))
	}
	if r.Pattern == (pattern{}) {
		ps = append(ps, errors.New("active row has an empty pattern"))
	}
	if len(r.Sources) != 2 {
		ps = append(ps, errors.New("active row names no pair of sources"))
	}
	switch {
	case r.Session == "":
		ps = append(ps, errors.New("active row names no session"))
	case !filepath.IsLocal(r.Session) || filepath.Base(r.Session) != r.Session:
		ps = append(ps, fmt.Errorf("session %q is not a plain directory name", r.Session))
	default:
		if info, err := os.Stat(filepath.Join(sessionsDir, r.Session)); err != nil || !info.IsDir() {
			ps = append(ps, fmt.Errorf("session %q: %w", r.Session, cmp.Or(err, fs.ErrNotExist)))
		}
	}
	for _, src := range r.Sources {
		if src != sourceDubplate && r.Versions[src] == "" {
			ps = append(ps, fmt.Errorf("empty version for %s", src))
		}
	}
	for _, src := range slices.Sorted(maps.Keys(r.Versions)) {
		if src == sourceDubplate || !slices.Contains(r.Sources, src) {
			ps = append(ps, fmt.Errorf("version for %s, which is no oracle source of the row", src))
		}
	}
	return ps
}

// result is the ledger applied to one graded session.
type result struct {
	// Matches holds, for each finding in the order given, the id of the
	// first row that suppresses it, or "" when it is unledgered.
	Matches []string
	// Counts is the number of findings each applied active row matched.
	// Every applied row appears, a stale one with a zero.
	Counts map[string]int
	// Owed is the number of owed rows in the ledger, by slice.
	Owed map[string]int
}

// apply adjudicates findings from grading the session s, loaded from the
// directory named name, between the two sources in pair. A row applies
// only when it names that session and exactly that pair.
//
// apply refuses with [errVersionMismatch], returning no result, when an
// applying row's version for an oracle differs from the version s
// recorded for it. When an applying row matches no finding it returns the
// complete result and an error wrapping [errStaleRow], naming each stale
// row.
func (l *ledger) apply(s *session.Session, name string, pair [2]string, findings []finding) (result, error) {
	res := result{
		Matches: make([]string, len(findings)),
		Counts:  map[string]int{},
		Owed:    map[string]int{},
	}
	var applied []ledgerRow
	var problems []error
	for _, r := range l.Rows {
		if r.State == stateOwed {
			res.Owed[r.Slice]++
			continue
		}
		if !r.applies(name, pair) {
			continue
		}
		applied = append(applied, r)
		res.Counts[r.ID] = 0
		for _, src := range slices.Sorted(maps.Keys(r.Versions)) {
			want := r.Versions[src]
			if got := s.Sources[src].ServerVersion; got != want {
				problems = append(problems, fmt.Errorf("row %q, source %s: ledger %q, session %q: %w",
					r.ID, src, want, got, errVersionMismatch))
			}
		}
	}
	if err := errors.Join(problems...); err != nil {
		return result{}, err
	}
	for i, f := range findings {
		for _, r := range applied {
			if !r.covers(f) {
				continue
			}
			res.Counts[r.ID]++
			if res.Matches[i] == "" {
				res.Matches[i] = r.ID
			}
		}
	}
	for _, r := range applied {
		if res.Counts[r.ID] == 0 {
			problems = append(problems, fmt.Errorf("row %q on session %s: %w", r.ID, name, errStaleRow))
		}
	}
	return res, errors.Join(problems...)
}

// applies reports whether r is an active row on the session name and on
// exactly the sources in pair, in either order.
func (r ledgerRow) applies(name string, pair [2]string) bool {
	return r.State == stateActive && r.Session == name &&
		slices.Equal(slices.Sorted(slices.Values(r.Sources)), slices.Sorted(slices.Values(pair[:])))
}

// selects reports whether r's pattern names the field at path in a
// response to endpoint in format.
func (r ledgerRow) selects(endpoint string, format opensubsonic.Format, path string) bool {
	return r.Pattern.Endpoint == endpoint &&
		(r.Pattern.Format == "any" || r.Pattern.Format == string(format)) &&
		pathCovers(r.Pattern.Path, path, classRules[r.Class].subtree)
}

// covers reports whether r, an active row on the finding's pair, selects
// and suppresses f.
func (r ledgerRow) covers(f finding) bool {
	rule, ok := classRules[r.Class]
	return ok && r.selects(f.Endpoint, f.Format, f.Path) && rule.suppresses(r, f)
}

// classRules holds, for each class, whether a row covers everything
// beneath its pattern's path and which findings in its scope it
// suppresses. A class with no entry is unknown.
var classRules = map[class]struct {
	subtree    bool
	suppresses func(ledgerRow, finding) bool
}{
	classByConstruction: {true, suppressesOracleTier},
	classUnoracled:      {true, suppressesOracleTier},
	classVolatile:       {false, func(_ ledgerRow, f finding) bool { return f.Kind == kindValue }},
	classContract: {false, func(r ledgerRow, f finding) bool {
		return f.Kind == kindContract && len(f.Sources) == 1 && f.Sources[0] == r.Source
	}},
}

// suppressesOracleTier reports whether f is one of [oracleTierKinds].
func suppressesOracleTier(_ ledgerRow, f finding) bool {
	return slices.Contains(oracleTierKinds, f.Kind)
}

// pathCovers reports whether path is pattern, or, when subtree is set,
// lies beneath it, segment by segment; a "*" pattern segment covers only
// an all-digit segment.
func pathCovers(pattern, path string, subtree bool) bool {
	ps := strings.Split(pattern, "/")
	segs := strings.Split(path, "/")
	if len(ps) > len(segs) || (!subtree && len(ps) != len(segs)) {
		return false
	}
	for i, p := range ps {
		if p == "*" {
			if !isIndex(segs[i]) {
				return false
			}
			continue
		}
		if p != segs[i] {
			return false
		}
	}
	return true
}

func isIndex(seg string) bool {
	return seg != "" && !strings.ContainsFunc(seg, func(r rune) bool { return r < '0' || r > '9' })
}
