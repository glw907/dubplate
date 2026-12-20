/**
 * The playback pages' strings (app passwords, the admin's pages, and the
 * share page), word for word from the playback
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

/*
 * The admin's pages: every member's app passwords, at
 * `app-passwords/admin`, and the listening volume view.
 */

/** The admin list's title and `h1`, and the link to it from the listening volume view. */
export const MEMBERS_APP_PASSWORDS_TITLE = 'Members’ app passwords';

/** The admin list's column headings, in order. */
export const ADMIN_LIST_COLUMNS = {
  name: 'Name',
  member: 'Member',
  made: 'Made',
  lastUsed: 'Last used',
  addresses: 'Addresses in 7 days',
  remove: 'Remove'
} as const;

/** The admin list's empty state. */
export const ADMIN_APP_PASSWORDS_EMPTY = 'No member has an app password yet.';

/** A Last used cell for an app password no music app has signed in with. */
export const NEVER_USED = 'Never';

/** The admin's confirm step for removing a member's app password. */
export function confirmAdminRemoveLine(name: string, member: string): string {
  return `Remove ${name}, ${member}’s app password? Apps that use it stop signing in.`;
}

/** The cap override field's label, under the member's name. */
export const CAP_LABEL = 'App passwords allowed';

/** The cap override field's hint, naming the library's own limit. */
export function capHintLine(n: number): string {
  return `Leave empty to use the library’s limit of ${n}.`;
}

/** The success line for a saved cap override. */
export function capSavedLine(member: string): string {
  return `Saved ${member}’s limit.`;
}

/** The volume view's title, its `h1`, and the header's nav label for an admin. */
export const LISTENING_VOLUME_TITLE = 'Listening volume';

/** The volume view's column headings, in order. */
export const VOLUME_COLUMNS = {
  member: 'Member',
  source: 'App password or share',
  sent: 'Sent in 24 hours',
  tracks: 'Tracks in 24 hours'
} as const;

/** The source cell for a row a shared link sent, which has no name of its own. */
export const SHARED_LINK = 'Shared link';

/** The week's streams, one total for everyone (ruling 5). */
export function weekStreamsLine(n: number): string {
  return `Streams this week, everyone: ${n.toLocaleString()}`;
}

/** The volume view's empty state. */
export const VOLUME_EMPTY = 'Nothing streamed in the last 24 hours.';

/** The volume notice setting's label. */
export const VOLUME_NOTICE_LABEL = 'Tell me when a member streams more tracks in a day than';

/** The first half of a saved setting's line; the deck's `SETTING_APPLY` line follows it. */
export const SAVED = 'Saved.';

/** The success line for the admin's removal of a member's app password. */
export function removedAppPasswordLine(name: string, member: string): string {
  return `Removed ${name}, ${member}’s app password.`;
}

/*
 * The share page, at `listen`: the one page a visitor with no sign-in
 * opens, from a link a member made in a music app.
 */

/** The line naming who shared the album or song; the member's display name follows it. */
export const SHARED_BY = 'Shared by';

/** The share page's line for a link whose share has expired, been deleted, or never stood. */
export const SHARE_EXPIRED = 'This link has expired.';

/** The share page's line for a share paused at its listener limit. */
export const SHARE_PAUSED = 'This link is paused.';

/**
 * A shared track whose copies the server has not made yet. The spec
 * writes it as "This track isn't ready yet." and the deck's rule curls
 * its apostrophe.
 */
export const TRACK_NOT_READY = 'This track isn’t ready yet.';

/** The tracklist's visually hidden labels, which a screen reader reads before a track's number and its length. */
export const TRACK_LABEL = 'Track';
export const DURATION_LABEL = 'Duration';

/** The share page's heading over its tracklist, the identity spec's word for the back-cover card. */
export const TRACKS_HEADING = 'Tracklist';
