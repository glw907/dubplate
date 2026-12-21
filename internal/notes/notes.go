package notes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// Read returns the note on album that caller reads, or "" when the
// album has none. A note whose writer is removed reads as none to every
// member but its writer, and shows again once the writer is re-added
// (record 0091). Read does not check that caller can see album: the
// caller checks that first, through the catalog's reads.
func Read(ctx context.Context, h *store.Handle, caller identity.UserID, album id.ID) (string, error) {
	var body string
	err := h.QueryRow(ctx, `SELECT n.body FROM album_notes n JOIN users u ON u.id = n.user_id
		WHERE n.album_id = ? AND (u.tombstoned_at IS NULL OR n.user_id = ?)`, album, caller).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read an album's note: %w", err)
	}
	return body, nil
}
