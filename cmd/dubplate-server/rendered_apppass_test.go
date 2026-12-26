//go:build rendered

package main

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

// renderedAppPasswordsRows are the app passwords page's rendered rows,
// which web/scripts/rendered/app-passwords.ts reports. Each signs the
// fixture member in once, spending one consumption of a link the
// capture mint answers.
var renderedAppPasswordsRows = []renderedRow{
	{id: "app-passwords/empty", consumptions: 1},
	{id: "app-passwords/made-once", consumptions: 1},
	{id: "app-passwords/at-cap", consumptions: 1},
	{id: "app-passwords/restored", consumptions: 1},
}

// renderedAppPasswordsCaptures are the page's own capture-matrix
// states: empty, one made and shown once, at the cap, and restored.
// Each renders at every capture width in both schemes, and signs in
// once a scheme.
var renderedAppPasswordsCaptures = []renderedCaptureState{
	{id: "app-passwords-empty", consumptions: 1},
	{id: "app-passwords-made", consumptions: 1},
	{id: "app-passwords-at-cap", consumptions: 1},
	{id: "app-passwords-restored", consumptions: 1},
}

// The gate's rendered leg carries this page too, after every page before
// it, the order run.ts reports them in: its rows in TestRendered and its
// states in TestRenderedCaptures.
func init() {
	renderedCaptureStates = slices.Concat(renderedCaptureStates, renderedAppPasswordsCaptures)
	renderedManifest = slices.Concat(renderedManifest, renderedAppPasswordsRows)
}

// captureRowsFor expands states over every capture width and scheme
// into their manifest rows, "capture/<state>/<width>/<scheme>", each
// state's spend on its first-width rows, where the script stands the
// state up for each scheme.
func captureRowsFor(states []renderedCaptureState) []renderedRow {
	rows := make([]renderedRow, 0, len(states)*len(renderedCaptureWidths)*len(renderedCaptureSchemes))
	for _, s := range states {
		for i, w := range renderedCaptureWidths {
			for _, scheme := range renderedCaptureSchemes {
				row := renderedRow{id: fmt.Sprintf("capture/%s/%d/%s", s.id, w, scheme)}
				if i == 0 {
					row.linkRequests = s.linkRequests
					row.consumptions = s.consumptions
				}
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// TestRenderedAppPasswords runs the app passwords page's rows and
// capture states alone, on the same fixture server TestRendered builds,
// with DUBPLATE_RENDERED_ONLY=app-passwords. Fixture state: the two
// seeded members, the member signed in through the capture mint, and
// the member's app passwords cleared by each row before it starts; the
// restored rows intercept list_my_app_passwords, and every other call
// reaches the real server. It fails on a row the script never reports,
// a row outside this page's manifest, and a failed row.
func TestRenderedAppPasswords(t *testing.T) {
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
		"DUBPLATE_RENDERED_ONLY=app-passwords",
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
	} else if want := len(renderedAppPasswordsCaptures) * len(renderedCaptureSchemes); n != want {
		t.Errorf("the capture matrix opened %d browser contexts, want %d", n, want)
	}

	manifest := slices.Concat(renderedAppPasswordsRows, captureRowsFor(renderedAppPasswordsCaptures))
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
