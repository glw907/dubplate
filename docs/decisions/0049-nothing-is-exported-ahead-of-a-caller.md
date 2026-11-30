# 49. Nothing is exported ahead of a caller

## Status

Accepted

## Context

Code exported ahead of its caller reads as justified in the diff that added it and as dead weight
in the package (Geoff, 2026-09-07). This record and records 0047, 0048, and 0050 supersede record
0019.

The options are counting a test as a caller and counting only production code, and Geoff weighed
both. The plainest option is counting a test, as `deadcode -test` does.

## Decision

Nothing is exported ahead of a caller, and a caller is production code. Every new export names its
production caller in the task that adds it.

## Consequences

Holding it costs a production caller before each export. Undoing it lets test-only exports
accumulate. The `deadcode -test` leg of `scripts/check.sh` holds the floor: it fails when no code or
test reaches a function. Record 0050 holds the rest.
