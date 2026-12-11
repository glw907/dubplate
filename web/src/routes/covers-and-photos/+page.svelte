<!--
@component
The "Covers and photos" admin page's shell: the head title, the
signed-in header, and `main` (the root layout's skip-link target) with
the page's one `h1`. The server serves the document only behind the
admin gate, which answers anyone else with the styled not-found
document, so the shell never meets a non-admin.
-->
<script lang="ts">
  import SiteHeader from '#lib/components/SiteHeader.svelte';
  import { COVERS_TITLE } from '#lib/copy/covers.js';
  import { documentTitle } from '#lib/copy/title.js';
</script>

<svelte:head>
  <title>{documentTitle(COVERS_TITLE)}</title>
</svelte:head>

<SiteHeader />

<main id="main" tabindex="-1" class="content-measure flow py-8">
  <h1 class="display page-title text-4xl">{COVERS_TITLE}</h1>
</main>
