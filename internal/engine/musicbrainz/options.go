package musicbrainz

// Options is the beets configuration that shapes how a release becomes
// a candidate: what a search asks for, which media and tracks count,
// and which names stand in for a credit. The matcher reads none of it.
// Each field carries pinned beets' shipped default and the
// config_default.yaml or plugin-source line that proves it.
type Options struct {
	// IgnoredMedia is match.ignored_media: media type strings excluded
	// before scoring. Default [] (empty) (config_default.yaml:201).
	IgnoredMedia []string

	// IgnoreDataTracks is match.ignore_data_tracks. Default true
	// (config_default.yaml:202).
	IgnoreDataTracks bool

	// IgnoreVideoTracks is match.ignore_video_tracks. Default true
	// (config_default.yaml:203).
	IgnoreVideoTracks bool

	// SearchLimit is the metadata-source plugin's own search_limit
	// subkey, not a top-level match: key
	// (metadata_plugins.py:203,421). Default 5.
	SearchLimit int

	// ExtraTags is the musicbrainz plugin's own extra_tags subkey, not
	// a config_default.yaml entry (beetsplug/musicbrainz.py:286).
	// Default [] (empty).
	ExtraTags []string

	// Languages is import.languages: locale preference order for a
	// candidate's preferred-alias selection. Default [] (empty)
	// (config_default.yaml:33), which makes _preferred_alias
	// unreachable by default.
	Languages []string

	// IgnoredAliasTypes is import.ignored_alias_types: alias type
	// names excluded from preferred-alias selection. Default [] (empty)
	// (config_default.yaml:59).
	IgnoredAliasTypes []string

	// VAName is the va_name config key: the artist string every
	// artist field is overwritten with on a various-artists release
	// (beetsplug/musicbrainz.py:673-681). Default "Various Artists"
	// (config_default.yaml:107). It moves no distance, because the
	// matcher skips the album artist component entirely on a
	// various-artists release. It does move AlbumInfo.Artist.
	VAName string
}

// DefaultOptions returns beets' shipped defaults, pinned at 2.14.1 and
// cited field by field on [Options].
func DefaultOptions() Options {
	return Options{
		IgnoreDataTracks:  true,
		IgnoreVideoTracks: true,
		SearchLimit:       5,
		VAName:            "Various Artists",
	}
}
