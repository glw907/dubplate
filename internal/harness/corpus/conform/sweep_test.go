package conform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/engine/autotag"
	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/harness/corpus/stub"
)

// caseSummary reports what one sweep actually compared, never what it
// visited.
type caseSummary struct {
	mode         gradeMode
	cases        int
	candidates   int
	distances    int
	trackVectors int
	assignments  int
	verdicts     int
	tiesExcluded int
	pending      []string // case ids whose adjudication row leaves the verdict ungraded
	ungraded     []string // cases with no gradable corrected verdict: an oracle-wrong class with no expressible fix in the Go matcher, or a no-correct-answer disposition
	nearMisses   []nearMiss
	verdictMoves []string // modeDefault only
}

// add folds one case's result into s.
func (s *caseSummary) add(res caseGradeResult) {
	// A case's verdict is graded, pending, ungraded or moved whichever
	// sweep produced it.
	s.verdicts += res.verdicts
	if res.pending {
		s.pending = append(s.pending, res.caseID)
	}
	if res.ungraded {
		s.ungraded = append(s.ungraded, res.ungradedReason)
	}
	if res.verdictMoved {
		s.verdictMoves = append(s.verdictMoves, res.caseID)
	}

	if s.mode != modeCompat || !res.graded {
		// modeDefault re-scores rather than replaying the whole flow, so
		// the candidate, distance and assignment floors are modeCompat's
		// own claim. A case that could not be loaded, stubbed or
		// replayed contributes its errors and nothing else, so the
		// counters report what was compared.
		return
	}
	s.cases++
	s.candidates += res.candidates
	s.distances += res.distances
	s.trackVectors += res.trackVectors
	s.assignments += res.assignments
	s.nearMisses = append(s.nearMisses, res.nearMisses...)
	if res.excluded {
		s.tiesExcluded++
	}
}

// gradeMode selects which of the two runs a sweep is.
//
// Two runs rather than one, and the reason is arithmetic. Both
// string-heuristic hypotheses are ruled oracle-wrong, so both compat
// switches default off, and a default-mode run scores every case
// against a non-beets pattern table and diverges from every committed
// distance. One run cannot be both bit-identical against the committed
// records and correct against the adjudicated verdicts.
//
// modeDefault takes the ledger's own dispositions. Each probe case of an
// oracle-wrong hypothesis with a machine-readable defect_free block is
// graded against that block; no other case's verdict is graded, because
// no other case has a corrected expectation.
//
// modeDefault does not drive autotag.Album. It re-scores each case's own
// committed candidate set under the corrected table, because a
// corrected verdict changes the flow: every defect_free probe case logs
// one lookup and no search and scores strong under compat and medium
// under the corrected table, so re-running the flow would lose the
// strong-match early return (match.py:436), issue a search the case
// never logged, and fail the request-set rule before any defect_free
// figure was compared. The request-set rule is therefore modeCompat's
// alone. Re-scoring reproduces the committed figures exactly, because
// the ladder's medium rung is decided by the minimum distance alone
// (match.py:288-290) and a candidate set a search would have widened
// cannot move a medium verdict off medium.
type gradeMode int

const (
	// modeCompat reproduces every ledgered defect: bit-identity against
	// every committed record, including the adversarial stratum.
	modeCompat gradeMode = iota
	// modeDefault takes the ledger's own dispositions.
	modeDefault
)

// gradeCases replays every committed case through the Go matcher's own
// public entry point and grades the result against the case's record,
// honoring each case's dispositions across the analysis ledgers.
//
// It grades the request set as well as the record: each case runs
// against a stub built from its own log, and a run leaving a non-empty
// Misses or a non-empty Unused fails naming both. The set is a function
// of the ID-match early return, _recommendation and _add_candidate. The
// rule does not reach modeDefault, where a corrected verdict legally
// changes the flow.
//
// translit is the [matcher.Tunables.Transliterate] every case scores
// under.
func gradeCases(ctx context.Context, mode gradeMode, translit func(rune) (string, bool)) (caseSummary, error) {
	led, err := committedLedgerSet()
	if err != nil {
		return caseSummary{}, err
	}
	dirs, err := caseDirs(repo)
	if err != nil {
		return caseSummary{}, err
	}

	grade := gradeCase
	if mode == modeDefault {
		grade = gradeCaseDefault
	}
	summary := caseSummary{mode: mode}
	var errs []error
	for _, dir := range dirs {
		res, err := grade(ctx, dir, led, translit)
		if err != nil {
			errs = append(errs, err)
		}
		summary.add(res)
	}
	return summary, errors.Join(errs...)
}

// caseDirs lists every case directory under root's corpus/cases.
func caseDirs(root string) ([]string, error) {
	casesRoot := filepath.Join(root, "corpus", "cases")
	entries, err := os.ReadDir(casesRoot)
	if err != nil {
		return nil, fmt.Errorf("read corpus/cases: %w", err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(casesRoot, e.Name()))
		}
	}
	return dirs, nil
}

// committedCase is a committed corpus case with the directory it loaded from.
type committedCase struct {
	dir string
	c   *cassette.Case
}

// committedCases loads every committed corpus case once per test binary.
// The cases that loaded come back alongside the joined load errors. The
// result is shared, so a test that edits a case or its items loads its own
// copy instead.
var committedCases = sync.OnceValues(func() ([]committedCase, error) {
	dirs, err := caseDirs(repo)
	if err != nil {
		return nil, err
	}
	var errs []error
	cases := make([]committedCase, 0, len(dirs))
	for _, dir := range dirs {
		c, err := cassette.LoadCase(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("case %s: %w", filepath.Base(dir), err))
			continue
		}
		cases = append(cases, committedCase{dir: dir, c: c})
	}
	return cases, errors.Join(errs...)
})

// committedLedgerSet loads the committed ledgers once per test binary for
// the two sweeps. A test that edits a ledger calls loadLedgers for its own.
var committedLedgerSet = sync.OnceValues(func() (ledgers, error) {
	return loadLedgers(repo)
})

// caseGradeResult is one case's contribution to a caseSummary. graded
// says the case reached its record at all: a case that failed to load,
// stub or replay contributes no count, which is what makes a silently
// skipped case show up as a floor shortfall rather than as a clean run
// over fewer cases.
type caseGradeResult struct {
	caseID       string
	graded       bool
	candidates   int
	distances    int
	trackVectors int
	assignments  int
	excluded     bool
	pending      bool
	nearMisses   []nearMiss

	// verdicts, ungraded, ungradedReason and verdictMoved are the verdict
	// contribution both modes report: 1 when this case's recommendation
	// and action were graded and agreed, ungraded when it is a probe case
	// with no expressible corrected expectation in the Go matcher, and
	// verdictMoved when modeDefault's re-scored verdict differs from the
	// case's own committed (that is, modeCompat) verdict.
	verdicts       int
	ungraded       bool
	ungradedReason string
	verdictMoved   bool
}

// A caseRun is one loaded case and what replaying it needs. openCase
// fills the record and policy, inputs the tunables and items, and serve
// the stub and the client, so each mode orders its own early exits
// between those steps.
type caseRun struct {
	dir      string
	c        *cassette.Case
	policy   casePolicy
	evalDate time.Time
	tun      matcher.Tunables
	items    []matcher.ItemFields
	srv      *stub.Server
	client   *musicbrainz.Client
}

// openCase loads the case in dir and resolves its grading policy.
func openCase(dir string, led ledgers) (*caseRun, error) {
	c, err := cassette.LoadCase(dir)
	if err != nil {
		return nil, fmt.Errorf("case at %s: load: %w", dir, err)
	}
	if c.Expected == nil {
		return nil, fmt.Errorf("case %s: carries no derived record", c.ID)
	}
	return &caseRun{dir: dir, c: c, policy: led.policy(c.ID)}, nil
}

// inputs resolves the evaluation date, the tunables the case's profile
// selects under compat, and the case's items projected into the
// engine's own field set.
func (r *caseRun) inputs(translit func(rune) (string, bool), compat matcher.Compat) error {
	evalDate, err := time.Parse(time.DateOnly, r.c.EvalDate)
	if err != nil {
		return fmt.Errorf("case %s: eval_date %q: %w", r.c.ID, r.c.EvalDate, err)
	}
	tun, err := gradeTunables(r.c.Profile, translit)
	if err != nil {
		return fmt.Errorf("case %s: %w", r.c.ID, err)
	}
	tun.Compat = compat
	items := make([]matcher.ItemFields, len(r.c.Input.Items))
	for i, raw := range r.c.Input.Items {
		items[i] = projectItemFields(raw)
	}
	r.evalDate, r.tun, r.items = evalDate, tun, items
	return nil
}

// gradeUserAgent identifies the offline conformance client. The stub
// never reads a request header, so the value only satisfies NewClient.
const gradeUserAgent = "dubplate-conform/0 ( offline-conformance-run )"

// gradeClient builds the client a sweep replays one case through, with
// the case's own stub as the base URL.
func gradeClient(addr string) (*musicbrainz.Client, error) {
	return musicbrainz.NewClient(musicbrainz.ClientConfig{
		BaseURL:   "http://" + addr,
		UserAgent: gradeUserAgent,
	})
}

// serve starts the case's stub and builds the client that replays
// against it. One stub runs per case, closed before the next starts, so
// peak memory is one case's response bodies rather than the corpus's.
func (r *caseRun) serve() error {
	srv, err := stub.New(r.c, r.dir)
	if err != nil {
		return fmt.Errorf("case %s: start stub: %w", r.c.ID, err)
	}
	r.srv = srv
	client, err := gradeClient(srv.Addr())
	if err != nil {
		return fmt.Errorf("case %s: build client: %w", r.c.ID, err)
	}
	r.client = client
	return nil
}

// Close stops the stub, if serve started one.
func (r *caseRun) Close() error {
	if r.srv == nil {
		return nil
	}
	if err := r.srv.Close(); err != nil {
		return fmt.Errorf("case %s: close stub: %w", r.c.ID, err)
	}
	return nil
}

// gradeCase is modeCompat's own per-case grading: it replays one case
// and compares every field of its record. It keeps comparing after a
// disagreement rather than returning the first, so one systemic defect
// reports its full count in a single run.
func gradeCase(ctx context.Context, dir string, led ledgers, translit func(rune) (string, bool)) (res caseGradeResult, err error) {
	run, err := openCase(dir, led)
	if err != nil {
		return res, err
	}
	defer func() { err = errors.Join(err, run.Close()) }()
	c, exp, policy := run.c, run.c.Expected, run.policy
	res.caseID = c.ID
	res.excluded = policy.excluded
	res.pending = policy.pending

	if err := run.inputs(translit, matcher.FullCompat()); err != nil {
		return res, err
	}
	if err := run.serve(); err != nil {
		return res, err
	}

	prop, err := autotag.Album(ctx, run.client, run.items, run.tun, run.evalDate)
	if err != nil {
		return res, fmt.Errorf("case %s: %w", c.ID, err)
	}
	got := prop.Candidates
	res.graded = true

	errs := checkRequestSet(c.ID, run.srv)
	if exp.EchoedDate != c.EvalDate {
		errs = append(errs, fmt.Errorf("case %s: echoed_date %q does not equal the case's own eval_date %q", c.ID, exp.EchoedDate, c.EvalDate))
	}
	errs = append(errs,
		checkCaseWeights(c.ID, run.tun.DistanceWeights, exp.Weights),
		checkCaseThresholds(c.ID, run.tun, exp.Thresholds))
	errs = append(errs, gradeCandidates(c.ID, policy, exp.Candidates, got, &res)...)
	errs = append(errs, gradeAssignment(c.ID, policy, exp, got, &res)...)
	errs = append(errs, gradeCaseVerdict(c.ID, policy, exp.Recommendation, exp.Action, prop.Recommendation, prop.Action, &res))
	return res, errors.Join(errs...)
}

// gradeCaseDefault is modeDefault's own per-case grading. It never
// drives autotag.Album: it replays only the release lookups the case's
// own committed candidates name against the case's own stub, translates
// each, re-solves the assignment, re-scores the album distance and
// re-sorts, all under matcher.CorrectedCompat's pattern table, and
// issues no search. That reproduces the committed defect_free figures
// exactly (gradeMode's doc comment states why) without ever taking a
// flow the case's request log does not cover.
//
// A case whose adjudication row reads pending-adjudication is ungraded
// and reported pending, as modeCompat's own escape works. Every other
// case falls into one of three buckets: a case ruled no-correct-answer
// (policy.gradesVerdict false) has no corrected verdict to grade
// against and is marked ungraded; a probe of an oracle-wrong hypothesis
// whose own row agrees (policy.verdictFrom) is graded against its
// defect_free block when the row carries one, or otherwise marked
// ungraded, since it has no expressible fix in the Go matcher either;
// every other case is compared against its own committed (that is,
// modeCompat) verdict, and a difference is a verdictMoves entry rather
// than a failure.
func gradeCaseDefault(ctx context.Context, dir string, led ledgers, translit func(rune) (string, bool)) (res caseGradeResult, err error) {
	run, err := openCase(dir, led)
	if err != nil {
		return res, err
	}
	defer func() { err = errors.Join(err, run.Close()) }()
	c, exp, policy := run.c, run.c.Expected, run.policy
	res.caseID = c.ID
	if policy.pending {
		res.pending = true
		return res, nil
	}

	if err := run.inputs(translit, widen(matcher.CorrectedCompat(), policy.compat)); err != nil {
		return res, err
	}
	if err := run.tun.Validate(); err != nil {
		return res, fmt.Errorf("case %s: %w", c.ID, err)
	}
	if err := run.serve(); err != nil {
		return res, err
	}

	cands, errs, err := rescoreCommitted(ctx, run)
	if err != nil {
		return res, errors.Join(append(errs, err)...)
	}
	res.graded = true

	sorted := cands.Sorted()
	rec := matcher.Recommend(run.tun, sorted)
	action := matcher.ActionFor(run.tun, rec)

	row, hasRow := led.adjByCase[c.ID]
	switch {
	case !policy.gradesVerdict:
		// A hypothesis, or its case's own row, ruled no-correct-answer:
		// the defect stays reproduced, since no compat switch exists to
		// fix it, but there is no corrected verdict to grade against.
		// This is the same escape gradeCaseVerdict honors for
		// modeCompat, so the two modes agree on which cases carry a
		// gradable verdict at all.
		res.ungraded = true
		res.ungradedReason = fmt.Sprintf("%s: adjudicated no-correct-answer, so it has no corrected verdict to grade against", c.ID)
	case policy.verdictFrom == verdictFromAdjudication && hasRow && row.DefectFree != nil:
		// A defect_free row: graded against the block rather than the
		// case's own defective committed record.
		errs = append(errs, checkDefectFree(c.ID, row.DefectFree, run.tun.Compat, sorted, rec, action, &res)...)
		res.verdicts++
	case policy.verdictFrom == verdictFromAdjudication:
		// An oracle-wrong probe case with no defect_free block: no Go
		// matcher fix can express its corrected verdict, so it is
		// neither graded nor compared for movement.
		res.ungraded = true
		res.ungradedReason = fmt.Sprintf("%s: probe of an oracle-wrong hypothesis with no Go matcher fix, so its corrected verdict is not machine-readable", c.ID)
	default:
		// Every other case: compared against its own committed verdict.
		// A difference is a verdictMoves entry and fails nothing.
		if rec.String() != exp.Recommendation || string(action) != exp.Action {
			res.verdictMoved = true
		}
	}
	return res, errors.Join(errs...)
}

// rescoreCommitted looks up each of the case's committed candidates
// through run's client and adds it to a fresh candidate set under run's
// tunables. A candidate the stub answers 404 for is reported in skipped
// and left out. Any other failed lookup or add ends the re-score and is
// returned as err.
func rescoreCommitted(ctx context.Context, run *caseRun) (cands *matcher.Candidates, skipped []error, err error) {
	c := run.c
	cands = matcher.NewCandidates()
	for _, w := range c.Expected.Candidates {
		info, err := run.client.AlbumForID(ctx, w.AlbumID, run.tun)
		if err != nil {
			if errors.Is(err, musicbrainz.ErrNotFound) {
				// A committed candidate implies the lookup it was
				// derived from succeeded; a 404 here means the case's
				// own log no longer covers its own record.
				skipped = append(skipped, fmt.Errorf("case %s: re-score: committed candidate %s not found in the case's own log", c.ID, w.AlbumID))
				continue
			}
			return nil, skipped, fmt.Errorf("case %s: re-score: look up %s: %w", c.ID, w.AlbumID, err)
		}
		if _, err := cands.Add(run.tun, run.items, info, run.evalDate); err != nil {
			return nil, skipped, fmt.Errorf("case %s: re-score: %w", c.ID, err)
		}
	}
	return cands, skipped, nil
}
