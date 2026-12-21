# 91. A removed member's rows stay, hidden from the others

## Status

Accepted

## Context

Removal tombstones the member's row, and a re-add reactivates the same id. A removed member's share
stops serving and keeps its row. No ruling covers playlists, stars, ratings, the queue, plays, notes, or
editors. The options are deleting those rows at removal and keeping them. The plainest option, and the one a
later commit undoes most cheaply, is keeping them.

## Decision

Removal deletes no member-state row. While a member is removed, the playlists they own, the notes
they wrote, their now-playing rows, and the editor rows that name them are left out of every answer to another
member, and a re-add shows them again. Their stars, ratings, queue, and plays answer only them.

## Consequences

Holding it costs a tombstone join on each read of another member's rows. Undoing it means a removal
step that deletes the rows, which a re-add cannot bring back. `TestRemovedMemberState` and `TestAlbumInfo` hold it.
