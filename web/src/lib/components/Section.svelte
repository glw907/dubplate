<!--
@component
A page's section: its heading, with a line beside it such as a count, over
whatever the section holds. The heading names the section and takes focus
from script, for a page to land on when the row that held focus is gone.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    /** The heading's element id. */
    id: string;
    title: string;
    /** The line at the heading's end. Empty draws nothing. */
    aside?: string;
    children: Snippet;
  }

  let { id, title, aside = '', children }: Props = $props();
</script>

<section class="flow flow-1rem mt-8" aria-labelledby={id}>
  <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
    <h2 {id} tabindex="-1" class="display text-2xl">{title}</h2>
    {#if aside}<p class="text-sm tabular-nums opacity-80">{aside}</p>{/if}
  </div>
  {@render children()}
</section>
