# 36. The clock reaches packages as Now

## Status

Accepted

## Context

A package that reads the clock itself can't be tested at a chosen time, and its tests sleep or
race. The rule landed with work `structure-keys` (commit `8e92787`, 2026-11-20). This record
supersedes record 0014.

The options are `time.Now` in place, a clock interface, and a `Now` function, and no source weighed
them. The plainest option is `time.Now` in place.

## Decision

The time reaches a package as a `Now` function in its configuration. No package under `internal`
reads the clock, apart from the test harness under `internal/harness`. A timeout is a deadline on
the request's context.

## Consequences

Holding it costs a `Now` field in each package that tells time. Undoing it is cheap, and the tests
would sleep again. forbidigo in `.golangci.yml` fails a call to `time.Now`, `time.Since`, or
`time.Until` outside a test file, `cmd/`, `tools/`, and `internal/harness/`.
