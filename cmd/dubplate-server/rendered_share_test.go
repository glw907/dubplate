//go:build rendered

package main

import (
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

// The gate's rendered leg carries the share page too, after the admin's
// playback pages: its rows in TestRendered and its states in
// TestRenderedCaptures.
func init() {
	renderedCaptureStates = slices.Concat(renderedCaptureStates, renderedShareCaptures)
	renderedManifest = slices.Concat(renderedManifest, renderedShareRows)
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
	runRenderedAlone(t, "share", renderedShareRows, renderedShareCaptures...)
}
