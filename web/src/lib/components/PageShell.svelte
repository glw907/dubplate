<!--
@component
The shell of every page: the head title, the signed-in header, `main`
(the root layout's skip-link target), and the page's one `h1`.

A signed-in page that reads from the server on mount, such as an admin
list (`#lib/admin/admin-list.svelte.ts`) or a setup page
(`#lib/setup/setup.svelte.ts`), hands the shell its `list`, and the
shell renders every status but `ok` itself. `loading` marks `main` busy
and names the wait. A non-admin's `refused` shows the not-found state,
`signedOut` a link to sign in, and `unreachable` the failure line with a
control to try again, both in one titled panel when the list has an
`unreachableTitle`. Only `ok` renders the page's content, beneath the
heading and, when the read after a write failed, the line saying so.

Once the first read has settled, every change of status moves focus to
the heading (W7.16): the control that started the change has just
unmounted, and focus left on `body` tells a screen-reader user nothing.

The shell reads the list on mount, not in a `+page.ts` load. A load that
throws on a later refresh would swap the list and any unsaved drafts for
the error page, and a load leaves no visible `loading` state to mark
busy. Hover preloading therefore fetches the page's code and no data.

A page with no `list`, such as the login, sign-in link, upload, error,
and share pages, is always `ok`: it renders its own states beneath the
heading, marks `main` busy through `busy`, and moves focus to the
heading it binds through `headingElement`.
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
    /** The page's own title, which the head title reads in every status but `refused` and `signedOut`, and `h1` too unless `heading` is given. */
    title: string;
    /** The text of `h1` when it differs from the head title, such as the login page's site name. */
    heading?: string;
    /** What the page reads; `refreshFailed`, when given, says the read after a write failed. A page with none is always `ok`. */
    list?: {
      readonly status: AdminPageStatus;
      readonly unreachableMessage: string;
      readonly unreachableTitle?: string;
      readonly refreshFailed?: boolean;
      load(): Promise<void>;
    };
    /** Rendered ahead of the heading, such as a `BackLink`, while the status is `ok` or `loading`; a not-found, signed-out, or failed page drops it. */
    before?: Snippet;
    /** Whether the signed-in header shows; the pages a visitor reaches signed out have none. */
    header?: boolean;
    /** Whether `h1` can take focus, as it must on a page that moves focus to it. */
    headingFocusable?: boolean;
    /** Whether `main` is busy, for a page with no `list` that is still reading. */
    busy?: boolean;
    /** The `h1` element, bound by a page that moves focus to it itself. */
    headingElement?: HTMLElement | null;
    children: Snippet;
  }

  let {
    title,
    heading,
    list,
    before,
    header = true,
    headingFocusable = true,
    busy = false,
    headingElement = $bindable(null),
    children
  }: Props = $props();

  const status = $derived<AdminPageStatus>(list?.status ?? 'ok');

  onMount(() => {
    void list?.load();
  });

  const titleText = $derived(status === 'refused' ? TITLES.notFound : status === 'signedOut' ? TITLES.signedOut : title);
  const headingText = $derived(status === 'refused' || status === 'signedOut' ? titleText : (heading ?? title));

  let previous: AdminPageStatus = 'loading';
  let settled = false;
  $effect(() => {
    const current = status;
    if (settled && current !== previous) headingElement?.focus();
    if (current !== 'loading') settled = true;
    previous = current;
  });
</script>

<svelte:head>
  <title>{documentTitle(titleText)}</title>
</svelte:head>

{#if header}<SiteHeader />{/if}

<main id="main" tabindex="-1" class="content-measure flow py-8" aria-busy={status === 'loading' || busy || undefined}>
  {#if before !== undefined && (status === 'ok' || status === 'loading')}
    {@render before()}
  {/if}
  <!-- The heading's tabindex is -1 or absent, which svelte-check cannot read from an expression. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <h1 tabindex={headingFocusable ? -1 : undefined} bind:this={headingElement} class="display page-title text-4xl">{headingText}</h1>
  {#if status === 'loading'}
    <p><span class="loading loading-spinner" aria-hidden="true"></span><span class="sr-only">{LOADING}</span></p>
  {:else if status === 'refused'}
    <p>{NOT_FOUND_BODY}</p>
  {:else if status === 'signedOut'}
    <p>{API_REFUSALS.unauthenticated}</p>
    <a href={resolve('login')} class="btn btn-primary">{SIGN_IN_PAGE_LINK}</a>
  {:else if list?.unreachableTitle !== undefined && status === 'unreachable'}
    <Alert tone="error" title={list.unreachableTitle} class="mt-8">
      <p>{list.unreachableMessage}</p>
      {#snippet actions()}
        <button type="button" class="btn" onclick={() => void list.load()}>{RETRY_CONTROL}</button>
      {/snippet}
    </Alert>
  {:else if list !== undefined && status === 'unreachable'}
    <Alert tone="warning">{list.unreachableMessage}</Alert>
    <button type="button" class="btn btn-primary" onclick={() => void list.load()}>{RETRY_CONTROL}</button>
  {:else}
    {#if list?.refreshFailed}
      <Alert tone="warning">{LIST_REFRESH_FAILED}</Alert>
    {/if}
    {@render children()}
  {/if}
</main>
