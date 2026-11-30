// Package synth authors conformance-corpus item sets from MusicBrainz
// WS/2 release documents, in both directions.
//
// The synthetic half turns a compact [ReleaseSpec] into a case: a
// single ID-lookup request against an invented release, the document
// that request returns, and the pinned item set beets matches against
// it. [Build] derives the item set from the release by default (one
// item per track, in release order) and then applies the spec's
// Overrides, so a case expressing "the release's own tracks, with one
// deliberate divergence" needs only the divergence spelled out. A case
// that needs a wholly independent item set supplies Items instead.
// Every value Build invents (release, artist, recording, and track ids)
// is deterministic, so re-running `harness corpus synth` against an
// already-authored spec reproduces it byte for byte.
//
// The reading half works from a real captured document. [ProjectItems]
// derives the baseline item set a real rip of that release would carry
// and perturbs it with the same [Override] vocabulary, and [FactsText]
// renders the document's structural facts for a human to confirm.
package synth

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// Build derives a complete case from spec: the pinned item set (from
// spec.Media plus spec.Overrides, or spec.Items verbatim), the
// canonical ID-lookup request log entry, and the WS/2 release document
// that entry names. id becomes the case's own [cassette.Case.ID], the
// same convention `harness corpus capture --out <dir>` already uses
// (filepath.Base of the output directory).
//
// The returned release document is the exact bytes the request's
// response should hold. Build never touches disk, so the request's
// Response is left empty until [Write] writes the document.
func Build(id string, spec *ReleaseSpec) (*cassette.Case, []byte, error) {
	if err := spec.validate(); err != nil {
		return nil, nil, err
	}

	items, err := buildItems(spec)
	if err != nil {
		return nil, nil, err
	}

	rel := buildRelease(spec)
	doc, err := marshalRelease(rel)
	if err != nil {
		return nil, nil, err
	}

	pathQuery := cassette.ReleaseLookupPathQuery(spec.MBAlbumID)

	c := &cassette.Case{
		ID:       id,
		Input:    cassette.Input{Items: items},
		Profile:  spec.Profile,
		EvalDate: spec.EvalDate,
		Requests: []cassette.Request{
			{Method: http.MethodGet, PathQuery: pathQuery},
		},
	}
	return c, doc, nil
}

// Write lays out the case [Build] returned as a case directory at dir:
// doc as the first response, c's one request pointed at it, and c as
// case.json. Like [cassette.CreateCase], it refuses a dir that already
// holds a case.
func Write(dir string, c *cassette.Case, doc []byte) error {
	if err := cassette.CreateCase(dir); err != nil {
		return fmt.Errorf("synth: %w", err)
	}
	name, err := cassette.WriteResponse(dir, 1, doc)
	if err != nil {
		return err
	}
	c.Requests[0].Response = name
	if err := cassette.SaveCase(dir, c); err != nil {
		return fmt.Errorf("write case: %w", err)
	}
	return nil
}

// buildItems returns spec's pinned item set: spec.Items verbatim when
// set, or the release's own tracks (one item per track, release order)
// with spec.Overrides applied.
func buildItems(spec *ReleaseSpec) ([]cassette.ItemFields, error) {
	if len(spec.Items) > 0 {
		return spec.Items, nil
	}

	multiDisc := len(spec.Media) > 1
	var items []cassette.ItemFields
	for mi, m := range spec.Media {
		for _, tr := range m.Tracks {
			row := trackRow{
				album:       spec.Album,
				albumArtist: spec.Artist,
				artist:      tr.artist(spec.Artist),
				title:       tr.Title,
				albumID:     spec.MBAlbumID,
				length:      tr.Length,
				track:       tr.Position,
				year:        releaseYear(spec.Date),
				comp:        spec.VariousArtists,
			}
			if multiDisc {
				row.disc = mi + 1
			}
			items = append(items, row.item())
		}
	}

	return applyOverrides(items, spec.Overrides, spec.MBAlbumID, spec.AllowAlbumIDOverride)
}

// trackRow is one derived item before it becomes a [cassette.ItemFields],
// so the item's keys are spelled in one place for both the synthetic
// and the reading half.
type trackRow struct {
	album, albumArtist, artist, title, albumID string
	length                                     float64 // seconds
	track, year                                int
	disc                                       int // 0 for a single-medium release
	comp                                       bool
}

// item renders r. A single-artist, single-medium item carries neither
// a comp nor a disc key, rather than a false or zero one.
func (r trackRow) item() cassette.ItemFields {
	item := cassette.ItemFields{
		"album":        r.album,
		"albumartist":  r.albumArtist,
		"artist":       r.artist,
		"title":        r.title,
		"length":       r.length,
		"track":        r.track,
		"year":         r.year,
		mbAlbumIDField: r.albumID,
	}
	if r.comp {
		item["comp"] = true
	}
	if r.disc != 0 {
		item["disc"] = r.disc
	}
	return item
}

// releaseYear returns the calendar year from a release date, or 0 if
// date does not start with a parseable year. [ReleaseSpec.validate]
// rejects a malformed spec date before Build calls it.
func releaseYear(date string) int {
	year, _, _ := strings.Cut(date, "-")
	n, err := strconv.Atoi(year)
	if err != nil {
		return 0
	}
	return n
}
