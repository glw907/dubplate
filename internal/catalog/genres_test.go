package catalog

import (
	"context"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/store"
)

// genreNames reads the names of the genres and styles ids, in order.
func genreNames(ctx context.Context, t *testing.T, tx *store.Tx, ids []int64) []string {
	t.Helper()
	var names []string
	for _, id := range ids {
		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM genres WHERE id = ?`, id).Scan(&name); err != nil {
			t.Fatalf("read genre %d: %v", id, err)
		}
		names = append(names, name)
	}
	return names
}

// TestGenreLookup: a name leads to each row the list files its key
// under, whatever its case and punctuation. Fixture state: the list a
// new store starts with.
func TestGenreLookup(t *testing.T) {
	h := openStore(t)
	tests := []struct {
		name string
		want []string
	}{
		{"rock", []string{"Rock"}},
		{"Trip-Hop", []string{"Trip Hop"}},
		{"heavy metal", []string{"Heavy Metal", "Metal"}},
		{"deep house", []string{"Deep House", "House"}},
		{"chicago house", []string{"House"}},
		{"2 tone", []string{"Ska"}},
		{"quiet storm", nil},
		{"!!!", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				listed, err := lookupGenre(ctx, tx, tt.name)
				if err != nil {
					return err
				}
				var ids []int64
				for _, g := range listed {
					ids = append(ids, g.id)
				}
				got = genreNames(ctx, t, tx, ids)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("lookupGenre(%q) leads to %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

// TestGenrePick holds the pick to literals, the genres first and then
// the styles. Fixture state: the list a new store starts with, where
// heavy metal leads to two styles of Rock and trip hop is a style of
// Electronic.
//
// Mutation: no-half-rule, a genre with under half the top votes is kept.
// Mutation: genre-counted-twice, a name that leads to two styles of one
// genre gives that genre its votes twice.
// Mutation: style-without-genre, a style is kept when its genre is not.
func TestGenrePick(t *testing.T) {
	h := openStore(t)
	type votes = []musicbrainz.GenreCount
	tests := []struct {
		name  string
		votes votes
		want  []string
	}{
		{"under half the top is dropped", votes{{Name: "rock", Count: 10}, {Name: "pop", Count: 6}, {Name: "jazz", Count: 4}},
			[]string{"Rock", "Pop"}},
		{"a tie goes by name and stops at three", votes{{Name: "rock", Count: 5}, {Name: "pop", Count: 5}, {Name: "jazz", Count: 5}, {Name: "blues", Count: 5}},
			[]string{"Blues", "Jazz", "Pop"}},
		{"a style under a third of the top is dropped", votes{{Name: "heavy metal", Count: 9}, {Name: "metal", Count: 3}, {Name: "hard rock", Count: 3}},
			[]string{"Rock", "Metal", "Heavy Metal"}},
		{"a style at a third of the top is kept", votes{{Name: "heavy metal", Count: 9}, {Name: "metal", Count: 3}, {Name: "hard rock", Count: 4}},
			[]string{"Rock", "Metal", "Heavy Metal", "Hard Rock"}},
		{"a name counts once for a genre", votes{{Name: "heavy metal", Count: 9}, {Name: "pop", Count: 5}},
			[]string{"Rock", "Pop", "Heavy Metal", "Metal"}},
		{"a dropped genre takes its styles along", votes{{Name: "rock", Count: 10}, {Name: "trip hop", Count: 2}},
			[]string{"Rock"}},
		{"a dropped genre's style does not set the third", votes{{Name: "rock", Count: 10}, {Name: "hard rock", Count: 1}, {Name: "trip hop", Count: 4}},
			[]string{"Rock", "Hard Rock"}},
		{"six styles at most", votes{{Name: "house", Count: 5}, {Name: "techno", Count: 5}, {Name: "ambient", Count: 5},
			{Name: "trance", Count: 5}, {Name: "electro", Count: 5}, {Name: "idm", Count: 5}, {Name: "downtempo", Count: 5}},
			[]string{"Electronic", "Ambient", "Downtempo", "Electro", "House", "IDM", "Techno"}},
		{"a name off the list", votes{{Name: "quiet storm", Count: 3}}, nil},
		{"no names", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				ids, err := pickGenres(ctx, tx, tt.votes)
				got = genreNames(ctx, t, tx, ids)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("pickGenres(%v) = %q, want %q", tt.votes, got, tt.want)
			}
		})
	}
}
