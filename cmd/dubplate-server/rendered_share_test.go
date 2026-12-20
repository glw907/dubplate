//go:build rendered

package main

import (
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

// renderedShareRows are the share page's rendered rows, which
// web/scripts/rendered/share.ts reports. The page needs no sign-in, so
// none spends a consumption.
var renderedShareRows = []renderedRow{
	{id: "share/album"},
	{id: "share/song"},
	{id: "share/expired"},
	{id: "share/skip-link"},
	{id: "share/second-link"},
	{id: "share/no-cover"},
	{id: "share/paused"},
	{id: "share/not-ready"},
}

// renderedShareCaptures are the page's own capture-matrix states: each
// state a row reaches by opening one link. Each renders at every
// capture width in both schemes.
var renderedShareCaptures = []renderedCaptureState{
	{id: "share-album"},
	{id: "share-song"},
	{id: "share-expired"},
	{id: "share-paused"},
	{id: "share-not-ready"},
	{id: "share-no-cover"},
}

// The full run reports the share page's rows and states after the
// admin's playback pages', so TestRendered, the gate's rendered leg,
// carries them too.
func init() {
	renderedCaptureStates = slices.Concat(renderedCaptureStates, renderedShareCaptures)
	renderedManifest = slices.Concat(renderedManifest, renderedShareRows, captureRowsFor(renderedShareCaptures))
}

// TestRenderedShare runs the share page's rows and capture states
// alone, on the same fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=share. Fixture state: no share in the store.
// The expired rows reach the real share route with a token that names
// no share, and a link with no token. Every other row intercepts the
// share's data read and its cover, which answers 404 for the no-cover
// row. The listen document, its bundle, and every other request reach
// the real server. It fails on a row the script never reports, a row outside
// this page's manifest, and a failed row.
func TestRenderedShare(t *testing.T) {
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
		"DUBPLATE_RENDERED_ONLY=share",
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
	} else if want := len(renderedShareCaptures) * len(renderedCaptureSchemes); n != want {
		t.Errorf("the capture matrix opened %d browser contexts, want %d", n, want)
	}

	manifest := slices.Concat(renderedShareRows, captureRowsFor(renderedShareCaptures))
	rows, problems := parseRows(stdout)
	for _, p := range problems {
		t.Error(p)
	}
	for id := range rows {
		if !slices.ContainsFunc(manifest, func(r renderedRow) bool { return r.id == id }) {
			t.Errorf("the script reported row %q, which this page's manifest does not hold", id)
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
