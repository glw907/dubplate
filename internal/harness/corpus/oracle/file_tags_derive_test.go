//go:build oracle

package oracle

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/glw907/dubplate/internal/harness"
	"github.com/glw907/dubplate/internal/harness/corpus/analysis"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// loadFileTagSubjects reads analysis.FileTagSubjects' named cases off
// the committed corpus and projects each one's own item, at the
// subject's recorded index, out of its frozen Expected.AppliedFields.
// The subject set and which case resolves to which committed row is
// [analysis.FileTagSubjects]' own concern, not re-decided here; this
// only turns that list into fileTags' input shape. The cases the subjects were projected from come back
// alongside them, keyed by id, so a caller checking a derived ledger
// against the corpus does not read the same cases twice.
func loadFileTagSubjects(t *testing.T, root string) ([]fileTagSubject, map[string]*cassette.Case) {
	t.Helper()
	subjects := make([]fileTagSubject, 0, len(analysis.FileTagSubjects))
	cases := make(map[string]*cassette.Case, len(analysis.FileTagSubjects))
	for _, s := range analysis.FileTagSubjects {
		dir := filepath.Join(root, "corpus", "cases", s.CaseID)
		c, err := cassette.LoadCase(dir)
		if err != nil {
			t.Fatalf("LoadCase(%s): %v", dir, err)
		}
		if c.Expected == nil {
			t.Fatalf("case %s carries no expected record to project a file-tags subject from", s.CaseID)
		}
		raw, ok := c.Expected.AppliedFields[strconv.Itoa(s.ItemIndex)]
		if !ok {
			t.Fatalf("case %s: item index %d does not resolve into its own applied_fields", s.CaseID, s.ItemIndex)
		}
		fields, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("case %s: item index %d's applied_fields entry is %T, want an object", s.CaseID, s.ItemIndex, raw)
		}
		subjects = append(subjects, fileTagSubject{
			CaseID:        s.CaseID,
			ItemIndex:     s.ItemIndex,
			AppliedFields: fields,
		})
		cases[s.CaseID] = c
	}
	return subjects, cases
}

// TestFileTagsLedgerMatchesTheCorpus re-derives the file-level
// applied-tag ledger through derive_file_tags.py and diffs the result
// against corpus/analysis/file_tags.json, matching
// TestComponentTableReDerivesToItsCommittedTable's own shape: the gate
// checks the ledger's shape and coverage only, since measuring the
// actual write/read-back values needs beets.
func TestFileTagsLedgerMatchesTheCorpus(t *testing.T) {
	opts := venvOptions(t)
	root, err := harness.RepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}
	path := filepath.Join(root, "corpus", "analysis", "file_tags.json")

	subjects, cases := loadFileTagSubjects(t, root)
	raw, err := fileTags(context.Background(), opts, subjects)
	if err != nil {
		t.Fatalf("fileTags: %v", err)
	}
	var derived analysis.FileTagLedger
	if err := json.Unmarshal(raw, &derived); err != nil {
		t.Fatalf("decode derived ledger: %v", err)
	}

	if err := analysis.CheckFileTagLedger(cases, &derived); err != nil {
		t.Fatalf("the freshly derived ledger does not satisfy its own schema:\n%v", err)
	}

	if *updateLedgers {
		data, err := json.MarshalIndent(derived, "", "  ")
		if err != nil {
			t.Fatalf("encode file_tags.json: %v", err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			t.Fatalf("write file_tags.json: %v", err)
		}
		t.Logf("rewrote %s with %d rows", path, len(derived.Rows))
		return
	}

	committed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read committed ledger: %v", err)
	}
	// Compared as decoded values, not as bytes: the committed file is
	// indented for review while the shim prints one line, and both sides
	// decode to the same doubles either way.
	if got, want := decodeAny(t, raw), decodeAny(t, committed); !reflect.DeepEqual(got, want) {
		t.Errorf("re-derivation diverges from corpus/analysis/file_tags.json; re-run with -update-ledgers to see the new ledger")
	}
}

// TestFileTagsLedgerReDerivationCatchesAPerturbation is the fixture
// with real teeth for the oracle-tagged half. It replays
// TestFileTagsLedgerMatchesTheCorpus's own comparison (a fresh
// derivation, decoded, against the committed file, decoded) but with
// one value in a copy of the committed bytes perturbed first, proving
// that comparison would actually catch a committed ledger that
// diverged from the corpus by a single value, rather than vacuously
// accepting whatever the shim happens to produce.
func TestFileTagsLedgerReDerivationCatchesAPerturbation(t *testing.T) {
	opts := venvOptions(t)
	root, err := harness.RepoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}
	path := filepath.Join(root, "corpus", "analysis", "file_tags.json")

	subjects, _ := loadFileTagSubjects(t, root)
	raw, err := fileTags(context.Background(), opts, subjects)
	if err != nil {
		t.Fatalf("fileTags: %v", err)
	}

	committed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read committed ledger: %v", err)
	}
	var perturbed map[string]any
	if err := json.Unmarshal(committed, &perturbed); err != nil {
		t.Fatalf("decode committed ledger: %v", err)
	}
	rows, ok := perturbed["rows"].([]any)
	if !ok || len(rows) == 0 {
		t.Fatalf("committed ledger carries no rows to perturb")
	}
	row, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("rows[0] is %T, want an object", rows[0])
	}
	values, ok := row["values"].(map[string]any)
	if !ok {
		t.Fatalf("rows[0].values is %T, want an object", row["values"])
	}
	values["title"] = fmt.Sprintf("perturbed-%v", values["title"])

	perturbedBytes, err := json.Marshal(perturbed)
	if err != nil {
		t.Fatalf("encode perturbed ledger: %v", err)
	}

	if got, want := decodeAny(t, raw), decodeAny(t, perturbedBytes); reflect.DeepEqual(got, want) {
		t.Fatal("a fresh derivation compared equal to a committed ledger perturbed by one value; the re-derive-and-diff assertion has no teeth")
	}
}

// fileTagsDocument decodes derive_file_tags.py's document just enough
// for this package's own tests to inspect it. The gate-resident
// ledger shape is analysis.FileTagLedger; this is a test-local view,
// not a second, competing home for it.
type fileTagsDocument struct {
	ShimVersion    string         `json:"shim_version"`
	BeetsVersion   string         `json:"beets_version"`
	WritableFields []string       `json:"writable_fields"`
	ReadonlyFields []string       `json:"readonly_fields"`
	Template       map[string]any `json:"template"`
	Rows           []struct {
		CaseID    string         `json:"case_id"`
		ItemIndex int            `json:"item_index"`
		Values    map[string]any `json:"values"`
	} `json:"rows"`
}

// wantReadonlyFields is the read-only remainder: audio properties a
// read-back reports from the template blob's own STREAMINFO, never
// from a subject.
var wantReadonlyFields = []string{
	"bitdepth", "bitrate", "bitrate_mode", "channels", "encoder_info",
	"encoder_settings", "format", "length", "samplerate",
}

func deriveFileTagsDoc(t *testing.T, subjects []fileTagSubject) fileTagsDocument {
	t.Helper()
	raw, err := fileTags(context.Background(), venvOptions(t), subjects)
	if err != nil {
		t.Fatalf("fileTags: %v", err)
	}
	var doc fileTagsDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode file-tags document: %v", err)
	}
	return doc
}

// TestDeriveFileTagsOpensTemplateAsFLAC is the escalation-trigger
// bar's own proof: a subject that writes and reads back cleanly is
// only possible if mediafile actually opened the vendored template as
// a FLAC container, per mediafile/__init__.py's own FLAC dispatch.
func TestDeriveFileTagsOpensTemplateAsFLAC(t *testing.T) {
	doc := deriveFileTagsDoc(t, []fileTagSubject{
		{
			CaseID:    "smoke-test",
			ItemIndex: 0,
			AppliedFields: map[string]any{
				"title":      "Track One",
				"artist":     "Example Artist",
				"album":      "Example Album",
				"year":       2020,
				"mb_trackid": "3b6b0a4e-5e1a-4a52-9c31-3c0c1c1f0021",
			},
		},
	})

	if len(doc.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(doc.Rows))
	}
	row := doc.Rows[0]
	if row.Values["title"] != "Track One" {
		t.Errorf("row title = %v, want %q", row.Values["title"], "Track One")
	}
	if row.Values["artist"] != "Example Artist" {
		t.Errorf("row artist = %v, want %q", row.Values["artist"], "Example Artist")
	}
	if row.Values["year"] != float64(2020) {
		t.Errorf("row year = %v, want 2020", row.Values["year"])
	}
}

// TestDeriveFileTagsHeaderComputesTheKeySplit proves the writable set
// and the read-only remainder are computed off the venv, not assumed:
// 69 writable keys, exactly the named read-only keys, no overlap
// between them, and the read-only values living only in the shared template
// block.
func TestDeriveFileTagsHeaderComputesTheKeySplit(t *testing.T) {
	doc := deriveFileTagsDoc(t, []fileTagSubject{
		{CaseID: "smoke-test", ItemIndex: 0, AppliedFields: map[string]any{"title": "x"}},
	})

	if got, want := len(doc.WritableFields), 69; got != want {
		t.Errorf("writable_fields count = %d, want %d", got, want)
	}
	gotReadonly := slices.Clone(doc.ReadonlyFields)
	slices.Sort(gotReadonly)
	wantSorted := slices.Clone(wantReadonlyFields)
	slices.Sort(wantSorted)
	if !slices.Equal(gotReadonly, wantSorted) {
		t.Errorf("readonly_fields = %v, want %v", gotReadonly, wantSorted)
	}

	writable := make(map[string]bool, len(doc.WritableFields))
	for _, f := range doc.WritableFields {
		writable[f] = true
	}
	for _, f := range doc.ReadonlyFields {
		if writable[f] {
			t.Errorf("field %q appears in both writable_fields and readonly_fields", f)
		}
	}

	for _, f := range doc.ReadonlyFields {
		if _, ok := doc.Template[f]; !ok {
			t.Errorf("template block is missing read-only field %q", f)
		}
	}
}

// TestDeriveFileTagsRowExcludesBookkeepingColumns proves no row's
// value dict ever carries an Item column that sits outside
// _media_fields entirely (id, album_id, mtime, path): these never
// reach a file, and a row carrying one would hand a consumer a value
// no writer can reproduce.
func TestDeriveFileTagsRowExcludesBookkeepingColumns(t *testing.T) {
	doc := deriveFileTagsDoc(t, []fileTagSubject{
		{CaseID: "smoke-test", ItemIndex: 0, AppliedFields: map[string]any{"title": "x", "genres": []any{"Rock", "Pop"}}},
	})

	for _, bookkeeping := range []string{"id", "album_id", "mtime", "path"} {
		if _, ok := doc.Rows[0].Values[bookkeeping]; ok {
			t.Errorf("row values carry bookkeeping column %q, want it absent", bookkeeping)
		}
	}
	if got, ok := doc.Rows[0].Values["genres"].([]any); !ok || !slices.Equal(toStrings(t, got), []string{"Rock", "Pop"}) {
		t.Errorf("row genres = %v, want [Rock Pop]", doc.Rows[0].Values["genres"])
	}
}

func toStrings(t *testing.T, vs []any) []string {
	t.Helper()
	out := make([]string, len(vs))
	for i, v := range vs {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("element %v is not a string", v)
		}
		out[i] = s
	}
	return out
}

// TestDeriveFileTagsRowExcludesReadOnlyRemainder is the fixture with
// real teeth: it proves that none of the read-only audio
// properties (present inside Item._media_fields today) ever leaks into
// a row's own value dict, only into the shared template block. Without
// this check, a row could silently widen to include one, handing a
// consumer a per-subject value no writer could ever reproduce.
func TestDeriveFileTagsRowExcludesReadOnlyRemainder(t *testing.T) {
	doc := deriveFileTagsDoc(t, []fileTagSubject{
		{CaseID: "smoke-test", ItemIndex: 0, AppliedFields: map[string]any{"title": "x"}},
	})

	for _, readonly := range wantReadonlyFields {
		if _, ok := doc.Rows[0].Values[readonly]; ok {
			t.Errorf("row values carry read-only field %q, want it confined to the template block", readonly)
		}
	}
}

// TestDeriveFileTagsIsDeterministic proves two independent shim
// processes deriving the same subjects agree on the exact bytes, the
// same discipline TestShimStdoutIsByteIdentical applies to the primary
// oracle shim.
func TestDeriveFileTagsIsDeterministic(t *testing.T) {
	subjects := []fileTagSubject{
		{CaseID: "smoke-test", ItemIndex: 0, AppliedFields: map[string]any{"title": "x", "year": 2020}},
	}
	opts := venvOptions(t)

	first, err := fileTags(context.Background(), opts, subjects)
	if err != nil {
		t.Fatalf("first derivation: %v", err)
	}
	second, err := fileTags(context.Background(), opts, subjects)
	if err != nil {
		t.Fatalf("second derivation: %v", err)
	}
	if string(first) != string(second) {
		t.Errorf("file-tags stdout differs between processes:\nfirst:  %s\nsecond: %s", first, second)
	}
}

// TestDeriveFileTagsRejectsNonPrimitiveAppliedField proves the shim's
// own faithfulness assertion fires: an AppliedFields value that is not
// already a JSON primitive (nor a list of them) must fail the
// derivation loudly rather than pass through as a stringified repr.
func TestDeriveFileTagsRejectsNonPrimitiveAppliedField(t *testing.T) {
	_, err := fileTags(context.Background(), venvOptions(t), []fileTagSubject{
		{
			CaseID:        "smoke-test",
			ItemIndex:     0,
			AppliedFields: map[string]any{"title": map[string]any{"nested": "not a primitive"}},
		},
	})
	if err == nil {
		t.Fatal("fileTags with a non-primitive applied field: got nil error, want one")
	}
}

// TestDeriveFileTagsMultipleSubjectsEachGetOwnRow proves every subject
// in one process gets its own row and its own write, rather than one
// subject's write leaking into the next's read-back.
func TestDeriveFileTagsMultipleSubjectsEachGetOwnRow(t *testing.T) {
	doc := deriveFileTagsDoc(t, []fileTagSubject{
		{CaseID: "case-a", ItemIndex: 0, AppliedFields: map[string]any{"title": "First"}},
		{CaseID: "case-a", ItemIndex: 1, AppliedFields: map[string]any{"title": "Second"}},
	})

	if len(doc.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(doc.Rows))
	}
	if doc.Rows[0].Values["title"] != "First" || doc.Rows[1].Values["title"] != "Second" {
		t.Errorf("rows = %v, want distinct titles First then Second", doc.Rows)
	}
}
