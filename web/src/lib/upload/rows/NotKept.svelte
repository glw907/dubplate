<!--
@component
The files an album was sent with that the library did not keep: their
count, which opens their names and what the library does keep. The
server names only the first of them, so a last line counts the rest.
Each name is the member's own, drawn as text. An album that lost none
draws nothing.
-->
<script lang="ts">
  import { NOT_KEPT } from '#lib/copy/upload.js';
  import type { Upload } from '../store.svelte.js';

  interface Props {
    row: Upload;
  }

  let { row }: Props = $props();

  const names = $derived(row.afterwards?.droppedExtras ?? []);
  const count = $derived(row.afterwards?.droppedCount ?? 0);
  const rest = $derived(count - names.length);
</script>

{#if count > 0}
  <details class="mt-1 w-full text-sm">
    <summary class="cursor-pointer font-semibold">{count}{count === 1 ? NOT_KEPT.one : NOT_KEPT.many}</summary>
    <ul class="mt-1 break-words">
      <!-- Unkeyed: the list never reorders, and nothing says two of its paths differ. -->
      {#each names as name}
        <li>{name}</li>
      {/each}
      {#if rest > 0}<li>{NOT_KEPT.moreLead}{rest}{NOT_KEPT.moreTail}</li>{/if}
    </ul>
    <p class="mt-1">{NOT_KEPT.keeps}</p>
  </details>
{/if}
