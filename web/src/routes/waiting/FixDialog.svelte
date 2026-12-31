<!--
@component
The dialog that changes a reported album's release: one address, which
starts from the release the album has now. It is modal from the moment it
mounts, so the page mounts it to ask and removes it once `save` answers
null. Focus after either is the page's too.

A refusal about the address shows under the field and takes focus there.
Any other failure shows as an alert over the buttons, with the address
kept. A separate track has no release to change, so Save goes with that
alert. Cancel, Escape, and a press outside the box all reach `onclose`,
and do nothing while a save is on its way, whose refusal would have
nowhere to show.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import type { Failure } from '#lib/api/request.js';
  import ExternalLink from '#lib/components/ExternalLink.svelte';
  import Field from '#lib/components/Field.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { API_DETAILS, CONFIRM_CANCEL, SETTING_SAVE } from '#lib/copy/deck.js';
  import { DECIDE } from '#lib/copy/decide.js';
  import { WAITING } from '#lib/copy/waiting.js';
  import { failureText, type Feedback } from '#lib/feedback.js';
  import { noticeOf } from '#lib/notice.js';
  import { releaseSearch } from '#lib/release.js';

  interface Props {
    title: string;
    artist: string;
    /** The address of the album's release, or empty. One that arrives late still fills a field nobody typed in. */
    current: string;
    /** Whether a save is on its way. */
    busy: boolean;
    /** Sends the address, and answers why the dialog stays, or null. */
    save: (address: string) => Promise<Failure | null>;
    onclose: () => void;
  }

  const { title, artist, current, busy, save, onclose }: Props = $props();

  /** The refusals that are about the address, and not about reaching MusicBrainz to check it. */
  const ADDRESS_DETAILS: readonly string[] = ['not_a_release_link', 'no_such_release', 'release_weak', 'release_held'];

  const uid = $props.id();
  const noticeText = `${uid}-notice-text`;

  let dialog: HTMLDialogElement;
  let field = $state<HTMLInputElement | null>(null);
  let sender = $state<HTMLButtonElement | null>(null);
  let typed = $state<string | null>(null);
  const address = $derived(typed ?? current);
  let error = $state('');
  let notice = $state.raw<Feedback | Notice | null>(null);
  let separate = $state(false);
  /** Where the press began: one that selects the address and ends outside the box must not close it. */
  let pressed: EventTarget | null = null;

  onMount(() => dialog.showModal());

  async function refuse(line: string): Promise<void> {
    error = line;
    await tick();
    field?.focus();
  }

  async function send(): Promise<void> {
    if (busy) return;
    notice = null;
    error = '';
    // Focus that comes back to the field reads its error out, also after Enter there.
    sender?.focus();
    if (address.trim() === '') return refuse(API_DETAILS.not_a_release_link);
    const failure = await save(address);
    if (failure === null) return;
    if (failure.kind === 'refused') {
      if (failure.tracks) return refuse(WAITING.fix_wrong_count(failure.tracks.release, failure.tracks.upload));
      if (ADDRESS_DETAILS.includes(failure.detail)) return refuse(failureText(failure));
      if (failure.code === 'invalid_request' && failure.detail === '') {
        separate = true;
        notice = { tone: 'error', text: WAITING.fix_separate };
        await tick();
        document.getElementById(noticeText)?.focus();
        return;
      }
    }
    notice = noticeOf(failure, sender, send);
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    if (!separate) void send();
  }

  function leave(): void {
    if (!busy) onclose();
  }
</script>

<!-- `mt-0`, as in ConfirmDialog. A press on the dialog itself is one outside its box. -->
<dialog
  class="modal mt-0"
  aria-labelledby={`${uid}-title`}
  bind:this={dialog}
  onpointerdown={(event) => (pressed = event.target)}
  onclick={(event) => event.target === dialog && pressed === dialog && leave()}
  onkeydown={(event) => event.key === 'Escape' && busy && event.preventDefault()}
  {onclose}
>
  <form class="modal-box" novalidate onsubmit={submit}>
    <h2 id={`${uid}-title`} class="text-xl font-bold wrap-anywhere">{WAITING.fix_title(title)}</h2>
    <div class="flow flow-row mt-4 text-pretty">
      <Field id={`${uid}-release`} label={DECIDE.releaseField} hint={WAITING.fix_hint} hintFirst {error}>
        {#snippet control(describedBy)}
          <!-- svelte-ignore a11y_autofocus -->
          <input
            id={`${uid}-release`}
            bind:this={field}
            type="text"
            class="input w-full"
            inputmode="url"
            autocomplete="off"
            data-1p-ignore
            autofocus
            readonly={busy}
            value={address}
            oninput={(event) => {
              typed = event.currentTarget.value;
              error = '';
            }}
            aria-invalid={error ? 'true' : undefined}
            aria-describedby={describedBy}
          />
        {/snippet}
      </Field>
      <p><ExternalLink href={releaseSearch(artist, title)} class="link link-target">{DECIDE.releaseSearch}</ExternalLink></p>
      <!-- The page's live regions are inert behind a modal, so the notice is one itself. -->
      <div role="alert"><WriteNotice {notice} id={`${uid}-notice`} textId={noticeText} /></div>
    </div>
    <div class="modal-action">
      <button type="button" class="btn btn-ghost" aria-disabled={busy} onclick={leave}>{CONFIRM_CANCEL}</button>
      {#if !separate}
        <button type="submit" class="btn btn-primary" bind:this={sender} aria-disabled={busy}>
          {#if busy}<span class="loading loading-spinner loading-sm" aria-hidden="true"></span>{/if}{SETTING_SAVE}
        </button>
      {/if}
    </div>
  </form>
</dialog>
