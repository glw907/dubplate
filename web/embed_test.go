package web

import (
	"io/fs"
	"testing"
)

// TestEmbedsHashedAssetDirectory proves the "all:" embed pattern is in
// force: [io/fs.ReadDir]'s doc states a plain "build" pattern excludes
// files and directories beginning with "_" or ".", which would silently
// drop every file SvelteKit writes under _app/.
func TestEmbedsHashedAssetDirectory(t *testing.T) {
	entries, err := fs.ReadDir(Build, "_app")
	if err != nil {
		t.Fatalf(`fs.ReadDir(Build, "_app"): %v (the "all:" embed pattern may be missing)`, err)
	}
	if len(entries) == 0 {
		t.Fatal(`build/_app holds no entries; run "npm run build" in web/`)
	}
}

// TestPlaceholderCommitted proves build/placeholder.txt is in the
// embedded tree: it keeps a fresh checkout compiling before the first
// `npm run build`, since an embed pattern that matches nothing is a
// compile error.
func TestPlaceholderCommitted(t *testing.T) {
	if _, err := fs.Stat(Build, "placeholder.txt"); err != nil {
		t.Fatalf("build/placeholder.txt: %v", err)
	}
}
