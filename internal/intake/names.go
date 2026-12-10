package intake

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/ops"
)

// maxEnteredName is the longest entered name, in bytes.
const maxEnteredName = 512

// A nameField is one name a member enters, with the details that refuse
// it.
type nameField struct {
	field                string
	blank, long, invalid ops.Detail
}

var (
	artistField = nameField{"entered_artist", ops.DetailBlankEnteredArtist, ops.DetailLongEnteredArtist, ops.DetailInvalidEnteredArtist}
	albumField  = nameField{"entered_album", ops.DetailBlankEnteredAlbum, ops.DetailLongEnteredAlbum, ops.DetailInvalidEnteredAlbum}
	titleField  = nameField{"entered_title", ops.DetailBlankEnteredTitle, ops.DetailLongEnteredTitle, ops.DetailInvalidEnteredTitle}
)

// check trims name of surrounding space and returns it, refusing one
// past maxEnteredName bytes, one holding a control or bidi control, and,
// when required, an empty one.
func (f nameField) check(name string, required bool) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "" && required:
		return "", ops.NewError(ops.CodeInvalidRequest, f.field+" must not be empty").WithDetail(f.blank)
	case len(name) > maxEnteredName:
		return "", ops.NewError(ops.CodeInvalidRequest,
			fmt.Sprintf("%s must be at most %d bytes", f.field, maxEnteredName)).WithDetail(f.long)
	case !printableName(name):
		return "", ops.NewError(ops.CodeInvalidRequest,
			f.field+" must not hold a control character or a bidi control").WithDetail(f.invalid)
	}
	return name, nil
}

// printableName reports whether name is UTF-8 holding no control
// character (Unicode Cc) and no bidi control, which could turn the text
// around it on a page.
func printableName(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		switch {
		case unicode.Is(unicode.Cc, r),
			r == '\u061c', r == '\u200e', r == '\u200f',
			r >= '\u202a' && r <= '\u202e',
			r >= '\u2066' && r <= '\u2069':
			return true
		}
		return false
	})
}

// tagName is name read from a file's tags as an entered name, or "" when
// it would not pass as one.
func tagName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > maxEnteredName || !printableName(name) {
		return ""
	}
	return name
}

// nameColumns are the columns a reader names a submission by, from
// submissions s and its collection c, in [storedNames.dest]'s order.
const nameColumns = `s.mb_release_id, s.match_candidate, s.entered_artist, s.entered_album, c.intake_route`

// storedNames are a submission's nameColumns.
type storedNames struct {
	releaseID, candidate, artist, album, route sql.NullString
}

func (n *storedNames) dest() []any {
	return []any{&n.releaseID, &n.candidate, &n.artist, &n.album, &n.route}
}

// shown are the artist, album, and route a reader shows. The names are
// the release's, from match_candidate, once the album has a release, and
// the entered ones otherwise; a candidate that does not decode shows the
// entered ones. The route is "unlisted" for "Unlisted music" and "" for
// any other collection.
func (n storedNames) shown() (artist, album, route string) {
	artist, album = n.artist.String, n.album.String
	if n.releaseID.String != "" {
		var r struct {
			Artist string `json:"artist"`
			Album  string `json:"album"`
		}
		if err := json.Unmarshal([]byte(n.candidate.String), &r); err == nil {
			artist, album = r.Artist, r.Album
		}
	}
	if n.route.String == string(routeUnlisted) {
		route = string(routeUnlisted)
	}
	return artist, album, route
}
