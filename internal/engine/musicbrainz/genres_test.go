package musicbrainz

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// genreRelease is a one-track release reply credited to artists. group
// and release are the elements of each one's genres array.
func genreRelease(t *testing.T, group, release string, artists ...string) *Release {
	t.Helper()
	body := fmt.Sprintf(`{
		"id": "22222222-2222-4222-8222-222222222222",
		"title": "Invented",
		"artist-credit": [%s],
		"genres": [%s],
		"release-group": {"id": "55555555-5555-4555-8555-555555555555", "genres": [%s]},
		"media": [{"position": 1, "tracks": [{"position": 1, "title": "One", "recording": {
			"id": "33333333-3333-4333-8333-333333333333", "title": "One",
			"artist-credit": [{"name": "A", "artist": {"id": "11111111-1111-4111-8111-111111111111", "name": "A",
				"genres": [{"name": "on the track only", "count": 99}]}}]}}]}]
	}`, strings.Join(artists, ", "), release, group)
	rel := new(Release)
	if err := json.Unmarshal([]byte(body), rel); err != nil {
		t.Fatal(err)
	}
	return rel
}

// genreArtist is the credit of the artist id, whose genres array holds
// genres.
func genreArtist(id, genres string) string {
	return fmt.Sprintf(`{"name": "A", "artist": {"id": %q, "name": "A", "genres": [%s]}}`, id, genres)
}

// A release's genre names come from its group and itself, added up, and
// its artists' names stand apart. Each list holds only names with a vote,
// of 1 to 64 bytes, the most votes first, and no more than 50.
//
// Mutations: the release's counts are dropped (the added counts fall),
// the count test is removed (names at 0 and -1 are kept), and the Comp
// test is removed (the Various Artists names are kept).
func TestAppliedReleaseGenres(t *testing.T) {
	const first, second = "11111111-1111-4111-8111-111111111111", "66666666-6666-4666-8666-666666666666"
	name64, name65 := strings.Repeat("x", 64), strings.Repeat("y", 65)
	tests := []struct {
		name           string
		group, release string
		artists        []string
		album, artist  []GenreCount
	}{
		{
			name:    "group and release counts are added",
			group:   `{"name": "trip hop", "count": 4}, {"name": "electronic", "count": 5}`,
			release: `{"name": "trip hop", "count": 3}, {"name": "downtempo", "count": 5}`,
			artists: []string{genreArtist(first, "")},
			album:   []GenreCount{{"trip hop", 7}, {"downtempo", 5}, {"electronic", 5}},
		},
		{
			name: "every credited artist's counts are added",
			artists: []string{
				genreArtist(first, `{"name": "dub", "count": 2}, {"name": "jazz", "count": 4}`),
				genreArtist(second, `{"name": "dub", "count": 3}`),
			},
			artist: []GenreCount{{"dub", 5}, {"jazz", 4}},
		},
		{
			name:    "names without a vote are left out",
			group:   `{"name": "rock", "count": 1}, {"name": "pop", "count": 0}, {"name": "jazz", "count": -1}`,
			artists: []string{genreArtist(first, `{"name": "folk", "count": 2}, {"name": "pop", "count": 0}, {"name": "jazz", "count": -1}`)},
			album:   []GenreCount{{"rock", 1}},
			artist:  []GenreCount{{"folk", 2}},
		},
		{
			name:    "a downvote on the release cancels the group's vote",
			group:   `{"name": "ska", "count": 1}, {"name": "dub", "count": 3}`,
			release: `{"name": "ska", "count": -1}, {"name": "dub", "count": -1}`,
			artists: []string{genreArtist(first, "")},
			album:   []GenreCount{{"dub", 2}},
		},
		{
			name:    "a count past any real vote is bounded",
			group:   `{"name": "rock", "count": 9223372036854775807}`,
			release: `{"name": "rock", "count": 9223372036854775807}`,
			artists: []string{genreArtist(first, "")},
			album:   []GenreCount{{"rock", 2147483648}},
		},
		{
			name:    "a name is 1 to 64 bytes",
			group:   fmt.Sprintf(`{"name": %q, "count": 1}, {"name": %q, "count": 9}, {"name": "", "count": 9}`, name64, name65),
			artists: []string{genreArtist(first, fmt.Sprintf(`{"name": %q, "count": 9}, {"name": "dub", "count": 1}`, name65))},
			album:   []GenreCount{{name64, 1}},
			artist:  []GenreCount{{"dub", 1}},
		},
		{
			name:    "Various Artists lend no names",
			group:   `{"name": "house", "count": 2}`,
			artists: []string{genreArtist(VariousArtistsID, `{"name": "special purpose", "count": 8}`)},
			album:   []GenreCount{{"house", 2}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ApplyRelease(genreRelease(t, tt.group, tt.release, tt.artists...), nil, DefaultOptions(), nil, libraryApply)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Genres.Album, tt.album) {
				t.Errorf("album genres = %v, want %v", got.Genres.Album, tt.album)
			}
			if !slices.Equal(got.Genres.Artist, tt.artist) {
				t.Errorf("artist genres = %v, want %v", got.Genres.Artist, tt.artist)
			}
		})
	}

	t.Run("a 51st name is left out", func(t *testing.T) {
		// Listed backwards, so the name past the bound arrives first.
		var names []string
		for i := 51; i >= 1; i-- {
			names = append(names, fmt.Sprintf(`{"name": "n%02d", "count": 1}`, i))
		}
		list := strings.Join(names, ", ")
		got, err := ApplyRelease(genreRelease(t, list, "", genreArtist(first, list)), nil, DefaultOptions(), nil, libraryApply)
		if err != nil {
			t.Fatal(err)
		}
		for which, l := range map[string][]GenreCount{"album": got.Genres.Album, "artist": got.Genres.Artist} {
			if len(l) != 50 {
				t.Errorf("kept %d %s names, want 50", len(l), which)
				continue
			}
			if l[0] != (GenreCount{"n01", 1}) || l[49] != (GenreCount{"n50", 1}) {
				t.Errorf("%s names run from %v to %v, want n01 to n50", which, l[0], l[49])
			}
		}
	})
}

// A pseudo-release takes its genres from the release it translates, as
// it takes its links.
//
// Mutation: ApplyRelease reads the genres from rel (the pseudo's names
// are kept).
func TestAppliedReleaseGenresOfAPseudoRelease(t *testing.T) {
	const artist = "11111111-1111-4111-8111-111111111111"
	pseudo := genreRelease(t, "", `{"name": "pop", "count": 9}`, genreArtist(artist, ""))
	actual := genreRelease(t, `{"name": "city pop", "count": 2}`, `{"name": "funk", "count": 1}`,
		genreArtist(artist, `{"name": "j-pop", "count": 3}`))

	got, err := ApplyRelease(pseudo, actual, DefaultOptions(), nil, libraryApply)
	if err != nil {
		t.Fatal(err)
	}
	if want := []GenreCount{{"city pop", 2}, {"funk", 1}}; !slices.Equal(got.Genres.Album, want) {
		t.Errorf("album genres = %v, want %v", got.Genres.Album, want)
	}
	if want := []GenreCount{{"j-pop", 3}}; !slices.Equal(got.Genres.Artist, want) {
		t.Errorf("artist genres = %v, want %v", got.Genres.Artist, want)
	}
}
