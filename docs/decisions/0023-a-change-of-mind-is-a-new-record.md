# 23. A change of mind is a new record

## Status

Accepted

## Context

A rule edited in place loses the reason it once held. This record and records 0021, 0022, and 0024
supersede record 0001.

The options are editing a record in place and superseding it. Nygard's format supersedes, and
editing in place is hindsight. The plainest option is editing in place.

## Decision

A change of mind is a new record that supersedes the old one. The old record's text is never
edited; only its status line changes. A record that governs particular packages or paths names
them in its decision, and its context cites where the rule came from.

## Consequences

Holding it costs a new record for each change, and a record for each part when a split is needed.
Undoing it means losing each rule's history. `scripts/check-records.sh` fails a successor not in
the folder.
