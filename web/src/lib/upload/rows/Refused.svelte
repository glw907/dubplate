<!--
@component
The detail panel of an upload that didn't go in (`rejected`). A refusal
of some tracks says none of the album went in, gives each reason in its own
words with its next step (record 0037), and offers "Show the 8 tracks",
which lists every track with the reason it was refused. A twin of what
the library holds says only that there's no need to upload it again.
Dismiss moves the row to "Earlier".
-->
<script lang="ts">
  import { REFUSED } from '#lib/copy/upload.js';
  import type { Upload } from '../store.svelte.js';
  import { refusalOf } from './status.js';

  interface Props {
    row: Upload;
    /** The id of the row's names, which describes each action. */
    nameId: string;
    /** Moves the row to "Earlier". */
    ondismiss: (row: Upload) => void;
  }

  let { row, nameId, ondismiss }: Props = $props();

  const refusal = $derived(refusalOf(row));
  const hasTracks = $derived(refusal !== null && refusal.tracks.length > 0);
  const tracksId = $derived(`upload-${row.submissionId}-tracks`);
  let showing = $state(false);
</script>

{#if refusal !== null}
  {#if refusal.duplicate}
    <p>{REFUSED.duplicateMore}</p>
  {:else}
    {#if refusal.tracks.length > 0}<p>{REFUSED.more}</p>{/if}
    {#each refusal.reasons as reason (reason.code)}
      <p>{reason.friendly} <b>{REFUSED.next}</b> {reason.nextStep}</p>
    {/each}
  {/if}
{/if}
<!-- A ghost button that leads its group sits at the text's edge, as the mockup sets it. -->
<div class={['flex flex-wrap gap-2 pt-1', !hasTracks && '-ml-3']}>
  {#if refusal !== null && hasTracks}
    <button
      type="button"
      class="btn"
      aria-describedby={nameId}
      aria-expanded={showing}
      aria-controls={tracksId}
      onclick={() => (showing = !showing)}
    >
      {REFUSED.showLead}{refusal.tracks.length}{refusal.tracks.length === 1 ? REFUSED.showTrack : REFUSED.showTracks}
    </button>
  {/if}
  <button type="button" class={['btn btn-ghost', !hasTracks && 'px-2.5']} aria-describedby={nameId} onclick={() => ondismiss(row)}>
    {REFUSED.dismiss}
  </button>
</div>
{#if refusal !== null && hasTracks}
  <ul id={tracksId} class="divide-y divide-base-300 border-y border-base-300" hidden={!showing}>
    {#each refusal.tracks as track, n (n)}
      <li class="flex flex-wrap justify-between gap-x-3 py-2">
        <span class="min-w-0 break-words">{track.name}</span>
        {#if track.reason !== null}<span class="font-semibold text-ink-error">{track.reason.label}</span>{/if}
      </li>
    {/each}
  </ul>
{/if}
