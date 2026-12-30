<!--
@component
The consumption interstitial. It renders a static confirm control on
load and consumes nothing until the control is clicked, so a mail
scanner's GET cannot burn the link. The token comes from
`#lib/auth/link-token.js`, which the client hook filled from the link's
fragment and stripped from the address bar before kit's router read the
URL; this page never reads `location` or kit's `page.url` for it. A
second link opened in the same tab changes only the fragment, and the
page starts over with its token, as on a first load, dropping any answer
still owed to the earlier link. `h1` carries the page's own state
(never the site name, which the login page's heading already is), and
takes focus when the confirm answer moves the page into a terminal state
or a second link starts it over (W7.16), so neither is also announced.
Arriving with no token on a first load is not a transition, so the page
leaves focus where the browser put it.

The `signed_in` state offers one link onward, Continue. When the answer
names a submission it goes to that item on the waiting page, at an
address built here from the page's route and the id. Otherwise it goes to
the upload page: every member's landing, which any signed-in member may
open.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { resolve } from '$app/paths';
  import Alert from '#lib/components/Alert.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import { consumeLink } from '#lib/api/auth.js';
  import { onLinkToken, takeLinkToken } from '#lib/auth/link-token.js';
  import { clearAnnouncements } from '#lib/announcer.svelte.js';
  import { announceFeedback, authFeedback, type Feedback } from '#lib/feedback.js';
  import { AUTH_OUTCOMES, CONTINUE_LINK, INTERSTITIAL_CONTROL, INTERSTITIAL_STATEMENT, LINK_TOKEN_MISSING, REFUSED_LINK, TITLES } from '#lib/copy/deck.js';

  type Terminal = 'signed_in' | 'refused' | 'missing';

  let token = $state<string | null>(null);
  let terminal = $state<Terminal | null>(null);
  let open = $state<string | null>(null);
  // Never read into; a fresh answer always replaces the whole object.
  let pending = $state.raw<Feedback | null>(null);
  let submitting = $state(false);
  let heading = $state<HTMLElement | null>(null);
  // Bumped by each start-over, so an answer to an earlier link's confirm
  // that lands afterwards changes nothing.
  let attempt = 0;

  /** Puts the page in its first-load state for whatever token the hook holds. */
  function startOver(): void {
    attempt += 1;
    token = takeLinkToken();
    terminal = token === null ? 'missing' : null;
    open = null;
    pending = null;
    submitting = false;
  }

  startOver();

  $effect(() =>
    onLinkToken(async () => {
      startOver();
      clearAnnouncements();
      // W7.16: a second link changes the page under whoever is on it, with
      // no page load to announce it, so focus moves to the heading. The
      // blur makes a heading that already held focus read again.
      await tick();
      heading?.blur();
      heading?.focus();
    })
  );

  const headingText = $derived(
    terminal === 'signed_in' ? TITLES.loginLinkSignedIn : terminal === null ? TITLES.loginLink : TITLES.loginLinkRefused
  );

  const onward = $derived(open === null ? resolve('upload') : `${resolve('waiting')}?open=${open}`);

  async function confirmSignIn(): Promise<void> {
    if (submitting || token === null) return;
    const mine = attempt;
    submitting = true;
    pending = null;
    try {
      const result = await consumeLink(token);
      if (mine !== attempt) return;
      const answer = result.kind === 'ok' ? result.value : null;
      if (answer?.outcome === 'signed_in' || answer?.outcome === 'refused') {
        terminal = answer.outcome;
        open = answer.open;
        clearAnnouncements();
        // W7.16: the answer is the async transition, so focus moves to
        // the terminal heading once it has rendered.
        await tick();
        heading?.focus();
      } else {
        pending = authFeedback(result);
        announceFeedback(pending);
      }
    } finally {
      if (mine === attempt) submitting = false;
    }
  }
</script>

<PageShell title={headingText} header={false} bind:headingElement={heading}>
  {#if terminal === 'signed_in'}
    <p id="outcome">{AUTH_OUTCOMES.signed_in}</p>
    <a href={onward} class="btn btn-primary">{CONTINUE_LINK}</a>
  {:else if terminal === 'refused'}
    <p id="outcome">
      {REFUSED_LINK.before}<a href={resolve('login')} class="link link-primary">{REFUSED_LINK.linkText}</a
      >{REFUSED_LINK.after}
    </p>
  {:else if terminal === 'missing'}
    <p id="outcome">{LINK_TOKEN_MISSING}</p>
  {:else}
    <p>{INTERSTITIAL_STATEMENT}</p>
    <button type="button" class="btn btn-primary" aria-disabled={submitting || undefined} onclick={confirmSignIn}
      >{INTERSTITIAL_CONTROL}</button
    >
    {#if pending}
      <Alert id="outcome" tone={pending.tone}>{pending.text}</Alert>
    {/if}
  {/if}
</PageShell>
