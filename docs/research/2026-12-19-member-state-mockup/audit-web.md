# Web front-end coherence audit

Read-only audit of `web/src` at `c82f5332` (2026-12-19), for the spec that adds a playlist's
collaborators page and an album's note page. Paths are relative to `web/src/` unless they start
with `web/` or `docs/`. Line numbers come from a per-file `grep -n` on that commit.

The bar is `.claude/rules/web.md`, the visual identity spec (VI,
`docs/specs/2026-09-24-visual-identity-design.md`), the composition sheet
(`docs/research/2026-12-09-uploader-mockup/COMPOSITION.md`), and the cairn exemplar
(`~/Projects/cairn-cms/src/lib/admin-toolkit/`). Record 0049 binds every task below: nothing is
exported ahead of a production caller. Each shared piece therefore lands with the callers that
exist today, and the new pages become its next callers.

## The test for "changes no behavior"

A consolidation task leaves the DOM's roles, names, ids the rendered leg selects, and every
computed style identical in both palettes, at 390px, at 1024px, and above 1440px, where the root
font scales. A finding that fails that test is listed under "Changes what a member sees" and is
not a consolidation task. The rendered leg pins these selectors, so a task must keep them:
`#outcome` (57 uses), `#member-list`, `#settings-editable`, `#app-password-list`,
`#admin-app-password-list`, `#upload-refused`, the `.sleeve`, `.blank`, `.hole`, `.record`, and
`.jacket` classes (`share.ts:65-67`, `upload.ts:1789`, `pictures.ts:596`), and each dialog by role
`alertdialog` and its question as the name (`admin-playback.ts:263`, `app-passwords.ts:192`).

## 1. Interface coherence

### Page shell

Eight files write the same `<main id="main" tabindex="-1" class="content-measure flow py-8">` and a
`display page-title text-4xl` `h1`: `lib/components/AdminPage.svelte:65`,
`lib/setup/SetupPage.svelte:194`, `routes/set-up/+page.svelte:38`, `routes/login/+page.svelte:109`,
`routes/login/link/+page.svelte:102`, `routes/upload/+page.svelte:337`, `routes/+error.svelte:24`,
and `routes/listen/+page.svelte:145`.

`SetupPage.svelte:173-222` copies `AdminPage`'s five status branches and its focus-on-status
effect (`SetupPage.svelte:107-114` against `AdminPage.svelte:49-56`), only because `AdminPage` has
no slot before its `h1` (#280). The not-found state is drawn three times: `AdminPage.svelte:70`,
`routes/set-up/+page.svelte:38-41`, and `routes/+error.svelte:24-28`.

`AdminPage` is also misnamed. It already serves a member page (`routes/app-passwords/+page.svelte:144`),
and both new pages are member pages.

The one form is a `PageShell` that owns the head title, the optional `SiteHeader`, `main`, the
`h1` with the W7.16 focus rule, an optional `before` snippet rendered ahead of the `h1` (the back
link, or the login and share pages' mark and wordmark), and the status states. This is cairn's
`PageHeader` idiom of data plus snippets.

### Back link

Only `SetupPage.svelte:196-209` has one, a `nav` holding a hand-drawn caret SVG. Both new pages
need one: the collaborators page goes back to its playlist, and the note page to its album. The one
form is a `BackLink` component in `lib/components`.

### Alert

`Alert.svelte` takes only `status`, `warning`, and `error` tones and a bare child. Six call sites
hand-roll the titled alert instead:

| Call site | What it hand-rolls |
| --- | --- |
| `routes/upload/+page.svelte:346` | the titled error alert |
| `routes/upload/WrongFiles.svelte:38` | the titled error alert |
| `routes/upload/YourUploads.svelte:127` | the titled warning alert |
| `lib/setup/SetupPage.svelte:173-188` | a snippet that overrides `.alert`'s grid with `grid-flow-row grid-cols-1`, which fights the component's layout model; VI "Component layer" says to use one content wrapper |
| `lib/setup/SetupPage.svelte:251` | the step warning |
| `routes/covers-and-photos/+page.svelte:131` | the success line (#274) |

Five of the six share one shape: a tinted alert, then one `div`, then a `font-semibold`
`text-ink-<tone>` title line, then the body. The one form is `Alert` with `tone` (adding
`success`), an optional `title`, an optional `role`, an `id`, the body as `children`, and an
optional `actions` snippet, all inside the one content wrapper VI asks for.

`app-passwords/+page.svelte:214-216` renders its write notice through a bare `Alert`, while every
other page uses `WriteNotice`. `WriteNotice` should take a plain `Feedback` as well as a `Notice`.

### Confirm

Three near-identical modal `alertdialog`s exist: `lib/components/ConfirmDialog.svelte:41`,
`routes/app-passwords/RemoveDialog.svelte:38`, and `routes/app-passwords/admin/RemoveDialog.svelte:38`.
Each pairs with the same `pending`, `opener`, `askTo*`, and `onConfirmClose` code in its page
(`members/+page.svelte:100-102,165-173`, `app-passwords/+page.svelte:71-73,105-114`, and
`app-passwords/admin/+page.svelte:82-96`).

The shared `ConfirmDialog` is typed to members (`MemberChange`, `ConfirmDialog.svelte:10-12`), so
it sits in `lib/components` but only one page can use it. The one form is a generic
`ConfirmDialog` that takes `question: string | null` (open while set) and `confirmLabel`, names
itself through `$props.id()`, and returns focus to the opener itself. The rendered leg finds dialogs
by role and name, so the id change is safe.

### List of rows

The daisyUI `list` component is the one form, and the composition sheet asks for it ("Each order
list is a `list` of `list-row`s"). The pages build their lists three ways:

| Form | Where |
| --- | --- |
| `ul.list[role=list] > li.list-row` | `members/+page.svelte:205`, `server-settings/+page.svelte:195,261` |
| `ul.list.bg-base-100` with no `role` | `app-passwords/+page.svelte:162`, `covers-and-photos/+page.svelte:141` |
| A divided `ul` (`divide-y border-y`) | `upload/ReadyList.svelte:120`, `rows/Earlier.svelte:26`, `rows/Refused.svelte:60`, `covers-and-photos/+page.svelte:196`, `SetupPage.svelte:238` |
| Both at once (`list divide-y`) | `upload/YourUploads.svelte:139` |

Row names are `font-medium` on the admin pages (`members:210`, `app-passwords:167`) and
`font-semibold` in intake and covers (`covers:147`, `ReadyList:125`). The composition sheet asks
for semibold. Moving a divided `ul` onto `list` adds the printed frame, which is a visible change
and needs the ruling #278 asks for.

### Settings row and form field

There are two field shapes.

- Intake shape: `div.flex.flex-col.gap-1 > label.font-semibold + .input + p` (the error in
  `text-sm font-semibold text-ink-error`, the hint in `text-sm opacity-80`). It appears in
  `upload/AlbumNames.svelte:28-43`, `rows/NoMatch.svelte:115-130`,
  `upload/SourceFields.svelte:38-58`, and `SetupPage.svelte:275-297`.
- Admin shape: `div.fieldset > label.label + .input + p.text-sm` (the hint at full ink). It
  appears in `members:249-310`, `app-passwords:190-210`, `app-passwords/admin:202-229`,
  `listening-volume:144-164`, and `login:128-151`.

The intake shape is the one Geoff holds up as the bar, and it is the composition sheet's shape
(the hint at one muted ink). Its four callers already render the same markup, so a `Field`
component extracted from them is a consolidation. Moving the admin pages onto it is visible.

Every field also carries its own `aria-describedby` assembly (`members:114-117`,
`server-settings:171-174`, `app-passwords/admin:216`, `app-passwords:204`). The autofill opt-out
attributes differ too: two of them on four fields, five on the setup fields
(`SetupPage.svelte:285-289`). Unifying them changes what password managers do, so it is not
behavior-free.

### Related-page links and touch-sized links

`<p><a class="link link-primary inline-flex min-h-11 items-center">` appears at `members:199`,
`app-passwords/admin:149`, and `listening-volume:97`. The `inline-flex min-h-11 items-center`
stack appears 7 times in all. The one form is a `link-target` recipe utility in `components.css`.

### Empty state

There are three spellings: a plain `p` (`members:201-203`, `app-passwords:160`,
`listening-volume:102`), the empty library's photo and line (`upload:385-389`), and nothing at all
for an empty settings list. A new page with no collaborators needs one form. Cairn's `EmptyState`
is the model. It does not belong ahead of a caller, so it should land with the first new page that
renders one, using the plain line the admin pages already show.

### Section rhythm

Sections set their own top margin and flow space: `mt-10` at `covers:139,193` and
`SetupPage:235,261`, and `mt-8` at `YourUploads:121`. That is 2.5rem in one place, 2rem in another,
and `flow`'s 1.5rem everywhere else, against the composition sheet's 2rem. Unifying the values is
visible.

## 2. CSS and token hygiene

**The printed frame (#316).** The 3px card shadow is written as a literal in six scoped `<style>`
blocks: `Thumb.svelte:37`, `Picker.svelte:330`, `app-passwords/admin/+page.svelte:244`,
`listening-volume/+page.svelte:176`, `listen/Cover.svelte:67`, and `rows/Sleeve.svelte:68`. It is
also written once in `components.css:297-302`. The two table pages also copy a `wide-region` rule
with different numbers (`admin:249-255` at 60rem, `volume:181-187` at 48rem). The one form is a
`printed` utility in `components.css` that the `.card, .alert, .list` rule shares.

The covers and thumbnails border in `--color-base-content`, while the tables border in
`--keyline-base`. The two match by day and differ at night. #316's switch of the covers to
`--keyline-base` is a visible night change, so it is a second step.

**Arbitrary values that stand in for the scale.**

- `[--flow-space:…]` appears 27 times with five values (.25, .5, .75, 1rem). The composition
  sheet names three roles: heading to content (.75rem), parts in a row (.5rem), and tight (.25rem).
- `[text-wrap:pretty]` appears 15 times and `text-pretty` twice. On a `p` the arbitrary class is
  dead, because `components.css:697-699` already sets it.
- `text-[13px]` with `font-mono` appears in `CopyField.svelte:51` and `PasswordField.svelte:55`.
  It equals `mono-data`; `tabular-nums` has no effect on a monospace face.
- `server-settings/+page.svelte:217` writes `toggle-error [--input-color:var(--color-error)]`
  because `components.css:581-594` leaves `.toggle-error` out of the state-border rule.
- `upload/ReadyList.svelte:153` writes `border-[var(--keyline-base)]` on the dropdown menu.

**A fourth mono recipe.** `font-mono text-xs` (12px, no caps) appears at
`server-settings:200,266`, `app-passwords/admin:182-184`, `listening-volume:128-129`, and
`members:213`. VI allows three mono sizes, each with a utility. Moving these onto `mono-data`
(13px) is visible.

**Hand-drawn icons (#275).** Nine inline SVGs sit outside `Icon.svelte`: `Earlier.svelte:22`,
`UploadRow.svelte:133`, `Picker.svelte:243,256`, `covers-and-photos/+page.svelte:117,215`,
`NoMatch.svelte:166`, `ExternalLink.svelte:21`, and `SetupPage.svelte:198`. VI asks for Phosphor
bold, and swapping the glyphs changes their shapes.

**Dead CSS.** `components.css:701-703` (`section > h2 + *` at .25rem) is overridden wherever a
section also takes `flow` with a `--flow-space`. That is every such section today, so confirm by
computed style before deleting it. No other dead rule was found.

## 3. Code-level coherence

**One page-status machine, five copies.** The `forbidden` to `refused`, `unauthenticated` to
`signedOut`, else `unreachable` mapping is written at `admin/admin-list.svelte.ts:84`,
`app-passwords/app-passwords.svelte.ts:78`, `covers-and-photos/sources.svelte.ts:153`, and
`setup/setup.svelte.ts:61,96`. Each new page's controller would make a sixth. The one form is an
exported `pageStatusOf(failure)` in `admin-list.svelte.ts`, which all four modules call.

**The base root, derived five times (#315, #260).** It is derived at `api/request.ts:21`,
`api/pictures.ts:80` (without the hash-routing guard), `api/share.ts:21`, `api/submissions.ts:75`
and `:396`, and `routes/app-passwords/+page.svelte:57`. The one form is `serverURL(path)` exported
from `request.ts`. Separately, `submissions.ts:157-187` keeps its own `fetch` because `post()`
drops `error.rejects` (#260).

**The sleeve, drawn twice.** `upload/rows/Sleeve.svelte` and `routes/listen/Cover.svelte` share the
jacket, the record geometry, and the class names the rendered leg pins. They differ in size, the
stage slide, the grain (`Cover:71-79`), and the die-cut face: an inset ring at `Sleeve:77-89` and
`Thumb:39-51`, against a radial label at `Cover:94-105`. The one form is one `Sleeve` in
`lib/components` with `size`, an optional `stage`, and a `grain` prop. Unifying the die-cut face
or adding grain to the upload sleeve is visible.

**The copy press, twice.** `setup/CopyField.svelte:20-44` and
`routes/app-passwords/PasswordField.svelte:23-49` repeat the press counter, the timer effect, and
the clipboard fallback. The one form is a `createCopyPress()` rune module. `COPY_VALUE` lives in
`copy/setup.ts:54` but is used by the app-passwords page, so it belongs in `deck.ts`.

**Misplaced shared parts.** `ExternalLink` and `CopyField` live in `lib/setup/` but serve
`lib/upload/rows/NoMatch.svelte`, and the covers page copies `ExternalLink`'s markup at
`covers-and-photos/+page.svelte:214-226` (#281). The member-typed `ConfirmDialog` lives in
`lib/components`. `lib/components` has no barrel. Cairn's `admin-toolkit/index.ts` is the model, but
a barrel is optional.

**Two owners of one piece of state (#314).** `upload/RowPictures.svelte:122-129` is an `$effect`
that writes `row.art`, which the store also writes (`store.svelte.ts:317`). The one form is a
value the store derives from the row's pictures, which `UploadRow` reads.

**A test-only seam.** `SetupPage.svelte:81-86` mirrors its heading into a `$bindable` prop through
an `$effect`. The comment says why: `TestRoutes_EveryPageHasAUniqueTitle`
(`cmd/dubplate-server/web_test.go:1355-1395`) reads the `<title>` from the route's own source, so
the route had to own `<svelte:head>`. That is state mirrored by an effect to satisfy a source-grep
test. It goes away when the set-up route renders the shell and the test's regex learns the shell's
name.

**Small duplicates.** The "a refusal with no detail is a bad value" wording is written at
`server-settings:92-96`, `app-passwords/admin:133-134`, and `listening-volume:86-87`. The
numeric-setting parse is written at `app-passwords/admin:60-61` and `listening-volume:64-66`. The
two table pages repeat the region wrapper, the `thead` ink fix, and the frame (`admin:156-176`,
`volume:106-122`).

## 4. What the two new pages need that the shared layer lacks

| Need | Today | Shared form |
| --- | --- | --- |
| A shell with a back link before the `h1`, and the status states | `AdminPage` has no `before` slot; `SetupPage` copies it (#280) | `PageShell` with a `before` snippet, plus `BackLink` |
| A titled alert, and a success tone after a save | Six hand-rolled alerts (#274) | `Alert` with `title`, `success`, `role`, and `actions` |
| Confirming a collaborator's removal | Three dialogs | A generic `ConfirmDialog` |
| A labelled field with a hint and an error, including the note's text area | Four copies of the intake shape; no `textarea` anywhere in `web/src` | `Field` with the control as a snippet |
| A controller that reads, writes, and maps statuses | `createAdminList`, plus four copies of the status mapping | `createAdminList` and `pageStatusOf` |
| A list row with a name, a meta line, and actions | Three list forms | One recipe, `ul.list[role=list] > li.list-row`; the weight needs a ruling |
| An empty list line | Three spellings | Lands with the first new caller |

These are spec questions, not consolidation tasks, because they need server data:

- **A member picker.** `list_members` answers 403 to a non-admin (`internal/ops/opshttp/openapi.yaml`
  `list_members`, response `403`). A playlist owner who is not an admin cannot read the roster to
  pick a collaborator, so the spec needs a member-readable roster, or a picker by username.
- **Owner-only rows.** `SiteHeader.svelte:22-33` records that no answer the app reads on every page
  says who the caller is. The collaborators page and the note page each need the read answer to
  say whether the caller owns the playlist or added the album.
- **The note's author.** The page must get "the member who added it" from an API answer. VI's run-out
  inscription is listed as open for rung 7, so its look is a design question too.

## 5. What a gate leg can hold

One table-driven leg, `web/scripts/gates/single-home.ts`, can hold each fix once it lands. It
follows `list-numerals.ts`: comments are blanked through `g1.ts`'s `stripComments`, the leg runs
literal self-cases before the scan, and it fails on an empty scan. Each row pairs a pattern with
the one file allowed to carry it. Wire it into the repo `Makefile`'s `web` target after
`list-numerals.ts` (`Makefile:145`). Every count below was taken at `c82f5332` and fails today.

| Row | Pattern | Its one home | Today |
| --- | --- | --- | --- |
| one-alert | `alert` component class | `lib/components/Alert.svelte` | 6 outside |
| one-dialog | `role="alertdialog"` | `ConfirmDialog.svelte` | 3 |
| one-main | `<main` | the shell | 8 |
| one-base-root | `.slice(0, -` against a resolved page path | `lib/api/request.ts` | 6 |
| one-printed-shadow | `--shadow-strength-card` | `lib/styles/components.css`, `lib/themes/` | 6 outside |
| one-status-map | `code === 'forbidden'` | `admin-list.svelte.ts` (the `noteAdmin` reads in two pages stay as named exceptions) | 5 controller sites |
| scale-arbitraries | `[--flow-space:`, `[text-wrap:`, `text-[NNpx]` | none | 27, 15, 2 |
| one-icon | `<svg` | `Icon.svelte` | 9 (after #275, visible) |
| one-mono | `font-mono` in markup | `components.css` utilities | 9 (after the mono ruling, visible) |

## Consolidation tasks

Each task below changes no behavior under the test above, keeps the rendered leg green, and adds
its row to `single-home.ts` as the check that fails before and passes after. The first task
creates the leg. Tasks 1 to 6 are the shared pieces the new pages need, so they come first.

1. **Shell with a `before` slot (closes #280; medium).** Rename `AdminPage.svelte` to `PageShell.svelte`
   and add a `before` snippet, shown while the status is `ok` or `loading`. Move `BackLink.svelte`
   out of `SetupPage.svelte:196-209`, keeping its SVG for now. The set-up route builds
   `createSetup` itself and renders `<PageShell title=… list={setup} before={back}>` around
   `SetupPage`'s body. That drops `SetupPage`'s copied status branches, its focus effect, and the
   bindable heading and its `$effect`. An unknown service renders the shell's not-found state.
   Update `web_test.go:1360`'s regex to `<PageShell\s+title=`.
   - Files: `lib/components/AdminPage.svelte`, `lib/setup/SetupPage.svelte`,
     `routes/set-up/+page.svelte`, the six routes that import `AdminPage`, and
     `cmd/dubplate-server/web_test.go`.
   - Check: create `single-home.ts` with the one-main row, allowing the shell plus the five static
     routes until task 12. It fails at 3 status-shell copies, and passes at 1.
2. **Shared status mapping (small).** Export `pageStatusOf(failure)` from
   `admin/admin-list.svelte.ts`, and call it from `app-passwords.svelte.ts`, `sources.svelte.ts`,
   and `setup.svelte.ts`.
   - Check: one-status-map goes from 5 sites to 1.
3. **Alert with title, success, role, and actions (closes #274; medium).** Extend `Alert.svelte`,
   add a `success` tone to `feedback.ts`, and convert the six hand-rolled alerts listed in
   section 1. `SetupPage`'s grid-override snippet becomes the one content wrapper. Confirm parity
   with a computed-style probe on the setup sign-in alert, since its override was the one
   non-standard layout. If the probe shows a difference, split that call site out as visible. Let
   `WriteNotice` take a `Feedback`, and use it on `app-passwords/+page.svelte:214`.
   - Check: one-alert goes from 6 to 0.
4. **One confirm dialog (small).** Make `ConfirmDialog` generic, with `question`, `confirmLabel`,
   `$props.id()`, and the opener focus inside it. Delete both `RemoveDialog.svelte` files, and drop
   the pages' `opener` code.
   - Check: one-dialog goes from 3 to 1.
5. **Field (small).** Extract `lib/components/Field.svelte` from the intake shape, with the label,
   an optional marker, the hint, the error, the ids, and the control as a snippet that receives
   `describedBy`. Its callers are `AlbumNames`, `NoMatch`, `SourceFields`, and `SetupPage`, whose
   markup already matches. Before relying on it, confirm that `SetupPage`'s error `span` and its
   class order compute the same as the others' `p`; if they differ, leave it out.
   - Check: add a row for the field error line (`text-ink-error` beside an `id=…-error`) outside
     `Field` and `ChoiceGroup`. It fails at 3, and passes at 0.
6. **One base root (closes #315; small).** Export `serverURL(path)` from `request.ts`, and use it in
   `pictures.ts`, `share.ts`, `submissions.ts`, and `app-passwords/+page.svelte`.
   - Check: one-base-root goes from 6 to 1.
7. **`submissions.ts` through `post()` (closes #260; medium).** Give `refused` the parsed error body
   and `post()` an optional `signal`. `createSubmission` then maps `rejects` from the result.
   - Check: the file contains no `fetch(`. Count `fetch(` in `lib/api` outside `request.ts` and
     `share.ts` (`share.ts` keeps GET), which goes from 1 to 0.
8. **The printed frame, at today's values (#316, step 1; medium).** Add a `printed` utility (the
   2px edge and the card shadow) to `components.css`, and share it with `.card, .alert, .list`. Use
   it in `Thumb`, `Picker`, `Sleeve`, and `Cover`, keeping the base-content edge. Move the two
   tables into a `DataTable` component with a `label`, a `wide` width, and `header` and `children`
   snippets. That folds `table-frame`, `wide-region`, the focusable region, and the `thead` ink fix.
   - Check: one-printed-shadow goes from 6 to 0.
   - Not in this task: the night keyline, which is visible.
9. **One sleeve (medium).** Merge `Sleeve.svelte` and `listen/Cover.svelte` into
   `lib/components/Sleeve.svelte` with `size`, an optional `stage`, and `grain`. Keep both die-cut
   faces behind a prop until the visible ruling, and keep the pinned class names.
   - Check: `.jacket` is defined in one file, down from 2.
10. **Copy press and the misplaced parts (closes #281; small).** Add `createCopyPress()`. Move
    `ExternalLink` and `CopyField` to `lib/components`, and `COPY_VALUE` and `COPIED_VALUE` to
    `deck.ts`. The covers terms link becomes `ExternalLink`.
    - Check: `COPIED_MS` goes from 2 files to 1, and the external-link `<svg` from 2 to 1.
11. **One owner for the sleeve's art (closes #314; medium).** The store reads the row's pictures and
    derives the art, so `RowPictures` writes nothing to `row`.
    - Check: `row.art =` outside `store.svelte.ts` goes from 1 to 0.
12. **Static pages on the shell, and the lockup (small).** Login, the sign-in link page, upload,
    the error page, and the share page render through `PageShell` (no header where they have
    none, and the lockup through `before`). Add `Lockup.svelte` from `login:110-113` and
    `listen:146-149`. Keep `tabindex` on the `h1` only where it is there today; the shell needs a
    prop for that.
    - Check: tighten the one-main row to the shell alone. It goes from 6 to 1.
13. **Utilities for the scale (small).** Add `link-target` and three named flow spaces (`flow-tight`,
    `flow-row`, `flow-heading`), plus `flow-1rem` or a ruling for the two 1rem sites. Replace the
    `[text-wrap:pretty]` classes with `text-pretty`, dropping them on `p`. Add `.toggle-error` to
    the state-border rule. Write the menu's keyline as `border-(--keyline-base)`. Use `mono-data`
    for `text-[13px]`.
    - Check: scale-arbitraries goes from 44 to 0.
14. **Admin page helpers (small).** Export `valueRefusalText` from `feedback.ts` and
    `numericSetting` from `api/v1.ts`, and call them from the three pages.
    - Check: the wording expression goes from 3 copies to 1.

Tasks 13 and 14 can run in any order after task 1. The others depend on the order shown.

## Changes what a member sees (not consolidation)

These go to Geoff or into the spec as conformance work. They are not consolidation tasks.

- Phosphor glyphs for the nine SVGs (#275).
- The covers' night keyline (#316, step 2).
- Grain on the upload sleeve, and one die-cut face.
- `font-mono text-xs` moved onto a VI mono size.
- Row names in `font-semibold`.
- Hints at `opacity-80`.
- The admin pages moved onto the intake field shape.
- One autofill opt-out attribute set.
- Section spacing at the composition sheet's 2rem.
- Divided lists moved onto `list` (#278).
- `display text-xl` and `text-3xl` (`login:112,119`, `listen:148,167`) brought onto the type scale.
- The picker's file input (the composition sheet asks for `file-input`).
- #309, #363, #79, #80, #82, and #155 (its overlap guard and its `aria-describedby` target).

The backlog item #276 is test-harness tidying in `web/scripts/rendered` and touches no member-facing
code. It can ride with any task.
