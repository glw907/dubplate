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

// ViewerOf returns the viewer that user reads the catalog as. A user no
// row holds, the zero one included, is a viewer who owns no collection.
func ViewerOf(ctx context.Context, h *store.Handle, user identity.UserID) (Viewer, error) {
	var v Viewer
	err := h.QueryRow(ctx, `SELECT username FROM users WHERE id = ?`, user).Scan(&v)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("read the viewer's username: %w", err)
	}
	return v, nil
}

// Covers returns the cover each of albums that v can see carries, as
// [Art] names it. An album with no cover and one v cannot see are both
// left out.
func Covers(ctx context.Context, h *store.Handle, v Viewer, albums []id.ID) (map[id.ID][]byte, error) {
	type albumCover struct {
		album id.ID
		hash  []byte
	}
	found, err := byID(ctx, h, albums, func(rows *sql.Rows) (albumCover, error) {
		var c albumCover
		return c, rows.Scan(&c.album, &c.hash)
	}, func(c albumCover) id.ID { return c.album },
		`SELECT a.id, a.cover_hash FROM albums a WHERE a.collection_id IN (`+visible+`) AND a.cover_hash IS NOT NULL AND a.id IN `, v)
	if err != nil {
		return nil, fmt.Errorf("read album covers: %w", err)
	}
	covers := make(map[id.ID][]byte, len(found))
	for _, c := range found {
		covers[c.album] = c.hash
	}
	return covers, nil
}

// CoverHidden reports whether the picture whose hash is cover is hidden
// from v: at least one album carries it, and v can see none that does.
func CoverHidden(ctx context.Context, h *store.Handle, v Viewer, cover []byte) (bool, error) {
	var hidden bool
	err := h.QueryRow(ctx, `SELECT count(*) > 0 AND NOT max(a.collection_id IN (`+visible+`))
		FROM albums a WHERE a.cover_hash = ?`, string(v), cover).Scan(&hidden)
	if err != nil {
		return false, fmt.Errorf("read the albums a cover is on: %w", err)
	}
	return hidden, nil
}
