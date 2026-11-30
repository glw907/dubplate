package cassette

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCanonicalizePathQuery(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"no query", "release", "release"},
		{"trailing slash, no query", "release/", "release/"},
		{"already sorted", "release?fmt=json&inc=media", "release?fmt=json&inc=media"},
		{"unsorted pairs get sorted", "release?inc=media&fmt=json", "release?fmt=json&inc=media"},
		{"literal plus in inc value preserved", "release?fmt=json&inc=artists+media", "release?fmt=json&inc=artists+media"},
		{"lucene escapes preserved verbatim", `release/?query=artist%3A%22Sigur%5C+R%C3%B3s%22&fmt=json`, `release/?fmt=json&query=artist%3A%22Sigur%5C+R%C3%B3s%22`},
		{"empty query", "release?", "release"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanonicalizePathQuery(tt.in); got != tt.want {
				t.Errorf("CanonicalizePathQuery(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestReleaseLookupPathQuerySortsPairsAndEscapesPlus(t *testing.T) {
	got := ReleaseLookupPathQuery("x")
	want := "/ws/2/release/x?fmt=json&inc=artists%2Bmedia%2Brecordings%2Brelease-groups%2Blabels%2B" +
		"artist-credits%2Baliases%2Brecording-level-rels%2Bwork-rels%2Bwork-level-rels%2B" +
		"artist-rels%2Bisrcs%2Burl-rels%2Brelease-rels%2Bgenres%2Btags"
	if got != want {
		t.Errorf("ReleaseLookupPathQuery(\"x\") = %q, want %q", got, want)
	}
}

func TestReleaseLookupMBID(t *testing.T) {
	tests := []struct {
		name      string
		pathQuery string
		wantMBID  string
		wantOK    bool
	}{
		{"lookup with query", "/ws/2/release/abc-123?fmt=json&inc=media", "abc-123", true},
		{"lookup without query", "/ws/2/release/abc-123", "abc-123", true},
		{"search request", "/ws/2/release?fmt=json&query=x", "", false},
		{"empty mbid", "/ws/2/release/?fmt=json", "", false},
		{"other endpoint", "/ws/2/recording/abc-123?fmt=json", "", false},
		{"empty path", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mbid, ok := Request{PathQuery: tt.pathQuery}.ReleaseLookupMBID()
			if mbid != tt.wantMBID || ok != tt.wantOK {
				t.Errorf("ReleaseLookupMBID(%q) = (%q, %v), want (%q, %v)", tt.pathQuery, mbid, ok, tt.wantMBID, tt.wantOK)
			}
		})
	}
}

func TestReleaseLookupMBIDInvertsPathQuery(t *testing.T) {
	mbid, ok := Request{PathQuery: ReleaseLookupPathQuery("f00d")}.ReleaseLookupMBID()
	if mbid != "f00d" || !ok {
		t.Errorf("ReleaseLookupMBID of ReleaseLookupPathQuery(\"f00d\") = (%q, %v), want (\"f00d\", true)", mbid, ok)
	}
}

// TestCanonicalizePathQueryNearMissesDoNotCollapse proves the
// canonicalization rule only reorders pairs; it does not treat a
// trailing-slash variant as the same request just because its query
// pairs, once sorted, look the same. A lookup keyed on one string never
// matches a case that stored the other.
func TestCanonicalizePathQueryNearMissesDoNotCollapse(t *testing.T) {
	withSlash := CanonicalizePathQuery("release/?b=2&a=1")
	withoutSlash := CanonicalizePathQuery("release?a=1&b=2")
	if withSlash == withoutSlash {
		t.Errorf("CanonicalizePathQuery collapsed a trailing-slash near miss: both produced %q", withSlash)
	}
}

// baseCase returns a fully populated Case, including a derived
// Expected record, so the round-trip test exercises the whole schema
// rather than only its required fields.
func baseCase() *Case {
	return &Case{
		ID:       "smoke-clean-match",
		Profile:  "estate",
		EvalDate: "2020-06-15",
		Input: Input{
			// Numeric fields use float64: that is what json.Unmarshal
			// produces for a map[string]any, so a literal int here would
			// never compare equal to the value LoadCase decodes back.
			Items: []ItemFields{
				{"title": "Track One", "artist": "Example Artist", "track": float64(1)},
				{"title": "Track Two", "artist": "Example Artist", "track": float64(2)},
			},
		},
		Requests: []Request{
			{Method: "GET", PathQuery: "release/00000000-0000-0000-0000-000000000000?fmt=json&inc=artists+media", Response: "responses/001.json"},
		},
		Expected: &Outcome{
			Recommendation: "strong",
			Action:         "apply",
			EchoedDate:     "2020-06-15",
			ConfigHash:     "deadbeef",
			Weights:        map[string]float64{"album": 3, "artist": 3, "year": 1},
			Thresholds: Thresholds{
				StrongRecThresh: 0.04,
				MediumRecThresh: 0.25,
				RecGapThresh:    0.25,
				MaxRec:          map[string]string{"missing_tracks": "medium", "unmatched_tracks": "medium"},
			},
			Candidates: []Candidate{
				{
					Source:    "MusicBrainz",
					AlbumID:   "00000000-0000-0000-0000-000000000000",
					Distance:  0.01,
					Penalties: map[string]float64{"source": 0.0, "album": 0.01},
					Tracks:    []float64{0.0, 0.0},
				},
			},
			Assignment:    map[int]int{0: 0, 1: 1},
			ExtraItems:    []int{},
			ExtraTracks:   []int{},
			AppliedFields: map[string]any{"album": "Example Album", "year": float64(2020)},
		},
	}
}

// writeResponseFiles drops the case's referenced response bodies onto
// disk directly: SaveCase only persists case.json, so a fixture's
// bodies are placed independently, the same way the capture tool will
// place them.
func writeResponseFiles(t *testing.T, dir string, bodies map[string][]byte) {
	t.Helper()
	for name, body := range bodies {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir for %s: %v", name, err)
		}
		if err := os.WriteFile(full, body, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

func TestSaveCaseLoadCaseRoundTrip(t *testing.T) {
	dir := t.TempDir()
	c := baseCase()
	bodies := map[string][]byte{
		"responses/001.json": []byte(`{"release":{"id":"00000000-0000-0000-0000-000000000000"}}`),
	}
	writeResponseFiles(t, dir, bodies)

	if err := SaveCase(dir, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}

	got, err := LoadCase(dir)
	if err != nil {
		t.Fatalf("LoadCase: %v", err)
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("LoadCase after SaveCase = %#v, want %#v", got, c)
	}

	// The response bodies were never touched by SaveCase or LoadCase: prove
	// they still read back byte-identical to what was written.
	for name, want := range bodies {
		gotBody, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read back %s: %v", name, err)
		}
		if string(gotBody) != string(want) {
			t.Errorf("response %s = %q, want %q", name, gotBody, want)
		}
	}
}

func TestSaveCaseIsDeterministic(t *testing.T) {
	dir1, dir2 := t.TempDir(), t.TempDir()
	c := baseCase()
	if err := SaveCase(dir1, c); err != nil {
		t.Fatalf("SaveCase dir1: %v", err)
	}
	if err := SaveCase(dir2, c); err != nil {
		t.Fatalf("SaveCase dir2: %v", err)
	}
	b1, err := os.ReadFile(filepath.Join(dir1, caseFileName))
	if err != nil {
		t.Fatalf("read dir1 case.json: %v", err)
	}
	b2, err := os.ReadFile(filepath.Join(dir2, caseFileName))
	if err != nil {
		t.Fatalf("read dir2 case.json: %v", err)
	}
	if string(b1) != string(b2) {
		t.Errorf("SaveCase produced different bytes for an identical Case:\n%s\nvs\n%s", b1, b2)
	}
}

func TestLoadCaseRejectsMissingCaseFile(t *testing.T) {
	dir := t.TempDir() // empty: no case.json
	if _, err := LoadCase(dir); err == nil {
		t.Fatal("LoadCase on a directory with no case.json: got nil error, want one")
	}
}

func TestLoadCaseRejectsAbsentEvalDate(t *testing.T) {
	dir := t.TempDir()
	c := baseCase()
	c.EvalDate = ""
	writeResponseFiles(t, dir, map[string][]byte{"responses/001.json": []byte(`{}`)})
	if err := SaveCase(dir, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}
	_, err := LoadCase(dir)
	if err == nil {
		t.Fatal("LoadCase with absent eval_date: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "eval_date") {
		t.Errorf("error %q does not name eval_date", err)
	}
}

func TestLoadCaseRejectsNonexistentResponseFile(t *testing.T) {
	dir := t.TempDir()
	c := baseCase()
	// Deliberately do not write responses/001.json.
	if err := SaveCase(dir, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}
	_, err := LoadCase(dir)
	if err == nil {
		t.Fatal("LoadCase with a Request.Response naming a nonexistent file: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "responses/001.json") {
		t.Errorf("error %q does not name the missing response file", err)
	}
}

func TestLoadCaseRejectsUnreadableResponseFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: file permissions do not block reads")
	}
	dir := t.TempDir()
	c := baseCase()
	writeResponseFiles(t, dir, map[string][]byte{"responses/001.json": []byte(`{}`)})
	if err := SaveCase(dir, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}
	unreadable := filepath.Join(dir, "responses", "001.json")
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0o644) })

	_, err := LoadCase(dir)
	if err == nil {
		t.Fatal("LoadCase with an unreadable response file: got nil error, want one")
	}
}

func TestLoadCaseRejectsNonCanonicalPathQuery(t *testing.T) {
	dir := t.TempDir()
	c := baseCase()
	c.Requests[0].PathQuery = "release/00000000-0000-0000-0000-000000000000?inc=artists+media&fmt=json" // unsorted
	writeResponseFiles(t, dir, map[string][]byte{"responses/001.json": []byte(`{}`)})
	if err := SaveCase(dir, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}
	_, err := LoadCase(dir)
	if err == nil {
		t.Fatal("LoadCase with a non-canonical (unsorted) path_query: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "not canonical") {
		t.Errorf("error %q does not explain the canonicalization failure", err)
	}
}

// savedCase saves c into a fresh directory with every response file it
// names, each holding "{}", and returns the directory.
func savedCase(t *testing.T, c *Case) string {
	t.Helper()
	dir := t.TempDir()
	bodies := make(map[string][]byte, len(c.Requests))
	for _, req := range c.Requests {
		bodies[req.Response] = []byte(`{}`)
	}
	writeResponseFiles(t, dir, bodies)
	if err := SaveCase(dir, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}
	return dir
}

func TestLoadCaseErrorNamesTheCaseFile(t *testing.T) {
	c := baseCase()
	c.Profile = ""
	dir := savedCase(t, c)
	_, err := LoadCase(dir)
	if err == nil {
		t.Fatal("LoadCase with absent profile: got nil error, want one")
	}
	if want := filepath.Join(dir, "case.json") + ": missing profile"; err.Error() != want {
		t.Errorf("LoadCase error = %q, want %q", err, want)
	}
}

func TestLoadCaseRejectsDuplicateRequest(t *testing.T) {
	c := baseCase()
	dup := c.Requests[0]
	dup.Response = "responses/002.json"
	c.Requests = append(c.Requests, dup)
	_, err := LoadCase(savedCase(t, c))
	if err == nil {
		t.Fatal("LoadCase with two requests sharing a method and path: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "requests[1]") || !strings.Contains(err.Error(), "already logged") {
		t.Errorf("error %q does not name the duplicate request", err)
	}
}

func TestLoadCaseRejectsOrphanResponse(t *testing.T) {
	dir := savedCase(t, baseCase())
	writeResponseFiles(t, dir, map[string][]byte{"responses/009.json": []byte(`{}`)})
	_, err := LoadCase(dir)
	if err == nil {
		t.Fatal("LoadCase with an unreferenced response file: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "009.json") {
		t.Errorf("error %q does not name the orphan file", err)
	}
}

func TestLoadCaseRejectsResponseOutsideTheCase(t *testing.T) {
	parent := t.TempDir()
	writeResponseFiles(t, parent, map[string][]byte{"other/001.json": []byte(`{}`)})
	dir := filepath.Join(parent, "case")
	c := baseCase()
	c.Requests[0].Response = "../other/001.json"
	if err := SaveCase(dir, c); err != nil {
		t.Fatalf("SaveCase: %v", err)
	}
	if _, err := LoadCase(dir); err == nil {
		t.Fatal("LoadCase with a response name that escapes the case dir: got nil error, want one")
	}
}

func TestLoadManifest(t *testing.T) {
	// The committed corpus manifest itself must load clean.
	m, err := LoadManifest(filepath.Join("..", "..", "..", "..", "corpus", "manifest.json"))
	if err != nil {
		t.Fatalf("LoadManifest(corpus/manifest.json): %v", err)
	}
	if m.MediaFile == "" {
		t.Error("corpus/manifest.json: MediaFile is empty")
	}
}

func TestLoadManifestRejectsMissingSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, []byte(`{"beets":"2.14.1"}`), 0o644); err != nil {
		t.Fatalf("write manifest fixture: %v", err)
	}
	_, err := LoadManifest(path)
	if err == nil {
		t.Fatal("LoadManifest with schema_version missing: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "schema_version") {
		t.Errorf("error %q does not name schema_version", err)
	}
}

func TestLoadManifestRejectsAnotherSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":"3","beets":"2.14.1"}`), 0o644); err != nil {
		t.Fatalf("write manifest fixture: %v", err)
	}
	_, err := LoadManifest(path)
	if err == nil {
		t.Fatal("LoadManifest at schema_version 3: got nil error, want one")
	}
	if !strings.Contains(err.Error(), `want "4"`) {
		t.Errorf("error %q does not name the expected schema version", err)
	}
}

func TestLoadManifestRejectsMissingBeets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":"4"}`), 0o644); err != nil {
		t.Fatalf("write manifest fixture: %v", err)
	}
	_, err := LoadManifest(path)
	if err == nil {
		t.Fatal("LoadManifest with beets missing: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "beets") {
		t.Errorf("error %q does not name beets", err)
	}
}

func TestLoadManifestRejectsUnreadablePath(t *testing.T) {
	_, err := LoadManifest(filepath.Join(t.TempDir(), "does-not-exist.json"))
	if err == nil {
		t.Fatal("LoadManifest on a nonexistent path: got nil error, want one")
	}
}
