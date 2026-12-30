package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"path"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// RepairPlace returns where the album of repair belongs now, which a later
// repair may have changed since: its directory and each of its tracks'
// files, as paths under the library. A repair the journal doesn't hold is
// an error.
func RepairPlace(ctx context.Context, h *store.Handle, repair id.ID) (dir string, tracks []string, err error) {
	type row struct{ root, dir, track []byte }
	// One statement, so the directory and the tracks are of one moment.
	rows, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.root, &r.dir, &r.track)
	}, `SELECT c.root_path, a.rel_dir, t.rel_path
		FROM album_repairs r JOIN albums a ON a.id = r.album_id JOIN collections c ON c.id = a.collection_id
			LEFT JOIN tracks t ON t.album_id = a.id
		WHERE r.id = ? ORDER BY t.rel_path`, repair)
	if err != nil {
		return "", nil, fmt.Errorf("read the place of repair %s's album: %w", repair, err)
	}
	if len(rows) == 0 {
		return "", nil, fmt.Errorf("the journal holds no repair %s", repair)
	}
	for _, r := range rows {
		if r.track != nil {
			tracks = append(tracks, path.Join(string(r.root), string(r.track)))
		}
	}
	return path.Join(string(rows[0].root), string(rows[0].dir)), tracks, nil
}
