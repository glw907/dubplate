# Spec: the decision queue's server

Initiative: dubplate-server
Status: draft

## Intent

Geoff, on 2026-12-21: "Let an admin settle albums the uploader can't match." His rulings that day bind this spec:

1. A pushed-back album gets "Ask an admin", and only asked albums reach the admins. Asking stops the hold's expiry
   clock, and the uploader sees the album waiting on an admin.
2. An admin names the release, moves the album to Unlisted music under typed names, hands it back with a note (the
   clock restarts), or rejects it with a note. "All four, and let the uploader name the release too."
3. "One email per ask, plus the header count."
4. "Asks, reports, and repairs." Members report a problem with an admitted album or track, an admin answers or
   dismisses it, and the reporter sees the outcome. An admin changes an admitted album's release, which retags its
   files; the files follow a changed cover (#333); an admin moves an album between Library and Unlisted music (#331).
5. #373: "Artwork folder plus the keep-list."
6. "Web app only for reports."
7. ("2") An uploader's named release is scored at the matcher's normal confidence; an admin's keeps folder-admit's
   track-count rule.

On 2026-12-25 he kept this spec to the server and added: "This isn't a production system, so you can cheerfully change
the database as much as you need." The ten web tasks wait in `docs/research/2026-12-25-decision-queue-web-tasks.md`
for a later spec against the newer mockup (`docs/research/2026-12-24-library-mockup/`, `mockup`), which he named
that day as the reference for requirements. Evidence, wire shapes, the email, and the records' text are in
`docs/research/2026-12-21-decision-queue.md` (`research`), read at master `536a7f7b`; its "What the mockup's pages need"
gives the task that supplies each state of `#waiting`, `#report`, and `#add`. This work folds #188, #331, #333, #358,
#373, and half of #371. Milestone `queue` closes after the web spec and slice 8.

Non-goals: every page, except one line that keeps the upload page working (call 10); approval by a library's owner
(call 25); an offered library (`#waiting?s=offer`), which has no spec and later needs only a new kind of item; reports
from music apps; slice 8; any deploy.

The work fails, even green, if a repair drops a member's star, rating, play, playlist entry, queue entry, or note; an
asked upload expires or loses its staged bytes; a member reads another member's username or address, acts on another
member's upload, or reads an admin-only field; a refusal leaves a partial write; or the shipped web app breaks.

Must-nevers: no task edits `BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md`, `.claude/**`, `docs/research/**`, a shipped
migration, or `corpus/cases/**`; no gated test calls a live service; no session touches orpheus.

## Approaches

1. The pick: one task lands the tables, one lands every operation's name, Detail, and wire shape with a stub, and one
   task an area then fills its stubs on files no other running task owns.
2. The plainest, each feature adding its own operations: declined, since eleven operations would each edit
   `privilege.go`, `details.go`, `mount.go`, `openapi.yaml`, `deck.ts`, and `servewire.go`, and run one at a time.
3. Repairs that edit files where they lie: declined, since a crash would leave an album half retagged and record 0073
   keeps one writer to the library.
4. The streamer design's custody states: declined by record 0070 and Geoff's rulings.

## When it goes wrong

An operation commits whole or not at all. No write spans a MusicBrainz request (record 0073). An ask's email goes out
once, after its write commits; a failed send is logged and the ask stands. A repair that fails closes `refused` and
leaves the album as it was, and one cut short is finished from its journal at start, before any admission.

Limits: a note or an answer holds 1,000 characters; a release check waits at most 30 seconds for MusicBrainz;
`find_albums` answers 8 albums and `list_my_reports` 100; one open ask a submission, one open report a member, album,
and kind, one unfinished repair an album. The member's quota bounds the asks they hold.

Spend: 12 to 24 points of the week's all-model limit and none of Fable's. The reading on 2026-12-25 was 76 and 18
percent, resetting that day at 11 pm America/Anchorage.

## Run rules

| Cause | Rule |
| --- | --- |
| A done item no task can meet | Every claim is a literal here or in `research`, or a command run on `536a7f7b` |
| A product call with no precedent | Take the option cheapest to undo and go on, naming the one passed over in `## Decisions` |
| A clause expires with CI pending | A goal's time clause is twice the task's minutes; no task plans over 90 |
| Shared files serialize the night | `queue-seams` lands every shared seam; `Parent:` and `Hold:` keep tasks that share a file apart |
| The usage ceiling | 85 percent of the all-model week |

Start conditions, checked at launch: master is green; this spec is approved and on master; "Steps for Geoff's session"
are done; and the usage reading is under 85 percent, after the reset above.

## Merge terms

Geoff, on 2026-12-25, when he would not be available to merge while this runs: "But I'll give you advanced approval to
merge."

Covers: `queue-schema`, `extras-layout`, `queue-seams`, `named-release`, `asks`, `ask-mail`, `ask-decisions`, `reports`, `repair-journal`, `album-moves`, `release-repair`, `stopped-album`

Guarded: `queue-schema`, `extras-layout`, `queue-seams`, `named-release`, `asks`, `ask-mail`, `ask-decisions`, `reports`, `repair-journal`, `album-moves`, `release-repair`, `stopped-album`

## Sources

| Claim | Label and source |
| --- | --- |
| The probe scores only a requested release and accepts one that pairs whole | source: `internal/intake/probe.go:189-226,267,282-295` |
| A release is fetched by id and refused as not found or unavailable | source: `internal/engine/musicbrainz/client.go:67-73,322` |
| A held submission's hold restarts when `updated_at` moves | source: `internal/intake/sweep.go:113-145`; `move`, `submission.go:414-444` |
| `move` drops held tracks' tags on a terminal state and releases held marks only when an accepted submission ends (#175) | source: `internal/intake/submission.go:433-442`; `asked` is neither terminal nor accepted, so it needs no change there |
| Cleanup and the startup pass list the states that keep staged bytes | source: `internal/intake/cleanup.go:171-180`, `startup.go:75-90` |
| intake mails every live admin outside a write | source: `internal/intake/sweep.go:197-224` |
| The search index follows inserts only | source: `internal/store/migrations/0018_search.sql:16-34` |
| Member state cascades off the catalog's rows | source: `0021_member_state.sql`; record 0089 |
| Lossy copies survive a retag | source: `internal/copies/path.go`, package comment |
| The upload list goes blank on a state it doesn't know, and ignores unknown fields | source: `web/src/lib/api/submissions.ts:158-170`; probe in `research` |
| Every Detail needs a `deck.ts` line | source: `web/scripts/gates/deck-coverage.ts`, check 1b |
| A shipped migration cannot change | source: `internal/store/schema_test.go`; record 0059 |
| A separate-tracks upload admits one album row a track, all in one directory | source: `internal/catalog/layout.go`, `PlaceTracks`; `0012_catalog.sql` |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| The least proven: a repair can update rows in place and swap one directory under a journal without losing member state | `repair-journal`'s claims 2 and 3, launched as early as the graph allows; the deferred-key probe in `research` |
| Equal track counts pair whole, so the count check settles an admin's named release | `pairsWhole` and the assignment's note, `probe.go:235-269` |
| The proposed records pass the record check as written | probe in `research`: `97 records checked, 0 problems.` |

## Files

`research`, "Searches behind the file list", gives each search, its count, and its use.

## Commands against the denials log

`research` lists the 16 dubplate refusals of the last 30 days. A task edits with the Edit tool, mutation proofs
included, never resets, and stays in its own worktree. Only the chain merges.

## Calls Claude made

1. An ask is a submission in a new state, `asked`, with an open `queue_items` row, and a report is a `queue_items` row
   that names an album (record 0096).
2. `asked` stays out of `heldStates`, so no sweep expires it, and only a decision, its uploader's cancel, or a startup
   pass that finds its bytes gone ends it.
3. Handing back moves `asked` to `pushed_back`, whose new `updated_at` restarts the full hold.
4. A named release is a bare id or a `https://musicbrainz.org/release/<uuid>` link, checked in the operation before any
   write; `named-release` gives the rules.
5. A named release with the wrong number of tracks is refused before anything is stored. One that passes the check but
   that the probe can't take is cleared, and the album goes back to whoever was deciding.
6. Rejecting an ask, `change_release`, and `move_album` need a recent sign-in, as a settings write does, through a
   check `queue-seams` hands to `intake.Config`, since `intake` may not import `auth`.
7. A note is required to hand back, reject, or answer, and optional to ask, report, or dismiss.
8. Ten refusals carry a Detail whose line is `mockup`'s; three that need arguments carry a typed field instead
   (`research`, "Wire shapes").
9. `DecideAsk` checks in one fixed order, given in `ask-decisions`, and each refusal writes nothing.
10. `ask-mail` teaches the shipped upload page the state `asked`, as `Waiting for an admin`, since one asked upload
    would otherwise blank that member's whole list; it lands before the web spec's pages.
11. The email goes to every live admin and links to `/waiting?open=<submission id>`, which no page answers until the web
    spec; nothing shipped calls `ask_admin`, so none is sent before then except by a hand-made call.
12. `get_me`'s `waiting` counts what `list_waiting` shows the caller, and is absent for a member who decides nothing.
13. `list_waiting` shows an admin every ask in `asked`, a removed member's included, and the reports on albums that
    admin can see.
14. `find_albums` and `report_problem` read albums as the caller sees them, and only an admin's answer names an album's
    library, adder, admission time, release, and repair.
15. The admitter queues a `cover` repair on its next pass, at most one sweep interval later, for an album whose kept
    cover differs from `albums.cover_hash`.
16. `change_release` pairs the album's tracks with the release in the operation and stores the applied fields, so the
    repair sends MusicBrainz nothing.
17. A release repair waits for the new release's cover at most `coverWait`, as admission does, and a later cover is a
    `cover` repair.
18. A moved album keeps its ids, release, cover, and bytes, and Library takes only an album with a release.
19. A fix opened from a report stores the report on the repair, and the report stays open until an admin closes it.
20. An artist no album credits after a repair keeps its row.
21. Migration 0024 adds the update triggers that keep `search_index` with a renamed album or track.
22. Dropped extras are computed on read from the upload's file rows, so no column is added.
23. A named release's id, title, label, year, and country are stored as fields when it is named, since `mockup` writes
    "matched it to the 1979 UK release", and no read asks MusicBrainz.
24. For Geoff: a member sees the display name of the admin who decided, as `mockup` draws it (`SYSTEM.md:64`, "Every
    outcome names who did it."); hiding it later drops one field.
25. The schema leaves room for a library's owner to decide: columns say `decided_by` and `requested_by`, Go and not a
    CHECK closes the kinds, an item's library is read through its album or upload, `list_waiting` is every member's and
    empty for one who decides nothing, and `move_album` takes a `collection_id`.
26. `change_release`, `move_album`, and `cover` repairs refuse or skip a separate-tracks album, whose directory other
    albums share.
27. No task backfills a row; the upgrade fixtures stay only because record 0059 and the store's tests require them, and
    before launch they are waste.
28. An admin's rejection, `added`, and `dropped_extras` show nothing on the shipped upload page, since their words are
    the web spec's.
29. `list_waiting` takes an optional `submission_id` and answers `settled` for an ask no longer waiting, so the email's
    link can say who decided first or that the uploader cancelled.
30. `find_albums` answers 8 albums, as `mockup` shows, and takes an `album_id`, since an album's own page opens
    `#report?a=<album id>` with it chosen.
31. The report kind for missing or misplaced tracks is `missing`, as `mockup` has it.
32. An upload in the library answers `added`: when, which library, and its album, since `mockup`'s history links to it.
33. `change_release` takes the release the album already has, since `mockup`'s form opens with it filled in; the files
    are rewritten from MusicBrainz as it stands.
34. For Geoff: only `reject`, which deletes the upload, and the two repairs ask for a recent sign-in. `mockup` asks
    before any decision on an upload, but the email often gets opened later than the two-hour window.
35. A wrong track count is refused in the form, before the album leaves the list, where `mockup` shows it afterward. A
    later drop carries no counts, and the page uses `queue-copy.js`'s `ask_dropped` and `named_dropped` lines.
36. For Geoff: `stopped-album` closes #358's server half, since `mockup` draws the state (`#waiting?s=stuck`) and one
    stopped album blocks every other add. Its email links to `/waiting`, which no page answers until the web spec.

## Backlog sweep

Run by hand by `standards:backlog-sweep`'s scoped method. `check-backlog --due` printed `BACKLOG.md:1375: #221 carries
no date`, so a full sweep is due. Approving this spec approves these verdicts.

| Item | Verdict |
| --- | --- |
| #188 | fold: `named-release`, `ask-decisions`, `release-repair`; its page is the web spec's, so it closes there |
| #331 | fold: `album-moves`, `release-repair`, `reports`; closes with the web spec |
| #333 | fold: `repair-journal`; closes |
| #371 | fold the retag half in `repair-journal`; reword to the stray-file sweep that is left |
| #373 | fold: `extras-layout`; closes |
| #45, #50 | keep: lyrics and radio; slice 8 |
| #358 | fold: `stopped-album`; its page is the web spec's, so it closes there |
| #125, #171, #211 to #215, #354, #359, #361, #364, #365, #367, #376, #380, #450 | keep: their On touch paths match, and none changes with this work |

## Proposed records

`research` holds each in full. Approval accepts them, and the task named writes each as `Accepted` in its first commit.

| Record | Choice |
| --- | --- |
| 0095, `extras-layout` | Images under `Artwork/`, rip logs and booklets kept, every other extra dropped and named; supersedes 0081 |
| 0096, `queue-schema` | One `queue_items` table for asks and reports; an asked upload sits in `asked`, which no sweep expires |
| 0097, `queue-schema` | Repairs journal in `album_repairs` and run in the one admitter, updating rows in place so every id stays |

## Tasks

| Task | Tier | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
| `queue-schema` | ask | none | none | 85 | web-auth-security | Opus |
| `extras-layout` | ask | none | none | 90 | web-auth-security | Opus |
| `queue-seams` | ask | `queue-schema` | `extras-layout` | 90 | web-auth-security | Opus |
| `named-release` | ask | `queue-seams` | none | 90 | web-auth-security | Opus |
| `asks` | ask | `queue-seams` | `named-release` | 90 | web-auth-security | Opus |
| `ask-mail` | ask | `asks` | none | 85 | web-auth-security, svelte, daisyui-a11y | Opus |
| `ask-decisions` | ask | `asks` | none | 90 | web-auth-security | Opus |
| `reports` | ask | `queue-seams` | `ask-decisions`, `ask-mail` | 90 | web-auth-security | Opus |
| `repair-journal` | ask | `queue-schema` | `extras-layout` | 90 | web-auth-security | Opus |
| `album-moves` | ask | `repair-journal` | `queue-seams` | 85 | web-auth-security | Opus |
| `release-repair` | ask | `album-moves` | `reports`, `named-release` | 90 | web-auth-security | Opus |
| `stopped-album` | ask | `reports` | `repair-journal` | 90 | web-auth-security | Opus |

The 12 tasks plan 1,065 minutes. The longest path, `extras-layout`, `queue-seams`, `named-release`, `asks`,
`ask-decisions`, `reports`, `release-repair`, plans 630. On plan, two run at once; three can, if `album-moves` runs late.

`standards:diff-reviewer` reads every task. Tasks build test-first and load `go-conventions`. Outside input is every
operation's body, a pasted release string, and every MusicBrainz answer; nothing trusts them, and an id reaches a row
only through a check of who may act on it. After `queue-seams`, only `stopped-album` edits `privilege.go`, `mount.go`, or
`openapi.yaml`, and no task edits `details.go` or `errors.go`. A gated test reaches MusicBrainz only through `httptest`, and `guardNetwork` in
`internal/intake/testmain_test.go` refuses any other address. A test of a name a member reads uses a fixture admin whose
username, `june.admin`, differs from the display name `June`.

A `-run` pattern names one test, whose subtests carry the cases. "none" under Today means `[no tests to run]`. Each
"tests can fail" row names a mutation and the test it must fail; `## Proofs` holds the change made and that test's
`--- FAIL` output, and the reviewer reads both. `B` is `$(git merge-base origin/master HEAD)`.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The full gate passes on the head | `bash scripts/gate.sh --merge` | not run | `gate exit: 0` |
| The ledgers and the evidence are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude corpus/cases docs/research` | nothing | nothing |
| No shipped migration changes | `git diff --diff-filter=DMR --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The dead-code list only shrinks | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| Owners and layers hold | `go test ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `go test ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |

### Task 1: `queue-schema`

Name: queue-schema
Tier: ask
Files: `docs/decisions/0096-*.md`, `docs/decisions/0097-*.md`, `internal/store/migrations/0024_decision_queue.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `internal/queue/doc.go`, `internal/catalog/search_rename_test.go`, `internal/archtest/layering_test.go`
Parent: none

Records 0096 and 0097 first. Migration 0024 adds, by `research` "The tables":

- `queue_items`, owned by `internal/queue`. Each CHECK is an implication, such as `kind <> 'ask' OR submission_id IS NOT
  NULL`, so a new kind rebuilds no table; Go closes `kind` and `report_kind`.
- `album_repairs`, owned by `internal/catalog`.
- `submissions.requested_release`, the fields of call 23.
- Update triggers on `search_index` (call 21).

`layers` gains `internal/queue`, which imports none of `intake`, `ops`, `subsonic`, `serve`, `auth`, or `webapp`;
`TestDecisionQueueLayers` checks the row as `TestMemberStateLayers` does. `olderstore_test.go` gains the undo entries.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The records are the ones approved | `grep -A2 '^## Status' docs/decisions/0096-*.md docs/decisions/0097-*.md`; `bash scripts/check-records.sh` | no such file, twice; `94 records checked, 0 problems.` | `Accepted`, twice, and each file is `research`'s text word for word; `0 problems.` |
| 2 | The schema holds its rules | `go test ./internal/store/ -run '^TestDecisionQueueSchema$' -v` | none | `--- PASS`: an ask with no submission, a report with no album, an ask closed `answered`, a report closed `release`, an outcome with no `closed_at`, a `closed_at` with no outcome, a 1,001-character note, and a 1,001-character answer are each refused; a second open ask for one submission and a second open report for one member, album, and kind are refused, and a new one after the first closes is not; an open item of a kind the file never names is taken; deleting an album removes its reports and repairs; a second unfinished repair for one album and a second `open` repair are refused |
| 3 | Search follows a rename | `go test ./internal/catalog/ -run '^TestSearchFollowsRename$' -v` | none | `--- PASS`: after an album's and a track's titles change, a search for each old title finds nothing and each new title finds its row once |
| 4 | The layer forbids what it says | `go test ./internal/archtest/ -run '^TestDecisionQueueLayers$' -v` | none | `--- PASS`: the `internal/queue` row's violations over a listing of the six packages are all six |
| 5 | The tests can fail | `## Proofs` | no pull request | `no-open-unique` (`TestDecisionQueueSchema`), `insert-only-trigger` (`TestSearchFollowsRename`), `queue-row-forbids-nothing` (`TestDecisionQueueLayers`) |

### Task 2: `extras-layout`

Name: extras-layout
Tier: ask
Files: `docs/decisions/0095-*.md`, `docs/decisions/0081-*.md`, `internal/catalog/layout.go`, `internal/catalog/layout_test.go`, `internal/catalog/facts.go`, `internal/intake/admit.go`, `internal/intake/admit*_test.go`, `internal/intake/extras*.go`, `internal/intake/folder_test.go`, `internal/intake/service.go`, `internal/intake/service_test.go`, `internal/ops/submissions.go`, `internal/ops/opshttp/openapi.yaml`, `internal/ops/opshttp/submissions_test.go`, `internal/ops/opshttp/document_test.go`
Parent: none

Record 0095 first; 0081's status line becomes `Superseded by 0095`, its only change, and comments citing 0081's layout
cite 0095. `catalog.ExtraPlace(rel)` replaces `ExtraPath` and returns a kept extra's place and whether it is kept, by
the record's extensions in any case; a clash takes admission's numbering. Uploads and folder-admit runs share it.
`get_submission` and `list_submissions` answer `dropped_extras` for an album, in manifest order, and `added` (call 32)
for an upload in the library, read from its album row, with no `album_id` for separate tracks.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The record is the one approved | `grep -A2 '^## Status' docs/decisions/0095-*.md docs/decisions/0081-*.md`; `bash scripts/check-records.sh` | no such file, and `Accepted`; `94 records checked, 0 problems.` | `Accepted`, the file being `research`'s text word for word, and `Superseded by 0095`; `0 problems.` |
| 2 | Admission lays extras out | `go test ./internal/intake/ -run '^TestExtrasLayout$' -v` | none | `--- PASS`, for an upload and for a folder-admit run each: an album with `folder.jpg`, `scans/back.PNG`, `cover.jpg`, `rip.log`, `booklet.pdf`, `album.cue`, `notes.txt`, and `info.nfo` admits with exactly `Artwork/folder.jpg`, `Artwork/scans/back.PNG`, `Artwork/cover.jpg`, `rip.log`, and `booklet.pdf` beside its tracks and the server's `cover.jpg`, which holds the library's picture; the upload's `get_submission` and `list_submissions` each answer `dropped_extras` `["album.cue","notes.txt","info.nfo"]` |
| 3 | The place is fixed | `go test ./internal/catalog/ -run '^TestExtraPlace$' -v` | none | `--- PASS`, literal rows for each image extension in upper and lower case, `.log`, `.pdf`, `.cue`, `.txt`, a name with no extension, and a path whose sanitized name would change its extension |
| 4 | An upload names what it became | `go test ./internal/intake/ -run '^TestAddedFacts$' -v` | none | `--- PASS`, for both operations: an admitted album answers `added` with its album's id, the admission time, and its library's `collection_id` and `name`; admitted separate tracks answer it with no `album_id`; an accepted upload answers none |
| 5 | The document names the fields | `grep -c 'dropped_extras' internal/ops/opshttp/openapi.yaml`; `grep -cE '^ +added:' internal/ops/opshttp/openapi.yaml` | `0`; `0` | at least `1`; at least `1` |
| 6 | The tests can fail | `## Proofs` | no pull request | `cue-kept`, `image-at-top`, `run-path-skips-place` (each `TestExtrasLayout`), `case-sensitive` (`TestExtraPlace`), `added-while-accepted` (`TestAddedFacts`) |

### Task 3: `queue-seams`

Name: queue-seams
Tier: ask
Files: `internal/ops/privilege.go`, `internal/ops/privilege_test.go`, `internal/ops/details.go`, `internal/ops/errors.go`, `internal/ops/errors_test.go`, `internal/ops/submissions.go`, `internal/ops/queue.go`, `internal/ops/repairs.go`, `internal/ops/me*.go`, `internal/ops/opshttp/**`, `internal/ops/admin/reauth*.go`, `internal/notes/notesops/**`, `internal/intake/intake.go`, `internal/intake/askops.go`, `internal/intake/releaseops.go`, `internal/intake/decideops.go`, `internal/intake/moveops.go`, `internal/intake/retagops.go`, `internal/queue/queueops/**`, `web/src/lib/copy/deck.ts`, `cmd/dubplate-server/servewire.go`, `internal/archtest/layering_test.go`
Parent: queue-schema
Hold: extras-layout

Every operation, privilege, Detail, response field, and wire shape of `research` "Wire shapes" lands here once, with the
OpenAPI document, whose prose lists of states gain `asked`, `cancel`'s included.

- `ops.Submissions` gains `AskAdmin`, `NameRelease`, and `DecideAsk`. `ops.Queue` holds `ListWaiting`, `FindAlbums`,
  `ReportProblem`, `ListMyReports`, `AnswerReport`, and `DismissReport`. `ops.Repairs` holds `ChangeRelease` and
  `MoveAlbum`, which `intake` implements. `NewMount` takes the two new interfaces.
- `ops.Error` gains the fields `Tracks`, `Decided`, and `Closed`, with no constructor, since the gate fails an
  uncalled function.
- `internal/ops/admin/reauth.go` exports the recent-sign-in check, and `servewire.go` hands it to `intake.Config`.
- Each method is a stub in the file its handler task owns (the five `intake/*ops.go` files, `queueops/waiting.go`, and
  `queueops/reports.go`) that answers `unavailable` with reason `not built yet`. A new response field is left out until
  its task fills it.
- `deck.ts` gains each Detail's line from `research`. `layers` gains `internal/queue/queueops`, which imports none of
  `subsonic`, `serve`, `auth`, or `webapp`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Every operation is mounted under its privilege | `go test ./internal/ops/opshttp/ -run '^TestQueueOperations$' -v` | none | `--- PASS`, one subtest an operation for the eleven: a member's call to `decide_ask`, `answer_report`, `dismiss_report`, `change_release`, and `move_album` answers `forbidden`; a member reaches the other six; each stub answers `unavailable`; the document lists each with the request and answer fields `research` names, and the new fields of `get_submission`, `list_submissions`, and `get_me` |
| 2 | The errors carry their fields | `go test ./internal/ops/opshttp/ -run '^TestQueueErrorFields$' -v` | none | `--- PASS`: a track-count refusal answers `invalid_request` with `"tracks":{"release":12,"upload":11}` and no `detail`; a decided item answers `conflict` with `"decided":{"by":"June","outcome":"unlisted"}` and no `detail`; a cancelled ask answers `conflict`, `detail` `not_waiting`, and `"closed":{"outcome":"cancelled","who":"Mara"}`; `release_weak` carries none of the three |
| 3 | Each Detail's line is the mockup's | `detailcheck` (`research`, "The Detail check"); `(cd web && node scripts/gates/deck-coverage.ts)` | `detailcheck: 10 of 10 differ: ...`; `deck-coverage: passed, ...` | `detailcheck: 10 details match`; `deck-coverage: passed` |
| 4 | The tests can fail | `## Proofs` | no pull request | `admin-op-as-member`, `field-undocumented` (each `TestQueueOperations`), `tracks-dropped` (`TestQueueErrorFields`) |

### Task 4: `named-release`

Name: named-release
Tier: ask
Files: `internal/intake/release*.go`, `internal/intake/probe.go`, `internal/intake/probe*_test.go`, `internal/intake/submission.go`, `internal/intake/submission_test.go`, `internal/intake/service.go`, `internal/intake/service_test.go`, `internal/catalog/duplicate*.go`
Parent: queue-seams

#188's uploader half. The release check is one unexported function that `ask-decisions` and `release-repair` also call:

1. Parse the paste: the `beta.` host and a trailing path pass, and the whole UUID must be present.
2. Fetch the release on the foreground lane, within 30 seconds and outside any write.
3. Refuse one the target collection holds, read by release id, since `AlbumHeld` reads the submission's own.
4. Refuse a track count other than the upload's audio files'.
5. For an uploader, refuse one that scores below `ActionApply`, as `release_weak`.

`NameRelease` acts only on the caller's own `pushed_back` upload. A release that passes is stored as
`requested_release_id` and `requested_release` in the write that moves the upload to `matching`, and the worker is
poked. The probe then scores only it, by the rule of whoever named it: an open ask's `named_by` marks an admin's, and a
folder-admit run keeps the operator's.

When the probe can't take a member's named release, for any cause, `commitProbe` clears both columns, keeps the earlier
`match_candidate`, and returns the upload to `pushed_back` with the event reason `named_dropped`. `get_submission`
answers `named_release` from the stored fields, and `named_dropped` from the last event.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The uploader names a release | `go test ./internal/intake/ -run '^TestNameRelease$' -v` | none | `--- PASS`, against an `httptest` MusicBrainz: an unknown id answers `no_such_release`; a server answering 503, and one that never answers within a shortened limit, `musicbrainz_unreachable`; a release Library holds `release_held`; a 12-track release on 11 files `invalid_request` with `tracks` 12 and 11 and no Detail; an 11-track release of other titles and lengths `release_weak`; another member's upload `not_found`; an upload `matching`, `match_unavailable`, and `check_unfinished` each `not_waiting`; each leaves the upload's row as it was; the right 11-track release moves it to `matching` with the id stored, the probe accepts it, and `get_submission` answers `named_release` with the release's id, `Black Ark Dubplates, Vol. 2`, `Pressure Sounds`, `2019`, and `GB` |
| 2 | Links parse strictly | `go test ./internal/intake/ -run '^TestReleaseFromPaste$' -v` | none | `--- PASS`, literal rows: a bare id, `https://musicbrainz.org/release/<id>`, the `beta.` host, and a trailing `/discids` give the id; `musicbrainz.org/artist/9f5ad2c4`, an artist link with a whole UUID, a release link with 31 hex digits, another host, `http://`, and an id with a bad character are each `not_a_release_link` |
| 3 | A dropped release clears | `go test ./internal/intake/ -run '^TestNamedReleaseDropped$' -v` | none | `--- PASS`: after the check passes, a probe whose MusicBrainz goes down, and one whose release no longer scores, each leave the upload `pushed_back`, both request columns NULL, its earlier closest list kept, and `get_submission` answering `named_dropped` true; a retry then probes with no requested release and accepts the fixture's own best match |
| 4 | The tests can fail | `## Proofs` | no pull request | `count-unchecked`, `score-unchecked` (each `TestNameRelease`), `any-host` (`TestReleaseFromPaste`), `request-kept` (`TestNamedReleaseDropped`) |

### Task 5: `asks`

Name: asks
Tier: ask
Files: `internal/intake/askops.go`, `internal/intake/ask*_test.go`, `internal/intake/submission.go`, `internal/intake/submission_test.go`, `internal/intake/stateevent_test.go`, `internal/intake/limits_test.go`, `internal/intake/sweep.go`, `internal/intake/sweep_test.go`, `internal/intake/cleanup.go`, `internal/intake/startup.go`, `internal/intake/startup_test.go`, `internal/intake/folder.go`, `internal/intake/service.go`, `internal/intake/service_test.go`, `internal/queue/ask*.go`
Parent: queue-seams
Hold: named-release

Calls 1 to 3. `asked` joins `states` after `pushed_back`, the states `cancel` leaves, `kept` in `cleanup.go`, and the
kept-member list of `stagedSet` with its arguments; `move` needs no change. `journeyStates` and
`TestUseCountsOpenSubmissions`' literal total follow the new position. `AskAdmin` moves the uploader's `pushed_back`
upload to `asked` and opens its ask in one write. Cancel closes the ask `cancelled`, and a startup pass that expires an
upload closes any open ask on it `gone`. `get_submission` answers `expires_at` in a held state, from `updated_at` and
the hold setting, and `ask`, read whole from its row, a closed one's outcome included.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Asking stops the hold | `go test ./internal/intake/ -run '^TestAskStopsTheHold$' -v` | none | `--- PASS`, with the hold at 168 hours on a fake clock: an upload asked at `t` is still `asked` after a sweep at `t`+200 hours, and one not asked is `expired` after a sweep at `t`+169 hours; retry from `asked` is refused; cancel ends it `cancelled` and closes its ask `cancelled` |
| 2 | Only the uploader asks, from `pushed_back`, once | `go test ./internal/intake/ -run '^TestAskAdmin$' -v` | none | `--- PASS`: the ask opens with its note; a second ask answers `not_waiting`; asks from `check_unfinished` and `match_unavailable`, and `name_release` from `asked`, answer `not_waiting`; another member's upload, and a folder-admit run's, answer `not_found`; a 1,001-character note answers `invalid_request`; each refusal writes nothing; `get_submission` answers `expires_at` for a pushed-back upload and none for an asked one, and `ask` with `asked_at` and the note |
| 3 | Staged bytes stay | `go test ./internal/intake/ -run '^TestAskedKeepsStagedBytes$' -v` | none | `--- PASS`, for a files upload and a zip upload each: cleanup and the startup pass leave an asked upload's staged files, the zip's unpacked members included; with one file removed, the startup pass expires it and closes its ask `gone` |
| 4 | The tests can fail | `## Proofs` | no pull request | `asked-is-held` (`TestAskStopsTheHold`), `cleanup-drops-asked`, `archive-rule-drops-asked` (each `TestAskedKeepsStagedBytes`), `no-owner-check` (`TestAskAdmin`) |

### Task 6: `ask-mail`

Name: ask-mail
Tier: ask
Files: `internal/intake/askmail*.go`, `internal/intake/askops.go`, `internal/intake/intake.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/askmail_test.go`, `cmd/dubplate-server/rendered_upload_test.go`, `web/src/lib/api/submissions.ts`, `web/src/lib/copy/upload.ts`, `web/src/lib/upload/rows/status.ts`, `web/scripts/rendered/upload.ts`, `web/scripts/rendered/fixtures/**`
Parent: asks

Call 11, in `mailStalled`'s shape; `servewire.go` gives `intake.Config` the link builder, from
`authConfig.PublicOrigin` and the shell's prefix. The track count is the upload's audio files.

Call 10: `STATES` gains `asked`, `STATUS_LINES` gains `Waiting for an admin`, and `viewOf` draws it at stage 2 with no
tone and no bar. The `states` fixtures gain an asked upload, `STATE_ROWS` its row with no actions, and
`rendered_upload_test.go` the row's id. The goal names `writing-voice`, `standards:daisyui`, and
`standards:svelte-core-bestpractices`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each live admin gets one email | `go test ./internal/intake/ -run '^TestAskMail$' -v` | none | `--- PASS`: with two live admins and one removed, one ask sends exactly two mails, each with `research`'s subject and body as literals; the noteless body lacks the note line and its blank line; a one-track album's body reads `1 track`; a `Send` that fails logs one record and the ask stays open; no mail is sent while the ask's write is open |
| 2 | The link is wired | `go test ./cmd/dubplate-server/ -run '^TestAskMailLink$' -v` | none | `--- PASS`: with public origin `https://music.example.org` and an empty prefix the link is `https://music.example.org/waiting?open=<id>`, and under prefix `/music` it is `https://music.example.org/music/waiting?open=<id>` |
| 3 | The upload page lists an asked upload | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRendered$' -v` | passes with no `upload/state/asked` row | `--- PASS: TestRendered/upload/state/asked`: the row reads `Waiting for an admin` with no action, and the fixture's other rows still show |
| 4 | The tests can fail | `## Proofs` | no pull request | `note-line-always`, `send-in-write`, `removed-admin-mailed` (each `TestAskMail`), `asked-unknown` (`TestRendered/upload/state/asked`) |

### Task 7: `ask-decisions`

Name: ask-decisions
Tier: ask
Files: `internal/intake/decide*.go`, `internal/intake/probe.go`, `internal/intake/probe*_test.go`, `internal/intake/submission.go`, `internal/intake/submission_test.go`, `internal/intake/service.go`, `internal/intake/service_test.go`, `internal/queue/close*.go`, `internal/queue/waiting*.go`, `internal/queue/queueops/waiting*.go`
Parent: asks

`DecideAsk` answers in this order: an unknown submission is `not_found`; an ask closed `cancelled` or `gone` is
`not_waiting` with `closed`; an ask another admin closed, or whose named release the probe is checking, is `decided`; a
submission not `asked` is `not_waiting`; `reject` needs a recent sign-in; `back` and `reject` need a note; `unlisted`
checks the names as `route_unlisted` does; `release` runs the admin's release check.

Each move commits with the submission's own. `release` sets `named_by`, moves the upload to `matching`, pokes the
worker, and leaves the ask open; the probe closes it `release` when it takes the release, even where `accept` then finds
a twin, and otherwise returns the upload to `asked` with `named_dropped_at` set. `unlisted` shares `routeUnlisted`'s
write. `back` returns to `pushed_back`, and `reject` ends `rejected`. `ListWaiting` answers the asks in `asked`, oldest
first, with `hold_days`, `dropped_by`, an empty `reports`, and `settled` (call 29) by the same order of checks, and
answers a member two empty lists.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The four moves and their refusals | `go test ./internal/intake/ -run '^TestDecideAsk$' -v` | none | `--- PASS`: `release` leaves it `matching` with the id stored and the ask open, then closed `release` by June once the probe takes it; a 12-track release answers `tracks` 12 and 11 and a held release `release_held`, each writing nothing; `unlisted` leaves it `accepted` in Unlisted music under the typed names; `back` leaves it `pushed_back` with `expires_at` 168 hours after the decision and the ask closed `back`; `reject` within the window leaves it `rejected`, its staged files gone after cleanup, and the ask closed `reject`; `reject` past the window answers `reauthentication_required`; `back` and `reject` with a blank note answer `invalid_request` |
| 2 | The check order | `go test ./internal/intake/ -run '^TestDecideAskOrder$' -v` | none | `--- PASS`, one subtest a step: an ask its uploader cancelled answers `not_waiting` with `closed` `{"outcome":"cancelled","who":"Mara"}`, even for a `reject` past the window; one closed `gone` answers `closed` `{"outcome":"gone"}`; one June closed answers `decided` `{"by":"June","outcome":"unlisted"}`; one whose release June named and the probe is checking answers `decided` `{"by":"June","outcome":"release"}`; each writes nothing |
| 3 | A dropped admin release returns the ask | `go test ./internal/intake/ -run '^TestAdminReleaseDropped$' -v` | none | `--- PASS`: a probe that cannot take June's release leaves the submission `asked`, both request columns NULL, and the ask open; `list_waiting` answers its `dropped_by` `June`; the uploader's `get_submission` has no `ask.outcome` |
| 4 | The list is oldest first | `go test ./internal/queue/queueops/ -run '^TestListWaitingAsks$' -v` | `directory not found` | `--- PASS`: three asks opened in order list oldest first with literal fields; a decided ask and one whose release is checking leave the list; `hold_days` is `7` at 168 hours and `2` at 25; no field holds a username or `@`; a member's call answers two empty lists |
| 5 | The email's link says what happened | `go test ./internal/queue/queueops/ -run '^TestSettledAsk$' -v` | `directory not found` | `--- PASS`: with `submission_id` naming an ask June closed `back`, `settled` answers its artist, album, `outcome` `back`, and `by` `June`; one Mara cancelled, `cancelled` and `who` `Mara`; one closed `gone`, `gone` with neither; an open ask, one asked again after `back`, an unknown id, and a member's call answer none |
| 6 | The uploader sees the outcome | `go test ./internal/intake/ -run '^TestDecidedSubmission$' -v` | none | `--- PASS`: `get_submission`'s `ask` answers `outcome`, `by` `June` and never `june.admin`, `answer`, and `decided_at` for each move |
| 7 | The tests can fail | `## Proofs` | no pull request | `ask-closed-at-decide`, `reject-ungated` (each `TestDecideAsk`), `taken-before-closed` (`TestDecideAskOrder`), `request-kept` (`TestAdminReleaseDropped`), `newest-first` (`TestListWaitingAsks`), `settled-to-member` (`TestSettledAsk`) |

### Task 8: `reports`

Name: reports
Tier: ask
Files: `internal/queue/report*.go`, `internal/queue/waiting*.go`, `internal/queue/queueops/reports*.go`, `internal/queue/queueops/waiting*.go`, `internal/catalog/find*.go`, `internal/ops/me*.go`, `internal/ops/opshttp/note_test.go`, `internal/notes/notesops/*.go`, `cmd/dubplate-server/servewire.go`
Parent: queue-seams
Hold: ask-decisions, ask-mail

Calls 12 to 14, 30, and 31. `ReportProblem` refuses an album the caller can't see as `album_gone`, a track of another
album or an unknown kind as `invalid_request`, and a repeat as `already_reported`. `AnswerReport` needs a note, and a
closed report answers `decided`. `ListWaiting` gains the open reports, and `get_me` fills `waiting`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A member reports and reads the outcome | `go test ./internal/queue/queueops/ -run '^TestReportProblem$' -v` | `directory not found` | `--- PASS`: a report on track 4 with kind `audio` lists in the reporter's `list_my_reports` as `open`, and in no other member's; the same kind again answers `already_reported`, and kind `cover` succeeds; an unknown album, and one in another member's private collection, answer `album_gone`; a track of another album, and a kind outside the five, answer `invalid_request`; after June's answer it reads `answered`, `by` `June` and never `june.admin`, with the answer whole; after a dismissal with no note it reads `dismissed`; a second admin's answer answers `decided` |
| 2 | Albums are found as the caller sees them | `go test ./internal/queue/queueops/ -run '^TestFindAlbums$' -v` | `directory not found` | `--- PASS`: `q=super ape` finds the album by title and `perry` by artist; an album in another member's private collection is absent; a member's row has no `collection`, `added_by`, or `added_at`, and an admin's has all three, beside the two route collections' `collection_id`, `route`, and `name`; 30 matches answer 8; `album_id` alone answers that album, and nothing for the hidden one |
| 3 | Admins see the reports and the count | `go test ./internal/queue/queueops/ -run '^TestReportsWaiting$' -v`; `go test ./internal/notes/notesops/ -run '^TestGetMeWaiting$' -v` | `directory not found`; `[no test files]` | `--- PASS`: open reports list oldest first; one on an album the admin can't see is absent; an answer with a blank note answers `invalid_request`; `--- PASS`: with three asks and two reports that `list_waiting` shows, plus an ask whose release is checking and a report the admin can't see, an admin's `get_me` answers `waiting` `5`, and a member's has no `waiting` |
| 4 | The tests can fail | `## Proofs` | no pull request | `no-repeat-check`, `others-reports-listed` (each `TestReportProblem`), `member-reads-adder` (`TestFindAlbums`), `counts-hidden` (`TestGetMeWaiting`) |

### Task 9: `repair-journal`

Name: repair-journal
Tier: ask
Files: `internal/catalog/repairs*.go`, `internal/catalog/retag*.go`, `internal/intake/repair*.go`, `internal/intake/admit.go`, `internal/intake/admit*_test.go`
Parent: queue-schema
Hold: extras-layout

Record 0097's mechanism with calls 15, 20, and 26, and `cover` as its first kind. `catalog` exports the journal's reads
and writes and the in-place row updates, each with its caller here. Each pass of the admitter, once no admission waits:

1. Queues a `cover` repair for each album call 15 names, and takes the oldest waiting repair.
2. Builds the album's whole directory under `repair/` in staging, never `admit/`, which `cleanBuilds` clears. It
   rewrites tags and front covers, writes `cover.jpg` from the kept picture, copies the extras as they lie, and counts
   `files_done`.
3. Opens the entry. Then, in one write, it updates the rows, `cover_hash`, each track's hash, size, and path, and
   `built_path`, `built_hash`, and `built_size`, renames the old directory out to staging and the new one in, and closes
   the entry.

Recovery runs beside `finishOpen` and has one case admission lacks: the old directory out and the new one not in.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The files follow the cover | `go test ./internal/intake/ -run '^TestCoverRepair$' -v` | none | `--- PASS`: an album whose kept cover changes gets one `cover` repair on the next pass; after it, each track's front cover and `cover.jpg` hash to the new picture, `cover_hash` is its hash, each track's decoded-audio MD5 equals its `audio_key` as before, every name and other tag is unchanged, and a second pass queues nothing; a separate-tracks album and an album with no kept picture get none |
| 2 | Member state survives | `go test ./internal/intake/ -run '^TestRepairKeepsMemberState$' -v` | none | `--- PASS`: a starred track, a rated album, a play, a playlist entry, a queue entry, and an album note are each still there after the repair, under unchanged album and track ids |
| 3 | A cut-short repair finishes | `go test ./internal/intake/ -run '^TestRepairRecovery$' -v` | none | `--- PASS`: a repair stopped after its entry opened, with the old directory out and the new one not in, finishes at start before a waiting admission; one stopped while building starts again; a build that fails closes `refused`, leaves every file and row as before, and the next admission still runs |
| 4 | The tests can fail | `## Proofs` | no pull request | `rows-reinserted` (`TestRepairKeepsMemberState`), `no-recovery` (`TestRepairRecovery`), `cover-jpg-stale`, `audio-reencoded` (each `TestCoverRepair`) |

### Task 10: `album-moves`

Name: album-moves
Tier: ask
Files: `internal/intake/moveops.go`, `internal/intake/repair_move*.go`, `internal/catalog/repairs*.go`
Parent: repair-journal
Hold: queue-seams

#331's move, by calls 6, 18, 19, and 26. `MoveAlbum` refuses an album the admin can't see, or a collection that is not
one of the two route collections, as `not_found`; an unfinished repair as `album_busy`; Library with no release as
`needs_release`; a target that holds its release or key as `release_held`; and the album's own collection, or a
separate-tracks album, as `invalid_request`. Otherwise it requests a `move` repair and pokes `admitWake`. The repair
puts the directory at `PlaceAlbum`'s place under the target's root, and its write sets `PRAGMA defer_foreign_keys = ON`
(`research`, "Moving an album between collections").

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | An admin moves an album | `go test ./internal/intake/ -run '^TestMoveAlbum$' -v` | none | `--- PASS`: each refusal above, literal and writing nothing; a session past the window answers `reauthentication_required`; a Library album moved to Unlisted music lies under its root, each file's SHA-256 unchanged and `built_path` under the new root, its star and note kept; an Unlisted album whose row the test gives a release moves to Library; a second move while the first waits answers `album_busy` |
| 2 | A fix leaves its report open | `go test ./internal/intake/ -run '^TestFixKeepsReportOpen$' -v` | none | `--- PASS`: a move sent with `report_id` stores it on the repair, and after the move ends the report's `queue_items` row is unchanged, its `closed_at` NULL |
| 3 | The tests can fail | `## Proofs` | no pull request | `library-without-release`, `busy-unchecked` (each `TestMoveAlbum`), `fix-closes-report` (`TestFixKeepsReportOpen`) |

### Task 11: `release-repair`

Name: release-repair
Tier: ask
Files: `internal/intake/retagops.go`, `internal/intake/repair_release*.go`, `internal/intake/accepted*.go`, `internal/catalog/retag*.go`, `internal/catalog/find*.go`, `internal/queue/queueops/reports*.go`, `internal/pictures/fill*.go`
Parent: album-moves
Hold: reports, named-release

#188's admitted half, by calls 6, 16, 17, 26, and 33. `ChangeRelease` runs the admin's release check against the album's
own files, its held step passing over the album itself, refuses an unfinished repair as `album_busy` and a
separate-tracks album as `invalid_request`, stores the applied fields in `release_candidate`, and requests a `release`
repair. That repair rewrites each file's tags, updates the album, tracks, and credits in place, and renames the
directory by record 0095's layout. The fill lists an album under a release repair beside the accepted ones, reading its
files in the library.

`find_albums` answers an admin `repair` progress and the `release` fields, read from the latest done `release` repair's
candidate, else from the upload's `match_candidate`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | An admin changes a release | `go test ./internal/intake/ -run '^TestChangeRelease$' -v` | none | `--- PASS`: the check's refusals, literal; a separate-tracks album `invalid_request`; a session past the window `reauthentication_required`; a second change while one waits `album_busy`; after the repair the album's title, artist, and year are the fixture release's, its directory is `Lee “Scratch” Perry & The Upsetters/Super Ape`, track 1's `TITLE`, `ARTIST`, `ALBUM`, `TRACKNUMBER`, and `MUSICBRAINZ_RELEASETRACKID` are the literals the test names, a search finds the new title and not the old, and a star, a rating, a play, a playlist entry, a queue entry, and a note survive under unchanged ids; naming the release the album already has is taken, and rewrites a title changed on the fixture server |
| 2 | An admin sees the release and the progress | `go test ./internal/queue/queueops/ -run '^TestFindAlbumsRepair$' -v` | `directory not found` | `--- PASS`: with a repair row at 3 of 13 files, an admin's row answers `repair` `{"done":3,"total":13}`, and none once it is `done`; its `release` answers the id, `Super Ape`, `Island Records`, `1976`, and `GB` from the upload's match, and the new release's after a done `release` repair; a member's row has neither |
| 3 | The new release's cover follows | `go test ./internal/intake/ -run '^TestReleaseRepairCover$' -v` | none | `--- PASS`: the fill gives the new release a cover row; walked within `coverWait`, the repair embeds it; walked later, a `cover` repair follows |
| 4 | The tests can fail | `## Proofs` | no pull request | `search-stale`, `rows-reinserted` (each `TestChangeRelease`), `no-progress` (`TestFindAlbumsRepair`), `old-release-cover` (`TestReleaseRepairCover`) |

### Task 12: `stopped-album`

Name: stopped-album
Tier: ask
Files: `internal/intake/stopped*.go`, `internal/intake/admit.go`, `internal/intake/admit*_test.go`, `internal/queue/waiting*.go`, `internal/queue/queueops/waiting*.go`, `internal/queue/queueops/stopped*.go`, `internal/ops/privilege.go`, `internal/ops/privilege_test.go`, `internal/ops/queue.go`, `internal/ops/repairs.go`, `internal/ops/me*.go`, `internal/ops/opshttp/**`, `internal/notes/notesops/*.go`, `cmd/dubplate-server/servewire.go`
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

`retry_stopped` and `drop_stopped` are admin operations on `ops.Repairs`, each taking a `submission_id` and answering
`{}`. The email's subject and body are the `stuck` lines of `mockup`'s `app-more.js`, with the link builder's address.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Admins see the stop, once | `go test ./internal/intake/ -run '^TestStoppedAlbum$' -v` | none | `--- PASS`: a moved file changed on disk leaves the entry open, one event with reason `stopped_changed` after three passes, and one email to each live admin, its subject `Mile High stopped on its way into Wright Family` |
| 2 | The queue lists it | `go test ./internal/queue/queueops/ -run '^TestListStopped$' -v` | none | `--- PASS`: an admin's `stopped` holds the album with literal fields and `cause` `changed`; a member's is empty; a finished entry leaves it |
| 3 | An admin settles it | `go test ./internal/intake/ -run '^TestSettleStopped$' -v` | none | `--- PASS`: `retry_stopped` with the file put back admits the album; `drop_stopped` leaves no directory in the library, the submission `rejected`, and the next waiting album admitted; past the window it answers `reauthentication_required`; a member's call answers `forbidden`; a second call answers `not_waiting` |
| 4 | A crash mid-drop loses nothing | `go test ./internal/intake/ -run '^TestDropStoppedRecovery$' -v` | none | `--- PASS`: with the rename done and the commit lost, the next pass leaves one whole copy of the album and no open entry |
| 5 | The tests can fail | `## Proofs` | no pull request | `mail-each-pass` (`TestStoppedAlbum`), `entry-left-open` (`TestSettleStopped`), `rename-before-writes` (`TestDropStoppedRecovery`) |

## Launching the chain

The STATUS launch prompt, for once this spec is approved and the start conditions hold:

`Start the chain for docs/specs/2026-12-21-decision-queue.md by building-from-specs "Chains" with a usage ceiling of 85 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-21-decision-queue.md, by building-from-specs "Chains".`

## Steps for Geoff's session

- Merge https://github.com/glw907/workstation/pull/374, which teaches `claude-show-merge` the `Guarded:` line, and pull
  the main `~/.dotfiles` checkout.
- On approval, land the verdicts under "Backlog sweep".
- Renew the workstation's sign-in with `claude auth login`; it ends between 2026-12-28 and 2026-12-31.
