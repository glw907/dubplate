<!--
@component
The setup page's shell: one static route for every source that needs an
account, which reads its source from the `service` query value. A value
that names no source with a setup page shows the not-found state, though
the document answered 200. The server's admin gate covers a document
load only: the client router can render this page with no request to
the server (a link inside the app, or Back after signing out), so the
page that fills this shell must treat its API's refusals as `AdminPage`
does for members.
-->
<script lang="ts">
  import { page } from '$app/state';
  import SiteHeader from '#lib/components/SiteHeader.svelte';
  import { NOT_FOUND_BODY, TITLES } from '#lib/copy/deck.js';
  import { SETUP_TITLES } from '#lib/copy/setup.js';
  import { documentTitle } from '#lib/copy/title.js';

  const service = $derived(page.url.searchParams.get('service') ?? '');
  const serviceTitle = $derived(Object.hasOwn(SETUP_TITLES, service) ? SETUP_TITLES[service as keyof typeof SETUP_TITLES] : null);
  const setupHeading = $derived(serviceTitle ?? TITLES.notFound);
</script>

<svelte:head>
  <title>{documentTitle(setupHeading)}</title>
</svelte:head>

<SiteHeader />

<main id="main" tabindex="-1" class="content-measure flow py-8">
  <h1 class="display page-title text-4xl">{setupHeading}</h1>
  {#if serviceTitle === null}<p>{NOT_FOUND_BODY}</p>{/if}
</main>
