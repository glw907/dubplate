package cassette

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// corpusCasesDir is the committed corpus, relative to this package.
var corpusCasesDir = filepath.Join("..", "..", "..", "..", "corpus", "cases")

// TestEveryCorpusCaseLoadsClean proves LoadCase accepts every committed
// case as-is, so every consumer (capture, freeze, derive, conform) can
// load it. A case that fails here also names the case.json path.
func TestEveryCorpusCaseLoadsClean(t *testing.T) {
	entries, err := os.ReadDir(corpusCasesDir)
	if err != nil {
		t.Fatalf("read corpus/cases: %v", err)
	}
	loaded := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(corpusCasesDir, e.Name())
		t.Run(e.Name(), func(t *testing.T) {
			c, err := LoadCase(dir)
			if err != nil {
				t.Fatal(err)
			}
			if c.ID != e.Name() {
				t.Errorf("case.json id = %q, want %q (directory name)", c.ID, e.Name())
			}
			if c.Expected == nil {
				t.Errorf("case %s carries no expected record; it was never derived", c.ID)
			}
			checkRoundTrip(t, dir, c)
		})
		loaded++
	}
	if loaded == 0 {
		t.Fatal("corpus/cases has no case directories")
	}
}

// checkRoundTrip proves the current schema moves no committed byte:
// SaveCase re-encodes c to bytes identical to dir's case.json. It is
// the offline migration proof for a schema change, in place of a full
// re-derivation.
func checkRoundTrip(t *testing.T, dir string, c *Case) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join(dir, caseFileName))
	if err != nil {
		t.Fatalf("read case.json: %v", err)
	}
	out := t.TempDir()
	if err := SaveCase(out, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(out, caseFileName))
	if err != nil {
		t.Fatalf("read round-tripped case.json: %v", err)
	}
	if bytes.Equal(want, got) {
		return
	}
	// Report the first differing offset: an equal-length re-encode drift
	// is the likely failure, and a length delta would print 0 for it.
	at := 0
	for at < len(want) && at < len(got) && want[at] == got[at] {
		at++
	}
	t.Errorf("round-trip through the current schema first differs at byte %d (want %d bytes, got %d)\n want ...%q...\n  got ...%q...",
		at, len(want), len(got), byteWindow(want, at), byteWindow(got, at))
}

// byteWindow is the twenty bytes either side of at, clamped to b.
func byteWindow(b []byte, at int) []byte {
	lo := max(0, min(at-20, len(b)))
	return b[lo:min(len(b), at+20)]
}
