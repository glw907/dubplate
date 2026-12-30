<!--
@component
"Your uploads": the heading with the overall line while bytes are to
send, or "All done" once every upload above "Earlier" is in; the
summary of uploads that wait on the member's decision (each a link to
its row); the rows, a refusal not yet dismissed on top; the "Earlier"
fold of finished uploads; and the screen switch while any row has
bytes to send, paused ones included, where the browser can hold the
screen on.

Focus never drops to the page while an upload is listed. A cancelled or dismissed row leaves the
rows and focus moves to the heading, or to the picker button when the
list is gone, as it is after "Fix the names and upload again"; a refused
action and one that ends a row's panel (Resume, a good re-pick, a retry,
a route to Unlisted music) focus the row itself. So does a refresh that
takes away the control in focus; any other refresh leaves focus alone.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { announce } from '#lib/announcer.svelte.js';
  import Alert from '#lib/components/Alert.svelte';
  import { LIST } from '#lib/copy/upload.js';
  import { failureText } from '#lib/feedback.js';
  import Earlier from '#lib/upload/rows/Earlier.svelte';
  import UploadRow from '#lib/upload/rows/UploadRow.svelte';
  import { countOf, needsDecision, viewOf } from '#lib/upload/rows/status.js';
  import { uploads, type Upload } from '#lib/upload/store.svelte.js';
  import { WakeSwitch } from '#lib/upload/wake.svelte.js';

  const wake = new WakeSwitch();

  /** Rows whose bytes are still on their way: sending, waiting, or stopped. */
  const onTheirWay = $derived(uploads.list.filter((r) => r.phase === 'sending' || r.phase === 'waiting' || r.phase === 'stopped'));
  const overall = $derived.by(() => {
    if (onTheirWay.length === 0) return uploads.rows.length > 0 && uploads.rows.every((r) => r.state === 'accepted') ? LIST.allDone : '';
    const arrived = onTheirWay.reduce((n, r) => n + r.arrived, 0);
    const total = onTheirWay.reduce((n, r) => n + r.total, 0);
    const albums = onTheirWay.length === 1 ? `1${LIST.overallAlbum}` : `${onTheirWay.length}${LIST.overallAlbums}`;
    return `${LIST.overallLead}${albums}${countOf(arrived, total)}`;
  });
  const need = $derived(uploads.rows.filter(needsDecision));
  // The summary is a way among several rows that need the member; one
  // such row already sits at the top of the list, as the mockup sets it.
  const showNeed = $derived(need.length > 1);
  // The switch shows while any row has bytes still to send, paused rows
  // included, and goes once the page is signed out.
  const showWake = $derived(wake.supported && !uploads.signedOut && uploads.list.some((r) => r.phase !== 'idle'));
  const sending = $derived(uploads.list.some((r) => r.phase === 'sending' || r.phase === 'waiting'));

  $effect(() => {
    void wake.hold(sending);
  });
  // The section goes with the last row, mid-send or not, so the lock goes with it.
  $effect(() => () => void wake.hold(false));

  async function focusRow(row: Upload): Promise<void> {
    await tick();
    document.getElementById(`upload-${row.submissionId}`)?.focus();
  }

  /** Focus after a row leaves the rows: the heading, or the picker button once the list is gone. */
  async function focusAfterLeaving(): Promise<void> {
    await tick();
    (document.querySelector<HTMLElement>('#uploads-heading') ?? document.querySelector<HTMLElement>('#upload-choose'))?.focus();
  }

  /** Gives focus back to `control`, or to what is left of its row, where drawing the rows again dropped it to the page. */
  async function keepFocus(control: HTMLElement, rowId: string): Promise<void> {
    await tick();
    if (document.activeElement !== document.body) return;
    if (control.isConnected) {
      // The member may have scrolled away from it, and nothing they did calls them back.
      control.focus({ preventScroll: true });
      return;
    }
    const row = document.getElementById(rowId);
    if (row) {
      row.focus();
      return;
    }
    // The member's own action may be what took the row away, and its handler picks
    // where focus goes. A timer runs after every promise the handler waits on.
    await new Promise((resolve) => setTimeout(resolve));
    if (document.activeElement === document.body) await focusAfterLeaving();
  }

  // A refresh can take away the control that holds focus, or its whole row, and a row
  // that moves in the document drops the focus inside it.
  $effect.pre(() => {
    // Read so that a change to any of them runs this before the rows are drawn again.
    for (const row of uploads.rows) void [row.state, row.phase, row.stalled];
    const control = document.activeElement;
    const rowId = control?.closest('.rows > .list-row')?.id;
    if (control instanceof HTMLElement && rowId) void keepFocus(control, rowId);
  });

  async function retry(row: Upload): Promise<void> {
    if (row.acting || row.cancelling) return;
    const failure = await uploads.retry(row);
    if (failure) announce(failureText(failure), 'assertive');
    await focusRow(row);
  }

  async function fixNames(row: Upload): Promise<void> {
    if (row.acting || row.cancelling) return;
    const failure = await uploads.cancel(row);
    if (failure) {
      announce(failureText(failure), 'assertive');
      await focusRow(row);
      return;
    }
    await tick();
    document.querySelector<HTMLElement>('#upload-choose')?.focus();
  }

  function dismiss(row: Upload): void {
    uploads.dismiss(row);
    void focusAfterLeaving();
  }

  async function cancel(row: Upload): Promise<void> {
    if (row.acting || row.cancelling) return;
    const failure = await uploads.cancel(row);
    if (failure) {
      announce(failureText(failure), 'assertive');
      await focusRow(row);
      return;
    }
    // The heading goes with the last row, so focus falls back to the picker button.
    await focusAfterLeaving();
  }

  function resume(row: Upload): void {
    uploads.resume(row);
    void focusRow(row);
  }

  async function pick(row: Upload, files: File[]): Promise<void> {
    if (uploads.pickAgain(row, files)) {
      await focusRow(row);
    } else {
      // The panel's line changes on the next render; read it after.
      await tick();
      // A mismatch, or some files still missing: the row's panel says which, and so does this.
      const detail = document.getElementById(`upload-${row.submissionId}-detail`)?.textContent?.trim();
      if (detail) announce(detail, row.mismatch !== null ? 'assertive' : 'polite');
    }
  }
</script>

<svelte:document onvisibilitychange={() => void wake.visible()} />

<section class="flow flow-1rem mt-8" aria-labelledby="uploads-heading">
  <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
    <h2 id="uploads-heading" tabindex="-1" class="display text-2xl">{LIST.heading}</h2>
    {#if overall}<p class="text-sm tabular-nums">{overall}</p>{/if}
  </div>
  {#if showNeed}
    <Alert tone="warning" title={need.length === 1 ? LIST.needOne : `${need.length}${LIST.needMany}`}>
      <ul class="list-disc pl-5 text-sm">
        {#each need as row (row.submissionId)}
          <li><a class="link py-1.5" href={`#upload-${row.submissionId}`}>{row.album || row.name}: {viewOf(row).status}</a></li>
        {/each}
      </ul>
    </Alert>
  {/if}
  {#if uploads.rows.length > 0}
    <ul role="list" class="list rows">
      {#each uploads.rows as row (row.submissionId)}
        <UploadRow
          {row}
          onresume={resume}
          onpick={(r, files) => void pick(r, files)}
          oncancel={(r) => void cancel(r)}
          onretry={(r) => void retry(r)}
          onfixnames={(r) => void fixNames(r)}
          ondismiss={dismiss}
          onsettled={(r) => void focusRow(r)}
        />
      {/each}
    </ul>
  {/if}
  {#if uploads.earlier.length > 0}
    <Earlier rows={uploads.earlier} />
  {/if}
  {#if showWake}
    <label class="flex min-h-11 cursor-pointer items-center gap-2 text-sm">
      <input type="checkbox" class="toggle toggle-primary" bind:checked={wake.on} />
      {LIST.wake}
    </label>
  {/if}
</section>
