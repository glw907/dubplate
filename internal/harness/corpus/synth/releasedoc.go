package synth

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// ProjectItems reads doc, a WS/2 release document's raw bytes (a
// captured case's responses/001.json, verbatim), and derives the
// baseline item set a real rip of that release would carry: one item
// per track, release order, the same shape [Build] derives from a
// [ReleaseSpec]. overrides then perturbs that baseline through the same
// field, missing, and extra vocabulary a synthetic spec uses, so the
// mistagged and partial-rip axes reach their divergence the same way
// every other case does. mb_albumid is fenced, as it is for a spec
// that leaves AllowAlbumIDOverride unset.
//
// This is the sanctioned reader of a captured response
// (corpus/README.md, "The seed-items tool"): a captured document
// carries per-track fields (title, length, recording id) no MBID or
// axis label can invent, and this is the only code path in the corpus
// tooling that opens one.
func ProjectItems(doc []byte, overrides []Override) ([]cassette.ItemFields, error) {
	rel, err := decodeRelease(doc)
	if err != nil {
		return nil, err
	}
	if rel.ID == "" {
		return nil, errors.New("release document has no id")
	}
	if len(rel.Media) == 0 {
		return nil, errors.New("release document has no media")
	}

	albumArtist := creditString(rel.ArtistCredit)
	year := releaseYear(rel.Date)
	multiDisc := len(rel.Media) > 1
	comp := isVariousArtists(rel.ArtistCredit)

	var items []cassette.ItemFields
	for mi, m := range rel.Media {
		for _, tr := range m.Tracks {
			title := tr.Title
			if title == "" {
				title = tr.Recording.Title
			}
			row := trackRow{
				album:       rel.Title,
				albumArtist: albumArtist,
				artist:      trackArtist(tr, albumArtist),
				title:       title,
				albumID:     rel.ID,
				length:      seconds(tr.Length),
				track:       int(tr.Position),
				year:        year,
				comp:        comp,
			}
			if multiDisc {
				row.disc = mi + 1
			}
			item := row.item()
			item["mb_trackid"] = tr.Recording.ID
			items = append(items, item)
		}
	}

	return applyOverrides(items, overrides, rel.ID, false)
}

// decodeRelease parses doc as a WS/2 release document.
func decodeRelease(doc []byte) (*releaseDoc, error) {
	var rel releaseDoc
	if err := json.Unmarshal(doc, &rel); err != nil {
		return nil, fmt.Errorf("synth: parse release document: %w", err)
	}
	return &rel, nil
}

// flexPosition decodes a WS/2 track or medium "position" field: the
// live MusicBrainz API renders it as a JSON number, but the documents
// this package builds render it as a JSON string, and both shapes
// appear in the committed corpus.
type flexPosition int

// UnmarshalJSON implements [json.Unmarshaler].
func (p *flexPosition) UnmarshalJSON(data []byte) error {
	var n int
	if err := json.Unmarshal(data, &n); err == nil {
		*p = flexPosition(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("position: neither a number nor a string: %w", err)
	}
	parsed, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("position: %q is not an integer: %w", s, err)
	}
	*p = flexPosition(parsed)
	return nil
}

// releaseDoc is the decode shape of a WS/2 release document, whether
// captured from the live API or built by [Build]: the fields a baseline
// item set needs plus the structural facts the fact-verified axes
// confirm (Status, ReleaseGroup, Aliases). encoding/json drops every
// other field a maximal `inc=` lookup returns.
type releaseDoc struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Date         string          `json:"date"`
	Status       string          `json:"status"`
	ArtistCredit []docCredit     `json:"artist-credit"`
	Media        []docMedium     `json:"media"`
	ReleaseGroup docReleaseGroup `json:"release-group"`
	Aliases      []alias         `json:"aliases"`
}

// docReleaseGroup is a release's parent release-group, read for its
// first-release-date: a year-penalty case turns on that date and the
// release's own date diverging.
type docReleaseGroup struct {
	FirstReleaseDate string `json:"first-release-date"`
}

// alias is one documented alias, on either a release itself (rare) or
// an artist-credit entry's artist. Type and Locale decode to "" when
// the document carries a JSON null, the shape a real WS/2 document
// gives an alias the API has not classified.
type alias struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Locale string `json:"locale"`
}

// docCredit is one artist-credit entry: a display name, and the
// joinphrase WS/2 inserts before the next entry ("Marvin Gaye" + " & "
// + "Tammi Terrell"), which [creditString] reassembles into the same
// single display string beets itself builds from a multi-entry credit.
type docCredit struct {
	Name       string    `json:"name"`
	JoinPhrase string    `json:"joinphrase"`
	Artist     docArtist `json:"artist"`
}

// docArtist is one artist-credit entry's artist object.
type docArtist struct {
	ID      string  `json:"id"`
	Aliases []alias `json:"aliases"`
}

// docMedium is one disc's track list.
type docMedium struct {
	Tracks []docTrack `json:"tracks"`
}

// docTrack is one WS/2 track. Title is the track-level title the live
// API returns; a document built by [marshalRelease] always leaves it
// empty, so [ProjectItems] falls back to Recording.Title, matching
// beets' own get_tracks_from_medium behavior.
type docTrack struct {
	Position     flexPosition `json:"position"`
	Title        string       `json:"title"`
	Length       int          `json:"length"` // milliseconds
	ArtistCredit []docCredit  `json:"artist-credit"`
	Recording    docRecording `json:"recording"`
}

// docRecording is a track's nested recording.
type docRecording struct {
	ID           string      `json:"id"`
	Title        string      `json:"title"`
	ArtistCredit []docCredit `json:"artist-credit"`
}

// creditString reassembles credits into the one display string beets
// builds from a WS/2 artist-credit array: each entry's name followed
// by its own joinphrase, concatenated in order.
func creditString(credits []docCredit) string {
	var b strings.Builder
	for _, c := range credits {
		b.WriteString(c.Name)
		b.WriteString(c.JoinPhrase)
	}
	return b.String()
}

// isVariousArtists reports whether credits' lead artist carries
// MusicBrainz's well-known Various Artists id, the same signal
// [singleArtistCredit] writes for a synthetic VA release and the sole
// one beets' musicbrainz plugin reads to set AlbumInfo.va.
func isVariousArtists(credits []docCredit) bool {
	return len(credits) > 0 && credits[0].Artist.ID == variousArtistsMBID
}

// trackArtist returns tr's own performer credit string: its
// track-level credit when the live API populates one, else its
// recording's credit (the shape a document built by [marshalRelease]
// always uses), else fallback (the release's own albumartist).
func trackArtist(tr docTrack, fallback string) string {
	if name := creditString(tr.ArtistCredit); name != "" {
		return name
	}
	if name := creditString(tr.Recording.ArtistCredit); name != "" {
		return name
	}
	return fallback
}
