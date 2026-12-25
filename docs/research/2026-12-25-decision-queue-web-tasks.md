# The decision queue's web tasks, held for a later spec

These ten tasks left `docs/specs/2026-12-21-decision-queue.md` on 2026-12-25, so that spec builds only the server. The
sections below are word for word as the draft had them at `4eb2d51c`, against the 2026-12-21 mockup and master
`476198ea`. None is ready to build. A later spec redraws them against the `#waiting` and `#report` pages of the newer
mockup in `docs/research/2026-12-24-library-mockup/`, and takes its line numbers and "Today" values fresh.

That spec also owes what the server tasks and later merges leave it:

- **The page an ask's email opens.** The email links to `/waiting?open=<submission id>`, and no page answers there yet.
- **The upload page's ask.** The server tasks teach it one line for an asked upload, `Waiting for an admin`. It still
  has no words for an album an admin rejected, which carries no reject code, and it doesn't show `dropped_extras`.
- **The named flow space.** Pull request #174 set the ceilings for arbitrary flow classes in
  `web/scripts/gates/single-home.ts` to 0, so `flow [--flow-space:.5rem]` at `COMPOSITION.md:31` must use a named space.
- **The server's final names.** The server spec renumbered its records to 0095, 0096, and 0097, spells request fields
  `submission_id`, `album_id`, and `report_id`, and has `move_album` take a `collection_id`.

## How the later spec builds them

It builds these screens from the mockup, on the shared styles that the library groundwork spec sets up. For each part it
uses a daisyUI component first, then a shared dubplate class, and writes new CSS only when neither can do it.

These differences between the draft below and the mockup bind no server task, so that spec settles them:

- The mockup says "It isn't a published album" where the draft and `queue-copy.js` say "Unlisted music".
- The mockup's row says "Album by". The server has no album type, so an EP reads the same until library groundwork adds
  one.
- The mockup has no control for moving an album between Main and Unlisted music. `album-moves` builds the operation.
- The mockup's Fix dialog draws no recent-sign-in box, and `change_release` and `move_album` both need one.
- The mockup lists asks and reports together, oldest first. `list_waiting` answers two lists, and the page merges them.
- A named release dropped after the check carries no track counts. The lines are `ask_dropped` and `named_dropped` in
  `queue-copy.js`, unless Geoff rules otherwise in the server spec.

## The tasks at a glance

| Task | Tier | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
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

The lane is one chain in this order: `fe-queue-parts`, `queue-header`, `upload-ask`, `upload-release`, `upload-named`,
`waiting-page`, `waiting-moves`, `waiting-reports`, `report-page`, `waiting-fixes`.

## The task sections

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

## What only these tasks needed

### Rulings

7. The admins' page is "Waiting on you" ("Waiting on you works best.").
8. A "high-quality visual prototype, with a goal of design coherence and shared css with the rest of the tool."

### Calls

7. A note is required to hand back, reject, and answer, and optional to ask and dismiss (`mockup` call 9); the page
   checks first, and the server refuses a blank one as `invalid_request` with no Detail, which no page can reach.
   `back_hint`'s days are `list_waiting`'s `hold_days`, the hold rounded up to whole days.
10. Every other new string lives in `web/src/lib/copy/queue.ts` (`QUEUE`), which imports nothing; a string a shipped
    module holds is read from there (`research`, "Where copy.js's 196 keys live").
12. The header count is `get_me`'s `waiting` for an admin, the count of what `list_waiting` shows that admin, so the
    header makes no second request.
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

### Conditions and limits

- `ls web/src/lib/components/{Menu,ListRow,Thumb,Sleeve,EmptyState}.svelte web/src/lib/copy/memberstate.ts` lists
  six files (today six `cannot access` lines), and `grep -rln 'OpGetMe' internal/ops` lists member-state's `get_me`
  (today nothing), which `queue-seams` and `reports` extend.
- The work fails, even green, if a page hand-rolls a part the component layer carries.
- No member or admin string is added outside `copy.js`.

### Helpers

`B` is `$(git merge-base origin/master HEAD)`. The draft also used `fails`, `outside`, `gated`, and `reviewed`, which
the server spec dropped for plain commands; `git show 4eb2d51c:docs/specs/2026-12-21-decision-queue.md` has them.

```bash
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
```

### Where `copy.js`'s 196 keys live

| Home | Keys |
| --- | --- |
| Shipped modules, read from there: `deck.ts`, `upload.ts`, and member-state's `memberstate.ts` | 55: the 46 whose quoted string `web/src/lib/copy/*.ts` already exports, the 7 whose string member-state's `copy.js` holds (`nav_label`, `nav_albums`, `nav_playlists`, `nav_menu`, `find`, `em_from`, `rp_note`), `none_found` (`al_none_found`), and `up_intro_size` (`upload.ts` `INTRO`) |
| `deck.ts` `API_DETAILS`, one line a Detail, checked by `detailcheck` | 10 |
| The email in Go, pinned by `ask-mail`'s literal | `em_subject`, `em_body` |
| The mockup's stand-in mail client, never shipped | `em_to`, `em_from_label`, `em_subject_label` |
| `web/src/lib/copy/queue.ts` `QUEUE`, checked by `copycheck` per page task | 126, with `err_no_match`, `err_taken`, the five `err_taken_*` lines, `err_cancelled`, `err_files_gone`, `named_dropped`, and `ask_dropped` |

### Probes run on 2026-12-21

| Command | Output |
| --- | --- |
| `copycheck` on each task's pattern as the spec writes it, with a scratch `queue.ts` built from `copy.js` at `76f15635` | `4`, `20`, `8`, `4`, `21`, `12`, `17`, `22`, and `18 keys match`; the nine patterns cover 126 keys and no key twice |
| The same after `this track` becomes `the track` in the scratch `ask_because`, a change only the one-track sample shows | `copycheck: 1 of 21 differ: ask_because` |
| The same after changing one word of `nav_settle` | `copycheck: 1 of 4 differ: nav_settle` |
| `stylegrowth`; `cssgrowth`; `newfiles` with `B` at this branch's merge base | `style rules +0, inline styles +0`; `0`; nothing |
| `capdiff` over two folders that share one identical and one differing capture | the differing capture's name alone |
| `(cd web && node scripts/gates/single-home.ts)` | `single-home: passed, 11 rows over 103 files` |
| `(cd web && node scripts/gates/g1.ts)`; `(cd web && node scripts/gates/unlayered-count.ts)` | `g1: passed, read 107 file(s), no hardcoded color found.`; `unlayered-count: passed, 1 unlayered rule(s), matching the pinned list of 1.` |
| `grep -c 'aria-describedby' web/src/lib/components/ConfirmDialog.svelte` | `0` |
| `ls web/src/lib/components/{Menu,ListRow,Thumb,Sleeve,EmptyState}.svelte web/src/lib/copy/memberstate.ts` | six `cannot access` lines: member-state's web lane adds them |

## Ideas to put to Geoff

Neither is ruled on. The web spec asks before building either.

- Show the label beside the year and country on a matched release. The server already answers it.
- Give the Fix dialog of the newer mockup (`docs/research/2026-12-24-library-mockup/`) a control that moves an album
  between Library and Unlisted music. `move_album` is built, and that mockup draws no way to call it.
