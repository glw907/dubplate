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
// the last element too, so a credit whose final joinphrase is non-empty
// keeps a trailing separator, as in beets.
//
// A preferred alias supplies the artist name where one is selected,
// because beets takes the name from `alias or el["artist"]` (:328-330).
// The matcher reads neither artist_sort (:337) nor artist_credit, so
// neither is produced.
func parseArtistCredits(parts []creditPart, tun matcher.Tunables) string {
	var artist strings.Builder
	for _, part := range parts {
		artist.WriteString(keyWithPreferredAlias(part.Artist.Aliases, part.Artist.Name, tun))
		artist.WriteString(part.JoinPhrase)
	}
	return artist.String()
}
