/**
 * The upload page's `/api/v1` operations (`internal/ops/opshttp/mount.go`,
 * contract `openapi.yaml`), decoded at this boundary into camelCase types.
 *
 * `create_submission` refuses a manifest with `error.rejects`, which
 * `request.ts`'s {@link post} hands on in the refusal's `error`, so a
 * refusal is read here into `refused_manifest` with every reason the
 * server listed.
 */
import type { Release } from '../release.js';
import { OUTCOMES } from './queue.js';
import { dateOf, isId, isRecord, oneOf, post, serverURL, type Failure, type Result } from './request.js';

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

function createdOf(body: Record<string, unknown>): CreatedSubmission | undefined {
  if (!isId(body.submission_id)) return undefined;
  if (!Array.isArray(body.files)) return undefined;
  const files: CreatedSubmission['files'] = [];
  for (const f of body.files) {
    if (!isRecord(f) || typeof f.path !== 'string' || !isId(f.file_id)) {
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

/**
 * Declares one upload through {@link post}. A 400 that lists reasons
 * (`error.rejects`) answers `refused_manifest`; any other failure answers
 * `failure`, with any reasons it listed.
 */
export async function createSubmission(s: NewSubmission): Promise<CreateResult> {
  const result = await post(
    'api/v1/create_submission',
    wireOf(s),
    (body, ok) => (ok ? createdOf(body) : undefined),
    AbortSignal.timeout(CREATE_TIMEOUT_MS)
  );
  if (result.kind === 'ok') return result;
  if (result.kind !== 'refused') return { kind: 'failure', failure: result, reasons: [] };
  const rejects = rejectsOf(result.error.rejects);
  if (rejects !== null && result.status === 400) return { kind: 'refused_manifest', failure: result, rejects };
  return { kind: 'failure', failure: result, reasons: rejects === null ? [] : [...rejects.submission, ...rejects.files.map((f) => f.reason)] };
}

/** Every state a submission can hold, in journey order (`internal/intake/submission.go`). */
export const STATES = [
  'uploading',
  'checking',
  'check_unfinished',
  'matching',
  'pushed_back',
  'asked',
  'match_unavailable',
  'accepted',
  'admitted',
  'rejected',
  'cancelled',
  'expired'
] as const;

export type State = (typeof STATES)[number];

/** The member's question to the admins about one upload, and what became of it. */
export interface Ask {
  askedAt: Date;
  /** The member's note, empty when they left none. */
  note: string;
  /** Empty while the question waits. */
  outcome: '' | (typeof OUTCOMES)[number];
  /** The admin who decided, empty until one does. */
  by: string;
  /** The admin's note back, empty when they left none. */
  answer: string;
  /** Null while the question waits. */
  decidedAt: Date | null;
}

/** What people and the library decided about an upload, and when. */
export interface Afterwards {
  /** The release a person chose for the album, or null when dubplate matched it by itself. */
  namedRelease: Release | null;
  /** Whether dubplate dropped the chosen release because the album could not be added under it. */
  namedDropped: boolean;
  ask: Ask | null;
  /** The admin who turned the upload away, empty when none did. */
  notAddedBy: string;
  /** The files the library did not keep. The server stops the list early, and `droppedCount` is the whole number. */
  droppedExtras: string[];
  droppedCount: number;
  /** When dubplate deletes the upload if nothing changes, or null when it does not expire. */
  expiresAt: Date | null;
  /** When the library took the album in, or null until it does. */
  addedAt: Date | null;
  updatedAt: Date;
}

/**
 * One row of `list_submissions`: the member's own submission, newest
 * first. An album with tracks missing holds `trackCount` of
 * `trackCount + missingCount` tracks; either count is 0 when the server
 * leaves it out.
 */
export interface SubmissionSummary extends Afterwards {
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

/** A field the server leaves out when it has none: `absent` then, or undefined when `decode` cannot read it. */
function optional<T, A>(value: unknown, absent: A, decode: (value: unknown) => T | undefined): T | A | undefined {
  return value === undefined ? absent : decode(value);
}

function textOf(value: unknown): string | undefined {
  return typeof value === 'string' ? value : undefined;
}

function releaseOf(v: unknown): Release | undefined {
  if (!isRecord(v)) return undefined;
  const title = optional(v.title, '', textOf);
  const year = countOf(v.year);
  const country = optional(v.country, '', textOf);
  const label = optional(v.label, '', textOf);
  if (title === undefined || year === undefined || country === undefined || label === undefined) return undefined;
  return { title, year, country, label };
}

function askOf(v: unknown): Ask | undefined {
  if (!isRecord(v)) return undefined;
  const askedAt = dateOf(v.asked_at);
  const note = optional(v.note, '', textOf);
  const outcome = optional(v.outcome, '' as const, (value) => (oneOf(OUTCOMES, value) ? value : undefined));
  const by = optional(v.by, '', textOf);
  const answer = optional(v.answer, '', textOf);
  const decidedAt = optional(v.decided_at, null, dateOf);
  if (askedAt === undefined || note === undefined || outcome === undefined) return undefined;
  if (by === undefined || answer === undefined || decidedAt === undefined) return undefined;
  return { askedAt, note, outcome, by, answer, decidedAt };
}

function pathsOf(value: unknown): string[] | undefined {
  return Array.isArray(value) && value.every((path) => typeof path === 'string') ? value : undefined;
}

function afterwardsOf(v: Record<string, unknown>): Afterwards | undefined {
  const namedRelease = optional(v.named_release, null, releaseOf);
  const namedDropped = v.named_dropped === undefined ? false : v.named_dropped;
  const ask = optional(v.ask, null, askOf);
  const notAddedBy = optional(v.not_added_by, '', textOf);
  const droppedExtras = optional(v.dropped_extras, [], pathsOf);
  const droppedCount = countOf(v.dropped_count);
  const expiresAt = optional(v.expires_at, null, dateOf);
  const addedAt = optional(v.added, null, (added) => (isRecord(added) ? dateOf(added.added_at) : undefined));
  const updatedAt = dateOf(v.updated_at);
  if (namedRelease === undefined || typeof namedDropped !== 'boolean' || ask === undefined || notAddedBy === undefined) return undefined;
  if (droppedExtras === undefined || droppedCount === undefined) return undefined;
  if (expiresAt === undefined || addedAt === undefined || updatedAt === undefined) return undefined;
  return { namedRelease, namedDropped, ask, notAddedBy, droppedExtras, droppedCount, expiresAt, addedAt, updatedAt };
}

function summaryOf(v: unknown): SubmissionSummary | undefined {
  if (!isRecord(v)) return undefined;
  const { submission_id: id, state, verdict_unit: unit, artist, album, route } = v;
  if (!isId(id) || !oneOf(STATES, state)) return undefined;
  if ((unit !== 'album' && unit !== 'track') || typeof artist !== 'string' || typeof album !== 'string') return undefined;
  if (route !== '' && route !== 'unlisted') return undefined;
  const trackCount = countOf(v.track_count);
  const missingCount = countOf(v.missing_count);
  const afterwards = afterwardsOf(v);
  if (trackCount === undefined || missingCount === undefined || afterwards === undefined) return undefined;
  return { submissionId: id, state, verdictUnit: unit, artist, album, route, trackCount, missingCount, ...afterwards };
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
  if (!isId(fileId) || typeof path !== 'string') return undefined;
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

/** `ask_admin` and `name_release` answer an empty object: the upload is read again for where it stands. */
const accepted = (_answer: unknown, ok: boolean): null | undefined => (ok ? null : undefined);

/** Asks the admins about a pushed-back album, with the member's `note` when it says anything. */
export function askAdmin(submissionId: string, note: string): Promise<Result<null>> {
  return post('api/v1/ask_admin', { submission_id: submissionId, ...(note.trim() !== '' && { note }) }, accepted);
}

/** Names the MusicBrainz release a pushed-back album is, by its page's address, which the server checks. */
export function nameRelease(submissionId: string, release: string): Promise<Result<null>> {
  return post('api/v1/name_release', { submission_id: submissionId, release }, accepted);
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
  return new URL(serverURL('tus/'), location.origin).href;
}
