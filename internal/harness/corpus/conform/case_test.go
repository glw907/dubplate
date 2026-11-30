package conform

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/harness/corpus/stub"
)

// testTransliterate is the pinned Unidecode table's lookup, which
// TestMain loads before any test runs.
var testTransliterate func(rune) (string, bool)

// Floors for the whole-corpus sweep. They are floors rather than exact
// counts because the corpus keeps gaining cases: a shrink means a case,
// a candidate or a comparison went missing, which is the failure worth
// catching, while growth is the corpus doing its job.
//
// assignmentFloor is the candidate-bearing cases, and it is never
// compared bare: an owner ruling can move a case into ties excluded,
// which legally shrinks the population. The sweep is compared against
// assignmentFloor - tiesExcluded.
const (
	caseFloor        = 216
	candidateFloor   = 295
	distanceFloor    = 295
	assignmentFloor  = 215
	verdictFloor     = 216
	trackVectorFloor = 295
)

// defectFreeFloor is the number of adjudication rows carrying a
// defect_free block, which is modeDefault's whole graded population.
const defectFreeFloor = 4

// probeCaseFloor is the number of probe cases across the hypotheses in
// corpus/analysis/oracle_bugs.json not ruled oracle-correct.
const probeCaseFloor = 14

// probeCaseOracleCorrectRows is the number of those probe cases whose
// own adjudication row reads oracle-correct, so they carry no corrected
// verdict to grade and belong to neither the graded nor the ungraded
// population. Naming it keeps the accounting assertion readable and
// shows what goes stale the day the owner rules another row.
const probeCaseOracleCorrectRows = 2

// tiesExcludedCeiling is the number of ties.json rows dispositioned
// excluded. It is a ceiling rather than a floor: excluding a case stops
// grading it and disposition is owner-only, so growth is a hard
// failure, never a pending row.
const tiesExcludedCeiling = 0

// TestCheckRequestSetFiresOnAWrongLookupPath proves both halves of the
// request-set rule on a fixture whose one logged lookup carries a bogus
// inc= value the client never builds: the client's real request is a
// miss, and the logged one goes unused.
func TestCheckRequestSetFiresOnAWrongLookupPath(t *testing.T) {
	dir := filepath.Join("testdata", "request", "miss-fixture")
	c, err := cassette.LoadCase(dir)
	if err != nil {
		t.Fatalf("LoadCase: %v", err)
	}
	srv, err := stub.New(c, dir)
	if err != nil {
		t.Fatalf("stub.New: %v", err)
	}
	t.Cleanup(func() { srv.Close() }) //nolint:errcheck // test stub teardown
	client, err := gradeClient(srv.Addr())
	if err != nil {
		t.Fatalf("gradeClient: %v", err)
	}
	if _, err := client.AlbumForID(context.Background(), "11111111-1111-1111-1111-111111111111", matcher.DefaultTunables()); err == nil {
		t.Fatal("AlbumForID answered a request the fixture never logged")
	}

	var got []string
	for _, e := range checkRequestSet(c.ID, srv) {
		got = append(got, e.Error())
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"unresolved request", "logged request never issued"} {
		if !strings.Contains(joined, want) {
			t.Errorf("checkRequestSet errors lack %q:\n%s", want, joined)
		}
	}
}

// loadEveryCase loads every committed corpus case under root.
func loadEveryCase(t *testing.T, root string) []*cassette.Case {
	t.Helper()
	dirs := corpusCaseDirs(t, root)
	cases := make([]*cassette.Case, 0, len(dirs))
	for _, dir := range dirs {
		c, err := cassette.LoadCase(dir)
		if err != nil {
			t.Fatalf("load %s: %v", dir, err)
		}
		cases = append(cases, c)
	}
	return cases
}

// fullCompat and noCompat are the two matcher.Compat literals the
// policy table names, spelled here so a row reads as a selection rather
// than as two bools.
var (
	fullCompat = matcher.Compat{RemixParenthetical: true}
	noCompat   = matcher.Compat{}
)

// loadPolicyFixture reads one hand-authored policy fixture: the four
// analysis ledgers and the case id the row is about, so a policy is
// resolved from exactly the inputs the real sweep resolves it from. A
// ledger a row has nothing to say about is omitted from the fixture
// directory and loads empty.
func loadPolicyFixture(t *testing.T, name string) (*analysis.TieLedger, *analysis.ProximityLedger,
	*analysis.AdjudicationLedger, *analysis.OracleBugLedger, string) {
	t.Helper()
	dir := filepath.Join("testdata", "case", "policy", strings.ReplaceAll(name, " ", "-"))

	ties := &analysis.TieLedger{}
	prox := &analysis.ProximityLedger{}
	adj := &analysis.AdjudicationLedger{}
	bugs := &analysis.OracleBugLedger{}
	loadIfPresent(t, dir, "ties.json", ties)
	loadIfPresent(t, dir, "proximity.json", prox)
	loadIfPresent(t, dir, "adjudications.json", adj)
	loadIfPresent(t, dir, "oracle_bugs.json", bugs)

	var subject struct {
		CaseID string `json:"case_id"`
	}
	loadIfPresent(t, dir, "subject.json", &subject)
	if subject.CaseID == "" {
		t.Fatalf("%s: subject.json names no case id", dir)
	}
	return ties, prox, adj, bugs, subject.CaseID
}

func loadIfPresent(t *testing.T, dir, name string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatalf("read %s/%s: %v", dir, name, err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("parse %s/%s: %v", dir, name, err)
	}
}

// TestPolicyForHonorsEveryDispositionRow walks the rung 3 spec's
// disposition table (:285-299) row by row, plus the adjudications
// pending path (:304-314), the half-on Compat shape, and both
// precedence shapes (:302), against hand-authored ledgers in
// testdata/case/policy. Eight of the sixteen rows have ZERO committed
// corpus instances, which is exactly why the fixtures are hand-authored
// rather than borrowed from a case.
//
// Every field of every want literal is written out, including the ones
// that happen to equal the zero value, because the comparison is struct
// equality and an omitted field is a silent assertion that it is false.
func TestPolicyForHonorsEveryDispositionRow(t *testing.T) {
	tests := []struct {
		name string
		want casePolicy
	}{
		{"proximity clear", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"proximity flagged", casePolicy{compare: compareBitIdentical, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"proximity skipped", casePolicy{compare: compareEpsilon, gradesAssignment: false, gradesDistance: false, gradesVerdict: true, expectNoCandidate: true, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"ties unique", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"ties pinned", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"ties excluded", casePolicy{compare: compareEpsilon, gradesAssignment: false, gradesDistance: false, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: true, pending: false, verdictFrom: verdictFromRecord}},
		{"ties skipped", casePolicy{compare: compareEpsilon, gradesAssignment: false, gradesDistance: false, gradesVerdict: true, expectNoCandidate: true, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"oracle bug pending", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: fullCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"oracle bug oracle wrong", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromAdjudication}},
		{"oracle bug no correct answer", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: false, expectNoCandidate: false, compat: fullCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"oracle bug oracle correct", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"adjudication no correct answer", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: false, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"adjudication pending", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: false, expectNoCandidate: false, compat: noCompat, excluded: false, pending: true, verdictFrom: verdictFromRecord}},
		{"case row oracle wrong under a pending hypothesis", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: fullCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
		{"probe row oracle correct under an oracle wrong hypothesis", casePolicy{compare: compareEpsilon, gradesAssignment: true, gradesDistance: true, gradesVerdict: true, expectNoCandidate: false, compat: noCompat, excluded: false, pending: false, verdictFrom: verdictFromRecord}},
	}
	if len(tests) != 15 {
		t.Fatalf("the table carries %d rows; it must carry one per spec disposition row (12), the adjudications-pending path, and both precedence shapes", len(tests))
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ties, prox, adj, bugs, caseID := loadPolicyFixture(t, tt.name)
			got := newLedgers(ties, prox, adj, bugs).policy(caseID)
			if got != tt.want {
				t.Errorf("policy(%s) = %+v, want %+v", caseID, got, tt.want)
			}
		})
	}
}

// gradeFixtureCase loads a single hand-authored case directory under
// testdata/case/verdict/name (case.json, its responses/, and any of
// the four analysis ledgers a row has something to say about) and
// grades it exactly as gradeCases' own modeCompat sweep would grade
// one case, without needing a whole fixture corpus tree.
func gradeFixtureCase(t *testing.T, name string) (caseSummary, error) {
	t.Helper()
	dir := filepath.Join("testdata", "case", "verdict", strings.ReplaceAll(name, " ", "-"))

	ties := &analysis.TieLedger{}
	prox := &analysis.ProximityLedger{}
	adj := &analysis.AdjudicationLedger{}
	bugs := &analysis.OracleBugLedger{}
	loadIfPresent(t, dir, "ties.json", ties)
	loadIfPresent(t, dir, "proximity.json", prox)
	loadIfPresent(t, dir, "adjudications.json", adj)
	loadIfPresent(t, dir, "oracle_bugs.json", bugs)
	led := newLedgers(ties, prox, adj, bugs)

	res, err := gradeCase(context.Background(), dir, led, testTransliterate)
	if err != nil {
		return caseSummary{}, err
	}

	summary := caseSummary{mode: modeCompat}
	summary.add(res)
	return summary, nil
}

// compatSummary runs the modeCompat sweep once for the whole package,
// because more than one test reads it and the sweep starts a stub and
// replays a flow per case.
var compatSummary = sync.OnceValues(func() (caseSummary, error) {
	return gradeCases(context.Background(), repo, modeCompat, testTransliterate)
})

func TestWholeCorpusGradesCleanlyInCompatMode(t *testing.T) {
	summary, err := compatSummary()
	if err != nil {
		t.Fatalf("gradeCases: %v", err)
	}
	// The assignment floor is the only one that moves, and only when an
	// owner ruling excludes a case. Subtracting those keeps the gate
	// green on that path and still fires on a shrink from any other cause.
	assignmentsFloor := assignmentFloor - summary.tiesExcluded
	for _, f := range []struct {
		name  string
		got   int
		floor int
	}{
		{"cases", summary.cases, caseFloor},
		{"candidates", summary.candidates, candidateFloor},
		{"distances", summary.distances, distanceFloor},
		{"track vectors", summary.trackVectors, trackVectorFloor},
		{"assignments", summary.assignments, assignmentsFloor},
	} {
		if f.got < f.floor {
			t.Errorf("compared %d %s, floor is %d (assignments: %d candidate-bearing cases less %d excluded): a comparison went missing",
				f.got, f.name, f.floor, assignmentFloor, summary.tiesExcluded)
		}
	}
	if summary.tiesExcluded > tiesExcludedCeiling {
		t.Errorf("ties.json carries %d excluded rows, ceiling is %d; excluding a case stops grading it and disposition is owner-only (spec :292)", summary.tiesExcluded, tiesExcludedCeiling)
	}
	for _, nm := range summary.nearMisses {
		t.Logf("near miss: %s %s want %.17g got %.17g", nm.id, nm.field, nm.want, nm.got)
	}
	t.Logf("compared %d cases, %d candidates, %d album distances, %d track vectors, %d assignments",
		summary.cases, summary.candidates, summary.distances, summary.trackVectors, summary.assignments)
}

// TestNoCommittedCaseHasTwoExtraItemsSharingASortKey guards beets'
// extra_items sort key. Its pre-sort order is a Python set order over
// identity-hashed objects, outside PYTHONHASHSEED's reach, so every
// committed record is reproducible only while (disc, track, title) is
// total over that case's extras. It is today, on all 216. The day lane
// E1 lands a case where it is not, beets' own record stops being
// reproducible run to run, and this is where that is learned rather
// than at a flaky gate.
//
// extra_tracks needs no such guard: album_info renumbers every track
// 1..n across the whole release (beetsplug/musicbrainz.py:645-646), so
// t.index is unique and (index, title) can never tie.
func TestNoCommittedCaseHasTwoExtraItemsSharingASortKey(t *testing.T) {
	root := repo
	checked := 0
	for _, c := range loadEveryCase(t, root) {
		if c.Expected == nil || len(c.Expected.ExtraItems) < 2 {
			continue
		}
		checked++
		seen := make(map[[3]string]bool, len(c.Expected.ExtraItems))
		for _, idx := range c.Expected.ExtraItems {
			it := projectItemFields(c.Input.Items[idx])
			k := [3]string{strconv.Itoa(it.Disc), strconv.Itoa(it.Track), it.Title}
			if seen[k] {
				t.Errorf("%s: two extra items share the sort key %v; beets' own record is no longer reproducible run to run", c.ID, k)
			}
			seen[k] = true
		}
	}
	if checked == 0 {
		t.Error("no case carried two or more extra items, so this guard asserted nothing; three cases do today")
	}
	t.Logf("checked the extra-items sort key over %d cases carrying two or more extras", checked)
}

// defaultSummary runs the modeDefault sweep once for the whole package,
// the same one-run-shared-by-many-tests shape as compatSummary: it
// re-scores every case's committed candidate set, which is cheap
// (fold B2), but there is no reason to pay for it twice.
var defaultSummary = sync.OnceValues(func() (caseSummary, error) {
	return gradeCases(context.Background(), repo, modeDefault, testTransliterate)
})

func TestWholeCorpusGradesVerdictsInCompatMode(t *testing.T) {
	// compatSummary is a package-level sync.OnceValues over
	// gradeCases(repoRoot, modeCompat), so Task 7's sweep test and this
	// one share ONE run rather than paying for the corpus twice in the
	// same package (fold m8). Task 7's test switches to it in the same
	// change. modeDefault stays its own run and is cheap, because it
	// re-scores committed candidates and issues no requests (fold B2).
	summary, err := compatSummary()
	if err != nil {
		t.Fatalf("gradeCases: %v", err)
	}
	if summary.verdicts < verdictFloor-len(summary.pending)-len(summary.ungraded) {
		t.Errorf("graded %d verdicts, want at least %d (floor %d less %d pending and %d ungraded)",
			summary.verdicts, verdictFloor-len(summary.pending)-len(summary.ungraded), verdictFloor, len(summary.pending), len(summary.ungraded))
	}
	for _, id := range summary.pending {
		t.Logf("pending divergence, verdict ungraded, launch gate refuses: %s", id)
	}
}

func TestWholeCorpusGradesTheCorrectedVerdictsInDefaultMode(t *testing.T) {
	summary, err := defaultSummary()
	if err != nil {
		t.Fatalf("gradeCases: %v", err)
	}
	if summary.verdicts != defectFreeFloor {
		t.Errorf("default mode graded %d verdicts, want exactly the %d defect_free rows: no other case has a corrected expectation", summary.verdicts, defectFreeFloor)
	}
	want := probeCaseFloor - probeCaseOracleCorrectRows
	if got := len(summary.ungraded) + summary.verdicts; got < want {
		t.Errorf("graded plus ungraded probe cases = %d, want at least %d (%d probe cases less the %d whose own row reads oracle-correct); a probe case fell out of both populations",
			got, want, probeCaseFloor, probeCaseOracleCorrectRows)
	}
	t.Logf("default mode moved %d non-probe verdicts: %v", len(summary.verdictMoves), summary.verdictMoves)
}

func TestCheckCompatLedger(t *testing.T) {
	if err := checkCompatLedger(repo); err != nil {
		t.Errorf("matcher.CorrectedCompat no longer agrees with corpus/analysis/oracle_bugs.json: %v", err)
	}
}

// TestPendingDivergenceLeavesTheGateGreenAndTheVerdictUngraded proves
// the pending escape: a case whose own adjudications.json row already
// reads pending-adjudication leaves the verdict ungraded rather than
// failed, even though its Go verdict deliberately differs from its
// record. Zero committed rows read pending-adjudication, so this is a
// hand-authored fixture in testdata/case/verdict/pending.
func TestPendingDivergenceLeavesTheGateGreenAndTheVerdictUngraded(t *testing.T) {
	summary, err := gradeFixtureCase(t, "pending")
	if err != nil {
		t.Fatalf("grade: %v", err)
	}
	if !slices.Contains(summary.pending, "fixture-pending") {
		t.Errorf("Pending = %v, want the case id", summary.pending)
	}
	if summary.verdicts != 0 {
		t.Errorf("graded %d verdicts, want 0: a pending row leaves the verdict ungraded", summary.verdicts)
	}
}

// TestAnUnadjudicatedDivergenceFailsAndPrintsTheRowAHumanMustWrite
// proves the gate refuses to absorb a mechanical verdict disagreement
// that carries no adjudication row at all (rung 3 spec, :311).
func TestAnUnadjudicatedDivergenceFailsAndPrintsTheRowAHumanMustWrite(t *testing.T) {
	_, err := gradeFixtureCase(t, "unadjudicated")
	if err == nil {
		t.Fatal("an unadjudicated verdict divergence passed; a mechanical disagreement is a Go defect until an owner says otherwise (spec :311)")
	}
	for _, want := range []string{"fixture-unadjudicated", "pending-adjudication", `"adjudicator": "agent"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %v does not carry %q; the message is what a human pastes into adjudications.json", err, want)
		}
	}
}
