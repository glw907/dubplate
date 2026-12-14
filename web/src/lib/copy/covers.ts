/**
 * The "Covers and photos" admin page's strings, word for word from the
 * uploader mockup's deck (`docs/research/2026-12-09-uploader-mockup/copy.js`).
 * The source names and the switch's name prefix come from the mockup's
 * own markup (`app.html`, `SRC` and `sourceList`), which the deck leaves out.
 *
 * It has the same two readers as `deck.ts`, the page and the rendered
 * harness under Node's type-stripping loader, so it imports nothing and
 * every value is plain text. `deck-coverage.ts` checks every export.
 */

/** The page's title and `h1` (deck `as_title`). */
export const COVERS_TITLE = 'Covers and photos';

/** What the page does and how the order works (deck `as_intro`). */
export const COVERS_INTRO =
  'Choose where dubplate looks for album covers and artist photos, and in what order. For each album and artist, it tries the sources from the top and uses the first picture it finds. When someone changes a picture, they can choose from every source that’s turned on.';

/** Each order list's heading (deck `as_covers` and `as_photos`), by the kind of picture it orders. */
export const ORDER_HEADINGS = {
  cover: 'Album covers',
  photo: 'Artist photos'
} as const;

/** The fixed end of the photo order (deck `as_last`). */
export const PHOTO_FALLBACK = 'If none of these has a photo of an artist, dubplate will show one of their album covers until someone adds a photo.';

/** The terms section's heading and intro (deck `as_sources_head` and `as_sources_intro`). */
export const TERMS_HEADING = 'Sources and their terms';
export const TERMS_INTRO = 'What each source’s terms allow, and what it needs before you can turn it on.';

/** The link to a source's own terms page (deck `as_read_terms`). */
export const READ_TERMS = 'Read the full terms';

/** A source whose account is not saved yet (deck `as_not_set_up`). */
export const NOT_SET_UP = 'Not set up';
/** A source whose account is saved and was checked (deck `as_connected`). */
export const CONNECTED = 'Connected';
/** The link to a source's setup page before and after its account is saved (deck `as_set_up_link` and `as_change_link`). */
export const SET_UP_LINK = 'Set up';
export const CHANGE_LINK = 'Change';

/**
 * The order buttons and the switch, whose accessible names add the
 * source's name after these (deck `as_up` and `as_down`; the switch's
 * prefix is the mockup's markup).
 */
export const MOVE_UP = 'Move up';
export const MOVE_DOWN = 'Move down';
export const USE_SOURCE = 'Use';

/** Each picture source's name, keyed by the server's source name (the mockup's `SRC`). */
export const SOURCE_NAMES = {
  files: 'Uploaded files',
  cover_art_archive: 'Cover Art Archive',
  wikimedia_commons: 'Wikimedia Commons',
  discogs: 'Discogs',
  deezer: 'Deezer',
  spotify: 'Spotify'
} as const;

/** Each source's note on its terms (deck `t_*`), keyed by the server's source name. */
export const SOURCE_TERMS = {
  files: 'The cover that comes with an upload, inside the files or beside them in the folder.',
  cover_art_archive:
    'A free archive of album covers, run by volunteers. It grants no license for its images and says to use them at your own risk.',
  wikimedia_commons:
    'The free media site behind Wikipedia. Each photo carries its own license, usually Creative Commons. dubplate saves each photo’s license and the photographer’s name, and shows them with the photo.',
  discogs:
    'Discogs says to keep its images no longer than you need them, and to show “Data provided by Discogs” with a link next to each one. dubplate saves the images it uses, and player apps can’t show that credit.',
  deezer:
    'Deezer doesn’t allow keeping copies of its images or combining them with other images. Its terms limit use to approved developers, though its API answers without a key.',
  spotify:
    'Spotify doesn’t allow storing its images, and allows cover art only next to Spotify’s own music, with a credit and a link back. It needs a Spotify app of your own, on an account with Premium.'
} as const;

/**
 * The success line on the return from a setup page (deck `su_connected`),
 * keyed by the source that was connected: the same sentence with each
 * service's name.
 */
export const CONNECTED_LINES = {
  discogs: 'Discogs is connected. Turn it on in the lists below when you’re ready.',
  spotify: 'Spotify is connected. Turn it on in the lists below when you’re ready.'
} as const;
