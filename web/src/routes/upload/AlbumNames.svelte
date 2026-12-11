<!--
@component
The names an album sent to Unlisted music, or as separate tracks,
goes in under: the unlisted form (artist, album, year) or "Name each
track" (an artist and a title a track). Both fill from the files
before the member sees them, and the member corrects them. A field's
error shows under it and joins its description. `label`, when
given, names the album the form belongs to on a list of several.
-->
<script lang="ts">
  import { NAMES, SOURCE } from '#lib/copy/upload.js';
  import type { FieldErrors } from '#lib/upload/manifest.js';
  import type { PickedAlbum } from '#lib/upload/picked.svelte.js';

  interface Props {
    album: PickedAlbum;
    errors: FieldErrors;
    label?: string;
  }

  let { album, errors, label = '' }: Props = $props();

  const id = (field: string): string => `${album.id}-${field}`;
</script>

<!-- One labelled field, keyed by `key` for its id and its error line, which sits outside the label so it is never part of the name. -->
{#snippet field(key: string, text: string, value: string, set: (v: string) => void, opts: { hideLabel?: boolean; optional?: boolean; numeric?: boolean } = {})}
  <div class="flex flex-col gap-1">
    <label for={id(key)} class={['font-semibold', opts.hideLabel && 'sm:sr-only']}>
      {text}{#if opts.optional}{' '}<span class="opacity-80">{SOURCE.optional}</span>{/if}
    </label>
    <input
      id={id(key)}
      class="input w-full"
      inputmode={opts.numeric ? 'numeric' : undefined}
      {value}
      oninput={(e) => set(e.currentTarget.value)}
      autocomplete="off"
      aria-invalid={errors[key] ? 'true' : undefined}
      aria-describedby={errors[key] ? id(`${key}-error`) : undefined}
    />
    {#if errors[key]}
      <p id={id(`${key}-error`)} class="text-sm font-semibold whitespace-normal text-ink-error">{errors[key]}</p>
    {/if}
  </div>
{/snippet}

{#if album.kind === 'unlisted'}
  <fieldset class="fieldset min-w-0 gap-2 p-0 text-sm">
    <legend class="fieldset-legend">{NAMES.unlistedHeading}{#if label}<span class="sr-only">: {label}</span>{/if}</legend>
    <p class="text-sm whitespace-normal opacity-80">{NAMES.unlistedWhat}</p>
    <div class="grid gap-3 sm:grid-cols-[1fr_1.5fr_6rem]">
      {@render field('artist', NAMES.artist, album.artist, (v) => (album.artist = v))}
      {@render field('album', NAMES.album, album.album, (v) => (album.album = v))}
      {@render field('year', NAMES.year, album.year, (v) => (album.year = v), { optional: true, numeric: true })}
    </div>
  </fieldset>
{:else if album.kind === 'tracks'}
  <fieldset class="fieldset min-w-0 gap-2 p-0 text-sm">
    <legend class="fieldset-legend">{NAMES.tracksHeading}{#if label}<span class="sr-only">: {label}</span>{/if}</legend>
    <p class="text-sm whitespace-normal opacity-80">{NAMES.tracksWhat}</p>
    {#each album.tracks as track, n (track.path)}
      <fieldset class="grid min-w-0 gap-2 sm:grid-cols-[2.5rem_1fr_1fr] sm:items-start">
        <legend class="sr-only">{NAMES.track} {n + 1}</legend>
        <span class="mono-data sm:pt-3" aria-hidden="true">{String(n + 1).padStart(2, '0')}</span>
        {@render field(`artist-${n}`, NAMES.artist, track.artist, (v) => (track.artist = v), { hideLabel: n > 0 })}
        {@render field(`title-${n}`, NAMES.title, track.title, (v) => (track.title = v), { hideLabel: n > 0 })}
      </fieldset>
    {/each}
  </fieldset>
{/if}
