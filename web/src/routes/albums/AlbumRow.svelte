<!--
@component
One album: its cover, its names, when it came in and from where, and its
note, cut to two lines. The row's one action opens the note's form under
it (`NoteForm.svelte`); on a narrow row the action shows as a pencil
alone, under the same accessible name.

Closing the form with that action keeps what was typed for the next
opening, and Cancel drops it. The page's controller holds the open form
and its text, so both outlive a row that a search or the other tab takes
off the screen. While a note is on its way the form stays open, so its answer has
somewhere to land and nothing typed after it is lost. A form that closes
hands focus back to the action, unless the member had moved on to another
part of the page while the note was on its way.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import type { NotedAlbum } from '#lib/api/notes.js';
  import { pictureURL } from '#lib/api/pictures.js';
  import type { Failure } from '#lib/api/request.js';
  import Icon from '#lib/components/Icon.svelte';
  import ListRow from '#lib/components/ListRow.svelte';
  import Thumb from '#lib/components/Thumb.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { addedOn } from './added.js';
  import type { Albums } from './albums.svelte.js';
  import NoteForm from './NoteForm.svelte';

  interface Props {
    /** The row's element id, which its parts' ids extend. */
    id: string;
    album: NotedAlbum;
    /** The page's controller, which writes the note and holds what the member typed. */
    albums: Albums;
  }

  let { id, album, albums }: Props = $props();

  const titleId = $derived(`${id}-title`);
  const actionId = $derived(`${id}-action`);
  const panelId = $derived(`${id}-panel`);

  const sending = $derived(albums.sending.has(album.albumId));

  const open = $derived(albums.opened.has(album.albumId));
  let button = $state<HTMLButtonElement>();

  const added = $derived(
    MEMBER_STATE.al_meta(addedOn(album.addedAt, new Date()), album.source, album.yours ? null : album.adder, album.adder !== null)
  );

  async function close(): Promise<void> {
    const held = document.getElementById(panelId)?.contains(document.activeElement) || document.activeElement === document.body;
    albums.close(album.albumId);
    await tick();
    if (held) button?.focus();
  }

  async function save(note: string): Promise<Failure | null> {
    const failure = await albums.write(album, note);
    if (failure === null) await close();
    return failure;
  }

  function toggle(): void {
    if (!sending) albums.toggle(album.albumId);
  }

  function cancel(): void {
    if (!sending) void close();
  }
</script>

{#snippet form()}
  <NoteForm
    id={`${id}-note`}
    {album}
    memberName={albums.name}
    bind:draft={() => albums.drafts.get(album.albumId) ?? null, (text) => albums.draft(album.albumId, text)}
    unsaved={albums.unsaved.get(album.albumId) ?? null}
    {sending}
    describedBy={titleId}
    {save}
    {cancel}
  />
{/snippet}

<ListRow {id} tabindex={-1} aria-labelledby={titleId} dense leadWidth="3.5rem" panel={open ? form : undefined} {panelId}>
  {#snippet lead()}
    <Thumb src={album.coverHash === null ? null : pictureURL(album.coverHash)} size="lg" />
  {/snippet}
  {#snippet children()}
    <p class="leading-snug font-semibold break-words">{album.artist}</p>
    <p id={titleId} class="leading-snug break-words">{album.title}</p>
    <p class="mt-0.5 text-sm break-words opacity-80">{added}</p>
    {#if album.note !== '' && !open}
      <p class="mt-1.5 line-clamp-2 text-sm break-words">{album.note}</p>
    {/if}
  {/snippet}
  {#snippet action()}
    <!-- The margins center the button's 45px on the first text line. -->
    <button
      bind:this={button}
      type="button"
      class="group btn -mt-3.5 -me-2 btn-ghost px-3 @max-md:btn-square"
      aria-labelledby={`${actionId} ${titleId}`}
      aria-expanded={open}
      aria-controls={open ? panelId : undefined}
      aria-disabled={sending || undefined}
      onclick={toggle}
    >
      <span id={actionId} class="@max-md:sr-only">{album.note === '' ? MEMBER_STATE.al_write : MEMBER_STATE.al_edit}</span>
      <span class="@md:hidden"><Icon name="pencil-simple" size={20} /></span>
      <span class="ms-1 transition-transform duration-200 group-aria-expanded:rotate-180 @max-md:hidden"
        ><Icon name="caret-down" size={16} /></span
      >
    </button>
  {/snippet}
</ListRow>
