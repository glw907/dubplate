# 72. The catalog is one layer of tables that one package owns

## Status

Accepted

## Context

The streamer design describes a catalog and a projector that derives the tables music apps read.
The options are two layers with a rebuildable projection, and one layer of album, track, and artist
tables. The plainest option is one layer.

## Decision

`internal/catalog` owns `collections`, `albums`, `tracks`, the artist tables, and the admission
journal. Those rows are the albums, songs, and artists every reader sees, and no table copies them.
Every id a member's row or a music app can hold is minted once on one of those rows. Each change is
one catalog function that takes the caller's transaction, and a derived table such as a search index
is updated inside it. The package defines no projector, subscriber list, or event table. A member's
charged bytes are a sum over track rows, so no counter is stored.

## Consequences

Holding it costs a join where a projection would be a lookup. Undoing it means minting a second set
of ids that stars and playlists would have to follow. `TestTablesAreWrittenOnlyByTheirOwner` holds
the owner, and the admission facts test holds the rows.
