<!--
@component
A period photo printed as the visual identity spec asks: a warm
black-and-white silver print on a film edge, the black carrier that
prints the subject above the photo and the credit below it in the film
mono. The image's `alt` is empty, since the film edge is its text
alternative. The print is a CSS filter at render time, so the shipped
file stays as its license found it.
-->
<script lang="ts">
  import type { Photo } from './index.js';

  let { photo }: { photo: Photo } = $props();
</script>

<div class="film">
  <p class="film-ink mono-film pb-2">{photo.subject}</p>
  <img class="silver block h-auto w-full" src={photo.src} width={photo.width} height={photo.height} alt="" />
  <p class="film-ink mono-film pt-2">{photo.credit}</p>
</div>

<style>
  /* The carrier takes the darkest neutral the themes declare; the identity spec's vinyl black has no token yet. */
  .film {
    background-color: var(--color-neutral);
    padding: 1.25rem 0.75rem;
  }

  .film-ink {
    color: color-mix(in oklab, var(--color-secondary) 85%, var(--color-neutral));
    overflow-wrap: anywhere;
  }

  .silver {
    filter: grayscale(1) sepia(0.28) contrast(1.08) brightness(0.96);
  }
</style>
