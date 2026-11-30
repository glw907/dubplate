package analysis

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// corpusCases loads every case directory under corpus/cases, keyed by
// id. A case that fails to load fails the test, so every caller can
// assume the map holds only clean loads. The load runs once per test
// binary, so callers must not modify the returned map or its cases.
func corpusCases(t *testing.T) map[string]*cassette.Case {
	t.Helper()
	cases, err := loadCorpusCases()
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

var loadCorpusCases = sync.OnceValues(func() (map[string]*cassette.Case, error) {
	casesRoot := filepath.Join(repo, "corpus", "cases")
	entries, err := os.ReadDir(casesRoot)
	if err != nil {
		return nil, fmt.Errorf("read corpus/cases: %w", err)
	}
	cases := make(map[string]*cassette.Case)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c, err := cassette.LoadCase(filepath.Join(casesRoot, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("LoadCase(%s): %w", e.Name(), err)
		}
		cases[e.Name()] = c
	}
	if len(cases) == 0 {
		return nil, errors.New("corpus/cases has no case directories")
	}
	return cases, nil
})

// corpusCaseIDs returns the committed case ids, sorted.
func corpusCaseIDs(t *testing.T) []string {
	t.Helper()
	ids := make([]string, 0)
	for id := range corpusCases(t) {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// analysisDir is the committed ledger directory.
func analysisDir() string {
	return filepath.Join(repo, "corpus", "analysis")
}

// TestEveryCorpusCaseSatisfiesItsClaims checks each case's claims.json
// against its committed record. A record that still re-derives
// byte-identically can have stopped exercising the behavior its case
// exists for; the claims are what notice.
func TestEveryCorpusCaseSatisfiesItsClaims(t *testing.T) {
	for id, c := range corpusCases(t) {
		if c.Expected == nil {
			t.Errorf("case %s carries no expected record to check claims against", id)
			continue
		}
		claims, err := loadClaims(filepath.Join(repo, "corpus", "cases", id))
		if err != nil {
			t.Errorf("case %s: %v", id, err)
			continue
		}
		if err := checkClaims(c.Expected, claims); err != nil {
			t.Errorf("case %s:\n%v", id, err)
		}
	}
}

// TestProximityLedgerAcknowledgesEveryFlaggedCase recomputes each
// case's boundary proximity and diffs it against proximity.json. A flag
// is not a failure; an unacknowledged flag and a stale acknowledgment
// both are.
func TestProximityLedgerAcknowledgesEveryFlaggedCase(t *testing.T) {
	got := make(map[string]proximity)
	for id, c := range corpusCases(t) {
		if c.Expected == nil {
			t.Fatalf("case %s carries no expected record to measure", id)
		}
		p, err := measureProximity(c.Expected)
		if err != nil {
			t.Fatalf("case %s: %v", id, err)
		}
		got[id] = p
	}
	ledger, err := LoadProximityLedger(analysisDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkProximityLedger(got, ledger); err != nil {
		t.Error(err)
	}
}

// TestTieLedgerCoversEveryCorpusCase checks the tie ledger's coverage
// and dispositions. The measurements are derived under make derive;
// the gate proves no case is missing and no tied case is undispositioned.
func TestTieLedgerCoversEveryCorpusCase(t *testing.T) {
	ledger, err := LoadTieLedger(analysisDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkTieLedger(corpusCaseIDs(t), ledger); err != nil {
		t.Error(err)
	}
}

func TestFileTagLedgerIsWellFormed(t *testing.T) {
	ledger, err := loadFileTagLedger(analysisDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckFileTagLedger(corpusCases(t), ledger); err != nil {
		t.Error(err)
	}
}

func TestAlbumInfoLedgerIsWellFormed(t *testing.T) {
	ledger, err := LoadAlbumInfoLedger(analysisDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckAlbumInfoLedger(corpusCases(t), ledger); err != nil {
		t.Error(err)
	}
}

func TestAdjudicationsLedgerIsWellFormed(t *testing.T) {
	ledger, err := LoadAdjudicationLedger(analysisDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkAdjudicationLedger(corpusCaseIDs(t), ledger); err != nil {
		t.Error(err)
	}
}

// TestOracleBugsLedgerIsWellFormed checks oracle_bugs.json against the
// committed corpus and the adjudication ledger, then the defect_free
// rule that spans both.
func TestOracleBugsLedgerIsWellFormed(t *testing.T) {
	adj, err := LoadAdjudicationLedger(analysisDir())
	if err != nil {
		t.Fatal(err)
	}
	bugs, err := LoadOracleBugLedger(analysisDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkOracleBugLedger(corpusCaseIDs(t), adj, bugs); err != nil {
		t.Error(err)
	}
	if err := checkDefectFree(bugs, adj); err != nil {
		t.Error(err)
	}
}
