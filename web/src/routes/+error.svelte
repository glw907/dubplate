<!--
@component
The client router's own not-found state: the Go mux answers a served
404 itself, so this page renders only when client-side navigation
lands on a path no route matches. It ships as a plain sentence with
no photo, until a photo ships for it, and a link to the
sign-in page as its way onward. The not-found sentence is the one the
admin pages show a non-admin, so the app has one wording for it.
-->
<script lang="ts">
  import { resolve } from '$app/paths';
  import { page } from '$app/state';
  import { documentTitle } from '#lib/copy/title.js';
  import { NOT_FOUND_BODY, SIGN_IN_PAGE_LINK, TITLES } from '#lib/copy/deck.js';

  const notFound = $derived(page.status === 404);
  const heading = $derived(notFound ? TITLES.notFound : TITLES.error);
</script>

<svelte:head>
  <title>{documentTitle(heading)}</title>
</svelte:head>

<main id="main" tabindex="-1" class="content-measure flow py-8">
  <h1 class="display page-title text-4xl">{heading}</h1>
  {#if notFound}<p>{NOT_FOUND_BODY}</p>{/if}
  <p><a href={resolve('login')} class="link link-primary">{SIGN_IN_PAGE_LINK}</a></p>
</main>
