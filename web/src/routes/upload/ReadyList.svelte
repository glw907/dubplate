<!--
@component
"Ready to upload": the albums picked and not yet sent, as COMPOSITION.md
"Before upload" composes them. Each row holds the album's name and size,
the "Add as" select, and a menu with the rarer actions: a source of its
own (offered on a list of several) and removing it. Under the rows come
the name forms an album's answer calls for, the batch's source question,
and the upload button, which names what it will send.

While an upload runs, every control is disabled, the menu buttons
included.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import Icon from '#lib/components/Icon.svelte';
  import Menu from '#lib/components/Menu.svelte';
  import { KINDS, READY, SOURCE } from '#lib/copy/upload.js';
  import { storeProblem, type FieldErrors } from '#lib/upload/manifest.js';
  import { SourceAnswer, type PickedAlbum } from '#lib/upload/picked.svelte.js';
  import AlbumNames from './AlbumNames.svelte';
  import SourceFields from './SourceFields.svelte';

  interface Props {
    albums: PickedAlbum[];
    batch: SourceAnswer;
    /** Each album's field errors, by album id. */
    errors: Record<string, FieldErrors>;
    /** Whether the batch's own source question is unanswered for an album that needs it. */
    batchSourceMissing: boolean;
    /** Whether Upload has checked the answers, so a bad store link shows its error. */
    checked: boolean;
    busy: boolean;
    onremove: (album: PickedAlbum) => void;
    onstartover: () => void;
    onupload: () => void;
  }

  let { albums, batch, errors, batchSourceMissing, checked, busy, onremove, onstartover, onupload }: Props = $props();

  const many = $derived(albums.length > 1);
  // The batch's link shows its error once a check flagged it on an album
  // that takes the batch's answer, and clears as the member fixes it.
  const batchStoreFlagged = $derived(checked && albums.some((a) => !a.ownSource && errors[a.id]?.store));
  // The batch's question shows while any album still takes its answer.
  const askBatch = $derived(albums.some((a) => !a.ownSource));
  const uploadLabel = $derived.by(() => {
    if (many) return `${READY.uploadLead}${albums.length}${READY.albums}`;
    const only = albums[0];
    if (only?.kind === 'tracks') {
      const n = only.tracks.length;
      return `${READY.uploadLead}${n}${n === 1 ? READY.track : READY.tracks}`;
    }
    return READY.uploadOne;
  });

  const MB = 1_000_000;
  function meta(album: PickedAlbum): string {
    const size = `${Math.max(1, Math.round(album.size / MB)).toLocaleString('en-US')} MB`;
    if (album.container === 'zip') return `${READY.zip}, ${size}`;
    const n = album.files.length;
    return `${n}${n === 1 ? READY.file : READY.files}, ${size}`;
  }

  // The album's own question takes focus on its first answer, where the
  // pressed menu item was.
  async function ownSource(album: PickedAlbum, close: () => void): Promise<void> {
    if (busy) return;
    album.own = SourceAnswer.from(batch);
    close();
    await tick();
    const name = `source-${album.id}`;
    (document.querySelector<HTMLElement>(`input[name="${name}"]:checked`) ?? document.querySelector<HTMLElement>(`input[name="${name}"]`))?.focus();
  }

  // Removing the row unmounts its menu, so nothing closes it first.
  function remove(album: PickedAlbum): void {
    if (busy) return;
    onremove(album);
  }
</script>

<section class="card bg-base-100" aria-labelledby="ready-heading" aria-busy={busy}>
  <div class="card-body gap-4 p-4 sm:p-6">
    <h2 id="ready-heading" class="display text-2xl">{READY.heading}</h2>
    <!-- `contents` keeps the card's own gaps; `disabled` reaches every control inside. -->
    <fieldset class="contents" disabled={busy}>
    <ul class="divide-y divide-base-300 border-y border-base-300">
      {#each albums as album (album.id)}
        <li class="py-3">
          <div class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 sm:grid-cols-[minmax(0,1fr)_auto_auto]">
            <div class="min-w-0">
              <p class="leading-snug font-semibold break-words">{album.name}</p>
              <p class="text-sm opacity-80">{meta(album)}</p>
            </div>
            <select
              class="select col-span-2 row-start-2 w-full sm:col-span-1 sm:col-start-2 sm:row-start-1 sm:w-44"
              aria-label={`${album.name}: ${READY.addAs}`}
              bind:value={album.kind}
            >
              <option value="album">{KINDS.album}</option>
              <option value="unlisted">{KINDS.unlisted}</option>
              {#if album.canSplit}
                <option value="tracks">{KINDS.tracks}</option>
              {/if}
            </select>
            <Menu id={`${album.id}-menu`} label={`${READY.more} ${album.name}`}>
              {#snippet trigger()}
                <Icon name="dots-three" size={20} />
              {/snippet}
              {#snippet items(close)}
                {#if many && !album.ownSource}
                  <li role="listitem">
                    <button type="button" onclick={() => ownSource(album, close)}>{READY.differentSource}</button>
                  </li>
                {/if}
                <li role="listitem">
                  <button type="button" onclick={() => remove(album)}>{READY.remove}</button>
                </li>
              {/snippet}
            </Menu>
          </div>
          {#if album.own}
            <div class="mt-3">
              <SourceFields
                answer={album.own}
                name={`source-${album.id}`}
                context={album.name}
                error={errors[album.id]?.source && album.own.source === undefined ? SOURCE.required : ''}
                storeError={errors[album.id]?.store ? storeProblem(album.own) : ''}
              />
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    {#each albums as album (album.id)}
      <AlbumNames {album} errors={errors[album.id] ?? {}} label={many ? album.name : ''} />
    {/each}
    {#if askBatch}
      <SourceFields
        answer={batch}
        name="source"
        error={batchSourceMissing && batch.source === undefined ? SOURCE.required : ''}
        storeError={batchStoreFlagged ? storeProblem(batch) : ''}
      />
    {/if}
    </fieldset>
    <div class="card-actions">
      <button type="button" class="btn btn-primary" aria-disabled={busy ? 'true' : undefined} onclick={onupload}>{uploadLabel}</button>
      <button type="button" class="btn btn-ghost" aria-disabled={busy ? 'true' : undefined} onclick={onstartover}>{READY.startOver}</button>
    </div>
  </div>
</section>
