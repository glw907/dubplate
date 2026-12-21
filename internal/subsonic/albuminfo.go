package subsonic

import (
	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/notes"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// albumInfoEndpoints answers an album's notes. dubplate serves no
// directory ids, so both methods take an album's id.
var albumInfoEndpoints = map[string]handler{
	"getAlbumInfo":  getAlbumInfo,
	"getAlbumInfo2": getAlbumInfo,
}

// albumInfo is an AlbumInfo. dubplate fetches nothing from Last.fm, so
// the Last.fm link and the image links are never sent. The XML form
// carries each field as a child element, in the schema's order.
type albumInfo struct {
	Notes         string `json:"notes,omitempty" xml:"notes,omitempty"`
	MusicBrainzID string `json:"musicBrainzId,omitempty" xml:"musicBrainzId,omitempty"`
}

// getAlbumInfo answers the album's release id and its notes: the
// album's note, when it has one the caller may read, then a blank line
// and the line naming who added the album and from what.
func getAlbumInfo(c *call) {
	album, ok := c.id()
	if !ok {
		return
	}
	ctx, h := c.r.Context(), c.s.cfg.Store
	adder, err := catalog.AlbumAdder(ctx, h, c.viewer(), album)
	if err != nil {
		c.readFailed(err)
		return
	}
	note, err := notes.Read(ctx, h, c.member.User, album)
	if err != nil {
		c.readFailed(err)
		return
	}
	text := sourceLine(adder)
	if note != "" {
		text = note + "\n\n" + text
	}
	c.reply(opensubsonic.Payload{Name: "albumInfo", Value: albumInfo{Notes: text, MusicBrainzID: adder.ReleaseID}})
}

// sourceLine names who added an album and from what, in copy.js's
// al_line words.
func sourceLine(a catalog.Adder) string {
	switch a.Source {
	case "cd":
		return "From " + a.Name + "’s CD."
	case "vinyl":
		return "From " + a.Name + "’s vinyl."
	case "bought":
		return "From " + a.Name + "’s download."
	case "own_recording":
		return a.Name + "’s own recording."
	}
	return "Added by " + a.Name + "."
}
