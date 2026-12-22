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
none of them. Past the bytes, a check that didn't finish and a lookup
that couldn't run each offer one try again and Cancel the upload; a
stalled step says nothing needs doing; an album MusicBrainz didn't find
opens its fixes (`NoMatch`); and a refusal gives its reasons
(`Refused`). An accepted or admitted row holds its pictures, and an
album that went in with tracks missing lists them in its panel, each
title drawn as text. The row itself takes focus (the
"need you" links and an action that ends its panel land there), and
each action is described by the album's name, so rows' buttons tell
apart.
-->
<script lang="ts">
  import { INCOMPLETE, LIST, SENDING, WAITING } from '#lib/copy/upload.js';
  import RowPictures from '../RowPictures.svelte';
  import { isFound, type Upload } from '../store.svelte.js';
  import NoMatch from './NoMatch.svelte';
  import Refused from './Refused.svelte';
  import Sleeve from '#lib/components/Sleeve.svelte';
  import { megabytes, missingLine, viewOf } from './status.js';

  interface Props {
    row: Upload;
    /** Sends a stopped row again. */
    onresume: (row: Upload) => void;
    /** Binds files picked again to a paused row. */
    onpick: (row: Upload, files: File[]) => void;
    /** Ends the row's upload. */
    oncancel: (row: Upload) => void;
    /** Tries a check or a lookup again. */
    onretry: (row: Upload) => void;
    /** Ends a pushed-back upload so the member can send it again with fixed names. */
    onfixnames: (row: Upload) => void;
    /** Moves a refusal to "Earlier". */
    ondismiss: (row: Upload) => void;
    /** Moves focus to the row once an action ends its panel. */
    onsettled: (row: Upload) => void;
  }

  let { row, onresume, onpick, oncancel, onretry, onfixnames, ondismiss, onsettled }: Props = $props();

  /** The detail panel a row past its bytes opens, or null: the bytes' own panel speaks while there are bytes to send. */
  const panel = $derived.by(() => {
    if (row.phase !== 'idle') return null;
    if (row.state === 'check_unfinished') return { kind: 'waiting', more: WAITING.unfinishedMore, again: WAITING.checkAgain } as const;
    if (row.state === 'match_unavailable') return { kind: 'waiting', more: WAITING.unavailableMore, again: WAITING.lookAgain } as const;
    if (row.stalled && (row.state === 'checking' || row.state === 'matching')) return { kind: 'slow' } as const;
    if (row.state === 'pushed_back') return { kind: 'no-match' } as const;
    if (row.state === 'rejected') return { kind: 'refused' } as const;
    return null;
  });

  const view = $derived(viewOf(row));
  const canCancel = $derived(row.state === 'uploading' && row.phase !== 'idle');
  const fileCount = $derived(row.files.length);
  const id = $derived(`upload-${row.submissionId}`);
  const nameId = $derived(`${id}-name`);
  const detailId = $derived(`${id}-detail`);
  const missingId = $derived(`${id}-missing`);

  const found = $derived(isFound(row.state));
  const missing = $derived(found ? (row.missingTracks ?? []) : []);
  const multiDisc = $derived(missing.some((track) => track.disc > 1));

  let input = $state<HTMLInputElement>();

  function picked(event: Event & { currentTarget: HTMLInputElement }): void {
    const files = Array.from(event.currentTarget.files ?? []);
    event.currentTarget.value = '';
    if (files.length > 0) onpick(row, files);
  }

  // A cancel on its way keeps focus on its button: aria-disabled, not disabled.
  function cancel(): void {
    if (!row.cancelling && !row.acting) oncancel(row);
  }
</script>

<li class={['@container', view.tone === 'need' && 'need', view.tone === 'bad' && 'bad']} {id} tabindex="-1" aria-labelledby={nameId}>
  <div class="flex items-start gap-3 p-4 @md:gap-4">
    <Sleeve size="sm" art={row.art} stage={view.stage} />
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
        <div class="flex flex-wrap gap-2 pt-1">
          <button type="button" class="btn btn-primary" aria-describedby={nameId} onclick={() => onresume(row)}>{SENDING.resume}</button>
        </div>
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
        <input bind:this={input} type="file" multiple class="hidden" onchange={picked} />
        <div class="flex flex-wrap gap-2 pt-1">
          <button type="button" class="btn btn-primary" aria-describedby={`${nameId} ${detailId}`} onclick={() => input?.click()}>
            {SENDING.pickAgain}
          </button>
        </div>
      {/if}
    </div>
  {/if}
  {#if panel !== null}
    <div class="flow mx-4 -mt-1 mb-4 rounded-box bg-base-200 p-3 text-sm [--flow-space:.5rem] [text-wrap:pretty] @md:ml-[6.85rem]">
      {#if row.error}<p class="font-semibold text-ink-error">{row.error}</p>{/if}
      {#if panel.kind === 'waiting'}
        <p>{panel.more}</p>
        <div class="flex flex-wrap gap-2 pt-1">
          <button type="button" class="btn btn-primary" aria-describedby={nameId} aria-disabled={row.acting} onclick={() => onretry(row)}>
            {panel.again}
          </button>
          <button
            type="button"
            class="btn btn-ghost"
            aria-describedby={nameId}
            aria-disabled={row.cancelling || row.acting}
            onclick={cancel}
          >
            {WAITING.cancelUpload}
          </button>
        </div>
      {:else if panel.kind === 'slow'}
        <p>{WAITING.slowMore}</p>
      {:else if panel.kind === 'no-match'}
        <NoMatch {row} {nameId} {onretry} oncancel={cancel} {onfixnames} {onsettled} />
      {:else}
        <Refused {row} {nameId} {ondismiss} />
      {/if}
    </div>
  {/if}
  {#if missing.length > 0}
    <div class="flow mx-4 -mt-1 mb-4 rounded-box bg-base-200 p-3 text-sm [--flow-space:.5rem] [text-wrap:pretty] @md:ml-[6.85rem]">
      <p id={missingId} class="font-semibold">{INCOMPLETE.missing}</p>
      <ul role="list" aria-labelledby={missingId}>
        <!-- Unkeyed: the list is read once and never reordered, and outside data could repeat a disc and position. -->
        {#each missing as track}
          <li>{missingLine(track, multiDisc)}</li>
        {/each}
      </ul>
    </div>
  {/if}
  {#if found}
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
