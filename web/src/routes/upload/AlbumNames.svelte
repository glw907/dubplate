<!--
@component
The names an album sent to Unlisted music, or as separate tracks,
goes in under: the unlisted form (artist, album, year) or "Name each
track" (an artist and a title a track). Both fill from the files
before the member sees them, and the member corrects them. A field's
error replaces its hint and joins its description. `label`, when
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

{#snippet error(field: string)}
  {#if errors[field]}
    <span id={id(`${field}-error`)} class="text-sm font-semibold whitespace-normal text-ink-error">{errors[field]}</span>
  {/if}
{/snippet}

{#if album.kind === 'unlisted'}
  <fieldset class="fieldset min-w-0 gap-2 p-0 text-sm">
    <legend class="fieldset-legend">{NAMES.unlistedHeading}{#if label}<span class="sr-only">: {label}</span>{/if}</legend>
    <p class="text-sm whitespace-normal opacity-80">{NAMES.unlistedWhat}</p>
    <div class="grid gap-3 sm:grid-cols-[1fr_1.5fr_6rem]">
      <label class="flex flex-col gap-1" for={id('artist')}>
        <span class="font-semibold">{NAMES.artist}</span>
        <input
          id={id('artist')}
          class="input w-full"
          bind:value={album.artist}
          autocomplete="off"
          aria-invalid={errors.artist ? 'true' : undefined}
          aria-describedby={errors.artist ? id('artist-error') : undefined}
        />
        {@render error('artist')}
      </label>
      <label class="flex flex-col gap-1" for={id('album')}>
        <span class="font-semibold">{NAMES.album}</span>
        <input
          id={id('album')}
          class="input w-full"
          bind:value={album.album}
          autocomplete="off"
          aria-invalid={errors.album ? 'true' : undefined}
          aria-describedby={errors.album ? id('album-error') : undefined}
        />
        {@render error('album')}
      </label>
      <label class="flex flex-col gap-1" for={id('year')}>
        <span class="font-semibold">{NAMES.year} <span class="opacity-80">{SOURCE.optional}</span></span>
        <input
          id={id('year')}
          class="input w-full"
          inputmode="numeric"
          bind:value={album.year}
          autocomplete="off"
          aria-invalid={errors.year ? 'true' : undefined}
          aria-describedby={errors.year ? id('year-error') : undefined}
        />
        {@render error('year')}
      </label>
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
        <label class="flex flex-col gap-1" for={id(`artist-${n}`)}>
          <span class={['font-semibold', n > 0 && 'sm:sr-only']}>{NAMES.artist}</span>
          <input
            id={id(`artist-${n}`)}
            class="input w-full"
            bind:value={track.artist}
            autocomplete="off"
            aria-invalid={errors[`artist-${n}`] ? 'true' : undefined}
            aria-describedby={errors[`artist-${n}`] ? id(`artist-${n}-error`) : undefined}
          />
          {@render error(`artist-${n}`)}
        </label>
        <label class="flex flex-col gap-1" for={id(`title-${n}`)}>
          <span class={['font-semibold', n > 0 && 'sm:sr-only']}>{NAMES.title}</span>
          <input
            id={id(`title-${n}`)}
            class="input w-full"
            bind:value={track.title}
            autocomplete="off"
            aria-invalid={errors[`title-${n}`] ? 'true' : undefined}
            aria-describedby={errors[`title-${n}`] ? id(`title-${n}-error`) : undefined}
          />
          {@render error(`title-${n}`)}
        </label>
      </fieldset>
    {/each}
  </fieldset>
{/if}
