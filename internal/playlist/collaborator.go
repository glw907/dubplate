package playlist

import (
	"context"
	"database/sql"
	"errors"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// A role is what a member who can see a playlist may change on it.
type role int

const (
	reader role = iota
	editor
	owner
)

// header is a playlist's fields an edit may change, with the caller's
// role on it.
type header struct {
	role          role
	name, comment string
	public        bool
}

// headerOf reads, inside tx, the playlist the caller can see under
// playlist, or returns [ErrNotFound].
func headerOf(ctx context.Context, tx *store.Tx, caller identity.UserID, playlist id.ID) (header, error) {
	var h header
	var mine, named bool
	err := tx.QueryRow(ctx, `SELECT p.user_id = ?, EXISTS (SELECT 1 FROM playlist_collaborators pc
			WHERE pc.playlist_id = p.id AND pc.user_id = ?), p.name, p.comment, p.public
		FROM playlists p WHERE p.id = ? AND `+seen,
		caller, caller, playlist, caller, caller).Scan(&mine, &named, &h.name, &h.comment, &h.public)
	if errors.Is(err, sql.ErrNoRows) {
		return header{}, ErrNotFound
	}
	if err != nil {
		return header{}, err
	}
	switch {
	case mine:
		h.role = owner
	case named:
		h.role = editor
	}
	return h, nil
}
