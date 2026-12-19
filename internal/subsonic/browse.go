package subsonic

import (
	"errors"
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// browseEndpoints walks the library by artist, album, and song. Folder
// browsing is not offered, so getIndexes answers an empty index and
// getMusicDirectory knows no id.
var browseEndpoints = map[string]handler{
	"getMusicFolders":   getMusicFolders,
	"getIndexes":        getIndexes,
	"getMusicDirectory": notFound,
	"getGenres":         getGenres,
	"getArtists":        getArtists,
	"getArtist":         getArtist,
	"getAlbum":          getAlbum,
	"getSong":           getSong,
	"getAlbumInfo":      notYet,
	"getAlbumInfo2":     notYet,
	"getScanStatus":     getScanStatus,
	"startScan":         getScanStatus,

	// dubplate holds no outside artist data, so these are empty.
	"getArtistInfo":    empty("artistInfo"),
	"getArtistInfo2":   empty("artistInfo2"),
	"getTopSongs":      empty("topSongs"),
	"getSimilarSongs":  empty("similarSongs"),
	"getSimilarSongs2": empty("similarSongs2"),
}

// codeNotFound is error 70: the requested data was not found.
const codeNotFound opensubsonic.Code = 70

// notFoundMessage is error 70's one text. An id the server never issued,
// a malformed one, and one in a collection the member cannot see all
// answer it, so no answer tells them apart.
const notFoundMessage = "The requested data was not found."

func notFound(c *call) { c.fail(codeNotFound, notFoundMessage) }

func getIndexes(c *call) {
	c.reply(opensubsonic.Payload{Name: "indexes", Value: opensubsonic.Indexes{}})
}

// empty answers an ok envelope whose payload element is name with
// nothing in it.
func empty(name string) handler {
	return func(c *call) { c.reply(opensubsonic.Payload{Name: name, Value: opensubsonic.Empty{}}) }
}

// viewer is the member c answers for, as the catalog's reads take it.
func (c *call) viewer() catalog.Viewer { return catalog.Viewer(c.member.Username) }

// id reads c's id parameter. A missing one is answered as error 10 and a
// malformed one as error 70, and either reports false.
func (c *call) id() (id.ID, bool) {
	raw := c.query.Get("id")
	if raw == "" {
		c.fail(opensubsonic.CodeMissingParameter, "Required parameter is missing: id.")
		return id.ID{}, false
	}
	v, err := id.Parse(raw)
	if err != nil {
		notFound(c)
		return id.ID{}, false
	}
	return v, true
}

// readFailed answers err from a catalog read: [catalog.ErrNotFound] as
// error 70, and any other error, logged, as error 0.
func (c *call) readFailed(err error) {
	if errors.Is(err, catalog.ErrNotFound) {
		notFound(c)
		return
	}
	c.s.cfg.Logger.Error("subsonic: read the catalog", "method", c.method, "error", err)
	c.fail(opensubsonic.CodeGeneric, "The server could not read the library.")
}

// wireTime is t as the wire's dateTime, to the second, in UTC.
func wireTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// wireID is v on the wire, or "" for the zero id.
func wireID(v id.ID) string {
	if v.IsZero() {
		return ""
	}
	return v.String()
}

type musicFolder struct {
	ID   int64  `json:"id" xml:"id,attr"`
	Name string `json:"name" xml:"name,attr"`
}

type musicFolders struct {
	MusicFolder []musicFolder `json:"musicFolder" xml:"musicFolder"`
}

func getMusicFolders(c *call) {
	folders, err := catalog.MusicFolders(c.r.Context(), c.s.cfg.Store, c.viewer())
	if err != nil {
		c.readFailed(err)
		return
	}
	out := musicFolders{MusicFolder: []musicFolder{}}
	for _, f := range folders {
		out.MusicFolder = append(out.MusicFolder, musicFolder{ID: f.WireID, Name: f.Name})
	}
	c.reply(opensubsonic.Payload{Name: "musicFolders", Value: out})
}

// artist is an ArtistID3. musicBrainzId and sortName are OpenSubsonic
// additions: JSON carries each, empty or not, and XML omits an empty one.
type artist struct {
	ID            string `json:"id" xml:"id,attr"`
	Name          string `json:"name" xml:"name,attr"`
	AlbumCount    int    `json:"albumCount" xml:"albumCount,attr"`
	MusicBrainzID string `json:"musicBrainzId" xml:"musicBrainzId,attr,omitempty"`
	SortName      string `json:"sortName" xml:"sortName,attr,omitempty"`
}

func wireArtist(a catalog.Artist) artist {
	return artist{ID: a.ID.String(), Name: a.Name, AlbumCount: a.AlbumCount, MusicBrainzID: a.MBID, SortName: a.SortName}
}

type index struct {
	Name   string   `json:"name" xml:"name,attr"`
	Artist []artist `json:"artist" xml:"artist"`
}

type artists struct {
	IgnoredArticles string  `json:"ignoredArticles" xml:"ignoredArticles,attr"`
	Index           []index `json:"index" xml:"index"`
}

// indexName is the index an artist sorted under sortKey files under:
// its first letter, upper case, or "#" for any other first character.
func indexName(sortKey string) string {
	r, _ := utf8.DecodeRuneInString(sortKey)
	if r < unicode.MaxASCII && unicode.IsLetter(r) {
		return string(unicode.ToUpper(r))
	}
	return "#"
}

// getArtists answers every artist the member can see, filed by index.
// A musicFolderId narrows it to one collection; one that is no number,
// unknown, or hidden from the member is error 70.
func getArtists(c *call) {
	var folder int64
	if raw := c.query.Get("musicFolderId"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 1 {
			notFound(c)
			return
		}
		folder = v
	}
	list, err := catalog.Artists(c.r.Context(), c.s.cfg.Store, c.viewer(), folder)
	if err != nil {
		c.readFailed(err)
		return
	}
	// A digit sorts before "a" and a non-ASCII letter after "z", and
	// both file under "#", so an index is found by name, never assumed
	// to be the last one.
	out := artists{Index: []index{}}
	at := map[string]int{}
	for _, a := range list {
		name := indexName(a.SortKey)
		i, ok := at[name]
		if !ok {
			i = len(out.Index)
			at[name] = i
			out.Index = append(out.Index, index{Name: name})
		}
		out.Index[i].Artist = append(out.Index[i].Artist, wireArtist(a))
	}
	c.reply(opensubsonic.Payload{Name: "artists", Value: out})
}

// album is an AlbumID3. musicBrainzId is an OpenSubsonic addition, in
// JSON always and in XML only when set.
type album struct {
	ID            string `json:"id" xml:"id,attr"`
	Name          string `json:"name" xml:"name,attr"`
	Artist        string `json:"artist,omitempty" xml:"artist,attr,omitempty"`
	ArtistID      string `json:"artistId,omitempty" xml:"artistId,attr,omitempty"`
	SongCount     int    `json:"songCount" xml:"songCount,attr"`
	Duration      int    `json:"duration" xml:"duration,attr"`
	Created       string `json:"created" xml:"created,attr"`
	Year          int    `json:"year,omitempty" xml:"year,attr,omitempty"`
	Genre         string `json:"genre,omitempty" xml:"genre,attr,omitempty"`
	MusicBrainzID string `json:"musicBrainzId" xml:"musicBrainzId,attr,omitempty"`
}

func wireAlbum(a catalog.AlbumView) album {
	return album{
		ID: a.ID.String(), Name: a.Title, Artist: a.ArtistName, ArtistID: wireID(a.Artist),
		SongCount: a.SongCount, Duration: a.Duration, Created: wireTime(a.Admitted),
		Year: a.Year, Genre: a.Genre, MusicBrainzID: a.MBID,
	}
}

type artistWithAlbums struct {
	artist
	Album []album `json:"album" xml:"album"`
}

func getArtist(c *call) {
	v, ok := c.id()
	if !ok {
		return
	}
	a, albums, err := catalog.ArtistAlbums(c.r.Context(), c.s.cfg.Store, c.viewer(), v)
	if err != nil {
		c.readFailed(err)
		return
	}
	out := artistWithAlbums{artist: wireArtist(a), Album: []album{}}
	for _, al := range albums {
		out.Album = append(out.Album, wireAlbum(al))
	}
	c.reply(opensubsonic.Payload{Name: "artist", Value: out})
}

// song is a Child for one track. bitDepth, samplingRate, channelCount,
// mediaType, and musicBrainzId are OpenSubsonic additions, in JSON
// always and in XML only when set. Every original is served as it was
// admitted, so contentType and suffix name the file itself.
type song struct {
	ID            string `json:"id" xml:"id,attr"`
	Parent        string `json:"parent" xml:"parent,attr"`
	IsDir         bool   `json:"isDir" xml:"isDir,attr"`
	Title         string `json:"title" xml:"title,attr"`
	Album         string `json:"album" xml:"album,attr"`
	Artist        string `json:"artist" xml:"artist,attr"`
	Track         int    `json:"track" xml:"track,attr"`
	Year          int    `json:"year,omitempty" xml:"year,attr,omitempty"`
	Genre         string `json:"genre,omitempty" xml:"genre,attr,omitempty"`
	Size          int64  `json:"size" xml:"size,attr"`
	ContentType   string `json:"contentType" xml:"contentType,attr"`
	Suffix        string `json:"suffix" xml:"suffix,attr"`
	Duration      int    `json:"duration" xml:"duration,attr"`
	BitRate       int    `json:"bitRate" xml:"bitRate,attr"`
	BitDepth      int    `json:"bitDepth" xml:"bitDepth,attr,omitempty"`
	SamplingRate  int    `json:"samplingRate" xml:"samplingRate,attr,omitempty"`
	ChannelCount  int    `json:"channelCount" xml:"channelCount,attr,omitempty"`
	IsVideo       bool   `json:"isVideo" xml:"isVideo,attr"`
	DiscNumber    int    `json:"discNumber" xml:"discNumber,attr"`
	Created       string `json:"created" xml:"created,attr"`
	AlbumID       string `json:"albumId" xml:"albumId,attr"`
	ArtistID      string `json:"artistId,omitempty" xml:"artistId,attr,omitempty"`
	Type          string `json:"type" xml:"type,attr"`
	MediaType     string `json:"mediaType" xml:"mediaType,attr"`
	MusicBrainzID string `json:"musicBrainzId" xml:"musicBrainzId,attr,omitempty"`
}

// contentTypes maps an original's suffix to its media type. A suffix
// with no row is served as application/octet-stream.
var contentTypes = map[string]string{
	"flac": "audio/flac",
	"mp3":  "audio/mpeg",
	"ogg":  "audio/ogg",
	"opus": "audio/ogg",
	"m4a":  "audio/mp4",
	"wav":  "audio/wav",
}

func contentType(suffix string) string {
	if t, ok := contentTypes[suffix]; ok {
		return t
	}
	return "application/octet-stream"
}

func wireSong(s catalog.SongView) song {
	album := s.Album.String()
	return song{
		ID: s.ID.String(), Parent: album, Title: s.Title, Album: s.AlbumTitle, Artist: s.ArtistName,
		Track: s.Track, Year: s.Year, Genre: s.Genre, Size: s.Size, ContentType: contentType(s.Suffix), Suffix: s.Suffix,
		Duration: s.Duration, BitRate: s.BitRate, BitDepth: s.BitDepth, SamplingRate: s.SampleRate,
		ChannelCount: s.Channels, DiscNumber: s.Disc, Created: wireTime(s.Admitted), AlbumID: album,
		ArtistID: wireID(s.Artist), Type: "music", MediaType: "song", MusicBrainzID: s.MBID,
	}
}

type albumWithSongs struct {
	album
	Song []song `json:"song" xml:"song"`
}

func getAlbum(c *call) {
	v, ok := c.id()
	if !ok {
		return
	}
	a, songs, err := catalog.AlbumSongs(c.r.Context(), c.s.cfg.Store, c.viewer(), v)
	if err != nil {
		c.readFailed(err)
		return
	}
	out := albumWithSongs{album: wireAlbum(a), Song: []song{}}
	for _, s := range songs {
		out.Song = append(out.Song, wireSong(s))
	}
	c.reply(opensubsonic.Payload{Name: "album", Value: out})
}

func getSong(c *call) {
	v, ok := c.id()
	if !ok {
		return
	}
	s, err := catalog.ReadSong(c.r.Context(), c.s.cfg.Store, c.viewer(), v)
	if err != nil {
		c.readFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{Name: "song", Value: wireSong(s)})
}

// genre is one Genre: its name is the XML element's text and the JSON
// object's value.
type genre struct {
	Value      string `json:"value" xml:",chardata"`
	SongCount  int    `json:"songCount" xml:"songCount,attr"`
	AlbumCount int    `json:"albumCount" xml:"albumCount,attr"`
}

type genres struct {
	Genre []genre `json:"genre" xml:"genre"`
}

func getGenres(c *call) {
	list, err := catalog.Genres(c.r.Context(), c.s.cfg.Store, c.viewer())
	if err != nil {
		c.readFailed(err)
		return
	}
	out := genres{Genre: []genre{}}
	for _, g := range list {
		out.Genre = append(out.Genre, genre{Value: g.Name, SongCount: g.SongCount, AlbumCount: g.AlbumCount})
	}
	c.reply(opensubsonic.Payload{Name: "genres", Value: out})
}

// scanStatus is a ScanStatus. lastScan is the catalog's last change, a
// field outside both contracts that Rufin reads as a freshness marker
// (ledger L-20); it is omitted while nothing is admitted.
type scanStatus struct {
	Scanning bool   `json:"scanning" xml:"scanning,attr"`
	Count    int    `json:"count" xml:"count,attr"`
	LastScan string `json:"lastScan,omitempty" xml:"lastScan,attr,omitempty"`
}

// getScanStatus answers the catalog's state. The catalog is the index,
// so no scan runs, and startScan answers the same.
func getScanStatus(c *call) {
	s, err := catalog.LibraryScan(c.r.Context(), c.s.cfg.Store, c.viewer())
	if err != nil {
		c.readFailed(err)
		return
	}
	out := scanStatus{Count: s.Tracks}
	if !s.LastChange.IsZero() {
		out.LastScan = wireTime(s.LastChange)
	}
	c.reply(opensubsonic.Payload{Name: "scanStatus", Value: out})
}
