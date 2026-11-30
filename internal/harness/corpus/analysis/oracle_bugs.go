package analysis

import (
	"errors"
	"fmt"
)

// reproduction records whether a probe case moved the verdict. Unlike
// a disposition, an agent may set it: it is a machine-observable fact.
type reproduction string

const (
	reproducedYes          reproduction = "yes"
	reproducedNo           reproduction = "no"
	reproducedNotAttempted reproduction = "not-attempted"
)

// OracleBugEntry is one row per known-defect hypothesis, not one per
// probe case: a hypothesis may be probed by several cases, or by none.
// A hypothesis that does not reproduce is still a written row.
type OracleBugEntry struct {
	ID               string       `json:"id"`
	BugClass         string       `json:"bug_class"`
	Citation         string       `json:"citation"` // an issue number or a finding id
	ProbeCaseIDs     []string     `json:"probe_case_ids,omitempty"`
	Reproduced       reproduction `json:"reproduced"`
	ReproducedReason string       `json:"reproduced_reason,omitempty"` // required when Reproduced is not-attempted
	AdjudicationRefs []string     `json:"adjudication_refs,omitempty"` // AdjudicationEntry ids the probes produced
	Disposition      Disposition  `json:"disposition"`
	Reason           string       `json:"reason"`
	Adjudicator      string       `json:"adjudicator"`
	Date             string       `json:"date"`
}

// OracleBugLedger is corpus/analysis/oracle_bugs.json: the
// known-oracle-bug hypothesis ledger.
type OracleBugLedger struct {
	Entries []OracleBugEntry `json:"entries"`
}

// LoadOracleBugLedger reads oracle_bugs.json from the analysis
// directory dir.
func LoadOracleBugLedger(dir string) (*OracleBugLedger, error) {
	return load[OracleBugLedger](dir, oracleBugsFile, "oracle bugs")
}

// checkOracleBugLedger proves every row's probe cases and
// adjudication_refs resolve, that a row reproduced "yes" names an
// adjudication row, that the owner-only disposition rule holds, and
// that every probe case of a hypothesis ruled oracle-wrong has an
// adjudication row. Without that last rule such a case would have no
// corrected verdict and would go ungraded at the conformance gate.
func checkOracleBugLedger(caseIDs []string, adj *AdjudicationLedger, l *OracleBugLedger) error {
	known := stringSet(caseIDs)
	adjudicationIDs := make(map[string]bool, len(adj.Entries))
	for _, e := range adj.Entries {
		adjudicationIDs[e.ID] = true
	}
	bySubject := adj.ByCase()

	var errs []error
	seen := make(map[string]bool, len(l.Entries))
	for _, e := range l.Entries {
		if e.ID == "" {
			errs = append(errs, errors.New("oracle bug entry with no id"))
		} else if seen[e.ID] {
			errs = append(errs, fmt.Errorf("oracle bugs: %s: listed twice", e.ID))
		}
		seen[e.ID] = true
		errs = append(errs, checkOracleBugEntry(known, adjudicationIDs, e)...)
		if e.Disposition == DispositionOracleWrong {
			for _, caseID := range e.ProbeCaseIDs {
				if _, ok := bySubject[caseID]; !ok {
					errs = append(errs, fmt.Errorf("oracle bugs: %s: probe case %q: no adjudication row", e.ID, caseID))
				}
			}
		}
	}
	return errors.Join(errs...)
}

func checkOracleBugEntry(known, adjudicationIDs map[string]bool, e OracleBugEntry) []error {
	var errs []error
	prefix := "oracle bugs: " + e.ID

	if e.BugClass == "" {
		errs = append(errs, fmt.Errorf("%s: bug_class: missing", prefix))
	}
	if e.Citation == "" {
		errs = append(errs, fmt.Errorf("%s: citation: missing", prefix))
	}
	for _, id := range e.ProbeCaseIDs {
		if !known[id] {
			errs = append(errs, fmt.Errorf("%s: probe case %q: no such committed case", prefix, id))
		}
	}
	for _, ref := range e.AdjudicationRefs {
		if !adjudicationIDs[ref] {
			errs = append(errs, fmt.Errorf("%s: adjudication_refs: %q: no such adjudication row", prefix, ref))
		}
	}

	switch e.Reproduced {
	case reproducedYes:
		if len(e.AdjudicationRefs) == 0 {
			errs = append(errs, fmt.Errorf("%s: reproduced %q with no adjudication row referenced", prefix, reproducedYes))
		}
	case reproducedNo:
	case reproducedNotAttempted:
		if e.ReproducedReason == "" {
			errs = append(errs, fmt.Errorf("%s: reproduced %q with no reason", prefix, reproducedNotAttempted))
		}
	default:
		errs = append(errs, fmt.Errorf("%s: reproduced: missing or unrecognized (%q)", prefix, e.Reproduced))
	}

	if e.Reason == "" {
		errs = append(errs, fmt.Errorf("%s: reason: missing", prefix))
	}
	if e.Adjudicator == "" {
		errs = append(errs, fmt.Errorf("%s: adjudicator: missing", prefix))
	}
	if e.Date == "" {
		errs = append(errs, fmt.Errorf("%s: date: missing", prefix))
	}

	return append(errs, checkRuling(prefix, e.Disposition, e.Adjudicator)...)
}
