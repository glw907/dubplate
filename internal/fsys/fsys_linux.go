package fsys

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// FreeBytes returns the bytes available to an unprivileged user on the
// file system holding dir: f_bavail counts f_frsize units.
func FreeBytes(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("statfs %s: %w", dir, err)
	}
	return st.Bavail * uint64(st.Frsize), nil
}

// RenameNoReplace renames oldName in the directory oldDir holds open to
// newName in newDir with renameat2(2) and RENAME_NOREPLACE, which
// "Don't overwrite newpath of the rename. Return an error if newpath
// already exists": an empty directory there refuses as a file does, with
// an error wrapping [fs.ErrExist]. Each name must be one path component,
// so the move never leaves the two directories.
func RenameNoReplace(oldDir *os.File, oldName string, newDir *os.File, newName string) error {
	if !oneComponent(oldName) || !oneComponent(newName) {
		return fmt.Errorf("rename %q to %q: each name must be one path component", oldName, newName)
	}
	err := unix.Renameat2(int(oldDir.Fd()), oldName, int(newDir.Fd()), newName, unix.RENAME_NOREPLACE)
	if err != nil {
		return &os.LinkError{Op: "renameat2", Old: oldName, New: newName, Err: err}
	}
	return nil
}
