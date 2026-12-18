package subsonic

import "github.com/glw907/dubplate/internal/opensubsonic"

// browseEndpoints walks the library by artist, album, and song. Folder
// browsing is not offered, so getIndexes answers an empty index.
var browseEndpoints = map[string]handler{
	"getMusicFolders":   notYet,
	"getIndexes":        getIndexes,
	"getMusicDirectory": notYet,
	"getGenres":         notYet,
	"getArtists":        notYet,
	"getArtist":         notYet,
	"getAlbum":          notYet,
	"getSong":           notYet,
	"getAlbumInfo":      notYet,
	"getAlbumInfo2":     notYet,
	"getScanStatus":     notYet,
	"startScan":         notYet,

	// dubplate holds no outside artist data, so these are empty.
	"getArtistInfo":    empty("artistInfo"),
	"getArtistInfo2":   empty("artistInfo2"),
	"getTopSongs":      empty("topSongs"),
	"getSimilarSongs":  empty("similarSongs"),
	"getSimilarSongs2": empty("similarSongs2"),
}

func getIndexes(c *call) {
	c.reply(opensubsonic.Payload{Name: "indexes", Value: opensubsonic.Indexes{}})
}

// empty answers an ok envelope whose payload element is name with
// nothing in it.
func empty(name string) handler {
	return func(c *call) { c.reply(opensubsonic.Payload{Name: name, Value: opensubsonic.Empty{}}) }
}
