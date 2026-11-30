//go:build oracle

package oracle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// componentTable runs derive_component.py and returns the table it
// prints, unparsed. Every row is a literal argument tuple applied to a
// beets distance primitive under beets' own shipped defaults, so the
// script takes no case, no profile, and no MusicBrainz response.
func componentTable(ctx context.Context, opts Options) ([]byte, error) {
	raw, err := runScript(ctx, opts, "derive_component.py")
	if err != nil {
		return nil, fmt.Errorf("oracle: component table: %w", err)
	}
	return raw, nil
}

// tieInput is the envelope derive_ties.py reads: the case's items and
// pinned date, plus the identity of the candidate whose assignment is
// measured.
type tieInput struct {
	CaseID   string                `json:"case_id"`
	EvalDate string                `json:"eval_date"`
	AlbumID  string                `json:"album_id"`
	Source   string                `json:"source"`
	Items    []cassette.ItemFields `json:"items"`
}

// ties measures whether the optimal track assignment for c's best
// candidate is unique, returning the ledger row for it. The case must
// already carry a derived record: Candidates[0] is the selector, so a
// case that has never been frozen has no candidate to ask about. A
// record carrying no candidate at all (a zero-track release, dropped
// by beets' own _add_candidate) has no tie question to ask either;
// ties returns a [analysis.TieSkipped] row for it instead of an
// error, and never starts the replay stub or the Python derivation.
func ties(ctx context.Context, opts Options, c *cassette.Case) (entry analysis.TieEntry, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("oracle: ties %s: %w", c.ID, err)
		}
	}()
	if c.Expected == nil {
		return analysis.TieEntry{}, errors.New("case carries no derived record")
	}
	if len(c.Expected.Candidates) == 0 {
		return analysis.TieEntry{
			CaseID: c.ID,
			Status: analysis.TieSkipped,
			Reason: "record carries no candidate; a zero-track release is dropped by beets' own _add_candidate before the tie question can be asked",
		}, nil
	}
	best := c.Expected.Candidates[0]

	s, err := openSession(c, opts.Dir)
	if err != nil {
		return analysis.TieEntry{}, err
	}
	defer s.Close()

	input, err := writeJSON(s.scratch, "input.json", tieInput{
		CaseID:   c.ID,
		EvalDate: c.EvalDate,
		AlbumID:  best.AlbumID,
		Source:   best.Source,
		Items:    c.Input.Items,
	})
	if err != nil {
		return analysis.TieEntry{}, err
	}
	raw, err := runScript(ctx, opts, "derive_ties.py", s.profile, input)
	if err != nil {
		return analysis.TieEntry{}, err
	}

	if err := json.Unmarshal(raw, &entry); err != nil {
		return analysis.TieEntry{}, fmt.Errorf("decode measurement: %w", err)
	}
	if entry.CaseID != c.ID {
		return analysis.TieEntry{}, fmt.Errorf("measurement reports case %q", entry.CaseID)
	}
	return entry, nil
}

// albumInfoInput is the envelope derive_album_info.py reads: the case's
// pinned date plus the release ids to translate, in log order.
type albumInfoInput struct {
	CaseID   string   `json:"case_id"`
	EvalDate string   `json:"eval_date"`
	Lookups  []string `json:"lookups"`
}

// albumInfo runs derive_album_info.py against one case and returns the
// ledger document it prints, one row per release-lookup request in the
// case's own log, unparsed. Which cases are subjects is the caller's
// decision.
func albumInfo(ctx context.Context, opts Options, c *cassette.Case) (raw []byte, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("oracle: album info %s: %w", c.ID, err)
		}
	}()
	lookups := releaseLookups(c)
	if len(lookups) == 0 {
		return nil, errors.New("case logs no release lookup to translate")
	}

	s, err := openSession(c, opts.Dir)
	if err != nil {
		return nil, err
	}
	defer s.Close()

	input, err := writeJSON(s.scratch, "input.json", albumInfoInput{CaseID: c.ID, EvalDate: c.EvalDate, Lookups: lookups})
	if err != nil {
		return nil, err
	}
	return runScript(ctx, opts, "derive_album_info.py", s.profile, input)
}

// releaseLookups returns the release ids c's own request log fetches by
// id, in log order and without repeats. It selects the derivation's work
// where analysis.CheckAlbumInfoLedger's own walk validates the result,
// so the two never share a decision.
func releaseLookups(c *cassette.Case) []string {
	var mbids []string
	seen := make(map[string]bool, len(c.Requests))
	for _, req := range c.Requests {
		mbid, ok := req.ReleaseLookupMBID()
		if !ok || seen[mbid] {
			continue
		}
		seen[mbid] = true
		mbids = append(mbids, mbid)
	}
	return mbids
}

// defectFreeSubject is one string-heuristic case the defect-free
// derivation runs over. ResponsePath and Items are what the script
// needs to rebuild the candidate and the item set: an album distance
// takes the candidate's whole track list and a solved assignment,
// neither of which the committed record carries. PatternTable names
// the substitution the figures are derived under, one of the legal
// values DefectFree.PatternTable carries; an empty PatternTable asks
// the script to leave SD_PATTERNS untouched, the baseline run that reproduces the
// committed figures. ResponsePath is relative to the case directory, and
// defectFree joins it onto that directory before the script reads it.
type defectFreeSubject struct {
	CaseID       string `json:"case_id"`
	ResponsePath string `json:"response_path"`
	ReleaseMBID  string `json:"release_mbid"`
	EvalDate     string `json:"eval_date"`
	PatternTable string `json:"pattern_table"`
}

// defectFreeSubjectInput is one subject as the script reads it, with
// the item set read from the case's own committed input.
type defectFreeSubjectInput struct {
	defectFreeSubject
	Items []cassette.ItemFields `json:"items"`
}

// defectFree runs derive_defect_free.py over subjects and returns the
// figures it prints, unparsed, from one beets process for the whole
// batch, because nothing here renders a profile or otherwise changes
// beets' config between subjects.
func defectFree(ctx context.Context, opts Options, subjects []defectFreeSubject) (raw []byte, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("oracle: defect free: %w", err)
		}
	}()
	root, err := harness.RepoRoot()
	if err != nil {
		return nil, err
	}

	inputs := make([]defectFreeSubjectInput, 0, len(subjects))
	for _, s := range subjects {
		dir := filepath.Join(root, "corpus", "cases", s.CaseID)
		c, err := cassette.LoadCase(dir)
		if err != nil {
			return nil, fmt.Errorf("load case %s: %w", s.CaseID, err)
		}
		s.ResponsePath = filepath.Join(dir, s.ResponsePath)
		inputs = append(inputs, defectFreeSubjectInput{defectFreeSubject: s, Items: c.Input.Items})
	}

	scratch, err := newScratch()
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(scratch) }()

	input, err := writeJSON(scratch, "input.json", struct {
		Subjects []defectFreeSubjectInput `json:"subjects"`
	}{inputs})
	if err != nil {
		return nil, err
	}
	return runScript(ctx, opts, "derive_defect_free.py", input)
}

// fileTagSubject is one subject the file-tags ledger derives a row
// for: a committed case id, the item's index in that case's own
// Expected.AppliedFields, and the field values themselves, read
// straight off the corpus rather than re-specified here.
type fileTagSubject struct {
	CaseID        string         `json:"case_id"`
	ItemIndex     int            `json:"item_index"`
	AppliedFields map[string]any `json:"applied_fields"`
}

// fileTags runs derive_file_tags.py against subjects and returns the
// ledger document it prints, unparsed: one process for every subject,
// one JSON document out. Every write happens inside a scratch copy of
// the vendored template FLAC (testdata/template.flac), never on a path
// that reaches the corpus.
func fileTags(ctx context.Context, opts Options, subjects []fileTagSubject) (raw []byte, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("oracle: file tags: %w", err)
		}
	}()
	scratch, err := newScratch()
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(scratch) }()

	input, err := writeJSON(scratch, "input.json", subjects)
	if err != nil {
		return nil, err
	}
	return runScript(ctx, opts, "derive_file_tags.py", input)
}

// checkLedger compares raw, a fresh derivation of the ledger committed
// at path, against that file, or under -update-ledgers rewrites path
// from ledger instead.
func checkLedger(t *testing.T, path string, ledger any, raw []byte) {
	t.Helper()
	if *updateLedgers {
		data, err := json.MarshalIndent(ledger, "", "  ")
		if err != nil {
			t.Fatalf("encode %s: %v", path, err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		t.Logf("rewrote %s", path)
		return
	}

	committed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read committed ledger: %v", err)
	}
	equal, err := ledgersEqual(raw, committed)
	if err != nil {
		t.Fatal(err)
	}
	if !equal {
		t.Errorf("re-derivation diverges from %s; re-run with -update-ledgers to see the new ledger", path)
	}
}

// ledgersEqual reports whether two encodings of a ledger decode to the
// same value. It compares decoded values, not bytes, because the
// committed file is indented for review while the shim prints one line.
func ledgersEqual(derived, committed []byte) (bool, error) {
	var d, c any
	if err := json.Unmarshal(derived, &d); err != nil {
		return false, fmt.Errorf("decode derived ledger: %w", err)
	}
	if err := json.Unmarshal(committed, &c); err != nil {
		return false, fmt.Errorf("decode committed ledger: %w", err)
	}
	return reflect.DeepEqual(d, c), nil
}
