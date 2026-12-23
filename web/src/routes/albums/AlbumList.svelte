<!--
@component
The list the page shows: what the last note came to, the count, the
albums, and "Show more". It draws whichever list the controller has on
screen, so a first page still on its way shows the wait, and one that
failed shows why in the list's place with a control to try again.

"Show more" reads the next 50 albums and moves focus to the first of
them, since the button leaves with the last page; a member who has gone
on to something else keeps their place. A list read again while another
is up keeps the old one until the answer lands.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { resolve } from '$app/paths';
  import Alert from '#lib/components/Alert.svelte';
  import EmptyState from '#lib/components/EmptyState.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { LOADING, RETRY_CONTROL } from '#lib/copy/deck.js';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { noticeOf, type Albums } from './albums.svelte.js';
  import AlbumRow from './AlbumRow.svelte';

  interface Props {
    albums: Albums;
    /** Reads the list again after a failure. */
    retry: () => Promise<void>;
  }

  let { albums, retry }: Props = $props();

  const list = $derived(albums.list);
  const failed = $derived(list.failed && noticeOf(list.failed, retry));

  let moreButton = $state<HTMLButtonElement | null>(null);

  async function showMore(): Promise<void> {
    const first = await albums.more();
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

  function type(albumId: string, text: string | null): void {
    if (text === null) albums.drafts.delete(albumId);
    else albums.drafts.set(albumId, text);
  }
</script>

{#if albums.saved !== null}
  <Alert tone="success" title={albums.saved} />
{/if}
<WriteNotice id="album-note-failed" notice={albums.lost} />

{#if failed}
  <WriteNotice id="album-list-failed" notice={failed} />
  {#if failed.reauthenticate === null}
    <button type="button" class="btn btn-primary" onclick={() => void retry()}>{RETRY_CONTROL}</button>
  {/if}
{:else if !list.loaded}
  <p><span class="loading loading-spinner" aria-hidden="true"></span><span class="sr-only">{LOADING}</span></p>
{:else if list.entries.length === 0 && list.search !== ''}
  <EmptyState message={MEMBER_STATE.al_none_found(list.search)} />
{:else if list.entries.length === 0}
  <EmptyState message={MEMBER_STATE.al_empty}>
    {#snippet action()}<a href={resolve('upload')} class="btn btn-primary">{MEMBER_STATE.al_empty_link}</a>{/snippet}
  </EmptyState>
{:else}
  <section class="mt-8 flow flow-heading" aria-labelledby="album-count" aria-busy={list.reading || undefined}>
    <p id="album-count" class="text-sm opacity-80">{MEMBER_STATE.al_count(list.total)}</p>
    <ul role="list" class="list divide-y divide-base-300 bg-base-100">
      {#each list.entries as album (album.albumId)}
        <AlbumRow
          id={`album-${album.albumId}`}
          {album}
          memberName={albums.name}
          write={albums.write}
          lose={albums.lose}
          sending={albums.sending.has(album.albumId)}
          bind:draft={() => albums.drafts.get(album.albumId) ?? null, (text) => type(album.albumId, text)}
        />
      {/each}
    </ul>
    <WriteNotice id="album-more-failed" notice={list.moreFailed && noticeOf(list.moreFailed, showMore)} />
    {#if list.entries.length < list.total}
      <div class="flex flex-wrap items-center gap-3">
        <button bind:this={moreButton} type="button" class="btn" onclick={showMore}>{MEMBER_STATE.al_more}</button>
        <span class="text-sm opacity-80">{MEMBER_STATE.al_shown(list.entries.length, list.total)}</span>
      </div>
    {/if}
  </section>
{/if}
