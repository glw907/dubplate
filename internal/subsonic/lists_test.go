package subsonic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// listsLibrary is the browse fixture with three more albums in the group
// Library, each of one track, so every order has five albums member can
// see to sort. By admission: Blue Train (1957, Jazz), Kind of Blue
// (1959, Jazz, Miles Davis), Demo Tape (member's private shelf, no year
// or genre), Abbey Road (1969, Rock, The Beatles, sorted as "Beatles,
// The"), other's hidden Secret Sessions (Jazz), then A Love Supreme
// (1965, Jazz, John Coltrane).
type listsLibrary struct {
	*library
	loveSupreme, kindOfBlue, abbeyRoad id.ID
}

func openListsLibrary(t *testing.T) *listsLibrary {
	t.Helper()
	l := &listsLibrary{
		library:     openLibrary(t),
		kindOfBlue:  mustID("a0000000000000000000000000000004"),
		abbeyRoad:   mustID("a0000000000000000000000000000005"),
		loveSupreme: mustID("a0000000000000000000000000000006"),
	}
	year := func(y int) *int { return &y }
	l.plant(t, []plantedAlbum{
		{id: l.kindOfBlue, shelf: 1, title: "Kind of Blue", artist: "Miles Davis", year: year(1959), at: 1700000050000000,
			tracks: []plantedTrack{{"So What", "Jazz"}}},
		{id: l.abbeyRoad, shelf: 1, title: "Abbey Road", artist: "The Beatles", artistSort: "Beatles, The", year: year(1969),
			at: 1700000150000000, tracks: []plantedTrack{{"Come Together", "Rock"}}},
		{id: l.loveSupreme, shelf: 1, title: "A Love Supreme", artist: "John Coltrane", year: year(1965), at: 1700000300000000,
			credits: []catalog.Credit{{MBID: coltraneMBID, Name: "John Coltrane", SortName: "Coltrane, John", SortKey: "coltrane, john"}},
			tracks:  []plantedTrack{{"Acknowledgement", "Jazz"}}},
	})
	return l
}

// A plantedAlbum is an album of other's that plant admits. shelf is the
// wire id of its collection, 1 for the group Library or 3 for other's
// private shelf, and genres are the names MusicBrainz gives it, nil for
// an album with no release.
type plantedAlbum struct {
	id                        id.ID
	shelf                     byte
	title, artist, artistSort string
	year                      *int
	at                        int64
	credits                   []catalog.Credit
	genres                    *musicbrainz.Genres
	tracks                    []plantedTrack
}

// A plantedTrack is one file of a plantedAlbum, with its genre tag.
type plantedTrack struct{ title, genre string }

// plant adds albums to l as admission does.
func (l *library) plant(t *testing.T, albums []plantedAlbum) {
	t.Helper()
	other := mustID("e0000000000000000000000000000002")
	err := l.h.Update(deadline(t), func(ctx context.Context, tx *store.Tx) error {
		for _, a := range albums {
			coll := mustID("c0000000000000000000000000000000")
			coll[len(coll)-1] = a.shelf
			sub := id.New()
			if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
				source, declared_bytes, reserved_bytes, created_at, updated_at)
				VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, sub, other, coll); err != nil {
				return err
			}
			al := catalog.Album{ID: a.id, Collection: coll, User: identity.UserID(other[:]), Submission: sub,
				Source: "bought", Title: a.title, Artist: a.artist, Year: a.year, DiscTotal: 1, Artists: a.credits,
				Genres: a.genres, RelDir: a.artist + "/" + a.title, AlbumKey: bytes.Repeat(a.id[:], 2),
				TitleSortKey: catalog.SortKey(a.title, "", nil), ArtistSortKey: catalog.SortKey(a.artist, a.artistSort, nil)}
			if err := catalog.AddAlbum(ctx, tx, al, a.at); err != nil {
				return err
			}
			for i, tr := range a.tracks {
				key := id.New()
				if err := catalog.AddTrack(ctx, tx, al, catalog.Track{ID: id.New(),
					RelPath: fmt.Sprintf("%s/%02d %s.flac", al.RelDir, i+1, tr.title), Disc: 1, Track: i + 1,
					Title: tr.title, Artist: a.artist, Genre: tr.genre, Size: 1000, SampleRate: 44100, BitsPerSample: 16,
					Channels: 2, Samples: 44100, TitleSortKey: catalog.SortKey(tr.title, "", nil),
					AudioKey: key[:], FileHash: bytes.Repeat(key[:], 2)}); err != nil {
					return err
				}
			}
			if err := catalog.FillGenres(ctx, tx, a.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant albums: %v", err)
	}
}

// titles decodes a JSON answer and returns the title of each entry of
// its payload's list: an album's name or title, a song's title.
func titles(t *testing.T, body string) []string {
	t.Helper()
	var env map[string]map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	var out []string
	for key, raw := range env["subsonic-response"] {
		if !slices.Contains([]string{"albumList", "albumList2", "randomSongs", "songsByGenre"}, key) {
			continue
		}
		var list map[string][]struct{ Name, Title string }
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		for _, entries := range list {
			for _, e := range entries {
				out = append(out, e.Name+e.Title)
			}
		}
		return out
	}
	t.Fatalf("no list in %s", body)
	return nil
}

// TestAlbumLists proves the lists answer in literal orders, page by size
// and offset, narrow by folder, answer the per-user lists empty, and show
// member nothing from other's private shelf, whose folder id answers
// what an unknown one answers. Fixture state: populated, six albums in
// three collections, one of them (folder 3) hidden from member.
//
// Mutations: offset ignored; visibility dropped from the album list.
func TestAlbumLists(t *testing.T) {
	l := openListsLibrary(t)
	s := l.server()

	orders := []struct {
		name, query string
		want        []string
	}{
		{"alphabeticalByName", "getAlbumList2?type=alphabeticalByName&size=500",
			[]string{"A Love Supreme", "Abbey Road", "Blue Train", "Demo Tape", "Kind of Blue"}},
		{"alphabeticalByName, paged", "getAlbumList2?type=alphabeticalByName&size=2&offset=1",
			[]string{"Abbey Road", "Blue Train"}},
		{"alphabeticalByName, the default size", "getAlbumList2?type=alphabeticalByName&offset=4",
			[]string{"Kind of Blue"}},
		{"alphabeticalByArtist", "getAlbumList2?type=alphabeticalByArtist",
			[]string{"Abbey Road", "A Love Supreme", "Blue Train", "Kind of Blue", "Demo Tape"}},
		{"newest", "getAlbumList2?type=newest",
			[]string{"A Love Supreme", "Abbey Road", "Demo Tape", "Kind of Blue", "Blue Train"}},
		{"newest, paged", "getAlbumList2?type=newest&size=1&offset=2", []string{"Demo Tape"}},
		{"newest in the Library", "getAlbumList2?type=newest&musicFolderId=1",
			[]string{"A Love Supreme", "Abbey Road", "Kind of Blue", "Blue Train"}},
		{"newest in the private shelf", "getAlbumList2?type=newest&musicFolderId=2", []string{"Demo Tape"}},
		{"byYear", "getAlbumList2?type=byYear&fromYear=1950&toYear=1965",
			[]string{"Blue Train", "Kind of Blue", "A Love Supreme"}},
		{"byYear, reversed", "getAlbumList2?type=byYear&fromYear=1965&toYear=1950",
			[]string{"A Love Supreme", "Kind of Blue", "Blue Train"}},
		{"byGenre", "getAlbumList2?type=byGenre&genre=Jazz",
			[]string{"A Love Supreme", "Blue Train", "Kind of Blue"}},
		{"byGenre, paged", "getAlbumList2?type=byGenre&genre=Jazz&size=1&offset=1", []string{"Blue Train"}},
		{"byGenre, the folder", "getAlbumList?type=byGenre&genre=Rock&musicFolderId=1", []string{"Abbey Road"}},
		{"getAlbumList, newest", "getAlbumList?type=newest&size=2", []string{"A Love Supreme", "Abbey Road"}},
		{"size 0", "getAlbumList2?type=newest&size=0", nil},
		{"size above 500", "getAlbumList2?type=newest&size=501&offset=4", []string{"Blue Train"}},
		{"highest", "getAlbumList2?type=highest", nil},
		{"frequent", "getAlbumList2?type=frequent", nil},
		{"recent", "getAlbumList?type=recent", nil},
		{"starred", "getAlbumList2?type=starred", nil},
		{"getSongsByGenre", "getSongsByGenre?genre=Jazz",
			[]string{"Acknowledgement", "Blue Train", "Moment's Notice", "So What"}},
		{"getSongsByGenre, paged", "getSongsByGenre?genre=Jazz&count=2&offset=1",
			[]string{"Blue Train", "Moment's Notice"}},
		{"getSongsByGenre in the private shelf", "getSongsByGenre?genre=Jazz&musicFolderId=2", nil},
		{"getRandomSongs by genre", "getRandomSongs?genre=Rock", []string{"Come Together"}},
		{"getRandomSongs in the private shelf", "getRandomSongs?musicFolderId=2", []string{"Hoot"}},
	}
	for _, tt := range orders {
		t.Run(tt.name, func(t *testing.T) {
			body := serve(s, http.MethodGet, "/dubplate/rest/"+tt.query+"&f=json&"+signedIn).Body.String()
			if got := titles(t, body); !slices.Equal(got, tt.want) {
				t.Errorf("%s lists %q, want %q\n%s", tt.query, got, tt.want, body)
			}
		})
	}

	// A random order is no literal, so these compare the set.
	sets := []struct {
		name, query string
		want        []string
	}{
		{"random", "getAlbumList2?type=random&size=500",
			[]string{"A Love Supreme", "Abbey Road", "Blue Train", "Demo Tape", "Kind of Blue"}},
		{"getRandomSongs", "getRandomSongs?size=500",
			[]string{"Acknowledgement", "Blue Train", "Come Together", "Hoot", "Moment's Notice", "So What"}},
		{"getRandomSongs by years", "getRandomSongs?fromYear=1960&toYear=1970",
			[]string{"Acknowledgement", "Come Together"}},
		{"getRandomSongs from a year", "getRandomSongs?fromYear=1959",
			[]string{"Acknowledgement", "Come Together", "So What"}},
		{"getRandomSongs, size 2", "getRandomSongs?size=2&genre=Jazz&fromYear=1958", []string{"Acknowledgement", "So What"}},
	}
	for _, tt := range sets {
		t.Run(tt.name, func(t *testing.T) {
			body := serve(s, http.MethodGet, "/dubplate/rest/"+tt.query+"&f=json&"+signedIn).Body.String()
			got := titles(t, body)
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s lists %q, want %q in any order\n%s", tt.query, got, tt.want, body)
			}
		})
	}

	ids := []string{
		"{coltrane}", l.coltrane.String(), "{supreme}", l.loveSupreme.String(), "{blue}", l.blueTrain.String(),
	}
	supremeJSON := r(`{"id":"{supreme}","name":"A Love Supreme","artist":"John Coltrane","artistId":"{coltrane}",`+
		`"coverArt":"{supreme}","songCount":1,"duration":1,"created":"2023-11-14T22:18:20Z","year":1965,"genre":"Jazz",`+
		`"version":"","genres":[{"name":"Jazz"}],"musicBrainzId":"","discTitles":[],"originalReleaseDate":{"year":1965},`+
		`"releaseDate":{},"releaseTypes":["album"],"isCompilation":false,"recordLabels":[],"moods":[],`+
		`"artists":[{"id":"{coltrane}","name":"John Coltrane"}],"displayArtist":"John Coltrane","explicitStatus":""}`, ids...)
	emptyStarred := `{"artist":[],"album":[],"song":[]}`
	runBrowse(t, s, []browseCase{
		{
			name:  "getAlbumList2 body",
			query: "getAlbumList2?type=alphabeticalByName&size=1",
			json:  `"albumList2":{"album":[` + supremeJSON + `]}`,
			xml: r(`<albumList2><album id="{supreme}" name="A Love Supreme" artist="John Coltrane" artistId="{coltrane}" `+
				`coverArt="{supreme}" songCount="1" duration="1" created="2023-11-14T22:18:20Z" year="1965" genre="Jazz" `+
				`isCompilation="false" displayArtist="John Coltrane"><genres name="Jazz"></genres><originalReleaseDate year="1965"></originalReleaseDate>`+
				`<releaseTypes>album</releaseTypes><artists id="{coltrane}" name="John Coltrane"></artists>`+
				`</album></albumList2>`, ids...),
		},
		{
			name:  "getAlbumList body",
			query: "getAlbumList?type=byYear&fromYear=1957&toYear=1957",
			json: r(`"albumList":{"album":[{"id":"{blue}","parent":"{coltrane}","isDir":true,"title":"Blue Train","album":"Blue Train",`+
				`"artist":"John Coltrane","year":1957,"genre":"Jazz","coverArt":"{blue}","duration":500,"created":"2023-11-14T22:13:20Z",`+
				`"artistId":"{coltrane}","mediaType":"album","musicBrainzId":"`+blueTrainMBID+`",`+
				`"artists":[{"id":"{coltrane}","name":"John Coltrane"}],"albumArtists":[{"id":"{coltrane}","name":"John Coltrane"}],`+
				`"displayAlbumArtist":"John Coltrane","bpm":0,"comment":"","isrc":[],"genres":[{"name":"Jazz"}],`+
				`"replayGain":{},"moods":[],"displayArtist":"John Coltrane","contributors":[],"displayComposer":"","explicitStatus":"",`+
				`"groupings":[],"works":[],"movements":[]}]}`, ids...),
			xml: r(`<albumList><album id="{blue}" parent="{coltrane}" isDir="true" title="Blue Train" album="Blue Train" artist="John Coltrane" `+
				`year="1957" genre="Jazz" coverArt="{blue}" duration="500" created="2023-11-14T22:13:20Z" artistId="{coltrane}" mediaType="album" `+
				`musicBrainzId="`+blueTrainMBID+`" displayAlbumArtist="John Coltrane" displayArtist="John Coltrane">`+
				`<artists id="{coltrane}" name="John Coltrane"></artists><albumArtists id="{coltrane}" name="John Coltrane"></albumArtists>`+
				`<genres name="Jazz"></genres></album></albumList>`, ids...),
		},
		{
			name:  "getStarred",
			query: "getStarred?v=1",
			json:  `"starred":` + emptyStarred,
			xml:   `<starred></starred>`,
		},
		{
			name:  "getStarred2",
			query: "getStarred2?musicFolderId=1",
			json:  `"starred2":` + emptyStarred,
			xml:   `<starred2></starred2>`,
		},
		{
			name:  "getAlbumList2 with no type",
			query: "getAlbumList2?size=5",
			json:  `"error":{"code":10,"message":"Required parameter is missing: type."}`,
		},
		{
			name:  "getAlbumList2 with an unknown type",
			query: "getAlbumList2?type=byMood",
			json:  `"error":{"code":0,"message":"Invalid value for parameter: type."}`,
		},
		{
			name:  "byYear with no fromYear",
			query: "getAlbumList2?type=byYear&toYear=1960",
			json:  `"error":{"code":10,"message":"Required parameter is missing: fromYear."}`,
		},
		{
			name:  "byYear with a toYear that is no number",
			query: "getAlbumList2?type=byYear&fromYear=1950&toYear=later",
			json:  `"error":{"code":0,"message":"Invalid value for parameter: toYear."}`,
		},
		{
			name:  "byGenre with no genre",
			query: "getAlbumList?type=byGenre",
			json:  `"error":{"code":10,"message":"Required parameter is missing: genre."}`,
		},
		{
			name:  "a negative size",
			query: "getAlbumList2?type=newest&size=-1",
			json:  `"error":{"code":0,"message":"Invalid value for parameter: size."}`,
		},
		{
			name:  "a size that is no number",
			query: "getRandomSongs?size=ten",
			json:  `"error":{"code":0,"message":"Invalid value for parameter: size."}`,
		},
		{
			name:  "a negative offset",
			query: "getAlbumList2?type=newest&offset=-3",
			json:  `"error":{"code":0,"message":"Invalid value for parameter: offset."}`,
		},
		{
			name:  "a count that is no number",
			query: "getSongsByGenre?genre=Jazz&count=all",
			json:  `"error":{"code":0,"message":"Invalid value for parameter: count."}`,
		},
		{
			name:  "getSongsByGenre with no genre",
			query: "getSongsByGenre?count=5",
			json:  `"error":{"code":10,"message":"Required parameter is missing: genre."}`,
		},
		{
			name:  "a folder id that is no number",
			query: "getAlbumList2?type=newest&musicFolderId=one",
			json:  `"error":{"code":70,"message":"The requested data was not found."}`,
		},
	})

	// No list shows member anything from other's private shelf.
	private := []string{l.secret.String(), l.secretOne.String(), "Secret Sessions", "Whisper", "Hidden Band"}
	for _, q := range []string{
		"getAlbumList2?type=alphabeticalByName&size=500", "getAlbumList?type=alphabeticalByArtist&size=500",
		"getAlbumList2?type=newest&size=500", "getAlbumList2?type=byYear&fromYear=0&toYear=3000&size=500",
		"getAlbumList2?type=byGenre&genre=Jazz&size=500", "getAlbumList?type=random&size=500",
		"getRandomSongs?size=500", "getRandomSongs?size=500&genre=Jazz", "getSongsByGenre?genre=Jazz&count=500",
	} {
		t.Run("private: "+q, func(t *testing.T) {
			for _, f := range []string{"json", "xml"} {
				body := serve(s, http.MethodGet, "/dubplate/rest/"+q+"&f="+f+"&"+signedIn).Body.String()
				if !strings.Contains(body, `"status":"ok"`) && !strings.Contains(body, `status="ok"`) {
					t.Fatalf("%s (%s) answers %s, want a list", q, f, body)
				}
				for _, p := range private {
					if strings.Contains(body, p) {
						t.Errorf("%s (%s) shows %q from another member's private shelf:\n%s", q, f, p, body)
					}
				}
			}
		})
	}

	// A folder id naming other's private shelf answers what an unknown
	// one answers, byte for byte, on every list that takes one.
	for _, q := range []string{
		"getAlbumList?type=newest", "getAlbumList2?type=alphabeticalByName", "getAlbumList2?type=starred",
		"getAlbumList2?type=highest", "getRandomSongs?size=5", "getSongsByGenre?genre=Jazz", "getStarred?v=1", "getStarred2?v=1",
		"getAlbumList2?type=byYear&fromYear=1950&toYear=1970", "getAlbumList?type=byGenre&genre=Jazz",
		"getAlbumList2?type=alphabeticalByArtist", "getAlbumList?type=random",
		"getRandomSongs?genre=Jazz&fromYear=1950&toYear=1970",
	} {
		for _, f := range []string{"json", "xml"} {
			t.Run("private folder: "+q+" "+f, func(t *testing.T) {
				priv := serve(s, http.MethodGet, "/dubplate/rest/"+q+"&musicFolderId=3&f="+f+"&"+signedIn).Body.String()
				unk := serve(s, http.MethodGet, "/dubplate/rest/"+q+"&musicFolderId=99&f="+f+"&"+signedIn).Body.String()
				if priv != unk {
					t.Errorf("folder 3 answers\n%s\nbut folder 99 answers\n%s", priv, unk)
				}
				if !strings.Contains(priv, `"code":70`) && !strings.Contains(priv, `code="70"`) {
					t.Errorf("folder 3 answers %s, want error 70", priv)
				}
			})
		}
	}
}
