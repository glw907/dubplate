/**
 * The auth flow's three form endpoints (`internal/auth/handlers.go`).
 * Each answers `{ outcome }` at every status, so an outcome outside the
 * handlers' closed set reads as `failed`, the same as a body with none.
 */
import { isId, isRecord, oneOf, post, type Result } from './request.js';

const AUTH_OUTCOME_LIST = [
  'sent',
  'requested',
  'unknown',
  'failed',
  'rate_limited',
  'invalid_address',
  'too_large',
  'malformed',
  'signed_in',
  'refused',
  'signed_out'
] as const;

/** An outcome the auth handlers answer with. */
export type AuthOutcome = (typeof AUTH_OUTCOME_LIST)[number];

/** The roster's admin contact, as the handlers' `answer.AdminContact` field carries it. */
export interface AdminContact {
  displayName: string;
  address: string;
}

/**
 * One auth answer: its outcome, the admin contact an `unknown` answer may
 * carry, and the submission id a `signed_in` answer may carry.
 */
export interface AuthAnswer {
  outcome: AuthOutcome;
  adminContact: AdminContact | null;
  open: string | null;
}

function adminContactOf(value: unknown): AdminContact | null {
  if (!isRecord(value)) return null;
  const { display_name: displayName, address } = value;
  return typeof displayName === 'string' && typeof address === 'string' ? { displayName, address } : null;
}

function answerOf(body: Record<string, unknown>): AuthAnswer | undefined {
  if (!oneOf(AUTH_OUTCOME_LIST, body.outcome)) return undefined;
  return {
    outcome: body.outcome,
    adminContact: adminContactOf(body.admin_contact),
    open: isId(body.open) ? body.open : null
  };
}

/** Asks for a sign-in link. `open` is the submission the link should open once signed in. */
export function requestLink(address: string, open: string | null): Promise<Result<AuthAnswer>> {
  const form = new URLSearchParams({ address });
  if (open !== null) form.set('open', open);
  return post('request-link', form, answerOf);
}

export function consumeLink(token: string): Promise<Result<AuthAnswer>> {
  return post('consume-link', new URLSearchParams({ token }), answerOf);
}

/**
 * Ends this browser's session. Only a success status carrying
 * `signed_out` counts as `ok`: any other answer may have left the cookie
 * in place, so it reads as `failed` rather than claim the sign-out.
 */
export function signOut(): Promise<Result<null>> {
  return post('sign-out', new URLSearchParams(), (body, ok) => (ok && body.outcome === 'signed_out' ? null : undefined));
}
