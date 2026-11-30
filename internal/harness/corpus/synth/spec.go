package synth

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// Op names what an [Override] does to the derived item set.
type Op string

// Override operations.
const (
	OpField   Op = "field"   // merge Fields into the item at Index
	OpMissing Op = "missing" // drop the item at Index entirely
	OpExtra   Op = "extra"   // append a brand-new item carrying Fields
)

// ReleaseSpec is the compact input `harness corpus synth --spec` reads: one
// invented release, its track lists, and the item-set perturbations a
// case wants on top of it.
type ReleaseSpec struct {
	// Album is the release title, both the case's item-level "album"
	// tag and the WS/2 document's "title".
	Album string `json:"album"`
	// Artist is the release-level artist display name. Ignored for
	// display purposes when VariousArtists is set (beets overwrites it
	// from its own va_name config once it detects the well-known
	// Various Artists MBID), but still required: it names the artist
	// credit's display string in the invented document.
	Artist string `json:"artist"`
	// VariousArtists marks the release's artist-credit with
	// MusicBrainz's own well-known Various Artists id, the sole signal
	// beets' musicbrainz plugin uses to set AlbumInfo.va.
	VariousArtists bool `json:"various_artists,omitempty"`
	// Date is the release date, "YYYY-MM-DD", "YYYY-MM", or "YYYY"; it
	// also seeds every derived item's "year" tag and, absent an
	// OriginalDate override, the release-group's first-release-date.
	Date string `json:"date"`
	// OriginalDate sets the release-group's first-release-date. Nil
	// means it equals Date, a non-empty value replaces it, and an
	// explicit "" emits an empty first-release-date.
	OriginalDate *string `json:"original_date,omitempty"`
	// Country is the release's WS/2 country code (for example "US").
	Country string `json:"country"`
	// Label and CatalogNumber populate a single label-info entry when
	// either is set; leaving both empty emits an empty label-info list.
	Label         string `json:"label,omitempty"`
	CatalogNumber string `json:"catalog_number,omitempty"`
	// Disambiguation is the release's own disambiguation comment.
	Disambiguation string `json:"disambiguation,omitempty"`
	// MBAlbumID is the invented release id: every derived item's
	// mb_albumid, the WS/2 document's own "id", and the request log's
	// release lookup path.
	MBAlbumID string `json:"mb_albumid"`
	// Profile names the corpus/profiles config the case derives under
	// ("estate" or "stock").
	Profile string `json:"profile"`
	// EvalDate is the case's pinned evaluation date.
	EvalDate string `json:"eval_date"`
	// Media lists the release's discs, in order.
	Media []Medium `json:"media"`
	// Items, when non-empty, replaces the release-derived item set
	// wholesale: Overrides is not applied in this mode, and the caller
	// is responsible for every field, including mb_albumid.
	Items []cassette.ItemFields `json:"items,omitempty"`
	// Overrides perturbs the release-derived item set. Ignored when
	// Items is set.
	Overrides []Override `json:"overrides,omitempty"`
	// AllowAlbumIDOverride lifts the mb_albumid fence. Only the
	// wrong-ID-then-search shape needs it: every other case terminates
	// under the no-failing-request constraint only because every item
	// resolves to the same looked-up release.
	AllowAlbumIDOverride bool `json:"allow_album_id_override,omitempty"`
}

// Medium is one disc's track list.
type Medium struct {
	// Format is the WS/2 medium format ("CD", "Vinyl", ...).
	Format string  `json:"format"`
	Tracks []Track `json:"tracks"`
}

// Track is one release track, addressed by its position within its
// medium (1-based, matching beets' own per-disc track numbering).
type Track struct {
	Title    string  `json:"title"`
	Length   float64 `json:"length"` // seconds
	Position int     `json:"position"`
	// ArtistCredit overrides the track's own artist credit, for a
	// various-artists release where each track carries a different
	// performer. Empty means the release-level Artist applies.
	ArtistCredit string `json:"artist_credit,omitempty"`
}

// artist returns the track's performer: its own credit, else release.
func (t Track) artist(release string) string {
	if t.ArtistCredit != "" {
		return t.ArtistCredit
	}
	return release
}

// Override perturbs one derived item, or appends a new one that
// matches no candidate track.
type Override struct {
	Op Op `json:"op"`
	// Index selects the derived item OpField and OpMissing act on
	// (0-based, in release track order). Unused for OpExtra.
	Index int `json:"index,omitempty"`
	// Fields is merged onto the item at Index (OpField), or becomes
	// the whole of a brand-new item (OpExtra). mb_albumid is rejected
	// here unless the spec sets AllowAlbumIDOverride; OpExtra always
	// carries the release's own mb_albumid regardless.
	Fields cassette.ItemFields `json:"fields,omitempty"`
}

// validate checks the spec carries every field [Build] needs before
// it starts inventing ids and rendering a document.
func (s *ReleaseSpec) validate() error {
	switch {
	case s.Album == "":
		return errors.New("spec has no album")
	case s.Artist == "":
		return errors.New("spec has no artist")
	case s.Date == "":
		return errors.New("spec has no date")
	case !validDate(s.Date):
		return fmt.Errorf("spec date %q is not YYYY-MM-DD, YYYY-MM, or YYYY", s.Date)
	case s.Country == "":
		return errors.New("spec has no country")
	case s.MBAlbumID == "":
		return errors.New("spec has no mb_albumid")
	case s.Profile == "":
		return errors.New("spec has no profile")
	case s.EvalDate == "":
		return errors.New("spec has no eval_date")
	}
	if len(s.Items) == 0 && len(s.Media) == 0 {
		return errors.New("spec has no media, and items was not supplied as an independent item set")
	}
	for i, m := range s.Media {
		if m.Format == "" {
			return fmt.Errorf("synth: spec: media[%d]: format: missing", i)
		}
		if len(m.Tracks) == 0 {
			return fmt.Errorf("synth: spec: media[%d]: tracks: empty", i)
		}
	}
	return nil
}

// dateLayouts are the release-date precisions a spec may carry, the
// three MusicBrainz itself records.
var dateLayouts = []string{"2006-01-02", "2006-01", "2006"}

func validDate(date string) bool {
	return slices.ContainsFunc(dateLayouts, func(layout string) bool {
		_, err := time.Parse(layout, date)
		return err == nil
	})
}
