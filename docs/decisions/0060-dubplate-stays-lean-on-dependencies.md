# 60. dubplate stays lean on outside dependencies

## Status

Accepted

## Context

Geoff ruled on 2026-11-29: "In general, we want to keep dubplate lean and avoid external
dependencies where possible, especially where a good Go library exists." An outside program must be
installed and pinned wherever dubplate runs, and the 0.9 client runs on macOS and Windows
(BACKLOG #94). Today only `internal/backup` runs one, rclone.

The options are a Go library, an outside program, and code of dubplate's own, and Geoff weighed the
first two. The plainest option is an outside program, as Navidrome and Jellyfin call ffmpeg.

## Decision

A new dependency needs a job the standard library and a little of dubplate's own code can't do
well. A Go library is preferred, and an outside program is taken only where no good Go library does
the job. Non-test code imports `os/exec` only under `internal/harness/` and `tools/`, and in a
package a spec names with its program and the Go libraries it weighed.

## Consequences

Holding it costs code where a program would be quicker. Undoing it means a
pinned program on every platform for each job it takes. `TestOutsideProgramsStayInTheirPackages` in
`internal/archtest/exec_test.go` holds the list.
