/**
 * The playlist operations (`internal/ops/playlist.go`, contract
 * `internal/ops/opshttp/openapi.yaml`): the playlists a member may edit,
 * and who else may edit the ones they own. A music app does everything
 * else to a playlist.
 */
import { isRecord, post, type Result } from './request.js';

/** Another member, as the server names one to the caller. */
export interface OtherMember {
  userId: string;
  displayName: string;
}

/**
 * One playlist the caller may edit. `songCount`, `duration` (whole
 * seconds), and `coverHashes` count only the songs the caller can see.
 * `coverHashes` names at most four stored pictures, none twice.
 */
export interface Playlist {
  playlistId: string;
  name: string;
  songCount: number;
  duration: number;
  coverHashes: string[];
}

/** A playlist the caller owns, and the members they let edit it. */
export interface OwnPlaylist extends Playlist {
  editors: OtherMember[];
}

/** A playlist another member owns and lets the caller edit. */
export interface SharedPlaylist extends Playlist {
  ownerName: string;
}

/** Every playlist the caller may edit, and every member they may name as an editor. */
export interface Playlists {
  yours: OwnPlaylist[];
  shared: SharedPlaylist[];
  members: OtherMember[];
}

/** `value` as a list of what `decode` reads, or `undefined` when it is no list or one element is out of shape. */
function listOf<T>(value: unknown, decode: (element: Record<string, unknown>) => T | undefined): T[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const list: T[] = [];
  for (const element of value) {
    const decoded = isRecord(element) ? decode(element) : undefined;
    if (decoded === undefined) return undefined;
    list.push(decoded);
  }
  return list;
}

const isCount = (value: unknown): value is number => typeof value === 'number' && Number.isInteger(value) && value >= 0;
const isCoverHash = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{64}$/.test(value);

function memberOf(value: Record<string, unknown>): OtherMember | undefined {
  const { user_id: userId, display_name: displayName } = value;
  if (typeof userId !== 'string' || userId === '' || typeof displayName !== 'string') return undefined;
  return { userId, displayName };
}

function playlistOf(value: Record<string, unknown>): Playlist | undefined {
  const { playlist_id: playlistId, name, song_count: songCount, duration, cover_hashes: coverHashes } = value;
  if (typeof playlistId !== 'string' || playlistId === '' || typeof name !== 'string') return undefined;
  if (!isCount(songCount) || !isCount(duration)) return undefined;
  if (!Array.isArray(coverHashes) || !coverHashes.every(isCoverHash)) return undefined;
  return { playlistId, name, songCount, duration, coverHashes };
}

function ownOf(value: Record<string, unknown>): OwnPlaylist | undefined {
  const playlist = playlistOf(value);
  const editors = listOf(value.editors, memberOf);
  return playlist && editors && { ...playlist, editors };
}

function sharedOf(value: Record<string, unknown>): SharedPlaylist | undefined {
  const playlist = playlistOf(value);
  const { owner_display_name: ownerName } = value;
  return playlist && typeof ownerName === 'string' ? { ...playlist, ownerName } : undefined;
}

function playlistsOf(body: Record<string, unknown>): Playlists | undefined {
  const yours = listOf(body.yours, ownOf);
  const shared = listOf(body.shared, sharedOf);
  const members = listOf(body.members, memberOf);
  return yours && shared && members && { yours, shared, members };
}

export function listPlaylists(): Promise<Result<Playlists>> {
  return post('api/v1/list_playlists', {}, (body, ok) => (ok ? playlistsOf(body) : undefined));
}

/** Makes `userIds` the whole list of members who may edit the caller's playlist; an empty one names no one. */
export function setPlaylistEditors(playlistId: string, userIds: string[]): Promise<Result<null>> {
  return post('api/v1/set_playlist_editors', { playlist_id: playlistId, user_ids: userIds }, (_body, ok) => (ok ? null : undefined));
}

/** Takes the caller off the members who may edit another member's playlist. */
export function leavePlaylist(playlistId: string): Promise<Result<null>> {
  return post('api/v1/leave_playlist', { playlist_id: playlistId }, (_body, ok) => (ok ? null : undefined));
}
