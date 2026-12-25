# 93. A share's link is derived from its id under the server's key

## Status

Accepted

## Context

`0020_shares.sql` stores a share's token beside its lookup, so a copy of the store yields every working
link (#401). OpenSubsonic requires `getShares` to answer each `url`. The options are the token stored, no
link to list, a sealed token, and a token derived under a key outside the store. The plainest option is
the last, under record 0083's key, which no backup holds.

## Decision

A share's token is the first 16 bytes of HMAC-SHA256 over its id, under a subkey of record 0083's key
labeled `dubplate share link v1`. `shares` keeps the token's SHA-256 as `lookup` and no token. `getShares` derives
each link again, and leaves out a share whose derived token no longer matches its lookup.

## Consequences

The store file alone yields no link; a copy of the whole state directory still does, since it holds
the key. A replaced key ends the listing of every share, and each old link
serves until it expires. Holding it costs one HMAC a listed share. Undoing it means a migration that
stores tokens again. `TestShareToken` and `TestShareLinkDerived` hold it.
