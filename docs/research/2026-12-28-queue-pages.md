# Evidence for the queue pages spec

This file holds what `docs/specs/2026-12-28-queue-pages.md` rests on: the code it was read against, the fields the
server answers, the strings the mockup draws, the searches behind the file list, and the text of the proposed record.
Every line number and output is from `90ceb20c` (origin/master on 2026-12-28 and 2026-12-29) unless a line says
otherwise. Line numbers move, so a task searches for the name first.

## What the server chain still owes

`album-fix` needs `change_release`, which the last server task, `release-repair`, built. PR #206 merged on 2026-12-29 as
`29b6006b`, after this section was written, so nothing is owed now. The rest of the section is as it was read before.

- On master, `internal/intake/retagops.go` holds a stub that answers `unavailable`, with the words "not built yet".
  `git show origin/master:internal/intake/retagops.go | grep -c "not built yet"` prints `1`.
- `release-repair` is draft PR #206, head `8af7cd3a`, open on 2026-12-29. On its branch that count is `0`.
- Its files are `internal/catalog/{layout,layout_test,repairs,repairs_release,retag}.go`,
  `internal/intake/{accepted,admit,releasecheck,repair,repair_recovery,repair_release,repair_test,retagops,retagops_test}.go`,
  and `internal/pictures/{fill,fill_test}.go`. The list came from `gh pr view 206 --json files` and was compared by hand
  with every task's `Files:` line. No path is on both.

What `change_release` does on that branch, in the order it checks:

| Check | Answer when it fails |
| --- | --- |
| A recent sign-in | `reauthentication_required` |
| The address names a release | `invalid_request`, detail `not_a_release_link` |
| The caller is an admin | `forbidden` |
| The album exists | `not_found`, detail `album_gone` |
| `report_id`, when sent, is an open report on this album | `not_found` |
| The album is not a separate track | `invalid_request` with **no detail** and no `tracks` |
| No repair is unfinished | `conflict`, detail `album_busy` |
| The release's track count matches | A refusal that carries `tracks{release,upload}` |
| The library doesn't hold the release already | `conflict`, detail `release_held` |

It answers empty once the repair is queued. The release check can take 15 seconds.

## Code read

| Fact | Where |
| --- | --- |
| `ListRow` has three users: `UploadRow`, `AlbumRow`, `PlaylistRow` | `web/src/lib/components/ListRow.svelte`; `grep -rl leadWidth web/src` prints those three and `ListRow` |
| Those rows sit in `ul class="list divide-y divide-base-300 bg-base-100"` | `web/src/routes/upload/YourUploads.svelte:137`, `web/src/routes/playlists/+page.svelte:74,87`, `web/src/routes/albums/AlbumList.svelte:88` |
| App passwords and Server settings use daisyUI's `list` and `list-row` directly, with no `ListRow` | `web/src/routes/app-passwords/+page.svelte:153`, `web/src/routes/server-settings/+page.svelte:186` |
| The printed frame and shadow on `.list` | `web/src/lib/styles/pages.css:126-139`; the corner is in `rows.css` |
| daisyUI 5.8.3's `list-row` is a grid whose first column is `auto` and whose second is `1fr`; `list-col-grow` moves the `1fr`, and `list-col-wrap` puts a child on the second line | `web/node_modules/daisyui/components/list.css` |
| Three panels under an upload row are hand-copied from `ListRow`'s own | `web/src/lib/upload/rows/UploadRow.svelte`, in `below` |
| `merge()` copies state, counts, artist, and album, and not the route or kind (#482) | `web/src/lib/upload/store.svelte.ts` |
| `act()` expects a submission back; `ask_admin` and `name_release` answer empty | the same file; `internal/ops/submissions.go` |
| "All done" tests `accepted` alone (#362) | `web/src/routes/upload/YourUploads.svelte:33` |
| Cancel deletes at once, with no dialog | the same file, `cancel` |
| `CANCELLABLE` and its twin are clean-up lists in the browser scripts, not app code | `web/scripts/rendered/upload.ts` near 1050; `web/scripts/rendered/pictures.ts` near 640 |
| `ConfirmDialog` takes a question and no text, and its confirm button is `btn btn-error` | `web/src/lib/components/ConfirmDialog.svelte:70`; the only `btn-error` in `web/src` and `web/scripts` |
| `ChoiceGroup`'s choices carry a label and an icon, and no description | `web/src/lib/components/ChoiceGroup.svelte` |
| `get_me` is decoded in `notes.ts`, not in `me.svelte.ts` | `web/src/lib/api/notes.ts:106`, `readReader` |
| No web file reads `named_release`, `named_dropped`, `not_added_by`, `dropped_extras`, or a release's `country` | `grep -rn` over `web/src`: 0 hits each |
| No web file decodes an error's `tracks`, `decided`, or `closed` | `web/src/lib/api/v1.ts`, `request.ts` |
| `RequireMember` sends a signed-out visitor to one fixed address, with `no-store` | `internal/auth/gate.go` |
| `RequireAdmin` answers not found to a signed-out visitor | the same file |
| The sign-in token has no destination: "one would ride inside the MAC under a new linkVersion, never as a free query parameter" | `internal/auth/token.go`, `MintLink` |
| Rung 5's R33 says the same: a later rung "carries it inside the MAC-covered token rather than as a free query parameter" | `docs/specs/2026-09-08-rung-5-identity-auth.md` near 691 |
| The link page's Continue always goes to Add music | `web/src/routes/login/link/+page.svelte` |
| The request log already leaves the query out | `internal/webapp`, `TestDocumentRequestLog_OmitsQuery` |
| An ask's email links to `/waiting?open=<submission id>`; a stopped album's links to `/waiting` | `internal/intake/askmail.go:36`; `stoppednotice.go` |
| Mail goes out after the write commits, on a 10-second context the request can't cancel | `internal/intake/askmail.go`, `mailAsk`; called at `askops.go:34` |
| `CleanNote` keeps `\n`, drops other control and bidi characters, and doesn't drop U+2028 or U+2029 | `internal/queue/ask.go:39` |
| The date an upload is deleted is `updated_at` plus the hold | `internal/intake/askops.go:73-79`, `expiresAt` |
| Only `decide_ask` with `reject`, `drop_stopped`, `change_release`, and `move_album` need a recent sign-in | `docs/specs/2026-12-21-decision-queue.md`, calls 6 and 34 |
| `retry_stopped` records an event and wakes the admitter, so the album stays in `list_waiting` until the next pass ends | `internal/intake/stopped*.go` |

## What the server answers

`list_waiting{submission_id?}`:

| Part | Fields |
| --- | --- |
| all | `hold_days` |
| `asks[]`, oldest first | `submission_id`, `who`, `asked_at`, `note`, `artist`, `album`, `track_count`, `entered_artist`, `entered_album`, `entered_year`, `closest`, `dropped_by` |
| `reports[]` | `report_id`, `who`, `reported_at`, `kind`, `album{album_id,title,artist,cover_hash}`, `track{track_id,disc,number,title}` or none, `note` |
| `stopped[]` | `submission_id`, `who`, `artist`, `album`, `stopped_at`, `cause` (`changed`, `held`, `other`) |
| `settled` | `artist`, `album`, `outcome` (`release`, `unlisted`, `back`, `reject`, `cancelled`, `gone`), `by`, `who`. Present only when the named submission isn't in `asks` and has a settled ask. `by` is the admin who decided, and `who` the member who canceled. |

A member who isn't an admin gets `hold_days` and empty lists, and never `settled`.

`get_me.waiting` counts asks, reports, and stopped albums, and is absent for a member who decides nothing.

`get_submission` and `list_submissions` answer, beside what the page reads today: `named_release{release_id,title,label,
year,country}`, `named_dropped`, `ask{asked_at,note,outcome,by,answer,decided_at}`, `not_added_by`, `dropped_extras[]`,
`dropped_count`, and `expires_at`. A part of a release that MusicBrainz doesn't have is absent. `named_release` is there
while dubplate checks a named release and stays once the upload is accepted. `dropped_extras` stops at 100 paths or 4,096
bytes, so `dropped_count` is the true count. `not_added_by` alone, with an ask that has no `reject` outcome, means an
admin dropped a stopped album; no note exists then. When a release an admin named falls through, the ask stays open:
the member sees "waiting for an admin", and `list_waiting` answers `dropped_by`.

`find_albums{q}` or `find_albums{album_id}` answers up to 8 `albums[]`: `album_id`, `title`, `artist`, `cover_hash`,
`year`, `tracks[]`, and for an admin `release{release_id,title,label,year,country}` and `repair`, either `{done,total}`
while files update or `{failed_at}`. A finished repair answers none.

`list_my_reports` answers up to 100: `report_id`, `kind`, `track`, `reported_at`, `album`, `outcome` (`open`,
`answered`, `dismissed`), `by`, `closed_at`, `answer`.

| Refusal | Shape | What the page does with it |
| --- | --- | --- |
| The upload isn't waiting anymore | `conflict`, detail `not_waiting`, with `decided{by,outcome}` or `closed{outcome,who}` | Reads the list again with that submission's id |
| Another admin closed the report | `conflict` with `decided{outcome,by}` and **no detail** | Reads the list again and says who closed it |
| The release has another number of tracks | A refusal that carries `tracks{release,upload}` | The error under the address field |
| A named field is blank, long, or wrong | `invalid_request`, details `blank_entered_*`, `entered_*` | The error under that field |
| The store is busy | `unavailable`, detail `busy` | The shipped line, and the form keeps what was typed |

`web/src/lib/copy/deck.ts`, `API_DETAILS`, already words `not_a_release_link`, `no_such_release`, `release_weak`,
`release_held`, `musicbrainz_unreachable`, `not_waiting`, `album_busy`, `album_gone`, `already_reported`, `busy`,
`blank_entered_artist`, `blank_entered_album`, `entered_year`, and `reauthentication_required`. Its `note_too_long`
names the album note's 500 characters, so the queue's forms use `maxlength="1000"` and never meet it.

## The mockup's addresses

Serve it with `python3 docs/research/2026-12-24-library-mockup/serve.py` and open `http://127.0.0.1:8744/pages.html`.

| Screen | Address |
| --- | --- |
| No match, with the four choices | `#add?s=nomatch` |
| Waiting for an admin; handed back; a named release that dropped | `#add?s=asked`; `#add?s=back`; `#add?s=named` |
| Added; earlier uploads | `#add?s=done`; `#add?s=history` |
| Waiting on you | `#waiting` |
| Settled first by another admin; canceled | `#waiting?s=gone`; `#waiting?s=closed` |
| A stopped album; an open ask; a dropped release; sign in again | `#waiting?s=stuck`; `?s=open`; `?s=dropped`; `?s=fresh` |
| Nothing waiting; didn't load | `#waiting?s=none`; `?s=offline` |
| Report a problem; with no reports; with an album chosen | `#report`; `#report?s=none`; `#report?a=<album id>` |
| Emails; every message | `#mail/ask`, `#mail/stuck`; `#messages` |

`#waiting?s=offer` belongs to members' libraries and is out. The mockup's `page()` takes a lead line, and both pages
pass it an empty one, so no lead-line part is built.

The row in `parts.js` and `system.css` 93 to 127, measured:

| Part | Value |
| --- | --- |
| List | A 1px `base-300` line above the first row and under each row; no frame, corner, or shadow |
| Row | Grid `auto minmax(0,1fr) auto`, column gap 1rem, top-aligned, 0.875rem above and below |
| Picture | 4rem, or 2.75rem in a small list |
| Words | Name at weight 600; facts at 0.875rem, muted, joined with a comma; sentences and notes at 0.9375rem, at most 65 characters wide |
| Actions | At the end, gap 0.5rem; under the words when the list is narrow, or when the words pass 80 characters and there are two actions |
| Panel | Full width under the row, 0.875rem above it, 1rem inside, `base-200`, the box corner |
| Edge | A 4px bar at the row's start in the warning or error ink, with 1rem of space beside it |

## Release text

The server sends MusicBrainz's country code. A probe with
`new Intl.DisplayNames('en-US', {type: 'region', style: 'short'})` printed `UK` for GB, `US`, `Jamaica` for JM, and
`Germany` for DE. It printed `XW` and `XE` unchanged; those are MusicBrainz's codes for worldwide and Europe. The helper
maps those two by hand and leaves out any other code that comes back unchanged.

## Rendered rows that change on purpose

Each is a pinned value that this work replaces. A reviewer reads this table before calling a changed pin a weakened test.

| Row | Today | After | Task |
| --- | --- | --- | --- |
| `upload/row-indent` | A panel lines up with the names | The panel spans the row | `row-parts` |
| `upload/menu-geometry` | Measures one name's row | The same claim at the new padding | `row-parts` |
| `albums/narrow`, `albums/field-grows`, `albums/meta-line`, `playlists/narrow`, `playlists/long-names` | Measured in the framed list | The same claims in the plain list | `row-parts` |
| `upload/state/pushed_back` | "Not found on MusicBrainz"; `Add as unlisted music`, `It’s a published album` | "MusicBrainz doesn’t have a match"; `Decide`, `Look it up again` | `upload-states` for the words, `upload-decide` for the actions |
| `upload/state/asked` | "Waiting for an admin", and no action | The dated line, and `Cancel` | `upload-states` |
| `upload/state/cancelled`, `upload/state/expired` | "Cancelled"; "Expired. …" | "You canceled this on …"; "Expired on …" | `upload-states` |
| `upload/route-unlisted`, `upload/route-unlisted-refused` | Open the names form from the row | Reach it through `Decide` | `upload-decide` |
| Scenes `upload-push-back`, `-published`, `-unlisted`, `upload-every-state`, `upload-history` | The shipped panels | The mockup's | both upload tasks |
| `site-header/name-width` | `get_me` answers no `waiting` | The same six targets with a count of 3 | `waiting-count` |
| `site-header/name-menu` | No count, and no "Music" or "Settings" title | The count and the two menu titles | `waiting-count` |
| `site-header/item-geometry` | 7 menu items | 8 menu items | `waiting-count` |
| `site-header/item-geometry` | 8 menu items | 9 menu items | `report-page` |
| `site-header/name-menu` | No "Report a problem" in the menu lists or keyboard steps | "Report a problem" after App passwords | `report-page` |
| `site-header/waiting-count`, `failed-read`, `refused-read`, `overtaken-read`, `sign-out-order` | A member's menu holds App passwords and Sign out | It also holds Report a problem, as do the admin lists | `report-page` |
| `site-header/failed-read`, `site-header/refused-read`, and the other rows that expect the admin menu | The old menu entries | The menu with "Music", "Waiting on you", and "Settings" | `waiting-count` |
| `upload/summary-links` | "Not found on MusicBrainz" | "MusicBrainz doesn’t have a match" | `upload-states` |
| `upload/admitted` | "In this library"; no check for "All done" | "Added to" the site's name, with its day under Earlier; "All done. You can close this page." when it is the only upload | `upload-states` |
| `upload/dismiss-persists` | The undated line under Earlier; no track count in the fixtures | "Not added on December 11. 2 of 8 tracks are below CD quality.", and no "6 tracks" | `upload-states` |
| `upload/refresh-keeps-focus` | Uses the not-found row's choices directly | Presses `Decide` first; the same claims | `upload-states` |
| `upload/refresh-keeps-focus` | The same claims after a cancel | Final focus is on `uploads-heading` | `upload-decide` |
| Scene `upload-admitted` | The catalog uploads, with Earlier open | The only upload, added, with "All done" | `upload-states` |
| Scene `upload-matched` | Earlier reads "In this library", "Cancelled", and "Expired. …" | Earlier reads "Found. It’s being added to this library." and the dated lines | `upload-states` |
| `waiting/open-item` | A screen 500 px tall | 700 px, since the open form is 657 px | `waiting-asks` |
| `waiting/reject` | After the rejected ask leaves, focus lands on the next ask's Decide button | It lands on the report's Answer button, the next row on the page | `waiting-reports` |
| `waiting/decide-each` | After the last ask leaves, focus lands on the section heading | It lands on a report's Answer button, the next row on the page | `waiting-reports` |

The capture guard in `run.ts` failed every `.btn-outline` button; since `upload-decide` it allows one that is also
`btn-error`, on any page. `run.ts`, `app-passwords.ts`, `admin-playback.ts`, and `playlists.ts` pin a
dialog's name as its question and its first button as `Cancel`, and both hold.

## The sign-in budget

`TestRendered` signs in once a row, against a limit of 300 sign-ins a client. The run on `90ceb20c` logged
`172 consumptions (limit 300 per client)`. It took 355.87 s against the script's limit of 1,140 s.

| Task | Most sign-ins its new rows may add |
| --- | --- |
| `row-parts` | 3 |
| `waiting-page` | 20 |
| `waiting-count` | 4 |
| `sign-in-open` | 6 |
| `upload-states` | 8 |
| `upload-decide` | 10 |
| `waiting-asks` | 14 |
| `waiting-reports` | 12 |
| `report-page` | 16 |
| `album-fix` | 12 |

That is 105, for 277 of 300. A task that needs more folds two claims into one row.

## Adding a page

`playlists` is the pattern to copy. `grep -rn "playlists.html"` finds 5 lines in 4 files, and `PlaylistsRouteName` 5
in 5.

1. `internal/webapp/webapp.go`: the route name and the `Routes` field. `document.go`, `documents()`: the row, with
   `cacheControl: "no-store"`. `document_test.go` near 603.
2. `cmd/dubplate-server/routes.go`, `registerMemberRoutes`, and the lists in `routes_test.go`, `serve_test.go`, and
   `web_test.go`.
3. `web/src/routes/<page>/+page.svelte` and `web/src/lib/copy/<page>.ts`. `web/scripts/gates/deck-coverage.ts` needs
   the title in `REQUIRED_TITLES` and a sample for each function in `FUNCTION_SAMPLES`, or `EXTRA_FUNCTION_SAMPLES` for
   a second branch.
4. `web/scripts/rendered/<page>.ts`, and in `run.ts` its import, its `PAGES_ALONE` entry and that constant's comment,
   and its `step`.
5. `cmd/dubplate-server/rendered_<page>_test.go`, with the rows and `runRenderedAlone`, and the rows joined into
   `renderedManifest` in `rendered_test.go`.

Pages are prerendered, so a page reads its query in the browser, in `onMount`.

## Searches behind the file list

Run in the worktree with `grep -rn`, over `web`, `internal`, and `cmd`, without `node_modules` and build output.

| Search | Hits | Use |
| --- | --- | --- |
| `ListRow` | 11 in 4 files | Three users; `run.ts`'s hit is another word |
| `leadWidth` | 6 in 4 files | The prop that goes |
| `ConfirmDialog` | 13 in 5 files | Every user keeps its call; the dialog's look changes on all |
| `ChoiceGroup` users | 3 | `SourceFields.svelte`, `EditorsForm.svelte`, `sources.ts`; the new field is optional, so none changes |
| `MUSICBRAINZ_ADD\|fixNames` | 6 in 3 files | `YourUploads` 2, `NoMatch` 3, `upload.ts` 1; all go |
| `addedOn` | 3 in 2 files | `added.ts` moves to `dates.ts`; `AlbumRow` changes its import |
| `accepted'` | 31 in 17 files | One is #362; the rest are states or fixtures |
| `CANCELLABLE` | 2 in 1 file, and the list in `pictures.ts` | Both gain `asked` |
| `MintLink` | 28 in 6 files | One signature change; `rendered_test.go` has a caller |
| `VerifyLink` | 40 in 8 files | The signature stays |
| `dubplate-link-1` | 1 | `token.go` |
| `list_waiting\|find_albums\|change_release\|ask_admin\|decide_ask` in `web/src` | 0 | All five calls are new |
| `resolve('upload')` | 4 in 3 files | Only the link page's changes |
| `PageShell` | 62 in 22 files | Used as it is |

## Today's outputs

| Command | Output |
| --- | --- |
| `go test -tags rendered -count=1 -timeout 30m -run '^TestRendered$' -v ./cmd/dubplate-server` | `--- PASS: TestRendered (355.86s)`; `ok`; exit 0 |
| The same with `TestRenderedHeader` | exit 0 |
| The same with `TestRenderedAlbums\|TestRenderedAlbumsAdmin\|TestRenderedPlaylists` | exit 1; the one failure is `TestRenderedAlbumsAdmin/albums-admin/more`, with `{"rows":100,"focused":true,"shown":2}`. That is #478. |
| The same with `TestRenderedWaiting` or `TestRenderedReport` | `ok … [no tests to run]` |
| `go test ./internal/intake -run '^TestAskMail'` | `ok` |
| `go test` on each new Go test the spec names | `ok … [no tests to run]` |
| `go test ./internal/auth`; `./internal/intake/gate`; `./internal/webapp` | `ok`, three times |
| `npm run check --prefix web`; `npm run build --prefix web` | exit 0; exit 0 |
| Web gates `deck-coverage`, `single-home`, `interaction`, `unlayered-count`, `g1`, `list-numerals`, `ai-tells` | passed; `deck-coverage` read 520 values in 7 modules |
| `bash scripts/check-records.sh` | `99 records checked, 0 problems.` |
| `go test ./internal/catalog -run '^TestSearchIndexFollowsAdmission$' -count=500` | exit 1, with 4 failures: "the collection already holds this album" (#485) |
| `check-backlog --due` | `BACKLOG.md:1447: #221 carries no date` |

Not run: the full gate, `TestRenderedCaptures`, `make test-race`, and the whole of `go test ./internal/intake`, which
the shell ended twice with exit 144 and no result.

## The upload answer's memory (#472)

`get_submission` answers every path. A zip's directory may hold 8 MiB of names, so one answer can carry 8 MiB of paths,
and #472 measured 1.5 GB for 24 at once. The service's memory limit is 1,536 MB. A cap of 524,288 bytes of paths an
upload is one sixteenth of that, so the same 24 answers would take about 94 MB if memory follows the paths; the task
measures it. The cap allows 1,048 bytes a path at the default 500 files, and 262 at the 2,000-file ceiling.

The cap belongs where the paths come in: `CheckManifest` in `internal/intake/gate/manifest.go`, before any other check
repeats a path, and `walkZIP` in `gate/zip.go`, beside its file-count check. `service.go:165` already turns
`ErrMalformedManifest` into `invalid_request` with detail `manifest`, so no wire field or code changes, and the "refused
`create_submission` repeats every bad path" half of #472 falls under the same cap.

## Notes in mail (#481)

The ask's email puts the note between quotation marks inside its own text. A note with blank lines can close the quote
and go on in the email's voice. The settled form is the plain-text mail convention: the note goes last before the link,
under a line that names its writer, and each of its lines starts with `> `. A line ends at `\n`, U+2028, or U+2029. The
stored note doesn't change.

## Minutes

Planned and actual minutes of like tasks, from each pull request's `task-score`:

| Task | Planned | Actual |
| --- | --- | --- |
| `daisyui-parts` #193 | 45 | 73 |
| `ask-mail` #197 | 85 | 114 |
| `ask-decisions` #198 | 90 | 61 |
| `reports` #199 | 90 | 83 |
| `name-menu` #203 | 85 | 117 |
| `one-row-header` #205 | 65 | 50 |
| `albums-admin` #181 | 80 | 87 |
| `stopped-settle` #201 | 80 | 48 |
| `repair-recovery` #192 | 75 | 264 |

`task-report --repo dubplate` gives a median of 1.0 for actual over planned and 1.9 at the 90th percentile, a median of
one fix round, and 124 minutes from an open pull request to its merge. File lists are its largest class of miss.

## Spend

`claude -p "/usage"` on 2026-12-29: 30 percent of the week for all models, 9 percent of Fable, day 4 of 7, resetting on
January 1 at 11 pm Anchorage time. The server chain's tasks took one to two points of the all-model limit each.

## The denials log

`~/.local/state/claude-denials.jsonl`, last 30 days, dubplate entries: scripted rewrites of files through Python or a
heredoc, `git reset -q --hard`, `sed` mutations, and `gh pr merge`. None is a gate, `npm`, `gh pr checks`, or a browser
row, which are the commands these tasks run.

## Backlog sweep detail

Run by hand by `standards:backlog-sweep`'s scoped method, over the `queue` section, the On touch items whose path a task's
files match, and the items that name a file a task changes.

| Item | What the code says |
| --- | --- |
| #485 | `search_test.go:56` still keys on `albumID[0]`; `43efef12` fixed the same fault in the rename test with the title's first byte |
| #478 | Reproduced: `shown: 2` |
| #477 | The state is now at `run.ts:7049`, through `loginAddressOutcomeArrange` near 6982, whose `catch { ok = false }` drops the cause |
| #472 | See above |
| #482 | All four parts confirmed; the two lists are in the browser scripts |
| #481 | The note half is mail layout. The rest is a limit |
| #484 | The server half is in `internal/catalog` or the MusicBrainz client. The page checks the id's form before it builds an address |
| #188 | The server half is PR #206's; the pages are `upload-decide`, `waiting-asks`, and `album-fix` |
| #331 | Its page moved albums between Library and Unlisted music, which the mockup drops |
| #333 | `repair-recovery` (#192) built it |
| #358 | The server half merged with `stopped-list` (#204); the page is `waiting-reports` |
| #362 | `YourUploads.svelte:33` |
| #353 | The guard is in the link page `sign-in-open` changes |
| #437 | `ConfirmDialog.svelte` has no `aria-describedby` |
| #462 | `row-parts` removes one of its copies |

## Proposed record

### 100. `docs/decisions/0100-a-sign-in-link-may-carry-one-waiting-item.md`

The file is the text between the rules, word for word.

---

# 100. A sign-in link may carry one waiting item

## Status

Accepted

## Context

An ask's email opens one item on "Waiting on you". A signed-out admin met the login page, and the mailed link always
went on to Add music, so the item was lost. Options: a cookie, which a link opened in another browser never sees; an
id inside the signed token; an address in the query. The plainest option is the address, which lets a crafted link
choose where a sign-in lands. Record 0054 sets the token, and record 0082
puts it in the fragment.

## Decision

The token gains one field, a submission id or nothing, inside its MAC under `dubplate-link-2`. The server parses the
id wherever it enters and builds the address itself. No request supplies an address or page name. The consume answer
names the id only after the sign-in succeeds, and the page opens it on the member's click.

## Consequences

Holding it costs one token field and a second place that parses the id. A link mailed before the change is refused.
Undoing it means a new link version without the field. `TestLinkCarriesOpen` and the rendered row
`auth/open/new-tab` hold it.

---
