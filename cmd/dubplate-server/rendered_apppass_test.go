//go:build rendered

package main

import (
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

// TestRenderedAppPasswords runs the app passwords page's rows and
// capture states alone, on the same fixture server TestRendered builds,
// with DUBPLATE_RENDERED_ONLY=app-passwords. Fixture state: the two
// seeded members, the member signed in through the capture mint, and
// the member's app passwords cleared by each row before it starts; the
// restored rows intercept list_my_app_passwords, and every other call
// reaches the real server. It fails on a row the script never reports,
// a row outside this page's manifest, and a failed row.
func TestRenderedAppPasswords(t *testing.T) {
	runRenderedAlone(t, "app-passwords", renderedAppPasswordsRows, renderedAppPasswordsCaptures...)
}
