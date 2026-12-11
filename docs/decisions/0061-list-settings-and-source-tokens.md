# 61. A list setting holds an ordered closed set, and a source's token is a file the server owns

## Status

Accepted

## Context

The picture walk reads which sources are on and their order, and an admin changes both from the
web. Discogs and Spotify also need a secret token, and Geoff ruled on 2026-12-10 against outside
tools such as age. The plainest option is a free string setting for each order and a token kept as
one more setting.

## Decision

`config.Setting` gains `KindList`: a comma-joined list whose `Values` is its closed set. A name
outside the set or a name given twice is refused, the empty list is valid, and order is kept. A
source's token is no setting. It is a 0600 file under the state directory that the server writes
only after the service accepts it, set from the admin page behind a fresh sign-in, and kept out
of the store and every backup.

## Consequences

Holding it costs a fifth kind for every reader of kinds, and a file outside the store's audit.
Undoing it means free strings a typo breaks silently, and tokens a backup would carry.
