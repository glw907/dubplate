<!--
@component
What should happen to an album MusicBrainz didn't match: the choices, then
the fields of the one picked and its send button, which isn't there before
a choice. `moves` holds what each choice does, and each answers its
failure or null. The form then calls `onsettled`, and the page moves
focus, since the form leaves with its answer.

A refusal about a field shows under it and takes focus there, with what
was typed kept, and goes on the next change to the field. Any other
failure shows as a notice over the button and leaves focus where it is.
A send on its way keeps its button's words and focus, and ignores a
second press. Canceling sends nothing itself: `moves.cancel` asks first,
and gets the button that focus returns to.
-->
<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { UnlistedNames } from '#lib/api/submissions.js';
  import type { Failure } from '#lib/api/request.js';
  import ChoiceGroup, { type Choice } from '#lib/components/ChoiceGroup.svelte';
  import ExternalLink from '#lib/components/ExternalLink.svelte';
  import Field from '#lib/components/Field.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { API_DETAILS } from '#lib/copy/deck.js';
  import { DECIDE } from '#lib/copy/decide.js';
  import { NAMES, SOURCE } from '#lib/copy/upload.js';
  import { announce } from '#lib/announcer.svelte.js';
  import { announceFeedback, failureFeedback, failureText, type Feedback } from '#lib/feedback.js';

  interface Props {
    /** Prefixes every control's id, so it is unique on the page. */
    id: string;
    /** The id of the album's names, which names the form and describes each button. */
    nameId: string;
    /** Who is deciding: a member decides on their own upload, and an admin on someone else's. */
    who: 'member' | 'admin';
    /** The names the upload's files gave it, for the search and the names form. */
    artist: string;
    album: string;
    /** Whether an answer is on its way. */
    busy: boolean;
    moves: {
      release: (address: string) => Promise<Failure | null>;
      unlisted: (names: UnlistedNames) => Promise<Failure | null>;
      ask: (note: string) => Promise<Failure | null>;
      cancel: (opener: HTMLElement) => void;
    };
    onsettled: () => void;
    onclose: () => void;
  }

  let { id, nameId, who, artist, album, busy, moves, onsettled, onclose }: Props = $props();

  type Move = keyof Props['moves'];
  type FieldName = 'release' | 'artist' | 'album' | 'year';

  /** In the order they are drawn, which is the order an error takes focus in. */
  const FIELDS: readonly FieldName[] = ['release', 'artist', 'album', 'year'];
  /** The refusals that are about the address, and not about reaching MusicBrainz to check it. */
  const RELEASE_DETAILS: readonly string[] = ['not_a_release_link', 'no_such_release', 'release_weak', 'release_held'];
  const YEAR = /^\d{4}$/;

  const CHOICES = [
    { value: 'release', label: DECIDE.release, description: DECIDE.releaseMeans, send: DECIDE.releaseSend },
    { value: 'unlisted', label: DECIDE.unlisted, description: DECIDE.unlistedMeans, send: DECIDE.unlistedSend },
    { value: 'ask', label: DECIDE.ask, description: DECIDE.askMeans, send: DECIDE.askSend },
    { value: 'cancel', label: DECIDE.cancel, description: DECIDE.cancelMeans, send: DECIDE.cancel }
  ] as const satisfies readonly (Choice & { value: Move; send: string })[];

  let picked = $state<string>();
  const choice = $derived(CHOICES.find((c) => c.value === picked));
  const move = $derived(choice?.value);
  // The names fill the form once: a refresh must not write over what the member typed.
  let typed = $state(untrack(() => ({ release: '', artist, album, year: '' })));
  let note = $state('');
  let errors = $state<Partial<Record<FieldName, string>>>({});
  let notice = $state<Feedback | null>(null);

  const search = $derived(`https://musicbrainz.org/search?type=release&query=${encodeURIComponent(`${artist} ${album}`.trim())}`);

  /** The field a refusal is about and its line, or null for one no field explains. */
  function fieldError(failure: Failure): Partial<Record<FieldName, string>> | null {
    if (failure.kind !== 'refused') return null;
    if (move === 'release') {
      if (failure.tracks) return { release: DECIDE.wrongCount(failure.tracks.release, failure.tracks.upload) };
      return RELEASE_DETAILS.includes(failure.detail) ? { release: failureText(failure) } : null;
    }
    if (failure.detail.endsWith('_entered_artist')) return { artist: failureText(failure) };
    if (failure.detail.endsWith('_entered_album')) return { album: failureText(failure) };
    return failure.detail === 'entered_year' ? { year: failureText(failure) } : null;
  }

  /** What is wrong with the fields before anything is sent. */
  function check(): Partial<Record<FieldName, string>> {
    if (move === 'release') return typed.release.trim() === '' ? { release: API_DETAILS.not_a_release_link } : {};
    if (move !== 'unlisted') return {};
    const found: Partial<Record<FieldName, string>> = {};
    const year = typed.year.trim();
    if (typed.artist.trim() === '') found.artist = API_DETAILS.blank_entered_artist;
    if (typed.album.trim() === '') found.album = API_DETAILS.blank_entered_album;
    if (year !== '' && (!YEAR.test(year) || Number(year) < 1000)) found.year = API_DETAILS.entered_year;
    return found;
  }

  function send(): Promise<Failure | null> {
    if (move === 'release') return moves.release(typed.release);
    if (move === 'ask') return moves.ask(note);
    const year = typed.year.trim();
    return moves.unlisted({
      enteredArtist: typed.artist,
      enteredAlbum: typed.album,
      ...(year !== '' && { enteredYear: Number(year) })
    });
  }

  async function showErrors(found: Partial<Record<FieldName, string>>): Promise<void> {
    errors = found;
    await tick();
    const first = FIELDS.find((name) => found[name]);
    if (!first) return;
    // Enter in the field leaves focus where it was, and nothing else would read the error out.
    announce(found[first] ?? '', 'assertive');
    document.getElementById(`${id}-${first}`)?.focus();
  }

  async function submit(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    if (busy || move === undefined) return;
    // Enter on a radio submits too, and the radios are disabled while the answer is out.
    if (event.submitter instanceof HTMLElement && document.activeElement?.matches('input[type="radio"]')) event.submitter.focus();
    if (move === 'cancel') {
      if (event.submitter instanceof HTMLElement) moves.cancel(event.submitter);
      return;
    }
    notice = null;
    const found = check();
    if (Object.keys(found).length > 0) {
      await showErrors(found);
      return;
    }
    errors = {};
    const failure = await send();
    if (failure === null) {
      onsettled();
      return;
    }
    const refused = fieldError(failure);
    if (refused) {
      await showErrors(refused);
      return;
    }
    notice = failureFeedback(failure);
    announceFeedback(notice);
  }

  // A line about one choice says nothing of the next.
  function repick(choice: string | undefined): void {
    picked = choice;
    errors = {};
    notice = null;
  }

  function edit(name: FieldName, value: string): void {
    typed[name] = value;
    delete errors[name];
  }
</script>

{#snippet field(name: FieldName, label: string, input: { hint?: string; placeholder?: string } = {})}
  <Field id={`${id}-${name}`} {label} marker={name === 'year' ? SOURCE.optional : ''} hint={input.hint} hintFirst error={errors[name]}>
    {#snippet control(describedBy)}
      <input
        id={`${id}-${name}`}
        type="text"
        class={['input', name === 'year' ? 'w-32' : 'w-full']}
        inputmode={name === 'year' ? 'numeric' : name === 'release' ? 'url' : undefined}
        maxlength={name === 'year' ? 4 : undefined}
        placeholder={input.placeholder}
        autocomplete="off"
        readonly={busy}
        value={typed[name]}
        oninput={(event) => edit(name, event.currentTarget.value)}
        aria-invalid={errors[name] ? 'true' : undefined}
        aria-describedby={describedBy}
      />
    {/snippet}
  </Field>
{/snippet}

<form class="flow flow-row" aria-labelledby={nameId} novalidate onsubmit={(event) => void submit(event)}>
  <ChoiceGroup legend={DECIDE.legend} name={`${id}-move`} choices={[...CHOICES]} disabled={busy} bind:value={() => picked, repick} />
  {#if move === 'release'}
    <div class="max-w-md">
      {@render field('release', DECIDE.releaseField, { hint: DECIDE.releaseHint, placeholder: DECIDE.releaseExample })}
    </div>
    <p><ExternalLink href={search} class="link link-target">{DECIDE.releaseSearch}</ExternalLink></p>
    {#if who === 'member'}<p class="opacity-80">{DECIDE.releaseMissing}</p>{/if}
  {:else if move === 'unlisted'}
    <div class="grid gap-4 @md:grid-cols-2">
      {@render field('artist', NAMES.artist)}
      {@render field('album', NAMES.album)}
      {@render field('year', NAMES.year)}
    </div>
    <p class="opacity-80">{DECIDE.unlistedNames}</p>
  {:else if move === 'ask'}
    <Field id={`${id}-note`} label={DECIDE.askField} marker={SOURCE.optional} hint={DECIDE.askHint} notesFirst>
      {#snippet control(describedBy)}
        <textarea id={`${id}-note`} class="textarea w-full" rows="3" maxlength="1000" readonly={busy} bind:value={note} aria-describedby={describedBy}></textarea>
      {/snippet}
    </Field>
  {/if}
  <WriteNotice {notice} id={`${id}-notice`} />
  <div class="flex flex-wrap gap-2 pt-1">
    {#if move !== undefined}
      <button
        type="submit"
        class={['btn', move === 'cancel' ? 'btn-error btn-outline' : 'btn-primary']}
        aria-describedby={nameId}
        aria-disabled={busy}
      >
        {#if busy}<span class="loading loading-spinner loading-sm" aria-hidden="true"></span>{/if}{choice?.send}
      </button>
    {/if}
    <button type="button" class="btn btn-ghost" aria-describedby={nameId} aria-disabled={busy} onclick={() => !busy && onclose()}>{DECIDE.close}</button>
  </div>
</form>
