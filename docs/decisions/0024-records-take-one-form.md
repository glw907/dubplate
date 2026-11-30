# 24. Records take one form

## Status

Accepted

## Context

building-from-specs `references/repo-files.md` "Decision records" asks each record for its options,
the plainest of them, the pick, its costs, and its check (`docs/specs/2026-11-29-records-plan.md`).
This record and records 0021 to 0023 supersede record 0001.

The options are free prose under the four headings and the form, checked by the gate. The plainest
option is free prose, as Nygard wrote.

## Decision

An accepted or proposed record names its options under `## Context`, says which ones its source
weighed, and names `The plainest option`. Its `## Decision` states the pick as the rule an agent
follows. Its `## Consequences` says what `Holding it costs`, what `Undoing it` means, and which
check holds it.

A record holds at most 200 words. A decision too long for one record splits into as many records as
it needs, each titled for its part, and the old record reads `Superseded by A and B`, or
`Superseded by A, B, and C`.

## Consequences

Holding it costs splits. Undoing it is cheap. `scripts/check-records.sh` checks the status, form,
and word limit of each record, and that each record it cites is accepted.
