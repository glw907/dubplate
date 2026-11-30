# 25. Exemplary Go

## Status

Accepted

## Context

Geoff set the bar on 2026-09-02, when the greenfield build began (commit `cb3a5df`): the code is
part of the product, and a correct but awkward implementation misses the bar the way an unclean UI
does. This record supersedes record 0002.

The options are correct code, a linter floor, and a bar review holds above it. Geoff weighed the
first and last. The plainest option is correct code.

## Decision

dubplate's Go meets the bar of idiomatic, architecturally beautiful Go: standard-library style and
clean architecture, never mere correctness. Every Go change under `cmd/`, `internal/`, and `tools/`
is held to it.

A reviewer may return `fix` on code that works but is awkward, and every dispatch that reviews Go
names this bar as an acceptance dimension.

## Consequences

Holding it costs review rounds on working code. Undoing it is cheap, and the code it let in would
stay. golangci-lint (`.golangci.yml`) holds the floor, with dupl, gocognit, forbidigo, and the
`deadcode -test` leg of `scripts/check.sh` above it. The functions over the complexity bar when
gocognit was adopted were named exclusions in `.golangci.yml`, and that list only shrinks.
