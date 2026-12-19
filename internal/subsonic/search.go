package subsonic

import (
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// searchEndpoints answers a search of the library.
var searchEndpoints = map[string]handler{
	"search2": search2,
	"search3": search3,
}

// defaultSearchCount is how many results of each kind a search returns
// when the request names no count.
const defaultSearchCount = 20

// searchQuery reads c's search parameters. A missing query is error 10
// and a musicFolderId that is no number, unknown, or hidden from the
// member is error 70; either reports false. The query "" (two quotes,
// as some clients send for everything) is the empty query, and a
// trailing * is dropped, so a bare * is too (ledger L-25, L-26). A count
// or offset that is no number takes its default, and a negative one is
// 0, as no answer could tell the member what was wrong with it.
func (c *call) searchQuery() (catalog.SearchQuery, bool) {
	if !c.query.Has("query") {
		c.fail(opensubsonic.CodeMissingParameter, "Required parameter is missing: query.")
		return catalog.SearchQuery{}, false
	}
	text := strings.TrimSpace(c.query.Get("query"))
	if text == `""` {
		text = ""
	}
	q := catalog.SearchQuery{
		Text:    strings.TrimRight(text, "*"),
		Artists: c.page("artist"),
		Albums:  c.page("album"),
		Songs:   c.page("song"),
	}
	if raw := c.query.Get("musicFolderId"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 1 {
			notFound(c)
			return catalog.SearchQuery{}, false
		}
		q.Folder = v
	}
	return q, true
}

// page reads the page of one kind of result from the parameters
// <kind>Count and <kind>Offset.
func (c *call) page(kind string) catalog.Page {
	return catalog.Page{Count: c.count(kind+"Count", defaultSearchCount), Offset: c.count(kind+"Offset", 0)}
}

// count reads the whole number parameter name, def when it is absent or
// no number, and 0 when it is negative.
func (c *call) count(name string, def int) int {
	v, err := strconv.Atoi(c.query.Get(name))
	if err != nil {
		return def
	}
	return max(v, 0)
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

// albumChild is a Child for one album, as the folder browse shows an
// album: a directory whose parent is its artist.
type albumChild struct {
	ID        string `json:"id" xml:"id,attr"`
	Parent    string `json:"parent,omitempty" xml:"parent,attr,omitempty"`
	IsDir     bool   `json:"isDir" xml:"isDir,attr"`
	Title     string `json:"title" xml:"title,attr"`
	Album     string `json:"album" xml:"album,attr"`
	Artist    string `json:"artist,omitempty" xml:"artist,attr,omitempty"`
	Year      int    `json:"year,omitempty" xml:"year,attr,omitempty"`
	Genre     string `json:"genre,omitempty" xml:"genre,attr,omitempty"`
	Duration  int    `json:"duration" xml:"duration,attr"`
	Created   string `json:"created" xml:"created,attr"`
	AlbumID   string `json:"albumId" xml:"albumId,attr"`
	ArtistID  string `json:"artistId,omitempty" xml:"artistId,attr,omitempty"`
	MediaType string `json:"mediaType" xml:"mediaType,attr"`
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
		albumID, artistID := a.ID.String(), wireID(a.Artist)
		out.Album = append(out.Album, albumChild{
			ID: albumID, Parent: artistID, IsDir: true, Title: a.Title, Album: a.Title, Artist: a.ArtistName,
			Year: a.Year, Genre: a.Genre, Duration: a.Duration, Created: wireTime(a.Admitted), AlbumID: albumID,
			ArtistID: artistID, MediaType: "album",
		})
	}
	for _, s := range found.Songs {
		out.Song = append(out.Song, wireSong(s))
	}
	c.reply(opensubsonic.Payload{Name: "searchResult2", Value: out})
}
