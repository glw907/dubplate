# Research: the decision queue

Evidence for `docs/specs/2026-12-21-decision-queue.md`. Code is read at master `476198ea` merged with the
settled mockup (`docs/research/2026-12-21-decision-queue-mockup/`, `mockup`), on 2026-12-21.

## Code read

| Fact | Where |
| --- | --- |
| A pushed-back, unchecked, or unmatched upload waits on its member; retry and cancel leave each, and the sweep expires each past the hold | `heldStates`, `internal/intake/submission.go:301`; `expireHeld`, `sweep.go:113-145` |
| The hold restarts whenever a held submission's `updated_at` moves: `expireHeldSince` compares `updated_at` with the cutoff under the write | `sweep.go:134-145`; `move` stamps `updated_at`, `submission.go:424` |
| `submissions.state` carries no CHECK, and `appendEvent` closes the vocabulary in Go | `0006_intake.sql:9-10`; `submission.go:436-447` |
| Cleanup and the startup pass list the states that keep staged bytes; a new waiting state must join both or its bytes go | `cleanup.go:170-178`; `startup.go:80-90` |
| `requested_release_id` exists on `submissions`, and the probe scores only that release when it is set, for any submission, accepting when the release pairs whole | `0015_origin.sql:12-13`; `limitsFor`, `probe.go:282-295`; `probe.go:189-226`; `pairsWhole`, `probe.go:267-269` |
| `pairsWhole` holds exactly when no file and no release track is left over, so with equal counts the assignment pairs every file | `probe.go:264-269`; `onlyTracksMissing`'s note that the assignment pairs every file while tracks remain, `probe.go:243-246` |
| A release id is found in a pasted string by `extractReleaseID`, beets' substring pattern, and folder-admit checks a bare id with `^[0-9a-f]{8}-...$` | `internal/engine/musicbrainz/client.go:58-63,210-219`; `cmd/dubplate-server/folderadmit.go:42-44` |
| `AlbumForID` fetches a release by id and returns `ErrNotFound` or `ErrUnavailable` | `client.go:67-73,322` |
| `routeUnlisted` moves a pushed-back album to the unlisted collection under typed names and accepts it unless `accept` finds a twin | `submission.go:338-369` |
| A twin album is refused by album key in the target collection through `catalog.AlbumHeld` | `accept.go:27-43`; `internal/catalog/duplicate.go:20` |
| intake already mails every live admin through `cfg.Admins` and `cfg.Send`, after the write and outside it | `mailStalled`, `sweep.go:197-224`; `intake.go:48-52` |
| `auth.PublicOrigin` is the address members reach the server at, and `servewire.go` already reads it | `internal/auth/config.go:471-473`; `servewire.go:100,187,206` |
| Admission copies each extra to `ExtraPath(rel)`, the member's path made portable, numbering a clash and never taking `cover.jpg` | `admit.go:595-599,746-775`; `internal/catalog/layout.go:134-149` |
| Every file that is not audio by extension is an extra | `IsAudio`, `internal/intake/gate/policy.go:65-74`; `roleOf`, `submission.go:286-295` |
| `extras_dropped` is the separate-tracks warning, and its Friendly text says so | `internal/reject/reject.go:151-153`; `verdict.go:63-70` |
| The admission journal is one table with at most one open row, finished first at start | `0012_catalog.sql:90-120`; `internal/catalog/journal.go`; record 0073 |
| No production code updates an album or track row today | `grep -rn 'UPDATE albums\|UPDATE tracks' --include=*.go internal cmd \| grep -v _test` prints nothing |
| The search index is written by `AFTER INSERT` triggers only, on the stated rule that admission never renames a row | `0018_search.sql:16-34` |
| Member state cascades off `tracks`, `albums`, and `artists` | `0021_member_state.sql`, each catalog reference `ON DELETE CASCADE` |
| `built_path` is absolute | `0012_catalog.sql:122-127` |
| Lossy copies key on the audio key and carry no tags, so a retag or a new cover keeps them | `internal/copies/path.go` package comment; `encode.go:100` maps no metadata |
| A cover row keys on the release or, for an album with none, the unlisted submission | `0008_pictures.sql:13-35`; `AdmissionCover`, `internal/pictures/cover.go:19-37` |
| The fill gives an accepted album its cover row from `intake.AcceptedAlbum`, reading files in staging | `internal/pictures/fill.go:53-160`; `internal/intake/accepted.go` |
| An `ops.Error` carries a Code, Reason, Detail, and Rejects, and no other field | `internal/ops/errors.go` |
| Every Detail constant must have an `API_DETAILS` line in `deck.ts`, and copy modules import nothing | `web/scripts/gates/deck-coverage.ts`, check 1b; `grep -n '^import' web/src/lib/copy/*.ts` prints nothing |
| The re-authentication gate lives in `internal/ops/admin` and answers `reauthentication_required` | `internal/ops/admin/admin.go:81-105` |
| One `opshttp.NewMount` call | `cmd/dubplate-server/servewire.go:177` |
| `check-records.sh` accepts `Superseded by NNNN` as a status line | `scripts/check-records.sh:55`; precedent `docs/decisions/0002-exemplary-go.md:5` |
| The probe's deadline is 180 seconds | `servewire.go:450` |

## Probes

Each was run in this worktree on 2026-12-21.

| Command | Output |
| --- | --- |
| `bash scripts/check-records.sh` | `check-records.sh: 92 records checked, 0 problems.` |
| `go test ./internal/queue/ -run '^TestQueueItems$' -v` | `stat .../internal/queue: directory not found`, `FAIL ./internal/queue [setup failed]` |
| `go test ./internal/store/ -run '^TestDecisionQueueSchema$' -v`; the same for `./internal/intake/ -run '^TestAskAdmin$'` | `ok ... [no tests to run]` each |
| `copycheck '^nav_(report\|settle\|count_item\|count_button)$'` | `copycheck: error: ERR_MODULE_NOT_FOUND` |
| `detailcheck` | `detailcheck: 10 of 10 differ: not_a_release_link no_such_release release_weak release_held musicbrainz_unreachable not_waiting album_busy needs_release album_gone already_reported` |
| `copycheck` on each task's pattern as the spec writes it, with a scratch `queue.ts` built from `copy.js` at `76f15635` | `4`, `20`, `8`, `4`, `21`, `12`, `17`, `22`, and `18 keys match`; the nine patterns cover 126 keys and no key twice |
| The same after `this track` becomes `the track` in the scratch `ask_because`, a change only the one-track sample shows | `copycheck: 1 of 21 differ: ask_because` |
| The same after changing one word of `nav_settle` | `copycheck: 1 of 4 differ: nav_settle` |
| `fails` over a scratch `## Proofs` with one failing mutation, one that panics, and one that passes; `fails` for a task with no listed mutation | `unproven:` for the second and third, then `1 of 3`; `error: no listed mutations for no-such-task` |
| `gated 158` (`fe-api`, whose `--merge` run passed on its head) | `ok` |
| `stylegrowth`; `cssgrowth`; `newfiles` with `B` at this branch's merge base | `style rules +0, inline styles +0`; `0`; nothing |
| `capdiff` over two folders that share one identical and one differing capture | the differing capture's name alone |
| `(cd web && node scripts/gates/single-home.ts)` | `single-home: passed, 11 rows over 103 files` |
| `(cd web && node scripts/gates/g1.ts)`; `(cd web && node scripts/gates/unlayered-count.ts)` | `g1: passed, read 107 file(s), no hardcoded color found.`; `unlayered-count: passed, 1 unlayered rule(s), matching the pinned list of 1.` |
| `grep -c 'aria-describedby' web/src/lib/components/ConfirmDialog.svelte` | `0` |
| `grep -rln 'OpGetMe' internal/ops` | nothing: member-state's `note-ops` adds `get_me` |
| `API_DETAILS`' readers: `grep -rn API_DETAILS web/src web/scripts` | `feedback.ts:70` looks a Detail up as a string, and `deck-coverage.ts`' `deckLeaves` fails a dictionary leaf that is not a string, so a Detail whose line takes arguments cannot be an `API_DETAILS` entry |
| The hold's floor | `internal/intake/config.go:206`, `Floor: "24h"` |
| `merged docs/specs/2026-12-19-member-state.md` | 13 `open:` lines, then `17 of 30 merged` |
| `merged docs/specs/2026-12-21-launch-hardening.md` | 9 `open:` lines, then `0 of 9 merged` |
| `ls web/src/lib/components/{Menu,ListRow,Thumb,Sleeve,EmptyState}.svelte web/src/lib/copy/memberstate.ts` | six `cannot access` lines: member-state's web lane adds them |
| `claude-show-merge --ask-only glw907/dubplate` | 46 globs; `internal/queue/**` is not among them |
| `check-backlog --due` | `BACKLOG.md:1288: #221 carries no date` |

### Moving an album between collections

`tracks` carries `FOREIGN KEY (album_id, collection_id) REFERENCES albums (id, collection_id)` (`0012_catalog.sql:58-82`),
with no `ON UPDATE`. On a scratch SQLite 3.55.0 store with foreign keys on, holding a collection pair, an album, a
track, and a star on the track:

```text
BEGIN; UPDATE albums SET collection_id=2 ...; UPDATE tracks SET collection_id=2 ...; COMMIT;
Error: FOREIGN KEY constraint failed
BEGIN; PRAGMA defer_foreign_keys=ON; UPDATE albums ...; UPDATE tracks ...; COMMIT;
albums|10|2   tracks|100|10|2   stars|1|100   (foreign_key_check prints nothing)
```

So a move's write defers its key checks to the commit, and the star survives, since no row is deleted.

## Searches behind the file list

| Search | Hits | Use |
| --- | --- | --- |
| `grep -rn heldStates --include=*.go internal cmd` | 7 | `submission.go` (3), `sweep.go` (2), `folder.go` (2): `asks` adds `asked` beside, never inside, the list, and `folder.go`'s run outcome treats it as not ended |
| `grep -rn 'statePushedBack' --include=*.go internal/intake` | 28 | the production hits are `cleanup.go:175`, `startup.go:89`, `folder.go:437`, `probe.go:206`, and `submission.go`; `asks` adds `asked` to the first two lists |
| `grep -rln ExtraPath --include=*.go internal cmd` | 3 | `layout.go`, `admit.go`, `layout_test.go`: `extras-layout` |
| `grep -rn 'opshttp\.NewMount(' --include=*.go internal cmd` | 1 | `servewire.go`: `queue-seams` |
| `grep -rn 'Submissions interface' --include=*.go internal/ops` | 1 | `internal/ops/submissions.go:218` |
| `grep -rln search_index --include=*.go --include=*.sql internal` | 2 | `0018_search.sql`, `catalog/search.go`: migration 0024 adds the update triggers |
| `grep -rn 'UPDATE albums\|UPDATE tracks' --include=*.go internal cmd` | 17 | every hit is a test fixture; repairs write the first production updates |
| `grep -rln 'pushed_back' web/src` | 5 | `api/submissions.ts`, `copy/upload.ts`, `NoMatch.svelte`, `UploadRow.svelte`, `status.ts`: `upload-ask` and `upload-release` |
| `grep -rn 'cfg.Admins\|cfg.Send' --include=*.go internal/intake` | 2 | `sweep.go`: `ask-mail` reuses the seam |
| `grep -rln 'AcceptedAlbum' --include=*.go internal` | 8 | `intake/accepted.go`, `pictures/fill.go`, `ops.go`, `search.go`, and tests: `release-repair` lists an album under a release repair beside the accepted ones |
| `gh pr diff 141 --name-only` (member-state's migration task) | 21 | a migration task adds `internal/store/testdata/fixtures/00NN_*.sql` and edits `olderstore_test.go`, `schema_test.go`, `inspect_test.go`, `open_test.go` |

## Minutes

`task-report --since 2026-12-16 --repo dubplate` on 2026-12-21: planned path median 85 and p90 90; actual median 87
and p90 150; CI wait median 66.6; 1,538.5 minutes of lock wait across 56 pull requests. Planning misses: file-list 46.6
per 100 merged pull requests, design-gap 27.6, mechanism 24.1. The spec plans each Go handler at 85 to 90 and each page
task at 80 to 90, the member-state page tasks' measure for six to eight scenes.

## Spend

`claude -p "/usage" --model haiku` on 2026-12-21: `Current week (all models): 45% used`, `Current week (Fable): 9%
used`, resetting Dec 25, 11 pm America/Anchorage. The 21 tasks at 1 to 2 points each need 21 to 42 points. The same read
warns that the workstation's sign-in ends between 2026-12-28 and 2026-12-31.

## The denials log

`~/.local/state/claude-denials.jsonl` holds the same 19 dubplate refusals since 2026-11-21 that member-state and
launch-hardening read: scripted rewrites of tracked files, `sed -i`, `git reset --hard`, `gh pr merge` in a task
session, and cross-worktree edits.

## Wire shapes

`queue-seams` documents each in `internal/ops/opshttp/openapi.yaml`; times are Unix microseconds and ids 32 hex.

| Operation | Privilege | Request | Answer |
| --- | --- | --- | --- |
| `ask_admin` | member | `submission`, `note` (optional) | `{}` |
| `name_release` | member | `submission`, `release` (a link or an id) | `{}` |
| `decide_ask` | admin | `submission`, `move` (`release`, `unlisted`, `back`, `reject`), with `release` for `release`; `artist`, `album`, `year` for `unlisted`; `note` for `back` and `reject` | `{}` |
| `list_waiting` | admin | none | `hold_days` (the hold rounded up to whole days), and `asks` and `reports`, each oldest first; an ask whose submission is `asked`: `submission`, `who`, `asked_at`, `note`, `artist`, `album`, `tracks`, the `entered` names, its pushed-back `closest`, and `dropped_by` after an admin's named release is dropped; a report: `report`, `who`, `reported_at`, `kind`, `album` (id, title, artist, cover), `track` (number, title) or none, `note` |
| `find_albums` | member | `q` | `albums`, at most 25: `id`, `title`, `artist`, `cover`, `year`, `tracks` (each `id`, `number`, `title`); for an admin also `collection`, `added_by`, `added_at`, `release` (the `rel` line), and `repair` (`done`, `total`) while one runs, and beside `albums` the two route collections' `route` and `name` |
| `report_problem` | member | `album`, `track` (optional), `kind` (`names`, `audio`, `cover`, `grouping`, `other`), `note` (optional) | `report` |
| `list_my_reports` | member | none | `reports`, newest first, at most 100: `report`, `kind`, `track`, `reported_at`, `album` (id, title, artist, cover), `outcome` (`open`, `answered`, `dismissed`), `by`, `closed_at`, `answer` |
| `answer_report` | admin | `report`, `note` | `{}` |
| `dismiss_report` | admin | `report`, `note` (optional) | `{}` |
| `change_release` | admin | `album`, `release`, `report` (optional) | `{}` |
| `move_album` | admin | `album`, `to` (`library` or `unlisted`), `report` (optional) | `{}` |
| `get_submission`, `list_submissions` | member | as today | each submission gains `expires_at` in a held state, `named_release` (the `rel` line) once a named release is checking or found, `named_dropped` after a named release is dropped, `ask` (`asked_at`, `note`, `outcome`, `by`, `answer`, `decided_at`), and `dropped_extras` (paths) |
| `get_me` | member | as today | gains `waiting`, for an admin only: the count of the asks and reports `list_waiting` shows them |

`rel` is the release's title, label, and year joined by commas, leaving out a part the release lacks, as the mockup's
scenes show (`Super Ape, Island Records, 1976`). `who` and `by` are display names, never a username or an address.

A fixed refusal carries one of ten Details. Three refusals carry a typed field the error answer gains, since their
strings take arguments: a track-count mismatch answers `invalid_request` with `tracks` (`release`, `upload`) and no
Detail, rendered as `err_no_match`; an item another admin decided answers `conflict` with `decided` (`by`, `outcome`)
and no Detail, rendered as `err_taken` and its `err_taken_*` line; an ask its uploader cancelled or whose files are gone
answers `conflict`, Detail `not_waiting`, with `closed` (`outcome`, `who`), rendered as `err_cancelled` or
`err_files_gone`.

| Detail | Code | copy.js key |
| --- | --- | --- |
| `not_a_release_link` | `invalid_request` | `err_not_link` |
| `no_such_release` | `invalid_request` | `err_no_release` |
| `release_weak` | `invalid_request` | `err_named_weak` |
| `release_held` | `conflict` | `err_twin` |
| `musicbrainz_unreachable` | `unavailable` | `err_mb_down` |
| `not_waiting` | `conflict` | `err_ask_gone` |
| `album_busy` | `conflict` | `err_busy_files` |
| `needs_release` | `invalid_request` | `err_move_release` |
| `album_gone` | `not_found` | `rp_err_gone` |
| `already_reported` | `conflict` | `rp_err_twice` |

## The email

For a fixture ask by Mara on `Lee “Scratch” Perry`, `Black Ark Dubplates, Vol. 2`, 11 tracks, note `My copy has a
bonus track.`, and link `https://music.example.org/waiting-on-you#ask-00112233445566778899aabbccddeeff`, `copy.js`
gives the subject `Black Ark Dubplates, Vol. 2 is waiting on you: Mara asked for help` and this body:

```text
Mara uploaded an album that MusicBrainz didn’t find, and asked an admin for help with it:

Lee “Scratch” Perry, Black Ark Dubplates, Vol. 2
11 tracks

Mara’s note: “My copy has a bonus track.”

It’s waiting on you here:

https://music.example.org/waiting-on-you#ask-00112233445566778899aabbccddeeff

Every admin gets this message. When one of you decides what happens to the album, it leaves the list for everyone.
```

With no note, the note line and the blank line after it are left out (call 11).

## Where copy.js's 196 keys live

| Home | Keys |
| --- | --- |
| Shipped modules, read from there: `deck.ts`, `upload.ts`, and member-state's `memberstate.ts` | 55: the 46 whose quoted string `web/src/lib/copy/*.ts` already exports, the 7 whose string member-state's `copy.js` holds (`nav_label`, `nav_albums`, `nav_playlists`, `nav_menu`, `find`, `em_from`, `rp_note`), `none_found` (`al_none_found`), and `up_intro_size` (`upload.ts` `INTRO`) |
| `deck.ts` `API_DETAILS`, one line a Detail, checked by `detailcheck` | 10 |
| The email in Go, pinned by `ask-mail`'s literal | `em_subject`, `em_body` |
| The mockup's stand-in mail client, never shipped | `em_to`, `em_from_label`, `em_subject_label` |
| `web/src/lib/copy/queue.ts` `QUEUE`, checked by `copycheck` per page task | 126, with `err_no_match`, `err_taken`, the five `err_taken_*` lines, `err_cancelled`, `err_files_gone`, `named_dropped`, and `ask_dropped` |

## Proposed records

### 100. Admission keeps pictures in an Artwork folder, rip logs, and booklets

`## Status` Proposed. Written by `extras-layout`. It supersedes 0081, whose status line reads `Superseded by 0100`.

`## Context` Record 0081 fixed the audio's layout and left a member's extras where they were sent, so `folder.jpg`,
`front.jpg`, and `cover.png` sit beside the `cover.jpg` admission writes, and some players prefer them (#373). The
options were reserving the cover names, one folder for every image, and a keep-list that drops the rest. The plainest
is reserving names. No production album exists yet, so moving extras later is the only cost that grows.

`## Decision` An album lands at `<album artist>/<album>/<track> <title>.flac` under its collection's root, with the
disc before the track on a multi-disc album, every component through the portable sanitizer, and two albums told apart
by a suffix from the second album's id. Every image a member sends, by extension `.jpg`, `.jpeg`, `.png`, `.gif`,
`.webp`, `.bmp`, `.tif`, or `.tiff`, lands under `Artwork/` at its path made portable. A rip log (`.log`) and a booklet
(`.pdf`) land at their path made portable. Admission drops every other extra, cue sheets included, and the upload's
answer names each dropped file.

`## Consequences` Only `cover.jpg` holds the album's top folder beside the music. A member who wants a dropped file
kept has no path. Undoing it is a new record and a rename of each admitted album's extras. `TestExtrasLayout` holds it.

### 101. The decision queue is one item table, and an ask stops the hold

`## Status` Proposed. Written by `queue-schema`.

`## Context` The frozen sources put intake decisions and member reports in one queue (streamer hook 16) under a custody
enum that predates record 0070. Geoff ruled on 2026-12-21 that only an album a member asks about reaches the admins,
that asking stops the hold's clock, and that members report problems with admitted albums. The options were a column
on `submissions` with a second table for reports, one item table for both, and the old enum. The plainest is the
column.

`## Decision` `queue_items`, owned by `internal/queue`, holds each ask and each report: its kind, the member, an ask's
submission or a report's album and optional track and kind, a note, when it opened, and when it closed with its
outcome, the admin, and the admin's note. An asked upload sits in state `asked`, which no sweep expires and only an
admin's move or its uploader's cancel leaves; an admin's named release closes its ask only once the probe takes it.
No custody enum is built.

`## Consequences` A third item kind is a new `kind` value. An asked upload keeps its reservation and staged bytes
until someone acts. Undoing it is a migration that drops the table and moves `asked` rows to `pushed_back`.
`TestDecisionQueueSchema` and `TestAskStopsTheHold` hold it.

### 102. A repair rewrites an admitted album through a journal in the one admitter

`## Status` Proposed. Written by `queue-schema`.

`## Context` An admin changes an admitted album's release, moves it between Library and Unlisted music, and the files
follow a changed cover (#188, #331, #333). Member state cascades off the catalog's rows (record 0089), so a repair that
deleted and re-added them would erase members' stars, plays, and notes. Record 0073 admits one album at a time and
finishes an open journal entry first. The options were rewriting in place under a lock, a second worker, and the
admitter running repairs from a journal. The plainest is in place.

`## Decision` `album_repairs`, owned by `internal/catalog`, journals each repair. The admitter takes a waiting repair
when no admission waits: it builds the album's new files in staging with no lock held, opens the entry, then in one
transaction updates the album's and tracks' rows in place, keeping every id, and renames the old directory out and the
new one in. One unfinished repair an album; an open entry is finished at start before anything else.

`## Consequences` Every member row survives a repair. A repair waits behind admissions. Undoing it means a second
writer to the library. `TestRepairKeepsMemberState` holds it.

Screened out, each a call in the spec: the named-release check (it reuses folder-admit's `requested_release_id`), one
email per ask, the 1,000-character note, the ten Details, the extension lists, `find_albums`' 25 results, and the
re-authentication gate on three moves.

## Backlog sweep

Scoped to `### queue` and the On touch items whose paths the spec's Files match.

| Item | Verdict and evidence |
| --- | --- |
| #188 | fold: `named-release` (the uploader) and `ask-decisions` (an admin); the admitted half is `release-repair` |
| #331 | fold: `album-moves` and `release-repair`; the catalog query is `find_albums` |
| #333 | fold: `repair-journal` |
| #373 | fold: `extras-layout`, by Geoff's ruling 5 |
| #371 | fold: `repair-journal` rebuilds `cover.jpg` from `albums.cover_hash`'s picture |
| #45, #50 | keep: lyrics and radio, and slice 8 |
| #357 | taken by member-state's `held-mark` |
| #359, #360, #361, #358, #372, #364, #365, #367, #354, #355, #211 to #215, #375 to #381, #137, #171 | keep: none changes with this work |
| #362, #363 | keep: each changes what a member sees beyond `mockup` |
| The mockup's other-lane findings: `Sleeve.svelte`'s 300 ms slide; member-state's hover rules with no `:focus-visible` sibling; `albums-too-long`'s error above the field; the night primary fill at 2.94:1 on a row panel | file at approval, each with its line in `mockup` `COMPOSITION.md` |
