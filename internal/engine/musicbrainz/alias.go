package musicbrainz

import (
	"slices"
	"strings"
)

// preferredAlias returns the first alias matching the configured
// locales, mirroring _preferred_alias (beetsplug/musicbrainz.py:128-155):
// an outer loop over opts.Languages in configured order and an inner loop
// over aliases in response order, accepting the first alias whose locale
// matches exactly (case-sensitively), whose primary flag is truthy, and
// whose lowercased type is not in opts.IgnoredAliasTypes. It returns nil
// when nothing matches, which is every case under beets' shipped empty
// languages default.
//
// An ignored type falls through to the NEXT matching alias rather than
// to nil; the ignored set is lowercased while the locale comparison is
// not. A nil alias list selects nothing.
func preferredAlias(aliases []alias, opts Options) *alias {
	for _, locale := range opts.Languages {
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
			if slices.ContainsFunc(opts.IgnoredAliasTypes, func(ignored string) bool {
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
func keyWithPreferredAlias(aliases []alias, fallback string, opts Options) string {
	if alias := preferredAlias(aliases, opts); alias != nil {
		return alias.Name
	}
	return fallback
}
