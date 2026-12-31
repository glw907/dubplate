<!--
@component
"Report a problem": a member finds an album, says what is wrong with it,
and reads what became of the problems they reported before. Choosing an
album puts the form in place of the search and moves focus into it, and
going back returns focus to the album's button.

A sent report clears both and is said over them, and the list is read
again. A read that fails then keeps the last list and says it may be out
of date.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { me } from '#lib/api/me.svelte.js';
  import { pictureURL } from '#lib/api/pictures.js';
  import type { FoundAlbum, ReportKind } from '#lib/api/queue.js';
  import type { Failure } from '#lib/api/request.js';
  import Alert from '#lib/components/Alert.svelte';
  import EmptyState from '#lib/components/EmptyState.svelte';
  import Field from '#lib/components/Field.svelte';
  import Icon from '#lib/components/Icon.svelte';
  import ListRow from '#lib/components/ListRow.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import Section from '#lib/components/Section.svelte';
  import Thumb from '#lib/components/Thumb.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { MEMBER_STATE } from '#lib/copy/memberstate.js';
  import { REPORT } from '#lib/copy/report.js';
  import ReportForm from './ReportForm.svelte';
  import { createReport } from './report.svelte.js';
  import { rowOf } from './rows.js';

  const FIND_ID = 'report-find';
  const WHICH_ID = 'report-which';
  const CHOSEN_ID = 'report-chosen';

  const report = createReport();
  const rows = $derived(report.mine.map((one) => rowOf(one, me.name, new Date())));

  const chooseId = (album: FoundAlbum): string => `report-choose-${album.albumId}`;
  const factsId = (album: FoundAlbum): string => `report-facts-${album.albumId}`;
  const factsOf = (album: FoundAlbum): string => [album.artist, album.year ?? ''].filter((fact) => fact !== '').join(', ');

  async function choose(album: FoundAlbum): Promise<void> {
    report.choose(album);
    await tick();
    // A kind chosen before the album was changed is the group's one tab stop.
    const kinds = document.querySelectorAll<HTMLInputElement>('input[name="report-kind"]');
    ([...kinds].find((kind) => kind.checked) ?? kinds[0])?.focus();
  }

  /** Runs `leave`, which goes back to the search, and returns focus to the button that chose the album. */
  async function goBack(leave: () => void): Promise<void> {
    const album = report.chosen;
    if (report.sending) return;
    leave();
    await tick();
    const opener = album === null ? null : document.getElementById(chooseId(album));
    (opener ?? document.getElementById(FIND_ID))?.focus();
  }

  async function send(kind: ReportKind): Promise<Failure | null> {
    const failure = await report.send(kind);
    if (failure === null) {
      await tick();
      document.getElementById(WHICH_ID)?.focus();
    }
    return failure;
  }

  // An answer that lands can take away the button that holds focus.
  let part = $state<HTMLElement | null>(null);
  let held = false;
  $effect.pre(() => {
    void report.found;
    held = part?.contains(document.activeElement) ?? false;
  });
  $effect(() => {
    void report.found;
    if (held && document.activeElement === document.body) document.getElementById(FIND_ID)?.focus();
  });

  function search(event: SubmitEvent): void {
    event.preventDefault();
    void report.search();
  }
</script>

<PageShell title={REPORT.title} list={report}>
  {#if report.sent !== ''}
    <Alert tone="success"><p class="wrap-anywhere">{REPORT.sent(report.sent)}</p></Alert>
  {/if}
  {#if report.chosen === null}
    <Section id={WHICH_ID} title={REPORT.which}>
      <form role="search" onsubmit={search}>
        <Field id={FIND_ID} label={MEMBER_STATE.al_find}>
          {#snippet control(describedBy)}
            <label class="input w-full sm:max-w-md">
              <span class="opacity-70"><Icon name="magnifying-glass" size={18} /></span>
              <input
                id={FIND_ID}
                type="search"
                aria-describedby={describedBy}
                autocomplete="off"
                value={report.query}
                oninput={(event) => report.type(event.currentTarget.value)}
              />
            </label>
          {/snippet}
        </Field>
      </form>
      <WriteNotice notice={report.searchFailure} id="report-find-notice" />
      {#if report.found !== null}
        {#if report.found.albums.length === 0}
          <EmptyState message={MEMBER_STATE.al_none_found(report.found.query)} />
        {:else}
          <ul bind:this={part} role="list" class="list rows">
            {#each report.found.albums as album (album.albumId)}
              <ListRow small>
                {#snippet lead()}
                  <Thumb src={album.coverHash === null ? null : pictureURL(album.coverHash)} />
                {/snippet}
                <p class="leading-snug font-semibold break-words">{album.title}</p>
                <p id={factsId(album)} class="mt-0.5 text-sm break-words opacity-80">{factsOf(album)}</p>
                {#snippet action()}
                  <button id={chooseId(album)} type="button" class="btn" aria-describedby={factsId(album)} onclick={() => void choose(album)}>
                    {REPORT.choose}<span class="sr-only"> {album.title}</span>
                  </button>
                {/snippet}
              </ListRow>
            {/each}
          </ul>
        {/if}
      {/if}
    </Section>
  {:else}
    {@const album = report.chosen}
    <Section id="report-what" title={REPORT.what}>
      <ul role="list" class="list rows">
        <ListRow>
          {#snippet lead()}
            <Thumb src={album.coverHash === null ? null : pictureURL(album.coverHash)} size="lg" />
          {/snippet}
          <p id={CHOSEN_ID} class="leading-snug font-semibold break-words">{album.title}</p>
          <p class="mt-0.5 text-sm break-words opacity-80">{factsOf(album)}</p>
          {#snippet action()}
            <button type="button" class="btn btn-ghost px-3" aria-disabled={report.sending} onclick={() => void goBack(report.another)}>
              {REPORT.another}
            </button>
          {/snippet}
        </ListRow>
      </ul>
      <ReportForm {album} nameId={CHOSEN_ID} bind:draft={report.draft} busy={report.sending} {send} oncancel={() => void goBack(report.cancel)} />
    </Section>
  {/if}
  <Section id="report-yours" title={REPORT.yours}>
    {#if rows.length === 0}
      <EmptyState message={REPORT.none} />
    {:else}
      <ul role="list" class="list rows">
        {#each rows as row (row.id)}
          <ListRow>
            {#snippet lead()}
              <Thumb src={row.coverHash === null ? null : pictureURL(row.coverHash)} size="lg" />
            {/snippet}
            <p class="leading-snug font-semibold break-words">{row.name}</p>
            <p class="mt-0.5 text-sm break-words opacity-80">{row.facts}</p>
            <p class="mt-0.5 text-sm break-words">{row.line}</p>
            {#if row.note !== ''}<p class="mt-1.5 text-sm break-words whitespace-pre-line">{row.note}</p>{/if}
          </ListRow>
        {/each}
      </ul>
    {/if}
  </Section>
</PageShell>
