package volume

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestStatSiblingDirectories(t *testing.T) {
	root := t.TempDir()
	stagingPath := filepath.Join(root, "staging")
	libraryPath := filepath.Join(root, "library")
	for _, p := range []string{stagingPath, libraryPath} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	staging, library := Stat(stagingPath), Stat(libraryPath)

	if staging.Err != nil || library.Err != nil || staging.mountErr != nil || library.mountErr != nil {
		t.Fatalf("Stat errors: %v, %v, %v, %v", staging.Err, library.Err, staging.mountErr, library.mountErr)
	}
	if staging.mountID == 0 || staging.dev == 0 {
		t.Errorf("Stat left the mount unset: %+v", staging)
	}
	if err := Check(staging, library); err != nil {
		t.Errorf("Check over sibling directories = %v, want nil", err)
	}
}

func TestStatResolvesSymlinksForNesting(t *testing.T) {
	root := t.TempDir()
	stagingPath := filepath.Join(root, "staging")
	if err := os.MkdirAll(filepath.Join(stagingPath, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "library")
	if err := os.Symlink(filepath.Join(stagingPath, "inner"), link); err != nil {
		t.Fatal(err)
	}

	if err := Check(Stat(stagingPath), Stat(link)); err == nil {
		t.Fatal("Check = nil for a library root that is a symlink into staging")
	}
}

func TestStatFailures(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Stat(filepath.Join(root, "absent")).Err; !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("absent path: Err = %v, want it to wrap fs.ErrNotExist", err)
	}
	if err := Stat(file).Err; err == nil {
		t.Error("a file: Err = nil, want a refusal")
	}
}
