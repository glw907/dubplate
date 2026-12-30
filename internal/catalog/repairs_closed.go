package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// ClosedRepairs lists the repairs that have ended, in order of id. A
// refused one counts beside a done one, because undoing its move also
// changes the library's files.
func ClosedRepairs(ctx context.Context, h *store.Handle) ([]id.ID, error) {
	repairs, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (id.ID, error) {
		var repair id.ID
		return repair, rows.Scan(&repair)
	}, `SELECT id FROM album_repairs WHERE state IN ('done', 'refused') ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list the closed repairs: %w", err)
	}
	return repairs, nil
}
