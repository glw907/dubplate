package apppass

import (
	"context"
	"fmt"
	"time"

	"github.com/glw907/dubplate/internal/store"
)

// useRetention is how long an app_password_uses row is kept: the 7 UTC
// days the admin's list counts, with a day to spare.
const useRetention = 8 * 24 * time.Hour

// Prune deletes from h the app_password_uses rows whose UTC day began
// more than 8 days before now's.
func Prune(ctx context.Context, h *store.Handle, now time.Time) error {
	cutoff := now.UTC().Add(-useRetention).Format(time.DateOnly)
	return h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM app_password_uses WHERE day < ?`, cutoff); err != nil {
			return fmt.Errorf("prune the app password uses: %w", err)
		}
		return nil
	})
}
