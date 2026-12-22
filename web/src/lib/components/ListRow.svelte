<!--
@component
One row of a dense list: a leading picture, a text column, at most one
action at the end, and whatever opens under them. The row sets
`--row-indent`, the text column's distance from the row's edge, so a panel
under the row lines up with the names (`@md:ml-(--row-indent)`) without
restating the sum. The row is a container, so a panel and the action follow
the row's own width. Extra attributes land on the `<li>`.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLLiAttributes } from 'svelte/elements';

  interface Props extends HTMLLiAttributes {
    /** A colored edge at the row's start, for a row that needs the member. */
    tone?: 'need' | 'bad';
    /** The leading picture. */
    lead: Snippet;
    /** The leading picture's width, which the indent counts. */
    leadWidth: string;
    /** The 12px padding above and below that a list of short rows takes, in place of 16px. */
    dense?: boolean;
    /** The text column. */
    children: Snippet;
    action?: Snippet;
    /** Panels and other blocks under the row. */
    below?: Snippet;
  }

  let { tone, lead, leadWidth, dense = false, children, action, below, class: classes, ...rest }: Props = $props();
</script>

<li {...rest} class={['@container', tone, classes]} style:--row-indent={`calc(2rem + ${leadWidth})`}>
  <div class={['flex items-start gap-4 px-4', dense ? 'py-3' : 'py-4']}>
    {@render lead()}
    <div class="min-w-0 flex-1">{@render children()}</div>
    {@render action?.()}
  </div>
  {@render below?.()}
</li>

<style>
  .need {
    box-shadow: inset 4px 0 0 0 var(--ink-warning);
  }
  .bad {
    box-shadow: inset 4px 0 0 0 var(--ink-error);
  }
  li:focus-visible {
    outline: 2px solid var(--ink-primary);
    outline-offset: -2px;
  }
</style>
