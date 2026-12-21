package subsonic

import (
	"slices"

	"github.com/glw907/dubplate/internal/id"
)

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
// Its adders return it, so an answer builds one in a single expression.
type annotation struct {
	songItems, albumItems []*memberFields
	artistItems           []*artistFields
}

func (a *annotation) song(s *song) *annotation {
	a.songItems = append(a.songItems, &s.memberFields)
	return a
}

func (a *annotation) songs(list []song) *annotation {
	a.songItems = slices.Grow(a.songItems, len(list))
	for i := range list {
		a.songItems = append(a.songItems, &list[i].memberFields)
	}
	return a
}

func (a *annotation) album(al *album) *annotation {
	a.albumItems = append(a.albumItems, &al.memberFields)
	return a
}

func (a *annotation) albums(list []album) *annotation {
	a.albumItems = slices.Grow(a.albumItems, len(list))
	for i := range list {
		a.albumItems = append(a.albumItems, &list[i].memberFields)
	}
	return a
}

func (a *annotation) albumChildren(list []albumChild) *annotation {
	a.albumItems = slices.Grow(a.albumItems, len(list))
	for i := range list {
		a.albumItems = append(a.albumItems, &list[i].memberFields)
	}
	return a
}

func (a *annotation) artist(ar *artist) *annotation {
	a.artistItems = append(a.artistItems, &ar.artistFields)
	return a
}

func (a *annotation) artists(list []artist) *annotation {
	a.artistItems = slices.Grow(a.artistItems, len(list))
	for i := range list {
		a.artistItems = append(a.artistItems, &list[i].artistFields)
	}
	return a
}

// annotate fills the member's own fields on a's items: stars and ratings
// from memberStars, play counts from memberPlays. The two areas read
// their own tables, so each takes the whole annotation. It answers a
// failed read itself and reports false.
func (c *call) annotate(a *annotation) bool {
	if err := memberStars(c, a); err != nil {
		c.readFailed(err)
		return false
	}
	if err := memberPlays(c, a); err != nil {
		c.readFailed(err)
		return false
	}
	return true
}
