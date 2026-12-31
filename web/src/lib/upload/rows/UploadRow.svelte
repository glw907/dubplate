<!--
@component
One row of "Your uploads": the sleeve, the names, one status line, a
progress bar while there is one, and Cancel while bytes are still to
send (a × named "Cancel this upload" on a narrow row). Anything the row
says beyond its status sits in one detail panel under it.

A stopped row offers Resume; a paused row (the page closed while it
sent) asks for the same files again, and names a picked file that is
none of them. Past the bytes, a check that didn't finish and a lookup
that couldn't run each offer one try again and Cancel the upload; a
stalled step says nothing needs doing; and a refusal gives its reasons
(`Refused`). An album that waits on the member says why under its names,
and Decide opens what can happen to it (`DecideForm`). One that waits on an admin can
be cancelled, and one an admin turned away can be dismissed. A person's
note is drawn as text. An accepted or admitted row holds its pictures, and an
album that went in with tracks missing lists them in its panel, each
title drawn as text. The row itself takes focus (the
"need you" links and an action that ends its panel land there), and
each action is described by the album's name, so rows' buttons tell
apart.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { DECIDED, INCOMPLETE, LIST, REFUSED, SENDING, WAITING } from '#lib/copy/upload.js';
  import DecideForm from '../DecideForm.svelte';
  import RowPictures from '../RowPictures.svelte';
  import { isFound, uploads, type Upload } from '../store.svelte.js';
  import ListRow from '#lib/components/ListRow.svelte';
  import NotKept from './NotKept.svelte';
  import Refused from './Refused.svelte';
  import Sleeve from '#lib/components/Sleeve.svelte';
  import { megabytes, missingLine, turnedAway, viewOf, wordsOf } from './status.js';

  interface Props {
    row: Upload;
    /** Sends a stopped row again. */
    onresume: (row: Upload) => void;
    /** Binds files picked again to a paused row. */
    onpick: (row: Upload, files: File[]) => void;
    /** Ends the row's upload, asked for by the button `opener`. */
    oncancel: (row: Upload, opener: HTMLElement) => void;
    /** Tries a check or a lookup again. */
    onretry: (row: Upload) => void;
    /** Moves a refusal to "Earlier". */
    ondismiss: (row: Upload) => void;
    /** Moves focus to the row once an action ends its panel. */
    onsettled: (row: Upload) => void;
  }

  let { row, onresume, onpick, oncancel, onretry, ondismiss, onsettled }: Props = $props();

  /** Whether the member opened the choices of an album that waits on them. They close when the album moves on. */
  let deciding = $derived.by<boolean>(() => {
    void row.state;
    return false;
  });
  /** An upload an admin turned away says so in its words, with no panel of reasons. */
  const byAdmin = $derived(turnedAway(row));

  const found = $derived(isFound(row.state));
  const missing = $derived(found ? (row.missingTracks ?? []) : []);
  const multiDisc = $derived(missing.some((track) => track.disc > 1));

  /** What the row says or asks past its status, or null, when it opens no panel. */
  const outcome = $derived.by(() => {
    if (row.phase === 'stopped' || row.phase === 'paused') return { kind: row.phase } as const;
    if (missing.length > 0) return { kind: 'missing' } as const;
    if (row.phase !== 'idle') return null;
    if (row.state === 'check_unfinished') return { kind: 'waiting', more: WAITING.unfinishedMore, again: WAITING.checkAgain } as const;
    if (row.state === 'match_unavailable') return { kind: 'waiting', more: WAITING.unavailableMore, again: WAITING.lookAgain } as const;
    if (row.stalled && (row.state === 'checking' || row.state === 'matching')) return { kind: 'slow' } as const;
    if (row.state === 'pushed_back') return deciding ? ({ kind: 'no-match' } as const) : null;
    if (row.state === 'rejected') return byAdmin ? null : ({ kind: 'refused' } as const);
    return null;
  });

  const view = $derived(viewOf(row));
  const words = $derived(wordsOf(row));
  /** The row's actions beside its words, or none when they sit in its panel. */
  const action = $derived.by(() => {
    if (row.state === 'asked' || (row.state === 'uploading' && row.phase !== 'idle')) return cancelling;
    if (row.state === 'pushed_back') return choosing;
    return byAdmin ? dismissing : undefined;
  });
  const fileCount = $derived(row.files.length);
  const id = $derived(`upload-${row.submissionId}`);
  const nameId = $derived(`${id}-name`);
  const detailId = $derived(`${id}-detail`);
  const panelId = $derived(`${id}-panel`);
  const missingId = $derived(`${id}-missing`);

  let decide = $state<HTMLButtonElement>();

  let input = $state<HTMLInputElement>();

  function picked(event: Event & { currentTarget: HTMLInputElement }): void {
    const files = Array.from(event.currentTarget.files ?? []);
    event.currentTarget.value = '';
    if (files.length > 0) onpick(row, files);
  }

  // Closing the choices while an answer is on its way would drop what the member typed.
  async function toggleDeciding(): Promise<void> {
    if (row.acting || row.cancelling) return;
    deciding = !deciding;
    await tick();
    if (deciding) document.querySelector<HTMLElement>(`#${panelId} input`)?.focus();
    else decide?.focus();
  }

  function settled(): void {
    deciding = false;
    onsettled(row);
  }

  function lookAgain(): void {
    if (row.acting || row.cancelling) return;
    onretry(row);
  }

  // A cancel on its way keeps focus on its button: aria-disabled, not disabled.
  function cancel(opener: HTMLElement): void {
    if (!row.cancelling && !row.acting) oncancel(row, opener);
  }
</script>

{#snippet cancelling()}
  <!-- Beside a send's bar a narrow list has room for a × alone. -->
  {@const roomy = row.state === 'asked'}
  <button
    type="button"
    class={['btn btn-ghost px-3', !roomy && 'hidden @md:inline-flex']}
    aria-describedby={nameId}
    aria-disabled={row.cancelling}
    onclick={(event) => cancel(event.currentTarget)}
  >
    {LIST.cancel}
  </button>
  {#if !roomy}
    <button
      type="button"
      class="btn btn-square btn-ghost @md:hidden"
      aria-label={LIST.cancelNarrow}
      aria-describedby={nameId}
      aria-disabled={row.cancelling}
      onclick={(event) => cancel(event.currentTarget)}
    >
      <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
        <path d="M6 6l12 12M18 6L6 18" stroke="currentColor" stroke-width="2.25" stroke-linecap="square" />
      </svg>
    </button>
  {/if}
{/snippet}

{#snippet choosing()}
  <div class="flex flex-wrap items-center gap-2 @lg:flex-col @lg:items-end">
    <button
      type="button"
      class="btn"
      aria-describedby={nameId}
      aria-expanded={deciding}
      aria-controls={deciding ? panelId : undefined}
      aria-disabled={row.acting || row.cancelling}
      bind:this={decide}
      onclick={() => void toggleDeciding()}
    >
      {DECIDED.decide}
    </button>
    <button type="button" class="btn btn-ghost px-3" aria-describedby={nameId} aria-disabled={row.acting || row.cancelling} onclick={lookAgain}>
      {WAITING.lookAgain}
    </button>
  </div>
{/snippet}

{#snippet dismissing()}
  <button type="button" class="btn btn-ghost px-3" aria-describedby={nameId} onclick={() => ondismiss(row)}>{REFUSED.dismiss}</button>
{/snippet}

{#snippet detail()}
  <div class="flow flow-row text-sm text-pretty">
    {#if outcome?.kind === 'stopped'}
      <p id={detailId}>{SENDING.stoppedLead}<b>{SENDING.stoppedResume}</b>{SENDING.stoppedTail}</p>
      <div class="flex flex-wrap gap-2 pt-1">
        <button type="button" class="btn btn-primary" aria-describedby={nameId} onclick={() => onresume(row)}>{SENDING.resume}</button>
      </div>
    {:else if outcome?.kind === 'paused'}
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
    {:else if outcome?.kind === 'missing'}
      <p id={missingId} class="font-semibold">{INCOMPLETE.missing}</p>
      <ul role="list" aria-labelledby={missingId}>
        <!-- Unkeyed: the list is read once and never reordered, and outside data could repeat a disc and position. -->
        {#each missing as track}
          <li>{missingLine(track, multiDisc)}</li>
        {/each}
      </ul>
    {:else if outcome !== null}
      {#if row.error && outcome.kind !== 'no-match'}<p class="font-semibold text-ink-error">{row.error}</p>{/if}
      {#if outcome.kind === 'waiting'}
        <p>{outcome.more}</p>
        <div class="flex flex-wrap gap-2 pt-1">
          <button type="button" class="btn btn-primary" aria-describedby={nameId} aria-disabled={row.acting} onclick={() => onretry(row)}>
            {outcome.again}
          </button>
          <button
            type="button"
            class="btn btn-ghost"
            aria-describedby={nameId}
            aria-disabled={row.cancelling || row.acting}
            onclick={(event) => cancel(event.currentTarget)}
          >
            {WAITING.cancelUpload}
          </button>
        </div>
      {:else if outcome.kind === 'slow'}
        <p>{WAITING.slowMore}</p>
      {:else if outcome.kind === 'no-match'}
        <DecideForm
          {id}
          {nameId}
          who="member"
          artist={row.artist}
          album={row.album}
          busy={row.acting || row.cancelling}
          moves={{
            release: (address) => uploads.nameRelease(row, address),
            unlisted: (names) => uploads.routeUnlisted(row, names),
            ask: (note) => uploads.askAdmin(row, note),
            cancel
          }}
          onsettled={settled}
          onclose={() => void toggleDeciding()}
        />
      {:else}
        <Refused {row} {nameId} {ondismiss} />
      {/if}
    {/if}
  </div>
{/snippet}

<ListRow
  {id}
  tabindex={-1}
  aria-labelledby={nameId}
  tone={view.tone === 'need' || view.tone === 'bad' ? view.tone : undefined}
  {action}
  panel={outcome === null ? undefined : detail}
  {panelId}
>
  {#snippet lead()}
    <Sleeve size="sm" art={row.art} stage={view.stage} />
  {/snippet}
  {#snippet children()}
    <div id={nameId}>
      {#if row.artist}<p class="leading-snug font-semibold">{row.artist}</p>{/if}
      <p class={['leading-snug', !row.artist && 'font-semibold']}>{row.album || row.name}</p>
    </div>
    <p
      class={[
        'mt-1 text-sm tabular-nums',
        view.tone !== '' && 'font-semibold',
        view.tone === 'need' && 'text-ink-warning',
        view.tone === 'bad' && 'text-ink-error',
        view.tone === 'good' && 'text-ink-success'
      ]}
    >
      {view.status}
    </p>
    {#if words.note !== ''}<p class="mt-1.5 text-sm break-words whitespace-pre-line">{words.note}</p>{/if}
    {#if words.more !== ''}<p class="mt-1.5 text-sm text-pretty break-words whitespace-pre-line">{words.more}</p>{/if}
    {#if row.error && (row.state === 'pushed_back' || row.state === 'asked')}
      <p class="mt-1.5 text-sm font-semibold text-ink-error">{row.error}</p>
    {/if}
    {#if row.state === 'admitted'}<NotKept {row} describedby={nameId} />{/if}
    {#if view.bar === 'busy'}
      <progress class="progress progress-primary mt-2 block h-1" aria-labelledby={nameId}></progress>
    {:else if view.bar !== null}
      <progress class="progress progress-primary mt-2 block h-1" value={view.bar} max="100" aria-labelledby={nameId}></progress>
    {/if}
  {/snippet}
  {#snippet below()}
    {#if found}
      <RowPictures submissionId={row.submissionId} />
    {/if}
  {/snippet}
</ListRow>
