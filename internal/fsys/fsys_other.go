//go:build !linux

package fsys

import (
	"errors"
	"fmt"
	"os"
)

// FreeBytes refuses with [errors.ErrUnsupported].
func FreeBytes(dir string) (uint64, error) {
	return 0, fmt.Errorf("statfs %s: %w", dir, errors.ErrUnsupported)
}

// MountPoint refuses with [errors.ErrUnsupported].
func MountPoint(dir string) (bool, error) {
	return false, fmt.Errorf("stat %s: %w", dir, errors.ErrUnsupported)
}

// RenameNoReplace refuses with [errors.ErrUnsupported]: only Linux's
// renameat2(2) refuses an existing target in one call.
func RenameNoReplace(oldDir *os.File, oldName string, newDir *os.File, newName string) error {
	return &os.LinkError{Op: "renameat2", Old: oldName, New: newName, Err: errors.ErrUnsupported}
}
