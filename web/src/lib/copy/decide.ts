/**
 * The strings of the form that settles an album MusicBrainz didn't
 * match, from the library mockup
 * (`docs/research/2026-12-24-library-mockup/`). A line that names an
 * album or a count is a function. It follows `deck.ts`'s rules, imports
 * nothing, and `deck-coverage.ts` checks every export.
 */

const plural = (n: number, one: string): string => `${n.toLocaleString('en-US')} ${n === 1 ? one : `${one}s`}`;

export const DECIDE = {
  legend: 'What should happen to it?',
  close: 'Close',

  release: 'It’s a published album',
  releaseMeans: 'Find the album’s release page on MusicBrainz and paste its address. dubplate checks it against the files.',
  releaseField: 'MusicBrainz release',
  releaseHint: 'Paste the address of the release’s page.',
  releaseExample: 'https://musicbrainz.org/release/…',
  releaseSearch: 'Search MusicBrainz for it',
  releaseMissing: 'If it isn’t there, anyone can add it with a free account. Then look it up again here.',
  releaseSend: 'Check this release',
  /** Under the address, when the release and the upload hold different numbers of tracks. */
  wrongCount: (release: number, upload: number): string =>
    `That release doesn’t match your files. It has ${plural(release, 'track')}, and the upload has ${upload.toLocaleString('en-US')}.`,
  /** Announced once the release is on its way to its check. */
  checking: 'Checking the release you chose.',

  unlisted: 'It isn’t a published album',
  unlistedMeans: 'For example, a live tape or a demo. You enter the names.',
  unlistedNames: 'These names come from the files. Correct any that are wrong.',
  unlistedSend: 'Add the album',
  /** Announced once the album is on its way into Unlisted music. */
  added: (album: string): string => `${album} is being added.`,

  ask: 'Ask an admin',
  askMeans: 'For when you’re not sure. The upload doesn’t expire while it waits.',
  askField: 'Note for the admin',
  askHint: 'Anything that helps, such as where it came from or how your copy differs.',
  askSend: 'Send to an admin',
  /** Announced once the admins have the question. */
  asked: 'Sent to the admins. The answer shows up here.',

  cancel: 'Cancel the upload',
  cancelMeans: 'dubplate deletes the uploaded files.',
  /** The dialog a waiting upload's cancel asks in. */
  cancelAsk: (album: string): string => (album === '' ? 'Cancel the upload with no name?' : `Cancel “${album}”?`),
  cancelText: 'dubplate deletes the uploaded files. Your own copies stay where they are.',
  cancelKeep: 'Keep it',
  /** Announced once the upload is gone. */
  canceled: 'Canceled the upload.'
} as const;
