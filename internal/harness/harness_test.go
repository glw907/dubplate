package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoRootFindsTheNearestGoMod(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(deep)

	got, err := RepoRoot()
	if err != nil {
		t.Fatalf("RepoRoot: %v", err)
	}
	// TempDir may sit under a symlinked /tmp, so compare resolved paths.
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if gotResolved, _ := filepath.EvalSymlinks(got); gotResolved != want {
		t.Errorf("RepoRoot() = %q, want %q", got, want)
	}
}

func TestRepoRootFailsWithNoGoModAbove(t *testing.T) {
	// A fresh TempDir has no go.mod, but an ancestor of it might, so the
	// test runs only where the walk reaches / without meeting one.
	dir := t.TempDir()
	for d := filepath.Dir(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			t.Skipf("an ancestor of %s holds go.mod", dir)
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	t.Chdir(dir)

	_, err := RepoRoot()
	start, err2 := filepath.EvalSymlinks(dir)
	if err2 != nil {
		t.Fatal(err2)
	}
	if err == nil || !strings.Contains(err.Error(), "no go.mod above "+start) {
		t.Errorf("RepoRoot() err = %v, want one naming the missing go.mod above %s", err, start)
	}
}
