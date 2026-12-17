# 67. The MusicBrainz client has a background lane

## Status

Superseded by 0079

## Context

MusicBrainz allows one request a second, and a member's match must not wait behind photo lookups.
The class limiter was deleted as more than one server needs. The options are one shared lane, a
second client, which would double the rate, and a background lane. The plainest option is one
shared lane, which would let a compilation's lookups sit ahead of a member's match.

## Decision

A background lookup goes ahead when no foreground caller waits, or when four foreground turns have
passed since the last background one. It waits for that before its request starts, outside the
client's timeout, bounded only by its context. Under steady intake the lane keeps one turn in five:
eight workers' 104 seconds of probe requests stretch to 130, which with a 31-second backoff run
stays under the 180-second deadline. The lane serves only each artist's `url-rels` lookup, whose
links are stored on the first read, so the picker spends no allowance.

## Consequences

Holding it costs a few counters in the client. Undoing it is cheap. `TestBackgroundYields` holds
the share on a fake clock.
