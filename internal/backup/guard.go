package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/glw907/dubplate/internal/pictures"
	"github.com/glw907/dubplate/internal/store"
)

// guardLibrary runs the guards on the resolved root against h's
// catalog, and returns the --max-delete bound the sync takes.
func guardLibrary(ctx context.Context, h *store.Handle, root string, fraction float64) (int, error) {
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

// pictureArgs are the flags every rclone run over the pictures leaf
// carries. The include filter passes only the names the store writes,
// <2 hex>/<64 hex>.jpg, so no other file crosses in either direction.
// The rest pin, against any RCLONE_* variable in the environment,
// that no link is followed or made and no remote metadata sets a mode.
var pictureArgs = []string{
	"--include", "/{{[0-9a-f]{2}}}/{{[0-9a-f]{64}}}.jpg",
	"--copy-links=false", "--links=false", "--metadata=false",
}

// A picturesSync is the pictures step a run owes: the leaf it syncs
// and the sync's --max-delete bound. A run with an empty leaf field
// owes no pictures step.
type picturesSync struct {
	leaf      string
	maxDelete int
}

// guardPictures runs the guards on the pictures leaf against the
// store's pictures rows, mirroring the library's. A leaf holding fewer
// files than fraction of the rows is refused, so a lost leaf never
// moves the remote's copy into the archive. With no rows and no files
// there is nothing to carry, and the step is skipped.
//
// The leaf is read with Lstat and never resolved: a symlinked leaf, or
// a symlink inside it, could lead the sync to the rest of the state
// directory, which holds the tokens leaf, so either is refused.
func guardPictures(ctx context.Context, h *store.Handle, leaf string, fraction float64) (picturesSync, error) {
	if !filepath.IsAbs(leaf) {
		return picturesSync{}, fail(codePicturesInvalid, "pictures leaf %q is not an absolute path", leaf)
	}
	rows, err := pictures.Stored(ctx, h)
	if err != nil {
		return picturesSync{}, err
	}
	info, err := os.Lstat(leaf)
	switch {
	case errors.Is(err, fs.ErrNotExist) && rows == 0:
		return picturesSync{}, nil
	case errors.Is(err, fs.ErrNotExist):
		return picturesSync{}, fail(codePicturesMissing, "pictures leaf %s does not exist, and the store names %d pictures", leaf, rows)
	case err != nil:
		return picturesSync{}, fail(codePicturesUnreadable, "read pictures leaf %s: %v", leaf, err)
	case !info.IsDir():
		return picturesSync{}, fail(codePicturesUnreadable, "pictures leaf %s is not a directory: its mode is %v", leaf, info.Mode())
	}
	if err := refuseSymlinks(leaf, "back up the pictures"); err != nil {
		return picturesSync{}, fail(codePicturesUnreadable, "%v", err)
	}
	files, err := countFiles(leaf)
	if err != nil {
		return picturesSync{}, fail(codePicturesUnreadable, "read pictures leaf %s: %v", leaf, err)
	}
	if rows == 0 && files == 0 {
		return picturesSync{}, nil
	}
	if float64(files) < fraction*float64(rows) {
		return picturesSync{}, fail(codePicturesShort, "pictures leaf %s holds %d files, fewer than %g of the store's %d pictures", leaf, files, fraction, rows)
	}
	return picturesSync{leaf: leaf, maxDelete: rows}, nil
}
