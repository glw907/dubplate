package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

// resolveRoot resolves every symlink in root and returns the directory
// it names. filepath.WalkDir does not follow a symlinked root while
// rclone does, so the count guard and the sync must both read the
// resolved path. A relative root is refused: it would resolve against
// the process's working directory, and rclone reads a root beginning with "-" as a flag.
func resolveRoot(root string) (string, error) {
	if root == "" {
		return "", fail(codeLibraryMissing, "no library root is configured")
	}
	if !filepath.IsAbs(root) {
		return "", fail(codeLibraryInvalid, "library root %s is not an absolute path", root)
	}
	resolved, err := filepath.EvalSymlinks(root)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return "", fail(codeLibraryMissing, "library root %s does not exist", root)
	}
	if err != nil {
		return "", fail(codeLibraryUnreadable, "resolve library root %s: %v", root, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fail(codeLibraryUnreadable, "stat library root %s: %v", resolved, err)
	}
	if !info.IsDir() {
		return "", fail(codeLibraryMissing, "library root %s is not a directory", resolved)
	}
	return resolved, nil
}

// countFiles counts the regular files under root. Directories,
// symlinks, and every other kind of entry count for nothing.
func countFiles(root string) (int, error) {
	n := 0
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			n++
		}
		return nil
	})
	return n, err
}

// refuseSymlinks refuses the pictures leaf root when a symlink sits
// anywhere under it, naming the first the walk meets. The pictures run
// pins rclone's link flags off, so a link would be left out of the
// backup with nothing to name it.
//
// The walk passes over root's lost+found, which a fresh ext file system
// makes owned by root at mode 0700. It refuses any other directory it
// cannot read, naming it, since a link inside could go unseen.
func refuseSymlinks(root string) error {
	lostFound := filepath.Join(root, "lost+found")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%s cannot be read, so it cannot be checked for symlinks: make it readable by the user the backup runs as, or move it out of the tree", quotePath(p))
		}
		if err != nil {
			return err
		}
		if p == lostFound && d.IsDir() {
			return fs.SkipDir
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink, which the backup would leave out: replace the link with what it names, or remove it", quotePath(p))
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("back up the pictures: %w", err)
	}
	return nil
}

// quotePath returns p as it is when it is printable UTF-8, and quoted
// with Go's escapes otherwise, so one line holds exactly one path and a
// name that is not UTF-8 keeps every byte.
func quotePath(p string) string {
	if utf8.ValidString(p) && !strings.ContainsFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return p
	}
	return strconv.Quote(p)
}
