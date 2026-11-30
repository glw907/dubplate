package conform

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
)

// ledgers is the analysis ledgers a sweep resolves every case's grading
// policy from, with the adjudication rows indexed by case once.
type ledgers struct {
	ties      *analysis.TieLedger
	prox      *analysis.ProximityLedger
	adj       *analysis.AdjudicationLedger
	bugs      *analysis.OracleBugLedger
	adjByCase map[string]analysis.AdjudicationEntry
}

// newLedgers bundles the four ledgers and builds the by-case index. A
// caller that edits adj afterward builds a new bundle, since the index
// does not follow the edit.
func newLedgers(ties *analysis.TieLedger, prox *analysis.ProximityLedger,
	adj *analysis.AdjudicationLedger, bugs *analysis.OracleBugLedger) ledgers {
	return ledgers{ties: ties, prox: prox, adj: adj, bugs: bugs, adjByCase: adj.ByCase()}
}

func loadLedgers(root string) (ledgers, error) {
	dir := filepath.Join(root, "corpus", "analysis")
	ties, err := analysis.LoadTieLedger(dir)
	if err != nil {
		return ledgers{}, err
	}
	prox, err := analysis.LoadProximityLedger(dir)
	if err != nil {
		return ledgers{}, err
	}
	adj, err := analysis.LoadAdjudicationLedger(dir)
	if err != nil {
		return ledgers{}, err
	}
	bugs, err := analysis.LoadOracleBugLedger(dir)
	if err != nil {
		return ledgers{}, err
	}
	return newLedgers(ties, prox, adj, bugs), nil
}

// distanceCompare names how one case's distances are compared, which is
// what corpus/analysis/proximity.json's own row decides.
type distanceCompare int

const (
	// compareEpsilon compares at nearMissTolerance and reports a match
	// that is not bit-identical as a near miss.
	compareEpsilon distanceCompare = iota
	// compareBitIdentical admits no tolerance at all, because a flagged
	// case sits on a comparison boundary where an epsilon can change the
	// verdict.
	compareBitIdentical
)

// verdictSource names where a case's expected verdict comes from.
type verdictSource int

const (
	// verdictFromRecord is the case's own Expected.Recommendation and
	// Expected.Action.
	verdictFromRecord verdictSource = iota
	// verdictFromAdjudication is the corrected verdict on the case's own
	// adjudications.json row, resolved by subject.case_id, used once its
	// hypothesis's compat switch is off.
	verdictFromAdjudication
)

// A casePolicy is how one case is graded, joined from the analysis
// ledgers. It is the Go form of the grading disposition table, and
// every field exists because one row of that table asks for it.
//
// compat is the whole per-class selection rather than one bool, because
// a switch is per defect class and cannot be half on: a second
// expressible class must not be rendered on because its neighbor is. It
// is dormant while oracle_bugs.json carries no pending row.
type casePolicy struct {
	compare           distanceCompare
	gradesAssignment  bool
	gradesDistance    bool
	gradesVerdict     bool
	expectNoCandidate bool
	compat            matcher.Compat
	excluded          bool
	pending           bool
	verdictFrom       verdictSource
}

// skipDistances stops grading the assignment and every distance, which
// a skipped or excluded ledger row asks for.
func (p *casePolicy) skipDistances() {
	p.gradesAssignment = false
	p.gradesDistance = false
}

// policy joins the ledgers by case id and returns how the case is
// graded. It is the single place the disposition table lives, so a row
// of that table has exactly one implementation and one fixture.
//
// The hypothesis row decides behavior and the case row supplies the
// expectation. So a hypothesis at pending-adjudication turns its class's
// compat switch on whatever the case row says, and a corrected verdict
// is taken only where the hypothesis is ruled oracle-wrong AND the
// case's own row carries that ruling.
func (l ledgers) policy(caseID string) casePolicy {
	p := casePolicy{
		compare:          compareEpsilon,
		gradesAssignment: true,
		gradesDistance:   true,
		gradesVerdict:    true,
		verdictFrom:      verdictFromRecord,
	}

	for _, e := range l.prox.Entries {
		if e.CaseID != caseID {
			continue
		}
		switch e.Status {
		case analysis.ProximityFlagged:
			p.compare = compareBitIdentical
		case analysis.ProximitySkipped:
			p.skipDistances()
			p.expectNoCandidate = true
		}
	}

	for _, e := range l.ties.Entries {
		if e.CaseID != caseID {
			continue
		}
		if e.Status == analysis.TieSkipped {
			p.skipDistances()
			p.expectNoCandidate = true
		}
		if e.Disposition == analysis.TieExcluded {
			p.skipDistances()
			p.excluded = true
		}
	}

	row, hasRow := l.adjByCase[caseID]
	for _, e := range l.bugs.Entries {
		if !slices.Contains(e.ProbeCaseIDs, caseID) {
			continue
		}
		switch e.Disposition {
		case analysis.DispositionPending:
			p.compat = widenCompat(p.compat, e.ID)
		case analysis.DispositionNoCorrectAnswer:
			// No correct answer means no corrected verdict to grade
			// against, so the defect stays reproduced and the verdict
			// goes ungraded. The distances are still graded, at the
			// comparison the case's own proximity row set above.
			p.compat = widenCompat(p.compat, e.ID)
			p.gradesVerdict = false
		case analysis.DispositionOracleWrong:
			if hasRow && row.Disposition == analysis.DispositionOracleWrong {
				p.verdictFrom = verdictFromAdjudication
			}
		}
	}

	if hasRow {
		switch row.Disposition {
		case analysis.DispositionNoCorrectAnswer:
			p.gradesVerdict = false
		case analysis.DispositionPending:
			p.gradesVerdict = false
			p.pending = true
		}
	}

	return p
}

// compatClasses pairs each oracle_bugs.json hypothesis whose defect a
// compat switch can express with that switch. Every place a hypothesis
// id meets a switch ranges over this table, so a new class is one row
// and cannot be half wired. A hypothesis missing here widens nothing,
// because the Go matcher has no fix to switch.
var compatClasses = []struct {
	hypothesisID string
	on           func(*matcher.Compat) *bool
}{
	{"bug-remix-parenthetical", func(c *matcher.Compat) *bool { return &c.RemixParenthetical }},
}

// widenCompat turns on the defect class hypothesisID names, leaving
// every other class as it was.
func widenCompat(c matcher.Compat, hypothesisID string) matcher.Compat {
	for _, cls := range compatClasses {
		if cls.hypothesisID == hypothesisID {
			*cls.on(&c) = true
		}
	}
	return c
}

// widen turns on in base every class that by has on.
func widen(base, by matcher.Compat) matcher.Compat {
	for _, cls := range compatClasses {
		if *cls.on(&by) {
			*cls.on(&base) = true
		}
	}
	return base
}

// checkCompatLedger proves matcher.CorrectedCompat's literal still
// agrees with corpus/analysis/oracle_bugs.json's own dispositions. The
// engine never reads corpus/, so this is the only place the two can be
// compared, and a disagreement is a hard failure rather than a pending
// row: a disposition is an owner decision, never one to absorb.
func checkCompatLedger(root string) error {
	bugs, err := analysis.LoadOracleBugLedger(filepath.Join(root, "corpus", "analysis"))
	if err != nil {
		return err
	}
	byID := make(map[string]analysis.OracleBugEntry, len(bugs.Entries))
	for _, e := range bugs.Entries {
		byID[e.ID] = e
	}

	corrected := matcher.CorrectedCompat()
	var errs []error
	for _, cls := range compatClasses {
		e, ok := byID[cls.hypothesisID]
		if !ok {
			errs = append(errs, fmt.Errorf("oracle_bugs.json: no entry %q", cls.hypothesisID))
			continue
		}
		switchOn := *cls.on(&corrected)
		reproducesDefect := e.Disposition != analysis.DispositionOracleWrong
		if switchOn != reproducesDefect {
			errs = append(errs, fmt.Errorf("matcher.CorrectedCompat: %s: switch is %v, but oracle_bugs.json disposition %q implies %v",
				cls.hypothesisID, switchOn, e.Disposition, reproducesDefect))
		}
	}
	return errors.Join(errs...)
}
