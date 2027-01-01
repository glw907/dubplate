package musicbrainz

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// errMalformed reports a release or search body that does not decode,
// or a release that fails validation, the checks that keep the rest of
// this package from panicking on it.
var errMalformed = errors.New("malformed response")

// Release is the subset of a WS/2 release the matcher's vocabulary is
// translated from. The struct tags name the wire keys directly, which
// does the key-renaming half of beets' _normalize_data
// (beetsplug/_utils/musicbrainz.py:774) with no runtime pass. The
// relations regrouping half is not needed either: PseudoReleaseTarget
// filters Relations by target type.
type Release struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	Status         string         `json:"status"`
	Disambiguation string         `json:"disambiguation"`
	Country        *string        `json:"country"`
	Date           string         `json:"date"`
	Barcode        *string        `json:"barcode"`
	ASIN           *string        `json:"asin"`
	Text           textRep        `json:"text-representation"`
	Aliases        []alias        `json:"aliases"`
	ArtistCredit   []creditPart   `json:"artist-credit"`
	ReleaseEvents  []releaseEvent `json:"release-events"`
	LabelInfo      []labelInfo    `json:"label-info"`
	Media          []medium       `json:"media"`
	ReleaseGroup   releaseGroup   `json:"release-group"`
	Relations      []relation     `json:"relations"`
	Genres         []GenreCount   `json:"genres"`
}

// textRep is a release's text representation. Both values are
// nullable on the wire.
type textRep struct {
	Language *string `json:"language"`
	Script   *string `json:"script"`
}

// alias is one MusicBrainz alias. Primary is a pointer because the wire
// value is bool | null and null is falsy in beets' own read
// (_utils/musicbrainz.py:138-155).
type alias struct {
	Name     string  `json:"name"`
	SortName string  `json:"sort-name"`
	Locale   *string `json:"locale"`
	Primary  *bool   `json:"primary"`
	Type     *string `json:"type"`
}

// creditPart is one element of an artist-credit array. Name is the
// name the release credits the artist as.
type creditPart struct {
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
	Artist     artist `json:"artist"`
}

// artist is a credit element's artist entity.
type artist struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	SortName string       `json:"sort-name"`
	Aliases  []alias      `json:"aliases"`
	Genres   []GenreCount `json:"genres"`
}

// releaseEvent is one dated release event. Area is a pointer because
// the wire value is nullable and beets' walrus at
// beetsplug/musicbrainz.py:174 skips a null one.
type releaseEvent struct {
	Date string `json:"date"`
	Area *area  `json:"area"`
}

// area carries the ISO codes release-event selection tests membership
// against.
type area struct {
	ISO31661Codes []string `json:"iso-3166-1-codes"`
}

// labelInfo is one label/catalog-number pair.
type labelInfo struct {
	CatalogNumber *string `json:"catalog-number"`
	Label         *label  `json:"label"`
}

// label is a label entity.
type label struct {
	Name string `json:"name"`
}

// releaseGroup carries the original-release date, the album types, and
// the genres voted for on every release of it.
type releaseGroup struct {
	ID               string       `json:"id"`
	PrimaryType      *string      `json:"primary-type"`
	SecondaryTypes   []string     `json:"secondary-types"`
	FirstReleaseDate string       `json:"first-release-date"`
	Genres           []GenreCount `json:"genres"`
}

// medium is one disc.
type medium struct {
	Position   int     `json:"position"`
	Title      *string `json:"title"`
	TrackCount *int    `json:"track-count"`
	Format     *string `json:"format"`
	Pregap     *track  `json:"pregap"`
	Tracks     []track `json:"tracks"`
	DataTracks []track `json:"data-tracks"`
}

// track is one track entry on a medium. Position is a wireInt because
// the wire value is an integer in real captures and a string in every
// synthetic case, and beets casts it for the same reason
// (int(track["position"]), beetsplug/musicbrainz.py:592).
type track struct {
	ID           string       `json:"id"`
	Position     wireInt      `json:"position"`
	Title        string       `json:"title"`
	Length       *float64     `json:"length"`
	ArtistCredit []creditPart `json:"artist-credit"`
	Recording    recording    `json:"recording"`
}

// recording is a track's underlying recording.
type recording struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Length       *float64     `json:"length"`
	Video        bool         `json:"video"`
	Aliases      []alias      `json:"aliases"`
	ArtistCredit []creditPart `json:"artist-credit"`
	ISRCs        []string     `json:"isrcs"`
	Relations    []relation   `json:"relations"`
}

// wireInt is an integer the MusicBrainz WS/2 payload spells either as a
// JSON number or as a JSON string. Only track positions are spelled
// both ways, so the type is applied to them alone.
type wireInt int

// UnmarshalJSON accepts both spellings and rejects anything else,
// wrapping errMalformed on both failure paths. encoding/json
// returns a custom unmarshaler's error unchanged for a
// non-UnmarshalTypeError, so errors.Is survives json.Unmarshal.
func (n *wireInt) UnmarshalJSON(data []byte) error {
	var asInt int
	if err := json.Unmarshal(data, &asInt); err == nil {
		*n = wireInt(asInt)
		return nil
	}

	var asString string
	if err := json.Unmarshal(data, &asString); err != nil {
		return fmt.Errorf("musicbrainz: position %s is neither a JSON number nor a JSON string: %w", data, errMalformed)
	}
	parsed, err := strconv.Atoi(asString)
	if err != nil {
		return fmt.Errorf("musicbrainz: position %q is not an integer: %w: %w", asString, err, errMalformed)
	}
	*n = wireInt(parsed)
	return nil
}

// relation is one entry of a generic relations array: a release's, a
// recording's, or a work's. Each target field is nil on any relation
// whose target is of another type.
type relation struct {
	TargetType string          `json:"target-type"`
	Type       string          `json:"type"`
	Direction  string          `json:"direction"`
	Release    *relationTarget `json:"release"`
	URL        *relationURL    `json:"url"`
	Artist     *relationArtist `json:"artist"`
	Work       *work           `json:"work"`
}

// relationArtist is an artist relation's target, without the aliases a
// credit's artist carries: a relation credit takes the artist's own name.
type relationArtist struct {
	Name     string `json:"name"`
	SortName string `json:"sort-name"`
}

// work is a recording relation's work, with the work's own relations,
// where its composers and lyricists are.
type work struct {
	ID        string     `json:"id"`
	Relations []relation `json:"relations"`
}

// relationURL is a URL relation's target.
type relationURL struct {
	Resource string `json:"resource"`
}

// relationTarget is a relation's target entity.
type relationTarget struct {
	ID string `json:"id"`
}

// validate reports whether rel can be translated at all, wrapping
// errMalformed and naming the offending element. TranslateAlbum runs
// it first, so the rest of this package may assume well-formed input:
// the empty-credit and missing-release-target guards stand in front of
// TranslateAlbum's index of the first credit and PseudoReleaseTarget's
// dereference of Relation.Release, which would otherwise panic.
func (rel *Release) validate() error {
	for i, r := range rel.Relations {
		if r.TargetType == "" {
			return fmt.Errorf("musicbrainz: relation %d has empty target-type: %w", i, errMalformed)
		}
		if isTranslSource(r) && r.Release == nil {
			return fmt.Errorf("musicbrainz: relation %d is a backward transl-tracklisting relation with no release target: %w", i, errMalformed)
		}
	}

	if len(rel.ArtistCredit) == 0 {
		return fmt.Errorf("musicbrainz: release %s has empty artist-credit: %w", rel.ID, errMalformed)
	}

	for _, m := range rel.Media {
		for _, tr := range assembledTracks(m, true) {
			if len(resolvedTrackCredit(tr)) == 0 {
				return fmt.Errorf(
					"musicbrainz: medium %d track %d has empty artist-credit on both the track and the recording: %w",
					m.Position, tr.Position, errMalformed,
				)
			}
		}
	}

	return nil
}
