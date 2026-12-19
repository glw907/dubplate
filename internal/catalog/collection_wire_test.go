package catalog

import (
	"context"
	"database/sql"
	"log/slog"
	"maps"
	"path/filepath"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// openStoreAt opens the migrated store under stateDir.
func openStoreAt(t *testing.T, stateDir string) *store.Handle {
	t.Helper()
	h, err := store.OpenServe(deadline(t), stateDir, store.ServeOptions{
		BusyTimeout:   5 * time.Second,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return h
}

// vacuum runs VACUUM over the closed store under stateDir, on a
// connection of its own, as no store handle may.
func vacuum(t *testing.T, stateDir string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(stateDir, "store", "db", "dubplate.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(deadline(t), "VACUUM"); err != nil {
		t.Fatalf("VACUUM: %v", err)
	}
}

// folderIDs is each folder MusicFolders answers, as name and wire id.
func folderIDs(t *testing.T, h *store.Handle) map[string]int64 {
	t.Helper()
	folders, err := MusicFolders(deadline(t), h, Viewer("nobody"))
	if err != nil {
		t.Fatalf("MusicFolders: %v", err)
	}
	got := map[string]int64{}
	for _, f := range folders {
		got[f.Name] = f.WireID
	}
	return got
}

// TestWireIDs proves a collection's music folder id is never issued
// twice. Fixture state: three group collections given ids 1 to 3, then
// the second and third deleted, the store closed, VACUUMed, and opened
// again, and a fourth collection added. A counter that forgot its
// largest id would give the fourth 3, and a rowid would renumber.
func TestWireIDs(t *testing.T) {
	stateDir := t.TempDir()
	h := openStoreAt(t, stateDir)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	colls := map[string]id.ID{}
	for _, name := range []string{"one", "two", "three"} {
		colls[name] = plantCollection(t, h, owner, name)
	}
	if got, want := folderIDs(t, h), map[string]int64{"one": 1, "two": 2, "three": 3}; !maps.Equal(got, want) {
		t.Fatalf("wire ids = %v, want %v", got, want)
	}

	for _, name := range []string{"two", "three"} {
		err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM collections WHERE id = ?`, colls[name])
			return err
		})
		if err != nil {
			t.Fatalf("delete %s: %v", name, err)
		}
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	vacuum(t, stateDir)
	h = openStoreAt(t, stateDir)
	t.Cleanup(func() { _ = h.Close() })

	plantCollection(t, h, owner, "four")
	if got, want := folderIDs(t, h), map[string]int64{"one": 1, "four": 4}; !maps.Equal(got, want) {
		t.Errorf("wire ids after the deletes and VACUUM = %v, want %v", got, want)
	}

	// An id an INSERT names itself is replaced by the counter's next.
	err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer, wire_id)
			VALUES (?, 'five', CAST('five' AS BLOB), ?, 'group', 'server', 2)`, id.New(), owner)
		return err
	})
	if err != nil {
		t.Fatalf("insert five: %v", err)
	}
	if got, want := folderIDs(t, h), map[string]int64{"one": 1, "four": 4, "five": 5}; !maps.Equal(got, want) {
		t.Errorf("wire ids after an INSERT naming 2 = %v, want %v", got, want)
	}
}
