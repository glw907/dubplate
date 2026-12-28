// Package queueops serves the decision queue's operations ([ops.Queue])
// over the store: what waits for an admin, and members' problem reports.
// It lives apart from queue so that intake, which writes the queue's
// rows through that package, never imports the operations it serves.
package queueops

import (
	"context"
	"time"

	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// A Service answers the decision queue's operations.
type Service struct {
	h    *store.Handle
	hold func(context.Context) (time.Duration, error)
	now  func() time.Time
}

var _ ops.Queue = (*Service)(nil)

// New returns the operations over the store h holds. hold reads how long
// an upload is held for a decision, at each use, and now stamps each
// write.
func New(h *store.Handle, hold func(context.Context) (time.Duration, error), now func() time.Time) *Service {
	return &Service{h: h, hold: hold, now: now}
}
