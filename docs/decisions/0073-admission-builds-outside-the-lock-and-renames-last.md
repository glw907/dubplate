# 73. Admission builds outside the lock and renames last, inside the transaction

## Status

Accepted

## Context

Geoff's first requirement for the catalog: "Nothing lost or left half-written". The options are rows
then rename; rename then rows in a second transaction; and a journal entry, then the rename as the
last act of the transaction that writes the rows. The plainest option is rename then rows.

## Decision

Admission copies and tags into a build directory in staging with no lock held, records a journal
entry, then in one transaction writes the rows and renames the directory into the library with
`renameat2` and `RENAME_NOREPLACE`. One upload is one directory and one rename. The server admits
one submission at a time and finishes an open journal entry before anything else. No write
transaction spans a copy or a MusicBrainz request.

## Consequences

Holding it costs the write lock for one rename and two directory syncs. Undoing it means a second
answer to every crash. `TestAdmissionInterrupted` stops admission at four points, restarted and left
running, and the recovery task records the lock's hold time.
