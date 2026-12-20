<!--
@component
The share page, the one page a visitor with no sign-in opens (record
0088). A member makes a share in a music app, and its link is
`<public URL>/listen#s=<token>`. The token rides in the fragment, which
a browser never sends, as a sign-in link's does (record 0082). It stays
in the address bar, so a reload or a copied link keeps working. A
second link opened in the same tab changes only the fragment, and the
page reads the new share.

The page shows the album or song with its cover, the member who shared
it, and a player for each track. The players take the Opus copy where
the browser answers `probably` for Opus, and the MP3 copy otherwise. A
paused share lists its tracks with the paused line and no players. A
link with no token, or one whose share has expired or never stood,
shows the expired line under the library's name. `main` is the root
layout's skip-link target (W3.6), and is busy until the share is read.
-->
<script lang="ts">
  import { page } from '$app/state';
  import Alert from '#lib/components/Alert.svelte';
  import Mark from '#lib/components/Mark.svelte';
  import { coverURL, prefersMP3, readShare, tokenOf, type ShareAnswer } from '#lib/api/share.js';
  import { GENERIC_FAILURE, LOADING, NETWORK_FAILURE, TITLES } from '#lib/copy/deck.js';
  import { SHARE_EXPIRED, SHARE_PAUSED, SHARED_BY } from '#lib/copy/playback.js';
  import { documentTitle, servedSiteName } from '#lib/copy/title.js';
  import Cover from './Cover.svelte';
  import Tracklist from './Tracklist.svelte';

  const siteName = servedSiteName();
  const mp3 = prefersMP3();

  const token = $derived(tokenOf(page.url.hash));

  // The share route's answer for the current token. Never read into;
  // each read replaces the whole answer.
  let read = $state.raw<ShareAnswer | null>(null);

  // A link with no token reads as expired with no request, the answer
  // the route gives a token that names no share.
  const answer = $derived<ShareAnswer | null>(token === null ? { kind: 'expired' } : read);

  $effect(() => {
    const current = token;
    if (current === null) return;
    read = null;
    let live = true;
    const fetchShare = async (): Promise<void> => {
      const a = await readShare(current);
      if (live) read = a;
    };
    void fetchShare();
    return () => {
      live = false;
    };
  });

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
    <Cover src={coverURL(token)} />
    <h1 class="display page-title text-4xl">{share.title}</h1>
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
    <Tracklist tracks={share.tracks} artist={share.artist} {token} playable={!share.paused} {mp3} />
  {:else}
    <h1 class="display page-title text-4xl">{siteName || shareTitle}</h1>
    {#if answer === null}
      <p>{LOADING}</p>
    {:else if answer.kind === 'expired'}
      <p id="outcome">{SHARE_EXPIRED}</p>
    {:else}
      <Alert id="outcome" tone="error">{failureLine}</Alert>
    {/if}
  {/if}
</main>
