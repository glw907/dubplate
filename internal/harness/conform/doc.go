// Package conform is the conformance harness's tier 0: the typed decoder for
// corpus/analysis/components.json and the runner that replays every
// committed row against the Go matcher's own primitives
// (internal/engine/matcher).
//
// It lives on the harness side of the wall, not the engine's, because
// what it does here is read a harness artifact (a corpus table) and
// drive engine primitives to grade them against it. That is the
// harness -> engine direction the pass's first architectural invariant
// requires: internal/engine never imports internal/harness (see
// TestEngineNeverImportsHarness in arch_test.go, and
// internal/engine/matcher's own doc comment). Putting a conformance
// runner inside the package it grades would invert that dependency for
// a test-only convenience, and the runner would still need to import
// analysis and cassette types the engine has no reason to know about.
//
// Nothing here writes corpus/ or any other harness package; it only
// reads corpus/analysis/components.json, corpus/manifest.json, and
// corpus/cases, all read-only.
//
// Case replay: case.go replays every committed case
// through the matcher's own public entry point
// (internal/engine/autotag.Album) against a stub built from that case's
// log, and grades the run against the case's derived record, field by
// field, under the grading policy the four ledgers in corpus/analysis
// give that case. It grades the request SET as well as the record: a
// run that leaves a logged request unissued took a different flow than
// pinned beets took, which no miss count can see.
//
// The runner reports a pending divergence and never writes one.
// Nothing here writes corpus/: a gate that edits the corpus is not a
// gate, because the expectation would become a function of the run.
// The failure message carries what a human needs to rule instead.
package conform
