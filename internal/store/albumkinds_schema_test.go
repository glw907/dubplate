package store

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// TestAlbumKindsSchema proves migration 0025's rules: the song kind an
// album of one separate track takes, the defaults every other album
// takes, and the values each column refuses. Fixture state: a store at
// version 24 holding memberStateWorld, whose albums c1... and c2... are
// separate tracks, with c2... made a whole album.
//
// Mutation: the migration leaves a separate track's kind at album.
func TestAlbumKindsSchema(t *testing.T) {
	l, h := newMigrateStore(t)
	ctx := context.Background()
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSourceThrough(t, 24)), defaultOpts()); err != nil {
		t.Fatalf("migrate to version 24: %v", err)
	}
	if _, err := h.write.ExecContext(ctx, memberStateWorld+
		`UPDATE albums SET unit = 'album' WHERE id = x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2';`); err != nil {
		t.Fatalf("plant the world: %v", err)
	}
	if err := migrate(ctx, h, l, readMigrationsT(t, migrationSource()), defaultOpts()); err != nil {
		t.Fatalf("migrate to head: %v", err)
	}

	got := queryStrings(t, h.write, `SELECT unit || '|' || kind || '|' || other_kinds || '|' || compilation || '|' || disc_titles
		FROM albums ORDER BY id`)
	if want := []string{"track|song|[]|0|[]", "album|album|[]|0|[]"}; !slices.Equal(got, want) {
		t.Errorf("the albums held before the migration read %q, want %q", got, want)
	}

	for _, tc := range []struct {
		name, set string
		// want is part of the refusal's text, empty when the value is
		// taken.
		want string
	}{
		{name: "album", set: "kind = 'album'"},
		{name: "ep", set: "kind = 'ep'"},
		{name: "single", set: "kind = 'single'"},
		{name: "live", set: "kind = 'live'"},
		{name: "compilation", set: "kind = 'compilation'"},
		{name: "mixtape", set: "kind = 'mixtape'"},
		{name: "dj mix", set: "kind = 'dj_mix'"},
		{name: "soundtrack", set: "kind = 'soundtrack'"},
		{name: "remixes", set: "kind = 'remixes'"},
		{name: "demo", set: "kind = 'demo'"},
		{name: "spoken word", set: "kind = 'spoken_word'"},
		{name: "song", set: "kind = 'song'"},
		{name: "a kind outside the twelve", set: "kind = 'bootleg'", want: "CHECK constraint failed: kind"},
		{name: "no kind", set: "kind = NULL", want: "NOT NULL constraint failed: albums.kind"},
		{name: "other kinds", set: `other_kinds = '["compilation","album"]'`},
		{name: "other kinds that aren't JSON", set: "other_kinds = 'live, album'", want: "CHECK constraint failed: json_valid(other_kinds)"},
		{name: "no other kinds", set: "other_kinds = NULL", want: "NOT NULL constraint failed: albums.other_kinds"},
		{name: "a compilation", set: "compilation = 1"},
		{name: "a flag of 2", set: "compilation = 2", want: "CHECK constraint failed: compilation"},
		{name: "disc titles", set: `disc_titles = '[{"disc":2,"title":"The Encore"}]'`},
		{name: "disc titles that aren't JSON", set: "disc_titles = 'The Encore'", want: "CHECK constraint failed: json_valid(disc_titles)"},
		{name: "no disc titles", set: "disc_titles = NULL", want: "NOT NULL constraint failed: albums.disc_titles"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.write.ExecContext(ctx, `UPDATE albums SET `+tc.set+` WHERE id = x'c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2c2'`)
			if tc.want == "" {
				if err != nil {
					t.Errorf("%s is refused: %v", tc.set, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s gives %v, want a refusal holding %q", tc.set, err, tc.want)
			}
		})
	}
}
