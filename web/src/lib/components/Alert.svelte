<!--
@component
A DaisyUI alert in a feedback line's tone: the one place a `Tone` from
`#lib/feedback.ts` becomes an alert class. Every tone is a tinted panel
(`alert-soft`) bordered in the tone's ink, since solid red is reserved
for the primary action; a status takes no color modifier.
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

<div {id} class={['alert alert-soft', tone === 'warning' && 'alert-warning', tone === 'error' && 'alert-error']}>
  {@render children()}
</div>
