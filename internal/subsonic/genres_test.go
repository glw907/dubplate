package subsonic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// getJSON returns the JSON body s answers member's query with.
func getJSON(s *Server, query string) string {
	return serve(s, http.MethodGet, "/dubplate/rest/"+query+"&f=json&"+signedIn).Body.String()
}

// sentGenres returns each album and song in a JSON answer with the genre
// fields it was sent, as "name: genre genres", sorted. The genre is
// "none" where the answer leaves the field out.
func sentGenres(t *testing.T, body string) []string {
	t.Helper()
	var out []string
	var walk func(raw json.RawMessage)
	walk = func(raw json.RawMessage) {
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) == nil {
			for _, v := range list {
				walk(v)
			}
			return
		}
		var object map[string]json.RawMessage
		if json.Unmarshal(raw, &object) != nil {
			return
		}
		if genres, ok := object["genres"]; ok {
			name, genre := object["title"], "none"
			if name == nil {
				name = object["name"]
			}
			if g, ok := object["genre"]; ok {
				genre = string(g)
			}
			out = append(out, strings.Trim(string(name), `"`)+": "+genre+" "+string(genres))
		}
		for _, v := range object {
			walk(v)
		}
	}
	if !json.Valid([]byte(body)) {
		t.Fatalf("the answer is not JSON: %s", body)
	}
	walk(json.RawMessage(body))
	slices.Sort(out)
	return out
}

// storedGenres reads album's rows in order, the unticked ones included.
func (l *library) storedGenres(t *testing.T, album id.ID) string {
	t.Helper()
	var rows string
	if err := l.h.QueryRow(deadline(t), `SELECT group_concat(ag.position || ' ' || g.name, ', ' ORDER BY ag.position)
		FROM album_genres ag JOIN genres g ON g.id = ag.genre_id WHERE ag.album_id = ?`, album).Scan(&rows); err != nil {
		t.Fatalf("read the genres of album %s: %v", album, err)
	}
	return rows
}

// TestGenresReachApps proves every album and song goes out with its
// album's genres and ticked styles, whatever its files' tags say, and
// that an app finds an album by any of them. Fixture state: the browse
// library, where Blue Train is Jazz and Demo Tape has no genre, with
// four albums more. Nevermind is Rock and Pop with the styles Grunge,
// which the seed leaves unticked, and Alternative Rock; its files are
// tagged Blues and Reggae.
//
// Mutations: first-track-genre, an album's genre read from its first
// track's tag; main-only, byGenre matching an album's first genre alone;
// unticked-sent; comma-sent; exact-name, the asked name matched unfolded.
func TestGenresReachApps(t *testing.T) {
	l := openLibrary(t)
	s := l.server()
	nevermind := mustID("a0000000000000000000000000000010")
	l.plant(t, []plantedAlbum{
		{id: nevermind, shelf: 1, title: "Nevermind", artist: "Nirvana", at: 1700000300000000,
			genres: &musicbrainz.Genres{Album: []musicbrainz.GenreCount{
				{Name: "pop", Count: 8}, {Name: "grunge", Count: 6}, {Name: "alternative rock", Count: 5}}},
			tracks: []plantedTrack{{"Breed", "Blues"}, {"Lithium", "Reggae"}}},
		{id: mustID("a0000000000000000000000000000011"), shelf: 1, title: "Graceland", artist: "Paul Simon", at: 1700000310000000,
			tracks: []plantedTrack{{"Gumboots", "Folk, World, & Country"}}},
		{id: mustID("a0000000000000000000000000000012"), shelf: 1, title: "Superfly", artist: "Curtis Mayfield", at: 1700000320000000,
			tracks: []plantedTrack{{"Pusherman", "Funk / Soul"}}},
		{id: mustID("a0000000000000000000000000000013"), shelf: 1, title: "Ramones", artist: "Ramones", at: 1700000330000000,
			tracks: []plantedTrack{{"Loudmouth", "Punk"}}},
	})
	const rows = "1 Rock, 2 Pop, 3 Grunge, 4 Alternative Rock"
	if got := l.storedGenres(t, nevermind); got != rows {
		t.Fatalf("Nevermind is stored with %q, want %q", got, rows)
	}

	const (
		unticked = `"Rock" [{"name":"Rock"},{"name":"Pop"},{"name":"Alternative Rock"}]`
		ticked   = `"Rock" [{"name":"Rock"},{"name":"Pop"},{"name":"Grunge"},{"name":"Alternative Rock"}]`
		// encoding/json writes & as \u0026.
		folk = `"Folk World \u0026 Country" [{"name":"Folk World \u0026 Country"}]`
	)
	checkSent := func(t *testing.T, query string, want ...string) {
		t.Helper()
		body := getJSON(s, query)
		if got := sentGenres(t, body); !slices.Equal(got, want) {
			t.Errorf("%s sends\n%s\nwant\n%s", query, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	checkFinds := func(t *testing.T, genre string, albums, songs []string) {
		t.Helper()
		asked := url.QueryEscape(genre)
		for query, want := range map[string][]string{
			"getAlbumList2?type=byGenre&genre=" + asked: albums,
			"getAlbumList?type=byGenre&genre=" + asked:  albums,
			"getSongsByGenre?genre=" + asked:            songs,
			"getRandomSongs?size=500&genre=" + asked:    songs,
		} {
			got := titles(t, getJSON(s, query))
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s finds %q, want %q", query, got, want)
			}
		}
	}

	t.Run("an album and its songs", func(t *testing.T) {
		checkSent(t, "getAlbum?id="+nevermind.String(), "Breed: "+unticked, "Lithium: "+unticked, "Nevermind: "+unticked)
		checkSent(t, "search3?query=Nevermind", "Nevermind: "+unticked)
		checkSent(t, "search3?query=Lithium", "Lithium: "+unticked)
		checkSent(t, "getSongsByGenre?genre=Pop", "Breed: "+unticked, "Lithium: "+unticked)
		for _, list := range []string{"getAlbumList", "getAlbumList2"} {
			checkSent(t, list+"?type=newest&musicFolderId=1",
				`Blue Train: "Jazz" [{"name":"Jazz"}]`,
				"Graceland: "+folk,
				"Nevermind: "+unticked,
				`Ramones: "Rock" [{"name":"Rock"},{"name":"Punk"}]`,
				`Superfly: "Funk / Soul" [{"name":"Funk / Soul"}]`)
		}
	})
	t.Run("the bytes", func(t *testing.T) {
		query := "getAlbumList2?type=byGenre&genre=Pop"
		got := getJSON(s, query)
		for _, want := range []string{`"genre":"Rock",`,
			`"genres":[{"name":"Rock"},{"name":"Pop"},{"name":"Alternative Rock"}]`} {
			if !strings.Contains(got, want) {
				t.Errorf("%s answers\n%s\nwith no %s", query, got, want)
			}
		}
		got = serve(s, http.MethodGet, "/dubplate/rest/"+query+"&f=xml&"+signedIn).Body.String()
		for _, want := range []string{` genre="Rock" `,
			`<genres name="Rock"></genres><genres name="Pop"></genres><genres name="Alternative Rock"></genres>`} {
			if !strings.Contains(got, want) {
				t.Errorf("%s answers\n%s\nwith no %s", query, got, want)
			}
		}
	})
	t.Run("an album with no genre", func(t *testing.T) {
		checkSent(t, "getAlbum?id="+l.demoTape.String(), "Demo Tape: none []", "Hoot: none []")
	})
	t.Run("the genre list", func(t *testing.T) {
		want := jsonOpen + `,"genres":{"genre":[` +
			`{"value":"Alternative Rock","songCount":2,"albumCount":1},` +
			`{"value":"Folk World \u0026 Country","songCount":1,"albumCount":1},` +
			`{"value":"Funk / Soul","songCount":1,"albumCount":1},` +
			`{"value":"Jazz","songCount":2,"albumCount":1},` +
			`{"value":"Pop","songCount":2,"albumCount":1},` +
			`{"value":"Punk","songCount":1,"albumCount":1},` +
			`{"value":"Rock","songCount":3,"albumCount":2}]}}}`
		if got := getJSON(s, "getGenres?v=1"); got != want {
			t.Errorf("getGenres answers\n%s\nwant\n%s", got, want)
		}
	})
	for _, tt := range []struct {
		genre         string
		albums, songs []string
	}{
		{"Rock", []string{"Nevermind", "Ramones"}, []string{"Breed", "Lithium", "Loudmouth"}},
		{"Pop", []string{"Nevermind"}, []string{"Breed", "Lithium"}},
		{"Alternative Rock", []string{"Nevermind"}, []string{"Breed", "Lithium"}},
		{"alternative-rock", []string{"Nevermind"}, []string{"Breed", "Lithium"}},
		{"Grunge", nil, nil},
		{"Folk World & Country", []string{"Graceland"}, []string{"Gumboots"}},
		{"Folk, World, & Country", []string{"Graceland"}, []string{"Gumboots"}},
		{"Funk / Soul", []string{"Superfly"}, []string{"Pusherman"}},
		{"Punk", []string{"Ramones"}, []string{"Loudmouth"}},
		// It leads to Punk on the genre list, and no genre has the name.
		{"punk rock", nil, nil},
		// A file's tag, where MusicBrainz gave the album its genres.
		{"Blues", nil, nil},
		// It folds to nothing, which must not read as no genre asked for.
		{"!!!", nil, nil},
	} {
		t.Run("asked for "+tt.genre, func(t *testing.T) { checkFinds(t, tt.genre, tt.albums, tt.songs) })
	}

	t.Run("a style ticked later", func(t *testing.T) {
		if err := l.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE genres SET ticked = 1 WHERE name = 'Grunge'`)
			return err
		}); err != nil {
			t.Fatalf("tick Grunge: %v", err)
		}
		checkSent(t, "getAlbum?id="+nevermind.String(), "Breed: "+ticked, "Lithium: "+ticked, "Nevermind: "+ticked)
		checkFinds(t, "Grunge", []string{"Nevermind"}, []string{"Breed", "Lithium"})
		if got := l.storedGenres(t, nevermind); got != rows {
			t.Errorf("after the tick Nevermind is stored with %q, want %q", got, rows)
		}
	})
}

// TestGenreAnswersKeepVisibility proves no genre answer shows or counts
// music member can't see. Fixture state: the browse library, where Jazz
// is on Blue Train, which member sees, and on Secret Sessions, on
// other's private shelf, with one album more on that shelf, the only one
// of Reggae.
//
// Mutation: count-unseen, the collection filter dropped from getGenres.
func TestGenreAnswersKeepVisibility(t *testing.T) {
	l := openLibrary(t)
	s := l.server()
	catchAFire := mustID("a0000000000000000000000000000010")
	l.plant(t, []plantedAlbum{{id: catchAFire, shelf: 3, title: "Catch a Fire", artist: "The Wailers",
		at: 1700000300000000, tracks: []plantedTrack{{"Stir It Up", "Reggae"}}}})
	for album, want := range map[id.ID]string{catchAFire: "1 Reggae", l.secret: "1 Jazz"} {
		if got := l.storedGenres(t, album); got != want {
			t.Fatalf("hidden album %s is stored with %q, want %q", album, got, want)
		}
	}

	want := jsonOpen + `,"genres":{"genre":[{"value":"Jazz","songCount":2,"albumCount":1}]}}}`
	if got := getJSON(s, "getGenres?v=1"); got != want {
		t.Errorf("getGenres answers\n%s\nwant\n%s", got, want)
	}
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"getAlbumList2?type=byGenre&genre=Reggae", nil},
		{"getAlbumList?type=byGenre&genre=Reggae", nil},
		{"getSongsByGenre?genre=Reggae", nil},
		{"getRandomSongs?size=500&genre=Reggae", nil},
		{"getAlbumList2?type=byGenre&genre=Jazz", []string{"Blue Train"}},
		{"getSongsByGenre?genre=Jazz", []string{"Blue Train", "Moment's Notice"}},
	} {
		if got := titles(t, getJSON(s, tt.query)); !slices.Equal(got, tt.want) {
			t.Errorf("%s lists %q, want %q", tt.query, got, tt.want)
		}
	}
}
