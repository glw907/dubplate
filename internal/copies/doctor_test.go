package copies

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestCopiesStatus counts three tracks: one with every copy, one marked
// failed, and one with a single copy and no mark, which still waits.
// A leaf that does not exist is named without failing the row.
func TestCopiesStatus(t *testing.T) {
	leaf := t.TempDir()
	done, broken, partial := bytes.Repeat([]byte{0xaa}, 16), bytes.Repeat([]byte{0xbb}, 16), bytes.Repeat([]byte{0xcc}, 16)
	write := func(key []byte, name string) {
		t.Helper()
		dir := keyDir(leaf, key)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range rungs {
		write(done, r.file())
	}
	write(broken, failedMarker)
	write(partial, "128.ogg")

	status, failed := copiesStatus(leaf, [][]byte{done, broken, partial}, copyCapRoomy)
	if want := "3 tracks: 1 without copies, 1 failed"; status != want || failed {
		t.Errorf("copiesStatus = %q, %v; want %q, false", status, failed, want)
	}

	missing := filepath.Join(t.TempDir(), "copies")
	status, failed = copiesStatus(missing, [][]byte{done}, copyCapRoomy)
	if want := "1 tracks; " + missing + " absent; deployment or serve creates it"; status != want || failed {
		t.Errorf("copiesStatus over no leaf = %q, %v; want %q, false", status, failed, want)
	}
}
