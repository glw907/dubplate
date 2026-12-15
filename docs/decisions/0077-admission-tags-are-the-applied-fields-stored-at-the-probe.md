# 77. Admission's tags are the applied fields stored at the probe

## Status

Accepted

## Context

The matcher computes no applied field, and the stored match kept only names. Options: fetch the
release again at admission; store the raw response; store the applied fields the probe already
holds. The plainest option is to fetch again, which the intake code's comment planned.

## Decision

`internal/engine/musicbrainz` turns a release into the fields beets applies, for every track of the
release, and the probe stores them in `match_candidate` for an accepted album. Admission reads them
and sends MusicBrainz nothing. The corpus's `expected.applied_fields` is the oracle for the 53 tag
keys a release owns; admission clears one the release leaves empty and keeps the file's other ten.

## Consequences

Holding it costs a larger stored match. Undoing it means a request per album at admission and a
release that can change between the probe and the tags. `TestAppliedFieldsAgreeWithCorpus` holds
it.
