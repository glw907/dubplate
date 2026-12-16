# 75. A collection holds one album for a release and one for a set of audio

## Status

Accepted

## Context

Geoff ruled on 2026-11-20 that a different rip of an album already held is refused. The options are
to refuse, to replace the tracks, and to keep both. The plainest option is to keep both.

## Decision

`albums` carries two unique indexes within a collection: the MusicBrainz release, for an album that
has one, and the album key over the tracks' audio. Admission's transaction is where they decide, so
of two uploads in flight one is admitted and the other ends `rejected` as already in this library.
The probe and the gate make the same check earlier, to tell the member sooner. A fuller upload of a
release already held is refused too, until `queue`'s replace decision.

## Consequences

Holding it costs a refusal for a better rip. Undoing it means a merge rule for stars and playlists.
`TestAdmitTwins` shows the index made the refusal.
