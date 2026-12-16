/**
 * The mailed sign-in link's token, held in this module's memory and
 * nowhere else. The link carries it in the fragment (record 0082). A
 * browser never sends a fragment, so no request line a front logs can
 * hold the token.
 *
 * The client hook's `init` moves the token off the address bar before
 * kit's router first reads the URL. Kit's `page.url` therefore never
 * carries it on a first load. Kit writes `page.url` back into the
 * address bar and history on its own schedule. Its first navigation on
 * a link with a fragment replaces the history entry with `page.url`,
 * fragment included, and would put the token back had kit ever seen it.
 */
import { resolve } from '$app/paths';

/** The fragment parameter `internal/auth`'s `linkURL` carries the token in. */
const TOKEN_PARAM = 't';

let held: string | null = null;

const listeners = new Set<() => void>();

/**
 * Moves the fragment's token into memory, then rewrites the history
 * entry in place, through the native `history.replaceState`, with the
 * fragment gone and any `t` in the query removed unread. A token in the
 * query is never taken: it may already sit in a front's access log.
 * Runs only on the consumption page's own path, so a `t` on any other
 * page is left alone, and tells each {@link onLinkToken} listener once
 * it has rewritten the entry.
 */
export function captureLinkToken(): void {
  if (location.pathname !== resolve('login/link')) return;
  const url = new URL(location.href);
  const fragment = new URLSearchParams(url.hash.slice(1));
  const inFragment = fragment.has(TOKEN_PARAM);
  const inQuery = url.searchParams.has(TOKEN_PARAM);
  if (!inFragment && !inQuery) return;
  held = fragment.get(TOKEN_PARAM) || null;
  url.searchParams.delete(TOKEN_PARAM);
  if (inFragment) url.hash = '';
  history.replaceState(history.state, '', url.pathname + url.search + url.hash);
  for (const listener of listeners) listener();
}

/**
 * Calls `listener` each time a later link, opened in a tab already on
 * the consumption page, leaves a fresh token in memory. Returns the
 * function that stops the calls.
 */
export function onLinkToken(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/**
 * Returns the captured token and forgets it, so a second reader (a
 * remount, a later client navigation back to the page) finds none.
 * `null` when the page loaded with no token at all.
 */
export function takeLinkToken(): string | null {
  const token = held;
  held = null;
  return token;
}
