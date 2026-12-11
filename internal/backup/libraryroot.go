package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
)

// resolveRoot resolves every symlink in root and returns the directory
// it names. filepath.WalkDir does not follow a symlinked root while
// rclone does, so the count guard and the sync must both read the
// resolved path. A relative root is refused: it would resolve against
// the process's working directory, a restore's record takes only an
// absolute root, and rclone reads a root beginning with "-" as a flag.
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

// displacedPath is where a restore stamped stamp moves each local file
// under root that its library copy replaces: a sibling of root, since
// rclone refuses a backup directory inside the copy's destination.
func displacedPath(root, stamp string) string {
	return root + ".restore-displaced-" + stamp
}

// checkRoot checks the resolved library root before any rclone run. It
// refuses a root that holds anything but a lost+found directory, which
// a freshly made ext file system holds, unless intoNonempty is set;
// with it, it refuses a root holding a symlink, as [refuseSymlinks]
// does, and a displaced path that already exists, which a restore
// never merges into.
func checkRoot(root, displaced string, intoNonempty bool) error {
	des, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("restore the library: %w", err)
	}
	des = slices.DeleteFunc(des, func(de fs.DirEntry) bool { return de.Name() == "lost+found" && de.IsDir() })
	if !intoNonempty {
		if len(des) > 0 {
			return fmt.Errorf("restore the library: library root %s is not empty: restore into it with --into-nonempty", root)
		}
		return nil
	}
	if err := refuseSymlinks(root, "restore the library"); err != nil {
		return err
	}
	switch _, err := os.Lstat(displaced); {
	case err == nil:
		return fmt.Errorf("restore the library: %s already exists: move it away before a restore with --into-nonempty", displaced)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("restore the library: %w", err)
	}
	return nil
}

// refuseSymlinks refuses root when a symlink sits anywhere under it,
// naming the first the walk meets, its error prefixed with step. rclone v1.74.3 lists a symlinked
// directory as absent, so a copy writes the remote's file through the
// link and never moves the local one into the backup directory, and it
// replaces a symlinked file with a regular one. Either way a local file
// is lost with nothing displaced to name it.
//
// The walk passes over root's lost+found, which a fresh ext file system
// makes owned by root at mode 0700 and [checkRoot] allows. It refuses
// any other directory it cannot read, naming it, since a link inside
// could go unseen: rclone's copy leaves such a directory unread when
// the remote holds no directory of that name, and fails on it when the
// remote does.
func refuseSymlinks(root, step string) error {
	lostFound := filepath.Join(root, "lost+found")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%s cannot be read, so the restore cannot check it for symlinks: make it readable by the user the restore runs as, or move it out of the library root", quotePath(p))
		}
		if err != nil {
			return err
		}
		if p == lostFound && d.IsDir() {
			return fs.SkipDir
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink: a copy writes through a symlink without displacing the local file; replace the link with what it names, or remove it", quotePath(p))
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", step, err)
	}
	return nil
}

// makeDisplaced creates the displaced directory at mode 0700, since
// rclone would create a missing one at 0755 under umask 022. A first
// run refuses a directory that exists; a resume accepts the one its
// interrupted run created, after [checkDisplaced] passes it.
func (r restorer) makeDisplaced(p string) error {
	err := os.Mkdir(p, 0o700)
	if r.resumed && errors.Is(err, fs.ErrExist) {
		return checkDisplaced(p, os.Getuid())
	}
	if err != nil {
		return fmt.Errorf("restore the library: create the displaced directory: %w", err)
	}
	return nil
}

// checkDisplaced refuses p unless it is a directory, not a symlink,
// owned by uid at mode 0700, as [restorer.makeDisplaced] creates it.
func checkDisplaced(p string, uid int) error {
	info, err := os.Lstat(p)
	if err != nil {
		return fmt.Errorf("restore the library: %w", err)
	}
	var found string
	st, ok := info.Sys().(*syscall.Stat_t)
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		found = "a symlink"
	case !info.IsDir():
		found = "not a directory"
	case !ok || int(st.Uid) != uid:
		found = "not owned by uid " + strconv.Itoa(uid)
	case info.Mode().Perm() != 0o700:
		found = fmt.Sprintf("at mode %#o", info.Mode().Perm())
	default:
		return nil
	}
	return fmt.Errorf("restore the library: displaced directory %s is %s: want a directory at mode 0700 owned by uid %d", p, found, uid)
}

// removeIfEmpty removes the displaced directory p when the copy moved
// nothing into it. One that holds anything is kept, whichever run
// moved the files, and never removed recursively.
func removeIfEmpty(p string) error {
	des, err := os.ReadDir(p)
	if err != nil {
		return fmt.Errorf("restore the library: read the displaced directory: %w", err)
	}
	if len(des) > 0 {
		return nil
	}
	if err := os.Remove(p); err != nil {
		return fmt.Errorf("restore the library: remove the empty displaced directory: %w", err)
	}
	return nil
}
