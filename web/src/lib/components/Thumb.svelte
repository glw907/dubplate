<!--
@component
A printed square for a picture: the identity's printed object rule at the
2px thumbnail radius. It is 56 px at the start of a dense list's row, 40 or
36 px in a row's pictures panel, or fills its cell in the picker's grid. With no picture it is the blank square with
the record's label showing through, the no-cover sleeve's face at
thumbnail size, hidden from assistive technology since the line beside it
says the picture is missing.

A list of pictures, such as a playlist's covers, shows its first four as a
two by two grid, or its first one whole when it holds fewer.
-->
<script lang="ts">
  interface Props {
    /** The picture's URL, a list of them, or null for the blank square; an empty list is blank too. */
    src: string | readonly string[] | null;
    /** The image's text alternative; empty where the line beside it names the artist. */
    alt?: string;
    /** The square's side: 56 px leading a list's row, 40 px in a row's line, 36 px in a compilation's strip, or the width of its cell. */
    size?: 'lg' | 'md' | 'sm' | 'fill';
  }

  let { src, alt = '', size = 'md' }: Props = $props();

  const side = $derived({ sm: 'size-9', md: 'size-10', lg: 'size-14', fill: 'w-full aspect-square' }[size]);
  const pictures = $derived(typeof src === 'string' ? [src] : (src ?? []));
</script>

{#if pictures.length >= 4}
  <span class={['thumb printed mosaic', side]}>
    <!-- Each `alt` holds the one name the square has, so only the first says it. -->
    {#each pictures.slice(0, 4) as picture, i}
      <img loading={size === 'lg' ? 'lazy' : undefined} src={picture} alt={i === 0 ? alt : ''} decoding="async" />
    {/each}
  </span>
{:else if pictures.length > 0}
  <!-- A list row's picture waits until it nears the screen. `loading` comes first, or setting `src` would start the fetch. -->
  <img loading={size === 'lg' ? 'lazy' : undefined} class={['thumb printed', side]} src={pictures[0]} {alt} title={alt || undefined} decoding="async" />
{:else}
  <span class={['thumb printed blank', side, size === 'lg' && 'large']} aria-hidden="true"></span>
{/if}

<style>
  .thumb {
    flex: none;
    display: block;
    object-fit: cover;
    border-color: var(--color-base-content);
    border-radius: 2px;
  }
  .thumb.mosaic {
    display: grid;
    grid-template: repeat(2, minmax(0, 1fr)) / repeat(2, minmax(0, 1fr));
    overflow: hidden;
    background-color: var(--color-base-300);
  }
  .thumb.mosaic > img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .blank {
    display: grid;
    place-items: center;
    background-color: var(--color-base-300);
  }
  .blank::after {
    content: '';
    width: 40%;
    aspect-ratio: 1;
    border-radius: 50%;
    background-color: var(--color-neutral);
    box-shadow: inset 0 0 0 0.2rem var(--color-neutral-content);
  }
  .large.blank::after {
    box-shadow: inset 0 0 0 0.3rem var(--color-neutral-content);
  }
</style>
