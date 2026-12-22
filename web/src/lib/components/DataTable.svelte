<!--
@component
An admin page's table in its printed frame. The frame is a labelled
region that takes focus, since it scrolls sideways on a narrow screen. From 48rem
it widens past the page's measure, centered, to `width` or the screen less
`gutter`, whichever is smaller. The head sits in full ink, because the
table's own 60% head color measures 4.23:1 on the day page.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    /** The region's id. */
    id: string;
    /** The region's accessible name. */
    label: string;
    /** The widest the frame grows from 48rem, as a CSS length. */
    width: string;
    /** The space kept beside the frame on a screen narrower than `width`, as a CSS length. */
    gutter: string;
    /** The table's DaisyUI size classes. */
    tableClass?: string;
    /** The frame, for a page that moves focus to it. */
    region?: HTMLElement | null;
    /** The head's one row of `th` cells. */
    head: Snippet;
    /** The body's rows. */
    children: Snippet;
  }

  let { id, label, width, gutter, tableClass = 'table', region = $bindable(null), head, children }: Props = $props();
</script>

<!-- The region scrolls sideways on a narrow screen, so it takes focus for the keyboard. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
  {id}
  class="table-frame printed wide-region overflow-x-auto rounded-box bg-base-100"
  role="region"
  aria-label={label}
  tabindex="0"
  style:--wide-max={width}
  style:--wide-gutter={gutter}
  bind:this={region}
>
  <table class={tableClass}>
    <thead class="text-base-content">
      <tr>{@render head()}</tr>
    </thead>
    <tbody>{@render children()}</tbody>
  </table>
</div>

<style>
  .table-frame {
    border-color: var(--keyline-base);
  }

  @media (min-width: 48rem) {
    .wide-region {
      --wide: min(var(--wide-max), 100vw - var(--wide-gutter));
      width: var(--wide);
      margin-inline: calc((100% - var(--wide)) / 2);
    }
  }
</style>
