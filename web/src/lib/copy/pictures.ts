/**
 * The picture strings of an accepted upload's row: its cover, its
 * artists' photos, and the picker. Each is word for word from the
 * uploader mockup's deck (`docs/research/2026-12-09-uploader-mockup/copy.js`),
 * groups "Pictures on a matched row" and "The picture picker". The deck's
 * sample names (Millie Small, My Boy Lollipop, Discogs) are where the row
 * puts its own.
 *
 * It follows `upload.ts`'s rules: it imports nothing, every value is
 * plain text, and every export is a string or a flat dictionary of
 * strings. A deck string that carries a name or a count is split there,
 * so the row composes it and no export is a function. `deck-coverage.ts`
 * checks every export.
 */

/** The lines a row's pictures panel shows (deck `pic_*`). */
export const ROW_PICTURES = {
  /** `pic_finding`, before the artist's name. */
  findingLead: 'Looking for a photo of ',
  /** `pic_new`, after the artist's name. */
  newTail: ' is new to this library.',
  changePhoto: 'Change photo',
  changeCover: 'Change cover',
  addPhoto: 'Add photo',
  /** `pic_comp`, after the count of new artists and around the count with photos. */
  compilationMiddle: ' artists on this album are new to this library. dubplate found photos of ',
  compilationTail: ' of them.',
  /** The compilation's list of found photos, by its accessible name. */
  photosFound: 'Photos found',
  /** `pic_comp_rest`, before the names that have no photo yet. */
  noPhotoYet: 'No photo yet:',
  /** `pic_fallback`, around the artist's name. */
  fallbackLead: 'dubplate couldn’t find a photo of ',
  fallbackTail: '. Until someone adds one, dubplate will show one of their album covers instead.',
  /** `pic_unlisted`, around the artist's name. */
  unlistedLead: 'dubplate doesn’t look up unlisted music, so it can’t find a photo of ',
  unlistedTail: '. You can add one.'
};

/** The picker's lines (deck `pk_*`). */
export const PICKER = {
  /** `pk_photo_head`, before the artist's name. */
  photoHeadLead: 'Choose a photo of ',
  /** `pk_cover_head`, before the album's title. */
  coverHeadLead: 'Choose a cover for ',
  sharedPhoto: 'Everyone in the group sees the photo you choose.',
  sharedCover: 'Everyone in the group sees the cover you choose.',
  /** `pk_searching`, before the names of the sources still out. */
  searchingLead: 'Still looking on ',
  inUse: 'In use now',
  fromFiles: 'From your files',
  albumCover: 'Album cover',
  usePhoto: 'Use this photo',
  useCover: 'Use this cover',
  upload: 'Upload your own',
  /** The button under `upload` that opens the device's file picker. */
  chooseImage: 'Choose a picture',
  uploadHint: 'JPEG, PNG, or WebP, at least 500 × 500 pixels.',
  /** `pk_none`, around the artist's name. */
  noneLead: 'dubplate couldn’t find a photo of ',
  noneTail: '. You can upload one, or keep the album cover for now.',
  keepPhoto: 'Keep the current photo',
  keepCover: 'Keep the current cover',
  keepAlbum: 'Keep the album cover',
  /** The sign between a candidate's width and height, spaced as the deck spaces it. */
  by: ' × ',
  /** The word that joins the last two sources still out. */
  and: 'and'
};
