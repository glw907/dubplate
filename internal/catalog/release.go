package catalog

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// A Credit is one artist an album or a track credits.
type Credit struct {
	// MBID is the MusicBrainz artist's id, empty for an artist with none.
	MBID string
	// Name and SortName are the artist's names; SortKey is the sort name
	// folded by [SortKey].
	Name, SortName, SortKey string
}

// A MissingTrack is one track of an album's release that no file paired
// with.
type MissingTrack struct {
	Disc     int     `json:"disc"`
	Position int     `json:"position"`
	Title    string  `json:"title"`
	Length   float64 `json:"length"`
}

// A Link is one of a release's URL relations, by its MusicBrainz type.
type Link struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

// PurchaseLinks are the purchase relations among a release's links, the
// ones MusicBrainz types "purchase for download" or "purchase for
// mail-order", in their order (#86). Only an https address is kept,
// since a member follows it.
func PurchaseLinks(links []musicbrainz.ArtistLink) []Link {
	var out []Link
	for _, l := range links {
		if strings.HasPrefix(l.Type, "purchase for ") && strings.HasPrefix(l.URL, "https://") {
			out = append(out, Link{Type: l.Type, URL: l.URL})
		}
	}
	return out
}

// SortKey is the key a name sorts by (hook 2): its sort name when it has
// one, else the name, with each rune translit maps replaced by its ASCII
// and any other kept, then lowercased, its runs of white space made one
// space and its ends trimmed. translit is the matcher's transliteration
// table; a nil one maps nothing.
func SortKey(name, sortName string, translit func(rune) (string, bool)) string {
	var b strings.Builder
	for _, r := range cmp.Or(strings.TrimSpace(sortName), name) {
		if translit != nil && r > unicode.MaxASCII {
			if ascii, ok := translit(r); ok {
				b.WriteString(ascii)
				continue
			}
		}
		b.WriteRune(r)
	}
	return strings.ToLower(strings.Join(strings.Fields(b.String()), " "))
}

// jsonList is list as the JSON text a column stores, or nil, which
// stores NULL, for an empty one.
func jsonList[T any](list []T) (any, error) {
	if len(list) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("encode %T: %w", list, err)
	}
	return string(b), nil
}
