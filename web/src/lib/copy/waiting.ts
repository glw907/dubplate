/**
 * The strings of "Waiting on you", from the library mockup
 * (`docs/research/2026-12-24-library-mockup/`). A line that names an
 * album, a member, a date, or a count is a function, and one about an
 * upload reads without an album or library name that is empty. It follows
 * `deck.ts`'s rules, imports nothing, and `deck-coverage.ts` checks every
 * export.
 */

const plural = (n: number, one: string): string => `${n.toLocaleString('en-US')} ${n === 1 ? one : `${one}s`}`;

/** The rule every line about a stopped album ends on. */
const HOLDS_UP = 'No other uploads can be added until you settle this one.';

/** An album with no name, at the start of a line and inside one. */
const NO_NAME = 'An upload with no name';
const NO_NAME_INSIDE = 'an upload with no name';

const quoted = (album: string): string => (album === '' ? NO_NAME_INSIDE : `“${album}”`);

export const WAITING = {
  title: 'Waiting on you',
  heading: 'For you to decide',
  none: 'Nothing is waiting on you.',
  count: (n: number): string => `${n.toLocaleString('en-US')}, oldest first`,

  /** The title over why the list could not be read at all. */
  unread: 'This page didn’t load',
  /** Over the last list read, when reading again fails. */
  stale: 'We couldn’t check for changes, so this list may be out of date. Check your connection and reload the page.',

  /* A row's name and the facts under it. */
  no_name: NO_NAME,
  by: (artist: string): string => `by ${artist}`,
  tracks: (n: number): string => plural(n, 'track'),
  uploaded_by: (who: string): string => `uploaded by ${who}`,
  note: (note: string): string => `“${note}”`,

  /* What waits. `on` is the day it was sent. */
  ask: (who: string, on: string): string => `${who} uploaded this, and MusicBrainz doesn’t have a match. Sent ${on}.`,
  /** An ask that came back since the album did not fit the release `by` chose; null is the reader. */
  dropped: (who: string, by: string | null, on: string): string =>
    `${who} uploaded this, and dubplate couldn’t add it under the release ${by ?? 'you'} chose. Try another release, or choose something else. Sent ${on}.`,
  kind_names: 'wrong names',
  kind_audio: 'bad audio',
  kind_cover: 'a wrong cover',
  kind_missing: 'missing or misplaced tracks',
  kind_other: 'another problem',
  report: (who: string, problem: string, on: string): string => `${who} reported ${problem}. Sent ${on}.`,
  report_track: (who: string, problem: string, track: number, title: string, on: string): string =>
    `${who} reported ${problem} on track ${track}, “${title}”. Sent ${on}.`,

  decide: 'Decide',
  /* After a decision, over the list. `who` uploaded the album, and `album` may be empty. */
  chose_release: (who: string, album: string): string =>
    `Checking the release you chose for ${album || NO_NAME_INSIDE}. ${who} sees that on Add music.`,
  chose_unlisted: (who: string, album: string): string => `${album} is being added. ${who} sees that on Add music.`,
  chose_back: (who: string, album: string): string => `Sent your note to ${who} about ${album || NO_NAME_INSIDE}.`,
  chose_reject: (who: string, album: string): string => `${album || NO_NAME} wasn’t added. ${who} sees your note on Add music.`,

  /* A report's panel. `who` sent the report. */
  answer: 'Answer',
  answer_field: (who: string): string => `Answer for ${who}`,
  answer_hint: (who: string): string => `${who} sees it on Report a problem. If you dismiss the report, you can leave this empty.`,
  answer_send: 'Send the answer',
  answer_dismiss: 'Dismiss the report',
  answer_blank: (who: string): string => `Write an answer for ${who}, or dismiss the report.`,
  answered: (who: string, album: string): string => `Sent your answer to ${who} about ${album}.`,
  dismissed: (who: string, album: string): string => `Dismissed the report on ${album}. ${who} sees that.`,
  /* When another admin was first. `who` is a name, `you`, or `someone`. */
  closed_answered: (who: string): string => `${who} already answered this report.`,
  closed_dismissed: (who: string): string => `${who} already dismissed this report.`,
  /* When the server says only that the report isn't open. */
  closed_already: 'This report is already closed.',

  /* Changing a reported album's release, and how its files get on. */
  fix_first: 'If the album needs a fix, make it first.',
  fix: 'Fix this album',
  fix_title: (album: string): string => `Fix “${album}”`,
  fix_hint: 'The names, the track titles, and the cover come from here. If the edition is wrong, paste the address of the right one.',
  fix_saved: (album: string): string => `Saved. dubplate is updating the files of ${album}.`,
  fix_wrong_count: (release: number, album: number): string =>
    `That release doesn’t match the album’s files. It has ${plural(release, 'track')}, and the album has ${album.toLocaleString('en-US')}.`,
  fix_separate: 'This is a separate track, not an album, so its release can’t change.',
  fix_starting: 'Updating the files',
  fix_progress: (done: number, total: number): string => `Updating the files, ${done.toLocaleString('en-US')} of ${total.toLocaleString('en-US')}`,
  fix_done: (release: string): string => `The files now match ${release}.`,
  fix_failed: 'dubplate couldn’t update this album’s files, and the server’s log has the error. The files haven’t changed.',

  /* Why an album stopped partway in, by the server's cause. */
  stop_changed: (library: string, on: string): string =>
    `This album stopped partway into ${library || 'the library'} on ${on} because one of its files changed on the server. ${HOLDS_UP}`,
  stop_held: (library: string, album: string): string =>
    `${library || 'The library'} already has ${album || 'this album'} or one of its tracks, so dubplate stopped adding the album. ${HOLDS_UP}`,
  stop_other: (album: string): string => `dubplate couldn’t finish adding ${album || 'this album'}, and the server’s log has the error. ${HOLDS_UP}`,

  retry: 'Try again',
  restarted: (album: string): string => `${album || NO_NAME} isn’t stopped anymore. Other uploads have started again.`,
  stopped_same: 'It stopped again, on the same file.',
  stopped_again: 'It stopped again.',
  still_trying: 'dubplate is still trying. Reload the page to see where it is.',
  drop: 'Don’t add it',
  drop_question: (album: string): string => `Don’t add ${quoted(album)}?`,
  drop_means: (library: string, who: string): string =>
    `dubplate takes its files back out of ${library || 'the library'} and deletes them, and ${who} would have to upload it again. Other uploads start again right away.`,
  dropped_stopped: (album: string): string => `${album || NO_NAME} wasn’t added. Other uploads have started again.`,
  stop_settled: (album: string): string => `Another admin already settled ${quoted(album)}.`,

  /*
   * How an ask that no longer waits ended, by the server's outcome. `who`
   * is a name, `you`, or `someone`, and `album` comes from `quoted`.
   */
  quoted,
  settled_release: (who: string, album: string): string => `${who} already chose a release for ${album}.`,
  settled_unlisted: (who: string, album: string): string => `${who} already chose Unlisted music for ${album}.`,
  settled_back: (who: string, album: string): string => `${who} already asked for a change to ${album}.`,
  settled_reject: (who: string, album: string): string => `${who} already decided not to add ${album}.`,
  settled_cancelled: (who: string, album: string): string => `${who} canceled ${album}, so there’s nothing left to decide.`,
  settled_gone: (_who: string, album: string): string => `dubplate no longer has the files for ${album}, so there’s nothing left to decide.`,
  you: 'You',
  someone: 'Another admin'
} as const;
