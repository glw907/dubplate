package analysis

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// fileTagRowFloor is the row count corpus/analysis/file_tags.json
// must not fall below. Every subject already needs a row, so the floor
// pins the length of FileTagSubjects: a deleted subject fails here.
const fileTagRowFloor = 12

// FileTagSubject names one case, and the item within it, the file-tags
// ledger derives a row for. ItemIndex is the key into the case's
// Expected.AppliedFields that the oracle derivation selects, so a row
// matches its subject only on both fields.
type FileTagSubject struct {
	CaseID    string
	ItemIndex int
}

// FileTagSubjects is the fixed subject set
// corpus/analysis/file_tags.json is derived over: smoke and structural
// cases plus real-catalog cases. corpus/README.md's file-tags section
// records why each was chosen.
var FileTagSubjects = []FileTagSubject{
	{CaseID: "clean-match"},
	{CaseID: "media-uneven-split"},
	{CaseID: "va-exact"},
	{CaseID: "non-latin-pseudo-release"},
	{CaseID: "year-reissue-ratio-penalty"},
	{CaseID: "real-classical-karajan-beethoven-89"},
	{CaseID: "real-reissue-nevermind-2011"},
	{CaseID: "real-boxset-james-brown-star-time"},
	{CaseID: "real-nonlatin-utada-first-love"},
	{CaseID: "real-noise-dylan-bootleg"},
	{CaseID: "real-genre-public-enemy-nation-millions"},
	{CaseID: "real-decoy-mozart-requiem"},
}

// FileTagLedger is corpus/analysis/file_tags.json: the file-level
// applied-tag ledger internal/harness/corpus/oracle's derive_file_tags.py
// emits by writing each subject's recorded fields into a fresh copy of
// the vendored template FLAC and reading the result back independently.
//
// Its consumer is the pure-Go FLAC tag writer in internal/engine/tagio:
// WritableFields is the conformance target, and Template holds the
// read-only remainder every read-back reports from the container
// itself, never from a subject. The checks in this file never run a Go
// writer: they are schema, coverage, and key-membership only.
type FileTagLedger struct {
	ShimVersion    string         `json:"shim_version"`
	BeetsVersion   string         `json:"beets_version"`
	WritableFields []string       `json:"writable_fields"`
	ReadonlyFields []string       `json:"readonly_fields"`
	Template       map[string]any `json:"template"`
	Rows           []FileTagRow   `json:"rows"`
}

// FileTagRow is one subject's write/read-back result. Values
// holds only the writable set; the read-only remainder every read-back
// reports lives once, in the ledger's own shared Template block.
type FileTagRow struct {
	CaseID    string         `json:"case_id"`
	ItemIndex int            `json:"item_index"`
	Values    map[string]any `json:"values"`
}

// loadFileTagLedger reads file_tags.json from the analysis directory
// dir.
func loadFileTagLedger(dir string) (*FileTagLedger, error) {
	return load[FileTagLedger](dir, fileTagsFile, "file tag ledger")
}

// CheckFileTagLedger validates the ledger's schema, that every row
// resolves into a committed corpus case's Expected.AppliedFields, that
// every row's value keys sit inside the ledger's writable-set header
// (never a second, hand-maintained copy of that list) and never carry a
// read-only key, that each of FileTagSubjects has exactly one row and
// no row names anything else, and the row-count floor. cases holds
// every committed case by id, not only the subjects, so a stray row is
// reported as the wrong case rather than as a missing one.
func CheckFileTagLedger(cases map[string]*cassette.Case, l *FileTagLedger) error {
	var errs []error

	if l.ShimVersion == "" {
		errs = append(errs, errors.New("file tag ledger: shim_version: missing"))
	}
	if l.BeetsVersion == "" {
		errs = append(errs, errors.New("file tag ledger: beets_version: missing"))
	}
	if len(l.WritableFields) == 0 {
		errs = append(errs, errors.New("file tag ledger: writable_fields: missing"))
	}
	if len(l.ReadonlyFields) == 0 {
		errs = append(errs, errors.New("file tag ledger: readonly_fields: missing"))
	}
	if len(l.Rows) < fileTagRowFloor {
		errs = append(errs, fmt.Errorf("file tag ledger: %d rows, want at least %d", len(l.Rows), fileTagRowFloor))
	}

	writable := stringSet(l.WritableFields)
	readonly := make(map[string]bool, len(l.ReadonlyFields))
	for _, f := range l.ReadonlyFields {
		readonly[f] = true
		if _, ok := l.Template[f]; !ok {
			errs = append(errs, fmt.Errorf("file tag ledger: template block is missing read-only field %q", f))
		}
	}

	rowsBySubject, rowErrs := tallyFileTagRows(cases, l.Rows, writable, readonly)
	errs = append(errs, rowErrs...)
	errs = append(errs, checkFileTagSubjects(rowsBySubject)...)

	return errors.Join(errs...)
}

// tallyFileTagRows counts the rows naming each subject, keyed on case
// id and item index together. It reports a row whose case is not
// committed, which it leaves out of the count, and a row that names no
// subject, does not resolve into its case's applied_fields, or carries
// a value key outside the writable set.
func tallyFileTagRows(cases map[string]*cassette.Case, rows []FileTagRow, writable, readonly map[string]bool) (map[FileTagSubject]int, []error) {
	var errs []error
	wantSubjects := make(map[FileTagSubject]bool, len(FileTagSubjects))
	for _, s := range FileTagSubjects {
		wantSubjects[s] = true
	}
	rowsBySubject := make(map[FileTagSubject]int, len(rows))

	for i, row := range rows {
		c, ok := cases[row.CaseID]
		if !ok {
			errs = append(errs, fmt.Errorf("file tag ledger: rows[%d]: case %q is not a committed corpus case", i, row.CaseID))
			continue
		}
		subject := FileTagSubject{CaseID: row.CaseID, ItemIndex: row.ItemIndex}
		rowsBySubject[subject]++
		if !wantSubjects[subject] {
			errs = append(errs, fmt.Errorf("file tag ledger: %s: item %d is not one of the %d named file-tags subjects", row.CaseID, row.ItemIndex, len(FileTagSubjects)))
		}
		if c.Expected == nil {
			errs = append(errs, fmt.Errorf("file tag ledger: %s: case carries no expected record to resolve against", row.CaseID))
			continue
		}
		if _, ok := c.Expected.AppliedFields[strconv.Itoa(row.ItemIndex)]; !ok {
			errs = append(errs, fmt.Errorf("file tag ledger: %s: item index %d does not resolve into the case's own applied_fields", row.CaseID, row.ItemIndex))
		}
		for _, key := range slices.Sorted(maps.Keys(row.Values)) {
			if readonly[key] {
				errs = append(errs, fmt.Errorf("file tag ledger: %s: row carries read-only field %q; it belongs only in the shared template block", row.CaseID, key))
				continue
			}
			if !writable[key] {
				errs = append(errs, fmt.Errorf("file tag ledger: %s: row carries key %q outside the ledger's own writable_fields header", row.CaseID, key))
			}
		}
	}
	return rowsBySubject, errs
}

// checkFileTagSubjects reports each subject that rowsBySubject does not
// count exactly once.
func checkFileTagSubjects(rowsBySubject map[FileTagSubject]int) []error {
	var errs []error
	for _, s := range FileTagSubjects {
		switch n := rowsBySubject[s]; n {
		case 1:
		case 0:
			errs = append(errs, fmt.Errorf("file tag ledger: missing row for subject %q item %d", s.CaseID, s.ItemIndex))
		default:
			errs = append(errs, fmt.Errorf("file tag ledger: subject %q item %d has %d rows, want exactly 1", s.CaseID, s.ItemIndex, n))
		}
	}
	return errs
}
