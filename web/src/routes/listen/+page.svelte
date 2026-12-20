<!--
@component
The share page, the one page a visitor with no sign-in opens (record
0088). A member makes a share in a music app, and its link is
`<public URL>/listen#s=<token>`. The token rides in the fragment, as a
sign-in link's does (record 0082), so the document's request never
carries it; the page's own reads of the share route do, in their paths
(record 0088). It stays in the address bar, so a reload or a copied
link keeps working.

The page reads the token once at load, then again only when the
fragment changes to one that carries `s`: a second link opened in the
same tab. An in-page link, such as the layout's skip link to `#main`,
changes the fragment too and leaves the share in place. When a second
link's share arrives, focus moves to the `h1` (W7.16); on a first load
the outcome is announced through the layout's live regions instead.

The page shows the album or song with its cover, the member who shared
it, and a player for each track. The players take the Opus copy where
the browser answers `probably` for Opus, and the MP3 copy otherwise. A
paused share lists its tracks with the paused line and no players. A
link with no token, or one whose share has expired or never stood,
shows the expired line under the library's name. `main` is the root
layout's skip-link target (W3.6), and is busy until the share is read.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import Alert from '#lib/components/Alert.svelte';
  import Mark from '#lib/components/Mark.svelte';
  import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
  import { coverURL, prefersMP3, readShare, tokenOf, type ShareAnswer } from '#lib/api/share.js';
  import { GENERIC_FAILURE, LOADING, NETWORK_FAILURE, TITLES } from '#lib/copy/deck.js';
  import { SHARE_EXPIRED, SHARE_PAUSED, SHARED_BY, TRACKS_HEADING } from '#lib/copy/playback.js';
  import { documentTitle, servedSiteName } from '#lib/copy/title.js';
  import Cover from './Cover.svelte';
  import Tracklist from './Tracklist.svelte';

  const siteName = servedSiteName();
  const mp3 = prefersMP3();

  // The share the page shows: null for a link with no token, or one not
  // of a token's shape.
  let token = $state<string | null>(tokenOf(location.hash) ?? null);
  // Set once a second link has replaced the first, so its arrival moves focus.
  let followed = false;

  /** Takes a second link's token; a fragment with no `s` is an in-page link, and changes nothing. */
  function onhashchange(): void {
    const next = tokenOf(location.hash);
    if (next === undefined) {
      // Put the link back in the address bar, through the native call as
      // `link-token.ts` rewrites an entry, so a reload or a copied
      // address still opens this share. Focus stays where the link put it.
      if (token !== null) history.replaceState(history.state, '', `${location.pathname}${location.search}#s=${token}`);
      return;
    }
    if (next === token) return;
    token = next;
    followed = true;
    clearAnnouncements();
  }

  // The share route's answer, with the token it answers. Never read
  // into; each read replaces the whole pair.
  let read = $state.raw<{ token: string; answer: ShareAnswer } | null>(null);

  // A link with no token reads as expired with no request, the answer
  // the route gives a token that names no share. An answer to an earlier
  // token is never shown under a later one.
  const answer = $derived<ShareAnswer | null>(token === null ? { kind: 'expired' } : read?.token === token ? read.answer : null);

  $effect(() => {
    const current = token;
    if (current === null) return;
    let live = true;
    const fetchShare = async (): Promise<void> => {
      const a = await readShare(current);
      if (live) read = { token: current, answer: a };
    };
    void fetchShare();
    return () => {
      live = false;
    };
  });

  let heading = $state<HTMLElement | null>(null);

  // The answer replaces the loading line with no page load to announce
  // it. After a second link, focus moves to the heading (W7.16); on a
  // first load, the outcome is announced and focus stays where the
  // browser put it.
  $effect(() => {
    const a = answer;
    if (a === null) return;
    const line = outcomeLine(a);
    if (followed) {
      const focusHeading = async (): Promise<void> => {
        await tick();
        // The blur makes a heading that already held focus read again.
        heading?.blur();
        heading?.focus();
        // The heading reads the title or the library's name; any other
        // outcome, expired or paused, is announced after it.
        if (line !== heading?.textContent?.trim()) announce(line, 'polite');
      };
      void focusHeading();
      return;
    }
    announce(line, 'polite');
  });

  /** What the page says an answer is, in one line for the live region. */
  function outcomeLine(a: ShareAnswer): string {
    switch (a.kind) {
      case 'ok':
        return a.share.paused ? `${a.share.title}. ${SHARE_PAUSED}` : a.share.title;
      case 'expired':
        return SHARE_EXPIRED;
      case 'network_failure':
        return NETWORK_FAILURE;
      default:
        return GENERIC_FAILURE;
    }
  }

  const shareTitle = $derived(
    answer === null
      ? LOADING
      : answer.kind === 'ok'
        ? answer.share.title
        : answer.kind === 'expired'
          ? SHARE_EXPIRED
          : TITLES.error
  );

  const failureLine = $derived(answer?.kind === 'network_failure' ? NETWORK_FAILURE : GENERIC_FAILURE);
</script>

<svelte:window {onhashchange} />

<svelte:head>
  <title>{documentTitle(shareTitle)}</title>
</svelte:head>

<main id="main" tabindex="-1" class="content-measure flow py-8" aria-busy={answer === null || undefined}>
  <div class="flex items-center gap-2">
    <Mark size={32} />
    <span class="display text-3xl">dubplate</span>
  </div>

  {#if answer?.kind === 'ok' && token !== null}
    {@const share = answer.share}
    <!-- A fresh sleeve for each share, so one share's missing cover never sticks to the next. -->
    {#key token}<Cover src={coverURL(token)} />{/key}
    <h1 tabindex="-1" bind:this={heading} class="display page-title text-4xl">{share.title}</h1>
    <div>
      <p class="text-lg font-semibold">{share.artist}</p>
      <p>{SHARED_BY} {share.sharedBy}</p>
    </div>
    {#if share.description !== ''}
      <p class="whitespace-pre-line">{share.description}</p>
    {/if}
    {#if share.paused}
      <Alert id="outcome" tone="warning">{SHARE_PAUSED}</Alert>
    {/if}
    <section aria-labelledby="tracks-heading" class="card bg-base-200 flow p-4 [--flow-space:0.5rem] sm:p-5">
      <h2 id="tracks-heading" class="display text-xl">{TRACKS_HEADING}</h2>
      <Tracklist tracks={share.tracks} artist={share.artist} {token} playable={!share.paused} {mp3} />
    </section>
  {:else}
    <h1 tabindex="-1" bind:this={heading} class="display page-title text-4xl">{siteName || shareTitle}</h1>
    {#if answer === null}
      <p>{LOADING}</p>
    {:else if answer.kind === 'expired'}
      <p id="outcome">{SHARE_EXPIRED}</p>
    {:else}
      <Alert id="outcome" tone="warning">{failureLine}</Alert>
    {/if}
  {/if}
</main>
