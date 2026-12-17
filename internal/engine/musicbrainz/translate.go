package musicbrainz

import (
	"slices"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// dataSource is beets' data_source for MusicBrainzPlugin
// (beets/metadata_plugins.py:182-188).
const dataSource = "MusicBrainz"

// noLabelSentinel is the exact literal beets compares a label name
// against, case-sensitively and without stripping, to decide whether a
// label counts as present (beetsplug/musicbrainz.py:504).
const noLabelSentinel = "[no label]"

// TranslateAlbum builds the matcher's candidate vocabulary from one
// decoded WS/2 release, mirroring MusicBrainzPlugin.album_info
// (beetsplug/musicbrainz.py:631-695). It issues no request and reads no
// clock: the evaluation date is the distance path's input, not this
// layer's.
//
// countries is the matcher's Tunables.Preferred.Countries, which picks
// the release event whose country and date the candidate carries.
//
// It returns an error when rel cannot be translated at all; every other
// beets-raising site is handled as a zero value.
func TranslateAlbum(rel *Release, opts Options, countries []string) (*matcher.AlbumInfo, error) {
	if err := rel.validate(); err != nil {
		return nil, err
	}

	built := extractTracks(rel, opts)
	media := deriveMedia(built)
	mediums := len(rel.Media)

	album := keyWithPreferredAlias(rel.Aliases, rel.Title, opts)

	// The various-artists override is keyed on the first credited
	// artist's id, never on its name (musicbrainz.py:673-681).
	artist := parseArtistCredits(rel.ArtistCredit, opts)
	va := rel.ArtistCredit[0].Artist.ID == VariousArtistsID
	if va {
		artist = opts.VAName
	}

	originalYear := parseYear(rel.ReleaseGroup.FirstReleaseDate)

	var catalogNum, label string
	if len(rel.LabelInfo) > 0 {
		li := rel.LabelInfo[0]
		if li.CatalogNumber != nil {
			catalogNum = *li.CatalogNumber
		}
		if li.Label != nil && li.Label.Name != noLabelSentinel {
			label = li.Label.Name
		}
	}

	country, date := preferredReleaseEvent(rel, countries)
	year := originalYear
	if date != "" {
		year = parseYear(date)
	}

	tracks := make([]matcher.TrackInfo, len(built))
	for i, t := range built {
		t.Info.DataSource = dataSource
		tracks[i] = t.Info
	}

	return &matcher.AlbumInfo{
		Artist:        artist,
		Album:         album,
		VA:            va,
		Media:         media,
		Mediums:       mediums,
		Year:          year,
		OriginalYear:  originalYear,
		Country:       country,
		Label:         label,
		CatalogNum:    catalogNum,
		AlbumDisambig: rel.Disambiguation,
		AlbumID:       rel.ID,
		DataSource:    dataSource,
		Tracks:        tracks,
	}, nil
}

// preferredReleaseEvent returns the country and date the translation
// writes, mirroring _preferred_release_event
// (beetsplug/musicbrainz.py:165-177): an outer loop over
// countries in configured order and an inner loop over
// rel.ReleaseEvents, returning the first configured country any event's
// area lists, together with that event's date. Otherwise it returns the
// release's own top-level country and date.
//
// The membership test is a literal, case-sensitive slices.Contains
// against the area's ISO codes, and the country returned is the
// CONFIGURED string rather than the area's own code. The same
// Tunables.Preferred.Countries field is compiled as an anchored,
// case-insensitive regex list by the matcher's compileCountryPatterns,
// so one config list carries two matching regimes in two packages.
func preferredReleaseEvent(rel *Release, countries []string) (country string, date string) {
	for _, configured := range countries {
		for _, event := range rel.ReleaseEvents {
			if event.Area == nil {
				continue
			}
			if slices.Contains(event.Area.ISO31661Codes, configured) {
				return configured, event.Date
			}
		}
	}

	if rel.Country != nil {
		country = *rel.Country
	}
	return country, rel.Date
}

// parseYear returns the year of a MusicBrainz date, mirroring _get_date
// (beetsplug/musicbrainz.py:180-200) for the one part the matcher reads.
// It is zero when the year is absent or unparsable, however the month and
// day that follow read.
func parseYear(s string) int {
	year, _, _ := dateParts(s)
	return year
}
