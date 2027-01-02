<!--
@component
The names an album sent to Unlisted music, or as separate tracks,
goes in under: the unlisted form (artist, album, year, kind) or "Name each
track" (an artist and a title a track). Both fill from the files
before the member sees them, and the member corrects them. A field's
error shows under it and joins its description. `label`, when
given, names the album the form belongs to on a list of several.
-->
<script lang="ts">
  import Field from '#lib/components/Field.svelte';
  import EnteredKindField from '#lib/upload/EnteredKindField.svelte';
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

<!-- One labelled field, keyed by `key` for its id and its error. -->
{#snippet field(key: string, text: string, value: string, set: (v: string) => void, opts: { hideLabel?: boolean; optional?: boolean; numeric?: boolean } = {})}
  <Field id={id(key)} label={text} marker={opts.optional ? SOURCE.optional : ''} hideLabel={opts.hideLabel} error={errors[key]}>
    {#snippet control(describedBy)}
      <input
        id={id(key)}
        class="input w-full"
        inputmode={opts.numeric ? 'numeric' : undefined}
        {value}
        oninput={(e) => set(e.currentTarget.value)}
        autocomplete="off"
        aria-invalid={errors[key] ? 'true' : undefined}
        aria-describedby={describedBy}
      />
    {/snippet}
  </Field>
{/snippet}

{#if album.kind === 'unlisted'}
  <fieldset class="fieldset min-w-0 gap-2 p-0 text-sm">
    <legend class="fieldset-legend">{NAMES.unlistedHeading}{#if label}<span class="sr-only">: {label}</span>{/if}</legend>
    <p class="text-sm whitespace-normal opacity-80">{NAMES.unlistedWhat}</p>
    <div class="grid gap-3 sm:grid-cols-2">
      {@render field('artist', NAMES.artist, album.artist, (v) => (album.artist = v))}
      {@render field('album', NAMES.album, album.album, (v) => (album.album = v))}
      {@render field('year', NAMES.year, album.year, (v) => (album.year = v), { optional: true, numeric: true })}
      <EnteredKindField id={id('kind')} kind={album.enteredKind} onpick={(kind) => (album.enteredKind = kind)} />
    </div>
  </fieldset>
{:else if album.kind === 'tracks'}
  <fieldset class="fieldset min-w-0 gap-2 p-0 text-sm">
    <legend class="fieldset-legend">{NAMES.tracksHeading}{#if label}<span class="sr-only">: {label}</span>{/if}</legend>
    <p class="text-sm whitespace-normal opacity-80">{NAMES.tracksWhat}</p>
    {#each album.tracks as track, n (track.path)}
      <fieldset class="grid min-w-0 gap-2 sm:grid-cols-[2.5rem_1fr_1fr] sm:items-end">
        <legend class="sr-only">{NAMES.track} {n + 1}</legend>
        <span class="mono-data sm:pb-3" aria-hidden="true">{String(n + 1).padStart(2, '0')}</span>
        {@render field(`artist-${n}`, NAMES.artist, track.artist, (v) => (track.artist = v), { hideLabel: n > 0 })}
        {@render field(`title-${n}`, NAMES.title, track.title, (v) => (track.title = v), { hideLabel: n > 0 })}
      </fieldset>
    {/each}
  </fieldset>
{/if}
