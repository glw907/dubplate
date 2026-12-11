# 62. Pictures are content-addressed files under the state directory

## Status

Accepted

## Context

Covers and photos need bytes on disk, a backup, and a restore. Record 0032 puts the server's state
under `/var/lib/dubplate`. The plainest option is blobs in the store, which the backup already
carries, but at about 350 KB a picture every backup run would send every picture again. A folder
under the library root breaks record 0032 and needs a skip in every walker of that root.

## Decision

A picture is `/var/lib/dubplate/pictures/<2 hex>/<sha256>.jpg`, written through
`internal/atomicfile`, with a row in `pictures`. `internal/pictures` owns the picture tables (record
0033). `deploy.sh` creates the leaf, the serve unit is granted it, and serve refuses to start
where the leaf is missing and it can't create one. The backup gains a step for the leaf and the restore copies it back, because a picture a
member uploaded can't be fetched again.

## Consequences

Holding it costs the leaf in `deploy.sh` and the serve unit, and a backup and restore step. Undoing
it means moving each file and rewriting no row, since rows name hashes. `scripts/check-state-dir.sh`
holds the leaf.
