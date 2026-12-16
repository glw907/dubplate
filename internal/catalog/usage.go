package catalog

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// ChargedBytes returns the bytes of every track on an album user added,
// in any collection: what the library charges them for. No counter is
// stored, so the sum is read in tx, the transaction that also writes a
// reservation against it (record 0072).
func ChargedBytes(ctx context.Context, tx *store.Tx, user identity.UserID) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx, `SELECT coalesce(sum(t.size), 0) FROM tracks t JOIN albums a ON a.id = t.album_id
		WHERE a.user_id = ?`, user).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("sum charged bytes: %w", err)
	}
	return n, nil
}

// TotalBytes returns the bytes of every track the library holds, read
// in tx.
func TotalBytes(ctx context.Context, tx *store.Tx) (int64, error) {
	var n int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(size), 0) FROM tracks`).Scan(&n); err != nil {
		return 0, fmt.Errorf("sum library bytes: %w", err)
	}
	return n, nil
}
