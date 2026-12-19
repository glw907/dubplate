package store

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestSchemaSearchBackfill proves migration 0018 enters the artists,
// albums, and tracks a store already holds in the search index, and
// that a row written after it is entered by its trigger. Fixture state:
// a store at version 13 holding 0013's fixture, one artist, one album,
// and one track, migrated to head; then one artist more.
func TestSchemaSearchBackfill(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 13)), defaultOpts()); err != nil {
		t.Fatalf("migrate to version 13: %v", err)
	}
	fixture, err := os.ReadFile(filepath.Join("testdata", "fixtures", "0013_matched.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.write.ExecContext(ctx, string(fixture)); err != nil {
		t.Fatalf("apply 0013's fixture: %v", err)
	}
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}
	const entries = `SELECT kind || ' ' || hex(ref) || ' ' || sort_key || ' | ' || name FROM search_index ORDER BY kind, sort_key`
	want := []string{
		"album C2C2C2C2C2C2C2C2C2C2C2C2C2C2C2C2 matched | Matched",
		"artist E1E1E1E1E1E1E1E1E1E1E1E1E1E1E1E1 one, member | Member One",
		"track D2D2D2D2D2D2D2D2D2D2D2D2D2D2D2D2 track | Track",
	}
	if got := queryStrings(t, h.write, entries); !slices.Equal(got, want) {
		t.Errorf("index after the backfill = %q, want %q", got, want)
	}

	if _, err := h.write.ExecContext(ctx, `INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key)
		VALUES (x'e8e8e8e8e8e8e8e8e8e8e8e8e8e8e8e8', NULL, 'Björk', 'Björk', 'bjork')`); err != nil {
		t.Fatalf("insert an artist: %v", err)
	}
	want = slices.Insert(want, 1, "artist E8E8E8E8E8E8E8E8E8E8E8E8E8E8E8E8 bjork | Björk")
	if got := queryStrings(t, h.write, entries); !slices.Equal(got, want) {
		t.Errorf("index after an insert = %q, want %q", got, want)
	}
	if got := queryStrings(t, h.write, `SELECT name FROM search_index WHERE search_index MATCH '"bjork"'`); !slices.Equal(got, []string{"Björk"}) {
		t.Errorf("a trigram match for bjork = %q, want [Björk]", got)
	}
}
