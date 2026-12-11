package pictures

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/glw907/dubplate/internal/store"
)

// Dir returns the pictures leaf under stateDir, the one directory a
// backup carries out of the state directory.
func Dir(stateDir string) string {
	return filepath.Join(stateDir, leafName)
}

// Stored returns how many pictures the store's rows name. Each row
// stands for one file under the leaf, so a backup's guard weighs a
// leaf's file count against it.
func Stored(ctx context.Context, h *store.Handle) (int, error) {
	var n int
	if err := h.QueryRow(ctx, "SELECT count(*) FROM pictures").Scan(&n); err != nil {
		return 0, fmt.Errorf("count stored pictures: %w", err)
	}
	return n, nil
}
