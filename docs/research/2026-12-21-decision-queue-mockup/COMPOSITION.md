# Composition rules for the decision-queue pages

These rules cover the pushed-back row on "Add music", the admins' email, "Albums to settle", "Report a problem",
and the header's count. They extend the upload page's rules (`docs/research/2026-12-09-uploader-mockup/COMPOSITION.md`)
and member-state's (`docs/research/2026-12-19-member-state-mockup/COMPOSITION.md`), and they change neither. The
type scale, the spacing scale, the three control tiers, and the state recipes hold unchanged. Every part on these
pages is one of member-state's parts or one of the upload page's controls, in the same markup; the two new rules are
under "New parts".

## How the stylesheets stack

| File | What it holds |
| --- | --- |
| `css/app.css` | The app's stylesheet, compiled by `build-css.mjs` from this checkout's `web/src` (master at `89eb0f83`): the theme, `components.css`, and every daisyUI and Tailwind class the pages use |
| `member-state.css` | A link to member-state's `mockup.css`: the row, the thumbnail, the panel, the menus, the header's second row, and the page tabs, settled on 2026-12-20 and landing in `components.css` through member-state's web lane |
| `app-scoped.css` | Copies of the app's scoped styles these pages draw: `Sleeve.svelte`, and the `.need` and `.bad` edges of `UploadRow.svelte` |
| `proposed-components.css` | The two new rules, each with its reason |
| `mockup.css` | Scaffolding only: the scene switcher and the stand-in mail client |

## Parts and where they come from

| Part on these pages | Shared part or class it uses |
| --- | --- |
| The header, its menus, and the current-page bar | member-state's header: `.site-header`, `.place-bar`, `.nav-place`, `.menu-panel`, `.menu`, `.menu-title` |
| The count after Admin, Menu, and "Albums to settle" | daisyUI `badge badge-sm`, the component layer's squared outline |
| Every list | `ul.list`, the printed frame |
| Every row | member-state's ListRow: `.row`, `.row-main`, `.row-text`, `.row-act`, `.row-panel`, with `.thumb` or, on "Add music", the upload row's sleeve |
| A row's name | each row `li` is labelled by its names, and every button in its panel is described by them (W8.5), as `UploadRow.svelte` does |
| A row's trailing action | member-state's `action()`: a ghost text button with a caret where the row is 28rem or wider, a 44 px icon button where it isn't |
| The warning edge on an open ask or report | `.need`, the upload row's edge |
| Each panel's body | the upload row's panel body: `flow [--flow-space:.5rem] text-sm` |
| The four moves, the two fixes, and the report's kinds | `ChoiceGroup.svelte`'s markup: `.fieldset`, `.fieldset-legend`, `.choice-group`, `.choice`, `.choice-check` |
| A field with its label, hint, and error | `NoMatch.svelte`'s field: a `font-semibold` label, a muted `text-sm` hint, a `text-ink-error` line, then `.input`, `.textarea`, or `.select` |
| A note field | member-state's growing `.note-field` |
| The search field | member-state's: a label over `label.input` with the search icon |
| Alerts | `alert alert-soft alert-<tone>`, one content wrapper, the head in the tone's ink, and no role: the layout's two live regions announce each one (W7.6), assertively for a failure. The success tone is member-state's (its saved alerts); `Alert.svelte` gains it in member-state's `fe-alert` task |
| The reject confirmation | member-state's confirm dialog: `dialog.modal` with `role="alertdialog"` and `.modal-box`, the question as both its name and its description (W7.7), and focus on Cancel |
| The busy button and the busy bar | `loading loading-spinner` and "Checking…" in the same button, guarded with `aria-disabled` so focus stays on it, as `NoMatch.svelte` guards a row's actions; `progress progress-primary` with no value |
| File names | the `mono-data` utility |
| Icons | Phosphor bold, from the same package the app's `icons.ts` copies |

## New parts

Two rules are new. Both are in `proposed-components.css`, in the component layer's style.

| Proposed rule | Why no shared part fits |
| --- | --- |
| `.row:has(> .row-main > .sleeve)` sets `--row-indent` to the sleeve's width | ListRow's indent assumes the 56 px square. The upload row adopts ListRow (member-state's spec) but leads with the sleeve, whose record peeks 1.35rem further, so its panel must indent by the peek to line up with the names, as the live row's `@md:ml-[6.85rem]` does today. |
| `.site-header :is(.nav-place, .btn) > .badge` inks the badge in `neutral-content` | The component layer inks a badge in base-content, which is the dark bar's color by day (1:1). On the bar the count takes the bar's text color; in a menu it keeps its stock ink. |

One existing rule moves: `.need` and `.bad` leave `UploadRow.svelte`'s scoped block for `components.css`, so a row on
"Albums to settle" can take the same edge. Nothing else is new. Someone's note in a panel is a plain block of two
paragraphs, the name in semibold over the words in quotes, and the email's mail client is scaffolding.

## The header

- An admin's count is the number of open asks and reports. It shows only when it is above zero.
- On a wide screen the count follows Admin on the second row, because "Albums to settle" sits inside the closed Admin
  menu and a count there would show only once the menu is open. In the menu, "Albums to settle" is the first item,
  with the same count at the item's end.
- On a phone, Menu carries the count, and "Albums to settle" leads the admin pages inside it.
- The count's accessible text names what it counts: "5 albums to settle" on Admin and Menu, "5 waiting" on the item.
- "Report a problem" is a member's page with no place in the second row, which holds four places (member-state:
  "with four or fewer destinations, show them"). It sits in the first row beside Sign out from 640 px up, where the
  row has room (measured at 640, 700, and 768 px: one line, no overflow), and after the four places in Menu. It is a
  `.nav-place` link, not a button, so on its own page it carries the 4 px current-page bar like the other places.

## Add music: a pushed-back album

- The status line stays "Not found on MusicBrainz". The panel keeps its first paragraph and gains one line under it:
  the date dubplate deletes the upload, from the hold setting (`DUBPLATE_INTAKE_HOLD`, seven days by default).
- The first action line keeps its two: Add as unlisted music (the one primary) and It's a published album.
- Ask an admin closes the panel, under a rule like the fold's, with one sentence ("If neither fits, or you're not
  sure what this album is…") and a default button. The three labels don't fit one line of the panel at 1280 px, and
  the upload page's rule lets no action stand alone on a wrapped line, so the third way out takes its own part.
- It's a published album unfolds, above the fixes it already holds, the release field: one sentence, the field with
  its hint, and Check this release, a default button, since the fold's primary stays Add as unlisted music. While the
  server checks, the button shows a spinner and "Checking…" and ignores a second press (W7.3), and the live region says "Checking…". Once sent, the row turns to "Checking
  the release you named" with the busy bar, like every other check.
- A release that holds turns the row to "Found", with the release's cover on the sleeve and the release named in the
  panel. A release that doesn't hold returns the row to its fold, the link kept in the field and the server's reason
  above it.
- Ask an admin turns the panel into its form, the way Add as unlisted music does: a heading, one sentence on what an
  admin can do and that the upload doesn't expire while it waits, an optional note, Send to an admin, and Back.
- While it waits, the row reads "Waiting for an admin" in plain ink, with no edge, since nothing waits on the
  member. The panel says when they asked, shows their note, and offers Cancel the upload.
- Handed back: the warning edge and status, the admin's note, the new expiry date, and the first action line again.
- Not added: the error edge and status, the admin's note, and Dismiss, the way a refused upload ends.
- Settled: "Found" or "Being added to Unlisted music", with one line naming the admin and what they did.
- An admitted album that dropped files lists them under "3 files not kept", each name in `mono-data`, then one line
  on what the Wright Family library keeps (record 0071: the library's own rule names it).

## The email

- Plain text, as `internal/notify` sends every mail: who asked, the album, its track count, the uploader's note when
  there is one, and the link to the ask on "Albums to settle".
- Every admin gets one email per ask. Reports send none, which keeps mail to the one case where a member waits.

## Albums to settle

- The title, one lead sentence, then two sections: "Waiting" and "Fix an album".
- "Waiting" is one list of open asks and reports, oldest first, under a count line ("3 asks and 2 reports, oldest
  first"). With none, it says "Nothing to settle." and what will appear (W7.12).
- Every row is a judgment item, so every row takes the warning edge (W7.11). Its meta line says who asked or
  reported, when, and for a report its kind and track. The member's note follows in quotes, clamped to two lines in
  a closed row and whole once its panel is open.
- An ask's action is Settle; a report's is Answer. Each opens its panel under the row.
- An ask's panel holds the because-line (W7.11: what MusicBrainz didn't find, and that the upload doesn't expire),
  the four moves as one choice group, the chosen move's fields, and one action line: the move's primary and
  Cancel. Naming the release has a link that searches MusicBrainz in a new tab; Add to Unlisted music fills the
  names from the uploader's files, in the uploader's form; the two notes say what the uploader sees.
- Don't add it deletes the upload's files, so its primary opens the confirm dialog once (W7.7).
- A report's panel offers the two fixes first, then the answer field, Send the answer, Dismiss the report, and
  Cancel. The note is needed to answer and optional to dismiss.
- A fix opened from a report replaces the report's panel with the fix's form and returns there with "Back to the
  report". A fix opened from search shows the two fixes as a choice group.
- After a move, the item leaves the list, the count drops, and a success alert above the list names what the
  member sees. After a release change, the album's row counts the files dubplate rewrites, the new cover included,
  with a progress bar. That count is all an admin sees of the cover rewrite.
- A refusal sits where it applies: at its field when one field explains it, otherwise as an error alert at the top
  of the panel. When another admin settled the item first, the alert is all the panel holds.

## Report a problem

- The title, one lead sentence, then "Find the album" and "Your reports".
- The search uses member-state's field and label. Each result is a row whose action is Report.
- Report opens the form in the row's panel: "What's wrong?" as one choice group of five, "Where is it?" as a select
  of the whole album and each track, an optional note, Send the report, and Cancel.
- After sending, a success alert says where the answer appears, and the report leads "Your reports".
- "Your reports" lists each report with its kind, track, and date, then its outcome: "Waiting for an admin" in plain
  ink, "Answered by June on December 10" in the success ink, or "Dismissed by June on December 5" in plain ink. The
  admin's answer follows in quotes, never clamped.

## Spacing and type

The upload row takes ListRow's padding, 12 px above and below and 16 px at the sides, where the live row has 16 px all
round (`p-4`). That is member-state's spec adopting ListRow for the upload row, not a change made here.

The upload page's scales, unchanged: page sections 2rem apart, a heading and its content .75rem, parts inside a
panel .5rem, and buttons in a group `gap-2`. A form inside a panel spaces its fieldsets .75rem apart. Each panel's
body is `text-sm`, as the upload row's is, and a field keeps its control's text size.

## Where each part lands in the app

| Part | Lands in |
| --- | --- |
| The count | `SiteHeader.svelte` and `Menu.svelte` (member-state's), reading the open count from the API |
| Report a problem in the header | `SiteHeader.svelte` |
| The expiry line, Ask an admin, and the release field | `NoMatch.svelte`, with an `AskAdmin.svelte` beside it for the form |
| The waiting, handed-back, not-added, and settled rows | `UploadRow.svelte` and `status.ts`, from the submission's new states |
| Files not kept | `UploadRow.svelte`, a panel beside the missing tracks |
| Albums to settle | `routes/albums-to-settle/`, built from `ListRow`, `ChoiceGroup`, and `ConfirmDialog` |
| Report a problem | `routes/report/`, built from `ListRow` and `ChoiceGroup` |
| The two new rules, and `.need` and `.bad` | `components.css` |
| Every string | a new `lib/copy/queue.ts`, with the strings `upload.ts` and `deck.ts` already hold reused from there |
| The email | a template beside the sign-in mail's, sent through `internal/notify` |

## What the accessibility review found outside this mockup

A fresh daisyUI and WCAG review of these pages (2026-12-21) found three things that belong, and the capture read found a fourth, to the app or to
member-state's parts rather than to these pages. The pages follow the app here; each is for the lane that owns it.

- `ConfirmDialog.svelte` names its dialog by the question but gives it no `aria-describedby` (W7.7). These pages
  point both at the question.
- `Sleeve.svelte` slides the record in 300 ms, which the identity spec rules ("The record slides home in 300 ms")
  and W9.3's 150 to 250 ms band does not admit. The two specs disagree; the kill switch covers reduced motion.
- member-state's `.nav-place:hover` and `.page-tabs a:hover` have no `:focus-visible` sibling (W9.2).
- A guarded button (`aria-disabled="true"`) takes daisyUI's disabled look, so the busy "Checking…" reads faintly,
  worst at night. W7.8 names the fix, a pinned unlayered rule that restores a guarded control's fill and ink, and
  `daisyui-overrides.css` doesn't hold it yet. `NoMatch.svelte`'s guarded actions look the same today.
