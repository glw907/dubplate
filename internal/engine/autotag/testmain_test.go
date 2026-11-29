package autotag

import (
	"fmt"
	"os"
	"testing"

	"github.com/glw907/dubplate/internal/unidecode/unidecodetest"
)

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
