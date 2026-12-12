# 69. The library keeps the first picture found, one for everyone, and tries a failed source again

## Status

Accepted

## Context

Geoff picked Jellyfin's model. The options are fetching every source's picture and choosing later,
Navidrome's fixed order with no picker, and Jellyfin's ordered fetchers with a live picker. The
plainest option is Navidrome's fixed order.

## Decision

When an album reaches `accepted`, the walk tries the enabled sources in the admin's order and keeps
the first picture, through ids MusicBrainz links and never a name search. One photo for each artist
and one cover for each release serve every member. A source that failed is not a source with no
image: a walk that kept nothing and met a failure runs again at 1, 5, and 30 minutes, 2 and 12
hours, then daily, eight tries, and a `none` or `fallback` row runs again when the admin's order or
switches change. The picker searches live and keeps only the picture picked.

## Consequences

Holding it costs a wrong first hit until someone changes it. Undoing it means a per-member table
(forward hook 26). `TestWalkKeepsTheFirst` and `TestWalkRetriesAFailure` hold it.
