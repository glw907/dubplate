package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
	"github.com/glw907/dubplate/internal/harness/corpus/stub"
)

// releaseLookupQuery is the query of every release lookup capture logs,
// written out by hand rather than computed: fmt first, then the maximal
// inc list with each joining "+" as "%2B".
const releaseLookupQuery = "?fmt=json&inc=artists%2Bmedia%2Brecordings%2Brelease-groups%2Blabels%2B" +
	"artist-credits%2Baliases%2Brecording-level-rels%2Bwork-rels%2Bwork-level-rels%2B" +
	"artist-rels%2Bisrcs%2Burl-rels%2Brelease-rels%2Bgenres%2Btags"

// releaseLookup is the logged path and query of the release lookup for
// mbid.
func releaseLookup(mbid string) string {
	return "/ws/2/release/" + mbid + releaseLookupQuery
}

// fakeFetch resolves a pathQuery to a canned response or an error,
// recording every call it saw.
type fakeFetch struct {
	responses map[string][]byte
	err       error
	calls     []struct{ pathQuery, userAgent string }
}

func (f *fakeFetch) fetch(_ context.Context, pathQuery, userAgent string) ([]byte, error) {
	f.calls = append(f.calls, struct{ pathQuery, userAgent string }{pathQuery, userAgent})
	if f.err != nil {
		return nil, f.err
	}
	body, ok := f.responses[pathQuery]
	if !ok {
		return nil, errors.New("fakeFetch: no response stubbed for " + pathQuery)
	}
	return body, nil
}

// withFetch installs f as doFetch for the duration of the test.
func withFetch(t *testing.T, f *fakeFetch) {
	t.Helper()
	orig := doFetch
	doFetch = f.fetch
	t.Cleanup(func() { doFetch = orig })
}

// withSleep replaces sleep with a call counter and returns it, so a
// test can prove the pacing contract without waiting on real time.
func withSleep(t *testing.T) *[]time.Duration {
	t.Helper()
	var calls []time.Duration
	orig := sleep
	sleep = func(d time.Duration) { calls = append(calls, d) }
	t.Cleanup(func() { sleep = orig })
	return &calls
}

// --- request planning ---

func TestPseudoReleaseFollowUpDetectsBackwardRelation(t *testing.T) {
	body := []byte(`{
		"status": "Pseudo-Release",
		"relations": [
			{"type": "artist-rels", "direction": "forward", "release": {"id": "wrong-relation"}},
			{"type": "transl-tracklisting", "direction": "backward", "release": {"id": "actual-release-id"}}
		]
	}`)
	mbid, ok := pseudoReleaseFollowUp(body)
	if !ok {
		t.Fatal("pseudoReleaseFollowUp: ok = false, want true")
	}
	if mbid != "actual-release-id" {
		t.Errorf("pseudoReleaseFollowUp mbid = %q, want %q", mbid, "actual-release-id")
	}
}

func TestPseudoReleaseFollowUpIgnoresForwardDirection(t *testing.T) {
	body := []byte(`{
		"status": "Pseudo-Release",
		"relations": [
			{"type": "transl-tracklisting", "direction": "forward", "release": {"id": "should-not-follow"}}
		]
	}`)
	if _, ok := pseudoReleaseFollowUp(body); ok {
		t.Error("pseudoReleaseFollowUp followed a forward relation, want only backward")
	}
}

func TestPseudoReleaseFollowUpIgnoresNonPseudoStatus(t *testing.T) {
	body := []byte(`{
		"status": "Official",
		"relations": [
			{"type": "transl-tracklisting", "direction": "backward", "release": {"id": "irrelevant"}}
		]
	}`)
	if _, ok := pseudoReleaseFollowUp(body); ok {
		t.Error("pseudoReleaseFollowUp followed a relation on a non-Pseudo-Release status")
	}
}

func TestPseudoReleaseFollowUpRejectsMalformedJSON(t *testing.T) {
	if _, ok := pseudoReleaseFollowUp([]byte("not json")); ok {
		t.Error("pseudoReleaseFollowUp: ok = true on malformed body, want false")
	}
}

// --- runCapture: canonical-form writing and wire discipline ---

func TestRunCaptureWritesVerbatimResponseAndCanonicalLog(t *testing.T) {
	dir := t.TempDir()
	mbid := "00000000-0000-0000-0000-000000000000"
	body := []byte(`{"id":"00000000-0000-0000-0000-000000000000","status":"Official"}`)

	f := &fakeFetch{responses: map[string][]byte{releaseLookup(mbid): body}}
	withFetch(t, f)

	if err := runCapture(context.Background(), "geoff@example.org", mbid, filepath.Join(dir, "case-a")); err != nil {
		t.Fatalf("runCapture: %v", err)
	}

	if _, err := cassette.LoadCase(filepath.Join(dir, "case-a")); err == nil {
		t.Fatal("LoadCase succeeded on a seeded (Profile/EvalDate-less) case; want a validation error until a human fills those in")
	}
	reqs := seededRequests(t, filepath.Join(dir, "case-a"))
	if !hasRequest(reqs, releaseLookup(mbid)) {
		t.Errorf("case.json requests %+v do not carry the canonical release request %q", reqs, releaseLookup(mbid))
	}

	got, err := os.ReadFile(filepath.Join(dir, "case-a", "responses", "001.json"))
	if err != nil {
		t.Fatalf("read response file: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Errorf("response body = %q, want the fetched bytes verbatim %q", got, body)
	}

	if len(f.calls) != 1 {
		t.Fatalf("doFetch calls = %d, want 1 (no pseudo-release relation)", len(f.calls))
	}
	if f.calls[0].userAgent != "dubplate-harness/dev ( geoff@example.org )" {
		t.Errorf("User-Agent = %q, want the identified form", f.calls[0].userAgent)
	}
}

func TestRunCaptureFollowsPseudoReleaseAndCapturesBothResponses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "case-pseudo")
	mbid := "pseudo-release-id"
	actualID := "actual-release-id"

	pseudoBody := []byte(`{"id":"pseudo-release-id","status":"Pseudo-Release","relations":[` +
		`{"type":"transl-tracklisting","direction":"backward","release":{"id":"actual-release-id"}}]}`)
	actualBody := []byte(`{"id":"actual-release-id","status":"Official"}`)

	f := &fakeFetch{responses: map[string][]byte{
		releaseLookup(mbid):     pseudoBody,
		releaseLookup(actualID): actualBody,
	}}
	withFetch(t, f)
	calls := withSleep(t)

	if err := runCapture(context.Background(), "geoff@example.org", mbid, dir); err != nil {
		t.Fatalf("runCapture: %v", err)
	}

	reqs := seededRequests(t, dir)
	if !hasRequest(reqs, releaseLookup(mbid)) || !hasRequest(reqs, releaseLookup(actualID)) {
		t.Errorf("case.json requests %+v are missing one of the two pseudo-release requests", reqs)
	}

	first, err := os.ReadFile(filepath.Join(dir, "responses", "001.json"))
	if err != nil || !bytes.Equal(first, pseudoBody) {
		t.Errorf("responses/001.json = %q, %v; want the pseudo-release body verbatim", first, err)
	}
	second, err := os.ReadFile(filepath.Join(dir, "responses", "002.json"))
	if err != nil || !bytes.Equal(second, actualBody) {
		t.Errorf("responses/002.json = %q, %v; want the follow-up body verbatim", second, err)
	}

	if len(f.calls) != 2 {
		t.Fatalf("doFetch calls = %d, want 2 (release plus pseudo-release follow-up)", len(f.calls))
	}
	// Two requests: the first pays no wait, the second waits
	// requestInterval, proving the one-request-per-second discipline.
	if len(*calls) != 1 || (*calls)[0] != requestInterval {
		t.Errorf("sleep calls = %v, want exactly one call of %v", *calls, requestInterval)
	}
}

// dirSnapshot maps every file under dir (slash-separated, relative) to
// its bytes, so a test can prove a refused run changed nothing.
func dirSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		snap[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return snap
}

func TestRunCaptureRefusesAnExistingCase(t *testing.T) {
	out := filepath.Join(t.TempDir(), "seeded")
	if err := runSynth(writeSpecFile(t, minimalSpecJSON), out); err != nil {
		t.Fatalf("runSynth: %v", err)
	}
	before := dirSnapshot(t, out)

	const mbid = "11111111-1111-1111-1111-111111111111"
	ff := &fakeFetch{responses: map[string][]byte{releaseLookup(mbid): []byte(`{}`)}}
	withFetch(t, ff)
	withSleep(t)

	err := runCapture(context.Background(), "geoff@example.org", mbid, out)
	if err == nil {
		t.Fatal("runCapture into a directory holding case.json: got nil error, want a refusal")
	}
	if want := filepath.Join(out, "case.json"); !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not name %s", err, want)
	}
	if len(ff.calls) != 0 {
		t.Errorf("fetch calls = %d, want 0: a refusal must come before any request", len(ff.calls))
	}
	after := dirSnapshot(t, out)
	if len(after) != len(before) {
		t.Errorf("file count %d -> %d, want unchanged", len(before), len(after))
	}
	for name, want := range before {
		if got, ok := after[name]; !ok || got != want {
			t.Errorf("%s changed or vanished after the refused run", name)
		}
	}
}

func TestRunCaptureSurfacesFetchError(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "case-err")
	f := &fakeFetch{err: errors.New("connection refused")}
	withFetch(t, f)

	err := runCapture(context.Background(), "geoff@example.org", "some-id", dir)
	if err == nil {
		t.Fatal("runCapture with a failing fetch: got nil error, want one")
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("error %q does not name the underlying fetch failure", err)
	}
}

// --- runCaptureMisses: the --case verb ---

// seedValidCase writes a minimal but LoadCase-valid case (Profile and
// EvalDate set) at dir, with one existing logged request and response,
// so runCaptureMisses has something to append to.
func seedValidCase(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "responses"), 0o755); err != nil {
		t.Fatalf("mkdir responses: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "responses", "001.json"), []byte(`{"existing":true}`), 0o644); err != nil {
		t.Fatalf("write existing response: %v", err)
	}
	c := &cassette.Case{
		ID:       filepath.Base(dir),
		Profile:  "estate",
		EvalDate: "2024-01-15",
		Requests: []cassette.Request{
			{Method: http.MethodGet, PathQuery: "/ws/2/release/existing?fmt=json", Response: "responses/001.json"},
		},
	}
	if err := cassette.SaveCase(dir, c); err != nil {
		t.Fatalf("write case: %v", err)
	}
}

// seededRequests decodes dir/case.json's request log directly,
// bypassing cassette.LoadCase's validation: a case runCapture just
// seeded has no Profile or EvalDate yet (a human fills those in), so
// LoadCase rejects it even though case.json itself is well-formed.
func seededRequests(t *testing.T, dir string) []cassette.Request {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		t.Fatalf("read case.json: %v", err)
	}
	var c cassette.Case
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("parse case.json: %v", err)
	}
	return c.Requests
}

// hasRequest reports whether reqs carries an entry matching pathQuery.
func hasRequest(reqs []cassette.Request, pathQuery string) bool {
	for _, r := range reqs {
		if r.PathQuery == pathQuery {
			return true
		}
	}
	return false
}

func writeMissFileFixture(t *testing.T, dir string, misses []cassette.Miss) {
	t.Helper()
	data, err := json.Marshal(misses)
	if err != nil {
		t.Fatalf("marshal misses fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "misses.json"), data, 0o644); err != nil {
		t.Fatalf("write misses fixture: %v", err)
	}
}

func TestRunCaptureMissesAppendsRequestsAndConsumesMissFile(t *testing.T) {
	dir := t.TempDir()
	seedValidCase(t, dir)
	misses := []cassette.Miss{
		{Method: http.MethodGet, PathQuery: "/ws/2/release/first-miss?fmt=json"},
		{Method: http.MethodGet, PathQuery: "/ws/2/release/second-miss?fmt=json"},
	}
	writeMissFileFixture(t, dir, misses)

	f := &fakeFetch{responses: map[string][]byte{
		"/ws/2/release/first-miss?fmt=json":  []byte(`{"id":"first-miss"}`),
		"/ws/2/release/second-miss?fmt=json": []byte(`{"id":"second-miss"}`),
	}}
	withFetch(t, f)
	withSleep(t) // pacing is proven separately; this test never waits on real time

	n, err := runCaptureMisses(context.Background(), "geoff@example.org", dir)
	if err != nil {
		t.Fatalf("runCaptureMisses: %v", err)
	}
	if n != 2 {
		t.Errorf("runCaptureMisses count = %d, want 2", n)
	}

	c, err := cassette.LoadCase(dir)
	if err != nil {
		t.Fatalf("reload case: %v", err)
	}
	if len(c.Requests) != 3 {
		t.Fatalf("Requests = %d, want 3 (1 existing plus 2 captured)", len(c.Requests))
	}
	for _, miss := range misses {
		found := false
		for _, req := range c.Requests {
			if req.PathQuery == miss.PathQuery && req.Method == miss.Method {
				found = true
			}
		}
		if !found {
			t.Errorf("Requests does not contain miss %+v", miss)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "misses.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("misses.json still present after a successful capture: %v", err)
	}
}

func TestRunCaptureMissesNoOpWithoutMissFile(t *testing.T) {
	dir := t.TempDir()
	seedValidCase(t, dir)

	f := &fakeFetch{}
	withFetch(t, f)

	n, err := runCaptureMisses(context.Background(), "geoff@example.org", dir)
	if err != nil {
		t.Fatalf("runCaptureMisses: %v", err)
	}
	if n != 0 {
		t.Errorf("runCaptureMisses count = %d, want 0", n)
	}
	if len(f.calls) != 0 {
		t.Errorf("doFetch was called %d times with no miss file present, want 0", len(f.calls))
	}
}

func TestRunCaptureMissesRemovesItsResponsesWhenALaterFetchFails(t *testing.T) {
	dir := t.TempDir()
	seedValidCase(t, dir)
	writeMissFileFixture(t, dir, []cassette.Miss{
		{Method: http.MethodGet, PathQuery: "/ws/2/release/first?fmt=json"},
		{Method: http.MethodGet, PathQuery: "/ws/2/release/second?fmt=json"},
	})

	f := &fakeFetch{responses: map[string][]byte{"/ws/2/release/first?fmt=json": []byte(`{"id":"first"}`)}}
	withFetch(t, f)

	if _, err := runCaptureMisses(context.Background(), "geoff@example.org", dir); err == nil {
		t.Fatal("runCaptureMisses with a failing second fetch: got nil error, want one")
	}
	if _, err := os.Stat(filepath.Join(dir, "responses", "002.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("responses/002.json after a failed capture: stat err = %v, want it removed", err)
	}
	if _, err := cassette.LoadCase(dir); err != nil {
		t.Fatalf("reload case after a failed capture, which a retry needs: %v", err)
	}
}

func TestRunCaptureMissesLeavesCaseUnchangedOnFetchError(t *testing.T) {
	dir := t.TempDir()
	seedValidCase(t, dir)
	writeMissFileFixture(t, dir, []cassette.Miss{{Method: http.MethodGet, PathQuery: "/ws/2/release/broken?fmt=json"}})

	f := &fakeFetch{err: errors.New("timeout")}
	withFetch(t, f)

	if _, err := runCaptureMisses(context.Background(), "geoff@example.org", dir); err == nil {
		t.Fatal("runCaptureMisses with a failing fetch: got nil error, want one")
	}

	c, err := cassette.LoadCase(dir)
	if err != nil {
		t.Fatalf("reload case: %v", err)
	}
	if len(c.Requests) != 1 {
		t.Errorf("Requests = %d, want 1 (unchanged after a failed capture)", len(c.Requests))
	}
	if _, err := os.Stat(filepath.Join(dir, "misses.json")); err != nil {
		t.Errorf("misses.json missing after a failed capture, want it left in place: %v", err)
	}
}

// --- contact refusal ---

func TestRequireContactMissing(t *testing.T) {
	t.Setenv(contactEnvVar, "")
	if err := os.Unsetenv(contactEnvVar); err != nil {
		t.Fatal(err)
	}
	_, err := requireContact()
	if err == nil {
		t.Fatal("requireContact with the variable unset: got nil error, want one")
	}
	if !strings.Contains(err.Error(), contactEnvVar) {
		t.Errorf("error %q does not name %q", err, contactEnvVar)
	}
}

func TestRequireContactEmptyValueTreatedAsUnset(t *testing.T) {
	t.Setenv(contactEnvVar, "")
	_, err := requireContact()
	if err == nil {
		t.Fatal("requireContact with an empty value: got nil error, want one")
	}
}

func TestRequireContactPresent(t *testing.T) {
	t.Setenv(contactEnvVar, "geoff@example.org")
	got, err := requireContact()
	if err != nil {
		t.Fatalf("requireContact: %v", err)
	}
	if got != "geoff@example.org" {
		t.Errorf("requireContact = %q, want %q", got, "geoff@example.org")
	}
}

func TestCaptureCmdRefusesWithoutContact(t *testing.T) {
	f := &fakeFetch{}
	withFetch(t, f)

	dir := t.TempDir()
	t.Setenv(contactEnvVar, "")
	cmd := newCaptureCmd()
	cmd.SetArgs([]string{"--mbid", "some-id", "--out", filepath.Join(dir, "case")})
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)

	err := cmd.Execute()
	if err == nil {
		t.Fatal("capture without DUBPLATE_HARNESS_CONTACT: got nil error, want one")
	}
	if !strings.Contains(err.Error(), contactEnvVar) {
		t.Errorf("error %q does not name %q", err, contactEnvVar)
	}
	if len(f.calls) != 0 {
		t.Errorf("doFetch was called %d times before the contact check, want 0", len(f.calls))
	}
}

func TestCaptureCmdFlagValidation(t *testing.T) {
	t.Setenv(contactEnvVar, "geoff@example.org")
	tests := []struct {
		name   string
		args   []string
		errHas string
	}{
		{"neither flag", nil, "at least one of the flags in the group [mbid case] is required"},
		{"both flags", []string{"--mbid", "x", "--out", "o", "--case", "y"}, "[mbid case] are set none of the others can be"},
		{"mbid without out", []string{"--mbid", "x"}, "missing [out]"},
		{"out without mbid", []string{"--case", "y", "--out", "o"}, "missing [mbid]"},
		{"stray argument", []string{"--case", "y", "extra"}, `unknown command "extra"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeFetch{}
			withFetch(t, f)

			cmd := newCaptureCmd()
			cmd.SetArgs(tt.args)
			var stderr bytes.Buffer
			cmd.SetErr(&stderr)

			err := cmd.Execute()
			if err == nil {
				t.Fatalf("Execute(%v): got nil error, want one containing %q", tt.args, tt.errHas)
			}
			if !strings.Contains(err.Error(), tt.errHas) {
				t.Errorf("error = %q, want it to contain %q", err, tt.errHas)
			}
			if len(f.calls) != 0 {
				t.Errorf("doFetch was called %d times on a flag-validation failure, want 0", len(f.calls))
			}
		})
	}
}

// --- writer/loader round trip against the stub's canonical lookup ---

// TestWrittenCaseRoundTripsThroughLoadCaseAndStub proves a response set
// produced by this tool's own writer (runCapture plus WriteResponse for
// a manually appended request) loads through cassette.LoadCase and
// matches the stub's canonical lookup byte-for-byte, including a
// percent-encoded Lucene-escaped search query and a percent-encoded
// path segment. The stub keys lookups on the request's raw form
// (r.URL.EscapedPath()), not Go's decoded r.URL.Path: keying on the
// decoded form would turn "a%2Bb" into "a+b" and this request would
// come back a 404 instead of a hit.
func TestWrittenCaseRoundTripsThroughLoadCaseAndStub(t *testing.T) {
	dir := t.TempDir()
	mbid := "00000000-0000-0000-0000-000000000000"
	actualID := "actual-release-id"

	pseudoBody := []byte(`{"id":"00000000-0000-0000-0000-000000000000","status":"Pseudo-Release","relations":[` +
		`{"type":"transl-tracklisting","direction":"backward","release":{"id":"actual-release-id"}}]}`)
	actualBody := []byte(`{"id":"actual-release-id","status":"Official"}`)

	f := &fakeFetch{responses: map[string][]byte{
		releaseLookup(mbid):     pseudoBody,
		releaseLookup(actualID): actualBody,
	}}
	withFetch(t, f)
	withSleep(t) // pacing is proven separately; this test never waits on real time

	if err := runCapture(context.Background(), "geoff@example.org", mbid, dir); err != nil {
		t.Fatalf("runCapture: %v", err)
	}

	c := &cassette.Case{
		ID:       filepath.Base(dir),
		Profile:  "estate",
		EvalDate: "2024-01-15",
	}
	raw, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		t.Fatalf("read seeded case.json: %v", err)
	}
	if err := json.Unmarshal(raw, c); err != nil {
		t.Fatalf("parse seeded case.json: %v", err)
	}
	c.Profile = "estate"
	c.EvalDate = "2024-01-15"

	// A Lucene-escaped search query (the sample from cassette's own
	// canonicalization test: "Sigur Rós" with an escaped colon and
	// literal-plus space), plus a request whose path segment itself
	// needs percent-encoding.
	luceneQuery := `/ws/2/release?fmt=json&query=artist%3A%22Sigur%5C+R%C3%B3s%22`
	luceneBody := []byte(`{"releases":[]}`)
	respName, err := cassette.WriteResponse(dir, 3, luceneBody)
	if err != nil {
		t.Fatalf("writeResponse (lucene): %v", err)
	}
	c.Requests = append(c.Requests, cassette.Request{Method: http.MethodGet, PathQuery: luceneQuery, Response: respName})

	encodedPathQuery := "/ws/2/release/a%2Bb?fmt=json"
	encodedPathBody := []byte(`{"id":"a+b"}`)
	respName, err = cassette.WriteResponse(dir, 4, encodedPathBody)
	if err != nil {
		t.Fatalf("writeResponse (encoded path): %v", err)
	}
	c.Requests = append(c.Requests, cassette.Request{Method: http.MethodGet, PathQuery: encodedPathQuery, Response: respName})

	if err := cassette.SaveCase(dir, c); err != nil {
		t.Fatalf("Write: %v", err)
	}

	loaded, err := cassette.LoadCase(dir)
	if err != nil {
		t.Fatalf("LoadCase: %v", err)
	}
	if len(loaded.Requests) != 4 {
		t.Fatalf("loaded Requests = %d, want 4", len(loaded.Requests))
	}

	srv, err := stub.New(loaded, dir)
	if err != nil {
		t.Fatalf("stub.New: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	for _, req := range loaded.Requests {
		want, err := os.ReadFile(filepath.Join(dir, req.Response))
		if err != nil {
			t.Fatalf("read expected body for %s: %v", req.PathQuery, err)
		}

		resp, err := http.Get("http://" + srv.Addr() + req.PathQuery) //nolint:gosec,noctx // fixed loopback test address
		if err != nil {
			t.Fatalf("GET %s: %v", req.PathQuery, err)
		}
		got, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatalf("read response body for %s: %v", req.PathQuery, err)
		}

		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s: status = %d, want 200 (a stored request must hit, never a canonicalization miss)", req.PathQuery, resp.StatusCode)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("GET %s: body = %q, want %q", req.PathQuery, got, want)
		}
	}

	if misses := srv.Misses(); len(misses) != 0 {
		t.Errorf("stub recorded misses %v for a case where every request was logged", misses)
	}
}
