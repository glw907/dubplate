<!--
@component
The form that writes an album's note: the hint naming the line music
apps add after it, the field, and Save, Cancel, and, for an album that
has a note, "Remove note".

Typing is never blocked. The length shows from 375 characters and turns
to the error ink past 500, where Save says so above the field, sends
nothing, and puts focus in the field. A length the server refuses reads
the same way. Any other failure shows above the buttons and keeps what
was typed. Saving a blank field removes the note, and closes the form
where there was none.
-->
<script lang="ts">
  import { onDestroy } from 'svelte';
  import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
  import { NOTE_LIMIT, noteLength, type NotedAlbum } from '#lib/api/notes.js';
  import { isSignedOut, announceFeedback, failureFeedback, type Feedback } from '#lib/feedback.js';
  import type { Failure } from '#lib/api/request.js';
  import Alert from '#lib/components/Alert.svelte';
  import Field from '#lib/components/Field.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';

  /** Where the count first shows: three quarters of the limit. */
  const COUNT_FROM = 375;
  /** How long typing pauses before the count is announced. */
  const COUNT_PAUSE_MS = 1_000;

  interface Props {
    /** The field's id, which its notes' ids extend. */
    id: string;
    album: NotedAlbum;
    memberName: string;
    /** What the member has typed, or null while the field holds the saved note. */
    draft: string | null;
    /** Writes the note; answers the failure, or null once it is saved and the form has closed. */
    save: (note: string) => Promise<Failure | null>;
    /** Closes the form and drops the draft. */
    cancel: () => void;
  }

  let { id, album, memberName, draft = $bindable(), save, cancel }: Props = $props();

  const countId = $derived(`${id}-count`);
  const text = $derived(draft ?? album.note);
  const length = $derived(noteLength(text));
  const counted = $derived(length >= COUNT_FROM);

  // Set when Save or the server refused the length, until the next edit.
  let refused = $state(false);
  const tooLong = $derived(refused ? MEMBER_STATE.al_too_long(length) : '');
  let failed = $state.raw<Feedback | null>(null);
  let sending = $state(false);
  let field = $state<HTMLTextAreaElement>();

  let pause: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(pause));

  function typed(value: string): void {
    draft = value;
    refused = false;
    clearTimeout(pause);
    if (counted) pause = setTimeout(() => announce(MEMBER_STATE.al_note_count(length), 'polite'), COUNT_PAUSE_MS);
  }

  function refuseLength(): void {
    refused = true;
    announce(tooLong, 'assertive');
    field?.focus();
  }

  async function send(note: string): Promise<void> {
    if (sending) return;
    clearTimeout(pause);
    clearAnnouncements();
    failed = null;
    if (noteLength(note) > NOTE_LIMIT) {
      refuseLength();
      return;
    }
    if (note.trim() === '' && album.note === '') {
      cancel();
      return;
    }
    sending = true;
    try {
      const failure = await save(note);
      if (failure === null || isSignedOut(failure)) return;
      if (failure.kind === 'refused' && failure.detail === 'note_too_long') {
        refuseLength();
        return;
      }
      failed = failureFeedback(failure);
      announceFeedback(failed);
    } finally {
      sending = false;
    }
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    void send(text);
  }
</script>

<form class="flow flow-row" onsubmit={submit}>
  <Field
    {id}
    label={MEMBER_STATE.al_note_label}
    object={album.title}
    hint={MEMBER_STATE.al_note_hint(MEMBER_STATE.al_line(album.source, memberName))}
    error={tooLong}
    notesFirst
  >
    {#snippet control(describedBy)}
      <!-- Read-only while the note is on its way, so nothing typed then is lost when the form closes. -->
      <textarea
        bind:this={field}
        {id}
        class={['textarea note-field w-full text-base', tooLong !== '' && 'textarea-error']}
        aria-describedby={counted ? `${describedBy} ${countId}` : describedBy}
        aria-invalid={tooLong !== '' || undefined}
        readonly={sending}
        value={text}
        oninput={(event) => typed(event.currentTarget.value)}></textarea>
    {/snippet}
  </Field>
  {#if counted}
    <p id={countId} class={['text-end text-sm tabular-nums', length > NOTE_LIMIT ? 'font-semibold text-ink-error' : 'opacity-80']}>
      {MEMBER_STATE.al_note_count(length)}
    </p>
  {/if}
  {#if failed}
    <Alert tone={failed.tone}>{failed.text}</Alert>
  {/if}
  <div class="flex flex-wrap items-center gap-2 pt-1">
    <button type="submit" class="btn btn-primary" aria-disabled={sending || undefined}>{MEMBER_STATE.al_save}</button>
    <button type="button" class="btn btn-ghost px-3" onclick={cancel}>{MEMBER_STATE.al_cancel}</button>
    {#if album.note !== ''}
      <button type="button" class="btn ms-auto btn-ghost px-3" aria-disabled={sending || undefined} onclick={() => void send('')}
        >{MEMBER_STATE.al_remove}</button
      >
    {/if}
  </div>
</form>
