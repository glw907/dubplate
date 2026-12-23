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
    /** An action that edits, where a row is too narrow for its words. */
    'pencil-simple':
      'M230.14,70.54,185.46,25.85a20,20,0,0,0-28.29,0L33.86,149.17A19.85,19.85,0,0,0,28,163.31V208a20,20,0,0,0,20,20H92.69a19.86,19.86,0,0,0,14.14-5.86L230.14,98.82a20,20,0,0,0,0-28.28ZM91,204H52V165l84-84,39,39ZM192,103,153,64l18.34-18.34,39,39Z',
    /** A disclosure that opens downward. */
    'caret-down': 'M216.49,104.49l-80,80a12,12,0,0,1-17,0l-80-80a12,12,0,0,1,17-17L128,159l71.51-71.52a12,12,0,0,1,17,17Z'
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
