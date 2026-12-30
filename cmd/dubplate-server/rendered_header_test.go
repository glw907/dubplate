//go:build rendered

package main

import "testing"

// renderedHeaderRows are the signed-in header's navigation rows, which
// web/scripts/rendered/header.ts reports. Each signs one fixture member
// in once, and name-menu and waiting-count an admin and a member, spending one consumption
// a sign-in of a link the capture mint answers.
var renderedHeaderRows = []renderedRow{
	{id: "site-header/name-menu", consumptions: 2},
	{id: "site-header/name-width", consumptions: 1},
	{id: "site-header/waiting-count", consumptions: 2},
	{id: "site-header/waiting-stale", consumptions: 1},
	{id: "site-header/admin-page-1280", consumptions: 1},
	{id: "site-header/item-geometry", consumptions: 1},
	{id: "site-header/failed-read", consumptions: 1},
	{id: "site-header/refused-read", consumptions: 1},
	{id: "site-header/overtaken-read", consumptions: 1},
	{id: "site-header/sign-out-order", consumptions: 1},
	{id: "site-header/phone-sign-out", consumptions: 1},
	{id: "site-header/theme-menu", consumptions: 1},
}

// TestRenderedHeader runs the header's navigation rows alone, on the
// same fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=header. Fixture state: the two seeded members,
// each signed in through the capture mint. The read rows and the
// sign-out rows answer or hold get_me and sign-out themselves where they
// stand up a failure. The waiting rows, name-menu, and name-width put a
// count in get_me's answer. Every other call reaches the real server.
func TestRenderedHeader(t *testing.T) {
	runRenderedAlone(t, "header", renderedHeaderRows)
}
