//go:build rendered

package main

// renderedSetupRows are the setup page's rendered rows, which
// web/scripts/rendered/setup.ts reports. A row that signs in spends one
// consumption of a link the capture mint answers.
var renderedSetupRows = []renderedRow{
	{id: "setup/boots", consumptions: 1},
	{id: "setup/non-admin", consumptions: 1},
}

// renderedSetupCaptures are the page's own capture-matrix states, which
// web/scripts/rendered/setup.ts arranges. Each renders at every capture
// width in both schemes.
var renderedSetupCaptures []renderedCaptureState
