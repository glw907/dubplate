# 65. Entered names are what a client supplied

## Status

Accepted

## Context

Every row of a member's uploads needs a title, and no column holds one before the unlisted route
writes `entered_artist` and `entered_album` (`0006_intake.sql`). The options are new display columns
with a migration, names read from the staged files on each request, and the existing `entered_*`
columns. The plainest option is new display columns with a migration.

## Decision

`create_submission` takes `entered_artist`, `entered_album`, and `entered_year` on every route, and
the unlisted route requires the first two. The probe fills an empty one from the files' tags and
stores the release's names in `match_candidate`. A reader shows the release's names when
`mb_release_id` is set and the entered ones otherwise. The catalog reads entered names only for a
submission with no release.

## Consequences

Holding it costs that rule in the catalog's spec. Undoing it means a migration that copies two
columns. `TestSubmissionNames` holds the precedence.
