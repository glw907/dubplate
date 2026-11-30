// Package harness locates the repository root that the harness verbs
// and tests resolve committed data against.
package harness

import (
	"fmt"
	"os"
	"path/filepath"
)

// RepoRoot returns the nearest ancestor of the working directory that
// holds go.mod, so a path resolves the same from the module root and
// from a package directory under go test.
func RepoRoot() (string, error) {
	start, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("locate repo root: %w", err)
	}
	for dir := start; ; {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("locate repo root: no go.mod above %s", start)
		}
		dir = parent
	}
}
