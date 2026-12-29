package queueops

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// stoppedAlbums lists the album the admitter can't finish. The admission
// journal holds at most one open entry, so the list holds at most one.
func (s *Service) stoppedAlbums(ctx context.Context) ([]ops.StoppedAlbum, error) {
	stopped, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (ops.StoppedAlbum, error) {
		var a ops.StoppedAlbum
		var at int64
		var reason string
		err := rows.Scan(&a.SubmissionID, &a.Who, &a.Artist, &a.Album, &at, &reason)
		a.StoppedAt, a.Cause = store.TimeFromMicros(at), stopCause(reason)
		return a, err
	}, `SELECT s.id, u.display_name, `+shownNames+`, e.at, e.reason
		FROM admission_moves m JOIN submission_events e ON e.submission_id = m.submission_id
		JOIN submissions s ON s.id = m.submission_id JOIN users u ON u.id = s.user_id
		WHERE `+queue.StopWaits)
	if err != nil {
		return nil, fmt.Errorf("list the stopped album: %w", err)
	}
	return stopped, nil
}

// stopCause is the cause list_waiting answers for a stop's reason.
func stopCause(reason string) string {
	switch reason {
	case queue.StopChanged:
		return "changed"
	case queue.StopHeld:
		return "held"
	default:
		return "other"
	}
}
