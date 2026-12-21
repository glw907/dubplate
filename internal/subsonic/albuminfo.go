package subsonic

import (
	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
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
	ctx, h, v := c.r.Context(), c.s.cfg.Store, c.viewer()
	adder, err := catalog.AlbumAdder(ctx, h, v, album)
	if err != nil {
		c.readFailed(err)
		return
	}
	albums, err := catalog.AlbumsByID(ctx, h, v, []id.ID{album})
	if err != nil {
		c.readFailed(err)
		return
	}
	note, err := notes.Read(ctx, h, c.member.User, album)
	if err != nil {
		c.readFailed(err)
		return
	}
	out := albumInfo{Notes: sourceLine(adder)}
	if note != "" {
		out.Notes = note + "\n\n" + out.Notes
	}
	// AlbumAdder has shown v can see the album, so only a removal
	// between the two reads leaves albums empty.
	if len(albums) == 1 {
		out.MusicBrainzID = albums[0].MBID
	}
	c.reply(opensubsonic.Payload{Name: "albumInfo", Value: out})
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
