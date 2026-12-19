<!--
@component
The admin's app passwords page: every member's live app passwords in
one table, ordered as the server lists them (by username, then oldest
first), each with a control that removes it after a confirmation
(`RemoveDialog`). The addresses column shows only when the server
counts client addresses, which it does behind a trusted proxy alone.
Beneath the table, each member who holds an app password has a field
that sets how many they may hold; an empty field clears the member's
own limit so the library's applies.

The list and every write go through the admin-list controller
(`#lib/admin/admin-list.svelte.ts`), and `AdminPage` renders each
status but `ok`. Each read also takes the library's limit from the
settings list, for the field's hint, and tells the header whether this
browser's member is an admin (`SiteHeader`'s `noteAdmin`).
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { resolve } from '$app/paths';
  import { listAppPasswords, removeAppPassword, setAppPasswordCap, type MemberAppPassword } from '#lib/api/volume.js';
  import { listSettings } from '#lib/api/v1.js';
  import type { Result } from '#lib/api/request.js';
  import { createAdminList } from '#lib/admin/admin-list.svelte.js';
  import AdminPage from '#lib/components/AdminPage.svelte';
  import { noteAdmin } from '#lib/components/SiteHeader.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { SETTING_INVALID_VALUE, SETTING_SAVE } from '#lib/copy/deck.js';
  import { failureText } from '#lib/feedback.js';
  import {
    ADMIN_APP_PASSWORDS_EMPTY,
    ADMIN_LIST_COLUMNS,
    MEMBERS_APP_PASSWORDS_TITLE,
    CAP_LABEL,
    LISTENING_VOLUME_TITLE,
    NEVER_USED,
    capHintLine,
    capSavedLine,
    removedAppPasswordLine
  } from '#lib/copy/playback.js';
  import RemoveDialog from './RemoveDialog.svelte';

  const CAP_KEY = 'DUBPLATE_APP_PASSWORD_CAP';
  const OUTCOME_ID = 'admin-app-password-outcome';
  const OUTCOME_TEXT_ID = 'admin-app-password-outcome-text';

  // Set on each read: whether the server counts addresses, and the
  // library's own limit, null when the settings list carries no value.
  let addressesCounted = $state(false);
  let libraryCap = $state<number | null>(null);

  async function read(): Promise<Result<MemberAppPassword[]>> {
    const [list, settings] = await Promise.all([listAppPasswords(), listSettings()]);
    if (list.kind !== 'ok') {
      if (list.kind === 'refused' && list.code === 'forbidden') noteAdmin(false);
      return list;
    }
    noteAdmin(true);
    addressesCounted = list.value.addressesCounted;
    const cap = settings.kind === 'ok' ? settings.value.find((s) => s.key === CAP_KEY)?.value : undefined;
    libraryCap = cap !== undefined && /^\d+$/.test(cap) ? Number(cap) : null;
    return { kind: 'ok', value: list.value.appPasswords };
  }

  const list = createAdminList(read);

  /** Each member who holds an app password, once, in the list's order. */
  const members = $derived(
    [...new Map(list.entries.map((p) => [p.userId, p.displayName])).entries()].map(([userId, displayName]) => ({ userId, displayName }))
  );

  const dates = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });

  // What the admin has typed into each member's limit field, by user id:
  // a number, or null for a field emptied to use the library's limit. A
  // member with no key has an untouched field, which no answer fills,
  // since the list carries no member's own limit; its Save writes nothing.
  let caps = $state<Record<string, number | null>>({});
  // The member whose last limit save was refused, so that field says so until edited.
  let refusedCap = $state<string | null>(null);

  let pending = $state.raw<MemberAppPassword | null>(null);
  // The control that opened the confirm step, which gets focus back when it closes.
  let opener: HTMLElement | null = null;
  let listLine = $state<HTMLElement | null>(null);

  function askToRemove(appPassword: MemberAppPassword, event: MouseEvent): void {
    if (list.busy) return;
    opener = event.currentTarget as HTMLElement;
    pending = appPassword;
  }

  function onConfirmClose(): void {
    pending = null;
    opener?.focus();
  }

  function remove(appPassword: MemberAppPassword): void {
    // A confirmed removal moves focus itself, once it has settled.
    opener = null;
    // A removal that went through moves focus to the list; a refused one
    // moves it to the line that says why.
    const again = (): Promise<void> =>
      list.write({
        call: () => removeAppPassword(appPassword.appPasswordId),
        done: () => removedAppPasswordLine(appPassword.name, appPassword.displayName),
        again,
        succeeded: async () => {
          await tick();
          listLine?.focus();
        },
        refused: focusOutcome
      });
    void again();
  }

  async function focusOutcome(): Promise<void> {
    await tick();
    document.getElementById(OUTCOME_TEXT_ID)?.focus();
  }

  function saveCap(event: SubmitEvent, member: { userId: string; displayName: string }): void {
    event.preventDefault();
    if (!(member.userId in caps)) return;
    refusedCap = null;
    const cap = caps[member.userId] ?? null;
    const again = (): Promise<void> =>
      list.write({
        call: () => setAppPasswordCap(member.userId, cap),
        done: () => capSavedLine(member.displayName),
        again,
        // As on the server settings page: a refusal with no detail is a value the field does not take.
        wording: (failure) =>
          failure.kind === 'refused' && failure.code === 'invalid_request' && !failure.detail ? SETTING_INVALID_VALUE : failureText(failure),
        succeeded: () => {
          refusedCap = null;
        },
        refused: async (failure) => {
          // Only a refused value marks the field; a lapsed sign-in or a failure on the way is the notice's alone.
          if (failure.kind === 'refused' && failure.code === 'invalid_request') refusedCap = member.userId;
          await focusOutcome();
        }
      });
    void again();
  }
</script>

<AdminPage title={MEMBERS_APP_PASSWORDS_TITLE} {list}>
  <p><a href={resolve('listening-volume')} class="link link-primary inline-flex min-h-11 items-center">{LISTENING_VOLUME_TITLE}</a></p>

  {#if list.entries.length === 0}
    <p id="admin-app-password-count" tabindex="-1" bind:this={listLine}>{ADMIN_APP_PASSWORDS_EMPTY}</p>
  {:else}
    <!-- The region scrolls sideways on a narrow screen, so it takes focus for the keyboard. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div
      id="admin-app-password-list"
      class="table-frame wide-region overflow-x-auto rounded-box border-2 bg-base-100"
      role="region"
      aria-label={MEMBERS_APP_PASSWORDS_TITLE}
      tabindex="0"
      bind:this={listLine}
    >
      <!-- The small size below xl lets six columns fit the widened frame from 48rem. -->
      <table class="table table-sm xl:table-md">
        <!-- Full ink: the table's own 60% head color measures 4.23:1 on the day page. -->
        <thead class="text-base-content">
          <tr>
            <th scope="col">{ADMIN_LIST_COLUMNS.name}</th>
            <th scope="col">{ADMIN_LIST_COLUMNS.member}</th>
            <th scope="col">{ADMIN_LIST_COLUMNS.made}</th>
            <th scope="col">{ADMIN_LIST_COLUMNS.lastUsed}</th>
            {#if addressesCounted}<th scope="col">{ADMIN_LIST_COLUMNS.addresses}</th>{/if}
            <th scope="col"><span class="sr-only">{ADMIN_LIST_COLUMNS.remove}</span></th>
          </tr>
        </thead>
        <tbody>
          {#each list.entries as appPassword (appPassword.appPasswordId)}
            <tr>
              <th scope="row" class="font-medium break-words">{appPassword.name}</th>
              <td>{appPassword.displayName}</td>
              <td class="font-mono text-xs whitespace-nowrap">{dates.format(appPassword.createdAt)}</td>
              <td class="font-mono text-xs whitespace-nowrap">{appPassword.lastUsedAt ? dates.format(appPassword.lastUsedAt) : NEVER_USED}</td>
              {#if addressesCounted}<td class="font-mono text-xs">{appPassword.addresses ?? ''}</td>{/if}
              <td class="text-end">
                <button
                  type="button"
                  class="btn"
                  aria-disabled={list.busy || undefined}
                  onclick={(event) => askToRemove(appPassword, event)}
                  >{ADMIN_LIST_COLUMNS.remove}<span class="sr-only">{` ${appPassword.name}, ${appPassword.displayName}`}</span></button
                >
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#each members as member (member.userId)}
      <form class="flow" onsubmit={(event) => saveCap(event, member)}>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{member.displayName}</legend>
          <label class="label" for={`cap-${member.userId}`}>{CAP_LABEL}</label>
          <div class="flex flex-wrap items-center gap-2">
            <input
              id={`cap-${member.userId}`}
              name="cap"
              type="number"
              inputmode="numeric"
              min="0"
              max="100"
              step="1"
              class={['input w-28', refusedCap === member.userId && 'input-error']}
              aria-invalid={refusedCap === member.userId || undefined}
              aria-describedby={[libraryCap !== null && `cap-hint-${member.userId}`, refusedCap === member.userId && OUTCOME_ID].filter(Boolean).join(' ') ||
                undefined}
              oninput={() => {
                if (refusedCap === member.userId) refusedCap = null;
              }}
              bind:value={caps[member.userId]}
            />
            <!-- A plain button: one Save per member, so no row's is the page's one primary action. -->
            <button type="submit" class="btn" aria-disabled={list.busy || undefined}
              >{SETTING_SAVE}<span class="sr-only">{` ${CAP_LABEL}, ${member.displayName}`}</span></button
            >
          </div>
          {#if libraryCap !== null}<p id={`cap-hint-${member.userId}`} class="text-sm">{capHintLine(libraryCap)}</p>{/if}
        </fieldset>
      </form>
    {/each}
  {/if}

  <WriteNotice notice={list.notice} id={OUTCOME_ID} textId={OUTCOME_TEXT_ID} />

  <RemoveDialog {pending} onconfirm={remove} onclose={onConfirmClose} />
</AdminPage>

<style>
  /* The framed object rule the component layer gives a card or a list:
     the keyline border and the printed 3px shadow. */
  .table-frame {
    border-color: var(--keyline-base);
    box-shadow: 3px 3px 0 0 color-mix(in oklab, var(--shadow-color) var(--shadow-strength-card), transparent);
  }

  /* Six columns need more than the 40rem measure. From 48rem the table
     widens past it, centered on the page, and narrower screens scroll it. */
  @media (min-width: 48rem) {
    .wide-region {
      --wide: min(60rem, 100vw - 2rem);
      width: var(--wide);
      margin-inline: calc((100% - var(--wide)) / 2);
    }
  }
</style>
