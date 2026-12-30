<!--
@component
A record sleeve with its record (the identity spec's "Albums appear as
a sleeve with the record peeking out"), 56 px in a row and 11 rem on the
share page. A small row's is 44 px, with its record put away. With no picture it is the blank sleeve on the stone color,
in one of two die-cut faces. `ring` keeps the record peeking out and
prints its label through the jacket, at thumbnail size. `label` cuts a
hole the record's label shows through and keeps the record inside, so
the sleeve is only as wide as its jacket. The sleeve is decoration
beside the text that names the album, so it is hidden from assistive
technology.
-->
<script lang="ts">
  import Mark from '#lib/components/Mark.svelte';

  interface Props {
    /** `xs` is a small row's sleeve, `sm` a row's, `lg` the share page's cover. */
    size: 'xs' | 'sm' | 'lg';
    /** The cover as a URL the page's policy admits, or null for the blank sleeve. */
    art: string | null;
    /**
     * How far home the record sits, from 0 (out) to 3 (home), which it
     * reaches by the identity's one slide. Absent, the record stays out.
     */
    stage?: 0 | 1 | 2 | 3;
    /** The blank sleeve's die-cut face. */
    face?: 'ring' | 'label';
    /** Prints the paper grain on the jacket (the identity spec's "Depth and surface"). */
    grain?: boolean;
    /** Called when the picture fails to load. */
    onerror?: () => void;
  }

  let { size, art, stage, face = 'ring', grain = false, onerror }: Props = $props();

  const blank = $derived(art === null);
</script>

<div
  class={[
    'sleeve',
    stage !== undefined && `stage-${stage}`,
    blank && 'blank',
    `sleeve-${size}`,
    `face-${face}`,
    grain && 'grain'
  ]}
  aria-hidden="true"
>
  {#if !(blank && face === 'label')}
    <div class="record slide-home"><Mark size={size === 'lg' ? 64 : 49} class="size-full" /></div>
  {/if}
  <div class="jacket printed">
    {#if art !== null}
      <img src={art} alt="" {onerror} />
    {:else if face === 'label'}
      <div class="hole"></div>
    {/if}
  </div>
</div>

<style>
  .sleeve {
    position: relative;
    width: calc(var(--side) + var(--peek));
    height: var(--side);
  }
  .sleeve-xs {
    --side: 2.75rem;
    --peek: 0rem;
    flex: none;
  }
  .sleeve-sm {
    --side: 3.5rem;
    --peek: 1.35rem;
    flex: none;
  }
  .sleeve-lg {
    --side: 11rem;
    --peek: 2.75rem;
  }
  .blank.face-label {
    width: var(--side);
  }
  .record {
    position: absolute;
    top: 6%;
    width: calc(var(--side) * 0.88);
    height: calc(var(--side) * 0.88);
    left: calc(var(--side) * 0.06 + var(--peek) * var(--out, 1));
  }
  .stage-0 {
    --out: 1;
  }
  .stage-1 {
    --out: 0.66;
  }
  .stage-2 {
    --out: 0.36;
  }
  .stage-3 {
    --out: 0;
  }
  .jacket {
    position: absolute;
    inset: 0 auto auto 0;
    width: var(--side);
    height: var(--side);
    overflow: hidden;
    border-color: var(--color-base-content);
    border-radius: 2px;
    background-color: var(--color-base-100);
  }
  /* The paper grain: fractal noise in mid-gray at about 20 percent, the same on a black or a white cover. */
  .grain .jacket::before {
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
  .blank.face-ring .jacket::after {
    content: '';
    width: 40%;
    aspect-ratio: 1;
    border-radius: 50%;
    background-color: var(--color-neutral);
    box-shadow: inset 0 0 0 0.3rem var(--color-neutral-content);
  }
  /*
   * The die-cut hole, through which the record inside shows: its cream
   * label with the spindle hole, ringed by the vinyl, in the neutral ink
   * the record is drawn in.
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
