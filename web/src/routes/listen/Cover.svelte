<!--
@component
The shared album's or song's cover as a sleeve with the record peeking
out of its right side (the identity spec's "Albums"). A share with no
cover, or one whose cover fails to load, gets the no-cover sleeve: the
stone square with the record's label showing through its hole. The
sleeve is decoration beside the page's own heading, so it is hidden
from assistive technology.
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
  <div class="record"><Mark size={64} class="size-full" /></div>
  <div class="jacket">
    {#if !missing}<img {src} alt="" onerror={() => (missing = true)} />{/if}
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
    box-shadow: inset 0 0 0 0.9rem var(--color-neutral-content);
  }
</style>
