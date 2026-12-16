/**
 * The upload page's `/api/v1` operations (`internal/ops/opshttp/mount.go`,
 * contract `openapi.yaml`), decoded at this boundary into camelCase types.
 *
 * `create_submission` refuses a manifest with `error.rejects`, which
 * `request.ts`'s {@link post} drops, so a refusal is read here into
 * `refused_manifest` with every reason the server listed.
 */
import { resolve } from '$app/paths';
import { isRecord, oneOf, post, type Failure, type Result } from './request.js';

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

/** Every state a submission can hold, in journey order (`internal/intake/submission.go`). */
export const STATES = [
  'uploading',
  'checking',
  'check_unfinished',
  'matching',
  'pushed_back',
  'match_unavailable',
  'accepted',
  'admitted',
  'rejected',
  'cancelled',
  'expired'
] as const;

export type State = (typeof STATES)[number];

/**
 * One row of `list_submissions`: the member's own submission, newest
 * first. An album with tracks missing holds `trackCount` of
 * `trackCount + missingCount` tracks; either count is 0 when the server
 * leaves it out.
 */
export interface SubmissionSummary {
  submissionId: string;
  state: State;
  verdictUnit: 'album' | 'track';
  artist: string;
  album: string;
  route: '' | 'unlisted';
  trackCount: number;
  missingCount: number;
}

/** One track of an album's release that no uploaded file matched; `position` counts within its disc. */
export interface MissingTrack {
  disc: number;
  position: number;
  title: string;
}

/**
 * One file of `get_submission`: its id, its path and size, whether its
 * bytes arrived, and the reason the check refused it, or null.
 */
export interface SubmissionFile {
  fileId: string;
  path: string;
  size: number;
  received: boolean;
  reason: Reason | null;
}

/** One step of a submission's journey: a state it entered, or `stalled`, with the reason it carried. */
export interface SubmissionEvent {
  kind: string;
  reason: Reason | null;
}

/**
 * What `get_submission` and the operations on one submission answer, read
 * down to what the page uses. `missingTracks` lists the `missingCount`
 * tracks in the release's order, and is empty when there are none.
 */
export interface Submission extends SubmissionSummary {
  container: 'files' | 'zip';
  events: SubmissionEvent[];
  files: SubmissionFile[];
  missingTracks: MissingTrack[];
}

function isPositive(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value > 0;
}

/** A count the server leaves out when it is 0: the count, or undefined when it is malformed. */
function countOf(value: unknown): number | undefined {
  if (value === undefined) return 0;
  return isPositive(value) ? value : undefined;
}

function summaryOf(v: unknown): SubmissionSummary | undefined {
  if (!isRecord(v)) return undefined;
  const { submission_id: id, state, verdict_unit: unit, artist, album, route } = v;
  if (typeof id !== 'string' || !SUBMISSION_ID.test(id) || !oneOf(STATES, state)) return undefined;
  if ((unit !== 'album' && unit !== 'track') || typeof artist !== 'string' || typeof album !== 'string') return undefined;
  if (route !== '' && route !== 'unlisted') return undefined;
  const trackCount = countOf(v.track_count);
  const missingCount = countOf(v.missing_count);
  if (trackCount === undefined || missingCount === undefined) return undefined;
  return { submissionId: id, state, verdictUnit: unit, artist, album, route, trackCount, missingCount };
}

function missingTrackOf(v: unknown): MissingTrack | undefined {
  if (!isRecord(v)) return undefined;
  const { disc, position, title } = v;
  if (!isPositive(disc) || !isPositive(position) || typeof title !== 'string') return undefined;
  return { disc, position, title };
}

/** A nullable reason: null when the field is null or absent, undefined when it is malformed. */
function nullableReasonOf(value: unknown): Reason | null | undefined {
  return value === null || value === undefined ? null : reasonOf(value);
}

function fileOf(v: unknown): SubmissionFile | undefined {
  if (!isRecord(v)) return undefined;
  const { file_id: fileId, path, size, received } = v;
  if (typeof fileId !== 'string' || !SUBMISSION_ID.test(fileId) || typeof path !== 'string') return undefined;
  if (typeof size !== 'number' || !Number.isSafeInteger(size) || size < 0 || typeof received !== 'boolean') return undefined;
  const reason = nullableReasonOf(v.reason);
  if (reason === undefined) return undefined;
  return { fileId, path, size, received, reason };
}

function eventOf(v: unknown): SubmissionEvent | undefined {
  if (!isRecord(v) || typeof v.kind !== 'string') return undefined;
  const reason = nullableReasonOf(v.reason);
  return reason === undefined ? undefined : { kind: v.kind, reason };
}

function submissionOf(body: Record<string, unknown>, ok: boolean): Submission | undefined {
  const summary = ok ? summaryOf(body) : undefined;
  if (summary === undefined || (body.container !== 'files' && body.container !== 'zip') || !Array.isArray(body.files)) return undefined;
  if (!Array.isArray(body.events)) return undefined;
  const files: SubmissionFile[] = [];
  for (const f of body.files) {
    const file = fileOf(f);
    if (file === undefined) return undefined;
    files.push(file);
  }
  const events: SubmissionEvent[] = [];
  for (const e of body.events) {
    const event = eventOf(e);
    if (event === undefined) return undefined;
    events.push(event);
  }
  const missing = body.missing_tracks ?? [];
  if (!Array.isArray(missing)) return undefined;
  const missingTracks: MissingTrack[] = [];
  for (const m of missing) {
    const track = missingTrackOf(m);
    if (track === undefined) return undefined;
    missingTracks.push(track);
  }
  return { ...summary, container: body.container, events, files, missingTracks };
}

/** Lists the member's own submissions, newest first. */
export function listSubmissions(): Promise<Result<SubmissionSummary[]>> {
  return post('api/v1/list_submissions', {}, (body, ok) => {
    if (!ok || !Array.isArray(body.submissions)) return undefined;
    const rows: SubmissionSummary[] = [];
    for (const r of body.submissions) {
      const row = summaryOf(r);
      if (row === undefined) return undefined;
      rows.push(row);
    }
    return rows;
  });
}

/** Reads one of the member's submissions with its files. */
export function getSubmission(submissionId: string): Promise<Result<Submission>> {
  return post('api/v1/get_submission', { submission_id: submissionId }, submissionOf);
}

/** Ends one of the member's submissions that is still uploading or waits on them. */
export function cancelSubmission(submissionId: string): Promise<Result<Submission>> {
  return post('api/v1/cancel_submission', { submission_id: submissionId }, submissionOf);
}

/**
 * Sends a submission whose check didn't finish back to its check, or an
 * album whose lookup couldn't run, or found nothing, back to its lookup.
 */
export function retrySubmission(submissionId: string): Promise<Result<Submission>> {
  return post('api/v1/retry_submission', { submission_id: submissionId }, submissionOf);
}

/** The names a pushed-back album goes into Unlisted music under. */
export interface UnlistedNames {
  enteredArtist: string;
  enteredAlbum: string;
  enteredYear?: number;
}

/** Takes a pushed-back album into Unlisted music under `names`, with no second upload. */
export function routeUnlisted(submissionId: string, names: UnlistedNames): Promise<Result<Submission>> {
  return post(
    'api/v1/route_unlisted',
    {
      submission_id: submissionId,
      entered_artist: names.enteredArtist,
      entered_album: names.enteredAlbum,
      ...(names.enteredYear !== undefined && { entered_year: names.enteredYear })
    },
    submissionOf
  );
}

/**
 * The tus mount's base URL, beside the pages under the runtime base
 * (`internal/intake/tus.go`), with its trailing slash. A file uploads
 * at this base plus its file id.
 */
export function tusBase(): string {
  return new URL(uploadPath.slice(0, -UPLOAD_PAGE.length) + 'tus/', location.origin).href;
}
