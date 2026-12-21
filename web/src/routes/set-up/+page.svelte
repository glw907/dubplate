<!--
@component
The setup pages' one static route, which reads its source from the
`service` query value and renders `SetupPage` for it inside the shell. A
value that names no source with a setup page shows the shell's not-found
state, though the document answered 200, and reads nothing from the
server. The page is keyed on the service, so a client navigation from
one service's page to another's starts a fresh page with nothing typed
carried across.
-->
<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import BackLink from '#lib/components/BackLink.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import { TITLES } from '#lib/copy/deck.js';
  import { SETUP_BACK, SETUP_BACK_NAV } from '#lib/copy/setup.js';
  import SetupPage from '#lib/setup/SetupPage.svelte';
  import { SERVICES, isService } from '#lib/setup/services.js';
  import { createSetup } from '#lib/setup/setup.svelte.js';

  const service = $derived(page.url.searchParams.get('service') ?? '');

  // A fresh controller for each service; the key below remounts the
  // shell with it, so the shell's mount reads it.
  const current = $derived(isService(service) ? { service, setup: createSetup(service) } : null);

  // An unlisted service reads as a non-admin's refusal, so the shell
  // shows its not-found state with no request to the server.
  const unlisted = { status: 'refused', unreachableMessage: '', load: async () => {} } as const;
</script>

{#snippet back()}
  <BackLink href={resolve('covers-and-photos')} label={SETUP_BACK_NAV} text={SETUP_BACK} />
{/snippet}

{#key service}
  <PageShell title={current === null ? TITLES.notFound : SERVICES[current.service].title} list={current?.setup ?? unlisted} before={back}>
    {#if current !== null}
      <SetupPage service={current.service} setup={current.setup} />
    {/if}
  </PageShell>
{/key}
