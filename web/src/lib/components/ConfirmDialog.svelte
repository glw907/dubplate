<!--
@component
The members page's confirm step for a removal or a demotion: a modal
`alertdialog`, named by its question, that opens with Cancel focused,
the safe default for a destructive change. It opens whenever `pending`
is set and calls nothing itself. Confirming closes it and hands the
change to `onconfirm`; every close (Cancel, Escape, or a confirm) then
reaches `onclose`.
-->
<script lang="ts" module>
  export type MemberChange = 'remove' | 'demote';
</script>

<script lang="ts">
  import type { Member } from '#lib/api/v1.js';
  import { CONFIRM_CANCEL, CONFIRM_DEMOTE, CONFIRM_REMOVE, confirmDemoteLine, confirmRemoveLine } from '#lib/copy/deck.js';

  interface Props {
    pending: { change: MemberChange; member: Member } | null;
    onconfirm: (change: MemberChange, member: Member) => void;
    onclose: () => void;
  }

  let { pending, onconfirm, onclose }: Props = $props();

  let dialog = $state<HTMLDialogElement | null>(null);

  // The question is the modal's accessible name, so the modal opens
  // only after the effect sees it rendered.
  $effect(() => {
    if (pending && dialog && !dialog.open) dialog.showModal();
  });

  function confirm(): void {
    const chosen = pending;
    dialog?.close();
    if (chosen) onconfirm(chosen.change, chosen.member);
  }
</script>

<dialog class="modal" role="alertdialog" aria-labelledby="confirm-question" bind:this={dialog} {onclose}>
  <div class="modal-box">
    {#if pending}
      <p id="confirm-question">
        {pending.change === 'remove' ? confirmRemoveLine(pending.member.displayName) : confirmDemoteLine(pending.member.displayName)}
      </p>
    {/if}
    <div class="modal-action">
      <!-- svelte-ignore a11y_autofocus -->
      <button type="button" class="btn" autofocus onclick={() => dialog?.close()}>{CONFIRM_CANCEL}</button>
      <button type="button" class="btn btn-error" onclick={confirm}>
        {pending?.change === 'demote' ? CONFIRM_DEMOTE : CONFIRM_REMOVE}
      </button>
    </div>
  </div>
</dialog>
