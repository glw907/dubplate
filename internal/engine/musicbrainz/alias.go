package musicbrainz

import (
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// preferredAlias returns the first alias matching the configured
// locales, mirroring _preferred_alias (beetsplug/musicbrainz.py:128-155):
// an outer loop over tun.Languages in configured order and an inner loop
// over aliases in response order, accepting the first alias whose locale
// matches exactly (case-sensitively), whose primary flag is truthy, and
// whose lowercased type is not in tun.IgnoredAliasTypes. It returns nil
// when nothing matches, which is every case under beets' shipped empty
// languages default.
//
// An ignored type falls through to the NEXT matching alias rather than
// to nil; the ignored set is lowercased while the locale comparison is
// not. A nil alias list selects nothing.
func preferredAlias(aliases []alias, tun matcher.Tunables) *alias {
	for _, locale := range tun.Languages {
		for i, alias := range aliases {
			if alias.Locale == nil || *alias.Locale != locale {
				continue
			}
			if alias.Primary == nil || !*alias.Primary {
				continue
			}
			var aliasType string
			if alias.Type != nil {
				aliasType = strings.ToLower(*alias.Type)
			}
			if slices.ContainsFunc(tun.IgnoredAliasTypes, func(ignored string) bool {
				return strings.ToLower(ignored) == aliasType
			}) {
				continue
			}
			return &aliases[i]
		}
	}
	return nil
}

// keyWithPreferredAlias returns the alias name when preferredAlias
// finds one and fallback otherwise, mirroring
// _key_with_preferred_alias (musicbrainz.py:158-162).
func keyWithPreferredAlias(aliases []alias, fallback string, tun matcher.Tunables) string {
	if alias := preferredAlias(aliases, tun); alias != nil {
		return alias.Name
	}
	return fallback
}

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
