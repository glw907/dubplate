package matcher

import (
	"fmt"
	"os"
	"testing"

	"github.com/glw907/dubplate/internal/unidecode/unidecodetest"
)

// testTransliterate is the pinned Unidecode table's lookup, which
// TestMain loads before any test runs.
var testTransliterate func(rune) (string, bool)

// testTunables returns DefaultTunables with testTransliterate installed,
// the configuration every scoring test runs under.
func testTunables() Tunables {
	tun := DefaultTunables()
	tun.Transliterate = testTransliterate
	return tun
}

// TestMain installs the pinned transliterator (see package unidecodetest).
func TestMain(m *testing.M) {
	table, err := unidecodetest.TableFromCachedWheel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testTransliterate = table.Lookup
	os.Exit(m.Run())
}
