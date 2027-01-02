<!--
@component
"Waiting on you": what an admin must decide, each on its own row. An album
that stopped partway into the library leads, since it holds up every later
one; the asks and reports follow, oldest first. A member who decides
nothing reads that nothing waits on them.

An ask's or report's row opens the form that settles it. A stopped album's
has its two buttons: a new try, whose result the page waits for, and
giving up on the album, which asks first. What was settled leaves, and
focus goes to the next row. What somebody else settled first leaves too,
with a line that says so.

A report's panel also opens the dialog that changes the album's release.
The report stays, and its row says how the album's files get on, to
whoever opens the page meanwhile too.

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
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import type { Decision, StoppedAlbum, WaitingAsk, WaitingReport } from '#lib/api/queue.js';
  import type { Failure } from '#lib/api/request.js';
  import type { UnlistedNames } from '#lib/api/submissions.js';
  import Alert from '#lib/components/Alert.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import EmptyState from '#lib/components/EmptyState.svelte';
  import ListRow from '#lib/components/ListRow.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import Section from '#lib/components/Section.svelte';
  import Thumb from '#lib/components/Thumb.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { servedSiteName } from '#lib/copy/title.js';
  import { WAITING } from '#lib/copy/waiting.js';
  import DecideForm from '#lib/upload/DecideForm.svelte';
  import { noticeOf } from '#lib/notice.js';
  import FixDialog from './FixDialog.svelte';
  import ReportForm from './ReportForm.svelte';
  import { albumOf, rowsOf, settledLine } from './rows.js';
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
  /** The asks and reports whose forms are open. */
  const open = new SvelteSet<string>();
  /** The stopped album the dialog asks about, and the button that focus returns to. */
  let dropping = $state.raw<{ album: StoppedAlbum; opener: HTMLElement } | null>(null);
  /** The report whose album the dialog fixes, and the button that focus returns to. */
  let fixing = $state.raw<{ report: WaitingReport; opener: HTMLElement } | null>(null);
  /** Why the last press on a stopped album's row did nothing. */
  let refusal = $state.raw<{ id: string; title: string | undefined; notice: Notice } | null>(null);

  $effect(() => {
    if (settled !== '') announce(settled, 'polite');
  });

  // Any read can move or drop the row that has the focus, so each new list notes the focus before it is drawn.
  $effect.pre(() => {
    if (waiting.list === null) return;
    const held = document.activeElement;
    if (held instanceof HTMLElement && held.closest('.rows') !== null) void restoreFocus(held);
  });

  /** Gives the focus back to `held` if drawing the list took it, or to the heading once `held` is gone. */
  async function restoreFocus(held: HTMLElement): Promise<void> {
    await tick();
    if (document.activeElement !== document.body) return;
    if (held.isConnected) held.focus({ preventScroll: true });
    else document.getElementById(HEADING_ID)?.focus();
  }

  const rowId = (id: string): string => `waiting-${id}`;
  /** The id of a row's first control, which takes focus when the row above leaves. */
  const buttonId = (id: string): string => `${rowId(id)}-action`;
  const panelId = (id: string): string => `${rowId(id)}-panel`;

  // Closing the form while an answer is on its way would drop what was typed.
  async function toggle(id: string): Promise<void> {
    if (waiting.sending(id) !== undefined) return;
    if (!open.delete(id)) open.add(id);
    await tick();
    const target = open.has(id) ? document.querySelector<HTMLElement>(`#${panelId(id)} :is(input, textarea)`) : document.getElementById(buttonId(id));
    target?.focus();
  }

  /** Runs `write`, which may take the row off the list, and hands the focus the row held to the next one. */
  async function leaving(id: string, write: () => Promise<Failure | null>): Promise<Failure | null> {
    const later = rows.slice(rows.findIndex((row) => row.id === id) + 1).map((row) => row.id);
    const failure = await write();
    if (failure !== null || rows.some((row) => row.id === id)) return failure;
    open.delete(id);
    await tick();
    const heading = document.getElementById(HEADING_ID);
    // Someone who has moved on to another row keeps their place there. A second click on a busy
    // button lands on what is behind it, which leaves the focus on `main` and not on the body.
    if (document.activeElement?.contains(heading)) {
      const next = later.map((other) => document.getElementById(buttonId(other))).find((button) => button !== null);
      (next ?? heading)?.focus();
    }
    return null;
  }

  async function retryStopped(album: StoppedAlbum, button: HTMLElement): Promise<void> {
    await settleStopped(album, () => waiting.retry(album), (failure) => ({
      title: undefined,
      notice: noticeOf(failure, button, () => retryStopped(album, button))
    }));
  }

  async function dropStopped(album: StoppedAlbum, opener: HTMLElement): Promise<void> {
    await settleStopped(album, () => waiting.drop(album), (failure) => ({
      // The row's own "Try again" is about the album. This title says that the notice's is not.
      title: WAITING.drop_question(album.album),
      notice: noticeOf(failure, opener, async () => askToDrop(album, opener))
    }));
  }

  /** Asks before the album is dropped, also when a refused drop is tried again. */
  function askToDrop(album: StoppedAlbum, opener: HTMLElement): void {
    if (waiting.sending(album.submissionId) === undefined) dropping = { album, opener };
  }

  /** The dialog gives the focus back to the button that asked, unless a read took its row away meanwhile. */
  function stopAsking(): void {
    const opener = dropping?.opener;
    dropping = null;
    if (opener?.isConnected === false) document.getElementById(HEADING_ID)?.focus();
  }

  function askToFix(report: WaitingReport, opener: HTMLElement): void {
    if (waiting.sending(report.reportId) !== undefined || waiting.fixing(report.albumId)?.state === 'updating') return;
    fixing = { report, opener };
  }

  /** Removes the dialog and gives the focus back to the button that opened it, unless its row left meanwhile. */
  async function stopFixing(): Promise<void> {
    const opener = fixing?.opener;
    fixing = null;
    await tick();
    if (opener?.isConnected) opener.focus();
    else document.getElementById(HEADING_ID)?.focus();
  }

  async function fix(report: WaitingReport, opener: HTMLElement, release: string): Promise<Failure | null> {
    const failure = await leaving(report.reportId, async () => {
      const refused = await waiting.fix(report, release);
      // The page is inert until the dialog goes, and could not take the focus.
      if (refused === null) fixing = null;
      return refused;
    });
    if (failure !== null) return failure;
    await tick();
    if (opener.isConnected) opener.focus();
    return null;
  }

  /** Runs a stopped album's `write`, and shows on the row why it failed, as `refused` words it. */
  async function settleStopped(
    album: StoppedAlbum,
    write: () => Promise<Failure | null>,
    refused: (failure: Failure) => { title: string | undefined; notice: Notice }
  ): Promise<void> {
    const id = album.submissionId;
    if (waiting.sending(id) !== undefined) return;
    refusal = null;
    const failure = await leaving(id, write);
    if (failure !== null) refusal = { id, ...refused(failure) };
  }

  function movesFor(ask: WaitingAsk) {
    const { who } = ask;
    const name = albumOf(ask);
    const decide = (decision: Decision, outcome: string) => leaving(ask.submissionId, () => waiting.decide(ask, decision, outcome));
    return {
      release: (release: string) => decide({ move: 'release', release }, WAITING.chose_release(who, name)),
      unlisted: ({ enteredArtist, enteredAlbum, enteredYear, enteredKind }: UnlistedNames) =>
        decide(
          {
            move: 'unlisted',
            artist: enteredArtist,
            album: enteredAlbum,
            ...(enteredYear !== undefined && { year: enteredYear }),
            ...(enteredKind !== undefined && { entered_kind: enteredKind })
          },
          WAITING.chose_unlisted(who, enteredAlbum.trim())
        ),
      back: (note: string) => decide({ move: 'back', note }, WAITING.chose_back(who, name)),
      reject: (note: string) => decide({ move: 'reject', note }, WAITING.chose_reject(who, name))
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
    await waiting.refresh();
  }
</script>

<svelte:document onvisibilitychange={() => void shown()} />

{#snippet spinner(on: boolean)}
  {#if on}<span class="loading loading-spinner loading-sm" aria-hidden="true"></span>{/if}
{/snippet}

<PageShell title={WAITING.title} list={shell}>
  {#if waiting.stale}
    <Alert tone="warning">{WAITING.stale}</Alert>
  {/if}
  {#if waiting.said !== null}
    <Alert tone={waiting.said.tone} class={waiting.said.tone === 'status' ? 'alert-info' : undefined}>
      <p class="wrap-anywhere">{waiting.said.text}</p>
    </Alert>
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
          {@const sending = waiting.sending(row.id)}
          {@const opened = row.kind !== 'stopped' && open.has(row.id)}
          {@const refused = refusal?.id === row.id ? refusal : null}
          {@const files = row.kind === 'report' ? waiting.fixing(row.report.albumId) : undefined}
          {@const filesId = `${rowId(row.id)}-files`}
          {#snippet action()}
            <button
              id={buttonId(row.id)}
              type="button"
              class="btn"
              aria-describedby={nameId}
              aria-expanded={opened}
              aria-controls={opened ? panelId(row.id) : undefined}
              aria-disabled={sending !== undefined}
              onclick={() => void toggle(row.id)}
            >
              {row.kind === 'ask' ? WAITING.decide : WAITING.answer}
            </button>
          {/snippet}
          {#snippet stoppedActions()}
            {#if row.kind === 'stopped'}
              {@const { album } = row}
              <button
                id={buttonId(row.id)}
                type="button"
                class="btn"
                aria-describedby={nameId}
                aria-disabled={sending !== undefined}
                onclick={(event) => void retryStopped(album, event.currentTarget)}
              >
                {@render spinner(sending === 'retry')}{WAITING.retry}
              </button>
              <button
                type="button"
                class="btn btn-ghost"
                aria-describedby={nameId}
                aria-disabled={sending !== undefined}
                onclick={(event) => askToDrop(album, event.currentTarget)}
              >
                {@render spinner(sending === 'drop')}{WAITING.drop}
              </button>
            {/if}
          {/snippet}
          {#snippet panel()}
            {#if row.kind === 'ask'}
              {@const { ask } = row}
              <div class="flow flow-row text-sm text-pretty">
                <DecideForm
                  id={`${rowId(row.id)}-form`}
                  {nameId}
                  who="admin"
                  uploader={ask.who}
                  title={albumOf(ask)}
                  holdDays={waiting.list?.holdDays ?? 0}
                  artist={ask.enteredArtist || ask.artist}
                  album={ask.enteredAlbum || ask.album}
                  year={ask.enteredYear}
                  kind={ask.enteredKind}
                  busy={sending !== undefined}
                  moves={movesFor(ask)}
                  onclose={() => void toggle(row.id)}
                />
              </div>
            {:else if row.kind === 'report'}
              {@const { report } = row}
              <div class="flow flow-1rem text-sm text-pretty">
                <div class="flow flow-row">
                  <p>{WAITING.fix_first}</p>
                  <p>
                    <button
                      type="button"
                      class="btn"
                      aria-describedby={files?.state === 'updating' ? `${nameId} ${filesId}` : nameId}
                      aria-disabled={sending !== undefined || files?.state === 'updating'}
                      onclick={(event) => askToFix(report, event.currentTarget)}
                    >
                      {WAITING.fix}
                    </button>
                  </p>
                </div>
                <!-- The form is a flow with a smaller step, which would also set the space over it. -->
                <div>
                  <ReportForm
                    id={`${rowId(row.id)}-form`}
                    {nameId}
                    who={report.who}
                    {sending}
                    answer={(note) => leaving(row.id, () => waiting.answer(report, note))}
                    dismiss={(note) => leaving(row.id, () => waiting.dismiss(report, note))}
                    onclose={() => void toggle(row.id)}
                  />
                </div>
              </div>
            {:else}
              <WriteNotice notice={refused?.notice ?? null} title={refused?.title} id={`${rowId(row.id)}-notice`} />
            {/if}
          {/snippet}
          <ListRow
            id={rowId(row.id)}
            tabindex={row.id === waiting.opened ? -1 : undefined}
            aria-labelledby={nameId}
            tone={row.tone}
            stack={row.kind === 'stopped'}
            action={row.kind === 'stopped' ? stoppedActions : action}
            panel={opened || refused !== null ? panel : undefined}
            panelId={panelId(row.id)}
          >
            {#snippet lead()}
              <Thumb src={row.coverHash === null ? null : pictureURL(row.coverHash)} size="lg" />
            {/snippet}
            <p id={nameId} class="leading-snug font-semibold break-words">{row.name}</p>
            {#if row.facts !== ''}<p class="mt-0.5 text-sm break-words opacity-80">{row.facts}</p>{/if}
            <p class="mt-0.5 text-sm break-words">{row.line}</p>
            {#if row.note !== ''}<p class="mt-1.5 text-sm break-words whitespace-pre-line">{row.note}</p>{/if}
            {#if files?.state === 'updating'}
              <p id={filesId} class="mt-1.5 text-sm break-words tabular-nums">
                {files.total === 0 ? WAITING.fix_starting : WAITING.fix_progress(files.done, files.total)}
              </p>
              <progress
                class="progress progress-primary mt-2 block h-1"
                value={files.total === 0 ? undefined : files.done}
                max={files.total || 1}
                aria-labelledby={filesId}
              ></progress>
            {:else if files?.state === 'failed'}
              <p id={filesId} class="mt-1.5 text-sm break-words text-ink-error">{WAITING.fix_failed}</p>
            {:else if files?.state === 'done'}
              <p id={filesId} class="mt-1.5 text-sm break-words">{WAITING.fix_done(files.release)}</p>
            {/if}
          </ListRow>
        {/each}
      </ul>
    {/if}
  </Section>
</PageShell>

<ConfirmDialog
  question={dropping === null ? null : WAITING.drop_question(dropping.album.album)}
  text={dropping === null ? '' : WAITING.drop_means(library, dropping.album.who)}
  confirmLabel={WAITING.drop}
  opener={dropping?.opener ?? null}
  onconfirm={() => {
    if (dropping === null) return;
    const { album, opener } = dropping;
    void dropStopped(album, opener);
  }}
  onclose={stopAsking}
/>

{#if fixing !== null}
  {@const { report, opener } = fixing}
  <FixDialog
    title={report.title}
    artist={report.artist}
    current={waiting.releaseOf(report.albumId)}
    busy={waiting.sending(report.reportId) !== undefined}
    save={(address) => fix(report, opener, address)}
    onclose={() => void stopFixing()}
  />
{/if}
