/**
 * The setup pages' strings: one page for each picture source that needs
 * an account, "Set up <service>" (the mockup's `COMPOSITION.md`, "Setup
 * pages"). It follows `deck.ts`'s rules, and `deck-coverage.ts` checks
 * every export.
 */

/**
 * The name each source with a setup page shows, keyed by the `service`
 * value the page's address carries.
 */
export const SETUP_SERVICES = {
  discogs: 'Discogs',
  spotify: 'Spotify'
} as const;

/** The title and `h1` of the setup page for `service`, a value of {@link SETUP_SERVICES}. */
export function setUpTitle(service: string): string {
  return `Set up ${service}`;
}
