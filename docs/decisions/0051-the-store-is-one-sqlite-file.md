# 51. The store is one SQLite file with one writer

## Status

Accepted

## Context

The server runs on one box for one group, and record 0052 builds it with no C toolchain. The store
landed with rung 6 (`docs/specs/2026-09-23-rung-6-ops-seam-store.md`).

The options are PostgreSQL beside the server, SQLite through `mattn/go-sqlite3`, and SQLite through
the pure-Go `modernc.org/sqlite`. The rung 6 spec declined `mattn/go-sqlite3` for its cgo and weighed
no other engine. The plainest option is `mattn/go-sqlite3`, the most-used Go driver.

## Decision

The store is one SQLite file in the `db/` directory of `/var/lib/dubplate/store/`, opened through
`modernc.org/sqlite`. Writes go through one connection in WAL mode with `_txlock=immediate`, and
reads use a separate `query_only` pool. An flock(2) on `store.lock` serializes access across
processes, and the leases in `leases/` tell a live job's owner from a dead one.

## Consequences

Holding it costs write throughput: every write waits on one connection. Undoing it means porting
every query and migration to a new engine and moving every store's data.
`TestOpenWrite_LockHeldExclusively` in `internal/store/open_test.go` and
`TestInstanceLeaseHeld_DeadOwner` in `internal/store/lease_test.go` hold the lock and the leases.
Review holds the driver.
