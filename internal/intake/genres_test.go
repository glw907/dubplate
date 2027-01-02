package intake

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// admitWithGenres admits the two-disc Low Country Suite with genres, as
// JSON, in its stored match, and returns its submission.
func admitWithGenres(t *testing.T, genres string) (*matchedFixture, id.ID) {
	t.Helper()
	c := loadMatchedCase(t, "media-baseline")
	f := newMatchedFixture(t, c.recordedCase)
	sub := f.accepted(t, c.items, matchedAlbumFiles(t, c.items, 300, nil), false)
	f.exec(t, `UPDATE submissions SET match_candidate = json_set(match_candidate, '$.release.genres', json(?)) WHERE id = ?`, genres, sub)
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}
	return f, sub
}

// genresOf reads the genres and styles of sub's one album, by position.
func genresOf(t *testing.T, f *admitFixture, sub id.ID) []string {
	t.Helper()
	got, err := store.QueryAll(deadline(t), f.h, func(rows *sql.Rows) (string, error) {
		var s string
		return s, rows.Scan(&s)
	}, `SELECT ag.position || ' ' || g.name FROM album_genres ag
		JOIN albums a ON a.id = ag.album_id JOIN genres g ON g.id = ag.genre_id
		WHERE a.submission_id = ? ORDER BY ag.position`, sub)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestAdmissionFillsGenres: a matched album's row keeps the names
// MusicBrainz gave it, and its genres and styles follow the album's
// names, or the artist's when none of the album's is on the list.
// Fixture state: the two-disc Low Country Suite, accepted, whose stored
// match is then given the genre names of each case.
//
// Mutation: artist-always, the artist's names are added to the album's.
func TestAdmissionFillsGenres(t *testing.T) {
	for _, tc := range []struct {
		name   string
		genres string
		stored string
		want   []string
	}{
		{"the album's names decide",
			`{"album":[{"name":"heavy metal","count":9},{"name":"pop","count":5}],"artist":[{"name":"jazz","count":8}]}`,
			`{"album":[{"name":"heavy metal","count":9},{"name":"pop","count":5}],"artist":[{"name":"jazz","count":8}]}`,
			[]string{"1 Rock", "2 Pop", "3 Heavy Metal", "4 Metal"}},
		{"the artist's names decide when no album name is listed",
			`{"album":[{"name":"quiet storm","count":9}],"artist":[{"name":"jazz","count":4},{"name":"bossa nova","count":2}]}`,
			`{"album":[{"name":"quiet storm","count":9}],"artist":[{"name":"jazz","count":4},{"name":"bossa nova","count":2}]}`,
			[]string{"1 Jazz", "2 Bossa Nova"}},
		{"no name is listed",
			`{"album":[{"name":"quiet storm","count":9}],"artist":[{"name":"!!!","count":4}]}`,
			`{"album":[{"name":"quiet storm","count":9}],"artist":[{"name":"!!!","count":4}]}`,
			nil},
		{"MusicBrainz has no names", `{"album":null,"artist":null}`, `{"album":[],"artist":[]}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, sub := admitWithGenres(t, tc.genres)

			var stored string
			if err := f.h.QueryRow(deadline(t), `SELECT mb_genres FROM albums WHERE submission_id = ?`, sub).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if stored != tc.stored {
				t.Errorf("mb_genres = %s, want %s", stored, tc.stored)
			}
			if got := genresOf(t, f.admitFixture, sub); !slices.Equal(got, tc.want) {
				t.Errorf("the album's genres = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRecordedRepliesPick: the genre votes in three releases MusicBrainz
// answered pick the genres a collector would file them under. Fixture
// state: each recorded reply's votes in the stored match of an accepted
// album.
func TestRecordedRepliesPick(t *testing.T) {
	for _, tc := range []struct {
		dir  string
		want []string
	}{
		{"real-genre-black-sabbath-paranoid", []string{"1 Rock", "2 Metal", "3 Heavy Metal"}},
		{"real-reissue-nevermind-2011-stock", []string{"1 Rock", "2 Grunge", "3 Alternative Rock"}},
		{"real-genre-joao-gilberto-chega-de-saudade", []string{"1 Jazz", "2 Latin", "3 Pop", "4 Bossa Nova"}},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			reply, err := os.ReadFile(filepath.Join(corpusCases, tc.dir, "responses", "001.json"))
			if err != nil {
				t.Fatal(err)
			}
			var rel musicbrainz.Release
			if err := json.Unmarshal(reply, &rel); err != nil {
				t.Fatal(err)
			}
			applied, err := musicbrainz.ApplyRelease(&rel, nil, musicbrainz.DefaultOptions(), nil, musicbrainz.ApplyConfig{})
			if err != nil {
				t.Fatal(err)
			}
			genres, err := json.Marshal(applied.Genres)
			if err != nil {
				t.Fatal(err)
			}

			f, sub := admitWithGenres(t, string(genres))
			if got := genresOf(t, f.admitFixture, sub); !slices.Equal(got, tc.want) {
				t.Errorf("the album's genres = %q, want %q", got, tc.want)
			}
		})
	}
}
