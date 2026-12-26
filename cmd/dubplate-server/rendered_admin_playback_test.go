//go:build rendered

package main

import (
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

// The gate's rendered leg carries these pages too, after the app
// passwords page: their rows in TestRendered and their states in
// TestRenderedCaptures.
func init() {
	renderedCaptureStates = slices.Concat(renderedCaptureStates, renderedAdminPlaybackCaptures)
	renderedManifest = slices.Concat(renderedManifest, renderedAdminPlaybackRows)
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
	runRenderedAlone(t, "admin-playback", renderedAdminPlaybackRows, renderedAdminPlaybackCaptures...)
}
