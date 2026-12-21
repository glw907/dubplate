package subsonic

import "github.com/glw907/dubplate/internal/id"

// memberFields are a member's own fields on a song or an album, as Child
// and AlbumID3 carry them. Each is omitted while the member has not
// starred, rated, or played the item, so an answer reads as it did
// before the server kept them.
type memberFields struct {
	item id.ID

	Starred    string `json:"starred,omitempty" xml:"starred,attr,omitempty"`
	UserRating int    `json:"userRating,omitempty" xml:"userRating,attr,omitempty"`
	PlayCount  int    `json:"playCount,omitempty" xml:"playCount,attr,omitempty"`
	Played     string `json:"played,omitempty" xml:"played,attr,omitempty"`
}

// artistFields are a member's own fields on an artist: ArtistID3 carries
// a star and nothing else.
type artistFields struct {
	item id.ID

	Starred string `json:"starred,omitempty" xml:"starred,attr,omitempty"`
}

// An annotation gathers the items of one answer that carry a member's
// own fields, so each area reads its rows for the whole answer at once.
type annotation struct {
	songs, albums []*memberFields
	artists       []*artistFields
}

func (a *annotation) song(s *song)              { a.songs = append(a.songs, &s.memberFields) }
func (a *annotation) album(al *album)           { a.albums = append(a.albums, &al.memberFields) }
func (a *annotation) albumChild(al *albumChild) { a.albums = append(a.albums, &al.memberFields) }
func (a *annotation) artist(ar *artist)         { a.artists = append(a.artists, &ar.artistFields) }

// annotate fills the member's own fields on a's items: stars and ratings
// from memberStars, play counts from memberPlays. It answers a failed
// read itself and reports false.
func (c *call) annotate(a *annotation) bool {
	for _, fill := range []func(*call, *annotation) error{memberStars, memberPlays} {
		if err := fill(c, a); err != nil {
			c.readFailed(err)
			return false
		}
	}
	return true
}
