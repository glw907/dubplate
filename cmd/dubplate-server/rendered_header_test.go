//go:build rendered

package main

import (
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

// renderedHeaderRows are the signed-in header's navigation rows, which
// web/scripts/rendered/header.ts reports. Each signs one fixture member
// in once, spending one consumption of a link the capture mint answers.
var renderedHeaderRows = []renderedRow{
	{id: "site-header/menu-390", consumptions: 1},
	{id: "site-header/admin-menu-1280", consumptions: 1},
	{id: "site-header/admin-page-1280", consumptions: 1},
	{id: "site-header/disclosure", consumptions: 1},
	{id: "site-header/item-geometry", consumptions: 1},
	{id: "site-header/member", consumptions: 1},
	{id: "site-header/failed-read", consumptions: 1},
	{id: "site-header/refused-read", consumptions: 1},
	{id: "site-header/overtaken-read", consumptions: 1},
	{id: "site-header/phone-sign-out", consumptions: 1},
}

// TestRenderedHeader runs the header's navigation rows alone, on the
// same fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=header. Fixture state: the two seeded members,
// each signed in through the capture mint. The failed, refused, and
// overtaken read rows answer get_me themselves; every other call reaches
// the real server. It fails on a row
// the script never reports, a row outside the manifest, and a failed row.
func TestRenderedHeader(t *testing.T) {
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
		"DUBPLATE_RENDERED_ONLY=header",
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

	rows, problems := parseRows(stdout)
	for _, p := range problems {
		t.Error(p)
	}
	for id := range rows {
		if !slices.ContainsFunc(renderedHeaderRows, func(r renderedRow) bool { return r.id == id }) {
			t.Errorf("the script reported row %q, which the header's manifest does not hold", id)
		}
	}
	for _, want := range renderedHeaderRows {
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
