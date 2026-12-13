<!--
@component
A printed square for an artist's photo in a row's pictures panel: the
identity's printed object rule at the 2px thumbnail radius. With no
picture it is the blank square with the record's label showing through,
the no-cover sleeve's face at thumbnail size, hidden from assistive
technology since the line beside it says the photo is missing.
-->
<script lang="ts">
  interface Props {
    /** The picture's URL, or null for the blank square. */
    src: string | null;
    /** The image's text alternative; empty where the line beside it names the artist. */
    alt?: string;
    /** The square's side: 40 px in a row's line, 36 px in a compilation's strip. */
    size?: 'md' | 'sm';
  }

  let { src, alt = '', size = 'md' }: Props = $props();
</script>

{#if src !== null}
  <img class={['thumb', size === 'sm' ? 'size-9' : 'size-10']} {src} {alt} title={alt || undefined} />
{:else}
  <span class={['thumb blank', size === 'sm' ? 'size-9' : 'size-10']} aria-hidden="true"></span>
{/if}

<style>
  .thumb {
    flex: none;
    display: block;
    object-fit: cover;
    border: 2px solid var(--color-base-content);
    border-radius: 2px;
    box-shadow: 3px 3px 0 0 color-mix(in oklab, var(--shadow-color) var(--shadow-strength-card), transparent);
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
</style>
