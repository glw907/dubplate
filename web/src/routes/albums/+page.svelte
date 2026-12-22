<!--
@component
"Your albums": the albums the member added, the newest first, each with
the note music apps show beside it, written in the album's row
(`AlbumRow.svelte`). The list and every write go through the page's
controller (`albums.svelte.ts`), and `PageShell` renders each status but
`ok`.

A saved or removed note is reported above the list, and focus goes back
to the row it was written in. "Show more" reads the next 50 albums and
moves focus to the first of them, since the button leaves with the last
page; a member who has gone on to something else keeps their place.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { resolve } from '$app/paths';
  import Alert from '#lib/components/Alert.svelte';
  import EmptyState from '#lib/components/EmptyState.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { isSignedOut } from '#lib/feedback.js';
  import { createAlbums, refusalOf } from './albums.svelte.js';
  import AlbumRow from './AlbumRow.svelte';

  const list = createAlbums();

  let moreButton = $state<HTMLButtonElement | null>(null);

  async function showMore(): Promise<void> {
    const first = await list.more();
    const waiting = document.activeElement === moreButton || document.activeElement === document.body;
    await tick();
    if (!waiting) return;
    if (first === null && moreButton !== null) {
      moreButton.focus();
      return;
    }
    const next = first ?? list.entries.at(-1);
    if (next !== undefined) document.getElementById(`album-${next.albumId}`)?.focus();
  }
</script>

<PageShell title={MEMBER_STATE.al_title} {list}>
  <p>{MEMBER_STATE.al_lead}</p>

  {#if list.entries.length === 0}
    <EmptyState message={MEMBER_STATE.al_empty}>
      {#snippet action()}<a href={resolve('upload')} class="btn btn-primary">{MEMBER_STATE.al_empty_link}</a>{/snippet}
    </EmptyState>
  {:else}
    {#if list.saved !== null}
      <Alert tone="success" title={list.saved} />
    {/if}
    <section class="mt-8 flow flow-heading" aria-labelledby="album-count">
      <p id="album-count" class="text-sm opacity-80">{MEMBER_STATE.al_count(list.total)}</p>
      <ul role="list" class="list divide-y divide-base-300 bg-base-100">
        {#each list.entries as album (album.albumId)}
          <AlbumRow id={`album-${album.albumId}`} {album} memberName={list.name} write={list.write} />
        {/each}
      </ul>
      <WriteNotice
        id="album-more-failed"
        notice={list.moreFailed && { ...refusalOf(list.moreFailed), reauthenticate: isSignedOut(list.moreFailed) ? { retry: showMore } : null }}
      />
      {#if list.entries.length < list.total}
        <div class="flex flex-wrap items-center gap-3">
          <button bind:this={moreButton} type="button" class="btn" onclick={showMore}>{MEMBER_STATE.al_more}</button>
          <span class="text-sm opacity-80">{MEMBER_STATE.al_shown(list.entries.length, list.total)}</span>
        </div>
      {/if}
    </section>
  {/if}
</PageShell>
