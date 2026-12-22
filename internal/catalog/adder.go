package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// An Adder is the member who added an album, the source they named for
// it, such as "vinyl" or "folder_admit", and the album's MusicBrainz
// release id, "" when it has none.
type Adder struct {
	User identity.UserID
	// Name is the adder's display name. No member reads another's
	// username, so an Adder carries none.
	Name, Source, ReleaseID string
}

// adderQuery binds a viewer and an album's id.
const adderQuery = `SELECT a.user_id, u.display_name, a.source, coalesce(a.mb_release_id, '')
	FROM albums a JOIN users u ON u.id = a.user_id
	WHERE a.collection_id IN (` + visible + `) AND a.id = ?`

// AlbumAdder returns who added album, its source, and its release id. An album v cannot
// see and an id that names no album both return [ErrNotFound], so the
// answer never tells them apart. A removed adder is still named.
func AlbumAdder(ctx context.Context, h *store.Handle, v Viewer, album id.ID) (Adder, error) {
	return scanAdder(h.QueryRow(ctx, adderQuery, string(v), album))
}

// AlbumAdderIn is [AlbumAdder] as tx reads the store, for a write that
// turns on who added the album.
func AlbumAdderIn(ctx context.Context, tx *store.Tx, v Viewer, album id.ID) (Adder, error) {
	return scanAdder(tx.QueryRow(ctx, adderQuery, string(v), album))
}

func scanAdder(row interface{ Scan(dest ...any) error }) (Adder, error) {
	var a Adder
	err := row.Scan(&a.User, &a.Name, &a.Source, &a.ReleaseID)
	if errors.Is(err, sql.ErrNoRows) {
		return Adder{}, ErrNotFound
	}
	if err != nil {
		return Adder{}, fmt.Errorf("read an album's adder: %w", err)
	}
	return a, nil
}
