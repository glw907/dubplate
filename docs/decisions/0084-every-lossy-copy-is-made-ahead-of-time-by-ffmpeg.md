# 84. Every lossy copy is made ahead of time by ffmpeg

## Status

Accepted

## Context

Geoff ruled on 2026-11-29 and 2026-11-30 for Opus first and MP3 as the fallback, made ahead because "space is
cheap", with ffmpeg allowed as an outside program. No Go library encodes both well. The plainest option is ffmpeg
under record 0060.

## Decision

`internal/copies` runs ffmpeg once per track to write Ogg Opus at 128, 96, and 64 kbps and MP3 CBR at 256, 192, and
128 kbps, each to a temporary path then renamed in. Copies are keyed by the track's audio key, carry no tags, live in
the state directory's `copies` leaf, and are in no backup. One goroutine runs one ffmpeg at a time over every track
without copies, at start and every 5 minutes. A copy is served whole, with ranges. This replaces the streamer spec's
live path.

## Consequences

Holding it costs about double the library's disk, and ffmpeg on the host, which household-it's role installs at
`launch`. Undoing it means a new record that names another way to serve a lossy stream.
