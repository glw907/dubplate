# Spec: the decision queue

Status: draft.

## Intent

Geoff, on 2026-12-21: "Let an admin settle albums the uploader can't match." His rulings that day bind this spec:

1. A pushed-back album gets "Ask an admin", and only asked albums reach the admins. Asking stops the hold's expiry
   clock, and the uploader sees the album waiting on an admin.
2. An admin has four moves on an ask: name the release, move it to Unlisted music under typed names, hand it back with
   a note (the clock restarts), or reject it with a note the uploader sees. "All four, and let the uploader name the
   release too."
3. "One email per ask, plus the header count."
4. Scope: "Asks, reports, and repairs." Members report a problem with an admitted album or track; an admin answers
   or dismisses it; the reporter sees the outcome. An admin re-names an admitted album's release, which retags its
   files; the files follow a changed cover (#333) through the same rewrite; an admin moves an album between Library
   and Unlisted music (#331).
5. #373: "Artwork folder plus the keep-list."
6. "Web app only for reports", on a standalone "Report a problem" page with an album search.
7. The admins' page is "Waiting on you" ("Waiting on you works best.").
8. A "high-quality visual prototype, with a goal of design coherence and shared css with the rest of the tool."
9. ("2") An uploader's named release is scored at the matcher's normal confidence and refused with `err_named_weak`
   when it does not match their files; an admin's keeps folder-admit's track-count rule.

The spec takes the rest of milestone `queue` except streamer slice 8, and folds #188, #331, #333, #373, and #371.
Code is read at master `476198ea`. The settled design is `docs/research/2026-12-21-decision-queue-mockup/` (`mockup`)
at `76f15635`: `COMPOSITION.md` rules each page and part, `copy.js` is the one home of every member and admin string,
`proposed-components.css` holds the five new rules, and `captures/` holds the reference images. Evidence, probes, wire
shapes, the email's literal text, the proposed records, and the sweep are in
`docs/research/2026-12-21-decision-queue.md` (`research`). The frozen sources, streamer "Group features"
(`:282-305`, `:707-716`), hook 16, and greenfield rung 13 (`:976-982`), predate record 0070 and are inputs: no custody
enum is built.

Non-goals: slice 8 (`init`, `upgrade`, arm64, TLS, the Navidrome import); a report path from music apps; smart
playlists; the mockup's other-lane findings, filed at approval; deploying or touching orpheus.

The work fails, even green, if a repair drops a member's star, rating, play, playlist entry, queue entry, or note; an
asked upload expires or loses its staged bytes; a member reads another member's username or address; a member acts on
another member's upload or reads an admin-only field; a refusal leaves a partial write; or a page hand-rolls a part
the component layer carries. Must-nevers: no task edits `BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md`, `.claude/**`, a
shipped migration, `corpus/cases/**`, or the `mockup` folder; no gated test calls a live service, MusicBrainz
included; no session touches orpheus; no member or admin string is added outside `copy.js`.

## Approaches

1. A schema task and a seams task land the tables, every operation, Detail, response field, and wire shape once;
   then one Go task per area on disjoint files, repairs as a journal in the one admitter, and a serial web lane that
   adopts the mockup's parts: the pick. It keeps a Go lane and a web lane launchable, as member-state's did.
2. Each feature adds its own operations: declined. Eleven operations would each touch `privilege.go`, `details.go`,
   `mount.go`, `openapi.yaml`, `deck.ts`, and `servewire.go`, and serialize.
3. Repairs edit files in place outside the admitter: declined. Record 0073 keeps one writer to the library, and a
   crash mid-rewrite would leave an album half retagged.
4. The streamer's custody enum and decision records: declined by record 0070 and Geoff's rulings.

## When it goes wrong

Every operation commits whole or not at all, and a refusal writes nothing. No write spans a MusicBrainz request
(record 0073): a release is fetched and scored before the write that records it. An ask's email is sent after its
write commits, outside it, once; a failed send is logged and the ask stands, as `mailStalled` does. A named release
the probe then cannot take is cleared, and the album goes back to whoever was deciding (call 5). A repair that fails
closes `refused` and leaves the album as it was; one cut short is finished from its journal at start, before any
admission.

Limits: a note, an answer, and an ask's note hold at most 1,000 characters; a release check waits at most 30 seconds
for MusicBrainz; `find_albums` answers at most 25 albums and `list_my_reports` at most 100; one open ask a submission,
one open report a member, album, and kind, and one unfinished repair an album. An asked upload keeps its reservation,
so the member's quota bounds the asks they can hold.

Spend: 45 percent all models and 9 Fable on 2026-12-21, resetting Dec 25, 11 pm America/Anchorage (`research`). The
21 tasks need 21 to 42 points, none on Fable.

## Run rules

| Cause | Rule |
| --- | --- |
| A done item no task can meet | Every claim is a literal from `copy.js`, a capture, `research`'s wire shapes, or a command run on `476198ea`; "Today" columns name what member-state's merge or `queue-seams` changes |
| A product call with no precedent | Term 4 |
| A draft left after a complete body | Each goal names the body's sections and the ready mark |
| An Ask pull request waits for Geoff's merge | "Merge terms" |
| A clause expires with CI pending | Minutes are a build plus one CI run plus the heavy lane; no task plans under 65 or over 90 |
| Shared files serialize the night | `queue-seams` lands every shared seam and response field; `Parent:` and `Hold:` keep tasks that share a file apart; the web lane is one chain |
| Shared slots | The chain keeps at most two of its own tasks working, and launches nothing while three `claude-sessions` rows whose `cwd` is under the repo's `.claude/worktrees/` read `working` (launch-hardening's rule and its reason) |
| The usage ceiling | The start prompt names 95 percent all models |

Start conditions, checked at launch:

1. `merged docs/specs/2026-12-19-member-state.md` prints `30 of 30 merged` (today `17 of 30`), since this chain shares
   member-state's web lane, `internal/intake/**`, `internal/ops/**`, `internal/notes/**`, and `servewire.go`.
2. `merged docs/specs/2026-12-21-launch-hardening.md` names neither `share-store` nor `removal-cleanup` as `open:`
   (today both), so migrations 0022 and 0023 and the store tests are on master before 0024. The rest of that chain may
   still run; "The partition" keeps this one off its files.
3. `ls web/src/lib/components/{Menu,ListRow,Thumb,Sleeve,EmptyState}.svelte web/src/lib/copy/memberstate.ts` lists
   six files (today six `cannot access` lines), and `grep -rln 'OpGetMe' internal/ops` lists member-state's `get_me`
   (today nothing), which `queue-seams` and `reports` extend.
4. Master is green; this spec is approved and committed with the `mockup` folder at `76f15635` or later; "Steps for
   Geoff's session" are done; the usage reading is under 95 percent.

## Merge terms

Geoff's advance word in this chain's tab: "Launch and merge each task as the decision-queue spec's Merge terms
allow." A restarted chain session asks again. With the word, a tick applies these terms in place of `chains.md` "A
tick" step 3's `"openFindings":0` and step 6's stop for a short `task-score`, at step 4, to each task that is `done` or
`blocked` with an open, non-draft pull request `<n>`. A child launches only after its parent and every task its
`Hold:` line names have merged, and branches from master then.

1. `gh pr checks <n> --repo glw907/dubplate` exits 0 on the head commit, or, for a change to `docs/` alone, which CI
   skips, reports no checks and `gated <n>` prints `ok`.
2. `taskscore <n>` prints `"verdict":"accept"` and `"unmet":0`, and `reviewed <n>` prints `same`.
3. `outpr <n> <task>` prints nothing, and `barredpr <n>` prints nothing.
4. `## For Geoff` holds no major item: a security finding rated High or above, an unmet goal item, a record other than
   0100 to 0102, an unnamed change to what a member or admin sees beyond the goal and the calls, a step left
   undone, or a Files amendment to a barred path or a product file another task here does not name. A product call is
   minor when the session took the option cheapest to undo and names the one passed over; a Files amendment to a
   test, fixture, or wiring file is minor when no path inside the list avoids it, as Geoff ruled for member-state on
   2026-12-18.

An Ask task merges with `gh pr merge <n> --repo glw907/dubplate --merge` after `building-from-specs` "Merging" step 1
and step 2's checks, then steps 4 and 5; a Show task runs `claude-show-merge` first and on exit 1 merges by these
terms. A conflicting pull request is sent back once by `chains.md` step 6. A failed term, or a helper that prints
`error:`, holds that pull request and its children only; the loop ends only when no task works, none can launch, and
every ready pull request fails a term. The chain commits nothing to master; minor items go into the sitting note.

The reviewer's verdict quotes the commit it read, and the body quotes it as `Reviewed <sha>`. The helpers, run from
the main checkout:

```bash
spec=docs/specs/2026-12-21-decision-queue.md; research=docs/research/2026-12-21-decision-queue.md; R=glw907/dubplate
files() { sed -n "/^Name: $1\$/,/^Parent:/p" "$spec" | grep -E '^(Files|Exempt):' | grep -o '`[^`]*`' | tr -d '`'; }
barred() { sed -n '/^Barred:/p' "$spec" | grep -o '`[^`]*`' | tr -d '`'; }
body() { gh pr view "$1" --repo "$R" --json body --jq .body; }
headsha() { gh pr view "$1" --repo "$R" --json headRefOid --jq .headRefOid; }
section() { body "$1" | awk -v h="## $2" '/^## /{on=($0==h); next} on'; }
taskscore() { body "$1" | sed -n 's/.*<!-- task-score \(.*\) -->.*/\1/p' | jq -ce '{verdict,openFindings,unmet}' 2>/dev/null || echo "error: no task-score"; }
reviewed() { local b h; b=$(body "$1" | grep -o '"reviewedSha": *"[0-9a-f]\{40\}"' | grep -o '[0-9a-f]\{40\}'); h=$(headsha "$1"); if [ -z "$b" ] || [ -z "$h" ]; then echo "error: empty read"; elif [ "$b" != "$h" ]; then echo "differs: $b $h"; elif body "$1" | grep -qF "Reviewed $h"; then echo same; else echo "error: no Reviewed $h line"; fi; }
outpr() { local g d p x ok; mapfile -t g < <(files "$2"); [ "${#g[@]}" -gt 0 ] || { echo "error: no Files for $2"; return 1; }; d=$(gh pr diff "$1" --repo "$R" --name-only) && [ -n "$d" ] || { echo "error: no diff for $1"; return 1; }; while read -r p; do ok=; for x in "${g[@]}"; do [[ $p == $x ]] && { ok=1; break; }; done; [ -n "$ok" ] || echo "$p"; done <<< "$d"; }
barredpr() { local g d p x; mapfile -t g < <(barred); [ "${#g[@]}" -gt 0 ] || { echo "error: no Barred line"; return 1; }; d=$(gh pr diff "$1" --repo "$R" --name-only) && [ -n "$d" ] || { echo "error: no diff for $1"; return 1; }; while read -r p; do for x in "${g[@]}"; do [[ $p == $x ]] && { echo "$p"; break; }; done; done <<< "$d"; }
merged() { local b t n=0 all=0; b=$(gh pr list --repo "$R" --state merged --limit 300 --json body --jq '.[].body'); for t in $(sed -n 's/^Name: //p' "$1"); do all=$((all+1)); if grep -qF "From spec $1, task $t." <<< "$b"; then n=$((n+1)); else echo "open: $t"; fi; done; echo "$n of $all merged"; }
```

## The partition

These globs are launch-hardening's `Files:` lines for its tasks after `share-store` and `removal-cleanup`, which start
condition 2 waits for. No task here changes a path they match, and `barredpr` and `inbarred` read this line.

Barred: `internal/share/**`, `internal/subsonic/**`, `internal/serve/**`, `internal/apppass/**`, `internal/copies/**`, `systemd/**`, `cmd/dubplate-server/doctor.go`, `cmd/dubplate-server/doctor_test.go`, `cmd/dubplate-server/doctorrows_test.go`, `cmd/dubplate-server/playbackwire.go`, `docs/decisions/0093-*.md`, `docs/decisions/0094-*.md`

## Sources

| Claim | Label and source |
| --- | --- |
| The probe scores only a requested release and accepts one that pairs whole | source: `internal/intake/probe.go:189-226,267-269,282-295` |
| A release is fetched by id and refused as not found or unavailable | source: `internal/engine/musicbrainz/client.go:67-73,322` |
| A held submission's hold restarts when `updated_at` moves | source: `internal/intake/sweep.go:113-145` |
| Cleanup and the startup pass list the states that keep staged bytes | source: `internal/intake/cleanup.go:170-178`, `startup.go:80-90` |
| intake mails every live admin outside a write | source: `internal/intake/sweep.go:197-224` |
| The search index follows inserts only | source: `internal/store/migrations/0018_search.sql:16-34` |
| Member state cascades off the catalog's rows | source: `0021_member_state.sql`; record 0089 |
| Lossy copies survive a retag | source: `internal/copies/path.go`, package comment |
| Every Detail needs a `deck.ts` line; copy modules import nothing | source: `web/scripts/gates/deck-coverage.ts` check 1b; probe in `research` |
| A shipped migration cannot change | source: `internal/store/schema_test.go` pins each file's hash; record 0059 |
| Each page rule and part | documented: `mockup` `COMPOSITION.md` and `proposed-components.css`, measured by `measure.mjs` (`mockup` `README.md`) |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| A repair can update rows in place and rename one directory under a journal without losing member state, the least proven | `repair-journal`'s claim 2, and the deferred-key probe in `research`; `repair-journal` launches as soon as `queue-schema` and `extras-layout` merge |
| Equal track counts pair whole, so the synchronous count check settles an admin's named release | `pairsWhole` and the assignment's note (`research`, "Code read") |
| The member-state parts the pages adopt exist with the names `COMPOSITION.md` gives | start condition 3 |
| One task writes the migration | `queue-schema` alone |

## Files

Each search's command, count, and hits are in `research`, "Searches behind the file list". `queue-schema` writes the
migration, the owners, and the layers row; `queue-seams` writes every operation's name, privilege, Detail, deck line,
response field, wire shape, mount line, and a stub in the file its handler task owns. Each handler task then owns its stub's file and
its package's files. The web lane edits `web/src/**` in one chain.

## Commands against the denials log

`research` lists the 19 refusals since 2026-11-21. Tasks edit with the Edit tool, mutation proofs included, never
reset, and keep to their own worktree. Only the chain session merges.

## Calls Claude made

1. An ask is a submission in a new state, `asked`, plus an open `queue_items` row; a report is a `queue_items` row
   naming an album and optional track (record 0101, hook 16). The column-on-submissions option was passed over.
2. `asked` joins `states` but not `heldStates`, so no sweep expires it; it joins cleanup's and the startup pass's
   lists, so its staged bytes stay. Only an admin's move and the uploader's cancel leave it; a startup pass that finds
   its bytes gone expires it and closes its ask `gone`. Asking is open only from `pushed_back`.
3. Handing back moves `asked` to `pushed_back`, whose new `updated_at` restarts the full hold.
4. A named release is a bare id or a `https://musicbrainz.org/release/<uuid>` link (`beta.` and a trailing path
   allowed), the whole UUID present. The operation fetches it on the foreground lane, outside any write, within 30
   seconds, and refuses an unknown release, an unreachable MusicBrainz, a release the target collection holds, and a
   track count other than the upload's audio files'. An uploader's release must also score `ActionApply` against the
   files, as the probe scores any lookup, or it is refused with `release_weak` (`err_named_weak`) (ruling 9); an
   admin's needs only the count, folder-admit's rule, since equal counts pair whole. A release that passes is stored
   as `requested_release_id` in the write that moves the submission to `matching`, and the probe scores only it, by
   the rule of whoever named it: an open ask with `named_by` set marks an admin's, and a folder-admit run keeps the
   operator's.
5. A named release that passed the check but that the probe does not take (no candidate meets the rule,
   `match_unavailable`, or MusicBrainz is down) is cleared. An uploader's upload returns to `pushed_back` with the
   event reason `named_dropped`, which `get_submission` answers as `named_dropped` (`copy.js` `named_dropped`). An
   admin's returns the submission to `asked`, its ask still open with `named_by` and `named_dropped_at`, which
   `list_waiting` answers as `dropped_by` (`ask_dropped`). An admin's `release` move leaves the ask open until the probe
   takes the release, so the uploader reads `settled_release` only then. A later "Look it up again" scores normally,
   since no request remains.
6. "Don't add it", `change_release`, and `move_album` take the re-authentication gate of `internal/ops/admin`, as a
   settings write does (`copy.js` `reauth`); the other moves are undoable and do not. `intake` may not import
   `auth`, so `queue-seams` hands the check to `intake.Config` in `servewire.go`.
7. A note is required to hand back, reject, and answer, and optional to ask and dismiss (`mockup` call 9); the page
   checks first, and the server refuses a blank one as `invalid_request` with no Detail, which no page can reach.
   `back_hint`'s days are `list_waiting`'s `hold_days`, the hold rounded up to whole days.
8. Each fixed refusal a page shows is one of ten Details whose `deck.ts` line is `copy.js`'s string (`research`, "Wire
   shapes"). The three whose strings take arguments carry no Detail, since `API_DETAILS` holds flat strings that
   `feedback.ts` looks up generically: a track-count mismatch answers `invalid_request` with `tracks`; an item another
   admin decided answers `conflict` with `decided`; an ask its uploader cancelled or whose files are gone answers
   `conflict` with Detail `not_waiting` and `closed` (`outcome`, `who`). The page renders `err_no_match`,
   `err_taken` with its `err_taken_*` line, `err_cancelled`, or `err_files_gone` from `QUEUE`.
9. `DecideAsk` checks in this order, each answer writing nothing: an unknown submission is `not_found`; an ask closed
   `cancelled` or `gone` answers `not_waiting` with `closed`; an ask another admin closed, or whose release another
   admin named and the probe is checking, answers `decided`; a submission not `asked` answers `not_waiting`; `reject`
   needs a recent sign-in; `back` and `reject` need a note; `unlisted` checks the names as `route_unlisted` does; and
   `release` runs call 4's check.
10. Every other new string lives in `web/src/lib/copy/queue.ts` (`QUEUE`), which imports nothing; a string a shipped
    module holds is read from there (`research`, "Where copy.js's 196 keys live").
11. The email goes to every live admin, its link `<public origin><prefix>/waiting-on-you#ask-<submission id>`; with
    no note, the note line and its blank line are left out; the track count is the upload's audio files.
12. The header count is `get_me`'s `waiting` for an admin, the count of what `list_waiting` shows that admin, so the
    header makes no second request.
13. `list_waiting` shows every admin every open ask whose submission is `asked`, a removed member's included, and the
    reports on albums the admin's own viewer sees; record 0091 hides a removed member's rows only from members.
14. `find_albums` and `report_problem` read albums under the caller's viewer. A member's `find_albums` row holds no
    collection, adder, admission time, release line, or repair; an admin's adds them.
15. Repairs run in the admitter after every waiting admission (record 0102); a `cover` repair is queued by the
    admitter for an album whose kept cover's hash differs from `albums.cover_hash` (#333), and rebuilds `cover.jpg`
    from it (#371).
16. A release repair pairs the album's track rows with the release through the matcher, in the operation, and stores
    the applied fields on the repair row (record 0077's form), so the repair sends MusicBrainz nothing.
17. The fill lists an album under a release repair beside the accepted albums, reading its files in the library, so
    the new release gets a cover row; the repair waits on that walk at most `coverWait`, as admission does, and a cover
    found later is a `cover` repair.
18. A moved album keeps its release, its cover row, and its files' bytes; Unlisted music to Library needs a release.
    `tracks` references `albums (id, collection_id)`, so the move's write sets `PRAGMA defer_foreign_keys = ON`; a
    probe shows a plain update refused and the deferred one committed with a star kept (`research`). The two choices
    are the route collections' names from the store, so no label is new.
19. A fix opened from a report stores the report only as `album_repairs.report_id`; the report stays open until an
    admin answers or dismisses it.
20. An artist no album credits after a repair keeps its row; browse reads artists through `album_artists`.
21. Migration 0024 adds update triggers that keep `search_index` with a renamed album or track.
22. Image extensions: `.jpg`, `.jpeg`, `.png`, `.gif`, `.webp`, `.bmp`, `.tif`, `.tiff`, case-insensitive; kept
    extras keep their path made portable, images under `Artwork/`, and a clash takes admission's numbering. The
    dropped list is computed on read from the extras' rows, so no column is added.
23. `rel` is the release's title, label, and year (`research`).
24. Every task builds on Opus except `fe-queue-parts`, whose changes this spec names; no task touches a sign-in path.
25. The upload page's release scenes are two tasks, `upload-release` and `upload-named`, since the mockup's update
    took them to ten scenes.

The mockup `README.md`'s 22 calls hold as written; each lands here:

| Mockup call | Lands in | Flag |
| --- | --- | --- |
| 1 count on the bar, 2 Report a problem beside Sign out, 22 its current-page bar | `queue-header` | |
| 3 an ask's optional note, 4 the expiry line, 5 the release field under the fold, 6 cancel only while waiting | `asks`, `upload-ask`, `upload-release` | |
| 7 the full hold on hand-back, 8 the reject confirm, 9 the required notes, 11 one list oldest first | calls 3, 6, 7; `waiting-page`, `waiting-moves` | |
| 10 reports send no email, 21 the email's track count and note | call 11, `ask-mail` | |
| 12 two collections, Library needs a release | call 18, `album-moves` | |
| 13 a select for the track, 14 a repeat report refused, 18 the kinds' words | `reports`, `report-page` | |
| 15 answers shown whole, 20 the quiet empty lines | the page tasks | |
| 16 outcomes name the admin | `ask-decisions`, `reports` | For Geoff: a member sees which admin decided |
| 17 the dropped list, 19 a release change's progress | `extras-layout`, `release-repair`, `waiting-fixes` | |

## Backlog sweep

Scoped to `### queue` and the On touch items the Files lines match, by `standards:backlog-sweep`'s scoped method run by
hand. `check-backlog --due` printed `BACKLOG.md:1288: #221 carries no date`, so a full sweep is due. Approval lands
these verdicts; `research` gives the evidence.

| Item | Verdict |
| --- | --- |
| #188 | fold: `named-release`, `ask-decisions`, `release-repair` |
| #331 | fold: `album-moves`, `release-repair`, `reports` (`find_albums`) |
| #333, #371 | fold: `repair-journal` |
| #373 | fold: `extras-layout` |
| #45, #50 | keep: lyrics and radio; slice 8 |
| #357 | taken by member-state's `held-mark` |
| 27 On touch items (`research`) | keep |

Backlog filings at approval, from `research`: the four other-lane findings; the `queue` header's "Amended by" line
gains this spec, and the milestone closes when slice 8's spec lands.

## Proposed records

`research`, "Proposed records", holds each in full. Approval accepts them, and the task named writes each as
`Accepted` in its first commit.

| Record | Choice |
| --- | --- |
| 0100, `extras-layout` | Images under `Artwork/`, rip logs and booklets kept, every other extra dropped and named; supersedes 0081 |
| 0101, `queue-schema` | One `queue_items` table for asks and reports; an asked upload sits in `asked`, which no sweep expires |
| 0102, `queue-schema` | Repairs journal in `album_repairs` and run in the one admitter, updating rows in place so every id stays |

## Tasks

Stops: every merge is covered by Geoff's advance word, so the chain stops only where a merge term fails. The Go spine:
`queue-schema`, then `queue-seams` (after `extras-layout`), then `named-release`, `asks` (after `named-release`), and
`reports` (after `ask-decisions` and `ask-mail`); `asks` frees `ask-mail` and `ask-decisions`. `repair-journal`
follows `queue-schema` after `extras-layout`, then `album-moves`, then `release-repair`. The web lane is one chain:
`fe-queue-parts`, `queue-header`, `upload-ask`, `upload-release`, `upload-named`, `waiting-page`, `waiting-moves`,
`waiting-reports`, `report-page`, `waiting-fixes`, each also waiting on the Go task it reads.

| Task | Tier | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
| `queue-schema` | ask | none | none | 85 | web-auth-security | Opus |
| `extras-layout` | ask | none | none | 85 | web-auth-security | Opus |
| `queue-seams` | ask | `queue-schema` | `extras-layout` | 90 | web-auth-security | Opus |
| `named-release` | ask | `queue-seams` | none | 90 | web-auth-security | Opus |
| `asks` | ask | `queue-seams` | `named-release` | 90 | web-auth-security | Opus |
| `ask-mail` | ask | `asks` | none | 70 | web-auth-security | Opus |
| `ask-decisions` | ask | `asks` | none | 90 | web-auth-security | Opus |
| `reports` | ask | `queue-seams` | `ask-decisions`, `ask-mail` | 90 | web-auth-security | Opus |
| `repair-journal` | ask | `queue-schema` | `extras-layout` | 90 | web-auth-security | Opus |
| `album-moves` | ask | `repair-journal` | `queue-seams` | 85 | web-auth-security | Opus |
| `release-repair` | ask | `album-moves` | `reports`, `named-release` | 90 | web-auth-security | Opus |
| `fe-queue-parts` | show | none | none | 90 | svelte, daisyui-a11y, visual-verifier | Sonnet |
| `queue-header` | ask | `reports` | `fe-queue-parts` | 85 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `upload-ask` | ask | `ask-decisions` | `queue-header`, `extras-layout` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `upload-release` | ask | `named-release` | `upload-ask` | 85 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `upload-named` | ask | `named-release` | `upload-release` | 80 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `waiting-page` | ask | `ask-decisions` | `upload-named`, `reports` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `waiting-moves` | ask | `waiting-page` | none | 80 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `waiting-reports` | ask | `waiting-moves` | none | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `report-page` | ask | `reports` | `waiting-reports` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `waiting-fixes` | ask | `release-repair` | `report-page`, `album-moves` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |

The critical path, `queue-schema`, `queue-seams`, `named-release`, `asks`, `ask-decisions`, `reports`, `queue-header`,
then the web lane from `upload-ask` to `waiting-fixes`, plans 1,315 minutes; the 21 tasks plan 1,825. Three tasks can
launch at the first tick, and the two-slot rule takes two. Every task but `fe-queue-parts` touches an Ask-only glob.

`standards:diff-reviewer` reads every task. Go tasks build test-first with mutation proofs and load
`go-conventions`. Outside input is every `/api/v1` operation's body, a pasted release string, and every MusicBrainz
answer; nothing trusts them, and an id reaches a row only through its owner's check under the caller's viewer. A new
operation's privilege, Detail, deck line, response field, and wire shape are `queue-seams`'s; no later task edits
`privilege.go`, `details.go`, `errors.go`, `mount.go`, or `openapi.yaml`. A gated test reaches MusicBrainz only through
an `httptest` server. A member-facing `by` or `who` is checked with a fixture admin whose username differs from their
display name, and the answer holds the display name and no username.

A `-run` pattern names one test, whose subtests carry the cases; `\|` is a shell pipe; `T` is the task's name and `B`
is `$(git merge-base origin/master HEAD)`. A test in a package that does not exist prints `directory not found` today,
and one in a package that does prints `[no tests to run]`. Each "tests can fail" row names each mutation with the test
that must fail.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passed on the head | `bash scripts/gate.sh --merge`, by `dubplate-build` "Full-suite home"; then `gated <n>` | not run | `ok`: a `--merge` run on the head exited 0 in the gate's own run record |
| CI passes on the head | `gh pr checks <n>` | no pull request | exit 0 |
| The review read the head | `reviewed <n>` | no pull request | `same` |
| Changes stay in Files | `outside "$T"` | nothing | nothing |
| The partition holds | `inbarred` | nothing | nothing |
| The ledgers and the design are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude corpus/cases docs/research/2026-12-21-decision-queue-mockup; git diff --diff-filter=DMR --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The exclusions only shrink | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| No Go test reaches the network | `nonet $(pkgs "$T")`, for a task whose `Packages:` line names any | one `ok` line a package | one `ok` line a listed package, none `[no test files]`, and no `--- SKIP` |
| Owners and layers hold | `go test ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `go test ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |
| Each listed mutation fails its test | `fails <n> "$T"` | no pull request | `<k> of <k>`, `k` at least 1, and no `unproven:` line; a mutation whose run panics is unproven |

The helpers, beside those under "Merge terms":

```bash
outside() { mapfile -t x < <(files "$1" | sed 's/^/:(exclude,glob)/'); git diff --name-only "$B" -- . "${x[@]}"; }
inbarred() { mapfile -t x < <(barred | sed 's/^/:(glob)/'); git diff --name-only "$B" -- "${x[@]}"; }
pkgs() { sed -n "/^Name: $1\$/,/^### /p" "$spec" | sed -n 's/^Packages: //p' | grep -o '`[^`]*`' | tr -d '`'; }
listed() { sed -n "/^Name: $1\$/,/^### /p" "$spec" | grep 'The tests can fail' | grep -oE '`[a-z0-9-]+` \(`Test[A-Za-z0-9_]+`\)' | tr -d '`()'; }
fails() { local ok=0 all=0 name test; while read -r name test; do all=$((all+1)); if section "$1" Proofs | awk -v m="$name" -v t="$test" '/^#* *Mutation: /{s=$0; sub(/^#* *Mutation: /,"",s); on=(s==m); next} on && /^panic: / {p=1} on && $0 ~ ("--- FAIL: " t "([/ ]|$)") {hit=1} END{exit !(hit && !p)}'; then ok=$((ok+1)); else echo "unproven: $name"; fi; done < <(listed "$2"); [ "$all" -gt 0 ] || { echo "error: no listed mutations for $2"; return 1; }; echo "$ok of $all"; }
gated() { local h; h=$(headsha "$1"); [ -n "$h" ] || { echo "error: empty read"; return 1; }; if jq -se --arg h "$h" 'any(.[]; .kind=="gate" and .head==$h and .gate=="bash scripts/check.sh --merge" and .exit==0)' ~/.local/state/cairn-run-gate/runs.jsonl >/dev/null; then echo ok; else echo "no gate run on $h"; fi; }
firstrec() { c=$(git log --reverse --format=%H "$B"..HEAD | head -1); git show "$c:$(git ls-files "docs/decisions/$1-*.md")" | grep -A2 '^## Status'; }
recmatch() { local f d r; f=$(git ls-files "docs/decisions/$1-*.md"); d=$(awk -v h="### $((10#$1))." 'index($0,h)==1{on=1;next} /^### /{on=0} on&&/^`## Decision`/{grab=1; sub(/^`## Decision` /,"")} grab&&/^$/{exit} grab{print}' "$research" | tr '\n' ' ' | tr -s ' ' | sed 's/ $//'); [ -n "$d" ] || { echo "error: no proposed record $1"; return 1; }; r=$(awk '/^## Decision$/{on=1;next} /^## /{on=0} on' "$f" | tr '\n' ' ' | tr -s ' ' | sed 's/^ //; s/ $//'); if [ "$r" = "$d" ]; then echo match; else echo "no match"; fi; }
nonet() { u=$(id -u); unshare -rn sh -c "ip link set lo up && exec unshare --map-user=$u --map-group=$u -U \
  env GOTOOLCHAIN=local GOPROXY=off go test -count=1 -v $*" 2>&1 | grep -E '^(ok|FAIL)|--- SKIP'; }
svstyle() { awk '/<style/{on=1} on{n+=gsub(/\{/,"{")} /<\/style>/{on=0} {m+=gsub(/[[:space:]](style=|style:)/,"&")} END{print n+0, m+0}'; }
stylegrowth() { local f a b c d r=0 i=0; while read -r f; do read -r a b < <(git show "$B:$f" 2>/dev/null | svstyle); read -r c d < <(svstyle < "$f"); [ "$c" -gt "$a" ] && r=$((r+c-a)); [ "$d" -gt "$b" ] && i=$((i+d-b)); done < <(git diff --name-only --diff-filter=AM "$B" -- ':(glob)web/src/**/*.svelte'); echo "style rules +$r, inline styles +$i"; }
cssgrowth() { git diff -U0 "$B" -- ':(glob)web/src/**/*.css' | grep -cE '^\+[^+].*\{'; }
newfiles() { git diff --diff-filter=A --name-only "$B" -- web/src/lib/components web/src/lib/upload web/src/routes; }
capdiff() { local f o; for f in "$1"/*.png; do [ -f "$2/${f##*/}" ] || { echo "missing: ${f##*/}"; continue; }; o=$(compare -metric AE "$f" "$2/${f##*/}" null: 2>&1); [ "$o" = "0 (0)" ] || [ "$o" = 0 ] || echo "${f##*/}"; done; }
copycheck() { (cd web && node --experimental-strip-types --no-warnings -e "
const fs=require('node:fs'),vm=require('node:vm');const ctx={};
vm.runInNewContext(fs.readFileSync('../docs/research/2026-12-21-decision-queue-mockup/copy.js','utf8')+';globalThis.C=C;',ctx);
const B={n:3,date:'December 28',who:'June',rel:'Super Ape, Island Records, 1976',site:'Wright Family',theirs:12,ours:11,whose:'your files',asks:3,reports:2,kind:'Wrong names',track:4,album:'Super Ape',days:7,coll:'Library',done:3,title:'Zion’s Blood',tracks:10,year:1976};
const SS=[B,{...B,n:1,asks:1,reports:1,tracks:1,theirs:1,days:1,done:1},{...B,asks:3,reports:0,track:null},{...B,asks:0,reports:2,track:''}];
const args=(f,S)=>{const m=f.toString().match(/^\(?([^)=]*)\)?\s*=>/);return (m?m[1]:'').split(',').map(s=>s.trim()).filter(Boolean).map(p=>S[p]);};
const re=new RegExp(process.argv[1]);
import('./src/lib/copy/queue.ts').then(m=>{const M=m.QUEUE||{};let bad=[],n=0;for(const k of Object.keys(ctx.C).filter(k=>re.test(k))){n++;const a=ctx.C[k],b=M[k];const same=(typeof a==='function')?SS.every(S=>{try{return typeof b==='function'&&a(...args(a,S))===b(...args(a,S))}catch(e){return false}}):JSON.stringify(a)===JSON.stringify(b);if(!same)bad.push(k)}console.log(bad.length?'copycheck: '+bad.length+' of '+n+' differ: '+bad.join(' '):'copycheck: '+n+' keys match')}).catch(e=>console.log('copycheck: error: '+e.code))
" "$1"); }
detailcheck() { (cd web && node --experimental-strip-types --no-warnings -e "
const fs=require('node:fs'),vm=require('node:vm');const ctx={};
vm.runInNewContext(fs.readFileSync('../docs/research/2026-12-21-decision-queue-mockup/copy.js','utf8')+';globalThis.C=C;',ctx);
const D={not_a_release_link:'err_not_link',no_such_release:'err_no_release',release_weak:'err_named_weak',release_held:'err_twin',musicbrainz_unreachable:'err_mb_down',not_waiting:'err_ask_gone',album_busy:'err_busy_files',needs_release:'err_move_release',album_gone:'rp_err_gone',already_reported:'rp_err_twice'};
import('./src/lib/copy/deck.ts').then(m=>{const M=m.API_DETAILS||{};const bad=Object.entries(D).filter(([d,k])=>M[d]!==ctx.C[k]).map(([d])=>d);console.log(bad.length?'detailcheck: '+bad.length+' of 10 differ: '+bad.join(' '):'detailcheck: 10 details match')})
"); }
```

A goal names its claims by task and number and points at this spec's tables rather than quoting them, so it stays
under 4,000 characters. Each goal also holds: the body carries the `From spec` line, `## Gate`, `## Proofs`, `## Review`
with `Reviewed <sha>`, and the `task-score` comment, and the pull request is ready. `## Proofs` opens each mutation
with `Mutation: <name>` and the named test's output.

### Task 1: `queue-schema`

Name: queue-schema
Tier: ask
Files: `docs/decisions/0101-*.md`, `docs/decisions/0102-*.md`, `internal/store/migrations/0024_decision_queue.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `internal/queue/doc.go`, `internal/catalog/search_rename_test.go`, `internal/archtest/layering_test.go`
Parent: none
Packages: `./internal/store/`, `./internal/catalog/`, `./internal/archtest/`, `./cmd/dubplate-server/`

Records 0101 and 0102 first. Migration 0024 adds `queue_items`: `id`, `kind` (`ask` or `report`), `user_id`, an
ask's `submission_id` and its `named_by`, `named_at`, and `named_dropped_at` (call 5), a report's `album_id` and
optional `track_id` (each `ON DELETE CASCADE`) and `report_kind` (the five), `note`, `opened_at`, and on close
`closed_at`, `outcome`, `admin_id`, and `answer`. An ask's outcomes are `release`, `unlisted`, `back`, `reject`,
`cancelled`, and `gone`, and a report's `answered` and `dismissed`; CHECKs tie each kind's columns and outcomes,
require `closed_at` and `outcome` together, and hold `note` and `answer` to 1,000 characters; partial unique indexes
allow one open ask a submission and one open report a member, album, and kind. `album_repairs` holds the journal
record 0102 names: `album_id` (`ON DELETE CASCADE`), `kind` (`release`, `move`, `cover`), `admin_id`, an optional
`report_id`, `to_collection_id`, `release_candidate` (JSON), `state` (`waiting`, `building`, `open`, `done`,
`refused`), `from_dir`, `build_dir`, `final_dir` under `admission_moves`' path CHECKs, `files_total`, `files_done`,
`requested_at`, `at`; one unfinished repair an album and one `open` at a time. Update triggers keep `search_index` with
a renamed album or track (call 21). `tableOwners` names `internal/queue` and `internal/catalog`; `layers` gains
`internal/queue`, which imports none of `intake`, `ops`, `subsonic`, `serve`, `auth`, or `webapp`, and
`TestDecisionQueueLayers` checks the row against a canned listing, as `TestMemberStateLayers` does.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The records are the ones approved | `firstrec 0101`; `recmatch 0101`; `firstrec 0102`; `recmatch 0102`; `bash scripts/check-records.sh` | no such file, four times; `92 records checked, 0 problems.` | `Accepted`; `match`; `Accepted`; `match`; `0 problems.` |
| 2 | The schema holds its rules | `go test ./internal/store/ -run '^TestDecisionQueueSchema$' -v` | `[no tests to run]` | `--- PASS`: an ask with no submission, a report with no album, a kind outside the five, an ask closed `answered`, a report closed `release`, an outcome with no `closed_at`, a `closed_at` with no outcome, a 1,001-character note, and a 1,001-character answer are each refused; a second open ask for one submission and a second open report for one member, album, and kind are refused, and a new one after the first closes is not; deleting an album removes its reports and repairs; a second unfinished repair for one album and a second `open` repair are refused |
| 3 | Search follows a rename | `go test ./internal/catalog/ -run '^TestSearchFollowsRename$' -v` | `[no tests to run]` | `--- PASS`: after an album's and a track's titles change, a search for each old title finds nothing and each new title finds its row once |
| 4 | The layer forbids what it says | `go test ./internal/archtest/ -run '^TestDecisionQueueLayers$' -v` | `[no tests to run]` | `--- PASS`: the `internal/queue` row's violations over a listing of `intake`, `ops`, `subsonic`, `serve`, `auth`, and `webapp` are every one of them |
| 5 | The tests can fail | `fails <n> queue-schema` | no pull request | `3 of 3`: `no-open-unique` (`TestDecisionQueueSchema`), `insert-only-trigger` (`TestSearchFollowsRename`), `queue-row-forbids-nothing` (`TestDecisionQueueLayers`) |

### Task 2: `extras-layout`

Name: extras-layout
Tier: ask
Files: `docs/decisions/0100-*.md`, `docs/decisions/0081-*.md`, `internal/catalog/layout.go`, `internal/catalog/layout_test.go`, `internal/intake/admit.go`, `internal/intake/admit*_test.go`, `internal/intake/extras*.go`, `internal/intake/folder_test.go`, `internal/intake/service.go`, `internal/intake/service_test.go`, `internal/ops/submissions.go`, `internal/ops/opshttp/openapi.yaml`, `internal/ops/opshttp/submissions_test.go`, `internal/ops/opshttp/document_test.go`
Parent: none
Packages: `./internal/catalog/`, `./internal/intake/`, `./internal/ops/opshttp/`

Record 0100 first, and 0081's status line becomes `Superseded by 0100`, its only change. `catalog.ExtraPlace(rel)`
returns a kept extra's place and whether it is kept, by call 22, and replaces `ExtraPath`; admission copies only kept
extras, for uploads and folder-admit runs alike. `get_submission` and `list_submissions` answer `dropped_extras` for an
album, in manifest order.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The record is the one approved | `firstrec 0100`; `recmatch 0100`; `sed -n '/^## Status/{n;n;p}' docs/decisions/0081-*.md`; `bash scripts/check-records.sh` | no such file; no such file; `Accepted`; `0 problems.` | `Accepted`; `match`; `Superseded by 0100`; `0 problems.` |
| 2 | Admission lays extras out | `go test ./internal/intake/ -run '^TestExtrasLayout$' -v` | `[no tests to run]` | `--- PASS`, for an upload and for a folder-admit run each: an album with `folder.jpg`, `scans/back.PNG`, `cover.jpg`, `rip.log`, `booklet.pdf`, `album.cue`, `notes.txt`, and `info.nfo` admits with exactly `Artwork/folder.jpg`, `Artwork/scans/back.PNG`, `Artwork/cover.jpg`, `rip.log`, and `booklet.pdf` beside its tracks and the server's `cover.jpg`, which holds the library's picture; `get_submission` and `list_submissions` each answer `dropped_extras` `["album.cue","notes.txt","info.nfo"]` |
| 3 | The place is fixed | `go test ./internal/catalog/ -run '^TestExtraPlace$' -v` | `[no tests to run]` | `--- PASS`, literal rows for each extension in call 22 in upper and lower case, `.log`, `.pdf`, `.cue`, `.txt`, a name with no extension, and a path whose sanitized name would change its extension |
| 4 | The document names the field | `grep -c 'dropped_extras' internal/ops/opshttp/openapi.yaml` | `0` | at least `1`, and the document test passes |
| 5 | The tests can fail | `fails <n> extras-layout` | no pull request | `4 of 4`: `cue-kept` (`TestExtrasLayout`), `image-at-top` (`TestExtrasLayout`), `run-path-skips-place` (`TestExtrasLayout`), `case-sensitive` (`TestExtraPlace`) |

### Task 3: `queue-seams`

Name: queue-seams
Tier: ask
Files: `internal/ops/privilege.go`, `internal/ops/privilege_test.go`, `internal/ops/details.go`, `internal/ops/errors.go`, `internal/ops/errors_test.go`, `internal/ops/submissions.go`, `internal/ops/queue.go`, `internal/ops/repairs.go`, `internal/ops/me*.go`, `internal/ops/opshttp/**`, `internal/ops/admin/reauth*.go`, `internal/notes/notesops/**`, `internal/intake/intake.go`, `internal/intake/askops.go`, `internal/intake/releaseops.go`, `internal/intake/decideops.go`, `internal/intake/moveops.go`, `internal/intake/retagops.go`, `internal/queue/queueops/**`, `web/src/lib/copy/deck.ts`, `cmd/dubplate-server/servewire.go`, `internal/archtest/layering_test.go`
Parent: queue-schema
Hold: extras-layout
Packages: `./internal/ops/`, `./internal/ops/opshttp/`, `./internal/queue/queueops/`, `./cmd/dubplate-server/`

Every operation, privilege, Detail, response field, and wire shape of `research`, "Wire shapes", lands here once,
with the OpenAPI document: `expires_at`, `named_release`, `named_dropped`, and `ask` on a submission, `waiting` on
`get_me`, and each new operation's request and answer. `ops.Submissions` gains `AskAdmin`, `NameRelease`, and
`DecideAsk`; `ops.Queue` holds `ListWaiting`, `FindAlbums`, `ReportProblem`, `ListMyReports`, `AnswerReport`, and
`DismissReport`; `ops.Repairs` holds `ChangeRelease` and `MoveAlbum`, which `intake` implements. `NewMount` takes the
two new interfaces at its one call. `ops.Error` gains `Tracks`, `Decided`, and `Closed`, written only by call 8's
refusals, and `intake.Config` gains the re-authentication check of call 6. Each method is a stub in the file its
handler task owns (the five `intake/*ops.go` files, and `queueops/waiting.go` and `queueops/reports.go`), answering
`unavailable` with reason `not built yet`; each new response field is answered empty until its task fills it.
`deck.ts` gains each Detail's line as `copy.js`'s string; `layers` gains `internal/queue/queueops`, which imports none
of `subsonic`, `serve`, `auth`, or `webapp`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Every operation is mounted under its privilege | `go test ./internal/ops/opshttp/ -run '^TestQueueOperations$' -v` | `[no tests to run]` | `--- PASS`, one subtest an operation for the eleven: a member's call to each admin operation answers `forbidden`; each stub answers `unavailable`; the document lists each with the request and answer fields `research` names, and the new fields of `get_submission`, `list_submissions`, and `get_me` |
| 2 | The errors carry their fields | `go test ./internal/ops/opshttp/ -run '^TestQueueErrorFields$' -v` | `[no tests to run]` | `--- PASS`: a track-count refusal answers `invalid_request` with `"tracks":{"release":12,"upload":11}` and no `detail`; a decided item answers `conflict` with `"decided":{"by":"June","outcome":"unlisted"}` and no `detail`; a cancelled ask answers `conflict`, `detail` `not_waiting`, and `"closed":{"outcome":"cancelled","who":"Mara"}`; `release_weak` carries none of the three |
| 3 | Each Detail's line is `copy.js`'s | `detailcheck`; `(cd web && node scripts/gates/deck-coverage.ts)` | `detailcheck: 10 of 10 differ: ...`; passes | `detailcheck: 10 details match`; passes |
| 4 | The tests can fail | `fails <n> queue-seams` | no pull request | `3 of 3`: `admin-op-as-member` (`TestQueueOperations`), `field-undocumented` (`TestQueueOperations`), `tracks-dropped` (`TestQueueErrorFields`) |

### Task 4: `named-release`

Name: named-release
Tier: ask
Files: `internal/intake/releaseops.go`, `internal/intake/release*.go`, `internal/intake/release*_test.go`, `internal/intake/probe.go`, `internal/intake/probe*_test.go`, `internal/intake/service.go`, `internal/intake/service_test.go`
Parent: queue-seams
Packages: `./internal/intake/`

#188's uploader path, by calls 4 and 5 and ruling 9. `NameRelease` refuses another member's upload and a folder-admit
run's as `not_found`, an upload in any state but `pushed_back` as `not_waiting`, and the rest by call 8, each writing
nothing. The release check (parse, fetch, twin, count, and for an uploader the score) is one unexported function
`ask-decisions` and `release-repair` call. `get_submission` answers `named_release` while the named release is
checking or found, and `named_dropped` after call 5 drops it.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The uploader names a release | `go test ./internal/intake/ -run '^TestNameRelease$' -v` | `[no tests to run]` | `--- PASS`, against an `httptest` MusicBrainz: an unknown id answers `no_such_release`; a server answering 503, and one silent past 30 seconds on a fake clock, `musicbrainz_unreachable`; a release Library holds `release_held`; a 12-track release on 11 files `invalid_request` with `tracks` 12 and 11 and no Detail; an 11-track release of other titles and lengths `release_weak`; another member's upload `not_found`; an upload `matching`, `match_unavailable`, `check_unfinished`, and `asked` each `not_waiting`; each leaves the upload's state and `requested_release_id` as they were; the right 11-track release moves it to `matching` with the id stored, the probe accepts it, and `get_submission` answers `named_release` `Black Ark Dubplates, Vol. 2, Pressure Sounds, 2019` |
| 2 | Links parse strictly | `go test ./internal/intake/ -run '^TestReleaseFromPaste$' -v` | `[no tests to run]` | `--- PASS`, literal rows: a bare id, `https://musicbrainz.org/release/<id>`, the `beta.` host, and a trailing `/discids` give the id; `musicbrainz.org/artist/9f5ad2c4`, an artist link with a whole UUID, a release link with 31 hex digits, another host, `http://`, and an id with a bad character are each `not_a_release_link` |
| 3 | A dropped release clears | `go test ./internal/intake/ -run '^TestNamedReleaseDropped$' -v` | `[no tests to run]` | `--- PASS`: after the check passes, a probe whose MusicBrainz goes down, and one whose release no longer scores, each leave the upload `pushed_back` with `requested_release_id` NULL and `get_submission` answering `named_dropped` true; "Look it up again" then probes with no requested release and accepts the fixture's own best match |
| 4 | The tests can fail | `fails <n> named-release` | no pull request | `4 of 4`: `count-unchecked` (`TestNameRelease`), `score-unchecked` (`TestNameRelease`), `any-host` (`TestReleaseFromPaste`), `request-kept` (`TestNamedReleaseDropped`) |

### Task 5: `asks`

Name: asks
Tier: ask
Files: `internal/intake/askops.go`, `internal/intake/ask*_test.go`, `internal/intake/submission.go`, `internal/intake/submission_test.go`, `internal/intake/sweep.go`, `internal/intake/sweep_test.go`, `internal/intake/cleanup.go`, `internal/intake/startup.go`, `internal/intake/startup_test.go`, `internal/intake/folder.go`, `internal/intake/service.go`, `internal/intake/service_test.go`, `internal/queue/ask*.go`, `internal/queue/ask*_test.go`
Parent: queue-seams
Hold: named-release
Packages: `./internal/intake/`, `./internal/queue/`

Calls 1 to 3. `AskAdmin` moves the uploader's `pushed_back` upload to `asked` and opens its ask in one write; any
other state answers `not_waiting`. Cancel leaves `asked` and closes the ask `cancelled`. `get_submission` answers
`expires_at` in a held state, from `updated_at` and the hold setting, and the `ask` fields.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Asking stops the hold | `go test ./internal/intake/ -run '^TestAskStopsTheHold$' -v` | `[no tests to run]` | `--- PASS`, with the hold at 168 hours on a fake clock: an upload asked at `t` is still `asked` after a sweep at `t`+200 hours, and one not asked is `expired` after a sweep at `t`+169 hours; retry from `asked` is refused; cancel ends it `cancelled` and closes its ask `cancelled` |
| 2 | Only the uploader asks, from `pushed_back`, once | `go test ./internal/intake/ -run '^TestAskAdmin$' -v` | `[no tests to run]` | `--- PASS`: the ask opens with its note; a second ask answers `not_waiting`; asks from `check_unfinished` and `match_unavailable` answer `not_waiting`; another member's, and a folder-admit run's, answer `not_found`; a 1,001-character note answers `invalid_request`; each refusal writes nothing; `get_submission` answers `expires_at` for a pushed-back upload and none for an asked one, and `ask` with `asked_at` and the note |
| 3 | Staged bytes stay | `go test ./internal/intake/ -run '^TestAskedKeepsStagedBytes$' -v` | `[no tests to run]` | `--- PASS`, for a files upload and a zip upload each: cleanup and the startup pass leave an asked upload's staged files, the zip's unpacked members included; with one file removed, the startup pass expires it and closes its ask `gone` |
| 4 | The tests can fail | `fails <n> asks` | no pull request | `4 of 4`: `asked-is-held` (`TestAskStopsTheHold`), `cleanup-drops-asked` (`TestAskedKeepsStagedBytes`), `archive-rule-drops-asked` (`TestAskedKeepsStagedBytes`), `no-owner-check` (`TestAskAdmin`) |

### Task 6: `ask-mail`

Name: ask-mail
Tier: ask
Files: `internal/intake/askmail*.go`, `internal/intake/askops.go`, `internal/intake/intake.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/askmail_test.go`
Parent: asks
Packages: `./internal/intake/`, `./cmd/dubplate-server/`

Call 11, with `mailStalled`'s shape. `intake.Config` gains the link builder, which `servewire.go` sets from
`authConfig.PublicOrigin` and the shell's prefix.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each live admin gets one email | `go test ./internal/intake/ -run '^TestAskMail$' -v` | `[no tests to run]` | `--- PASS`: with two live admins and one removed, one ask sends exactly two mails, each with `research`'s subject and body as literals; the noteless body lacks the note line and its blank line; a one-track album's body reads `1 track`; a `Send` that fails logs one record and the ask stays open; no mail is sent while the ask's write is open |
| 2 | The link is wired | `go test ./cmd/dubplate-server/ -run '^TestAskMailLink$' -v` | `[no tests to run]` | `--- PASS`: with public origin `https://music.example.org` and an empty prefix the link is `https://music.example.org/waiting-on-you#ask-<id>`, and under prefix `/music` it is `https://music.example.org/music/waiting-on-you#ask-<id>` |
| 3 | The tests can fail | `fails <n> ask-mail` | no pull request | `3 of 3`: `note-line-always` (`TestAskMail`), `send-in-write` (`TestAskMail`), `removed-admin-mailed` (`TestAskMail`) |

### Task 7: `ask-decisions`

Name: ask-decisions
Tier: ask
Files: `internal/intake/decideops.go`, `internal/intake/decide*.go`, `internal/intake/decide*_test.go`, `internal/intake/probe.go`, `internal/intake/probe*_test.go`, `internal/queue/close*.go`, `internal/queue/waiting*.go`, `internal/queue/*_test.go`, `internal/queue/queueops/waiting*.go`
Parent: asks
Packages: `./internal/intake/`, `./internal/queue/`, `./internal/queue/queueops/`

`DecideAsk`'s four moves in call 9's order, each in the write that moves the submission: `release` runs call 4's
admin check with `whose_files` and leaves the ask open with `named_by` (call 5); `unlisted` writes `routeUnlisted`'s
change from `asked`; `back` returns to `pushed_back` with the note; `reject` ends `rejected`. The probe closes an
admin-named ask `release` when it takes the release, and returns the submission to `asked` when it does not.
`ListWaiting` answers the open asks whose submission is `asked`, oldest first, with `hold_days` and `dropped_by`, and
an empty `reports`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The four moves and their refusals | `go test ./internal/intake/ -run '^TestDecideAsk$' -v` | `[no tests to run]` | `--- PASS`: `release` leaves it `matching` with the id stored and the ask open, then closed `release` by June once the probe takes it; a 12-track release answers `tracks` 12 and 11 and a held release `release_held`, each writing nothing; `unlisted` leaves it `accepted` in Unlisted music under the typed names; `back` leaves it `pushed_back` with `expires_at` 168 hours after the decision and the ask closed `back`; `reject` within the window leaves it `rejected`, its staged files gone after cleanup, and the ask closed `reject`; `reject` past the window answers `reauthentication_required`; `back` and `reject` with a blank note answer `invalid_request`; a member's call answers `forbidden` |
| 2 | The check order | `go test ./internal/intake/ -run '^TestDecideAskOrder$' -v` | `[no tests to run]` | `--- PASS`, one subtest a step of call 9: an ask its uploader cancelled answers `not_waiting` with `closed` `{"outcome":"cancelled","who":"Mara"}`, even for a stale `reject` past the window; one closed `gone` answers `closed` `{"outcome":"gone"}`; one June closed answers `decided` `{"by":"June","outcome":"unlisted"}`, never `not_waiting`; one whose release June named and the probe is checking answers `decided` `{"by":"June","outcome":"release"}`; each writes nothing |
| 3 | A dropped admin release returns the ask | `go test ./internal/intake/ -run '^TestAdminReleaseDropped$' -v` | `[no tests to run]` | `--- PASS`: a probe that cannot take June's release leaves the submission `asked`, `requested_release_id` NULL, and the ask open; `list_waiting` answers its `dropped_by` `June`; the uploader's `get_submission` has no `ask.outcome` |
| 4 | The list is oldest first | `go test ./internal/queue/queueops/ -run '^TestListWaitingAsks$' -v` | `directory not found`; `[no tests to run]` once `queue-seams` merges | `--- PASS`: three asks opened in order list oldest first with literal fields; a decided ask and one whose release is checking leave the list; `hold_days` is `7` at 168 hours and `2` at 25; no field holds a username or `@` |
| 5 | The uploader sees the outcome | `go test ./internal/intake/ -run '^TestDecidedSubmission$' -v` | `[no tests to run]` | `--- PASS`: `get_submission`'s `ask` answers `outcome`, `by` the deciding admin's display name `June`, never their username `june.admin`, `answer`, and `decided_at` for each move |
| 6 | The tests can fail | `fails <n> ask-decisions` | no pull request | `5 of 5`: `ask-closed-at-decide` (`TestDecideAsk`), `reject-ungated` (`TestDecideAsk`), `taken-before-closed` (`TestDecideAskOrder`), `request-kept` (`TestAdminReleaseDropped`), `newest-first` (`TestListWaitingAsks`) |

### Task 8: `reports`

Name: reports
Tier: ask
Files: `internal/queue/report*.go`, `internal/queue/report*_test.go`, `internal/queue/queueops/reports*.go`, `internal/queue/queueops/waiting*.go`, `internal/catalog/find*.go`, `internal/ops/me*.go`, `internal/ops/opshttp/me*_test.go`, `internal/notes/notesops/me*.go`, `cmd/dubplate-server/servewire.go`
Parent: queue-seams
Hold: ask-decisions, ask-mail
Packages: `./internal/queue/`, `./internal/queue/queueops/`, `./internal/catalog/`, `./internal/ops/opshttp/`

Calls 12 to 14. `ReportProblem` refuses an album the caller's viewer does not see as `album_gone`, a track of another
album as `invalid_request`, and a repeat as `already_reported`. `AnswerReport` needs a note, `DismissReport` takes one,
and a closed report answers `decided`. `ListWaiting` gains the open reports; `get_me` fills `waiting`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A member reports and reads the outcome | `go test ./internal/queue/queueops/ -run '^TestReportProblem$' -v` | `directory not found`; `[no tests to run]` once `queue-seams` merges | `--- PASS`: a report on track 4 with kind `audio` lists in the reporter's `list_my_reports` as `open`, and in no other member's; the same kind again answers `already_reported`, and kind `cover` succeeds; an unknown album, and one in another member's private collection, answer `album_gone`; a track of another album answers `invalid_request`; after June's answer it reads `answered`, `by` `June` and never `june.admin`, with the answer whole; after a dismissal with no note it reads `dismissed`; a second admin's answer answers `decided` |
| 2 | Albums are found under the viewer | `go test ./internal/queue/queueops/ -run '^TestFindAlbums$' -v` | as claim 1 | `--- PASS`: `q=super ape` finds the album by title and `perry` by artist; an album in another member's private collection is absent; a member's row has no `collection`, `added_by`, `added_at`, `release`, or `repair`, and an admin's has the first four and the two route collections' names; 30 matches answer 25 |
| 3 | Admins see the reports and the count | `go test ./internal/queue/queueops/ -run '^TestReportsWaiting$' -v`; `go test ./internal/ops/opshttp/ -run '^TestGetMeWaiting$' -v` | as claim 1; `[no tests to run]` | `--- PASS`: open reports list oldest first; a report on an album the admin's viewer does not see is absent; an answer with a blank note answers `invalid_request`; `--- PASS`: with three asks and two reports that `list_waiting` shows, plus an ask whose release is checking and a report the admin cannot see, an admin's `get_me` answers `waiting` `5`, and a member's has no `waiting` |
| 4 | The tests can fail | `fails <n> reports` | no pull request | `4 of 4`: `no-repeat-check` (`TestReportProblem`), `others-reports-listed` (`TestReportProblem`), `member-reads-adder` (`TestFindAlbums`), `counts-hidden` (`TestGetMeWaiting`) |

### Task 9: `repair-journal`

Name: repair-journal
Tier: ask
Files: `internal/catalog/repairs*.go`, `internal/catalog/retag*.go`, `internal/intake/repair*.go`, `internal/intake/repair*_test.go`, `internal/intake/admit.go`
Parent: queue-schema
Hold: extras-layout
Packages: `./internal/catalog/`, `./internal/intake/`

Record 0102's mechanism and calls 15 and 20, with `cover` as its first kind. `catalog` exports the journal's reads and
writes and the in-place row updates, whose callers are here. The admitter takes the oldest waiting repair once no
admission waits, builds every file of the album's directory into staging with its tags and front cover rewritten,
`cover.jpg` from the kept picture, and the extras as they lie, counting `files_done` as it goes, then opens the entry
and in one write updates the rows, `built_path`, `built_hash`, and `cover_hash`, renames the old directory out to
staging and the new one in, and closes it. Recovery runs beside `finishOpen` in `admit.go`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The files follow the cover | `go test ./internal/intake/ -run '^TestCoverRepair$' -v` | `[no tests to run]` | `--- PASS`: an album whose kept cover changes gets one `cover` repair; after it, each track's front cover and `cover.jpg` hash to the new picture, `cover_hash` is its hash, each track's decoded-audio MD5 equals its `audio_key` as before, and every name and other tag is unchanged |
| 2 | Member state survives | `go test ./internal/intake/ -run '^TestRepairKeepsMemberState$' -v` | `[no tests to run]` | `--- PASS`: a starred track, a rated album, a play, a playlist entry, a queue entry, and an album note are each still there after the repair, under unchanged album and track ids |
| 3 | A cut-short repair finishes | `go test ./internal/intake/ -run '^TestRepairRecovery$' -v` | `[no tests to run]` | `--- PASS`: a repair stopped after its entry opened, with the old directory out and the new one not in, finishes at start before a waiting admission; one stopped while building starts again; a build that fails closes `refused` and leaves every file and row as before |
| 4 | The tests can fail | `fails <n> repair-journal` | no pull request | `4 of 4`: `rows-reinserted` (`TestRepairKeepsMemberState`), `no-recovery` (`TestRepairRecovery`), `cover-jpg-stale` (`TestCoverRepair`), `audio-reencoded` (`TestCoverRepair`) |

### Task 10: `album-moves`

Name: album-moves
Tier: ask
Files: `internal/intake/moveops.go`, `internal/intake/repair_move*.go`, `internal/intake/repair_move*_test.go`, `internal/catalog/repairs*.go`
Parent: repair-journal
Hold: queue-seams
Packages: `./internal/intake/`, `./internal/catalog/`

#331's move, by calls 6, 18, and 19. `MoveAlbum` refuses an album the admin cannot see as `not_found`, one with an
unfinished repair as `album_busy`, Library with no release as `needs_release`, a target that holds its release or key
as `release_held`, and the album's own collection as `invalid_request`; else it requests a `move` repair, which
renames the directory to `PlaceAlbum`'s place under the target's root and updates the rows.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | An admin moves an album | `go test ./internal/intake/ -run '^TestMoveAlbum$' -v` | `[no tests to run]` | `--- PASS`: each refusal above, literal and writing nothing; a session past the window answers `reauthentication_required`; a Library album moved to Unlisted music lies under its root, each file's SHA-256 and `built_path` under the new root, its star and note kept; an Unlisted album with a release moves to Library; a second move while the first waits answers `album_busy` |
| 2 | A fix leaves its report open | `go test ./internal/intake/ -run '^TestFixKeepsReportOpen$' -v` | `[no tests to run]` | `--- PASS`: a move sent with `report` stores it as the repair's `report_id` and nowhere else, and the report still lists in `list_waiting` as open after the move ends |
| 3 | The tests can fail | `fails <n> album-moves` | no pull request | `3 of 3`: `library-without-release` (`TestMoveAlbum`), `busy-unchecked` (`TestMoveAlbum`), `fix-closes-report` (`TestFixKeepsReportOpen`) |

### Task 11: `release-repair`

Name: release-repair
Tier: ask
Files: `internal/intake/retagops.go`, `internal/intake/repair_release*.go`, `internal/intake/repair_release*_test.go`, `internal/intake/accepted.go`, `internal/catalog/retag*.go`, `internal/catalog/find*.go`, `internal/queue/queueops/reports*.go`, `internal/pictures/fill*.go`
Parent: album-moves
Hold: reports, named-release
Packages: `./internal/intake/`, `./internal/catalog/`, `./internal/queue/queueops/`, `./internal/pictures/`

#188's admitted half, by calls 6, 16, and 17. `ChangeRelease` runs call 4's admin check with the adder's files as
`whose`, refuses an album with an unfinished repair as `album_busy`, pairs and stores the applied fields, and requests
a `release` repair, which rewrites each file's tags, updates the album, tracks, and credits in place, and renames the
directory by record 0100's layout. `find_albums` answers an admin the `release` line and `repair` progress.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | An admin changes a release | `go test ./internal/intake/ -run '^TestChangeRelease$' -v` | `[no tests to run]` | `--- PASS`: the check's refusals, literal; a session past the window answers `reauthentication_required` and a second change while one waits `album_busy`; after the repair the album's title, artist, and year are the fixture release's, its directory is `Lee “Scratch” Perry & The Upsetters/Super Ape`, track 1's `TITLE`, `ARTIST`, `ALBUM`, `TRACKNUMBER`, and `MUSICBRAINZ_RELEASETRACKID` are the literals the test names, a search finds the new title and not the old, and a star, a rating, a play, a playlist entry, a queue entry, and a note survive under unchanged ids; with the build held after 3 of 13 files, `find_albums` answers `repair` `{"done":3,"total":13}`, and none after |
| 2 | The new release's cover follows | `go test ./internal/intake/ -run '^TestReleaseRepairCover$' -v` | `[no tests to run]` | `--- PASS`: the fill gives the new release a cover row; walked within `coverWait`, the repair embeds it; walked later, a `cover` repair follows |
| 3 | The tests can fail | `fails <n> release-repair` | no pull request | `4 of 4`: `search-stale` (`TestChangeRelease`), `no-progress` (`TestChangeRelease`), `rows-reinserted` (`TestChangeRelease`), `old-release-cover` (`TestReleaseRepairCover`) |

### The web lane

Each task adopts `mockup`'s parts and `proposed-components.css` into the component layer, adds no part the layer
carries, and is graded against `captures/<scene>-<width>.png` at 390 and 1280 px, and at both widths in the night
palette where a `-night` capture exists, by `standards:visual-verifier` and `standards:daisyui-a11y-reviewer`. Each
goal names the skills `frontend-design:frontend-design`, `standards:daisyui`, `standards:design-refinement`,
`standards:svelte-core-bestpractices`, and `writing-voice`, never `survey`, and reads
`docs/specs/2026-09-24-visual-identity-design.md` and `mockup` `COMPOSITION.md`. Its rendered test serves the page
over its operations with fixtures in the named states. `queue.ts` exports `QUEUE` under `copy.js`'s keys and imports
nothing. A link to a page not yet merged answers 404, as member-state's header did. On today's master every
`copycheck` prints `copycheck: error: ERR_MODULE_NOT_FOUND`, written `error` below; at a later task's merge base it
prints `<k> of <k> differ: ...`.

| # | Every page task after `fe-queue-parts` | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| a | No style is hand-rolled | `stylegrowth`; `cssgrowth` | `style rules +0, inline styles +0`; `0` | `style rules +0, inline styles +0`; `0`, except `queue-header`'s `4`, its header rules' four selectors from `proposed-components.css` |
| b | Colors are tokens | `(cd web && node scripts/gates/g1.ts)`; `(cd web && node scripts/gates/unlayered-count.ts)` | `g1: passed, read 107 file(s), ...`; `... pinned list of 1.` | `g1: passed` with any count; `unlayered-count: passed` with the list `fe-queue-parts` pins |
| c | Parts are reused | `(cd web && node scripts/gates/single-home.ts)`; `newfiles` | `single-home: passed, 11 rows over 103 files`; nothing | `single-home: passed`; only the files the task's section names |
| d | The page says `copy.js`'s words | the task's rendered test | `[no tests to run]` | each scene row reads `copy.js` itself, never `QUEUE`, calls each string the scene shows with the scene's fixture arguments, and prints `copy: <scene> <width> 0 missing` |

### Task 12: `fe-queue-parts`

Name: fe-queue-parts
Tier: show
Files: `web/src/lib/styles/components.css`, `web/src/lib/styles/daisyui-overrides.css`, `web/src/lib/components/ConfirmDialog.svelte`, `web/src/lib/upload/rows/UploadRow.svelte`, `web/scripts/gates/unlayered-count.ts`, `web/scripts/rendered/**`
Parent: none

The three proposed rules with a caller today: the guarded button, unlayered in `daisyui-overrides.css` as W7.8 puts
it, with `unlayered-count` pinning it; and the two sleeve-row rules under `:where()` in `components.css`'s
`@layer utilities`. `.need` and `.bad` move from `UploadRow.svelte` to `components.css`. `ConfirmDialog` points
`aria-describedby` at its question. The one visible change Geoff approved with the design: a guarded button keeps its
resting fill and full-strength label.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The parts land | `grep -c 'aria-describedby' web/src/lib/components/ConfirmDialog.svelte`; `grep -cE '^\s+\.(need\|bad) \{' web/src/lib/upload/rows/UploadRow.svelte`; `grep -c "aria-disabled='true'\]" web/src/lib/styles/daisyui-overrides.css` | `0`; `2`; `0` | `1`; `0`; at least `1` |
| 2 | Only the approved change shows | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRendered$' -v` on master before the first commit and on the head, each run's `web/rendered-captures/` kept; then `capdiff <master captures> <head captures>` | `--- PASS` in CI | `--- PASS` on both, with new rows measuring a guarded `NoMatch.svelte` action's label at 4.5:1 or more in both palettes and the confirm dialog's description; `capdiff` names only captures of an upload row with a guarded action, and the verifier names only the guarded button's change in them |
| 3 | The tests can fail | `fails <n> fe-queue-parts` | no pull request | `2 of 2`: `guard-dropped` (`TestRendered`), `no-describedby` (`TestRendered`) |

### Task 13: `queue-header`

Name: queue-header
Tier: ask
Files: `web/src/lib/components/SiteHeader.svelte`, `web/src/lib/components/Menu.svelte`, `web/src/lib/styles/components.css`, `web/src/lib/api/me*.ts`, `web/src/lib/copy/queue.ts`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_queue_header_test.go`, `cmd/dubplate-server/rendered_test.go`
Parent: reports
Hold: fe-queue-parts

`COMPOSITION.md` "The header" and `mockup` calls 1, 2, and 22: the count after Admin, Menu, and "Waiting on you",
shown above zero, named "5 waiting on you" and "5 items"; "Report a problem" beside Sign out from 640 px and in Menu;
and the two header rules. New files: `web/src/lib/copy/queue.ts`. Scenes: `header-admin` (and night) and
`header-member`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedQueueHeader$' -v` | `[no tests to run]` | `--- PASS` over the three scenes at both widths, each read against its capture; Admin's and Menu's names end `5 waiting on you`, and with one item `1 waiting on you` and `1 item`; at 640, 700, and 768 px the first row is one line; a member's header has no count |
| 2 | The strings are `copy.js`'s | `copycheck '^nav_(report\|settle\|count_item\|count_button)$'` | `error` | `copycheck: 4 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> queue-header` | no pull request | `2 of 2`: `count-at-zero` (`TestRenderedQueueHeader`), `queue-word-changed` (`TestRenderedQueueHeader`) |

### Task 14: `upload-ask`

Name: upload-ask
Tier: ask
Files: `web/src/lib/upload/**`, `web/src/routes/upload/**`, `web/src/lib/api/submissions.ts`, `web/src/lib/copy/queue.ts`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_upload_ask_test.go`, `cmd/dubplate-server/rendered_test.go`
Parent: ask-decisions
Hold: queue-header, extras-layout

`COMPOSITION.md` "Add music": the expiry line, Ask an admin, the waiting, handed-back, not-added, and decided rows in
`status.ts`, and the files-not-kept panel. New files: `web/src/lib/upload/rows/AskAdmin.svelte`. Scenes: `up-pushed`
(and night), `up-ask`, `up-waiting`, `up-back`, `up-rejected`, `up-decided`, `up-extras`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedUploadAsk$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width, each read against its capture; Send to an admin sends one `ask_admin`; a waiting row offers only Cancel the upload; `up-extras` lists one file as `1 file not kept` |
| 2 | The strings are `copy.js`'s | `copycheck '^(st_(waiting_admin\|handed_back\|not_added)\|nm_(expires\|ask\|ask_lead)\|ask_(head\|what\|note\|hint\|send\|sent)\|your_note\|admin_note\|back_more\|rejected_more\|settled_(release\|unlisted)\|extras_(head\|rule))$'` | `error` | `copycheck: 20 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> upload-ask` | no pull request | `2 of 2`: `ask-sent-twice` (`TestRenderedUploadAsk`), `queue-word-changed` (`TestRenderedUploadAsk`) |

### Task 15: `upload-release`

Name: upload-release
Tier: ask
Files: `web/src/lib/upload/**`, `web/src/routes/upload/**`, `web/src/lib/api/submissions.ts`, `web/src/lib/copy/queue.ts`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_upload_release_test.go`, `cmd/dubplate-server/rendered_test.go`
Parent: named-release
Hold: upload-ask

The release field under "It's a published album", Check this release with its guarded busy state and the live
region's "Checking…", the checking row, and the found row. Scenes: `up-name` (and night), `up-name-busy` (and night),
`up-checking`, `up-holds`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedUploadRelease$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width; a second press while busy sends no second `name_release`; focus stays on the button |
| 2 | The strings are `copy.js`'s | `copycheck '^(checking\|mb_(field\|hint)\|st_checking_named\|nm_(name_lead\|check\|published_more)\|named_holds)$'` | `error` | `copycheck: 8 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> upload-release` | no pull request | `2 of 2`: `busy-unguarded` (`TestRenderedUploadRelease`), `queue-word-changed` (`TestRenderedUploadRelease`) |

### Task 16: `upload-named`

Name: upload-named
Tier: ask
Files: `web/src/lib/upload/**`, `web/src/routes/upload/**`, `web/src/lib/copy/queue.ts`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_upload_release_test.go`
Parent: named-release
Hold: upload-release

Each refusal under the field, the score refusal of ruling 9, and the dropped release's row (call 5). Scenes:
`up-nohold`, `up-weak`, `up-named-dropped`, `up-errors`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedUploadNamed$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width; each refusal keeps the pasted link in the field and moves focus to the error; `up-named-dropped` offers every choice again |
| 2 | The strings are `copy.js`'s | `copycheck '^(err_no_match\|your_files\|whose_files\|named_dropped)$'` | `error` | `copycheck: 4 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> upload-named` | no pull request | `2 of 2`: `link-cleared` (`TestRenderedUploadNamed`), `queue-word-changed` (`TestRenderedUploadNamed`) |

### Task 17: `waiting-page`

Name: waiting-page
Tier: ask
Files: `web/src/routes/waiting-on-you/**`, `web/src/lib/api/queue*.ts`, `web/src/lib/copy/queue.ts`, `web/src/lib/copy/title.ts`, `web/scripts/rendered/**`, `web/scripts/gates/deck-coverage.ts`, `internal/webapp/**`, `cmd/dubplate-server/rendered_waiting_test.go`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/routes*.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`
Parent: ask-decisions
Hold: upload-named, reports

"Waiting on you" at `/waiting-on-you` for an admin: the list of asks and reports oldest first with the warning edge,
Decide's panel with the four moves as one choice group, the release and Unlisted moves, and a dropped admin release's
row. New files: the route's `+page.svelte` and `+page.ts`. Scenes: `waiting`, `waiting-empty`, `waiting-release` (and
night), `waiting-release-busy`, `waiting-unlisted`, `waiting-named-dropped`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedWaiting$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width; `#ask-<id>` opens that ask's panel; Use this release sends one `decide_ask`; a member who opens `/waiting-on-you` is refused as every admin page refuses one and sends no `list_waiting` |
| 2 | The strings are `copy.js`'s | `copycheck '^(set_[a-z_]+\|ask_meta\|rep_meta\|rep_kind\|settle\|answer\|ask_because\|ask_dropped\|move_[a-z]+\|use_release\|unlisted_filled\|mb_search)$'` | `error` | `copycheck: 21 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> waiting-page` | no pull request | `3 of 3`: `member-sees-page` (`TestRenderedWaiting`), `newest-first` (`TestRenderedWaiting`), `queue-word-changed` (`TestRenderedWaiting`) |

### Task 18: `waiting-moves`

Name: waiting-moves
Tier: ask
Files: `web/src/routes/waiting-on-you/**`, `web/src/lib/api/queue*.ts`, `web/src/lib/copy/queue.ts`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_waiting_test.go`
Parent: waiting-page

Hand back and Don't add it, the confirm dialog with focus on Cancel, and the success alert that names what the member
sees. Scenes: `waiting-back`, `waiting-reject`, `waiting-reject-confirm`, `waiting-done`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedWaitingMoves$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width; the dialog is named and described by its question; Cancel returns focus to the opener; after a move the count line and the header's count drop by one; `back_hint` reads `7 more days` at 168 hours and `1 more day` at 24 |
| 2 | The strings are `copy.js`'s | `copycheck '^(note_for\|back_(hint\|send)\|reject_(hint\|send\|q)\|done_(release\|unlisted\|back\|reject)\|err_(back\|reject)_note)$'` | `error` | `copycheck: 12 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> waiting-moves` | no pull request | `2 of 2`: `reject-unconfirmed` (`TestRenderedWaitingMoves`), `queue-word-changed` (`TestRenderedWaitingMoves`) |

### Task 19: `waiting-reports`

Name: waiting-reports
Tier: ask
Files: `web/src/routes/waiting-on-you/**`, `web/src/lib/api/queue*.ts`, `web/src/lib/copy/queue.ts`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_waiting_test.go`
Parent: waiting-moves

Answer's panel (the two fixes first, then the answer, Send the answer, Dismiss the report, and Cancel), the deciding
refusals, and the items closed before the admin decided (call 8). Scenes: `waiting-report` (and night),
`waiting-errors` (and night), `waiting-closed`, `waiting-closed-more`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedWaitingReports$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width; for each `decided` outcome and each `closed` outcome the panel holds only its alert, and the item leaves the list |
| 2 | The strings are `copy.js`'s | `copycheck '^(rep_(note_label\|note_hint\|send\|dismiss\|fix_lead)\|done_(answer\|dismiss)\|err_answer_note\|err_taken\|err_taken_[a-z]+\|err_cancelled\|err_files_gone)$'` | `error` | `copycheck: 17 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> waiting-reports` | no pull request | `2 of 2`: `closed-as-taken` (`TestRenderedWaitingReports`), `queue-word-changed` (`TestRenderedWaitingReports`) |

### Task 20: `report-page`

Name: report-page
Tier: ask
Files: `web/src/routes/report/**`, `web/src/lib/api/queue*.ts`, `web/src/lib/copy/queue.ts`, `web/src/lib/copy/title.ts`, `web/scripts/rendered/**`, `web/scripts/gates/deck-coverage.ts`, `internal/webapp/**`, `cmd/dubplate-server/rendered_report_test.go`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/routes*.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`
Parent: reports
Hold: waiting-reports

"Report a problem" at `/report`, by `COMPOSITION.md`: the search, the report's form in the row's panel, the sent alert,
and "Your reports" with each outcome. New files: the route's `+page.svelte` and `+page.ts`. Scenes: `report`,
`report-form` (and night), `report-sent`, `report-empty`, `report-none`, `report-errors`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedReport$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width; the select holds the whole album and each track; Send with no kind shows `rp_err_kind` and sends nothing; a one-track album's meta reads `1 track` |
| 2 | The strings are `copy.js`'s | `copycheck '^rp_(?!note$\|err_gone$\|err_twice$)[a-z_]+$'` | `error` | `copycheck: 22 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> report-page` | no pull request | `2 of 2`: `sent-without-kind` (`TestRenderedReport`), `queue-word-changed` (`TestRenderedReport`) |

### Task 21: `waiting-fixes`

Name: waiting-fixes
Tier: ask
Files: `web/src/routes/waiting-on-you/**`, `web/src/lib/api/queue*.ts`, `web/src/lib/copy/queue.ts`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_waiting_test.go`
Parent: release-repair
Hold: report-page, album-moves

"Fix an album"'s search, the two fixes from a report and from search, the running fix's progress, and the outcome
alerts. Scenes: `waiting-search`, `waiting-fix-release`, `waiting-fix-move`, `waiting-fix-running`,
`waiting-errors-more`, `waiting-outcomes`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedWaitingFixes$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width; Back to the report returns to the report's panel, which stays open; the progress line follows `find_albums`' `repair` |
| 2 | The strings are `copy.js`'s | `copycheck '^(fix\|fix_[a-z_]+\|done_fix_(release\|move))$'` | `error` | `copycheck: 18 keys match` |
| 3 | The lane's checks a to d | as above | as above | as above |
| 4 | The tests can fail | `fails <n> waiting-fixes` | no pull request | `2 of 2`: `fix-closes-report` (`TestRenderedWaitingFixes`), `queue-word-changed` (`TestRenderedWaitingFixes`) |

## Launching the chain

Once the start conditions hold and Geoff gives the advance word, the STATUS launch prompt:

`Start the chain for docs/specs/2026-12-21-decision-queue.md by building-from-specs "Chains" with a usage ceiling of 95 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-21-decision-queue.md, by building-from-specs "Chains".`

## Steps for Geoff's session

- Through `claude-infra`, before `queue-schema` launches: the Ask-only list and `dubplate-build`'s risk map gain
  `internal/queue/**`.
- On approval, the verdicts under "Backlog sweep" and the filings beneath it.
- Before the chain starts: the workstation's sign-in ends between 2026-12-28 and 2026-12-31 (`research`, "Spend"),
  and a chain that runs past it stops; renew it with `claude auth login` first.
