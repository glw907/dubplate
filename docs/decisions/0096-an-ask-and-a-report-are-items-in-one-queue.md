# 96. An ask and a report are items in one queue

## Status

Accepted

## Context

A member asks an admin about an album MusicBrainz can't match, and reports a problem with an admitted one. Geoff ruled
that asking stops the hold's clock. The options are a column on `submissions` beside a reports table, one item table,
and the streamer design's custody states. The plainest option is the column.

## Decision

`queue_items`, owned by `internal/queue`, holds each ask and report: its kind, who opened it, the submission or album
it names, a note, and, once closed, its outcome, who decided, and their answer. Go validates the kinds. An item stores
no library, since its submission or album has one. An asked upload sits in state `asked`, which no sweep expires. Only
a decision, its uploader's cancel, or the loss of its staged files ends the wait.

## Consequences

A new kind is a value and its rules, and a library's owner can decide without a new table. Holding it costs the quota
and staged bytes an unanswered ask keeps. Undoing it means a migration that drops the table. `TestDecisionQueueSchema`
and `TestAskStopsTheHold` hold it.
