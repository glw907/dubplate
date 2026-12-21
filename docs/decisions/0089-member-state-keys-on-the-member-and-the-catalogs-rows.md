# 89. Member state keys on the member and the catalog's rows

## Status

Accepted

## Context

Each member-state row names a member and a song, album, or artist. Record 0072 mints every
catalog id once. Folder ids come from a counter a restore rolls back
(#407). The options are ids of each table's own on the wire, the catalog's ids, and for a playlist a counter or a
random id. The plainest option is a random 16-byte id on every new row, with the catalog's ids in its references.

## Decision

Each new table keys on `users.id` and on `tracks.id`, `albums.id`, or `artists.id`, each catalog
reference with `ON DELETE CASCADE`. A playlist's id is an `id.ID` minted at create, and its 32 hex characters are its
wire id. `internal/stars`, `internal/plays`, `internal/playlist`, `internal/playqueue`, and `internal/notes` each own
their area's tables. A handler reads the member's id from `subsonic.Member`, and adds the member's own fields
(`starred`, `userRating`, `playCount`, `played`) to a catalog answer from each owner's batch read; no catalog read
joins a member table.

## Consequences

Holding it costs one batch read per answer. Undoing it means rekeying every member row. `TestMemberStateSchema` and `TestTablesAreWrittenOnlyByTheirOwner` hold
it.
