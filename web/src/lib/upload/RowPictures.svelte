<!--
@component
The pictures of an accepted upload row: its cover on the row's sleeve,
and a detail panel for the artists the upload brought in. It reads
`get_submission_pictures` once, and again every few seconds while any
picture is still being looked for. One new artist gets a line and a
photo; a compilation gets the count, a strip of the photos found, and a
link to the picker for each artist with no photo yet. An artist with no
photo shows the album-cover line, or for unlisted music the line saying
the library doesn't look it up. "Change photo", "Add photo", and
"Change cover" show only where the server says the member may change
that picture, and each opens the picker in the panel. A read that fails
leaves the row as it was: the pictures are extra to the upload, which
has already gone in.
-->
<script lang="ts">
  import { tick, untrack } from 'svelte';
  import { ROW_PICTURES } from '#lib/copy/pictures.js';
  import {
    getSubmissionPictures,
    pictureURL,
    type ArtistPicture,
    type Picture,
    type PictureTarget,
    type SubmissionPictures
  } from '#lib/api/pictures.js';
  import Picker from './pictures/Picker.svelte';
  import Thumb from './pictures/Thumb.svelte';
  import { uploads } from './store.svelte.js';

  interface Props {
    /** The accepted submission whose pictures the row shows. */
    submissionId: string;
  }

  let { submissionId }: Props = $props();

  // The upload list reads its rows on the same beat.
  const POLL_MS = 3_000;
  // Past this many failed reads in a row, the row stops asking until the page reloads.
  const MAX_FAILURES = 5;

  interface Picking {
    target: PictureTarget;
    subject: string;
    /** The id of the button that opened the picker, which takes focus back when it closes. */
    opener: string;
  }

  let pictures = $state<SubmissionPictures | null>(null);
  let picking = $state<Picking | null>(null);
  // Bumped after a change, so the read below runs again.
  let reads = $state(0);
  // The opener to focus once the read after a change lands, when the change may have removed it.
  let returnTo: string | null = null;

  const row = $derived(uploads.list.find((r) => r.submissionId === submissionId) ?? null);
  const album = $derived(row === null ? '' : row.album || row.name);
  const unlisted = $derived(row?.kind === 'unlisted');
  const nameId = $derived(`upload-${submissionId}-name`);
  const idBase = $derived(`upload-${submissionId}-pictures`);

  /**
   * The artists the panel speaks of: those this upload brought in, and
   * on unlisted music any whose photo the member may add, since an
   * unlisted artist is never shared across uploads.
   */
  const shown = $derived(pictures === null ? [] : pictures.artists.filter((a) => a.isNew || (unlisted && a.canChange)));
  const coverAction = $derived(pictures !== null && pictures.cover.canChange && pictures.cover.state !== 'looking');
  const compilation = $derived(shown.length > 1);
  const newCount = $derived(shown.filter((a) => a.isNew).length);
  const found = $derived(shown.filter((a) => a.state === 'found'));
  const missing = $derived(shown.filter((a) => a.state === 'fallback' || a.state === 'none'));
  const stillLooking = $derived(shown.some((a) => a.state === 'looking'));
  /** The one artist a row that is no compilation speaks of, or null. */
  const sole = $derived(shown.length === 1 ? shown[0] : null);
  const photoAction = $derived(sole !== null && sole.canChange && sole.state !== 'looking');
  // While the photo is still being looked for, the finding line is the panel's whole say.
  const coverHere = $derived(coverAction && !stillLooking);
  /** The picture the open picker changes, as the latest read has it. */
  const current = $derived.by((): Picture | null => {
    if (picking === null || pictures === null) return null;
    const { target } = picking;
    return target.kind === 'cover' ? pictures.cover : (pictures.artists.find((a) => a.artistId === target.artistId) ?? null);
  });

  $effect(() => {
    void reads;
    let live = true;
    let failures = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const looking = (p: SubmissionPictures | null): boolean =>
      p === null || p.cover.state === 'looking' || p.artists.some((a) => a.state === 'looking');
    const read = async (): Promise<void> => {
      const result = await getSubmissionPictures(submissionId);
      if (!live) return;
      if (result.kind === 'ok') {
        failures = 0;
        pictures = result.value;
        if (returnTo !== null) {
          const opener = returnTo;
          returnTo = null;
          await tick();
          if (!live) return;
          (document.getElementById(opener) ?? document.getElementById(`upload-${submissionId}`))?.focus();
        }
      } else {
        failures += 1;
        // A focus that waits on this read would land later, wherever the member has gone by then.
        returnTo = null;
      }
      // A failed read is tried again while there is something to wait for, a few times over.
      if (looking(untrack(() => pictures)) && failures < MAX_FAILURES) timer = setTimeout(() => void read(), POLL_MS);
    };
    void read();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  });

  // The sleeve shows the library's cover once there is one, in place of the page's own copy of it.
  $effect(() => {
    const cover = pictures?.cover;
    if (row === null || cover?.state !== 'found' || cover.hash === null) return;
    // Reading the row's art makes a later write of the page's own copy put the library's back.
    const url = pictureURL(cover.hash);
    if (row.art !== url) row.art = url;
  });

  function thumbOf(artist: ArtistPicture): string | null {
    return artist.hash !== null && (artist.state === 'found' || artist.state === 'fallback') ? pictureURL(artist.hash) : null;
  }

  function openPhoto(artist: ArtistPicture, opener: string): void {
    picking = { target: { kind: 'photo', artistId: artist.artistId }, subject: artist.name, opener };
  }

  function openCover(opener: string): void {
    picking = { target: { kind: 'cover', submissionId }, subject: album, opener };
  }

  async function closePicker(changed: boolean): Promise<void> {
    const opener = picking?.opener ?? '';
    picking = null;
    await tick();
    document.getElementById(opener)?.focus();
    if (changed) {
      returnTo = opener;
      reads += 1;
    }
  }
</script>

{#snippet coverButton(lead: boolean)}
  <button type="button" id={`${idBase}-cover`} class={['btn btn-ghost', lead && 'px-2.5']} aria-describedby={nameId} onclick={() => openCover(`${idBase}-cover`)}>
    {ROW_PICTURES.changeCover}
  </button>
{/snippet}

{#if picking !== null || shown.length > 0 || coverAction}
  <div class="flow mx-4 -mt-1 mb-4 rounded-box bg-base-200 p-3 text-sm [--flow-space:.5rem] [text-wrap:pretty] @md:ml-[6.85rem]">
    {#if picking !== null && current !== null}
      <Picker target={picking.target} subject={picking.subject} {album} {current} onclose={closePicker} />
    {:else if compilation}
      <p id={`${idBase}-count`}>{newCount}{ROW_PICTURES.compilationMiddle}{found.length}{ROW_PICTURES.compilationTail}</p>
      {#if found.length > 0}
        <ul class="flex flex-wrap gap-2" aria-label={ROW_PICTURES.photosFound}>
          {#each found as artist (artist.artistId)}
            <li><Thumb src={thumbOf(artist)} alt={artist.name} size="sm" /></li>
          {/each}
        </ul>
      {/if}
      {#if stillLooking}
        <progress class="progress progress-primary mt-1 block h-1 max-w-xs" aria-labelledby={`${idBase}-count`}></progress>
      {/if}
      {#if missing.length > 0}
        <p>
          {ROW_PICTURES.noPhotoYet}
          {#each missing as artist, i (artist.artistId)}
            {#if artist.canChange}
              <a
                href={`#upload-${submissionId}`}
                id={`${idBase}-${artist.artistId}`}
                class="link whitespace-nowrap"
                onclick={(event) => {
                  event.preventDefault();
                  openPhoto(artist, `${idBase}-${artist.artistId}`);
                }}>{artist.name}</a
              >{:else}<span class="whitespace-nowrap">{artist.name}</span>{/if}{i < missing.length - 1 ? ', ' : ''}
          {/each}
        </p>
      {/if}
      {#if coverAction}
        <div class="-ml-3 flex flex-wrap gap-2 pt-1">{@render coverButton(true)}</div>
      {/if}
    {:else}
      {#each shown as artist (artist.artistId)}
        <div class="flex items-start gap-3">
          <Thumb src={thumbOf(artist)} />
          <div class="min-w-0 flex-1">
            {#if artist.state === 'looking'}
              {#if artist.isNew}<p>{artist.name}{ROW_PICTURES.newTail}</p>{/if}
              <p class="opacity-80">{ROW_PICTURES.findingLead}{artist.name}</p>
              <progress class="progress progress-primary mt-1 block h-1" aria-label={`${ROW_PICTURES.findingLead}${artist.name}`}></progress>
            {:else if artist.state === 'found'}
              {#if artist.isNew}<p>{artist.name}{ROW_PICTURES.newTail}</p>{/if}
            {:else if unlisted}
              <p>{ROW_PICTURES.unlistedLead}{artist.name}{ROW_PICTURES.unlistedTail}</p>
            {:else if artist.state === 'fallback'}
              <p>{ROW_PICTURES.fallbackLead}{artist.name}{ROW_PICTURES.fallbackTail}</p>
            {:else if artist.isNew}
              <!-- No photo and no album cover to stand in: the fallback line would say what isn't so. -->
              <p>{artist.name}{ROW_PICTURES.newTail}</p>
            {/if}
          </div>
        </div>
      {/each}
      {#if photoAction || coverHere}
        <div class="-ml-3 flex flex-wrap gap-2 pt-1">
          {#if photoAction && sole !== null}
            {@const artist = sole}
            <button
              type="button"
              id={`${idBase}-${artist.artistId}`}
              class="btn btn-ghost px-2.5"
              aria-describedby={nameId}
              onclick={() => openPhoto(artist, `${idBase}-${artist.artistId}`)}
            >
              {artist.state === 'found' ? ROW_PICTURES.changePhoto : ROW_PICTURES.addPhoto}
            </button>
          {/if}
          {#if coverHere}{@render coverButton(!photoAction)}{/if}
        </div>
      {/if}
    {/if}
  </div>
{/if}
