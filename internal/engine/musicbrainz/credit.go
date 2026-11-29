package musicbrainz

import (
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// variousArtistsID is MusicBrainz's own special-purpose artist entity
// for various-artists releases (beetsplug/musicbrainz.py:43).
const variousArtistsID = "89ad4ac3-39f7-470e-963a-56509c546377"

// parseArtistCredits flattens an artist-credit array into the artist
// string, mirroring _parse_artist_credits
// (beetsplug/musicbrainz.py:301-357). The joinphrase is appended after
// the LAST element too, so a malformed credit whose final joinphrase is
// non-empty leaks a trailing separator straight into the weight-3.0
// album artist penalty; that is beets' behavior and the port reproduces
// it.
//
// A preferred alias supplies the artist name where one is selected,
// because beets takes the name from `alias or el["artist"]` (:328-330)
// rather than from the credit element. The matcher reads neither
// artist_sort (:337) nor artist_credit, so neither is produced.
//
// Callers pass a credit list validate has accepted, at the release level
// and at every surviving track's resolved level both, so the empty-list
// case that raises IndexError at musicbrainz.py:350 cannot reach here.
func parseArtistCredits(parts []creditPart, tun matcher.Tunables) string {
	var artist strings.Builder
	for _, part := range parts {
		artist.WriteString(keyWithPreferredAlias(part.Artist.Aliases, part.Artist.Name, tun))
		artist.WriteString(part.JoinPhrase)
	}
	return artist.String()
}
