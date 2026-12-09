package matcher

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// errInvalidTunable reports a Tunables value that names something the
// matcher cannot resolve: a recommendation level, an action, a
// required field, or a preferred-media or preferred-country pattern.
//
// It exists because beets gets this validation from confuse and from
// re.compile, both of which raise mid-import: an unknown max_rec level
// raises inside _recommendation (match.py:313-320) and an unknown
// required tag raises AttributeError inside _add_candidate
// (match.py:357). A refusal at config load beats a crash mid-import.
var errInvalidTunable = errors.New("invalid tunable")

// Tunables is beets' shipped match-time configuration: every field the
// distance and recommendation path reads, plus eight that only
// internal/engine/musicbrainz reads while building candidates
// (IgnoredMedia, IgnoreDataTracks, IgnoreVideoTracks, SearchLimit,
// ExtraTags, Languages, IgnoredAliasTypes, and VAName). Each
// field carries pinned beets' shipped default and the
// config_default.yaml or plugin-source line that proves it. A
// match-time key absent here moves no verdict.
type Tunables struct {
	// StrongRecThresh is the distance below which a match earns a
	// "strong" recommendation. The comparison is strict "<"
	// (match.py:285). Default 0.04 (config_default.yaml:168).
	StrongRecThresh float64

	// MediumRecThresh is the distance at or below which a match earns
	// at least a "medium" recommendation. The comparison is "<="
	// (match.py:288), unlike StrongRecThresh's strict form. Default 0.25
	// (config_default.yaml:169).
	MediumRecThresh float64

	// RecGapThresh is the minimum distance gap between the best and
	// second-best candidate below which the recommendation degrades
	// (match.py:294-299). Default 0.25
	// (config_default.yaml:170).
	RecGapThresh float64

	// MaxRec caps the recommendation a penalty key may reach even at
	// zero distance: a penalty-key name to the recommendation level it
	// ceilings at. Default {"missing_tracks": medium, "unmatched_tracks":
	// medium} (config_default.yaml:171-173).
	MaxRec map[string]Recommendation

	// DistanceWeights is match.distance_weights: twenty keys
	// (config_default.yaml:175-194).
	DistanceWeights map[string]float64

	// Preferred holds match.preferred's three sub-keys
	// (config_default.yaml:195-198).
	Preferred Preferred

	// Ignored is match.ignored: source identifiers a candidate is
	// dropped for regardless of distance. Default [] (empty)
	// (config_default.yaml:199).
	Ignored []string

	// Required is match.required: metadata fields a candidate must
	// carry to be considered. Default [] (empty)
	// (config_default.yaml:200).
	Required []string

	// IgnoredMedia is match.ignored_media: media type strings excluded
	// before scoring. Default [] (empty) (config_default.yaml:201).
	IgnoredMedia []string

	// IgnoreDataTracks is match.ignore_data_tracks. Default true
	// (config_default.yaml:202).
	IgnoreDataTracks bool

	// IgnoreVideoTracks is match.ignore_video_tracks. Default true
	// (config_default.yaml:203).
	IgnoreVideoTracks bool

	// TrackLengthGrace is match.track_length_grace, in seconds:
	// subtracted from the absolute track-length difference before it
	// is ratioed against TrackLengthMax (autotag/distance.py:376-379,
	// 410-411). Default 10 (config_default.yaml:204).
	TrackLengthGrace float64

	// TrackLengthMax is match.track_length_max, in seconds: the
	// denominator AddRatio divides the graced length difference by
	// (autotag/distance.py:382-385, 411). Default 30
	// (config_default.yaml:205).
	TrackLengthMax float64

	// SearchLimit is the metadata-source plugin's own search_limit
	// subkey, not a top-level match: key
	// (metadata_plugins.py:203,421). Default 5.
	SearchLimit int

	// DataSourcePenalties is the loaded metadata source set
	// AddDataSource's get_penalty(after) scans before falling back to
	// the class-level defaultDataSourceMismatchPenalty constant
	// (distance.go): each loaded plugin's own data_source name
	// (metadata_plugins.py:184-190, cls.__name__ with "Plugin"
	// stripped) mapped to that plugin's own mismatch penalty, resolved
	// source_weight-first (metadata_plugins.py:192-197). At launch
	// beets loads one plugin, plugins: [musicbrainz]
	// (config_default.yaml:11), whose data_source name is
	// "MusicBrainz". Default {"MusicBrainz": 0.5}.
	DataSourcePenalties map[string]float64

	// ExtraTags is the musicbrainz plugin's own extra_tags subkey, not
	// a config_default.yaml entry (beetsplug/musicbrainz.py:286).
	// Default [] (empty).
	ExtraTags []string

	// Timid is import.timid: whether every match, not only a low-
	// confidence one, stops for confirmation. Default false
	// (config_default.yaml:28).
	Timid bool

	// Languages is import.languages: locale preference order for a
	// candidate's preferred-alias selection. Default [] (empty)
	// (config_default.yaml:33), which makes _preferred_alias
	// unreachable by default.
	Languages []string

	// IgnoredAliasTypes is import.ignored_alias_types: alias type
	// names excluded from preferred-alias selection. Default [] (empty)
	// (config_default.yaml:59).
	IgnoredAliasTypes []string

	// Quiet is import.quiet: whether a "none" recommendation runs
	// NoneRecAction without asking. Default false
	// (config_default.yaml:29).
	Quiet bool

	// QuietFallback is import.quiet_fallback: the action a quiet,
	// timid-incompatible import takes on an ambiguous match. Default
	// "skip" (config_default.yaml:34).
	QuietFallback Action

	// NoneRecAction is import.none_rec_action: the action taken on a
	// "none" recommendation when not Quiet. Default "ask"
	// (config_default.yaml:35).
	NoneRecAction Action

	// VAName is the va_name config key: the artist string every
	// artist field is overwritten with on a various-artists release
	// (beetsplug/musicbrainz.py:673-681). Default "Various Artists"
	// (config_default.yaml:107). It moves no distance, because the
	// album artist component is skipped entirely when AlbumInfo.VA
	// (addAlbumArtist). It does move AlbumInfo.Artist.
	VAName string

	// Compat selects which ledgered beets defects scoring reproduces.
	// Default [FullCompat].
	Compat Compat

	// Transliterate maps one rune to its ASCII approximation, the job
	// beets hands to the unidecode package (autotag/distance.py:9). It
	// is the pinned Unidecode table's lookup, which the caller loads,
	// since this package reads no file. It is no beets config key, and
	// DefaultTunables leaves it nil; [Tunables.Validate] rejects a nil
	// one.
	Transliterate func(r rune) (string, bool)
}

// Preferred is match.preferred (config_default.yaml:195-198).
type Preferred struct {
	// Countries is preferred.countries: country codes ranked above
	// others at equal distance. Default [] (empty).
	Countries []string

	// Media is preferred.media: media type strings ranked above others
	// at equal distance. Default [] (empty).
	Media []string

	// OriginalYear is preferred.original_year: whether the year
	// component prefers a candidate's original release year over its
	// reissue year. Default false.
	OriginalYear bool
}

// Compat selects, per ledgered defect class, whether the matcher
// reproduces pinned beets' defect or the adjudicated corrected
// behavior. A true field means "reproduce beets". A defect gets a
// field only when the matcher can express its fix.
type Compat struct {
	// RemixParenthetical reproduces bug-remix-parenthetical: the two
	// 0.3-weight bracket discounts.
	RemixParenthetical bool
}

// FullCompat returns the selection that reproduces every ledgered beets
// defect. It is the [Tunables.Compat] default.
func FullCompat() Compat {
	return Compat{RemixParenthetical: true}
}

// CorrectedCompat returns the selection that corrects every defect the
// adjudicated dispositions judge wrong.
func CorrectedCompat() Compat {
	return Compat{RemixParenthetical: false}
}

// stringDistPatterns returns the pattern table StringDist runs under c.
func (c Compat) stringDistPatterns() []sdPattern {
	if c.RemixParenthetical {
		return beetsSDPatterns
	}
	return sdPatternsNoBracketDiscount
}

// DefaultTunables returns beets' shipped defaults, pinned at 2.14.1
// and cited field by field on [Tunables].
func DefaultTunables() Tunables {
	tun := Tunables{
		StrongRecThresh: 0.04,
		MediumRecThresh: 0.25,
		RecGapThresh:    0.25,
		MaxRec: map[string]Recommendation{
			"missing_tracks":   RecMedium,
			"unmatched_tracks": RecMedium,
		},
		DistanceWeights: map[string]float64{
			"data_source":      2.0,
			"artist":           3.0,
			"album":            3.0,
			"media":            1.0,
			"mediums":          1.0,
			"year":             1.0,
			"country":          0.5,
			"label":            0.5,
			"catalognum":       0.5,
			"albumdisambig":    0.5,
			"album_id":         5.0,
			"tracks":           2.0,
			"missing_tracks":   0.9,
			"unmatched_tracks": 0.6,
			"track_title":      3.0,
			"track_artist":     2.0,
			"track_index":      1.0,
			"track_length":     2.0,
			"track_id":         5.0,
			"medium":           1.0,
		},
		Preferred: Preferred{
			Countries:    nil,
			Media:        nil,
			OriginalYear: false,
		},
		Ignored:             nil,
		Required:            nil,
		IgnoredMedia:        nil,
		IgnoreDataTracks:    true,
		IgnoreVideoTracks:   true,
		TrackLengthGrace:    10,
		TrackLengthMax:      30,
		SearchLimit:         5,
		DataSourcePenalties: map[string]float64{"MusicBrainz": 0.5},
		ExtraTags:           nil,
		Timid:               false,
		Languages:           nil,
		IgnoredAliasTypes:   nil,
		Quiet:               false,
		QuietFallback:       ActionSkip,
		NoneRecAction:       ActionAsk,
		VAName:              "Various Artists",
		Compat:              FullCompat(),
	}
	return tun
}

// penaltyKeys is every key a distance component adds a penalty under,
// each of which match.distance_weights must weigh
// (config_default.yaml:175-194).
var penaltyKeys = []string{
	"data_source", "artist", "album", "media", "mediums", "year", "country", "label", "catalognum",
	"albumdisambig", "album_id", "tracks", "missing_tracks", "unmatched_tracks", "track_title",
	"track_artist", "track_index", "track_length", "track_id", "medium",
}

// preferredPatterns is match.preferred's media and country patterns,
// compiled.
type preferredPatterns struct {
	media, countries []PatternOption
}

// Validate resolves every name-typed and pattern-typed field, and checks
// that DistanceWeights weighs exactly the keys the components add, so a
// malformed configuration fails where an operator can see it rather
// than inside a scoring run. It reports every problem rather than the
// first. [ActionFor] assumes its Tunables passed it.
func (t Tunables) Validate() error {
	_, err := t.compile()
	return err
}

// compile is Validate, returning the preferred patterns it compiled.
func (t Tunables) compile() (preferredPatterns, error) {
	var errs []error
	var pref preferredPatterns

	if t.Transliterate == nil {
		errs = append(errs, fmt.Errorf("transliterate: nil: %w", errInvalidTunable))
	}

	for _, name := range t.Required {
		if _, ok := requiredFields[name]; !ok {
			errs = append(errs, fmt.Errorf("required: %q: %w", name, errInvalidTunable))
		}
	}

	var err error
	if pref.media, err = compileMediaPatterns(t.Preferred.Media); err != nil {
		errs = append(errs, err)
	}
	if pref.countries, err = compileCountryPatterns(t.Preferred.Countries); err != nil {
		errs = append(errs, err)
	}

	for _, key := range penaltyKeys {
		if _, ok := t.DistanceWeights[key]; !ok {
			errs = append(errs, fmt.Errorf("distance_weights: %q: no weight: %w", key, errInvalidTunable))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(t.DistanceWeights)) {
		if !slices.Contains(penaltyKeys, key) {
			errs = append(errs, fmt.Errorf("distance_weights: %q: not a penalty key: %w", key, errInvalidTunable))
		}
	}

	// Sorted keys keep the joined error's order reproducible.
	for _, key := range slices.Sorted(maps.Keys(t.MaxRec)) {
		if level := t.MaxRec[key]; !level.valid() {
			errs = append(errs, fmt.Errorf("max_rec[%q]: %v: %w", key, level, errInvalidTunable))
		}
	}

	if !slices.Contains(quietFallbacks, t.QuietFallback) {
		errs = append(errs, fmt.Errorf("import.quiet_fallback: %q: %w", t.QuietFallback, errInvalidTunable))
	}
	if !slices.Contains(noneRecActions, t.NoneRecAction) {
		errs = append(errs, fmt.Errorf("import.none_rec_action: %q: %w", t.NoneRecAction, errInvalidTunable))
	}

	if err := errors.Join(errs...); err != nil {
		return preferredPatterns{}, err
	}
	return pref, nil
}
