<!--
@component
The setup pages' one static route, which reads its source from the
`service` query value and renders `SetupPage` for it. A value that names
no source with a setup page shows the not-found state, though the
document answered 200, and reads nothing from the server. The page is
keyed on the service, so a client navigation from one service's page to
another's starts a fresh page with nothing typed carried across.
-->
<script lang="ts">
  import { page } from '$app/state';
  import SiteHeader from '#lib/components/SiteHeader.svelte';
  import { NOT_FOUND_BODY, TITLES } from '#lib/copy/deck.js';
  import { documentTitle } from '#lib/copy/title.js';
  import SetupPage from '#lib/setup/SetupPage.svelte';
  import { SERVICES, isService } from '#lib/setup/services.js';

  const service = $derived(page.url.searchParams.get('service') ?? '');

  // The page's own heading for its status, which the head title carries.
  // It starts at the service's title so the first paint reads right; the
  // keyed page sets it again for its status.
  // svelte-ignore state_referenced_locally
  let setupHeading = $state<string>(isService(service) ? SERVICES[service].title : TITLES.notFound);
</script>

<svelte:head>
  <title>{documentTitle(isService(service) ? setupHeading : TITLES.notFound)}</title>
</svelte:head>

{#if isService(service)}
  {#key service}
    <SetupPage {service} bind:heading={setupHeading} />
  {/key}
{:else}
  <SiteHeader />

  <main id="main" tabindex="-1" class="content-measure flow py-8">
    <h1 class="display page-title text-4xl">{TITLES.notFound}</h1>
    <p>{NOT_FOUND_BODY}</p>
  </main>
{/if}
