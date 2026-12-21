# Taste audit: member-state mockup (Your albums, Playlists, site header)

Build audited: app.html, mockup.css, COMPOSITION.md at 23:50:30; copy.js at 23:48:13 (2026-12-19). The files changed
mid-audit; every cited shot was retaken on this build (/tmp/claude-1000/s/519087144201/scratchpad/audit2/). Benchmark:
upload page on :8742. Widths: 320, 390, 640, 768, 1280, and 2560. Both palettes, every scene, both menus open.
From 640 up the layout is invariant: the content measure is fixed, and 2560 scales the root font the same way the
benchmark does.

## Scene defects (not design knobs: they leave a state unaudited)

- S1. `albums-near-limit` holds 369 characters, so no count renders (the count starts at 375). The scene doesn't show
  the state it names.
- S2. `albums-too-long` holds 468 characters. The error "This note is 468 characters. Shorten it to 500 or fewer"
  fires under the limit, and the count stays muted rather than turning to the error ink. Pablo's note is now 179
  characters (+ LONG 289). Lengthen the scene text so it exceeds 500, and the near-limit text so it exceeds 375.

## Recommendations, ranked

1. **Section heading to list gap** (medium). Measured 4 px from the h2 box to the list on Playlists ("Your
   playlists", "Shared with you"). The cause: the app's `:where(section > h2 + *) { margin-top: .25rem }` beats the
   section's flow. The benchmark's "Your uploads" sits 16 px above its list, at the same 24/32 type, and COMPOSITION
   says .75rem. Change: set heading-to-content to .75rem (or match the benchmark's 16 px) in these sections. Shows at
   every width; it's most visible at 1280.
   In `playlists-empty` the rhythm also inverts: h2 to the first line is 4 px, then 12 px to its own follow-up line.
   Wrap the pair in a `.25rem` flow, as `albums-empty` does.
2. **Playlist mosaic with fewer than four covers** (medium). `mosaic()` repeats covers (`arts[i % len]`), so a
   two-cover playlist renders A B / A B, a visible stutter (Kitchen ska and Lovers rock at every width). A coverless
   album leaves a flat base-300 quadrant that reads as a hole, worst at night (Sunday dub). Change: build the grid only
   from albums that have covers. With fewer than four distinct covers, show the first cover full-size, the
   Apple Music and Spotify convention. With none, show the no-cover face.
3. **Open-row action differs between the two pages** (medium). On Albums the row's action disappears while its panel
   is open (`act = open ? ''`; see `albums-edit` and `albums-write` at 1280). On Playlists it stays, with a turned
   caret. These are sibling rows in one ListRow, and COMPOSITION says Save returns focus to the row's action. Change:
   keep the albums action visible while open, as a disclosure with `aria-expanded` and a caret, the same as "Who can
   edit".
4. **Night chosen state in the multiple choice group** (medium). At night the 10% primary tint on base-100 barely
   separates a chosen answer from an unchosen one, and the checked checkbox keeps the grey keyline with a cream check.
   So the check glyph alone carries the state (`playlists-who`, night, 390 and 2560). The group has also dropped the
   recipe's "rule turns `--ink-primary`". Change: give a checked `.choice-many .checkbox` the `--ink-primary` border
   and check. That puts the recipe's primary rule on the box instead of the cell, in both palettes.
5. **Note field height on a phone** (medium). The field's ceiling of 12 lines reaches about 290 px at 320 px
   (`albums-too-long`). That's half an SE screen before the keyboard opens. At desktop, 500 characters fill about 8
   lines, so the ceiling never binds there. Change: `max-height: min(calc(12lh + 1.25rem), 40svh)`.
6. **Menu panel border at night** (low-medium). `.menu-panel` uses `--color-base-content`, so at night it carries a
   cream 2 px rule. Lists, cards, fields, and the choice group carry the `#706a5f` dark keyline (identity spec,
   "Dark keylines"). The mismatch is plain in `albums-admin-edit` at night, where the cream menu sits over a grey-ruled
   list and search field. Change: `border-color: var(--keyline-base)` on `.menu-panel`. The thumbnail's cream rule
   matches the benchmark sleeve, so leave it.
7. **Menu panel anchoring** (low). The desktop Admin panel's end edge sits 12 px past the content column (940 vs 928
   at 1280, 684 vs 672 at 768, 620 vs 608 at 640). The place-bar's negative margin causes it. Change: `end: .75rem` on
   `.menu-panel` inside `.place-bar`.
   The phone panel anchors to the Menu button. Its top border straddles the header's bottom edge by about 2 px, and
   its end floats 48 px in from the content edge (`menu=open`, 390). Change: anchor it to the header row, 8 px below
   the header with its end on the content edge, matching the desktop panel.
8. **Breaks inside a date or duration** (low). At 320 the meta lines break as "Added December / 14" and "1 hr /
   38 min". Change: a non-breaking space inside each date and duration, as the spec already does inside catalog-line
   segments.
9. **Empty sixth cell in the two-column group** (low). With five members, the grid leaves a framed blank cell that
   reads as a missing answer (768 and up). Change: let the last odd answer span both columns, or drop the
   right-column hairline on the empty slot.
10. **Confirm dialog surface** (low; pre-existing app component). `.modal-box` has no keyline and no printed shadow,
    so it is the one stock-daisyUI surface on these pages (`playlists-leave`). Change: give `.modal-box` the printed
    object rule (2 px keyline, 3 px shadow) in components.css. This is a refactor-as-we-go of ConfirmDialog, which the
    app already ships.

## Already right

- Type: page title, section h2, and the 14 px row names (semibold artist, regular album), meta, and note all match
  the benchmark's computed sizes and leading. COMPOSITION says the names are `text-base`, but both pages render
  14 px inside `.list`. That's a doc wording point, not a visual one.
- Two body sizes and one muted ink. The note's full ink against the muted meta makes a clear hierarchy.
- Row: 12/16 padding, the 56 px thumbnail top-aligned with the text column, the 72 px indent shared with the panel,
  1 px base-300 dividers, and the printed list frame. Each row takes only the lines it has (3 or 4), with no reserved
  blanks.
- The record peek is gone from list thumbnails. That answers the owner's note and follows the spec's "Albums" rule.
- Panel: base-200, 12 px padding, aligned with the text column when wide and full width when narrow, .5rem parts,
  `gap-2` actions. It matches the benchmark exactly.
- Note interface: label, hint, field, then the actions. The count appears only near the limit, with no preview.
  It is plain and correct, and it answers the "strange interface" note.
- The row action sits centered on the first text line. The text button becomes an icon at narrow widths.
- Menus: 44 px items with labels measured centered (Members at 146 in a 124 to 168 box). The current item takes
  the 4 px bar, the tint, and semibold. This fixes the owner's dropdown note.
- Header: the second row aligns with the wordmark edge. The current page takes the 4 px primary bar, and Admin
  carries it on admin pages. The Menu fallback appears below 640, and 640 fits five places.
- Underlined page tabs and the search field follow the identity spec.
- Alerts are tinted with an ink border, and section spacing is 2rem.
- Night palette: list keylines, the field fill, and the panel ladder follow the spec. The unchecked checkbox keyline
  is the spec's 3.26:1 value.
- "Remove note" wrapping onto its own line at 320 matches the benchmark's own phone behavior ("Cancel the upload"
  wraps the same way). No change.

## Not applicable

Palette, type faces, the shadow system, and copy wording are out of scope. Motion and hover states were not judged
from stills.

## AI-default check

No. There are no repeated soft-shadow cards; there is one printed list frame with hairlines. There are no all-caps
eyebrows (the scene picker's are harness chrome, not the design). There are no middle-dot meta strings: the meta is
prose with commas. There are no mono data labels, no arrows on links (carets only on disclosures), and no pill
buttons. The one stock-looking surface is the existing confirm dialog (item 10).

## Housekeeping

Playwright MCP wrote `/var/home/glw907/Projects/dubplate/.playwright-mcp/` (3 snapshot YAMLs, untracked) during this
audit. It was not removed, because this audit was read-only. Delete it before staging.
