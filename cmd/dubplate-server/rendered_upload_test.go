package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// The rows and captures below run only under the rendered build tag
// (rendered_test.go); this file carries none, so the plain suite builds
// TestUploadFixturesMatchTheServer, which holds the fixtures those rows
// draw to the server's real answers.

// A renderedRow is one row of the manifest: the ID the script must
// report exactly once, and the link requests and link consumptions the
// row spends against the fixture's rate limits.
type renderedRow struct {
	id           string
	linkRequests int //nolint:unused // read by rendered_test.go, under the rendered build tag
	consumptions int
}

// A renderedCaptureState is one page state the capture matrix renders.
// linkRequests and consumptions are per scheme, not per state: the
// harness opens one browser context, and so one session, for each state
// and scheme, and takes all five widths inside it, so a state that signs
// in mints and consumes one link per scheme.
type renderedCaptureState struct {
	id           string
	linkRequests int //nolint:unused // read by rendered_test.go, under the rendered build tag
	consumptions int
}

// renderedUploadRows are the upload page's rendered rows, which
// web/scripts/rendered/upload.ts reports. A row that signs in spends
// one consumption of a link the capture mint answers.
var renderedUploadRows = []renderedRow{
	{id: "upload/boots", consumptions: 1},
	{id: "upload/signed-out"},
	{id: "upload/source-required", consumptions: 1},
	{id: "upload/create", consumptions: 1},
	{id: "upload/create-unlisted", consumptions: 1},
	{id: "upload/kind-default", consumptions: 1},
	{id: "upload/unlisted-form-390", consumptions: 1},
	{id: "upload/unlisted-form-1280", consumptions: 1},
	{id: "upload/kind-not-for-tracks", consumptions: 1},
	{id: "upload/create-tracks", consumptions: 1},
	{id: "upload/choice-group", consumptions: 1},
	{id: "upload/prefill-from-tags", consumptions: 1},
	{id: "upload/ios-choose-from-files", consumptions: 1},
	{id: "upload/accept-list", consumptions: 1},
	{id: "upload/file-input-present", consumptions: 1},
	{id: "upload/no-collection-picker", consumptions: 1},
	{id: "upload/drop-states", consumptions: 1},
	{id: "upload/refused-manifest", consumptions: 1},
	{id: "upload/name-error", consumptions: 1},
	{id: "upload/remove-focus", consumptions: 1},
	{id: "upload/menu-geometry", consumptions: 1},
	{id: "upload/row-indent", consumptions: 1},
	{id: "upload/limit-keeps-album", consumptions: 1},
	{id: "upload/track-name-rule", consumptions: 1},
	{id: "upload/store-link-rule", consumptions: 1},
	{id: "upload/sends-an-album", consumptions: 1},
	// The admin signs in twice, to raise the member's limit and to put it back.
	{id: "upload/session-cap", consumptions: 3},
	{id: "upload/dropped-response", consumptions: 1},
	{id: "upload/lost-201", consumptions: 1},
	{id: "upload/resume-after-reload", consumptions: 1},
	{id: "upload/mismatch", consumptions: 1},
	{id: "upload/cancel", consumptions: 1},
	{id: "upload/refresh-keeps-focus", consumptions: 1},
	{id: "upload/unnamed-paused", consumptions: 1},
	{id: "upload/signed-out-recovers", consumptions: 1},
	// One context with motion and one without.
	{id: "upload/reduced-motion", consumptions: 2},
	{id: "upload/state/uploading", consumptions: 1},
	{id: "upload/state/checking", consumptions: 1},
	{id: "upload/state/check_unfinished", consumptions: 1},
	{id: "upload/state/matching", consumptions: 1},
	{id: "upload/state/pushed_back", consumptions: 1},
	{id: "upload/state/asked", consumptions: 1},
	{id: "upload/state/match_unavailable", consumptions: 1},
	{id: "upload/state/accepted", consumptions: 1},
	{id: "upload/state/rejected", consumptions: 1},
	{id: "upload/state/cancelled", consumptions: 1},
	{id: "upload/state/expired", consumptions: 1},
	{id: "upload/state/not_added", consumptions: 1},
	{id: "upload/state/handed_back", consumptions: 1},
	{id: "upload/state/named_dropped", consumptions: 1},
	{id: "upload/state/checking_named", consumptions: 1},
	{id: "upload/not-kept", consumptions: 1},
	{id: "upload/route-follows", consumptions: 1},
	{id: "upload/release-text", consumptions: 1},
	{id: "upload/earlier-accepted", consumptions: 1},
	{id: "upload/retry", consumptions: 1},
	{id: "upload/route-unlisted", consumptions: 1},
	{id: "upload/route-unlisted-kind", consumptions: 1},
	{id: "upload/route-unlisted-form-390", consumptions: 1},
	{id: "upload/route-unlisted-form-1280", consumptions: 1},
	{id: "upload/route-unlisted-refused", consumptions: 1},
	{id: "upload/decide-each", consumptions: 1},
	{id: "upload/decide-once", consumptions: 1},
	{id: "upload/decide-refusals", consumptions: 1},
	{id: "upload/decide-focus", consumptions: 1},
	{id: "upload/cancel-asks", consumptions: 1},
	{id: "upload/dismiss-persists", consumptions: 1},
	{id: "upload/summary-links", consumptions: 1},
	{id: "upload/admitted", consumptions: 1},
	{id: "upload/accepted-incomplete", consumptions: 1},
	{id: "upload/admitted-incomplete", consumptions: 1},
	{id: "upload/rejected-at-admission", consumptions: 1},
}

// renderedUploadCaptures are the page's own capture-matrix states, which
// web/scripts/rendered/upload.ts arranges. Each renders at every capture
// width in both schemes, and each is a scene of the uploader mockup.
var renderedUploadCaptures = []renderedCaptureState{
	{id: "upload-first-visit", consumptions: 1},
	{id: "upload-drag-over", consumptions: 1},
	{id: "upload-wrong-files", consumptions: 1},
	{id: "upload-before-upload", consumptions: 1},
	{id: "upload-unlisted", consumptions: 1},
	{id: "upload-unlisted-kind", consumptions: 1},
	{id: "upload-tracks", consumptions: 1},
	{id: "upload-batch-sending", consumptions: 1},
	{id: "upload-trouble", consumptions: 1},
	{id: "upload-resume", consumptions: 1},
	{id: "upload-signed-out", consumptions: 1},
	{id: "upload-checking-matching", consumptions: 1},
	{id: "upload-matched", consumptions: 1},
	{id: "upload-push-back", consumptions: 1},
	{id: "upload-push-back-published", consumptions: 1},
	{id: "upload-push-back-unlisted", consumptions: 1},
	{id: "upload-decide-ask", consumptions: 1},
	{id: "upload-cancel-dialog", consumptions: 1},
	{id: "upload-rejected", consumptions: 1},
	{id: "upload-history", consumptions: 1},
	{id: "upload-every-state", consumptions: 1},
	{id: "upload-admitted", consumptions: 1},
	{id: "upload-accepted-incomplete", consumptions: 1},
	{id: "upload-admitted-incomplete", consumptions: 1},
	{id: "upload-rejected-at-admission", consumptions: 1},
}

// incompleteFixture names the rendered fixtures of the accepted album
// with tracks missing: its row in the list read after the album is
// accepted, and its own read.
const (
	incompleteListFixture   = "../../web/scripts/rendered/fixtures/list_submissions/catalog-after.json"
	incompleteDetailFixture = "../../web/scripts/rendered/fixtures/get_submission/tighten-up-after.json"
	incompleteFixtureID     = "5d0c0000000000000000000000000011"
)

// incompleteRelease is the stored release of the seeded album: 24 tracks
// on one disc, of which the 20 files pair with every track but 5, 11,
// 18, and 23. Those four carry the fixture's titles and lengths, the
// second a title with markup a page must draw as text.
func incompleteRelease(t *testing.T) string {
	t.Helper()
	missing := map[int]struct {
		title  string
		length float64
	}{
		5:  {"Long Shot (Bus’ Me Bet)", 157},
		11: {"Fattie Bum-Bum <i>Version</i>", 153},
		18: {"Return of Django", 149},
		23: {"Wreck a Buddy", 140},
	}
	type track struct {
		Title  string  `json:"title"`
		Disc   int     `json:"disc"`
		Track  int     `json:"track"`
		Length float64 `json:"length"`
	}
	type pair struct {
		Item  int `json:"item"`
		Track int `json:"track"`
	}
	var tracks []track
	var pairs []pair
	for n := 1; n <= 24; n++ {
		if m, ok := missing[n]; ok {
			tracks = append(tracks, track{Title: m.title, Disc: 1, Track: n, Length: m.length})
			continue
		}
		tracks = append(tracks, track{Title: fmt.Sprintf("Side track %d", n), Disc: 1, Track: n, Length: 120})
		pairs = append(pairs, pair{Item: len(pairs), Track: n})
	}
	body, err := json.Marshal(map[string]any{
		"release_id": "6b0f4dbd-8a2c-4f0e-9d33-2a1c5e7b9f10",
		"artist":     "Various artists",
		"album":      "Tighten Up, Volumes 1 & 2",
		"distance":   0.04,
		"penalties":  map[string]float64{"missing_tracks": 0.04},
		"pairs":      pairs,
		"release": map[string]any{
			"album":       "Tighten Up, Volumes 1 & 2",
			"albumartist": "Various artists",
			"tracks":      tracks,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// TestUploadFixturesMatchTheServer proves the counts and the list the
// uploader's rendered rows draw are the server's own. An accepted album
// of 20 files, whose stored release holds 24 tracks, answers through the
// real list_submissions and get_submission with track_count 20,
// missing_count 4, and the four missing tracks in the release's order,
// and the rendered fixtures for that album hold the same values. The
// rendered rows that read those fixtures stand in the manifest.
func TestUploadFixturesMatchTheServer(t *testing.T) {
	a := newSubmissionHarness(t)
	member := a.session("member@example.com", time.Now())
	paths := make([]string, 20)
	for i := range paths {
		paths[i] = fmt.Sprintf("%02d Track.flac", i+1)
	}
	rec := a.call("create_submission", member, albumBody(paths...))
	if rec.Code != http.StatusOK {
		t.Fatalf("create_submission = %d %s, want 200", rec.Code, rec.Body)
	}
	var created ops.CreateSubmissionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := a.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE submissions SET state = 'accepted', match_candidate = ? WHERE id = ?`,
			incompleteRelease(t), created.SubmissionID[:])
		return err
	}); err != nil {
		t.Fatal(err)
	}

	wantMissing := []ops.MissingTrack{
		{Disc: 1, Position: 5, Title: "Long Shot (Bus’ Me Bet)", Length: 157},
		{Disc: 1, Position: 11, Title: "Fattie Bum-Bum <i>Version</i>", Length: 153},
		{Disc: 1, Position: 18, Title: "Return of Django", Length: 149},
		{Disc: 1, Position: 23, Title: "Wreck a Buddy", Length: 140},
	}

	var list ops.ListSubmissionsResponse
	decodeOK(t, a.call("list_submissions", member, `{}`), &list)
	if len(list.Submissions) != 1 || list.Submissions[0].TrackCount != 20 || list.Submissions[0].MissingCount != 4 {
		t.Fatalf("list_submissions = %+v, want one row with track_count 20 and missing_count 4", list.Submissions)
	}
	var got ops.GetSubmissionResponse
	decodeOK(t, a.call("get_submission", member, `{"submission_id":"`+created.SubmissionID.String()+`"}`), &got)
	if got.TrackCount != 20 || got.MissingCount != 4 || !slices.Equal(got.MissingTracks, wantMissing) {
		t.Fatalf("get_submission = track_count %d, missing_count %d, missing_tracks %+v; want 20, 4, %+v",
			got.TrackCount, got.MissingCount, got.MissingTracks, wantMissing)
	}

	var listFixture ops.ListSubmissionsResponse
	readFixture(t, incompleteListFixture, &listFixture)
	i := slices.IndexFunc(listFixture.Submissions, func(s ops.SubmissionSummary) bool {
		return s.SubmissionID.String() == incompleteFixtureID
	})
	if i < 0 {
		t.Fatalf("%s holds no submission %s", incompleteListFixture, incompleteFixtureID)
	}
	if f := listFixture.Submissions[i]; f.State != "accepted" || f.TrackCount != list.Submissions[0].TrackCount ||
		f.MissingCount != list.Submissions[0].MissingCount {
		t.Errorf("the list fixture's row = %s, track_count %d, missing_count %d; the server answers accepted, %d, %d",
			f.State, f.TrackCount, f.MissingCount, list.Submissions[0].TrackCount, list.Submissions[0].MissingCount)
	}
	var detailFixture ops.GetSubmissionResponse
	readFixture(t, incompleteDetailFixture, &detailFixture)
	if detailFixture.TrackCount != got.TrackCount || detailFixture.MissingCount != got.MissingCount ||
		!slices.Equal(detailFixture.MissingTracks, got.MissingTracks) {
		t.Errorf("the read fixture = track_count %d, missing_count %d, missing_tracks %+v; the server answers %d, %d, %+v",
			detailFixture.TrackCount, detailFixture.MissingCount, detailFixture.MissingTracks,
			got.TrackCount, got.MissingCount, got.MissingTracks)
	}

	for _, id := range []string{"upload/accepted-incomplete", "upload/admitted-incomplete"} {
		if !slices.ContainsFunc(renderedUploadRows, func(r renderedRow) bool { return r.id == id }) {
			t.Errorf("no rendered row %s draws the counts this test holds", id)
		}
	}
	for _, id := range []string{"upload-accepted-incomplete", "upload-admitted-incomplete"} {
		if !slices.ContainsFunc(renderedUploadCaptures, func(c renderedCaptureState) bool { return c.id == id }) {
			t.Errorf("no capture state %s draws the counts this test holds", id)
		}
	}
}

// decodeOK decodes a 200 answer's body into v.
func decodeOK(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("answer = %d %s, want 200", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
}

// readFixture decodes the rendered fixture at path into v.
func readFixture(t *testing.T, path string, v any) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the fixture: %v", err)
	}
	if err := json.Unmarshal(body, v); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
