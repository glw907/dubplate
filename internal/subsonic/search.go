package subsonic

import (
	"strings"
	"unicode"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// searchEndpoints answers a search of the library.
var searchEndpoints = map[string]handler{
	"search2": search2,
	"search3": search3,
}

// defaultSearchCount is how many results of each kind a search returns
// when the request names no count, and maxSearchCount the most it
// returns whatever the count. A client syncing the whole library pages
// through it with the empty query, and Rufin's pages are 500.
const (
	defaultSearchCount = 20
	maxSearchCount     = 5000
)

// maxQueryRunes is the longest query text a search reads; the rest is
// dropped, so one request cannot hand the index an unbounded match.
const maxQueryRunes = 256

// searchQuery reads c's search parameters, or answers the refusal
// itself and reports false: a missing query is error 10, a count or
// offset that is negative or no number is error 0, and a musicFolderId
// that is no positive number is error 70. The query "" (two quotes, as
// some clients send for everything) is the empty query, and a trailing
// * is dropped, so a bare * is too (ledger L-25, L-26). A control
// character in the query is a space, and a count past maxSearchCount is
// cut to it.
func (c *call) searchQuery() (catalog.SearchQuery, bool) {
	if !c.query.Has("query") {
		c.missing("query")
		return catalog.SearchQuery{}, false
	}
	runes := []rune(c.query.Get("query"))
	runes = runes[:min(len(runes), maxQueryRunes)]
	for i, r := range runes {
		if unicode.IsControl(r) {
			runes[i] = ' '
		}
	}
	text := strings.TrimSpace(string(runes))
	if text == `""` {
		text = ""
	}
	q := catalog.SearchQuery{Text: strings.TrimRight(text, "*")}
	for _, p := range []struct {
		kind string
		page *catalog.Page
	}{{"artist", &q.Artists}, {"album", &q.Albums}, {"song", &q.Songs}} {
		var ok bool
		if p.page.Count, ok = c.count(p.kind+"Count", defaultSearchCount); !ok {
			return catalog.SearchQuery{}, false
		}
		if p.page.Offset, ok = c.count(p.kind+"Offset", 0); !ok {
			return catalog.SearchQuery{}, false
		}
		p.page.Count = min(p.page.Count, maxSearchCount)
	}
	var ok bool
	q.Folder, ok = c.folder()
	return q, ok
}

// search runs c's search, answering a failure itself.
func (c *call) search() (catalog.Found, bool) {
	q, ok := c.searchQuery()
	if !ok {
		return catalog.Found{}, false
	}
	found, err := catalog.Search(c.r.Context(), c.s.cfg.Store, c.viewer(), q)
	if err != nil {
		c.readFailed(err)
		return catalog.Found{}, false
	}
	return found, true
}

type searchResult3 struct {
	Artist []artist `json:"artist" xml:"artist"`
	Album  []album  `json:"album" xml:"album"`
	Song   []song   `json:"song" xml:"song"`
}

// search3 answers by artist, album, and song, as the ID3 browse does.
func search3(c *call) {
	found, ok := c.search()
	if !ok {
		return
	}
	out := searchResult3{Artist: []artist{}, Album: []album{}, Song: []song{}}
	for _, a := range found.Artists {
		out.Artist = append(out.Artist, wireArtist(a))
	}
	for _, a := range found.Albums {
		out.Album = append(out.Album, wireAlbum(a))
	}
	for _, s := range found.Songs {
		out.Song = append(out.Song, wireSong(s))
	}
	c.reply(opensubsonic.Payload{Name: "searchResult3", Value: out})
}

// folderArtist is an Artist, the folder browse's artist: an id and a
// name.
type folderArtist struct {
	ID   string `json:"id" xml:"id,attr"`
	Name string `json:"name" xml:"name,attr"`
}

type searchResult2 struct {
	Artist []folderArtist `json:"artist" xml:"artist"`
	Album  []albumChild   `json:"album" xml:"album"`
	Song   []song         `json:"song" xml:"song"`
}

// search2 answers what search3 finds in the folder browse's shapes.
// Folder browsing is not offered, so each id is the one the ID3 browse
// knows.
func search2(c *call) {
	found, ok := c.search()
	if !ok {
		return
	}
	out := searchResult2{Artist: []folderArtist{}, Album: []albumChild{}, Song: []song{}}
	for _, a := range found.Artists {
		out.Artist = append(out.Artist, folderArtist{ID: a.ID.String(), Name: a.Name})
	}
	for _, a := range found.Albums {
		w := wireAlbum(a)
		out.Album = append(out.Album, albumChild{
			ID: w.ID, Parent: w.ArtistID, IsDir: true, Title: w.Name, Album: w.Name, Artist: w.Artist,
			Year: w.Year, Genre: w.Genre, Duration: w.Duration, Created: w.Created, ArtistID: w.ArtistID,
			MediaType: "album", MusicBrainzID: w.MusicBrainzID,
		})
	}
	for _, s := range found.Songs {
		out.Song = append(out.Song, wireSong(s))
	}
	c.reply(opensubsonic.Payload{Name: "searchResult2", Value: out})
}
