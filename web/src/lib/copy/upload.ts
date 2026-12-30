/**
 * The upload page's strings, word for word from the uploader mockup's
 * deck (`docs/research/2026-12-09-uploader-mockup/copy.js`), where the
 * deck outranks the older copy contract. `INTRO` is the wording the
 * intake spec's "The wire" gives it.
 *
 * It has the same two readers as `deck.ts`, the page and the rendered
 * harness under Node's type-stripping loader, so it imports nothing and
 * every value is plain text. `deck-coverage.ts` checks every export, and
 * every export is a string or a flat dictionary of strings: a deck
 * string with bold words is split at them, and a counted string at its
 * count, so the page composes them and no export is a function.
 */

/** The page's title and `h1` (deck `title`). */
export const UPLOAD_TITLE = 'Add music';

/**
 * The page's opening line (deck `intro`), split around its two bold
 * runs. The page puts the served site name between `lead` and `accepts`,
 * as in "The Wright Family library accepts": the library's name says whose
 * rule this is.
 */
export const INTRO = {
  lead: 'The ',
  accepts: ' library accepts ',
  format: 'lossless FLAC',
  middle: ' files, CD quality or better. Upload whole albums as a folder, a .zip file, or individual files, up to ',
  size: '4 GB',
  tail: ' each. dubplate looks for a cover for each album.'
};

/** The line an iPhone or iPad adds to the intro (deck `intro_ios`), split around its bold run. */
export const INTRO_IOS = {
  lead: 'On an iPhone or iPad, a ',
  zip: '.zip',
  tail: ' file of the album is easiest, but you can also choose the files.'
};

/** The drop target and its buttons (deck `drop_*`, `choose_*`, `drag_cover`). */
export const DROP = {
  heading: 'Drop albums anywhere on this page',
  or: 'or',
  chooseFiles: 'Choose files',
  chooseFolder: 'Choose a folder',
  hint: 'Each folder or .zip file becomes one album. Individual files you choose together also become one album.',
  cover: 'Drop to upload'
};

/** The iPhone and iPad path (deck `choose_ios`, `ios_hint`, `what_can`), the hint split around its bold runs. */
export const IOS = {
  choose: 'Choose from Files',
  hintLead: 'To pick several songs at once, tap ',
  hintMore: '⋯',
  hintMiddle: ' in the picker, then ',
  hintSelect: 'Select',
  hintTail: '.',
  whatCan: 'What can I upload?'
};

/** The empty state's line beside its photo (deck `empty`). */
export const EMPTY = 'No albums yet. Upload the first one.';

/** The list of albums picked and not yet sent (deck "Before upload"). */
export const READY = {
  heading: 'Ready to upload',
  addAs: 'Add as',
  more: 'More for',
  differentSource: 'Choose a different source',
  remove: 'Remove',
  startOver: 'Start over',
  uploadOne: 'Upload the album',
  uploadLead: 'Upload ',
  albums: ' albums',
  tracks: ' tracks',
  track: ' track',
  files: ' files',
  file: ' file',
  zip: 'A .zip',
  heldOne: '1 more album is ready to upload.',
  heldMany: ' more albums are ready to upload.'
};

/** The three answers to "Add as" (deck `kind_*`). */
export const KINDS = {
  album: 'An album',
  unlisted: 'Unlisted music',
  tracks: 'Separate tracks'
};

/**
 * The source question (deck `source_q`, `source_hint`, `store_*`), with
 * the note field's label and the required answer's error, which the
 * deck lacks. Every string here that the deck lacks is listed in the
 * pull request that added it, for the uploader sitting.
 */
export const SOURCE = {
  question: 'Where did this music come from?',
  hint: 'Your answer applies to everything you’re uploading. The group asks so that this library has only music its members own.',
  storeLabel: 'Where you bought it',
  optional: '(optional)',
  storePlaceholder: 'A store name or link',
  noteLabel: 'A note',
  required: 'Choose where this music came from.'
};

/**
 * The source question's seven short answers (deck `tl_*`), keyed by the
 * value `create_submission` stores (`internal/intake/gate/manifest.go`),
 * in the order the page shows them.
 */
export const SOURCE_LABELS = {
  bought: 'Paid download',
  free_download: 'Free download',
  cd: 'My CD',
  vinyl: 'My vinyl or tape',
  own_recording: 'My recording',
  gift: 'A gift',
  other: 'Other'
};

/** The two name forms (deck `unlisted_*`, `tracks_*`, `f_*`). */
export const NAMES = {
  unlistedHeading: 'Unlisted music',
  unlistedWhat:
    'Use this for music that isn’t a published album, such as a live recording, a demo, or a mixtape. It’s added to Unlisted music, a separate section of this library, under the names you give it.',
  tracksHeading: 'Name each track',
  tracksWhat:
    'Separate tracks are added to Unlisted music under the names you give them. These names come from your files. Correct any that are wrong.',
  artist: 'Artist',
  album: 'Album',
  title: 'Title',
  year: 'Year',
  track: 'Track'
};

/**
 * A refused manifest (deck `wrong_*`): the heading, the not-FLAC body
 * split at its count, and the label before a reason's next step. The
 * deck words the body for more than one file; `oneNotFlac` is its
 * singular.
 */
export const WRONG = {
  heading: 'Nothing was uploaded',
  notFlacTail: ' of these files aren’t FLAC, and the ',
  oneNotFlac: '1 of these files isn’t FLAC, and the ',
  acceptsOnly: ' library accepts only lossless FLAC.',
  next: 'Next:'
};

/**
 * "Your uploads" (deck "The list"): the heading, the overall line split
 * at its counts, the summary of uploads that need the member split at
 * its count, the screen switch, the fold, and Cancel, whose narrow form
 * is a × named `cancelNarrow`.
 */
export const LIST = {
  heading: 'Your uploads',
  overallLead: 'Uploading ',
  overallAlbums: ' albums, ',
  overallAlbum: ' album, ',
  of: ' of ',
  mb: ' MB',
  allDone: 'All done. You can close this page.',
  needOne: '1 upload needs your attention',
  needMany: ' uploads need your attention',
  wake: 'Keep my screen on while uploading',
  earlier: 'Earlier',
  cancel: 'Cancel',
  cancelNarrow: 'Cancel this upload'
};

/**
 * A row while its bytes are in flight (deck "Uploading"), each counted
 * or bold string split where the page composes it. `pausedMade` and
 * `pausedTail` hold `paused_more` around its byte count and file count,
 * and `mismatch*` hold `mismatch` around the file it names.
 */
export const SENDING = {
  uploadingLead: 'Uploading, ',
  waiting: 'Waiting to upload',
  stopped: 'Upload stopped',
  stoppedLead: 'The connection was interrupted. Nothing you uploaded is lost. Check that you’re online, and then select ',
  stoppedResume: 'Resume',
  stoppedTail: '. The upload continues from where it stopped.',
  resume: 'Resume',
  paused: 'Paused because the page was closed',
  pausedMade: ' MB uploaded. To finish, choose the same ',
  pausedTail: ' files again.',
  pausedTailOne: ' file again.',
  pickAgain: 'Choose the files again',
  mismatchLead: '“',
  mismatchMiddle: '” isn’t part of this upload. Choose the same ',
  mismatchTail: ' files as before.',
  mismatchTailOne: ' file as before.',
  signedOutHeading: 'You’re signed out',
  signedOut: 'Sign in again to continue. Your uploads stay on this page so that you can finish them.',
  signInAgain: 'Sign in again'
};

/**
 * The status line of a row the server has taken past its bytes (deck
 * `st_*`), keyed by the submission's state (`internal/intake/submission.go`);
 * `checkingZip` is a `.zip`'s `checking` line.
 */
export const STATUS_LINES = {
  checking: 'Checking the files',
  checkingZip: 'Unpacking and checking the files',
  check_unfinished: 'The check didn’t finish',
  matching: 'Looking up the album',
  match_unavailable: 'Can’t look up albums right now',
  pushed_back: 'MusicBrainz doesn’t have a match',
  accepted: 'Found. It’s being added to this library.',
  acceptedUnlisted: 'Being added to Unlisted music',
  slow: 'Taking longer than usual'
};

/**
 * What a row that waits on a check or a lookup says under its status
 * (deck "Checking and matching"): the reassurance, the one action that
 * tries again, and Cancel the upload.
 */
export const WAITING = {
  unfinishedMore: 'Your album uploaded safely, so you don’t need to upload it again.',
  checkAgain: 'Check again',
  unavailableMore:
    'The service that identifies albums isn’t responding. Your album uploaded safely and is saved here. Try looking it up again later.',
  lookAgain: 'Look it up again',
  slowMore: 'This page keeps checking, and you don’t need to do anything.',
  cancelUpload: 'Cancel the upload'
};

/**
 * An album MusicBrainz didn't find (deck "No match"): the panel, the
 * fold of other fixes, and the form that sends it to Unlisted music,
 * whose fields take the `NAMES` labels.
 */
export const NO_MATCH = {
  more: 'dubplate uses MusicBrainz, a free music database, to name and organize albums. MusicBrainz couldn’t find this one. If it’s a home recording, a bootleg, or something else MusicBrainz won’t list, add it as unlisted music.',
  addUnlisted: 'Add as unlisted music',
  otherWays: 'It’s a published album',
  publishedMore:
    'Check the artist and album names in your files, fix any typos, and upload it again. If the names are right, MusicBrainz may not have the album yet. Anyone can add it there with a free account, and then you can look it up again here.',
  fixNames: 'Fix the names and upload again',
  addToMusicBrainz: 'Add it to MusicBrainz',
  formHead: 'Add as unlisted music',
  formWhat: 'It’s added to Unlisted music under the names you enter here. You don’t need to upload it again.',
  formFilled: 'These names come from your files. Correct any that are wrong.',
  back: 'Back'
};

/**
 * An upload that didn't go in (deck "Didn’t go in"). The counted line
 * ("2 of 8 tracks are below CD quality") is split at its counts, with
 * the reason's own label after it; `tracksIs` and `trackIs` are its
 * singulars, and `showTrack` the singular of "Show the 8 tracks". A
 * refusal of the whole upload says its reason's label, except a twin,
 * which says `duplicate`.
 */
export const REFUSED = {
  of: ' of ',
  tracksAre: ' tracks are ',
  tracksIs: ' tracks is ',
  trackIs: ' track is ',
  more: 'None of this album was added. dubplate adds an album only when every track is accepted.',
  next: 'Next:',
  showLead: 'Show the ',
  showTracks: ' tracks',
  showTrack: ' track',
  dismiss: 'Dismiss',
  duplicate: 'Already in this library',
  duplicateMore: 'You don’t need to upload it again.'
};

/** How a finished upload reads in "Earlier" (deck `e_*`), each line split at its library and its day. */
export const EARLIER = {
  inLibrary: 'In this library',
  addedLead: 'Added to ',
  unlisted: 'Unlisted music',
  on: ' on ',
  notAddedLead: 'Not added on ',
  decidedLead: 'Not added. ',
  decided: ' decided on ',
  cancelledLead: 'You canceled this on ',
  expiredLead: 'Expired on ',
  expiredTail: '. The upload didn’t finish in time, so dubplate deleted its files.',
  addedUnlisted: ' added it as music that wasn’t published, under these names.'
};

/**
 * What a row says once a person has a part in it: a release the member
 * or an admin chose, a question to the admins, or an admin's answer. A
 * line that holds a name or a date is split at it.
 */
export const DECIDED = {
  askedLead: 'Waiting for an admin. You asked on ',
  askedTail: ', and the upload doesn’t expire while it waits.',
  you: 'You',
  whose: ': ',
  quoteOpen: '“',
  quoteClose: '”',
  checkingYours: 'Checking the release you chose',
  checkingLead: 'Checking the release ',
  checkingTail: ' chose',
  checkingAdmins: 'Checking the release an admin chose',
  yourRelease: 'It’s the release you chose: ',
  theirRelease: ' matched it to ',
  leftNote: ' left you a note',
  noMatchMore:
    'MusicBrainz is the music database dubplate gets album names from. If the names in your files are wrong, fix them and upload the album again.',
  dropped: 'dubplate couldn’t add this album under the release you chose.',
  droppedMore: 'Try another release, or ask an admin.',
  expiresLead: 'If nothing changes by ',
  expiresTail: ', dubplate deletes the upload.',
  decide: 'Decide',
  notAdded: ' didn’t add this',
  deleted: 'dubplate deleted the uploaded files.'
};

/** The files an album was sent with that the library did not keep. The counted lines are split at their counts. */
export const NOT_KEPT = {
  one: ' file wasn’t kept',
  many: ' files weren’t kept',
  moreLead: 'and ',
  moreTail: ' more',
  keeps: 'The library keeps music, pictures, rip logs, and PDF booklets.'
};

/**
 * An album that went in with tracks missing (the catalog spec's
 * "Words"). Its status line is split at its two counts, found and in
 * the release, while it is accepted and once it is in this library. The
 * detail panel lists each missing track under `missing`, as its position
 * and title, with the disc and `disc` before the position on an album of
 * more than one disc.
 */
export const INCOMPLETE = {
  foundLead: 'Found, with ',
  inLead: 'In this library, with ',
  of: ' of ',
  foundTail: ' tracks. It’s being added to this library.',
  inTail: ' tracks',
  missing: 'Missing tracks',
  disc: '-',
  title: '. '
};
