# Composition rules for the member-state pages

These rules cover "Your albums", "Playlists", and the shared header. They extend the upload page's
composition rules (`docs/research/2026-12-09-uploader-mockup/COMPOSITION.md`) and the visual identity spec, and
they change neither. The upload page is the benchmark: its type scale, spacing scale, control tiers, and state
recipes hold here unchanged. The research behind each rule, with sources, is in
`research-uiux.md` beside this file; the audits that graded the mockup are `audit-taste.md` and `audit-measure.md`, and the web layer audit is `audit-web.md`.

## The header

- One header serves every signed-in page. The first row holds the mark and wordmark, then Sign out and the theme
  toggle at the end.
- From `sm` (640 px) up, a second row lists the member's four pages: Add music, Your albums, Playlists, and App
  passwords. An admin also gets Admin at the row's end, a disclosure button that opens a menu of the five admin
  pages. NN/g: with four or fewer destinations, show them.
- Below `sm`, the four labels don't fit (measured: 439 px against 374 px), so every destination and Sign out move
  into one Menu button. An admin's pages follow the member's under an "Admin" title.
- Each label is its page's title, word for word.
- The current page carries the 4 px primary bar, the device the identity spec gives an active tab. On any admin
  page, the Admin button carries the bar. In a menu, the current item carries the bar at its start, a 10 percent
  primary tint, and `aria-current="page"`.
- Menus: every item is 44 px with its label centered (daisyUI's `.menu` item aligns its content to the top, which
  puts 8 px above the text and 19 px below; `align-content: center` gives 14 and 14). One rule in the component
  layer covers the header menus and the upload page's row menu, which has the same fault today. Items never wrap.
  The menu panel is the printed object on the page's own background: base-100, the 2 px keyline, and the 3 px
  hard shadow. No tint marks a menu, since the identity separates layers by rule and shadow, base-200 means "part
  of the row above", and the field fill means "type here" (Geoff, 2026-12-20: "keep it that way"). The upload
  page's row menu takes the same shadow, which it lacks today. So does the confirm dialog, today the one stock
  daisyUI surface.
- The admin menu is a disclosure button with `aria-expanded` that closes on Escape and on an outside click, one
  shared component with the upload page's row menu.

## The row

Both pages use one row, a dense-list row in Material 3's three-line shape.

- A 56 px printed square at the start: the album's cover, or the no-cover face (base-300 with the small label,
  drawn from theme tokens). A playlist with four or more covers shows its first four in a 2 by 2 grid; with fewer,
  its first cover whole. A cover never repeats in the grid. No record peeks from
  it: the identity spec keeps the record for places with room to show it, and the upload row keeps it only because
  there it moves with the upload.
- The text column starts 88 px from the row's edge (16 px padding, the 56 px square, a 16 px gap). The row and its
  panel share that indent as one custom property, so the two never drift.
- Padding is 12 px top and bottom, 16 px at the sides. Rows are divided by a 1 px base-300 rule inside the
  printed list frame.
- The text column holds at most four lines: the name in semibold, the second name in regular (both at the upload
  row's size, `leading-snug`), one `text-sm` muted meta line, and, where the row has one, the member's note at full ink,
  clamped to two lines. A row with nothing to add shows no line for it.
- One action at the row's end, centered on the first text line. Where the row is 28rem or wider it is a ghost text
  button; narrower, the same action is a 44 px icon button with the full action and its object as its accessible
  name. A disclosure action carries a caret that turns when open.
- A panel opens under the row on base-200, aligned with the text column on a wide row and spanning the row on a
  narrow one. Everything the row asks for happens there. The row's action stays, as a disclosure with a caret
  that turns while its panel is open. Save closes the panel, shows a success alert above the
  list, and returns focus to the row's action.

## Your albums

- The member's albums, newest first. The meta line says when the album came in and where from, in the words music
  apps use: "Added December 14, from your vinyl".
- "Add a note" or "Edit note" opens the note panel. It holds, in order: the label "Note" (the album's name is in
  its accessible name), one hint line saying what apps show after the note ("followed by “From Geoff’s vinyl.”"),
  the field, and one action line. There is no preview: for plain text it repeats the field.
- The field grows with its text from three lines to twelve, and never past 40 percent of the screen's height
  (`field-sizing: content`).
- The limit is 500 characters. The count appears under the field only from 375 characters (75 percent, GOV.UK's
  character count). Typing is never blocked; past the limit the count turns to the error ink, and Save puts the
  error above the field.
- The action line: Save, Cancel, and, when a note exists, Remove note at the far end. Removing needs no
  confirmation (NN/g: no confirmation for routine actions; the member can write it again).
- An admin sees two underlined tabs, "Added by you" and "All albums". All albums adds a search field labeled
  "Find an album by artist or title", rows that name who added each album, and Show more under the list. In
  another member's note, the hint names that member and says they see the change.

## Playlists

- Two sections, "Your playlists" and "Shared with you", each a display `text-2xl` heading over its list, 2rem
  apart.
- A row's meta line gives the length; its third line says who can edit ("Ana and Rob can edit it", "Only you can
  edit it", or "Ana’s playlist. You can edit it.").
- On your own playlist, "Who can edit" opens the editors panel: the legend, the hint, and every other member as
  one answer in the choice group. Several can be chosen, so this is the group's multiple mode: a visible checkbox
  leads each answer, a chosen answer takes the 10 percent tint and no inset rule, and the answers flow into two
  columns where each gets 11rem, an odd last answer spanning both. A checked box takes the primary ink. Save sends
  the whole list at once.
- With no other members, the panel says so and holds no form.
- On a shared playlist, Leave opens the app's confirm dialog, whose question names the owner who can add you back.

## Spacing and type

Dates and durations keep their parts together with non-breaking spaces ("December 14", "1 hr 38 min").

The upload page's scales, unchanged: page sections 2rem apart, a heading and its content .75rem, parts inside a
panel .5rem, buttons in a group `gap-2`. Two body sizes: `text-base` for names and the lead, `text-sm` for
everything that explains, in one muted ink.

## Where each part lands in the app

| Part | Lands in |
| --- | --- |
| The 56 px square and the mosaic | `Thumb.svelte`, moved to `lib/components/` and given a 56 px size |
| The row and its panel | a `ListRow.svelte` in `lib/components/`, which the upload row adopts for its indent |
| Menu item centering, the current-item mark, the menu panel | `components.css`, and one `Menu.svelte` the header and the upload row share |
| The header's second row and the current-page bar | `SiteHeader.svelte`, replacing its phone rule |
| Underlined page tabs | `components.css`, `.page-tabs` |
| The choice group's multiple mode | `ChoiceGroup.svelte`, a `multiple` prop |
| The growing note field | `components.css`, on the shared field |
