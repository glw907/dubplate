<!--
@component
The members page: an admin's list of the group, each member with a
control to remove them or, for an admin, to demote them, and the form
that adds one. The list and every write go through the admin-list
controller (`#lib/admin/admin-list.svelte.ts`), and `PageShell` renders
each status but `ok`: a non-admin meets the not-found state, a
signed-out answer a link to sign in, and a failed read a control to try
again.

A removal or a demotion asks first (`ConfirmDialog`) and calls nothing
until the admin confirms. A write the server refuses for want of a
recent sign-in keeps what the admin entered or chose and offers a
sign-in link that opens in a new tab, so the pending change survives in
this one, and a control to retry it. A refusal that names an add field
marks that field and moves focus to it.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { resolve } from '$app/paths';
  import { addMember, demoteMember, listMembers, removeMember, type Member } from '#lib/api/v1.js';
  import type { Failure } from '#lib/api/request.js';
  import { createAdminList } from '#lib/admin/admin-list.svelte.js';
  import PageShell from '#lib/components/PageShell.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import {
    ADD_MEMBER_HINTS,
    ADD_MEMBER_LABELS,
    ADD_MEMBER_LEGEND,
    ADD_MEMBER_SUBMIT,
    ADMIN_BADGE_LABEL,
    API_DETAILS,
    CONFIRM_DEMOTE,
    CONFIRM_REMOVE,
    DEMOTE_CONTROL,
    EMAIL_ADDRESS_LABEL,
    MEMBERS_EMPTY_STATE,
    REMOVE_CONTROL,
    SERVER_SETTINGS_LINK,
    TITLES,
    addedMemberLine,
    confirmDemoteLine,
    confirmRemoveLine,
    demoteControlLabel,
    demotedMemberLine,
    memberCountLine,
    removeControlLabel,
    removedMemberLine
  } from '#lib/copy/deck.js';

  type Field = 'address' | 'displayName' | 'username';
  type MemberChange = 'remove' | 'demote';

  // Which field an add refusal's detail names, so the field itself
  // carries the invalid state, the description, and the focus.
  const FIELD_FOR_DETAIL: Readonly<Record<string, Field>> = {
    duplicate_address: 'address',
    invalid_address: 'address',
    blank_display_name: 'displayName',
    invalid_display_name: 'displayName',
    missing_username: 'username',
    invalid_username: 'username',
    duplicate_username: 'username'
  };

  const FIELD_ID: Record<Field, string> = {
    address: 'add-address',
    displayName: 'add-display-name',
    username: 'add-username'
  };

  // Each field's hint: the first two render only while the browser's own
  // check fails, since DaisyUI would also reveal them for a server
  // refusal's `aria-invalid`, under a value the refusal did not fault.
  // The username's always shows, since it states the shape up front.
  const HINT_ID: Record<Field, string> = {
    address: 'add-address-hint',
    displayName: 'add-display-name-hint',
    username: 'username-hint'
  };

  const NONE_INVALID: Readonly<Record<Field, boolean>> = { address: false, displayName: false, username: false };

  const OUTCOME_ID = 'member-outcome';
  const OUTCOME_TEXT_ID = 'member-outcome-text';
  const MEMBER_COUNT_ID = 'member-count';

  const list = createAdminList(listMembers);

  let address = $state('');
  let displayName = $state('');
  let username = $state('');
  let addMemberForm = $state<HTMLFormElement | null>(null);
  let memberCount = $state<HTMLElement | null>(null);

  // The field the last refusal named; typing into it clears the mark.
  let erroredField = $state<Field | null>(null);
  // Each field's `:user-invalid` state, which the browser sets once the
  // admin has touched it, so the field says what its red border shows. A
  // submit the browser blocks fires `invalid` on each refused field, with
  // no blur or input on the ones never visited.
  let userInvalid = $state<Record<Field, boolean>>({ ...NONE_INVALID });

  let pending = $state.raw<{ change: MemberChange; member: Member } | null>(null);
  let opener = $state.raw<HTMLElement | null>(null);
  const question = $derived(
    pending && (pending.change === 'remove' ? confirmRemoveLine(pending.member.displayName) : confirmDemoteLine(pending.member.displayName))
  );
  const confirmLabel = $derived(pending?.change === 'demote' ? CONFIRM_DEMOTE : CONFIRM_REMOVE);

  function invalid(field: Field): boolean {
    return erroredField === field || userInvalid[field];
  }

  // The address hint names a malformed address, so an empty one, which
  // `required` alone refuses, shows none.
  function hinted(field: Field): boolean {
    return userInvalid[field] && (field !== 'address' || address !== '');
  }

  function describedBy(field: Field): string | undefined {
    const ids = [(field === 'username' || hinted(field)) && HINT_ID[field], erroredField === field && OUTCOME_ID];
    return ids.filter(Boolean).join(' ') || undefined;
  }

  function checkField(field: Field, input: HTMLInputElement): void {
    userInvalid[field] = input.matches(':user-invalid');
  }

  function editField(field: Field, input: HTMLInputElement): void {
    if (erroredField === field) erroredField = null;
    checkField(field, input);
  }

  // A refusal that names a field focuses it; any other focuses the
  // notice's text, since the control that had focus may have unmounted.
  async function showRefusal(failure: Failure): Promise<void> {
    erroredField = failure.kind === 'refused' && Object.hasOwn(FIELD_FOR_DETAIL, failure.detail) ? FIELD_FOR_DETAIL[failure.detail] : null;
    await tick();
    document.getElementById(erroredField ? FIELD_ID[erroredField] : OUTCOME_TEXT_ID)?.focus();
  }

  async function addNewMember(): Promise<void> {
    erroredField = null;
    await list.write({
      call: () => addMember({ address, displayName, username }),
      done: (member) => addedMemberLine(member.displayName),
      again: addNewMember,
      refused: showRefusal,
      succeeded: async () => {
        address = '';
        displayName = '';
        username = '';
        // The native reset clears the form's dirty-value flag, so the
        // required fields drop `:user-invalid` instead of showing
        // invalid the moment they go back to empty.
        addMemberForm?.reset();
        userInvalid = { ...NONE_INVALID };
        // Focus returns to the address field rather than staying on the
        // button the reset just cleared.
        await tick();
        document.getElementById(FIELD_ID.address)?.focus();
      }
    });
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    void addNewMember();
  }

  function askToChange(change: MemberChange, member: Member, event: MouseEvent): void {
    opener = event.currentTarget as HTMLElement;
    pending = { change, member };
  }

  async function changeMember(change: MemberChange, member: Member): Promise<void> {
    erroredField = null;
    await list.write({
      call: () => (change === 'remove' ? removeMember(member.userId) : demoteMember(member.userId)),
      done: () => (change === 'remove' ? removedMemberLine(member.displayName) : demotedMemberLine(member.displayName)),
      again: () => changeMember(change, member),
      refused: showRefusal,
      // The row that held the control is gone or changed, so focus goes
      // to the member count, which the change just moved.
      succeeded: async () => {
        await tick();
        memberCount?.focus();
      }
    });
  }

  function confirmPendingChange(): void {
    if (pending) void changeMember(pending.change, pending.member);
  }
</script>

<PageShell title={TITLES.members} {list}>
  <p><a href={resolve('server-settings')} class="link link-primary inline-flex min-h-11 items-center">{SERVER_SETTINGS_LINK}</a></p>

  <p id={MEMBER_COUNT_ID} tabindex="-1" bind:this={memberCount}>
    {list.entries.length === 0 ? MEMBERS_EMPTY_STATE : memberCountLine(list.entries.length)}
  </p>
  {#if list.entries.length > 0}
    <ul id="member-list" class="list" role="list">
      {#each list.entries as member (member.userId)}
        <li class="list-row">
          <div class="list-col-grow">
            <div class="flex items-center gap-2">
              <span class="font-medium">{member.displayName}</span>
              {#if member.admin}<span class="badge">{ADMIN_BADGE_LABEL}</span>{/if}
            </div>
            <div class="font-mono flex flex-wrap gap-x-1 text-xs">
              <!-- The separator trails the address, glued on with a non-breaking
                   space, and each part is its own nowrap span: a wrap can only
                   land between the parts, so a wrapped line never starts with a
                   dangling "·". The gap on one line is the flex gap, not a text space. -->
              <span class="whitespace-nowrap">{member.address}<span aria-hidden="true">&nbsp;·</span></span><span class="whitespace-nowrap"><span class="sr-only">{ADD_MEMBER_LABELS.username}{' '}</span>{member.username}</span>
            </div>
          </div>
          <div class="list-col-wrap flex flex-wrap gap-2">
            {#if member.admin}
              <button
                type="button"
                class="btn"
                aria-label={demoteControlLabel(member.displayName)}
                onclick={(event) => askToChange('demote', member, event)}
              >{DEMOTE_CONTROL}</button>
            {/if}
            <button
              type="button"
              class="btn"
              aria-label={removeControlLabel(member.displayName)}
              onclick={(event) => askToChange('remove', member, event)}
            >{REMOVE_CONTROL}</button>
          </div>
        </li>
      {/each}
    </ul>
  {/if}

  <form onsubmit={submit} bind:this={addMemberForm} class="flow">
    <fieldset class="fieldset">
      <legend class="fieldset-legend">{ADD_MEMBER_LEGEND}</legend>

      <!-- Each field sits in its own wrapper: DaisyUI reveals a hint
           through `.validator ~ .validator-hint`, a sibling selector that
           would otherwise reach every later field's hint too. -->
      <div class="fieldset">
        <label class="label" for={FIELD_ID.address}>{EMAIL_ADDRESS_LABEL}</label>
        <input
          id={FIELD_ID.address}
          name="address"
          type="email"
          autocomplete="off"
          data-1p-ignore
          data-lpignore="true"
          required
          class={['input validator', erroredField === 'address' && 'input-error']}
          aria-invalid={invalid('address') || undefined}
          aria-describedby={describedBy('address')}
          onblur={(event) => checkField('address', event.currentTarget)}
          oninvalid={() => (userInvalid.address = true)}
          oninput={(event) => editField('address', event.currentTarget)}
          bind:value={address}
        />
        {#if hinted('address')}<p id={HINT_ID.address} class="validator-hint">{API_DETAILS.invalid_address}</p>{/if}
      </div>

      <div class="fieldset">
        <label class="label" for={FIELD_ID.displayName}>{ADD_MEMBER_LABELS.displayName}</label>
        <input
          id={FIELD_ID.displayName}
          name="display_name"
          type="text"
          maxlength="200"
          required
          class={['input validator', erroredField === 'displayName' && 'input-error']}
          aria-invalid={invalid('displayName') || undefined}
          aria-describedby={describedBy('displayName')}
          onblur={(event) => checkField('displayName', event.currentTarget)}
          oninvalid={() => (userInvalid.displayName = true)}
          oninput={(event) => editField('displayName', event.currentTarget)}
          bind:value={displayName}
        />
        {#if hinted('displayName')}<p id={HINT_ID.displayName} class="validator-hint">{API_DETAILS.blank_display_name}</p>{/if}
      </div>

      <div class="fieldset">
        <label class="label" for={FIELD_ID.username}>{ADD_MEMBER_LABELS.username}</label>
        <input
          id={FIELD_ID.username}
          name="username"
          type="text"
          autocomplete="off"
          data-1p-ignore
          data-lpignore="true"
          pattern="[A-Za-z0-9][A-Za-z0-9._@+\-]*"
          maxlength="64"
          required
          class={['input validator', erroredField === 'username' && 'input-error']}
          aria-invalid={invalid('username') || undefined}
          aria-describedby={describedBy('username')}
          onblur={(event) => checkField('username', event.currentTarget)}
          oninvalid={() => (userInvalid.username = true)}
          oninput={(event) => editField('username', event.currentTarget)}
          bind:value={username}
        />
        <p id={HINT_ID.username} class="text-sm">{ADD_MEMBER_HINTS.username}</p>
      </div>
    </fieldset>
    <button type="submit" class="btn btn-primary" aria-disabled={list.busy || undefined}>{ADD_MEMBER_SUBMIT}</button>
  </form>
  <WriteNotice notice={list.notice} id={OUTCOME_ID} textId={OUTCOME_TEXT_ID} />

  <ConfirmDialog
    {question}
    {confirmLabel}
    {opener}
    onconfirm={confirmPendingChange}
    onclose={() => (pending = null)}
  />
</PageShell>
