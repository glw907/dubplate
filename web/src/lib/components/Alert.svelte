<!--
@component
A DaisyUI alert in a feedback line's tone: the one place a `Tone` from
`#lib/feedback.ts` becomes an alert class. A status takes no modifier.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { Tone } from '#lib/feedback.js';

  interface Props {
    tone: Tone;
    id?: string;
    children: Snippet;
  }

  let { tone, id, children }: Props = $props();
</script>

<div {id} class={['alert', tone === 'warning' && 'alert-warning', tone === 'error' && 'alert-error']}>
  {@render children()}
</div>
