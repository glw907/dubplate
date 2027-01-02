# 104. Genres live in the library

## Status

Accepted

## Context

An album takes genres and styles from a list an admin keeps, and the list changes: names are
added, renamed, merged, moved, and removed. The options are to write each album's genres into its
files' tags, to keep them in tags and a table, and to keep them in the library's tables alone. The
plainest option is the first: `tracks.genre` already reads a tag.

## Decision

An album's genres are rows in `album_genres`, which the catalog owns and answers music apps from. A
file's genre tag stays as the uploader left it, and is only a source for the fill. No change to the
list writes to a music file. The fill never changes genres a member set by hand. An admin's rename,
merge, move, or removal does.

`genres`, `genre_names`, and `album_genres` are keyed by integer ids, an exception to record 0034:
the migration ships the list, so a shipped genre has one id in every store.

## Consequences

Holding it costs a second source of genres: a file opened outside dubplate shows its old tag.
Undoing it means rewriting every file's tags. `TestGenreChangesWriteNoFile` holds the rule.
