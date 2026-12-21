# 90. A play is a scrobble kept for the store's life

## Status

Accepted

## Context

The streamer design records a play on `scrobble` with `submission=true` and builds play counts and
recent and most played lists over play history. Record 0072 forbids a stored counter that a sum can replace, so a
pruned history changes every count. Record 0087's `served` meters bytes. The options are plays pruned after a
window, plays kept, and a counter beside a pruned history. The plainest option is plays kept.

## Decision

`internal/plays` owns `plays`: one row for each song of a `scrobble` with `submission=true`, naming the
member, the app password, and the play's time, never pruned. A stream or a download is never a play. `now_playing`
holds one row for each app password, replaced by each `scrobble` with `submission=false`, and `getNowPlaying`
answers a member only their own rows whose song has not run out since the report.

## Consequences

Holding it costs about 20 MB for each 100,000 plays, by a probe. Undoing it means a record that
names a window, which changes every count. `TestScrobble`, `TestNowPlaying`, and `TestPlayCounts` hold it.
