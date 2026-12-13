<!--
@component
An upload row's 56 px sleeve with its record (the identity spec's
"Albums appear as a sleeve with the record peeking out"). `stage` sets
how far out the record sits: all the way while bytes upload (0), a third
in at the check (1), two thirds in at the lookup (2), and home once the
album is in (3). It slides in 300 ms; under reduced motion the page's
global rule (`daisyui-overrides.css`) cuts the slide to nothing. With no picture, the jacket is the no-cover sleeve: the stone
square with the record's label showing through its hole.
-->
<script lang="ts">
  import Mark from '#lib/components/Mark.svelte';

  interface Props {
    /** The cover as a URL the page's policy admits, or null for the no-cover sleeve. */
    art: string | null;
    /** How far home the record sits, from 0 (out) to 3 (home). */
    stage: 0 | 1 | 2 | 3;
  }

  let { art, stage }: Props = $props();
</script>

<div class={['sleeve', `stage-${stage}`, art === null && 'blank']} aria-hidden="true">
  <div class="record"><Mark size={49} class="size-full" /></div>
  <div class="jacket">
    {#if art !== null}<img src={art} alt="" />{/if}
  </div>
</div>

<style>
  .sleeve {
    --side: 3.5rem;
    --peek: 1.35rem;
    position: relative;
    flex: none;
    width: calc(var(--side) + var(--peek));
    height: var(--side);
  }
  .record {
    position: absolute;
    top: 6%;
    width: calc(var(--side) * 0.88);
    height: calc(var(--side) * 0.88);
    left: calc(var(--side) * 0.06 + var(--peek) * var(--out, 1));
    transition: left 300ms cubic-bezier(0.2, 0.7, 0.2, 1);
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
    border: 2px solid var(--color-base-content);
    border-radius: 2px;
    box-shadow: 3px 3px 0 0 color-mix(in oklab, var(--shadow-color) var(--shadow-strength-card), transparent);
    background-color: var(--color-base-100);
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
  .blank .jacket::after {
    content: '';
    width: 40%;
    aspect-ratio: 1;
    border-radius: 50%;
    background-color: var(--color-neutral);
    box-shadow: inset 0 0 0 0.3rem var(--color-neutral-content);
  }
</style>
