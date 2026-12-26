# 97. The admitter repairs an admitted album in place

## Status

Accepted

## Context

An admin changes an album's release or library, and its files follow a changed cover. Member state
cascades off the catalog's rows (record 0089), so deleting and re-adding them erases stars and plays. The options are
editing the files where they lie, a second worker, and the admitter. The plainest option is editing them in place.

## Decision

`album_repairs`, owned by `internal/catalog`, journals each repair. Once a pass has tried every waiting album, the
admitter builds the new directory in staging, holding no lock, and opens the entry. One transaction then updates the
rows, keeping every id, and last renames the old directory out and the new one in, syncing both parents after each. An album has one unfinished repair, and the next pass
first finishes or undoes an open entry. One that can't be settled is logged and holds up no admission.

## Consequences

Every star, play, and note survives. Holding it costs a repair its place behind each waiting admission, and disk for a
second copy while it builds. Undoing it means a second writer to the library. `TestRepairKeepsMemberState` and
`TestRepairRecovery` hold it.
