<!--
@component
The shared album's or song's cover as a sleeve with the record peeking
out of its right side (the identity spec's "Albums"), its jacket
printed with the paper grain ("Depth and surface"). A share with no
cover, or one whose cover fails to load, gets the plain die-cut sleeve
a test pressing ships in: base-300, with the record fully inside and
its cream label showing through the centered hole. The label stays
blank: the identity spec writes the title on it in Permanent Marker,
a face the bundle does not ship yet. The die-cut hole replaces
the peek as the sign a record is inside. The sleeve is decoration
beside the page's own heading, so it is hidden from assistive
technology.
-->
<script lang="ts">
  import Mark from '#lib/components/Mark.svelte';

  interface Props {
    /** The cover's address. */
    src: string;
  }

  let { src }: Props = $props();

  // Set when the cover answers anything but a picture: the share has
  // none, or the route refused it.
  let missing = $state(false);
</script>

<div class={['sleeve', missing && 'blank']} aria-hidden="true">
  {#if !missing}<div class="record"><Mark size={64} class="size-full" /></div>{/if}
  <div class="jacket">
    {#if missing}
      <div class="hole"></div>
    {:else}
      <img {src} alt="" onerror={() => (missing = true)} />
    {/if}
  </div>
</div>

<style>
  .sleeve {
    --side: 11rem;
    --peek: 2.75rem;
    position: relative;
    width: calc(var(--side) + var(--peek));
    height: var(--side);
  }
  .blank {
    width: var(--side);
  }
  .record {
    position: absolute;
    top: 6%;
    left: calc(var(--side) * 0.06 + var(--peek));
    width: calc(var(--side) * 0.88);
    height: calc(var(--side) * 0.88);
  }
  .jacket {
    position: absolute;
    inset: 0 auto auto 0;
    width: var(--side);
    height: var(--side);
    overflow: hidden;
    border: 2px solid var(--color-base-content);
    border-radius: 2px;
    box-shadow: 3px 3px 0 0 color-mix(in oklab, var(--shadow-color) var(--shadow-strength-card), transparent);
    background-color: var(--color-base-100);
  }
  /* The paper grain: fractal noise in mid-gray at about 20 percent, the same on a black or a white cover. */
  .jacket::after {
    content: '';
    position: absolute;
    inset: 0;
    pointer-events: none;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='g'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.9' numOctaves='2' stitchTiles='stitch'/%3E%3CfeColorMatrix values='0 0 0 0 .5 0 0 0 0 .5 0 0 0 0 .5 0 0 0 .2 0'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23g)'/%3E%3C/svg%3E");
  }
  .jacket img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .blank .jacket {
    display: grid;
    place-items: center;
    background-color: var(--color-base-300);
  }
  /*
   * The die-cut hole, through which the record inside shows: its cream
   * label with the spindle hole, ringed by the vinyl, in the neutral ink
   * the upload sleeve draws its record in.
   */
  .hole {
    width: 46%;
    aspect-ratio: 1;
    border-radius: 50%;
    background: radial-gradient(
      circle,
      var(--color-neutral) 0 4%,
      var(--color-neutral-content) 4.5% 62%,
      var(--color-neutral) 63%
    );
    box-shadow: inset 0 0 0 2px var(--color-base-content);
  }
</style>
