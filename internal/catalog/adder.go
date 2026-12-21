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

// An Adder is the member who added an album and the source they named
// for it, such as "vinyl" or "folder_admit".
type Adder struct {
	User identity.UserID
	// Name is the adder's display name. No member reads another's
	// username, so an Adder carries none.
	Name   string
	Source string
}

// AlbumAdder returns who added album and its source. An album v cannot
// see and an id that names no album both return [ErrNotFound], so the
// answer never tells them apart. A removed adder is still named.
func AlbumAdder(ctx context.Context, h *store.Handle, v Viewer, album id.ID) (Adder, error) {
	var a Adder
	err := h.QueryRow(ctx, `SELECT a.user_id, u.display_name, a.source
		FROM albums a JOIN users u ON u.id = a.user_id
		WHERE a.collection_id IN (`+visible+`) AND a.id = ?`, string(v), album).Scan(&a.User, &a.Name, &a.Source)
	if errors.Is(err, sql.ErrNoRows) {
		return Adder{}, ErrNotFound
	}
	if err != nil {
		return Adder{}, fmt.Errorf("read an album's adder: %w", err)
	}
	return a, nil
}
