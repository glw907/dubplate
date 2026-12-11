/**
 * Fills an album's name fields before the member sees them: from the
 * first music file's Vorbis comments, then from the file and folder
 * names. What it fills is a hint the member corrects (record 0065: the
 * names are what the client supplied).
 */
import { vorbisComments } from './flac-tags.js';
import { extensionOf, withoutExtension, type PickedAlbum } from './picked.svelte.js';

const YEAR = /\b(1\d{3}|2\d{3})\b/;
// "01 ", "01. ", "01 - ", "1-02 " at the front of a track's file name.
const TRACK_NUMBER = /^\s*(\d{1,2}[-.])?\d{1,3}\s*[-.)]?\s+/;
const SEPARATOR = ' - ';

function stem(path: string): string {
  return withoutExtension(path.slice(path.lastIndexOf('/') + 1));
}

/** "Artist - Title" split at its first separator, or the whole as the title. */
function split(text: string): { artist: string; title: string } {
  const at = text.indexOf(SEPARATOR);
  return at > 0 ? { artist: text.slice(0, at).trim(), title: text.slice(at + SEPARATOR.length).trim() } : { artist: '', title: text.trim() };
}

async function tagsOf(file: File): Promise<Map<string, string>> {
  return extensionOf(file.name) === '.flac' ? vorbisComments(file) : new Map();
}

/**
 * Writes `album`'s unlisted names (artist, album, year) and each music
 * file's track names. A name the tags lack comes from the files: the
 * album from the folder, .zip, or first file's name, an "Artist -
 * Album" name split at its dash; a track from its file name with the
 * track number taken off. A field the member already typed in is left.
 */
export async function prefill(album: PickedAlbum): Promise<void> {
  const audio = album.audio;
  const first = audio[0] ?? album.files[0];
  const tags = first ? await tagsOf(first.file) : new Map<string, string>();
  const fromName = split(stem(album.name));

  if (album.artist === '') album.artist = tags.get('ALBUMARTIST') ?? tags.get('ARTIST') ?? fromName.artist;
  if (album.album === '') album.album = tags.get('ALBUM') ?? fromName.title;
  if (album.year === '') album.year = YEAR.exec(tags.get('DATE') ?? tags.get('YEAR') ?? '')?.[1] ?? '';

  // Track names matter only where separate tracks can apply, and each
  // file's tags are a few small reads, so they are read together.
  if (!album.canSplit) return;
  album.tracks = await Promise.all(
    audio.map(async (f) => {
      const t = f === first ? tags : await tagsOf(f.file);
      const named = split(stem(f.path).replace(TRACK_NUMBER, ''));
      return { path: f.path, artist: t.get('ARTIST') ?? (named.artist || album.artist), title: t.get('TITLE') ?? named.title };
    })
  );
}
