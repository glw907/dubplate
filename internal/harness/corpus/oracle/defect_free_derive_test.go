//go:build oracle

package oracle

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// hypothesisPatternTable names the SD_PATTERNS substitution each
// analysis.StringHeuristicHypotheses member's probe cases derive their
// defect-free figure under ([analysis.DefectFree]'s own doc comment):
// the bracket-discount-free table for bug-remix-parenthetical's
// adv-remix-* rows.
var hypothesisPatternTable = map[string]string{
	"bug-remix-parenthetical": "SDPatternsNoBracketDiscount",
}

// defectFreeSubjects resolves analysis.StringHeuristicHypotheses' probe
// cases from the real, committed oracle-bug and adjudication ledgers
// into the subjects the ledgers populate. pattern names
// the substitution: an empty string asks for the both-ways check's
// baseline half, and the named table asks for the defect-free figure.
func defectFreeSubjects(t *testing.T, root string, pattern func(hypothesis string) string) []defectFreeSubject {
	t.Helper()
	bugs, err := analysis.LoadOracleBugLedger(filepath.Join(root, "corpus", "analysis"))
	if err != nil {
		t.Fatalf("LoadOracleBugLedger:%v", err)
	}
	adj, err := analysis.LoadAdjudicationLedger(filepath.Join(root, "corpus", "analysis"))
	if err != nil {
		t.Fatalf("LoadAdjudicationLedger:%v", err)
	}
	adjByCase := make(map[string]analysis.AdjudicationEntry, len(adj.Entries))
	for _, e := range adj.Entries {
		if e.Subject.CaseID != "" {
			adjByCase[e.Subject.CaseID] = e
		}
	}
	bugByID := make(map[string]analysis.OracleBugEntry, len(bugs.Entries))
	for _, e := range bugs.Entries {
		bugByID[e.ID] = e
	}

	var subjects []defectFreeSubject
	for _, hyp := range analysis.StringHeuristicHypotheses {
		entry, ok := bugByID[hyp]
		if !ok {
			t.Fatalf("oracle_bugs.json carries no entry for %s", hyp)
		}
		for _, caseID := range entry.ProbeCaseIDs {
			c, err := cassette.LoadCase(filepath.Join(root, "corpus", "cases", caseID))
			if err != nil {
				t.Fatalf("LoadCase(%s): %v", caseID, err)
			}
			if c.Expected == nil || len(c.Expected.Candidates) == 0 {
				t.Fatalf("%s carries no committed candidate to resolve a release id from", caseID)
			}
			if len(c.Requests) == 0 {
				t.Fatalf("%s logs no request to resolve a response file from", caseID)
			}
			if _, ok := adjByCase[caseID]; !ok {
				t.Fatalf("adjudications.json carries no row for probe case %s", caseID)
			}
			subjects = append(subjects, defectFreeSubject{
				CaseID:       caseID,
				ReleaseMBID:  c.Expected.Candidates[0].AlbumID,
				ResponsePath: c.Requests[0].Response,
				EvalDate:     c.EvalDate,
				PatternTable: pattern(hyp),
			})
		}
	}
	return subjects
}

// defectFreeRow is one subject's derived figures, exactly as
// derive_defect_free.py prints them. Mapping is the re-solved
// assign_items pairing under the substituted table, item index to
// track index, so a caller can verify the mapping itself did not
// change under the substitution rather than assuming it held.
type defectFreeRow struct {
	CaseID         string         `json:"case_id"`
	Distance       float64        `json:"distance"`
	Recommendation string         `json:"recommendation"`
	Action         string         `json:"action"`
	PatternTable   string         `json:"pattern_table"`
	Mapping        map[string]int `json:"mapping"`
}

// deriveDefectFreeRows runs defectFree over subjects and decodes its
// document, rejecting any key the row type has no field for.
func deriveDefectFreeRows(t *testing.T, opts Options, subjects []defectFreeSubject) []defectFreeRow {
	t.Helper()
	raw, err := defectFree(context.Background(), opts, subjects)
	if err != nil {
		t.Fatalf("defectFree: %v", err)
	}
	var doc struct {
		ShimVersion  string          `json:"shim_version"`
		BeetsVersion string          `json:"beets_version"`
		Rows         []defectFreeRow `json:"rows"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("decode defectFree output: %v", err)
	}
	if doc.ShimVersion == "" || doc.BeetsVersion == "" {
		t.Fatal("defectFree document carries no shim_version or beets_version")
	}
	return doc.Rows
}

// TestDefectFreeReproducesCommittedDistanceBitIdentically is the
// both-ways check's baseline half: run with SD_PATTERNS untouched over
// every string-heuristic subject, and every row's
// distance must equal the case's own committed candidate distance,
// bit-identically. A script that cannot reproduce the committed number
// has not proved its counterfactual half, so the defect-free half below
// is only asserted once this passes.
func TestDefectFreeReproducesCommittedDistanceBitIdentically(t *testing.T) {
	opts := venvOptions(t)
	root, err := harness.RepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}

	subjects := defectFreeSubjects(t, root, func(string) string { return "" })
	rows := deriveDefectFreeRows(t, opts, subjects)
	if len(rows) != 4 {
		t.Fatalf("derived %d baseline rows, want 4", len(rows))
	}

	for _, row := range rows {
		c, err := cassette.LoadCase(filepath.Join(root, "corpus", "cases", row.CaseID))
		if err != nil {
			t.Fatalf("LoadCase(%s): %v", row.CaseID, err)
		}
		want := c.Expected.Candidates[0].Distance
		if row.Distance != want {
			t.Errorf("%s: baseline distance %v, want case.json's committed %v (bit-identical)", row.CaseID, row.Distance, want)
		}
		t.Logf("%s: baseline %v vs committed %v", row.CaseID, row.Distance, want)
	}
}

// TestDefectFreeMatchesTheFirstPopulation requires every derived
// defect-free distance, recommendation, action, and pattern_table to
// equal the block corpus/analysis/adjudications.json commits for that
// row, and reports each pair.
func TestDefectFreeMatchesTheFirstPopulation(t *testing.T) {
	opts := venvOptions(t)
	root, err := harness.RepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}

	subjects := defectFreeSubjects(t, root, func(hyp string) string { return hypothesisPatternTable[hyp] })
	rows := deriveDefectFreeRows(t, opts, subjects)
	if len(rows) != 4 {
		t.Fatalf("derived %d defect-free rows, want 4", len(rows))
	}

	adj, err := analysis.LoadAdjudicationLedger(filepath.Join(root, "corpus", "analysis"))
	if err != nil {
		t.Fatalf("LoadAdjudicationLedger:%v", err)
	}
	byCase := make(map[string]analysis.AdjudicationEntry, len(adj.Entries))
	for _, e := range adj.Entries {
		if e.Subject.CaseID != "" {
			byCase[e.Subject.CaseID] = e
		}
	}

	for _, row := range rows {
		entry, ok := byCase[row.CaseID]
		if !ok || entry.DefectFree == nil {
			t.Fatalf("adjudications.json carries no defect_free block for probe case %s", row.CaseID)
		}
		want := entry.DefectFree
		t.Logf("%s: derived distance %v vs committed %v", row.CaseID, row.Distance, want.Distance)
		if row.Distance != want.Distance {
			t.Errorf("%s: defect-free distance %v, want committed %v (bit-identical)", row.CaseID, row.Distance, want.Distance)
		}
		if row.Recommendation != want.Recommendation {
			t.Errorf("%s: recommendation %q, want committed %q", row.CaseID, row.Recommendation, want.Recommendation)
		}
		if row.Action != want.Action {
			t.Errorf("%s: action %q, want committed %q", row.CaseID, row.Action, want.Action)
		}
		if row.PatternTable != want.PatternTable {
			t.Errorf("%s: pattern_table %q, want committed %q", row.CaseID, row.PatternTable, want.PatternTable)
		}

		// The substitution changes track_title distances, not the
		// solved assignment: verify that rather than assume it, since
		// a mapping change under the substituted table would be a
		// finding, not a formality.
		c, err := cassette.LoadCase(filepath.Join(root, "corpus", "cases", row.CaseID))
		if err != nil {
			t.Fatalf("LoadCase(%s): %v", row.CaseID, err)
		}
		if c.Expected == nil {
			t.Fatalf("%s carries no committed oracle record to compare the re-solved mapping against", row.CaseID)
		}
		gotMapping := make(map[int]int, len(row.Mapping))
		for itemStr, track := range row.Mapping {
			item, err := strconv.Atoi(itemStr)
			if err != nil {
				t.Fatalf("%s: mapping key %q is not an item index: %v", row.CaseID, itemStr, err)
			}
			gotMapping[item] = track
		}
		if len(gotMapping) != len(c.Expected.Assignment) {
			t.Errorf("%s: re-solved mapping %v has %d pairs, want %d matching case.json's committed assignment %v", row.CaseID, gotMapping, len(gotMapping), len(c.Expected.Assignment), c.Expected.Assignment)
		}
		for item, wantTrack := range c.Expected.Assignment {
			gotTrack, ok := gotMapping[item]
			if !ok {
				t.Errorf("%s: re-solved mapping carries no item %d, want track %d (case.json's committed assignment)", row.CaseID, item, wantTrack)
				continue
			}
			if gotTrack != wantTrack {
				t.Errorf("%s: re-solved mapping maps item %d to track %d, want case.json's committed track %d", row.CaseID, item, gotTrack, wantTrack)
			}
		}
	}
}

// TestDefectFreeReDeriveCatchesAPerturbation proves that one
// committed defect_free.distance perturbed by one ULP must make the
// re-derive diff fire, proving the comparison above has teeth rather
// than vacuously passing whatever the shim happens to produce.
func TestDefectFreeReDeriveCatchesAPerturbation(t *testing.T) {
	opts := venvOptions(t)
	root, err := harness.RepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}

	subjects := defectFreeSubjects(t, root, func(hyp string) string { return hypothesisPatternTable[hyp] })
	rows := deriveDefectFreeRows(t, opts, subjects)
	if len(rows) == 0 {
		t.Fatal("derived no rows to compare")
	}
	fresh := rows[0]

	adj, err := analysis.LoadAdjudicationLedger(filepath.Join(root, "corpus", "analysis"))
	if err != nil {
		t.Fatalf("LoadAdjudicationLedger:%v", err)
	}
	var committed float64
	found := false
	for _, e := range adj.Entries {
		if e.Subject.CaseID == fresh.CaseID && e.DefectFree != nil {
			committed = e.DefectFree.Distance
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("adjudications.json carries no defect_free block for %s", fresh.CaseID)
	}
	if fresh.Distance != committed {
		t.Fatalf("fresh derivation (%v) already diverges from the committed distance (%v) before any perturbation", fresh.Distance, committed)
	}

	perturbed := math.Nextafter(committed, committed+1)
	if perturbed == committed {
		t.Fatal("math.Nextafter produced no perturbation; the fixture proves nothing")
	}
	if fresh.Distance == perturbed {
		t.Fatalf("a perturbed committed distance (%v) compared equal to the fresh derivation (%v); the re-derive-and-diff assertion has no teeth", perturbed, fresh.Distance)
	}
}

// TestDefectFreeReDeriveCatchesTheMonkeypatchRemoved proves that, with
// the SD_PATTERNS substitution removed (every subject asks for
// the untouched table, as the both-ways check's baseline half does),
// every derived distance equals its own baseline rather than its
// committed defect-free figure, so the re-derive diff fires on every
// row.
func TestDefectFreeReDeriveCatchesTheMonkeypatchRemoved(t *testing.T) {
	opts := venvOptions(t)
	root, err := harness.RepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}

	subjects := defectFreeSubjects(t, root, func(string) string { return "" })
	rows := deriveDefectFreeRows(t, opts, subjects)
	if len(rows) != 4 {
		t.Fatalf("derived %d rows, want 4", len(rows))
	}

	adj, err := analysis.LoadAdjudicationLedger(filepath.Join(root, "corpus", "analysis"))
	if err != nil {
		t.Fatalf("LoadAdjudicationLedger:%v", err)
	}
	byCase := make(map[string]analysis.AdjudicationEntry, len(adj.Entries))
	for _, e := range adj.Entries {
		if e.Subject.CaseID != "" {
			byCase[e.Subject.CaseID] = e
		}
	}

	diverged := 0
	for _, row := range rows {
		entry, ok := byCase[row.CaseID]
		if !ok || entry.DefectFree == nil {
			t.Fatalf("adjudications.json carries no defect_free block for probe case %s", row.CaseID)
		}
		if row.Distance != entry.DefectFree.Distance {
			diverged++
		}
	}
	if diverged != len(rows) {
		t.Errorf("removing the monkeypatch diverged from the committed defect_free figures on %d of %d rows, want all", diverged, len(rows))
	}
}
