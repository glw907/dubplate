package conform

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// nullPolicy says what a JSON null in the ledger means for one field.
// It exists because beets' own consumers do not treat them alike: three
// add_string call sites on the whole distance path are unguarded by a
// truthiness test on the info side, so only those three can turn a None
// into arithmetic, and for every other field None, "" and 0 are
// indistinguishable at the consumer.
type nullPolicy int

const (
	// nullStrict: a null here is a gate failure. These are the three
	// unguarded add_string sites on beets' distance path (artist, album
	// and track title),
	// the only shapes in which a real divergence could arrive. The
	// MusicBrainz translation cannot produce one today, and this is
	// the check that would catch a source that could.
	nullStrict nullPolicy = iota

	// nullNeverExpected: the derivation cannot produce a null here, so
	// one means the derivation changed rather than that the value is
	// absent.
	nullNeverExpected

	// nullEqualsZero: a null compares equal to the Go zero value,
	// because beets' own truthiness guard at the consumer makes None,
	// "" and 0 indistinguishable.
	nullEqualsZero
)

// checkNullable compares want, a ledger scalar that may be JSON null,
// against got, the Go translation's own zero-or-real value, per
// policy. field and the case/release pair name the disagreement so a
// failure identifies the row without a second lookup.
func checkNullable[T comparable](caseID, mbid, field string, want *T, got T, policy nullPolicy) error {
	if want == nil {
		switch policy {
		case nullStrict:
			return fmt.Errorf("case %s: release %s: %s: ledger carries null, which this field forbids, since beets scores it unguarded", caseID, mbid, field)
		case nullNeverExpected:
			return fmt.Errorf("case %s: release %s: %s: ledger carries null, which the derivation should never produce", caseID, mbid, field)
		case nullEqualsZero:
			var zero T
			if got != zero {
				return fmt.Errorf("case %s: release %s: %s: ledger carries null (compares equal to the Go zero value), got %v", caseID, mbid, field, got)
			}
		}
		return nil
	}
	if *want != got {
		return fmt.Errorf("case %s: release %s: %s: got %v, want %v", caseID, mbid, field, got, *want)
	}
	return nil
}

// checkTranslatedAlbum compares one ledger row's recorded AlbumInfo
// against the AlbumInfo the Go translation built, field by field, and
// reports every disagreement rather than the first. caseID and mbid
// name the row in every message so a failure identifies the release
// without a second lookup.
func checkTranslatedAlbum(caseID, mbid string, want analysis.BeetsAlbumInfo, got *matcher.AlbumInfo) error {
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}

	add(checkNullable(caseID, mbid, "album.artist", want.Artist, got.Artist, nullStrict))
	add(checkNullable(caseID, mbid, "album.album", want.Album, got.Album, nullStrict))
	add(checkNullable(caseID, mbid, "album.va", want.VA, got.VA, nullNeverExpected))
	add(checkNullable(caseID, mbid, "album.media", want.Media, got.Media, nullEqualsZero))
	add(checkNullable(caseID, mbid, "album.mediums", want.Mediums, got.Mediums, nullNeverExpected))
	add(checkNullable(caseID, mbid, "album.year", want.Year, got.Year, nullEqualsZero))
	add(checkNullable(caseID, mbid, "album.original_year", want.OriginalYear, got.OriginalYear, nullEqualsZero))
	add(checkNullable(caseID, mbid, "album.country", want.Country, got.Country, nullEqualsZero))
	add(checkNullable(caseID, mbid, "album.label", want.Label, got.Label, nullEqualsZero))
	add(checkNullable(caseID, mbid, "album.catalognum", want.CatalogNum, got.CatalogNum, nullEqualsZero))
	add(checkNullable(caseID, mbid, "album.albumdisambig", want.AlbumDisambig, got.AlbumDisambig, nullEqualsZero))
	add(checkNullable(caseID, mbid, "album.album_id", want.AlbumID, got.AlbumID, nullNeverExpected))
	add(checkNullable(caseID, mbid, "album.data_source", want.DataSource, got.DataSource, nullNeverExpected))

	if len(want.Tracks) != len(got.Tracks) {
		errs = append(errs, fmt.Errorf("case %s: release %s: tracks: got %d tracks, want %d", caseID, mbid, len(got.Tracks), len(want.Tracks)))
	} else {
		for i := range want.Tracks {
			if err := checkTranslatedTrack(caseID, mbid, i, want.Tracks[i], got.Tracks[i]); err != nil {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}

// checkTranslatedTrack compares one track element by element,
// prefixing every disagreement with its index in the track list.
func checkTranslatedTrack(caseID, mbid string, i int, want analysis.BeetsTrackInfo, got matcher.TrackInfo) error {
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	prefix := fmt.Sprintf("tracks[%d].", i)

	add(checkNullable(caseID, mbid, prefix+"title", want.Title, got.Title, nullStrict))
	add(checkNullable(caseID, mbid, prefix+"artist", want.Artist, got.Artist, nullEqualsZero))
	add(checkNullable(caseID, mbid, prefix+"length", want.Length, got.Length, nullEqualsZero))
	add(checkNullable(caseID, mbid, prefix+"index", want.Index, got.Index, nullNeverExpected))
	add(checkNullable(caseID, mbid, prefix+"medium_index", want.MediumIndex, got.MediumIndex, nullNeverExpected))
	add(checkNullable(caseID, mbid, prefix+"medium", want.Medium, got.Medium, nullNeverExpected))
	add(checkNullable(caseID, mbid, prefix+"track_id", want.TrackID, got.TrackID, nullNeverExpected))
	add(checkNullable(caseID, mbid, prefix+"data_source", want.DataSource, got.DataSource, nullNeverExpected))

	return errors.Join(errs...)
}

// findReleaseRequest returns the request in c whose path names a
// release lookup for mbid: an exact match on the lookup path, or that
// path followed by "?", since the query string carries fmt and inc
// parameters the lookup itself does not vary by.
func findReleaseRequest(c *cassette.Case, mbid string) (*cassette.Request, error) {
	prefix := cassette.ReleaseLookupPrefix + mbid
	for i := range c.Requests {
		req := &c.Requests[i]
		if req.PathQuery == prefix || strings.HasPrefix(req.PathQuery, prefix+"?") {
			return req, nil
		}
	}
	return nil, fmt.Errorf("case %s: no release-lookup request for %s", c.ID, mbid)
}

// loadRelease decodes the committed response body a release-lookup
// request for mbid names within c, read from caseDir. No stub, no
// client, no network: the stub belongs to request grading, and reading a
// committed response file from the harness is exactly the permitted
// direction.
func loadRelease(caseDir string, c *cassette.Case, mbid string) (*musicbrainz.Release, error) {
	req, err := findReleaseRequest(c, mbid)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(caseDir, req.Response))
	if err != nil {
		return nil, fmt.Errorf("case %s: read response %s: %w", c.ID, req.Response, err)
	}
	var rel musicbrainz.Release
	if err := json.Unmarshal(data, &rel); err != nil {
		return nil, fmt.Errorf("case %s: decode response %s: %w", c.ID, req.Response, err)
	}
	return &rel, nil
}

// gradeLedger rebuilds every row in l through the Go translation and
// compares it against l's own recorded AlbumInfo, resolving each row's
// case and release response under root. It returns how many rows it
// actually compared, not merely visited, so a caller that asserts
// compared == len(l.Rows) catches a row a broken resolver silently
// skipped rather than reported. A row carrying a Merged block also
// grades through musicbrainz.MergePseudoRelease against the actual
// release it targets, the only place that merge is graded against
// beets rather than a hand-authored fixture.
func gradeLedger(l *analysis.AlbumInfoLedger) (compared int, err error) {
	cases, loadErr := committedCases()
	byID := make(map[string]committedCase, len(cases))
	for _, cc := range cases {
		byID[filepath.Base(cc.dir)] = cc
	}
	errs := []error{loadErr}
	for _, row := range l.Rows {
		cc, ok := byID[row.CaseID]
		if !ok {
			errs = append(errs, fmt.Errorf("row %s/%s: load case: not a committed corpus case", row.CaseID, row.ReleaseMBID))
			continue
		}
		dir, c := cc.dir, cc.c

		rel, relErr := loadRelease(dir, c, row.ReleaseMBID)
		if relErr != nil {
			errs = append(errs, fmt.Errorf("row %s/%s: %w", row.CaseID, row.ReleaseMBID, relErr))
			continue
		}

		tun, tunErr := mergeProfile(matcher.DefaultTunables(), c.Profile)
		if tunErr != nil {
			errs = append(errs, fmt.Errorf("row %s/%s: %w", row.CaseID, row.ReleaseMBID, tunErr))
			continue
		}

		got, transErr := musicbrainz.TranslateAlbum(rel, tun)
		if transErr != nil {
			errs = append(errs, fmt.Errorf("row %s/%s: translate: %w", row.CaseID, row.ReleaseMBID, transErr))
			continue
		}

		if err := checkTranslatedAlbum(row.CaseID, row.ReleaseMBID, row.Album, got); err != nil {
			errs = append(errs, err)
		}
		compared++

		if row.Merged == nil {
			continue
		}

		actualID, ok := musicbrainz.PseudoReleaseTarget(rel)
		if !ok {
			errs = append(errs, fmt.Errorf("row %s/%s: carries a Merged block but PseudoReleaseTarget reports it is not a pseudo-release", row.CaseID, row.ReleaseMBID))
			continue
		}
		actualRel, actualErr := loadRelease(dir, c, actualID)
		if actualErr != nil {
			errs = append(errs, fmt.Errorf("row %s/%s: merged target %s: %w", row.CaseID, row.ReleaseMBID, actualID, actualErr))
			continue
		}
		actualInfo, actualTransErr := musicbrainz.TranslateAlbum(actualRel, tun)
		if actualTransErr != nil {
			errs = append(errs, fmt.Errorf("row %s/%s: merged target %s: translate: %w", row.CaseID, row.ReleaseMBID, actualID, actualTransErr))
			continue
		}
		merged := musicbrainz.MergePseudoRelease(got, actualInfo)
		if err := checkTranslatedAlbum(row.CaseID, row.ReleaseMBID+" (merged)", *row.Merged, merged); err != nil {
			errs = append(errs, err)
		}
	}
	return compared, errors.Join(errs...)
}
