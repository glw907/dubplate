/**
 * Who the app's reader is, as `get_me` answers it (`internal/ops/me.go`).
 * The answer outlives the header that asked, so a move between pages
 * never drops the reader's name or the admin's links while the next read
 * is on its way. It decides only what the header shows: the server gates
 * every admin page and operation itself.
 */
import { signOut } from './auth.js';
import { readReader, type Reader } from './notes.js';
import type { Result } from './request.js';

const UNREAD: Reader = { name: '', admin: false };

let reader = $state.raw(UNREAD);
let answered = $state(false);
let latest = 0;
let ending = false;
/** Settles once every read sent so far has. */
let settled: Promise<void> = Promise.resolve();

/** How long a read may take, which bounds how long a sign-out can wait on one. */
const READ_TIMEOUT_MS = 5_000;

export const me = {
  /** The reader's display name; empty until a read gives it. */
  get name(): string {
    return reader.name;
  },
  /** Whether a read has ended, with an answer or without one. Until it has, an empty name says nothing. */
  get answered(): boolean {
    return answered;
  },
  /** Whether the reader is an admin; false until a read says so. */
  get admin(): boolean {
    return reader.admin;
  },
  /** Whether what waits is the reader's to decide, which the server says by counting it for them. */
  get decides(): boolean {
    return reader.waiting !== undefined;
  },
  /** How many things wait on the reader; 0 for one who decides nothing. */
  get waiting(): number {
    return reader.waiting ?? 0;
  }
};

/**
 * Reads who the reader is. A refusal of the reader, such as an ended
 * session's 401, forgets their name and that they are an admin. A read
 * that fails any other way, the server's own errors included, keeps the
 * last answer, and one that a later read overtook changes nothing. A read
 * asked for while the session is ending is not sent.
 */
export function readMe(): void {
  if (ending) return;
  settled = both(settled, read(++latest));
}

async function both(earlier: Promise<void>, later: Promise<void>): Promise<void> {
  await Promise.all([earlier, later]);
}

async function read(turn: number): Promise<void> {
  const result = await readReader(AbortSignal.timeout(READ_TIMEOUT_MS));
  if (turn !== latest) return;
  answered = true;
  if (result.kind === 'ok') reader = result.value;
  else if (result.kind === 'refused' && result.status < 500) reader = UNREAD;
}

/**
 * Ends the reader's session, and forgets them when the server says it has.
 * Every answer to a signed-in request sets the session cookie afresh, so
 * one landing after a sign-out cleared it would sign the member back in.
 * The sign-out therefore waits for every read already sent.
 */
export async function endSession(): Promise<Result<null>> {
  ending = true;
  try {
    await settled;
    const result = await signOut();
    if (result.kind === 'ok') reader = UNREAD;
    return result;
  } finally {
    ending = false;
  }
}
