<!--
@component
The upload page's shell, the signed-in member's landing page: the head
title, the signed-in header, and `main` (the root layout's skip-link
target) with the page's one `h1`. The server serves the document only
behind the member gate, which answers a visitor with no session by
sending them to the sign-in page, so the shell reads nothing to decide
who is signed in.
-->
<script lang="ts">
  import SiteHeader from '#lib/components/SiteHeader.svelte';
  import { documentTitle } from '#lib/copy/title.js';
  import { UPLOAD_TITLE } from '#lib/copy/upload.js';
</script>

<svelte:head>
  <title>{documentTitle(UPLOAD_TITLE)}</title>
</svelte:head>

<SiteHeader />

<main id="main" tabindex="-1" class="content-measure flow py-8">
  <h1 class="display page-title text-4xl">{UPLOAD_TITLE}</h1>
</main>
