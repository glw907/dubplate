/**
 * Who the app's reader is, as `get_me` answers it (`internal/ops/me.go`).
 * The answer outlives the header that asked, so a move between pages
 * never drops the admin's menu while the next read is on its way. It
 * decides only what the header shows: the server gates every admin page
 * and operation itself.
 */
import { post } from './request.js';

let admin = $state(false);
let latest = 0;
let settled: Promise<void> = Promise.resolve();

/** How long a read may take, which bounds how long a sign-out can wait on one. */
const READ_TIMEOUT_MS = 5_000;

export const me = {
  /** Whether the reader is an admin; false until a read says so. */
  get admin(): boolean {
    return admin;
  }
};

/**
 * Reads who the reader is. A refusal of the reader, such as an ended
 * session's 401, answers that they are no admin. A read that fails any
 * other way, the server's own errors included, keeps the last answer, and
 * one that a later read or {@link forgetMe} overtook changes nothing.
 */
export function readMe(): Promise<void> {
  settled = read(++latest);
  return settled;
}

async function read(turn: number): Promise<void> {
  const result = await post(
    'api/v1/get_me',
    {},
    (body, ok) => (ok && typeof body.admin === 'boolean' ? body.admin : undefined),
    AbortSignal.timeout(READ_TIMEOUT_MS)
  );
  if (turn !== latest) return;
  if (result.kind === 'ok') admin = result.value;
  else if (result.kind === 'refused' && result.status < 500) admin = false;
}

/**
 * Settles once the last read has. Every answer to a signed-in request sets
 * the session cookie afresh, so a sign-out waits for this: an answer landing
 * after the cookie was cleared would sign the member back in.
 */
export function readSettled(): Promise<void> {
  return settled;
}

/** Forgets the reader, whose session has ended. */
export function forgetMe(): void {
  latest++;
  admin = false;
}
