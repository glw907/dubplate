# 59. Migrations run on an in-house runner

## Status

Accepted

## Context

An older binary must refuse a store that a newer one migrated. goose's `Provider.Up` on a newer
database returns no error (`docs/specs/2026-09-23-rung-6-ops-seam-store.md:977`).

The options are goose, golang-migrate, and a runner of dubplate's own, and the rung 6 spec weighed
all three. The plainest option is goose, the most-imported Go migration tool.

## Decision

Migrations are numbered `.sql` files in `internal/store/migrations/`, embedded and run by
`internal/store/migrate.go`. Each runs in its own transaction. A ledger row holds each file's SHA-256,
and a store ahead of the binary is refused. `PRAGMA application_id` marks a dubplate store. A file
whose first line is `-- dubplate:foreign-keys-off` runs with foreign keys off. A shipped migration
file is never edited, because every store's ledger holds its checksum.

## Consequences

Holding it costs owning the runner and its tests. Undoing it means translating the ledger on every
store. `TestMigrate_LedgerRefusals` in `internal/store/migrate_test.go` holds the ledger.
