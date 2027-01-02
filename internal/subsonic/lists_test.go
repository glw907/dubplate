package subsonic

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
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
	other := mustID("e0000000000000000000000000000002")
	libraryColl := mustID("c0000000000000000000000000000001")
	year := func(y int) *int { return &y }
	albums := []struct {
		id                         id.ID
		title, artist, artistSort  string
		year                       *int
		at                         int64
		trackTitle, genre, relPath string
		credits                    []catalog.Credit
	}{
		{l.kindOfBlue, "Kind of Blue", "Miles Davis", "", year(1959), 1700000050000000, "So What", "Jazz", "Miles Davis/Kind of Blue/01 So What.flac", nil},
		{l.abbeyRoad, "Abbey Road", "The Beatles", "Beatles, The", year(1969), 1700000150000000, "Come Together", "Rock", "The Beatles/Abbey Road/01 Come Together.flac", nil},
		{l.loveSupreme, "A Love Supreme", "John Coltrane", "", year(1965), 1700000300000000, "Acknowledgement", "Jazz", "John Coltrane/A Love Supreme/01 Acknowledgement.flac",
			[]catalog.Credit{{MBID: coltraneMBID, Name: "John Coltrane", SortName: "Coltrane, John", SortKey: "coltrane, john"}}},
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := l.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for i, a := range albums {
			sub := id.New()
			if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
				source, declared_bytes, reserved_bytes, created_at, updated_at)
				VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, sub, other, libraryColl); err != nil {
				return err
			}
			al := catalog.Album{ID: a.id, Collection: libraryColl, User: identity.UserID(other[:]), Submission: sub,
				Source: "bought", Title: a.title, Artist: a.artist, Year: a.year, DiscTotal: 1, Artists: a.credits,
				RelDir: a.artist + "/" + a.title, AlbumKey: bytes.Repeat([]byte{byte(0x40 + i)}, 32),
				TitleSortKey: catalog.SortKey(a.title, "", nil), ArtistSortKey: catalog.SortKey(a.artist, a.artistSort, nil)}
			if err := catalog.AddAlbum(ctx, tx, al, a.at); err != nil {
				return err
			}
			tr := catalog.Track{ID: id.New(), RelPath: a.relPath, Disc: 1, Track: 1, Title: a.trackTitle, Artist: a.artist,
				Genre: a.genre, Size: 1000, SampleRate: 44100, BitsPerSample: 16, Channels: 2, Samples: 44100,
				TitleSortKey: catalog.SortKey(a.trackTitle, "", nil), AudioKey: bytes.Repeat([]byte{byte(0x40 + i)}, 16),
				FileHash: bytes.Repeat([]byte{byte(0x40 + i)}, 32)}
			if err := catalog.AddTrack(ctx, tx, al, tr); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant the lists library: %v", err)
	}
	return l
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
