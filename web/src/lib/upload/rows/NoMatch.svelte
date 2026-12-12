<!--
@component
The detail panel of an album MusicBrainz didn't find (`pushed_back`):
the line on what MusicBrainz is, "Add as unlisted music", which opens
the names form in the panel, and "It's a published album", which
unfolds the other fixes. The form fills from the names the server read
from the files and posts `route_unlisted`; a refused name shows its
line under its field, and the field joins it to its description.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import type { Failure } from '#lib/api/request.js';
  import { API_DETAILS } from '#lib/copy/deck.js';
  import ExternalLink from '#lib/setup/ExternalLink.svelte';
  import { NAMES, NO_MATCH, SOURCE, WAITING } from '#lib/copy/upload.js';
  import { failureText } from '#lib/feedback.js';
  import { announce } from '#lib/announcer.svelte.js';
  import type { Upload } from '../store.svelte.js';
  import { uploads } from '../store.svelte.js';

  interface Props {
    row: Upload;
    /** The id of the row's names, which describes each action. */
    nameId: string;
    /** Looks the album up again. */
    onretry: (row: Upload) => void;
    /** Ends the row's upload. */
    oncancel: (row: Upload) => void;
    /** Ends the row's upload so the member can send it again with fixed names. */
    onfixnames: (row: Upload) => void;
    /** Moves focus to the row once its panel ends. */
    onsettled: (row: Upload) => void;
  }

  let { row, nameId, onretry, oncancel, onfixnames, onsettled }: Props = $props();

  /** Where to send a member who adds the album to MusicBrainz. */
  const MUSICBRAINZ_ADD = 'https://musicbrainz.org/release/add';

  const id = $derived(`upload-${row.submissionId}`);
  let mode = $state<'choices' | 'form'>('choices');
  let published = $state(false);
  let artist = $state('');
  let album = $state('');
  let year = $state('');
  let errors = $state<Record<string, string>>({});

  const YEAR = /^\d{4}$/;

  async function openForm(): Promise<void> {
    artist = row.artist;
    album = row.album;
    year = '';
    errors = {};
    mode = 'form';
    await tick();
    document.getElementById(`${id}-form-head`)?.focus();
  }

  async function back(): Promise<void> {
    mode = 'choices';
    await tick();
    document.getElementById(`${id}-add`)?.focus();
  }

  /** The field a refusal's detail is about, or null for one no field explains. */
  function fieldOf(detail: string): string | null {
    if (detail.endsWith('_entered_artist')) return 'artist';
    if (detail.endsWith('_entered_album')) return 'album';
    if (detail === 'entered_year') return 'year';
    return null;
  }

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (row.acting) return;
    const found: Record<string, string> = {};
    if (artist.trim() === '') found.artist = API_DETAILS.blank_entered_artist;
    if (album.trim() === '') found.album = API_DETAILS.blank_entered_album;
    const y = year.trim();
    if (y !== '' && (!YEAR.test(y) || Number(y) < 1000)) found.year = API_DETAILS.entered_year;
    errors = found;
    if (Object.keys(found).length > 0) {
      await focusFirstError();
      return;
    }
    const failure: Failure | null = await uploads.routeUnlisted(row, {
      enteredArtist: artist,
      enteredAlbum: album,
      ...(y !== '' && { enteredYear: Number(y) })
    });
    if (failure === null) {
      onsettled(row);
      return;
    }
    const field = failure.kind === 'refused' ? fieldOf(failure.detail) : null;
    if (field !== null) {
      // The field's own line says it; the row's line would repeat it.
      row.error = '';
      errors = { [field]: failureText(failure) };
      await focusFirstError();
    } else {
      announce(failureText(failure), 'assertive');
    }
  }

  async function focusFirstError(): Promise<void> {
    await tick();
    const first = ['artist', 'album', 'year'].find((k) => errors[k]);
    if (first) document.getElementById(`${id}-${first}`)?.focus();
  }
</script>

{#snippet field(key: 'artist' | 'album' | 'year', text: string, value: string, set: (v: string) => void, narrow = false)}
  <div class="flex flex-col gap-1">
    <label for={`${id}-${key}`} class="font-semibold">
      {text}{#if key === 'year'}{' '}<span class="opacity-80">{SOURCE.optional}</span>{/if}
    </label>
    <input
      id={`${id}-${key}`}
      class={['input', narrow ? 'w-32' : 'w-full']}
      inputmode={key === 'year' ? 'numeric' : undefined}
      autocomplete="off"
      {value}
      oninput={(e) => set(e.currentTarget.value)}
      aria-invalid={errors[key] ? 'true' : undefined}
      aria-describedby={errors[key] ? `${id}-${key}-error` : undefined}
    />
    {#if errors[key]}
      <p id={`${id}-${key}-error`} class="text-sm font-semibold whitespace-normal text-ink-error">{errors[key]}</p>
    {/if}
  </div>
{/snippet}

{#if mode === 'form'}
  <form class="flow [--flow-space:.5rem]" novalidate onsubmit={(e) => void submit(e)}>
    <h3 id={`${id}-form-head`} tabindex="-1" class="text-base font-semibold [text-wrap:balance]">{NO_MATCH.formHead}</h3>
    <p>{NO_MATCH.formWhat}</p>
    <fieldset class="fieldset gap-3 p-0 text-sm">
      <legend class="sr-only">{NO_MATCH.formHead}</legend>
      {@render field('artist', NAMES.artist, artist, (v) => (artist = v))}
      {@render field('album', NAMES.album, album, (v) => (album = v))}
      {@render field('year', NAMES.year, year, (v) => (year = v), true)}
      <p class="text-sm whitespace-normal opacity-80">{NO_MATCH.formFilled}</p>
    </fieldset>
    <div class="flex flex-wrap gap-2 pt-1">
      <button type="submit" class="btn btn-primary" aria-describedby={nameId} aria-disabled={row.acting}>{NO_MATCH.addUnlisted}</button>
      <button type="button" class="btn btn-ghost" aria-describedby={nameId} onclick={() => void back()}>{NO_MATCH.back}</button>
    </div>
  </form>
{:else}
  <p>{NO_MATCH.more}</p>
  <div class="flex flex-wrap gap-2 pt-1">
    <button id={`${id}-add`} type="button" class="btn btn-primary" aria-describedby={nameId} onclick={() => void openForm()}>
      {NO_MATCH.addUnlisted}
    </button>
    <button
      type="button"
      class="btn btn-ghost"
      aria-describedby={nameId}
      aria-expanded={published}
      aria-controls={`${id}-published`}
      onclick={() => (published = !published)}
    >
      {NO_MATCH.otherWays}
      <svg class={['caret', published && 'open']} viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="square" aria-hidden="true">
        <path d="M6 9l6 6 6-6" />
      </svg>
    </button>
  </div>
  <div id={`${id}-published`} class="flow border-t border-base-300 pt-3 [--flow-space:.5rem]" hidden={!published}>
    <p>{NO_MATCH.publishedMore}</p>
    <div class="flex flex-wrap gap-2 pt-1">
      <button type="button" class="btn" aria-describedby={nameId} aria-disabled={row.acting} onclick={() => onfixnames(row)}>{NO_MATCH.fixNames}</button>
      <button type="button" class="btn" aria-describedby={nameId} aria-disabled={row.acting} onclick={() => onretry(row)}>{WAITING.lookAgain}</button>
      <ExternalLink class="btn btn-ghost" href={MUSICBRAINZ_ADD}>{NO_MATCH.addToMusicBrainz}</ExternalLink>
      <button type="button" class="btn btn-ghost" aria-describedby={nameId} aria-disabled={row.acting} onclick={() => oncancel(row)}>
        {WAITING.cancelUpload}
      </button>
    </div>
  </div>
{/if}

<style>
  .caret.open {
    transform: rotate(180deg);
  }
</style>
