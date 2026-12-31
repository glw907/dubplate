<!--
@component
What a member says is wrong with the album they chose: the kind of
problem, where it is, and a note if they like. A wrong cover belongs to
the whole album, so that kind asks for no track.

With no kind chosen nothing is sent: the question says so and takes focus.
So does a problem the member already reported, until the kind changes. Any
other failure shows as a notice over the buttons. What was filled in stays
each time. A report on its way keeps its button's words and focus, ignores
a second press, and holds the form as it was sent.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import { announce } from '#lib/announcer.svelte.js';
  import { isReportKind, REPORT_KINDS, type FoundAlbum, type ReportKind } from '#lib/api/queue.js';
  import type { Failure } from '#lib/api/request.js';
  import ChoiceGroup from '#lib/components/ChoiceGroup.svelte';
  import Field from '#lib/components/Field.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { REPORT } from '#lib/copy/report.js';
  import { failureText } from '#lib/feedback.js';
  import { noticeOf } from '#lib/notice.js';
  import type { Draft } from './report.svelte.js';

  interface Props {
    album: FoundAlbum;
    /** The id of the album's name, which names the form. */
    nameId: string;
    draft: Draft;
    /** Whether the report is on its way. */
    busy: boolean;
    /** Sends the draft. The form leaves with a null. */
    send: (kind: ReportKind) => Promise<Failure | null>;
    oncancel: () => void;
  }

  let { album, nameId, draft = $bindable(), busy, send, oncancel }: Props = $props();

  const KINDS = REPORT_KINDS.map((kind) => ({ value: kind, label: REPORT[`kind_${kind}`] }));

  const discs = $derived(new Set(album.tracks.map((track) => track.disc)).size);
  let form = $state<HTMLFormElement | null>(null);
  let error = $state('');
  let notice = $state<Notice | null>(null);

  async function refuseKind(text: string): Promise<void> {
    error = text;
    await tick();
    announce(text, 'assertive');
    const kind = form?.querySelector<HTMLInputElement>('input:checked') ?? form?.querySelector<HTMLInputElement>('input');
    kind?.focus();
  }

  async function submit(button: HTMLElement | null): Promise<void> {
    if (busy) return;
    notice = null;
    error = '';
    if (draft.kind === undefined) return refuseKind(REPORT.kind_blank);
    // Enter in a question submits from there, and the questions lose focus while the report is on its way.
    button?.focus();
    const failure = await send(draft.kind);
    if (failure === null) return;
    if (failure.kind === 'refused' && failure.detail === 'already_reported') return refuseKind(failureText(failure));
    notice = noticeOf(failure, button, () => submit(button));
  }

  function onsubmit(event: SubmitEvent): void {
    event.preventDefault();
    void submit(event.submitter);
  }
</script>

<form bind:this={form} class="flow" aria-labelledby={nameId} novalidate {onsubmit}>
  <ChoiceGroup
    legend={REPORT.kind}
    name="report-kind"
    choices={KINDS}
    required
    disabled={busy}
    {error}
    bind:value={
      () => draft.kind,
      (kind) => {
        draft.kind = isReportKind(kind) ? kind : undefined;
        error = '';
      }
    }
  />
  {#if draft.kind !== 'cover'}
    <Field id="report-where" label={REPORT.where}>
      {#snippet control(describedBy)}
        <select id="report-where" class="select w-full sm:max-w-md" aria-describedby={describedBy} disabled={busy} bind:value={draft.trackId}>
          <option value="">{REPORT.whole}</option>
          {#each album.tracks as track (track.trackId)}
            <option value={track.trackId}>
              {discs > 1 ? REPORT.disc_track(track.disc, track.number, track.title) : REPORT.track(track.number, track.title)}
            </option>
          {/each}
        </select>
      {/snippet}
    </Field>
  {/if}
  <Field id="report-note" label={REPORT.note} marker={REPORT.optional} hint={REPORT.note_hint} hintFirst>
    {#snippet control(describedBy)}
      <textarea
        id="report-note"
        class="textarea w-full sm:max-w-md"
        rows="3"
        maxlength="1000"
        readonly={busy}
        bind:value={draft.note}
        aria-describedby={describedBy}
      ></textarea>
    {/snippet}
  </Field>
  <WriteNotice {notice} id="report-notice" />
  <div class="flex flex-wrap gap-2 pt-1">
    <button type="submit" class="btn btn-primary" aria-disabled={busy}>
      {#if busy}<span class="loading loading-spinner loading-sm" aria-hidden="true"></span>{/if}{REPORT.send}
    </button>
    <button type="button" class="btn btn-ghost" aria-disabled={busy} onclick={() => !busy && oncancel()}>{REPORT.cancel}</button>
  </div>
</form>
