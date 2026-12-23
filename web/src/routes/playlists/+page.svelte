<!--
@component
"Playlists": the playlists a member may edit. On the ones they own they
choose who else can (`OwnRow.svelte`), and the ones shared with them they
can leave. The list and both writes go through the page's controller
(`playlists.svelte.ts`), and `PageShell` renders each status but `ok`.

Leaving asks first (`ConfirmDialog`), since only the owner can undo it.
The row goes with the playlist, so focus moves to its section's heading; a
refused leave says why under the list and returns focus to the row's
action. A member who has moved on meanwhile keeps their place.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import type { SharedPlaylist } from '#lib/api/playlists.js';
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import Alert from '#lib/components/Alert.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import Icon from '#lib/components/Icon.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { announceFeedback } from '#lib/feedback.js';
  import OwnRow from './OwnRow.svelte';
  import PlaylistRow from './PlaylistRow.svelte';
  import { createPlaylists, noticeOf } from './playlists.svelte.js';

  const list = createPlaylists();

  let sharedHeading = $state<HTMLElement>();
  let pending = $state.raw<SharedPlaylist | null>(null);
  let opener = $state.raw<HTMLElement | null>(null);
  let leaving = $state(false);
  let leaveFailed = $state.raw<Notice | null>(null);

  function askToLeave(playlist: SharedPlaylist, event: MouseEvent): void {
    if (leaving) return;
    opener = event.currentTarget as HTMLElement;
    pending = playlist;
  }

  /** Leaves `playlist`, asked for by the action `from`, which a retry keeps however many others were pressed since. */
  async function leave(playlist: SharedPlaylist, from: HTMLElement | null): Promise<void> {
    if (leaving) return;
    leaving = true;
    leaveFailed = null;
    // Before the write, since the dialog's close, or the notice's going on a retry, can leave focus on the body.
    from?.focus();
    const failure = await list.leave(playlist);
    leaving = false;
    if (failure !== null) {
      leaveFailed = noticeOf(failure, () => leave(playlist, from));
      announceFeedback(leaveFailed);
      return;
    }
    await tick();
    if (document.activeElement === document.body) sharedHeading?.focus();
  }
</script>

<PageShell title={MEMBER_STATE.pl_title} {list}>
  <p>{MEMBER_STATE.pl_lead}</p>

  {#if list.saved !== null}
    <Alert tone="success" title={list.saved} />
  {/if}

  <section class="mt-8 flow flow-heading" aria-labelledby="your-playlists">
    <h2 id="your-playlists" class="display text-2xl">{MEMBER_STATE.pl_mine}</h2>
    {#if list.yours.length === 0}
      <p class="mt-3">{MEMBER_STATE.pl_empty}</p>
      <p class="text-sm opacity-80">{MEMBER_STATE.pl_empty_next}</p>
    {:else}
      <ul role="list" class="mt-3 list divide-y divide-base-300 bg-base-100">
        {#each list.yours as playlist (playlist.playlistId)}
          <OwnRow {playlist} members={list.members} setEditors={list.setEditors} />
        {/each}
      </ul>
    {/if}
  </section>

  <section class="mt-8 flow flow-heading" aria-labelledby="shared-playlists">
    <h2 id="shared-playlists" class="display text-2xl" tabindex="-1" bind:this={sharedHeading}>{MEMBER_STATE.pl_shared}</h2>
    {#if list.shared.length === 0}
      <p class="mt-3 text-sm opacity-80">{MEMBER_STATE.pl_shared_empty}</p>
    {:else}
      <ul role="list" class="mt-3 list divide-y divide-base-300 bg-base-100">
        {#each list.shared as playlist (playlist.playlistId)}
          <PlaylistRow {playlist} access={MEMBER_STATE.pl_owner(playlist.ownerName)}>
            {#snippet action()}
              <!-- The margins center the button's 45px on the first text line. -->
              <button
                type="button"
                class="btn -mt-3.5 -me-2 btn-ghost px-3 @max-md:btn-square"
                aria-label={MEMBER_STATE.pl_leave_named(playlist.name)}
                aria-disabled={leaving || undefined}
                onclick={(event) => askToLeave(playlist, event)}
              >
                <span class="@max-md:hidden">{MEMBER_STATE.pl_leave}</span>
                <span class="@md:hidden"><Icon name="sign-out" size={20} /></span>
              </button>
            {/snippet}
          </PlaylistRow>
        {/each}
      </ul>
    {/if}
    <WriteNotice id="leave-failed" notice={leaveFailed} />
  </section>

  <ConfirmDialog
    question={pending && MEMBER_STATE.pl_leave_q(pending.name, pending.ownerName)}
    confirmLabel={MEMBER_STATE.pl_leave_confirm}
    {opener}
    onconfirm={() => {
      if (pending) void leave(pending, opener);
    }}
    onclose={() => (pending = null)}
  />
</PageShell>
