/**
 * Names read from a file's or folder's own name, the fallback when a
 * file's tags name nothing: "Artist - Album" splits at its dash, and a
 * track's leading number comes off.
 */

const SEPARATOR = ' - ';
// "01 ", "01. ", "01 - ", "1-02 " at the front of a track's file name.
const TRACK_NUMBER = /^\s*(\d{1,2}[-.])?\d{1,3}\s*[-.)]?\s+/;

/** The extension of a path's last segment, lower case with its dot, or empty. */
export function extensionOf(path: string): string {
  const name = path.slice(path.lastIndexOf('/') + 1);
  const dot = name.lastIndexOf('.');
  return dot <= 0 ? '' : name.slice(dot).toLowerCase();
}

/** `name` without its extension. */
export function withoutExtension(name: string): string {
  const ext = extensionOf(name);
  return ext ? name.slice(0, -ext.length) : name;
}

/** The last segment of `path`, without its extension. */
function stem(path: string): string {
  return withoutExtension(path.slice(path.lastIndexOf('/') + 1));
}

/** `text` split at its first " - " into an artist and a title, or the whole as the title. */
export function splitName(text: string): { artist: string; title: string } {
  const at = text.indexOf(SEPARATOR);
  return at > 0 ? { artist: text.slice(0, at).trim(), title: text.slice(at + SEPARATOR.length).trim() } : { artist: '', title: text.trim() };
}

/** An album's artist and title from its folder, .zip, or first file's name. */
export function albumFromName(name: string): { artist: string; album: string } {
  const { artist, title } = splitName(stem(name));
  return { artist, album: title };
}

/** A track's artist and title from its file name, its number taken off. */
export function trackFromName(path: string): { artist: string; title: string } {
  return splitName(stem(path).replace(TRACK_NUMBER, ''));
}
