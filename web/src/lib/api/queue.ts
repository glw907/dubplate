/**
 * The admins' queue (`internal/ops/queue.go`, contract
 * `internal/ops/opshttp/openapi.yaml`): the uploads members asked about,
 * the problems they reported, and an album that stopped partway in.
 */
import { dateOf, isCoverHash, isId, isRecord, listOf, oneOf, post, type Failure, type Result } from './request.js';

/** An upload whose member asked an admin to choose for it. */
export interface WaitingAsk {
  submissionId: string;
  /** The member's display name. */
  who: string;
  askedAt: Date;
  /** What the member wrote, or empty. */
  note: string;
  /** The names the upload's files carry; either may be empty. */
  artist: string;
  album: string;
  /** Zero when the server could not count them. */
  trackCount: number;
  /** The names the member typed in place of the files'; either may be empty. */
  enteredArtist: string;
  enteredAlbum: string;
  enteredYear: number | null;
  /** The admin whose chosen release the album did not fit, or empty when none was chosen. */
  droppedBy: string;
}

const REPORT_KINDS = ['names', 'audio', 'cover', 'missing', 'other'] as const;

/** A problem a member reported with an album in the library. */
export interface WaitingReport {
  reportId: string;
  who: string;
  reportedAt: Date;
  kind: (typeof REPORT_KINDS)[number];
  title: string;
  artist: string;
  coverHash: string | null;
  /** The track the report names, or null for the whole album. */
  track: { number: number; title: string } | null;
  note: string;
}

const STOP_CAUSES = ['changed', 'held', 'other'] as const;

/** An album that stopped partway into the library, which holds up every later one. */
export interface StoppedAlbum {
  submissionId: string;
  who: string;
  artist: string;
  album: string;
  stoppedAt: Date;
  cause: (typeof STOP_CAUSES)[number];
}

/** Every way an ask stops waiting. */
export const OUTCOMES = ['release', 'unlisted', 'back', 'reject', 'cancelled', 'gone'] as const;

/** How an ask stopped waiting. */
export interface SettledAsk {
  album: string;
  outcome: (typeof OUTCOMES)[number];
  /** The admin who decided it, or for `cancelled` the member who canceled it. Empty for `gone`. */
  who: string;
}

/** What waits on the caller. Each list is empty for a member who decides nothing. */
export interface WaitingList {
  /** Oldest first, as the reports are. */
  asks: WaitingAsk[];
  reports: WaitingReport[];
  stopped: StoppedAlbum[];
  /** The ask the request named, or null while it waits and for a member who may not know. */
  settled: SettledAsk | null;
  /** The days a member has to act on an upload that an admin sends back. */
  holdDays: number;
}

const isText = (value: unknown): value is string => typeof value === 'string';

function askOf(value: Record<string, unknown>): WaitingAsk | undefined {
  const { submission_id: submissionId, who, note, artist, album, track_count: trackCount = 0 } = value;
  const { entered_artist: enteredArtist, entered_album: enteredAlbum, entered_year: enteredYear = null, dropped_by: droppedBy = '' } = value;
  const askedAt = dateOf(value.asked_at);
  if (!isId(submissionId) || askedAt === undefined || typeof trackCount !== 'number') return undefined;
  if (!isText(who) || !isText(note) || !isText(artist) || !isText(album)) return undefined;
  if (!isText(enteredArtist) || !isText(enteredAlbum) || !isText(droppedBy)) return undefined;
  if (enteredYear !== null && typeof enteredYear !== 'number') return undefined;
  return { submissionId, who, askedAt, note, artist, album, trackCount, enteredArtist, enteredAlbum, enteredYear, droppedBy };
}

function reportOf(value: Record<string, unknown>): WaitingReport | undefined {
  const { report_id: reportId, who, kind, note, album, track = null } = value;
  const reportedAt = dateOf(value.reported_at);
  if (!isId(reportId) || reportedAt === undefined || !oneOf(REPORT_KINDS, kind) || !isText(who) || !isText(note)) return undefined;
  if (!isRecord(album)) return undefined;
  const { title, artist, cover_hash: coverHash } = album;
  if (!isText(title) || !isText(artist)) return undefined;
  if (coverHash !== null && !isCoverHash(coverHash)) return undefined;
  const report = { reportId, who, reportedAt, kind, title, artist, coverHash, note };
  if (track === null) return { ...report, track };
  if (!isRecord(track) || typeof track.number !== 'number' || !isText(track.title)) return undefined;
  return { ...report, track: { number: track.number, title: track.title } };
}

function stoppedOf(value: Record<string, unknown>): StoppedAlbum | undefined {
  const { submission_id: submissionId, who, artist, album, cause } = value;
  const stoppedAt = dateOf(value.stopped_at);
  if (!isId(submissionId) || stoppedAt === undefined || !oneOf(STOP_CAUSES, cause)) return undefined;
  if (!isText(who) || !isText(artist) || !isText(album)) return undefined;
  return { submissionId, who, artist, album, stoppedAt, cause };
}

function settledOf(value: unknown): SettledAsk | undefined {
  if (!isRecord(value) || !isText(value.album) || !oneOf(OUTCOMES, value.outcome)) return undefined;
  const { album, outcome, by = '', who = '' } = value;
  if (!isText(by) || !isText(who)) return undefined;
  return { album, outcome, who: outcome === 'cancelled' ? who : by };
}

function decodeWaiting(body: unknown): WaitingList | undefined {
  if (!isRecord(body) || typeof body.hold_days !== 'number') return undefined;
  const asks = listOf(body.asks, askOf);
  const reports = listOf(body.reports, reportOf);
  const stopped = listOf(body.stopped, stoppedOf);
  const settled = body.settled === undefined ? null : settledOf(body.settled);
  if (asks === undefined || reports === undefined || stopped === undefined || settled === undefined) return undefined;
  return { asks, reports, stopped, settled, holdDays: body.hold_days };
}

/** How long a read may take, after which it fails as a dropped connection does. */
const READ_TIMEOUT_MS = 30_000;

/** Reads what waits on the caller. `named` is an ask to say the outcome of when it no longer waits, or null for none. */
export function listWaiting(named: string | null): Promise<Result<WaitingList>> {
  return post(
    'api/v1/list_waiting',
    named === null ? {} : { submission_id: named },
    (body, ok) => (ok ? decodeWaiting(body) : undefined),
    AbortSignal.timeout(READ_TIMEOUT_MS)
  );
}

/** The answer to a write here, which carries nothing beyond having worked. */
const written = (_body: unknown, ok: boolean): null | undefined => (ok ? null : undefined);

/** What an admin chooses for an ask, in the request's words. */
export type Decision =
  | { move: 'release'; release: string }
  | { move: 'unlisted'; artist: string; album: string; year?: number }
  | { move: 'back' | 'reject'; note: string };

/** Settles an ask. `reject` deletes the uploaded files, and the server wants a recent sign-in for it. */
export function decideAsk(submissionId: string, decision: Decision): Promise<Result<null>> {
  return post('api/v1/decide_ask', { submission_id: submissionId, ...decision }, written);
}

/** Closes a report with an answer, which the member who sent it reads. */
export function answerReport(reportId: string, note: string): Promise<Result<null>> {
  return post('api/v1/answer_report', { report_id: reportId, note }, written);
}

/** Closes a report with nothing to do. `note` may be empty. */
export function dismissReport(reportId: string, note: string): Promise<Result<null>> {
  return post('api/v1/dismiss_report', { report_id: reportId, ...(note !== '' && { note }) }, written);
}

/** Asks for another try at a stopped album. It answers before the server has tried. */
export function retryStopped(submissionId: string): Promise<Result<null>> {
  return post('api/v1/retry_stopped', { submission_id: submissionId }, written);
}

/** Gives up on a stopped album and deletes its files. The server wants a recent sign-in for it. */
export function dropStopped(submissionId: string): Promise<Result<null>> {
  return post('api/v1/drop_stopped', { submission_id: submissionId }, written);
}

const CLOSINGS = ['answered', 'dismissed'] as const;

/** How a report was closed. */
export interface ClosedReport {
  outcome: (typeof CLOSINGS)[number];
  /** The admin who closed it. */
  by: string;
}

/** Who closed the report first and how, when `failure` refuses a write for that reason, or null. */
export function closedFirst(failure: Failure): ClosedReport | null {
  if (failure.kind !== 'refused' || !isRecord(failure.error.decided)) return null;
  const { outcome, by } = failure.error.decided;
  return oneOf(CLOSINGS, outcome) && isText(by) ? { outcome, by } : null;
}
