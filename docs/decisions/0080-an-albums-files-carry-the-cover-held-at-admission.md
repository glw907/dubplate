# 80. An album's files carry the cover the library held at admission

## Status

Accepted

## Context

Hook 25 asks that the library's cover be in the files members download. The walk that finds a cover
runs after `accepted`, and a member may change a cover later. The options are to never embed, to
embed at admission, and to rewrite the files on every change. The plainest option is never.

## Decision

Admission embeds the cover the library holds for the album in each file and writes `cover.jpg`. The
one admitter never waits for a walk: it passes over an album whose first walk has not ended, for at
most 2 minutes from `accepted`, and takes the next one ready. The album row stores the hash of the
picture in its files, a fact about the files. A later change of cover
leaves the files as they are until the retag path rewrites them.

## Consequences

Holding it costs up to 2 minutes before an album is admitted, and an album with no cover by then has
none in its files until #333. Undoing it means retagging every file. `TestAdmitEmbedsTheCover` holds
it.
