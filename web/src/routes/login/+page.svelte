<!--
@component
The login page: a single column (no photo, until a photo ships for
it), the group's name as the heading. The `h1` is the
served site name, falling back to the deck's own login title when the
site-name meta is absent, so it never renders empty, and it never
changes with an outcome.

The "sent" and "requested" outcomes replace the form with a centered
moment (W7.15): a short slab title plus the full sentence in body copy,
since Alfa Slab is a display face that never sets a full sentence. The
moment's heading takes focus (W7.16), so the moment is never also
announced. An `invalid_address` answer names the field, so the field's
own hint says it and no alert repeats it. The field takes focus, which
reads the hint; a field that already held it, as after Enter, has the
line announced instead. Every other outcome shows an alert beside the
still-editable form, as does the signed-out state a sign-out lands on,
and is announced through the layout's live regions. `main` is the root
layout's skip-link target (W3.6), drawn by `PageShell`.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { page } from '$app/state';
  import Alert from '#lib/components/Alert.svelte';
  import Lockup from '#lib/components/Lockup.svelte';
  import PageShell from '#lib/components/PageShell.svelte';
  import { requestLink, type AuthAnswer, type AuthOutcome } from '#lib/api/auth.js';
  import { isId, type Result } from '#lib/api/request.js';
  import { clearAnnouncements } from '#lib/announcer.svelte.js';
  import { announceFeedback, authFeedback, type Feedback } from '#lib/feedback.js';
  import { AUTH_OUTCOMES, EMAIL_ADDRESS_LABEL, LOGIN_SUBLINE, SENT_ESCAPE_HATCH, TITLES } from '#lib/copy/deck.js';
  import { servedSiteName } from '#lib/copy/title.js';

  const siteName = servedSiteName() || TITLES.login;

  // A sign-out lands here through `goto` with `signedOut` in the page
  // state (`SiteHeader.svelte`), and the page opens on that outcome.
  const signedOut: Result<AuthAnswer> | null = page.state.signedOut
    ? { kind: 'ok', value: { outcome: 'signed_out', adminContact: null, open: null } }
    : null;

  let address = $state('');
  let submitting = $state(false);
  let addressInput = $state<HTMLInputElement | null>(null);
  let momentHeading = $state<HTMLElement | null>(null);
  // Never read into; a fresh answer always replaces the whole object.
  let result = $state.raw<Result<AuthAnswer> | null>(signedOut);
  // Typing clears a server's `invalid_address` mark; a fresh answer sets it again.
  let addressEdited = $state(false);
  // The field's `:user-invalid` state, which reveals the same hint, so
  // the field is marked and described by it whichever check failed. A
  // submit the browser blocks fires `invalid`, not blur, on the field.
  let userInvalid = $state(false);

  const outcome = $derived<AuthOutcome | null>(result?.kind === 'ok' ? result.value.outcome : null);
  const isMoment = $derived(outcome === 'sent' || outcome === 'requested');
  const addressInvalid = $derived(outcome === 'invalid_address' && !addressEdited);
  // The hint names a malformed address; an empty one fails `required` alone.
  const hintShown = $derived(addressInvalid || (userInvalid && address !== ''));
  const feedback = $derived<Feedback | null>(result && !isMoment && outcome !== 'invalid_address' ? authFeedback(result) : null);
  const titleState = $derived(isMoment ? TITLES.loginSent : outcome === 'signed_out' ? TITLES.signedOut : TITLES.login);

  if (signedOut) announceFeedback(authFeedback(signedOut));

  /** The submission id the server's redirect put in the address, for the link to carry. */
  function openedId(): string | null {
    const open = new URLSearchParams(location.search).get('open');
    return isId(open) ? open : null;
  }

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (submitting) return;
    submitting = true;
    // The stale outcome leaves while the request is in flight, so a
    // repeated identical answer visibly arrives again.
    result = null;
    addressEdited = false;
    clearAnnouncements();
    try {
      result = await requestLink(address, openedId());
      await tick();
      if (isMoment) {
        // The form that held focus just unmounted, so focus moves to the
        // moment's heading rather than dropping to <body>.
        momentHeading?.focus();
      } else if (addressInvalid) {
        // A focus move onto the field reads its hint; a field that
        // already has focus fires nothing, so the line is announced.
        if (document.activeElement === addressInput && result) announceFeedback(authFeedback(result));
        else addressInput?.focus();
      } else if (feedback) {
        announceFeedback(feedback);
      }
    } finally {
      submitting = false;
    }
  }

  // The escape hatch back to the form keeps the typed address (W6.11):
  // only the outcome that replaced the form is cleared. Focus moves to
  // the reinstated email field, since the control that had it just
  // unmounted.
  async function useDifferentAddress(): Promise<void> {
    result = null;
    clearAnnouncements();
    await tick();
    addressInput?.focus();
  }
</script>

<PageShell title={titleState} heading={siteName} header={false} headingFocusable={false}>
  {#snippet before()}<Lockup />{/snippet}

  {#if isMoment && result?.kind === 'ok'}
    <section id="outcome">
      <h2 tabindex="-1" bind:this={momentHeading} class="display text-xl">{titleState}</h2>
      <p>{authFeedback(result).text}</p>
      <button type="button" class="link link-primary inline-flex min-h-11 items-center" onclick={useDifferentAddress}
        >{SENT_ESCAPE_HATCH}</button
      >
    </section>
  {:else}
    <p>{LOGIN_SUBLINE}</p>
    <form onsubmit={submit} class="flow">
      <fieldset class="fieldset">
        <legend class="fieldset-legend sr-only">{TITLES.login}</legend>
        <label class="label" for="address">{EMAIL_ADDRESS_LABEL}</label>
        <input
          id="address"
          name="address"
          type="email"
          autocomplete="email"
          required
          class={['input validator', addressInvalid && 'input-error']}
          aria-invalid={addressInvalid || userInvalid ? 'true' : undefined}
          aria-describedby={hintShown ? 'address-hint' : undefined}
          onblur={(event) => (userInvalid = event.currentTarget.matches(':user-invalid'))}
          oninvalid={() => (userInvalid = true)}
          oninput={(event) => {
            addressEdited = true;
            userInvalid = event.currentTarget.matches(':user-invalid');
          }}
          bind:value={address}
          bind:this={addressInput}
        />
        <!-- DaisyUI shows the hint on the field's own :user-invalid; the
             server's refusal shows it through `aria-invalid`. An empty
             field gets none, since `required` alone refuses it. -->
        {#if hintShown}<p id="address-hint" class="validator-hint hidden">{AUTH_OUTCOMES.invalid_address}</p>{/if}
      </fieldset>
      <button type="submit" class="btn btn-primary" aria-disabled={submitting || undefined}>{TITLES.login}</button>
    </form>
    {#if feedback}
      <Alert id="outcome" tone={feedback.tone}>{feedback.text}</Alert>
    {/if}
  {/if}
</PageShell>
