package conform

import (
	"fmt"
	"os"
	"testing"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/unidecode/unidecodetest"
)

// repo is the module root, which corpus/ resolves against. TestMain sets
// it before any test runs, so the package-level sweeps can read it too.
var repo string

// TestMain resolves the module root and installs the pinned
// transliterator (see package unidecodetest).
func TestMain(m *testing.M) {
	root, err := harness.RepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	repo = root
	table, err := unidecodetest.TableFromCachedWheel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testTransliterate = table.Lookup
	os.Exit(m.Run())
}
