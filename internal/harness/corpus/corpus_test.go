// Package corpus has no production code of its own; corpus_test.go is
// the gate-resident static consistency check over corpus/cases and
// corpus/manifest.json. It carries no build tag and needs no venv,
// network, or live shim: everything here reads only what is already
// committed, through [cassette.LoadCase] and [cassette.LoadManifest].
package corpus

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// corpusCaseDirs lists every case directory under corpus/cases,
// skipping non-directory entries (there are none today, but a stray
// file should never silently drop out of the check).
func corpusCaseDirs(t *testing.T, root string) []string {
	t.Helper()
	casesRoot := filepath.Join(root, "corpus", "cases")
	entries, err := os.ReadDir(casesRoot)
	if err != nil {
		t.Fatalf("read corpus/cases: %v", err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(casesRoot, e.Name()))
		}
	}
	if len(dirs) == 0 {
		t.Fatal("corpus/cases has no case directories; the smoke corpus is missing")
	}
	return dirs
}

// forEachCase runs fn as a t.Run subtest per corpus case directory
// under root, after loading and validating the case through
// cassette.LoadCase, so every caller below can assume c loaded clean
// instead of repeating the load-and-fail boilerplate.
func forEachCase(t *testing.T, root string, fn func(t *testing.T, id, dir string, c *cassette.Case)) {
	t.Helper()
	for _, dir := range corpusCaseDirs(t, root) {
		id := filepath.Base(dir)
		t.Run(id, func(t *testing.T) {
			c, err := cassette.LoadCase(dir)
			if err != nil {
				t.Fatalf("LoadCase(%s): %v", dir, err)
			}
			fn(t, id, dir, c)
		})
	}
}

// TestEveryCorpusCaseSatisfiesItsClaims reads each case's sibling
// claims.json and checks it against the committed record. A record that
// still re-derives byte-identically can nevertheless have stopped
// exercising the behavior its case exists for; the claims are what
// notice.
func TestEveryCorpusCaseSatisfiesItsClaims(t *testing.T) {
	root := repo
	forEachCase(t, root, func(t *testing.T, id, dir string, c *cassette.Case) {
		if c.Expected == nil {
			t.Fatalf("case %s carries no expected record to check claims against", id)
		}
		claims, err := analysis.LoadClaims(dir)
		if err != nil {
			t.Fatalf("case %s: %v", id, err)
		}
		if err := analysis.CheckClaims(c.Expected, claims); err != nil {
			t.Errorf("case %s:\n%v", id, err)
		}
	})
}

// TestProximityLedgerAcknowledgesEveryFlaggedCase recomputes the
// threshold-proximity flag from every committed record and diffs it
// against corpus/analysis/proximity.json. A flag is not a failure; an
// unacknowledged flag, and a stale acknowledgment, both are.
func TestProximityLedgerAcknowledgesEveryFlaggedCase(t *testing.T) {
	root := repo
	got := make(map[string]analysis.Proximity)
	forEachCase(t, root, func(t *testing.T, id, _ string, c *cassette.Case) {
		if c.Expected == nil {
			t.Fatalf("case %s carries no expected record to flag", id)
		}
		p, err := analysis.Flag(c.Expected)
		if err != nil {
			t.Fatalf("case %s: %v", id, err)
		}
		got[id] = p
	})

	ledger, err := analysis.LoadProximityLedger(filepath.Join(root, "corpus", "analysis", "proximity.json"))
	if err != nil {
		t.Fatalf("load proximity ledger: %v", err)
	}
	if err := analysis.CheckProximityLedger(got, ledger); err != nil {
		t.Error(err)
	}
}

// TestTieLedgerCoversEveryCorpusCase checks the assignment-tie ledger's
// coverage and its dispositions. The measurements themselves are
// derived work (internal/harness/corpus/oracle's derive_ties.py, under `make
// derive`); what the gate can prove is that no case is missing from the
// ledger and no tied case sits there undispositioned.
func TestTieLedgerCoversEveryCorpusCase(t *testing.T) {
	root := repo
	var ids []string
	for _, dir := range corpusCaseDirs(t, root) {
		ids = append(ids, filepath.Base(dir))
	}

	ledger, err := analysis.LoadTieLedger(filepath.Join(root, "corpus", "analysis", "ties.json"))
	if err != nil {
		t.Fatalf("load tie ledger: %v", err)
	}
	if err := analysis.CheckTieLedger(ids, ledger); err != nil {
		t.Error(err)
	}
}

// TestComponentTableIsWellFormed checks corpus/analysis/components.json
// for schema validity, row-id uniqueness, its row-count floor, and its
// per-method coverage. It is deliberately not a conformance check: the
// Go matcher the table's outputs will be compared against arrives at
// rung 3, and re-deriving the table is oracle-tagged work under `make
// derive`.
func TestComponentTableIsWellFormed(t *testing.T) {
	root := repo
	table, err := analysis.LoadComponentTable(filepath.Join(root, "corpus", "analysis", "components.json"))
	if err != nil {
		t.Fatalf("load component table: %v", err)
	}
	if err := analysis.CheckComponentTable(table); err != nil {
		t.Error(err)
	}
}

// TestFileTagLedgerIsWellFormed checks corpus/analysis/file_tags.json:
// every row resolves into a committed case's own applied_fields at the
// row's item index, every row's value keys sit inside the ledger's own
// writable_fields header and never carry a read-only key, and the row
// set is exactly the twelve named analysis.FileTagSubjects. It is
// deliberately not a conformance check: the numbers themselves are
// oracle-tagged work under `make derive`, matching
// TestComponentTableIsWellFormed's own discipline.
func TestFileTagLedgerIsWellFormed(t *testing.T) {
	root := repo
	cases := make(map[string]*cassette.Case)
	forEachCase(t, root, func(t *testing.T, id, _ string, c *cassette.Case) {
		cases[id] = c
	})

	ledger, err := analysis.LoadFileTagLedger(filepath.Join(root, "corpus", "analysis", "file_tags.json"))
	if err != nil {
		t.Fatalf("load file tag ledger: %v", err)
	}
	if err := analysis.CheckFileTagLedger(cases, ledger); err != nil {
		t.Error(err)
	}
}

// TestAlbumInfoLedgerIsWellFormed checks
// corpus/analysis/album_info.json: every row resolves to a committed
// case, the row set is exactly the nineteen named
// analysis.AlbumInfoSubjects, every release lookup in a subject's own
// request log has exactly one row, and a merged block sits on exactly
// the cases named in analysis.AlbumInfoPseudoSubjects. It is
// deliberately not a conformance check: the translated values are
// oracle-tagged work under `make derive`, and grading the Go
// translation against them is internal/harness/corpus/conform's, matching
// TestFileTagLedgerIsWellFormed's own discipline.
func TestAlbumInfoLedgerIsWellFormed(t *testing.T) {
	root := repo
	cases := make(map[string]*cassette.Case)
	forEachCase(t, root, func(t *testing.T, id, _ string, c *cassette.Case) {
		cases[id] = c
	})

	ledger, err := analysis.LoadAlbumInfoLedger(filepath.Join(root, "corpus", "analysis", "album_info.json"))
	if err != nil {
		t.Fatalf("load album info ledger: %v", err)
	}
	if err := analysis.CheckAlbumInfoLedger(cases, ledger); err != nil {
		t.Error(err)
	}
}

// TestAdjudicationsLedgerIsWellFormed checks corpus/analysis/adjudications.json:
// every subject case id resolves to a committed case, every row carries
// a recognized disposition with its required evidence, and only a
// human adjudicator may set anything but pending-adjudication. It is
// deliberately not a coverage check: unlike ties.json and
// proximity.json, adjudications.json is an exception log, carrying a
// row only for a case someone suspects the oracle got wrong.
func TestAdjudicationsLedgerIsWellFormed(t *testing.T) {
	root := repo
	var ids []string
	for _, dir := range corpusCaseDirs(t, root) {
		ids = append(ids, filepath.Base(dir))
	}

	ledger, err := analysis.LoadAdjudicationLedger(filepath.Join(root, "corpus", "analysis", "adjudications.json"))
	if err != nil {
		t.Fatalf("load adjudications ledger: %v", err)
	}
	if err := analysis.CheckAdjudications(ids, ledger); err != nil {
		t.Error(err)
	}
}

// TestOracleBugsLedgerIsWellFormed checks corpus/analysis/oracle_bugs.json
// against both the committed corpus (every probe case id must resolve)
// and the adjudications ledger (every adjudication_refs entry must
// resolve, and a row reproduced "yes" must reference at least one).
func TestOracleBugsLedgerIsWellFormed(t *testing.T) {
	root := repo
	var ids []string
	for _, dir := range corpusCaseDirs(t, root) {
		ids = append(ids, filepath.Base(dir))
	}

	adjLedger, err := analysis.LoadAdjudicationLedger(filepath.Join(root, "corpus", "analysis", "adjudications.json"))
	if err != nil {
		t.Fatalf("load adjudications ledger: %v", err)
	}

	bugs, err := analysis.LoadOracleBugLedger(filepath.Join(root, "corpus", "analysis", "oracle_bugs.json"))
	if err != nil {
		t.Fatalf("load oracle bugs ledger: %v", err)
	}
	if err := analysis.CheckOracleBugs(ids, adjLedger, bugs); err != nil {
		t.Error(err)
	}
}

// TestDefectFreeBlocksAreWellFormed checks the defect_free block
// ruling A / M6 adds to corpus/analysis/adjudications.json: every
// string-heuristic probe case named in corpus/analysis/oracle_bugs.json
// resolves to an adjudication row carrying a well-formed block, and no
// row outside that set carries one. It is deliberately not a
// conformance check: the derived figures themselves are oracle-tagged
// work under `make derive`, matching TestOracleBugsLedgerIsWellFormed's
// own discipline.
func TestDefectFreeBlocksAreWellFormed(t *testing.T) {
	root := repo

	adjLedger, err := analysis.LoadAdjudicationLedger(filepath.Join(root, "corpus", "analysis", "adjudications.json"))
	if err != nil {
		t.Fatalf("load adjudications ledger: %v", err)
	}
	bugs, err := analysis.LoadOracleBugLedger(filepath.Join(root, "corpus", "analysis", "oracle_bugs.json"))
	if err != nil {
		t.Fatalf("load oracle bugs ledger: %v", err)
	}
	if err := analysis.CheckDefectFree(bugs, adjLedger); err != nil {
		t.Error(err)
	}
}
