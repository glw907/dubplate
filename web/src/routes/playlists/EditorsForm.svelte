<!--
@component
The form that chooses who else can edit a playlist: every other member as
one answer, then Save, which sends the whole list at once, and Cancel. A
failure shows above the buttons and keeps what was chosen, an ended
session included, which offers a sign-in in a new tab.
-->
<script lang="ts">
  import { clearAnnouncements } from '#lib/announcer.svelte.js';
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import type { OtherMember, OwnPlaylist } from '#lib/api/playlists.js';
  import type { Failure } from '#lib/api/request.js';
  import ChoiceGroup from '#lib/components/ChoiceGroup.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { announceFeedback, isSignedOut } from '#lib/feedback.js';
  import { refusalOf } from './playlists.svelte.js';

  interface Props {
    /** The answers' shared field name, which the form's other ids extend. */
    id: string;
    playlist: OwnPlaylist;
    members: OtherMember[];
    /** The ids of the members chosen, or null while the form holds the saved editors. */
    draft: string[] | null;
    /** Whether a save is on its way, which the row holds since it outlives the form. */
    sending: boolean;
    /** Saves the editors; answers the failure, or null once they are saved and the form has closed. */
    save: (editors: OtherMember[]) => Promise<Failure | null>;
    /** Closes the form and drops the draft. */
    cancel: () => void;
  }

  let { id, playlist, members, draft = $bindable(), sending, save, cancel }: Props = $props();

  const legendId = $derived(`${id}-legend`);
  const chosen = $derived(draft ?? playlist.editors.map((editor) => editor.userId));

  let failed = $state.raw<Notice | null>(null);
  let saveButton = $state<HTMLButtonElement>();

  function choose(userIds: string[]): void {
    draft = userIds;
    failed = null;
  }

  async function send(): Promise<void> {
    if (sending) return;
    clearAnnouncements();
    failed = null;
    const failure = await save(members.filter((member) => chosen.includes(member.userId)));
    if (failure === null) return;
    failed = { ...refusalOf(failure), reauthenticate: isSignedOut(failure) ? { retry: send } : null };
    announceFeedback(failed);
    // Focus falls to the body when the control that sent the form was disabled by the send or left with the notice.
    if (document.activeElement === document.body) saveButton?.focus();
  }

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    void send();
  }
</script>

<form class="flow flow-row" onsubmit={submit}>
  <ChoiceGroup
    legend={MEMBER_STATE.pl_panel_head(playlist.name)}
    name={id}
    choices={members.map((member) => ({ value: member.userId, label: member.displayName }))}
    multiple
    bind:chosen={() => chosen, choose}
    disabled={sending}
    hint={MEMBER_STATE.pl_panel_hint}
  />
  <WriteNotice notice={failed} id={`${id}-failed`} />
  <div class="flex flex-wrap gap-2 pt-1">
    <button bind:this={saveButton} type="submit" class="btn btn-primary" aria-describedby={legendId} aria-disabled={sending || undefined}
      >{MEMBER_STATE.pl_save}</button
    >
    <button type="button" class="btn btn-ghost px-3" aria-describedby={legendId} aria-disabled={sending || undefined} onclick={cancel}
      >{MEMBER_STATE.pl_cancel}</button
    >
  </div>
</form>
