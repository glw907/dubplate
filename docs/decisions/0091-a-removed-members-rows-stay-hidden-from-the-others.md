# 91. A removed member's rows stay, hidden from the others

## Status

Accepted

## Context

Removal tombstones the member's row, and a re-add reactivates the same id. The options are deleting
every member-state row at removal, keeping every one, and keeping the member's own rows while
deleting the grants others made them. The plainest option is keeping every row. Geoff chose the
third on 2026-12-20.

## Decision

Removal deletes no row the member owns: their stars, ratings, plays, queue, playlists, and notes
stay. While a member is removed, the playlists they own, the notes they wrote, and their now-playing
rows are left out of every answer to another member, and a re-add shows them again. Their stars,
ratings, queue, and plays answer only them. Removal deletes the editor rows that name them on other
members' playlists, since a grant someone else made never revives, so an owner adds them back.

## Consequences

Holding it costs a tombstone join on each read of another member's rows, and one delete at removal.
Undoing it means a record that names another rule for removal; a re-add cannot bring back a deleted
editor row. `TestRemovedMemberState` and `TestAlbumInfo` hold it.
