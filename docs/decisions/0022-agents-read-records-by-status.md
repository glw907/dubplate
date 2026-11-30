# 22. Agents read records by status

## Status

Accepted

## Context

Agents build most of the code, and an agent needs to know which rules bind it and which are
history. This record and records 0021, 0023, and 0024 supersede record 0001.

The options are reading every record, a field naming the code each record covers, and a read by
title. The pattern weighed the last two. The plainest option is reading every record.

## Decision

An agent treats an accepted record as binding, a proposed one as context, and a superseded or
deprecated one as history.

Before editing, an agent lists `docs/decisions/` and reads each accepted record whose title touches
the work. A rule lives in one record, and `CLAUDE.md` and the `dubplate-build` skill point at it by
number instead of restating it.

## Consequences

Holding it costs a title that names each decision. Undoing it means restating rules in
`CLAUDE.md`. Review holds it.
