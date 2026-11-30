//go:build oracle

package oracle

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
)

// TestComponentTableReDerivesToItsCommittedTable is the assertion the
// gate cannot make: it re-runs derive_component.py and diffs the result
// against corpus/analysis/components.json. The gate-resident test
// checks that table's schema and coverage only; checking the numbers
// needs beets.
func TestComponentTableReDerivesToItsCommittedTable(t *testing.T) {
	opts := venvOptions(t)
	root, err := harness.RepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}
	path := filepath.Join(root, "corpus", "analysis", "components.json")

	raw, err := componentTable(context.Background(), opts)
	if err != nil {
		t.Fatalf("componentTable: %v", err)
	}
	var derived analysis.ComponentTable
	if err := json.Unmarshal(raw, &derived); err != nil {
		t.Fatalf("decode derived table: %v", err)
	}
	if err := analysis.CheckComponentTable(&derived); err != nil {
		t.Fatalf("the freshly derived table does not satisfy its own schema:\n%v", err)
	}

	checkLedger(t, path, derived, raw)
}
