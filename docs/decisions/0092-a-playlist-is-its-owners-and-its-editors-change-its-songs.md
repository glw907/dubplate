# 92. A playlist is its owner's, and its editors change its songs

## Status

Accepted

## Context

The streamer design gives a playlist an owner, a public flag, members named to edit it, and deltas
applied to the stored order. OpenSubsonic has no editor verb and no version parameter, and a playlist may hold a song
another member cannot see. The settled page gives editors the songs and the owner the rest. The options are a playlist its owner alone edits, and an owner with
editors. The plainest option is the first.

## Decision

A playlist answers its owner, its editors, and, when public, every member. Editors change its songs
through `updatePlaylist` and `createPlaylist` with `playlistId`; its owner also renames it, sets its comment and
public flag, deletes it, and replaces its editor list in one write. Each delta applies in one transaction to the
order the caller sees, and a song the caller cannot see is left out of the answer and keeps its place. `changed` is
the playlist's version.

## Consequences

Holding it costs a visibility read for each entry. Undoing it means a record that names another
sharing rule. `TestPlaylistVisibility`, `TestPlaylistEdits`, and `TestPlaylistOps` hold it.
