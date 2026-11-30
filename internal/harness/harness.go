// Package harness locates the repository root that the harness verbs
// and tests resolve committed data against. Below it, the corpus tree
// (internal/harness/corpus/...) grades the engine's matcher against
// beets, and the subsonic tree (internal/harness/subsonic/...) grades
// dubplate's OpenSubsonic API against reference servers.
package harness

import (
	"fmt"
	"os"
	"path/filepath"
)

// RepoRoot walks up from the working directory to the nearest ancestor
// holding go.mod. Committed data (corpus/, the subsonic data tree, the
// derive scripts) resolves against it, so a lookup works the same from
// the repository root (`make derive`, `go run ./cmd/harness`) and from a
// package directory (`go test`).
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("locate repo root: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("locate repo root: no go.mod above %s", dir)
		}
		dir = parent
	}
}
