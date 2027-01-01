<!--
@component
"Your albums": the albums the member added, the newest first, each with
the note music apps show beside it, written in the album's row
(`AlbumRow.svelte`). An admin gets a second tab, "All albums", which
lists every album they can see, names who added each, and narrows by a
search that follows their typing. The list and every write go through the
page's controller (`albums.svelte.ts`), and `PageShell` renders each
status but `ok`.
-->
<script lang="ts">
  import { onDestroy } from 'svelte';
  import Field from '#lib/components/Field.svelte';
  import Icon from '#lib/components/Icon.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import Tabs from '#lib/components/Tabs.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import AlbumList from './AlbumList.svelte';
  import { createAlbums, type View } from './albums.svelte.js';

  const TABS_ID = 'album-tab';
  const PANEL_ID = 'album-panel';
  const TABS: { key: View; label: string }[] = [
    { key: 'mine', label: MEMBER_STATE.al_tab_mine },
    { key: 'all', label: MEMBER_STATE.al_tab_all }
  ];

  const albums = createAlbums();
  onDestroy(albums.stop);

  let panel = $state<HTMLElement | null>(null);
  let field = $state<HTMLInputElement | null>(null);
  let heading = $state<HTMLElement | null>(null);

  // A first page that lands can take away the row or the control that
  // holds focus, which would leave the member nowhere on the page.
  let held = false;
  $effect.pre(() => {
    void albums.list.answers;
    held = panel?.contains(document.activeElement) ?? false;
  });
  $effect(() => {
    void albums.list.answers;
    if (held && document.activeElement === document.body) (field ?? heading)?.focus();
  });

  function search(event: SubmitEvent): void {
    event.preventDefault();
    void albums.find();
  }
</script>

<PageShell title={MEMBER_STATE.al_title} list={albums} bind:headingElement={heading}>
  <p>{MEMBER_STATE.al_lead}</p>

  {#if albums.admin}
    <Tabs tabs={TABS} selected={albums.view} open={albums.open} label={MEMBER_STATE.al_tabs_label} id={TABS_ID} panelId={PANEL_ID} />
    <div bind:this={panel} role="tabpanel" id={PANEL_ID} aria-labelledby={`${TABS_ID}-${albums.view}`} tabindex="0" class="flow">
      {#if albums.view === 'all'}
        <form role="search" onsubmit={search}>
          <Field id="album-find" label={MEMBER_STATE.al_find}>
            {#snippet control(describedBy)}
              <label class="input w-full sm:max-w-md">
                <span class="opacity-70"><Icon name="magnifying-glass" size={18} /></span>
                <input
                  bind:this={field}
                  id="album-find"
                  type="search"
                  aria-describedby={describedBy}
                  autocomplete="off"
                  value={albums.query}
                  oninput={(event) => albums.type(event.currentTarget.value)}
                />
              </label>
            {/snippet}
          </Field>
        </form>
      {/if}
      <!-- Keyed, so each list starts from its own rows, focus and all. -->
      {#key albums.view}<AlbumList {albums} fallbackId={PANEL_ID} />{/key}
    </div>
  {:else}
    <AlbumList {albums} fallbackId="main" />
  {/if}
</PageShell>
