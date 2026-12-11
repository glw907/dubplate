package main

import (
	"context"
	"log/slog"

	"github.com/glw907/dubplate/internal/pictures"
)

// startFill runs the cover fill over staging until the returned stop is
// called, and stop returns once the fill has.
func startFill(ctx context.Context, s *pictures.Store, staging string, logger *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.RunFill(ctx, staging, logger)
	}()
	return func() {
		cancel()
		<-done
	}
}
