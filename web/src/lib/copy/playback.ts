/**
 * The app passwords page's strings, word for word from the playback
 * spec's "Words" (`docs/specs/2026-12-16-playback.md`). It follows
 * `deck.ts`'s rules, and `deck-coverage.ts` checks every export. The
 * page's confirm step reuses the deck's `CONFIRM_CANCEL`, and its copy
 * control reuses `COPY_VALUE` and `COPIED_VALUE` from `setup.ts`.
 */

/** The page's title, its `h1`, and the header's nav label for every member. */
export const APP_PASSWORDS_TITLE = 'App passwords';

/** The page's lead, beneath the title. */
export const APP_PASSWORDS_LEAD = 'Music apps sign in with an app password. Make one for each app or device.';

/**
 * What the admin sees (ruling 5). The spec writes it as "Admins see how
 * much music each of your app passwords has streamed or downloaded, as
 * totals. They don't see which songs." and the deck's rule curls its
 * apostrophe.
 */
export const ADMIN_SEES = 'Admins see how much music each of your app passwords has streamed or downloaded, as totals. They don’t see which songs.';

/** The name field's label and its hint, and the button that makes one. */
export const NAME_LABEL = 'Name';
export const NAME_HINT = 'For example, Amperfy on my phone';
export const MAKE_APP_PASSWORD = 'Make an app password';

/** The line over a new password, which the page shows only in the answer that made it. */
export const SHOWN_ONCE = 'Copy this password now. dubplate shows it only once.';

/** The username a music app signs in with, beside the new password. */
export function usernameLine(username: string): string {
  return `Username: ${username}`;
}

/** The address a music app connects to, beside the new password. */
export function serverAddressLine(url: string): string {
  return `Server address: ${url}`;
}

/** A row's remove control; its accessible name adds the app password's name. */
export const REMOVE_APP_PASSWORD = 'Remove';

/** The confirm step's question for a removal. */
export function confirmRemoveAppPasswordLine(name: string): string {
  return `Remove ${name}? Apps that use it stop signing in.`;
}

/** What the page says in place of the form once the member holds the cap. */
export function atCapLine(n: number): string {
  return `You have ${n} app passwords, the most this library allows. Remove one to make another.`;
}

/** The tag on an app password no app has signed in with for 90 days. */
export const NOT_USED_TAG = 'Not used in 90 days';

/** The line on an app password sealed under a key this server no longer holds. */
export const UNREADABLE_LINE = 'This app password stopped working when dubplate was restored. Remove it and make a new one.';

/** The list's empty state. */
export const APP_PASSWORDS_EMPTY = 'No app passwords yet.';
