<!--
@component
The confirm step before a change nobody can take back: a modal
`alertdialog`, named by its question, that opens with Cancel focused,
the safe default. It opens whenever `question` is set and calls nothing
itself. Confirming hands the change to `onconfirm` and closes it. Every
close (Cancel, Escape, or a confirm) then reaches `onclose`. The
dialog's own closing steps return focus to the control that had it when
the modal opened, and a confirmed change moves focus on from there once
it has settled.
-->
<script lang="ts">
  import { CONFIRM_CANCEL } from '#lib/copy/deck.js';

  interface Props {
    /** The question to ask, or null while nothing waits to be confirmed. */
    question: string | null;
    /** The confirm button's label, which names the change. */
    confirmLabel: string;
    onconfirm: () => void;
    onclose: () => void;
  }

  let { question, confirmLabel, onconfirm, onclose }: Props = $props();

  const uid = $props.id();
  const questionId = `${uid}-question`;

  let dialog = $state<HTMLDialogElement | null>(null);

  // The question is the modal's accessible name, so the modal opens
  // only after the effect sees it rendered.
  $effect(() => {
    if (question && dialog && !dialog.open) dialog.showModal();
  });

  function confirm(): void {
    onconfirm();
    dialog?.close();
  }
</script>

<dialog class="modal" role="alertdialog" aria-labelledby={questionId} bind:this={dialog} {onclose}>
  <div class="modal-box">
    {#if question}
      <p id={questionId}>{question}</p>
    {/if}
    <div class="modal-action">
      <!-- svelte-ignore a11y_autofocus -->
      <button type="button" class="btn" autofocus onclick={() => dialog?.close()}>{CONFIRM_CANCEL}</button>
      <button type="button" class="btn btn-error" onclick={confirm}>{confirmLabel}</button>
    </div>
  </div>
</dialog>
