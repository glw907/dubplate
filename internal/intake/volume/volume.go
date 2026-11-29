// Package volume holds the operating-system-specific read that intake
// makes of the music volume: which device and mount the staging
// directory, the library root, and each collection root sit on. The read
// is built for Linux; elsewhere it refuses, so a server started on
// another platform stops at its startup check.
package volume

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

// The roles [Check] names its two directories by.
const (
	stagingRole = "staging directory"
	libraryRole = "library root"
)

// Dir is what [Stat] learned of one directory.
type Dir struct {
	// Path is the directory as configured.
	Path string
	// Err is the first failure that made the directory unusable: it
	// wraps [io/fs.ErrNotExist] when the directory is absent, and
	// otherwise names the failing operation.
	Err error

	resolved string // Path after symlink resolution
	dev      uint64 // st_dev
	mountID  uint64
	mountErr error // why mountID is unknown
}

// Check returns why the staging directory and the library root cannot
// share one rename, or nil. A check that could not run is a refusal,
// never a pass.
func Check(staging, library Dir) error {
	if err := dirErr(stagingRole, staging); err != nil {
		return err
	}
	if err := dirErr(libraryRole, library); err != nil {
		return err
	}
	if nested(staging.resolved, library.resolved) {
		return fmt.Errorf("%s %s and %s %s nest (resolved to %s and %s)",
			stagingRole, staging.Path, libraryRole, library.Path, staging.resolved, library.resolved)
	}
	return sameMount(role{stagingRole, staging}, role{libraryRole, library})
}

// ErrDifferentMounts is matched by a refusal from [SameMount] or [Check]
// for two directories on different devices or in different mounts, and by
// no other.
var ErrDifferentMounts = errors.New("different mounts")

// SameMount returns why a and b do not sit in one mount on one device, or
// nil when they do. A directory [Stat] refused, or whose mount it could
// not learn, is a refusal that does not match [ErrDifferentMounts].
func SameMount(a, b Dir) error {
	return sameMount(role{dir: a}, role{dir: b})
}

// role is a directory and the name a refusal gives it, empty for none.
type role struct {
	name string
	dir  Dir
}

func (r role) String() string {
	if r.name == "" {
		return r.dir.Path
	}
	return r.name + " " + r.dir.Path
}

// sameMount compares devices before it looks at the mount, so a device
// mismatch is named even when a mount id is unknown.
func sameMount(a, b role) error {
	for _, r := range []role{a, b} {
		if r.dir.Err != nil {
			return r.dir.Err
		}
	}
	if a.dir.dev != b.dir.dev {
		return mismatch(fmt.Sprintf("%s (device %d) and %s (device %d) sit on different devices", a, a.dir.dev, b, b.dir.dev))
	}
	for _, r := range []role{a, b} {
		switch {
		case r.dir.mountErr == nil:
		case r.name == "":
			return r.dir.mountErr
		default:
			return fmt.Errorf("%s: %w", r.name, r.dir.mountErr)
		}
	}
	if a.dir.mountID != b.dir.mountID {
		return mismatch(fmt.Sprintf("%s (mount %d) and %s (mount %d) sit in different mounts", a, a.dir.mountID, b, b.dir.mountID))
	}
	return nil
}

// mismatch is a refusal that matches [ErrDifferentMounts] while keeping
// its own text.
type mismatch string

func (m mismatch) Error() string { return string(m) }

func (mismatch) Is(target error) bool { return target == ErrDifferentMounts }

// dirErr words d's own failure for the directory called name.
func dirErr(name string, d Dir) error {
	if d.Err == nil {
		return nil
	}
	if errors.Is(d.Err, fs.ErrNotExist) {
		return fmt.Errorf("%s %s does not exist", name, d.Path)
	}
	return fmt.Errorf("%s: %w", name, d.Err)
}

// nested reports whether either resolved path equals or lies inside
// the other.
func nested(a, b string) bool {
	within := func(base, target string) bool {
		rel, err := filepath.Rel(base, target)
		return err == nil && filepath.IsLocal(rel)
	}
	return within(a, b) || within(b, a)
}
