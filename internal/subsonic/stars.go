package subsonic

import (
	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// starsEndpoints answers a member's stars and ratings.
var starsEndpoints = map[string]handler{
	"star":        notYet,
	"unstar":      notYet,
	"setRating":   notYet,
	"getStarred":  getStarred("starred"),
	"getStarred2": getStarred("starred2"),
}

// memberStars fills the starred and userRating of a's items from the
// member's own stars and ratings. The server keeps none yet, so it
// fills nothing.
func memberStars(*call, *annotation) error { return nil }

// starsAlbumList answers getAlbumList's starred and highest types, kind
// naming which, as the page q's folder, size, and offset name, from the
// member's own stars and ratings. The server keeps none yet, so it
// answers no albums.
func starsAlbumList(*call, string, catalog.AlbumQuery) ([]catalog.AlbumView, error) { return nil, nil }

// starred is a Starred or Starred2. Nothing is starred until the server
// keeps stars, so every list is empty and one type serves both.
type starred struct {
	Artist []artist `json:"artist" xml:"artist"`
	Album  []album  `json:"album" xml:"album"`
	Song   []song   `json:"song" xml:"song"`
}

// getStarred answers an empty Starred under the payload element name,
// after checking musicFolderId.
func getStarred(name string) handler {
	return func(c *call) {
		folder, ok := c.folder()
		if !ok || !c.checkFolder(folder) {
			return
		}
		c.reply(opensubsonic.Payload{Name: name, Value: starred{Artist: []artist{}, Album: []album{}, Song: []song{}}})
	}
}
