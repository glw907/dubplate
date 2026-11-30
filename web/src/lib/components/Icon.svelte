<!--
@component
One icon from `#lib/icons.ts`, drawn in `currentColor` and hidden from
assistive technology: every caller names the control the icon sits in.
-->
<script lang="ts">
  import { ICONS, type IconName } from '#lib/icons.js';

  interface Props {
    name: IconName;
    /** The rendered width and height in CSS pixels. */
    size?: number;
  }

  let { name, size = 24 }: Props = $props();
</script>

<svg xmlns="http://www.w3.org/2000/svg" aria-hidden="true" width={size} height={size} viewBox="0 0 256 256" fill="currentColor"
  ><path d={ICONS[name]} /></svg
>
