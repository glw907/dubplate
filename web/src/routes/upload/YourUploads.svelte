<!--
@component
"Your uploads": the heading with the overall line while bytes are to
send, or "All done" once every upload above "Earlier" is in; the
summary of uploads that wait on the member's decision (each a link to
its row); the rows, a refusal not yet dismissed on top; the "Earlier"
fold of finished uploads; and the screen switch while any row has
bytes to send, paused ones included, where the browser can hold the
screen on.

Canceling an upload that waits on a person asks first, in the page's one
dialog, which closes if the upload moves on before the answer. An upload
still on its way ends at once.

Focus never drops to the page while an upload is listed. A canceled row
hands it to the next row's first control, or to the row itself where that
control is a Cancel that asks nothing, or to the heading after the last one. A dismissed row hands it to the heading, and with no list left both
go to the picker button. A refused action and one that ends a row's panel
(Resume, a good re-pick, a retry, an answer) focus the row itself. So does a refresh that
takes away the control in focus; any other refresh leaves focus alone.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { announce } from '#lib/announcer.svelte.js';
  import Alert from '#lib/components/Alert.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Section from '#lib/components/Section.svelte';
  import { DECIDE } from '#lib/copy/decide.js';
  import { LIST } from '#lib/copy/upload.js';
  import { failureText } from '#lib/feedback.js';
  import Earlier from '#lib/upload/rows/Earlier.svelte';
  import UploadRow from '#lib/upload/rows/UploadRow.svelte';
  import { countOf, needsDecision, viewOf } from '#lib/upload/rows/status.js';
  import { isFound, uploads, type Upload } from '#lib/upload/store.svelte.js';
  import { WakeSwitch } from '#lib/upload/wake.svelte.js';

  const wake = new WakeSwitch();

  /** The upload whose cancel waits on the dialog's answer, as it stood then, and the button that asked. */
  let asking = $state.raw<{ row: Upload; state: Upload['state']; opener: HTMLElement } | null>(null);
  /** The question goes with what it was asked about: an answer to it could delete an album an admin has since sent back. */
  const question = $derived(asking && asking.row.state === asking.state && uploads.list.includes(asking.row) ? DECIDE.cancelAsk(asking.row.album || asking.row.name) : null);

  /** Rows whose bytes are still on their way: sending, waiting, or stopped. */
  const onTheirWay = $derived(uploads.list.filter((r) => r.phase === 'sending' || r.phase === 'waiting' || r.phase === 'stopped'));
  const overall = $derived.by(() => {
    if (onTheirWay.length === 0) return uploads.rows.length > 0 && uploads.rows.every((r) => isFound(r.state)) ? LIST.allDone : '';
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

  /** Focus on the row itself, or where focus goes after a row that has left. */
  async function focusRow(row: Upload): Promise<void> {
    await tick();
    const at = document.getElementById(`upload-${row.submissionId}`);
    if (at) at.focus();
    else await focusAfterLeaving();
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

  function dismiss(row: Upload): void {
    uploads.dismiss(row);
    void focusAfterLeaving();
  }

  function askOrCancel(row: Upload, opener: HTMLElement): void {
    if (row.state === 'pushed_back' || row.state === 'asked') asking = { row, state: row.state, opener };
    else void cancel(row);
  }

  /** The dialog gives focus back to the button that asked, unless a change to the row took it away. */
  function stopAsking(): void {
    const was = asking;
    asking = null;
    if (was && !was.opener.isConnected) void focusRow(was.row);
  }

  async function cancel(row: Upload): Promise<void> {
    if (row.acting || row.cancelling) return;
    const next = uploads.rows[uploads.rows.indexOf(row) + 1];
    const failure = await uploads.cancel(row);
    if (failure) {
      announce(failureText(failure), 'assertive');
      await focusRow(row);
      return;
    }
    if (uploads.list.includes(row)) {
      // It had stopped waiting before the cancel reached it, and the row now says where it went.
      await focusRow(row);
      return;
    }
    announce(DECIDE.canceled, 'polite');
    await tick();
    const after = next && document.getElementById(`upload-${next.submissionId}`);
    // Enter held or pressed twice must not cancel the next upload too, and one still being sent has no dialog to stop it.
    if (after) (next.state === 'uploading' ? after : (firstControl(after) ?? after)).focus();
    else await focusAfterLeaving();
  }

  /** The first control in `row` that is drawn: a narrow row hides one of its two cancel buttons. */
  function firstControl(row: HTMLElement): HTMLElement | undefined {
    return Array.from(row.querySelectorAll<HTMLElement>('button, a[href], input')).find((control) => control.checkVisibility());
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

<Section id="uploads-heading" title={LIST.heading} aside={overall}>
  {#if showNeed}
    <Alert tone="warning" title={need.length === 1 ? LIST.needOne : `${need.length}${LIST.needMany}`}>
      <ul class="list-disc pl-5 text-sm">
        {#each need as row (row.submissionId)}
          <li><a class="link block w-fit py-1.5 wrap-anywhere" href={`#upload-${row.submissionId}`}>{row.album || row.name}: {viewOf(row).status}</a></li>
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
          oncancel={askOrCancel}
          onretry={(r) => void retry(r)}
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
</Section>

<ConfirmDialog
  {question}
  text={DECIDE.cancelText}
  confirmLabel={DECIDE.cancel}
  keepLabel={DECIDE.cancelKeep}
  opener={asking?.opener ?? null}
  onconfirm={() => asking && void cancel(asking.row)}
  onclose={stopAsking}
/>
