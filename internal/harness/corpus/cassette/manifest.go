package cassette

import (
	"encoding/json"
	"fmt"
	"os"
)

// schemaVersion is the corpus/manifest.json schema this package reads.
const schemaVersion = "4"

// Manifest pins everything the corpus's meaning depends on. The oracle
// and conform tests check the version pins against what they run;
// ShimVersion and ProfileHashes are recorded for a reader and checked
// by nothing.
type Manifest struct {
	SchemaVersion string            `json:"schema_version"`
	Beets         string            `json:"beets"` // version and commit
	Unidecode     string            `json:"unidecode"`
	Jellyfish     string            `json:"jellyfish"`
	Lap           string            `json:"lap"`
	Numpy         string            `json:"numpy"`
	MediaFile     string            `json:"mediafile"` // the file-tags ledger's write/read-back layer
	ShimVersion   string            `json:"shim_version"`
	ProfileHashes map[string]string `json:"profile_hashes"` // profile name -> content hash
}

// LoadManifest reads the manifest at path. It must parse as a
// [Manifest] at the schema version this package reads and name a Beets
// pin. The venv pins are reconciled against a live venv at derivation
// time, not here.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if m.SchemaVersion != schemaVersion {
		return nil, fmt.Errorf("manifest %s: schema_version %q, want %q", path, m.SchemaVersion, schemaVersion)
	}
	if m.Beets == "" {
		return nil, fmt.Errorf("manifest %s has no beets version", path)
	}
	return &m, nil
}
