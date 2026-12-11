//go:build rendered

package main

// renderedSetupRows are the setup pages' rendered rows, which
// web/scripts/rendered/setup.ts reports. A row that signs in spends one
// consumption of a link the capture mint answers.
var renderedSetupRows = []renderedRow{
	{id: "setup/boots", consumptions: 1},
	{id: "setup/non-admin", consumptions: 1},
	{id: "setup/unlisted-service", consumptions: 1},
	{id: "setup/stale-asks-first", consumptions: 1},
	{id: "setup/dots-stay-in-the-browser", consumptions: 1},
	{id: "setup/wrong-shape-stays-in-the-browser", consumptions: 1},
	{id: "setup/refused", consumptions: 1},
	{id: "setup/reauthenticate-keeps-values", consumptions: 1},
	{id: "setup/saved-returns", consumptions: 1},
	{id: "setup/remove-token", consumptions: 1},
	{id: "setup/never-filled", consumptions: 1},
	{id: "setup/dots-only-where-masked", consumptions: 1},
	{id: "setup/recheck-clears-sign-in", consumptions: 1},
	{id: "setup/copy-button", consumptions: 1},
	{id: "setup/leaving-links", consumptions: 1},
	{id: "setup/one-template", consumptions: 1},
}

// renderedSetupCaptures are the pages' own capture-matrix states, the
// mockup's five setup scenes, which web/scripts/rendered/setup.ts
// arranges. Each renders at every capture width in both schemes, and
// signs in once a scheme.
var renderedSetupCaptures = []renderedCaptureState{
	{id: "setup-spotify", consumptions: 1},
	{id: "setup-spotify-stale", consumptions: 1},
	{id: "setup-spotify-dots", consumptions: 1},
	{id: "setup-spotify-refused", consumptions: 1},
	{id: "setup-discogs", consumptions: 1},
}
