package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/glw907/dubplate/internal/store"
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

// checkLibrary runs the guards on the resolved root against h's
// catalog, and returns the --max-delete bound the sync takes. fraction
// is the caller's own [Job.GuardFraction], already validated
// structurally; the policy bound on it is the caller's registry to
// enforce.
func checkLibrary(ctx context.Context, h *store.Handle, root string, fraction float64) (int, error) {
	var tracks int
	if err := h.QueryRow(ctx, "SELECT count(*) FROM tracks").Scan(&tracks); err != nil {
		return 0, fmt.Errorf("count catalog tracks: %w", err)
	}
	files, err := countFiles(root)
	if err != nil {
		return 0, fail(codeLibraryUnreadable, "read library root %s: %v", root, err)
	}
	return guard(root, files, tracks, fraction)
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

// guard decides whether a tree holding files regular files may be
// synced over a catalog of tracks tracks, and returns the sync's
// --max-delete bound. With tracks in the catalog, the bound is the
// track count. With none, the bound is 0: a move into the archive
// counts as a delete, so no file on the remote can be archived. The
// refusal names fraction, the share of tracks files must reach.
func guard(root string, files, tracks int, fraction float64) (int, error) {
	if tracks == 0 {
		if files == 0 {
			return 0, fail(codeLibraryEmpty, "library root %s holds no files", root)
		}
		return 0, nil
	}
	if float64(files) < fraction*float64(tracks) {
		return 0, fail(codeLibraryShort, "library root %s holds %d files, fewer than %g of the catalog's %d tracks", root, files, fraction, tracks)
	}
	return tracks, nil
}
