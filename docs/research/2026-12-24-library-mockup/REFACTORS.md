# CSS and daisyUI work for the `library` spec

From the 2026-12-23 polish round. daisyUI 5.8.3 is installed and is the latest release. Rule (Geoff): a daisyUI component
first, then a shared dubplate class, and new CSS only when neither can do it. The interface must work on phones and iPads,
and in Firefox, Safari, and Chrome (Geoff).

## The builder's parts

| Part | Built from |
| --- | --- |
| Track list, library songs | `list`, `list-row`, `list-col-grow`, with a new shared `list-dense` |
| Row, Order, and playlist menus | `menu` in a popover `dropdown`, `kbd` |
| Undo notice, duplicate question | `toast` holding `alert`; the question takes focus and never times out |
| + on a cover | `indicator` with `btn btn-square btn-sm` |
| Library on a phone | `modal` on a native `dialog`; the same content is a plain region from 44rem up |
| Share, details | `ChoiceGroup`, `fieldset`, `input validator`, `textarea` |
| Undo and redo hints | `tooltip`, only for a mouse |
| Covers and the sleeve | `Thumb`, and `Sleeve` with a covers mosaic |
| No daisyUI answer | dragging, the "New songs go here" line, the added-row highlight, the scrollbar gutter |

## Shared layer: take in this spec

1. Name four repeated mixes in `surface.css`: chosen tint, hover tint, hairline, muted ink. `text-muted` replaces `opacity-80` (25 lines).
2. `.leader`, shared by `Tracklist.svelte` and the playlist.
3. The current menu item: one rule replaces the nine-utility chain at `SiteHeader.svelte:102`.
4. `Menu.svelte` moves to a popover: the browser handles Escape and outside presses, daisyUI places it, and it flips near an edge.
   It still sets `aria-expanded` and closes when focus leaves. The phone's site menu needs its own anchor. Without anchor
   positioning (Firefox before 147, Safari before 26) daisyUI centers the menu over a dimmed page.
5. `ViewTabs` and `.page-tabs` become `tabs tabs-border` (0 px difference measured).
6. One rule gives any `aria-invalid` field the error border; four forms lack it today. A visible fix.
7. `ChoiceGroup`'s several-answers grid stops at two columns, so no cell is left empty.
8. Drop: the second error class at `login:129` and `members:260,279,302`, `DropTarget`'s scoped frame, `items-stretch` in `PasswordField:37`.
9. One home each: the thin progress bar, the row panel, the 44 px link, the switch target.
10. `PageShell` gets a `wide` measure (84rem) that the header shares, and a `split` breakpoint (44rem) sits beside `xs`.
11. Correct the kill-switch comment at `daisyui-overrides.css:10` and the "5.8.1" citations in files the work touches.

## File in BACKLOG

`ListRow` on `list-row` (the panel narrows); one divider style across lists (#278); one turning caret (#275); whether the
unused `btn-outline` and `btn-dash` rules stay.

## What the build must hold

Keyed rows and a named focus target after every action; one live region; drafts that survive a list change; no move commands
in a sorted view; a hold of about half a second to drag from the library by touch, and at once from a row's handle.
`test.mjs` holds these as checks. The repo's rendered checks launch Chromium only, so the spec adds Firefox and WebKit.

A sheet that opens on a phone takes focus on its heading, and closing it returns focus to the button that opened it. `rtest.mjs` holds this.
