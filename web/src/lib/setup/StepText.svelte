<!--
@component
One setup step's text, read from the copy module's marks into bold,
italic, and link runs, each rendered as text. A `[link]` run needs
`href`; a step whose text marks a link and passes none renders the
run as plain text rather than a link to nowhere.
-->
<script lang="ts">
  import ExternalLink from '#lib/components/ExternalLink.svelte';
  import { runs } from './marks.js';

  interface Props {
    text: string;
    href?: string;
  }

  let { text, href }: Props = $props();

  const parts = $derived(runs(text));
</script>

{#each parts as run, i (i)}{#if run.kind === 'bold'}<b>{run.text}</b>{:else if run.kind === 'italic'}<i
      >{run.text}</i
    >{:else if run.kind === 'link' && href}<ExternalLink {href}>{run.text}</ExternalLink>{:else}{run.text}{/if}{/each}
