<!--
@component
One row of "Your uploads": the sleeve, the names, one status line, a
progress bar while there is one, and Cancel while bytes are still to
send (a × named "Cancel this upload" on a narrow row). Anything the row
says beyond its status sits in one detail panel under it. The row
follows its own width by container query: on a wide row the panel lines
up with the names, and on a narrow one it spans the row.

A stopped row offers Resume; a paused row (the page closed while it
sent) asks for the same files again, and names a picked file that is
none of them. While the page is signed out, neither offers its action.
An accepted row holds its pictures. The row itself takes focus (the
"need you" links and an action that ends its panel land there), and
each action is described by the album's name, so rows' buttons tell
apart.
-->
<script lang="ts">
  import { LIST, SENDING } from '#lib/copy/upload.js';
  import RowPictures from '../RowPictures.svelte';
  import type { Upload } from '../store.svelte.js';
  import Sleeve from './Sleeve.svelte';
  import { megabytes, viewOf } from './status.js';

  interface Props {
    row: Upload;
    /** Whether the page is signed out, which holds back Resume and the re-pick. */
    signedOut: boolean;
    /** Sends a stopped row again. */
    onresume: (row: Upload) => void;
    /** Binds files picked again to a paused row. */
    onpick: (row: Upload, files: File[]) => void;
    /** Ends the row's upload. */
    oncancel: (row: Upload) => void;
  }

  let { row, signedOut, onresume, onpick, oncancel }: Props = $props();

  const view = $derived(viewOf(row));
  const canCancel = $derived(row.state === 'uploading' && row.phase !== 'idle');
  const fileCount = $derived(row.files.length);
  const id = $derived(`upload-${row.submissionId}`);
  const nameId = $derived(`${id}-name`);
  const detailId = $derived(`${id}-detail`);

  let input = $state<HTMLInputElement>();

  function picked(event: Event & { currentTarget: HTMLInputElement }): void {
    const files = Array.from(event.currentTarget.files ?? []);
    event.currentTarget.value = '';
    if (files.length > 0) onpick(row, files);
  }

  // A cancel on its way keeps focus on its button: aria-disabled, not disabled.
  function cancel(): void {
    if (!row.cancelling) oncancel(row);
  }
</script>

<li class={['@container', view.tone === 'need' && 'need', view.tone === 'bad' && 'bad']} {id} tabindex="-1">
  <div class="flex items-start gap-3 p-4 @md:gap-4">
    <Sleeve art={row.art} stage={view.stage} />
    <div class="min-w-0 flex-1">
      <div id={nameId}>
        {#if row.artist}<p class="leading-snug font-semibold">{row.artist}</p>{/if}
        <p class={['leading-snug', !row.artist && 'font-semibold']}>{row.album || row.name}</p>
      </div>
      <p
        class={[
          'mt-1 text-sm tabular-nums [text-wrap:pretty]',
          view.tone !== '' && 'font-semibold',
          view.tone === 'need' && 'text-ink-warning',
          view.tone === 'bad' && 'text-ink-error',
          view.tone === 'good' && 'text-ink-success'
        ]}
      >
        {view.status}
      </p>
      {#if view.bar === 'busy'}
        <progress class="progress progress-primary mt-2 block h-1" aria-labelledby={nameId}></progress>
      {:else if view.bar !== null}
        <progress class="progress progress-primary mt-2 block h-1" value={view.bar} max="100" aria-labelledby={nameId}></progress>
      {/if}
    </div>
    {#if canCancel}
      <div class="-mt-2 -mr-2 shrink-0">
        <button
          type="button"
          class="btn btn-ghost hidden px-3 @md:inline-flex"
          aria-describedby={nameId}
          aria-disabled={row.cancelling}
          onclick={cancel}
        >
          {LIST.cancel}
        </button>
        <button
          type="button"
          class="btn btn-square btn-ghost @md:hidden"
          aria-label={LIST.cancelNarrow}
          aria-describedby={nameId}
          aria-disabled={row.cancelling}
          onclick={cancel}
        >
          <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
            <path d="M6 6l12 12M18 6L6 18" stroke="currentColor" stroke-width="2.25" stroke-linecap="square" />
          </svg>
        </button>
      </div>
    {/if}
  </div>
  {#if row.phase === 'stopped' || row.phase === 'paused'}
    <div class="flow mx-4 -mt-1 mb-4 rounded-box bg-base-200 p-3 text-sm [--flow-space:.5rem] [text-wrap:pretty] @md:ml-[6.85rem]">
      {#if row.phase === 'stopped'}
        <p id={detailId}>{SENDING.stoppedLead}<b>{SENDING.stoppedResume}</b>{SENDING.stoppedTail}</p>
        {#if !signedOut}
          <div class="flex flex-wrap gap-2 pt-1">
            <button type="button" class="btn btn-primary" aria-describedby={nameId} onclick={() => onresume(row)}>{SENDING.resume}</button>
          </div>
        {/if}
      {:else}
        {#if row.mismatch !== null}
          <p id={detailId}>
            {SENDING.mismatchLead}{row.mismatch}{SENDING.mismatchMiddle}{fileCount}{fileCount === 1
              ? SENDING.mismatchTailOne
              : SENDING.mismatchTail}
          </p>
        {:else}
          <p id={detailId}>
            {megabytes(row.arrived)}{LIST.of}{megabytes(row.total)}{SENDING.pausedMade}{fileCount}{fileCount === 1
              ? SENDING.pausedTailOne
              : SENDING.pausedTail}
          </p>
        {/if}
        {#if !signedOut}
          <input bind:this={input} type="file" multiple class="hidden" onchange={picked} />
          <div class="flex flex-wrap gap-2 pt-1">
            <button type="button" class="btn btn-primary" aria-describedby={`${nameId} ${detailId}`} onclick={() => input?.click()}>
              {SENDING.pickAgain}
            </button>
          </div>
        {/if}
      {/if}
    </div>
  {/if}
  {#if row.state === 'accepted'}
    <RowPictures submissionId={row.submissionId} />
  {/if}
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
