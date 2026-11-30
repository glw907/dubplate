# 47. Forward hooks are built by their first consumer

## Status

Accepted

## Context

Geoff ruled on 2026-09-07, re-keyed the version on 2026-09-25, re-planned it on 2026-10-05, and
refined it on 2026-09-12: a forward hook is built by the task that first consumes it. A store schema
built without 0.8 in view is rework. This record and records 0048 to 0050 supersede record 0019.

The options are building ahead and building each hook with its first consumer, and Geoff weighed
both. The plainest option is building ahead.

## Decision

Every spec weighs its surface against the streamer spec's forward-hooks list and states, per task,
whether the task lands a hook or is neutral. A newly found hook joins that list. The list's numbers
are stable: a retired hook stays in place, marked retired. A hook is named in the spec of the task
that first consumes it and built there. No 0.8 feature is built early.

## Consequences

Holding it costs a line per task in every spec. Undoing it means rework where a hook was missed.
The streamer spec, `docs/specs/2026-09-07-streamer-2-0-design.md`, holds the list. Review holds it.
