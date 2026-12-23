<!--
@component
The form that writes an album's note: the hint naming the line music
apps add after it and, for another member's album, who added it, the field, and Save, Cancel, and, for an album that
has a note, "Remove note".

Typing is never blocked. The length shows from 375 characters and turns
to the error ink past 500, where Save says so above the field, sends
nothing, and puts focus in the field. A length the server refuses reads
the same way. Any other failure shows above the buttons and keeps what
was typed, an ended session included, which offers a sign-in in a new
tab. Saving a blank field removes the note, and closes the form
where there was none.
-->
<script lang="ts">
  import { onDestroy } from 'svelte';
  import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
  import { cleanNote, NOTE_LIMIT, noteLength, type NotedAlbum } from '#lib/api/notes.js';
  import type { Failure } from '#lib/api/request.js';
  import Field from '#lib/components/Field.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';

  import { noticeOf, type Unsaved } from './albums.svelte.js';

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
    /** The last note sent, when it did not save. */
    unsaved: Unsaved | null;
    /** Whether a note is on its way, which the row holds since it outlives the form. */
    sending: boolean;
    /** The id of the album's title, which tells one open form's buttons from another's. */
    describedBy: string;
    /** Writes the note; answers the failure, or null once it is saved and the form has closed. */
    save: (note: string) => Promise<Failure | null>;
    /** Closes the form and drops the draft. */
    cancel: () => void;
  }

  let { id, album, memberName, draft = $bindable(), unsaved, sending, describedBy: titleId, save, cancel }: Props = $props();

  const countId = $derived(`${id}-count`);
  const hint = $derived(
    album.yours || album.adder === null
      ? MEMBER_STATE.al_note_hint(MEMBER_STATE.al_line(album.source, memberName))
      : MEMBER_STATE.al_note_hint_admin(album.adder, MEMBER_STATE.al_line(album.source, album.adder))
  );
  const text = $derived(draft ?? album.note);
  const length = $derived(noteLength(text));
  const counted = $derived(length >= COUNT_FROM);

  // Set when Save refused the length, until the next edit; the server's refusal reads the same way.
  let refused = $state(false);
  const serverRefused = $derived(unsaved?.failure.kind === 'refused' && unsaved.failure.detail === 'note_too_long');
  const tooLong = $derived(refused || serverRefused ? MEMBER_STATE.al_too_long(length) : '');
  const failed = $derived(unsaved === null || serverRefused ? null : noticeOf(unsaved.failure, () => send(unsaved.note === '')));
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
    announce(tooLong, 'assertive');
    field?.focus();
  }

  /** Sends what the field holds, or, to remove the note, nothing. */
  async function send(remove: boolean): Promise<void> {
    if (sending) return;
    clearTimeout(pause);
    clearAnnouncements();
    const note = remove ? '' : text;
    if (noteLength(note) > NOTE_LIMIT) {
      refused = true;
      refuseLength();
      return;
    }
    if (cleanNote(note) === '' && album.note === '') {
      cancel();
      return;
    }
    const failure = await save(note);
    if (failure === null) return;
    if (failure.kind === 'refused' && failure.detail === 'note_too_long') {
      refuseLength();
      return;
    }
    // The notice's own control left with the notice when it was the one pressed.
    if (document.activeElement === document.body) field?.focus();
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    void send(false);
  }
</script>

<form class="flow flow-row" onsubmit={submit}>
  <Field
    {id}
    label={MEMBER_STATE.al_note_label}
    object={album.title}
    {hint}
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
  <WriteNotice notice={failed} id={`${id}-failed`} />
  <div class="flex flex-wrap items-center gap-2 pt-1">
    <button type="submit" class="btn btn-primary" aria-describedby={titleId} aria-disabled={sending || undefined}>{MEMBER_STATE.al_save}</button>
    <button type="button" class="btn btn-ghost px-3" aria-describedby={titleId} aria-disabled={sending || undefined} onclick={cancel}
      >{MEMBER_STATE.al_cancel}</button
    >
    {#if album.note !== ''}
      <button
        type="button"
        class="btn ms-auto btn-ghost px-3"
        aria-describedby={titleId}
        aria-disabled={sending || undefined}
        onclick={() => void send(true)}>{MEMBER_STATE.al_remove}</button
      >
    {/if}
  </div>
</form>
