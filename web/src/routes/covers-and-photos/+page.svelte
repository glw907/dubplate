<!--
@component
"Covers and photos": where an admin orders the picture sources and
turns each on or off, one list for album covers and one for artist
photos, then reads each source's terms beside its account state. A move
or a switch saves at once. The page holds no token field: a source that
takes one links to its setup page, and its switches stay disabled until
the server reports a token saved; one left on after its token was
cleared can still be turned off. Arriving with `?connected=<source>`
from a setup page shows that source's success line, and the source
stays off until the admin turns it on.

The server serves the document only behind the admin gate, but the
client router can render this page with no request to the server, so
`AdminPage` renders a refused, signed-out, or failed read as it does for
the members page.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import AdminPage from '#lib/components/AdminPage.svelte';
  import Icon from '#lib/components/Icon.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { OPENS_IN_NEW_TAB } from '#lib/copy/deck.js';
  import {
    CHANGE_LINK,
    CONNECTED,
    CONNECTED_LINES,
    COVERS_INTRO,
    COVERS_TITLE,
    MOVE_DOWN,
    MOVE_UP,
    NOT_SET_UP,
    ORDER_HEADINGS,
    PHOTO_FALLBACK,
    READ_TERMS,
    SET_UP_LINK,
    SOURCE_NAMES,
    SOURCE_TERMS,
    TERMS_HEADING,
    TERMS_INTRO,
    USE_SOURCE
  } from '#lib/copy/covers.js';
  import { announce } from '#lib/announcer.svelte.js';
  import { createSources, type Kind, type Source } from './sources.svelte.js';

  const NOTICE_ID = 'covers-outcome';
  const KINDS: readonly Kind[] = ['cover', 'photo'];

  const sources = createSources();

  // The line leaves at the first write, which is the admin acting on it.
  let wrote = $state(false);

  // A hand-typed address can't claim a source the server reports without a token.
  const arrived = $derived(page.url.searchParams.get('connected'));
  const connectedLine = $derived(
    !wrote && arrived !== null && Object.hasOwn(CONNECTED_LINES, arrived) && sources.lists(arrived) && sources.connected(arrived)
      ? CONNECTED_LINES[arrived as keyof typeof CONNECTED_LINES]
      : null
  );

  // The success line renders with its text already in place once the
  // read settles, which a screen reader may not speak, so it goes
  // through the layout's live region as well.
  let spoken = false;
  $effect(() => {
    if (connectedLine === null || spoken) return;
    spoken = true;
    announce(connectedLine, 'polite');
  });

  function buttonId(kind: Kind, source: Source, step: -1 | 1): string {
    return `${kind}-${source}-${step < 0 ? 'up' : 'down'}`;
  }

  function setUpHref(source: Source): string {
    return `${resolve('set-up')}?service=${encodeURIComponent(source)}`;
  }

  // The switch flips before the write answers. Once it has, the switch
  // shows what the server holds, so a refused write, or a press made
  // while another write was in flight, flips back.
  // Turning off a source with no token disables its switch under focus,
  // which drops focus to `body`, so focus moves to the row's enabled
  // move button.
  async function use(kind: Kind, source: Source, box: HTMLInputElement): Promise<void> {
    if (await sources.use(kind, source, box.checked)) wrote = true;
    box.checked = sources.rows(kind).find((row) => row.source === source)?.on ?? false;
    await tick();
    if (!box.disabled) return;
    const up = document.getElementById(buttonId(kind, source, -1));
    (up instanceof HTMLButtonElement && !up.disabled ? up : document.getElementById(buttonId(kind, source, 1)))?.focus();
  }

  // A keyed swap moves one row's element, and moving an element blurs
  // whatever it holds, so the pressed button takes focus back after
  // every move. When the move reached the list's end and disabled it,
  // focus goes to the row's other button, never to `body`. The new
  // position is announced, since the button's name doesn't change.
  async function move(kind: Kind, source: Source, step: -1 | 1): Promise<void> {
    const saved = await sources.move(kind, source, step);
    await tick();
    const pressed = document.getElementById(buttonId(kind, source, step));
    const target =
      pressed instanceof HTMLButtonElement && !pressed.disabled ? pressed : document.getElementById(buttonId(kind, source, step < 0 ? 1 : -1));
    target?.focus();
    if (!saved) return;
    wrote = true;
    const position = sources.rows(kind).findIndex((row) => row.source === source) + 1;
    announce(`${SOURCE_NAMES[source]}: ${position}`, 'polite');
  }
</script>

{#snippet chevron(direction: 'up' | 'down')}
  <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"
    ><path
      d={direction === 'up' ? 'M6 15l6-6 6 6' : 'M6 9l6 6 6-6'}
      fill="none"
      stroke="currentColor"
      stroke-width="2.25"
      stroke-linecap="square"
    /></svg
  >
{/snippet}

<AdminPage title={COVERS_TITLE} list={sources}>
  <p class="[text-wrap:pretty]">{COVERS_INTRO}</p>
  {#if connectedLine}
    <div role="status" class="alert alert-soft alert-success">
      <p class="text-ink-success font-semibold">{connectedLine}</p>
    </div>
  {/if}
  <WriteNotice notice={sources.notice} id={NOTICE_ID} />

  {#each KINDS as kind (kind)}
    {@const rows = sources.rows(kind)}
    <section class="flow mt-10 [--flow-space:.75rem]" aria-labelledby="{kind}-heading">
      <h2 id="{kind}-heading" class="display text-2xl">{ORDER_HEADINGS[kind]}</h2>
      <ol class="list bg-base-100">
        {#each rows as row, i (row.source)}
          {@const name = SOURCE_NAMES[row.source]}
          <li class="list-row items-center gap-x-2 py-1 pr-1">
            <span class="w-[2ch] text-end font-mono text-[13px] tabular-nums" aria-hidden="true">{i + 1}</span>
            <div class="min-w-0 leading-snug">
              <span class="font-semibold">{name}</span>
              {#if row.connected === false}
                <span id="{kind}-{row.source}-state" class="block text-sm opacity-80">{NOT_SET_UP}</span>
              {/if}
            </div>
            <button
              type="button"
              id={buttonId(kind, row.source, -1)}
              class="btn btn-ghost btn-square"
              aria-label="{MOVE_UP}: {name}"
              aria-describedby="{kind}-heading"
              aria-disabled={sources.busy || undefined}
              disabled={i === 0}
              onclick={() => void move(kind, row.source, -1)}>{@render chevron('up')}</button
            >
            <button
              type="button"
              id={buttonId(kind, row.source, 1)}
              class="btn btn-ghost btn-square"
              aria-label="{MOVE_DOWN}: {name}"
              aria-describedby="{kind}-heading"
              aria-disabled={sources.busy || undefined}
              disabled={i === rows.length - 1}
              onclick={() => void move(kind, row.source, 1)}>{@render chevron('down')}</button
            >
            <label class="grid min-h-11 min-w-12 cursor-pointer place-items-center">
              <input
                type="checkbox"
                class="toggle toggle-primary"
                aria-label="{USE_SOURCE} {name}"
                aria-describedby={row.connected === false ? `${kind}-heading ${kind}-${row.source}-state` : `${kind}-heading`}
                aria-disabled={sources.busy || undefined}
                checked={row.on}
                disabled={row.connected === false && !row.on}
                onchange={(event) => void use(kind, row.source, event.currentTarget)}
              />
            </label>
          </li>
        {/each}
      </ol>
      {#if kind === 'photo'}
        <p class="text-sm [text-wrap:pretty]">{PHOTO_FALLBACK}</p>
      {/if}
    </section>
  {/each}

  <section class="flow mt-10 [--flow-space:.75rem]" aria-labelledby="terms-heading">
    <h2 id="terms-heading" class="display text-2xl">{TERMS_HEADING}</h2>
    <p class="[text-wrap:pretty]">{TERMS_INTRO}</p>
    <ul class="divide-base-300 border-base-300 divide-y border-y">
      {#each sources.terms as row (row.source)}
        <li class="py-4">
          <div class="flow [--flow-space:.25rem]">
            <h3 class="font-semibold">{SOURCE_NAMES[row.source]}</h3>
            <p class="max-w-prose text-sm [text-wrap:pretty]">{SOURCE_TERMS[row.source]}</p>
            {#if row.connected !== null || row.terms !== null}
              <div class="flex flex-wrap items-center gap-x-3">
                {#if row.connected === false}
                  <span class="text-sm opacity-80">{NOT_SET_UP}</span>
                  <a class="btn" href={setUpHref(row.source)}>{SET_UP_LINK}</a>
                {:else if row.connected}
                  <span class="text-ink-success flex items-center gap-1 text-sm font-semibold"
                    ><Icon name="check" size={16} />{CONNECTED}</span
                  >
                  <a class="btn btn-ghost px-2.5" href={setUpHref(row.source)}>{CHANGE_LINK}</a>
                {/if}
                {#if row.terms !== null}
                  <a class="link inline-flex min-h-11 items-center text-sm" href={row.terms} target="_blank" rel="noopener"
                    >{READ_TERMS}<span class="sr-only"> {OPENS_IN_NEW_TAB}</span><svg
                      class="ms-0.5 -mt-0.5 inline"
                      viewBox="0 0 24 24"
                      width="14"
                      height="14"
                      fill="none"
                      stroke="currentColor"
                      stroke-width="2.25"
                      stroke-linecap="square"
                      aria-hidden="true"><path d="M14 5h5v5M19 5l-8 8M17 14v5H5V7h5" /></svg
                    ></a
                  >
                {/if}
              </div>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  </section>
</AdminPage>
