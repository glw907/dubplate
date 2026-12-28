//go:build rendered

package main

import "testing"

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
	{id: "site-header/sign-out-order", consumptions: 1},
	{id: "site-header/phone-sign-out", consumptions: 1},
	{id: "site-header/theme-menu", consumptions: 1},
}

// TestRenderedHeader runs the header's navigation rows alone, on the
// same fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=header. Fixture state: the two seeded members,
// each signed in through the capture mint. The read rows and the
// sign-out rows answer or hold get_me and sign-out themselves where they
// stand up a failure; every other call reaches the real server.
func TestRenderedHeader(t *testing.T) {
	runRenderedAlone(t, "header", renderedHeaderRows)
}
