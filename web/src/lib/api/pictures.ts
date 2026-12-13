/**
 * The picture operations of an accepted upload (`internal/ops/opshttp/openapi.yaml`):
 * reading a row's cover and artist photos, and the picker's search, pick,
 * and upload. Each answer is decoded here into camelCase types, so a page
 * never reads a wire name. Pictures and the picker's previews are served
 * outside the API, under the base root, at the URLs {@link pictureURL} and
 * {@link candidateURL} compose.
 */
import { resolve } from '$app/paths';
import { isRecord, oneOf, post, type Result } from './request.js';

const PICTURE_STATES = ['looking', 'found', 'fallback', 'none'] as const;

/**
 * Where a picture stands: the walk is still `looking`, a picture was
 * `found`, an artist with no photo shows its album's cover (`fallback`),
 * or there is `none`.
 */
export type PictureState = (typeof PICTURE_STATES)[number];

/** An album's cover or an artist's photo, as the row shows it now. */
export interface Picture {
  state: PictureState;
  /** The stored picture's SHA-256, or null while there is none. */
  hash: string | null;
  /** The source's settings name, or null when unknown. */
  source: string | null;
  credit: string | null;
  license: string | null;
  /** The page the picture came from, which its credit links to, or null. */
  sourceUrl: string | null;
  /** Whether the caller may change this picture. */
  canChange: boolean;
}

/** One artist's photo on an accepted upload. */
export interface ArtistPicture extends Picture {
  artistId: string;
  name: string;
  /** Whether this upload was the first accepted one to carry the artist. */
  isNew: boolean;
}

/** An accepted upload's cover and the photo of each artist it carries. */
export interface SubmissionPictures {
  cover: Picture;
  artists: ArtistPicture[];
}

/** One candidate a source answered in the picker, held by the server for the searcher alone. */
export interface Candidate {
  candidateId: string;
  width: number;
  height: number;
  credit: string | null;
  license: string | null;
  /** Whether this is the picture the row shows now. */
  inUse: boolean;
  /** Whether this is the album cover offered as an artist's photo. */
  fallback: boolean;
}

/** The picture an operation changes: an album's cover by its upload, or an artist's photo. */
export type PictureTarget = { kind: 'cover'; submissionId: string } | { kind: 'photo'; artistId: string };

/**
 * Every source the server can search for a cover and for a photo, in
 * the default order (`internal/pictures/config.go`). No member operation
 * names the sources an admin turned on, so the picker asks each one, and
 * one turned off answers `invalid_request` before any fetch.
 */
export const PICKER_SOURCES = {
  cover: ['cover_art_archive', 'files', 'discogs', 'deezer', 'spotify'],
  photo: ['wikimedia_commons', 'discogs', 'deezer', 'spotify']
} as const;

// The pictures route sits at the base root beside the pages; the root is
// read off the login page's resolved path, as `request.ts` reads it.
const LOGIN_PAGE = 'login';
const baseRoot = resolve(LOGIN_PAGE).slice(0, -LOGIN_PAGE.length);

/** The URL of the stored picture `hash`. */
export function pictureURL(hash: string): string {
  return `${baseRoot}pictures/${hash}.jpg`;
}

/** The URL of the picker's preview of `candidateId`, served to the searcher alone. */
export function candidateURL(candidateId: string): string {
  return `${baseRoot}pictures/candidates/${candidateId}.jpg`;
}

function nullableString(value: unknown): value is string | null {
  return value === null || typeof value === 'string';
}

function pictureOf(value: unknown): Picture | undefined {
  if (!isRecord(value)) return undefined;
  const { state, hash, source, credit, license, source_url: sourceUrl, can_change: canChange } = value;
  if (!oneOf(PICTURE_STATES, state) || typeof canChange !== 'boolean') return undefined;
  if (!nullableString(hash) || !nullableString(source) || !nullableString(credit)) return undefined;
  if (!nullableString(license) || !nullableString(sourceUrl)) return undefined;
  if (hash !== null && !/^[0-9a-f]{64}$/.test(hash)) return undefined;
  return { state, hash, source, credit, license, sourceUrl, canChange };
}

function artistPictureOf(value: unknown): ArtistPicture | undefined {
  const picture = pictureOf(value);
  if (picture === undefined || !isRecord(value)) return undefined;
  const { artist_id: artistId, name, new: isNew } = value;
  if (typeof artistId !== 'string' || !/^[0-9a-f]{32}$/.test(artistId)) return undefined;
  if (typeof name !== 'string' || typeof isNew !== 'boolean') return undefined;
  return { ...picture, artistId, name, isNew };
}

function candidateOf(value: unknown): Candidate | undefined {
  if (!isRecord(value)) return undefined;
  const { candidate_id: candidateId, width, height, credit, license, in_use: inUse, fallback } = value;
  if (typeof candidateId !== 'string' || !/^[A-Z2-7]{26}$/.test(candidateId)) return undefined;
  if (typeof width !== 'number' || typeof height !== 'number' || typeof inUse !== 'boolean' || typeof fallback !== 'boolean') {
    return undefined;
  }
  if (!nullableString(credit) || !nullableString(license)) return undefined;
  return { candidateId, width, height, credit, license, inUse, fallback };
}

function listOf<T>(list: unknown, decode: (value: unknown) => T | undefined): T[] | undefined {
  if (!Array.isArray(list)) return undefined;
  const out: T[] = [];
  for (const element of list) {
    const decoded = decode(element);
    if (decoded === undefined) return undefined;
    out.push(decoded);
  }
  return out;
}

type Operation = 'get_submission_pictures' | 'upload_picture' | 'search_pictures' | 'set_picture';

function call<T>(operation: Operation, request: object, decode: (body: Record<string, unknown>) => T | undefined): Promise<Result<T>> {
  return post(`api/v1/${operation}`, request, (body, ok) => (ok ? decode(body) : undefined));
}

/** The wire fields that name `target`. */
function targetFields(target: PictureTarget): object {
  return target.kind === 'cover'
    ? { kind: 'cover', submission_id: target.submissionId }
    : { kind: 'photo', artist_id: target.artistId };
}

function changedPictureOf(body: Record<string, unknown>): Picture | undefined {
  return pictureOf(body.picture);
}

/** Reads an accepted upload's cover and its artists' photos. */
export function getSubmissionPictures(submissionId: string): Promise<Result<SubmissionPictures>> {
  return call('get_submission_pictures', { submission_id: submissionId }, (body) => {
    const cover = pictureOf(body.cover);
    const artists = listOf(body.artists, artistPictureOf);
    return cover === undefined || artists === undefined ? undefined : { cover, artists };
  });
}

/** Sets `target`'s picture from `image`, the image file's bytes in base64. */
export function uploadPicture(target: PictureTarget, image: string): Promise<Result<Picture>> {
  return call('upload_picture', { ...targetFields(target), image }, changedPictureOf);
}

/** Asks the one source `source` for candidates for `target`. */
export function searchPictures(target: PictureTarget, source: string): Promise<Result<Candidate[]>> {
  return call('search_pictures', { ...targetFields(target), source }, (body) => listOf(body.candidates, candidateOf));
}

/** Makes the candidate `candidateId`, from the caller's own search, `target`'s picture. */
export function setPicture(target: PictureTarget, candidateId: string): Promise<Result<Picture>> {
  return call('set_picture', { ...targetFields(target), candidate_id: candidateId }, changedPictureOf);
}
