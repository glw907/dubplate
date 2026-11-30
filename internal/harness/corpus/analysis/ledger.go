package analysis

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// The ledger files under the analysis directory, one per loader.
const (
	adjudicationsFile = "adjudications.json"
	albumInfoFile     = "album_info.json"
	componentsFile    = "components.json"
	fileTagsFile      = "file_tags.json"
	oracleBugsFile    = "oracle_bugs.json"
	proximityFile     = "proximity.json"
	tiesFile          = "ties.json"
)

// readJSON decodes path into v and rejects any key v has no field for.
// An invented key is the failure this package exists to catch: a claim
// or a ledger row nothing parses is a check that silently does not run.
func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return nil
}

// load reads the ledger file name from dir into a new T, prefixing any
// error with label.
func load[T any](dir, name, label string) (*T, error) {
	var v T
	if err := readJSON(filepath.Join(dir, name), &v); err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	return &v, nil
}

// checkUnique reports each empty id and each repeat of an id already
// listed, prefixing every error with label.
func checkUnique(label string, ids []string) []error {
	var errs []error
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		switch {
		case id == "":
			errs = append(errs, fmt.Errorf("%s: entry with no id", label))
		case seen[id]:
			errs = append(errs, fmt.Errorf("%s: %s: listed twice", label, id))
		}
		seen[id] = true
	}
	return errs
}

// stringSet returns ss as a set.
func stringSet(ss []string) map[string]bool {
	set := make(map[string]bool, len(ss))
	for _, s := range ss {
		set[s] = true
	}
	return set
}
