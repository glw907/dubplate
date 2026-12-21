<!--
@component
The lockup: the mark beside the "dubplate" wordmark, at the head of a
page that has no signed-in header (the login and share pages). It goes
in `PageShell`'s `before` snippet, ahead of the page's heading. The
wordmark is the product's name, never the served site name, which the
login page sets as its heading.
-->
<script lang="ts">
  import Mark from './Mark.svelte';
</script>

<div class="flex items-center gap-2">
  <Mark size={32} />
  <span class="display text-3xl">dubplate</span>
</div>
