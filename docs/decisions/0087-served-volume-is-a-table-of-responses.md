# 87. Served volume is a table of responses

## Status

Accepted

## Context

The meter must survive a restart and must not read the event table that `queue` adds. Record 0072 forbids a stored
counter that a sum can replace. The plainest option is one row for each response, summed when read.

## Decision

`internal/volume` owns `served`, one row a response with its member, credential or share, track, bytes, and time,
and `volume_notices`. Totals are sums over 24 hours; rows older than 8 days are pruned.

## Consequences

One write a response. The admin view reads sums and never a track. An album's zip is one response, so its row names
the album in place of a track, and the album's tracks count as served. Holding it costs eight days of rows and one
write at the end of each audio answer. Undoing it means a new record that names another store for the meter.
