<!--
@component
The admin's confirm step for removing a member's app password: a modal
`alertdialog`, named by its question, that opens with Cancel focused,
the safe default for a change no app recovers from. It opens whenever
`pending` is set and calls nothing itself. Confirming closes it and
hands the app password to `onconfirm`; every close (Cancel, Escape, or
a confirm) then reaches `onclose`.
-->
<script lang="ts">
  import type { MemberAppPassword } from '#lib/api/volume.js';
  import { CONFIRM_CANCEL } from '#lib/copy/deck.js';
  import { ADMIN_LIST_COLUMNS, confirmAdminRemoveLine } from '#lib/copy/playback.js';

  interface Props {
    pending: MemberAppPassword | null;
    onconfirm: (appPassword: MemberAppPassword) => void;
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
    if (chosen) onconfirm(chosen);
  }
</script>

<dialog class="modal" role="alertdialog" aria-labelledby="admin-remove-question" bind:this={dialog} {onclose}>
  <div class="modal-box">
    {#if pending}
      <p id="admin-remove-question">{confirmAdminRemoveLine(pending.name, pending.displayName)}</p>
    {/if}
    <div class="modal-action">
      <!-- Cancel takes focus on open: the safe default for a change no app recovers from. -->
      <!-- svelte-ignore a11y_autofocus -->
      <button type="button" class="btn" autofocus onclick={() => dialog?.close()}>{CONFIRM_CANCEL}</button>
      <button type="button" class="btn btn-error" onclick={confirm}>{ADMIN_LIST_COLUMNS.remove}</button>
    </div>
  </div>
</dialog>
