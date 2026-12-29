package queue

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/store"
)

// What waits for an admin. [CountWaiting] counts by the conditions the
// list selects by, so the two agree.
const (
	// AskWaits is the condition, over a queue_items row i and its
	// submissions row s, of an ask that waits for an admin. One whose
	// release is being checked waits for the matcher.
	AskWaits = `i.kind = 'ask' AND i.closed_at IS NULL AND s.state = 'asked'`
	// ReportWaits is the condition, over a queue_items row i and its
	// albums row a, of an open report on an album that the viewer bound
	// to its one parameter can see.
	ReportWaits = `i.kind = 'report' AND i.closed_at IS NULL AND ` + catalog.VisibleAlbum
)

// CountWaiting returns how many asks, reports, and stopped albums wait for
// the admin who reads the catalog as v. The CROSS JOIN has SQLite read the
// few open reports first: left to choose, it walks every album v can see.
func CountWaiting(ctx context.Context, h *store.Handle, v catalog.Viewer) (int, error) {
	var n int
	if err := h.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM queue_items i JOIN submissions s ON s.id = i.submission_id WHERE `+AskWaits+`) +
		(SELECT count(*) FROM queue_items i CROSS JOIN albums a ON a.id = i.album_id WHERE `+ReportWaits+`) +
		(SELECT count(*) FROM admission_moves m JOIN submission_events e ON e.submission_id = m.submission_id WHERE `+StopWaits+`)`, string(v)).Scan(&n); err != nil {
		return 0, fmt.Errorf("count what waits: %w", err)
	}
	return n, nil
}
