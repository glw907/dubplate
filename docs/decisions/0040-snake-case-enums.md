# 40. Snake_case enums

## Status

Accepted

## Context

The server spelled its enum values two ways, kebab-case (`bad-extension`, `env-seed`) and
snake_case (`next_step`, `not_sensitive`), and a TypeScript client had to quote the kebab keys
(`docs/research/2026-11-23-architecture-read.md`). This record and records 0041 and
0042 supersede record 0017.

The options are kebab-case and snake_case, and work `wire-contract` weighed both. The plainest
option is kebab-case, the spelling most codes had.

## Decision

Every enum value the server sends on the wire or writes to the store is lowercase snake_case, such
as `bad_extension`, `check_unfinished`, `env_seed`, and `rclone_exit_7`. A value built from an
outside name lowercases it, so a signal code is `rclone_signal_kill`.

These are not enum values and keep their spelling: route names and URL paths, file names, token and
record versions, setting keys, command-line flags, and the identity source selector `magic-link`,
which is a setting's value an operator types.

## Consequences

Holding it costs a translation where an outside name has dashes. Undoing it means a migration of
every stored value. `TestEveryReasonCarriesItsFields` in `internal/reject/reject_test.go` fails on
a reject code that is not snake_case, and the settings table's `CHECK` refuses a source outside
`env_seed` and `admin`. Review holds the rest of the rule.
