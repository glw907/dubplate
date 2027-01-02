package intake

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/ops"
)

// maxEnteredName is the longest entered name, in bytes.
const maxEnteredName = 512

// maxEnteredNamesBytes caps the bytes, as trimmed, that the names one
// create carries may total. An answer about an upload repeats its names
// as well as its paths, so each has a cap of this size.
const maxEnteredNamesBytes = 512 << 10

// enteredKinds are the kinds a person can say an album is. song is none
// of them, since only an album of one separate track is a song.
var enteredKinds = []string{
	"album", "ep", "single", "live", "compilation", "mixtape", "dj_mix", "soundtrack", "remixes", "demo", "spoken_word",
}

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
		return unicode.Is(unicode.Cc, r) || r == '\u061c' || r == '\u200e' || r == '\u200f' ||
			(r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069')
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

// releaseName is a name MusicBrainz gave, as intake stores it: valid
// UTF-8 with every control and bidi control taken out, and cut to
// maxEnteredName bytes on a rune boundary. A release title may carry a
// direction mark, so the mark goes rather than the name.
func releaseName(name string) string {
	name = strings.Map(func(r rune) rune {
		if !printableName(string(r)) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, "\uFFFD"))
	for len(name) > maxEnteredName {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return strings.TrimSpace(name)
}

// shownColumns select, over submissions s and its collection c, the
// artist, album, and route a reader shows. The names are the release's,
// from match_candidate, once the album has a release, and the entered
// ones otherwise, as they are while a stored candidate is not JSON or,
// stored before candidates carried names, names none. The route is
// "unlisted" for "Unlisted music" and "" for any other collection.
const shownColumns = `
	CASE WHEN coalesce(s.mb_release_id, '') != '' AND json_valid(s.match_candidate)
		THEN coalesce(json_extract(s.match_candidate, '$.artist'), s.entered_artist, '') ELSE coalesce(s.entered_artist, '') END,
	CASE WHEN coalesce(s.mb_release_id, '') != '' AND json_valid(s.match_candidate)
		THEN coalesce(json_extract(s.match_candidate, '$.album'), s.entered_album, '') ELSE coalesce(s.entered_album, '') END,
	CASE WHEN c.intake_route = '` + string(routeUnlisted) + `' THEN c.intake_route ELSE '' END`
