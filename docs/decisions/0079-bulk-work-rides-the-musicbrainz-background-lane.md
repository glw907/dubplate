# 79. Bulk work rides the MusicBrainz background lane

## Status

Accepted

## Context

Record 0067 gave the client a background lane for artist links only. A folder-admit run's probes
are foreground, so they compete with a member's at the pacer, and the worker's queue ranks a run's
albums beside a member's by age alone. Options: bound the run by how many albums it stages; a third
lane; the existing background lane. The plainest option is the staging bound alone. This record
supersedes record 0067.

## Decision

The background lane serves each artist's `url-rels` lookup and every request of a folder-admit
run's probe. It keeps record 0067's share: a background request goes when no foreground caller
waits, or after four foreground turns, and it waits outside the client's timeout, bounded only by
its context. The worker's queue also takes a member's submission ahead of a run's at the check, the
probe, and admission, then orders by age.

## Consequences

Holding it costs a slower run while members upload. Undoing it is cheap. `TestBackgroundYields`
holds the share and `TestMembersGoFirst` the order.
