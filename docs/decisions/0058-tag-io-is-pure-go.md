# 58. Tag I/O is pure Go

## Status

Accepted

## Context

Tag I/O needed a license path and a build without C. Geoff ruled option (b) of the rung 8 license
question (`docs/specs/2026-09-07-streamer-2-0-design.md:1107`).

The options are taglib through wazero, the `metaflac` command, and pure-Go readers and writers under
permissive licenses. The streamer spec weighed taglib and did not weigh `metaflac`. The plainest option
is taglib, the most-used tag library.

## Decision

`internal/engine/tagio` reads and writes FLAC tags in Go, and the upload gate decodes FLAC with
`mewkiz/flac`. A new format gets its own Go reader and writer under a permissive license. The
package doc lists each deliberate divergence from `mediafile`.

## Consequences

Holding it costs owning and fuzzing each format's code. Undoing it shifts every tag golden. The
fuzz workflow runs `FuzzParseBounded` on each change to `internal/engine/tagio`.
