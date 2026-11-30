# 44. Table facts are read by their owner

## Status

Accepted

## Context

The store inspection read the settings, the roster, the music volume, and the last backup run,
which are tables other packages own (record 0033). This record and records 0043, 0045, and 0046
supersede record 0018.

The options are the store reading every table and each owner reading its own, and work
`server-boundaries` weighed both. The plainest option is the store reading every table.

## Decision

A fact that lives in a table is read by the package that owns the table, through a `store.Reader`
it hands to the one `store.Inspect` call. The store package reports only its own facts.

## Consequences

Holding it costs a reader in each owning package. Undoing it means the store knowing every table's
rules. Review holds it.
