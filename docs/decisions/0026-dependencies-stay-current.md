# 26. Dependencies stay current

## Status

Accepted

## Context

Geoff ruled on 2026-10-04 that dubplate releases with no dependency debt and uses what its
libraries offer (`docs/research/2026-10-04-dependency-sweep.md`). This record and record 0027
supersede record 0004.

The options are upgrading when a need arises, a bot's pull requests, and the newest version always.
Geoff weighed the last. The plainest option is upgrading when a need arises.

## Decision

Development runs on the newest production version of every library, tool, and pinned binary. A new
capability that replaces hand-rolled code is taken now or filed to the milestone that first leans
on it, and a workaround for an old version never outlives the bump that fixes it.

Minors and patches land without asking. A major waits for Geoff and is recorded with its unblock
condition. A spec that adopts a library names its newest version.

## Consequences

Holding it costs a sweep each milestone (record 0027). Undoing it means debt that grows with each
release. Review holds it.
