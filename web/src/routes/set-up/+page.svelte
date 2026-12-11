<!--
@component
The setup page's shell: one static route for every source that needs an
account, which reads its source from the `service` query value. A value
that names no source with a setup page shows the not-found state. The
server serves the document only behind the admin gate, so the shell
never meets a non-admin.
-->
<script lang="ts">
  import { page } from '$app/state';
  import SiteHeader from '#lib/components/SiteHeader.svelte';
  import { NOT_FOUND_BODY, TITLES } from '#lib/copy/deck.js';
  import { SETUP_SERVICES, setUpTitle } from '#lib/copy/setup.js';
  import { documentTitle } from '#lib/copy/title.js';

  const service = $derived(page.url.searchParams.get('service') ?? '');
  const serviceName = $derived(
    Object.hasOwn(SETUP_SERVICES, service) ? SETUP_SERVICES[service as keyof typeof SETUP_SERVICES] : null
  );
  const setupHeading = $derived(serviceName === null ? TITLES.notFound : setUpTitle(serviceName));
</script>

<svelte:head>
  <title>{documentTitle(setupHeading)}</title>
</svelte:head>

<SiteHeader />

<main id="main" tabindex="-1" class="content-measure flow py-8">
  <h1 class="display page-title text-4xl">{setupHeading}</h1>
  {#if serviceName === null}<p>{NOT_FOUND_BODY}</p>{/if}
</main>
