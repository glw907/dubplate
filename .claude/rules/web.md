---
paths:
  - "web/**"
---

# Web

**Web** (`web/`): Svelte 5 runes, DaisyUI 5, built and served as
record 0052 says. Clean, idiomatic SvelteKit is the bar, as in the cairn
family. Invoke `svelte-conventions` and `ts-conventions` before writing components or TS. `tus-js-client` pinned 4.3.x, from `intake`. Node is workstation
build-time only; nothing Node ships to the box. The login page was
the first page built under this rule. Push hard toward the stack's own idiom
(Geoff, 2026-09-01): reach for the DaisyUI component class and its documented
modifiers before a hand-rolled utility stack, never fight a component's layout
model, take colors only from theme tokens, prefer `$derived` to an effect that
mirrors state, and keep `$effect` for real side effects with cleanup. The idiom
wins over a finding's literal fix text, un-idiomatic code adjacent to a change is
in scope for it, and the exemplar is `~/Projects/cairn-cms/src/lib/admin-toolkit/`:
imitating it beats interpreting the rule. The look is the visual identity
spec (`docs/specs/2026-09-24-visual-identity-design.md`,
Geoff, 2026-09-25): every `web/` task reads it, and it outranks any
styling habit.

Survey is not a useful skill in this context (Geoff, 2026-12-09, recorded in the intake web-and-pictures spec): the
visual identity spec and prior art govern dubplate's UI, so a `web/` task never loads it.
