# 42. Older stores keep two retired spellings

## Status

Accepted

## Context

Work `wire-contract` respelled stored values and renamed two columns (records 0040 and 0041), and a
store or restore intent from before it must still load. This record and records 0040 and 0041
supersede record 0017.

The options are refusing an older spelling and reading it, and the work chose to read it. The
plainest option is refusing it.

## Decision

Migration 0007 rewrites every stored value and renames the two columns. Two retired spellings can
still be read. A restore-intent record written before 0007 may read `reconcile-pending`, and the
decoder accepts it. A store below 0007 holds the settings source `env-seed`, and the store reads it
as `env_seed`, so serve, `check`, and `doctor` judge an older store's settings before its
migration runs.

## Consequences

Holding it costs two readers of retired spellings. Undoing it strands an older store.
`TestDecodeIntent_Fixtures` in `internal/store/intent_test.go` and `TestScanRows_RespellsEnvSeed`
in `internal/settings/facts_test.go` hold the two.
