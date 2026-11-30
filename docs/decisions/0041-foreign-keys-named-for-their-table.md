# 41. Foreign keys are named for their table

## Status

Accepted

## Context

Foreign keys to `users` were named three ways: `user_id` in most tables, `owner` in `collections`,
and `uploader` in `submissions` (`docs/research/2026-11-23-architecture-read.md`). This record and
records 0040 and 0042 supersede record 0017.

The options are a name for the role and a name for the table, and work `wire-contract` weighed
both. The plainest option is a name for the role.

## Decision

A foreign key column is named for the table it references, in the singular with `_id`: a column
that references `users` is `user_id`.

## Consequences

Holding it costs the role a column name once showed. Undoing it means a migration that renames
columns. Review holds the foreign key names.
