/**
 * The app's one pair of live regions (W7.6), rendered once by the root
 * layout and written by every page through {@link announce}. A live
 * region announces a change, so setting the text it already holds says
 * nothing. Each call empties both regions and writes the new text
 * 100ms later. A screen reader can coalesce two changes a single frame
 * apart and drop a repeated identical outcome; a pause that long
 * re-announces it. The rendered harness's `announced` waits past it.
 */

export type Politeness = 'polite' | 'assertive';

const ANNOUNCE_DELAY_MS = 100;

const regions = $state({ polite: '', assertive: '' });

// Only the latest call's text lands: a call clears the write an earlier
// one left pending.
let pending: ReturnType<typeof setTimeout> | undefined;

/** The two regions' current text, read by the root layout. */
export const announcer: { readonly polite: string; readonly assertive: string } = regions;

/** Announces `text` in the region for `politeness`, replacing whatever either region holds or has pending. */
export function announce(text: string, politeness: Politeness): void {
  clearAnnouncements();
  pending = setTimeout(() => {
    pending = undefined;
    regions[politeness] = text;
  }, ANNOUNCE_DELAY_MS);
}

/** Empties both regions and drops a pending write, for a page whose outcome has left. */
export function clearAnnouncements(): void {
  clearTimeout(pending);
  pending = undefined;
  regions.polite = '';
  regions.assertive = '';
}
