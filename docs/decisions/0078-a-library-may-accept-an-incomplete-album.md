# 78. A library may accept an incomplete album

## Status

Accepted

## Context

Geoff, 2026-12-14: people may own only part of an album, and the library should take it and show
the tracks that are missing; an admin controls whether this library does. Options: never (record
0031); always; a setting. The plainest option is never. This record supersedes record 0031.

## Decision

The album stays the verdict unit. `DUBPLATE_INTAKE_ACCEPT_INCOMPLETE`, off by default and set
from the web, lets an uploaded album with tracks missing pass the gate and match the release it is
part of. A folder-admit run never admits one: the operator fixes the files on disk. A track that
fails the gate still rejects the whole album, with the setting on or off. Missing tracks are
listed from the matched release and are never track rows. Separate tracks keep a verdict each.

## Consequences

Holding it costs a second acceptance rule beside the matcher's. Undoing it means refusing albums
already admitted with gaps. `TestProbeIncomplete` and `TestCheckAlbum_Incomplete` hold it.
