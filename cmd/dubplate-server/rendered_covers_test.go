//go:build rendered

package main

// renderedCoversRows are the "Covers and photos" page's rendered rows,
// which web/scripts/rendered/covers.ts reports. A row that signs in
// spends one consumption of a link the capture mint answers.
var renderedCoversRows = []renderedRow{
	{id: "covers/boots", consumptions: 1},
	{id: "covers/non-admin", consumptions: 1},
}

// renderedCoversCaptures are the page's own capture-matrix states, which
// web/scripts/rendered/covers.ts arranges. Each renders at every capture
// width in both schemes.
var renderedCoversCaptures []renderedCaptureState
