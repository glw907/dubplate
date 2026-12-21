<!--
@component
The shell of a signed-in page that reads from the server on mount, such
as an admin list (`#lib/admin/admin-list.svelte.ts`) or a setup page
(`#lib/setup/setup.svelte.ts`): the head title, the signed-in header,
`main` (the root layout's skip-link target), and the page's one `h1`.
It renders every status but `ok` itself. `loading` marks `main` busy and
names the wait. A non-admin's `refused` shows the not-found state,
`signedOut` a link to sign in, and `unreachable` the failure line with a
control to try again. Only `ok` renders the page's content, beneath the
heading and, when the read after a write failed, the line saying so.

Once the first read has settled, every change of status moves focus to
the heading (W7.16): the control that started the change has just
unmounted, and focus left on `body` tells a screen-reader user nothing.

The shell reads the list on mount, not in a `+page.ts` load. A load that
throws on a later refresh would swap the list and any unsaved drafts for
the error page, and a load leaves no visible `loading` state to mark
busy. Hover preloading therefore fetches the page's code and no data.
-->
<script lang="ts">
  import { onMount, type Snippet } from 'svelte';
  import { resolve } from '$app/paths';
  import type { AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
  import Alert from './Alert.svelte';
  import SiteHeader from './SiteHeader.svelte';
  import { API_REFUSALS, LIST_REFRESH_FAILED, LOADING, NOT_FOUND_BODY, RETRY_CONTROL, SIGN_IN_PAGE_LINK, TITLES } from '#lib/copy/deck.js';
  import { documentTitle } from '#lib/copy/title.js';

  interface Props {
    /** The page's own title, which `h1` and the head title read in every status but `refused` and `signedOut`. */
    title: string;
    /** What the page reads; `refreshFailed`, when given, says the read after a write failed. */
    list: {
      readonly status: AdminPageStatus;
      readonly unreachableMessage: string;
      readonly refreshFailed?: boolean;
      load(): Promise<void>;
    };
    /** Rendered ahead of the heading, such as a `BackLink`, while the status is `ok` or `loading`; a not-found, signed-out, or failed page drops it. */
    before?: Snippet;
    children: Snippet;
  }

  let { title, list, before, children }: Props = $props();

  let heading = $state<HTMLElement | null>(null);

  onMount(() => {
    void list.load();
  });

  const headingText = $derived(
    list.status === 'refused' ? TITLES.notFound : list.status === 'signedOut' ? TITLES.signedOut : title
  );

  let previous: AdminPageStatus = 'loading';
  let settled = false;
  $effect(() => {
    const current = list.status;
    if (settled && current !== previous) heading?.focus();
    if (current !== 'loading') settled = true;
    previous = current;
  });
</script>

<svelte:head>
  <title>{documentTitle(headingText)}</title>
</svelte:head>

<SiteHeader />

<main id="main" tabindex="-1" class="content-measure flow py-8" aria-busy={list.status === 'loading' || undefined}>
  {#if before !== undefined && (list.status === 'ok' || list.status === 'loading')}
    {@render before()}
  {/if}
  <h1 tabindex="-1" bind:this={heading} class="display page-title text-4xl">{headingText}</h1>
  {#if list.status === 'loading'}
    <p><span class="loading loading-spinner" aria-hidden="true"></span><span class="sr-only">{LOADING}</span></p>
  {:else if list.status === 'refused'}
    <p>{NOT_FOUND_BODY}</p>
  {:else if list.status === 'signedOut'}
    <p>{API_REFUSALS.unauthenticated}</p>
    <a href={resolve('login')} class="btn btn-primary">{SIGN_IN_PAGE_LINK}</a>
  {:else if list.status === 'unreachable'}
    <Alert tone="warning">{list.unreachableMessage}</Alert>
    <button type="button" class="btn btn-primary" onclick={() => void list.load()}>{RETRY_CONTROL}</button>
  {:else}
    {#if list.refreshFailed}
      <Alert tone="warning">{LIST_REFRESH_FAILED}</Alert>
    {/if}
    {@render children()}
  {/if}
</main>
