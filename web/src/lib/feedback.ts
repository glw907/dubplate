/**
 * What a page says about a call's result: the deck line, and its tone.
 * The client (`#lib/api`) answers typed results only; this module is
 * where they become words. A tone becomes an alert class in one place,
 * `Alert.svelte`.
 */
import type { AuthAnswer, AuthOutcome } from '#lib/api/auth.js';
import type { Failure, Result } from '#lib/api/request.js';
import { announce } from '#lib/announcer.svelte.js';
import {
  API_DETAILS,
  API_REFUSALS,
  AUTH_OUTCOMES,
  CROSS_ORIGIN_REFUSED,
  GENERIC_FAILURE,
  NETWORK_FAILURE,
  SETTING_INVALID_VALUE,
  unknownAddressLine
} from '#lib/copy/deck.js';

/**
 * How a line reads: `status` reports what happened, `success` that a
 * save or a connection went through, `warning` a failure on the way to
 * the server or on its end, and `error` a refusal of what the person
 * sent.
 */
export type Tone = 'status' | 'success' | 'warning' | 'error';

/** One line to show and announce. */
export interface Feedback {
  text: string;
  tone: Tone;
}

const OUTCOME_TONE: Record<AuthOutcome, Tone> = {
  sent: 'status',
  requested: 'status',
  unknown: 'status',
  rate_limited: 'status',
  signed_in: 'status',
  signed_out: 'status',
  failed: 'warning',
  invalid_address: 'error',
  too_large: 'error',
  malformed: 'error',
  refused: 'error'
};

// Codes that mean the server, not the caller, failed.
const SERVER_SIDE_CODES: readonly string[] = ['internal', 'unavailable', 'canceled'];

/**
 * The line `table` holds for `key`, or `undefined`. The key is the
 * server's open string, so the lookup is an own-property test: a key
 * named after an inherited member (`toString`, `constructor`) has no line.
 */
function lineFor(table: Readonly<Record<string, string>>, key: string): string | undefined {
  return Object.hasOwn(table, key) ? table[key] : undefined;
}

/** The deck line for an auth answer, with the admin named when an `unknown` answer carries one. */
function outcomeText(answer: AuthAnswer): string {
  return answer.outcome === 'unknown' ? unknownAddressLine(answer.adminContact) : AUTH_OUTCOMES[answer.outcome];
}

/** The deck line for a failure: a refusal's detail line, else its code's, else the generic failure. */
export function failureText(failure: Failure): string {
  switch (failure.kind) {
    case 'refused':
      return (
        (failure.detail !== '' ? lineFor(API_DETAILS, failure.detail) : undefined) ??
        lineFor(API_REFUSALS, failure.code) ??
        GENERIC_FAILURE
      );
    case 'cross_origin':
      return CROSS_ORIGIN_REFUSED;
    case 'network_failure':
      return NETWORK_FAILURE;
    case 'failed':
      return GENERIC_FAILURE;
  }
}

/** The refusals that are about a release's address, and not about reaching MusicBrainz to check it. */
const RELEASE_DETAILS: readonly string[] = ['not_a_release_link', 'no_such_release', 'release_weak', 'release_held'];

/**
 * The line for the field that holds a release's address, or null for a
 * failure that is not about the address. `wrongCount` words a release
 * whose tracks don't match.
 */
export function releaseFieldText(failure: Failure, wrongCount: (release: number, upload: number) => string): string | null {
  if (failure.kind !== 'refused') return null;
  if (failure.tracks) return wrongCount(failure.tracks.release, failure.tracks.upload);
  return RELEASE_DETAILS.includes(failure.detail) ? failureText(failure) : null;
}

function failureTone(failure: Failure): Tone {
  // Nothing the member sent is wrong: the album left the library first.
  if (failure.kind === 'refused' && failure.detail === 'album_gone') return 'warning';
  if (failure.kind === 'refused') return SERVER_SIDE_CODES.includes(failure.code) ? 'warning' : 'error';
  return failure.kind === 'cross_origin' ? 'error' : 'warning';
}

/**
 * The line for a refused setting write. A value the server cannot parse
 * answers `invalid_request` with no detail, which the shared line blames
 * on the page, so that case says the value is wrong instead.
 */
export function valueRefusalText(failure: Failure): string {
  return failure.kind === 'refused' && failure.code === 'invalid_request' && failure.detail === ''
    ? SETTING_INVALID_VALUE
    : failureText(failure);
}

export function failureFeedback(failure: Failure): Feedback {
  return { text: failureText(failure), tone: failureTone(failure) };
}

export function authFeedback(result: Result<AuthAnswer>): Feedback {
  if (result.kind !== 'ok') return failureFeedback(result);
  return { text: outcomeText(result.value), tone: OUTCOME_TONE[result.value.outcome] };
}

/** Announces `feedback`: a status or a success politely, a warning or an error assertively. */
export function announceFeedback(feedback: Feedback): void {
  announce(feedback.text, feedback.tone === 'status' || feedback.tone === 'success' ? 'polite' : 'assertive');
}

/** Whether a failure asks for a fresh sign-in. */
export function needsReauthentication(failure: Failure): boolean {
  return failure.kind === 'refused' && failure.code === 'reauthentication_required';
}

/** Whether a failure means the session is gone. */
export function isSignedOut(failure: Failure): boolean {
  return failure.kind === 'refused' && failure.code === 'unauthenticated';
}
