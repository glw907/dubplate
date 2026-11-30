# 43. One doctor row contract

## Status

Accepted

## Context

Record 0035 put each health check in the package that knows its fact. The rows still came back to
`cmd/dubplate-server` in nine shapes, and the command translated each (work `server-boundaries`,
`docs/specs/2026-11-23-architecture-cleanup.md`). This record and records 0044 to 0046 supersede
record 0018.

The options are a shape for each package and one row type, and the work weighed both. The plainest
option is a shape for each package.

## Decision

Every health check reports `[]doctor.Row` from `internal/doctor`. A row carries its name, its
status text, and whether it fails the run. The package that renders a row names it, and
`cmd/dubplate-server` concatenates the rows in report order and prints them.

## Consequences

Holding it costs a package import of `internal/doctor`, a leaf. Undoing it means the command
translating shapes again. A new health check adds one `DoctorRows` function in its package's
`doctor.go` and one argument to the command's `slices.Concat`. Its tests live with it, against
literal `doctor.Row` values. Review holds it.
