/**
 * The strings of "Report a problem", from the library mockup
 * (`docs/research/2026-12-24-library-mockup/`). A line that names an
 * album, a track, a member, or a date is a function. It follows
 * `deck.ts`'s rules, imports nothing, and `deck-coverage.ts` checks every
 * export. The album search takes its strings from "Your albums"
 * (`memberstate.ts`).
 */

export const REPORT = {
  title: 'Report a problem',
  /** The title over why the page could not be read at all. */
  unread: 'This page didn’t load',

  /* Finding the album. */
  which: 'Which album?',
  choose: 'Choose',

  /* Reporting it. */
  what: 'What’s wrong?',
  another: 'Choose another',
  kind: 'Kind of problem',
  kind_names: 'The names are wrong',
  kind_audio: 'The audio is bad',
  kind_cover: 'The cover is wrong',
  kind_missing: 'Tracks are missing, or belong to another album',
  kind_other: 'Something else',
  kind_blank: 'Choose what’s wrong.',
  where: 'Where is it?',
  whole: 'The whole album',
  track: (number: number, title: string): string => `Track ${number}, ${title}`,
  /** A track of an album with more than one disc, where numbers start over on each. */
  disc_track: (disc: number, number: number, title: string): string => `Disc ${disc}, track ${number}, ${title}`,
  note: 'Note',
  optional: 'optional',
  note_hint: 'Say what you noticed, such as where in the track it happens.',
  send: 'Send the report',
  cancel: 'Cancel',
  sent: (album: string): string => `Sent your report on ${album}.`,

  /* The member's reports. `on` is a day, and `who` a name, `you`, or `an_admin`. */
  yours: 'Your reports',
  none: 'You haven’t reported anything.',
  short_names: 'wrong names',
  short_audio: 'bad audio',
  short_cover: 'wrong cover',
  short_missing: 'missing or misplaced tracks',
  short_other: 'something else',
  on_track: (problem: string, number: number): string => `${problem} on track ${number}`,
  sent_on: (on: string): string => `sent ${on}`,
  waits: 'Waiting for an admin.',
  answered: (who: string, on: string): string => `${who} answered it on ${on}.`,
  dismissed: (who: string, on: string): string => `${who} dismissed it on ${on}.`,
  said: (who: string, note: string): string => `${who}: “${note}”`,
  you: 'You',
  an_admin: 'An admin'
} as const;
