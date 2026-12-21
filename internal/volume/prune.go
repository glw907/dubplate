package volume

import (
	"context"
	"fmt"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

// Prune deletes from h the served rows written more than 8 days before
// now. Serve runs it every hour, so the table shrinks on a box that
// serves no audio.
func Prune(ctx context.Context, h *store.Handle, now time.Time) error {
	return h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		return prune(ctx, tx, now)
	})
}

// prune deletes the served rows past retention inside tx. served_by_time
// makes it a range delete, empty on almost every audio answer.
func prune(ctx context.Context, tx *store.Tx, now time.Time) error {
	if _, err := tx.Exec(ctx, `DELETE FROM served WHERE served_at < ?`, now.Add(-retention).UnixMicro()); err != nil {
		return fmt.Errorf("prune the served rows: %w", err)
	}
	return nil
}
