<!--
@component
What a page shows in place of a list that holds nothing: one plain line
saying so and, when there is a first step to take, the control for it.
-->
<script lang="ts">
  import type { Snippet } from 'svelte';

  interface Props {
    /** The line that says nothing is here yet. */
    message: string;
    /** The first step, such as a link to the page that adds something. */
    action?: Snippet;
  }

  let { message, action }: Props = $props();
</script>

<div class="flow">
  <p class="wrap-anywhere">{message}</p>
  {#if action}
    <div>{@render action()}</div>
  {/if}
</div>
