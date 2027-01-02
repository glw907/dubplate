package catalog

import (
	"cmp"
	"slices"
)

// The two kinds the server gives an album itself: one with no kind of
// its own, and one separate track.
const (
	kindAlbum = "album"
	kindSong  = "song"
)

// releaseKinds are the kinds MusicBrainz's release types give, the first
// that a release has being its main one: the secondary types, then the
// primary ones. An interview, an audiobook, an audio drama, and a field
// recording give none.
var releaseKinds = []struct{ releaseType, kind string }{
	{"soundtrack", "soundtrack"},
	{"dj-mix", "dj_mix"},
	{"mixtape/street", "mixtape"},
	{"live", "live"},
	{"demo", "demo"},
	{"spokenword", "spoken_word"},
	{"remix", "remixes"},
	{"compilation", "compilation"},
	{"album", kindAlbum},
	{"ep", "ep"},
	{"single", "single"},
	{"other", kindAlbum},
	{"broadcast", kindAlbum},
}

// A DiscTitle is the title of one disc of an album.
type DiscTitle struct {
	Disc  int    `json:"disc"`
	Title string `json:"title"`
}

// KindsOf returns the main kind of a release of types, MusicBrainz's
// release types in lowercase, and its other kinds in the order they are
// shown.
func KindsOf(types []string) (kind string, others []string) {
	var kinds []string
	for _, r := range releaseKinds {
		if slices.Contains(types, r.releaseType) && !slices.Contains(kinds, r.kind) {
			kinds = append(kinds, r.kind)
		}
	}
	if len(kinds) == 0 {
		return kindAlbum, nil
	}
	return kinds[0], kinds[1:]
}

// ReleaseType returns MusicBrainz's release type for kind, in lowercase. It
// has none for a song on its own, which is a single here.
func ReleaseType(kind string) string {
	if kind == kindSong {
		return "single"
	}
	for _, r := range releaseKinds {
		if r.kind == kind {
			return r.releaseType
		}
	}
	return kind
}

// kindColumns are a's kind, other kinds, and disc titles as its row
// stores them.
func kindColumns(a Album) (kind string, others, discs any, err error) {
	kind = cmp.Or(a.Kind, kindAlbum)
	if a.OneTrack {
		kind, a.OtherKinds = kindSong, nil
	}
	if others, err = jsonList(a.OtherKinds); err != nil {
		return "", nil, nil, err
	}
	if discs, err = jsonList(a.DiscTitles); err != nil {
		return "", nil, nil, err
	}
	return kind, cmp.Or(others, any("[]")), cmp.Or(discs, any("[]")), nil
}
