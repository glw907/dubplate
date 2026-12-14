<!--
@component
The upload page down to the Upload button: the intro, the drop target
with its picker buttons, the albums picked and their answers ("Ready to
upload"), and the empty state's photo while nothing is picked or sent.
Upload sends one `create_submission` an album and hands each answer to
the page's upload list (`#lib/upload/store.svelte.ts`), which the
sending side drives; an album the server refuses leaves the list for
the "Nothing was uploaded" alert.

The whole page is the drop target. A drag that carries files shows the
drop cover; a drag of anything else, such as selected text, is left to
the browser. Entering and leaving the page's children fires a
`dragleave` for each, so the cover counts entries and hides only when
the drag has left the page. A file dropped anywhere is taken here, so
the browser never opens it in place of the page.

Focus never drops to the page: a removed row hands it to the next row's
menu, Start over and a finished upload to the picker button, and a
refusal to its alert, a named group a screen reader reads whole on
arrival. While an upload runs, the list's controls are disabled.

The server serves the document only behind the member gate, but the
client router can render this page with no request (the wordmark, the
Continue link, or Back after signing out), so a refusal of the
operation as signed out reads as the deck's signed-out line.
-->
<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { resolve } from '$app/paths';
  import Alert from '#lib/components/Alert.svelte';
  import SiteHeader from '#lib/components/SiteHeader.svelte';
  import { createSubmission, type Rejects } from '#lib/api/submissions.js';
  import { documentTitle, servedSiteName } from '#lib/copy/title.js';
  import { DROP, EMPTY, INTRO, INTRO_IOS, READY, SENDING, UPLOAD_TITLE, WRONG } from '#lib/copy/upload.js';
  import { announce } from '#lib/announcer.svelte.js';
  import { announceFeedback, failureFeedback, failureText, isSignedOut, type Feedback } from '#lib/feedback.js';
  import FilmPhoto from '#lib/photos/FilmPhoto.svelte';
  import { CARNIVAL_FLOAT } from '#lib/photos/index.js';
  import { fieldOfDetail, requestFor, type FieldErrors } from '#lib/upload/manifest.js';
  import { albumsFromDrop, albumsFromFiles, SourceAnswer, type PickedAlbum } from '#lib/upload/picked.svelte.js';
  import { isAppleTouch } from '#lib/upload/platform.js';
  import { prefill } from '#lib/upload/prefill.js';
  import { uploads } from '#lib/upload/store.svelte.js';
  import DropTarget from './DropTarget.svelte';
  import ReadyList from './ReadyList.svelte';
  import WrongFiles from './WrongFiles.svelte';
  import YourUploads from './YourUploads.svelte';

  const ios = isAppleTouch();

  let albums = $state<PickedAlbum[]>([]);
  let batch = $state(new SourceAnswer());
  let errors = $state<Record<string, FieldErrors>>({});
  let batchSourceMissing = $state(false);
  let checked = $state(false);
  // Runs that began sending: a pick that began before a run started
  // sending must not clear that run's alerts.
  let runs = 0;
  let refused = $state<Rejects[]>([]);
  let failure = $state<Feedback | null>(null);
  let busy = $state(false);
  let dragging = $state(false);
  let depth = 0;

  const empty = $derived(
    albums.length === 0 && !(uploads.current && uploads.list.length > 0) && refused.length === 0 && failure === null && !uploads.signedOut
  );

  onMount(() => {
    void uploads.load();
    return () => uploads.leave();
  });

  async function pickFiles(files: File[]): Promise<void> {
    try {
      await add(albumsFromFiles(files));
    } catch {
      failure = failureFeedback({ kind: 'failed' });
      announceFeedback(failure);
    }
  }

  // Albums picked while an upload runs (a folder walk that ends after
  // Upload is pressed); they join the list once the upload finishes.
  let held: PickedAlbum[] = [];

  // What is sent is fixed at Upload, so albums that arrive while an upload
  // runs are held and appended once it ends. A new pick otherwise clears
  // the last run's alerts.
  async function add(picked: PickedAlbum[], since = runs): Promise<void> {
    if (picked.length === 0) return;
    if (busy) {
      held.push(...picked);
      return;
    }
    if (since === runs) {
      refused = [];
      failure = null;
    }
    await append(picked);
  }

  /** Puts `picked` on the list and reads its tags, leaving the alerts as they are. */
  async function append(picked: PickedAlbum[]): Promise<void> {
    albums.push(...picked);
    // A read that throws costs its tags only, so Upload's wait never fails.
    for (const a of picked) a.ready = prefill(a).catch(() => undefined);
    await Promise.all(picked.map((a) => a.ready));
  }

  // Held albums join the list after a run has settled its alerts and focus.
  function releaseHeld(): void {
    if (held.length === 0 || busy) return;
    const later = held;
    held = [];
    void append(later);
  }

  function forget(album: PickedAlbum): void {
    albums = albums.filter((a) => a !== album);
    delete errors[album.id];
  }

  // Focus goes where the member's next step is: a selector's element
  // after the page settles, else the picker button.
  async function focusAfter(selector: string | null): Promise<void> {
    await tick();
    const target = (selector && document.querySelector<HTMLElement>(selector)) || document.querySelector<HTMLElement>('#upload-choose');
    target?.focus();
  }

  // The row after the removed one takes focus, or the one before, or the picker button.
  async function removeAlbum(album: PickedAlbum): Promise<void> {
    if (busy) return;
    const at = albums.indexOf(album);
    forget(album);
    const next = albums[at] ?? albums[at - 1];
    await focusAfter(next ? `#${next.id}-menu` : null);
  }

  async function startOver(): Promise<void> {
    if (busy) return;
    albums = [];
    errors = {};
    refused = [];
    failure = null;
    batchSourceMissing = false;
    checked = false;
    batch = new SourceAnswer();
    await focusAfter(null);
  }

  // A radio group takes focus through its chosen radio, else its first:
  // the group's one tab stop.
  async function focusFirstError(): Promise<void> {
    await tick();
    const first = document.querySelector<HTMLElement>('main [aria-invalid="true"]');
    const radio = first?.matches('[role="radiogroup"]')
      ? (first.querySelector<HTMLElement>('input:checked') ?? first.querySelector<HTMLElement>('input'))
      : first;
    radio?.focus();
  }

  // The form locks while busy, and Upload waits for every album's tags,
  // so what is sent is what the member sees.
  /** The line saying how many held albums wait, or empty. */
  function waitingLine(): string {
    return held.length === 0 ? '' : held.length === 1 ? READY.heldOne : `${held.length}${READY.heldMany}`;
  }

  // Every way out of a run releases the albums held during it.
  async function upload(): Promise<void> {
    try {
      await send();
    } finally {
      releaseHeld();
    }
  }

  async function send(): Promise<void> {
    if (busy) return;
    busy = true;
    const sending = [...albums];
    await Promise.all(sending.map((a) => a.ready));
    busy = false;
    const found: Record<string, FieldErrors> = {};
    const plans = sending.map((album) => ({ album, plan: requestFor(album, batch) }));
    for (const { album, plan } of plans) if ('errors' in plan) found[album.id] = plan.errors;
    errors = found;
    batchSourceMissing = batch.source === undefined && albums.some((a) => !a.ownSource);
    checked = true;
    if (Object.keys(found).length > 0) {
      await focusFirstError();
      // Albums held during the tag wait rejoin after this return; say so
      // politely, after what the focused field reads.
      const waiting = waitingLine();
      if (waiting) announce(waiting, 'polite');
      return;
    }
    busy = true;
    // A run that sends counts; a pick begun before it keeps its alerts.
    runs += 1;
    failure = null;
    const nowRefused: Rejects[] = [];
    // The alert's lines, one an album whose file list was refused, then
    // any reason that stopped the run; announced once, after the run.
    const lines: string[] = [];
    let stop: Feedback | null = null;
    try {
      for (const { album, plan } of plans) {
        if (!('request' in plan)) continue;
        const result = await createSubmission(plan.request);
        if (result.kind === 'ok') {
          uploads.add(album.name, plan.request, album.files, result.value);
          forget(album);
        } else if (result.kind === 'failure' && isSignedOut(result.failure)) {
          uploads.noteFailure(result.failure);
          break;
        } else if (result.kind === 'refused_manifest') {
          nowRefused.push(result.rejects);
          forget(album);
        } else {
          const failed = result.failure;
          const field = failed.kind === 'refused' ? fieldOfDetail(failed.detail, album) : null;
          if (field !== null) {
            errors[album.id] = { ...errors[album.id], [field]: failureText(failed) };
          } else if (failed.kind === 'refused' && failed.status === 400) {
            // A request this album's own answers made wrong (its file list,
            // its store link) stops only this album, under its name.
            lines.push(`${album.name}: ${failureText(failed)}`);
          } else {
            // A limit or a check the server could not make names its own
            // reason; the album stays on the list to try again.
            const reason = result.reasons[0];
            stop = reason ? { text: `${reason.friendly} ${reason.nextStep}`.trim(), tone: 'warning' } : failureFeedback(failed);
            break;
          }
        }
      }
    } finally {
      refused = nowRefused;
      busy = false;
    }
    const text = [...lines, ...(stop ? [stop.text] : [])].join(' ');
    failure = text ? { text, tone: lines.length > 0 ? 'error' : (stop?.tone ?? 'warning') } : null;
    const fieldErrors = Object.keys(errors).length > 0;
    // One announcement: the alert's text, with the refusal's heading when
    // focus goes to a field and not to the refusal.
    // Albums held during the run rejoin the list after it; the run's one
    // line says so, since a second announcement would cancel the first.
    const waiting = waitingLine();
    const spoken = [fieldErrors && nowRefused.length > 0 ? WRONG.heading : '', text, waiting].filter(Boolean).join(' ');
    // When focus moves, the line is spoken politely, after what the
    // focused group or field reads; assertive only when focus stays.
    const focusMoves = fieldErrors || nowRefused.length > 0 || albums.length === 0;
    if (spoken) announce(spoken, focusMoves ? 'polite' : 'assertive');
    if (fieldErrors) {
      await focusFirstError();
    } else if (nowRefused.length > 0) {
      await focusAfter('#upload-refused');
    } else if (albums.length === 0) {
      await focusAfter(null);
    }
  }

  function carriesFiles(event: DragEvent): boolean {
    return event.dataTransfer?.types.includes('Files') ?? false;
  }

  // While an upload runs, a file drag shows no cover and the pointer
  // says no drop; the page still takes the drop, so the browser never
  // opens the file in place of the page.
  function dragEnter(event: DragEvent): void {
    if (!carriesFiles(event) || busy) return;
    event.preventDefault();
    depth += 1;
    dragging = true;
  }

  // A drag still over the page shows the cover, whatever the leaves counted.
  function dragOver(event: DragEvent): void {
    if (!carriesFiles(event)) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = busy ? 'none' : 'copy';
    if (busy) {
      dragging = false;
      return;
    }
    // A drag that entered while busy was never counted; count it now.
    if (depth === 0) depth = 1;
    dragging = true;
  }

  function dragEnd(): void {
    depth = 0;
    dragging = false;
  }

  // A leave toward nothing at the window's edge has left the window:
  // some browsers skip the matching leaves then, so the count would never
  // reach zero. WebKit also leaves `relatedTarget` empty between children,
  // so an empty one inside the window only counts down.
  function dragLeave(event: DragEvent): void {
    if (!carriesFiles(event)) return;
    const { clientX: x, clientY: y } = event;
    const atEdge = x <= 0 || y <= 0 || x >= window.innerWidth || y >= window.innerHeight;
    depth = event.relatedTarget === null && atEdge ? 0 : Math.max(0, depth - 1);
    if (depth === 0) dragging = false;
  }

  async function dropped(event: DragEvent): Promise<void> {
    if (!carriesFiles(event) || !event.dataTransfer) return;
    event.preventDefault();
    dragEnd();
    if (busy) return;
    try {
      const since = runs;
      await add(await albumsFromDrop(event.dataTransfer), since);
    } catch {
      failure = failureFeedback({ kind: 'failed' });
      announceFeedback(failure);
    }
  }
</script>

<svelte:head>
  <title>{documentTitle(UPLOAD_TITLE)}</title>
</svelte:head>

<svelte:document onvisibilitychange={() => void uploads.shown()} />

<svelte:window ondragenter={dragEnter} ondragover={dragOver} ondragleave={dragLeave} ondrop={dropped} ondragend={dragEnd} onblur={dragEnd} />

<SiteHeader />

<main id="main" tabindex="-1" class="content-measure flow py-8">
  <h1 class="display page-title text-4xl">{UPLOAD_TITLE}</h1>
  <p class="[text-wrap:pretty]">
    {INTRO.lead}{servedSiteName()}{INTRO.accepts}<b>{INTRO.format}</b>{INTRO.middle}<b>{INTRO.size}</b>{INTRO.tail}
    {#if ios}{INTRO_IOS.lead}<b>{INTRO_IOS.zip}</b>{INTRO_IOS.tail}{/if}
  </p>
  <DropTarget compact={!empty} {ios} {busy} onpick={(files) => void pickFiles(files)} />

  {#if uploads.signedOut}
    <div role="alert" class="alert alert-soft alert-error">
      <div class="flow [--flow-space:.5rem] text-pretty">
        <p class="font-semibold text-ink-error">{SENDING.signedOutHeading}</p>
        <p>{SENDING.signedOut}</p>
        <div class="flex flex-wrap gap-2"><a class="btn btn-primary" href={resolve('login')}>{SENDING.signInAgain}</a></div>
      </div>
    </div>
  {/if}
  {#if refused.length > 0}
    <WrongFiles {refused} />
  {/if}
  {#if failure}
    <Alert tone={failure.tone}><p>{failure.text}</p></Alert>
  {/if}
  {#if albums.length > 0}
    <ReadyList
      {albums}
      {batch}
      {errors}
      {batchSourceMissing}
      {checked}
      {busy}
      onremove={(album) => void removeAlbum(album)}
      onstartover={() => void startOver()}
      onupload={() => void upload()}
    />
  {/if}
  {#if uploads.current && uploads.list.length > 0}
    <YourUploads />
  {/if}
  {#if empty}
    <div class="flow [--flow-space:.75rem]">
      <FilmPhoto photo={CARNIVAL_FLOAT} />
      <p class="display text-2xl">{EMPTY}</p>
    </div>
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
