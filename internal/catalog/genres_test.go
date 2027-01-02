package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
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

// albumGenres reads the names of album's genres and styles, by position.
func albumGenres(t *testing.T, h *store.Handle, album id.ID) []string {
	t.Helper()
	names, err := store.QueryAll(deadline(t), h, func(rows *sql.Rows) (string, error) {
		var name string
		return name, rows.Scan(&name)
	}, `SELECT g.name FROM album_genres a JOIN genres g ON g.id = a.genre_id WHERE a.album_id = ? ORDER BY a.position`, album)
	if err != nil {
		t.Fatal(err)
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

// TestFileGenreStep: the commonest track tag that leads anywhere gives
// an album its genres when no MusicBrainz name does. Fixture state: for
// each case, an album with the names MusicBrainz gave it, or with no
// release, whose tracks are added in the order listed.
//
// Mutation: split-on-slash, a tag is looked up in its parts.
// Mutation: file-always, the file's tag is added to the album's names.
func TestFileGenreStep(t *testing.T) {
	h := openStore(t)
	owner := insertUser(t, h, userSpec{admin: true, createdAt: 1})
	coll := plantCollection(t, h, owner, "library")
	type tagged struct {
		disc, track int
		genre       string
	}
	named := func(album, artist string) *musicbrainz.Genres {
		g := &musicbrainz.Genres{Album: []musicbrainz.GenreCount{{Name: album, Count: 1}}}
		if artist != "" {
			g.Artist = []musicbrainz.GenreCount{{Name: artist, Count: 1}}
		}
		return g
	}
	tests := []struct {
		name   string
		names  *musicbrainz.Genres
		tracks []tagged
		want   []string
	}{
		{"the commonest tag decides alone", nil, []tagged{{1, 1, "Dub"}, {1, 2, "Dub"}, {1, 3, "Rock"}}, []string{"Reggae", "Dub"}},
		{"a later track can make a tag the commonest", nil, []tagged{{1, 1, "Rock"}, {1, 2, "Dub"}, {1, 3, "Dub"}}, []string{"Reggae", "Dub"}},
		{"a tag off the list is passed over", nil, []tagged{{1, 1, "Other"}, {1, 2, "Other"}, {1, 3, "Jazz"}}, []string{"Jazz"}},
		{"a tag is not split on a slash", nil, []tagged{{1, 1, "Blues/Jazz"}}, nil},
		{"a tag is not split on a comma", nil, []tagged{{1, 1, "Blues, Jazz"}}, nil},
		{"a tie goes to the earlier track", nil, []tagged{{1, 2, "Jazz"}, {1, 1, "Rock"}}, []string{"Rock"}},
		{"a tie goes to the earlier disc", nil, []tagged{{2, 1, "Jazz"}, {1, 9, "Rock"}}, []string{"Rock"}},
		{"no track has a tag", nil, []tagged{{1, 1, ""}, {1, 2, ""}}, nil},
		{"an album name keeps the tag out", named("jazz", ""), []tagged{{1, 1, "Rock"}, {1, 2, "Rock"}}, []string{"Jazz"}},
		{"an artist name keeps the tag out", named("quiet storm", "jazz"), []tagged{{1, 1, "Rock"}}, []string{"Jazz"}},
		{"names off the list leave it to the tag", named("quiet storm", "!!!"), []tagged{{1, 1, "Rock"}}, []string{"Rock"}},
		{"a release with no names leaves it to the tag", &musicbrainz.Genres{}, []tagged{{1, 1, "Trip-Hop"}}, []string{"Electronic", "Trip Hop"}},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := fmt.Sprintf("Album %d", i)
			a := Album{ID: id.New(), Collection: coll, Submission: plantSubmission(t, h, owner, coll), User: identity.UserID(owner),
				Source: "bought", AlbumKey: bytes.Repeat([]byte{byte(i + 1)}, 32), RelDir: dir, Title: dir, Artist: "Artist",
				DiscTotal: 2, Genres: tt.names}
			err := h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
				if err := AddAlbum(ctx, tx, a, 1); err != nil {
					return err
				}
				for _, tr := range tt.tracks {
					if err := AddTrack(ctx, tx, a, Track{ID: id.New(), RelPath: fmt.Sprintf("%s/%d-%d.flac", dir, tr.disc, tr.track),
						Disc: tr.disc, Track: tr.track, Title: "Track", Artist: "Artist", Genre: tr.genre,
						AudioKey: bytes.Repeat([]byte{1}, 16), FileHash: bytes.Repeat([]byte{1}, 32)}); err != nil {
						return err
					}
				}
				return FillGenres(ctx, tx, a.ID)
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := albumGenres(t, h, a.ID); !slices.Equal(got, tt.want) {
				t.Errorf("the album's genres = %q, want %q", got, tt.want)
			}
		})
	}
}
