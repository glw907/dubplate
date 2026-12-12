/**
 * The period photographs the app ships, each beside its manifest row
 * (`photos/` at the repo root holds the source set). A photo's film-edge
 * caption is its text alternative (the visual identity spec's "Film
 * edge"): the subject and year on the top edge, the photographer and
 * license on the bottom.
 */
import carnivalFloat from './notting-hill-carnival-sound-system-float.webp';

/** One photo and the two lines its film edge prints. */
export interface Photo {
  src: string;
  width: number;
  height: number;
  subject: string;
  credit: string;
}

/** The empty upload page's photo (`notting-hill-carnival-sound-system-float.json`). */
export const CARNIVAL_FLOAT: Photo = {
  src: carnivalFloat,
  width: 1535,
  height: 1033,
  subject: 'Notting Hill Carnival sound system float, 1989',
  credit: 'Commons uploader, CC BY 4.0'
};
