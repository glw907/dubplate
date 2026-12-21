package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/glw907/dubplate/internal/apppass"
	"github.com/glw907/dubplate/internal/store"
	served "github.com/glw907/dubplate/internal/volume"
)

// pruneInterval is how often serve prunes the history tables.
const pruneInterval = time.Hour

// pruneWait bounds each prune's write.
const pruneWait = time.Minute

// startPrune prunes the app password uses and the served rows in h once
// at start, so a box that restarts more often than hourly still prunes,
// and then every [pruneInterval], at now, until the returned stop is
// called. stop returns once the pruning has. A failed prune is logged and
// the next hour tries again.
func startPrune(ctx context.Context, h *store.Handle, now func() time.Time, logger *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(pruneInterval)
		defer ticker.Stop()
		pruneHistory(ctx, h, now(), logger)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pruneHistory(ctx, h, now(), logger)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// pruneHistory runs both prunes at now, each under its own deadline, so
// one that fails leaves the other to run. A stop mid-prune ends it
// quietly.
func pruneHistory(ctx context.Context, h *store.Handle, now time.Time, logger *slog.Logger) {
	for _, p := range []struct {
		table string
		prune func(context.Context, *store.Handle, time.Time) error
	}{
		{"app_password_uses", apppass.Prune},
		{"served", served.Prune},
	} {
		if ctx.Err() != nil {
			return
		}
		wctx, cancel := context.WithTimeout(ctx, pruneWait)
		if err := p.prune(wctx, h, now); err != nil && ctx.Err() == nil {
			logger.Error("prune the history", "table", p.table, "error", err)
		}
		cancel()
	}
}
