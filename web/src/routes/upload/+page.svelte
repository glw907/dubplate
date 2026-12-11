<!--
@component
The upload page down to the Upload button: the intro, the drop target
with its picker buttons, the albums picked and their answers ("Ready to
upload"), and the empty state's photo while nothing is picked or sent.
Upload sends one `create_submission` an album and hands each answer to
the page's upload list (`#lib/upload/uploads.svelte.ts`), which the
sending side drives; an album the server refuses leaves the list for
the "Nothing was uploaded" alert.

The whole page is the drop target. A drag that carries files shows the
drop cover; a drag of anything else, such as selected text, is left to
the browser. Entering and leaving the page's children fires a
`dragleave` for each, so the cover counts entries and hides only when
the drag has left the page. A file dropped anywhere is taken here, so
the browser never opens it in place of the page.

The server serves the document only behind the member gate, but the
client router can render this page with no request (the wordmark, the
Continue link, or Back after signing out), so a refusal of the
operation as signed out reads as the deck's signed-out line.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import SiteHeader from '#lib/components/SiteHeader.svelte';
  import { createSubmission, type Rejects } from '#lib/api/submissions.js';
  import { documentTitle } from '#lib/copy/title.js';
  import { DROP, EMPTY, INTRO, INTRO_IOS, UPLOAD_TITLE } from '#lib/copy/upload.js';
  import { announceFeedback, failureFeedback, failureText } from '#lib/feedback.js';
  import FilmPhoto from '#lib/photos/FilmPhoto.svelte';
  import { CARNIVAL_FLOAT } from '#lib/photos/index.js';
  import { fieldOfDetail, requestFor, type FieldErrors, type SourceAnswer } from '#lib/upload/manifest.js';
  import { albumsFromDrop, albumsFromFiles, type PickedAlbum } from '#lib/upload/picked.svelte.js';
  import { isAppleTouch } from '#lib/upload/platform.js';
  import { prefill } from '#lib/upload/prefill.js';
  import { uploads } from '#lib/upload/uploads.svelte.js';
  import DropTarget from './DropTarget.svelte';
  import ReadyList from './ReadyList.svelte';
  import WrongFiles from './WrongFiles.svelte';

  const ios = isAppleTouch();

  let albums = $state<PickedAlbum[]>([]);
  const blankAnswer = (): SourceAnswer => ({ source: undefined, storeURL: '', note: '' });

  let batch = $state<SourceAnswer>(blankAnswer());
  let errors = $state<Record<string, FieldErrors>>({});
  let batchSourceMissing = $state(false);
  let refused = $state<Rejects[]>([]);
  let failure = $state('');
  let busy = $state(false);
  let dragging = $state(false);
  let depth = 0;

  const empty = $derived(albums.length === 0 && uploads.list.length === 0 && refused.length === 0 && failure === '');

  async function add(picked: PickedAlbum[]): Promise<void> {
    if (picked.length === 0) return;
    refused = [];
    failure = '';
    albums.push(...picked);
    await Promise.all(picked.map((a) => prefill(a)));
  }

  function drop(album: PickedAlbum): void {
    albums = albums.filter((a) => a !== album);
    delete errors[album.id];
  }

  function startOver(): void {
    albums = [];
    errors = {};
    batchSourceMissing = false;
    batch = blankAnswer();
  }

  // A radio group takes focus through its first radio, the group's tab stop.
  async function focusFirstError(): Promise<void> {
    await tick();
    const first = document.querySelector<HTMLElement>('main [aria-invalid="true"]');
    (first?.matches('[role="radiogroup"]') ? first.querySelector<HTMLElement>('input') : first)?.focus();
  }

  async function upload(): Promise<void> {
    if (busy) return;
    const found: Record<string, FieldErrors> = {};
    const plans = albums.map((album) => ({ album, plan: requestFor(album, batch) }));
    for (const { album, plan } of plans) if ('errors' in plan) found[album.id] = plan.errors;
    errors = found;
    batchSourceMissing = batch.source === undefined && albums.some((a) => !a.ownSource);
    if (Object.keys(found).length > 0) {
      await focusFirstError();
      return;
    }
    busy = true;
    failure = '';
    const nowRefused: Rejects[] = [];
    for (const { album, plan } of plans) {
      if (!('request' in plan)) continue;
      const result = await createSubmission(plan.request);
      if (result.kind === 'ok') {
        uploads.add(album, result.value);
        drop(album);
      } else if (result.kind === 'refused_manifest') {
        nowRefused.push(result.rejects);
        drop(album);
      } else {
        const failed = result.failure;
        const field = failed.kind === 'refused' ? fieldOfDetail(failed.detail, album) : null;
        if (field !== null) {
          errors[album.id] = { ...errors[album.id], [field]: failureText(failed) };
        } else {
          failure = failureText(failed);
          announceFeedback(failureFeedback(failed));
          break;
        }
      }
    }
    refused = nowRefused;
    busy = false;
    if (Object.keys(errors).length > 0) await focusFirstError();
  }

  function carriesFiles(event: DragEvent): boolean {
    return event.dataTransfer?.types.includes('Files') ?? false;
  }

  function dragEnter(event: DragEvent): void {
    if (!carriesFiles(event)) return;
    event.preventDefault();
    depth += 1;
    dragging = true;
  }

  function dragOver(event: DragEvent): void {
    if (!carriesFiles(event)) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
  }

  function dragLeave(event: DragEvent): void {
    if (!carriesFiles(event)) return;
    depth = Math.max(0, depth - 1);
    if (depth === 0) dragging = false;
  }

  async function dropped(event: DragEvent): Promise<void> {
    if (!carriesFiles(event) || !event.dataTransfer) return;
    event.preventDefault();
    depth = 0;
    dragging = false;
    await add(await albumsFromDrop(event.dataTransfer));
  }
</script>

<svelte:head>
  <title>{documentTitle(UPLOAD_TITLE)}</title>
</svelte:head>

<svelte:window ondragenter={dragEnter} ondragover={dragOver} ondragleave={dragLeave} ondrop={dropped} />

<SiteHeader />

<main id="main" tabindex="-1" class="content-measure flow py-8">
  <h1 class="display page-title text-4xl">{UPLOAD_TITLE}</h1>
  <p class="[text-wrap:pretty]">
    {INTRO.lead}<b>{INTRO.format}</b>{INTRO.middle}<b>{INTRO.size}</b>{INTRO.tail}
    {#if ios}{INTRO_IOS.lead}<b>{INTRO_IOS.zip}</b>{INTRO_IOS.tail}{/if}
  </p>
  <DropTarget compact={!empty} {ios} onpick={(files) => void add(albumsFromFiles(files))} />

  {#if refused.length > 0}
    <WrongFiles {refused} />
  {/if}
  {#if failure}
    <div role="alert" class="alert alert-soft alert-warning"><p>{failure}</p></div>
  {/if}
  {#if albums.length > 0}
    <ReadyList
      {albums}
      {batch}
      {errors}
      {batchSourceMissing}
      {busy}
      onremove={drop}
      onstartover={startOver}
      onupload={() => void upload()}
    />
  {/if}
  {#if empty}
    <figure class="flow [--flow-space:.75rem]">
      <FilmPhoto photo={CARNIVAL_FLOAT} />
      <figcaption class="display text-2xl">{EMPTY}</figcaption>
    </figure>
  {/if}
</main>

{#if dragging}
  <div class="drag-cover" aria-hidden="true">
    <p class="display px-6 text-center text-3xl">{DROP.cover}</p>
  </div>
{/if}

<style>
  .drag-cover {
    position: fixed;
    inset: 0.75rem;
    z-index: 50;
    display: grid;
    place-items: center;
    border: 3px dashed var(--ink-primary);
    border-radius: var(--radius-box);
    background-color: color-mix(in oklab, var(--color-base-100) 96%, transparent);
    pointer-events: none;
  }
</style>
