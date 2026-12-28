<!--
@component
One icon from `#lib/icons.ts`, or one of the glyphs a menu or a row's action draws,
drawn in `currentColor` and hidden from assistive technology: every caller
names the control the icon sits in.
-->
<script lang="ts" module>
  import { ICONS } from '#lib/icons.js';

  // The ones here are Phosphor's bold weight too, from the package `PHOSPHOR.md` names.
  const GLYPHS = {
    ...ICONS,
    /** The header's Menu button. */
    list: 'M228,128a12,12,0,0,1-12,12H40a12,12,0,0,1,0-24H216A12,12,0,0,1,228,128ZM40,76H216a12,12,0,0,0,0-24H40a12,12,0,0,0,0,24ZM216,180H40a12,12,0,0,0,0,24H216a12,12,0,0,0,0-24Z',
    /** A search field. */
    'magnifying-glass':
      'M232.49,215.51,185,168a92.12,92.12,0,1,0-17,17l47.53,47.54a12,12,0,0,0,17-17ZM44,112a68,68,0,1,1,68,68A68.07,68.07,0,0,1,44,112Z',
    /** An action that edits, where a row is too narrow for its words. */
    'pencil-simple':
      'M230.14,70.54,185.46,25.85a20,20,0,0,0-28.29,0L33.86,149.17A19.85,19.85,0,0,0,28,163.31V208a20,20,0,0,0,20,20H92.69a19.86,19.86,0,0,0,14.14-5.86L230.14,98.82a20,20,0,0,0,0-28.28ZM91,204H52V165l84-84,39,39ZM192,103,153,64l18.34-18.34,39,39Z',
    /** An action that chooses members, where a row is too narrow for its words. */
    users:
      'M125.18,156.94a64,64,0,1,0-82.36,0,100.23,100.23,0,0,0-39.49,32,12,12,0,0,0,19.35,14.2,76,76,0,0,1,122.64,0,12,12,0,0,0,19.36-14.2A100.33,100.33,0,0,0,125.18,156.94ZM44,108a40,40,0,1,1,40,40A40,40,0,0,1,44,108Zm206.1,97.67a12,12,0,0,1-16.78-2.57A76.31,76.31,0,0,0,172,172a12,12,0,0,1,0-24,40,40,0,1,0-10.3-78.67,12,12,0,1,1-6.16-23.19,64,64,0,0,1,57.64,110.8,100.23,100.23,0,0,1,39.49,32A12,12,0,0,1,250.1,205.67Z',
    /** An action that leaves something, where a row is too narrow for its words. */
    'sign-out':
      'M124,216a12,12,0,0,1-12,12H48a12,12,0,0,1-12-12V40A12,12,0,0,1,48,28h64a12,12,0,0,1,0,24H60V204h52A12,12,0,0,1,124,216Zm108.49-96.49-40-40a12,12,0,0,0-17,17L195,116H112a12,12,0,0,0,0,24h83l-19.52,19.51a12,12,0,0,0,17,17l40-40A12,12,0,0,0,232.49,119.51Z',
    /** A disclosure that opens downward. */
    'caret-down': 'M216.49,104.49l-80,80a12,12,0,0,1-17,0l-80-80a12,12,0,0,1,17-17L128,159l71.51-71.52a12,12,0,0,1,17,17Z',
    /** The same disclosure while it stands open. */
    'caret-up': 'M216.49,168.49a12,12,0,0,1-17,0L128,97,56.49,168.49a12,12,0,0,1-17-17l80-80a12,12,0,0,1,17,0l80,80A12,12,0,0,1,216.49,168.49Z'
  } as const;
</script>

<script lang="ts">
  interface Props {
    name: keyof typeof GLYPHS;
    /** The rendered width and height in CSS pixels. */
    size?: number;
  }

  let { name, size = 24 }: Props = $props();
</script>

<svg xmlns="http://www.w3.org/2000/svg" aria-hidden="true" width={size} height={size} viewBox="0 0 256 256" fill="currentColor"
  ><path d={GLYPHS[name]} /></svg
>
