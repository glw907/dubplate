# Composition spec for the uploader mockup

This sheet rules how the upload page and the covers-and-photos admin page are composed: which daisyUI 5 component
carries each part, the type scale, and the spacing scale. It was written on 2026-12-09, after Geoff's review found the
radio block too tall, the text scattered, and the component library underused. It changes composition only. Geoff's
rulings in the hand-off still stand: one page, one list of rows, the small sleeve whose record goes home, and fixes
that open inside the row.

## Type scale

| Role | Treatment |
| --- | --- |
| Page title | `display page-title text-4xl` |
| Section heading | `display text-2xl` |
| Panel heading inside a row (a picker, a form) | `font-semibold text-base` |
| Row names | artist `font-semibold`, album regular, both `text-base leading-snug` |
| Status line | `text-sm font-semibold` in the tone's ink, or regular `text-sm` when nothing is wrong |
| Explanation and hints | `text-sm`, one muted ink (`opacity-80`), never a third size |

Two sizes carry all body text: `text-base` for names and the page intro, and `text-sm` for everything that explains.

## Spacing scale

| Between | Space |
| --- | --- |
| Page sections | `2rem` (`flow` at the page level) |
| A heading and its content | `.75rem` |
| Parts inside a row | `.5rem` |
| Buttons in a group | `gap-2` |

## The upload row

- The sleeve sits at the left. The names, status, and progress form one text column beside it.
- Everything a row says beyond its status goes in one detail panel under the row (`bg-base-200 rounded-box p-3`). On
  a wide row the panel lines up with the text column. On a narrow row it spans the row's width, and its own background
  marks it as part of the row.
- Progress uses daisyUI's `progress progress-primary` with a value. While the server checks or looks something up, it
  uses `progress` with no value, which daisyUI animates as indeterminate.
- A row's actions are one wrapping group: the primary action is `btn btn-primary`, and the others are `btn btn-ghost`.
  No action stands alone on its own line.

## Before upload

- Each album is a `list-row` in a `list`. The row holds the name and size, an "Add as" `select` with three answers
  (An album, Unlisted music, Separate tracks), and a `dropdown` menu for the rarer actions: a different source and
  removing the album. The loose "Add as unlisted music instead" button goes; the select carries that route.
- The source question is a `fieldset` with a `fieldset-legend` and a hint. Its seven answers are picture tiles
  (Geoff, 2026-12-09, after a select, a button group, and a sentence were shown): radio inputs inside labels, each
  with a Phosphor bold icon at 18 px and a short label. Phone: one column. Tablet width and up: two columns. A tile is
  a thin `border-base-content/25` field at `min-h-11` with medium-weight text. The chosen tile takes a primary border,
  a 10 percent primary tint, and a primary icon, and its text keeps its weight, so it never changes width. Stacking
  follows the design-system consensus that vertical lists scan best (USWDS, GOV.UK, Maersk, Spectrum).
- The labels are short, parallel answers to "Where did this music come from?": Paid download, Free download, My CD,
  My vinyl or tape, My recording, A gift, Other. They replace the group-scale spec's seven answer texts as labels only;
  the stored answers are unchanged. Geoff allowed the rewording ("This will probably mean massaging the text").
- The store-name field appears only after "Bought as a download". The note field appears only after "Other". That's
  what the October design asks for.
- When 14b adds collections, "Add to" is a second `select` beside the source question.

## The picker

- It's a detail panel with the panel heading, the shared-picture line, and a tile grid of radio-labelled images.
- Upload your own is a `file-input`, not a button that looks like one.

## The admin page

- Each order list is a `list` of `list-row`s: number, name, up and down buttons, and a `toggle` in a 44 px label.
- "Sources and their terms" is a `list` with one `list-row` per source: the name, its note, and its account actions.

## The control system

`controls.html` is the specimen sheet: every control both pages use, in both palettes and every state. These rules hold
for every dubplate surface, not only this page.

- Three tiers by what a person does. Raised, to press: buttons, the printed card with its hard shadow. Level, to
  choose: the identity's 2px keyline rule, flat, with no fill and no shadow. Recessed, to type or open: fields,
  selects, and the file input, with the rule, the inset shadow, and the field fill.
- One choice control takes one frame. A group of answers shares one 2px keyline frame, with hairlines between the
  answers, the way every framed list takes the printed object rule. Separate boxed tiles stack into a heavy column.
- One recipe per state. Chosen: the rule turns `--ink-primary` over a 10 percent primary tint, with a check where
  the answer sits in a group. Focus: the identity's 2px `--ink-primary` outline at a 2px offset. Hover: a 6 percent
  ink tint. Disabled: faded, with a not-allowed cursor. A chosen picture keeps its printed frame, which turns
  primary with its shadow and gains a check in the corner.
- The surface ladder, in OKLab lightness. Day: the row panel (base-200) sits 0.041 below the page and the field
  0.034 above it, an even step each way. Night: the field sits about twice the day step above the page (Material
  pairs tones 98 to 90 with 6 to 22), and 0.040 above the night panel, which is lighter than the page. The field
  fill is base-100 mixed 45 percent into white by day and 91 percent at night: 1.11:1 and 1.23:1 against the page
  (Geoff picked B of three steps, 2026-12-09). The 2px rule, not the fill, marks the control.
- Placeholders are base-content at 66 percent (5.4:1 on the field), above the identity table's 62 percent, which
  measured 4.49:1 here.
- Alerts are tinted panels with a border in the tone's ink; solid red stays reserved for the primary action.
- The record slides home in 300 ms. The theme cross-fade and the indeterminate progress bar are the only other
  motion, and all of it stops under `prefers-reduced-motion`.
