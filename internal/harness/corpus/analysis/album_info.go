package analysis

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// albumInfoRowFloor is the row count corpus/analysis/album_info.json
// must not fall below: one row per distinct release lookup across the
// AlbumInfoSubjects' request logs. Every lookup already needs a row, so
// the floor pins the subject table: a deleted subject fails here.
const albumInfoRowFloor = 50

// AlbumInfoSubject names one committed case the AlbumInfo ledger
// derives rows for, one per distinct release lookup in its log. Why
// records the translation-layer branch that makes the case a subject,
// and the checker refuses a subject without one. Pseudo marks a case
// whose release set holds a pseudo-release (a "transl-tracklisting"
// relation, direction "backward"), so exactly one of its rows must
// carry a merged block. Pseudo is written by hand: deriving it from the
// rows under check would pass a ledger carrying no merged block at all.
type AlbumInfoSubject struct {
	CaseID string
	Why    string
	Pseudo bool
}

// AlbumInfoSubjects is the fixed subject set.
var AlbumInfoSubjects = []AlbumInfoSubject{
	{"clean-match", "the plain baseline: single medium, single credit, no alias, one release event taken through the fallback", false},
	{"media-baseline", "mediums counts unfiltered media while extraction filters them (musicbrainz.py:659 against :638-640)", false},
	{"media-uneven-split", "index assignment 1-based across all valid media (musicbrainz.py:645-646)", false},
	{"va-exact", "the various-artists override and the va_name read (musicbrainz.py:673-681)", false},
	{"various-artists", "the VA override beside the corpus's one release whose two events carry different dates", false},
	{"should-reject", "search fallback: six release lookups in one case, plus multiple release events", false},
	{"non-latin-pseudo-release", "pseudo-release merge; six fields move", true},
	{"real-nonlatin-zemfira", "pseudo-release merge; three fields move", true},
	{"real-nonlatin-zemfira-stock", "the same merge under the stock profile", true},
	{"real-nonlatin-girls-generation", "pseudo-release merge, an oracle-wrong alias probe, and three video recordings at once", true},
	{"real-nonlatin-anna-vissi-essential", "oracle-wrong alias probe (adj-adv-alias-vissi-native-greek)", false},
	{"real-nonlatin-alla-pugacheva-vol1", "oracle-correct alias probe: entity name and release credit coincide", false},
	{"real-nonlatin-x-japan-art-of-life", "oracle-correct alias probe on a single-track release", false},
	{"real-nonlatin-utada-first-love", "bug-locale-alias-ignored's A half, under the estate profile", false},
	{"real-nonlatin-utada-first-love-locale", "the B half, and the corpus's only case running a non-empty import.languages", false},
	{"real-nonlatin-hamasaki-ayumi", "138 video recordings: ignore_video_tracks empties a medium and _add_candidate drops the candidate", false},
	{"real-genre-metallica-master-of-puppets", "one release event whose date equals the top-level date, so the fallback supplies country and date", false},
	{"real-compilation-queen-greatest-hits-ii", "two release events, both equal to the top-level date: the same fallback under a second stratum", false},
	{"real-noise-dylan-bootleg", "the mixed-format route to the \"Media\" sentinel: two Hybrid SACD layers on one release (musicbrainz.py:654-658)", false},
}

// AlbumInfoLedger is corpus/analysis/album_info.json: the translated
// AlbumInfo every candidate the matcher scores is built from, dumped
// through pinned beets so the Go translation layer is graded against
// beets' own answer field by field rather than only through whole-case
// agreement.
type AlbumInfoLedger struct {
	ShimVersion  string         `json:"shim_version"`
	BeetsVersion string         `json:"beets_version"`
	Rows         []AlbumInfoRow `json:"rows"`
}

// AlbumInfoRow is one release lookup's translation. Merged is
// non-nil only on a pseudo-release whose transl-tracklisting merge
// fired, and then Album carries the pre-merge value, so the merge is
// gradeable on its own rather than only through its result.
type AlbumInfoRow struct {
	CaseID      string          `json:"case_id"`
	ReleaseMBID string          `json:"release_mbid"`
	Album       BeetsAlbumInfo  `json:"album"`
	Merged      *BeetsAlbumInfo `json:"merged,omitempty"`
}

// BeetsAlbumInfo mirrors matcher.AlbumInfo field for field. Every
// scalar is a pointer so a beets None survives as a JSON null, distinct
// from the Go zero value; the conform package's nullability policy
// reads that distinction.
type BeetsAlbumInfo struct {
	Artist        *string          `json:"artist"`
	Album         *string          `json:"album"`
	VA            *bool            `json:"va"`
	Media         *string          `json:"media"`
	Mediums       *int             `json:"mediums"`
	Year          *int             `json:"year"`
	OriginalYear  *int             `json:"original_year"`
	Country       *string          `json:"country"`
	Label         *string          `json:"label"`
	CatalogNum    *string          `json:"catalognum"`
	AlbumDisambig *string          `json:"albumdisambig"`
	AlbumID       *string          `json:"album_id"`
	DataSource    *string          `json:"data_source"`
	Tracks        []BeetsTrackInfo `json:"tracks"`
}

// BeetsTrackInfo mirrors matcher.TrackInfo field for field, on
// BeetsAlbumInfo's own pointer convention.
type BeetsTrackInfo struct {
	Title       *string  `json:"title"`
	Artist      *string  `json:"artist"`
	Length      *float64 `json:"length"`
	Index       *int     `json:"index"`
	MediumIndex *int     `json:"medium_index"`
	Medium      *int     `json:"medium"`
	TrackID     *string  `json:"track_id"`
	DataSource  *string  `json:"data_source"`
}

// LoadAlbumInfoLedger reads album_info.json from the analysis
// directory dir.
func LoadAlbumInfoLedger(dir string) (*AlbumInfoLedger, error) {
	return load[AlbumInfoLedger](dir, albumInfoFile, "album info ledger")
}

// CheckAlbumInfoLedger validates the ledger's schema and its coverage
// against the committed corpus, reporting every failure rather than the
// first. It checks six things: the two header fields are present; every
// row resolves to a committed case; the row set is exactly
// AlbumInfoSubjects in both directions, each carrying a rationale; every
// row's release mbid is a release lookup in that case's own request log
// and every such lookup has exactly one row; the row-count floor holds;
// and a merged block sits on exactly the Pseudo subjects, one row
// each. cases is every committed corpus case, keyed by id, so a row naming an id outside the subject set is
// still recognized as a real (but wrong) corpus case rather than
// reported as unresolvable.
func CheckAlbumInfoLedger(cases map[string]*cassette.Case, l *AlbumInfoLedger) error {
	var errs []error

	if l.ShimVersion == "" {
		errs = append(errs, errors.New("album info ledger: shim_version: missing"))
	}
	if l.BeetsVersion == "" {
		errs = append(errs, errors.New("album info ledger: beets_version: missing"))
	}
	if len(l.Rows) < albumInfoRowFloor {
		errs = append(errs, fmt.Errorf("album info ledger: %d rows, want at least %d", len(l.Rows), albumInfoRowFloor))
	}

	wantSubjects, subjectErrs := albumInfoSubjectSet()
	errs = append(errs, subjectErrs...)

	// The tally counts each case's rows per release mbid, so check 4
	// can report both a row naming a lookup the case never made and a
	// lookup no row covers, and check 6 can insist a pseudo case's
	// merged block sits on exactly one of its rows.
	rowsByCase, mergedByCase, rowErrs := tallyLedgerRows(cases, l.Rows, wantSubjects)
	errs = append(errs, rowErrs...)
	errs = append(errs, checkSubjectLookups(cases, rowsByCase)...)
	errs = append(errs, checkMergedBlocks(mergedByCase)...)

	return errors.Join(errs...)
}

// albumInfoSubjectSet returns the case ids AlbumInfoSubjects names, and
// an error for each subject that carries no rationale.
func albumInfoSubjectSet() (map[string]bool, []error) {
	var errs []error
	want := make(map[string]bool, len(AlbumInfoSubjects))
	for _, s := range AlbumInfoSubjects {
		if s.Why == "" {
			errs = append(errs, fmt.Errorf("album info ledger: subject %q carries no rationale", s.CaseID))
		}
		want[s.CaseID] = true
	}
	return want, errs
}

// tallyLedgerRows counts, for each subject case, its rows per release
// mbid and its rows that carry a merged block. It reports a row whose
// case is not committed or not a subject, which it leaves out of both
// counts, and a row whose release is not a lookup in its case's request
// log, which it counts.
func tallyLedgerRows(cases map[string]*cassette.Case, rows []AlbumInfoRow, wantSubjects map[string]bool) (map[string]map[string]int, map[string]int, []error) {
	var errs []error
	rowsByCase := make(map[string]map[string]int, len(rows))
	mergedByCase := make(map[string]int, len(rows))
	for i, row := range rows {
		c, ok := cases[row.CaseID]
		if !ok {
			errs = append(errs, fmt.Errorf("album info ledger: rows[%d]: case %q is not a committed corpus case", i, row.CaseID))
			continue
		}
		if !wantSubjects[row.CaseID] {
			errs = append(errs, fmt.Errorf("album info ledger: %s: not one of the %d named AlbumInfo subjects", row.CaseID, len(AlbumInfoSubjects)))
			continue
		}
		if rowsByCase[row.CaseID] == nil {
			rowsByCase[row.CaseID] = make(map[string]int)
		}
		rowsByCase[row.CaseID][row.ReleaseMBID]++
		if row.Merged != nil {
			mergedByCase[row.CaseID]++
		}
		if !slices.Contains(releaseLookups(c), row.ReleaseMBID) {
			errs = append(errs, fmt.Errorf("album info ledger: %s: release %q is not a release lookup in the case's own request log", row.CaseID, row.ReleaseMBID))
		}
	}
	return rowsByCase, mergedByCase, errs
}

// checkSubjectLookups reports each subject that is not a committed
// case or has no rows, and each release lookup in a subject's request
// log that rowsByCase does not count exactly once.
func checkSubjectLookups(cases map[string]*cassette.Case, rowsByCase map[string]map[string]int) []error {
	var errs []error
	for _, s := range AlbumInfoSubjects {
		c, ok := cases[s.CaseID]
		if !ok {
			errs = append(errs, fmt.Errorf("album info ledger: subject %q is not a committed corpus case", s.CaseID))
			continue
		}
		rows := rowsByCase[s.CaseID]
		if len(rows) == 0 {
			errs = append(errs, fmt.Errorf("album info ledger: missing rows for subject %q", s.CaseID))
			continue
		}
		for _, mbid := range releaseLookups(c) {
			switch rows[mbid] {
			case 1:
			case 0:
				errs = append(errs, fmt.Errorf("album info ledger: %s: release lookup %q has no row; the derivation skipped it", s.CaseID, mbid))
			default:
				errs = append(errs, fmt.Errorf("album info ledger: %s: release lookup %q has %d rows, want exactly 1", s.CaseID, mbid, rows[mbid]))
			}
		}
	}
	return errs
}

// checkMergedBlocks reports each subject whose count of merged rows is
// not one for a Pseudo subject, or not zero for any other.
func checkMergedBlocks(mergedByCase map[string]int) []error {
	var errs []error
	for _, s := range AlbumInfoSubjects {
		merged := mergedByCase[s.CaseID]
		if s.Pseudo {
			if merged != 1 {
				errs = append(errs, fmt.Errorf("album info ledger: %s: %d rows carry a merged block, want exactly 1: the subject is marked Pseudo", s.CaseID, merged))
			}
			continue
		}
		if merged != 0 {
			errs = append(errs, fmt.Errorf("album info ledger: %s: %d rows carry a merged block, want none: the subject is not marked Pseudo", s.CaseID, merged))
		}
	}
	return errs
}

// releaseLookups returns the release mbids c's own request log fetches
// by id, in log order. A search request's path is /ws/2/release? and
// never carries the trailing slash, so the prefix alone is the filter.
func releaseLookups(c *cassette.Case) []string {
	var mbids []string
	for _, req := range c.Requests {
		rest, ok := strings.CutPrefix(req.PathQuery, cassette.ReleaseLookupPrefix)
		if !ok {
			continue
		}
		mbid, _, _ := strings.Cut(rest, "?")
		if mbid != "" {
			mbids = append(mbids, mbid)
		}
	}
	return mbids
}
