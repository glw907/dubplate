<!--
@component
One row of a plain list (`<ul role="list" class="list rows">`): a leading
picture, the words, their actions, and whatever opens under them. The list
is the size container (`rows.css`), so a control in a row follows the
list's width, and in a list under 32rem wide the actions sit under the
words. Extra attributes land on the `<li>`.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLLiAttributes } from 'svelte/elements';

  interface Props extends HTMLLiAttributes {
    /** A colored bar at the row's start, for a row that needs the member. */
    tone?: 'need' | 'bad';
    /** The leading picture. A row without one starts at its words. */
    lead?: Snippet;
    /** The 2.75rem picture column, in place of 4rem. */
    small?: boolean;
    /** The words. */
    children: Snippet;
    action?: Snippet;
    /** Keeps the actions under the words in a wide list too. */
    stack?: boolean;
    /** What the row says or asks past its words, drawn in a panel as wide as the row. */
    panel?: Snippet;
    /** The panel's id, which the action's `aria-controls` names. */
    panelId?: string;
    /** A row's pictures, which draw their own `row-panel`. */
    below?: Snippet;
  }

  let { tone, lead, small = false, children, action, stack = false, panel, panelId, below, class: classes, ...rest }: Props = $props();
</script>

<li {...rest} class={['list-row', tone, stack && 'row-stack', classes]}>
  {#if lead}
    <div class={['row-pic', small && 'row-pic-small']}>{@render lead()}</div>
  {/if}
  <div class="list-col-grow">{@render children()}</div>
  {#if action}
    <div class="row-do">{@render action()}</div>
  {/if}
  {#if panel}
    <div id={panelId} class="row-panel list-col-wrap">{@render panel()}</div>
  {/if}
  {@render below?.()}
</li>

<style>
  .need,
  .bad {
    padding-inline-start: 1rem;
  }
  .need::before,
  .bad::before {
    content: '';
    position: absolute;
    inset-block: 0.875rem;
    inset-inline-start: 0;
    inline-size: 4px;
    border-radius: 2px;
    background-color: var(--ink-warning);
  }
  .bad::before {
    background-color: var(--ink-error);
  }
</style>
