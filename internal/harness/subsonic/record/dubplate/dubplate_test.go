package dubplate

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
)

// TestHarnessSubmission enters one submission, as the recorder enters each
// album's, over a store holding one member and the default collection, and
// reads the row back: an admitted album of the member's in that collection
// that reserves nothing.
func TestHarnessSubmission(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	logger := slog.New(slog.DiscardHandler)
	h, err := store.OpenServe(ctx, t.TempDir(), store.ServeOptions{
		BusyTimeout: 5 * time.Second, MigrationWait: 30 * time.Second, Keep: 1, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	m, err := member.NewRoster(h, nil, time.Now, logger).AddMember(ctx,
		member.Member{Address: "owner@example.invalid", DisplayName: "Owner", Username: "owner", Admin: true},
		identity.LocalActor("owner"))
	if err != nil {
		t.Fatal(err)
	}

	var coll, sub id.ID
	err = h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var err error
		if coll, err = catalog.RouteCollection(ctx, tx, routes[0], member.EarliestAdmin); err != nil {
			return err
		}
		sub, err = intake.HarnessSubmission(ctx, tx, coll, m.ID, 1700000000000000)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	var unit, container, state, source string
	var declared, reserved, created, updated int64
	err = h.QueryRow(ctx, `SELECT verdict_unit, container, state, source, declared_bytes, reserved_bytes,
		created_at, updated_at FROM submissions WHERE id = ? AND user_id = ? AND collection_id = ?`,
		sub, m.ID, coll).Scan(&unit, &container, &state, &source, &declared, &reserved, &created, &updated)
	if err != nil {
		t.Fatalf("read the member's submission in the collection: %v", err)
	}
	got := []any{unit, container, state, source, declared, reserved, created, updated}
	want := []any{"album", "files", "admitted", "bought", int64(1), int64(0), int64(1700000000000000), int64(1700000000000000)}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("column %d = %v, want %v", i, got[i], want[i])
		}
	}
}
