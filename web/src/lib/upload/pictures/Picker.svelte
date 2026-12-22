<!--
@component
The picture picker, opened in a row's pictures panel to change an
album's cover or an artist's photo. It posts one `search_pictures` a
source as it opens and shows each source's candidates as that source
answers, naming the sources still out. Each candidate is a radio in one
grid, the picture in use now checked first; "Use this" posts
`set_picture` for another one chosen, and keeps the one in use, and "Choose a picture" opens a hidden file input that posts the
member's own image to `upload_picture`. A source turned off or one that
fails drops out quietly, since the others still answer. A refusal shows
its deck line in the panel, and the picker stays open. A photo search
that found nothing but the album cover says so and offers only to keep
it.
-->
<script lang="ts">
  import { tick, untrack } from 'svelte';
  import Thumb from '#lib/components/Thumb.svelte';
  import { API_DETAILS, OPENS_IN_NEW_TAB } from '#lib/copy/deck.js';
  import { SOURCE_NAMES } from '#lib/copy/covers.js';
  import { PICKER } from '#lib/copy/pictures.js';
  import { failureText } from '#lib/feedback.js';
  import type { Result } from '#lib/api/request.js';
  import {
    PICKER_SOURCES,
    candidateURL,
    searchPictures,
    setPicture,
    uploadPicture,
    type Candidate,
    type Picture,
    type PictureTarget
  } from '#lib/api/pictures.js';

  interface Props {
    target: PictureTarget;
    /** What the heading names: the artist for a photo, the album for a cover. */
    subject: string;
    /** The album's title, the caption of the album cover offered as a photo. */
    album: string;
    /** The picture the row shows now, whose credit link the candidate in use carries. */
    current: Picture;
    /** Ends the picker; `changed` says whether the picture changed. */
    onclose: (changed: boolean) => void;
  }

  let { target, subject, album, current, onclose }: Props = $props();

  // The server refuses an image past 10 MB, so the page refuses it before reading its bytes.
  const MAX_IMAGE_BYTES = 10_000_000;

  const id = $props.id();
  const photo = $derived(target.kind === 'photo');
  const sources: readonly string[] = $derived(PICKER_SOURCES[target.kind]);

  /** Each source's answer once it has answered: its candidates, or none for a source off or failing. */
  let found = $state<Record<string, Candidate[]>>({});
  const pending = $derived(sources.filter((s) => !Object.hasOwn(found, s)));
  let chosen = $state<string | null>(null);
  let busy = $state(false);
  let error = $state('');
  let heading = $state<HTMLHeadingElement>();
  let fileInput = $state<HTMLInputElement>();
  let chooseButton = $state<HTMLButtonElement>();

  /**
   * Every candidate in the sources' order, each once, since the album cover
   * comes back from every photo search; the album cover goes last, after
   * every source's own.
   */
  const items = $derived.by(() => {
    const seen = new Set<string>();
    const out: { candidate: Candidate; source: string }[] = [];
    for (const source of sources) {
      for (const candidate of found[source] ?? []) {
        if (seen.has(candidate.candidateId)) continue;
        seen.add(candidate.candidateId);
        out.push({ candidate, source });
      }
    }
    return [...out.filter((i) => !i.candidate.fallback), ...out.filter((i) => i.candidate.fallback)];
  });
  const inUse = $derived(items.find((i) => i.candidate.inUse)?.candidate.candidateId ?? null);
  const selected = $derived(chosen ?? inUse);
  const changed = $derived(selected !== null && selected !== inUse);
  /** A photo search that answered with nothing but the album cover the row shows now. */
  const nothing = $derived(photo && current.state === 'fallback' && pending.length === 0 && !items.some((i) => !i.candidate.fallback));
  const creditLink = $derived(httpsURL(current.sourceUrl));

  $effect(() => {
    heading?.focus();
  });

  // The picker asks each source once as it opens, for the target it opened on.
  $effect(() => {
    let live = true;
    const opened = untrack(() => target);
    // Each source answers on its own, so one slow source holds back none of the others.
    const ask = async (source: string): Promise<void> => {
      const result = await searchPictures(opened, source);
      if (!live) return;
      found[source] = result.kind === 'ok' ? result.value : [];
    };
    for (const source of sources) void ask(source);
    return () => {
      live = false;
    };
  });

  /** `url` when it is an https address, else null: a credit links only to a page on the web. */
  function httpsURL(url: string | null): string | null {
    if (url === null) return null;
    try {
      const parsed = new URL(url);
      return parsed.protocol === 'https:' ? parsed.href : null;
    } catch {
      return null;
    }
  }

  function nameOf(source: string): string {
    return Object.hasOwn(SOURCE_NAMES, source) ? SOURCE_NAMES[source as keyof typeof SOURCE_NAMES] : source;
  }

  // The deck names an upload's own cover "From your files" in the picker, where the admin page says "Uploaded files".
  function sourceName(source: string, candidate: Candidate): string {
    if (candidate.fallback) return PICKER.albumCover;
    return source === 'files' ? PICKER.fromFiles : nameOf(source);
  }

  function size(candidate: Candidate): string {
    return `${candidate.width.toLocaleString('en-US')}${PICKER.by}${candidate.height.toLocaleString('en-US')}`;
  }

  /** The sources still out, by name, joined as a sentence lists them. */
  const stillOut = $derived.by(() => {
    const names = pending.map(nameOf);
    if (names.length <= 2) return names.join(` ${PICKER.and} `);
    return `${names.slice(0, -1).join(', ')}, ${PICKER.and} ${names[names.length - 1]}`;
  });

  async function settle(result: Result<Picture>, from?: HTMLElement): Promise<void> {
    busy = false;
    if (result.kind === 'ok') {
      onclose(true);
      return;
    }
    error = failureText(result);
    // The image posted from the hidden file field; focus returns to the button that opened it.
    await tick();
    from?.focus();
  }

  /** Closes the picker unchanged, unless a change is on its way. */
  function keep(): void {
    if (!busy) onclose(false);
  }

  /** Sets the chosen picture; with the picture in use still chosen, there is nothing to change, so it keeps it. */
  async function use(): Promise<void> {
    if (busy) return;
    if (!changed || selected === null) {
      onclose(false);
      return;
    }
    busy = true;
    error = '';
    await settle(await setPicture(target, selected));
  }

  function base64(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => {
        const url = String(reader.result);
        resolve(url.slice(url.indexOf(',') + 1));
      };
      reader.onerror = () => reject(reader.error ?? new Error('read failed'));
      reader.readAsDataURL(file);
    });
  }

  /**
   * Shows a refusal the page makes before posting, and puts focus back
   * on "Choose a picture", which a browser that doesn't focus a clicked
   * button (Safari) never gave it.
   */
  async function refuse(message: string): Promise<void> {
    error = message;
    await tick();
    chooseButton?.focus();
  }

  async function uploadOwn(event: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const file = event.currentTarget.files?.[0];
    event.currentTarget.value = '';
    if (file === undefined || busy) return;
    error = '';
    if (file.size > MAX_IMAGE_BYTES) {
      await refuse(API_DETAILS.picture_too_large);
      return;
    }
    busy = true;
    let image: string;
    try {
      image = await base64(file);
    } catch {
      busy = false;
      await refuse(API_DETAILS.picture_format);
      return;
    }
    await settle(await uploadPicture(target, image), chooseButton);
  }
</script>

<!-- Escape is a shortcut for the keep button, which stays the way out. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="flow [--flow-space:.75rem]" onkeydown={(event) => event.key === 'Escape' && keep()}>
  <h3 bind:this={heading} tabindex="-1" class="text-base font-semibold [text-wrap:balance] outline-hidden">
    {photo ? PICKER.photoHeadLead : PICKER.coverHeadLead}{subject}
  </h3>
  {#if nothing}
    <p>{PICKER.noneLead}{subject}{PICKER.noneTail}</p>
  {:else}
    <p>{photo ? PICKER.sharedPhoto : PICKER.sharedCover}</p>
  {/if}
  {#if items.length > 0 && !nothing}
    <fieldset class="min-w-0">
      <legend class="sr-only">{photo ? PICKER.photoHeadLead : PICKER.coverHeadLead}{subject}</legend>
      <div class="grid max-w-xl grid-cols-[repeat(auto-fill,minmax(7rem,1fr))] gap-3">
        {#each items as { candidate, source } (candidate.candidateId)}
          <div class="tile">
            <label class="contents">
            <input
              type="radio"
              name={`${id}-pick`}
              class="absolute inset-0 m-0 size-full cursor-pointer appearance-none opacity-0"
              value={candidate.candidateId}
              checked={selected === candidate.candidateId}
              onchange={() => (chosen = candidate.candidateId)}
            />
            <span class="tile-frame">
              <Thumb src={candidateURL(candidate.candidateId)} size="fill" />
              <span class="mark" aria-hidden="true">
                <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="square"
                  ><path d="M4 12.5l5 5L20 7" /></svg
                >
              </span>
            </span>
            <span class="text-sm leading-snug [text-wrap:pretty]">
              <span class="block font-semibold">{sourceName(source, candidate)}</span>
              <span class="block opacity-80">{candidate.fallback ? album : size(candidate)}</span>
              {#if candidate.credit !== null && !(candidate.inUse && creditLink !== null)}
                <span class="block">{candidate.credit}</span>
              {/if}
              {#if candidate.inUse}
                <span class="flex items-center gap-1 font-semibold text-ink-success">
                  <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="square" aria-hidden="true"
                    ><path d="M4 12.5l5 5L20 7" /></svg
                  >{PICKER.inUse}
                </span>
              {/if}
            </span>
            </label>
            <!-- The credit link sits outside the radio's label, above the radio that covers the tile. -->
            {#if candidate.credit !== null && candidate.inUse && creditLink !== null}
              <a class="relative link -mt-1 self-start text-sm leading-snug" href={creditLink} target="_blank" rel="noopener noreferrer"
                >{candidate.credit}<span class="sr-only"> {OPENS_IN_NEW_TAB}</span></a
              >
            {/if}
          </div>
        {/each}
      </div>
    </fieldset>
  {/if}
  <!-- Mounted from the start, so each change of the sources still out is announced. -->
  <div class="max-w-xs" role="status">
    {#if pending.length > 0}
      {PICKER.searchingLead}{stillOut}
      <progress class="progress progress-primary mt-1 block h-1" aria-hidden="true"></progress>
    {/if}
  </div>
  <fieldset class="fieldset p-0 text-sm">
    <legend class="fieldset-legend pt-0">{PICKER.upload}</legend>
    <!-- The browser's own file control reads "Choose File" in its own words; a dubplate button opens it instead. -->
    <input bind:this={fileInput} type="file" accept=".jpg,.jpeg,.png,.webp" class="hidden" onchange={uploadOwn} />
    <button
      bind:this={chooseButton}
      type="button"
      class="btn w-fit"
      aria-describedby={`${id}-hint${error ? ` ${id}-error` : ''}`}
      aria-disabled={busy ? 'true' : undefined}
      onclick={() => {
        if (!busy) fileInput?.click();
      }}
    >{PICKER.chooseImage}</button>
    <p id={`${id}-hint`} class="text-sm whitespace-normal opacity-80">{PICKER.uploadHint}</p>
  </fieldset>
  {#if error}
    <p id={`${id}-error`} class="font-semibold text-ink-error" role="alert">{error}</p>
  {/if}
  <div class="flex flex-wrap gap-2 pt-1">
    {#if nothing}
      <button type="button" class="btn btn-ghost -ml-3 px-2.5" onclick={keep}>{PICKER.keepAlbum}</button>
    {:else}
      <button type="button" class="btn btn-primary" aria-disabled={busy} onclick={use}>
        {photo ? PICKER.usePhoto : PICKER.useCover}
      </button>
      <button type="button" class="btn btn-ghost" aria-disabled={busy} onclick={keep}>
        {photo ? PICKER.keepPhoto : PICKER.keepCover}
      </button>
    {/if}
  </div>
</div>

<style>
  /* The radio covers the whole tile, so the tile is one tap target; the credit link sits above it. */
  .tile {
    position: relative;
    display: grid;
    gap: 0.4rem;
    align-content: start;
    cursor: pointer;
  }
  /* A picture to choose keeps its printed frame, which turns primary with its shadow and gains a check when chosen. The frame is the Thumb's, so the tile reaches it through `:global`. */
  .tile-frame {
    position: relative;
    display: block;
  }
  .tile:has(input:checked) .tile-frame :global(.thumb) {
    border-color: var(--ink-primary);
    box-shadow: 3px 3px 0 0 var(--ink-primary);
  }
  /* The check hangs from the frame's outer edge, one border width in from the corner. */
  .mark {
    position: absolute;
    top: calc(-0.5rem + var(--border));
    right: calc(-0.5rem + var(--border));
    display: none;
    place-items: center;
    width: 1.5rem;
    height: 1.5rem;
    border-radius: 50%;
    background-color: var(--color-primary);
    color: var(--color-primary-content);
  }
  .tile:has(input:checked) .mark {
    display: grid;
  }
  .tile:has(input:focus-visible) .tile-frame {
    outline: 2px solid var(--ink-primary);
    outline-offset: 4px;
  }
  @media (hover: hover) {
    /* The hover tint lies over the picture alone: a backdrop filter on a layer inside the Thumb's border. */
    .tile-frame::after {
      content: '';
      position: absolute;
      inset: var(--border);
      pointer-events: none;
    }
    .tile:not(:has(:checked)):hover .tile-frame::after {
      backdrop-filter: brightness(1.06);
    }
  }
</style>
