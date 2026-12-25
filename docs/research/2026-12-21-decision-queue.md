# Research: the decision queue's server

Evidence for `docs/specs/2026-12-21-decision-queue.md`, read and run at master `536a7f7b` on 2026-12-25. `mockup` is
`docs/research/2026-12-24-library-mockup/`. The web tasks and their evidence are in
`docs/research/2026-12-25-decision-queue-web-tasks.md`.

## Code read

| Fact | Where |
| --- | --- |
| A pushed-back, unchecked, or unmatched upload waits on its member; retry and cancel leave each, and the sweep expires each past the hold | `heldStates`, `internal/intake/submission.go:301`; `expireHeld`, `sweep.go:113-129` |
| The hold restarts whenever a held submission's `updated_at` moves | `expireHeldSince`, `sweep.go:134-145`; `move` stamps `updated_at`, `submission.go:426` |
| `move` drops a submission's held tracks' tags on a terminal state, and releases held marks when an accepted submission ends (#175) | `submission.go:433-442`; `dropHeldTags`, `accept.go:108`; `releaseHeld`, `accept.go:127` |
| `submissions.state` carries no CHECK, and `appendEvent` closes the vocabulary in Go | `0006_intake.sql:9-10`; `submission.go:446-460` |
| Cleanup and the startup pass list the states that keep staged bytes, so a new waiting state must join both | `kept`, `cleanup.go:171-180`; `startup.go:75-90` |
| The probe scores only `requested_release_id` when it is set, for any submission, and accepts when the release pairs whole | `0015_origin.sql:12-13`; `limitsFor`, `probe.go:282-295`; `probe.go:189-226`; `pairsWhole`, `probe.go:267-269` |
| `pairsWhole` holds exactly when no file and no release track is left over, so with equal counts every file pairs | `probe.go:264-269`, and the comment above `onlyTracksMissing`, `probe.go:248` |
| A release id is found in a pasted string by `extractReleaseID`, a substring pattern, and folder-admit checks a bare id with a strict pattern | `internal/engine/musicbrainz/client.go:58-63,210-219`; `cmd/dubplate-server/folderadmit.go:42-44` |
| `AlbumForID` fetches a release by id and returns `ErrNotFound` or `ErrUnavailable` | `client.go:67-73,322` |
| `routeUnlisted` moves a pushed-back album to Unlisted music under typed names and accepts it unless `accept` finds a twin | `submission.go:340-369` |
| `catalog.AlbumHeld` reads the submission's own release and key, so checking a release before it is stored needs a read by release id | `internal/catalog/duplicate.go:20`; `accept.go:27-43` |
| intake mails every live admin through `cfg.Admins` and `cfg.Send`, outside any write | `mailStalled`, `sweep.go:197-224`; `intake.go:48-52` |
| `auth`'s `PublicOrigin` is the address members reach the server at, and `servewire.go` already reads it | `internal/auth/config.go:471-473`; `servewire.go:103,192,211` |
| Admission copies each extra to `ExtraPath(rel)`, numbering a clash and never taking `cover.jpg` | `admit.go:595-600,746`; `internal/catalog/layout.go:134-149` |
| Every file that is not audio by extension is an extra | `internal/intake/gate/policy.go:65-74`; `roleOf`, `submission.go:287-297` |
| `extras_dropped` is already a reject code, the separate-tracks warning, so the new field is `dropped_extras` | `internal/reject/reject.go:151-153`; `verdict.go:63-70` |
| The admission journal has at most one open row, finished first at start; `cleanBuilds` clears `admit/` in staging | `0012_catalog.sql:90-120`; `finishOpen`, `admit.go:163`; record 0073 |
| No production code updates an album or track row | the `UPDATE albums` search below |
| The search index is written by `AFTER INSERT` triggers only | `0018_search.sql:16-34` |
| Member state cascades off `tracks`, `albums`, and `artists` | `0021_member_state.sql`; record 0089 |
| `built_path` is absolute, and `tracks` carries `file_hash`, `size`, and `rel_path` | `0012_catalog.sql:58-82,122-127` |
| The cover an album's files carry is `albums.cover_hash` | `0014_cover_hash.sql` |
| Lossy copies key on the audio key and carry no tags, so a retag keeps them | `internal/copies/path.go`, package comment; `outputArgs`, `encode.go:103` |
| A cover row keys on the release or, for an album with none, the unlisted submission | `0008_pictures.sql:13-35`; `internal/pictures/cover.go:19-37` |
| The fill gives an accepted album its cover row from `intake.AcceptedAlbum`, reading files in staging | `internal/pictures/fill.go:53-160`; `internal/intake/accepted.go` |
| An `ops.Error` carries a Code, Reason, Detail, and Rejects, and no other field | `internal/ops/errors.go` |
| Every Detail constant needs an `API_DETAILS` line that is a plain string, so a refusal with arguments cannot be a Detail | `web/scripts/gates/deck-coverage.ts`, check 1b |
| The recent-sign-in check is `requireFresh`, unexported | `internal/ops/admin/admin.go:86-108` |
| `get_me` is `GetMe` in `notesops`, with its document test in `opshttp` | `internal/notes/notesops/notesops.go:38-44`; `opshttp/note_test.go:346` |
| One `opshttp.NewMount` call | `cmd/dubplate-server/servewire.go:182` |
| The probe's deadline is 180 seconds, and the hold's floor 24 hours | `servewire.go:455`; `internal/intake/config.go:206` |
| `check-records.sh` accepts `Superseded by NNNN` as a status line | `scripts/check-records.sh:55` |
| Go comments and `facts.go` cite record 0081's layout | `layout.go:76,83`; `layout_test.go:15`; `facts.go:29,30` |

| `list_submissions` answers `updated_at` and `route` and no admission time, library, or album id | `internal/ops/submissions.go:83-120` |
| `albums` keeps `submission_id` and `admitted_at` | `0012_catalog.sql:21-56` |
| `matcher.AlbumInfo` already carries a release's id, title, label, year, and country | `internal/engine/matcher/info.go:10-67` |
| The recent-sign-in window is 2 hours by default, from 5 minutes to 24 hours | `internal/ops/admin/config.go:17-36` |
| An open admission entry that cannot be finished stops every admission, and records no event | `admitPass`, `admit.go:75`; `finishOpen`, `admit.go:163`; #358 |

## Probes

| Command | Output |
| --- | --- |
| `bash scripts/check-records.sh` | `check-records.sh: 94 records checked, 0 problems.` |
| The same on a scratch copy holding records 0095 to 0097 below, with 0081 set to `Superseded by 0095` | `check-records.sh: 97 records checked, 0 problems.` |
| The same with 0096 and 0097 only, as `queue-schema` leaves it when it merges first | `check-records.sh: 96 records checked, 0 problems.` |
| `go test -run '^<name>$'` for each test the spec names in `internal/store`, `internal/catalog`, `internal/archtest`, `internal/intake`, `internal/ops/opshttp`, and `cmd/dubplate-server` | `ok ... [no tests to run]` each |
| The same in `internal/queue` and `internal/queue/queueops` | `directory not found`, `[setup failed]` |
| The same in `internal/notes/notesops` | `[no test files]` |
| `go test ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `go test ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` |
| `detailcheck`, below | `detailcheck: 10 of 10 differ: not_a_release_link no_such_release release_weak release_held musicbrainz_unreachable not_waiting album_busy needs_release album_gone already_reported` |
| `(cd web && node scripts/gates/deck-coverage.ts)` | `deck-coverage: passed, 506 value(s) from 7 copy module(s) checked, 130 src file(s) scanned for {@html}.` |
| `claude-show-merge --ask-only glw907/dubplate` | 40 globs; `internal/queue/**` is not among them |
| `check-backlog --due` | `BACKLOG.md:1375: #221 carries no date` |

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

## The Detail check

`queue-seams` runs this from the worktree root, in bash. It compares each new `API_DETAILS` line in `deck.ts` with the
string `mockup`'s `queue-copy.js` holds.

```bash
detailcheck() { (cd web && node --experimental-strip-types --no-warnings -e "
const fs=require('node:fs'),vm=require('node:vm');const ctx={};
vm.runInNewContext(fs.readFileSync('../docs/research/2026-12-24-library-mockup/queue-copy.js','utf8')+';globalThis.C=Q;',ctx);
const D={not_a_release_link:'err_not_link',no_such_release:'err_no_release',release_weak:'err_named_weak',release_held:'err_twin',musicbrainz_unreachable:'err_mb_down',not_waiting:'err_ask_gone',album_busy:'err_busy_files',needs_release:'err_move_release',album_gone:'rp_err_gone',already_reported:'rp_err_twice'};
import('./src/lib/copy/deck.ts').then(m=>{const M=m.API_DETAILS||{};const bad=Object.entries(D).filter(([d,k])=>typeof ctx.C[k]!=='string'||M[d]!==ctx.C[k]).map(([d])=>d);console.log(bad.length?'detailcheck: '+bad.length+' of 10 differ: '+bad.join(' '):'detailcheck: 10 details match')})
"); }
```

## The shipped web app

Read in `web/src/lib/api/submissions.ts`, which the upload page alone uses.

- `summaryOf` answers undefined for a state outside `STATES` (`:158-170`), and one undefined row fails the whole
  `list_submissions` answer. So one `asked` upload would blank its member's upload list, and `ask-mail` adds the state.
- `summaryOf`, `fileOf`, and `submissionOf` pick named fields, so every new field is ignored, and `eventOf` takes any
  string as an event's kind.
- Nothing shipped calls `ask_admin`, so no upload enters `asked` until the web spec, except by a hand-made call.

## Room for a library's owner

The newer design lets a library's owner, and not only an admin, approve music for that library, and gathers every
decision waiting on one person on one page. `collections.user_id`, `visibility`, and `intake_route` exist today, every
submission names its `collection_id`, and `ops.Privilege` knows only member and admin.

The schema and the operations can take that design by adding to it. These choices, each made now, are what would
otherwise have been undone:

| Choice | Without it |
| --- | --- |
| Columns are `decided_by` and `requested_by` | a rename once an owner decides |
| CHECKs are implications, and Go closes `kind` and `report_kind` | SQLite rebuilds the table for each new kind |
| `queue_items` stores no collection; it is read through the submission or the album | a stored one goes stale when `move_album` runs |
| `list_waiting` is a member operation, and it and `get_me`'s `waiting` mean what this caller may decide | an owner needs a second list, or a changed privilege on the first |
| `move_album` takes a `collection_id` | an enum of two libraries that owners' libraries do not fit |
| A move keeps the album's id | a contribution between libraries loses stars and history |

What the later spec adds: a check for each item that the caller owns its library, in place of the admin privilege on
the five deciding operations; an owner's approval as a new item kind; and its own list in `list_waiting`'s answer.

A library offered to someone (`#waiting?s=offer`) fits the same way, as a new kind of item or a list of its own.

## What the mockup's pages need

The states of `#waiting` and `#report`, and the `#add` states an admin's decision reaches, each with its task.

| State | What the server supplies | Task |
| --- | --- | --- |
| `#waiting` | `list_waiting`'s `asks` and `reports`, and `get_me`'s count; the page merges the two lists by time | `ask-decisions`, `reports` |
| `#waiting?s=open` | the email's link carries the submission's id | `ask-mail` |
| `#waiting?s=gone` | `settled` with `outcome` and `by`; at the moment of deciding, the refusal's `decided` | `ask-decisions` |
| `#waiting?s=closed` | `settled` with `cancelled` and `who`; at the moment of deciding, the refusal's `closed` | `ask-decisions` |
| `#waiting?s=dropped` | `dropped_by`; no track counts, which is the first question in the spec's "Waiting on Geoff" | `ask-decisions` |
| `#waiting?s=fresh` | `reauthentication_required` on three moves, which is the second question there | `queue-seams` and each move's task |
| `#waiting?s=stuck` | nothing, which is the third question there | "The stopped album's task", below |
| `#waiting?s=offer` | nothing; library ownership has no spec | none |
| `#waiting?s=none`, `?s=offline` | two empty lists; nothing | `ask-decisions` |
| The Fix dialog | `find_albums`' `release`, `collection`, `collections`, and `repair`; `change_release`; `move_album`, which `mockup` draws no control for | `reports`, `album-moves`, `release-repair` |
| `#report`, `?s=none` | `find_albums`, `report_problem`, `list_my_reports` | `reports` |
| `#report?a=<album id>` | `find_albums` by `album_id` | `reports` |
| `#add?s=nomatch` | `expires_at`, `name_release`, `ask_admin`, and the shipped `route_unlisted` | `asks`, `named-release` |
| `#add?s=asked` | `ask.asked_at`, `ask.note`, state `asked` | `asks` |
| `#add?s=back` | `ask.outcome`, `by`, `answer`, and `expires_at` | `ask-decisions` |
| `#add?s=named` | `named_release`, `named_dropped`, and the count refusal's `tracks` | `named-release` |
| `#add?s=refused` | the shipped reject codes; for an admin's rejection, `ask` | `ask-decisions` |
| `#add?s=history` | `added`, `dropped_extras`, `named_release`, and `ask` | `extras-layout`, `named-release`, `ask-decisions` |

## The stopped album's task

Not in the spec. If Geoff adds it, paste it as Task 12, with this row in the tasks table: `stopped-album`, tier ask,
Parent `reports`, Hold `repair-journal`, 90 minutes. It runs beside `release-repair`, so the longest path stays 630,
and the total becomes 1,065.

```markdown
### Task 12: `stopped-album`

Name: stopped-album
Tier: ask
Files: `internal/intake/stopped*.go`, `internal/intake/admit.go`, `internal/intake/admit*_test.go`, `internal/queue/waiting*.go`, `internal/queue/queueops/waiting*.go`, `internal/ops/repairs.go`, `internal/ops/opshttp/**`
Parent: reports
Hold: repair-journal

#358. When `finishOpen` can't finish an entry, it records one `admission_failed` event with reason `stopped_changed`,
`stopped_held`, or `stopped`, logs the cause, and mails every live admin once an event, outside any write.
`list_waiting` gains `stopped`: `submission_id`, `artist`, `album`, `who`, `library`, `stopped_at`, and `cause`
(`changed`, `held`, or `other`), read off the open entry, and `get_me`'s count includes it. `retry_stopped` pokes the
admitter. `drop_stopped` needs a recent sign-in. One transaction closes the entry refused, releases the reservation,
rejects the submission as `could_not_check`, and last renames the album's directory out of the library into staging,
where cleanup removes it. A crash before the commit leaves the entry open and the build in staging, so the next pass
builds again from the staged originals. Both answer `not_waiting` when the entry is no longer open.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Admins see the stop, once | `go test ./internal/intake/ -run '^TestStoppedAlbum$' -v` | none | `--- PASS`: a moved file changed on disk leaves the entry open, one event with reason `stopped_changed` after three passes, and one email to each live admin, its subject `Mile High stopped on its way into Wright Family` |
| 2 | The queue lists it | `go test ./internal/queue/queueops/ -run '^TestListStopped$' -v` | none | `--- PASS`: an admin's `stopped` holds the album with literal fields and `cause` `changed`; a member's is empty; a finished entry leaves it |
| 3 | An admin settles it | `go test ./internal/intake/ -run '^TestSettleStopped$' -v` | none | `--- PASS`: `retry_stopped` with the file put back admits the album; `drop_stopped` leaves no directory in the library, the submission `rejected`, and the next waiting album admitted; past the window it answers `reauthentication_required`; a member's call answers `forbidden`; a second call answers `not_waiting` |
| 4 | A crash mid-drop loses nothing | `go test ./internal/intake/ -run '^TestDropStoppedRecovery$' -v` | none | `--- PASS`: with the rename done and the commit lost, the next pass leaves one whole copy of the album and no open entry |
| 5 | The tests can fail | `## Proofs` | no pull request | `mail-each-pass` (`TestStoppedAlbum`), `entry-left-open` (`TestSettleStopped`), `rename-before-writes` (`TestDropStoppedRecovery`) |
```

## The tables

Migration `0024_decision_queue.sql` adds these. Ids are 16-byte blobs and times Unix microseconds, as in 0021.

`queue_items`, owned by `internal/queue`:

| Column | Rule |
| --- | --- |
| `id` | primary key |
| `kind` | not null; `ask` or `report`, closed in Go |
| `user_id` | not null, references `users`; who opened it |
| `submission_id` | references `submissions`, cascades; an ask has one |
| `named_by`, `named_at`, `named_dropped_at` | who named a release on an open ask and when, and when the probe dropped it |
| `album_id`, `track_id` | reference `albums` and `tracks`, cascade; a report has an album and may have a track |
| `report_kind` | `names`, `audio`, `cover`, `missing`, or `other`, closed in Go; a report has one |
| `note` | optional, at most 1,000 characters |
| `opened_at` | not null |
| `closed_at`, `outcome` | both or neither; an ask closes `release`, `unlisted`, `back`, `reject`, `cancelled`, or `gone`, and a report `answered` or `dismissed` |
| `decided_by` | references `users`; null for `cancelled` and `gone` |
| `answer` | optional, at most 1,000 characters |

Partial unique indexes allow one open ask a submission, and one open report a member, album, and `report_kind`.

`album_repairs`, owned by `internal/catalog`:

| Column | Rule |
| --- | --- |
| `id` | primary key |
| `album_id` | not null, references `albums`, cascades |
| `kind` | not null: `release`, `move`, or `cover` |
| `requested_by` | references `users`; null for `cover` |
| `report_id` | optional, references `queue_items`, set null on delete |
| `to_collection_id` | references `collections`; a `move` has one |
| `release_candidate` | JSON; a `release` has one: the release, its fields, and each track's pairing |
| `state` | not null: `waiting`, `building`, `open`, `done`, or `refused` |
| `from_dir`, `build_dir`, `final_dir` | set by `open`, each under `admission_moves`' relative-path CHECK |
| `files_total`, `files_done` | not null, default 0 |
| `requested_at`, `at` | not null; when it was asked for, and when its state last changed |

Partial unique indexes allow one unfinished repair (`waiting`, `building`, or `open`) an album, and one `open` row in all.

`submissions` gains `requested_release TEXT`, JSON holding the named release's `title`, `label`, `year`, and `country`;
its id is `requested_release_id`. `search_index` gains `AFTER UPDATE` triggers on an album's `title` and
`title_sort_key`, a track's, and an artist's `name` and `sort_key`, each replacing that row's entry.

## Searches behind the file list

| Search | Hits | Use |
| --- | --- | --- |
| `grep -rn heldStates --include=*.go internal cmd` | 7 | `submission.go:299,301,378`, `sweep.go:116,143`, `folder.go:391,435`: `asks` keeps `asked` out of the list and treats it in `folder.go`'s outcome as not ended |
| `grep -rn statePushedBack --include=*.go internal/intake` | 29 | in production `submission.go`, `cleanup.go:176`, `startup.go:90`, `folder.go:437`, and `probe.go:206`: `asks` adds `asked` to the cleanup and startup lists |
| `grep -rln ExtraPath --include=*.go internal cmd` | 3 | `layout.go`, `admit.go`, `layout_test.go`: `extras-layout` |
| `grep -rn 'opshttp\.NewMount(' --include=*.go internal cmd` | 1 | `servewire.go:182`: `queue-seams` |
| `grep -rn 'Submissions interface' --include=*.go internal/ops` | 1 | `internal/ops/submissions.go:218`: `queue-seams` |
| `grep -rln search_index --include=*.go --include=*.sql internal` | 5 | `catalog/search.go`, two search tests, `store/owners_test.go`, and `0018_search.sql`: `queue-schema` |
| `grep -rn 'UPDATE albums\|UPDATE tracks' --include=*.go internal cmd` | 17 | all in tests; repairs write the first production updates |
| `grep -rln pushed_back web/src` | 5 | `api/submissions.ts`, `copy/upload.ts`, and `upload/rows/status.ts` are `ask-mail`'s; the two components need no change for a row with no action |
| `grep -rn 'cfg.Admins\|cfg.Send' --include=*.go internal/intake` | 2 | `sweep.go:202,220`: `ask-mail` reuses the seam |
| `grep -rln AcceptedAlbum --include=*.go internal` | 8 | `release-repair` lists an album under a release repair beside the accepted ones |
| `grep -rln 'journeyStates\|1<<i' --include=*_test.go internal/intake` | 2 | `stateevent_test.go` and `limits_test.go`, whose literal total 1127 depends on each state's position: `asks` |

## Minutes

`task-report --since 2026-12-18 --repo dubplate`: 59 tasks planned a median of 85 minutes, 90 at the 90th percentile,
and took a median of 87, 140 at the 90th. CI wait had a median of 72.7 and a 90th percentile of 100.7; open to merge a
median of 101.8; and one fix round was the median. Planning misses for each 100 merged pull requests: file list 37.3,
design gap 22.4, mechanism 17.9, stale fact 16.4. Each task here plans 85 or 90.

On plan, seven tasks run one after another on the longest path, 630 minutes of building. CI and review come on top of
that.

## Spend

`claude -p "/usage" --model haiku`: 75 percent of the week's all-model limit and 18 percent of Fable's, resetting
Dec 25, 11 pm America/Anchorage. At 1 to 2 points a task, 11 tasks need 11 to 22. The same read warns that the
workstation's sign-in ends between 2026-12-28 and 2026-12-31.

## The denials log

`~/.local/state/claude-denials.jsonl` holds 16 dubplate refusals in the last 30 days: scripted rewrites of tracked files
by Python, a heredoc, `gofmt -r`, or `sed -i`; one `git reset --hard`; one `gh pr merge` in a task session; and a few
reads across worktrees.

## Wire shapes

`queue-seams` documents each in `internal/ops/opshttp/openapi.yaml`. Ids are 32 hex digits, and times are RFC 3339
strings, as every shipped answer has them. An optional count is left out at 0, as `track_count` is.

| Operation | Privilege | Request | Answer |
| --- | --- | --- | --- |
| `ask_admin` | member | `submission_id`, `note` (optional) | `{}` |
| `name_release` | member | `submission_id`, `release` (a link or an id) | `{}` |
| `decide_ask` | admin | `submission_id`, `move` (`release`, `unlisted`, `back`, `reject`), with `release` for `release`; `artist`, `album`, `year` for `unlisted`; `note` for `back` and `reject` | `{}` |
| `list_waiting` | member | `submission_id` (optional) | `hold_days` (the hold rounded up to whole days), and `asks` and `reports`, each oldest first and empty for a caller who decides nothing; an ask: `submission_id`, `who`, `asked_at`, `note`, `artist`, `album`, `track_count`, `entered_artist`, `entered_album`, `entered_year`, its pushed-back `closest`, and `dropped_by` after an admin's named release is dropped; a report: `report_id`, `who`, `reported_at`, `kind`, `album` (`album_id`, `title`, `artist`, `cover_hash`), `track` (`track_id`, `number`, `title`) or none, `note`; and `settled` when `submission_id` names an ask that no longer waits: `artist`, `album`, `outcome` (`release`, `unlisted`, `back`, `reject`, `cancelled`, `gone`), `by` for an admin's, and `who` for a cancel |
| `find_albums` | member | `q` or `album_id` | `albums`, at most 8: `album_id`, `title`, `artist`, `cover_hash`, `year`, `tracks` (each `track_id`, `number`, `title`); for an admin also `collection`, `added_by`, `added_at`, `release`, and `repair` (`done`, `total`) while one runs, and beside `albums` the two route `collections` (`collection_id`, `route`, `name`) |
| `report_problem` | member | `album_id`, `track_id` (optional), `kind` (`names`, `audio`, `cover`, `missing`, `other`), `note` (optional) | `report_id` |
| `list_my_reports` | member | none | `reports`, newest first, at most 100: `report_id`, `kind`, `track`, `reported_at`, `album` as above, `outcome` (`open`, `answered`, `dismissed`), `by`, `closed_at`, `answer` |
| `answer_report` | admin | `report_id`, `note` | `{}` |
| `dismiss_report` | admin | `report_id`, `note` (optional) | `{}` |
| `change_release` | admin | `album_id`, `release`, `report_id` (optional) | `{}` |
| `move_album` | admin | `album_id`, `collection_id`, `report_id` (optional) | `{}` |
| `get_submission`, `list_submissions` | member | as today | each submission gains `expires_at` in a held state, `named_release` once one is checking or found, `named_dropped` after a member's is dropped, `ask` (`asked_at`, `note`, `outcome`, `by`, `answer`, `decided_at`), `dropped_extras` (paths), and `added` (`added_at`, `library` with `collection_id` and `name`, and `album_id` except for separate tracks) once it is in the library. `extras-layout` documents the last two |
| `get_me` | member | as today | gains `waiting`, only for a caller who decides: the count of what `list_waiting` shows them |

`named_release` and `release` are `release_id`, `title`, `label`, `year`, and `country`, leaving out a part the release
lacks. `who` and `by` are display names, never a username or an address.

A fixed refusal carries one of ten Details. Three refusals carry a typed field instead, since their strings take
arguments:

- A track-count mismatch answers `invalid_request` with `tracks` (`release`, `upload`) and no Detail.
- An item another admin decided answers `conflict` with `decided` (`by`, `outcome`) and no Detail.
- An ask its uploader cancelled, or whose files are gone, answers `conflict`, Detail `not_waiting`, with `closed`
  (`outcome`, and `who` for a cancel).

Each Detail's line is the string under its key in `mockup`'s `queue-copy.js`, copied exactly:

| Detail | Code | Key | Line |
| --- | --- | --- | --- |
| `not_a_release_link` | `invalid_request` | `err_not_link` | That isn’t a MusicBrainz release address. Copy it from the release’s page. It starts with https://musicbrainz.org/release/. |
| `no_such_release` | `invalid_request` | `err_no_release` | MusicBrainz has no release at that address. Check that you copied all of it. |
| `release_weak` | `invalid_request` | `err_named_weak` | That release doesn’t match your files closely enough to add them under it. Check that it’s the same edition, or ask an admin. |
| `release_held` | `conflict` | `err_twin` | That release is already in this library. |
| `musicbrainz_unreachable` | `unavailable` | `err_mb_down` | dubplate can’t reach MusicBrainz right now. Try again in a few minutes. |
| `not_waiting` | `conflict` | `err_ask_gone` | This upload isn’t waiting anymore. Reload the page to see where it is. |
| `album_busy` | `conflict` | `err_busy_files` | dubplate is still updating this album’s files. Try again when it finishes. |
| `needs_release` | `invalid_request` | `err_move_release` | An album needs a MusicBrainz release to go in Library. Change its release instead. |
| `album_gone` | `not_found` | `rp_err_gone` | That album isn’t in this library anymore. Search again. |
| `already_reported` | `conflict` | `rp_err_twice` | You already reported this problem on this album. The answer appears under Your reports. |

## The email

`mockup` draws it at `app-more.js:173`. For a fixture ask by Ana on `Lee “Scratch” Perry`, `Black Ark Dubplates, Vol. 2`,
12 tracks, with the subject `Ana needs help with Black Ark Dubplates, Vol. 2`, the body is:

```text
Ana uploaded an album that MusicBrainz doesn’t have a match for:

Lee “Scratch” Perry, Black Ark Dubplates, Vol. 2
12 tracks

Ana’s note: “It’s the Pressure Sounds reissue. MusicBrainz lists it, but with 14 tracks, and my copy has 12.”

Decide what happens to it here:

https://music.example.org/waiting?open=00112233445566778899aabbccddeeff

Every admin gets this email. When one of you decides, it leaves the list for everyone.
```

With no note, the note line and the blank line after it are left out. One track reads `1 track`. The mockup's link
carries a sample name; the shipped one carries the submission's id.

## Proposed records

Each is the whole file, ready to copy.

### 95. `docs/decisions/0095-an-album-keeps-its-pictures-rip-logs-and-booklets.md`

```markdown
# 95. An album keeps its pictures, rip logs, and booklets

## Status

Accepted

## Context

Record 0081 left a member's extras where they were sent, so their `folder.jpg` lies beside the `cover.jpg` admission
writes, and some players prefer it (#373). The options are reserving the cover names, one folder for every image, and
a list of what is kept. The plainest option is reserving the names.

## Decision

An album lands at `<album artist>/<album>/<track> <title>.flac` under its collection's root, the disc leading the track
on a multi-disc album, every name made portable, and a suffix from its id where two albums collide.
`collections.layout_template` stays empty. An image (`.jpg`, `.jpeg`, `.png`, `.gif`, `.webp`, `.bmp`, `.tif`, `.tiff`)
lands under `Artwork/` at its own path. A rip log (`.log`) and a booklet (`.pdf`) keep theirs. Admission drops every
other extra, cue sheets included, and the upload's answer names each one.

## Consequences

Only `cover.jpg` stands beside the music as a picture. Holding it costs a member any other file they sent. Undoing it
means a new record and moving each album's extras. `TestExtrasLayout` and `TestLayout` hold it.
```

### 96. `docs/decisions/0096-an-ask-and-a-report-are-items-in-one-queue.md`

```markdown
# 96. An ask and a report are items in one queue

## Status

Accepted

## Context

A member asks an admin about an album MusicBrainz can't match, and reports a problem with an admitted one. Geoff ruled
that asking stops the hold's clock. The options are a column on `submissions` beside a reports table, one item table,
and the streamer design's custody states. The plainest option is the column.

## Decision

`queue_items`, owned by `internal/queue`, holds each ask and report: its kind, who opened it, the submission or album
it names, a note, and, once closed, its outcome, who decided, and their answer. Go validates the kinds. An item stores
no library, since its submission or album has one. An asked upload sits in state `asked`, which no sweep expires. Only
a decision, or its uploader's cancel, ends the wait.

## Consequences

A new kind is a value and its rules, and a library's owner can decide without a new table. Holding it costs the quota
and staged bytes an unanswered ask keeps. Undoing it means a migration that drops the table. `TestDecisionQueueSchema`
and `TestAskStopsTheHold` hold it.
```

### 97. `docs/decisions/0097-the-admitter-repairs-an-admitted-album-in-place.md`

```markdown
# 97. The admitter repairs an admitted album in place

## Status

Accepted

## Context

An admin changes an album's release or library, and its files follow a changed cover (#188, #331, #333). Member state
cascades off the catalog's rows (record 0089), so deleting and re-adding them erases stars and plays. The options are
editing the files where they lie, a second worker, and the admitter. The plainest option is editing them in place.

## Decision

`album_repairs`, owned by `internal/catalog`, journals each repair. With no admission waiting, the admitter builds the
new directory in staging with no lock held and opens the entry. One transaction then updates the rows, keeping every
id, and last renames the old directory out and the new one in. An album has one unfinished repair, and an open entry
is finished before anything else runs, as record 0073 has it.

## Consequences

Every star, play, and note survives. Holding it costs a repair its place behind each waiting admission, and disk for a
second copy while it builds. Undoing it means a second writer to the library. `TestRepairKeepsMemberState` and
`TestRepairRecovery` hold it.
```

Screened out, each a call in the spec: the named-release check, one email an ask, the 1,000-character note, the ten
Details, `find_albums`' 8 results, and the recent sign-in on three moves.

## Backlog sweep

Scoped to `### queue` and the On touch items whose paths the spec's Files match, in `BACKLOG.md` at `536a7f7b`.

| Item | Verdict and evidence |
| --- | --- |
| #188 (`:89`) | fold: `named-release` (the uploader), `ask-decisions` (an admin), and `release-repair` (an admitted album); its page is the web spec's |
| #331 (`:103`) | fold: `album-moves` and `release-repair`; the catalog query is `find_albums` |
| #333 (`:107`) | fold: `repair-journal` |
| #371 (`:573`) | fold the retag half, since `repair-journal` rebuilds `cover.jpg` from the kept picture; the stray-file sweep is left |
| #373 (`:1309`) | fold: `extras-layout`, by Geoff's ruling 5 |
| #45 (`:81`), #50 (`:86`) | keep: lyrics and radio, and slice 8 |
| #357 | done by member-state |
| #358 | keep, unless Geoff adds "The stopped album's task" |
| #211 to #215, #361, #364, #365, #376, #380 | keep: `internal/intake/` paths match, and none changes with this work |
| #354, #359, #367 | keep: `internal/catalog/` paths match, and none changes with this work |
| #171; #125; #450 | keep: migrations, `cmd/dubplate-server/`, and a near match; none changes with this work |
| #437 to #442 | the first mockup's other-lane findings, already filed |
