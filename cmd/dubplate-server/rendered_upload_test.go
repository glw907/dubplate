//go:build rendered

package main

// renderedUploadRows are the upload page's rendered rows, which
// web/scripts/rendered/upload.ts reports. A row that signs in spends
// one consumption of a link the capture mint answers.
var renderedUploadRows = []renderedRow{
	{id: "upload/boots", consumptions: 1},
	{id: "upload/signed-out"},
}

// renderedUploadCaptures are the page's own capture-matrix states, which
// web/scripts/rendered/upload.ts arranges. Each renders at every capture
// width in both schemes.
var renderedUploadCaptures = []renderedCaptureState{
	{id: "upload-first-visit", consumptions: 1},
}
