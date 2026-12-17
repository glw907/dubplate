# 74. Every album enters through the running server

## Status

Accepted

## Context

Ruling 10 of 2026-09-02 expected a lease for each album and imports in a second process. Geoff ruled
"Server only" on 2026-11-20. The options are to admit in the command's process under leases, or to
hand the server submissions. The plainest option is the command admitting by itself.

## Decision

Only `serve` admits an album and only `serve` calls MusicBrainz. Folder-admit copies an album's files
into staging, writes one submission, and waits; it never changes the folder it reads. The album row
names the member the admin gives, and the picture rows carry none (record 0066). It refuses to start
unless a server holds the `intake` lease. No lease per album exists.

## Consequences

Holding it costs a running server for every import. Undoing it means leases and a shared request
budget across processes. `TestFolderAdmitTwice` and `TestFolderAdmitNeedsTheServer` hold it.
