<!--
@component
"Waiting on you": what an admin must decide, each on its own row. An album
that stopped partway into the library leads, since it holds up every later
one; the asks and reports follow, oldest first. A member who decides
nothing reads that nothing waits on them.

An ask's row opens the form that settles it. A settled ask leaves, and
focus goes to the next one. An ask that somebody else settled first leaves
too, with a line that says who did and how.

An email's link opens the page with `?open=` and an ask's id. The page
lands on that ask's row with its form open, or says how the ask ended when
it no longer waits. The list is read on load and each time the page is shown again. A
read that fails keeps the last list and says it may be out of date.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { afterNavigate } from '$app/navigation';
  import { announce } from '#lib/announcer.svelte.js';
  import { me } from '#lib/api/me.svelte.js';
  import { pictureURL } from '#lib/api/pictures.js';
  import type { Decision, WaitingAsk } from '#lib/api/queue.js';
  import type { Failure } from '#lib/api/request.js';
  import type { UnlistedNames } from '#lib/api/submissions.js';
  import Alert from '#lib/components/Alert.svelte';
  import EmptyState from '#lib/components/EmptyState.svelte';
  import ListRow from '#lib/components/ListRow.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import Section from '#lib/components/Section.svelte';
  import Thumb from '#lib/components/Thumb.svelte';
  import { servedSiteName } from '#lib/copy/title.js';
  import { WAITING } from '#lib/copy/waiting.js';
  import DecideForm from '#lib/upload/DecideForm.svelte';
  import { rowsOf, settledLine } from './rows.js';
  import { createWaiting } from './waiting.svelte.js';

  const HEADING_ID = 'waiting-heading';

  const waiting = createWaiting();
  const library = servedSiteName();

  const rows = $derived(waiting.list === null ? [] : rowsOf(waiting.list, me.name, library, new Date()));
  const settled = $derived.by(() => {
    const ask = me.answered ? (waiting.list?.settled ?? null) : null;
    if (ask === null || waiting.named === null || rows.some((row) => row.id === waiting.named)) return '';
    return settledLine(ask, me.name);
  });
  /** The asks whose forms are open. */
  const open = new SvelteSet<string>();

  $effect(() => {
    if (settled !== '') announce(settled, 'polite');
  });

  const rowId = (id: string): string => `waiting-${id}`;
  const buttonId = (id: string): string => `${rowId(id)}-decide`;
  const panelId = (id: string): string => `${rowId(id)}-panel`;

  // Closing the form while an answer is on its way would drop what was typed.
  async function toggle(id: string): Promise<void> {
    if (waiting.deciding(id)) return;
    if (!open.delete(id)) open.add(id);
    await tick();
    const target = open.has(id) ? document.querySelector<HTMLElement>(`#${panelId(id)} input`) : document.getElementById(buttonId(id));
    target?.focus();
  }

  async function decide(ask: WaitingAsk, decision: Decision, outcome: string): Promise<Failure | null> {
    const id = ask.submissionId;
    const later = rows.slice(rows.findIndex((row) => row.id === id) + 1).map((row) => row.id);
    const failure = await waiting.decide(id, decision, outcome);
    if (failure !== null) return failure;
    open.delete(id);
    await tick();
    // Someone who has moved on to another row keeps their place there.
    if (document.activeElement === document.body) {
      const next = later.map((other) => document.getElementById(buttonId(other))).find((button) => button !== null);
      (next ?? document.getElementById(HEADING_ID))?.focus();
    }
    return null;
  }

  function movesFor(ask: WaitingAsk) {
    const { who, album } = ask;
    const name = album || ask.enteredAlbum;
    return {
      release: (release: string) => decide(ask, { move: 'release', release }, WAITING.chose_release(who, name)),
      unlisted: ({ enteredArtist, enteredAlbum, enteredYear }: UnlistedNames) =>
        decide(
          ask,
          { move: 'unlisted', artist: enteredArtist, album: enteredAlbum, ...(enteredYear !== undefined && { year: enteredYear }) },
          WAITING.chose_unlisted(who, enteredAlbum.trim())
        ),
      back: (note: string) => decide(ask, { move: 'back', note }, WAITING.chose_back(who, name)),
      reject: (note: string) => decide(ask, { move: 'reject', note }, WAITING.chose_reject(who, name))
    };
  }

  const shell = {
    get status() {
      return waiting.status;
    },
    unreachableTitle: WAITING.unread,
    get unreachableMessage() {
      return waiting.unreachableMessage;
    },
    async load(): Promise<void> {
      await waiting.load();
      if (waiting.opened !== null) open.add(waiting.opened);
      await tick();
      const row = waiting.opened === null ? null : document.getElementById(rowId(waiting.opened));
      if (row === null) return;
      row.focus({ preventScroll: true });
      // A row taller than the screen shows its name, not its middle.
      row.scrollIntoView({ block: row.offsetHeight > window.innerHeight ? 'start' : 'center' });
    }
  };

  // A link to this page from its own header menu changes the address and mounts nothing.
  afterNavigate(() => {
    if (waiting.moved) void shell.load();
  });

  async function shown(): Promise<void> {
    if (document.visibilityState !== 'visible') return;
    // With no list up yet, the read that brings one lands on the opened row.
    if (waiting.status !== 'ok') return shell.load();
    const held = document.activeElement;
    const inRow = held instanceof HTMLElement && held.closest('.rows') !== null;
    await waiting.refresh();
    await tick();
    if (!inRow || document.activeElement !== document.body || waiting.status !== 'ok') return;
    // A row that moved lost its focus on the way; one decided elsewhere is gone, and the heading takes its place.
    if (held.isConnected) held.focus({ preventScroll: true });
    else document.getElementById(HEADING_ID)?.focus();
  }
</script>

<svelte:document onvisibilitychange={() => void shown()} />

<PageShell title={WAITING.title} list={shell}>
  {#if waiting.stale}
    <Alert tone="warning">{WAITING.stale}</Alert>
  {/if}
  {#if waiting.said !== ''}
    <Alert tone="success"><p class="wrap-anywhere">{waiting.said}</p></Alert>
  {/if}
  {#if settled !== ''}
    <Alert tone="status" class="alert-info"><p class="wrap-anywhere">{settled}</p></Alert>
  {/if}
  <Section id={HEADING_ID} title={WAITING.heading} aside={rows.length === 0 ? '' : WAITING.count(rows.length)}>
    {#if rows.length === 0}
      <EmptyState message={WAITING.none} />
    {:else}
      <ul role="list" class="list rows">
        {#each rows as row (row.id)}
          {@const nameId = `${rowId(row.id)}-name`}
          {@const { ask } = row}
          {@const deciding = ask !== null && open.has(row.id)}
          {#snippet action()}
            <button
              id={buttonId(row.id)}
              type="button"
              class="btn"
              aria-describedby={nameId}
              aria-expanded={deciding}
              aria-controls={deciding ? panelId(row.id) : undefined}
              aria-disabled={waiting.deciding(row.id)}
              onclick={() => void toggle(row.id)}
            >
              {WAITING.decide}
            </button>
          {/snippet}
          {#snippet panel()}
            {#if ask !== null}
              <div class="flow flow-row text-sm text-pretty">
                <DecideForm
                  id={`${rowId(row.id)}-form`}
                  {nameId}
                  who="admin"
                  uploader={ask.who}
                  title={ask.album || ask.enteredAlbum}
                  holdDays={waiting.list?.holdDays ?? 0}
                  artist={ask.enteredArtist || ask.artist}
                  album={ask.enteredAlbum || ask.album}
                  year={ask.enteredYear}
                  busy={waiting.deciding(row.id)}
                  moves={movesFor(ask)}
                  onclose={() => void toggle(row.id)}
                />
              </div>
            {/if}
          {/snippet}
          <ListRow
            id={rowId(row.id)}
            tabindex={row.id === waiting.opened ? -1 : undefined}
            aria-labelledby={nameId}
            tone={row.tone}
            action={ask === null ? undefined : action}
            panel={deciding ? panel : undefined}
            panelId={panelId(row.id)}
          >
            {#snippet lead()}
              <Thumb src={row.coverHash === null ? null : pictureURL(row.coverHash)} size="lg" />
            {/snippet}
            <p id={nameId} class="leading-snug font-semibold break-words">{row.name}</p>
            {#if row.facts !== ''}<p class="mt-0.5 text-sm break-words opacity-80">{row.facts}</p>{/if}
            <p class="mt-0.5 text-sm break-words">{row.line}</p>
            {#if row.note !== ''}<p class="mt-1.5 text-sm break-words whitespace-pre-line">{row.note}</p>{/if}
          </ListRow>
        {/each}
      </ul>
    {/if}
  </Section>
</PageShell>
