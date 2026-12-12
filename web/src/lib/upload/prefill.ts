/**
 * Fills an album's names from its first music file's Vorbis comments,
 * and each track's from its own. The page has already filled every name
 * from the file and folder names when the album was picked, so a tag
 * replaces a name only while it still reads what the file name gave; a
 * field the member changed is left alone. What it fills is a hint the
 * member corrects (record 0065: the names are what the client supplied).
 */
import { vorbisComments } from './flac-tags.js';
import { extensionOf } from './names.js';
import type { PickedAlbum } from './picked.svelte.js';

const YEAR = /\b(1\d{3}|2\d{3})\b/;

// A file the browser cannot read (moved, or refused) costs its tags and nothing else.
async function tagsOf(file: File): Promise<Map<string, string>> {
  if (extensionOf(file.name) !== '.flac') return new Map();
  try {
    return await vorbisComments(file);
  } catch {
    return new Map();
  }
}

// A tag is outside input: the control and bidi characters a tagger can
// leave (a trailing NUL, a CR/LF) are taken out, since the server refuses
// a name that carries one and the member could not see it in the field.
const UNSEEN = /[\p{Cc}\u061C\u200E\u200F\u202A-\u202E\u2066-\u2069]/gu;

// The server's longest name, in bytes of UTF-8; a tag longer than this
// once cleaned is passed over. The server's own tag reading measures the
// raw tag and also passes over one holding a control character, so the
// two can differ on a dirty tag; the member corrects what the page fills.
const MAX_NAME_BYTES = 512;
const encoder = new TextEncoder();

/** Replaces `current` with `tag`, cleaned, while `current` still reads `named`, the file name's value. */
function upgraded(current: string, named: string, tag: string | undefined): string {
  if (tag === undefined || current !== named) return current;
  const clean = tag.replace(UNSEEN, '').trim();
  return clean === '' || encoder.encode(clean).length > MAX_NAME_BYTES ? current : clean;
}

/** Reads `album`'s tags and fills each name the member has not changed. */
export async function prefill(album: PickedAlbum): Promise<void> {
  const first = album.audio[0];
  const tags = first ? await tagsOf(first.file) : new Map<string, string>();
  album.artist = upgraded(album.artist, album.named.artist, tags.get('ALBUMARTIST') ?? tags.get('ARTIST'));
  album.album = upgraded(album.album, album.named.album, tags.get('ALBUM'));
  if (album.year === '') album.year = YEAR.exec(tags.get('DATE') ?? tags.get('YEAR') ?? '')?.[1] ?? '';

  // Each file's tags are a few small reads, so the tracks are read together.
  await Promise.all(
    album.tracks.map(async (track, n) => {
      const t = n === 0 ? tags : await tagsOf(album.audio[n].file);
      track.artist = upgraded(track.artist, track.named.artist, t.get('ARTIST') ?? (track.named.artist ? undefined : album.artist || undefined));
      track.title = upgraded(track.title, track.named.title, t.get('TITLE'));
    })
  );
}
