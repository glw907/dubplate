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

// TestSchemaArtistBackfill proves migration 0017 credits each album
// that has no credit with its artist name, one artists row a name, and
// leaves a credited album alone. Fixture state: a store at version 16
// holding two uncredited albums by Night Owls, one by Day Larks, and one
// crediting an artist row named Night Owls that carries a MusicBrainz
// id, which the backfill must not reuse.
func TestSchemaArtistBackfill(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 16)), defaultOpts()); err != nil {
		t.Fatalf("migrate to version 16: %v", err)
	}
	album := func(key, artist string) string {
		return `INSERT INTO albums (id, collection_id, submission_id, unit, user_id, source, album_key, rel_dir, title, artist,
			title_sort_key, artist_sort_key, disc_total, admitted_at) VALUES (x'` + key + `', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1',
			x'5050505050505050505050505050505` + key[:1] + `', 'track', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'bought', x'` + key + key + `',
			CAST('` + key + `' AS BLOB), 'T', '` + artist + `', 't', lower('` + artist + `'), 1, 1);`
	}
	if _, err := h.write.ExecContext(ctx, `
INSERT INTO users (id, address, display_name, username, admin, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, 1, 1);
INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'c', CAST('c' AS BLOB), x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');
INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state, source, declared_bytes, reserved_bytes, created_at, updated_at)
VALUES (x'50505050505050505050505050505051', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1),
	(x'50505050505050505050505050505052', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1),
	(x'50505050505050505050505050505053', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1),
	(x'50505050505050505050505050505054', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1);
`+album("11111111111111111111111111111111", "Night Owls")+album("22222222222222222222222222222222", "Night Owls")+
		album("33333333333333333333333333333333", "Day Larks")+album("44444444444444444444444444444444", "Night Owls")+`
INSERT INTO artists (id, mb_artist_id, name, sort_name, sort_key)
VALUES (x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', '0f0f0f0f-0f0f-4f0f-8f0f-0f0f0f0f0f0f', 'Night Owls', 'Night Owls', 'night owls');
INSERT INTO album_artists (id, album_id, artist_id, position)
VALUES (x'e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2e2', x'44444444444444444444444444444444', x'e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1e1', 0);`); err != nil {
		t.Fatalf("plant albums: %v", err)
	}
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}
	got := queryStrings(t, h.write, `SELECT hex(a.id) || '=' || ar.name || ',' || ar.sort_key || ',' || coalesce(ar.mb_artist_id, '-')
		FROM albums a JOIN album_artists aa ON aa.album_id = a.id JOIN artists ar ON ar.id = aa.artist_id ORDER BY a.id`)
	want := []string{
		"11111111111111111111111111111111=Night Owls,night owls,-",
		"22222222222222222222222222222222=Night Owls,night owls,-",
		"33333333333333333333333333333333=Day Larks,day larks,-",
		"44444444444444444444444444444444=Night Owls,night owls,0f0f0f0f-0f0f-4f0f-8f0f-0f0f0f0f0f0f",
	}
	if !slices.Equal(got, want) {
		t.Errorf("credits = %q, want %q", got, want)
	}
	if got := queryStrings(t, h.write, `SELECT count(DISTINCT artist_id) FROM album_artists`); !slices.Equal(got, []string{"3"}) {
		t.Errorf("credited artists = %q, want 3: one Night Owls row without an id, Day Larks, and the one with an id", got)
	}
}
