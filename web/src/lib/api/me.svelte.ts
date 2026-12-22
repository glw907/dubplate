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

export const me = {
  /** Whether the reader is an admin; false until a read says so. */
  get admin(): boolean {
    return admin;
  }
};

/**
 * Reads who the reader is. A refusal, such as an ended session's, answers
 * that they are no admin. A read that fails any other way keeps the last
 * answer, and one that a later read or {@link forgetMe} overtook changes
 * nothing.
 */
export async function readMe(): Promise<void> {
  const read = ++latest;
  const result = await post('api/v1/get_me', {}, (body, ok) => (ok && typeof body.admin === 'boolean' ? body.admin : undefined));
  if (read !== latest) return;
  if (result.kind === 'ok') admin = result.value;
  else if (result.kind === 'refused') admin = false;
}

/** Forgets the reader, whose session has ended. */
export function forgetMe(): void {
  latest++;
  admin = false;
}
