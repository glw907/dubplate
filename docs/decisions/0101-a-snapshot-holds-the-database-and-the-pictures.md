# 101. A snapshot holds the database and the pictures

## Status

Accepted

## Context

Geoff ruled on 2026-11-29 that 0.8 leaves backups to the operator. A host that copies a live SQLite file can catch it
mid-write, so the plainest option is a nightly stop. Record 0062
says an uploaded picture can't be fetched again. Records 0083 and 0093 say no backup holds `auth/app-passwords.key`.

## Decision

`dubplate-server snapshot --to DIR` writes `dubplate.db` and `pictures/` while the server runs. The database is a
verified `VACUUM INTO` copy, renamed into place after the pictures are copied, so a run that dies leaves the earlier
snapshot whole. A damaged or missing picture never stops the run, which names it, keeps any earlier copy, and
exits 1. The snapshot leaves out the music, the lossy copies (record 0084), the transliteration table, the source
tokens, and the `auth` folder. DIR holds only an earlier snapshot, and never lies in the state directory or the
library.

## Consequences

Holding it costs one command. After a restore on a new box, app
passwords are made again and share links leave their owner's list. Undoing it means deleting the command; the
operator's stop-and-copy still works. `TestSnapshotTo`, `TestCopyTo`, and `TestSnapshotCmd` hold it.
