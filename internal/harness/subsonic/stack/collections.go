package stack

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// errCollections marks a collection list Start refuses before it runs
// anything.
var errCollections = errors.New("invalid collections")

// Collection is one built library the stack mounts read-only.
type Collection struct {
	// Name identifies the collection: gonic's alias for it, Navidrome's
	// library name, and its directory under /collections.
	Name string
	// Dir is the built library root on the host.
	Dir string
	// Tracks is the library's track count.
	Tracks int
}

// collectionName is the alias a collection may carry: it becomes a mount path
// and a Navidrome library name.
var collectionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// checkCollections refuses an empty list, a name outside collectionName, a
// repeated name, a root that is not absolute or holds ':' or ',' (podman
// reads either as part of the -v argument), and two roots where one contains
// the other. Every problem is reported.
func checkCollections(cols []Collection) error {
	if len(cols) == 0 {
		return fmt.Errorf("%w: no collections", errCollections)
	}
	var problems []error
	seen := make(map[string]bool)
	for _, col := range cols {
		switch {
		case !collectionName.MatchString(col.Name):
			problems = append(problems, fmt.Errorf("collection name %q does not match %s", col.Name, collectionName))
		case seen[col.Name]:
			problems = append(problems, fmt.Errorf("collection name %q is used twice", col.Name))
		}
		seen[col.Name] = true
		if !filepath.IsAbs(col.Dir) || strings.ContainsAny(col.Dir, ":,") {
			problems = append(problems, fmt.Errorf("collection %q root %q is not an absolute path free of \":\" and \",\"", col.Name, col.Dir))
		}
	}
	for i, a := range cols {
		for _, b := range cols[i+1:] {
			if within(a.Dir, b.Dir) || within(b.Dir, a.Dir) {
				problems = append(problems, fmt.Errorf("collection %q (%s) and %q (%s) overlap", a.Name, a.Dir, b.Name, b.Dir))
			}
		}
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("%w: %w", errCollections, err)
	}
	return nil
}

// within reports whether path is dir or lies inside it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
