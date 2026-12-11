//go:build rendered

package main

// renderedCoversRows are the "Covers and photos" page's rendered rows,
// which web/scripts/rendered/covers.ts reports. A row that signs in
// spends one consumption of a link the capture mint answers.
var renderedCoversRows = []renderedRow{
	{id: "covers/boots", consumptions: 1},
	{id: "covers/non-admin", consumptions: 1},
}
