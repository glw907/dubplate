package backup

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/store"
)

// guardLibrary runs the guards on the resolved root against h's
// catalog, and returns the --max-delete bound the sync takes. fraction
// is the caller's own [Job.GuardFraction], already validated
// structurally; the policy bound on it is the caller's registry to
// enforce.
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
