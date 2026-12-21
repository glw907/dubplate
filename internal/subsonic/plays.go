package subsonic

import "github.com/glw907/dubplate/internal/catalog"

// playsEndpoints answers a member's plays and what they are playing now.
var playsEndpoints = map[string]handler{
	"scrobble":      notYet,
	"getNowPlaying": notYet,
}

// memberPlays fills the playCount and played of a's songs and albums
// from the member's own plays. The server keeps none yet, so it fills
// nothing.
func memberPlays(*call, *annotation) error { return nil }

// playsAlbumList answers getAlbumList's frequent and recent types, kind
// naming which, as the page q's folder, size, and offset name, from the
// member's own plays. The server keeps none yet, so it answers no
// albums.
func playsAlbumList(*call, string, catalog.AlbumQuery) ([]catalog.AlbumView, error) { return nil, nil }
