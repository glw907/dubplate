//go:build rendered

package main

// renderedPicturesRows are the picture rows of an upload's row, which
// web/scripts/rendered/pictures.ts reports. None exists until the pages
// that show pictures land.
var renderedPicturesRows []renderedRow

// renderedPicturesCaptures are the page's own capture-matrix states, which
// web/scripts/rendered/pictures.ts arranges. Each renders at every capture
// width in both schemes.
var renderedPicturesCaptures []renderedCaptureState
