package catalog

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/store"
)

// TrackPaths returns the path of every track's file relative to the
// library root, its collection's root and its rel_path joined by a slash,
// as the bytes the store holds.
func TrackPaths(ctx context.Context, h *store.Handle) (map[string]struct{}, error) {
	rows, err := h.Query(ctx, `SELECT c.root_path, t.rel_path FROM tracks t JOIN collections c ON c.id = t.collection_id`)
	if err != nil {
		return nil, fmt.Errorf("read tracks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	paths := make(map[string]struct{})
	for rows.Next() {
		var rootPath, relPath []byte
		if err := rows.Scan(&rootPath, &relPath); err != nil {
			return nil, fmt.Errorf("read a track: %w", err)
		}
		paths[string(rootPath)+"/"+string(relPath)] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read tracks: %w", err)
	}
	return paths, nil
}

// TrackCount returns how many tracks the catalog holds.
func TrackCount(ctx context.Context, h *store.Handle) (int, error) {
	var n int
	if err := h.QueryRow(ctx, "SELECT count(*) FROM tracks").Scan(&n); err != nil {
		return 0, fmt.Errorf("count catalog tracks: %w", err)
	}
	return n, nil
}
