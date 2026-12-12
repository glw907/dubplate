<!--
@component
A link that leaves dubplate: it opens in a new tab, which a sighted
reader learns from the arrow after its text and a screen-reader user
from the hidden note, so neither is surprised by the tab.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import { OPENS_IN_NEW_TAB } from '#lib/copy/deck.js';

  interface Props {
    href: string;
    class?: string;
    children: Snippet;
  }

  let { href, class: className = 'link', children }: Props = $props();
</script>

<a class={className} {href} target="_blank" rel="noopener"
  >{@render children()}<span class="sr-only">{` ${OPENS_IN_NEW_TAB}`}</span><svg
    class="ms-0.5 -mt-0.5 inline"
    viewBox="0 0 24 24"
    width="14"
    height="14"
    fill="none"
    stroke="currentColor"
    stroke-width="2.25"
    stroke-linecap="square"
    aria-hidden="true"><path d="M14 5h5v5M19 5l-8 8M17 14v5H5V7h5" /></svg
  ></a
>
