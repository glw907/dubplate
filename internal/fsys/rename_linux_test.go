package fsys

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// openDir opens dir for use as a rename's directory handle.
func openDir(t *testing.T, dir string) *os.File {
	t.Helper()
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// TestRenameNoReplace holds the rename admission ends on to its one
// promise: an existing target is never replaced, an empty directory
// included, which rename(2) would replace without a word. Fixture state:
// a source directory holding one file, and beside it, under another
// parent, an empty directory with the target's name.
func TestRenameNoReplace(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(from, "album"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, "album", "01.flac"), []byte("audio"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(to, "album"), 0o750); err != nil {
		t.Fatal(err)
	}
	fromDir, toDir := openDir(t, from), openDir(t, to)

	t.Run("an empty directory as the target", func(t *testing.T) {
		err := RenameNoReplace(fromDir, "album", toDir, "album")
		if !errors.Is(err, fs.ErrExist) {
			t.Fatalf("RenameNoReplace over an empty directory = %v, want an error wrapping fs.ErrExist", err)
		}
		if _, err := os.Stat(filepath.Join(from, "album", "01.flac")); err != nil {
			t.Errorf("the source is not where it was: %v", err)
		}
		entries, err := os.ReadDir(filepath.Join(to, "album"))
		if err != nil || len(entries) != 0 {
			t.Errorf("the target holds %d entries (%v), want it empty and untouched", len(entries), err)
		}
	})

	t.Run("an absent target", func(t *testing.T) {
		if err := RenameNoReplace(fromDir, "album", toDir, "moved"); err != nil {
			t.Fatalf("RenameNoReplace to an absent name: %v", err)
		}
		got, err := os.ReadFile(filepath.Join(to, "moved", "01.flac"))
		if err != nil || string(got) != "audio" {
			t.Errorf("moved file = %q (%v), want audio", got, err)
		}
		if _, err := os.Stat(filepath.Join(from, "album")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the source still exists after the move: %v", err)
		}
	})

	t.Run("a name with a separator", func(t *testing.T) {
		if err := RenameNoReplace(toDir, "moved", fromDir, "a/b"); err == nil {
			t.Error("RenameNoReplace took a name holding a slash, want it refused as no single component")
		}
	})
}
