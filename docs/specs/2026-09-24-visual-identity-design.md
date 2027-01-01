# dubplate visual identity

Status: revision 1.4, 2026-12-09, drafted from a live design session with Geoff. It awaits his
review. Revision 1.1 answers the 5c-ii accessibility review's warnings 4-6: a complete ink layer
that passes on every surface, one focus-ring color, and the toggle's mechanism. Revision 1.2 folds
in the craft fixes from a three-lens refinement audit ("Refinement" below). Geoff closed the
identity work on 2026-09-25; the items under "Open for rung 7" were shown but not ruled. Revision
1.3 lands three owed errata (2026-09-25): Permanent Marker's license, a mistyped design-language
rule citation, and the header focus ring's halo. The `cleanup-web` pass (2026-11-16) rewrote the touch-target rule: a plain
`.btn` carries the 44px target, and `.btn-sm` is not paired with `min-h-11`. Revision 1.4 (2026-12-09) takes the
control system and the setup-page rule from the uploader mockup's composition spec ("Refinement"
below) and settles three items that "Open for rung 7" listed. This spec authors the look that the web surface standard
(`2026-09-12-web-surface-standard.md`, W below) leaves open in W1.1 ("Rung 7 authors the look"),
and it lands inside the mechanisms the design-language standard
(`2026-09-07-design-language-standard.md`, DL below) already fixes. It decides the palette, the
type, the mark, how albums and photographs appear, the component layer that keeps dubplate from
reading as a stock DaisyUI app, and the copy register. It does not change a mechanism. Where a
choice touches a W or DL clause, the section says which one.

The direction in one sentence: a warm record shop crossed with a 1960s and 1970s dub studio,
built from the physical world of records (labels, sleeves, run-out grooves, catalog numbers,
darkroom prints), and never from wordplay about it.

The session's mockups live in `.superpowers/brainstorm/` (gitignored). The figures committed
beside this spec contain no third-party album art. The research behind the photography section
is in `docs/research/2026-09-24-identity-photos/`.

## Owner rulings

Geoff made every ruling below on 2026-09-24, in order.

1. The direction is the record-shop "label" look, with a 1960s and 1970s dub-studio feel.
2. Albums appear as a sleeve with the record peeking out.
3. Depth is a hard printed shadow plus paper grain on sleeves.
4. Copy is plain and warm. Record-shop puns are out, and the login heading is the group's name.
5. The login page shows a rotating period photograph as a warm, grainy black-and-white print.
6. Photo captions sit on a film edge.
7. The photo rotation leans on deep cuts. Its core is reggae, dub, dancehall, and ska, plus punk
   and protopunk, and it spreads out from there, internationally. There is at most one image per
   headline artist, and only one Bob Marley image.
8. A dark theme exists: the label printed in reverse.
9. Shipped photos carry only licenses that permit redistribution. Operators add their own photos,
   and non-commercial photos never ship in the binary.
10. The mark is a record with a smooth lead-in and run-out, track bands at large sizes, and a
    38% label.
11. dubplate must not read as a generic DaisyUI app, so it adds the component layer described
    below. Its shadows are small, hard-edged, and printed at reduced strength.
12. Badges are squared outlines, except the count of what waits on an admin.
13. Photos also appear on a credits gallery, the empty library, and error pages.
14. Photo curation, including flyers and zine covers, is a separate pass with no fixed cap.

## Themes

The two-axis model in DL stays. One structural match block, `dubplate`, composes with two
palettes, `label` and `label-night`, giving the composed identities `dubplate-label` and
`dubplate-label-night` (DL R3.6). Pass 5c-ii's Task 4 lands these values as data files. The
build conductor committed the draft at `docs/research/2026-09-24-visual-identity-draft-tokens.md`,
and this section supersedes it.

The `dubplate` match block sets every corner square, including selectors (the 2rem selector
radius from the first draft is withdrawn):

```css
--radius-selector: .25rem; --radius-field: .25rem; --radius-box: .25rem;
--size-selector: .25rem; --size-field: .28125rem;
--border: 2px; --depth: 0; --noise: 1;
```

`--size-field` is `.28125rem` so a default button measures 45px and clears DL R3.7's 44px touch
floor. The value is one of the steps DaisyUI's theme guidance offers for larger fields.

The `label` palette (`color-scheme: light`):

| Name | Value | Content |
|---|---|---|
| base-100 / 200 / 300 | `#f4ead3` / `#eadcbc` / `#dccaa3` | base-content `#1f1b16` |
| primary | `#c1352b` | `#fff6ea` |
| secondary | `#e0a526` | `#1f1b16` |
| accent | `#2f6b3a` | `#f4ead3` |
| neutral | `#1f1b16` | `#f4ead3` |
| info | `#2e5f8a` | `#ffffff` |
| success | `#2f6b3a` | `#ffffff` |
| warning | `#e0a526` | `#1f1b16` |
| error | `#a8261d` | `#ffffff` |

The `label-night` palette (`color-scheme: dark`):

| Name | Value | Content |
|---|---|---|
| base-100 / 200 / 300 | `#1c1916` / `#24201c` / `#342e28` | base-content `#efe4cc` |
| primary | `#c1352b` | `#fff6ea` |
| secondary | `#e5ad33` | `#1c1916` |
| accent | `#5a9e66` | `#1c1916` |
| neutral | `#110f0d` | `#efe4cc` |
| info | `#6d9cc7` | `#1c1916` |
| success | `#5a9e66` | `#1c1916` |
| warning | `#e5ad33` | `#1c1916` |
| error | `#e0604f` | `#1c1916` |

Every fill and its content color pass 4.5:1 in both palettes, and base-content passes 10.6:1 or
better on every base. The semantic colors are fills. Text set in a semantic color never uses the
`--color-*` value; it uses that color's ink, and every ink passes 4.5:1 on base-100, base-200, and
base-300, so no component needs to know which surface it sits on:

| Ink | `label` | `label-night` | Worst case (base-300) |
|---|---|---|---|
| `--ink-primary` | `#9d2f26` | `#ec7b6a` | 4.54 / 4.85 |
| `--ink-accent` (also success) | `#2d6136` | `#66a46e` | 4.53 / 4.53 |
| `--ink-info` | `#2d5a81` | `#6d9cc7` | 4.50 / 4.61 |
| `--ink-error` | `#a4261d` | `#e37866` | 4.53 / 4.56 |
| `--ink-warning` | `#754f00` | `#e5ad33` | 4.53 / 6.61 |

`label` secondary and `label-night` neutral are fill-only and carry W2.6's exception marker, which
reads "never text, never a focus or selector indicator". Neutral is the header bar and the shadow
color. Links, red text, and badge ink use the inks above.

Every focus ring, on every focusable element, is a 2px outline. On the page and inside a menu it is
`--ink-primary` at a 2px offset. This overrides DaisyUI's per-button `--btn-color` outline, so a
fill-only or low-contrast fill never becomes a focus indicator. `--ink-primary` clears the 3:1
focus-appearance floor on the three bases (4.54:1 or better). On `label`'s neutral header bar it
measures 2.34:1, below the floor, so a control on the bar takes the bar's own ink instead,
`--color-neutral-content`, day and night: 14.31:1 on `label` and 15.15:1 on `label-night`. The ring of a
place or of the member's name takes a -4px offset, inside its box, which touches the bar's edge.
Checkbox, toggle, and radio modifiers never take a
fill-only color.

A `label-night` primary fill measures 2.94:1 on base-200 and 2.43:1 on base-300. A primary
button is identified by its label text, which passes 5.15:1 on the fill, so the fill's own
contrast against the surface is not what identifies the control. The 5c-ii accessibility review
confirms or refutes that reading before 5c-iii builds; if it refutes it, a primary button on
base-200 or base-300 in `label-night` takes a 2px `--ink-primary` keyline.

The inks live outside the DaisyUI blocks, so DL R2.1's 21 names are unchanged (W2.6). Pass 5c-ii landed `--ink-primary` and `--ink-warning` from the draft; this table supersedes both values in `label` and adds the other three inks.

With no cookie, the server stamps `dubplate-system`, whose stylesheet carries `label` values
unconditionally and `label-night` values under `@media (prefers-color-scheme: dark)`. The
adopter-facing setting is `DUBPLATE_THEME_PALETTE=system`. Every document carries
`<meta name="color-scheme" content="light dark">`. The theme-color metas use neutral:
`#1f1b16` for light and `#110f0d` for dark, as a `media` pair when following the system, and
as one value matching the stamped palette when the cookie overrides it. The theme menu is
an icon button in the signed-in header, before the member's name. The icon is the theme on the page, a sun or a
moon, and the button's name is "Theme". Its items are Light, Dark, and Match device, with a check mark
beside the one in force. Everyone starts on the server's default, which is Match device unless
`DUBPLATE_THEME_PALETTE` names another. Sign-in pages have no theme menu. A choice restamps the page at
once and writes `label`, `label-night`, or `system` to the `__Host-dubplate_theme` cookie, and the server
stamps `data-theme` from it on the next render. Match device never clears the cookie, because a page with
no cookie takes the server's default. It also puts back the `media` pair of theme-color metas. The menu is
never a DaisyUI `.theme-controller`: that input switches palettes through a `:has()` branch the inks don't
follow, and DL R4.6 already bans the pattern.

The signed-in header has one row from 60rem (960px) up and two below it. The one row holds the mark and
wordmark, then Add music, Your albums, and Playlists, then the theme menu and the member's name at the far
end. It is 60rem wide and shares the page's center line, because the 40rem page measure leaves a name about
58px beside three places. Below 60rem the places take a second row and the bar keeps the page's measure.
The Tab key follows the one-row order at every width.

The name opens a list of links: App passwords, Report a problem, then an admin's pages under "Run the server",
then Sign out.
The button says "Account" until the name arrives, and when it can't be read. A long name ends in an ellipsis
on screen and keeps its whole text for a screen reader. In the menu, daisyUI's active fill marks the page.

For an admin the server counts what waits for, the menu opens with "Waiting on you" under "Music", and App
passwords and Report a problem stand under "Settings". The count is a solid red mark, `.nav-count`, beside the name and at the end
of that link. A screen reader hears it after the name, as ", 3 waiting on you". At 0 the marks go and the link
stays. A member's menu has neither the link nor the two titles.

The place you are on stands on a black rectangle, `--color-bar-current`, with a 5px primary line along its
foot, in full ink and bold. So does the name when the page is one of its menu's. The black is only 1.23:1 on
`label`'s bar, so the line, the weight, and `aria-current` say it too. In forced colors the place takes an
outline. The other places are the bar's ink at 78 percent; under the pointer or the keyboard they underline
and tint.

## Type

Three OFL faces, embedded as three woff2 files under DL R5. Work Sans is one variable file, and
IBM Plex Mono ships one weight (400), so the three together take three of R5.5's four files:

| Face | Role |
|---|---|
| Alfa Slab One | Page titles and section headings (h1, h2), and the wordmark. Never body copy, never below the h2 size. |
| Work Sans | Everything else: body, labels, controls, and h3 and smaller headings in semibold. |
| IBM Plex Mono | Data only: catalog lines, durations, badges, photo captions, and technical metadata. |

A fourth face, Permanent Marker (Apache-2.0), is permitted in exactly one place: the album title
handwritten on the cream label of a record whose album has no cover art, the way an engineer
labels a test pressing. It never appears in the chrome, the wordmark, or headings. It is
the fourth and last woff2 file R5.5 allows, so no further face can join without a DL
erratum.

## The mark

The mark is a black record with a red label, drawn from the physical record rather than a
generic disc glyph. The wordmark "dubplate" sits beside it in Alfa Slab One, lowercase.

![The mark on the dark header, on the light page, and at 200, 64, 32, and 16 pixels](2026-09-24-visual-identity/mark.jpg)

The geometry, in a 32-unit view box, is committed as three SVGs beside this spec:

- A 15.2-unit disc of smooth vinyl (`#0b0a09`) with a cream rim at 55% opacity. The rim keeps
  the record's edge readable on a black header.
- A grooved band (`#302a25`) from radius 13.7 in to the run-out, with twelve fine grooves. The
  smooth lead-in outside it and the smooth run-out inside it are darker, which is what makes the
  circle read as vinyl.
- A red label at 38% of the record's diameter (radius 5.8) and a smooth spindle hole.
- Three dark track bands in the grooved band, spaced unevenly like real song lengths.

The mark renders at three detail levels: `mark-large.svg` (56px and up, with track bands),
`mark-medium.svg` (21 to 55px, grooves without bands), and `mark-small.svg` (20px and below:
the disc, band, run-out, and label only, with a larger hole). The favicon is `mark-small.svg`
with a 32px PNG fallback. No lettering ever appears inside the mark; lettering turns to a smudge
at small sizes.

## Albums

On the album grid, each album is its full, uncropped cover as a square sleeve, with the record
peeking out of its right side. On hover or keyboard focus, the record slides further out and
turns. On a phone-width grid, the record peeks from the top edge instead, so each album keeps a
square footprint. The record inside the sleeve uses the mark's treatment: lead-in, grooves,
run-out, and a label in one of the palette's inks. On `label-night`, that treatment is what
keeps the record visible against the dark ground.

An album with no cover art gets a plain die-cut sleeve in base-300, like the sleeve a test
pressing ships in. The record sits fully inside it, centered, and its cream label shows through
the sleeve's centered hole with the title handwritten in Permanent Marker. This is the one use
of the marker face. The die-cut hole replaces the peek as the sign that a record is inside;
hover and focus still slide the record out. In dense lists, the no-art thumbnail is a base-300
square with a small cream label.

Dense lists, such as search results and the "Recently added" list, use a plain square cover
thumbnail. A record is illegible at list-row size, so it appears only where it has room.

## Depth and surface

The whole surface prints rather than floats. Every raised element uses a hard-edged offset
shadow in the neutral ink at reduced strength, with no blur:

| Element | Shadow |
|---|---|
| Buttons | `2px 2px 0` of neutral at 55% |
| Cards, alerts, and album sleeves | `3px 3px 0` of neutral at 45% |
| On `label-night` | the same offsets in black at 65% (buttons) and 60% (cards) |

A pressed button translates 2px down and right into its shadow, so the shadow collapses.
Ghost buttons carry no border or shadow. Album sleeves add a paper grain: an SVG fractal-noise
overlay in mid-gray at about 20% alpha, which reads the same on black and white covers. A
blend mode is not used, because overlay and soft-light leave pure black and pure white
untouched. DaisyUI's `--noise: 1` covers the controls themselves.

These rules are component CSS, not theme variables, and they belong to pass 5c-iii.

## Component layer

![Stock DaisyUI against dubplate's component layer, in both palettes](2026-09-24-visual-identity/components.jpg)

These devices are what separate dubplate from a stock DaisyUI app. Each is borrowed from the
physical world of records, and each keeps DaisyUI's own markup and classes (W5's component
contracts are unchanged):

- Controls carry a 2px border in base-content. Inputs add a faint inset shadow. Focus is a 2px
  primary outline at a 2px offset, on every focusable element outside the header's bar, which
  has a light ring (see "Themes").
- Badges are squared outlines: IBM Plex Mono, uppercase, letter-spaced, a 2px border in the
  status color, and a transparent fill. Warning badges on `label` use `--ink-warning`. The count mark,
  `.nav-count`, is the exception: round, solid primary, in Work Sans figures at 12px and weight 700.
- Tabs are daisyUI's `tabs-border`, underlined rather than boxed. The tab strip sits on a 2px
  base-content rule, and the active tab carries a 4px primary bar beneath it, the tab's whole
  width. The other tabs take the muted ink, base-content at 80 percent.
- Page titles sit over a label rule: a 3px line above a 1px line, the way 1960s labels framed
  their type.
- Each album carries a catalog line in mono uppercase, such as
  `DBP-0412 · FLAC 16/44.1 · 11 TRACKS · 1977`. The number derives from the album's store
  identity. Rung 7 fixes its exact format.
- Tracklists are typeset like a sleeve's back cover: the track number in mono, the title, a
  dotted leader, and the duration in mono. They replace the striped table.
- A row is `ListRow` in a plain list, `<ul role="list" class="list rows">`: the picture, the
  words, and the actions at the end. Thin base-300 lines part the rows, with no frame, corner,
  or shadow. What a row opens is a recessed base-200 panel under it, as wide as the row. In a
  list under 32rem wide the actions sit under the words. A row that needs the member has a 4px
  bar at its start in the warning or error ink, with 1rem of space beside it.
- A page's part is a `Section`: a slab heading in the display face, with a line such as a count at
  its end, over a list or a form. The heading names the part and takes focus from script.
- Icons come from Phosphor in its bold weight (MIT), so their stroke matches the slab type and
  the 2px borders.
- Touch targets come from `--size-field`, which sizes buttons, inputs, and selects alike. At
  `0.28125rem` and the default 16px root, a plain `.btn` measures 45px, over the 44px comfort
  floor (WCAG 2.5.5, the AAA target; the AA floor in 2.5.8 is 24px), for every plain button at
  once. `.btn-sm` computes to eight times the token (36px), so it is not used where a touch
  target is wanted, and no control pairs it with `min-h-11`. Set the token in every theme block.
- An alert holds at most an icon and one content wrapper. DaisyUI 5's `.alert` is a grid with one
  column per direct child, so a heading, paragraphs, and buttons placed directly in it render as
  side-by-side columns, and `flex-col` on it does nothing. Put the heading, paragraphs, and
  buttons in one `div` that carries the flex classes. Do not use `alert-vertical`, which also
  centers the text. An outcome alert shown after an action needs announcing: the layout's live
  regions or `role="status"` carry that.
- A horizontal `.steps` row shares one grid row across its steps, so a wrapped sublabel pushes a
  shorter neighbor's label down off the common baseline. Wrap a bare-text label in a `span`, give
  each step's content block `self-start`, and pick the breakpoint from the column's width rather
  than the viewport's.

## Photography

A period photograph appears on four surfaces: the login page (as a rotation), a photo credits
gallery, the empty library, and error pages. It never appears on everyday pages such as the
album grid, where the covers are the pictures.

![The login page with a period photo in the silver-print treatment and a film-edge caption](2026-09-24-visual-identity/login.jpg)

Every photo prints as a warm-toned black-and-white silver print, applied at render time in CSS
so the shipped file stays unmodified (which keeps a CC BY-SA photo's share-alike duty scoped to
that one file). The treatment is an SVG color filter from grayscale to a warm ink-and-cream
tone curve, a light vignette, and a coarse film grain overlay.

The caption sits on a film edge: a black carrier border around the photo, with the subject,
band, and year printed in the top edge and the photographer and license in the bottom edge,
in small uppercase IBM Plex Mono. The caption never overlaps the image, so it stays readable on
any photo.

The login page is a two-column split on wide screens: the photo on the left, and on the right
the mark and wordmark, the group's name as the heading, one email field, and the sign-in button.
On a phone, the form comes first, and the photo appears as a shorter band above it or is
omitted.

Error pages pair a plain sentence with a photograph of a closed club, such as a club's final
night or its shuttered front. The empty library pairs a photo with a plain first step: "No
albums yet. Upload the first one."

### Curation rules

The photo curation spec (`2026-09-25-photo-curation-design.md`, revision 2.2) is the later ruling on
curation, licensing, and the manifest. Where the two differ, it wins; its last section lists the
differences.

The rotation is curated, not collected. The target is 100 or more photos, reached by a
separate curation pass that this spec briefs:

- The core is reggae, dub, dancehall, and ska, plus punk and protopunk. Everything else spreads
  out from there, internationally: jazz, blues, mod, garage, outsider artists, rockabilly, early
  hip-hop and go-go, and scenes from Africa, Latin America, the Middle East, and Asia.
- Deep cuts beat headliners. There is at most one image per headline artist.
- Live, crowd, club, studio, sound-system, street, and record-shop scenes beat posed portraits.
- Places count, in any year: studios, clubs, landmarks, and sound-system rigs.
- Show flyers and zine covers join the pool, with DC hardcore flyers first. A flyer is artwork,
  so its license must come from the artist, not only the photographer.

### Licensing

Only these classes ship in the binary: public domain (with its jurisdiction recorded, and US
status checked), CC0, CC BY, CC BY-SA, and the Free Art License, which is treated like
CC BY-SA. The research found that NC-licensed images would block packaging by Debian and
Fedora's main archives, so they never ship in the binary. They may go in an optional photo
pack that an operator opts into.

Every shipped photo has a manifest entry with its title, subject, place, year, photographer,
source URL, license, and license URL. The manifest generates both the film-edge captions and a
CREDITS file, which together satisfy CC BY's attribution. The curation pass verifies each
license on its source page, never from an aggregator's field alone. It also rejects any upload
whose "own work" claim credits someone else, because the uploader may not own the license it
granted.

An operator can add photos to their own server's rotation, with their own captions. A private
group server showing photos its operator chose is the operator's decision, and the project
never redistributes them.

## Copy

dubplate's copy is plain and warm, written to the Microsoft editor standard (W1.2). The identity
lives in the visuals and the photographs, so the copy carries no record-shop puns. The login
heading is the group's name, such as "The Hollies Road library", with "Sign in with your email.
We'll send you a link." beneath it. Headings and empty states use plain sentences, such as
"Recently added" and "No albums yet." W1.4's refusals stand: a reject reason, a security notice,
or a destructive confirm is never playful. Ruling 4 withdraws W1.3's vocabulary illustrations
("Nothing cut yet", "Pressed and filed").
Record 0071 sets who acts in a sentence: "dubplate" for the software, lowercase even to open one, the site name for a library's rules, and "this library" for a place.

Copy never hardcodes the admin's name. When it sends a member to the admin, it names the first
admin on the roster, by the display name and address the unknown-address answer carries, and with
no admin on the roster it says nothing about a person.

## Refinement

A felt-refinement audit graded a specimen page built from this spec's tokens and CSS, through
three read-only lenses (typography and rhythm; color, surface, and depth; interaction and
states). Most knobs came back already right: the slab ladder, the 4px spacing grid, the line
weights (1, 2, 3, and 4px, each with one role), the mark's optical centering on the wordmark,
and the depth system. The ledgers and the refined specimen are in
`docs/research/2026-09-24-identity-refinement/`. These fixes are part of the spec:

| Area | Rule |
|---|---|
| Display type | `.display` line-height 1.1 and `text-wrap: balance`. The tracklist heading is an h2 in the slab face, like "Recently added". |
| Body copy | `text-wrap: pretty` on paragraphs and alert text, so no line ends on one word. |
| Mono sizes | Three sizes only: 11px (badges, film edge), 12px (catalog line), 13px (tracklist numbers and durations). |
| Mono tracking | `.08em` for label caps (badges, catalog line, column heads); `.14em` for film-edge print. |
| Typographic marks | Curly quotes and apostrophes in all product copy. Catalog-line segments keep a non-breaking space inside each segment and before each separator. |
| Tracklist | Track numbers right-aligned in a `2ch` column; each row carries visually hidden "Track" and duration labels for screen readers. |
| Film edge | The caption wraps rather than clipping, so the credit is never truncated. Its ink is `color-mix(in oklab, var(--color-secondary) 85%, #0b0a09)`, and the carrier uses the vinyl black `#0b0a09`. The photo's `alt` is empty, and the film-edge caption is its text alternative. |
| Framed objects | A framed object takes the printed object rule (2px base-content border, 3px shadow). A list of rows takes no frame. Three radius values: 2px for printed covers and thumbnails, `.25rem` for controls and cards, 0 for rules and the film edge. |
| Dark keylines | On `label-night`, base-surface objects (default buttons, cards, framed lists) take a `#706a5f` keyline (base-content 40% into base-100, 3.26:1); color-filled objects (primary buttons, alerts) take black. |
| Selection | `::selection` is highlighter gold: `color-mix(in oklab, var(--color-secondary) 45%, var(--color-base-100))` with base-content text. |
| Placeholders | Placeholder text is base-content at 66 percent in both palettes (5.4:1 on the field), replacing the earlier 62 percent, which measured 4.49:1. |
| Control tiers | Three tiers, by what a person does. Raised, to press: buttons and the printed card with its hard shadow. Level, to choose: the 2px keyline rule, flat, with no fill and no shadow. Recessed, to type or open: fields, selects, and the file input, with the rule, the inset shadow, and the field fill. |
| One frame | One choice control takes one frame. A group of answers shares one 2px keyline frame with hairlines between the answers. Separate boxed tiles stack into a heavy column. An answer may carry one muted line under its label that says what choosing it does. |
| Destructive confirm | The dialog's last button is an outlined error button, and the first, which keeps things as they are, takes focus. A sentence saying what is lost sits under the question and is the dialog's description. |
| State recipes | Chosen: the rule turns `--ink-primary` over a 10 percent primary tint, with a check where the answer sits in a group. Disabled: faded, with a not-allowed cursor. A chosen picture keeps its printed frame, which turns primary with its shadow and gains a check in the corner. "Interaction" holds hover, press, and focus. |
| Surface ladder | In OKLab lightness. By day, the row panel (base-200) sits 0.041 below the page and the field 0.034 above it. At night, the field sits about twice the day step above the page and 0.040 above the night panel, which is lighter than the page. The field fill is base-100 mixed 45 percent into white by day and 91 percent at night: 1.11:1 and 1.23:1 against the page (Geoff chose the second of three steps, 2026-12-09). The 2px rule, not the fill, marks the control. |
| Alerts | Tinted panels with a border in the tone's ink. Solid red stays reserved for the primary action and the count of what waits on an admin. |
| Setup pages | Every outside service that needs an account gets its own page, "Set up <service>", reached from **Set up** or **Change** on Covers and photos (Geoff, 2026-12-10). It is a page, not a dialog, because the admin leaves dubplate for the service's site mid-task and a credential change may send them through a fresh sign-in. Every page has the same seven parts, in order: a back link to Covers and photos; the title with one sentence on what dubplate does with the service and what it takes; a sign-in check on arrival, a warning alert when the last sign-in is too old to save a credential; the source's license note in a row panel with its terms link; numbered steps in the admin lists' mono number column, one action a step, with the service's own screen labels in bold, links that leave dubplate marked with an icon and "opens in a new tab" for screen readers, a read-only value joined to a **Copy** button, side notes in muted text, and each gotcha as a tinted warning at its step; "Connect it", the fields with their expected shapes as hints, then **Save and check**, which tries the credential with the service before saving, and **Cancel**; and errors at the field when the browser can tell, or as an error alert above the fields when the service refuses. Success returns to Covers and photos with a success alert. Connecting never turns a source on. |
| List numerals | A numbered or ranked list marks each row with one numeral, the `list-number` utility in the component layer: mono and tabular, semibold at 15px, and start-aligned so every numeral sits on the list's own left edge, flush with the rules and headings above it, not right-aligned in a gutter or set small and light. The step text, side notes, copy field, and warning of a step share one inner edge to its right. A new list takes the utility, and `web/scripts/gates/list-numerals.ts` fails a numeral that hand-rolls its own type (Geoff, 2026-12-12). |

## Interaction

Every control answers the pointer and the keyboard by its kind.

| Kind of control | Hover | Press | Keyboard focus |
| --- | --- | --- | --- |
| A link | Underlines | Nothing more | Ring, and the underline |
| A place on the header bar, the member's name included | Underlines and tints | 14 percent | Ring, tint, and underline |
| The place you are on | Underlines | Nothing more | Ring, and the underline |
| A line in a list or menu, a flat button, a tab | Tints: `currentColor` at 8 percent | 14 percent | Ring, and the tint |
| A menu link | Tints and underlines | 14 percent | Ring, tint, and underline |
| A raised button | daisyUI's darker fill | Moves 2px into its shadow | Ring |
| An object that opens | Moves, over 300 ms | Nothing more | Ring, and the move |
| A tile with its own fill, such as a choice | The tile token: ink at 8 percent into base-100 | Nothing more | Ring, and the fill |
| A picture tile | Brightens | Nothing more | Ring |
| A table row | daisyUI's `row-hover`, only when the row opens something | Nothing more | Ring on its link |
| Toggle, select, checkbox, file input, text field | None | None | Ring |

The ring is a 2px `--ink-primary` outline at a 2px offset, and on the header bar it is `--color-neutral-content`.
Tabs, album figures, and list rows take a
pointer cursor. Header nav links, the theme menu's button, the name, and both menus' items meet 44px.

| Rule | Value |
| --- | --- |
| A change of state | 200 ms, Tailwind's `ease-out`, `cubic-bezier(0, 0, 0.2, 1)` |
| An object's movement | 300 ms, `cubic-bezier(0.2, 0.7, 0.2, 1)`, the shipped slide |
| Icons and carets | Never move; a caret flips at once |
| Hover | Only inside `@media (hover: hover)` |
| Loops | Only an indeterminate progress bar and a spinner |
| Reduced motion | Nothing moves, and no delay is left |

The record slides home at an object's length. No shipped object opens by moving and no table row
opens anything, so those two rows wait for the library pages. The items of the theme
menu and the name menu tint as a line in a menu does, and the name menu's links underline. Add music's menus still take daisyUI's fills until they
are rebuilt. The theme cross-fade is ruled and not yet built. The tokens live in
`web/src/lib/themes/interaction.css`, and the `component/interaction` rows hold seven controls to
these tables in a browser, day and night.

## Open for rung 7

These remain for rung 7, whose uploader and album pages are already Geoff's scheduled design
review. Each follows the rules above. Geoff ruled the phone header, the tinted alerts, and the
theme cross-fade (revision 1.4). "Refinement" holds the alerts, and "Interaction" names the cross-fade.
The list view below was shown but not ruled, so rung 7 presents it for a verdict rather than
building it as settled.

- A library list view beside the grid: a Grid and List switch, and a catalog-index list with
  mono column heads and a catalog-number column.
- Library filtering, designed from the prior-art study at
  `docs/research/2026-09-24-library-filtering-prior-art.md`: facets with live counts
  and include and exclude, OR within a facet and AND across facets, a beets-style query line kept
  in sync with the controls, URL state, and saved views. The mocked row of dropdowns is a
  placeholder, not the design. The study maps each facet to the rung 9 column that supplies it.

- The album page: the large sleeve and record, the tracklist, the catalog line, and a small
  inscription in the record's run-out area naming who added the album and when, the way
  pressing plants etch matrix numbers into the dead wax.
- Phone layouts: the top-peek album grid and the stacked login.
- Motion: the record's turn (W5.10).

The photo curation pass is separate from rung 7. Its inputs are the research reports named at
the top of this spec, including the photographer outreach list, whose strongest leads for the
reggae half are Beth Lesser and the British Culture Archive's People's Archive.
