/**
 * The setup pages' strings: one page for each picture source that needs
 * an account, "Set up <service>" (the mockup's `COMPOSITION.md`, "Setup
 * pages"), word for word from the uploader mockup's deck
 * (`docs/research/2026-12-09-uploader-mockup/copy.js`). It follows
 * `deck.ts`'s rules, and `deck-coverage.ts` checks every export.
 */

/**
 * Each setup page's title and `h1` (deck `su_discogs_title` and
 * `su_spotify_title`), keyed by the `service` value the page's address
 * carries.
 */
export const SETUP_TITLES = {
  discogs: 'Set up Discogs',
  spotify: 'Set up Spotify'
} as const;
