//go:build rendered

package main

import (
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

// renderedAdminPlaybackRows are the admin's playback pages' rendered
// rows, which web/scripts/rendered/admin-playback.ts reports. Each signs
// one fixture member in once, spending one consumption of a link the
// capture mint answers.
var renderedAdminPlaybackRows = []renderedRow{
	{id: "admin-playback/empty", consumptions: 1},
	{id: "admin-playback/three-members", consumptions: 1},
	{id: "admin-playback/removal", consumptions: 1},
	{id: "admin-playback/volume-empty", consumptions: 1},
	{id: "admin-playback/volume-full", consumptions: 1},
	{id: "admin-playback/member-nav", consumptions: 1},
}

// renderedAdminPlaybackCaptures are the pages' own capture-matrix
// states: an empty list, three members, an empty volume view, and a
// full one. Each renders at every capture width in both schemes, and
// signs in once a scheme.
var renderedAdminPlaybackCaptures = []renderedCaptureState{
	{id: "admin-app-passwords-empty", consumptions: 1},
	{id: "admin-app-passwords-three", consumptions: 1},
	{id: "listening-volume-empty", consumptions: 1},
	{id: "listening-volume-full", consumptions: 1},
}

// The full run reports these pages' rows and states after the app
// passwords page's, so TestRendered, the gate's rendered leg, carries
// them too.
func init() {
	renderedCaptureStates = slices.Concat(renderedCaptureStates, renderedAdminPlaybackCaptures)
	renderedManifest = slices.Concat(renderedManifest, renderedAdminPlaybackRows, captureRowsFor(renderedAdminPlaybackCaptures))
}

// TestRenderedAdminPlayback runs the admin's playback pages' rows and
// capture states alone, on the same fixture server TestRendered builds,
// with DUBPLATE_RENDERED_ONLY=admin-playback. Fixture state: the two
// seeded members, each signed in through the capture mint, and every
// member's app passwords cleared by each row before it starts. The
// three-members rows intercept list_app_passwords and the full volume
// rows intercept served_volume; every other call reaches the real
// server. It fails on a row the script never reports, a row outside
// these pages' manifest, and a failed row.
func TestRenderedAdminPlayback(t *testing.T) {
	webDir, err := filepath.Abs(filepath.Join("..", "..", "web"))
	if err != nil {
		t.Fatalf("resolve web/: %v", err)
	}
	srv, log, environ := startRenderedServer(t)
	logSrv := httptest.NewServer(log)
	t.Cleanup(logSrv.Close)
	base := srv.URL + renderedPrefix + "/"
	checkServedVersion(t, base, webDir)

	mintSrv := httptest.NewServer(&mintServer{environ: environ})
	t.Cleanup(mintSrv.Close)
	resetSrv := httptest.NewServer(&rosterResetServer{stateDir: environValue(environ, "DUBPLATE_STATE_DIR")})
	t.Cleanup(resetSrv.Close)

	env := append(scriptEnviron(),
		"DUBPLATE_RENDERED_ONLY=admin-playback",
		"DUBPLATE_RENDERED_BASE_URL="+base,
		"DUBPLATE_RENDERED_REQUEST_LOG="+logSrv.URL,
		"DUBPLATE_RENDERED_SITE_NAME="+renderedSiteName,
		"DUBPLATE_RENDERED_CAPTURE_MINT_URL="+mintSrv.URL,
		"DUBPLATE_RENDERED_CAPTURE_ROSTER_RESET_URL="+resetSrv.URL,
	)
	stdout, stderr, err := runRenderedScript(t.Context(), webDir, env)
	if err != nil {
		t.Errorf("the browser script exited: %v\n%s", err, stderr)
	}
	if n, err := parseCaptureContexts(stderr); err != nil {
		t.Errorf("capture contexts: %v", err)
	} else if want := len(renderedAdminPlaybackCaptures) * len(renderedCaptureSchemes); n != want {
		t.Errorf("the capture matrix opened %d browser contexts, want %d", n, want)
	}

	manifest := slices.Concat(renderedAdminPlaybackRows, captureRowsFor(renderedAdminPlaybackCaptures))
	rows, problems := parseRows(stdout)
	for _, p := range problems {
		t.Error(p)
	}
	for id := range rows {
		if !slices.ContainsFunc(manifest, func(r renderedRow) bool { return r.id == id }) {
			t.Errorf("the script reported row %q, which these pages' manifest does not hold", id)
		}
	}
	for _, want := range manifest {
		t.Run(want.id, func(t *testing.T) {
			row, ok := rows[want.id]
			switch {
			case !ok:
				t.Fatalf("the script never reported row %q", want.id)
			case row.Fixture == nil:
				t.Fatalf("row %q was reported without its fixture-state result: %s", want.id, row.Detail)
			case !*row.Fixture:
				t.Fatalf("row %q could not stand up its fixture state: %s", want.id, row.Detail)
			case row.Property == nil || !*row.Property:
				t.Fatalf("row %q failed: %s", want.id, row.Detail)
			}
			t.Log(row.Detail)
		})
	}
}
