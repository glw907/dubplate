package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"path"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A RepairedAlbum is where the album of a repair belongs now, which a
// later repair may have changed since.
type RepairedAlbum struct {
	// State is the repair's, as the journal holds it. The album's rows
	// describe the repair's build once it is done, and the album as it was
	// before in every other state.
	State string
	// Dir is the album's directory and Tracks its tracks' files, all as
	// paths under the library.
	Dir    string
	Tracks []string
}

// RepairPlace returns the album of repair. A repair the journal doesn't
// hold is an error.
func RepairPlace(ctx context.Context, h *store.Handle, repair id.ID) (RepairedAlbum, error) {
	type row struct {
		state            string
		root, dir, track []byte
	}
	// One statement, so the directory and the tracks are of one moment.
	rows, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.state, &r.root, &r.dir, &r.track)
	}, `SELECT r.state, c.root_path, a.rel_dir, t.rel_path
		FROM album_repairs r JOIN albums a ON a.id = r.album_id JOIN collections c ON c.id = a.collection_id
			LEFT JOIN tracks t ON t.album_id = a.id
		WHERE r.id = ? ORDER BY t.rel_path`, repair)
	if err != nil {
		return RepairedAlbum{}, fmt.Errorf("read the place of repair %s's album: %w", repair, err)
	}
	if len(rows) == 0 {
		return RepairedAlbum{}, fmt.Errorf("the journal holds no repair %s of an album", repair)
	}
	a := RepairedAlbum{State: rows[0].state, Dir: path.Join(string(rows[0].root), string(rows[0].dir))}
	for _, r := range rows {
		if r.track != nil {
			a.Tracks = append(a.Tracks, path.Join(string(r.root), string(r.track)))
		}
	}
	return a, nil
}
