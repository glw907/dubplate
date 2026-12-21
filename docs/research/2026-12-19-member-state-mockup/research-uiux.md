# Member-state pages: UI/UX research and recommendations

Scope: the "Your albums" and "Playlists" pages and the site header in
`docs/research/2026-12-19-member-state-mockup/`, read against the visual identity spec
(`docs/specs/2026-09-24-visual-identity-design.md`, "Albums", "Component layer", "Refinement"), the
uploader's `COMPOSITION.md`, and the member-state spec (`docs/specs/2026-12-19-member-state.md`).

Each recommendation carries a tag. **[Documented]** means a cited source states the practice.
**[Measured]** means I measured it in Chromium. **[Judgment]** means the reasoning is mine, applied
within the identity. Nothing here changes the palette, the type, or the printed shadows.

Evidence (screenshots and probes) is in `/tmp/claude-1000/s/519087144201/scratchpad/shots/`.

## Spec conflicts the pages force

The mockup draws four things the member-state spec does not support as written. Each needs a ruling
before the pages are built.

1. **The note limit.** The spec sets 1,000 characters (line 57; the error string at line 229 is
   `A note can be at most 1,000 characters.`). The mockup and the brief say 500.
2. **The line apps show after the note.** The spec fixes it by source (line 228): `From {name}’s
   vinyl.`, `From {name}’s CD.`, `From {name}’s download.`, `{name}’s own recording.`, or
   `Added by {name}.` The mockup's preview draws "Added by Geoff, from vinyl or tape", which apps
   won't show.
3. **"Shared with you" and Leave.** `list_my_playlists` returns "the caller's own playlists" (Task 6,
   line 469). No op lists the playlists shared with a member, and "a playlist the caller does not own
   is `not_found`", so a collaborator can't remove themselves. The whole "Shared with you" section and
   its Leave button have no backing op. Either the spec gains a list op and a leave op, or the page
   drops the section.
4. **The album rows' data, and admin search.** `list_my_albums` returns "title, artist, and note",
   50 a page by `offset`, and an admin's `all` lists every album (Task 8, line 507). The mockup's rows
   also show the cover, the date added, the source, and the adder, and the admin view has a search
   field. None of those are in the op. The op does support removal: "empty text deletes".

A fifth point is a build choice, not a conflict. Task 6 has per-person `add_playlist_collaborator` and
`remove_playlist_collaborator` ops. A checklist with one Save has to send several calls and say what
happens when one fails partway. Saving each toggle as it happens avoids that, and Apple Music removes a
collaborator on one tap. A batch Save matches the upload page's panels. That is a product call.

## What the mockup measures today

**[Measured]** List row heights in Chromium, at 1280 px and 390 px:

| Row | Desktop | Phone |
| --- | --- | --- |
| Album with a note | 143 px | 212 to 231 px |
| Album without a note | 123 px | 172 px |
| Album with the note editor open | 558 px | 654 px |
| Playlist | 95 px | 144 px |
| Playlist with "Who can edit" open (5 members) | 520 px | 589 px |

For comparison, Material 3's list tokens set 56 px for a one-line item, 72 px for two lines, and
88 px for three. A leading image is 56 × 56 px. The material-web item uses 12 px by 16 px padding and a
16 px gap (`tokens/versions/v0_192/_md-comp-list.scss`; `labs/item/internal/_item.scss`). At the
mockup's phone heights, a member with 200 albums scrolls about 38,000 px of rows.

Three causes account for most of the extra height:

- The sleeve reserves the record's full peek allowance (1.35rem). The text column starts 94 px from
  the sleeve's left edge, though the record clears the jacket by only about 4 px (and its shadow by
  about 1 px).
- Below the `@md` container width, the row's one action drops to its own line, which adds 44 px and a
  gap to every phone row.
- An album with no note spends a line on "No note", when the action beside it already says
  "Add a note".

## Dropdown menus: the alignment fault

**[Measured]** In the phone Menu, the current page's text sits high in its highlighted box. This is
most likely what the owner meant by "selected items in dropdowns". The other candidate is the "Who can
edit" panel's chosen rows, covered under the collaborator control below. The same fault ships today in
the upload page's row menu (`web/src/routes/upload/ReadyList.svelte:153`, whose items carry
`min-h-11`).

daisyUI 5.8.3's `.menu` item is `display: grid` with `align-content: start`. When `min-h-11` makes the
item 44 px tall, its one 21 px grid row stays at the top: I measured 8 px above the text and 19 px
below. The fault shows only on an item that paints its box (the current-page bar, a hover tint, or
`menu-active`), which is why it reads as a problem with *selected* items. Setting
`align-content: center` on the item measured 14 px above and 14 px below.
`shots/menu-item-alignment.png` shows the fault.

Recommendations:

1. **[Measured fix; Documented: material-web]** Center the content of every menu item that has a
   minimum height, in `components.css`. The material-web item uses the same approach: `min-height` with
   `align-items: center`. One possible rule is
   `.menu li > :is(a, button), .menu details > summary { align-content: center; }`. I tested the
   property, not this selector. A `:where()` wrapper has zero specificity and may lose to daisyUI's own
   `.menu` rule, so check the cascade when you build it. Another fix is to reach 44 px with
   `padding-block` and drop `min-h-11`. Either way, one rule fixes the phone Menu and the upload row
   menu together.
2. **[Measured]** The desktop Admin dropdown's items are about 33 px apart, under the 44 px that the
   identity's "Refinement" table sets for header nav links. Give them the same 44 px item as the phone
   Menu, so that one dropdown component serves the header and the upload row.
3. **[Documented: Material; Apple HIG]** Mark the current or selected item one way across every menu.
   Material's selected list item takes a container fill and a label color, with no check
   (`selected-container-color` and `selected-label-text-color` in material-web's `_menu-item.scss`).
   Apple's HIG says to "consider using a checkmark to show that an attribute is currently in effect",
   and to provide "icons for all menu items in a group, or none of them". The mockup's 4 px inset bar
   is the identity's own current-place device, so keep it. Do not add a check or an icon to only some
   items.

A second dropdown issue is secondary, since this mockup has no `<select>`. **[Measured]** In
Chromium, daisyUI 5.8 opts `.select` into the customizable `appearance: base-select` picker. Its option
text starts about 27 px to the right of the field's own text, which leaves a leading gutter for the
checkmark, and its border is a pale 1 px line rather than the identity's 2 px rule
(`shots/select-picker-chromium.png`). I didn't test Firefox's native picker. **[Judgment]** Style
`::picker(select)` with the keyline and the printed shadow. Move `option::checkmark` to the trailing
end, where the choice group puts its check, so option text lines up with the field text.

## The album thumbnail: does the spec settle the peek?

Yes. The identity spec's "Albums" section says: "Dense lists, such as search results and the 'Recently
added' list, use a plain square cover thumbnail. A record is illegible at list-row size, so it appears
only where it has room." It continues: "In dense lists, the no-art thumbnail is a base-300 square with
a small cream label." "Your albums" is a dense list of tens to hundreds of rows, so the record goes.

The upload row is different, and the difference explains the owner's note. `COMPOSITION.md` keeps
"the small sleeve whose record goes home" on the upload row because there the peek carries state: the
record slides home as the upload progresses. On "Your albums", the peek is frozen at the upload's
`stage-3` (36 percent out) and tells the member nothing per row. It is neither home nor out, so it
reads as an accident: the "small, ambiguous amount" the owner flagged.

1. **[Documented: identity spec]** Replace `sleeve()` with the plain square thumbnail on both pages.
   The no-art case is the base-300 square with the small cream label. Don't carry over the
   `#0b0a09`/`#f3e8cf` literals in `mockup.css`, which the `g1` color gate would fail.
   `web/src/lib/upload/pictures/Thumb.svelte` already draws this square with tokens
   (`--color-neutral`, `--color-neutral-content`).
2. **[Judgment, refactor]** Promote `Thumb.svelte` from `lib/upload/pictures/` to `lib/components/`
   and give it a 56 px size; it stops at 40 px (`size-10`) today. Draw the playlist mosaic in the same
   frame, so both pages share one thumbnail part.
3. **[Documented: M3 tokens]** Use a 56 px thumbnail and a 16 px gap, so the text column starts 72 px
   from the row's padding edge, not 94 px. Move the detail panel's indent (`@md:ml-[6.85rem]`) with
   it. Better, derive both from one custom property that the row and the panel share, so the upload
   row and these rows stop hard-coding two different indents.

## Row structure and heights

**[Documented: M3 list tokens; Apple HIG "Lists and tables"]** Hold the album row to the three-line
shape. The text column holds the artist (semibold) and the album (regular), as `COMPOSITION.md`'s type
scale has them, then one `text-sm` meta line. Use `py-3 px-4`, M3's 12 px by 16 px. That should put
the row at about 86 px, against M3's 88 px; this is an estimate, not a measurement. The HIG advises,
when items carry a lot of text, listing titles and revealing the content in a detail view, which
supports clamping the note in the row.

**[Judgment]** The note line:

- With a note, show it under the meta line as plain `text-sm` at full ink, since it is the member's
  content, not an explanation. Clamp it to two lines. Drop the 2 px left rule: the identity gives each
  line weight one role, and 2 px is the control keyline, so the pull-quote rule borrows a control's
  weight. Estimated height: about 135 px on desktop, against 143 px today. Most of the saving is on
  phones, from the action change below.
- Without a note, show no line. The action carries the state ("Add a note" or "Edit note").
  Estimated height: about 86 px.

**[Judgment; matches the shipped `UploadRow.svelte`]** Keep the row's one action at its trailing edge
at every width. `UploadRow.svelte` already does this for Cancel: a text `btn btn-ghost` at `@md`, and
below it a `btn btn-square btn-ghost` that carries an icon and an `aria-label` (lines 115 to 135).
Use the same switch here, with a Phosphor bold pencil and a label such as "Edit note on Two Sevens
Clash". That saves 44 px or more per phone row and makes the two pages behave alike. An icon-only
button needs a clear icon. A pencil reads as "edit". "Who can edit" has no equally plain icon (a
people icon is the nearest), so on the Playlists page the cost is clarity. The other choice there is
to keep the text button and put it on the meta line's right, which costs no extra row.

**[Judgment]** Top-align the thumbnail and the trailing action with the first text line, as the
mockup does. The material-web item centers by default, and I couldn't confirm M3's published rule for
three-line items. Top alignment suits rows whose height varies with the note, where a centered
thumbnail would drift.

## The note editing interaction

The mockup's choice of surface is sound. The editor opens inside the row's detail panel, the place
where every fix opens on the upload page (Geoff's ruling in `COMPOSITION.md`). **[Documented]** Primer
says to "reach for the lightest surface that still gives the edit enough room" and to edit a single
field in place. SAP Fiori names in-place editing the preferred way to change part of an object. NN/g
says modal dialogs "force users away from the tasks they were working on". A dialog or a separate
page is more than one text field needs. The problems are inside the panel, which stacks seven parts in
558 px.

1. **[Judgment; Primer on preview]** Remove the "Preview in music apps" box. For a plain-text note, the
   preview repeats the textarea word for word, and Primer advises against a separate preview step when
   the content is visible as it is typed. The only new information in it is the line the server adds
   after the note, and as drawn that line is wrong (spec conflict 2). Say it in the hint instead.
2. **[Judgment]** Label the field "Note", since the row above names the album, and put the album in
   the accessible name with a visually hidden span or `aria-labelledby`. Put one hint between the
   label and the field, as GOV.UK places hints. It can fold the example prompt in with the source
   line: "Music apps show it with the album, followed by “From Geoff’s vinyl.”" The copy deck owns the
   final wording.
3. **[Documented: GOV.UK Character count]** Show the count only past a threshold. GOV.UK's threshold
   option shows the count "only when the user has entered a length of text that's 75% of the limit or
   more". The component never blocks typing. An over-limit entry gets an error message, and a screen
   reader announces the count when typing stops. Put the count below the field, right-aligned, and
   the error above the field on Save. The mockup always shows "99 of 500". For a short note, that line
   adds nothing on most opens.
4. **[Judgment; Primer]** Let the field grow with its text. Use `field-sizing: content` with a
   three-line minimum, or a small script where that property isn't supported. A fixed three-line box
   cramps a 1,000-character note, and Primer's "enough room" applies inside the panel too.
5. **[Documented: Primer, Atlassian Inline edit]** Put Save (`btn-primary`) and Cancel (`btn-ghost`)
   right after the field. Atlassian puts the save and cancel options "at the end of the field". In a
   multi-line field, Enter types a new line, so the field needs its own Save button (Primer). Escape
   cancels, but it isn't the only way out. Cancel restores the previous value. Focus moves into the
   field on open and back to the row's trigger on close.
6. **[Judgment]** Move "Remove note" out of the Save and Cancel group. On a phone it wraps onto its own
   line under them (`shots/edit-phone-tall.png`), and beside Save it reads as a peer of a routine
   action. Give it `ms-auto` in the same flex row, so it sits at the far end on wide rows and wraps
   last on narrow ones. A member can undo a removal by writing the note again, so it needs no
   confirmation. NN/g: "Do not use confirmation dialogs for routine actions." The op already supports
   it: an empty note deletes.
7. **[Judgment]** After a save or a removal, close the panel, show the success alert above the list as
   the mockup does, and return focus to the row's trigger.

The panel then holds a label and hint, a field of three lines or more, and one action row. That comes
to about 230 px, against 558 px today (an estimate).

### The admin's view of every album

The admin view adds an "Added by you" and "All albums" tab pair, a search field with a hint, and a
notice in the editor: "Ana added this album. As an admin, you can edit the note, and Ana sees the
change." (`shots/albums-admin-desk.png`, `shots/admin-edit-desk.png`.)

1. **[Judgment]** Keep the tabs. They are the identity's underlined tabs, and they separate the
   admin's two jobs. Paging is still open: the op pages 50 at a time, so the page needs a "Show more"
   control or numbered pages under the list. With thousands of albums, a "Show more" button that keeps
   the loaded rows is the lighter of the two.
2. **[Judgment]** The search field takes 92 px with its label and hint. When the visible label says
   "Find an album", the hint ("Search by artist or album title.") can become the field's placeholder.
   Better, drop the hint and name both fields in the label: "Find an album by artist or title". The
   search itself needs an op (spec conflict 4).
3. **[Judgment]** Keep the admin notice, but make it one line at the top of the panel in the panel's
   muted `text-sm`: "Ana added this album. Ana sees your changes." The first version repeats the
   member's name twice in one sentence.

## The collaborator control

**[Documented]** The products divide by the size of the pool of people. Google Drive, Figma, and Apple
Music draw from an open pool of accounts or a link, so they combine an add-a-person field with a list
of current people, each with a per-person menu or button (Drive's "Remove access", Figma's access
menu, Apple Music's Remove). Plex shares libraries from a small, known set, and you pick them one by
one. Smashing's 2026 guide: "For lists with fewer than 5 items, simple radio buttons or checkboxes
usually work best". It suggests Select All past 7, and a filtering combobox with chips for "200+
items". NN/g: "A checkbox list is useful when you want to allow users to select any number of items
from a list", and "make the label clickable".

**[Judgment]** dubplate's pool is closed and holds at most 19 other members, which falls between
Smashing's checkbox and combobox cases. I recommend a checklist of every member. A people combobox
asks the owner to recall names the page could simply show, and the list is short enough to scan. The
mockup has the right control, but it fails in three ways.

1. **[Measured]** Each chosen answer draws its own red inset frame. The choice-group recipe
   (`components.css`, lines 779 to 782) was written for one-of-many radios and expects at most one
   chosen answer. With checkboxes, three chosen members stack three red boxes inside the group's frame,
   with doubled rules between them (`shots/playlists-who-desk.png`). **[Judgment]** Add a multi-select
   mode to the component. Put a visible daisyUI `checkbox` at the start of each answer; the component
   layer already gives it the identity's 2 px rule. A chosen answer takes the 10 percent primary tint
   and no inset rule. A trailing check alone looks like a single choice until something is checked,
   and a leading box says "choose any" before anything is. Build it as a `multiple` mode of
   `ChoiceGroup.svelte`, not as hand-rolled page markup.
2. **[Judgment, sized for 19]** Nineteen answers at 44 px make an 836 px column. Once the panel's
   container is wide enough for two names (about 22rem), lay the group out in two columns. Keep one
   frame with hairlines in both directions, so the "One frame" rule holds. That is 10 rows, about
   440 px. Keep one column on phones.
3. **[Documented: GOV.UK Checkboxes]** Move "They can add, remove, and reorder songs…" between the
   legend and the answers. In GOV.UK's checkbox markup, the hint comes after the legend and before the
   items. GOV.UK also says to tell people they can pick several: "If needed, add a hint explaining
   this, for example, 'Select all that apply'." Note the conflict with the shipped
   `ChoiceGroup.svelte`, whose doc comment puts the hint after the answers. Changing it there changes
   the upload page's source question too, so decide it once for both.

Keep Save and Cancel, as every row panel has them, unless the per-toggle save is chosen (see the
spec conflicts).

**Leave, if the spec adds it.** **[Documented]** Apple Music puts Leave on the playlist's
Collaboration screen, and Figma puts it in your own row's access menu in the share dialog. Each is one
action in the place where you see your access. **[Judgment]** Here, a ghost "Leave" at the trailing
edge of each shared row is the same idea in this page's row pattern. Confirm first, because only the
owner can add the member back. NN/g says to confirm "before actions that cannot be undone", with
buttons that name each outcome ("Delete file and Keep file"). That suggests "Leave playlist" and a
"Stay" or "Keep it" button rather than "Cancel"; the copy deck decides. Reuse `ConfirmDialog.svelte`.

## Site navigation

**[Documented: NN/g "Hamburger menus" and "Menu design checklist"]** "If your site has 4 or fewer
top-level navigation links, display them as visible links." In NN/g's study, people on phones used
hidden navigation in 57 percent of cases and combo navigation (some links visible, the rest behind a
menu) in 86 percent. On desktop they used hidden menus in 27 percent of cases. The checklist calls a
missing current-location mark "probably the single most common mistake". It also warns that a submenu
must look clickable, that hover isn't universal, and that more than two tiers is "highly inadvisable".

**[Measured]** NN/g's rule doesn't apply as-is at 390 px. The bar has about 374 px (the 350 px
content width plus the bar's -0.75rem margins). The four current labels take 439 px with the mockup's
padding. Shortened to "Add music", "Albums", "Playlists", and "Passwords", they take 383 px with the
same 12 px padding, which still overflows. At 8 px padding they take 351 px, which fits with
about 15 px to spare. That margin won't survive enlarged text.

- **A. Combo navigation [Judgment, built on NN/g's combo finding].** On phones, show the four member
  places as the header's second row, and move only the Admin pages and Sign out into a menu button on
  the first row. This needs shorter labels and tighter padding, and a `flex-wrap` fallback for
  enlarged text (WCAG 1.4.10 reflow). The fallback doubles the row, adding 44 px of header. The labels
  are a copy decision. `copy.js` makes each nav label its page's title today, so a short label means
  either the nav and the title differ or the page titles get shorter.
- **B. The Menu as drawn [Judgment].** It is simpler and always fits. NN/g's data says members find
  hidden destinations less often, but with four destinations and a small, returning audience, the
  cost is lower than in a public site.

I lean to A because it shows the two new pages without a tap, but it depends on the label decision. If
the labels stay as page titles, choose B.

**Current-page marking.** **[Documented: GOV.UK Service navigation]** GOV.UK marks the current item
with `aria-current` and a bold text fallback. The mockup uses `aria-current="page"` and the identity's
4 px primary bar, which agrees. **[Measured]** No admin page gets a mark today, in the bar or in the
dropdown. The Admin trigger should carry the bar on any admin page, and the current page inside the
Admin menu should carry `aria-current="page"` and the menu's current mark.

**Admin as a second level [Judgment; GOV.UK's pattern doesn't cover drop-downs or admin areas].** For
five pages, the "Admin" disclosure at the end of the desktop row is reasonable: it has a caret, works
on tap, and stays one tier deep. Build it as a disclosure button with `aria-expanded` that controls a
list of links. The mockup's `<details>` element doesn't close on an outside click or on Escape without
script; `ReadyList.svelte` already adds Escape handling, so share one dropdown component between them.
The other design is a single "Admin" link to a landing page, with each admin page carrying the
identity's underlined tabs. It costs a page load and gives admins a "you are here" mark at both
levels. Revisit it if the admin area grows.

**Wide screens.** **[Measured]** At 2560 px, the header and the content stay in the same column
(`shots/wide.png`), so the navigation lines up with the page.

**Header refactor.** The shipped `SiteHeader.svelte` hides the wordmark below `sm` so its one link
fits. The mockup keeps the wordmark and moves the links to a second row. The `collaborator-page` task
lists `SiteHeader.svelte` among its files, so the rewrite should replace the old phone rule and its doc
comment outright rather than layer the new header over them.

## Code coherence for the build

- Put the menu alignment fix, the 44 px dropdown item, the multi-select choice mode, the
  `::picker(select)` styling, and the shared row-and-panel indent in `components.css`. The spec's
  claim 3 (no hand-rolled CSS outside the `COMPOSITION.md` addendum) then holds.
- Reuse the existing parts: `Thumb.svelte` (promoted), `ChoiceGroup.svelte` (with a `multiple` mode),
  `ConfirmDialog.svelte`, `Alert.svelte`, and the row and panel geometry of `UploadRow.svelte`.
  `mockup.css` redefines `.printed` and the sleeve, which the app already has, and these
  recommendations remove its `.note-line` and `.preview` rules.

## Sources

- NN/g, Hamburger menus: https://www.nngroup.com/articles/hamburger-menus/
- NN/g, Menu design checklist: https://www.nngroup.com/articles/menu-design/
- NN/g, Modal and nonmodal dialogs: https://www.nngroup.com/articles/modal-nonmodal-dialog/
- NN/g, Confirmation dialogs: https://www.nngroup.com/articles/confirmation-dialog/
- NN/g, Checkboxes: https://www.nngroup.com/articles/checkboxes-design-guidelines/
- GOV.UK Design System, Character count: https://design-system.service.gov.uk/components/character-count/
- GOV.UK Design System, Checkboxes: https://design-system.service.gov.uk/components/checkboxes/
- GOV.UK Design System, Service navigation: https://design-system.service.gov.uk/components/service-navigation/
- GOV.UK Design System, Navigate a service: https://design-system.service.gov.uk/patterns/navigate-a-service/
- Primer, Edit pattern: https://primer.style/product/scenario-patterns/edit
- Atlassian, Inline edit: https://atlassian.design/components/inline-edit/usage
- SAP Fiori, Partial edit: https://www.sap.com/design-system/fiori-design-web/v1-148/foundations/best-practices/global-patterns/object-handling/manage-parts-of-an-object
- Material 3 list tokens: https://github.com/material-components/material-web/blob/main/tokens/versions/v0_192/_md-comp-list.scss
- Material web item and menu item: https://github.com/material-components/material-web/blob/main/labs/item/internal/_item.scss ; https://github.com/material-components/material-web/blob/main/menu/internal/menuitem/_menu-item.scss
- Apple HIG, Menus and Lists and tables (read through the JSON behind https://developer.apple.com/design/human-interface-guidelines/menus and .../lists-and-tables)
- daisyUI, Menu: https://daisyui.com/components/menu/ ; List: https://daisyui.com/components/list/
- Smashing Magazine, Combobox vs multiselect vs listbox (2026): https://smashingmagazine.com/2026/02/combobox-vs-multiselect-vs-listbox/
- Apple Support, Collaborate on a playlist: https://support.apple.com/en-gb/118494
- Figma, Leave a file: https://help.figma.com/hc/en-us/articles/4420221688343-Leave-a-file-or-prototype
- Spotify, Collaborative playlists: https://support.spotify.com/au/article/collaborative-playlists/
- Google Drive, Share files: https://support.google.com/drive/answer/2494822
- Plex, Server shares: https://support.plex.tv/articles/201105738-creating-and-managing-server-shares/

The web quotations came through a summarizing fetch tool, except the Apple HIG ones, which I read
from Apple's JSON. Treat the rest as close paraphrase, and check the page before quoting one in a
spec.

## Not verified

- **Discogs** returned 403. Search snippets say collection notes are edited in place on the release
  page (a pencil opens a text box, then Save), but I couldn't read the help page.
- **Bandcamp** ("why I love this"), **Letterboxd**, **Goodreads**, and **GitHub**'s repository
  description: no official documentation surfaced. Snippets suggest Letterboxd uses an "Edit diary
  entry" modal, Goodreads a separate review-edit page, and GitHub an "Edit repository details"
  dialog. No recommendation depends on these.
- **Material 3's spec pages** render client-side and returned only a title. The heights come from the
  token files, and M3's rule for aligning three-line items is unconfirmed.
- **Spotify**'s help covers removing a collaborator, not a collaborator leaving. No source confirmed a
  self-leave in **Notion**'s share menu. **Google Drive**'s help doesn't describe its add-people chips.
- **Music services' row sizes** (Spotify, Apple Music): no source found, so no numbers are cited.
- **Firefox's** native `<select>` picker was not tested.
- Row heights marked as estimates are arithmetic from the type scale, not renders.
