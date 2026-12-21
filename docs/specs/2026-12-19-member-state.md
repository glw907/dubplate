# Spec: member state

Status: approved. Geoff approved it on 2026-12-20 ("approved"), after settling the page design ("It looks good. Fold it into the spec.") and ruling option 1 on record 0091 ("1").

## Intent

Geoff, on 2026-12-19: "Now that playback is complete, I'd like to brainstorm the next round of dubplate
development. The goal is a miniumum 8-12 hour unattended overnight run." On which part of `queue` to build:
"Whever is most logical and effecitent from a development standpoin." The brainstorm picked the music-app half of
streamer slice 7, and Geoff had nothing to add at its playback. "Yes, include the collaborator and album note
pages." Then: "Rather than a rough mockup, I'd like to see a refined design to the level of the music intake. And
as we add UI/UX components, make sure the interface layer and CSS stay clean, and the front end reads as a coherent
hole both at an interface level and a code level." And: "I want to make sure that we're doing any necessary
refactoring-as-we-go to keep the code and UI coherent and consistant." He settled the page design on 2026-12-20: "It
looks good. Fold it into the spec."

The spec takes part of milestone `queue` without closing it: slice 7 of `docs/specs/2026-09-07-streamer-2-0-design.md`
(`streamer`) at `:921-924`, "Group features at launch" `:282-305`, "Per-user state" and "Group features" `:687-735`,
and hooks 16, 17, 20, and 21. It folds #357, #370, #392, #405, #409, #45's `nowPlaying` half, and the web items under
"Backlog sweep". Code is read at master `c82f5332`. The settled design is
`docs/research/2026-12-19-member-state-mockup/` (`mockup`): `COMPOSITION.md` rules the pages and the header,
`copy.js` holds every member string, `captures/` holds the 35 reference images, and `audit-web.md` is the web layer
audit. Evidence, probes, the proposed records, the sweep, and the measured minutes are in
`docs/research/2026-12-19-member-state.md` (`research`).

Goals: a music app stars, rates, and scrobbles; it keeps playlists that a member's named editors change; it saves
and restores its play queue; it shows play counts and an album's note. "Your albums" (`/albums`) lets the member who
added an album, or an admin, write its note, and "Playlists" (`/playlists`) lets an owner choose who can edit and a
named member leave. The header reaches every page at every width. The web layer those pages build on is
consolidated first.

Non-goals: smart playlists (L-50) and the report page, which needs the decision queue; the decision queue itself,
whose sources predate record 0070, with no admin-held state and #373 open; slice 8 (`init`, `upgrade`, arm64); the
other launch findings (#390, #391, #393, #398, #399, #400, #43, #383 to #387, #394, #395 to #397, #401, #402,
#404); the audit's "Changes what a member sees" list; outside scrobbling; deploying, or touching orpheus.

The work fails, even green, if one member's star, rating, queue, play, or now-playing row reaches another member; a
private collection's song leaks through a playlist, a count, a note, or an admin's list; a member reads another's
username or address; a write answers `ok` and stores part of a batch; a page hand-rolls a part the component layer
carries; or the chain stops for a reason "Run rules" names. Must-nevers: tasks build from the study record, the
ledger, the OpenAPI file, and recorded sessions, never from Navidrome or gonic source; no gated test calls a live
service; no session touches orpheus; no task edits `BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md`, `.claude/**`, a
shipped migration, `corpus/cases/**`, or the `mockup` folder; a member string not in `copy.js` or under "Words" is
not added.

## Approaches

1. Two skeleton tasks land every table, every new verb as a stub, and each shared seam once; then one handler task
   per area on disjoint files, recording and grading as their own tasks, and ops before pages. A serial web lane
   consolidates the shared parts the pages use, so the pages adopt parts and add none: the pick. It keeps a Go lane
   and a web lane launchable all night, which playback's serial spine did not.
2. One task per feature that adds its own migration and edits the shared files: declined. Playback amended
   `servewire.go`, `playbackwire.go`, and the store tests in about ten tasks, and every amendment serialized a pair.
3. Pages first, consolidation after: declined. Each page would add a seventh alert, a fourth dialog, and a sixth
   status mapping (`audit-web.md` section 4), and the cleanup would then move three more callers.
4. The design's single event table for plays and serve events: declined. Record 0087's `served` meters bytes, and
   a play comes only from `scrobble` (record 0090).

## When it goes wrong

Every write verb and operation commits its whole batch in one transaction or nothing, as L-42, L-43, and L-47
require; `set_playlist_editors` replaces the whole list or changes nothing. An id the member cannot see answers error
70 with `browse`'s one text, or `not_found` on `/api/v1`, so a refusal never tells a private id from an unknown one.
A catalog removal cascades to every member row that names it (record 0089). A removed member's own rows stay, are
hidden from the others, and a re-add shows them again; their editor rows on other members' playlists are deleted at
removal, so an owner adds them back (record 0091; Geoff, 2026-12-20).

Limits: a note holds at most 500 characters; `list_my_albums` pages 50 albums; `getNowPlaying` shows a member only
their own rows, until the song's duration has passed since the report; a playlist answer holds at most
`maxListSize` (500) entries; plays are kept for the store's life, about 20 MB for each 100,000 (`research`, "The size
of play history"); `app_password_uses` and `served` rows older than 8 days are pruned every hour.

Spend: Geoff's `claude -p "/usage"` read 16 percent for all models and 0 for Fable on 2026-12-19, resetting
2026-12-25 23:00 America/Anchorage. At 1 to 2 points a solo Opus task, the 23 Opus tasks need 23 to 46 points. No
task builds or reviews on Fable.

## Run rules

| Cause | Rule |
| --- | --- |
| A done item no task can meet, a global zero (#134 sat 7.5 hours) | Every claim is a literal answer from the design, the OpenAPI file, a ledger row, a recorded session, or a reference image; grading pins counts |
| A product call with no precedent (#135) | Term 4 as Geoff amended it on 2026-12-19 |
| A draft left after a complete body (#116 sat 10 hours) | Each goal names the body's sections and the ready mark |
| An Ask pull request waits for Geoff's merge | "Merge terms" |
| A clause expires with CI pending | Minutes are a build plus one CI run plus the heavy lane; the doubled clause holds a second CI run. No task plans under 65 or over 90 minutes |
| Shared files serialize the night | `schema` and `stubs` touch each Go seam once; each later Go task owns its handler file; the web lane is one chain; a `Hold:` line keeps tasks that share a file apart |
| Shared slots, a red master | Start condition: master is green. `cf-chain-2` may still be armed: the two chains take free slots in turn (Geoff, 2026-12-16), and this chain keeps at most two of its own tasks working, as playback's did (the brainstorm, 2026-12-19) |
| The usage ceiling | The start prompt names 95 percent all models; the chain stops launching there |

Start conditions, checked at launch: master is green; this spec is approved and committed with the `mockup`
folder; "Steps for Geoff's session" are done; the usage reading is under 95 percent.

## Merge terms

Geoff gives his advance word in the chain's tab at launch: "Launch and merge each task as the member-state spec's
Merge terms allow." A chain session that restarts has lost the word and asks for it again. These terms are
whole in this section, so a tick reads them here. With the word given, a tick applies them in place of
`chains.md` "A tick" step 3's `"openFindings":0` and step 6's stop for a short `task-score`, at step 4, to each
task that is `done` or `blocked` with an open, non-draft pull request `<n>`. A task with a `Hold:` line launches
only after its parent and every task the line names have merged.

1. `gh pr checks <n> --repo glw907/dubplate` exits 0 on the head commit, or, for a change to `docs/` alone,
   which CI skips, reports no checks and `gated <n>` prints `ok`.
2. `taskscore <n>` prints `"verdict":"accept"` and `"unmet":0`, and `reviewed <n>` prints `same`. Open findings
   may be any number; term 4 sorts them (Geoff, 2026-12-11: hold a pull request only for a major item).
3. `outpr <n> <task>` prints nothing.
4. The body holds no major item under `## For Geoff`. A major item is a security finding rated High or above, an
   unmet goal item, a decision record not listed under "Proposed records", a change to what a member or admin
   sees beyond the task's goal and "Words" that the body does not name as a call the session took, or a step
   left undone. A product call with no precedent is minor when the session took the option a later commit
   undoes most cheaply and the body names the option passed over and what reversing it would undo (Geoff,
   2026-12-19: stopping a chain on one was a planning miss, `owner-call`).
   Every other item is minor.
   Geoff, 2026-12-18: a Files amendment that edits only a test, fixture, or wiring file is minor when the
   session shows that no path inside the list avoids it, and the sitting note lists each one. A product file
   another member-state task's Files line already names is minor on the same showing, and the sitting note lists it
   (Geoff, 2026-12-18). Any other product file stays major.

A Show task runs `claude-show-merge` as the tick does, and on exit 1 merges by these terms. An Ask task merges
with `gh pr merge <n> --repo glw907/dubplate --merge` after `building-from-specs` "Merging" step 1 and step 2's
base and CI checks, then steps 4 and 5. A pull request GitHub calls conflicting is sent back once by `chains.md`
"A tick" step 6: its session merges master and the new head gets a fresh review, so the chain itself never merges
master into a branch. A failed term, or a helper that prints
`error:`, holds that pull request and its children only. With the word given, the tick cancels its loop only
when no task is working, none can launch, and every ready pull request fails a term.

The chain commits nothing to master. It copies each minor item, with its pull request, into the sitting note,
and the session Geoff talks to files them with `standards:log-issue` after the chain ends, so master never runs
ahead of `origin` between launches.

A task's review ties to its head this way: the reviewer's verdict quotes the commit it read, and the body
quotes that verdict line as `Reviewed <sha>`. `reviewed` checks that line and the `task-score` against the head.

The helpers, run from the main checkout:

```bash
spec=docs/specs/2026-12-19-member-state.md; research=docs/research/2026-12-19-member-state.md; R=glw907/dubplate
files() { sed -n "/^Name: $1\$/,/^Parent:/p" "$spec" | grep -E '^(Files|Exempt):' | grep -o '`[^`]*`' | tr -d '`'; }
body() { gh pr view "$1" --repo "$R" --json body --jq .body; }
headsha() { gh pr view "$1" --repo "$R" --json headRefOid --jq .headRefOid; }
section() { body "$1" | awk -v h="## $2" '/^## /{on=($0==h); next} on'; }
taskscore() { body "$1" | sed -n 's/.*<!-- task-score \(.*\) -->.*/\1/p' | jq -ce '{verdict,openFindings,unmet}' 2>/dev/null || echo "error: no task-score"; }
reviewed() { local b h; b=$(body "$1" | grep -o '"reviewedSha": *"[0-9a-f]\{40\}"' | grep -o '[0-9a-f]\{40\}'); h=$(headsha "$1"); if [ -z "$b" ] || [ -z "$h" ]; then echo "error: empty read"; elif [ "$b" != "$h" ]; then echo "differs: $b $h"; elif body "$1" | grep -qF "Reviewed $h"; then echo same; else echo "error: no Reviewed $h line"; fi; }
outpr() { local g d p x ok; mapfile -t g < <(files "$2"); [ "${#g[@]}" -gt 0 ] || { echo "error: no Files for $2"; return 1; }; d=$(gh pr diff "$1" --repo "$R" --name-only) && [ -n "$d" ] || { echo "error: no diff for $1"; return 1; }; while read -r p; do ok=; for x in "${g[@]}"; do [[ $p == $x ]] && { ok=1; break; }; done; [ -n "$ok" ] || echo "$p"; done <<< "$d"; }
```

Against merged pull requests today, with the playback spec as `spec`: `reviewed 134` and `reviewed 135` print
`same`; `outpr 135 volume-ops` prints nothing, `outpr 134 oracle-fix` prints `internal/catalog/browse.go`, and
`outpr 999999 volume-ops` prints `error: no diff`; `taskscore 135` prints `"openFindings":5`, all minor, so under
term 4 #135 merges once its owner call is the cheapest to undo, and `taskscore 134` prints `"unmet":1`, which
holds it.

## Sources

| Claim | Label and source |
| --- | --- |
| The verbs' parameters and answer shapes | documented: `internal/harness/subsonic/data/openapi/openapi.json`; `PlayQueue` requires `username`, `changed`, `changedBy`; `NowPlaying` requires `entry`; `Playlist` requires `id`, `name`, `songCount`, `duration`, `created`, `changed` |
| A play on `submission=true` only; the queue's edges | documented: `streamer` `:700-705`; ledger rows L-41 to L-49 |
| Navidrome's answers to the write verbs | probe: `research`, "Recording a write session against the references" |
| `ON DELETE CASCADE` acts with foreign keys on | documented: SQLite, "Foreign Key Actions"; source: `internal/store/conn.go:143,158,175` sets `_foreign_keys=1` |
| A shipped migration cannot change | source: `internal/store/schema_test.go:327` pins each file's hash |
| A play's size | probe: 19,607,552 bytes for 100,000 rows (`research`) |
| Each page rule: the row, the menu's centering, the note field, the editors' choice group, the header | documented: `mockup` `research-uiux.md`, "Sources" (Material 3 lists, NN/g, GOV.UK character count, daisyUI); measured: `audit-measure.md` |
| What each consolidation must keep | documented: `audit-web.md`, "The test for changes no behavior" |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| The reference servers record a session that writes, the least proven | probe: a scratch session exits 0 with browse requests first; a `playlist:` reference kind is missing (`research`). `state-record` launches at the first tick |
| The ten tables `schema` writes are complete | read against every verb's OpenAPI shape, ledger row, and the pages' reads; a task that finds one short files a Files amendment, which term 4 makes major |
| `albums.user_id` is the adding member for every album, and `albums.cover_hash` names its cover | source: `0012_catalog.sql:25` (`NOT NULL`), `intake/admit.go:535`, `intake/folder.go:107-108`; `0014_cover_hash.sql:5` |
| Each consolidation changes nothing a member sees, except the five changes Geoff approved with the design | `audit-web.md`'s test; `fe-menu` names the five |
| One task writes a migration | `schema` alone |

## Files

Each search's command, count, and hits are in `research`, "Searches behind the file list". `schema` writes the
migration, the owners list, the catalog's reads by id, and the layering rows; `stubs` writes every stub, the member's
id on `subsonic.Member`, the seams in `browse.go`, `lists.go`, and `search.go`, and the test fixture. Each handler
task then owns `internal/subsonic/<area>*.go` and its package. The two ops tasks and `prune-history` edit
`servewire.go` and run apart by `Hold:`. The web lane edits `web/src/**` in one chain, `fe-shell` to `fe-scale`; the
three page tasks and `site-header` edit the web document rows and `rendered/**`, and run one at a time.

## Commands against the denials log

The 19 refusals in dubplate since 2026-11-19 (`research`) were scripted rewrites of tracked files, `sed -i`,
`git reset --hard`, `gh pr merge` in a task session, and cross-worktree edits. Tasks edit with the Edit tool,
mutation proofs included, never reset, and stay in their own worktree. `state-record` runs `podman pull` of the two
pinned digests, which ran with no refusal on 2026-12-19. Only the chain session merges.

## Prior art and hooks

| Entry | Verdict |
| --- | --- |
| OpenSubsonic specification and OpenAPI file | adopt as the contract, read and never vendored |
| Navidrome and gonic as recorded oracles | adopt for behavior only, through `state-record`'s session |
| Navidrome's `.nsp` smart playlists | decline here: L-50 waits for its own spec |
| A play counter column | decline: record 0072 |
| cairn's `admin-toolkit` (`PageHeader`, `EmptyState`) | adopt the shape of data plus snippets for `PageShell` (`audit-web.md`) |
| daisyUI `menu`, `list`, `modal`, `tabs`, `checkbox` | adopt, with the component-layer rules `COMPOSITION.md` names |

Hooks: `album-notes` reads hook 17 (`added_by` is `albums.user_id`) and hook 21 (`albums.source`); hook 20 is
landed by record 0087's `served`, and `plays` takes scrobbles only; hook 16 is neutral, since the report page is out;
every other task is neutral, and none adds a platform-specific file (hook 23).

## Calls Claude made

- Only the report page reads the decision queue, so the rest of slice 7 lands before `queue` closes; the BACKLOG
  "Milestones" sentence and the `queue` header are amended.
- `added_by` is `albums.user_id`, which admission and folder-admit already set; no column and no backfill.
- #403 is landed (`ef8a1a6b`), so it takes no task and no `Hold:`.
- Ids, retention, removal, and playlist sharing are records 0089 to 0092. Removal passed over deleting the rows.
- `getNowPlaying` answers only the caller's own rows, since playback's "Words" tell members admins never see which
  songs they stream; every member's rows was passed over.
- A named editor changes a playlist's songs, through `updatePlaylist` and `createPlaylist` with `playlistId`; only
  the owner renames it, changes its comment or `public`, deletes it, or chooses editors (`copy.js` `pl_panel_hint`).
- The editors are saved as one replace of the whole list (`set_playlist_editors`), as the panel's one Save asks;
  a named member leaves through `leave_playlist`.
- A member reads the other live members' display names and ids only, for the editors' checklist; never a
  username or an address.
- Each list answer says whether the caller owns the row, so the pages show owner-only controls.
- `list_my_albums` answers each album's cover, date, source, and note, and for an admin's `all` the adder's name,
  with a search on artist or title and a total, 50 a page.
- The note limit is 500 characters, and the count shows from 375 (`COMPOSITION.md`).
- A new member read, `get_me`, gives the header the member's display name and whether they are an admin (#405).
- `schema` adds `SongsByID`, `AlbumsByID`, and `ArtistsByID` before their callers, which are this spec's handler
  tasks; five tasks would otherwise each write one. Every web part lands with a caller that exists today
  (record 0049): `Thumb`'s 56 px size and mosaic, `.page-tabs`, the choice group's multiple mode, and the growing
  field land with the page that first uses them.
- An admin's note list and write honor the admin's own catalog viewer, so a private collection stays private.
- The web lane is serial: its tasks share `components.css`, `lib/components`, and most routes.
- `single-home.ts` holds each consolidation by a ceiling from `fe-shell` on, so a task that lowers a count stays
  green without editing it, and `fe-scale` lowers every ceiling to its home.
- `getAlbumInfo` answers as `getAlbumInfo2` does for an album id. No verb this spec registers stays unserved, so
  `state-grade`, which waits on every handler task, deletes `notYet` and its test; until then each handler task
  leaves both in place.
- `state-grade` also waits on `album-notes`, so its pin is taken with `getAlbumInfo2` real.
- A playlist's `owner` on the wire is the caller's username on their own playlists and the owner's display name on
  another member's, so no member reads another's username. A client that compares `owner` with its own username to
  decide what it may edit then treats a shared playlist as not editable: the cost of the privacy rule.
- The stored-picture route serves a cover only to a member who can see one of its albums, from `playlist-ops`, the
  first task that hands a page cover hashes; today it serves any stored picture to any signed-in member.
- `get_me` lands in `note-ops`, beside the other member read, so `playlist-ops` has room for the cover check.
- `site-header` lands before the page tasks, so every page's captures show the header it has; its links to
  `/albums` and `/playlists` answer 404 until those pages merge.
- `albums-page` adds `EmptyState` to `lib/components` (`audit-web.md` section 1); no other page adds a component.
- Each `fe-` task's visual check reads the rendered leg's own capture widths, 390 and 1440 px, in both schemes; the
  page tasks read the mockup's 390 and 1280.
- The web lane is nine tasks, with `fe-static` split from `fe-shell`, so each holds the verifier's renders inside 90
  minutes.
- `held-mark`, `sizing-bound`, and `vorbis-pictures` wait on `fe-menu`, so a second task stays launchable beside the
  one-at-a-time header and pages; if the web lane stops before `fe-menu`, they wait for the next sitting.
- `copycheck` compares `memberstate.ts` with `copy.js` key by key, calling each string function with fixed
  arguments, so a page's words match the approved deck verbatim.
- `fails` counts each named mutation once, a `single-home:` failure line included; `gated` reads the gate's own
  closing line; `recmatch` compares each Decision section whole. The merge terms' own helpers are playback's.
- #409 joins as `prune-history`; plays are never pruned.

## Rulings at approval

1. A re-added member gets their own rows back; their editor rows on others' playlists are deleted at removal (Geoff,
   2026-12-20, "1", the first of three options). Record 0091 says so.
2. `streamer` puts ratings on its 2.1 list (`:279`, `:1103`); this spec keeps `setRating` in `stars` on Claude's
   recommendation, since the task builds the same table and music apps show the control. Geoff's approval covers it.

## Words

Under record 0071, the Microsoft standard, and `deck.ts`'s register. Every string on the two pages and the header is
`copy.js`'s, word for word, in `web/src/lib/copy/memberstate.ts`, with the site name from the server.

| Where | String |
| --- | --- |
| `updatePlaylist` from a member neither owner nor editor, error 50 | `Only the playlist’s owner and the members they name can change it.` |
| `deletePlaylist`, or a rename, comment, or `public` from an editor, error 50 | `Only the playlist’s owner can rename or delete it.` |
| `getPlaylists` with another `username`, error 50 | `A member can list only their own playlists.` |
| `getAlbumInfo2` `notes`, after the note and a blank line when there is one | `copy.js` `al_line`: `cd` `From {name}’s CD.`; `vinyl` `From {name}’s vinyl.`; `bought` `From {name}’s download.`; `own_recording` `{name}’s own recording.`; any other source `Added by {name}.`; `{name}` is the adder's display name |
| `deck.ts`, Detail `note_too_long` | `copy.js` `al_too_long`: `This note is {n} characters. Shorten it to 500 or fewer.` |
| `deck.ts`, Detail `unknown_member` | `That member isn’t in this library.` |

## Backlog sweep

Scoped to `### queue`, the On touch items the Files lines match, the Unplaced web refactor items, and the folded
items. `check-backlog --due` printed `BACKLOG.md:1150: #221 carries no date`, so a full sweep is due. Approval lands
these verdicts, the "Milestones" amendment, and new Unplaced items for the audit's visible changes; `research`
gives each one's evidence.

| Item | Verdict |
| --- | --- |
| #357, #370, #392, #409 | fold: `held-mark`, `vorbis-pictures`, `sizing-bound`, `prune-history` |
| #405 | fold: `site-header`, with `get_me` in `note-ops` |
| #280 | fold: `fe-shell` |
| #274 | fold: `fe-alert` |
| #315, #260 | fold: `fe-api` (#315 reworded to six copies) |
| #314, #316 (its first step) | fold: `fe-static` (#314) and `fe-printed`; the night keyline stays in #316 |
| #281 | fold: `fe-sleeve` |
| #276 | fold: `fe-scale` |
| #45 | reword to lyrics and radio: `state-record` records `nowPlaying` |
| #403, #232, #31 | done |
| #188, #213, #215, #80, #399 | reword: references moved |
| #275, #278, #309, #363, #79, #82, #155 | keep: each changes what a member sees (`audit-web.md`, "Changes what a member sees") |
| The audit's other visible changes | file: the covers' night keyline, grain and one die-cut face, `font-mono text-xs`, semibold row names, muted hints, the admin pages on the intake field, one autofill attribute set, 2rem sections, the display sizes, the picker's `file-input` |
| #50, #331, #333, #407, #153, and 42 On touch items | keep |

## Proposed records

Each is in `research`, "Proposed records", in full. Approval accepts them, and `schema` writes each as
`Accepted` in its first commit.

| Record | Choice |
| --- | --- |
| 0089 | Member rows key on `users.id` and the catalog's ids with `ON DELETE CASCADE`; a playlist's wire id is a random `id.ID`; one package owns each area; member fields join in `internal/subsonic` |
| 0090 | A play is a `submission=true` scrobble, kept for the store's life; now-playing is one row an app password, answered only to its member |
| 0091 | Removal keeps a member's own rows (stars, ratings, plays, queue, playlists, notes), hidden from the others until a re-add; it deletes their editor rows on other members' playlists, since a grant someone else made never revives (Geoff, 2026-12-20, option 1) |
| 0092 | A playlist answers its owner, its editors, and every member when public; editors change its songs, and its owner everything else; deltas apply to the caller's view |

Screened out, each reason in `research`: `added_by` as `albums.user_id`, the 500-character note, the `playlist:`
reference kind, `notYet` kept, the display names a member reads, the 8-day prune, and the notes' source phrases.

## Tasks

Stops: every merge is covered by Geoff's advance word, so the chain stops only where a merge term fails. The web
lane is one chain, each the next one's parent: `fe-shell`, `fe-static`, `fe-alert`, `fe-dialog`, `fe-api`,
`fe-printed`, `fe-sleeve`, `fe-menu`, `fe-scale`. The Go spine: `schema`, after `stubs`; `playlists`;
`playlist-edits`; `playlist-ops`, after `prune-history` and `fe-sleeve`; `note-ops`, after `album-notes`. `schema`
with `stubs` also frees `album-notes`, `stars`, `plays` (then `play-counts`), and `play-queue`; `state-grade` waits
on `state-record`, `stars`, `play-counts`, `playlist-edits`, `play-queue`, and `album-notes`. After `note-ops` and
`fe-scale`, one at a time: `site-header`, `albums-page`, `playlists-page`, and `albums-admin`. `held-mark`,
`sizing-bound`, and `vorbis-pictures` wait on `fe-menu`, so they fill the slot beside the page tasks.

| Task | Tier | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
| `schema` | ask | none | none | 85 | web-auth-security | Opus |
| `stubs` | ask | none | none | 85 | web-auth-security | Opus |
| `state-record` | show | none | none | 85 | none | Opus |
| `playlists` | ask | `schema` | `stubs` | 90 | web-auth-security | Opus |
| `playlist-edits` | ask | `playlists` | none | 85 | web-auth-security | Opus |
| `playlist-ops` | ask | `playlist-edits` | `prune-history`, `fe-sleeve` | 90 | web-auth-security | Opus |
| `album-notes` | ask | `schema` | `stubs` | 80 | web-auth-security | Opus |
| `note-ops` | ask | `album-notes` | `playlist-ops` | 90 | web-auth-security | Opus |
| `stars` | ask | `schema` | `stubs` | 85 | web-auth-security | Opus |
| `plays` | ask | `schema` | `stubs` | 85 | web-auth-security | Opus |
| `play-counts` | ask | `plays` | none | 70 | web-auth-security | Opus |
| `play-queue` | ask | `schema` | `stubs` | 80 | web-auth-security | Opus |
| `state-grade` | ask | `state-record` | `stars`, `play-counts`, `playlist-edits`, `play-queue`, `album-notes` | 90 | web-auth-security | Opus |
| `fe-shell` | ask | none | none | 90 | svelte, daisyui-a11y, visual-verifier | Opus |
| `fe-static` | ask | `fe-shell` | none | 90 | svelte, daisyui-a11y, visual-verifier | Opus |
| `fe-alert` | show | `fe-static` | none | 90 | svelte, daisyui-a11y, visual-verifier | Sonnet |
| `fe-dialog` | ask | `fe-alert` | none | 90 | svelte, daisyui-a11y, visual-verifier | Opus |
| `fe-api` | show | `fe-dialog` | none | 85 | svelte, visual-verifier | Sonnet |
| `fe-printed` | show | `fe-api` | none | 85 | svelte, daisyui-a11y, visual-verifier | Sonnet |
| `fe-sleeve` | show | `fe-printed` | none | 90 | svelte, daisyui-a11y, visual-verifier | Sonnet |
| `fe-menu` | show | `fe-sleeve` | none | 90 | svelte, daisyui-a11y, visual-verifier | Sonnet |
| `fe-scale` | show | `fe-menu` | none | 90 | svelte, visual-verifier | Sonnet |
| `site-header` | ask | `note-ops` | `fe-scale` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `albums-page` | ask | `note-ops` | `site-header` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `playlists-page` | ask | `playlist-ops` | `albums-page` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `albums-admin` | ask | `albums-page` | `playlists-page` | 80 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `prune-history` | ask | none | none | 70 | web-auth-security | Opus |
| `held-mark` | ask | none | `fe-menu` | 75 | web-auth-security | Opus |
| `sizing-bound` | ask | none | `fe-menu` | 65 | web-auth-security | Opus |
| `vorbis-pictures` | show | none | `fe-menu` | 65 | none | Sonnet |

The critical path, the web lane to `fe-sleeve`, then `playlist-ops`, `note-ops`, `site-header`, and the three page
tasks, is 1,150 planned minutes; the 30 tasks plan 2,525. Five tasks can launch at the first tick. The web lane and
the Go handlers keep two launchable until `note-ops`, and from `fe-menu` on the three held fixes and `state-grade`
stand beside the one-at-a-time header and page tasks. If `schema` or `stubs` stops, the web lane, `state-record`,
`prune-history`, and the three fixes still plan 1,160 minutes. Each `fe-` task's minutes include about 10 for the
visual verifier's master and head renders.

`standards:diff-reviewer` reads every task. An Opus task builds test-first on its Go, with mutation proofs
(`dubplate-build` "Conventions"); a Sonnet task's spec names each change. Outside input is the query string of every
`/rest` request and the body of every `/api/v1` operation; nothing trusts it, and an id reaches a row only by an
owner's lookup under the caller's catalog viewer, an admin's included. A web task reads
`docs/specs/2026-09-24-visual-identity-design.md`, `mockup` `COMPOSITION.md`, and `audit-web.md`. A task that adds an
export names its production caller (record 0049). A new `/api/v1` operation takes a row in
`internal/ops/privilege.go` and its test, a positional argument to `opshttp.NewMount` at its one call
(`servewire.go:177`), and for each refusal a Detail in `internal/ops/details.go`, its row in `errors_test.go`, and its
line in `deck.ts`. A handler reads songs, albums, and artists through `schema`'s catalog reads, never a catalog
table.

A goal's `-run` pattern is anchored and names one test, whose subtests carry the cases, with the build tags the
test file declares. In a table cell, `\|` stands for a shell pipe. `T` is the task's name and `B` is
`$(git merge-base origin/master HEAD)`. A test named `Test<X>` in a package that does not exist yet prints
`directory not found` today, and one in a package that exists prints `[no tests to run]` (`research`).

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passed on the head | `bash scripts/gate.sh --merge`, by `dubplate-build` "Full-suite home"; then `gated <n>` | not run | `ok`: the body's `## Gate` quotes `gate exit: 0` and `git rev-parse HEAD` equal to the head |
| CI passes on the head | `gh pr checks <n>` | no pull request | exit 0, or term 1's docs-only form |
| The review read the head | `reviewed <n>` | no pull request | `same` |
| Changes stay in Files | `outside "$T"` | nothing | nothing |
| The ledgers are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude corpus/cases; git diff --diff-filter=DMR --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The exclusions only shrink | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| No Go test reaches the network | `nonet $PKGS ./cmd/dubplate-server/`, with `PKGS` the task's Go packages | every line `ok` | every line `ok`, and no `--- SKIP` line |
| Each record the task owns is the one approved | `firstrec <number>`; `recmatch <number>`; `bash scripts/check-records.sh` | no such file; no such file; `0 problems.` | `Accepted`; `match`; `0 problems.` |
| `## Proofs` holds the task's mutations | `fails <n>` | no pull request | at least the task's count |

The helpers, beside those under "Merge terms":

```bash
outside() { mapfile -t x < <(files "$1" | sed 's/^/:(exclude,glob)/'); git diff --name-only "$B" -- . "${x[@]}"; }
firstrec() { c=$(git log --reverse --format=%H "$B"..HEAD | head -1); git show "$c:$(git ls-files "docs/decisions/$1-*.md")" | grep -A2 '^## Status'; }
recmatch() { local f d r; f=$(git ls-files "docs/decisions/$1-*.md"); d=$(awk -v h="### $((10#$1))." 'index($0,h)==1{on=1;next} /^### /{on=0} on&&/^`## Decision`/{grab=1; sub(/^`## Decision` /,"")} grab&&/^$/{exit} grab{print}' "$research" | tr '\n' ' ' | tr -s ' ' | sed 's/ $//'); [ -n "$d" ] || { echo "error: no proposed record $1"; return 1; }; r=$(awk '/^## Decision$/{on=1;next} /^## /{on=0} on' "$f" | tr '\n' ' ' | tr -s ' ' | sed 's/^ //; s/ $//'); if [ "$r" = "$d" ]; then echo match; else echo "no match"; fi; }
missing() { f=$1; shift; for t in "$@"; do grep -qF -- "$t" "$f" || echo "$t"; done; }
fails() { section "$1" Proofs | awk '/^#* *Mutation: /{name=$0; sub(/^#* *Mutation: /,"",name); next} name!="" && (/--- FAIL: Test/ || (/single-home: / && !/single-home: passed/)) {seen[name]=1} END {n=0; for (k in seen) n++; print n}'; }
gated() { h=$(headsha "$1"); s=$(section "$1" Gate); if [ -z "$h" ] || [ -z "$s" ]; then echo "error: empty read"; elif grep -qF "$h" <<< "$s" && grep -qE '^gate exit: 0 \(log: /tmp/cairn-gate-[0-9]+/[0-9a-f]+/gate\.log, [0-9]+ lines\)$' <<< "$s"; then echo ok; else echo "no gate run on $h"; fi; }
nonet() { u=$(id -u); unshare -rn sh -c "ip link set lo up && exec unshare --map-user=$u --map-group=$u -U \
  env GOTOOLCHAIN=local GOPROXY=off go test -count=1 -v $*" 2>&1 | grep -E '^(ok|FAIL)|--- SKIP'; }
copycheck() { (cd web && node --experimental-strip-types --no-warnings -e "
const fs=require('node:fs'),vm=require('node:vm');const ctx={};
vm.runInNewContext(fs.readFileSync('../docs/research/2026-12-19-member-state-mockup/copy.js','utf8')+';globalThis.C=C;',ctx);
const S={n:375,total:1214,when:'December 14',src:'vinyl',who:'Ana',line:'From Ana’s vinyl.',album:'Two Sevens Clash',name:'Sunday dub',names:['Ana','Rob'],songs:12,time:'1 hr 38 min',q:'super ape'};
const args=f=>{const m=f.toString().match(/^\(?([^)=]*)\)?\s*=>/);return (m?m[1]:'').split(',').map(s=>s.trim()).filter(Boolean).map(p=>S[p]);};
import('./src/lib/copy/memberstate.ts').then(m=>{const M=m.MEMBER_STATE||{};let bad=[],n=0;for(const k of Object.keys(ctx.C).filter(k=>k.startsWith('$1'))){n++;const a=ctx.C[k],b=M[k];let va,vb;try{va=typeof a==='function'?a(...args(a)):a;vb=typeof b==='function'?b(...args(a)):b}catch(e){vb=undefined}if(va!==vb)bad.push(k)}console.log(bad.length?'copycheck: '+bad.length+' of '+n+' differ: '+bad.join(' '):'copycheck: '+n+' keys match')}).catch(e=>console.log('copycheck: error: '+e.code))
"); }
```

Each goal also holds: the body carries the `From spec` line, `## Gate`, `## Proofs`, `## Review` with its
`Reviewed <sha>` line, and the `task-score` comment, and the pull request is marked ready. `## Proofs` opens each
mutation with a line `Mutation: <name>` followed by its quoted output, so `fails` counts each named mutation once.

### Task 1: `schema`

Name: schema
Tier: ask
Files: `internal/store/migrations/0021_member_state.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `cmd/dubplate-server/serve_store_test.go`, `internal/catalog/byid*.go`, `internal/stars/doc.go`, `internal/plays/doc.go`, `internal/playlist/doc.go`, `internal/playqueue/doc.go`, `internal/notes/doc.go`, `internal/archtest/layering_test.go`, `docs/decisions/0089-*.md`, `docs/decisions/0090-*.md`, `docs/decisions/0091-*.md`, `docs/decisions/0092-*.md`
Parent: none

Records 0089 to 0092, written first. Migration 0021 adds ten tables, each catalog reference `ON DELETE CASCADE`
(the store's DSN sets `_foreign_keys=1`, `internal/store/conn.go:143`): `stars` and `ratings` (`user_id`; exactly
one of `track_id`, `album_id`, `artist_id`; `starred_at`, or `rating` 1 to 5; one row a member and item); `plays`
(`id`, `user_id`, `track_id`, `credential_id`, `played_at`, `reported_at`, indexed by member and song and by member
and time); `now_playing` (`credential_id` key, `user_id`, `track_id`, `player`, `reported_at`); `playlists` (`id`,
`user_id`, `name`, `comment`, `public`, `created_at`, `changed_at`), `playlist_entries` (`playlist_id`, `position`,
`track_id`), `playlist_collaborators` (`playlist_id`, `user_id`, `added_at`); `play_queues` (`user_id` key,
`current` entry index, `position_ms`, `changed_at`, `changed_by`) and `play_queue_entries` (`user_id`, `position`,
`track_id`); `album_notes` (`album_id` key, `user_id`, `body`, `updated_at`). Times are Unix microseconds.
`tableOwners` names the five owners, each package a `doc.go`. `internal/catalog/byid.go` adds `SongsByID`,
`AlbumsByID`, and `ArtistsByID` under a viewer, in the order asked, an invisible or unknown id left out; their
callers are `stars`, `playlists`, `play-queue`, and `play-counts`. `layers` gains a row for each new package: none
imports `subsonic`, `serve`, `auth`, `ops`, `webapp`, or `intake`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The schema holds its rules | `go test ./internal/store/ -run '^TestMemberStateSchema$' -v` | `[no tests to run]` | `--- PASS`: the ten tables exist after migrating; deleting a track row removes its star, rating, play, now-playing row, playlist entry, and queue entry; deleting an album row removes its note and its star and rating; deleting an artist row removes its star and rating, each counted `1` before and `0` after; a star or rating row naming two targets, or none, is refused by its `CHECK`; a second star or rating for one member and item is refused by its unique index |
| 2 | Reads by id keep visibility and order | `go test ./internal/catalog/ -run '^TestReadsByID$' -v` | `[no tests to run]` | `--- PASS`: song ids asked as `[c a b]`, with `b` in another member's private collection and one unknown id after them, return `[c a]`; the same for albums and artists |
| 3 | The layers hold | `grep -cE 'internal/(stars\|plays\|playlist\|playqueue\|notes)' internal/archtest/layering_test.go` | `0` | `5`, and `TestLayering` passes |
| 4 | The tests can fail | `fails <n>` | no pull request | three: a catalog reference without the cascade, visibility dropped from `SongsByID`, a layer row that forbids nothing |

### Task 2: `stubs`

Name: stubs
Tier: ask
Files: `internal/subsonic/server.go`, `internal/subsonic/server_test.go`, `internal/subsonic/credential.go`, `internal/subsonic/auth.go`, `internal/subsonic/auth_test.go`, `internal/subsonic/browse.go`, `internal/subsonic/lists.go`, `internal/subsonic/search.go`, `internal/subsonic/annotate.go`, `internal/subsonic/stars.go`, `internal/subsonic/plays.go`, `internal/subsonic/playlists.go`, `internal/subsonic/playqueue.go`, `internal/subsonic/albuminfo.go`, `internal/subsonic/system_test.go`, `internal/subsonic/browse_fixture_test.go`, `internal/subsonic/memberstate_fixture_test.go`, `internal/apppass/verify.go`, `internal/apppass/verify_test.go`
Parent: none

`apppass.SignedIn` and `subsonic.Member` gain the member's `identity.UserID`. Twelve new verbs plus the two moved
register as `notYet` in five area files: `star`, `unstar`, `setRating` in `stars.go`; `scrobble`, `getNowPlaying` in `plays.go`;
`createPlaylist`, `updatePlaylist`, `deletePlaylist`, `getPlaylists`, `getPlaylist` in `playlists.go`;
`savePlayQueue`, `getPlayQueue` in `playqueue.go`; and `getAlbumInfo`, `getAlbumInfo2` move to `albuminfo.go`.
`getStarred` and `getStarred2` move unchanged to `stars.go`. `annotate.go` holds one seam that the answers in
`browse.go`, `lists.go`, and `search.go` call once: it adds `starred` and `userRating` from a stub in `stars.go`,
and `playCount` and `played` from a stub in `plays.go`, each `omitempty`. `getAlbumList`'s `starred` and `highest`
call a stub in `stars.go`, and `frequent` and `recent` one in `plays.go`. Each stub answers nothing.
`TestSystem`'s `getAlbumInfo2` row becomes a test in `server_test.go` that calls `notYet` directly on a call for
the method `someMethod`, which no table names, so it holds once every verb is served and no handler task edits
`system_test.go`. Every handler task leaves `notYet` and that test in place; `state-grade` deletes both.
`memberstate_fixture_test.go` gives the handler tests two fixture members, signed in with their `users.id`, so no
handler task edits the fixture.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Every verb is registered | `go test ./internal/subsonic/ -run '^TestMemberStateEndpoints$' -v` | `[no tests to run]` | `--- PASS`: the table names the twelve new verbs and the two moved, and `notYet` answers `dubplate does not serve someMethod yet.` |
| 2 | The member's id reaches the handler | `go test ./internal/apppass/ -run '^TestSignedInUser$' -v` | `[no tests to run]` | `--- PASS`: legacy and `apiKey` sign-ins return the fixture member's `users.id` |
| 3 | The seams change no answer | `git diff "$B" -- internal/subsonic/browse_test.go internal/subsonic/lists_test.go internal/subsonic/search_test.go \| wc -l`; `go test ./internal/subsonic/ -run '^(TestBrowse\|TestAlbumLists\|TestSearch)$'` | `0`; `ok` | `0`; `ok` |
| 4 | The tests can fail | `fails <n>` | no pull request | two: a verb left out of the table, the user id left zero |

### Task 3: `state-record`

Name: state-record
Tier: show
Files: `internal/harness/subsonic/record/**`, `internal/harness/subsonic/data/sessions/member-state.spec.json`, `internal/harness/subsonic/data/sessions/member-state/**`, `cmd/harness/record*_test.go`, `cmd/harness/memberstate*_test.go`
Exempt: `internal/harness/subsonic/data/sessions/member-state/**`
Parent: none

The least-proven assumption. The recorder gains a `playlist:<name>` reference kind, resolved from the earlier
`createPlaylist` answer that named it. A new session spec, `member-state`, opens with `getArtists`, `getArtist`, and
`getAlbum`, then exercises each of the fourteen verbs and one request for each case of L-03 and L-41 to L-49, and is
recorded by `record-reference` against the pinned digests. No test walks every committed session (`research`), so
the new one needs no ledger row.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A created playlist can be named | `go test ./internal/harness/subsonic/record/ -run '^TestPlaylistReference$' -v` | `[no tests to run]` | `--- PASS`: a later request's `playlist:Probe list` resolves to each source's own id |
| 2 | The spec covers each verb and each ledger case | `go test ./cmd/harness/ -run '^TestMemberStateSessionCases$' -v` | `[no tests to run]` | `--- PASS`, one subtest a verb for the fourteen, and one a case: L-03 `getNowPlaying` before any report; L-41 `scrobble` with `submission=false`; L-42 three ids; L-43 an unknown id; L-44 `submission=maybe`; L-45 `savePlayQueue` with no `id`; L-46 ids without `current`, and a `current` outside them; L-47 an unknown id; L-48 `getPlayQueue` after the clear; L-49 `position=-5` |
| 3 | Both references answered | `ls internal/harness/subsonic/data/sessions/member-state \| grep -c navidrome; ls internal/harness/subsonic/data/sessions/member-state \| grep -c gonic` | `0` twice, after `ls: cannot access` | equal, each the spec's request count |
| 4 | The test can fail | `fails <n>` | no pull request | one: the kind resolving to the first playlist in the answer |

### Task 4: `playlists`

Name: playlists
Tier: ask
Files: `internal/playlist/**`, `internal/subsonic/playlists*.go`, `cmd/harness/rest_contract_playlists_test.go`
Parent: schema
Hold: stubs

Record 0092 and `streamer` "Per-user state": `createPlaylist` (a name and songs, or `playlistId` of the caller's own
to replace its entries, the one whole-list write), `getPlaylists`, `getPlaylist`, and `deletePlaylist`, under
"Words". The playlist's id is its `id.ID`; `owner` is the owner's username on the caller's own playlists and the owner's
display name on another member's, so no member reads another's username; `coverArt` is its first visible song's.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The verbs answer | `go test ./internal/subsonic/ -run '^TestPlaylists$' -v` | `[no tests to run]` | `--- PASS`, literal bodies: a create of two songs answers 32 hex characters as `id`, `owner` the caller's username, `songCount` `2`, `duration` their sum, `public` `false`; another member's public playlist names its owner by display name; a replace keeps the id; a non-owner's delete answers error 50 with its "Words" text; after the owner's delete, `getPlaylist` answers error 70 |
| 2 | Visibility holds | `go test ./internal/subsonic/ -run '^TestPlaylistVisibility$' -v` | `[no tests to run]` | `--- PASS`: another member's private playlist is error 70; a public one holding a song from its owner's private collection shows another member `songCount` `1` of 2; a named member sees it in `getPlaylists`; a tombstoned owner's playlist is absent for that member; `username` of another member answers error 50 |
| 3 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractPlaylists$' -v` | `[no tests to run]` | `--- PASS` over every body claims 1 and 2 name |
| 4 | The tests can fail | `fails <n>` | no pull request | three: visibility dropped from an entry, a delete by anyone, a counter id |

### Task 5: `playlist-edits`

Name: playlist-edits
Tier: ask
Files: `internal/playlist/edit*.go`, `internal/playlist/collaborator*.go`, `internal/subsonic/playlists*.go`, `cmd/harness/rest_contract_playlists_test.go`
Parent: playlists

`updatePlaylist` and `createPlaylist` with `playlistId` from the owner or an editor. An editor changes songs only:
`songIdToAdd`, `songIndexToRemove`, and the whole-list replace that clients use to reorder. `name`, `comment`, and
`public` are the owner's. Every delta applies in one transaction against the order the caller sees, and `changed`
moves.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Deltas apply together | `go test ./internal/subsonic/ -run '^TestPlaylistEdits$' -v` | `[no tests to run]` | `--- PASS`: removing indexes `0` and `1` of `[a b c]` leaves `[c]`; an add appends; an unknown `songIdToAdd` answers error 70 and changes nothing; index `9` answers error 0 `Invalid value for parameter: songIndexToRemove.` and changes nothing; an editor's add and reorder succeed; an editor's `name`, `comment`, and `public` each answer error 50 `Only the playlist’s owner can rename or delete it.` and change nothing; another member's edit answers error 50 `Only the playlist’s owner and the members they name can change it.`; a private song the editor cannot see keeps its place |
| 2 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractPlaylists$' -v` | `--- PASS` once `playlists` merges | `--- PASS`, with every body claim 1 names |
| 3 | The tests can fail | `fails <n>` | no pull request | three: indexes read against the stored order, a partial batch committed, an editor's rename allowed |

### Task 6: `playlist-ops`

Name: playlist-ops
Tier: ask
Files: `internal/playlist/ops*.go`, `internal/playlist/playlistops/**`, `internal/member/display*.go`, `internal/pictures/serve*.go`, `internal/catalog/cover*.go`, `internal/ops/playlist*.go`, `internal/ops/privilege*.go`, `internal/ops/details.go`, `internal/ops/errors_test.go`, `internal/ops/opshttp/**`, `web/src/lib/copy/deck.ts`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/collab*_test.go`, `cmd/dubplate-server/removed*_test.go`, `internal/archtest/layering_test.go`
Parent: playlist-edits
Hold: prune-history, fe-sleeve

Three member operations. `list_playlists` answers `yours` (each playlist the caller owns: id, name, song count and
duration over the songs the caller sees, up to four distinct cover hashes, `owned` true, and its editors' ids and
display names), `shared` (each playlist naming the caller, with its owner's display name and `owned` false), and
`members` (every other live member's id and display name; never a username or an address, through
`internal/member`). `set_playlist_editors` replaces a playlist's whole editor list in one transaction.
`leave_playlist` removes the caller from a playlist that names them. These are the first answers that hand a page
cover hashes, so the stored-picture route (`internal/pictures/serve.go:40-78`), which today serves any stored picture
to any signed-in member, refuses a cover whose albums all sit in collections the viewer cannot see, through a catalog
read of the cover's albums. A playlist the caller may not change is `not_found`; an id that is no live member
is `invalid_request` with Detail `unknown_member`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The page's reads and writes | `go test ./internal/ops/opshttp/ -run '^TestPlaylistOps$' -v` | `[no tests to run]` | `--- PASS`: literal `list_playlists` answers for an owner and an editor; a playlist whose songs repeat one cover lists it once, and one with five covers lists four; no answer holds `@` or any member's username; `set_playlist_editors` naming a removed member answers `unknown_member` and leaves the list as it was; an editor's set answers `not_found`; `leave_playlist` drops the caller |
| 2 | An editor edits over `/rest` | `go test ./cmd/dubplate-server/ -run '^TestCollaboratorEdits$' -v` | `[no tests to run]` | `--- PASS`: after the set, the member's `updatePlaylist` adding a song answers `ok`; after `leave_playlist`, error 50 |
| 3 | Removal hides and a re-add restores (record 0091) | `go test ./cmd/dubplate-server/ -run '^TestRemovedMemberState$' -v` | `[no tests to run]` | `--- PASS`: after the roster removes the owner, the editor's `getPlaylists` and `shared` omit the playlist; after it removes an editor, the owner's editor list and `members` omit them and the editor row is gone from the store; after each re-add the removed member's own rows return and the deleted editor row does not |
| 4 | Covers follow visibility | `go test ./internal/pictures/ -run '^TestCoverVisibility$' -v` | `[no tests to run]` | `--- PASS`: a cover whose one album is in another member's private collection answers 404 to that member and 200 to its owner; an artist photo and a picture no album carries answer as today |
| 5 | The tests can fail | `fails <n>` | no pull request | four: the owner check removed, a username in `members`, the tombstone filter dropped, the cover check removed |

### Task 7: `album-notes`

Name: album-notes
Tier: ask
Files: `internal/notes/**`, `internal/catalog/adder*.go`, `internal/subsonic/albuminfo*.go`, `cmd/harness/rest_contract_albuminfo_test.go`
Parent: schema
Hold: stubs

`getAlbumInfo2` and `getAlbumInfo` for an album id: `musicBrainzId` the release id, and `notes` the note and its
source line under "Words". `catalog.AlbumAdder` reads the adder's id, display name, and source under the viewer;
`internal/notes` reads the note and hides a removed writer's.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The note reaches apps | `go test ./internal/subsonic/ -run '^TestAlbumInfo$' -v` | `[no tests to run]` | `--- PASS`, literal `notes` for a noted `vinyl` album, an unnoted `cd` album, and a `folder_admit` one; a tombstoned writer's note is absent and its source line stays; another member's private album answers error 70 |
| 2 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractAlbumInfo$' -v` | `[no tests to run]` | `--- PASS` |
| 3 | The tests can fail | `fails <n>` | no pull request | two: visibility dropped, a removed writer's note shown |

### Task 8: `note-ops`

Name: note-ops
Tier: ask
Files: `internal/notes/ops*.go`, `internal/notes/notesops/**`, `internal/catalog/adder*.go`, `internal/member/display*.go`, `internal/ops/note*.go`, `internal/ops/me*.go`, `internal/ops/privilege*.go`, `internal/ops/details.go`, `internal/ops/errors_test.go`, `internal/ops/opshttp/**`, `web/src/lib/copy/deck.ts`, `cmd/dubplate-server/servewire.go`, `internal/archtest/layering_test.go`
Parent: album-notes
Hold: playlist-ops

Three member operations. `get_me` answers the caller's display name and whether they are an admin (#405).
`list_my_albums` answers the albums the caller added, newest first, 50 a page by `offset`,
with the total; each album has its id, title, artist, cover hash, the date it came in, its source, its note, and
`yours`. An admin's `all` lists every album the admin's viewer sees, takes a `search` on artist or title, and adds
each adder's display name; a member's `all` is `forbidden`. `set_album_note` writes a note, and empty text deletes
it. Only the adder or an admin writes, under their own viewer; anyone else is `forbidden`; past 500 characters is
`invalid_request` with Detail `note_too_long`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The page's reads | `go test ./internal/ops/opshttp/ -run '^TestAlbumNoteOps$' -v` | `[no tests to run]` | `--- PASS`: 51 albums give a first page of 50 and a total of `51`, newest first, with literal fields; an admin's `all` with `search=super ape` finds the album by title and `search=perry` by artist, names its adder, and omits another member's private album; a member's `all` is `forbidden` |
| 2 | The writes | `go test ./internal/ops/opshttp/ -run '^TestAlbumNoteWrites$' -v` | `[no tests to run]` | `--- PASS`: the adder's and an admin's writes answer `ok`; another member's is `forbidden`; an admin's write to another member's private album is `not_found`; 501 characters is `note_too_long` and 500 is `ok`; empty text deletes |
| 3 | Who the caller is | `go test ./internal/ops/opshttp/ -run '^TestGetMe$' -v` | `[no tests to run]` | `--- PASS`: a member's answer has their display name and `admin` false, an admin's `admin` true, and neither holds a username or an address |
| 4 | The tests can fail | `fails <n>` | no pull request | three: the adder check removed, the viewer dropped from `all`, the limit off by one |

### Task 9: `stars`

Name: stars
Tier: ask
Files: `internal/stars/**`, `internal/subsonic/stars*.go`, `cmd/harness/rest_contract_stars_test.go`
Parent: schema
Hold: stubs

`star`, `unstar` (each `id`, `albumId`, `artistId`, repeatable), `setRating` (0 clears, 1 to 5), `getStarred`,
`getStarred2`, `getAlbumList`'s `starred` and `highest`, and the seam's `starred` and `userRating`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Stars and ratings answer | `go test ./internal/subsonic/ -run '^TestStars$' -v` | `[no tests to run]` | `--- PASS`, literal bodies: a starred song, album, and artist list in `getStarred2` and carry `starred` in `getAlbum` for the starrer alone; `unstar` removes; a batch with an unknown or private id answers error 70 and stars nothing; no id answers error 10; two members rate one song 2 and 5, each reads their own `userRating`, and each member's `highest` orders by their own ratings; `setRating` with `0` clears the caller's rating alone; rating `6` answers error 0 `Invalid value for parameter: rating.` |
| 2 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractStars$' -v` | `[no tests to run]` | `--- PASS` |
| 3 | The tests can fail | `fails <n>` | no pull request | three: another member's star shown, a partial batch committed, rating 6 stored |

### Task 10: `plays`

Name: plays
Tier: ask
Files: `internal/plays/**`, `internal/subsonic/plays*.go`, `cmd/harness/rest_contract_plays_test.go`
Parent: schema
Hold: stubs

Record 0090: `scrobble` and `getNowPlaying`, to L-03 and L-41 to L-44, and #45's `nowPlaying` half.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Scrobbles follow the ledger | `go test ./internal/subsonic/ -run '^TestScrobble$' -v` | `[no tests to run]` | `--- PASS`: `submission=false` writes no play (L-41); three ids write three (L-42); two `time` values for three ids answer error 0 `Invalid value for parameter: time.`; an unknown id answers error 70 and writes none of the batch (L-43); `submission=maybe` answers error 0 `Invalid value for parameter: submission.` (L-44) |
| 2 | Now-playing is the member's own | `go test ./internal/subsonic/ -run '^TestNowPlaying$' -v` | `[no tests to run]` | `--- PASS`: idle answers `"nowPlaying":{"entry":[]}` (L-03); after a report the member sees the song with `username`, `minutesAgo` `0`, and `playerName` the `c` value; another member sees none; past the song's duration none |
| 3 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractPlays$' -v` | `[no tests to run]` | `--- PASS` |
| 4 | The tests can fail | `fails <n>` | no pull request | three: `submission=false` counted, a partial batch written, another member's entry shown |

### Task 11: `play-counts`

Name: play-counts
Tier: ask
Files: `internal/plays/count*.go`, `internal/subsonic/plays*.go`
Parent: plays

The seam's `playCount` and `played`, and `getAlbumList`'s `frequent` and `recent`: sums over the member's own plays.
An album's `playCount` sums its songs' plays.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Counts are sums | `go test ./internal/subsonic/ -run '^TestPlayCounts$' -v` | `[no tests to run]` | `--- PASS`: three plays of song A and one of B show `playCount` `3` and `1`, the album `4`, `played` the last time; `frequent` and `recent` give literal orders; another member sees no count |
| 2 | The tests can fail | `fails <n>` | no pull request | two: counts across members, `recent` by first play |

### Task 12: `play-queue`

Name: play-queue
Tier: ask
Files: `internal/playqueue/**`, `internal/subsonic/playqueue*.go`, `cmd/harness/rest_contract_playqueue_test.go`
Parent: schema
Hold: stubs

`savePlayQueue` and `getPlayQueue` to L-45 to L-49; `changedBy` is the `c` value.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The queue follows the ledger | `go test ./internal/subsonic/ -run '^TestPlayQueue$' -v` | `[no tests to run]` | `--- PASS`: no `id` clears (L-45), and `getPlayQueue` then answers `"playQueue":{"username":"<member>","changed":"0001-01-01T00:00:00Z","changedBy":""}` (L-48); ids without `current` answer error 10 `Required parameter is missing: current.`, and a `current` outside them error 0 `Invalid value for parameter: current.` (L-46); an unknown id answers error 70 (L-47); `position=-5` answers error 0 `Invalid value for parameter: position.` (L-49); each refusal leaves the saved queue as it was; after one member saves a queue, another member's `getPlayQueue` answers that member's own empty queue |
| 2 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractPlayQueue$' -v` | `[no tests to run]` | `--- PASS` |
| 3 | The tests can fail | `fails <n>` | no pull request | two: a refusal that writes, another member's queue read |

### Task 13: `state-grade`

Name: state-grade
Tier: ask
Files: `cmd/harness/grade*_test.go`, `internal/subsonic/server.go`, `internal/subsonic/server_test.go`, `internal/harness/subsonic/grade/**`, `internal/harness/subsonic/record/**`, `internal/harness/subsonic/data/ledger.json`, `internal/subsonic/stars*.go`, `internal/subsonic/plays*.go`, `internal/subsonic/playlists*.go`, `internal/subsonic/playqueue*.go`
Parent: state-record
Hold: stars, play-counts, playlist-edits, play-queue, album-notes

dubplate joins the `member-state` session in process, as `oracle-record` built, and is graded against Navidrome. A
divergence is fixed in the handler files, becomes a ledger row citing `streamer`, the study record, or a ledger row,
or stays in the pinned count by class. Every verb is served by then, so this task deletes `notYet` and its test.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The ledger rows hold in the joined session | `go test ./cmd/harness/ -run '^TestMemberStateLedgerRows$' -v` | `[no tests to run]` | `--- PASS`, one subtest a row, each asserting dubplate's answer: L-03 `"nowPlaying":{"entry":[]}`; L-41 an entry for the song and no `playCount`; L-42 `ok`; L-43 error 70; L-44 error 0 `Invalid value for parameter: submission.`; L-45 `ok`; L-46 error 10 `Required parameter is missing: current.`; L-47 error 70; L-48 `"changed":"0001-01-01T00:00:00Z","changedBy":""`; L-49 error 0 `Invalid value for parameter: position.` |
| 2 | The grade is pinned | `go test ./cmd/harness/ -run '^TestGradeDubplateUnledgered$' -v` | `--- PASS` for `seed` and `music-folders` | `--- PASS` for those and `member-state`, pinned at the count this task measures and quotes, with each class and its count summing to it; the pin is at most 12 times the session's request count (seed's 397 over 42 answered requests, rounded up) |
| 3 | `notYet` is gone | `grep -c 'func notYet' internal/subsonic/server.go` | `1` | `0` |
| 4 | Ledgering is bounded | `git diff "$B" -- internal/harness/subsonic/data/ledger.json \| grep -c '^+ *"id"'` | `0` | at most `6`, each citing its source |

### The web lane

Tasks 14 to 22 are `audit-web.md`'s 14 consolidation tasks and the parts `COMPOSITION.md` lands in the app, as one
chain. Each keeps the selectors the rendered leg pins and changes nothing a member sees by the audit's test, except
the changes `fe-menu` names, which Geoff approved with the design on 2026-12-20. A part with no caller today lands
with the page that first uses it (record 0049). `single-home.ts` pins each row as a ceiling, so a task that lowers a
count stays green without editing it.

Each `fe-` task proves "nothing a member sees changed" the same way, as its last claim. Before its first commit it
runs the rendered leg on master and keeps `web/rendered-captures/`; on its head it runs the leg again; and
`standards:visual-verifier` reads each pair, at the capture matrix's 390 and 1440 px in both schemes, for every page
the task's files touch. The leg's run on master's code: `--- PASS: TestRendered (769.05s)`, CI run 50573945222.

| # | Every `fe-` task | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| last | Nothing a member sees changed | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRendered$' -v`, on master and on the head | `--- PASS` in CI | `--- PASS` on both; the verifier's verdict, quoted under `## Review`, reads `same` for every pair, or names only the changes the task's goal allows |

### Task 14: `fe-shell`

Name: fe-shell
Tier: ask
Files: `web/src/lib/components/**`, `web/src/lib/setup/**`, `web/src/routes/set-up/**`, `web/src/routes/members/**`, `web/src/routes/server-settings/**`, `web/src/routes/covers-and-photos/**`, `web/src/routes/app-passwords/**`, `web/src/routes/listening-volume/**`, `web/scripts/gates/single-home.ts`, `Makefile`, `cmd/dubplate-server/web_test.go`
Parent: none

The audit's task 1 (#280): `AdminPage.svelte` becomes `PageShell.svelte` with a `before` snippet; `BackLink.svelte`
joins `lib/components`; the set-up route renders through the shell, dropping `SetupPage`'s copied status branches;
`web_test.go`'s title regex learns the shell's name. `web/scripts/gates/single-home.ts`, after `list-numerals.ts` in
the `Makefile`'s `web` target, holds the audit's section 5 rows, each a ceiling at its count on this task's head, and
prints `single-home: passed` or fails through `lib.ts`'s `fail` with a line opening `single-home:`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One shell for the signed-in pages | `grep -rl '<main' web/src \| wc -l` | `9` | `6`: the shell and the five static pages `fe-static` moves |
| 2 | The gate leg runs | `(cd web && node scripts/gates/single-home.ts)`; `grep -c single-home.ts Makefile` | `Error: Cannot find module '.../web/scripts/gates/single-home.ts'`; `0` | `single-home: passed`, naming each row and its ceiling; `1` |
| 3 | Titles stay unique | `go test ./cmd/dubplate-server/ -run '^TestRoutes_EveryPageHasAUniqueTitle$' -v` | `--- PASS` | `--- PASS` |
| 4 | The tests can fail | `fails <n>` | no pull request | two: a planted second `<main` under `web/src/routes`, which the leg refuses with a `single-home:` line, and the title regex left unchanged |
| 5 | Nothing a member sees changed | the lane's check | as above | as above |

### Task 15: `fe-static`

Name: fe-static
Tier: ask
Files: `web/src/lib/components/**`, `web/src/routes/login/**`, `web/src/routes/upload/**`, `web/src/routes/listen/**`, `web/src/routes/+error.svelte`, `web/src/lib/upload/**`, `cmd/dubplate-server/web_test.go`
Parent: fe-shell

The audit's tasks 12 and 11 (#314): login, the sign-in link page, upload, the error page, and the share page render
through `PageShell`, the lockup through `before` as `Lockup.svelte`; the store alone derives `row.art`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One shell, one owner of the art | `grep -rl '<main' web/src \| wc -l`; `grep -c 'row.art = ' web/src/lib/upload/RowPictures.svelte` | `9`; `1` | `1`; `0` |
| 2 | Nothing a member sees changed | the lane's check | as above | as above |

### Task 16: `fe-alert`

Name: fe-alert
Tier: show
Files: `web/src/lib/components/**`, `web/src/lib/feedback.ts`, `web/src/lib/admin/**`, `web/src/lib/setup/**`, `web/src/routes/upload/**`, `web/src/routes/covers-and-photos/**`, `web/src/routes/app-passwords/**`, `web/src/routes/set-up/**`
Parent: fe-static

The audit's tasks 2 and 3 (#274): `pageStatusOf` in `admin-list.svelte.ts`; `Alert` with `tone` (adding `success`),
`title`, `role`, `id`, and `actions`, which the five hand-rolled alerts adopt; `WriteNotice` takes a `Feedback`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One alert, one status map | `grep -rnE 'class="[^"]*\balert\b' web/src \| grep -v components/Alert.svelte \| wc -l`; `grep -rln "code === 'forbidden'" web/src \| wc -l` | `5`; `6` | `0`; `3`: `admin-list.svelte.ts` and the two `noteAdmin` pages |
| 2 | Nothing a member sees changed | the lane's check | as above | as above |

### Task 17: `fe-dialog`

Name: fe-dialog
Tier: ask
Files: `web/src/lib/components/**`, `web/src/routes/members/**`, `web/src/routes/app-passwords/**`, `web/src/routes/upload/**`, `web/src/lib/upload/rows/NoMatch.svelte`, `web/src/lib/setup/SetupPage.svelte`
Parent: fe-alert

The audit's tasks 4 and 5: one generic `ConfirmDialog` (`question`, `confirmLabel`, `$props.id()`, the opener's
focus), which replaces both `RemoveDialog.svelte` files; and `Field.svelte`, from the intake shape its four callers
already render.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One dialog, one field | `grep -rl 'role="alertdialog"' web/src \| wc -l`; `grep -lE 'import Field from' web/src/routes/upload/AlbumNames.svelte web/src/lib/upload/rows/NoMatch.svelte web/src/routes/upload/SourceFields.svelte web/src/lib/setup/SetupPage.svelte \| wc -l` | `3`; `0` | `1`; at least `3`, and the body names any caller left out and why |
| 2 | Nothing a member sees changed | the lane's check | as above | as above |

### Task 18: `fe-api`

Name: fe-api
Tier: show
Files: `web/src/lib/api/request.ts`, `web/src/lib/api/pictures.ts`, `web/src/lib/api/share.ts`, `web/src/lib/api/submissions.ts`, `web/src/routes/app-passwords/+page.svelte`, `web/src/lib/upload/**`, `web/src/routes/upload/**`
Parent: fe-dialog

The audit's tasks 6 and 7 (#315, #260): `serverURL(path)` from `request.ts`; `post()`'s `refused` result carries the
parsed error body and `post()` takes an optional `signal`, which leaves every other importer as it is, so
`submissions.ts` drops its own `fetch`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One base root, one fetch | `grep -rn '\.slice(0, -' web/src/lib/api web/src/routes \| wc -l`; `grep -c 'fetch(' web/src/lib/api/submissions.ts` | `6`; `1` | `1`; `0` |
| 2 | The sign-in importers are untouched | `git diff --name-only "$B" -- web/src/lib/api/auth.ts web/src/routes/login web/src/routes/members \| wc -l` | `0` | `0` |
| 3 | Nothing a member sees changed | the lane's check | as above | as above |

### Task 19: `fe-printed`

Name: fe-printed
Tier: show
Files: `web/src/lib/components/**`, `web/src/lib/styles/components.css`, `web/src/lib/upload/**`, `web/src/routes/app-passwords/admin/**`, `web/src/routes/listening-volume/**`, `web/src/routes/listen/**`
Parent: fe-api

The audit's task 8 (#316's first step): a `printed` utility shared with `.card, .alert, .list`; `Thumb` moves to
`lib/components`, where `Picker` keeps using it; `DataTable` holds the two admin tables. The night keyline stays in
#316.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One frame | `grep -rl 'shadow-strength-card' web/src --include=*.svelte \| wc -l`; `grep -c 'components/Thumb.svelte' web/src/lib/upload/pictures/Picker.svelte` | `6`; `0` | `0`; `1` |
| 2 | Nothing a member sees changed | the lane's check | as above | as above |

### Task 20: `fe-sleeve`

Name: fe-sleeve
Tier: show
Files: `web/src/lib/components/**`, `web/src/lib/upload/**`, `web/src/lib/setup/**`, `web/src/lib/copy/deck.ts`, `web/src/lib/copy/setup.ts`, `web/src/routes/listen/**`, `web/src/routes/app-passwords/**`, `web/src/routes/covers-and-photos/**`
Parent: fe-printed

The audit's tasks 9 and 10 (#281): one `Sleeve` with `size`, `stage`, and `grain`, both die-cut faces behind a prop
and the pinned class names kept; `createCopyPress()`; `ExternalLink` and `CopyField` move to `lib/components`, and
`COPY_VALUE` and `COPIED_VALUE` to `deck.ts`; the covers page's terms link becomes `ExternalLink`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One sleeve, one copy press | `grep -rlE '^\s*\.jacket\|\.jacket \{\|\.jacket\{' web/src \| wc -l`; `grep -rl COPIED_MS web/src \| wc -l`; `grep -c ExternalLink web/src/routes/covers-and-photos/+page.svelte` | `2`; `2`; `0` | `1`; `1`; at least `1` |
| 2 | Nothing a member sees changed | the lane's check | as above | as above |

### Task 21: `fe-menu`

Name: fe-menu
Tier: show
Files: `web/src/lib/components/**`, `web/src/lib/styles/components.css`, `web/src/lib/upload/**`, `web/src/routes/upload/**`, `web/scripts/rendered/upload.ts`, `web/scripts/rendered/rows.ts`, `web/scripts/rendered/run.ts`
Parent: fe-sleeve

This task lands `COMPOSITION.md`'s shared parts that have a caller today. The upload page's row menu adopts
`Menu.svelte`, a disclosure menu, and the upload row adopts `ListRow.svelte` for its indent. `components.css` centers
menu items at 44 px, prints the menu panel and `.modal-box`, and sets inputs at 44 px. Geoff approved these visible
changes with the design, and the verifier allows them and no other: menu items 44 px with their text's top and
bottom gaps within 2 px of each other (today 8 and 19, `research-uiux.md`); the row menu's 2 px keyline and 3 px hard
shadow; the confirm dialog's 2 px keyline and 3 px shadow; inputs 44 px high on every page that has one; and the upload
row's text column at most 4 px further right on a row under 28rem (its gap from 12 to 16 px) and unmoved from 28rem.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each part has a production caller | `grep -rln 'import Menu from' web/src --include=*.svelte`; `grep -rln 'import ListRow from' web/src --include=*.svelte`; `grep -c 'align-content: center' web/src/lib/styles/components.css` | nothing; nothing; `0` | `web/src/routes/upload/ReadyList.svelte`; `web/src/lib/upload/rows/UploadRow.svelte`; at least `1` |
| 2 | The visible changes are the approved ones | the lane's check, with master's captures made by this task before its first commit | `--- PASS` in CI | `--- PASS` on both; the leg gains rows that measure the menu items' height and gaps, both shadows, the upload row's indent at 390 and 1440, and every `.input`'s height on each page the leg renders; the verifier names only the changes above |
| 3 | The tests can fail | `fails <n>` | no pull request | two: the centering rule removed, the dialog's shadow removed |

### Task 22: `fe-scale`

Name: fe-scale
Tier: show
Files: `web/src/lib/components/**`, `web/src/lib/setup/**`, `web/src/lib/upload/**`, `web/src/lib/styles/components.css`, `web/src/lib/feedback.ts`, `web/src/lib/api/v1.ts`, `web/src/routes/upload/**`, `web/src/routes/covers-and-photos/**`, `web/src/routes/app-passwords/**`, `web/src/routes/listening-volume/**`, `web/src/routes/server-settings/**`, `web/src/routes/listen/**`, `web/scripts/gates/single-home.ts`, `web/scripts/rendered/covers.ts`, `web/scripts/rendered/rows.ts`
Parent: fe-menu

The audit's tasks 13 and 14, and #276: `link-target` and the three named flow spaces; `text-pretty` for the arbitrary
`[text-wrap:pretty]`; `.toggle-error` in the state-border rule; the menu's keyline as `border-(--keyline-base)`;
`mono-data` for `text-[13px]`; `valueRefusalText` and `numericSetting` for the three admin pages; the three rendered
helpers to `rows.ts`. Last, each `single-home.ts` ceiling drops to its one home.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | No arbitrary scale values | `grep -rhoE '\[--flow-space:\|\[text-wrap:\|text-\[[0-9]+px\]' web/src \| wc -l` | `46` | `0` |
| 2 | Each part has one home | `(cd web && node scripts/gates/single-home.ts)` | `Error: Cannot find module` | `single-home: passed`, each ceiling at its home's count |
| 3 | The helpers are shared | `grep -cE 'function (settingWrites\|politeAnnouncement\|resettingAfter)' web/scripts/rendered/covers.ts web/scripts/rendered/rows.ts` | `3`; `0` | `0`; `3` |
| 4 | Nothing a member sees changed | the lane's check | as above | as above |

### The header and the pages

`site-header` lands first, so every page task's captures show the header it has; its links to `/albums` and
`/playlists` answer 404 until those pages merge. Each task builds `mockup`'s scenes and adds no part the component
layer carries, except where its claim 5 names one. Its rendered test serves the page over its operations with
fixtures in the named states; the visual verifier compares each screenshot with
`docs/research/2026-12-19-member-state-mockup/captures/<scene>-<width>.png`, at 390 and 1280 px, and at 1280 in the
night palette where a `-night` capture exists. `web/src/lib/copy/memberstate.ts` exports `MEMBER_STATE` with
`copy.js`'s keys and imports nothing, so `copycheck` compares them. Claims 3 to 6 are read at each task's own merge
base.

### Task 23: `site-header`

Name: site-header
Tier: ask
Files: `web/src/lib/components/**`, `web/src/lib/styles/components.css`, `web/src/lib/api/me*.ts`, `web/src/lib/copy/**`, `web/src/routes/app-passwords/admin/**`, `web/src/routes/listening-volume/**`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_header_test.go`, `cmd/dubplate-server/rendered_test.go`
Parent: note-ops
Hold: fe-scale

`COMPOSITION.md` "The header" (#405): the second row from `sm` with the four member pages; below `sm`, one Menu with
every destination and Sign out; Admin as a disclosure through `Menu.svelte`; the 4 px current-page bar, and in a menu
the bar, the tint, and `aria-current="page"`. `get_me` replaces the browser-kept admin hint and the two pages'
`noteAdmin` reads. A label that differs from its page's title takes the title's words. Scenes: `header-menu-390`,
`header-admin-menu-1280`, and `header-admin-page-1280`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedHeader$' -v` | `[no tests to run]` | `--- PASS` over the three captures, each read against its image; an admin on a phone reaches every admin page from the Menu |
| 2 | The menus behave | the same run | `[no tests to run]` | the Admin button sets `aria-expanded`, closes on Escape and an outside click, and every item is 44 px and one line at 320 px |
| 3 | No CSS is hand-rolled | `git diff -U0 "$B" -- ':(glob)web/src/**/*.svelte' \| grep -c '^+.*<style'`; `git diff -U0 "$B" -- ':(glob)web/src/**/*.css' \| grep -E '^\+[^+].*\{' \| grep -vE '\.(place-bar\|nav-place\|menu-title)'` | `0`; nothing | `0`; nothing |
| 4 | Colors are tokens | `(cd web && node scripts/gates/g1.ts)`; `(cd web && node scripts/gates/unlayered-count.ts)` | `g1: passed, read 106 file(s), no hardcoded color found.`; `unlayered-count: passed, 1 unlayered rule(s), matching the pinned list of 1.` | `g1: passed` with any count; the same pinned list |
| 5 | Parts are reused | `(cd web && node scripts/gates/single-home.ts)`; `git diff --diff-filter=A --name-only "$B" -- web/src/lib/components` | `Error: Cannot find module`; nothing | `single-home: passed`; nothing |
| 6 | The strings are `copy.js`'s | `copycheck nav_` | `copycheck: error: ERR_MODULE_NOT_FOUND` | `copycheck: 14 keys match` |

### Task 24: `albums-page`

Name: albums-page
Tier: ask
Files: `web/src/routes/albums/**`, `web/src/lib/api/notes*.ts`, `web/src/lib/copy/memberstate.ts`, `web/src/lib/copy/title.ts`, `web/src/lib/components/**`, `web/src/lib/styles/components.css`, `web/scripts/rendered/**`, `internal/webapp/**`, `cmd/dubplate-server/rendered_albums_test.go`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/routes*.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`, `web/scripts/gates/deck-coverage.ts`
Parent: note-ops
Hold: site-header

"Your albums" at `/albums`, over `list_my_albums` and `set_album_note`, by `COMPOSITION.md` "The row" and "Your
albums": `Thumb` at 56 px, `ListRow` with its panel, the growing field, the count from 375 characters, and the empty
state through `EmptyState` (`audit-web.md` section 1). Scenes: `albums`, `albums-write`, `albums-edit` (and
`albums-edit-night`), `albums-near-limit` (a note of 400 characters), `albums-too-long` (520), `albums-saved`, and
`albums-empty`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedAlbums$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width, each read by the visual verifier against its capture |
| 2 | The note keeps its rules | the same run | `[no tests to run]` | rows assert the field grows from 3 to 12 lines; at 374 characters no count shows, and at 375 `375 of 500 characters`; at 501 Save puts `This note is 501 characters. Shorten it to 500 or fewer.` above the field and sends nothing; Save returns focus to the row's action |
| 3 | No CSS is hand-rolled | `git diff -U0 "$B" -- ':(glob)web/src/**/*.svelte' \| grep -c '^+.*<style'`; `git diff -U0 "$B" -- ':(glob)web/src/**/*.css' \| grep -E '^\+[^+].*\{' \| grep -vE '\.(thumb\|note-field\|caret)'` | `0`; nothing | `0`; nothing |
| 4 | Colors are tokens | `(cd web && node scripts/gates/g1.ts)`; `(cd web && node scripts/gates/unlayered-count.ts)` | `g1: passed, read 106 file(s), no hardcoded color found.`; `unlayered-count: passed, 1 unlayered rule(s), matching the pinned list of 1.` | `g1: passed` with any count; the same pinned list |
| 5 | Parts are reused | `(cd web && node scripts/gates/single-home.ts)`; `git diff --diff-filter=A --name-only "$B" -- web/src/lib/components` | `Error: Cannot find module`; nothing | `single-home: passed`; only `web/src/lib/components/EmptyState.svelte` |
| 6 | The strings are `copy.js`'s | `copycheck al_` | `copycheck: error: ERR_MODULE_NOT_FOUND` | `copycheck: 26 keys match` |

### Task 25: `playlists-page`

Name: playlists-page
Tier: ask
Files: `web/src/routes/playlists/**`, `web/src/lib/api/playlist*.ts`, `web/src/lib/copy/memberstate.ts`, `web/src/lib/copy/title.ts`, `web/src/lib/components/**`, `web/src/lib/styles/components.css`, `web/scripts/rendered/**`, `internal/webapp/**`, `cmd/dubplate-server/rendered_playlists_test.go`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/routes*.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`, `web/scripts/gates/deck-coverage.ts`
Parent: playlist-ops
Hold: albums-page

"Playlists" at `/playlists`, over `list_playlists`, `set_playlist_editors`, and `leave_playlist`, by `COMPOSITION.md`
"Playlists": two sections, the mosaic `Thumb` (four distinct covers, or the first whole), `ChoiceGroup`'s `multiple`
mode in two columns, one Save, and Leave through `ConfirmDialog`. Scenes: `playlists`, `playlists-who` (and
`playlists-who-night`), `playlists-saved`, `playlists-leave`, `playlists-alone`, and `playlists-empty`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedPlaylists$' -v` | `[no tests to run]` | `--- PASS`, one row a scene and width, each read by the visual verifier against its capture |
| 2 | The editors save as one | the same run | `[no tests to run]` | rows assert one `set_playlist_editors` request per Save, the success alert, focus back on the row's action, and the leave dialog named by its question |
| 3 | No CSS is hand-rolled | `git diff -U0 "$B" -- ':(glob)web/src/**/*.svelte' \| grep -c '^+.*<style'`; `git diff -U0 "$B" -- ':(glob)web/src/**/*.css' \| grep -E '^\+[^+].*\{' \| grep -vE '\.(thumb\.mosaic\|choice-many\|choice-grid)'` | `0`; nothing | `0`; nothing |
| 4 | Colors are tokens | `(cd web && node scripts/gates/g1.ts)`; `(cd web && node scripts/gates/unlayered-count.ts)` | `g1: passed, read 106 file(s), no hardcoded color found.`; `unlayered-count: passed, 1 unlayered rule(s), matching the pinned list of 1.` | `g1: passed` with any count; the same pinned list |
| 5 | Parts are reused | `(cd web && node scripts/gates/single-home.ts)`; `git diff --diff-filter=A --name-only "$B" -- web/src/lib/components` | `Error: Cannot find module`; nothing | `single-home: passed`; nothing |
| 6 | The strings are `copy.js`'s | `copycheck pl_` | `copycheck: error: ERR_MODULE_NOT_FOUND` | `copycheck: 25 keys match` |

### Task 26: `albums-admin`

Name: albums-admin
Tier: ask
Files: `web/src/routes/albums/**`, `web/src/lib/api/notes*.ts`, `web/src/lib/copy/memberstate.ts`, `web/src/lib/copy/title.ts`, `web/src/lib/components/**`, `web/src/lib/styles/components.css`, `web/scripts/rendered/**`, `cmd/dubplate-server/rendered_albums_test.go`
Parent: albums-page
Hold: playlists-page

An admin's view of "Your albums": `.page-tabs` ("Added by you", "All albums"), the search field, the adder in each
row's meta line, the admin's note hint, and Show more. Scenes: `albums-admin` and `albums-admin-edit`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The rendered scenes | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedAlbumsAdmin$' -v` | `[no tests to run]` | `--- PASS` over both scenes at both widths, each read against its capture; the search field is 44 px high; Show more requests `offset` `50` |
| 2 | A member sees no tabs | the same run | `[no tests to run]` | a member's `albums` row has no `tablist` and sends no `all` |
| 3 | No CSS is hand-rolled | `git diff -U0 "$B" -- ':(glob)web/src/**/*.svelte' \| grep -c '^+.*<style'`; `git diff -U0 "$B" -- ':(glob)web/src/**/*.css' \| grep -E '^\+[^+].*\{' \| grep -vE '\.page-tabs'` | `0`; nothing | `0`; nothing |
| 4 | Colors are tokens | `(cd web && node scripts/gates/g1.ts)`; `(cd web && node scripts/gates/unlayered-count.ts)` | `g1: passed, read 106 file(s), no hardcoded color found.`; `unlayered-count: passed, 1 unlayered rule(s), matching the pinned list of 1.` | `g1: passed` with any count; the same pinned list |
| 5 | Parts are reused | `(cd web && node scripts/gates/single-home.ts)`; `git diff --diff-filter=A --name-only "$B" -- web/src/lib/components` | `Error: Cannot find module`; nothing | `single-home: passed`; nothing |
| 6 | The strings are `copy.js`'s | `copycheck al_` | `copycheck: error: ERR_MODULE_NOT_FOUND` | `copycheck: 26 keys match` |

### Task 27: `prune-history`

Name: prune-history
Tier: ask
Files: `internal/apppass/prune*.go`, `internal/volume/**`, `cmd/dubplate-server/prunewire*.go`, `cmd/dubplate-server/prune*_test.go`, `cmd/dubplate-server/servewire.go`
Parent: none

#409: each owner prunes its rows older than 8 days, `app_password_uses` by `day` and `served` by `served_at`, and
serve runs both every hour under its clock. The prunes on an audio answer (`volume/meter.go:199`, `share.go:71`) call
the same function.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Old rows go on a quiet box | `go test ./cmd/dubplate-server/ -run '^TestPruneHistory$' -v` | `[no tests to run]` | `--- PASS`: with no audio served, an `app_password_uses` row and a `served` row 9 days old are gone after the hour, and one of each 7 days old stays |
| 2 | The test can fail | `fails <n>` | no pull request | one: the timer never started |

### Task 28: `held-mark`

Name: held-mark
Tier: ask
Files: `internal/intake/**`, `internal/catalog/duplicate*.go`
Parent: none
Hold: fe-menu

#357, as Geoff ruled on 2026-12-17: an `already_in_library` mark clears when the upload it was held against is
finally rejected, and stays when that upload is pushed back or waits on a match. An accepted upload is rejected at
`internal/intake/admit.go:374`, `:934`, and `:1046`, each through `move`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The mark follows its holder | `go test ./internal/intake/ -run '^TestHeldMarkClears$' -v` | `[no tests to run]` | `--- PASS`: B's track held against A's accepted upload reads no verdict after A is rejected, keeps `already_in_library` after A is pushed back, and keeps it while a second holder remains |
| 2 | The test can fail | `fails <n>` | no pull request | two: the mark cleared on a push-back, cleared while another holder remains |

### Task 29: `sizing-bound`

Name: sizing-bound
Tier: ask
Files: `internal/pictures/size*.go`, `internal/subsonic/art*.go`
Parent: none
Hold: fe-menu

#392: `Store.Sized` takes the sizing slot, or a bounded wait like `maxSearches` (`internal/pictures/search.go:26`),
before it reads the file, and answers a busy error past the bound, which `getCoverArt` (`internal/subsonic/art.go:88`)
answers as error 0.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The queue is bounded | `go test ./internal/pictures/ -run '^TestSizingQueueBound$' -v` | `[no tests to run]` | `--- PASS`: with the slot held, the bound's worth of waiters wait, the next answers busy, and no waiter has read its file |
| 2 | The test can fail | `fails <n>` | no pull request | one: the read before the slot |

### Task 30: `vorbis-pictures`

Name: vorbis-pictures
Tier: show
Files: `internal/engine/tagio/**`
Parent: none
Hold: fe-menu

#370, as Geoff ruled on 2026-12-17: `tagio.Write` drops `METADATA_BLOCK_PICTURE`, `COVERART`, and `COVERARTMIME`
when it replaces pictures, and keeps them otherwise.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The keys go with the pictures | `go test ./internal/engine/tagio/ -run '^TestWriteDropsVorbisPictures$' -v` | `[no tests to run]` | `--- PASS`: a file with all three keys keeps none after a picture replace, and all three after a write that keeps pictures |
| 2 | The test can fail | `fails <n>` | no pull request | one: the delete applied on every write |

## Launching the chain

By `building-from-specs` "Chains", with this spec's path, a usage ceiling of 95 percent, after the start conditions
under "Run rules" hold and Geoff gives the advance word under "Merge terms".

## Steps for Geoff's session

- Through `claude-infra`, before `schema` and `stubs` launch: the Ask-only list and `dubplate-build`'s risk map gain
  `internal/stars/**`, `internal/plays/**`, `internal/playlist/**`, `internal/playqueue/**`, and `internal/notes/**`.
- On approval, the backlog edits under "Backlog sweep", and the BACKLOG "Milestones" sentence and the `queue` header
  say that only streamer slice 7's report page reads the decision queue.
