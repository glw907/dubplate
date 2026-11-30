package analysis

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// tieMargin is the cost margin by which a re-solve that forbids one
// assigned pair must exceed the optimum for that optimum to count as
// unique. It sits three orders of magnitude clear of proximityEpsilon,
// so a tie verdict never turns on the float noise the boundary flag
// watches.
const tieMargin = 1e-9

// TieDisposition is the ruling a tied case carries.
type TieDisposition string

const (
	// TieExcluded keeps the case out of conformance grading.
	TieExcluded TieDisposition = "excluded"
	// TiePinned keeps the case's recorded mapping as the expectation.
	TiePinned TieDisposition = "pinned"
)

// TieStatus says whether a row was measured. The empty value is a
// measured row.
type TieStatus string

// TieSkipped marks a row for a case whose record carries no candidate:
// beets' _add_candidate drops a zero-track release before assignment
// runs, so there is no cost matrix to solve.
const TieSkipped TieStatus = "skipped"

// TieLedger is corpus/analysis/ties.json: one row per corpus case.
// When several assignments share the minimal cost, lapjv picks one and
// a Go solver may pick another with the same assignment cost, yet beets
// rescores the final per-track distances with incl_artist=va. That
// divergence is why a tied case is dispositioned rather than merely
// noticed.
type TieLedger struct {
	Entries []TieEntry `json:"entries"`
}

// TieEntry is one case's uniqueness measurement. The costs are
// recorded, not only the boolean, so a case that becomes tied later
// shows as a moving number rather than a silent flip. OptimalCost is
// the optimum, BestForbiddenCost the cheapest re-solve that forbids one
// of the optimum's own pairs, and Difference their gap.
//
// On a [TieSkipped] row only CaseID, Status, and Reason carry meaning.
type TieEntry struct {
	CaseID            string         `json:"case_id"`
	Status            TieStatus      `json:"status,omitempty"`
	AlbumID           string         `json:"album_id,omitempty"` // the candidate measured, Candidates[0]
	OptimalCost       float64        `json:"optimal_cost"`
	BestForbiddenCost float64        `json:"best_forbidden_cost"`
	Difference        float64        `json:"difference"`
	Unique            bool           `json:"unique"`
	Disposition       TieDisposition `json:"disposition,omitempty"` // required when Unique is false
	Reason            string         `json:"reason,omitempty"`      // required with a Disposition, or on a skipped row

	// Adjudicator names who set Disposition. TieExcluded needs a human
	// adjudicator because exclusion stops grading the case; TiePinned
	// keeps it graded, so an agent may set it.
	Adjudicator string `json:"adjudicator,omitempty"`
}

// LoadTieLedger reads ties.json from the analysis directory dir.
func LoadTieLedger(dir string) (*TieLedger, error) {
	return load[TieLedger](dir, tiesFile, "tie ledger")
}

// checkTieLedger proves the ledger covers caseIDs exactly and that
// every tied case carries a disposition with a reason. It also checks
// each row against itself: the recorded difference must be the two
// recorded costs' gap, and the uniqueness verdict must be that
// difference measured against tieMargin, so a hand-edited row cannot
// claim a uniqueness its own numbers deny.
func checkTieLedger(caseIDs []string, l *TieLedger) error {
	ids := make([]string, len(l.Entries))
	for i, e := range l.Entries {
		ids[i] = e.CaseID
	}
	errs := checkUnique("tie ledger", ids)

	listed := make(map[string]bool, len(l.Entries))
	known := stringSet(caseIDs)

	for _, e := range l.Entries {
		if listed[e.CaseID] {
			continue
		}
		listed[e.CaseID] = true
		if !known[e.CaseID] {
			errs = append(errs, fmt.Errorf("tie ledger: %s: no such corpus case", e.CaseID))
			continue
		}
		errs = append(errs, checkTieEntry(e)...)
	}

	for _, id := range slices.Sorted(slices.Values(caseIDs)) {
		if !listed[id] {
			errs = append(errs, fmt.Errorf("tie ledger: %s: missing; every corpus case is measured, not only the tied ones", id))
		}
	}

	return errors.Join(errs...)
}

func checkTieEntry(e TieEntry) []error {
	if e.Status == TieSkipped {
		return checkSkippedTieEntry(e)
	}

	var errs []error
	if e.AlbumID == "" {
		errs = append(errs, fmt.Errorf("tie ledger: %s: album_id: missing", e.CaseID))
	}
	if gap := e.BestForbiddenCost - e.OptimalCost; math.Abs(gap-e.Difference) > 1e-12 {
		errs = append(errs, fmt.Errorf("tie ledger: %s: difference = %v, but the recorded costs differ by %v", e.CaseID, e.Difference, gap))
	}
	if want := e.Difference > tieMargin; e.Unique != want {
		errs = append(errs, fmt.Errorf("tie ledger: %s: unique = %t, but a difference of %v against a %v margin says %t", e.CaseID, e.Unique, e.Difference, tieMargin, want))
	}
	if e.Unique {
		if e.Disposition != "" {
			errs = append(errs, fmt.Errorf("tie ledger: %s: dispositioned %q, but its optimum is unique", e.CaseID, e.Disposition))
		}
		return errs
	}
	if e.Disposition != TieExcluded && e.Disposition != TiePinned {
		errs = append(errs, fmt.Errorf("tie ledger: %s: tied, so disposition must be %q or %q, got %q", e.CaseID, TieExcluded, TiePinned, e.Disposition))
	}
	if e.Reason == "" {
		errs = append(errs, fmt.Errorf("tie ledger: %s: tied and dispositioned with no reason", e.CaseID))
	}
	if e.Adjudicator == "" {
		errs = append(errs, fmt.Errorf("tie ledger: %s: adjudicator: missing", e.CaseID))
	} else if e.Disposition == TieExcluded && e.Adjudicator == AgentAdjudicator {
		errs = append(errs, fmt.Errorf("tie ledger: %s: excluded by adjudicator %q, but only a human name may exclude a tied case", e.CaseID, e.Adjudicator))
	}
	return errs
}

// checkSkippedTieEntry validates a row for a case whose record carries
// no candidate: it must carry neither an album_id nor a disposition
// (there is nothing to measure, so neither means anything), and it
// must carry a reason in the same slot a tied row's Reason occupies.
func checkSkippedTieEntry(e TieEntry) []error {
	var errs []error
	if e.AlbumID != "" {
		errs = append(errs, fmt.Errorf("tie ledger: %s: skipped, but carries album_id %q; a skipped case measures no candidate", e.CaseID, e.AlbumID))
	}
	if e.Disposition != "" {
		errs = append(errs, fmt.Errorf("tie ledger: %s: skipped, but carries disposition %q; a skipped case is never tied", e.CaseID, e.Disposition))
	}
	if e.Adjudicator != "" {
		errs = append(errs, fmt.Errorf("tie ledger: %s: skipped, but carries adjudicator %q; a skipped case is never dispositioned", e.CaseID, e.Adjudicator))
	}
	if e.Reason == "" {
		errs = append(errs, fmt.Errorf("tie ledger: %s: skipped with no reason", e.CaseID))
	}
	return errs
}

// MergeTieDispositions copies the hand-written fields a derivation
// cannot produce (Disposition, Reason, and Adjudicator) from prior onto
// derived in place, matching by case id. Without it a re-derivation
// erases every ruling. It is untagged so the gate exercises it, though
// its caller sits behind the oracle build tag.
func MergeTieDispositions(derived []TieEntry, prior *TieLedger) {
	byCase := make(map[string]TieEntry, len(prior.Entries))
	for _, e := range prior.Entries {
		byCase[e.CaseID] = e
	}
	for i, e := range derived {
		if p, ok := byCase[e.CaseID]; ok {
			derived[i].Disposition = p.Disposition
			derived[i].Reason = p.Reason
			derived[i].Adjudicator = p.Adjudicator
		}
	}
}
