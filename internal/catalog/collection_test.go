package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// earliestAdmin stands in for the roster's EarliestAdmin: it reads the
// same rows by the same order.
func earliestAdmin(ctx context.Context, tx *store.Tx) (identity.UserID, bool, error) {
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

// deadline returns a context the store accepts for a write, which it
// refuses without a deadline.
func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// openStore returns a migrated store under a fresh state directory.
func openStore(t *testing.T) *store.Handle {
	t.Helper()
	h, err := store.OpenServe(deadline(t), t.TempDir(), store.ServeOptions{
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

// routeCollectionOnce runs RouteCollection in its own Update.
func routeCollectionOnce(t *testing.T, h *store.Handle, route Route) (coll id.ID, err error) {
	t.Helper()
	err = h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		var err error
		coll, err = RouteCollection(ctx, tx, route, earliestAdmin)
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

func TestRouteCollection(t *testing.T) {
	// The roster: a tombstoned admin created before both live admins, a
	// plain member created before every admin, and two live admins with
	// distinct creation times, the later inserted first.
	h := openStore(t)
	insertUser(t, h, userSpec{admin: false, createdAt: 50})
	tombstoned := insertUser(t, h, userSpec{admin: true, tombstoned: true, createdAt: 100})
	late := insertUser(t, h, userSpec{admin: true, createdAt: 300})
	early := insertUser(t, h, userSpec{admin: true, createdAt: 200})

	libraryID, err := routeCollectionOnce(t, h, RouteDefault)
	if err != nil {
		t.Fatalf("first default: %v", err)
	}
	lib := readCollection(t, h, libraryID)
	if lib.name != "Library" || lib.route != "default" {
		t.Errorf("default collection = %q on route %q, want Library on default", lib.name, lib.route)
	}
	if !bytes.Equal(lib.owner, early) {
		t.Errorf("owner = %x, want the earliest live admin %x (not the tombstoned %x or the later %x)", lib.owner, early, tombstoned, late)
	}
	if lib.writer != "server" || lib.visibility != "group" || lib.layout != "" {
		t.Errorf("writer %q, visibility %q, layout %q; want server, group, empty", lib.writer, lib.visibility, lib.layout)
	}
	if want := hex.EncodeToString(libraryID[:]); string(lib.root) != want {
		t.Errorf("root = %q, want the lowercase hex of the id %q", lib.root, want)
	}

	again, err := routeCollectionOnce(t, h, RouteDefault)
	if err != nil {
		t.Fatalf("second default: %v", err)
	}
	if again != libraryID {
		t.Errorf("second call returned %x, want the existing %x", again[:], libraryID[:])
	}
	if n := countRoute(t, h, "default"); n != 1 {
		t.Errorf("%d default collections, want 1", n)
	}

	unlistedID, err := routeCollectionOnce(t, h, RouteUnlisted)
	if err != nil {
		t.Fatalf("unlisted: %v", err)
	}
	un := readCollection(t, h, unlistedID)
	if un.name != "Unlisted music" || un.route != "unlisted" || !bytes.Equal(un.owner, early) {
		t.Errorf("unlisted = %q on %q owned by %x, want Unlisted music on unlisted owned by %x", un.name, un.route, un.owner, early)
	}
	if un.writer != "server" || un.visibility != "group" {
		t.Errorf("unlisted writer %q, visibility %q; want server, group", un.writer, un.visibility)
	}
	if unlistedID == libraryID {
		t.Error("the unlisted route returned the default collection")
	}
	if n := countRoute(t, h, "unlisted"); n != 1 {
		t.Errorf("%d unlisted collections, want 1", n)
	}
}

func TestRouteCollectionWithNoLiveAdmin(t *testing.T) {
	// A tombstoned admin and a plain member leave the roster with no
	// live admin.
	h := openStore(t)
	insertUser(t, h, userSpec{admin: true, tombstoned: true, createdAt: 100})
	insertUser(t, h, userSpec{admin: false, createdAt: 200})

	_, err := routeCollectionOnce(t, h, RouteUnlisted)
	if !errors.Is(err, ErrNoAdmin) {
		t.Fatalf("error = %v, want ErrNoAdmin", err)
	}
	if got, want := err.Error(), "no live admin to own the Unlisted music collection"; got != want {
		t.Errorf("error text = %q, want %q", got, want)
	}
	if n := countRoute(t, h, "unlisted"); n != 0 {
		t.Errorf("%d unlisted collections after the refusal, want 0", n)
	}
}

func TestCheckNoNesting(t *testing.T) {
	h := openStore(t)
	admin := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	existing := []string{"a", "x/y"}
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for _, root := range existing {
			if _, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
				VALUES (?, ?, ?, ?, 'group', 'server')`, id.New(), root, []byte(root), admin); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed roots: %v", err)
	}

	tests := []struct {
		name string
		root string
		want bool // true when the root is refused as nested
	}{
		{"inside an existing root", "a/b", true},
		{"the same root", "a", true},
		{"a parent of an existing root", "x", true},
		{"a sibling sharing a name prefix", "ab", false},
		{"a root beside both", "c", false},
		{"a sibling of a nested root", "x/z", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				return checkNoNesting(ctx, tx, []byte(tt.root))
			})
			if got := errors.Is(err, errNestedRoot); got != tt.want {
				t.Errorf("checkNoNesting(%q) = %v, want nested %t", tt.root, err, tt.want)
			}
			if !tt.want && err != nil {
				t.Errorf("checkNoNesting(%q) = %v, want nil", tt.root, err)
			}
		})
	}
}
