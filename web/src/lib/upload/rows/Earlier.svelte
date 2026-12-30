<!--
@component
"Earlier": the member's finished uploads, folded under the list, each
its sleeve, its names and tracks, how it ended and when, the note of an
admin who turned it away, and the files the library did not keep. The fold starts closed.
-->
<script lang="ts">
  import ListRow from '#lib/components/ListRow.svelte';
  import Sleeve from '#lib/components/Sleeve.svelte';
  import { LIST } from '#lib/copy/upload.js';
  import { WAITING } from '#lib/copy/waiting.js';
  import type { Upload } from '../store.svelte.js';
  import NotKept from './NotKept.svelte';
  import { earlierLine, earlierNote, turnedAway } from './status.js';

  interface Props {
    rows: Upload[];
  }

  let { rows }: Props = $props();

  // The server's count leaves out each track a check refused, so on an album
  // a check turned away it is short of what the member sent.
  function factsOf(row: Upload): string {
    const counted = row.trackCount > 0 && (row.state !== 'rejected' || turnedAway(row));
    return [row.artist, counted && WAITING.tracks(row.trackCount)].filter(Boolean).join(', ');
  }
</script>

<details class="earlier text-sm">
  <summary class="flex min-h-11 cursor-pointer items-center gap-2 font-semibold">
    {LIST.earlier} ({rows.length})
    <svg class="caret" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="square" aria-hidden="true">
      <path d="M6 9l6 6 6-6" />
    </svg>
  </summary>
  <ul role="list" class="list rows">
    {#each rows as row (row.submissionId)}
      {@const nameId = `earlier-${row.submissionId}-name`}
      {@const facts = factsOf(row)}
      {@const note = earlierNote(row)}
      <ListRow small>
        {#snippet lead()}
          <Sleeve size="xs" art={row.art} />
        {/snippet}
        <p id={nameId} class="leading-snug font-semibold">{row.album || row.name}</p>
        {#if facts !== ''}<p class="mt-0.5 text-sm opacity-80">{facts}</p>{/if}
        <p class="mt-1 text-sm">{earlierLine(row)}</p>
        {#if note !== ''}<p class="mt-1.5 text-sm whitespace-pre-line">{note}</p>{/if}
        {#if row.state === 'admitted'}<NotKept {row} describedby={nameId} />{/if}
      </ListRow>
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
