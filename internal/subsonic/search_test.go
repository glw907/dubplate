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

// searchLibrary is the browse fixture with two albums more. Homogenic,
// in the group Library, is by Björk, whose sort key "bjork" is folded
// as admission folds it through the transliteration table, and holds
// Hunter, Abacus, and A Hunted Song. Abandoned Tapes, on other's private Secret shelf,
// is by Hidden Band and holds Absent. It credits Björk second, so a
// search that finds her must count and list only Homogenic.
type searchLibrary struct {
	*library
	homogenic, abandoned   id.ID
	hunter, abacus, absent id.ID
	bjork                  id.ID
}

func openSearchLibrary(t *testing.T) *searchLibrary {
	t.Helper()
	l := &searchLibrary{
		library:   openLibrary(t),
		homogenic: mustID("a0000000000000000000000000000004"),
		abandoned: mustID("a0000000000000000000000000000005"),
		hunter:    mustID("70000000000000000000000000000005"),
		abacus:    mustID("70000000000000000000000000000006"),
		absent:    mustID("70000000000000000000000000000007"),
	}
	other := mustID("e0000000000000000000000000000002")
	bjork := catalog.Credit{Name: "Björk", SortName: "Björk", SortKey: "bjork"}
	hidden := catalog.Credit{Name: "Hidden Band", SortName: "Hidden Band", SortKey: "hidden band"}
	albums := []struct {
		album  catalog.Album
		tracks []catalog.Track
	}{
		{
			catalog.Album{ID: l.homogenic, Collection: mustID("c0000000000000000000000000000001"),
				Title: "Homogenic", Artist: "Björk", TitleSortKey: "homogenic", ArtistSortKey: "bjork",
				Artists: []catalog.Credit{bjork}, RelDir: "Björk/Homogenic"},
			[]catalog.Track{
				{ID: l.hunter, Track: 1, Title: "Hunter", TitleSortKey: "hunter", RelPath: "Björk/Homogenic/01 Hunter.flac"},
				{ID: l.abacus, Track: 2, Title: "Abacus", TitleSortKey: "abacus", RelPath: "Björk/Homogenic/02 Abacus.flac"},
				{ID: id.New(), Track: 3, Title: "A Hunted Song", TitleSortKey: "a hunted song", RelPath: "Björk/Homogenic/03 A Hunted Song.flac"},
			},
		},
		{
			catalog.Album{ID: l.abandoned, Collection: mustID("c0000000000000000000000000000003"),
				Title: "Abandoned Tapes", Artist: "Hidden Band", TitleSortKey: "abandoned tapes", ArtistSortKey: "hidden band",
				Artists: []catalog.Credit{hidden, bjork}, RelDir: "Hidden Band/Abandoned Tapes"},
			[]catalog.Track{
				{ID: l.absent, Track: 1, Title: "Absent", TitleSortKey: "absent", RelPath: "Hidden Band/Abandoned Tapes/01 Absent.flac"},
			},
		},
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	err := l.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		for i, a := range albums {
			sub := id.New()
			if _, err := tx.Exec(ctx, `INSERT INTO submissions (id, user_id, collection_id, verdict_unit, container, state,
				source, declared_bytes, reserved_bytes, created_at, updated_at)
				VALUES (?, ?, ?, 'album', 'files', 'admitted', 'bought', 1, 0, 1, 1)`, sub, other, a.album.Collection); err != nil {
				return err
			}
			a.album.Submission, a.album.Source, a.album.DiscTotal = sub, "bought", 1
			a.album.User = identity.UserID(other[:])
			a.album.AlbumKey = bytes.Repeat([]byte{byte(0x40 + i)}, 32)
			if err := catalog.AddAlbum(ctx, tx, a.album, 1700000300000000); err != nil {
				return err
			}
			for j, tr := range a.tracks {
				tr.Disc, tr.Artist = 1, a.album.Artist
				tr.Size, tr.SampleRate, tr.BitsPerSample, tr.Channels, tr.Samples = 1000, 44100, 16, 2, 44100
				tr.AudioKey = bytes.Repeat([]byte{byte(0x40 + i*16 + j)}, 16)
				tr.FileHash = bytes.Repeat([]byte{byte(0x40 + i*16 + j)}, 32)
				if err := catalog.AddTrack(ctx, tx, a.album, tr); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("plant the search albums: %v", err)
	}
	l.bjork = l.creditOf(t, l.homogenic)
	return l
}

// searchNames is what one search answered, by name: each artist's
// name, each album's, and each song's title, in answer order.
type searchNames struct {
	Artists, Albums, Songs []string
}

// searchFor runs query against s as member and returns the names of
// what it answered, under payload, searchResult2 or searchResult3.
func searchFor(t *testing.T, s *Server, payload, query string) searchNames {
	t.Helper()
	method := strings.TrimPrefix(payload, "searchResult")
	body := serve(s, http.MethodGet, "/dubplate/rest/search"+method+"?f=json&"+query+"&"+signedIn).Body.Bytes()
	var env map[string]map[string]json.RawMessage
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	var result struct {
		Artist []struct{ Name string }
		Album  []struct{ Name, Title string }
		Song   []struct{ Title string }
	}
	raw, ok := env["subsonic-response"][payload]
	if !ok {
		t.Fatalf("%s answered no %s: %s", query, payload, body)
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	got := searchNames{Artists: []string{}, Albums: []string{}, Songs: []string{}}
	for _, a := range result.Artist {
		got.Artists = append(got.Artists, a.Name)
	}
	for _, a := range result.Album {
		got.Albums = append(got.Albums, a.Name+a.Title)
	}
	for _, s := range result.Song {
		got.Songs = append(got.Songs, s.Title)
	}
	return got
}

// TestSearch proves search finds what browse shows and nothing it
// hides. Fixture state: populated, the browse library and the two
// search albums; member sees the group Library and its own Demo Tape
// shelf, and other's Secret shelf holds Secret Sessions and Abandoned
// Tapes, which no answer may name.
//
// Mutations: the prefix pass removed fails "ab by prefix"; the
// visibility scope dropped fails every privacy case.
func TestSearch(t *testing.T) {
	l := openSearchLibrary(t)
	s := l.server()
	none := []string{}
	tests := []struct {
		name, payload, query string
		want                 searchNames
	}{
		{
			name: "Bjork finds Björk and her album", payload: "searchResult3", query: "query=Bjork",
			want: searchNames{Artists: []string{"Björk"}, Albums: []string{"Homogenic"}, Songs: none},
		},
		{
			name: "Björk as written finds her", payload: "searchResult3", query: "query=Bj%C3%B6rk",
			want: searchNames{Artists: []string{"Björk"}, Albums: []string{"Homogenic"}, Songs: none},
		},
		{
			name: "ab by prefix", payload: "searchResult3", query: "query=ab",
			want: searchNames{Artists: none, Albums: none, Songs: []string{"Abacus"}},
		},
		{
			name: "a name in display order", payload: "searchResult3", query: "query=john+coltrane",
			want: searchNames{Artists: []string{"John Coltrane"}, Albums: []string{"Blue Train"}, Songs: none},
		},
		{
			name: "a word inside a title", payload: "searchResult3", query: "query=otice",
			want: searchNames{Artists: none, Albums: none, Songs: []string{"Moment's Notice"}},
		},
		{
			name: "a prefix ranks first", payload: "searchResult3", query: "query=hunt",
			want: searchNames{Artists: none, Albums: none, Songs: []string{"Hunter", "A Hunted Song"}},
		},
		{
			name: "another member's private artist", payload: "searchResult3", query: "query=hidden",
			want: searchNames{Artists: none, Albums: none, Songs: none},
		},
		{
			name: "another member's private titles", payload: "searchResult3", query: "query=secret",
			want: searchNames{Artists: none, Albums: none, Songs: none},
		},
		{
			name: "the empty query", payload: "searchResult3", query: "query=",
			want: searchNames{
				Artists: []string{"Björk", "John Coltrane", "Night Owls"},
				Albums:  []string{"Blue Train", "Demo Tape", "Homogenic"},
				Songs:   []string{"A Hunted Song", "Abacus", "Blue Train", "Hoot", "Hunter", "Moment's Notice"},
			},
		},
		{
			name: "the two-quote query", payload: "searchResult3", query: "query=%22%22&artistCount=0&albumCount=0",
			want: searchNames{Artists: none, Albums: none, Songs: []string{"A Hunted Song", "Abacus", "Blue Train", "Hoot", "Hunter", "Moment's Notice"}},
		},
		{
			name: "a bare star", payload: "searchResult3", query: "query=*&songCount=0&albumCount=0",
			want: searchNames{Artists: []string{"Björk", "John Coltrane", "Night Owls"}, Albums: none, Songs: none},
		},
		{
			name: "one folder", payload: "searchResult3", query: "query=&musicFolderId=2",
			want: searchNames{Artists: []string{"Night Owls"}, Albums: []string{"Demo Tape"}, Songs: []string{"Hoot"}},
		},
		{
			name: "a control character is a space", payload: "searchResult3", query: "query=bj%00ork",
			want: searchNames{Artists: []string{"Björk"}, Albums: []string{"Homogenic"}, Songs: none},
		},
		{
			// Each of the first eight distinct words matches Björk. The
			// cap drops the word after them, which matches nothing.
			name: "words past the eighth are dropped", payload: "searchResult3",
			query: "query=bjork+bjor+jork+bjo+jor+ork+bj%C3%B6rk+bj%C3%B6+bjork+zzz",
			want:  searchNames{Artists: []string{"Björk"}, Albums: []string{"Homogenic"}, Songs: none},
		},
		{
			name: "search2", payload: "searchResult2", query: "query=Bjork",
			want: searchNames{Artists: []string{"Björk"}, Albums: []string{"Homogenic"}, Songs: none},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := searchFor(t, s, tt.payload, tt.query)
			if !slices.Equal(got.Artists, tt.want.Artists) || !slices.Equal(got.Albums, tt.want.Albums) ||
				!slices.Equal(got.Songs, tt.want.Songs) {
				t.Errorf("%s answered %q, want %q", tt.query, got, tt.want)
			}
		})
	}

	t.Run("the empty query pages the whole library", func(t *testing.T) {
		var songs []string
		for _, offset := range []string{"0", "2", "4", "6", "8"} {
			got := searchFor(t, s, "searchResult3", "query=&artistCount=0&albumCount=0&songCount=2&songOffset="+offset)
			songs = append(songs, got.Songs...)
		}
		want := []string{"A Hunted Song", "Abacus", "Blue Train", "Hoot", "Hunter", "Moment's Notice"}
		if !slices.Equal(songs, want) {
			t.Errorf("pages joined = %q, want %q", songs, want)
		}
	})

	ids := []string{
		"{bjork}", l.bjork.String(), "{homogenic}", l.homogenic.String(),
	}
	runBrowse(t, s, []browseCase{
		{
			name:  "search3's body",
			query: "search3?query=Bjork",
			json: r(`"searchResult3":{"artist":[{"id":"{bjork}","name":"Björk","coverArt":"{bjork}","albumCount":1,"musicBrainzId":"",`+
				`"sortName":"Björk"}],"album":[{"id":"{homogenic}","name":"Homogenic","artist":"Björk","artistId":"{bjork}",`+
				`"coverArt":"{homogenic}","songCount":3,"duration":3,"created":"2023-11-14T22:18:20Z","version":"","genres":[],`+
				`"musicBrainzId":"","discTitles":[],"originalReleaseDate":{},"releaseDate":{},"releaseTypes":["album"],"isCompilation":false,"recordLabels":[],`+
				`"moods":[],"artists":[{"id":"{bjork}","name":"Björk"}],"displayArtist":"Björk","explicitStatus":""}],"song":[]}`, ids...),
			xml: r(`<searchResult3><artist id="{bjork}" name="Björk" coverArt="{bjork}" albumCount="1" sortName="Björk"></artist>`+
				`<album id="{homogenic}" name="Homogenic" artist="Björk" artistId="{bjork}" coverArt="{homogenic}" songCount="3" duration="3" `+
				`created="2023-11-14T22:18:20Z" isCompilation="false" displayArtist="Björk"><releaseTypes>album</releaseTypes><artists id="{bjork}" name="Björk"></artists></album>`+
				`</searchResult3>`, ids...),
		},
		{
			name:  "search2's body",
			query: "search2?query=Bjork",
			json: r(`"searchResult2":{"artist":[{"id":"{bjork}","name":"Björk"}],"album":[{"id":"{homogenic}","parent":"{bjork}",`+
				`"isDir":true,"title":"Homogenic","album":"Homogenic","artist":"Björk","coverArt":"{homogenic}","duration":3,`+
				`"created":"2023-11-14T22:18:20Z","artistId":"{bjork}","mediaType":"album","musicBrainzId":"",`+
				`"artists":[{"id":"{bjork}","name":"Björk"}],"albumArtists":[{"id":"{bjork}","name":"Björk"}],`+
				`"displayAlbumArtist":"Björk","bpm":0,"comment":"","isrc":[],"genres":[],"replayGain":{},"moods":[],`+
				`"displayArtist":"Björk","contributors":[],"displayComposer":"","explicitStatus":"","groupings":[],"works":[],`+
				`"movements":[]}],"song":[]}`, ids...),
			xml: r(`<searchResult2><artist id="{bjork}" name="Björk"></artist><album id="{homogenic}" parent="{bjork}" isDir="true" `+
				`title="Homogenic" album="Homogenic" artist="Björk" coverArt="{homogenic}" duration="3" created="2023-11-14T22:18:20Z" `+
				`artistId="{bjork}" mediaType="album" displayAlbumArtist="Björk" displayArtist="Björk"><artists id="{bjork}" name="Björk"></artists>`+
				`<albumArtists id="{bjork}" name="Björk"></albumArtists></album>`+
				`</searchResult2>`, ids...),
		},
		{
			name:  "no query",
			query: "search3?v=1",
			json:  `"error":{"code":10,"message":"Required parameter is missing: query."}`,
		},
		{
			name:  "a negative count",
			query: "search3?query=&songCount=-1",
			json:  `"error":{"code":0,"message":"Invalid value for parameter: songCount."}`,
		},
	})

	t.Run("another member's private folder answers as an unknown one", func(t *testing.T) {
		priv := serve(s, http.MethodGet, "/dubplate/rest/search3?query=&musicFolderId=3&f=json&"+signedIn).Body.String()
		unk := serve(s, http.MethodGet, "/dubplate/rest/search3?query=&musicFolderId=99&f=json&"+signedIn).Body.String()
		if priv != unk || !strings.Contains(priv, `"code":70`) {
			t.Errorf("folder 3 answers %s; folder 99 answers %s; want both error 70", priv, unk)
		}
	})
}
