//go:build rendered

package main

// renderedPicturesRows are the picture rows of an upload's row, which
// web/scripts/rendered/pictures.ts reports. Each signs the member in
// once.
var renderedPicturesRows = []renderedRow{
	{id: "pictures/no-right-no-button", consumptions: 1},
	{id: "pictures/results-arrive-per-source", consumptions: 1},
	{id: "pictures/use-this", consumptions: 1},
	{id: "pictures/upload-own", consumptions: 1},
	{id: "pictures/upload-refused", consumptions: 1},
	{id: "pictures/keep", consumptions: 1},
	{id: "pictures/credit-link", consumptions: 1},
	{id: "pictures/radio-keys", consumptions: 1},
	{id: "pictures/real-server", consumptions: 1},
}

// renderedPicturesCaptures are the page's own capture-matrix states, which
// web/scripts/rendered/pictures.ts arranges. Each renders at every capture
// width in both schemes, and each is a picture scene of the uploader
// mockup.
var renderedPicturesCaptures = []renderedCaptureState{
	{id: "pictures-pic-finding", consumptions: 1},
	{id: "pictures-pic-found", consumptions: 1},
	{id: "pictures-pic-compilation", consumptions: 1},
	{id: "pictures-pic-unlisted", consumptions: 1},
	{id: "pictures-pick-photo", consumptions: 1},
	{id: "pictures-pick-cover", consumptions: 1},
	{id: "pictures-pick-none", consumptions: 1},
}
