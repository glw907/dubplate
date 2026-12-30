/**
 * The admins' queue (`internal/ops/queue.go`, contract
 * `internal/ops/opshttp/openapi.yaml`): the uploads members asked about,
 * the problems they reported, and an album that stopped partway in.
 */
import { isRecord, oneOf, post, type Result } from './request.js';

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
  /** The admin whose chosen release the album did not fit, or empty when none was chosen. */
  droppedBy: string;
}

const REPORT_KINDS = ['names', 'audio', 'cover', 'missing', 'other'] as const;
export type ReportKind = (typeof REPORT_KINDS)[number];

/** A problem a member reported with an album in the library. */
export interface WaitingReport {
  reportId: string;
  who: string;
  reportedAt: Date;
  kind: ReportKind;
  title: string;
  artist: string;
  coverHash: string | null;
  /** The track the report names, or null for the whole album. */
  track: { number: number; title: string } | null;
  note: string;
}

const STOP_CAUSES = ['changed', 'held', 'other'] as const;
export type StopCause = (typeof STOP_CAUSES)[number];

/** An album that stopped partway into the library, which holds up every later one. */
export interface StoppedAlbum {
  submissionId: string;
  who: string;
  artist: string;
  album: string;
  stoppedAt: Date;
  cause: StopCause;
}

const OUTCOMES = ['release', 'unlisted', 'back', 'reject', 'cancelled', 'gone'] as const;
export type SettledOutcome = (typeof OUTCOMES)[number];

/** How an ask stopped waiting. */
export interface SettledAsk {
  album: string;
  outcome: SettledOutcome;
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
}

/** Whether `value` has the shape of the server's ids, which is the only shape to send it. */
export const isId = (value: unknown): value is string => typeof value === 'string' && /^[0-9a-f]{32}$/.test(value);

const isText = (value: unknown): value is string => typeof value === 'string';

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

function dateOf(value: unknown): Date | undefined {
  const date = isText(value) ? new Date(value) : undefined;
  return date === undefined || Number.isNaN(date.getTime()) ? undefined : date;
}

function askOf(value: Record<string, unknown>): WaitingAsk | undefined {
  const { submission_id: submissionId, who, note, artist, album, track_count: trackCount = 0 } = value;
  const { entered_artist: enteredArtist, entered_album: enteredAlbum, dropped_by: droppedBy = '' } = value;
  const askedAt = dateOf(value.asked_at);
  if (!isId(submissionId) || askedAt === undefined || typeof trackCount !== 'number') return undefined;
  if (!isText(who) || !isText(note) || !isText(artist) || !isText(album)) return undefined;
  if (!isText(enteredArtist) || !isText(enteredAlbum) || !isText(droppedBy)) return undefined;
  return { submissionId, who, askedAt, note, artist, album, trackCount, enteredArtist, enteredAlbum, droppedBy };
}

function reportOf(value: Record<string, unknown>): WaitingReport | undefined {
  const { report_id: reportId, who, kind, note, album, track = null } = value;
  const reportedAt = dateOf(value.reported_at);
  if (!isId(reportId) || reportedAt === undefined || !oneOf(REPORT_KINDS, kind) || !isText(who) || !isText(note)) return undefined;
  if (!isRecord(album)) return undefined;
  const { title, artist, cover_hash: coverHash } = album;
  if (!isText(title) || !isText(artist)) return undefined;
  if (coverHash !== null && !(isText(coverHash) && /^[0-9a-f]{64}$/.test(coverHash))) return undefined;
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
  if (!isRecord(body)) return undefined;
  const asks = listOf(body.asks, askOf);
  const reports = listOf(body.reports, reportOf);
  const stopped = listOf(body.stopped, stoppedOf);
  const settled = body.settled === undefined ? null : settledOf(body.settled);
  if (asks === undefined || reports === undefined || stopped === undefined || settled === undefined) return undefined;
  return { asks, reports, stopped, settled };
}

/** Reads what waits on the caller. `named` is an ask to say the outcome of when it no longer waits, or null for none. */
export function listWaiting(named: string | null): Promise<Result<WaitingList>> {
  return post('api/v1/list_waiting', named === null ? {} : { submission_id: named }, (body, ok) => (ok ? decodeWaiting(body) : undefined));
}
