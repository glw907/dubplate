package main

import (
	"path/filepath"

	"github.com/glw907/dubplate/internal/harness"
)

// subsonicPaths are the committed streamer-harness files the subsonic
// verbs read and write by default.
type subsonicPaths struct {
	manifest, digests, ledger, assignment, openAPI, sessions, seedSpec, seedSession string
}

// defaultSubsonicPaths locates the committed streamer-harness data under
// the repository root.
func defaultSubsonicPaths() (subsonicPaths, error) {
	root, err := harness.RepoRoot()
	if err != nil {
		return subsonicPaths{}, err
	}
	data := filepath.Join(root, "internal", "harness", "subsonic", "data")
	sessions := filepath.Join(data, "sessions")
	return subsonicPaths{
		manifest:    filepath.Join(data, "fixture", "manifest.json"),
		digests:     filepath.Join(data, "oracles.json"),
		ledger:      filepath.Join(data, "ledger.json"),
		assignment:  filepath.Join(data, "assignment.json"),
		openAPI:     filepath.Join(data, "openapi"),
		sessions:    sessions,
		seedSpec:    filepath.Join(sessions, "seed.spec.json"),
		seedSession: filepath.Join(sessions, "seed"),
	}, nil
}
