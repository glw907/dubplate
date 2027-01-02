package store

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// TestGenresSchema proves migration 0026's rules: what each table and
// the new album column refuse, that a removed genre's id is never issued
// again, and that an album's genres go with it.
// Fixture state: a store at version 25 holding memberStateWorld's albums
// c1... and c2..., migrated to head, with two genres of its own at ids
// 9001 and 9002, and album c1... holding the first at position 1.
//
// Mutation: the check that keeps a genre ticked is removed.
func TestGenresSchema(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 25)), defaultOpts()); err != nil {
		t.Fatalf("migrate to version 25: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, memberStateWorld); err != nil {
		t.Fatalf("plant the world: %v", err)
	}
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}
	if got, want := queryStrings(t, h.write, `SELECT coalesce(mb_genres, 'none') FROM albums`), []string{"none", "none"}; !slices.Equal(got, want) {
		t.Errorf("the albums held before the migration have the names %q, want %q", got, want)
	}

	if _, err := h.write.ExecContext(ctx, `
		INSERT INTO genres (id, name, name_key, style_of_genre_id, ticked)
			VALUES (9001, 'Probe', 'probe', NULL, 1), (9002, 'Probe Two', 'probetwo', NULL, 1);
		INSERT INTO genre_names (name_key, genre_id) VALUES ('probe', 9001);
		INSERT INTO album_genres (album_id, genre_id, position) VALUES (x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9001, 1);`); err != nil {
		t.Fatalf("plant the genres: %v", err)
	}

	const (
		addGenre = `INSERT INTO genres (id, name, name_key, style_of_genre_id, ticked) VALUES `
		addName  = `INSERT INTO genre_names (name_key, genre_id) VALUES `
		addPick  = `INSERT INTO album_genres (album_id, genre_id, position) VALUES `
		setNames = `UPDATE albums SET mb_genres = `
	)
	for _, tc := range []struct {
		name, query string
		// want is part of the refusal's text, empty when the write is
		// taken.
		want string
	}{
		{name: "a genre", query: addGenre + `(9010, 'New', 'new10', NULL, 1)`},
		{name: "an unticked style", query: addGenre + `(9010, 'New', 'new10', 9001, 0)`},
		{name: "a ticked style", query: addGenre + `(9010, 'New', 'new10', 9001, 1)`},
		{name: "a second row with one key", query: addGenre + `(9010, 'PROBE', 'probe', NULL, 1)`, want: "UNIQUE constraint failed: genres.name_key"},
		{name: "a style with a genre's key", query: addGenre + `(9010, 'PROBE', 'probe', 9002, 0)`, want: "UNIQUE constraint failed: genres.name_key"},
		{name: "an unticked genre", query: addGenre + `(9010, 'New', 'new10', NULL, 0)`, want: "CHECK constraint failed: style_of_genre_id IS NOT NULL OR ticked = 1"},
		{name: "a tick of 2", query: addGenre + `(9010, 'New', 'new10', 9001, 2)`, want: "CHECK constraint failed: ticked IN (0, 1)"},
		{name: "an empty name", query: addGenre + `(9010, '', 'new10', NULL, 1)`, want: "CHECK constraint failed: length(CAST(name AS BLOB))"},
		{name: "a name of 64 bytes", query: addGenre + `(9010, '` + strings.Repeat("é", 32) + `', 'new10', NULL, 1)`},
		{name: "a name of 65 bytes", query: addGenre + `(9010, '` + strings.Repeat("é", 32) + `x', 'new10', NULL, 1)`, want: "CHECK constraint failed: length(CAST(name AS BLOB))"},
		{name: "an empty key", query: addGenre + `(9010, '!!!', '', NULL, 1)`, want: "CHECK constraint failed: name_key != ''"},
		{name: "a style of a missing row", query: addGenre + `(9010, 'New', 'new10', 9999, 0)`, want: "FOREIGN KEY constraint failed"},

		{name: "a key that leads to a second row", query: addName + `('probe', 9002)`},
		{name: "one name pair twice", query: addName + `('probe', 9001)`, want: "UNIQUE constraint failed: genre_names.name_key, genre_names.genre_id"},
		{name: "an empty key that leads to a row", query: addName + `('', 9002)`, want: "CHECK constraint failed: name_key != ''"},
		{name: "a key that leads to a missing row", query: addName + `('probe', 9999)`, want: "FOREIGN KEY constraint failed"},

		{name: "a position of 9", query: addPick + `(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9002, 9)`},
		{name: "a position of 10", query: addPick + `(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9002, 10)`, want: "CHECK constraint failed: position BETWEEN 1 AND 9"},
		{name: "a position of 0", query: addPick + `(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9002, 0)`, want: "CHECK constraint failed: position BETWEEN 1 AND 9"},
		{name: "a second row at one position", query: addPick + `(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9002, 1)`, want: "UNIQUE constraint failed: album_genres.album_id, album_genres.position"},
		{name: "one genre twice", query: addPick + `(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9001, 2)`, want: "UNIQUE constraint failed: album_genres.album_id, album_genres.genre_id"},
		{name: "another album's position 1", query: addPick + `(x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2', 9001, 1)`},
		{name: "a missing genre", query: addPick + `(x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1', 9999, 2)`, want: "FOREIGN KEY constraint failed"},
		{name: "a missing album", query: addPick + `(x'cccccccccccccccccccccccccccccccc', 9001, 1)`, want: "FOREIGN KEY constraint failed"},
		{name: "a genre an album holds is deleted", query: `DELETE FROM genres WHERE id = 9001`, want: "FOREIGN KEY constraint failed"},

		{name: "kept names", query: setNames + `'{"album":[{"name":"probe","count":2}],"artist":[]}'`},
		{name: "kept names that aren't JSON", query: setNames + `'probe'`, want: "CHECK constraint failed: mb_genres IS NULL OR json_valid(mb_genres)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := h.write.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			_, err = tx.ExecContext(ctx, tc.query)
			if tc.want == "" {
				if err != nil {
					t.Errorf("%s is refused: %v", tc.query, err)
				}
				return
			}
			assertErrNames(t, err, tc.want)
		})
	}

	if _, err := h.write.ExecContext(ctx, `
		INSERT INTO genres (name, name_key, ticked) VALUES ('Removed', 'removed', 1);
		DELETE FROM genres WHERE name_key = 'removed';
		INSERT INTO genres (name, name_key, ticked) VALUES ('Later', 'later', 1);`); err != nil {
		t.Fatalf("add, remove, and add a genre: %v", err)
	}
	if got, want := queryStrings(t, h.write, `SELECT id FROM genres WHERE name_key = 'later'`), []string{"9004"}; !slices.Equal(got, want) {
		t.Errorf("the genre added after 9003 was removed has the id %q, want %q", got, want)
	}

	if _, err := h.write.ExecContext(ctx, `
		DELETE FROM tracks WHERE album_id = x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1';
		DELETE FROM albums WHERE id = x'c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1c1';`); err != nil {
		t.Fatalf("delete album c1...: %v", err)
	}
	if got := queryStrings(t, h.write, `SELECT genre_id FROM album_genres`); len(got) != 0 {
		t.Errorf("the deleted album left the genres %q, want none", got)
	}
}
