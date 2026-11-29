package synth

import (
	"fmt"
	"os"
	"testing"

	"github.com/glw907/dubplate/internal/harness"
)

// repo is the module root, which corpus/ resolves against. TestMain sets
// it before any test runs, the oracle-tagged ones included.
var repo string

// TestMain resolves the module root once for the package's tests.
func TestMain(m *testing.M) {
	root, err := harness.RepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	repo = root
	os.Exit(m.Run())
}
