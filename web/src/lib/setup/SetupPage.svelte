<!--
@component
The one setup page template, "Set up <service>", by the visual identity
spec's setup-page rule: the back link, the title and purpose, the
sign-in check, the source's note, the numbered steps, then "Connect it".
Every service renders through it from its entry in `./services.ts`.

The browser checks each value's shape before anything is sent: the
masked dots a hidden secret shows, or any other wrong shape, is an error
at its field and no request leaves. The server then checks the values
with the service and saves them only on its yes, so a refusal shows an
error alert above the fields and a too-old sign-in shows the sign-in
alert there, with what was typed kept. A save returns to "Covers and
photos" with the source named; a removal returns there too. A saved
token is never read back, so the fields always start empty.

It is the page's body only. The route renders it inside `PageShell`
with `setup` as the shell's list, so the shell owns the back link, the
heading, the head title, and every status but `ok`.
-->
<script lang="ts">
  import { tick } from 'svelte';
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import Alert from '#lib/components/Alert.svelte';
  import { REAUTH_SIGN_IN } from '#lib/copy/deck.js';
  import { READ_TERMS } from '#lib/copy/covers.js';
  import {
    CONNECT_HEADING,
    DOTS_ERROR,
    FRESH_BODY,
    FRESH_HEAD,
    REDIRECT_ADDRESS,
    REMOVE_TOKEN,
    SAVE_AND_CHECK,
    SETUP_CANCEL
  } from '#lib/copy/setup.js';
  import CopyField from './CopyField.svelte';
  import ExternalLink from './ExternalLink.svelte';
  import StepText from './StepText.svelte';
  import { SERVICES, shapeProblem, type Field, type FieldName, type Service, type ShapeProblem } from './services.js';
  import type { Setup } from './setup.svelte.js';

  interface Props {
    service: Service;
    /** The controller the route built for `service`, which the shell has read. */
    setup: Setup;
  }

  let { service, setup }: Props = $props();

  // The route keys the page on the service, so one instance serves one.
  // svelte-ignore state_referenced_locally
  const details = SERVICES[service];

  const coversHref = resolve('covers-and-photos');

  let values = $state<Partial<Record<FieldName, string>>>({});
  let problems = $state<Partial<Record<FieldName, ShapeProblem>>>({});

  // An admin who signed in again in another tab comes back to this one,
  // so the sign-in check reads again when the tab shows.
  // A recheck that clears a sign-in alert unmounts its link, which may
  // hold focus; focus then goes to the first field rather than `body`.
  async function onVisibilityChange(): Promise<void> {
    if (document.visibilityState !== 'visible') return;
    const focused = document.activeElement;
    const held = focused?.closest('[data-sign-in-alert]') != null;
    await setup.recheck();
    await tick();
    if (held && !focused?.isConnected) document.getElementById(fieldId(details.fields[0]))?.focus();
  }

  function fieldId(field: Field): string {
    return `${service}-${field.name.replaceAll('_', '-')}`;
  }

  function errorText(field: Field): string | null {
    const problem = problems[field.name];
    if (problem === 'dots') return DOTS_ERROR;
    if (problem === 'shape') return field.hint;
    return null;
  }

  // A pasted value often carries a space or a line break at an end, which
  // no token holds, so each value is trimmed before its check.
  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (locked) return;
    const trimmed: Record<string, string> = {};
    const found: Partial<Record<FieldName, ShapeProblem>> = {};
    for (const field of details.fields) {
      const value = (values[field.name] ?? '').trim();
      trimmed[field.name] = value;
      found[field.name] = shapeProblem(field, value);
    }
    problems = found;
    const first = details.fields.find((field) => found[field.name] !== null);
    if (first !== undefined) {
      document.getElementById(fieldId(first))?.focus();
      return;
    }
    await finish(await setup.save(trimmed), `${coversHref}?connected=${encodeURIComponent(service)}`);
  }

  // A write's yes leaves for "Covers and photos". A no leaves its outcome
  // above the fields, which an alert role or the live region announces,
  // so focus stays on the control that was pressed.
  // Once a write succeeds the page is leaving, and a press during the
  // navigation must not send the write again.
  let leaving = $state(false);
  const locked = $derived(setup.busy || leaving);

  async function finish(done: boolean, href: string): Promise<void> {
    if (!done) return;
    leaving = true;
    try {
      await goto(href);
    } catch {
      // A navigation that failed or was replaced leaves the page in use.
      leaving = false;
    }
  }

  async function remove(): Promise<void> {
    if (locked) return;
    await finish(await setup.remove(), coversHref);
  }
</script>

{#snippet titledAlert(tone: 'warning' | 'error', role: 'alert' | undefined, head: string, body: string, signIn: boolean)}
  <div
    {role}
    data-sign-in-alert={signIn || undefined}
    class={[
      'alert alert-soft grid-flow-row grid-cols-1 justify-items-start gap-2 text-start',
      tone === 'warning' ? 'alert-warning' : 'alert-error'
    ]}
  >
    <p class={['font-semibold', tone === 'warning' ? 'text-ink-warning' : 'text-ink-error']}>{head}</p>
    <p class="text-sm [text-wrap:pretty]">{body}</p>
    {#if signIn}
      <ExternalLink href={resolve('login')} class="btn btn-primary">{REAUTH_SIGN_IN}</ExternalLink>
    {/if}
  </div>
{/snippet}

<svelte:document onvisibilitychange={() => void onVisibilityChange()} />

<p class="[text-wrap:pretty]">{details.purpose}</p>

{#if !setup.fresh && setup.outcome?.kind !== 'reauthenticate'}
  {@render titledAlert('warning', undefined, FRESH_HEAD, FRESH_BODY, true)}
{/if}

<div class="rounded-box bg-base-200 flow p-4 text-sm [--flow-space:.25rem]">
  <p class="[text-wrap:pretty]">{details.terms}</p>
  <ExternalLink href={details.termsUrl} class="link inline-flex min-h-11 items-center">{READ_TERMS}</ExternalLink>
</div>

<section class="flow mt-10 [--flow-space:.5rem]" aria-labelledby="setup-steps">
  <h2 id="setup-steps" class="display text-2xl">{details.stepsHeading}</h2>
  <!-- Preflight's list-style: none makes Safari drop the list's semantics, and the numbers are hidden. -->
  <ol role="list" class="divide-base-300 border-base-300 divide-y border-y">
    {#each details.steps as step, i (i)}
      <li class="grid grid-cols-[2ch_minmax(0,1fr)] gap-x-3 py-3">
        <span class="list-number leading-6" aria-hidden="true">{i + 1}</span>
        <div class="flow [--flow-space:.5rem] [text-wrap:pretty]">
          <p><StepText text={step.text} href={step.href} /></p>
          {#if step.copy}
            <CopyField value={step.copy} label={REDIRECT_ADDRESS} />
          {/if}
          {#if step.note}
            <p class="text-sm opacity-80"><StepText text={step.note} /></p>
          {/if}
          {#if step.warning}
            <div role="note" class="alert alert-soft alert-warning px-3 py-2 text-sm">
              <span><StepText text={step.warning} /></span>
            </div>
          {/if}
        </div>
      </li>
    {/each}
  </ol>
</section>

<section class="flow mt-10 [--flow-space:.75rem]" aria-labelledby="setup-connect">
  <h2 id="setup-connect" class="display text-2xl">{CONNECT_HEADING}</h2>
  {#if setup.outcome?.kind === 'refused'}
    {@render titledAlert('error', 'alert', details.refused.head, details.refused.body, false)}
  {:else if setup.outcome?.kind === 'reauthenticate'}
    {@render titledAlert('warning', 'alert', FRESH_HEAD, FRESH_BODY, true)}
  {:else if setup.outcome?.kind === 'failed'}
    <Alert tone={setup.outcome.feedback.tone}>{setup.outcome.feedback.text}</Alert>
  {/if}
  <form class="flow [--flow-space:1rem]" novalidate onsubmit={(event) => void submit(event)}>
    {#each details.fields as field (field.name)}
      {@const id = fieldId(field)}
      {@const error = errorText(field)}
      <!-- The hint sits outside the label, so the field's name is its label alone and the hint is its description. -->
      <div class="flex flex-col gap-1">
        <label class="font-semibold" for={id}>{field.label}</label>
        <input
          {id}
          type={field.secret ? 'password' : 'text'}
          class={['input w-full sm:max-w-md', error !== null && 'input-error']}
          autocomplete="off"
          spellcheck="false"
          aria-invalid={error !== null || undefined}
          aria-describedby="{id}-note"
          data-1p-ignore
          data-lpignore="true"
          data-bwignore
          data-protonpass-ignore
          data-form-type="other"
          bind:value={values[field.name]}
          oninput={() => (problems[field.name] = null)}
        />
        {#if error !== null}
          <span id="{id}-note" class="text-ink-error text-sm font-semibold">{error}</span>
        {:else}
          <span id="{id}-note" class="text-sm opacity-80">{field.hint}</span>
        {/if}
      </div>
    {/each}
    <div class="flex flex-wrap gap-2">
      <button type="submit" class="btn btn-primary" aria-disabled={locked || undefined}
        >{#if setup.busy}<span class="loading loading-spinner loading-sm" aria-hidden="true"></span>{/if}{SAVE_AND_CHECK}</button
      >
      <a class="btn btn-ghost" href={coversHref}>{SETUP_CANCEL}</a>
      {#if setup.saved}
        <button type="button" class="btn" aria-disabled={locked || undefined} onclick={() => void remove()}
          >{REMOVE_TOKEN}</button
        >
      {/if}
    </div>
  </form>
</section>
