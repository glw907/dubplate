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
  import { onDestroy, tick } from 'svelte';
  import Field from '#lib/components/Field.svelte';
  import Icon from '#lib/components/Icon.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import AlbumList from './AlbumList.svelte';
  import { createAlbums } from './albums.svelte.js';
  import ViewTabs from './ViewTabs.svelte';

  const TABS_ID = 'album-tab';
  const PANEL_ID = 'album-panel';

  const albums = createAlbums();
  onDestroy(albums.stop);

  let field = $state<HTMLInputElement>();

  async function retry(): Promise<void> {
    await albums.find();
    await tick();
    // The control that asked left with the failure.
    if (document.activeElement === document.body) field?.focus();
  }

  function search(event: SubmitEvent): void {
    event.preventDefault();
    void albums.find();
  }
</script>

<PageShell title={MEMBER_STATE.al_title} list={albums}>
  <p>{MEMBER_STATE.al_lead}</p>

  {#if albums.admin}
    <ViewTabs view={albums.view} open={albums.open} id={TABS_ID} panelId={PANEL_ID} />
    <div role="tabpanel" id={PANEL_ID} aria-labelledby={`${TABS_ID}-${albums.view}`} tabindex="0" class="flow">
      {#if albums.view === 'all'}
        <form role="search" onsubmit={search}>
          <Field id="album-find" label={MEMBER_STATE.al_find}>
            {#snippet control(describedBy)}
              <span class="input w-full sm:max-w-md">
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
              </span>
            {/snippet}
          </Field>
        </form>
      {/if}
      <!-- Keyed, so an album in both lists never carries an open form from one to the other. -->
      {#key albums.view}<AlbumList {albums} {retry} />{/key}
    </div>
  {:else}
    <AlbumList {albums} {retry} />
  {/if}
</PageShell>
