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

// heldIn is the SQL test of whether an album of collection t.id carries
// the release or the album key of a, which is of another.
const heldIn = `EXISTS (SELECT 1 FROM albums o WHERE o.collection_id = t.id
	AND (o.album_key = a.album_key OR o.mb_release_id = a.mb_release_id))`

// MoveBars is what stands against moving an album to a collection.
type MoveBars struct {
	// Separate is set for a separate track, whose directory other albums
	// share.
	Separate bool
	// Same is set when the album is in the collection already.
	Same bool
	// Busy is set while a repair of the album is unfinished.
	Busy bool
	// NeedsRelease is set when the collection is the Library and the album
	// has no release.
	NeedsRelease bool
	// Held is set when the collection has an album of the same release or
	// audio.
	Held bool
}

// ReadMoveBars reads in tx what stands against moving album to
// collection to. It returns [ErrNotFound] when to holds no route or
// album has no row.
func ReadMoveBars(ctx context.Context, tx *store.Tx, album, to id.ID) (MoveBars, error) {
	var b MoveBars
	err := tx.QueryRow(ctx, `SELECT a.unit != 'album', a.collection_id = t.id,
			EXISTS (SELECT 1 FROM album_repairs r WHERE r.album_id = a.id AND r.state IN ('waiting', 'building', 'open')),
			t.intake_route = 'default' AND a.mb_release_id IS NULL, `+heldIn+`
		FROM albums a JOIN collections t ON t.id = ? AND t.intake_route IS NOT NULL WHERE a.id = ?`, to, album).
		Scan(&b.Separate, &b.Same, &b.Busy, &b.NeedsRelease, &b.Held)
	if errors.Is(err, sql.ErrNoRows) {
		return MoveBars{}, ErrNotFound
	}
	if err != nil {
		return MoveBars{}, fmt.Errorf("read what stands against a move: %w", err)
	}
	return b, nil
}

// MoveHeld reports whether collection to has an album of the same
// release or audio as album, which is in another.
func MoveHeld(ctx context.Context, h *store.Handle, album, to id.ID) (bool, error) {
	var held bool
	err := h.QueryRow(ctx, `SELECT `+heldIn+` FROM albums a JOIN collections t ON t.id = ? WHERE a.id = ?`, to, album).Scan(&held)
	if err != nil {
		return false, fmt.Errorf("look for the album in the collection it moves to: %w", err)
	}
	return held, nil
}

// QueueMove records in tx a waiting move of album to collection to that
// admin asked for, from the report report when that is not nil. The
// caller has read in tx that nothing stands against it.
func QueueMove(ctx context.Context, tx *store.Tx, album, to id.ID, admin identity.UserID, report *id.ID, at int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO album_repairs (id, album_id, kind, requested_by, report_id, to_collection_id, state, requested_at, at)
		VALUES (?, ?, 'move', ?, ?, ?, 'waiting', ?, ?)`, id.New(), album, admin, report, to, at, at)
	if err != nil {
		return fmt.Errorf("queue a move: %w", err)
	}
	return nil
}
