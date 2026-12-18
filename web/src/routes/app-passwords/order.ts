/**
 * How the app passwords page orders a member's list: by last use, most
 * recent first, with every app password no app has signed in with for
 * 90 days ahead of the rest, so the ones worth removing come first.
 */
import type { AppPassword } from '#lib/api/apppass.js';

/** How long an app password goes unused before the page tags it. */
export const STALE_MS = 90 * 24 * 60 * 60 * 1000;

/** When an app was last signed in with `p`, or when it was made if none ever has. */
function lastActivity(p: AppPassword): number {
  return (p.lastUsedAt ?? p.createdAt).getTime();
}

/** Whether no app has signed in with `p` for 90 days before `now`, counting from when it was made if none ever has. */
export function isStale(p: AppPassword, now: number): boolean {
  return now - lastActivity(p) >= STALE_MS;
}

/** `list` in the page's order at `now`; `list` itself is left alone. */
export function ordered(list: readonly AppPassword[], now: number): AppPassword[] {
  return [...list].sort((a, b) => Number(isStale(b, now)) - Number(isStale(a, now)) || lastActivity(b) - lastActivity(a));
}
