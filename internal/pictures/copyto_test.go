package pictures

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// Two stored names, and the bytes the tests plant under them. CopyTo
// reads names and sizes only, so the names need not be the bytes'
// hashes.
const (
	copyNameA = "aa11111111111111111111111111111111111111111111111111111111111111"
	copyNameB = "bb22222222222222222222222222222222222222222222222222222222222222"
)

// plant writes body at path, making its folders.
func plant(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// treeUnder lists every file and folder under dir, relative to it.
func treeUnder(t *testing.T, dir string) []string {
	t.Helper()
	var got []string
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err == nil && path != dir {
			got = append(got, strings.TrimPrefix(path, dir+"/"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCopyTo(t *testing.T) {
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })

	stateDir, to := t.TempDir(), t.TempDir()
	leaf := filepath.Join(stateDir, "pictures")
	plant(t, filepath.Join(leaf, "aa", copyNameA+".jpg"), "picture a")
	plant(t, filepath.Join(leaf, "bb", copyNameB+".jpg"), "picture b")
	for _, foreign := range []string{
		"notes.txt",
		"aa/" + copyNameA + ".jpg.tmp-123",
		"aa/" + copyNameB + ".jpg",
		"aa/" + copyNameA + ".png",
		"aa/" + strings.ToUpper(copyNameA) + ".jpg",
		"aa/aa11.jpg",
		"zz/zz" + copyNameA[2:] + ".jpg",
		"cc/deeper/" + copyNameA + ".jpg",
	} {
		plant(t, filepath.Join(leaf, foreign), "not a stored picture")
	}
	stored := []string{"pictures", "pictures/aa", "pictures/aa/" + copyNameA + ".jpg",
		"pictures/bb", "pictures/bb/" + copyNameB + ".jpg"}

	run := func(wantCopied, wantKept int) {
		t.Helper()
		copied, kept, err := CopyTo(t.Context(), stateDir, to)
		if err != nil {
			t.Fatalf("CopyTo: %v", err)
		}
		if copied != wantCopied || kept != wantKept {
			t.Errorf("CopyTo = %d copied, %d kept, want %d and %d", copied, kept, wantCopied, wantKept)
		}
		if got := treeUnder(t, to); !slices.Equal(got, stored) {
			t.Errorf("target holds %q, want %q", got, stored)
		}
		for name, want := range map[string]string{stored[2]: "picture a", stored[4]: "picture b"} {
			got, err := os.ReadFile(filepath.Join(to, name))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
	}

	run(2, 0)
	for i, want := range []os.FileMode{0o700, 0o700, 0o600, 0o700, 0o600} {
		info, err := os.Stat(filepath.Join(to, stored[i]))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", stored[i], got, want)
		}
	}
	run(0, 2)

	if err := os.WriteFile(filepath.Join(to, stored[2]), []byte("pict"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(1, 1)

	t.Run("no pictures leaf", func(t *testing.T) {
		if _, _, err := CopyTo(t.Context(), t.TempDir(), t.TempDir()); err == nil {
			t.Error("CopyTo from a state directory with no pictures leaf: error = nil, want one")
		}
	})
}

// TestUnfinishedCopies: only what CopyTo writes may stand under a
// target's pictures folder, and only its unfinished files are listed.
func TestUnfinishedCopies(t *testing.T) {
	t.Run("an earlier copy", func(t *testing.T) {
		to := t.TempDir()
		tmp := filepath.Join(to, "pictures", "aa", copyNameA+".jpg.tmp-123")
		plant(t, filepath.Join(to, "pictures", "bb", copyNameB+".jpg"), "kept")
		plant(t, tmp, "unfinished")
		got, err := UnfinishedCopies(to)
		if err != nil {
			t.Fatalf("UnfinishedCopies: %v", err)
		}
		if !slices.Equal(got, []string{tmp}) {
			t.Errorf("UnfinishedCopies = %q, want [%q]", got, tmp)
		}
	})
	t.Run("no pictures folder", func(t *testing.T) {
		got, err := UnfinishedCopies(t.TempDir())
		if err != nil || len(got) != 0 {
			t.Errorf("UnfinishedCopies = %q, %v, want none and no error", got, err)
		}
	})

	for _, foreign := range []string{
		"notes.txt", "zz/x.jpg", "aa/notes.txt", "aa/" + copyNameB + ".jpg", "aa/notes.jpg.tmp-1",
		"aa/" + copyNameA + ".jpg/inner",
	} {
		t.Run(foreign, func(t *testing.T) {
			to := t.TempDir()
			plant(t, filepath.Join(to, "pictures", foreign), "foreign")
			if _, err := UnfinishedCopies(to); err == nil || !strings.Contains(err.Error(), filepath.Join(to, "pictures")) {
				t.Errorf("UnfinishedCopies error = %v, want one naming the entry under %s", err, to)
			}
		})
	}
	for _, link := range []string{"pictures", "pictures/aa", "pictures/aa/" + copyNameA + ".jpg"} {
		t.Run("a link at "+link, func(t *testing.T) {
			to := t.TempDir()
			path := filepath.Join(to, link)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), path); err != nil {
				t.Fatal(err)
			}
			if _, err := UnfinishedCopies(to); err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("UnfinishedCopies error = %v, want one naming %s", err, path)
			}
		})
	}
}
