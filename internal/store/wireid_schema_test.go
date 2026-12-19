package store

import (
	"context"
	"slices"
	"testing"
)

// TestSchemaWireIDBackfill proves migration 0017 numbers the collections
// a store already holds 1 to n in the order they were written, and that
// the next collection takes n+1. Fixture state: a store at version 16
// holding three collections, written c, a, then b, so an order by id
// would differ from the order of writing.
func TestSchemaWireIDBackfill(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 16)), defaultOpts()); err != nil {
		t.Fatalf("migrate to version 16: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, `
INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, 1, 1);
INSERT INTO collections (id, name, root_path, user_id, visibility, writer) VALUES
	(x'cccccccccccccccccccccccccccccccc', 'c', CAST('c' AS BLOB), x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server'),
	(x'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 'a', CAST('a' AS BLOB), x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server'),
	(x'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', 'b', CAST('b' AS BLOB), x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'private', 'server');`); err != nil {
		t.Fatalf("plant collections: %v", err)
	}
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
		VALUES (x'dddddddddddddddddddddddddddddddd', 'd', CAST('d' AS BLOB), x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server')`); err != nil {
		t.Fatalf("insert d: %v", err)
	}
	got := queryStrings(t, h.write, `SELECT name || '=' || wire_id FROM collections ORDER BY wire_id`)
	if want := []string{"c=1", "a=2", "b=3", "d=4"}; !slices.Equal(got, want) {
		t.Errorf("wire ids = %q, want %q", got, want)
	}
	if got := queryStrings(t, h.write, `SELECT count(*) FROM wire_id_counter`); !slices.Equal(got, []string{"0"}) {
		t.Errorf("wire_id_counter rows = %q, want none", got)
	}
}
