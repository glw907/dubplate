# 20. Configuration has fixed homes in every package

## Status

Accepted

## Context

Ease of setup by a stranger is a primary product goal (commit `006f2d4`), so no code may assume one
group's site. The homes are ratified in
`docs/specs/2026-09-11-configuration-homes-design.md`. This record supersedes record 0010, whose
package list missed `internal/ops/admin` (#195).

The options are a hand-kept list of packages, a walk of the tree, and review alone. The plainest
option is review alone.

## Decision

No site-specific value, path, or identity default exists outside `internal/config`.

A setting is declared in `config.go` of the package that reads it and added to that package's
`Register` function. `internal/config` takes no new key declaration. `cmd/dubplate-server` gains
a call in `newProductionRegistry` only when a new package registers for the first time.

In every package under `internal/` except `config`, `settings`, and `ops/admin` (the settings write
path), only `config.go` and `doctor.go` import `internal/config`. Another file imports
`internal/settings` only to name `Reader` or `ReadError`.

A collection is a store row whose root the server allocates from its id, and no two roots nest.

## Consequences

Holding it costs a `config.go` in each package that reads a setting. Undoing it is cheap.
`TestConfigurationStaysInConfigFiles` in `internal/archtest/confighomes_test.go` walks the tree.
