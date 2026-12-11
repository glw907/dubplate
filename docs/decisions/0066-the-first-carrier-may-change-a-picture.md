# 66. The first accepted upload to carry an artist or a release may change its picture

## Status

Accepted

## Context

Geoff ruled that the member who brought an artist in may change its photo, and that an admin may
change any. The options are any member, admins only, and the first carrier. The plainest option is
admins only.

## Decision

`artist_photos` and `covers` record the submission and member that first carried each MusicBrainz
artist id and release id, in the order submissions reached `accepted`. That member and every admin
may change the picture. An unlisted album's cover and artists are keyed by their submission, so its
uploader holds the right and no row is shared by name: two members who enter one artist name get
two rows. A row with no member, such as one the catalog's folder-admit writes, is changed by admins
only. The actor comes from the session alone.

## Consequences

Holding it costs the fill running in accepted order, and an unlisted artist gets one photo for each
upload. Undoing it is a change to one check. `TestFirstCarrierIsRecorded` holds the rows, and
`TestUploadPictureRefusesWithoutTheRight` holds the check where a `main` first reaches it.
