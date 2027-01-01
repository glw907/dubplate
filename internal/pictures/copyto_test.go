package pictures

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// Two stored pictures. Each name is its bytes' SHA-256.
const (
	copyNameA = "aa994c8875fd06e6278abd078f643009686f99fab326dbc6b1eb801a10c60047"
	copyBodyA = "picture 1102"
	copyNameB = "bb0f7d202626d8ef203f3877cd3d165d16af35c5b7b1442a59c0dfc50fbcc1c5"
	copyBodyB = "picture 575"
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
	plant(t, filepath.Join(leaf, "aa", copyNameA+".jpg"), copyBodyA)
	plant(t, filepath.Join(leaf, "bb", copyNameB+".jpg"), copyBodyB)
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

	listed := []string{copyNameA, copyNameB}

	run := func(wantCopied, wantKept int) {
		t.Helper()
		got, err := CopyTo(t.Context(), stateDir, to, listed)
		if err != nil {
			t.Fatalf("CopyTo: %v", err)
		}
		if want := (CopyReport{Copied: wantCopied, Kept: wantKept}); !reflect.DeepEqual(got, want) {
			t.Errorf("CopyTo = %+v, want %+v", got, want)
		}
		if got := treeUnder(t, to); !slices.Equal(got, stored) {
			t.Errorf("target holds %q, want %q", got, stored)
		}
		for name, want := range map[string]string{stored[2]: copyBodyA, stored[4]: copyBodyB} {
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

	t.Run("a damaged source", func(t *testing.T) {
		source := filepath.Join(stateDir, stored[2])
		for _, body := range []string{"", copyBodyA + " and more"} {
			if err := os.WriteFile(source, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			report, err := CopyTo(t.Context(), stateDir, to, listed)
			if err != nil {
				t.Fatalf("CopyTo from a source of %d bytes: %v", len(body), err)
			}
			if want := (CopyReport{Kept: 1, Damaged: []string{source}}); !reflect.DeepEqual(report, want) {
				t.Errorf("CopyTo from a source of %d bytes = %+v, want %+v", len(body), report, want)
			}
			got, err := os.ReadFile(filepath.Join(to, stored[2]))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != copyBodyA {
				t.Errorf("the good copy now holds %q, want %q", got, copyBodyA)
			}
			if got := treeUnder(t, to); !slices.Equal(got, stored) {
				t.Errorf("target holds %q, want %q", got, stored)
			}
		}
	})

	t.Run("no pictures leaf", func(t *testing.T) {
		stateDir := t.TempDir()
		got, err := CopyTo(t.Context(), stateDir, t.TempDir(), listed)
		if err != nil {
			t.Fatalf("CopyTo: %v", err)
		}
		want := CopyReport{Missing: []string{filepath.Join(stateDir, stored[2]), filepath.Join(stateDir, stored[4])}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("CopyTo = %+v, want %+v", got, want)
		}
	})

	t.Run("a listed picture stored as a link", func(t *testing.T) {
		stateDir := t.TempDir()
		link := filepath.Join(stateDir, stored[2])
		plant(t, filepath.Join(stateDir, stored[4]), copyBodyB)
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(to, stored[2]), link); err != nil {
			t.Fatal(err)
		}
		got, err := CopyTo(t.Context(), stateDir, t.TempDir(), listed)
		if err != nil {
			t.Fatalf("CopyTo: %v", err)
		}
		if want := (CopyReport{Copied: 1, Missing: []string{link}}); !reflect.DeepEqual(got, want) {
			t.Errorf("CopyTo = %+v, want %+v", got, want)
		}
	})

	// A read of a process's own memory at address 0 fails with EIO, as a
	// read of a bad sector does.
	t.Run("a source the disk can't read", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "aa", copyNameA+".jpg")
		plant(t, path, copyBodyA)
		wrote, err := copyPicture(os.DirFS("/proc/self"), "mem", path)
		if wrote || !errors.Is(err, errStoredDamaged) {
			t.Errorf("copyPicture = %v, %v, want false and errStoredDamaged", wrote, err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != copyBodyA {
			t.Errorf("the good copy now holds %q, want %q", got, copyBodyA)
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
