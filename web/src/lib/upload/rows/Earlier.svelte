<!--
@component
"Earlier": the member's finished uploads, folded under the list, each
its names, how it ended and when, the note of an admin who turned it
away, and the files the library did not keep. The fold starts closed.
-->
<script lang="ts">
  import { LIST } from '#lib/copy/upload.js';
  import type { Upload } from '../store.svelte.js';
  import NotKept from './NotKept.svelte';
  import { earlierLine, earlierNote } from './status.js';

  interface Props {
    rows: Upload[];
  }

  let { rows }: Props = $props();
</script>

<details class="earlier text-sm">
  <summary class="flex min-h-11 cursor-pointer items-center gap-2 font-semibold">
    {LIST.earlier} ({rows.length})
    <svg class="caret" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="square" aria-hidden="true">
      <path d="M6 9l6 6 6-6" />
    </svg>
  </summary>
  <ul class="divide-y divide-base-300">
    {#each rows as row (row.submissionId)}
      {@const note = earlierNote(row)}
      <li class="flex flex-wrap justify-between gap-x-3 py-2">
        <span class="min-w-0 break-words">{[row.artist, row.album || row.name].filter(Boolean).join(', ')}</span>
        <span class="opacity-80">{earlierLine(row)}</span>
        {#if note !== ''}<p class="w-full break-words whitespace-pre-line">{note}</p>{/if}
        {#if row.state === 'admitted'}<NotKept {row} />{/if}
      </li>
    {/each}
  </ul>
</details>

<style>
  summary {
    list-style: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  .earlier[open] .caret {
    transform: rotate(180deg);
  }
</style>
