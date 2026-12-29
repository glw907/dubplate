# Spec: one shared look for the web app, a one-row header, and a theme menu

Initiative: dubplate-server
Status: done 2026-12-28, approved. Geoff approved it on 2026-12-25 by answering "1" to "Do you approve the shared look spec, and with
option 1 or 2?"
Merge rule: deviation

## Intent

Geoff, on 2026-12-25, asked for "work we could in in paralell to the current decision-queue chain", and of three
choices picked this one: the library mockup's shared styles, its one-row header, and its theme menu. Geoff's words on
the design:

- "Making sure to priortize clean, organized, and idiomatic CSS. In addition, making sure that we're effectively using
  DaisyUI compontents and not rolling our own execpt when necessary. And rules for motion, mouseovers, etc. should
  should be clear and consistant accross the interface."
- "We want the design to feel unified, and the CSS should be exceptionally clean and well organized."
- On motion: "we don't want to over-animate".

Goals: every page keeps its content and layout and follows one set of rules for hover, press, focus, and motion. The
header takes one row on a wide screen. A member can choose light, dark, or the device's theme.

The mockup is `docs/research/2026-12-24-library-mockup/` (`mockup`), and Geoff said it "should _probably_ win" over an
older spec. The evidence is in `docs/research/2026-12-25-shared-look-evidence.md` (`research`).

Non-goals: page redesigns and renames, the library pages, the handwriting font, a theme that follows the account, any
suggestions feature, and the "File in BACKLOG" list in the mockup's `REFACTORS.md`. Library tabs replace the header's
three places later, and nothing here prepares for them.

The work fails, even green, if a page gets harder to read or use on a phone or at night, or if it holds up the queue.

Must-nevers: no task edits Add music's files, a Go file outside `cmd/dubplate-server/rendered*_test.go`, `BACKLOG.md`,
`IDEAS.md`, `docs/STATUS.md`, or `docs/research/**`. Add music's files are `web/src/lib/upload/**`,
`web/src/routes/upload/**`, `web/src/lib/copy/{upload,deck}.ts`, `web/scripts/rendered/upload.ts`,
`web/scripts/rendered/fixtures/**`, and `cmd/dubplate-server/rendered_upload_test.go`. The queue's `ask-mail` owns
several of them. No session touches orpheus.

## Approaches

1. The pick: split the browser suite, sort the stylesheet with no visible change, set the rules as tokens, then build
   the menus and the header on them. Each step can be checked alone.
2. The plainest: build the header first and tidy the CSS as pages need it. Declined, because the header would add to a
   1,036-line file and copy hover values the next task deletes.
3. Paste the mockup's `system.css`. Declined, because it wins by `:not(#_)`, dialog ids, and unlayered rules.
4. Reuse `Menu.svelte` for both menus. Declined, because it does by script what the browser now does (record 0098).

## The interaction rules

`interaction-tokens` writes this table into the visual identity spec, which then owns it.

| Kind of control | Hover | Press | Keyboard focus |
| --- | --- | --- | --- |
| A place you can go: links, bar places | Underlines | Nothing more | Ring, and the underline |
| A line in a list or menu, a flat button, a tab | Tints: `currentColor` at 8 percent | 14 percent | Ring, and the tint |
| A menu link | Tints and underlines | 14 percent | Ring, tint, and underline |
| A raised button | daisyUI's darker fill | Moves 2px into its shadow | Ring |
| An object that opens | Moves, over 300 ms | Nothing more | Ring, and the move |
| A tile with its own fill, such as a choice | The tile token: ink at 8 percent into base-100 | Nothing more | Ring, and the fill |
| A picture tile | Brightens | Nothing more | Ring |
| A table row | daisyUI's `row-hover`, only when the row opens something | Nothing more | Ring on its link |
| Toggle, select, checkbox, file input, text field | None | None | Ring |

| Rule | Value |
| --- | --- |
| A change of state | 200 ms, Tailwind's `ease-out`, `cubic-bezier(0, 0, 0.2, 1)` |
| An object's movement | 300 ms, `cubic-bezier(0.2, 0.7, 0.2, 1)`, the shipped slide |
| Icons and carets | Never move; a caret flips at once |
| Hover | Only inside `@media (hover: hover)` |
| Loops | Only an indeterminate progress bar and a spinner |
| Reduced motion | Nothing moves, and no delay is left |

No shipped object opens by moving and no table row opens anything. Those two rows wait for the library pages.

## Every part and its daisyUI component

"Retuned" means a dubplate rule in `lib/styles/` changes daisyUI's look and no markup differs.

| Part | daisyUI component | What dubplate adds, or why there is none |
| --- | --- | --- |
| Buttons | `btn` | Retuned: ink, shadow, press |
| Links | `link` | Retuned: underline |
| Text field, note, select | `input`, `textarea`, `select` | Retuned: edge and ring |
| Error border | `input-error` and its kin; `validator` where it ships today | Retuned: edge, and a refused switch is red when off |
| Field group | `fieldset`, `label` | Retuned: label ink |
| Toggle, checkbox, file input | `toggle`, `checkbox`, `file-input` | Retuned: edge and ring |
| Choice group | none | `filter` hides the answers not chosen |
| Header bar | `navbar` | Bar color, wrapping below 60rem, a 60rem width above it, the bar's focus ring |
| Bar places | none | `menu` paints a filled pill; the design is a black rectangle with a red line, and the rest tint on hover |
| Header menus | `dropdown`, `menu`, `menu-title` | Retuned: edge, shadow, hover, press, focus, current item, a plain fade |
| Add music's row menu | `menu` in `Menu.svelte` | Stays until its files are free (backlog) |
| Albums tabs | `tabs tabs-border` | Retuned: unchosen ink, bar width and place, focus offset |
| Tables | `table` | `.table-frame`, a shared class for the printed edge |
| Lists | `list`, `list-row` | Retuned: edge, shadow, and corner |
| Alerts, badges, cards | `alert`, `badge`, `card` | Retuned: ink, edge, and shadow |
| Dialog | `modal` | Retuned: edge and shadow |
| Spinner | `loading` | None |
| Progress bars | `progress` | All five thin ones are Add music's, and wait |
| Joined field and button | `join` | None |
| Theme switch | `dropdown`, `menu` | `swap` goes; three choices don't fit it |
| Carets | none | Two Phosphor icons, one shown at a time |
| Large touch target | none | `link-target` grows a link's box; daisyUI has no such part |
| Sliding sleeve | none | A record leaving its sleeve is dubplate's own |
| Skip link | none | daisyUI has none; it keeps its shipped rule |

## When it goes wrong

A red gate stops a merge, and a visual fault is one revert, since nothing here writes data. The theme is a cookie the
server already accepts. When the member's name can't be read, the button says "Account" and Sign out still works.

Limits: 300 sign-ins and 1,140 seconds for each half of the suite; 44px for each target; 4.5:1 for text and 3:1 for
rings; 200 bytes for a name, which the button cuts with an ellipsis. The placed menu needs Chrome 129, Firefox 147, or
Safari 26. Older browsers with popovers show the same menu centered over a dimmed page. Before Chrome 114, Firefox 125,
and Safari 17, daisyUI's source leaves the panel always in view; nobody has tested that.

Spend: 7 to 15 points of the week's all-model limit and none of Fable's, by the queue spec's rate. The reading on
2026-12-25 was 78 and 19 percent, resetting that day at 11 pm America/Anchorage.

## Run rules

| Cause | Rule |
| --- | --- |
| Two chains share one workstation | This chain runs one session at a time, so it takes one of launch check 4's four places and one turn at the gate lock |
| The suite is near its limit | `rendered-split` launches first and should merge before `ask-mail` opens its pull request |
| Up to seven Ask tasks wait for Geoff | Three of them stop only until the merge script's repair lands ("Merge terms"), so `rendered-split` is the one to merge promptly |
| A file is moved while another task edits it | Tasks run in series by `Parent:` and `Hold:` |
| A product call with no precedent | Take the option cheapest to undo, and name the one passed over |

`Hold:` can't name a task in another spec, and no launch check sees this order. Check 3 reads the job's 75 minutes, of
which the gate uses 33 percent. The suite's own 19-minute limit is at 90 percent, and no launch check reads it. Two
things keep the order. `rendered-split` has no parent, so it starts at this chain's first tick. `ask-mail` starts only
after `queue-schema`, `queue-seams`, `named-release`, and `asks` have merged.

If `ask-mail` lands first, nothing breaks unless its rows need more than 17 sign-ins or about 100 seconds. Then its own
CI goes red, and it waits for the split. Either way the later pull request takes master in and runs again. The split
edits no upload file, so the two can't conflict there.

Start conditions: this spec is approved and on master, master is green, and usage is under 85 percent. Pull request
#182 merged on 2026-12-26 UTC, so that wait is over. While both chains sit in the main checkout, each skips its pull
after a merge. That does no harm, since a task starts from the remote's master.

## Merge terms

Geoff, on 2026-12-25, answered "1" to "How much do you want to see before it merges?" Option 1 read: "The test split and
the header work (recommended). That's four stops: the test split, the theme menu, the name menu, and the one-row header.
The stylesheet split, the hover and motion rules, and the Firefox and Safari job would merge once their checks pass."

Covers: `css-files`, `interaction-tokens`, `browser-engines`

Guarded: `css-files`, `interaction-tokens`, `browser-engines`

The script keeps the gate and CI files as asks under any terms, so today all three still stop for Geoff. Geoff, on
2026-12-25: "In that case, we need to repair the merge script." They then agreed that advance approval covers a kept
file when the approved spec names that exact file, so each `Files:` line here names every kept file its task changes.
The terms take effect when that repair merges in the workstation repo. Session files stay an ask, so no task here
changes one.

## Sources

| Mechanism | Label | Source |
| --- | --- | --- |
| A popover button and panel, placed with no `anchor-name` | Documented | MDN, "Using the Popover API"; probed in three engines, `research` "Menus" |
| daisyUI's `dropdown` on `popover` | Documented | daisyUI's dropdown guide, "Popover API"; `dropdown.css` in 5.8.3 |
| Arrow keys, Home, and End in a `menu` | Documented | ARIA Authoring Practices Guide, "Menu Button Pattern" and "Menu and Menubar Pattern" |
| Tokens as Tailwind theme variables | Documented | Tailwind, "Theme variables"; probed, `research` "The tokens" |
| A rule in `@layer utilities` beats daisyUI's sublayers | Documented | MDN, "@layer"; shipped in `components.css` |
| Playwright's server in a container, tests on the host | Documented | Playwright, "Docker", "Remote Connection"; probed |
| Browsers in CI by `install --with-deps` | Documented | Playwright, "Browsers"; shipped for Chromium |
| `StartTLS` for the fixture | Documented | `go doc net/http/httptest.Server.StartTLS`; probed with three engines |
| The order comparison for a moved stylesheet | Invented | `research` holds both scripts and a run that fails on a planted change |
| The interaction gate | Assembled from documented pieces | PostCSS's walk, inside `single-home.ts`; prototyped |

## Assumptions

The least proven is the first: nobody has timed Firefox and WebKit installs on GitHub's runner. The leg has its own job
and 75 minutes, so a slow install delays only itself.

| Assumption | Probe or source |
| --- | --- |
| The Firefox and WebKit leg fits its job | Not timed; the Chromium install step is allowed 10 minutes |
| WebKit can sign in to the fixture | Only over TLS. It drops `Secure` cookies on plain http; `research` "Firefox and WebKit" |
| Splitting the captures out leaves room | 171 and 112 sign-ins; about 300 and 730 of CI's 1,031 seconds |
| The stylesheet can move with no visible change | 3,558 declarations before and after, none lost; the 22 pairs that changed order never share an element |
| The server takes `system` as a saved choice | `internal/webapp/document.go:337` |
| The member's name reaches the page | `internal/ops/me.go:19`, `display_name` |
| The `theme-color` pair can be rebuilt with no color repeated in TypeScript | Reading `--color-neutral` under each palette's stamp gave both values |
| The bar's inks stay readable | 14.31 for the ring, 6.61 for a place on its hover tint, the lower of day and night |

## Files

`research` "Searches behind the file list" has each search, its hit count, and what became of each hit.

## Commands against the denials log

The last 30 days hold 61 refusals. None names a command here, except one `podman` and one `playwright` refusal in other
repos. Only `browser-engines` uses `podman`, and its CI leg proves the same rows if that is refused.

## Calls Claude made

1. The suite splits into rows and captures, two Go tests that each start their own server. The 300 sign-ins an hour is
   a setting the test gives its own server, so each half gets 300. Production's setting doesn't change.
2. `TestRendered` keeps its name and every row, so the queue's done items still run as written.
3. `components.css` becomes nine files in `SYSTEM.md`'s order: words, pages, rows, buttons, fields, messages, choosing,
   places, motion.
4. The tokens sit in a new `lib/themes/interaction.css`, because `g2` holds exact name sets for the palette files.
5. The interaction check is its own module, `gates/interaction.ts`, which `single-home.ts` calls. Single-home's own
   rows are plain patterns and can't tell a hover rule from another. The `Makefile` stays as it is.
6. That check excuses two files: the reduced-motion switch, and `Picker.svelte`, which is Add music's.
7. The new component is `PopoverMenu.svelte`. `Menu.svelte` stays with one caller, `ReadyList.svelte`, whose rendered
   rows read an `aria-expanded` that script writes.
8. No form changes. The three fields that lack an error border are all Add music's. Elsewhere `input-error` already
   draws it, and `validator` would add a green border nobody sees today.
9. The brighten token waits for `Picker.svelte`, its only user. A token nothing uses is dead code.
10. daisyUI's `dropdown` opens with a scale on another curve. The panel only fades, at 200 ms.
11. The bar goes to one row at 60rem, as in the mockup. Below that the places take a second row, tablets included.
12. The theme button's icon is the theme on the page, sun or moon, and its name is "Theme".
13. The name button is marked current when the page is one of its menu's.
14. The black rectangle is 1.23:1 against the bar by day, so the red line, the weight, and `aria-current` carry the
    mark too.
15. Geoff ruled in a cross-fade when the theme changes (visual identity spec, revision 1.4). No code ships it. The
    ruling stays, the building is filed to the backlog, and the theme changes at once until then.
16. The header is two tasks. The first gives the bar its phone form at every width, and the second sets the wide row.
17. The browser leg runs before the header tasks, so each of them is checked in three engines.
18. New words go in `web/src/lib/copy/memberstate.ts`, which no queue task edits: Account, Run the server, Theme, Light,
    Dark, Match device.
19. The reduced-motion switch sets 0 s in place of 0.01 ms. Nothing listens for `transitionend`.
20. The bar's other places keep master's 78 percent ink. (Called while building `one-row-header`, 2026-12-28, after the
    approval.) The task says 70, and its claim 5 forbids text fainter than master's.

## Backlog sweep

Scoped by hand to these files. `check-backlog --due` prints `BACKLOG.md:1387: #221 carries no date`. Approving this
spec approves these verdicts, and the closeout makes the edits.

| Item | Verdict |
| --- | --- |
| #443, #470 | fold: `rendered-split`; close |
| #465, #439, #306, #438 | fold: `interaction-tokens`; close |
| #468 | fold: `theme-menu`; closes |
| #275 | fold the carets: `interaction-tokens`; reword to arrow-square-out |
| #363 | reword: its rule moves to `lib/styles/buttons.css` |
| #440 | keep: goes with the queue's web tasks |
| #441, #417, #413, #412, #316, #278, #57 | keep: none is needed here |
| new | Add music: error borders on `AlbumNames`, `SourceFields`, and `NoMatch` |
| new | Add music: one home for five thin progress bars, and a token for `Picker`'s brighten |
| new | Add music: 12 of the app's 25 `opacity-80` sites, by the muted-ink rule |
| new | Add music: move `ReadyList` to `PopoverMenu`, then delete `Menu.svelte` and `THEME_TOGGLE_LABEL` |
| new | Build the theme cross-fade Geoff ruled in, on the bar and other chrome only, as W5.10 scopes it |
| new | Redraw `fe-queue-parts` and `queue-header` in the queue's parked web tasks: they assert the old header, its Menu and Admin buttons, and one `components.css` |

## Proposed records

`research` "Proposed records" holds the text. Approval accepts them, and each task's first commit writes its record.

| Record, task | Choice |
| --- | --- |
| 0098, `theme-menu` | Header menus open through the popover API and place themselves by CSS |
| 0099, `interaction-gate` | Hover, press, focus, and motion follow one grammar, held by tokens and a gate |

## Tasks

| Task | Tier | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
| `rendered-split` | ask | none | none | 75 | web-auth-security, svelte | Opus |
| `css-files` | ask | `rendered-split` | none | 60 | svelte, daisyui-a11y | Opus |
| `interaction-tokens` | ask | `css-files` | none | 85 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `interaction-gate` | show | `interaction-tokens` | none | 45 | svelte | Opus |
| `daisyui-parts` | show | `interaction-tokens` | `interaction-gate` | 45 | svelte, daisyui-a11y, visual-verifier | Opus |
| `theme-menu` | ask | `interaction-tokens` | `daisyui-parts` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `browser-engines` | ask | `theme-menu` | none | 60 | web-auth-security | Opus |
| `name-menu` | ask | `theme-menu` | `browser-engines` | 85 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |
| `one-row-header` | ask | `name-menu` | none | 65 | web-auth-security, svelte, daisyui-a11y, visual-verifier | Opus |

The nine tasks plan 610 minutes, all in series.

`standards:diff-reviewer` reads every task. Web work loads `svelte-conventions`, `ts-conventions`,
`frontend-design:frontend-design`, `standards:daisyui`, `standards:design-refinement`, and `writing-voice`, and
`standards:daisyui-a11y-reviewer` reviews it. Every brief names the visual identity spec and `mockup`. UI words follow
Microsoft's style and never introduce, tour, reassure, or sell. The only outside input is a member's display name,
which an admin types: it is untrusted, and Svelte renders it as text.

A task that adds a rendered row adds its id to the Go manifest. A row signs in with fixture members. Every task that
changes a look reads Add music's captures at 390 and 1440, day and night, beside master's. `B` is
`$(git merge-base origin/master HEAD)`. `## Proofs` holds each mutation and the failure it caused.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The full gate passes on the head | `bash scripts/gate.sh --merge` | not run | `gate exit: 0` |
| The ledgers and the evidence are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude docs/research` | nothing | nothing |
| Add music is untouched | `git diff --name-only "$B" -- web/src/lib/upload web/src/routes/upload web/src/lib/copy/upload.ts web/src/lib/copy/deck.ts web/scripts/rendered/upload.ts web/scripts/rendered/fixtures cmd/dubplate-server/rendered_upload_test.go` | nothing | nothing |
| One unlayered rule, as now | `(cd web && node scripts/gates/unlayered-count.ts)` | `passed, 1 unlayered rule(s)` | `passed, 1 unlayered rule(s)` |

### Task 1: `rendered-split`

Name: rendered-split
Tier: ask
Files: `Makefile`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/rendered_admin_playback_test.go`, `cmd/dubplate-server/rendered_apppass_test.go`, `cmd/dubplate-server/rendered_share_test.go`, `web/scripts/rendered/run.ts`, `web/scripts/rendered/test-events.ts`, `web/scripts/rendered/playlists.ts`
Parent: none

`TestRenderedCaptures` takes the capture matrix and `component/input-height`, which is measured during it.
`TestRendered` keeps every other row, upload's included. Each starts its own server and keeps its own budget check,
spend check, and 19-minute limit. `run.ts` reads the half to run from `DUBPLATE_RENDERED_PART`. `make web-rendered` runs
the two in turn, and `test-events.ts` takes the test's name as an argument, so a half that never ran still fails.
`check.yml` needs no edit. The Playlists row waits for its covers with `imagesLoaded` (#470), and the `Makefile`
comment stops saying "(16m)".

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | There are two tests | `go test -tags rendered -list '^TestRendered(Captures)?$' ./cmd/dubplate-server/` | `TestRendered` | `TestRendered` and `TestRenderedCaptures` |
| 2 | No row is lost | the count of rows each test reports, from `make web-rendered`'s events | 1,082 in one test | two counts that add to 1,082, listed in the pull request with any row master has added since |
| 3 | Both halves have room in CI | the "rate budget" line and the time of each test in the `suite-gate` log | 283 sign-ins, 1,031 s | each at most 200 sign-ins and 855 s, which is 75 percent of the limit |
| 4 | The stale limit is gone | `grep -c '16m' Makefile` | `1` | `0` |
| 5 | The checks can fail | `## Proofs` | no pull request | a run with the captures half skipped fails `test-events.ts`; a manifest row dropped from either half fails that half |

### Task 2: `css-files`

Name: css-files
Tier: ask
Files: `web/src/lib/styles/*.css`, `web/src/app.css`, `web/src/lib/themes/dubplate.css`, `web/scripts/gates/g1.ts`, `web/scripts/gates/g9.ts`, `web/scripts/gates/list-numerals.ts`, `web/scripts/gates/single-home.ts`, `web/scripts/gates/unlayered-count.ts`, `web/scripts/rendered/run.ts`, `web/scripts/rendered/rows.ts`, `docs/specs/2026-09-12-web-surface-standard.md`
Parent: rendered-split

This is a pure move. `components.css` becomes the nine files of call 3, imported in that order, each opening with one
sentence on what it holds. `daisyui-overrides.css` keeps only the reduced-motion switch. The gates and comments that
name `components.css` follow, and the five "5.8.1" citations are measured again on 5.8.3.

The web surface standard gains one short clause, W5.24, the CSS standard:

1. Theme values live in `lib/themes`. Changes to daisyUI and dubplate's shared classes live in `lib/styles`, in the
   file for their part. A rule one component uses stays in its `<style>`.
2. Use the daisyUI component, then its CSS variables, then a shared class, then new CSS.
3. Shared rules sit in `@layer utilities` inside `:where()`, where they already beat daisyUI's sublayers. Only the
   reduced-motion switch is unlayered, and `unlayered-count` pins it.
4. A value used twice is a token. No id, `:not(#_)`, or doubled class raises a rule's weight.
5. A task that replaces a rule deletes it.

W5.8, W5.18, and W5.22 are corrected to match rule 3.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The old file is gone | `ls web/src/lib/styles/`; `git grep -c 'components\.css' -- web` | `components.css`, `daisyui-overrides.css`; 9 lines in 8 files | the nine files and `daisyui-overrides.css`; nothing |
| 2 | Nothing visible changed | `research`'s `order.mjs` and `order2.mjs` on the sheets built from `B` and from the head | on the prototype: `declarations 3558 3558 lost 0 added 0`, 22 pairs | `lost 0 added 0`, and each remaining pair listed with why no element has both |
| 3 | The comparison can fail | the same, with one declaration changed | the prototype named the changed rule | the changed rule's name in `## Proofs` |
| 4 | Stale versions are gone | `git grep -c '5\.8\.1' -- web/src web/scripts` | 5 lines | nothing |
| 5 | The standard says what ships | `grep -c 'W5.24' docs/specs/2026-09-12-web-surface-standard.md`; `grep -c 'unlayered by necessity' docs/specs/2026-09-12-web-surface-standard.md` | `0`; `2` | `1` or more; `0` |

### Task 3: `interaction-tokens`

Name: interaction-tokens
Tier: ask
Files: `web/src/lib/themes/interaction.css`, `web/src/app.css`, `web/src/lib/styles/*.css`, `web/src/lib/icons.ts`, `web/src/lib/components/*.svelte`, `web/src/routes/albums/*.svelte`, `web/src/routes/playlists/*.svelte`, `web/scripts/gates/g9.ts`, `web/scripts/rendered/run.ts`, `web/scripts/rendered/*.ts`, `cmd/dubplate-server/rendered_test.go`, `docs/specs/2026-09-24-visual-identity-design.md`, `docs/specs/2026-09-12-web-surface-standard.md`
Parent: css-files

"The interaction rules" become true, except inside the header menus. `interaction.css` holds the tokens in `research`
"The tokens", less `--color-bar-current`, which arrives with its user. `g9` measures ink on the tile token. Every
finding in `research` "What breaks the grammar today" is fixed except `Picker.svelte`'s. Flat buttons stop moving. The
three carets swap icons (#275), so the grammar needs no turning exception. The reduced-motion switch sets 0 s for
durations and delays.

`component/interaction/<kind>/<theme>` rows in a new `web/scripts/rendered/interaction.ts` read hover, press, and focus
on a raised button, a flat button, a link, a choice, a tab, a select, and a text field, in both themes. The visual
identity spec's Interaction, Motion, and State recipes rows give way to the two tables, and W9.2 and W9.3 name the two
lengths.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each kind follows the table | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRendered$' -v` | no `component/interaction` row | `--- PASS` for each kind, day and night, with literal lengths and measured colors |
| 2 | Tokens pass the theme gates | `(cd web && node scripts/gates/g1.ts && node scripts/gates/g2.ts && node scripts/gates/g9.ts)` | three `passed` | three `passed`, and `g9` lists the tile pair |
| 3 | Nothing starts under reduced motion | the same run, `component/reduced-motion/resize` | no such row; a probe counted 3 | `--- PASS`: three resizes start no transition |
| 4 | No caret turns | `git grep -c 'rotate-180' -- web/src` | 3 lines | nothing |
| 5 | The rules are written once | `grep -c 'only other motion' docs/specs/2026-09-24-visual-identity-design.md`; `grep -c '150 to 250' docs/specs/2026-09-12-web-surface-standard.md` | `1`; `1` | `0`; `0`, and the theme cross-fade is still named |
| 6 | The rows can fail | `## Proofs` | no pull request | `flat-button-moves`, `tint-at-12`, `hover-outside-media`, `delay-kept`, each failing its row |

### Task 4: `interaction-gate`

Name: interaction-gate
Tier: show
Files: `web/scripts/gates/interaction.ts`, `web/scripts/gates/single-home.ts`, `docs/decisions/0099-*.md`, `docs/specs/2026-09-12-web-surface-standard.md`
Parent: interaction-tokens

Record 0099 first. `interaction.ts` walks every stylesheet and `<style>` block in `web/src`, and every class list. It
fails on an authored duration, delay, or easing, on a hover or press fill that isn't a token, and on a hover outside
`(hover: hover)`. It reads fills only in hover and press rules, so the 10, 30, and 66 percent mixes pass. Its own cases
run first, as single-home's do. W9.3 names it.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The app passes | `(cd web && node scripts/gates/single-home.ts)` | `single-home: passed, 11 rows over 126 files` | `passed`, with the interaction check's own count of declarations read, above 500 |
| 2 | Two files are excused | the excuse list in `interaction.ts` | no file | `daisyui-overrides.css` and `Picker.svelte`, each with its reason |
| 3 | It can fail | `## Proofs` | no pull request | one plant at a time, each named with its file and line: `transition-duration: 180ms` in a stylesheet, the same in a `<style>` block, `duration-150` in markup, a literal `cubic-bezier`, `hover:bg-base-200`, and a `:hover` outside the media query |
| 4 | The record is the one approved | `bash scripts/check-records.sh` | `94 records checked, 0 problems.` | `0 problems.`, and 0099 is `research`'s text word for word |

### Task 5: `daisyui-parts`

Name: daisyui-parts
Tier: show
Files: `web/src/routes/albums/ViewTabs.svelte`, `web/src/lib/components/DataTable.svelte`, `web/src/lib/styles/*.css`, `web/scripts/rendered/albums-admin.ts`, `web/scripts/rendered/interaction.ts`, `docs/specs/2026-09-24-visual-identity-design.md`
Parent: interaction-tokens
Hold: interaction-gate

`ViewTabs` uses `tabs tabs-border` with `tab`, and `.page-tabs` goes. The retune in `places.css` sets the unchosen ink
to the muted token, since daisyUI's is about 50 percent; runs the bar the tab's whole width; and moves the focus ring to
the shared offset. `.table-frame` moves from `DataTable` to `rows.css`. The visual identity spec's Tabs bullet names
`tabs-border`. No row id is new, and a new one would make this task Ask.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The hand-built tabs are gone | `git grep -c 'page-tabs' -- web/src` | 4 lines in 2 files | nothing |
| 2 | Tabs work as before | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedAlbumsAdmin$' -v` | passes in CI | `--- PASS`, `albums-admin/tabs` included |
| 3 | The frame is shared | `git grep -n 'table-frame' -- web/src` | `DataTable.svelte:38` and `:55` | its use in `DataTable.svelte` and its rule in `rows.css` |
| 4 | It looks right | captures of Your albums as an admin and of App passwords, 390 and 1440, day and night | the shipped pages | read beside master's; every difference is in the retune list above |

### Task 6: `theme-menu`

Name: theme-menu
Tier: ask
Files: `docs/decisions/0098-*.md`, `web/src/lib/components/PopoverMenu.svelte`, `web/src/lib/components/SiteHeader.svelte`, `web/src/lib/theme.svelte.ts`, `web/src/lib/icons.ts`, `web/src/lib/copy/memberstate.ts`, `web/src/lib/styles/*.css`, `web/scripts/rendered/*.ts`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/rendered_header_test.go`, `docs/specs/2026-09-24-visual-identity-design.md`, `docs/specs/2026-09-12-web-surface-standard.md`
Parent: interaction-tokens
Hold: daisyui-parts

Record 0098 first. `PopoverMenu` is a `popovertarget` button and a `popover` panel with `dropdown dropdown-end menu`.
Its `toggle` listener focuses the current item, or the first. Arrow keys, Home, and End move, and wrap at the ends. A
`focusout` handler closes it, ignoring the button and a window that lost focus. Script never writes `aria-expanded`. A
prop picks the kind: a list of links, or a `role="menu"` of `menuitemradio` items whose button has
`aria-haspopup="menu"`.

The theme menu replaces the `swap`. Its items are Light, Dark, and Match device, with `aria-checked` on the one in force
and a check mark beside it. Choosing one stamps the page, writes the cookie, closes the menu, and returns focus. Match
device writes `system` and never clears the cookie, because a missing cookie falls back to `DUBPLATE_THEME_PALETTE`. It
also puts back both `theme-color` metas with their media queries, reading each color from its palette. The choice in
force comes from the page's stamp, so a member with no saved choice sees the server's. Sign-in pages show no icon.

The visual identity spec's theme paragraph, W5.10's "never a tri-state control", and W5.12 and W5.13 change to match.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The menu works by keyboard and pointer | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedHeader$' -v` | no `site-header/theme-menu` row | `--- PASS`: focus lands on the checked item; arrows, Home, and End move; Escape and choosing return focus; tabbing out and an outside click close it; the accessibility tree reads expanded, then collapsed |
| 2 | Each choice lasts | the same with `'^TestRendered$'`, rows `header/theme/{light,dark,device}` | no such rows | `--- PASS`: the cookie holds `label`, `label-night`, and `system`; after a reload the page and the checked item agree; under Match device the page follows a change of the device's scheme |
| 3 | The metas come back | the same run, `head/theme-color/device-after-dark` | no such row | `--- PASS`: one meta after Dark, then two after Match device, equal to a first visit's |
| 4 | Script leaves `aria-expanded` alone | `grep -c 'aria-expanded=' web/src/lib/components/PopoverMenu.svelte` | no such file | `0` |
| 5 | The old switch is gone | `git grep -nE 'swap\|nav_dark' -- web/src/lib/components/SiteHeader.svelte web/src/lib/styles web/src/lib/copy/memberstate.ts` | the switch and its rules | nothing |
| 6 | The rows can fail | `## Proofs` | no pull request | `cookie-cleared`, `metas-not-restored`, `no-focus-in`, `focusout-removed`, each failing its row |

### Task 7: `browser-engines`

Name: browser-engines
Tier: ask
Files: `.github/workflows/check.yml`, `Makefile`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/rendered_engines_test.go`, `web/scripts/rendered/run.ts`, `web/scripts/rendered/*.ts`
Parent: theme-menu

`check.yml` gains a third matrix leg, `engines`. It installs Firefox and WebKit, builds the bundle, and runs
`make test-engines`: `TestRenderedEngines`, once for each engine. That test runs the `component/interaction` rows and
the theme menu's. The header tasks add theirs. The leg gates a merge as the race leg does, and `check.sh` doesn't run
it.

The fixture serves TLS here, with its own certificate and `ignoreHTTPSErrors`, because WebKit drops `Secure` cookies
over plain http. Rows that read `aria-expanded` from Chromium's accessibility tree read `:popover-open` instead.

On Fedora, `DUBPLATE_RENDERED_WS` points the script at Playwright's own server in the podman image, bound to 127.0.0.1.
The server takes no password, so it never binds wider. The `Makefile` comment above `test-engines` holds the two commands.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The leg runs both engines | `gh pr checks <n>`, and the log of `suite-engines` | `suite-gate` and `suite-race` only | `suite-engines` passes; its log names a Firefox and a WebKit version and at least 15 rows for each |
| 2 | The gate didn't grow | `grep -c 'engines' scripts/check.sh` | `0` | `0` |
| 3 | It fits | the job's time | not timed | under 60 of its 75 minutes |
| 4 | It can fail | `## Proofs` | no pull request | with the `focusout` handler removed both engines fail; with no engine installed the test fails and never skips |

### Task 8: `name-menu`

Name: name-menu
Tier: ask
Wait: the new name menu.
Files: `web/src/lib/components/SiteHeader.svelte`, `web/src/lib/components/PopoverMenu.svelte`, `web/src/lib/api/me.svelte.ts`, `web/src/lib/copy/memberstate.ts`, `web/src/lib/styles/*.css`, `web/scripts/rendered/*.ts`, `cmd/dubplate-server/rendered*_test.go`, `docs/specs/2026-09-24-visual-identity-design.md`
Parent: theme-menu
Hold: browser-engines

The bar's first row is the mark, the theme icon, and the member's name. Its second is Add music, Your albums, and
Playlists, at every width. The Menu, Admin, and Sign out buttons go. The name opens a list of links: App passwords, then
"Run the server" over the admin pages for an admin, then Sign out. `aria-current="page"` marks the page you are on, and
daisyUI's own style for it paints it. Sign out keeps the menu open until the answer, as now.

`me.svelte.ts` reads `display_name`. Until it arrives, and when it fails, the button says "Account" and the menu holds
App passwords and Sign out. A long name is cut on screen and whole for a screen reader. The button's caret follows
`:popover-open`, since no `aria-expanded` is there to style by.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each member gets their menu | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRenderedHeader$' -v` | no `site-header/name-menu` row | `--- PASS`: an admin's items and a member's, in order; no `role="menu"`; the current page marked; the keys of `theme-menu`'s first item |
| 2 | A failed read still signs out | the same run, `site-header/{failed-read,refused-read,overtaken-read}` | passes on the old header | `--- PASS`: "Account", App passwords, Sign out, and no admin link |
| 3 | It fits a phone | the same run, `site-header/name-width` at 320 and 390, with a 200-byte name | no such row | `--- PASS`: no sideways scroll, every target at least 44px, the whole name in the accessible name |
| 4 | Dead words and code are gone | `git grep -nE 'nav_menu\|nav_admin' -- web` | the old labels and rows | nothing |
| 5 | The rows can fail | `## Proofs` | no pull request | `admin-links-for-all`, `account-hides-sign-out`, `name-not-cut`, each failing its row |

### Task 9: `one-row-header`

Name: one-row-header
Tier: ask
Wait: the one-row header.
Files: `web/src/lib/components/SiteHeader.svelte`, `web/src/lib/themes/interaction.css`, `web/src/lib/styles/*.css`, `web/scripts/gates/g9.ts`, `web/scripts/rendered/*.ts`, `cmd/dubplate-server/rendered*_test.go`, `docs/specs/2026-09-24-visual-identity-design.md`, `docs/specs/2026-09-12-web-surface-standard.md`
Parent: name-menu

From 60rem the three places sit between the mark and the theme icon. The current place gets the black rectangle,
`--color-bar-current`, with the 5px red line along its foot and bold weight. In forced colors it gets an outline. The
rest are 70 percent ink; they underline and tint on hover. The bar's focus ring is `--color-neutral-content`, and the
halo goes. Inside the menus the page's ring stays. `g9` measures the bar's new pairs. The visual identity spec's header
paragraphs and W9.1 change to match.

`mockup` has no scene for this bar, because its own holds libraries. So the pull request names captures for Geoff at 390
and 1440, day and night, with a menu open and closed.

This task closes the spec. It reads "Every part and its daisyUI component" against the code and corrects any row that
isn't true, and it confirms that both living references describe the header that ships.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One row when wide, two when not | `go test -tags rendered ./cmd/dubplate-server/ -run '^TestRendered$' -v`, row `header/structure` | passes on the two-row bar | `--- PASS`: one row at 960 and 1440, two at 390, 768, and 959; three places in the same order in each |
| 2 | The current place is marked four ways | the same run, `header/places` | no such row | `--- PASS`, day and night: the black fill, the red line, the weight, and `aria-current`; an outline under forced colors |
| 3 | The ring shows on the bar | the same run, `header/focus` | no such row | `--- PASS`: the light ring on each control, at least 3:1; no `box-shadow` halo |
| 4 | Three engines agree | `gh pr checks <n>` | no header rows in `suite-engines` | `suite-engines` passes with the name menu's, `header/places`, and `header/focus` |
| 5 | It reads well on a phone and at night | the captures above, and Add music's | the shipped header | read in the main loop and by `standards:visual-verifier`; no text or control is smaller or fainter than master's |
| 6 | The rows can fail | `## Proofs` | no pull request | `no-red-line`, `halo-kept`, `breakpoint-at-48rem`, each failing its row |

## Launching the chain

The STATUS launch prompt, once Geoff approves:

`Start the chain for docs/specs/2026-12-25-shared-look.md by building-from-specs "Chains" with a usage ceiling of 85 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-25-shared-look.md, by building-from-specs "Chains".`

## Steps for Geoff's session

- Merge `rendered-split` when it is ready, ahead of the queue's `ask-mail`.
- If the chain will still be running on 2026-12-30, renew the workstation's sign-in first with `claude auth login`. It
  ends at 05:41 UTC on 2026-12-31.
