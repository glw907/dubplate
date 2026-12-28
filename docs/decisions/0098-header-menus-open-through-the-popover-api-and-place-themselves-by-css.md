# 98. Header menus open through the popover API and place themselves by CSS

## Status

Accepted

## Context

The header needs two menus. The plainest option is to reuse `Menu.svelte`, whose script writes `aria-expanded`,
listens for outside clicks, and places its panel by hand. The other is the platform's popover API with CSS anchor
positioning. It does all three in the browser, and daisyUI's `dropdown` class is written for it.

## Decision

A header menu is a `popovertarget` button and a `popover` panel with daisyUI's `dropdown` and `menu` classes.
Script moves focus and handles the arrow keys. It never writes `aria-expanded`. The floor for a placed panel is
Chrome 129, Firefox 147, and Safari 26. An older browser that has popovers shows the same menu centered over a
dimmed page.

## Consequences

Outside clicks, Escape, and one open menu at a time come from the browser. Holding it costs a browser floor and a
Firefox and WebKit run in CI. Undoing it means going back to `Menu.svelte`, which upload still uses. The rendered
`site-header/theme-menu` row holds it.
