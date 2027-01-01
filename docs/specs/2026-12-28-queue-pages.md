# Spec: the decision queue's pages

Initiative: dubplate-server
Status: done 2026-12-31, approved. Geoff approved it on 2026-12-29 by answering "approved" to "Do you approve the spec with this wording,
including updating your main dubplate checkout and pushing the spec, its research notes, the backlog finding, and a
status update to dubplate's master branch?"
Merge rule: deviation

## Intent

The server can already take an ask, a report, and an admin's decision, and no page uses any of it. Geoff, on
2026-12-28: "Perfect. Let's go with the queue pages." The design was then played back to him, and he said: "That looks
good." These are the pages he agreed to:

1. **Add music.** When MusicBrainz has no match, the member picks one of four: it's a published album, it isn't, ask an
   admin, or cancel the upload. The row then says what is happening.
2. **Waiting on you.** Admins get one list of asks and reports, oldest first, with the count in red on their name. An
   album stopped partway into the library sits at the top. An email's link opens its item.
3. **Report a problem.** Any member finds an album, says what's wrong, and reads the answers to past reports.
4. **Fixing an album.** From a report, an admin pastes the right release and sees the files update. This comes last.

His earlier words still bind: "One email per ask, plus the header count.", "Web app only for reports.", and, where the
mockup and an older spec disagree, "The mockup should _probably_ win". He wants the CSS "exceptionally clean and well
organized", from daisyUI, with no hand-rolled components.

The mockup is `docs/research/2026-12-24-library-mockup/` (`mockup`). Where it and this text differ, this text wins. The
evidence is in `docs/research/2026-12-28-queue-pages.md` (`research`), read at master `90ceb20c`.

Non-goals: the control that moves an album between Library and Unlisted music; "Sent by you", library requests, and
library offers; album pages; fixing an album from anywhere but a report; a library picker on Add music; smart
playlists; setup and upgrade work; a limit on asks or reports; an email about a report; any deploy.

Two gaps stay. A reporter isn't told that an answer exists, and finds it only on the page. Milestone `queue` stays
open, since slice 8 has no spec and #331 stays open.

The work fails, even green, if a member sees another member's ask; an upload is deleted without its question being
answered; a sign-in link can lead anywhere but these two pages; or the pages are hard to use on a phone or at night.

Must-nevers: no task edits `BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md`, `.claude/**`, `docs/research/**`, a shipped
migration, or `corpus/cases/**`; no gated test calls a live service; no session touches orpheus.

## Approaches

1. The pick: remake the shared row first, then build each page on it, with one decision form for member and admin.
2. The plainest: build the pages on today's row and panels. Declined, since that row can't put two actions under its
   words or a panel across its width, so each page would lay out its own (McKinley,
   <https://mcfunley.com/choose-boring-technology>, asks what the plain choice fails at).
3. A second row component beside the first. Declined, since the app would keep two rows for one job.
4. The ten tasks written on 2026-12-25. Redrawn, since they follow an older mockup.

## When it goes wrong

A failed read keeps the last list and says so. A refused write says why where it was made and keeps what was typed.
When another admin decides first, the list is read again and the page says who decided. A failed email is logged, and
the decision stands. A repair that fails leaves the album as it was, and its report stays open.

| Limit | Value |
| --- | --- |
| Paths in one upload | 524,288 bytes; more is refused before any is stored |
| A note or an answer | 1,000 characters |
| One email's sending | 10 seconds, after the write commits |
| Reads while files update, or after "Try again" | One every 3 seconds, only while the page is visible; "Try again" stops after 60 seconds |
| Sign-ins the browser suite may spend | 300; it spends 172 today, and `research` gives each task's share |

Spend: 15 to 30 points of the week's all-model limit, and none of Fable's. On 2026-12-29 the reading was 30 and 9
percent, resetting on January 1 at 11 pm Anchorage time.

## Run rules

| Cause | Rule |
| --- | --- |
| A done item no task can meet | Every claim is a literal here or in `research`, or a command run on `90ceb20c` |
| A product call with no precedent | Take the option cheapest to undo and go on, naming the one passed over in `## Calls to check` |
| A wording no list here holds | Use the mockup's, then the shipped one; write a new one last, by `writing-voice`, and list it in `## Calls to check` |
| A clause expires with CI pending | A goal's time clause is twice the task's minutes; no task plans over 90 |
| Tasks that share a file | `Parent:` and `Hold:` keep them apart |

Start conditions, checked at launch: master is green; this spec is approved and on master; no session but the chain's
own works in the main checkout, by `claude-worktree-busy` (one did on 2026-12-29); and the usage reading is under 85
percent.

The workstation's Claude sign-in ends at 05:41 UTC on 2026-12-31. A chain that runs past it stops, so Geoff renews it
first with `claude auth login`.

## Sources

| Mechanism | Kind | Source |
| --- | --- | --- |
| The row's grid, its wide column, and its second line | Documented | <https://daisyui.com/components/list/>; `web/node_modules/daisyui/components/list.css`, 5.8.3 |
| A list that lays out by its own width | Shipped here | `ListRow.svelte` uses a container query today |
| An id inside the signed sign-in token | Assembled from documented pieces | `internal/auth/token.go`, `MintLink`; R33 in `docs/specs/2026-09-08-rung-5-identity-auth.md` |
| `> ` before each line of a note in mail | Documented | RFC 3676, section 4.5 |
| Mail after the write commits | Shipped here | `internal/intake/askmail.go`, `mailAsk` |
| Reading again every 3 seconds | Shipped here | `web/src/lib/upload/store.svelte.ts`, `REFRESH_MS` |
| Country names from codes | Documented, probed | `Intl.DisplayNames`; `research`, "Release text" |

## Assumptions

| Assumption | Proof today | Who rests on it |
| --- | --- | --- |
| The least proven: one daisyUI grid row serves three shipped lists and three new ones at 390 and 1280 | daisyUI's file read; no page built | Every page task. `row-parts` runs first and proves it |
| An upload's memory follows the bytes of its paths | #472's 1.5 GB test, not run again | `path-bytes`, which measures it |
| The admitter's next pass ends within 60 seconds of "Try again" | None; a miss shows a line, and nothing is lost | `waiting-reports` |
| `change_release` works as `research` says | Merged in PR #206 on 2026-12-29; `research` read its branch one commit earlier, and the last commit shares code between files | `album-fix`, which reads it again |

## Files

`research`, "Searches behind the file list", gives each search, its count, and its use. No task's file is among those
of PR #206, which merged on 2026-12-29 after `research` was written. Both lists were compared path by path.

## Commands against the denials log

The last 30 days' refusals are scripted rewrites, `git reset --hard`, `sed` mutations, and `gh pr merge`. A task edits
with the Edit tool, mutation proofs included, never resets, and never merges.

## What an upload's row shows

"Shipped" means the words and actions stay as they are, in the new row. The words for the rest are in `mockup` at the
address given, or in "Wordings the mockup doesn't draw" (U and its number). Dates are the member's own, as `December 31`.

| State | How the page knows | Words | Actions | Source |
| --- | --- | --- | --- | --- |
| Waiting, sending, paused, stopped | The browser's own phase | Shipped | Shipped; its Cancel still asks nothing | `copy/upload.ts` |
| Checking, looking up, check unfinished, lookup down | `state` | Shipped | Shipped | `copy/upload.ts` |
| Checking a named release | `matching` with `named_release` or an ask closed `release` | "Checking the release you chose"; U10 when `ask.outcome` is `release` | None | `#messages` |
| No match | `pushed_back` | "MusicBrainz doesn’t have a match", its sentence, and the date | Decide; Look it up again | `#add?s=nomatch` |
| The named release dropped | `pushed_back`, `named_dropped` (read first) | U9 | Decide; Look it up again | `#add?s=named` |
| Handed back | `pushed_back`, `ask.outcome` `back` (read second) | "Ana left you a note", the note, "If nothing changes by January 4, dubplate deletes the upload." | Decide; Look it up again | `#add?s=back` |
| Waiting for an admin | `asked` | "Waiting for an admin. You asked on December 18, and the upload doesn’t expire while it waits.", and the member's note | Cancel | `#add?s=asked` |
| Found | `accepted` | Shipped; with `named_release`, U11 as a second line | None | `copy/upload.ts` |
| In a library | `admitted` | "Added to Wright Family"; the files that weren't kept | Shipped | `#add?s=done` |
| Not added by an admin | `rejected` with `not_added_by` (read before the refusal) | "Ana didn’t add this", the note only when `ask.outcome` is `reject`, "dubplate deleted the uploaded files." | Dismiss | `#add?s=history` |
| Refused by a check | `rejected` | Shipped | Shipped | `copy/upload.ts` |
| Under Earlier | The last four, settled | The dated lines, with who decided | None | `#add?s=history` |

Fix names and Add it to MusicBrainz go. The mockup's sentence about wrong names replaces the first. The published
choice's "Search MusicBrainz for it" link and its line about a free account replace the second. Look it up again
stays, on the row. Everything else on the page keeps its shipped behavior.

## Wordings the mockup doesn't draw

Ana and June are admins; Rob, the member, uploaded. Geoff read an earlier set on 2026-12-29 and said: "Looks good,
assuming that that AI writing like "Ana handed back" is a placeholder.", then "We have standard style of dubplate. You
can look at the rest of the tool for reference." So these follow the shipped copy in `web/src/lib/copy/` and the shipped
emails. They also replace every line in `mockup` that says an album is handed back or went back, that a release is
"named", or that someone "decided on" an album "first". No page or email uses those phrases.

| # | Where | Exact text |
| --- | --- | --- |
| U1 | Hand-back email, subject | `Ana left you a note about Black Ark Dubplates, Vol. 2`; with no album name, `Ana left you a note about your upload` |
| U2 | Hand-back email, body | `You asked an admin for help with this upload:`<br><br>`Lee “Scratch” Perry, Black Ark Dubplates, Vol. 2`<br>`12 tracks`<br><br>`Ana’s note:`<br><br>`> The names on tracks 3 and 4 are swapped.`<br><br>`Decide what happens to it here:`<br><br>the link<br><br>`If nothing changes by January 4, dubplate deletes the upload.` |
| U3 | Ask email, the note's place | `Rob’s note:`<br><br>`> It’s a live tape from 1978.` (was `Rob’s note: “…”`) |
| U4 | Add music, too many or too long file names | The list of files has a mistake: a file is listed twice, one has a size that can’t be right, or the names are too long. Pick the files again. |
| U5 | Stopped album, already held | Wright Family already has Mile High or one of its tracks, so dubplate stopped adding the album. No other uploads can be added until you settle this one. |
| U6 | Stopped album, any other cause | dubplate couldn’t finish adding Mile High, and the server’s log has the error. No other uploads can be added until you settle this one. |
| U7 | After Try again | Mile High isn’t stopped anymore. Other uploads have started again.<br>It stopped again. (another cause than a changed file)<br>dubplate is still trying. Reload the page to see where it is. (after 60 seconds) |
| U8 | Already decided | Ana already chose a release for “X”.<br>Ana already chose Unlisted music for “X”.<br>Ana already decided not to add “X”.<br>Ana already asked for a change to “X”.<br>Ana already answered this report.<br>Ana already dismissed this report.<br>Another admin already settled “Mile High”.<br>When the viewer decided it, "You" stands in for the name: You already chose a release for “X”. |
| U9 | A named release dropped, without track counts | Member: dubplate couldn’t add this album under the release you chose. Try another release, or ask an admin. If nothing changes by December 31, dubplate deletes the upload.<br>Admin: Rob uploaded this, and dubplate couldn’t add it under the release you chose. Try another release, or choose something else. Sent December 18. ("the release Ana chose" for another admin) |
| U10 | Add music, an admin's release being checked | Checking the release Ana chose |
| U11 | A matched release, with its label | It’s the release you chose: London Calling, 1979, UK, CBS.<br>Ana matched it to London Calling, 1979, UK, CBS. |
| U12 | Files that weren't kept | 1 file wasn’t kept<br>and 12 more |
| U13 | An admin's form for a tape or demo | It’s added to Unlisted music under the names you enter here. |
| U14 | Fix dialog and its report | dubplate couldn’t update this album’s files, and the server’s log has the error. The files haven’t changed.<br>This is a separate track, not an album, so its release can’t change.<br>That release doesn’t match the album’s files. It has 14 tracks, and the album has 12.<br>The files now match London Calling, 1979, UK, CBS. |
| U15 | An upload with no album name | An upload with no name |
| U16 | An admin sends the member a note | Choice and button: Ask Rob to change it<br>Notice: Sent your note to Rob about Black Ark Dubplates, Vol. 2. |
| U17 | An admin chose a release | Checking the release you chose for Black Ark Dubplates, Vol. 2. Rob sees that on Add music. |

A report dismissed with no note needs no new words: "Ana dismissed it on December 22.", then the member's own note.

Where strings live: `web/src/lib/copy/upload.ts` for Add music, `decide.ts` for the shared form, `waiting.ts` for
Waiting on you and the Fix dialog, `report.ts` for Report a problem, and `memberstate.ts` for the header.
`upload.ts` holds no functions by its own rule, so a counted or named line there is split into plain strings.

## Shared parts

Only parts these pages use. Reviewers grade against `mockup` first, then the visual identity spec
(`docs/specs/2026-09-24-visual-identity-design.md`), which the task that changes a rule edits in place.

| Part | New, or replaces | daisyUI | Task |
| --- | --- | --- | --- |
| Row | Remakes `ListRow`; its three users change with it, and the copied panels in `UploadRow` go | `list`, `list-row`, `list-col-grow`, `list-col-wrap` | `row-parts` |
| Section with a count | New `Section.svelte`; replaces the header `YourUploads` draws by hand | None fits | `waiting-page` |
| Count mark | New `.nav-count` in `places.css` | `badge`, retuned | `waiting-count` |
| Choice with a description | An optional field on `ChoiceGroup` | As it is | `upload-decide` |
| Decision form | New `DecideForm.svelte`; replaces `NoMatch.svelte` | `fieldset`, `input`, `textarea` | `upload-decide` |
| Dialog text and outlined verb | Changes `ConfirmDialog`, so every dialog's confirm button turns outlined | `modal`, `btn-error btn-outline` | `upload-decide` |

## Calls Claude made

Geoff was told 1 to 3 after he approved the design, and raised no objection. None is his ruling.

1. **One row design.** `ListRow` itself changes, so Your albums and Playlists take the new look too.
2. **The email link through sign-in.** `/waiting?open=<id>` works for an admin who is signed out. The id rides inside the
   signed sign-in token. The page sits behind `RequireMember`, and a member who decides nothing sees nothing waiting.
3. **An email to the uploader when an admin hands an album back**, one a hand-back, with the date the upload is deleted.
4. No limit on asks or reports. Geoff asked: "I'm not really worried about limits. Should I be?" The answer was no.
   #481 stays open for one reason to look again: a member's mail shares a server with sign-in mail and can delay it.
5. Notes in mail are quoted line by line, so a note can't pass for the email's own text. The stored note is unchanged.
6. An upload's paths are capped at 524,288 bytes, in the gate. No wire field changes.
7. The stopped album's email links to `/waiting` with no id. An admin who signs in from it lands on Add music, with the
   count in the header, since only an id is carried.
8. The shipped notice for a recent sign-in (`WriteNotice.svelte`) stands in for the mockup's box, on the three actions
   that ask for one.
9. "MusicBrainz still doesn’t have a match." isn't shown after Look it up again, since the answer arrives later and the
   row shows it.
10. The shipped errors for blank names stand in for the mockup's shorter ones, since the server's refusals use them.
11. The page checks a stored release id's form before it builds an address from it. The rest of #484 stays.
12. Fixing progress shows on the report's row, and the dialog closes once the change is saved.
13. "Canceled" replaces "Cancelled" where Add music's lines are rewritten, as the mockup spells it.
14. Between merges a page can show before its buttons exist. Nothing deploys during the chain, so nobody meets it.
15. `docs/research/passb-copy-final.md` is already stale and stays so; the copy files are the home.

## Backlog sweep

Run by hand by `standards:backlog-sweep`'s scoped method, with no subagent. `check-backlog --due` printed
`BACKLOG.md:1447: #221 carries no date`, so a full sweep is due. Approving this spec approves these verdicts.

| Item | Verdict |
| --- | --- |
| #485, #478 | fold: `queue-small-bugs` |
| #477 | fold: `queue-small-bugs`. If the row only learns to record the cause, reword it to wait for the next failure |
| #472 | fold: `path-bytes` |
| #482, #362 | fold: `upload-states`, with the focus part in `row-parts` |
| #437 | fold: `upload-decide` |
| #353 | fold: `sign-in-open` |
| #358 | done with `waiting-reports`; the server half merged in #204 |
| #188 | done with `album-fix` |
| #481 | reword to the limit alone, with call 4's words as the reason it isn't built |
| #331 | reword: the mockup drops the page it waits for; stays in `queue` |
| #462 | reword: `row-parts` removes one of the copies |
| #484, #480, #483, #45, #50 | keep, in `queue` |
| #364, #365, #352, #361, #363, #231, #197 | keep, on touch: their files are outside this spec's, or another chain's |
| #153, #155, #156, #150, #151, #18, #20, #125, #137, #211 to #215, #355, #360 | keep: each is wider than the lines a task rewrites |
| #417, #440, #442, #451, #486, #487, #275, #278, #335, #387 | keep: no task changes what they name |
| #488 to #497 | keep: the server chain filed them on 2026-12-29, after this sweep. `row-parts` edits the file #494 names, and #494 stays its own item |

## Proposed records

`research` holds the text. Approval accepts it, and `sign-in-open` writes it as `Accepted` in its first commit.

| Record | Choice |
| --- | --- |
| 0100 | A sign-in link may carry one waiting item, inside its signature |

The row change gets no record: a later commit undoes it, and its home is the visual identity spec. The hand-back email
and the path cap get none, since each follows a shape the server already has.

## Tasks

| Task | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- |
| `queue-small-bugs` | none | | 60 | security, svelte, a11y | Opus, medium |
| `path-bytes` | none | | 60 | security, svelte, a11y | Opus, medium |
| `queue-mail` | none | | 75 | security | Opus, medium |
| `row-parts` | `queue-small-bugs` | | 90 | security, svelte, a11y, visual | Opus, medium |
| `waiting-page` | `row-parts` | | 90 | security, svelte, a11y, visual | Opus, medium |
| `upload-states` | `row-parts` | `waiting-page` | 90 | security, svelte, a11y, visual | Opus, medium |
| `waiting-count` | `waiting-page` | | 45 | security, svelte, a11y, visual | Opus, medium |
| `sign-in-open` | `waiting-page` | | 90 | security, svelte, a11y | Opus, medium |
| `upload-decide` | `upload-states` | `waiting-count` | 90 | security, svelte, a11y, visual | Opus, medium |
| `waiting-asks` | `upload-decide` | | 75 | security, svelte, a11y, visual | Opus, medium |
| `waiting-reports` | `waiting-asks` | | 75 | security, svelte, a11y, visual | Opus, medium |
| `report-page` | `waiting-count` | `sign-in-open`, `waiting-reports` | 90 | security, svelte, a11y, visual | Opus, medium |
| `album-fix` | `waiting-reports` | `report-page` | 90 | security, svelte, a11y, visual | Opus, medium |

The 13 tasks plan 1,020 minutes. The longest path, from `queue-small-bugs` through the upload tasks to `album-fix`,
plans 750. `research`, "Minutes", has the like tasks they were sized from.

`standards:diff-reviewer` reads every task. In the table, security is `standards:web-auth-security-reviewer`, svelte
`standards:svelte-reviewer`, a11y `standards:daisyui-a11y-reviewer`, and visual `standards:visual-verifier`, which
compares each scene's screenshot with a screenshot of its mockup address.

A Go task loads `go-conventions`. A web task loads `frontend-design`, `standards:daisyui`,
`standards:design-refinement`, `writing-voice`, `standards:svelte-conventions`, and `standards:ts-conventions`, and
reads the visual identity spec. Words on screen follow record 0029 and Microsoft's style through `writing-voice`:
nothing introduces, reassures, or sells. Icons come from `icons.ts`'s Phosphor set. New CSS goes in the file under
`web/src/lib/styles/` that owns its kind, and only when a daisyUI class can't do it. Hover, press, and focus come from
record 0099's tokens.

Every page follows these: opening a panel moves focus to its first control, and Close returns it to the button that
opened it. A row that leaves hands focus to the next row's first control, or to the page's heading. A field's error
clears when the field changes. A busy button keeps its words, shows a spinner, and ignores a second press. A change that
can't be undone asks first in a dialog.

Outside input is every note, name, address, and id a member or MusicBrainz supplies. Nothing trusts it: pages draw it as
text and never through `{@html}`.

`B` is `$(git merge-base origin/master HEAD)`. "Run X" means
`npm run build --prefix web`, then `go test -tags rendered -count=1 -timeout 30m -run '^X$' -v ./cmd/dubplate-server`
with its output sent to a file and read there. A row holds when that file has `--- PASS: X/<row>`. "none" under Today
means the test or row doesn't exist, and `go test` prints `[no tests to run]`. A scene is a row that writes a
screenshot to `rendered-captures/`, at 390 and 1280, and the task reads each one. Rows answer the server's operations
from fixtures, and a row named `real-server` reaches the test server. Each "tests can fail" row names a change to make
and the test it must fail; `## Proofs` holds the change and that test's `--- FAIL` output.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The full gate passes on the head | `bash scripts/gate.sh --merge` | not run | `gate exit: 0` |
| The ledgers and the evidence are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude corpus/cases docs/research` | nothing | nothing |
| No migration changes | `git diff --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The dead-code list only shrinks | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| Owners and layers hold | `go test ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `go test ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |
| A pinned row changes only as listed | The pull request's diff of `web/scripts/rendered/` | nothing | Each changed value is in `research`, "Rendered rows that change on purpose" |

### Task 1: `queue-small-bugs`

Name: queue-small-bugs
Files: `internal/catalog/search_test.go`, `web/scripts/rendered/albums-admin.ts`, `web/scripts/rendered/run.ts`
Parent: none

#485: key each album on its title's first byte, as `43efef12` did in the rename test. #478: `albums-admin/more` counts
its line inside `main`, so the live region's copy isn't counted. #477: `loginAddressOutcomeArrange` in `run.ts` swallows
its timeout. Look for the cause first, for at most 30 minutes. If it doesn't show, make the failing row print what it
saw: the `request-link` request's status and body or that none was sent, whether the button was busy, the page's text,
and console errors. The row still fails.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The two albums never share a key | `grep -c 'albumID\[0\]' internal/catalog/search_test.go`; `go test ./internal/catalog -run '^TestSearchIndexFollowsAdmission$' -count=500` | `1`; 4 failures in 500 | `0`; `ok` |
| 2 | The count matches once | Run `TestRenderedAlbumsAdmin` | `--- FAIL: …/albums-admin/more`, `"shown":2` | `--- PASS`, three runs in a row |
| 3 | A failed sign-in capture says why | In `## Proofs`, a run with `request-link` answered after 11 seconds | `failed text ""` | The row fails and names the request's state, or the cause is fixed and the pull request shows it |
| 4 | The tests can fail | `## Proofs` | no pull request | `count-in-page` (`albums-admin/more`) |

### Task 2: `path-bytes`

Name: path-bytes
Files: `internal/intake/gate/manifest.go`, `internal/intake/gate/manifest*_test.go`, `internal/intake/gate/zip.go`, `internal/intake/gate/zip*_test.go`, `internal/intake/answersize_test.go`, `web/src/lib/copy/deck.ts`
Parent: none

#472. An upload's paths may total 524,288 bytes. `CheckManifest` refuses more before any other check, as
`ErrMalformedManifest`, in an error that repeats no path; the service already maps that to detail `manifest`. `walkZIP`
refuses the same total beside its file-count check, with the reason code `unpack_failed`. The wire shape doesn't
change. `API_DETAILS.manifest` takes U4. A path counts its bytes as sent.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A manifest is capped | `go test ./internal/intake/gate -run '^TestManifestPathBytes$' -v` | none | `--- PASS`: 524,288 bytes pass; 524,289 are refused as `ErrMalformedManifest`, in an error under 200 bytes, with 500 bad paths in the list |
| 2 | A zip is capped | `go test ./internal/intake/gate -run '^TestZIPPathBytes$' -v` | none | `--- PASS`: the same two totals; the refusal's code is `unpack_failed` |
| 3 | One answer is bounded | `go test ./internal/intake -run '^TestAnswerSizeIsBounded$' -v` | none | `--- PASS`: `get_submission` on an upload of 2,000 refused files at the cap encodes to under 8,388,608 bytes |
| 4 | 24 answers at once fit | `## Proofs`: the heap's peak, measured by a scratch test that isn't committed | 1.5 GB, by #472 | Under 512 MB |
| 5 | The tests can fail | `## Proofs` | no pull request | `no-manifest-cap` (`TestManifestPathBytes`), `no-zip-cap` (`TestZIPPathBytes`) |

### Task 3: `queue-mail`

Name: queue-mail
Files: `internal/intake/askmail.go`, `internal/intake/askmail_test.go`, `internal/intake/adminmail.go`, `internal/intake/handbackmail.go`, `internal/intake/handbackmail_test.go`, `internal/intake/decideops.go`, `internal/intake/intake.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/askmail_test.go`
Parent: none

One helper quotes a note for both emails: each line starts with `> `, and a line ends at `\n`, U+2028, or U+2029. The
ask's email takes U3.

The hand-back email takes U1 and U2. `DecideAsk` sends it after a `back` commits, as `mailAsk` is sent: outside the
write, on its own 10-second context, a failure logged and the decision kept. It goes to the uploader alone, and only
while the upload is still handed back and the member isn't removed. The link is Add music's address, set at startup beside
`SetWaitingURL`. The date is the upload's `updated_at` plus the hold, in the server's local time. The body names the
admin by display name, never by username or address. With no album name, the line of names is left out.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A hand-back sends one email | `go test ./internal/intake -run '^TestHandBackMail$' -v` | none | `--- PASS`: with the clock at noon UTC on December 28 and a 7-day hold, one email to Rob's address alone, its subject and body U1's and U2's literals; none for the other three moves, a removed member, or an upload canceled before the send; a sender that fails leaves the upload handed back; the sender is never called inside a write |
| 2 | A note can't pass for the email | `go test ./internal/intake -run '^TestNoteCannotImitateMail$' -v` | none | `--- PASS`: in both emails, a note with `\n\n`, U+2028, U+2029, and a false link has `> ` before every one of its lines |
| 3 | The link is Add music's | `go test ./cmd/dubplate-server -run '^TestHandBackMailLink$' -v` | none | `--- PASS`: `https://music.example/dubplate/upload` |
| 4 | The ask's email still goes to every admin | `go test ./internal/intake -run '^TestAskMail'` | `ok` | `ok`, with U3 as the one changed literal |
| 5 | The tests can fail | `## Proofs` | no pull request | `mail-every-move`, `mail-in-write` (each `TestHandBackMail`), `quote-first-line-only` (`TestNoteCannotImitateMail`) |

### Task 4: `row-parts`

Name: row-parts
Files: `web/src/lib/components/ListRow.svelte`, `web/src/lib/styles/rows.css`, `web/src/lib/styles/pages.css`, `web/src/lib/upload/rows/UploadRow.svelte`, `web/src/lib/upload/rows/NoMatch.svelte`, `web/src/lib/upload/rows/Refused.svelte`, `web/src/lib/upload/RowPictures.svelte`, `web/src/routes/upload/YourUploads.svelte`, `web/src/routes/albums/AlbumList.svelte`, `web/src/routes/albums/AlbumRow.svelte`, `web/src/routes/playlists/PlaylistRow.svelte`, `web/src/routes/playlists/+page.svelte`, `web/scripts/rendered/albums.ts`, `web/scripts/rendered/playlists.ts`, `web/scripts/rendered/upload.ts`, `cmd/dubplate-server/rendered_*_test.go`, `docs/specs/2026-09-24-visual-identity-design.md`
Parent: queue-small-bugs

`ListRow` becomes the mockup's row; `research`, "The mockup's addresses", has its measures. The list is
`<ul role="list" class="list rows">`. `.rows` in `rows.css` drops the frame, corner, and shadow, draws the thin lines,
and is the size container. The `<li>` is a `list-row`: picture, `list-col-grow` words, actions, and a `list-col-wrap`
panel as wide as the row.

| Prop | After |
| --- | --- |
| `tone` | Stays: the amber or red bar at the row's start |
| `lead` | Stays, and may be left out |
| `leadWidth`, `dense` | Go; `small` picks the 2.75rem picture |
| `children`, `action` | Stay; `stack` puts the actions under the words at every width |
| `panel`, `panelId` | Stay; the one panel |
| `below` | Stays for a row's pictures alone; the three hand-copied panels in `UploadRow` use `panel` |

In a list under 40rem wide, the actions sit under the words. No text or action changes on the three pages. App
passwords and Server settings use daisyUI's `list` directly and keep the printed frame.

#482's focus part: a refresh of the uploads must not move focus off a row's control.

In the visual identity spec, "Framed objects" and "Dark keylines" stop naming row lists, and the component layer gains
the row.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The row has the mockup's shape | Run `TestRenderedAlbums`; row `albums/row-shape` | none | `--- PASS`: at 390 and 1280, the list has no shadow and no border but its lines, a row's panel starts at the row's left edge and ends at its right, and actions sit under the words at 390 and beside them at 1280 |
| 2 | Nothing overflows | Run `TestRenderedAlbums`, `TestRenderedPlaylists`; rows `albums/narrow`, `playlists/narrow`, `playlists/long-names` | `--- PASS`, three times | `--- PASS`, three times |
| 3 | A refresh keeps focus | Run `TestRendered`; row `upload/refresh-keeps-focus`, with two `list_submissions` answers 3 seconds apart | none | `--- PASS`: focus stays on the same Cancel button |
| 4 | One row, no copied panel | `grep -rl "leadWidth\|row-indent" web/src`; `npm run check --prefix web` | 5 files; exit 0 | nothing; exit 0 |
| 5 | The three pages read well | Scenes of `albums`, `playlists`, and `upload`, day and night, beside `mockup`'s rows | the framed lists | The visual verifier reports no structural difference in the row |
| 6 | The tests can fail | `## Proofs` | no pull request | `framed-again`, `panel-indented` (each `albums/row-shape`), `row-remounts` (`upload/refresh-keeps-focus`) |

### Task 5: `waiting-page`

Name: waiting-page
Files: `internal/webapp/webapp.go`, `internal/webapp/document.go`, `internal/webapp/*_test.go`, `cmd/dubplate-server/routes.go`, `cmd/dubplate-server/routes_test.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/rendered_waiting_test.go`, `web/src/routes/waiting/**`, `web/src/lib/components/Section.svelte`, `web/src/lib/api/queue.ts`, `web/src/lib/copy/waiting.ts`, `web/src/lib/dates.ts`, `web/src/routes/albums/added.ts`, `web/src/routes/albums/AlbumRow.svelte`, `web/src/routes/upload/YourUploads.svelte`, `web/scripts/rendered/waiting.ts`, `web/scripts/rendered/run.ts`, `web/scripts/rendered/fixtures/list_waiting/**`, `web/scripts/gates/deck-coverage.ts`, `docs/specs/2026-09-24-visual-identity-design.md`
Parent: row-parts

The page `/waiting`, "Waiting on you", behind `RequireMember`, by `research`, "Adding a page". This task shows the list;
later tasks add the buttons. `api/queue.ts` decodes `list_waiting`. `dates.ts` takes over `added.ts`, which goes.

- **List.** One section, "For you to decide", with "3, oldest first". Stopped albums come first, then asks and reports
  together, oldest first. The count is all three.
- **Rows.** By `mockup` `#waiting` and `?s=stuck`. Facts read "by Lee Perry" and "12 tracks", never "Album by". U5, U6,
  U9, and U15 cover what it doesn't draw. `closest` isn't read.
- **Opened from an email.** `?open=<id>` is read in the browser. A value that isn't a UUID is dropped and never sent.
  Otherwise the list is asked for with it, and that row scrolls into view and takes focus, with
  `tabindex="-1"` until it has a button. When the list has no such row, `settled` shows as an info alert: `mockup`
  `?s=closed` and `#messages` for `cancelled` and `gone`, and U8 for `release`, `unlisted`, `reject`, and `back`. "You"
  stands in when `by` is the viewer's own display name.
- **A member who decides nothing** sees "Nothing is waiting on you." and never an alert, whatever `open` says.
- **Reading.** On load, and when the page becomes visible again. No timer.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The page asks for a sign-in | `go test ./cmd/dubplate-server -run '^(TestMemberStateRoutes_ServeMembers\|TestRouteInventory\|TestNotFoundIsOneDocument)$' -v` | `ok`, with no `waiting` | `--- PASS`: signed out, `/waiting` answers 303 to the login page with `no-store`; a member and an admin get 200 |
| 2 | The order and count hold | Run `TestRenderedWaiting`; row `waiting/order`: an ask of December 20, a report of December 18, a stopped album of December 22 | none | `--- PASS`: stopped, report, ask; "3, oldest first" |
| 3 | An email's link lands on its item | Rows `waiting/open-item`, `waiting/open-settled`, `waiting/open-bad-id` | none | `--- PASS`: focus is on the named row; each of the six outcomes shows its literal line, and `back` by the viewer shows the "You" line; `open=../upload` sends no id and shows no alert |
| 4 | A member learns nothing | Row `waiting/member`: a member's session, a good `open` id, the test server answering; `go test ./internal/queue/queueops -run '^TestSettledAsk$'` | none; `ok` | `--- PASS`: "Nothing is waiting on you." and no alert; `ok`, with a member's call naming another's settled ask and getting no `settled` |
| 5 | The fixtures match the server | `go test -tags rendered ./cmd/dubplate-server -run '^TestQueueFixturesMatchTheServer$' -v` | none | `--- PASS`: each `list_waiting` fixture decodes into `ops`'s answer with unknown fields refused |
| 6 | It works on the real server | Row `waiting/real-server`: a member reports a seeded album through the API, an admin opens the page, then the row dismisses the report through the API | none | `--- PASS`: the report shows with "by" its artist and the member's name |
| 7 | It matches the mockup | Scenes `waiting/list`, `waiting/stopped`, `waiting/empty`, `waiting/offline`, and `waiting/list` at night | none | Read beside `#waiting`, `?s=stuck`, `?s=none`, `?s=offline`; no structural difference |
| 8 | The tests can fail | `## Proofs` | no pull request | `newest-first` (`waiting/order`), `open-unchecked` (`waiting/open-bad-id`), `alert-on-any-id` (`waiting/member`) |

### Task 6: `upload-states`

Name: upload-states
Files: `web/src/lib/api/submissions.ts`, `web/src/lib/upload/store.svelte.ts`, `web/src/lib/upload/rows/status.ts`, `web/src/lib/upload/rows/UploadRow.svelte`, `web/src/lib/upload/rows/Earlier.svelte`, `web/src/lib/upload/rows/NoMatch.svelte`, `web/src/lib/upload/rows/NotAdded.svelte`, `web/src/lib/upload/rows/NotKept.svelte`, `web/src/routes/upload/YourUploads.svelte`, `web/src/lib/release.ts`, `web/src/lib/dates.ts`, `web/src/lib/copy/upload.ts`, `web/scripts/rendered/upload.ts`, `web/scripts/rendered/pictures.ts`, `web/scripts/rendered/fixtures/{get,list}_submission*/**`, `web/scripts/gates/deck-coverage.ts`, `cmd/dubplate-server/rendered_upload_test.go`
Parent: row-parts
Hold: waiting-page

Every row of "What an upload's row shows" but the Decide panel, which the next task builds; until then the shipped
panel stays under the new words. `submissions.ts` decodes the fields in `research`, "What the server answers".

- `release.ts` holds `releaseText`: title, year, country, label, joined with commas, an absent part left out, the country
  by `research`, "Release text".
- An asked row gets Cancel, through the shipped flow. It asks nothing until the next task.
- `dropped_extras` is a closed `<details>`: "3 files weren’t kept", the names, "and 12 more" when `dropped_count` is
  larger than the list, and the mockup's sentence on what the library keeps.
- #482: `merge()` takes the route and kind too, and both clean-up lists gain `asked`. #362: "All done" counts an
  admitted upload as found.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each state says what it is | Run `TestRendered`; rows `upload/state/pushed_back`, `/asked`, `/not_added`, `/handed_back`, `/named_dropped`, `/checking_named`, `/cancelled`, `/expired` | `--- PASS` with the old words for `pushed_back`, `asked`, `cancelled`, `expired`; none for the rest | `--- PASS`: each row's literal words and buttons are the table's |
| 2 | A dropped stopped album quotes no note | Row `upload/state/not_added`, second fixture: `not_added_by` with no ask | none | `--- PASS`: "Ana didn’t add this", "dubplate deleted the uploaded files.", and no quotation mark |
| 3 | The files left out are countable | Row `upload/not-kept`: 100 names and a count of 112; one name and a count of 1 | none | `--- PASS`: "112 files weren’t kept" and "and 12 more"; "1 file wasn’t kept" |
| 4 | A row follows its route | Row `upload/route-follows`: a second answer changes the route | none | `--- PASS`: the line says Unlisted music with no reload |
| 5 | All done means done | Row `upload/admitted` | `--- PASS`, with no "All done" claim | `--- PASS`: one admitted upload shows "All done. You can close this page." |
| 6 | Release text holds | Row `upload/release-text`: GB, JM, XW, XE, XG, and a release with no label | none | `--- PASS`: `UK`, `Jamaica`, `worldwide`, `Europe`, no country, and no trailing comma |
| 7 | It matches the mockup | Scenes for `asked`, `back`, `named`, `done`, `history` | none | Read beside each address; no structural difference |
| 8 | The tests can fail | `## Proofs` | no pull request | `refusal-first` (`not_added`), `count-the-list` (`upload/not-kept`), `route-ignored` (`upload/route-follows`), `accepted-only` (`upload/admitted`) |

### Task 7: `waiting-count`

Name: waiting-count
Files: `web/src/lib/api/notes.ts`, `web/src/lib/api/me.svelte.ts`, `web/src/lib/components/SiteHeader.svelte`, `web/src/lib/copy/memberstate.ts`, `web/src/lib/styles/places.css`, `web/src/routes/waiting/**`, `web/scripts/rendered/header.ts`, `cmd/dubplate-server/rendered_header_test.go`, `docs/specs/2026-09-24-visual-identity-design.md`
Parent: waiting-page

`readReader` in `notes.ts` decodes `get_me`'s `waiting`, and `me.waiting` holds it, 0 when absent. For an admin, the
name menu's Music group gains "Waiting on you" with the count beside it, and the name in the bar carries the count in red.
At 0 there is no mark, and the menu entry stays. A member sees neither. A screen reader hears ", 3 waiting on you". The
page calls `readMe()` after it reads the list, so the two agree. Use the shipped `SiteHeader` and `PopoverMenu`. The
visual identity spec says the mark may be solid red.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | An admin sees the count | Run `TestRenderedHeader`; row `site-header/waiting-count`: `waiting` 3, then 0, then absent, then a member | none | `--- PASS`: "3" on the name and in the menu; at 0 no mark and the entry; absent and member, neither; the button's name ends ", 3 waiting on you" |
| 2 | The bar still fits | Rows `site-header/name-width`, `site-header/name-menu` | `--- PASS`, twice | `--- PASS`, twice, with a count of 128 |
| 3 | The page corrects a stale count | Row `site-header/waiting-stale`: `get_me` answers 3, then 1 after the list is read | none | `--- PASS`: the mark reads "1" |
| 4 | It matches the mockup | Scene `site-header/waiting`, day and night | none | Read beside `#waiting`'s header; no structural difference |
| 5 | The tests can fail | `## Proofs` | no pull request | `count-at-zero`, `member-sees-entry` (each `site-header/waiting-count`) |

### Task 8: `sign-in-open`

Name: sign-in-open
Files: `docs/decisions/0100-*.md`, `internal/auth/*.go`, `cmd/dubplate-server/routes.go`, `cmd/dubplate-server/routes_test.go`, `cmd/dubplate-server/rendered_test.go`, `web/src/lib/api/auth.ts`, `web/src/routes/login/+page.svelte`, `web/src/routes/login/link/+page.svelte`, `web/scripts/rendered/run.ts`
Parent: waiting-page

Record 0100 first. A signed-out admin who opens an ask's email signs in and lands on that ask.

| Step | What happens |
| --- | --- |
| 1. `/waiting?open=<id>`, signed out | The route parses `open` as an id. A good one redirects to the login page with `?open=<id>`, written from the parsed value. Anything else redirects to the bare login page. `gate.go` doesn't change. |
| 2. The login page | Reads `open` in the browser and sends it with `request-link` as a form field |
| 3. `request-link` | Parses the field again and ignores a bad one. The answer, its timing, and its charges are the same with an id, a bad id, or none, and for an address that isn't a member's |
| 4. The token | Gains one field, the id or nothing, inside the MAC, under `dubplate-link-2`. The mailed address keeps its form, `#t=<token>` (record 0082), so it works in a new tab or another browser |
| 5. `consume-link` | Answers `open` only with `signed_in` |
| 6. Continue | Goes to `/waiting?open=<id>`, which the page builds from its own route name, or to Add music |

Who can sign in, how long a link or session lasts, the one use of a link, and the click that spends it don't change. No
request supplies an address or a page name. The server doesn't look the id up, so no answer says whether it exists; the
page behind the sign-in decides what the viewer sees. Someone who asks for a link to another member's address can add an
id, and it changes only which of two pages Continue opens. Logs carry no id from the login page or the token. A link
mailed before this ships is refused, and the member asks for another. "Sign in again in a new tab" stays as it is.

The comments on `MintLink` and `ConsumeLink` that say there is no destination change with the code. #353: a row holds
back the first answer across a second link.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The record is the one approved | `grep -A2 '^## Status' docs/decisions/0100-*.md`; `bash scripts/check-records.sh` | no such file; `99 records checked, 0 problems.` | `Accepted`, the file word for word `research`'s; `100 records checked, 0 problems.` |
| 2 | The id is signed | `go test ./internal/auth -run '^(TestLinkCarriesOpen\|TestLinkGoldenVectors\|TestVerifyLinkRefusals\|TestLinkURL)$' -v` | `TestLinkCarriesOpen` none; the rest pass | `--- PASS`: an id and no id round-trip; a changed, added, or removed id fails the MAC; a `dubplate-link-1` token is refused; the address holds the token in the fragment alone |
| 3 | Asking for a link gives nothing away | `go test ./internal/auth -run '^(TestRequestLink_Open\|TestRequestLink_GenericAnswersAlike\|TestLogsCarryNoCredential)$' -v` | the first none; the rest pass | `--- PASS`: a good id, `../upload`, `https://evil.example`, a 10,000-character value, and two `open` fields each get the bytes of the answer with none, and only the good id is in a token |
| 4 | Only a sign-in answers the id | `go test ./internal/auth -run '^TestConsumeLink_Open$' -v` | none | `--- PASS`: `signed_in` answers it; a used, expired, or forged link, and a removed member's, answer none |
| 5 | The route carries only an id | `go test ./cmd/dubplate-server -run '^TestWaitingRouteCarriesOpen$' -v` | none | `--- PASS`: literal `Location` values for a good id, no id, a bad id, and `open=<id>&next=https://evil.example` |
| 6 | It survives a new tab | Run `TestRendered`; row `auth/open/new-tab`: login page in one context, the mailed link in another, the test server throughout | none | `--- PASS`: Continue lands on `/waiting?open=<id>` |
| 7 | Nothing else changes | Rows `auth/interstitial/continue`, `auth/interstitial/token-order`, `auth/interstitial/signed-in`; new row `auth/interstitial/late-answer` | `--- PASS`, three times; none | `--- PASS`: without an id Continue goes to Add music; a late first answer doesn't replace the second link's |
| 8 | The tests can fail | `## Proofs` | no pull request | `open-outside-mac` (`TestLinkCarriesOpen`), `open-unparsed` (`TestRequestLink_Open`), `open-on-refusal` (`TestConsumeLink_Open`), `raw-query-forwarded` (`TestWaitingRouteCarriesOpen`), `attempt-unchecked` (`auth/interstitial/late-answer`) |

### Task 9: `upload-decide`

Name: upload-decide
Files: `web/src/lib/upload/DecideForm.svelte`, `web/src/lib/upload/rows/NoMatch.svelte`, `web/src/lib/upload/rows/UploadRow.svelte`, `web/src/lib/upload/store.svelte.ts`, `web/src/lib/components/ChoiceGroup.svelte`, `web/src/lib/components/ConfirmDialog.svelte`, `web/src/lib/api/submissions.ts`, `web/src/lib/api/request.ts`, `web/src/lib/api/v1.ts`, `web/src/lib/feedback.ts`, `web/src/lib/copy/decide.ts`, `web/src/lib/copy/upload.ts`, `web/src/routes/upload/YourUploads.svelte`, `web/src/lib/styles/choosing.css`, `web/scripts/rendered/upload.ts`, `web/scripts/rendered/fixtures/{ask_admin,name_release,route_unlisted}/**`, `web/scripts/gates/deck-coverage.ts`, `cmd/dubplate-server/rendered_upload_test.go`, `docs/specs/2026-09-24-visual-identity-design.md`
Parent: upload-states
Hold: waiting-count

Decide opens the row's panel with "What should happen to it?" and four choices, by `mockup` `#add?s=nomatch`. No submit
button shows until one is picked. `DecideForm` takes who is deciding, member or admin, and a function for each move, so
`waiting-asks` reuses it with its own two last choices. `NoMatch.svelte` goes, and with it Fix names and the Add to
MusicBrainz link.

| Choice | Asks for | Sends | Then |
| --- | --- | --- | --- |
| It’s a published album | The release's address | `name_release` | "Checking the release you chose." |
| It isn’t a published album | Artist, album, year; filled from the ask's typed names when it has them, else from the upload | `route_unlisted` | "… is being added." |
| Ask an admin | A note, optional, `maxlength="1000"` | `ask_admin` | "Sent to the admins. The answer shows up here." |
| Cancel the upload | Nothing; the dialog asks | the shipped cancel | "Canceled the upload." |

The first two calls answer empty, so the store reads the upload again and drops an older answer. `request.ts` and `v1.ts`
decode an error's `tracks`, `decided`, and `closed`. A refusal of the address shows under that field: a wrong count is
"That release doesn’t match your files. It has 14 tracks, and the upload has 12.", and the rest are `API_DETAILS`. A
`not_waiting` refusal reads the upload again.

`ConfirmDialog` gains optional text, tied by `aria-describedby` (#437), and an optional label for its first button. Its
confirm button becomes `btn btn-error btn-outline` everywhere. Canceling an asked, handed-back, or unmatched upload
asks "Cancel “…”?" with "Keep it" first.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each choice sends its one request | Run `TestRendered`; row `upload/decide-each` | none | `--- PASS`: the four literal request bodies, with a blank note left out; each notice; no submit button before a choice |
| 2 | A second press sends nothing | Row `upload/decide-once`: each answer held for a second | none | `--- PASS`: one request a choice; focus stays on the button |
| 3 | A refusal keeps the form | Row `upload/decide-refusals`: `not_a_release_link`, `no_such_release`, `release_weak`, `release_held`, `musicbrainz_unreachable`, `tracks` 14 and 12, `busy` | none | `--- PASS`: each literal line, tied to the field, with focus on it; the address still typed; the error gone on the next key. `musicbrainz_unreachable` and `busy` show as the shipped notice |
| 4 | Focus has a place | Row `upload/decide-focus` | none | `--- PASS`: open goes to the first choice, Close to Decide, a canceled row to the next row or the heading |
| 5 | Canceling asks first | Row `upload/cancel-asks` | none | `--- PASS`: "Keep it" has focus and sends nothing; the dialog's description is its text; the outlined button sends one cancel; a sending upload's Cancel opens no dialog |
| 6 | The old way is gone | `grep -rn "MUSICBRAINZ_ADD\|fixNames" web/src \| wc -l`; `ls web/src/lib/upload/rows/NoMatch.svelte` | `6`; the file | `0`; no such file |
| 7 | Names still work | Rows `upload/route-unlisted`, `upload/route-unlisted-refused` | `--- PASS`, twice | `--- PASS`, twice, through Decide |
| 8 | It matches the mockup | Scenes `upload/decide` for each choice and `upload/cancel-dialog` | none | Read beside `#add?s=nomatch`; no structural difference |
| 9 | The tests can fail | `## Proofs` | no pull request | `ask-sent-twice` (`upload/decide-once`), `link-cleared` (`upload/decide-refusals`), `no-describedby` (`upload/cancel-asks`) |

### Task 10: `waiting-asks`

Name: waiting-asks
Files: `web/src/routes/waiting/**`, `web/src/lib/upload/DecideForm.svelte`, `web/src/lib/api/queue.ts`, `web/src/lib/copy/waiting.ts`, `web/src/lib/copy/decide.ts`, `web/scripts/rendered/waiting.ts`, `web/scripts/rendered/fixtures/{decide_ask,list_waiting}/**`, `web/scripts/gates/deck-coverage.ts`, `cmd/dubplate-server/rendered_waiting_test.go`
Parent: upload-decide

An ask's row gets Decide, with `DecideForm` for an admin, by `mockup` `#waiting?s=open`. All four choices send
`decide_ask`.

| Choice | `move` | Note | Confirms |
| --- | --- | --- | --- |
| It’s a published album | `release` | None | No |
| It isn’t a published album (U13) | `unlisted` | None | No |
| Ask Rob to change it (U16) | `back` | Required; the hint uses `hold_days` | No |
| Don’t add it | `reject` | Required | Yes, by dialog |

The names fields start from `entered_artist`, `entered_album`, and `entered_year` when the ask has them, else from
`artist` and `album`. The wrong-count line says "Rob’s files". A blank required note shows `queue-copy.js`'s
`err_back_note` or `err_reject_note`, with nothing sent.

After a decision the row leaves, a notice shows (U16, U17, or the mockup's), and the page reads the list and `readMe()` again. A
`not_waiting` refusal reads the list with that id and shows the settled alert. `reauthentication_required` shows
`WriteNotice` in the panel, with the note kept. An email's `open` id opens that ask's panel.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each choice sends its move | Run `TestRenderedWaiting`; row `waiting/decide-each` | none | `--- PASS`: four literal bodies; four notices; the row gone; focus on the next row's Decide, and on the heading after the last |
| 2 | A note is required where it must be | Row `waiting/note-required` | none | `--- PASS`: both literal lines, focus on the note, no request |
| 3 | Deleting asks first and may need a sign-in | Row `waiting/reject` | none | `--- PASS`: the dialog names the album and the loss; `reauthentication_required` shows the shipped notice; the note is still there; the retry sends the same body |
| 4 | Another admin was first | Row `waiting/decided-first`: `not_waiting` with `decided`, then with `closed` | none | `--- PASS`: a second `list_waiting` with the id; the settled line; the row gone |
| 5 | The count follows | Row `waiting/count-follows` | none | `--- PASS`: the header's "3" becomes "2" after one decision |
| 6 | A dropped release says so | Row `waiting/dropped`: `dropped_by` the viewer, then another admin | none | `--- PASS`: U9's two literal lines |
| 7 | It matches the mockup | Scenes `waiting/decide`, `waiting/dropped` | none | Read beside `#waiting?s=open`, `?s=dropped`; no structural difference |
| 8 | The tests can fail | `## Proofs` | no pull request | `note-optional` (`waiting/note-required`), `reject-unasked` (`waiting/reject`), `count-stale` (`waiting/count-follows`) |

### Task 11: `waiting-reports`

Name: waiting-reports
Files: `web/src/routes/waiting/**`, `web/src/lib/api/queue.ts`, `web/src/lib/copy/waiting.ts`, `web/scripts/rendered/waiting.ts`, `web/scripts/rendered/fixtures/{answer_report,dismiss_report,retry_stopped,drop_stopped,list_waiting}/**`, `web/scripts/gates/deck-coverage.ts`, `cmd/dubplate-server/rendered_waiting_test.go`
Parent: waiting-asks

**Reports.** Answer opens the row's panel, by `mockup` `#waiting`: "Send the answer" needs a note, and "Dismiss the
report" doesn't. The panel leaves out "Fix this album" and its sentence until `album-fix`. A `conflict` with `decided`
reads the list again and shows U8's line.

**Stopped albums.** "Try again" sends `retry_stopped`, which answers before the server has tried. The page then reads the
list every 3 seconds, for up to 60. The row gone, or a new `stopped_at`, ends the wait, with U7's lines, or the mockup's
"It stopped again, on the same file." when the cause was and is `changed`. "Don’t add it" asks in the mockup's dialog,
then sends `drop_stopped`, which may need a recent sign-in. `not_waiting` reads the list again and shows U8's line.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Answer and dismiss | Run `TestRenderedWaiting`; row `waiting/report-each` | none | `--- PASS`: literal bodies, the dismissal with and without a note; "Sent your answer to Rob about …" and "Dismissed the report on …"; a blank answer shows `err_answer_note` and sends nothing |
| 2 | Another admin was first | Row `waiting/report-closed`: `decided` `answered`, then `dismissed` | none | `--- PASS`: U8's two lines; the row gone |
| 3 | Try again tells what happened | Row `waiting/retry`, on a clock the row controls: the row leaves; `stopped_at` changes with `changed`, then with `held`; nothing changes for 60 seconds | none | `--- PASS`: the four literal lines; one request; reads stop at the end and while the page is hidden |
| 4 | Dropping an album asks first | Row `waiting/drop-stopped` | none | `--- PASS`: the dialog's text; `reauthentication_required`; one request; the notice "Mile High wasn’t added. Other uploads have started again." |
| 5 | Every cause has its words | Row `waiting/causes` | none | `--- PASS`: the mockup's line, U5, and U6 |
| 6 | It works on the real server | Row `waiting/real-server` | passes with an API dismissal | `--- PASS`: the admin answers in the page, and `list_my_reports` holds the answer |
| 7 | It matches the mockup | Scenes `waiting/report`, `waiting/stopped`, `waiting/drop-dialog` | none | Read beside `#waiting`, `?s=stuck`; no structural difference |
| 8 | The tests can fail | `## Proofs` | no pull request | `answer-optional` (`waiting/report-each`), `poll-forever` (`waiting/retry`) |

### Task 12: `report-page`

Name: report-page
Files: `internal/webapp/webapp.go`, `internal/webapp/document.go`, `internal/webapp/*_test.go`, `cmd/dubplate-server/routes.go`, `cmd/dubplate-server/routes_test.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/rendered_report_test.go`, `cmd/dubplate-server/rendered_header_test.go`, `web/src/routes/report/**`, `web/src/lib/api/queue.ts`, `web/src/lib/copy/report.ts`, `web/src/lib/copy/memberstate.ts`, `web/src/lib/components/SiteHeader.svelte`, `web/scripts/rendered/report.ts`, `web/scripts/rendered/header.ts`, `web/scripts/rendered/run.ts`, `web/scripts/rendered/fixtures/{find_albums,report_problem,list_my_reports}/**`, `web/scripts/gates/deck-coverage.ts`
Parent: waiting-count
Hold: sign-in-open, waiting-reports

The page `/report`, "Report a problem", behind `RequireMember`, for every member, by `mockup` `#report`. The name menu
gains it under Settings, after App passwords.

- **Which album?** Searches from two characters, 250 ms after the last key, and an older answer never replaces a newer
  one. Up to 8 small rows, each with Choose.
- **What’s wrong?** The chosen album with "Choose another", the five kinds, where it is (the whole album or a track), and
  an optional note, `maxlength="1000"`. No kind picked shows "Choose what’s wrong." and sends nothing.
- **Your reports.** `list_my_reports`, newest first as the server sends it. An answer shows as the admin's note. A
  dismissal with no note shows its line and the member's own note.
- After a report is sent, the form clears, "Sent your report on …." shows, and the list is read again.
  `already_reported` and `album_gone` use the shipped lines, by `#messages`.

Albums aren't links, since album pages don't exist. Nothing says that an answer is new.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Members only | `go test ./cmd/dubplate-server -run '^(TestMemberStateRoutes_ServeMembers\|TestRouteInventory)$' -v` | `ok`, with no `report` | `--- PASS`: signed out, 303 to the login page; a member, 200 |
| 2 | Finding an album | Run `TestRenderedReport`; row `report/find`: the first answer held past the second | none | `--- PASS`: one letter sends nothing; the second answer stays; `No albums match “zzz”.`; the result count is announced |
| 3 | Sending one | Row `report/send`: each kind, whole album and one track | none | `--- PASS`: literal bodies, `track_id` only for a track, a blank note left out; one request for two presses |
| 4 | Refusals keep the form | Row `report/refusals`: no kind, `already_reported`, `album_gone`, `busy` | none | `--- PASS`: each literal line where `#messages` shows it; the note still typed |
| 5 | Past reports | Row `report/mine`: open, answered, dismissed with a note, dismissed without | none | `--- PASS`: four literal texts |
| 6 | It works on the real server | Row `report/real-server`: a member reports a seeded album in the page | none | `--- PASS`: the report is under Your reports; the row then dismisses it through the API |
| 7 | The menu reaches it | Run `TestRenderedHeader`; row `site-header/name-menu` | `--- PASS`, with no such entry | `--- PASS`: the entry's label equals the page's title |
| 8 | It matches the mockup | Scenes `report/find`, `report/form`, `report/mine`, `report/none`, and `report/form` at night | none | Read beside `#report`, `?a=`, `?s=none`; no structural difference |
| 9 | The tests can fail | `## Proofs` | no pull request | `stale-answer-wins` (`report/find`), `kind-optional` (`report/refusals`), `sent-twice` (`report/send`) |

### Task 13: `album-fix`

Name: album-fix
Files: `web/src/routes/waiting/**`, `web/src/lib/api/queue.ts`, `web/src/lib/release.ts`, `web/src/lib/copy/waiting.ts`, `web/scripts/rendered/waiting.ts`, `web/scripts/rendered/fixtures/{change_release,find_albums,list_waiting}/**`, `web/scripts/gates/deck-coverage.ts`, `cmd/dubplate-server/rendered_waiting_test.go`
Parent: waiting-reports
Hold: report-page

Read `change_release` on master against `research`, "What the server chain still owes", and follow master where they
differ. It merged in PR #206.

A report's panel gains "If the album needs a fix, make it first." and "Fix this album", which opens the mockup's dialog,
"Fix “X”". The address starts from `find_albums{album_id}`'s `release.release_id`, only when that id is a UUID (#484);
otherwise the field is empty. Save sends `change_release` with the report's id.

| What happens | Where it shows | Words |
| --- | --- | --- |
| Saved | The dialog closes; a notice | "Saved. dubplate is updating the files of X." |
| Files updating (`repair.total`) | The report's row, over a progress bar, read every 3 seconds while the page is visible; Fix this album is off | "Updating the files, 7 of 31" |
| Done (no `repair`) | The report's row | U14, last line |
| Failed (`failed_at`) | The report's row, in the error tone; Fix this album is on | U14, first line |
| `album_busy` | The dialog, as an alert | `API_DETAILS` |
| `release_held`, `not_a_release_link`, `no_such_release`, a wrong count | The address field | `API_DETAILS`; for the count, U14, third line |
| `invalid_request` with no detail and no `tracks`: a separate track | The dialog, as an alert; Save goes | U14, second line |
| `reauthentication_required` | The dialog | `WriteNotice`, with the address kept |
| `album_gone`, or the report closed meanwhile | The dialog closes; the list is read again | `API_DETAILS`; U8 |

The report stays open after a fix, until an admin answers it. A page opened while files update shows the progress too.

This is the chain's last task. `dubplate-build` has no close checklist, so this one stands in for it: read every page of
this spec at 390 and 1280, day and night, beside its mockup address; check that the visual identity spec says what
shipped; and list in the pull request each wording that differs from this spec.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The server can change a release | `git show origin/master:internal/intake/retagops.go \| grep -c "not built yet"` | `0` | `0` |
| 2 | The dialog starts from the album's release | Run `TestRenderedWaiting`; row `waiting/fix-prefill`: a UUID, `x"><b>`, and no release | none | `--- PASS`: the address, then an empty field twice; Save sends the literal body with `report_id` |
| 3 | The files' progress shows | Row `waiting/fix-progress`, on a clock the row controls | none | `--- PASS`: "Updating the files, 7 of 31", then U14's last line; no read while hidden or after the end; the report's Answer still there |
| 4 | A failure says so | Row `waiting/fix-failed` | none | `--- PASS`: U14's first line; Fix this album works again |
| 5 | Each refusal has its place | Row `waiting/fix-refusals`: every refusal in the table | none | `--- PASS`: each literal line; the typed address kept |
| 6 | It matches the mockup | Scenes `waiting/fix`, `waiting/fix-progress` | none | Read beside `#waiting`'s dialog; no structural difference |
| 7 | The whole set reads as one | The closing read, in the pull request | not done | Each page named, with its screenshots and any difference |
| 8 | The tests can fail | `## Proofs` | no pull request | `prefill-unchecked` (`waiting/fix-prefill`), `poll-hidden` (`waiting/fix-progress`), `report-closed-by-fix` (`waiting/fix-progress`) |

## Launching the chain

The STATUS launch prompt, for once the start conditions hold:

```text
Start the chain for docs/specs/2026-12-28-queue-pages.md by building-from-specs "Chains": run the launch checks and the usage read, under 85 percent of the weekly usage, then arm `/loop 15m Run one chain tick for docs/specs/2026-12-28-queue-pages.md, by building-from-specs "Chains".`
```
