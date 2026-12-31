<!--
@component
What an admin does about a member's report: answers it, or dismisses it
with or without a word. `answer` and `dismiss` each answer their failure
or null, and the page moves focus after a null, since the form leaves with
its row.

An answer with nothing in it is not sent: the field says so and takes
focus, until its next change. A failure shows as a notice over the buttons
and keeps what was typed. A send on its way keeps its button's words and
focus, and ignores a second press.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import type { Failure } from '#lib/api/request.js';
  import Field from '#lib/components/Field.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { DECIDE } from '#lib/copy/decide.js';
  import { WAITING } from '#lib/copy/waiting.js';
  import { announce } from '#lib/announcer.svelte.js';
  import { announceFeedback, failureFeedback, needsReauthentication } from '#lib/feedback.js';
  import type { Sending } from './waiting.svelte.js';

  interface Props {
    /** Prefixes every control's id, so it is unique on the page. */
    id: string;
    /** The id of the album's name, which names the form and describes each button. */
    nameId: string;
    /** The display name of the member who sent the report. */
    who: string;
    /** What is on its way for the report, which puts the spinner on its button. */
    sending: Sending | undefined;
    answer: (note: string) => Promise<Failure | null>;
    dismiss: (note: string) => Promise<Failure | null>;
    onclose: () => void;
  }

  const { id, nameId, who, sending, answer, dismiss, onclose }: Props = $props();

  const busy = $derived(sending !== undefined);
  let note = $state('');
  let error = $state('');
  let notice = $state<Notice | null>(null);
  let field = $state<HTMLTextAreaElement | null>(null);
  let answerButton = $state<HTMLButtonElement | null>(null);
  let dismissButton = $state<HTMLButtonElement | null>(null);

  async function send(write: typeof answer, button: HTMLButtonElement | null): Promise<void> {
    if (busy) return;
    notice = null;
    error = write === answer && note.trim() === '' ? WAITING.answer_blank(who) : '';
    if (error !== '') {
      await tick();
      announce(error, 'assertive');
      field?.focus();
      return;
    }
    const failure = await write(note.trim());
    if (failure === null) return;
    // The notice leaves with its button, so focus goes to the one that stays.
    const retry = (): Promise<void> => {
      button?.focus();
      return send(write, button);
    };
    notice = { ...failureFeedback(failure), reauthenticate: needsReauthentication(failure) ? { retry } : null };
    announceFeedback(notice);
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    void send(answer, answerButton);
  }
</script>

{#snippet spinner(on: boolean)}
  {#if on}<span class="loading loading-spinner loading-sm" aria-hidden="true"></span>{/if}
{/snippet}

<form class="flow flow-row" aria-labelledby={nameId} novalidate onsubmit={submit}>
  <Field id={`${id}-note`} label={WAITING.answer_field(who)} marker="" hint={WAITING.answer_hint(who)} notesFirst {error}>
    {#snippet control(describedBy)}
      <textarea
        id={`${id}-note`}
        bind:this={field}
        class="textarea w-full"
        rows="3"
        maxlength="1000"
        readonly={busy}
        bind:value={note}
        oninput={() => (error = '')}
        aria-invalid={error ? 'true' : undefined}
        aria-describedby={describedBy}
      ></textarea>
    {/snippet}
  </Field>
  <WriteNotice {notice} id={`${id}-notice`} />
  <div class="flex flex-wrap gap-2 pt-1">
    <button bind:this={answerButton} type="submit" class="btn btn-primary" aria-describedby={nameId} aria-disabled={busy}>
      {@render spinner(sending === 'answer')}{WAITING.answer_send}
    </button>
    <button
      bind:this={dismissButton}
      type="button"
      class="btn"
      aria-describedby={nameId}
      aria-disabled={busy}
      onclick={() => void send(dismiss, dismissButton)}
    >
      {@render spinner(sending === 'dismiss')}{WAITING.answer_dismiss}
    </button>
    <button type="button" class="btn btn-ghost" aria-describedby={nameId} aria-disabled={busy} onclick={() => !busy && onclose()}>{DECIDE.close}</button>
  </div>
</form>
