package analysis

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Disposition is an owner's ruling on an adjudication or oracle-bug row.
type Disposition string

// The dispositions. Pending is legal at every gate this package runs;
// the launch gate refuses it. OracleWrong carries the adjudicated
// correct verdict in CorrectedVerdict. OracleCorrect means the crafted
// case failed to reproduce the suspected defect. NoCorrectAnswer means
// the input material has no correct MusicBrainz entry at all.
const (
	DispositionPending         Disposition = "pending-adjudication"
	DispositionOracleWrong     Disposition = "oracle-wrong"
	DispositionOracleCorrect   Disposition = "oracle-correct"
	DispositionNoCorrectAnswer Disposition = "no-correct-answer"
)

func (d Disposition) valid() bool {
	switch d {
	case DispositionPending, DispositionOracleWrong, DispositionOracleCorrect, DispositionNoCorrectAnswer:
		return true
	}
	return false
}

// AgentAdjudicator is the adjudicator value an agent-authored row must
// carry. Only a human may set a disposition other than
// [DispositionPending], and this literal is how a checker tells an
// agent's row from a human's.
const AgentAdjudicator = "agent"

// AdjudicationSubject is the join key a row's evidence is read against:
// the id of a corpus case. The nesting preserves the ledger file's
// format.
type AdjudicationSubject struct {
	CaseID string `json:"case_id"`
}

// AdjudicationEntry is one divergence row: a corpus case whose derived
// verdict is suspected wrong against release truth. The oracle's own
// record is never re-transcribed here; Subject is the reference back to
// it.
type AdjudicationEntry struct {
	ID               string              `json:"id"`
	Subject          AdjudicationSubject `json:"subject"`
	Suspected        string              `json:"suspected"`     // what is wrong and why, in prose
	Citation         string              `json:"citation"`      // an issue number or a finding id
	ReleaseTruth     string              `json:"release_truth"` // the correct verdict, or a statement that none exists
	Disposition      Disposition         `json:"disposition"`
	CorrectedVerdict string              `json:"corrected_verdict,omitempty"` // required when Disposition is DispositionOracleWrong
	Reason           string              `json:"reason"`
	Adjudicator      string              `json:"adjudicator"`
	Date             string              `json:"date"`

	// DefectFree is the distance the case scores once the named defect
	// is removed, derived through pinned beets with one SD_PATTERNS
	// substitution. It is the expectation an oracle-wrong case is graded
	// against once its hypothesis's compat switch defaults off. It is a
	// pointer because omitempty does not omit a struct value.
	DefectFree *DefectFree `json:"defect_free,omitempty"`

	// AppliedField is a writer-conformance divergence. The tag writer's
	// conformance test under internal/engine/tagio stages it, it is
	// copied by hand into this ledger, and it blocks the launch gate
	// while its disposition stays pending.
	AppliedField *AppliedField `json:"applied_field,omitempty"`
}

// DefectFree is the derived-distance block attached to an
// oracle-wrong adjudication row. See [AdjudicationEntry.DefectFree].
type DefectFree struct {
	Distance       float64 `json:"distance"`
	Recommendation string  `json:"recommendation"`
	Action         string  `json:"action"`
	PatternTable   string  `json:"pattern_table"`
}

// AppliedField is one item's one field, disagreeing between the
// file-tags ledger row and tagio's write-then-read-back projection at
// Commit. LedgerValue and ReadBackValue are rendered text (a JSON
// literal or the absent sentinel), never decoded: this package only
// proves the row is well-formed. See [AdjudicationEntry.AppliedField].
type AppliedField struct {
	ItemIndex     int    `json:"item_index"`
	Field         string `json:"field"`
	LedgerValue   string `json:"ledger_value"`
	ReadBackValue string `json:"read_back_value"`
	Commit        string `json:"commit"`
}

// StringHeuristicHypotheses names the oracle-bug hypotheses whose
// defect lies in SD_PATTERNS, the only ones a pattern-table swap can
// correct.
var StringHeuristicHypotheses = []string{"bug-remix-parenthetical"}

// LegalPatternTables is the set of values [DefectFree.PatternTable] may
// carry. The conform package checks each name against the matcher table
// it stands for, which this package must not import.
var LegalPatternTables = []string{"SDPatternsNoBracketDiscount"}

// AdjudicationLedger is corpus/analysis/adjudications.json, an
// exception log: it carries a row only for a case someone suspects the
// oracle got wrong.
type AdjudicationLedger struct {
	Entries []AdjudicationEntry `json:"entries"`
}

// ByCase indexes the ledger's rows by case id. A row with no case id is
// left out.
func (l *AdjudicationLedger) ByCase() map[string]AdjudicationEntry {
	rows := make(map[string]AdjudicationEntry, len(l.Entries))
	for _, e := range l.Entries {
		if e.Subject.CaseID != "" {
			rows[e.Subject.CaseID] = e
		}
	}
	return rows
}

// LoadAdjudicationLedger reads adjudications.json from the analysis
// directory dir.
func LoadAdjudicationLedger(dir string) (*AdjudicationLedger, error) {
	return load[AdjudicationLedger](dir, adjudicationsFile, "adjudications")
}

// checkAdjudicationLedger proves every row is internally consistent and
// resolves to a committed corpus case.
func checkAdjudicationLedger(caseIDs []string, l *AdjudicationLedger) error {
	known := stringSet(caseIDs)

	var errs []error
	seen := make(map[string]bool, len(l.Entries))
	for _, e := range l.Entries {
		if e.ID == "" {
			errs = append(errs, errors.New("adjudication entry with no id"))
		} else if seen[e.ID] {
			errs = append(errs, fmt.Errorf("adjudications: %s: listed twice", e.ID))
		}
		seen[e.ID] = true
		errs = append(errs, checkAdjudicationEntry(known, e)...)
	}
	return errors.Join(errs...)
}

func checkAdjudicationEntry(known map[string]bool, e AdjudicationEntry) []error {
	var errs []error
	prefix := "adjudications: " + e.ID

	switch {
	case e.Subject.CaseID == "":
		errs = append(errs, fmt.Errorf("%s: subject: case_id missing", prefix))
	case !known[e.Subject.CaseID]:
		errs = append(errs, fmt.Errorf("%s: subject case_id %q: no such committed case", prefix, e.Subject.CaseID))
	}

	for _, f := range []struct{ name, value string }{
		{"suspected", e.Suspected},
		{"release_truth", e.ReleaseTruth},
		{"reason", e.Reason},
		{"adjudicator", e.Adjudicator},
		{"date", e.Date},
	} {
		if f.value == "" {
			errs = append(errs, fmt.Errorf("%s: %s: missing", prefix, f.name))
		}
	}

	ruling := checkRuling(prefix, e.Disposition, e.Adjudicator)
	errs = append(errs, ruling...)
	if !e.Disposition.valid() {
		return errs
	}
	if e.Disposition == DispositionOracleWrong && e.CorrectedVerdict == "" {
		errs = append(errs, fmt.Errorf("%s: disposition %q needs a corrected_verdict", prefix, DispositionOracleWrong))
	}

	if a := e.AppliedField; a != nil {
		if a.Field == "" {
			errs = append(errs, fmt.Errorf("%s: applied_field: field: missing", prefix))
		}
		if a.Commit == "" {
			errs = append(errs, fmt.Errorf("%s: applied_field: commit: missing", prefix))
		}
	}

	if d := e.DefectFree; d != nil {
		if e.Disposition != DispositionOracleWrong {
			errs = append(errs, fmt.Errorf("%s: defect_free block on a row whose disposition is %q, not %q", prefix, e.Disposition, DispositionOracleWrong))
		}
		if d.Recommendation == "" {
			errs = append(errs, fmt.Errorf("%s: defect_free: recommendation: missing", prefix))
		}
		if d.Action == "" {
			errs = append(errs, fmt.Errorf("%s: defect_free: action: missing", prefix))
		}
		if d.PatternTable == "" {
			errs = append(errs, fmt.Errorf("%s: defect_free: pattern_table: missing", prefix))
		}
		if d.Distance < 0 || d.Distance > 1 {
			errs = append(errs, fmt.Errorf("%s: defect_free: distance %v outside [0, 1]", prefix, d.Distance))
		}
	}
	return errs
}

// checkRuling holds the rule the adjudication and oracle-bug ledgers
// share: a disposition must be one of the four, and only a human
// adjudicator may set one other than pending.
func checkRuling(prefix string, d Disposition, adjudicator string) []error {
	if !d.valid() {
		return []error{fmt.Errorf("%s: disposition: missing or unrecognized (%q)", prefix, d)}
	}
	if d != DispositionPending && adjudicator == AgentAdjudicator {
		return []error{fmt.Errorf("%s: disposition %q set by adjudicator %q, but only a human name may set anything but %q", prefix, d, adjudicator, DispositionPending)}
	}
	return nil
}

// checkDefectFree proves the rule across the two ledgers that the
// per-row checker cannot see. Every probe case of a
// [StringHeuristicHypotheses] hypothesis ruled oracle-wrong resolves to
// an adjudication row carrying a defect_free block, and the block's
// recommendation and action appear verbatim in the row's
// corrected_verdict. A defect_free block on any other row is refused,
// so a fabricated block on an unrelated oracle-wrong row cannot pass.
func checkDefectFree(bugs *OracleBugLedger, adj *AdjudicationLedger) error {
	byID := make(map[string]OracleBugEntry, len(bugs.Entries))
	for _, e := range bugs.Entries {
		byID[e.ID] = e
	}

	rows := adj.ByCase()

	var errs []error
	probeCases := make(map[string]bool)
	for _, hyp := range StringHeuristicHypotheses {
		entry, ok := byID[hyp]
		if !ok {
			errs = append(errs, fmt.Errorf("defect_free: hypothesis %q: no such oracle bug entry", hyp))
			continue
		}
		if entry.Disposition != DispositionOracleWrong {
			continue
		}
		for _, caseID := range entry.ProbeCaseIDs {
			probeCases[caseID] = true
			row, ok := rows[caseID]
			if !ok {
				errs = append(errs, fmt.Errorf("defect_free: probe case %q (%s): no adjudication row", caseID, hyp))
				continue
			}
			if row.DefectFree == nil {
				errs = append(errs, fmt.Errorf("defect_free: probe case %q (%s): adjudication row %s carries no defect_free block", caseID, hyp, row.ID))
				continue
			}
			block := row.DefectFree
			if !slices.Contains(LegalPatternTables, block.PatternTable) {
				errs = append(errs, fmt.Errorf("defect_free: %s: pattern_table %q is not a legal value (%s)", row.ID, block.PatternTable, strings.Join(LegalPatternTables, ", ")))
			}
			if !strings.Contains(row.CorrectedVerdict, block.Recommendation) {
				errs = append(errs, fmt.Errorf("defect_free: %s: recommendation %q does not appear verbatim in corrected_verdict %q", row.ID, block.Recommendation, row.CorrectedVerdict))
			}
			if !strings.Contains(row.CorrectedVerdict, block.Action) {
				errs = append(errs, fmt.Errorf("defect_free: %s: action %q does not appear verbatim in corrected_verdict %q", row.ID, block.Action, row.CorrectedVerdict))
			}
		}
	}

	for _, e := range adj.Entries {
		if e.DefectFree == nil {
			continue
		}
		if !probeCases[e.Subject.CaseID] {
			errs = append(errs, fmt.Errorf("defect_free: %s: carries a defect_free block, but its case %q is not a probe of a StringHeuristicHypotheses hypothesis", e.ID, e.Subject.CaseID))
		}
	}

	return errors.Join(errs...)
}
