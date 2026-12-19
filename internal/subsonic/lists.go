package subsonic

import (
	"strconv"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// listsEndpoints answers the album and song lists. Stars, ratings, and
// plays are per-member state the server does not keep yet, so the lists
// built from them answer empty.
var listsEndpoints = map[string]handler{
	"getAlbumList":    getAlbumList,
	"getAlbumList2":   getAlbumList2,
	"getRandomSongs":  getRandomSongs,
	"getSongsByGenre": getSongsByGenre,
	"getStarred":      getStarred("starred"),
	"getStarred2":     getStarred("starred2"),
}

// maxListSize bounds a list's size or count: a larger one is cut to it,
// so no request reads an unbounded list.
const maxListSize = 500

// listTypes maps getAlbumList's type to its order. A type mapped to
// emptyList is built from per-member state and answers no albums.
var listTypes = map[string]catalog.AlbumOrder{
	"alphabeticalByName":   catalog.ByName,
	"alphabeticalByArtist": catalog.ByArtist,
	"newest":               catalog.Newest,
	"byYear":               catalog.ByYear,
	"byGenre":              catalog.ByGenre,
	"random":               catalog.Random,
	"highest":              emptyList,
	"frequent":             emptyList,
	"recent":               emptyList,
	"starred":              emptyList,
}

// emptyList is the order of a list type that answers no albums.
const emptyList catalog.AlbumOrder = -1

// invalid answers c's parameter name as holding a value it cannot take.
func (c *call) invalid(name string) {
	c.fail(opensubsonic.CodeGeneric, "Invalid value for parameter: "+name+".")
}

// missing answers c's required parameter name as absent.
func (c *call) missing(name string) {
	c.fail(opensubsonic.CodeMissingParameter, "Required parameter is missing: "+name+".")
}

// size reads c's page size from parameter name: 10 when absent, cut to
// [maxListSize]. A negative one, or one that is no number, is answered
// as error 0, and reports false.
func (c *call) size(name string) (int, bool) {
	raw := c.query.Get(name)
	if raw == "" {
		return 10, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		c.invalid(name)
		return 0, false
	}
	return min(n, maxListSize), true
}

// offset reads c's offset: 0 when absent. A negative one, or one that is
// no number, is answered as error 0, and reports false.
func (c *call) offset() (int, bool) {
	raw := c.query.Get("offset")
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		c.invalid("offset")
		return 0, false
	}
	return n, true
}

// folder reads c's musicFolderId: 0 when absent. One that is no positive
// number is answered as error 70, as an unknown folder is, and reports
// false.
func (c *call) folder() (int64, bool) {
	raw := c.query.Get("musicFolderId")
	if raw == "" {
		return 0, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 {
		notFound(c)
		return 0, false
	}
	return v, true
}

// year reads c's year parameter name, nil when absent. One that is no
// number is answered as error 0, and reports false.
func (c *call) year(name string) (*int, bool) {
	raw := c.query.Get(name)
	if raw == "" {
		return nil, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		c.invalid(name)
		return nil, false
	}
	return &n, true
}

// albumList answers the page of albums c's type, size, offset, and
// musicFolderId name, or answers the refusal itself and reports false.
func albumList(c *call) ([]catalog.AlbumView, bool) {
	kind := c.query.Get("type")
	if kind == "" {
		c.missing("type")
		return nil, false
	}
	order, known := listTypes[kind]
	if !known {
		c.invalid("type")
		return nil, false
	}
	size, ok := c.size("size")
	if !ok {
		return nil, false
	}
	offset, ok := c.offset()
	if !ok {
		return nil, false
	}
	folder, ok := c.folder()
	if !ok {
		return nil, false
	}
	q := catalog.AlbumQuery{Order: order, Folder: folder, Size: size, Offset: offset}
	switch order {
	case emptyList:
		// A page of no albums still checks the folder, so an empty list
		// answers a hidden folder as every other list does.
		q.Order, q.Size = catalog.ByName, 0
	case catalog.ByYear:
		for _, p := range []struct {
			name string
			to   *int
		}{{"fromYear", &q.FromYear}, {"toYear", &q.ToYear}} {
			y, ok := c.year(p.name)
			if !ok {
				return nil, false
			}
			if y == nil {
				c.missing(p.name)
				return nil, false
			}
			*p.to = *y
		}
	case catalog.ByGenre:
		if q.Genre = c.query.Get("genre"); q.Genre == "" {
			c.missing("genre")
			return nil, false
		}
	}
	albums, err := catalog.AlbumList(c.r.Context(), c.s.cfg.Store, c.viewer(), q)
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	return albums, true
}

// albumChild is an album as a Child, the form getAlbumList answers.
// Folder browsing is not offered, so an album's parent is its artist.
type albumChild struct {
	ID            string `json:"id" xml:"id,attr"`
	Parent        string `json:"parent,omitempty" xml:"parent,attr,omitempty"`
	IsDir         bool   `json:"isDir" xml:"isDir,attr"`
	Title         string `json:"title" xml:"title,attr"`
	Album         string `json:"album" xml:"album,attr"`
	Artist        string `json:"artist" xml:"artist,attr"`
	Year          int    `json:"year,omitempty" xml:"year,attr,omitempty"`
	Genre         string `json:"genre,omitempty" xml:"genre,attr,omitempty"`
	Duration      int    `json:"duration" xml:"duration,attr"`
	Created       string `json:"created" xml:"created,attr"`
	ArtistID      string `json:"artistId,omitempty" xml:"artistId,attr,omitempty"`
	MediaType     string `json:"mediaType" xml:"mediaType,attr"`
	MusicBrainzID string `json:"musicBrainzId" xml:"musicBrainzId,attr,omitempty"`
}

type albumChildren struct {
	Album []albumChild `json:"album" xml:"album"`
}

func getAlbumList(c *call) {
	albums, ok := albumList(c)
	if !ok {
		return
	}
	out := albumChildren{Album: []albumChild{}}
	for _, a := range albums {
		artist := wireID(a.Artist)
		out.Album = append(out.Album, albumChild{
			ID: a.ID.String(), Parent: artist, IsDir: true, Title: a.Title, Album: a.Title, Artist: a.ArtistName,
			Year: a.Year, Genre: a.Genre, Duration: a.Duration, Created: wireTime(a.Admitted), ArtistID: artist,
			MediaType: "album", MusicBrainzID: a.MBID,
		})
	}
	c.reply(opensubsonic.Payload{Name: "albumList", Value: out})
}

type albumList2 struct {
	Album []album `json:"album" xml:"album"`
}

func getAlbumList2(c *call) {
	albums, ok := albumList(c)
	if !ok {
		return
	}
	out := albumList2{Album: []album{}}
	for _, a := range albums {
		out.Album = append(out.Album, wireAlbum(a))
	}
	c.reply(opensubsonic.Payload{Name: "albumList2", Value: out})
}

type songs struct {
	Song []song `json:"song" xml:"song"`
}

// replySongs answers list under the payload element name.
func (c *call) replySongs(name string, list []catalog.SongView) {
	out := songs{Song: []song{}}
	for _, s := range list {
		out.Song = append(out.Song, wireSong(s))
	}
	c.reply(opensubsonic.Payload{Name: name, Value: out})
}

// getRandomSongs answers size tracks at random, narrowed by genre, by
// fromYear and toYear, each optional, and by musicFolderId. The method
// takes no offset: a second random page is a second request.
func getRandomSongs(c *call) {
	size, ok := c.size("size")
	if !ok {
		return
	}
	folder, ok := c.folder()
	if !ok {
		return
	}
	q := catalog.SongQuery{Folder: folder, Size: size, Genre: c.query.Get("genre")}
	if q.FromYear, ok = c.year("fromYear"); !ok {
		return
	}
	if q.ToYear, ok = c.year("toYear"); !ok {
		return
	}
	list, err := catalog.RandomSongs(c.r.Context(), c.s.cfg.Store, c.viewer(), q)
	if err != nil {
		c.readFailed(err)
		return
	}
	c.replySongs("randomSongs", list)
}

// getSongsByGenre answers a page of the tracks carrying genre. Its page
// size is the count parameter.
func getSongsByGenre(c *call) {
	genre := c.query.Get("genre")
	if genre == "" {
		c.missing("genre")
		return
	}
	size, ok := c.size("count")
	if !ok {
		return
	}
	offset, ok := c.offset()
	if !ok {
		return
	}
	folder, ok := c.folder()
	if !ok {
		return
	}
	list, err := catalog.SongsByGenre(c.r.Context(), c.s.cfg.Store, c.viewer(),
		catalog.SongQuery{Folder: folder, Size: size, Offset: offset, Genre: genre})
	if err != nil {
		c.readFailed(err)
		return
	}
	c.replySongs("songsByGenre", list)
}

// starred is a Starred or Starred2. Nothing is starred until the server
// keeps stars, so every list is empty and one type serves both.
type starred struct {
	Artist []artist `json:"artist" xml:"artist"`
	Album  []album  `json:"album" xml:"album"`
	Song   []song   `json:"song" xml:"song"`
}

// getStarred answers an empty Starred under the payload element name,
// after checking musicFolderId as every other list does.
func getStarred(name string) handler {
	return func(c *call) {
		folder, ok := c.folder()
		if !ok {
			return
		}
		if _, err := catalog.AlbumList(c.r.Context(), c.s.cfg.Store, c.viewer(), catalog.AlbumQuery{Folder: folder}); err != nil {
			c.readFailed(err)
			return
		}
		c.reply(opensubsonic.Payload{Name: name, Value: starred{Artist: []artist{}, Album: []album{}, Song: []song{}}})
	}
}
