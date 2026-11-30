# 21. Each binding decision is a record

## Status

Accepted

## Context

dubplate's rules lived in `CLAUDE.md` prose, where a rule and a later change to it sat side by side.
The lean project pattern (`lean-project-pattern/specs/2026-11-23-lean-project-pattern.md` in
`glw907/initiatives`, approved by Geoff on 2026-11-23) adopts Michael Nygard's decision records.
This record, with records 0022 to 0024, supersedes record 0001.

The options are prose rules and Nygard's records. The pattern took records as mainstream practice,
and prose is hindsight. The plainest option is prose in `CLAUDE.md`, which every session loads.

## Decision

Each binding decision is one record in `docs/decisions/`, numbered from 0001, with a title and the
sections `## Status`, `## Context`, `## Decision`, and `## Consequences`, and no other field.

The status is one of `Proposed`, `Accepted`, `Deprecated`, or `Superseded by NNNN`, where NNNN
names a record in the folder.

## Consequences

Holding it costs a file for each rule. Undoing it means folding every record back into prose.
`scripts/check-records.sh` checks each status.
