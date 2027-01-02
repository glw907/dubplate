package intake

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// genresOf reads the genres and styles of sub's albums, by position.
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

// TestUnlistedAlbumTakesFileGenre: an album with no release takes its
// genre and style from its files' tag, and its tracks keep the tag as it
// was. Fixture state: two tracks tagged Trip Hop, accepted for Unlisted
// music.
func TestUnlistedAlbumTakesFileGenre(t *testing.T) {
	f := newAdmitFixture(t)
	sub := f.acceptedUnlisted(t, member(t, f.h), []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...).id
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}

	if got, want := genresOf(t, f, sub), []string{"1 Electronic", "2 Trip Hop"}; !slices.Equal(got, want) {
		t.Errorf("the album's genres = %q, want %q", got, want)
	}
	tracks := readTracks(t, f, sub)
	if len(tracks) != 2 {
		t.Fatalf("%d track rows, want 2", len(tracks))
	}
	for i, tr := range tracks {
		if tr.genre.String != "Trip Hop" {
			t.Errorf("track %d's genre = %q, want Trip Hop", i, tr.genre.String)
		}
	}
}

// TestSeparateTracksTakeFileGenre: each one-track album of a
// separate-tracks upload takes its genre and style from its own file's
// tag. Fixture state: two tracks tagged Trip Hop, accepted as separate
// tracks.
func TestSeparateTracksTakeFileGenre(t *testing.T) {
	f := newAdmitFixture(t)
	sub := f.acceptedTracks(t, member(t, f.h), []string{"Mysterons", "Sour Times"}, meteredAlbum(t)...).id
	if n := f.admitAll(t); n != 1 {
		t.Fatalf("admitter took %d submissions, want 1", n)
	}

	want := []string{"1 Electronic", "1 Electronic", "2 Trip Hop", "2 Trip Hop"}
	if got := genresOf(t, f, sub); !slices.Equal(got, want) {
		t.Errorf("the genres of the two albums = %q, want %q", got, want)
	}
}

// TestRepairRefillsGenres: an album given another release takes that
// release's genre names, and the genres they lead to in place of its
// own. Fixture state: Mara's two-track album with the names, genres, and
// style of an earlier release, and Super Ape voted dub and reggae.
//
// Mutation: keep-old-rows, the repair leaves the album's genre rows.
func TestRepairRefillsGenres(t *testing.T) {
	m := newMoving(t)
	release := strings.NewReplacer(
		`"id": "rg-1"`, `"id": "rg-1", "genres": [{"name": "dub", "count": 7}, {"name": "reggae", "count": 2}]`,
		`"artist": {"id": "artist-1"`, `"artist": {"id": "artist-1", "genres": [{"name": "rock", "count": 4}]`,
	).Replace(datedRelease(superApe, superApeArtist, "Super Ape", 372, "Zion's Blood", "Croaking Lizard"))
	m.serveFrom(t, newMBFake(t, &mbFake{releases: map[string]string{superApe: release}}))
	sub, album := m.album(t, 1, dummyRelease)
	m.exec(t, `UPDATE albums SET mb_genres = '{"album":[{"name":"bossa nova","count":3}],"artist":[]}' WHERE id = ?`, album)
	m.exec(t, `INSERT INTO album_genres (album_id, genre_id, position)
		SELECT ?, id, CASE name WHEN 'Jazz' THEN 1 ELSE 2 END FROM genres WHERE name IN ('Jazz', 'Bossa Nova')`, album)
	if got, want := genresOf(t, m.admitFixture, sub), []string{"1 Jazz", "2 Bossa Nova"}; !slices.Equal(got, want) {
		t.Fatalf("fixture genres = %q, want %q", got, want)
	}

	m.mustChange(t, album)
	m.pass(t)

	assertRepairState(t, m, album, "release done")
	var names string
	if err := m.h.QueryRow(deadline(t), `SELECT mb_genres FROM albums WHERE id = ?`, album).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if want := `{"album":[{"name":"dub","count":7},{"name":"reggae","count":2}],"artist":[{"name":"rock","count":4}]}`; names != want {
		t.Errorf("mb_genres = %s, want %s", names, want)
	}
	if got, want := genresOf(t, m.admitFixture, sub), []string{"1 Reggae", "2 Dub"}; !slices.Equal(got, want) {
		t.Errorf("the repaired album's genres = %q, want %q", got, want)
	}
}

// TestRepairBreaksTieByNewOrder: a release that reorders an album's
// tracks also changes which of two equally common tags comes first.
// Fixture state: an album whose first track is tagged Rock and second
// Jazz, and a waiting change to a release with no genre names, its pairs
// swapped.
//
// Mutation: old-order, the genres are picked before the tracks are
// renumbered.
func TestRepairBreaksTieByNewOrder(t *testing.T) {
	m := newMoving(t)
	m.serveSuperApe(t, "Zion's Blood", "Croaking Lizard")
	sub, album := m.album(t, 1, "")
	m.exec(t, `UPDATE tracks SET genre = CASE track WHEN 1 THEN 'Rock' ELSE 'Jazz' END WHERE album_id = ?`, album)
	m.mustChange(t, album)
	m.exec(t, `UPDATE album_repairs SET release_candidate = json_set(release_candidate,
		'$.pairs[0].track', json_extract(release_candidate, '$.pairs[1].track'),
		'$.pairs[1].track', json_extract(release_candidate, '$.pairs[0].track')) WHERE state = 'waiting'`)

	m.pass(t)

	assertRepairState(t, m, album, "release done")
	if got, want := genresOf(t, m.admitFixture, sub), []string{"1 Jazz"}; !slices.Equal(got, want) {
		t.Errorf("the repaired album's genres = %q, want %q", got, want)
	}
}
