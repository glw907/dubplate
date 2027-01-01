package catalog

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/store"
)

// TrackCount returns how many tracks the catalog holds.
func TrackCount(ctx context.Context, h *store.Handle) (int, error) {
	var n int
	if err := h.QueryRow(ctx, "SELECT count(*) FROM tracks").Scan(&n); err != nil {
		return 0, fmt.Errorf("count catalog tracks: %w", err)
	}
	return n, nil
}
