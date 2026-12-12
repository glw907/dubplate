/**
 * The upload page's `/api/v1` operations (`internal/ops/opshttp/mount.go`,
 * contract `openapi.yaml`), decoded at this boundary into camelCase types.
 *
 * `create_submission` refuses a manifest with `error.rejects`, which
 * `request.ts`'s {@link post} drops, so a refusal is read here into
 * `refused_manifest` with every reason the server listed.
 */
import { resolve } from '$app/paths';
import { isRecord, type Failure } from './request.js';

/** The seven answers to where the music came from, as `create_submission` takes them. */
export const SOURCES = ['bought', 'free_download', 'cd', 'vinyl', 'own_recording', 'gift', 'other'] as const;

export type Source = (typeof SOURCES)[number];

/** One file of a manifest: its path inside the album and its size, with a track's names. */
export interface ManifestFile {
  path: string;
  size: number;
  enteredArtist?: string;
  enteredTitle?: string;
}

/** What `create_submission` takes. */
export interface NewSubmission {
  verdictUnit: 'album' | 'track';
  container: 'files' | 'zip';
  files: ManifestFile[];
  source: Source;
  sourceNote?: string;
  storeURL?: string;
  route: '' | 'unlisted';
  enteredArtist?: string;
  enteredAlbum?: string;
  enteredYear?: number;
}

/** What `create_submission` answers: the submission and the id each file uploads under. */
export interface CreatedSubmission {
  submissionId: string;
  files: { path: string; fileId: string }[];
}

/** A reject reason in the server's own words (`internal/reject`). */
export interface Reason {
  code: string;
  label: string;
  friendly: string;
  nextStep: string;
}

/** Every reason a refused manifest carried: the submission's own, then each failing file's. */
export interface Rejects {
  submission: Reason[];
  files: { path: string; reason: Reason }[];
}

/**
 * What `create_submission` answered: the created submission; a manifest
 * refused by reject reason (400), whose files will not go in as they
 * are; or any other {@link Failure}, with the reasons the server listed
 * for a limit (409) or a check it could not make (503), which leave the
 * album to try again.
 */
export type CreateResult =
  | { kind: 'ok'; value: CreatedSubmission }
  | { kind: 'refused_manifest'; failure: Failure; rejects: Rejects }
  | { kind: 'failure'; failure: Failure; reasons: Reason[] };

// The operation sits at the base's root beside the pages, as in
// `request.ts`, read off this page's own resolved path.
const UPLOAD_PAGE = 'upload';
const uploadPath = resolve(UPLOAD_PAGE);
const endpoint = uploadPath.slice(0, -UPLOAD_PAGE.length) + 'api/v1/create_submission';

const SUBMISSION_ID = /^[0-9a-f]{32}$/;

// A create answers in well under a second; one that hangs past this is
// read as a network failure, so the page's lock always releases.
const CREATE_TIMEOUT_MS = 30_000;

function reasonOf(value: unknown): Reason | undefined {
  if (!isRecord(value)) return undefined;
  const { code, label, friendly, next_step: nextStep } = value;
  if (typeof code !== 'string' || typeof label !== 'string' || typeof friendly !== 'string' || typeof nextStep !== 'string') {
    return undefined;
  }
  return { code, label, friendly, nextStep };
}

function rejectsOf(value: unknown): Rejects | null {
  if (!isRecord(value) || !Array.isArray(value.submission) || !Array.isArray(value.files)) return null;
  const submission: Reason[] = [];
  for (const r of value.submission) {
    const reason = reasonOf(r);
    if (reason === undefined) return null;
    submission.push(reason);
  }
  const files: Rejects['files'] = [];
  for (const f of value.files) {
    const reason = isRecord(f) ? reasonOf(f.reason) : undefined;
    if (!isRecord(f) || typeof f.path !== 'string' || reason === undefined) return null;
    files.push({ path: f.path, reason });
  }
  return { submission, files };
}

function createdOf(body: unknown): CreatedSubmission | undefined {
  if (!isRecord(body) || typeof body.submission_id !== 'string' || !SUBMISSION_ID.test(body.submission_id)) return undefined;
  if (!Array.isArray(body.files)) return undefined;
  const files: CreatedSubmission['files'] = [];
  for (const f of body.files) {
    if (!isRecord(f) || typeof f.path !== 'string' || typeof f.file_id !== 'string' || !SUBMISSION_ID.test(f.file_id)) {
      return undefined;
    }
    files.push({ path: f.path, fileId: f.file_id });
  }
  return { submissionId: body.submission_id, files };
}

/** The request body in the wire's own names; an empty optional field is left out. */
function wireOf(s: NewSubmission): Record<string, unknown> {
  const body: Record<string, unknown> = {
    verdict_unit: s.verdictUnit,
    container: s.container,
    source: s.source,
    route: s.route,
    files: s.files.map((f) => ({
      path: f.path,
      size: f.size,
      ...(f.enteredArtist !== undefined && { entered_artist: f.enteredArtist }),
      ...(f.enteredTitle !== undefined && { entered_title: f.enteredTitle })
    }))
  };
  if (s.sourceNote) body.source_note = s.sourceNote;
  if (s.storeURL) body.store_url = s.storeURL;
  if (s.enteredArtist !== undefined) body.entered_artist = s.enteredArtist;
  if (s.enteredAlbum !== undefined) body.entered_album = s.enteredAlbum;
  if (s.enteredYear !== undefined) body.entered_year = s.enteredYear;
  return body;
}

async function jsonBody(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch {
    return null;
  }
}

/**
 * Declares one upload. A 400 that lists reasons (`error.rejects`)
 * answers `refused_manifest`; any other failure answers `failure`, read
 * as `request.ts` reads one, with any reasons it listed.
 */
export async function createSubmission(s: NewSubmission): Promise<CreateResult> {
  let response: Response;
  try {
    response = await fetch(endpoint, {
      method: 'POST',
      body: JSON.stringify(wireOf(s)),
      headers: { 'Content-Type': 'application/json' },
      signal: AbortSignal.timeout(CREATE_TIMEOUT_MS)
    });
  } catch {
    return { kind: 'failure', failure: { kind: 'network_failure' }, reasons: [] };
  }
  const body = await jsonBody(response);
  if (response.ok) {
    const value = createdOf(body);
    return value === undefined ? { kind: 'failure', failure: { kind: 'failed' }, reasons: [] } : { kind: 'ok', value };
  }
  const error = isRecord(body) && isRecord(body.error) ? body.error : null;
  if (error === null || typeof error.code !== 'string') {
    return { kind: 'failure', failure: response.status === 403 ? { kind: 'cross_origin' } : { kind: 'failed' }, reasons: [] };
  }
  const failure: Failure = {
    kind: 'refused',
    status: response.status,
    code: error.code,
    detail: typeof error.detail === 'string' ? error.detail : ''
  };
  const rejects = rejectsOf(error.rejects);
  if (rejects !== null && response.status === 400) return { kind: 'refused_manifest', failure, rejects };
  return { kind: 'failure', failure, reasons: rejects === null ? [] : [...rejects.submission, ...rejects.files.map((f) => f.reason)] };
}
