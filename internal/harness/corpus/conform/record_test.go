package conform

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/harness/corpus/stub"
)

// gradeCaseVerdict is modeCompat's own verdict grading: it compares one
// case's computed recommendation and action against its own committed
// record, honoring the pending escape (a policy marked pending is never
// compared at all) and refusing to absorb an unadjudicated divergence
// silently. It consults policy.pending rather than policy.gradesVerdict:
// a no-correct-answer hypothesis still has a committed record to
// compare against, and compat measures fidelity to that recorded output
// whether or not a corrected verdict exists. gradesVerdict is
// modeDefault's own escape, consulted by gradeCaseDefault, since a
// no-correct-answer hypothesis has no corrected verdict for modeDefault
// to grade.
func gradeCaseVerdict(caseID string, policy casePolicy, wantRec, wantAction string, gotRec matcher.Recommendation, gotAction matcher.Action, res *caseGradeResult) error {
	if policy.pending {
		return nil
	}
	if gotRec.String() == wantRec && string(gotAction) == wantAction {
		res.verdicts++
		return nil
	}

	// An unadjudicated divergence. The gate refuses it rather than
	// absorbing it silently: a mechanical disagreement is a Go defect
	// until an owner says otherwise. The failure prints the exact row a
	// human pastes into adjudications.json.
	row := analysis.AdjudicationEntry{
		ID:           "adj-" + caseID,
		Subject:      analysis.AdjudicationSubject{CaseID: caseID},
		Suspected:    "TODO",
		Citation:     "TODO",
		ReleaseTruth: "TODO",
		Disposition:  analysis.DispositionPending,
		Reason:       "TODO",
		Adjudicator:  analysis.AgentAdjudicator,
		Date:         "TODO",
	}
	data, err := json.MarshalIndent(row, "", "  ")
	if err != nil {
		return fmt.Errorf("case %s: marshal pending row: %w", caseID, err)
	}
	return fmt.Errorf("case %s: verdict %s/%s does not match record %s/%s, and no adjudication row makes that legal; paste this row into adjudications.json:\n%s",
		caseID, gotRec, gotAction, wantRec, wantAction, data)
}

// checkRequestSet applies the two halves of the request-set rule.
// Misses names a request the flow issued that the case never logged;
// Unused names a logged request the flow never issued, which no miss
// count can see. Both are failures: a run that took a different set
// than pinned beets took took a different flow.
func checkRequestSet(caseID string, srv *stub.Server) []error {
	var errs []error
	for _, m := range srv.Misses() {
		errs = append(errs, fmt.Errorf("case %s: unresolved request %s %s", caseID, m.Method, m.PathQuery))
	}
	for _, req := range srv.Unused() {
		errs = append(errs, fmt.Errorf("case %s: logged request never issued: %s %s", caseID, req.Method, req.PathQuery))
	}
	return errs
}

// checkDefectFree compares case id's default-mode verdict with the
// defect_free block df of its adjudication row: the pattern table
// scored, the top candidate's distance, the recommendation, and the
// action. A distance that matches only within tolerance is recorded in
// res as a near miss.
func checkDefectFree(id string, df *analysis.DefectFree, scored matcher.Compat, sorted []matcher.Candidate, rec matcher.Recommendation, action matcher.Action, res *caseGradeResult) []error {
	var errs []error
	if err := checkPatternTable(id, df.PatternTable, scored); err != nil {
		errs = append(errs, err)
	}
	var dist float64
	if len(sorted) > 0 {
		dist = sorted[0].Dist.Distance()
	}
	if err := compareFloat(id, "defect_free.distance", compareEpsilon, df.Distance, dist, res); err != nil {
		errs = append(errs, err)
	}
	if rec.String() != df.Recommendation {
		errs = append(errs, fmt.Errorf("case %s: default-mode recommendation %s, defect_free record carries %s", id, rec, df.Recommendation))
	}
	if string(action) != df.Action {
		errs = append(errs, fmt.Errorf("case %s: default-mode action %s, defect_free record carries %s", id, action, df.Action))
	}
	return errs
}

// patternTables resolves a defect_free block's pattern_table name, one
// of analysis.LegalPatternTables, to the matcher selection that scores
// under that table. That package cannot import the engine, so this is
// where a name meets its selection.
var patternTables = map[string]matcher.Compat{
	"SDPatternsNoBracketDiscount": {RemixParenthetical: false},
}

// checkPatternTable fails when name resolves to no table, or to a table
// other than the one default-mode grading scored under, since the
// block's figures are then not the ones this run reproduced.
func checkPatternTable(caseID, name string, scored matcher.Compat) error {
	selection, ok := patternTables[name]
	if !ok {
		return fmt.Errorf("case %s: defect_free pattern_table %q names no matcher table", caseID, name)
	}
	if selection != scored {
		return fmt.Errorf("case %s: defect_free pattern_table %q is not the table default-mode grading scored under", caseID, name)
	}
	return nil
}

// gradeCandidates compares the run's candidates against the record's,
// matched in order by (Source, AlbumID) so a reordering reports itself
// rather than cascading into a value mismatch per field.
func gradeCandidates(caseID string, policy casePolicy, want []cassette.Candidate, got []matcher.Candidate, res *caseGradeResult) []error {
	var errs []error
	if policy.expectNoCandidate && len(got) != 0 {
		errs = append(errs, fmt.Errorf("case %s: produced %d candidates; its ledger row records that the record carries none", caseID, len(got)))
	}
	if len(want) != len(got) {
		return append(errs, fmt.Errorf("case %s: produced %d candidates, record carries %d", caseID, len(got), len(want)))
	}

	for k := range want {
		w, g := want[k], got[k]
		if g.Info.DataSource != w.Source || g.Info.AlbumID != w.AlbumID {
			errs = append(errs, fmt.Errorf("case %s: candidate %d is (%s, %s), record carries (%s, %s)",
				caseID, k, g.Info.DataSource, g.Info.AlbumID, w.Source, w.AlbumID))
			continue
		}
		res.candidates++

		if policy.gradesDistance {
			field := fmt.Sprintf("candidates[%d].distance", k)
			if err := compareFloat(caseID, field, policy.compare, w.Distance, g.Dist.Distance(), res); err != nil {
				errs = append(errs, err)
			}
			res.distances++
			errs = append(errs, gradePenalties(caseID, k, policy, w.Penalties, g.Dist, res)...)
		}

		if len(w.Tracks) != len(g.Dist.Tracks) {
			errs = append(errs, fmt.Errorf("case %s: candidate %d: %d per-track distances, record carries %d",
				caseID, k, len(g.Dist.Tracks), len(w.Tracks)))
			continue
		}
		if !policy.gradesDistance {
			continue
		}
		for i, track := range g.Dist.Tracks {
			field := fmt.Sprintf("candidates[%d].tracks[%d]", k, i)
			if err := compareFloat(caseID, field, policy.compare, w.Tracks[i], track.Dist.Distance(), res); err != nil {
				errs = append(errs, err)
			}
		}
		res.trackVectors++
	}
	return errs
}

// gradePenalties compares one candidate's penalty breakdown against the
// record's, which is the added-key view: derive_oracle.py emits
// {key: dist[key] for key in dist._penalties}, so a key added at 0.0 is
// part of what the record reports and grading against the nonzero view
// would drop it.
func gradePenalties(caseID string, k int, policy casePolicy, want map[string]float64, got *matcher.Distance, res *caseGradeResult) []error {
	var errs []error
	perKey := got.PerKey()
	for _, key := range got.AddedKeys() {
		if _, ok := want[key]; !ok {
			errs = append(errs, fmt.Errorf("case %s: candidate %d: penalty key %q is not in the record", caseID, k, key))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		g, ok := perKey[key]
		if !ok {
			errs = append(errs, fmt.Errorf("case %s: candidate %d: penalty key %q missing (record carries %v)", caseID, k, key, want[key]))
			continue
		}
		field := fmt.Sprintf("candidates[%d].penalties[%s]", k, key)
		if err := compareFloat(caseID, field, policy.compare, want[key], g, res); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// gradeAssignment compares the best candidate's solved pairing and its
// two extra lists. The best candidate is Sorted()[0], matching beets
// grading its own best candidate: derive_oracle.py records the top
// element of proposal.candidates.
func gradeAssignment(caseID string, policy casePolicy, exp *cassette.Outcome, got []matcher.Candidate, res *caseGradeResult) []error {
	var errs []error
	if len(got) == 0 {
		if len(exp.ExtraItems) != 0 || len(exp.ExtraTracks) != 0 {
			errs = append(errs, fmt.Errorf("case %s: produced no candidate, record carries %d extra items and %d extra tracks",
				caseID, len(exp.ExtraItems), len(exp.ExtraTracks)))
		}
		return errs
	}
	if !policy.gradesAssignment {
		return errs
	}

	best := got[0].Assignment
	pairs := make(map[int]int, len(best.Pairs))
	for _, p := range best.Pairs {
		pairs[p.Item] = p.Track
	}
	if !maps.Equal(pairs, exp.Assignment) {
		errs = append(errs, fmt.Errorf("case %s: assignment %v, record carries %v", caseID, pairs, exp.Assignment))
	}
	res.assignments++

	if !slices.Equal(best.ExtraItems, exp.ExtraItems) {
		errs = append(errs, fmt.Errorf("case %s: extra items %v, record carries %v", caseID, best.ExtraItems, exp.ExtraItems))
	}
	if !slices.Equal(best.ExtraTracks, exp.ExtraTracks) {
		errs = append(errs, fmt.Errorf("case %s: extra tracks %v, record carries %v", caseID, best.ExtraTracks, exp.ExtraTracks))
	}
	return errs
}

// compareFloat compares one recorded float against the run's own, under
// mode, appending a nearMiss to res for a match that needed the
// tolerance.
func compareFloat(caseID, field string, mode distanceCompare, want, got float64, res *caseGradeResult) error {
	exact, near := withinTolerance(want, got)
	if exact {
		return nil
	}
	if mode == compareEpsilon && near {
		res.nearMisses = append(res.nearMisses, nearMiss{id: caseID, field: field, want: want, got: got})
		return nil
	}
	return fmt.Errorf("case %s: %s: got %.17g, record carries %.17g", caseID, field, got, want)
}
