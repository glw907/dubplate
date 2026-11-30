# 19. Build for 0.8, with a failing deadcode leg

## Status

Superseded by 0047, 0048, 0049, and 0050

## Context

Record 0003 holds the build-for-0.8 rule. Its consequences left the `deadcode` leg of
`scripts/check.sh` a warning behind `CHECK_EXPORTED_UNUSED`, so a new export that only tests reach
landed with a printed warning and nothing stopped it. Geoff asked on 2026-11-23 for the leg to fail,
with today's findings listed as named exclusions that only shrink (BACKLOG #185, task 10 of
`docs/specs/2026-11-23-architecture-cleanup.md`). The decision itself is unchanged, and this record
carries it word for word.

## Decision

Every spec weighs its surface against the streamer spec's forward-hooks list and states, per task,
whether the task lands a hook or is neutral. A newly found hook joins that list. The list's numbers
are stable: a retired hook stays in place, marked retired. A hook is named in the spec of the task
that first consumes it and built there. No 0.8 feature is built early.

The same spec carries a prior-art list: the OpenSubsonic specification, Navidrome and gonic (for
behavior only, under the GPL), taglib via wazero, modernc sqlite, goose, mewkiz/flac, Picard's tag
tables, and chromaprint. A spec names the entries it consulted and adopts or declines each with a
reason, so no task rebuilds what a license-compatible library already does well. An adoption is
judged on license, code quality against record 0002, maintenance (release cadence, open-issue age,
bus factor), and adoption (importers, who depends on it), with the evidence in the spec.

Nothing is exported ahead of a caller, and a caller is production code. Every new export names its
production caller in the task that adds it.

## Consequences

The `deadcode -test` leg of `scripts/check.sh` holds the floor: it fails when no code or test
reaches a function.

The `deadcode` leg counts only a `main` as a caller, and it fails. Each function it finds that
`scripts/deadcode-exclusions.txt` does not list fails the gate, so a new export that only tests
reach cannot land. The file lists today's findings, one per line, as a package path and a function
name, so moving a function within its package changes no line. The file only shrinks: a listed line
that matches no finding also fails the gate, and the change that removes or wires the function
deletes its line. A change never adds a line; a function that must stay unreachable from a main is
a reason for a new record.
