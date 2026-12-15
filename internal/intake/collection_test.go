package intake

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// testEarliestAdmin stands in for the roster's EarliestAdmin, which intake
// cannot import: it reads the same rows by the same order.
func testEarliestAdmin(ctx context.Context, tx *store.Tx) (identity.UserID, bool, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT id FROM users WHERE admin = 1 AND tombstoned_at IS NULL
		ORDER BY created_at, id LIMIT 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.UserID{}, false, nil
	}
	if err != nil {
		return identity.UserID{}, false, err
	}
	return identity.UserID(raw), true, nil
}

// openTestStore returns a migrated store under a fresh state directory.
func openTestStore(t *testing.T) *store.Handle {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout:   5 * time.Second,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

// userSpec is one roster row; createdAt is in microseconds, and
// tombstoned is true for a removed member.
type userSpec struct {
	admin      bool
	tombstoned bool
	createdAt  int64
}

func insertUser(t *testing.T, h *store.Handle, u userSpec) []byte {
	t.Helper()
	uid := id.New()
	var tombstonedAt any
	if u.tombstoned {
		tombstonedAt = u.createdAt + 1
	}
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
			VALUES (?, ?, 'Member', ?, ?, ?, ?, ?)`,
			uid, uid.String()+"@example.invalid", uid.String(), u.admin, tombstonedAt, u.createdAt, u.createdAt)
		return err
	})
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return uid[:]
}

// routeCollectionOnce runs routeCollection in its own Update.
func routeCollectionOnce(t *testing.T, h *store.Handle, log *slog.Logger, route intakeRoute) (coll id.ID, err error) {
	t.Helper()
	err = h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		var err error
		coll, err = routeCollection(ctx, tx, log, route, testEarliestAdmin)
		return err
	})
	return coll, err
}

type collectionRow struct {
	name, visibility, writer, layout, route string
	owner, root                             []byte
}

func readCollection(t *testing.T, h *store.Handle, coll id.ID) collectionRow {
	t.Helper()
	var c collectionRow
	err := h.QueryRow(deadline(t),
		`SELECT name, user_id, root_path, visibility, writer, layout_template, intake_route FROM collections WHERE id = ?`, coll).
		Scan(&c.name, &c.owner, &c.root, &c.visibility, &c.writer, &c.layout, &c.route)
	if err != nil {
		t.Fatalf("read collection %x: %v", coll[:], err)
	}
	return c
}

func countRoute(t *testing.T, h *store.Handle, route string) int {
	t.Helper()
	var n int
	if err := h.QueryRow(deadline(t), `SELECT count(*) FROM collections WHERE intake_route = ?`, route).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRouteCollectionWithNoLiveAdmin: the catalog's refusal reaches
// intake's caller as an ops internal error, logged, with the text the
// catalog gives it.
func TestRouteCollectionWithNoLiveAdmin(t *testing.T) {
	var logged bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logged, nil))

	// A tombstoned admin and a plain member leave the roster with no
	// live admin.
	h := openTestStore(t)
	insertUser(t, h, userSpec{admin: true, tombstoned: true, createdAt: 100})
	insertUser(t, h, userSpec{admin: false, createdAt: 200})

	_, err := routeCollectionOnce(t, h, log, routeDefault)
	var oe *ops.Error
	if !errors.As(err, &oe) || oe.Code != ops.CodeInternal {
		t.Fatalf("error = %v, want an ops internal error", err)
	}
	if want := "no live admin to own the Library collection"; oe.Reason != want {
		t.Errorf("reason = %q, want %q", oe.Reason, want)
	}
	if !strings.Contains(logged.String(), "no live admin") {
		t.Errorf("log = %q, want a line naming the missing admin", logged.String())
	}
	if n := countRoute(t, h, "default"); n != 0 {
		t.Errorf("%d default collections after the refusal, want 0", n)
	}
}

// TestRelPathRefusals runs each path through the validator and through
// a direct insert into submission_files.rel_path. The two agree on
// every row but the backslash, which SQL admits and the validator
// refuses.
func TestRelPathRefusals(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantValid  bool
		wantInsert bool
	}{
		{"a plain relative path", "album/01 Track.flac", true, true},
		{"absolute", "/album/01.flac", false, false},
		{"empty component", "a//b", false, false},
		{"dot component", "a/./b", false, false},
		{"dotdot component", "a/../b", false, false},
		{"dotdot", "..", false, false},
		{"NUL", "a\x00b", false, false},
		{"backslash", `a\b`, false, true},
		{"trailing slash", "a/b/", false, false},
		{"empty", "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := openTestStore(t)
			sub := seedSubmission(t, h, "uploading", []string{"uploading"}, []int{0})

			if got := fsys.ValidPath(tt.path); got != tt.wantValid {
				t.Errorf("ValidPath = %t, want %t", got, tt.wantValid)
			}
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO submission_files (id, submission_id, rel_path, size, role)
					VALUES (?, ?, ?, 1, 'extra')`, id.New(), sub, []byte(tt.path))
				return err
			})
			if got := err == nil; got != tt.wantInsert {
				t.Errorf("insert error = %v, want accepted %t", err, tt.wantInsert)
			}
		})
	}
}
