/**
 * The album note operations (`internal/ops/note.go`, contract
 * `internal/ops/opshttp/openapi.yaml`): the albums a member added, 50 to
 * a page, and the note music apps show with each.
 */
import { isRecord, post, type Result } from './request.js';

/** The longest note the server keeps, in characters. */
export const NOTE_LIMIT = 500;

/**
 * One album the caller added. `coverHash` names its stored picture, null
 * for an album with no cover, `source` is where the caller said the music
 * came from, and `note` is empty for an album with none.
 */
export interface NotedAlbum {
  albumId: string;
  title: string;
  artist: string;
  coverHash: string | null;
  addedAt: Date;
  source: string;
  note: string;
}

/** One page of albums, the newest first, and the count of albums on every page. */
export interface AlbumPage {
  albums: NotedAlbum[];
  total: number;
}

/**
 * `note` as the server keeps it (`clean`, `internal/notes/ops.go`):
 * trimmed, its line breaks kept and its tabs made spaces, with no other
 * control character and no bidirectional formatting character. An empty
 * result deletes the note.
 */
export function cleanNote(note: string): string {
  return note
    .replaceAll('\t', ' ')
    .replace(/(?!\n)[\p{Cc}\p{Bidi_Control}]/gu, '')
    .trim();
}

/** How long the server counts `note` to be, in Unicode code points. */
export function noteLength(note: string): number {
  return [...cleanNote(note)].length;
}

function albumOf(value: unknown): NotedAlbum | undefined {
  if (!isRecord(value)) return undefined;
  const { album_id: albumId, title, artist, cover_hash: coverHash, added_at: added, source, note } = value;
  if (typeof albumId !== 'string' || albumId === '' || typeof title !== 'string' || typeof artist !== 'string') return undefined;
  if (typeof source !== 'string' || typeof note !== 'string' || typeof added !== 'string') return undefined;
  if (coverHash !== null && (typeof coverHash !== 'string' || !/^[0-9a-f]{64}$/.test(coverHash))) return undefined;
  const addedAt = new Date(added);
  if (Number.isNaN(addedAt.getTime())) return undefined;
  return { albumId, title, artist, coverHash, addedAt, source, note };
}

function pageOf(body: Record<string, unknown>): AlbumPage | undefined {
  const { albums: list, total } = body;
  if (!Array.isArray(list) || typeof total !== 'number' || !Number.isInteger(total) || total < 0) return undefined;
  const albums: NotedAlbum[] = [];
  for (const element of list) {
    const decoded = albumOf(element);
    if (decoded === undefined) return undefined;
    albums.push(decoded);
  }
  return { albums, total };
}

/** The page of the caller's albums that follows the first `offset`. */
export function listMyAlbums(offset: number): Promise<Result<AlbumPage>> {
  return post('api/v1/list_my_albums', { offset }, (body, ok) => (ok ? pageOf(body) : undefined));
}

/** Makes `note` the album's note; text that {@link cleanNote} empties deletes the one it had. */
export function setAlbumNote(albumId: string, note: string): Promise<Result<null>> {
  return post('api/v1/set_album_note', { album_id: albumId, note }, (_body, ok) => (ok ? null : undefined));
}

/** The caller's display name, which music apps show after a note ("From Ana’s vinyl."). */
export function readMyName(): Promise<Result<string>> {
  return post('api/v1/get_me', {}, (body, ok) => (ok && typeof body.display_name === 'string' ? body.display_name : undefined));
}
