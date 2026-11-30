package analysis

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// proximityEpsilon is the half-width of the band around a
// recommendation boundary that a case has to fall inside to be flagged.
// beets compares the strong threshold with a strict "<" and the medium
// one with "<=" (beets/autotag/match.py, _recommendation), so a case
// this close to a boundary can change verdict under a
// comparison-direction disagreement that no float tolerance absorbs.
const proximityEpsilon = 1e-6

// ProximityStatus is one case's standing against the verdict
// boundaries.
type ProximityStatus string

const (
	// ProximityClear means the record's distances sit clear of every boundary.
	ProximityClear ProximityStatus = "clear"
	// ProximityFlagged means at least one boundary is within proximityEpsilon.
	ProximityFlagged ProximityStatus = "flagged"
	// ProximitySkipped means the record has no candidate to measure. beets'
	// _add_candidate drops a zero-track release, which is how a committed
	// record reaches this state.
	ProximitySkipped ProximityStatus = "skipped"
)

// proximity is one case's recomputed standing against the verdict
// boundaries its own record echoed.
type proximity struct {
	Status     ProximityStatus
	Boundaries []string // threshold keys within proximityEpsilon, sorted; empty unless flagged
}

// ProximityLedger is corpus/analysis/proximity.json: the acknowledgment
// list for every case the flag fires on. A flag is not a failure; an
// unacknowledged flag is.
type ProximityLedger struct {
	Entries []ProximityEntry `json:"entries"`
}

// ProximityEntry acknowledges one flagged or skipped case. Reason is
// the author's written justification and is never optional: an entry
// without one records that a case was noticed, not why it is allowed to
// sit on a boundary.
type ProximityEntry struct {
	CaseID     string          `json:"case_id"`
	Status     ProximityStatus `json:"status"`               // flagged | skipped
	Boundaries []string        `json:"boundaries,omitempty"` // required for a flagged entry, forbidden otherwise
	Reason     string          `json:"reason"`
}

// measureProximity recomputes exp's proximity to the recommendation boundaries the
// record itself echoed. The thresholds come from the record rather than
// from a constant here, so a case derived under a profile that moves
// strong_rec_thresh is measured against the boundary it actually scored
// under. A record carrying no thresholds at all is an error, not a case
// measured against zeros.
func measureProximity(exp *cassette.Outcome) (proximity, error) {
	t := exp.Thresholds
	if t.StrongRecThresh == 0 && t.MediumRecThresh == 0 && t.RecGapThresh == 0 {
		return proximity{}, errors.New("record echoes no thresholds, so its proximity cannot be measured")
	}
	if len(exp.Candidates) == 0 {
		return proximity{Status: ProximitySkipped}, nil
	}

	best := exp.Candidates[0].Distance
	var boundaries []string
	if withinEpsilon(best, t.StrongRecThresh) {
		boundaries = append(boundaries, "strong_rec_thresh")
	}
	if withinEpsilon(best, t.MediumRecThresh) {
		boundaries = append(boundaries, "medium_rec_thresh")
	}
	if len(exp.Candidates) > 1 && withinEpsilon(exp.Candidates[1].Distance-best, t.RecGapThresh) {
		boundaries = append(boundaries, "rec_gap_thresh")
	}
	if boundaries == nil {
		return proximity{Status: ProximityClear}, nil
	}
	return proximity{Status: ProximityFlagged, Boundaries: boundaries}, nil
}

func withinEpsilon(got, want float64) bool {
	return math.Abs(got-want) <= proximityEpsilon
}

// LoadProximityLedger reads proximity.json from the analysis directory
// dir.
func LoadProximityLedger(dir string) (*ProximityLedger, error) {
	return load[ProximityLedger](dir, proximityFile, "proximity ledger")
}

// checkProximityLedger diffs the ledger against got, the flag
// recomputed from every committed record, keyed by case id. It reports
// a case flagged or skipped but not listed, a listed case that is no
// longer either, a listed case whose boundaries have moved, a listed
// case with no written reason, and an entry naming a case the corpus
// does not carry. Every disagreement is reported, not just the first,
// so one gate run names the whole repair.
func checkProximityLedger(got map[string]proximity, l *ProximityLedger) error {
	ids := make([]string, len(l.Entries))
	for i, e := range l.Entries {
		ids[i] = e.CaseID
	}
	errs := checkUnique("proximity ledger", ids)

	listed := make(map[string]ProximityEntry, len(l.Entries))
	for _, e := range l.Entries {
		if _, dup := listed[e.CaseID]; dup {
			continue
		}
		listed[e.CaseID] = e
		if _, known := got[e.CaseID]; !known {
			errs = append(errs, fmt.Errorf("proximity ledger: %s: no such corpus case", e.CaseID))
		}
	}

	for _, id := range slices.Sorted(maps.Keys(got)) {
		p := got[id]
		e, ok := listed[id]
		if p.Status == ProximityClear {
			if ok {
				errs = append(errs, fmt.Errorf("proximity ledger: %s: listed as %q but its record is no longer near any boundary", id, e.Status))
			}
			continue
		}
		if !ok {
			errs = append(errs, fmt.Errorf("proximity ledger: %s: %s (%v) but not listed", id, p.Status, p.Boundaries))
			continue
		}
		if e.Status != p.Status {
			errs = append(errs, fmt.Errorf("proximity ledger: %s: listed as %q, recomputes as %q", id, e.Status, p.Status))
		}
		if !slices.Equal(e.Boundaries, p.Boundaries) {
			errs = append(errs, fmt.Errorf("proximity ledger: %s: listed boundaries %v, recomputed %v", id, e.Boundaries, p.Boundaries))
		}
		if e.Reason == "" {
			errs = append(errs, fmt.Errorf("proximity ledger: %s: listed with no reason", id))
		}
	}

	return errors.Join(errs...)
}
