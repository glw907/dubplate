<!--
@component
What should happen to an album MusicBrainz didn't match: the choices, then
the fields of the one picked and its send button, which isn't there before
a choice. `moves` holds what each choice does, and each answers its
failure or null. The page moves focus after a null, since the form leaves
with its answer: a member's form calls `onsettled` for that, and an
admin's page does it before the move answers.

A member asks an admin or cancels, where an admin sends the album back or
turns it away. Both of the admin's need a note, and turning it away asks
first in a dialog here. A refusal that wants a fresh sign-in keeps what
was typed and offers to send it again without asking twice.

A refusal about a field shows under it and takes focus there, with what
was typed kept, and goes on the next change to the field. Any other
failure shows as a notice over the button and leaves focus where it is.
A send on its way keeps its button's words and focus, and ignores a
second press. Canceling sends nothing itself: `moves.cancel` asks first,
and gets the button that focus returns to.
-->
<script lang="ts">
  import { tick, untrack } from 'svelte';
  import type { Notice } from '#lib/admin/admin-list.svelte.js';
  import type { EnteredKind } from '#lib/api/queue.js';
  import type { UnlistedNames } from '#lib/api/submissions.js';
  import type { Failure } from '#lib/api/request.js';
  import ChoiceGroup, { type Choice } from '#lib/components/ChoiceGroup.svelte';
  import ConfirmDialog from '#lib/components/ConfirmDialog.svelte';
  import ExternalLink from '#lib/components/ExternalLink.svelte';
  import Field from '#lib/components/Field.svelte';
  import WriteNotice from '#lib/components/WriteNotice.svelte';
  import { API_DETAILS } from '#lib/copy/deck.js';
  import { DECIDE } from '#lib/copy/decide.js';
  import { NAMES, SOURCE } from '#lib/copy/upload.js';
  import { announce } from '#lib/announcer.svelte.js';
  import { announceFeedback, failureFeedback, failureText, needsReauthentication, releaseFieldText } from '#lib/feedback.js';
  import { releaseSearch } from '#lib/release.js';
  import EnteredKindField from './EnteredKindField.svelte';

  type Sent = Promise<Failure | null>;

  interface EitherMoves {
    release: (address: string) => Sent;
    unlisted: (names: UnlistedNames) => Sent;
  }

  /** Someone deciding on their own upload. */
  interface Member {
    who: 'member';
    uploader?: undefined;
    title?: undefined;
    holdDays?: undefined;
    moves: EitherMoves & {
      ask: (note: string) => Sent;
      cancel: (opener: HTMLElement) => void;
    };
    onsettled: () => void;
  }

  /** An admin deciding on someone else's. */
  interface Admin {
    who: 'admin';
    /** The display name of the member who uploaded it. */
    uploader: string;
    /** The album as its row names it, for the dialog, or empty when it has no name. */
    title: string;
    /** The days that member has to act on an album sent back. */
    holdDays: number;
    moves: EitherMoves & {
      back: (note: string) => Sent;
      reject: (note: string) => Sent;
    };
    onsettled?: undefined;
  }

  type Props = (Member | Admin) & {
    /** Prefixes every control's id, so it is unique on the page. */
    id: string;
    /** The id of the album's names, which names the form and describes each button. */
    nameId: string;
    /** The upload's names so far, for the search and the names form. */
    artist: string;
    album: string;
    year?: number | null;
    /** The kind already given, or undefined when nobody gave one. */
    kind?: EnteredKind;
    /** Whether an answer is on its way. */
    busy: boolean;
    onclose: () => void;
  };

  // `const` lets `who` tell the two kinds of moves apart.
  const { id, nameId, who, uploader, title, holdDays, artist, album, year = null, kind, busy, moves, onsettled, onclose }: Props = $props();

  type Move = keyof Member['moves'] | keyof Admin['moves'];
  type FieldName = 'release' | 'artist' | 'album' | 'year' | 'note';

  /** In the order they are drawn, which is the order an error takes focus in. */
  const FIELDS: readonly FieldName[] = ['release', 'artist', 'album', 'year', 'note'];
  const YEAR = /^\d{4}$/;

  interface Option extends Choice {
    value: Move;
    /** The words on its send button. */
    send: string;
    /** The note it takes. One with a `blank` line needs the note, and says so when it is empty. */
    note?: { label: string; hint: string; blank?: string };
  }

  const choices = $derived<Option[]>([
    { value: 'release', label: DECIDE.release, description: DECIDE.releaseMeans, send: DECIDE.releaseSend },
    {
      value: 'unlisted',
      label: DECIDE.unlisted,
      description: who === 'member' ? DECIDE.unlistedMeans : DECIDE.unlistedWhere,
      send: DECIDE.unlistedSend
    },
    ...(who === 'member'
      ? ([
          {
            value: 'ask',
            label: DECIDE.ask,
            description: DECIDE.askMeans,
            send: DECIDE.askSend,
            note: { label: DECIDE.askField, hint: DECIDE.askHint }
          },
          { value: 'cancel', label: DECIDE.cancel, description: DECIDE.cancelMeans, send: DECIDE.cancel }
        ] as const)
      : ([
          {
            value: 'back',
            label: DECIDE.back(uploader),
            description: DECIDE.backMeans,
            send: DECIDE.back(uploader),
            note: { label: DECIDE.noteFor(uploader), hint: DECIDE.backHint(uploader, holdDays), blank: DECIDE.backBlank(uploader) }
          },
          {
            value: 'reject',
            label: DECIDE.reject,
            description: DECIDE.rejectMeans,
            send: DECIDE.reject,
            note: { label: DECIDE.noteFor(uploader), hint: DECIDE.rejectHint(uploader), blank: DECIDE.rejectBlank(uploader) }
          }
        ] as const))
  ]);

  let picked = $state<string>();
  const choice = $derived(choices.find((c) => c.value === picked));
  const move = $derived(choice?.value);
  // The names fill the form once: a refresh must not write over what was typed.
  let typed = $state(untrack(() => ({ release: '', artist, album, year: year === null ? '' : String(year), note: '' })));
  let pickedKind = $state(untrack(() => kind));
  let errors = $state<Partial<Record<FieldName, string>>>({});
  let notice = $state<Notice | null>(null);
  let sender = $state<HTMLButtonElement | null>(null);
  /** Whether the dialog is asking about turning the album away. */
  let asking = $state(false);

  const search = $derived(releaseSearch(artist, album));

  /** The field a refusal is about and its line, or null for one no field explains. */
  function fieldError(failure: Failure): Partial<Record<FieldName, string>> | null {
    if (failure.kind !== 'refused') return null;
    if (move === 'release') {
      const line = releaseFieldText(failure, (release, upload) => DECIDE.wrongCount(release, upload, uploader ?? null));
      return line === null ? null : { release: line };
    }
    if (failure.detail.endsWith('_entered_artist')) return { artist: failureText(failure) };
    if (failure.detail.endsWith('_entered_album')) return { album: failureText(failure) };
    return failure.detail === 'entered_year' ? { year: failureText(failure) } : null;
  }

  /** What is wrong with the fields before anything is sent. */
  function check(): Partial<Record<FieldName, string>> {
    if (move === 'release') return typed.release.trim() === '' ? { release: API_DETAILS.not_a_release_link } : {};
    const blank = choice?.note?.blank;
    if (blank !== undefined && typed.note.trim() === '') return { note: blank };
    if (move !== 'unlisted') return {};
    const found: Partial<Record<FieldName, string>> = {};
    const year = typed.year.trim();
    if (typed.artist.trim() === '') found.artist = API_DETAILS.blank_entered_artist;
    if (typed.album.trim() === '') found.album = API_DETAILS.blank_entered_album;
    if (year !== '' && (!YEAR.test(year) || Number(year) < 1000)) found.year = API_DETAILS.entered_year;
    return found;
  }

  function send(): Sent {
    if (move === 'release') return moves.release(typed.release);
    if (who === 'member' && move === 'ask') return moves.ask(typed.note);
    if (who === 'admin' && (move === 'back' || move === 'reject')) return moves[move](typed.note);
    const year = typed.year.trim();
    return moves.unlisted({
      enteredArtist: typed.artist,
      enteredAlbum: typed.album,
      ...(year !== '' && { enteredYear: Number(year) }),
      ...(pickedKind !== undefined && { enteredKind: pickedKind })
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
    if (who === 'member' && move === 'cancel') {
      if (event.submitter instanceof HTMLElement) moves.cancel(event.submitter);
      return;
    }
    await attempt(move === 'reject');
  }

  /** Sends the choice once its fields are right, or opens the dialog first when `ask` is set. */
  async function attempt(ask: boolean): Promise<void> {
    if (busy) return;
    notice = null;
    const found = check();
    if (Object.keys(found).length > 0) {
      await showErrors(found);
      return;
    }
    errors = {};
    if (ask) {
      asking = true;
      return;
    }
    const failure = await send();
    if (failure === null) {
      onsettled?.();
      return;
    }
    const refused = fieldError(failure);
    if (refused) {
      await showErrors(refused);
      return;
    }
    notice = { ...failureFeedback(failure), reauthenticate: needsReauthentication(failure) ? { retry } : null };
    announceFeedback(notice);
  }

  // The notice leaves with its button, so focus goes to the one that stays.
  function retry(): Promise<void> {
    sender?.focus();
    return attempt(false);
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

{#snippet noteField({ label, hint, blank }: NonNullable<Option['note']>)}
  <Field id={`${id}-note`} {label} marker={blank === undefined ? SOURCE.optional : ''} {hint} notesFirst error={errors.note}>
    {#snippet control(describedBy)}
      <textarea
        id={`${id}-note`}
        class="textarea w-full"
        rows="3"
        maxlength="1000"
        readonly={busy}
        value={typed.note}
        oninput={(event) => edit('note', event.currentTarget.value)}
        aria-required={blank === undefined ? undefined : 'true'}
        aria-invalid={errors.note ? 'true' : undefined}
        aria-describedby={describedBy}
      ></textarea>
    {/snippet}
  </Field>
{/snippet}

{#snippet field(name: Exclude<FieldName, 'note'>, label: string, input: { hint?: string; placeholder?: string } = {})}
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
  <ChoiceGroup legend={DECIDE.legend} name={`${id}-move`} {choices} disabled={busy} bind:value={() => picked, repick} />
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
      <EnteredKindField id={`${id}-kind`} kind={pickedKind} disabled={busy} onpick={(kind) => (pickedKind = kind)} />
    </div>
    <p class="opacity-80">{DECIDE.unlistedNames}</p>
  {:else if choice?.note}
    {@render noteField(choice.note)}
  {/if}
  <WriteNotice {notice} id={`${id}-notice`} />
  <div class="flex flex-wrap gap-2 pt-1">
    {#if move !== undefined}
      <button
        type="submit"
        bind:this={sender}
        class={['btn', move === 'cancel' || move === 'reject' ? 'btn-error btn-outline' : 'btn-primary']}
        aria-describedby={nameId}
        aria-disabled={busy}
      >
        {#if busy}<span class="loading loading-spinner loading-sm" aria-hidden="true"></span>{/if}{choice?.send}
      </button>
    {/if}
    <button type="button" class="btn btn-ghost" aria-describedby={nameId} aria-disabled={busy} onclick={() => !busy && onclose()}>{DECIDE.close}</button>
  </div>
</form>

{#if who === 'admin'}
  <ConfirmDialog
    question={asking ? DECIDE.rejectAsk(title) : null}
    text={DECIDE.rejectText(uploader)}
    confirmLabel={DECIDE.reject}
    opener={sender}
    onconfirm={() => void attempt(false)}
    onclose={() => (asking = false)}
  />
{/if}
