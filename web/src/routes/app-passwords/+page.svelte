<!--
@component
The app passwords page: every member's list of the app passwords their
music apps sign in with, the form that makes one, and a control on
each row that removes it. The list comes in the page's order
(`order.ts`): by last use, with any no app has signed in with for 90
days first, each tagged. The list and every write go through the
page's controller (`app-passwords.svelte.ts`), and `AdminPage` renders
each status but `ok`.

A new password shows once, in the panel over the list, with the
username and the server address a music app asks for; focus moves to
the panel's first line. The page never stores the password: a reload,
leaving the page, or the next make clears it, and so does removing it;
removing another keeps it. At the member's cap the form gives
way to the line saying so. A removal asks first (`RemoveDialog`) and
calls nothing until the member confirms.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { resolve } from '$app/paths';
  import { createAppPassword, removeMyAppPassword, type AppPassword, type MadeAppPassword } from '#lib/api/apppass.js';
  import AdminPage from '#lib/components/AdminPage.svelte';
  import Alert from '#lib/components/Alert.svelte';
  import {
    ADMIN_SEES,
    APP_PASSWORDS_EMPTY,
    APP_PASSWORDS_LEAD,
    APP_PASSWORDS_TITLE,
    MAKE_APP_PASSWORD,
    NAME_HINT,
    NAME_LABEL,
    NOT_USED_TAG,
    REMOVE_APP_PASSWORD,
    SHOWN_ONCE,
    UNREADABLE_LINE,
    atCapLine,
    serverAddressLine,
    usernameLine
  } from '#lib/copy/playback.js';
  import { createAppPasswords } from './app-passwords.svelte.js';
  import { isStale, ordered } from './order.js';
  import PasswordField from './PasswordField.svelte';
  import RemoveDialog from './RemoveDialog.svelte';

  const NAME_ID = 'app-password-name';
  const NAME_HINT_ID = 'app-password-name-hint';
  const OUTCOME_ID = 'app-password-outcome';

  const list = createAppPasswords();

  // The address a music app connects to: this page's own origin and the
  // owned prefix, read off the login page's resolved path as the client
  // composes its endpoints (`#lib/api/request.ts`, which refuses to load
  // under hash routing, so the path here always ends in /login). A music
  // app adds `/rest` itself.
  const serverAddress = new URL(resolve('login').slice(0, -'login'.length), window.location.href).href.replace(/\/$/, '');

  const shown = $derived(ordered(list.entries, list.readAt));
  const atCap = $derived(list.entries.length >= list.cap);

  let name = $state('');
  // Set when the server refused the last make, so the name field says so until it is edited.
  let nameRefused = $state(false);
  let made = $state.raw<MadeAppPassword | null>(null);
  let madeLine = $state<HTMLElement | null>(null);
  let nameInput = $state<HTMLInputElement | null>(null);
  let listLine = $state<HTMLElement | null>(null);
  let capLine = $state<HTMLElement | null>(null);

  let pending = $state.raw<AppPassword | null>(null);
  // The control that opened the confirm step, which gets focus back when it closes.
  let opener: HTMLElement | null = null;

  async function make(): Promise<void> {
    if (list.busy) return;
    made = null;
    nameRefused = false;
    await list.write(
      () => createAppPassword(name.trim()),
      async (value) => {
        made = value;
        name = '';
        await tick();
        madeLine?.focus();
      },
      // Only a refusal of the name marks the field; any other (the cap
      // reached from another tab, a failure on the way) leaves the
      // field as typed and is said by the alert. The re-read may have
      // replaced the form with the cap line, so focus goes to whichever
      // of the two is on screen.
      async (failure) => {
        nameRefused = failure.kind === 'refused' && failure.code === 'invalid_request';
        await tick();
        (nameInput ?? capLine)?.focus();
      }
    );
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    void make();
  }

  function askToRemove(appPassword: AppPassword, event: MouseEvent): void {
    if (list.busy) return;
    opener = event.currentTarget as HTMLElement;
    pending = appPassword;
  }

  function onConfirmClose(): void {
    pending = null;
    opener?.focus();
  }

  function remove(appPassword: AppPassword): void {
    // A confirmed removal moves focus itself, once it has settled.
    opener = null;
    nameRefused = false;
    // The row is gone either way, so focus goes to the line above the
    // list, which the removal just changed or emptied.
    const settle = async (): Promise<void> => {
      await tick();
      listLine?.focus();
    };
    void list.write(
      async () => {
        // Another tab may have removed it first. The member asked for it
        // gone, and it is, so that answer counts as done.
        const result = await removeMyAppPassword(appPassword.appPasswordId);
        return result.kind === 'refused' && result.code === 'not_found' ? { kind: 'ok', value: null } : result;
      },
      async () => {
        // A removed password signs nothing in, so it is not shown as one to copy.
        if (made?.appPassword.appPasswordId === appPassword.appPasswordId) made = null;
        await settle();
      },
      settle
    );
  }
</script>

<!-- A page the back-forward cache restores never shows the password again. -->
<svelte:window onpagehide={() => (made = null)} />

<AdminPage title={APP_PASSWORDS_TITLE} {list}>
  <p>{APP_PASSWORDS_LEAD}</p>
  <p class="text-sm">{ADMIN_SEES}</p>

  {#if made}
    <section class="rounded-box bg-base-200 flow p-4 [--flow-space:.75rem]" aria-labelledby="made-line">
      <p id="made-line" class="font-semibold" tabindex="-1" bind:this={madeLine}>{SHOWN_ONCE}</p>
      <PasswordField password={made.password} name={made.appPassword.name} />
      <ul class="text-sm">
        <li>{usernameLine(made.username)}</li>
        <li class="break-all">{serverAddressLine(serverAddress)}</li>
      </ul>
    </section>
  {/if}

  {#if shown.length === 0}
    <p id="app-password-count" tabindex="-1" bind:this={listLine}>{APP_PASSWORDS_EMPTY}</p>
  {:else}
    <ul id="app-password-list" class="list bg-base-100" tabindex="-1" bind:this={listLine}>
      {#each shown as appPassword (appPassword.appPasswordId)}
        <li class="list-row items-center">
          <div class="list-col-grow flow [--flow-space:.25rem]">
            <div class="flex flex-wrap items-center gap-2">
              <span class="font-medium break-words">{appPassword.name}</span>
              {#if isStale(appPassword, list.readAt)}<span class="badge badge-warning">{NOT_USED_TAG}</span>{/if}
            </div>
            {#if !appPassword.readable}
              <p class="text-sm font-semibold text-ink-warning">{UNREADABLE_LINE}</p>
            {/if}
          </div>
          <button
            type="button"
            class="btn"
            aria-disabled={list.busy || undefined}
            onclick={(event) => askToRemove(appPassword, event)}
            >{REMOVE_APP_PASSWORD}<span class="sr-only">{` ${appPassword.name}`}</span></button
          >
        </li>
      {/each}
    </ul>
  {/if}

  {#if atCap}
    <p id="app-password-cap" tabindex="-1" bind:this={capLine}>{atCapLine(list.cap)}</p>
  {:else}
    <form onsubmit={submit} class="flow">
      <div class="fieldset">
        <label class="label" for={NAME_ID}>{NAME_LABEL}</label>
        <input
          id={NAME_ID}
          name="name"
          type="text"
          autocomplete="off"
          data-1p-ignore
          data-lpignore="true"
          maxlength="64"
          pattern=".*\S.*"
          required
          class={['input', nameRefused && 'input-error']}
          aria-invalid={nameRefused || undefined}
          aria-describedby={nameRefused ? `${NAME_HINT_ID} ${OUTCOME_ID}` : NAME_HINT_ID}
          oninput={() => (nameRefused = false)}
          bind:value={name}
          bind:this={nameInput}
        />
        <p id={NAME_HINT_ID} class="text-sm">{NAME_HINT}</p>
      </div>
      <button type="submit" class="btn btn-primary" aria-disabled={list.busy || undefined}>{MAKE_APP_PASSWORD}</button>
    </form>
  {/if}
  {#if list.notice}
    <Alert id={OUTCOME_ID} tone={list.notice.tone}><span>{list.notice.text}</span></Alert>
  {/if}

  <RemoveDialog {pending} onconfirm={remove} onclose={onConfirmClose} />
</AdminPage>
