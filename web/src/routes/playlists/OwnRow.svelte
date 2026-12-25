<!--
@component
One playlist the member owns. Its action opens the editors panel under the
row (`EditorsForm.svelte`), or, with no other member to name, a line
saying so.

Closing the panel with that action keeps what was chosen for the next
opening, and Cancel drops it. While a save is on its way the panel stays
open, so its answer has somewhere to land. A panel that closes hands focus
back to the action, unless the member had moved on to another part of the
page while the save was on its way.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import type { OtherMember, OwnPlaylist } from '#lib/api/playlists.js';
  import type { Failure } from '#lib/api/request.js';
  import Icon from '#lib/components/Icon.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import EditorsForm from './EditorsForm.svelte';
  import PlaylistRow from './PlaylistRow.svelte';

  interface Props {
    playlist: OwnPlaylist;
    /** Every other member. */
    members: OtherMember[];
    /** Saves the whole list of editors; answers the failure, or null once it is saved. */
    setEditors: (playlist: OwnPlaylist, editors: OtherMember[]) => Promise<Failure | null>;
  }

  let { playlist, members, setEditors }: Props = $props();

  const panelId = $props.id();

  let open = $state(false);
  /** The members chosen and not saved, or null for the editors as they stand. */
  let draft = $state.raw<string[] | null>(null);
  let sending = $state(false);
  let button = $state<HTMLButtonElement>();

  async function close(): Promise<void> {
    const held = document.getElementById(panelId)?.contains(document.activeElement) || document.activeElement === document.body;
    open = false;
    draft = null;
    await tick();
    if (held) button?.focus();
  }

  async function save(editors: OtherMember[]): Promise<Failure | null> {
    sending = true;
    try {
      const failure = await setEditors(playlist, editors);
      if (failure === null) {
        await close();
        return null;
      }
      // The form leaves with the last other member, and the focus with it.
      await tick();
      if (members.length === 0 && document.activeElement === document.body) button?.focus();
      return failure;
    } finally {
      sending = false;
    }
  }

  function toggle(): void {
    if (!sending) open = !open;
  }

  function cancel(): void {
    if (!sending) void close();
  }
</script>

{#snippet editorsPanel()}
  {#if members.length === 0}
    <p class="font-semibold break-words">{MEMBER_STATE.pl_panel_head(playlist.name)}</p>
    <p class="text-sm">{MEMBER_STATE.pl_no_members}</p>
  {:else}
    <EditorsForm id={`${panelId}-editors`} {playlist} {members} bind:draft {sending} {save} {cancel} />
  {/if}
{/snippet}

<PlaylistRow
  {playlist}
  access={playlist.editors.length === 0
    ? MEMBER_STATE.pl_only_you
    : MEMBER_STATE.pl_editors(playlist.editors.map((editor) => editor.displayName))}
  panel={open ? editorsPanel : undefined}
  {panelId}
>
  {#snippet action()}
    <!-- The margins center the button's 45px on the first text line. -->
    <button
      bind:this={button}
      type="button"
      class="group btn -mt-3.5 -me-2 btn-ghost px-3 @max-md:btn-square"
      aria-label={MEMBER_STATE.pl_who_named(playlist.name)}
      aria-expanded={open}
      aria-controls={open ? panelId : undefined}
      aria-disabled={sending || undefined}
      onclick={toggle}
    >
      <span class="@max-md:hidden">{MEMBER_STATE.pl_who}</span>
      <span class="@md:hidden"><Icon name="users" size={20} /></span>
      <span class="ms-1 transition-transform duration-200 group-aria-expanded:rotate-180 @max-md:hidden"
        ><Icon name="caret-down" size={16} /></span
      >
    </button>
  {/snippet}
</PlaylistRow>
