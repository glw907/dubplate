//go:build rendered

package main

// renderedUploadRows are the upload page's rendered rows, which
// web/scripts/rendered/upload.ts reports. A row that signs in spends
// one consumption of a link the capture mint answers.
var renderedUploadRows = []renderedRow{
	{id: "upload/boots", consumptions: 1},
	{id: "upload/signed-out"},
	{id: "upload/source-required", consumptions: 1},
	{id: "upload/create", consumptions: 1},
	{id: "upload/create-unlisted", consumptions: 1},
	{id: "upload/create-tracks", consumptions: 1},
	{id: "upload/choice-group", consumptions: 1},
	{id: "upload/prefill-from-tags", consumptions: 1},
	{id: "upload/ios-choose-from-files", consumptions: 1},
	{id: "upload/accept-list", consumptions: 1},
	{id: "upload/file-input-present", consumptions: 1},
	{id: "upload/no-collection-picker", consumptions: 1},
	{id: "upload/drop-states", consumptions: 1},
	{id: "upload/refused-manifest", consumptions: 1},
	{id: "upload/name-error", consumptions: 1},
	{id: "upload/remove-focus", consumptions: 1},
	{id: "upload/limit-keeps-album", consumptions: 1},
	{id: "upload/track-name-rule", consumptions: 1},
	{id: "upload/store-link-rule", consumptions: 1},
	{id: "upload/sends-an-album", consumptions: 1},
	// The admin signs in twice, to raise the member's limit and to put it back.
	{id: "upload/session-cap", consumptions: 3},
	{id: "upload/dropped-response", consumptions: 1},
	{id: "upload/lost-201", consumptions: 1},
	{id: "upload/resume-after-reload", consumptions: 1},
	{id: "upload/mismatch", consumptions: 1},
	{id: "upload/cancel", consumptions: 1},
	{id: "upload/unnamed-paused", consumptions: 1},
	{id: "upload/signed-out-recovers", consumptions: 1},
	// One context with motion and one without.
	{id: "upload/reduced-motion", consumptions: 2},
}

// renderedUploadCaptures are the page's own capture-matrix states, which
// web/scripts/rendered/upload.ts arranges. Each renders at every capture
// width in both schemes, and each is a scene of the uploader mockup.
var renderedUploadCaptures = []renderedCaptureState{
	{id: "upload-first-visit", consumptions: 1},
	{id: "upload-drag-over", consumptions: 1},
	{id: "upload-wrong-files", consumptions: 1},
	{id: "upload-before-upload", consumptions: 1},
	{id: "upload-unlisted", consumptions: 1},
	{id: "upload-tracks", consumptions: 1},
	{id: "upload-batch-sending", consumptions: 1},
	{id: "upload-trouble", consumptions: 1},
	{id: "upload-resume", consumptions: 1},
	{id: "upload-signed-out", consumptions: 1},
}
