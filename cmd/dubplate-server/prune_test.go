package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/store"
)

// TestPruneHistory builds the serve verb in a synctest bubble, so its
// timers run on the bubble's clock, and serves no audio. An hour on, an
// app_password_uses row and a served row 9 days old are gone, and one of
// each 7 days old stays.
func TestPruneHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		environ := serveAuthEnviron(t)
		cfg, err := config.Load(environ, productionRegistry())
		if err != nil {
			t.Fatalf("config.Load: %v", err)
		}
		listen, err := serve.ParseConfig(environ)
		if err != nil {
			t.Fatalf("serve.ParseConfig: %v", err)
		}
		srv, err := newServeShell(t.Context(), environ, productionRegistry(), listen.Prefix, listen.BindAddrs, cfg, discardTestLogger())
		if err != nil {
			t.Fatalf("newServeShell: %v", err)
		}
		t.Cleanup(func() {
			if err := srv.Close(); err != nil {
				t.Errorf("close the serve build: %v", err)
			}
		})

		// The prune at start runs on an empty history before the seed.
		synctest.Wait()
		start := time.Now()
		day := 24 * time.Hour
		seed := []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
				VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 0, 1, 1)`, nil},
			{`INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
				VALUES (x'71717171717171717171717171717171', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'Phone',
				zeroblob(52), zeroblob(32), zeroblob(8), 1)`, nil},
			{`INSERT INTO app_password_uses (id, credential_id, address, day)
				VALUES (x'90909090909090909090909090909090', x'71717171717171717171717171717171', '192.0.2.9', ?)`,
				[]any{start.UTC().Add(-9 * day).Format(time.DateOnly)}},
			{`INSERT INTO app_password_uses (id, credential_id, address, day)
				VALUES (x'70707070707070707070707070707070', x'71717171717171717171717171717171', '192.0.2.7', ?)`,
				[]any{start.UTC().Add(-7 * day).Format(time.DateOnly)}},
			{`INSERT INTO served (id, user_id, credential_id, bytes, served_at)
				VALUES (x'99999999999999999999999999999999', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'71717171717171717171717171717171', 1, ?)`,
				[]any{start.Add(-9 * day).UnixMicro()}},
			{`INSERT INTO served (id, user_id, credential_id, bytes, served_at)
				VALUES (x'77777777777777777777777777777777', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'71717171717171717171717171717171', 1, ?)`,
				[]any{start.Add(-7 * day).UnixMicro()}},
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		err = srv.store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			for _, s := range seed {
				if _, err := tx.Exec(ctx, s.sql, s.args...); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("seed the history rows: %v", err)
		}

		if got := historyRows(t, srv.store); got != "uses 70,90 served 77,99" {
			t.Fatalf("before the hour: %s, want every seeded row", got)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if got := historyRows(t, srv.store); got != "uses 70 served 77" {
			t.Errorf("after the hour: %s, want uses 70 served 77", got)
		}
	})
}

// historyRows names the first byte of each app_password_uses and served
// row in h, in hex and in order.
func historyRows(t *testing.T, h *store.Handle) string {
	t.Helper()
	var uses, served string
	err := h.QueryRow(t.Context(), `SELECT
			(SELECT coalesce(group_concat(lower(hex(substr(id, 1, 1))), ','), '') FROM (SELECT id FROM app_password_uses ORDER BY id)),
			(SELECT coalesce(group_concat(lower(hex(substr(id, 1, 1))), ','), '') FROM (SELECT id FROM served ORDER BY id))`).
		Scan(&uses, &served)
	if err != nil {
		t.Fatalf("read the history rows: %v", err)
	}
	return "uses " + uses + " served " + served
}
