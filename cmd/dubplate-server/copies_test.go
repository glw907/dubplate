package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestServeRefusesAMissingCopiesLeaf: serve over a state directory with
// no copies leaf that it may not write refuses, naming the leaf, as it
// does for the pictures leaf. Over a writable state directory serve
// creates it. Fixture: the auth, store, and pictures leaves exist, the
// copies leaf does not, and the state directory is then made read-only.
func TestServeRefusesAMissingCopiesLeaf(t *testing.T) {
	environ := serveAuthEnviron(t)
	stateDir := environValue(environ, "DUBPLATE_STATE_DIR")
	requireServeStarts(t, environ)
	if info, err := os.Stat(filepath.Join(stateDir, "copies")); err != nil || !info.IsDir() {
		t.Fatalf("serve over a writable state directory left no copies leaf: %v", err)
	}

	// Root writes through a 0500 directory, so the refusal can't be
	// staged for it.
	if os.Geteuid() == 0 {
		t.Skip("root ignores the read-only state directory")
	}
	environ = serveAuthEnviron(t)
	stateDir = environValue(environ, "DUBPLATE_STATE_DIR")
	for _, leaf := range []string{"auth", "store", "pictures"} {
		if err := os.Mkdir(filepath.Join(stateDir, leaf), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(stateDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stateDir, 0o700) })
	requireServeRefuses(t, environ, filepath.Join(stateDir, "copies"), "does not exist")
}
