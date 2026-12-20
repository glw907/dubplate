/**
 * The share subtree (`internal/share/route.go`, record 0088): the one
 * route that answers a visitor with no sign-in. A share's token names
 * it, and the share page reads three things under it with GET: the
 * share's data, its cover, and each track's audio. The audio is the
 * Opus 128 copy, or the MP3 128 copy for a browser that cannot play
 * Opus, never the original.
 */
import { resolve } from '$app/paths';
import { isRecord } from './request.js';

const LISTEN_PAGE = 'listen';

// The share subtree sits at the base's root beside the pages, so the
// base root is read off this page's resolved path, as `request.ts` reads
// it off the login page's.
const listenPath = resolve(LISTEN_PAGE);
if (listenPath.startsWith('#') || !listenPath.endsWith(`/${LISTEN_PAGE}`)) {
  throw new Error(`resolve('${LISTEN_PAGE}') answered ${JSON.stringify(listenPath)}, not a path ending in /${LISTEN_PAGE}`);
}
const shareRoot = `${listenPath.slice(0, -LISTEN_PAGE.length)}share/`;

/** A token's shape: 16 random bytes in unpadded base64url. */
const TOKEN_RE = /^[A-Za-z0-9_-]{22}$/;

/** One shared track, and whether both of its copies are made. */
export interface ShareTrack {
  id: string;
  title: string;
  artist: string;
  disc: number;
  track: number;
  /** The track's length in whole seconds. */
  duration: number;
  ready: boolean;
}

/** What a share holds: one album or one song, who shared it, and whether it is paused. */
export interface Share {
  kind: 'album' | 'song';
  title: string;
  artist: string;
  sharedBy: string;
  description: string;
  paused: boolean;
  tracks: ShareTrack[];
}

/**
 * One read of a share. `expired` is a token that names no standing
 * share, `busy` the route's per-address limit, `network_failure` a
 * request that never reached the server, and `failed` every other
 * answer.
 */
export type ShareAnswer =
  | { kind: 'ok'; share: Share }
  | { kind: 'expired' }
  | { kind: 'busy' }
  | { kind: 'network_failure' }
  | { kind: 'failed' };

/**
 * The token a share link's fragment carries as `s`: null when the
 * fragment's `s` is not a token's shape, and undefined when the fragment
 * carries no `s` at all, as an in-page link's `#main` does.
 */
export function tokenOf(hash: string): string | null | undefined {
  const token = new URLSearchParams(hash.replace(/^#/, '')).get('s');
  if (token === null) return undefined;
  return TOKEN_RE.test(token) ? token : null;
}

function whole(value: unknown): value is number {
  return typeof value === 'number' && Number.isInteger(value) && value >= 0;
}

function trackOf(value: unknown): ShareTrack | undefined {
  if (!isRecord(value)) return undefined;
  const { id, title, artist, disc, track, duration, ready } = value;
  if (typeof id !== 'string' || id === '' || typeof title !== 'string' || typeof artist !== 'string' || typeof ready !== 'boolean') {
    return undefined;
  }
  if (!whole(disc) || !whole(track) || !whole(duration)) return undefined;
  return { id, title, artist, disc, track, duration, ready };
}

function shareOf(body: unknown): Share | undefined {
  if (!isRecord(body)) return undefined;
  const { kind, title, artist, sharedBy, description, paused, tracks } = body;
  if (kind !== 'album' && kind !== 'song') return undefined;
  if (typeof title !== 'string' || typeof artist !== 'string' || typeof sharedBy !== 'string' || typeof paused !== 'boolean') {
    return undefined;
  }
  if (description !== undefined && typeof description !== 'string') return undefined;
  if (!Array.isArray(tracks)) return undefined;
  const decoded: ShareTrack[] = [];
  for (const element of tracks) {
    const t = trackOf(element);
    if (t === undefined) return undefined;
    decoded.push(t);
  }
  return { kind, title, artist, sharedBy, description: description ?? '', paused, tracks: decoded };
}

/** Reads the share `token` names. */
export async function readShare(token: string): Promise<ShareAnswer> {
  let response: Response;
  try {
    response = await fetch(shareRoot + token, { cache: 'no-store', credentials: 'same-origin' });
  } catch {
    return { kind: 'network_failure' };
  }
  if (response.status === 404) return { kind: 'expired' };
  if (response.status === 429) return { kind: 'busy' };
  if (!response.ok) return { kind: 'failed' };
  let body: unknown;
  try {
    body = await response.json();
  } catch {
    return { kind: 'failed' };
  }
  const share = shareOf(body);
  return share === undefined ? { kind: 'failed' } : { kind: 'ok', share };
}

/** The address of the share's cover. */
export function coverURL(token: string): string {
  return `${shareRoot}${token}/art`;
}

/** The address of one track's audio: the Opus copy, or the MP3 copy when `mp3` is set. */
export function audioURL(token: string, trackId: string, mp3: boolean): string {
  const url = `${shareRoot}${token}/audio/${encodeURIComponent(trackId)}`;
  return mp3 ? `${url}?f=mp3` : url;
}

/**
 * Whether this browser should take the MP3 copy: true unless it answers
 * `probably` for Opus in Ogg. A `maybe` is not trusted, since a browser
 * that answers it may still fail on the stream.
 */
export function prefersMP3(): boolean {
  return document.createElement('audio').canPlayType('audio/ogg; codecs=opus') !== 'probably';
}
