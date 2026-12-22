package member

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// A Named is what one member may read of another: their id and their
// display name, never their username or their address.
type Named struct {
	ID          identity.UserID
	DisplayName string
}

// Others returns every live member but caller, by display name.
func Others(ctx context.Context, h *store.Handle, caller identity.UserID) ([]Named, error) {
	others, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (Named, error) {
		var n Named
		return n, rows.Scan(&n.ID, &n.DisplayName)
	}, `SELECT id, display_name FROM users WHERE tombstoned_at IS NULL AND id != ?
		ORDER BY display_name COLLATE NOCASE, id`, caller)
	if err != nil {
		return nil, fmt.Errorf("member: list the other members: %w", err)
	}
	return others, nil
}

// DisplayName returns user's display name.
func DisplayName(ctx context.Context, h *store.Handle, user identity.UserID) (string, error) {
	var name string
	if err := h.QueryRow(ctx, `SELECT display_name FROM users WHERE id = ?`, user).Scan(&name); err != nil {
		return "", fmt.Errorf("member: read a display name: %w", err)
	}
	return name, nil
}

// IsLive reports whether user is a member and not a removed one, as tx
// reads the roster.
func IsLive(ctx context.Context, tx *store.Tx, user identity.UserID) (bool, error) {
	var live bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND tombstoned_at IS NULL)`, user).Scan(&live); err != nil {
		return false, fmt.Errorf("member: read whether a member is live: %w", err)
	}
	return live, nil
}
