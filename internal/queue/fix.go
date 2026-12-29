package queue

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// ReportOpenOn reports whether report is open and on album, as tx reads
// the queue. A fix of the album may then name it, and leaves it open.
func ReportOpenOn(ctx context.Context, tx *store.Tx, report, album id.ID) (bool, error) {
	var open bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM queue_items
		WHERE id = ? AND kind = 'report' AND album_id = ? AND closed_at IS NULL)`, report, album).Scan(&open)
	if err != nil {
		return false, fmt.Errorf("read the report a fix names: %w", err)
	}
	return open, nil
}
