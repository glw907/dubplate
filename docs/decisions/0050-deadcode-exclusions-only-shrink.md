# 50. The deadcode exclusions only shrink

## Status

Accepted

## Context

The `deadcode` leg once only warned. Geoff asked on 2026-11-23 for it to fail (BACKLOG #185). This record and records 0047 to 0049 supersede record 0019.

The options are a warning and a failing leg, and Geoff weighed both. The plainest option is a
warning.

## Decision

The `deadcode` leg counts only a `main` as a caller, and it fails. Each function it finds that
`scripts/deadcode-exclusions.txt` does not list fails the gate, so a new export that only tests
reach cannot land. The file lists today's findings, one per line, as a package path and a function
name, so moving a function within its package changes no line. The file only shrinks: a listed line
that matches no finding also fails the gate, and the change that removes or wires the function
deletes its line. A change never adds a line; a function that must stay unreachable from a main is
a reason for a new record.

## Consequences

Holding it costs wiring or deleting each listed function. Undoing it is cheap. The `deadcode` leg
of `scripts/check.sh` holds it.
