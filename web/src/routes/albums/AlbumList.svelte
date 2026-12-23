<!--
@component
The list the page shows: what the last note came to, the count, the
albums, and "Show more". A note that failed to save shows in its row's
form, and above the list, by title, while that form is off the screen. It draws whichever list the controller has on
screen, so a first page still on its way shows the wait, and one that
failed shows why in the list's place with a control to try again.

"Show more" reads the next 50 albums and moves focus to the first of
them, since the button leaves with the last page; a member who has gone
on to something else keeps their place. A list read again while another
is up keeps the old one until the answer lands.
-->
<script lang="ts">
  import { onDestroy, tick } from 'svelte';
  import { resolve } from '$app/paths';
  import Alert from '#lib/components/Alert.svelte';
  import EmptyState from '#lib/components/EmptyState.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { LOADING } from '#lib/copy/deck.js';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { noticeOf, type Albums, type Unsaved } from './albums.svelte.js';
  import AlbumRow from './AlbumRow.svelte';

  interface Props {
    albums: Albums;
    /** The id of what takes focus when nothing nearer is left to. */
    fallbackId: string;
  }

  let { albums, fallbackId }: Props = $props();

  const list = $derived(albums.list);

  let moreButton = $state<HTMLButtonElement | null>(null);

  let gone = false;
  onDestroy(() => (gone = true));

  /** Sends a lost note again, and keeps focus near it, since the control pressed leaves with its notice. */
  async function resend({ album, note }: Unsaved): Promise<void> {
    const failure = await albums.write(album, note);
    if (failure === null) albums.close(album.albumId);
    await tick();
    if (document.activeElement !== document.body) return;
    const near = document.getElementById(`album-${album.albumId}-lost-text`) ?? document.getElementById(`album-${album.albumId}`);
    (near ?? document.getElementById(fallbackId))?.focus();
  }

  async function showMore(): Promise<void> {
    const first = await albums.more();
    const waiting = document.activeElement === moreButton || document.activeElement === document.body;
    await tick();
    if (!waiting || gone) return;
    if (first === null && moreButton !== null) {
      moreButton.focus();
      return;
    }
    const next = first ?? list.entries.at(-1);
    if (next !== undefined) document.getElementById(`album-${next.albumId}`)?.focus();
  }
</script>

{#if albums.saved !== null}
  <Alert tone="success" title={albums.saved} />
{/if}
{#each albums.lost as note (note.album.albumId)}
  {@const id = `album-${note.album.albumId}-lost`}
  <WriteNotice {id} textId={`${id}-text`} title={note.album.title} notice={noticeOf(note.failure, () => resend(note))} retry={() => resend(note)} />
{/each}

{#if list.failed}
  <WriteNotice id="album-list-failed" notice={noticeOf(list.failed, albums.find)} retry={albums.find} />
{/if}
{#if list.reading && (list.failed || !list.loaded)}
  <p><span class="loading loading-spinner" aria-hidden="true"></span><span class="sr-only">{LOADING}</span></p>
{:else if list.failed}
  <!-- The notice above stands in the list's place. -->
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
        <AlbumRow id={`album-${album.albumId}`} {album} {albums} />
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
