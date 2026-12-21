# Research for the member-state spec

This file holds the evidence behind `docs/specs/2026-12-19-member-state.md`: the code read for the design, the
probes with their commands and output, the searches behind the file list, the measured minutes and spend, the
denials log, today's output of the done items' commands, the proposed records, the candidates the screen left out,
the backlog sweep, and the merge terms' diff against playback. Code is read at master `c82f5332` on 2026-12-19.
Probes that write ran in the session scratchpad, and the main checkout stayed clean.

## Why three playback pull requests sat

Read from each pull request's timeline (`gh api repos/glw907/dubplate/issues/<n>/timeline`). Times are UTC.

| PR | Task | Last commit, ready, merged | Cause |
| --- | --- | --- | --- |
| #116 | `member-identity` | 12-18 08:37, 18:26, 18:33 | Sat 10 hours as a draft until a second session reran its claims and marked it ready. Its body was complete: accept, 0 unmet, 4 Low findings |
| #134 | `oracle-fix` | 12-19 10:05, 11:00, 18:27 | Claim 1 asked for zero unledgered findings against 999 and 4,846; it reached 397 and 1,228, so the item stayed unmet and the review escalated (#393) |
| #135 | `volume-ops` | 12-19 13:44, 14:22, 20:06 | A product call with no precedent (an album zip's banded track count) held it under term 4 until Geoff ruled; the fix commit landed at 19:07 |

Each cause has a rule in the spec: no done item here is a global zero; Geoff's 2026-12-19 amendment to term 4 makes
a no-precedent call minor when the session took the cheapest-to-undo option; and the minutes keep a clause that
holds two CI runs.

## Code read for the design

| Fact | Where |
| --- | --- |
| The per-user verbs are not registered at all: a signed-in `star` answers error 0 `dubplate has no method named "star".` | `internal/subsonic/server.go:132-135`, `endpointTable` at `:86-100` |
| `getAlbumInfo` and `getAlbumInfo2` answer `notYet` | `internal/subsonic/browse.go:28-29`; pinned by `system_test.go:144` |
| `getStarred` and `getStarred2` answer an empty body, and `highest`, `frequent`, `recent`, and `starred` list nothing | `internal/subsonic/lists.go:19-20`, `:38`, `:319-339` |
| The wire structs that carry a member's own fields | `artist` `browse.go:128`, `album` `:296`, `song` `:359`; `albumChild` `lists.go:185` |
| `subsonic.Member` holds a username and an app password id, no user id | `internal/subsonic/credential.go:24-27`, built at `auth.go:61` from `apppass.SignedIn` (`internal/apppass/verify.go:77-80`) |
| A catalog read takes the viewer as a username | `catalog.Viewer(c.member.Username)`, `browse.go:59` |
| A share resolves its owner by username | `internal/share/share.go:119` |
| Every id is 16 random bytes, 32 hex characters on the wire | `internal/id`; folder ids alone use the counter of `0017_wire_ids.sql` |
| `albums.user_id` is `NOT NULL`, set at admission from the submission's member | `0012_catalog.sql:25`, `internal/catalog/admit.go:123`, `internal/intake/admit.go:535` |
| folder-admit sets the run's member, "the member the run's albums are added by", with source `folder_admit` | `internal/intake/folder.go:26`, `:107-108`, `:328` |
| The source answers | `internal/intake/gate/manifest.go:57`: `bought`, `cd`, `vinyl`, `free_download`, `own_recording`, `gift`, `other` |
| Removal tombstones the row, deletes `member_preferences`, keeps `member_overrides`, and revokes credentials; a re-add reactivates the same id | `internal/member/roster.go:520-568`, `:490-494` |
| A removed member's share stops serving and keeps its row | `internal/share/route.go:171`; #396 files the re-add case as a launch bug |
| Shipped migrations are pinned by hash | `internal/store/schema_test.go:327` |
| Foreign keys are on in every connection | `internal/store/conn.go:143,158,175`: `_foreign_keys=1` |
| The catalog's reads take a viewer and one id, never a list | `ReadSong` (`internal/catalog/browse.go:247`), `AlbumSongs` (`:228`), `ArtistAlbums` (`:132`); no read by a list of ids, so `schema` adds three |
| The handler tests sign in a member with no user id | `memberAuth`, `internal/subsonic/system_test.go:15-22`; `stubs` adds a fixture that signs in two members by `users.id` |
| No test walks every committed session | `grep -rn 'data/sessions' --include=*_test.go cmd internal`: each hit names `seed` or builds its own folder (`grade/ledger_test.go:32`) |
| An accepted upload is rejected through `move` | `internal/intake/admit.go:374,934,1046` |
| `Store.Sized`'s one caller | `internal/subsonic/art.go:88` |
| `served` is pruned on each audio answer | `internal/volume/meter.go:199`, `share.go:71` |
| `request.ts` importers include the sign-in pages | `grep -rln api/request web/src`: `lib/api/auth.ts`, `routes/login`, `routes/members` among 22; `fe-api` keeps `post()`'s signature |
| The stored-picture route serves any stored picture to any signed-in member | `internal/pictures/serve.go:40-78`: it checks only that a `pictures` row has the hash; `cmd/dubplate-server/routes.go:97-98` mounts it behind a member session |
| `internal/pictures` may import `internal/catalog` | `go list -f '{{.Imports}}' ./internal/pictures` reaches `intake`, which imports `catalog`; only `catalog` forbids `pictures` (`internal/archtest/layering_test.go:87-90`) |
| The capture matrix's widths and folder | `web/scripts/rendered/run.ts:6403-6414`: 320, 390, 768, 1440, and 2560 px, light and dark, into `web/rendered-captures/` |
| The upload row's text indent | `UploadRow.svelte:90` (`p-4`, `gap-3`, `@md:gap-4`) and `Sleeve.svelte:33-37` (3.5rem plus a 1.35rem peek): 105.6 px under the container query, 109.6 px from it; its panel's `@md:ml-[6.85rem]` is 109.6 px |
| A gate leg fails through one function | `web/scripts/gates/lib.ts:33-36`: `fail` writes its message to stderr and exits 1 |
| The last green CI run of master's code | run 50573945222 on `e4250920`, `--- PASS: TestRendered (769.05s)`; `git diff --stat e4250920 c82f5332` changes only `BACKLOG.md`, `BACKLOG-ARCHIVE.md`, `docs/STATUS.md`, and the playback spec |
| A table may be listed before its writer exists | `tableOwners`, `internal/store/owners_test.go:30-76`; the test checks writers only |
| `opshttp.NewMount` takes its services positionally | `internal/ops/opshttp/mount.go:56-77`; one call, `cmd/dubplate-server/servewire.go:177` |
| No member-callable roster read exists | `internal/ops/privilege.go:35-70`: `list_members` is admin-only |
| A web document is a row in three places | `internal/webapp/document.go:73`, `cmd/dubplate-server/serve_test.go:1233,1491`, `web_test.go:95` |
| The grading ratchet pins counts, never zero | `cmd/harness/grade_dubplate_test.go:32-33`: seed 397, music-folders 1228 |
| The recorder's reference kinds | `internal/harness/subsonic/record/record.go:43`: `artist:`, `album:`, `song:`, `folder:`, `collection:`; no `playlist:` |
| The streamer design puts ratings on its 2.1 list | `docs/specs/2026-09-07-streamer-2-0-design.md:279`, `:1103`; the brainstorm of 2026-12-19 takes `setRating` now |
| The design stores null `added_by` for bulk rows, shown as "unknown" | design `:715-721`; no such row exists, since every album row names a member |
| `#403` landed | `coverArt` at `browse.go:139,323,437`, `lists.go:211`, pinned in `browse_test.go:61-76`, commit `ef8a1a6b` |

## Probes

### Recording a write session against the references

The least-proven assumption is that the reference servers record a session that writes. Pulling the pinned
Navidrome image, then recording a scratch spec:

```text
$ podman pull docker.io/deluan/navidrome@sha256:38dc2727bfcfd5ede290f8ada114fc90368146f265ae4701ddddbcbe2a44ee52
Writing manifest to image destination
exit 0
$ go run ./cmd/harness subsonic record-reference --spec <scratch>/empty-states.spec.json --out <scratch>/empty-probe
exit 0, real 0m9.201s, 31 files
```

A scratch spec of `star`, `getStarred2`, `createPlaylist`, `getPlaylists`, `savePlayQueue` with no id,
`getPlayQueue`, `scrobble` with `submission=false`, and `getNowPlaying` first failed:
`navidrome: request 1 (star): reference "song:Alpha Artist/Single Disc/Together": no earlier response reaches the
reference: artist:Alpha Artist`. With `getArtists`, `getArtist`, and `getAlbum` first it exits 0 with 23 files.
Navidrome's answers, quoted:

```text
getPlayQueue after a clear: "playQueue":{"username":"admin","changed":"0001-01-01T00:00:00Z","changedBy":""}
getStarred2: "starred2":{"song":[{"id":"7Bczg4aJrZ29pUJOSVGFxW", ... "title":"Together", ...
createPlaylist: "playlist":{"id":"71mMO2m8NXjci0CWVPuyEX","name":"Probe list","songCount":1,"duration":2,"owner":"admin", ...
getNowPlaying: "nowPlaying":{"entry":[{"id":"7Bczg4aJrZ29pUJOSVGFxW", ...
```

gonic answered `getPlayQueue` after a clear with no `playQueue` element (L-48) and `getNowPlaying` with error 70
`view not found`. So a write session records, browse requests must come first, and a later `getPlaylist`,
`updatePlaylist`, or `deletePlaylist` needs a `playlist:` reference kind the recorder lacks.

### The size of play history

`sqlite3` through Python, 100,000 rows of the `plays` shape (16-byte id, member, song, and app password, two
integer times) with the two indexes the spec names, then `VACUUM`: 19,607,552 bytes, about 196 bytes a play. Ten
members playing 50 songs a day each write about 182,500 plays a year, about 36 MB.

## The settled page design

Geoff settled `docs/research/2026-12-19-member-state-mockup/` on 2026-12-20 ("It looks good. Fold it into the
spec."), after ruling that the menu panel stays base-100 with the keyline and printed shadow ("keep it that way").
The routes are `/albums` ("Your albums") and `/playlists` ("Playlists"), and the header is rebuilt by
`COMPOSITION.md` "The header", which closes #405.

### What the pages need from the server

`research-uiux.md` "Spec conflicts the pages force" and `audit-web.md` "Spec questions that need server data" name
what the first draft's operations lacked. The dispatching session settled each on 2026-12-20:

| Need | Settled as |
| --- | --- |
| An album row's cover, date, source, and an admin's adder; admin search and paging | `list_my_albums` answers each album's cover hash, the date it came in, its source, its note, and `yours`; an admin's `all` adds the adder's display name and takes `search` on artist or title, 50 a page with a total |
| The note limit | 500 characters, the count from 375; `note_too_long` carries `copy.js` `al_too_long` |
| The editors' checklist | a member reads the other live members' ids and display names only |
| "Shared with you" and Leave | `list_playlists` answers `shared`, and `leave_playlist` removes the caller |
| One Save over the checklist | `set_playlist_editors` replaces the whole list in one transaction |
| Owner-only controls | each list answer carries `owned` or `yours` |
| Who is an admin, on every page (#405) | `get_me` in `note-ops`, which the header reads (Claude's call: the browser-kept hint never reaches a phone that has not opened an admin page) |
| A cover a member may see | the stored-picture route refuses a cover whose albums all sit in collections the viewer cannot see, from `playlist-ops` |
| A shared playlist's owner | `owner` is the caller's username on their own playlists and the owner's display name on another's |

The page's hint for editors ("Editors can add, remove, and reorder songs in their music app. Only you can rename or
delete the playlist or change who can edit it.") narrows record 0092: editors change songs, and the owner the rest.

### The audit's tasks in this spec

| `audit-web.md` task | Spec task |
| --- | --- |
| 1 (shell) and the `single-home.ts` leg | `fe-shell` |
| 12, 11 (static pages and the lockup, `row.art`) | `fe-static` |
| 2, 3 (status map, alert) | `fe-alert` |
| 4, 5 (dialog, field) | `fe-dialog` |
| 6, 7 (base root, `post()`) | `fe-api` |
| 8 (printed frame) | `fe-printed` |
| 9, 10 (sleeve, copy press, misplaced parts) | `fe-sleeve` |
| 13, 14 (scale utilities, admin helpers) and #276 | `fe-scale` |
| `COMPOSITION.md`: `Menu`, item centering, printed panel and `.modal-box`, 44 px inputs, `ListRow` | `fe-menu` |
| `COMPOSITION.md`: `Thumb` at 56 px, the growing field; `EmptyState` | `albums-page` |
| `COMPOSITION.md`: the mosaic, `ChoiceGroup`'s `multiple` mode | `playlists-page` |
| `COMPOSITION.md`: `.page-tabs` | `albums-admin` |
| `COMPOSITION.md`: the header's second row, the current-page bar | `site-header` |

Each part with no caller today lands with its first page (record 0049). The web lane is one chain because its tasks
share `components.css`, `lib/components`, and most routes. `fe-sleeve` moves `COPY_VALUE` into `deck.ts`, which both
ops tasks edit, so `playlist-ops` holds on it. The taste audit's two scene defects (`albums-near-limit` under 375
characters, `albums-too-long` under 500) are met in the rendered fixtures at 400 and 520 characters.

## Searches behind the file list

| Search | Count | Hits and verdict |
| --- | --- | --- |
| `grep -n notYet internal/subsonic/*.go`, outside tests and the definition | 2 | `browse.go:28-29`: `stubs` moves both to `albuminfo.go`; `album-notes` serves both, so no registration is left, and `state-grade` deletes `notYet` |
| `grep -rn 'Member{Username' --include=*.go`, outside tests | 1 | `internal/subsonic/auth.go:61`: `stubs` adds the user id |
| `grep -rn tombstoned_at --include=*.go internal`, outside tests | 19 | the share route's filter (`route.go:171`) is the precedent; the rest are roster and credential reads, untouched |
| `grep -n 'NewMount(' cmd/dubplate-server/servewire.go` | 1 | `:177`: the two ops tasks and `prune-history` each edit `servewire.go`, so they run apart by `Hold:` |
| Wire structs with `coverArt` | 4 | `browse.go:131,301,369`, `lists.go:194`: `stubs` adds the member fields beside them once |
| Files a migration task changed in playback (`gh pr diff 136 --name-only`, `133`) | 10 | `internal/store/{inspect,open,respell,restore,schema,swap,owners,invariant}_test.go`, `internal/store/testdata/fixtures/<n>_*.sql`, `cmd/dubplate-server/olderstore_test.go`: `schema`'s Files |
| Files an ops task changed (`gh pr diff 135 --name-only`) | 13 | `internal/ops/opshttp/**`, `privilege*.go`, the area's ops file, the owner's ops file, `servewire.go`: the ops tasks' Files |
| Files a page task changed (`gh pr diff 137`, `139`) | 23 | `routes.go`, `routes_test.go`, `serve_test.go`, `web_test.go`, `internal/webapp/{document,webapp}.go`, `rendered_test.go`, `web/scripts/rendered/{run,rows}.ts`, `deck-coverage.ts`, `SiteHeader.svelte`: the page tasks' Files |
| `claude-show-merge --ask-only glw907/dubplate` | 35 globs | the five new packages are on no glob; "Steps for Geoff's session" adds them |

## Minutes

`task-report --repo dubplate --since 2026-12-16`: 39 merged PRs. Planned path median 85, p90 90; actual median 87,
p90 150; actual over planned 1.1 at the median and 2.3 at p90. Local gates median 35.6, p90 77.3; CI wait on the
PR median 62.7, p90 114.8 (playback's research read 54.0 for the same row); 1,218.3 minutes of lock wait. Reds 38 of 194 (19.6 percent). File-list misses run at
64.1 per 100 merged PRs, the largest class.

Per-task rows from the playback bodies (`task-score`), planned / actual minutes and lines changed:

| PR | Task | Minutes | Lines |
| --- | --- | --- | --- |
| #117 | `rest-mount` | 90 / 126 | 1,278 |
| #121 | `app-passwords` | 90 / 96 | 1,849 |
| #124 | `browse` | 90 / 80 | 1,888 |
| #125 | `credential-admin` | 75 / 70 | 1,180 |
| #126 | `stream-original` | 75 / 82 | 1,001 |
| #127 | `album-lists` | 70 / 68 | 953 |
| #129 | `search` | 85 / 88 | 969 |
| #131 | `art` | 75 / 63 | 773 |
| #132 | `stream-copies` | 70 / 95 | 386 |
| #133 | `meter` | 90 / 113 | 1,337 |
| #134 | `oracle-fix` | 85 / 85 | 567 |
| #135 | `volume-ops` | 70 / 250 | 641 |
| #136 | `shares` | 90 / 87 | 1,222 |
| #137 | `admin-pages` | 85 / 150 | 1,694 |
| #138 | `share-route` | 90 / 52 | 1,633 |
| #139 | `share-page` | 85 / 110 | 1,272 |
| #118 | `roster-walk-doc` | 65 / 150 | 66 |

Of the 20 playback tasks with both numbers, one (#135, an owner call) passed twice its planned minutes. Like for
like with playback's research, the local gate rose from 23.5 to 35.6 at the median and 56.6 to 77.3 at p90, and the
per-PR CI wait from 54.0 to 62.7. The spec keeps playback's 65-to-90 range and its clause rule, which the measured
actual paths (median 87, p90 150 against planned 85 and 90) still fit.

| Task | Minutes | Like task |
| --- | --- | --- |
| `schema` | 85 | `shares`' migration half (87 actual) |
| `stubs` | 85 | `rest-mount`'s stub table (126 actual over 90 planned, a wider task) |
| `state-record` | 85 | `oracle-record`, a smaller reach: one reference kind and one session |
| `playlists` | 90 | `shares`, a package and its handler |
| `playlist-edits` | 85 | `search` |
| `playlist-ops` | 90 | `credential-admin` and `volume-ops`: three operations and the cover check |
| `album-notes` | 80 | `art`, with a catalog read |
| `note-ops` | 90 | `credential-admin`, with a catalog read, a search, and `get_me` |
| `stars` | 85 | `album-lists` with a package |
| `plays` | 85 | `album-lists` with a package |
| `play-counts` | 70 | `album-lists` |
| `play-queue` | 80 | `stream-original` |
| `state-grade` | 90 | `oracle-fix` |
| `fe-shell` | 90 | `audit-web.md` task 1 (medium) and a gate leg like `list-numerals.ts`, with about 10 for the verifier's renders |
| `fe-static` | 90 | tasks 12 (small) and 11 (medium), with the renders |
| `fe-alert` | 90 | tasks 2 (small) and 3 (medium), with the renders |
| `fe-dialog` | 90 | tasks 4 and 5 (small each), with the renders |
| `fe-api` | 85 | tasks 6 (small) and 7 (medium), with the renders |
| `fe-printed` | 85 | task 8 (medium), with the renders |
| `fe-sleeve` | 90 | tasks 9 (medium) and 10 (small), with the renders |
| `fe-menu` | 90 | `COMPOSITION.md`'s menu, panel, input, and row parts, with five rendered rows and the renders |
| `fe-scale` | 90 | tasks 13 and 14 (small each), #276, and the gate's ceilings, with the renders |
| `vorbis-pictures` | 65 | the floor; about 40 lines and tests (sweep) |
| `held-mark` | 75 | `stream-original` |
| `sizing-bound` | 65 | the floor; about 25 lines and a test (sweep) |
| `prune-history` | 70 | `album-lists`, with a timer's wiring |
| `albums-page` | 90 | `admin-pages` (85 planned, 150 actual) and `share-page` (85, 110): seven scenes |
| `playlists-page` | 90 | the same: six scenes |
| `albums-admin` | 80 | two scenes on a page that exists |
| `site-header` | 90 | `admin-pages`' header half, three scenes |

## Spend

Geoff's reading, `claude -p "/usage"` on 2026-12-19: 16 percent all models, 0 percent Fable, resetting 2026-12-25
23:00 America/Anchorage. Playback's research measured 1 to 2 points a solo Opus task. This spec's 23 Opus tasks
then need 23 to 46 points and its 7 Sonnet tasks fewer, so the chain ends near 39 to 67 percent, under the
95 percent ceiling. No task builds or reviews on Fable.

## The denials log

`~/.local/state/claude-denials.jsonl`, 2026-11-19 to 2026-12-19: 91 refusals, 19 in dubplate checkouts and
worktrees. By kind: heredoc or Python rewrites of a tracked file (8, the last on 2026-12-19 for
`internal/store/owners_test.go`), "Classifier unavailable" on read-only commands (4), `sed -i` on tracked Go (1),
`git reset --hard` (1), `gh pr merge` in a task session (1), a write into another session's transcript folder (1),
a cross-worktree `cd` with an edit (2), and a message to an outside service (1). None is `podman`, `go test`,
`node`, or `git diff`. `podman pull` of the pinned Navidrome digest ran with no refusal on 2026-12-19.

## Today's output of the done items' commands

| Command | Output today |
| --- | --- |
| `go test ./internal/stars/ -run '^TestStars$' -v`, and any test in a new package | `stat .../internal/stars: directory not found` / `FAIL ./internal/stars [setup failed]` |
| `go test ./internal/subsonic/ -run '^TestStar$' -v`, and any new test in an existing package | `ok ... [no tests to run]` |
| `go test ./cmd/harness/ -run '^TestRestContractStars$' -v` | `ok ... [no tests to run]` |
| `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedCollaborators$' -v` | `ok ... [no tests to run]` |
| `go test ./cmd/harness/ -run '^TestGradeDubplateUnledgered$' -v` | `--- PASS` for `seed` and `music-folders` only |
| `go test ./internal/engine/tagio/ -run '^TestWriteDropsVorbisPictures$' -v` | `ok ... [no tests to run]` |
| `go test ./internal/intake/ -run '^TestHeldMarkClears$' -v` | `ok ... [no tests to run]` |
| `go test ./internal/pictures/ -run '^TestSizingQueueBound$' -v` | `ok ... [no tests to run]` |
| `grep -c METADATA_BLOCK_PICTURE internal/engine/tagio/write.go` | `0` |
| `(cd web && node scripts/gates/g1.ts)` | `g1: passed, read 106 file(s), no hardcoded color found.` |
| `(cd web && node scripts/gates/unlayered-count.ts)` | `unlayered-count: passed, 1 unlayered rule(s), matching the pinned list of 1.` |
| `grep -c 'function listOf<T>' web/src/lib/api/*.ts \| grep -v ':0$'` | `pictures.ts:1`, `v1.ts:1`, `volume.ts:1` |
| `grep -c 'fetch(' web/src/lib/api/submissions.ts` | `1` |
| `grep -cE "'caret-up'\|'caret-down'\|'arrow-square-out'" web/src/lib/icons.ts`; `grep -c '<svg' web/src/routes/covers-and-photos/+page.svelte` | `0`; `2` |
| `grep -c ExternalLink web/src/routes/covers-and-photos/+page.svelte` | `0` |
| `grep -rl shadow-strength-card web/src/lib/upload \| wc -l` | `3` |
| `grep -c 'row.art = ' web/src/lib/upload/RowPictures.svelte web/src/lib/upload/store.svelte.ts` | `1` each |
| `grep -cE 'function (settingWrites\|politeAnnouncement\|resettingAfter)' web/scripts/rendered/covers.ts web/scripts/rendered/rows.ts` | `3`; `0` |
| `ls internal/harness/subsonic/data/sessions` | `empty-states`, `music-folders`, `seed` and their three spec files |
| `check-backlog --due` | `BACKLOG.md:1150: #221 carries no date` |
| `go test ./internal/subsonic/ -run '^TestMemberStateEndpoints$' -v` | `ok ... [no tests to run]` |
| `git diff "$B" -- internal/subsonic/browse_test.go internal/subsonic/lists_test.go internal/subsonic/search_test.go \| wc -l`; `go test ./internal/subsonic/ -run '^(TestBrowse\|TestAlbumLists\|TestSearch)$'` | `0`; `ok github.com/glw907/dubplate/internal/subsonic 0.149s` |
| `grep -cE 'internal/(stars\|plays\|playlist\|playqueue\|notes)' internal/archtest/layering_test.go` | `0` |
| `missing internal/harness/subsonic/data/sessions/member-state.spec.json '"star"' '"unstar"'` | `"star"`, `"unstar"` |
| `ls internal/harness/subsonic/data/sessions/member-state \| grep -c navidrome` | `0`, after `ls: cannot access ... No such file or directory` |
| `git diff --numstat "$B" -- ':(glob)web/src/**/*.css' \| awk '{s+=$1} END {print s+0}'` | `0` |
| The `<style>`, `alert`/`modal`, and new-component greps of the page tasks | nothing |
| `git diff --name-only "$B" -- web/src/lib/api/auth.ts web/src/routes/login web/src/routes/members \| wc -l` | `0` |
| `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRendered$' -v` | not run locally (13 minutes); CI run 50573945222: `--- PASS: TestRendered (769.05s)` |
| `copycheck nav_`, `copycheck al_`, `copycheck pl_` | `copycheck: error: ERR_MODULE_NOT_FOUND`; against a scratch module that copies `copy.js`, `copycheck: 14 keys match`, `26 keys match`, and `25 keys match`, and one changed string gives `copycheck: 1 of 26 differ: al_more` |
| `gated 130`, `gated 134`, `gated 135`, with the revised helper | `ok` each |
| `grep -c 'func notYet' internal/subsonic/server.go` | `1` |
| `go test -tags rendered ./cmd/dubplate-server/ -run '^(TestRenderedAlbums\|TestRenderedAlbumsAdmin\|TestRenderedPlaylists\|TestRenderedHeader)$' -v` | `ok ... [no tests to run]` |
| `(cd web && node scripts/gates/single-home.ts)` | `Error: Cannot find module '/var/home/glw907/Projects/dubplate/web/scripts/gates/single-home.ts'` |
| `grep -c single-home.ts Makefile` | `0` |
| `go test ./cmd/dubplate-server/ -run '^TestRoutes_EveryPageHasAUniqueTitle$' -v` | `--- PASS` |
| `grep -rl '<main' web/src \| wc -l` | `9` |
| `grep -rnE 'class="[^"]*\balert\b' web/src \| grep -v components/Alert.svelte \| wc -l`; `grep -rln "code === 'forbidden'" web/src \| wc -l` | `5`; `6` |
| `grep -rl 'role="alertdialog"' web/src \| wc -l`; the `import Field from` count over its four callers | `3`; `0` |
| `grep -rn '\.slice(0, -' web/src/lib/api web/src/routes \| wc -l` | `6` |
| `grep -rl 'shadow-strength-card' web/src --include=*.svelte \| wc -l`; `ls web/src/lib/components/Thumb.svelte` | `6`; `No such file or directory` |
| `grep -rlE '^\s*\.jacket\|\.jacket \{\|\.jacket\{' web/src \| wc -l`; `grep -rl COPIED_MS web/src \| wc -l` | `2`; `2` |
| `grep -c 'align-content: center' web/src/lib/styles/components.css` | `0` |
| `grep -rhoE '\[--flow-space:\|\[text-wrap:\|text-\[[0-9]+px\]' web/src \| wc -l` | `46` (the audit counted 44 at the same commit) |

## Proposed records

### 89. Member state keys on the member and the catalog's rows

`## Status` Proposed. Written by `schema`.

`## Context` Each member-state row names a member and a song, album, or artist. Record 0072 mints every
catalog id once. Folder ids come from a counter a restore rolls back
(#407). The options are ids of each table's own on the wire, the catalog's ids, and for a playlist a counter or a
random id. The plainest option is a random 16-byte id on every new row, with the catalog's ids in its references.

`## Decision` Each new table keys on `users.id` and on `tracks.id`, `albums.id`, or `artists.id`, each catalog
reference with `ON DELETE CASCADE`. A playlist's id is an `id.ID` minted at create, and its 32 hex characters are its
wire id. `internal/stars`, `internal/plays`, `internal/playlist`, `internal/playqueue`, and `internal/notes` each own
their area's tables. A handler reads the member's id from `subsonic.Member`, and adds the member's own fields
(`starred`, `userRating`, `playCount`, `played`) to a catalog answer from each owner's batch read; no catalog read
joins a member table.

`## Consequences` Holding it costs one batch read per answer. Undoing it means rekeying every member row. `TestMemberStateSchema` and `TestTablesAreWrittenOnlyByTheirOwner` hold
it.

### 90. A play is a scrobble kept for the store's life

`## Status` Proposed. Written by `schema`.

`## Context` The streamer design records a play on `scrobble` with `submission=true` and builds play counts and
recent and most played lists over play history. Record 0072 forbids a stored counter that a sum can replace, so a
pruned history changes every count. Record 0087's `served` meters bytes. The options are plays pruned after a
window, plays kept, and a counter beside a pruned history. The plainest option is plays kept.

`## Decision` `internal/plays` owns `plays`: one row for each song of a `scrobble` with `submission=true`, naming the
member, the app password, and the play's time, never pruned. A stream or a download is never a play. `now_playing`
holds one row for each app password, replaced by each `scrobble` with `submission=false`, and `getNowPlaying`
answers a member only their own rows whose song has not run out since the report.

`## Consequences` Holding it costs about 20 MB for each 100,000 plays, by a probe. Undoing it means a record that
names a window, which changes every count. `TestScrobble`, `TestNowPlaying`, and `TestPlayCounts` hold it.

### 91. A removed member's rows stay, hidden from the others

`## Status` Proposed. Written by `schema`.

`## Context` Removal tombstones the member's row, and a re-add reactivates the same id. A removed member's share
stops serving and keeps its row. No ruling covers playlists, stars, ratings, the queue, plays, notes, or
editors. The options are deleting those rows at removal and keeping them. The plainest option, and the one a
later commit undoes most cheaply, is keeping them.

`## Decision` Removal deletes no row the member owns: their stars, ratings, plays, queue, playlists, and notes
stay. While a member is removed, the playlists they own, the notes they wrote, and their now-playing
rows are left out of every answer to another member, and a re-add shows them again. Their stars,
ratings, queue, and plays answer only them. Removal deletes the editor rows that name them on other
members' playlists, since a grant someone else made never revives, so an owner adds them back.

`## Consequences` Holding it costs a tombstone join on each read of another member's rows. Undoing it means a removal
step that deletes the rows, which a re-add cannot bring back. `TestRemovedMemberState` and `TestAlbumInfo` hold it.

### 92. A playlist is its owner's, and its editors change its songs

`## Status` Proposed. Written by `schema`.

`## Context` The streamer design gives a playlist an owner, a public flag, members named to edit it, and deltas
applied to the stored order. OpenSubsonic has no editor verb and no version parameter, and a playlist may hold a song
another member cannot see. The settled page gives editors the songs and the owner the rest. The options are a playlist its owner alone edits, and an owner with
editors. The plainest option is the first.

`## Decision` A playlist answers its owner, its editors, and, when public, every member. Editors change its songs
through `updatePlaylist` and `createPlaylist` with `playlistId`; its owner also renames it, sets its comment and
public flag, deletes it, and replaces its editor list in one write. Each delta applies in one transaction to the
order the caller sees, and a song the caller cannot see is left out of the answer and keeps its place. `changed` is
the playlist's version.

`## Consequences` Holding it costs a visibility read for each entry. Undoing it means a record that names another
sharing rule. `TestPlaylistVisibility`, `TestPlaylistEdits`, and `TestPlaylistOps` hold it.

## Candidates the screen left out

| Candidate | Why it stays out |
| --- | --- |
| `added_by` read from `albums.user_id` | Reads a column that exists; no schema or wire shape follows |
| A note of at most 500 characters, counted from 375 | One constant in `internal/notes`, enforced in code, never a `CHECK`; the count is the page's (`COMPOSITION.md`) |
| `getNowPlaying` answering only the caller | Held by record 0090's decision |
| Editors change songs, the owner the rest | Held by record 0092's decision |
| The recorder's `playlist:` reference kind | A harness detail one package reads |
| `notYet` kept, held by its own test | One function |
| `list_playlists` naming the other live members by id and display name only | One answer's fields; graded by the security reviewer |
| Pruning `app_password_uses` and `served` hourly at 8 days | Two constants; record 0087 already sets 8 days |
| The source phrases in `getAlbumInfo2`'s `notes` | Copy, under "Words" |

## Backlog sweep

Scoped to `### queue`, the On touch items whose paths the spec's files match, the Unplaced web refactor items, and
#403, #407, #409, #392, #357, #370, #45, and #399. A Sonnet sweep under `standards:backlog-sweep` read each against
master `c82f5332`; one line of evidence each.

| Item | Verdict | Evidence |
| --- | --- | --- |
| #45 | reword | no `getNowPlaying`, lyrics, or radio call in `sessions/seed`; `state-record` records `nowPlaying` for a member who is playing, so what stays is lyrics and radio |
| #50, #331, #333 | keep | slice 8, the repair verbs, and the cover rewrite are untouched |
| #188 | reword | the web paste path is unbuilt; `AlbumForID` moved to `internal/engine/musicbrainz/client.go:322`, `autotag.go:51,102` |
| #357 | fold: `held-mark` | `intake/accept.go:24-33,77` sets `already_in_library`, and nothing clears it |
| #370 | fold: `vorbis-pictures` | `tagio/write.go:110-125` never deletes the unowned keys |
| #392 | fold: `sizing-bound` | `pictures/size.go:41-46` reads up to 10 MB before the slot at `:66` |
| #409 | fold: `prune-history` | `app_password_uses` is never deleted (`apppass/verify.go:282,302`); `served` is pruned only on an audio answer (`volume/meter.go:199`) |
| #403 | done | `coverArt` landed in `ef8a1a6b` (above) |
| #407 | keep, `launch` | `0017_wire_ids.sql:31-36`; new playlists take random ids under record 0089 |
| #399 | reword, keep in `launch` | the range case is metered (`volume/meter.go:141-158`); what is left is a rate bound on media requests |
| #315 | reword and fold: `fe-api` | the base root is derived six times (`grep -rn '\.slice(0, -' web/src/lib/api web/src/routes`); `listOf` is copied in `pictures.ts:126`, `v1.ts:93`, `volume.ts:79` |
| #260 | fold: `fe-api` | `request.ts:82` drops `error.rejects`; `submissions.ts:160` keeps its own fetch |
| #280 | fold: `fe-shell` | `AdminPage.svelte:66` has no snippet before its `h1`; `SetupPage.svelte:173-222` copies its status branches |
| #274 | fold: `fe-alert` | `Alert.svelte` has no success tone; the covers page's line at `:131` is hand-rolled |
| #281 | fold: `fe-sleeve` | the covers page repeats `ExternalLink`'s markup at `:213-226` |
| #314, #316 | fold: `fe-static` (#314) and `fe-printed` (#316's first step) | `RowPictures.svelte:128` and `store.svelte.ts:317` both write `row.art`; the card shadow is a literal in six `<style>` blocks. The night keyline is visible, so it stays in #316 |
| #276 | fold: `fe-scale` | `covers.ts:87,137,150` |
| #405 | fold: `site-header`, and `get_me` in `note-ops` | no answer tells the client who is an admin (`SiteHeader.svelte:22-33`); below 640 px no control reaches an admin page |
| #275, #278, #309, #363, #79, #82, #155 | keep | each changes what a member sees (`audit-web.md`, "Changes what a member sees"); #275's glyph swap changes the icons' shapes |
| The audit's unnumbered visible changes | file as Unplaced items | the covers' night keyline is #316's; the rest are new: grain and one die-cut face, `font-mono text-xs` on a mono size, semibold row names, muted hints, the admin pages on the intake field, one autofill attribute set, 2rem sections, `display text-xl` and `text-3xl` on the scale, the picker's `file-input` |
| #232, #31 | done | `ChoiceGroup.svelte:45-47` (`1a0c4675`); `stack/digests.go:74-96` (`55b8dac4`) |
| #213, #215, #80 | reword | line references moved: `config.go:296-308,285`; `catalog/collection.go:105`, `intake/config.go:465`; `server-settings/+page.svelte:250` |
| #153 | keep, half done | `AdminPage.svelte:59-61` renders the title; a page task folds it only if its page places `title` elsewhere |
| The other 42 On touch items the globs match | keep | no task changes what each names (`#375` to `#381`, `#371`, `#359`, `#367`, `#354`, `#372`, `#358`, `#360`, `#361`, `#355`, `#364`, `#365`, `#211`, `#212`, `#214`, `#362`, `#363`, `#352`, `#353`, `#231`, `#150`, `#151`, `#18`, `#20`, `#155`, `#79`, `#82`, `#196`, `#186`, `#149`, `#124`, `#137`, `#125`, `#163`, `#166`, `#171`) |

`check-backlog --due` printed one line, so a full sweep is due.

## Merge terms against playback

The spec's "Merge terms" is playback's section with three swaps, read with
`diff <(sed -n '/^## Merge terms/,/^## Sources/p' docs/specs/2026-12-16-playback.md) <(sed -n '/^## Merge terms/,/^## Sources/p' docs/specs/2026-12-19-member-state.md)`,
which prints four hunks, at lines 3, 24, 45, and 55 to 59:
"the playback spec's Merge terms" becomes "the member-state spec's Merge terms"; "another playback task's Files
line" becomes "another member-state task's Files line"; and the helpers' `spec=` and `research=` name this spec and
this file. The paragraph after the helpers is rerun against playback's pull requests, as the old one was against
catalog's.

The helpers against playback today, with `spec=docs/specs/2026-12-16-playback.md`:

```text
reviewed 135 -> same; reviewed 134 -> same
taskscore 134 -> {"verdict":"escalate","openFindings":7,"unmet":1}
taskscore 135 -> {"verdict":"accept","openFindings":5,"unmet":0}
outpr 135 volume-ops -> (nothing)
outpr 134 oracle-fix -> internal/catalog/browse.go
outpr 999999 volume-ops -> error: no diff for 999999
```
