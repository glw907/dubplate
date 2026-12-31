<!--
@component
The confirm step before a change nobody can take back: a modal
`alertdialog`, named by its question and described by its `text`, that
opens with its first button focused, the safe default. It opens whenever
`question` is set, closes when it goes back to null, and calls nothing itself. Confirming hands the change to `onconfirm` and closes it. Every
close (the first button, Escape, a confirm, or the question going) then reaches `onclose`. A close
that was not a confirm returns focus to `opener`; a confirmed change
moves focus itself, once it has settled.
-->
<script lang="ts">
  import { CONFIRM_CANCEL } from '#lib/copy/deck.js';

  interface Props {
    /** The question to ask, or null while nothing waits to be confirmed. */
    question: string | null;
    /** What the change does, under the question, where the question alone doesn't say. */
    text?: string;
    /** The confirm button's label, which names the change. */
    confirmLabel: string;
    /** The first button's label, where "Cancel" would read as the change itself. */
    keepLabel?: string;
    /**
     * The control that asked, which gets focus back on a cancel. The
     * page passes it because a click does not focus a button in every
     * browser, so the dialog's own focus return can land on the body.
     */
    opener: HTMLElement | null;
    onconfirm: () => void;
    onclose: () => void;
  }

  let { question, text = '', confirmLabel, keepLabel = CONFIRM_CANCEL, opener, onconfirm, onclose }: Props = $props();

  const uid = $props.id();
  const questionId = `${uid}-question`;
  const textId = `${uid}-text`;

  let dialog = $state<HTMLDialogElement | null>(null);
  let confirmed = false;

  // The question is the modal's accessible name, so the modal opens
  // only after the effect sees it rendered.
  $effect(() => {
    if (question && dialog && !dialog.open) dialog.showModal();
    else if (!question && dialog?.open) dialog.close();
  });

  // The dialog closes first, so focus `onconfirm` moves is never
  // overwritten by the close; the `close` event is queued, so the page
  // still holds the pending change when `onconfirm` reads it.
  function confirm(): void {
    confirmed = true;
    dialog?.close();
    onconfirm();
  }

  function closed(): void {
    const back = confirmed ? null : opener;
    confirmed = false;
    onclose();
    back?.focus();
  }
</script>

<!-- `mt-0`, since a `flow` parent would push the whole layer, its backdrop included, down by the flow space. -->
<dialog
  class="modal mt-0"
  role="alertdialog"
  aria-labelledby={questionId}
  aria-describedby={text ? textId : undefined}
  bind:this={dialog}
  onclose={closed}
>
  <div class="modal-box">
    {#if question}
      <p id={questionId} class={['wrap-anywhere', text && 'font-semibold']}>{question}</p>
      {#if text}
        <p id={textId} class="mt-2 text-pretty">{text}</p>
      {/if}
    {/if}
    <div class="modal-action">
      <!-- The first button takes focus on open: the safe default for a change nobody can take back. -->
      <!-- svelte-ignore a11y_autofocus -->
      <button type="button" class="btn" autofocus onclick={() => dialog?.close()}>{keepLabel}</button>
      <button type="button" class="btn btn-error btn-outline" onclick={confirm}>{confirmLabel}</button>
    </div>
  </div>
</dialog>
