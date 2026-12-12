<!--
@component
The upload page's single-pointer path (W6.10, W7.19): the dashed target
that names the drop, and the buttons that open the file picker, which
keeps `.flac` and `.zip` files. A folder button opens the folder picker
where the browser has one. On an iPhone or iPad there is no folder
picker and no drag, so the target offers "Choose from Files", the
picker's multi-select hint, and "What can I upload?", which shows the
drop hint the desktop path prints. The two file inputs stay in the page,
hidden, and each pick reaches `onpick` with its files.
-->
<script lang="ts">
  import { DROP, IOS } from '#lib/copy/upload.js';

  interface Props {
    /** Whether the page already holds something, so the target takes less room. */
    compact: boolean;
    /** Whether the page runs on an iPhone or iPad. */
    ios: boolean;
    /** Whether an upload runs, during which the buttons open no picker. */
    busy: boolean;
    onpick: (files: File[]) => void;
  }

  let { compact, ios, busy, onpick }: Props = $props();

  function open(input: HTMLInputElement | undefined): void {
    if (!busy) input?.click();
  }

  let filesInput: HTMLInputElement | undefined = $state();
  let folderInput: HTMLInputElement | undefined = $state();
  let showWhat = $state(false);

  function picked(event: Event & { currentTarget: HTMLInputElement }): void {
    const files = Array.from(event.currentTarget.files ?? []);
    // A cleared value lets the same files be picked again after a removal.
    event.currentTarget.value = '';
    if (files.length > 0) onpick(files);
  }
</script>

<input
  bind:this={filesInput}
  id="upload-files"
  type="file"
  class="hidden"
  multiple
  accept=".flac,.zip"
  aria-label={ios ? IOS.choose : DROP.chooseFiles}
  onchange={picked}
/>
{#if ios}
  <div class="drop-target flow p-6 text-center [--flow-space:.75rem]">
    <button id="upload-choose" type="button" class="btn btn-primary" aria-disabled={busy ? 'true' : undefined} onclick={() => open(filesInput)}>{IOS.choose}</button>
    <p class="text-sm">
      {IOS.hintLead}<b>{IOS.hintMore}</b>{IOS.hintMiddle}<b>{IOS.hintSelect}</b>{IOS.hintTail}
    </p>
    <button type="button" class="btn btn-ghost" aria-expanded={showWhat} aria-controls="upload-what" onclick={() => (showWhat = !showWhat)}>
      {IOS.whatCan}
    </button>
    <p id="upload-what" class="text-sm opacity-80" hidden={!showWhat}>{DROP.hint}</p>
  </div>
{:else}
  <input bind:this={folderInput} id="upload-folder" type="file" class="hidden" webkitdirectory aria-label={DROP.chooseFolder} onchange={picked} />
  <div class={['drop-target flow text-center [--flow-space:.75rem]', compact ? 'p-5' : 'p-8']}>
    <p class="display text-xl">{DROP.heading}</p>
    <p class="text-sm">{DROP.or}</p>
    <div class="flex flex-wrap justify-center gap-2">
      <button id="upload-choose" type="button" class="btn btn-primary" aria-disabled={busy ? 'true' : undefined} onclick={() => open(filesInput)}>{DROP.chooseFiles}</button>
      <button type="button" class="btn" aria-disabled={busy ? 'true' : undefined} onclick={() => open(folderInput)}>{DROP.chooseFolder}</button>
    </div>
    <p class="text-sm opacity-80">{DROP.hint}</p>
  </div>
{/if}

<style>
  .drop-target {
    border: 2px dashed var(--color-base-content);
    border-radius: var(--radius-box);
  }
</style>
