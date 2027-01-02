/**
 * The admins' queue (`internal/ops/queue.go`, contract
 * `internal/ops/opshttp/openapi.yaml`): the uploads members asked about,
 * the problems they reported, and an album that stopped partway in. The
 * member's side of the reports is here too: finding the album, reporting
 * it, and what became of it.
 */
import { releaseOf } from './release.js';
import { dateOf, isCount, isCoverHash, isId, isRecord, listOf, oneOf, post, type Failure, type Result } from './request.js';
import type { Release } from '#lib/release.js';

/** The kinds of album someone can say Unlisted music is, as `entered_kind` carries them. */
export const ENTERED_KINDS = [
  'album',
  'ep',
  'single',
  'live',
  'compilation',
  'mixtape',
  'dj_mix',
  'soundtrack',
  'remixes',
  'demo',
  'spoken_word'
] as const;

export type EnteredKind = (typeof ENTERED_KINDS)[number];

export const isEnteredKind = (value: unknown): value is EnteredKind => oneOf(ENTERED_KINDS, value);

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
  enteredKind: EnteredKind | undefined;
  /** The admin whose chosen release the album did not fit, or empty when none was chosen. */
  droppedBy: string;
}

/** Every kind of problem a member can report. */
export const REPORT_KINDS = ['names', 'audio', 'cover', 'missing', 'other'] as const;

export type ReportKind = (typeof REPORT_KINDS)[number];

export const isReportKind = (value: unknown): value is ReportKind => oneOf(REPORT_KINDS, value);

/** A problem a member reported with an album in the library. */
export interface WaitingReport {
  reportId: string;
  albumId: string;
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
  const { entered_artist: enteredArtist, entered_album: enteredAlbum, entered_year: enteredYear = null, entered_kind: enteredKind, dropped_by: droppedBy = '' } = value;
  const askedAt = dateOf(value.asked_at);
  if (!isId(submissionId) || askedAt === undefined || typeof trackCount !== 'number') return undefined;
  if (!isText(who) || !isText(note) || !isText(artist) || !isText(album)) return undefined;
  if (!isText(enteredArtist) || !isText(enteredAlbum) || !isText(droppedBy)) return undefined;
  if (enteredYear !== null && typeof enteredYear !== 'number') return undefined;
  if (enteredKind !== undefined && !isEnteredKind(enteredKind)) return undefined;
  return { submissionId, who, askedAt, note, artist, album, trackCount, enteredArtist, enteredAlbum, enteredYear, enteredKind, droppedBy };
}

/** What an album is drawn by, or undefined when `value` lacks any of it. */
function sleeveOf(value: unknown): { title: string; artist: string; coverHash: string | null } | undefined {
  if (!isRecord(value)) return undefined;
  const { title, artist, cover_hash: coverHash } = value;
  if (!isText(title) || !isText(artist)) return undefined;
  if (coverHash !== null && !isCoverHash(coverHash)) return undefined;
  return { title, artist, coverHash };
}

/** What a report's row says of the problem itself, to an admin or to the member who sent it. */
function problemOf(value: Record<string, unknown>): Omit<WaitingReport, 'who' | 'note' | 'albumId'> | undefined {
  const { report_id: reportId, kind, track = null } = value;
  const reportedAt = dateOf(value.reported_at);
  const sleeve = sleeveOf(value.album);
  if (!isId(reportId) || reportedAt === undefined || !isReportKind(kind) || sleeve === undefined) return undefined;
  const problem = { reportId, reportedAt, kind, ...sleeve };
  if (track === null) return { ...problem, track };
  if (!isRecord(track) || typeof track.number !== 'number' || !isText(track.title)) return undefined;
  return { ...problem, track: { number: track.number, title: track.title } };
}

function reportOf(value: Record<string, unknown>): WaitingReport | undefined {
  const { who, note } = value;
  const problem = problemOf(value);
  const albumId = isRecord(value.album) ? value.album.album_id : undefined;
  if (problem === undefined || !isId(albumId) || !isText(who) || !isText(note)) return undefined;
  return { ...problem, albumId, who, note };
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
  | { move: 'unlisted'; artist: string; album: string; year?: number; entered_kind?: EnteredKind }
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
  /** The admin who closed it, or empty to its sender when that admin is gone. */
  by: string;
}

/** Who closed the report first and how, when `failure` refuses a write for that reason, or null. */
export function closedFirst(failure: Failure): ClosedReport | null {
  if (failure.kind !== 'refused' || !isRecord(failure.error.decided)) return null;
  const { outcome, by } = failure.error.decided;
  return oneOf(CLOSINGS, outcome) && isText(by) ? { outcome, by } : null;
}

/** An album in the library that a member can report. */
export interface FoundAlbum {
  albumId: string;
  title: string;
  artist: string;
  coverHash: string | null;
  year: number | null;
  /** In the album's order. `number` starts over on each disc. */
  tracks: { trackId: string; disc: number; number: number; title: string }[];
}

function trackOf(value: Record<string, unknown>): FoundAlbum['tracks'][number] | undefined {
  const { track_id: trackId, disc, number, title } = value;
  if (!isId(trackId) || typeof disc !== 'number' || typeof number !== 'number' || !isText(title)) return undefined;
  return { trackId, disc, number, title };
}

function foundOf(value: Record<string, unknown>): FoundAlbum | undefined {
  const { album_id: albumId, year = null } = value;
  const sleeve = sleeveOf(value);
  const tracks = listOf(value.tracks, trackOf);
  if (!isId(albumId) || sleeve === undefined || tracks === undefined) return undefined;
  if (year !== null && typeof year !== 'number') return undefined;
  return { albumId, ...sleeve, year, tracks };
}

/** Finds the library's albums whose artist or title matches `query`. The server answers the first few. */
export function findAlbums(query: string): Promise<Result<FoundAlbum[]>> {
  return post(
    'api/v1/find_albums',
    { q: query },
    (body, ok) => (ok && isRecord(body) ? listOf(body.albums, foundOf) : undefined),
    AbortSignal.timeout(READ_TIMEOUT_MS)
  );
}

/** How far an album's latest repair is, or that it failed. `total` is 0 until the server has counted the files. */
export type AlbumRepair = { state: 'updating'; done: number; total: number } | { state: 'failed' };

/** An album as an admin fixes it. */
export interface FixableAlbum {
  /** The release's id as the library stores it, which need not be a MusicBrainz one, or empty. */
  releaseId: string;
  release: Release | null;
  /** Null when the last repair went through, or there was none. */
  repair: AlbumRepair | null;
}

function repairOf(value: unknown): AlbumRepair | undefined {
  if (!isRecord(value)) return undefined;
  if (dateOf(value.failed_at) !== undefined) return { state: 'failed' };
  const { done, total } = value;
  return isCount(done) && isCount(total) ? { state: 'updating', done, total } : undefined;
}

function fixableOf(value: Record<string, unknown>): FixableAlbum | undefined {
  const { release: named = null, repair: latest = null } = value;
  const repair = latest === null ? null : repairOf(latest);
  if (repair === undefined) return undefined;
  if (named === null) return { releaseId: '', release: null, repair };
  if (!isRecord(named) || !isText(named.release_id)) return undefined;
  const release = releaseOf(named);
  return release === undefined ? undefined : { releaseId: named.release_id, release, repair };
}

/** Reads one album's release and how its repair goes, or null when the library doesn't have the album anymore. */
export function readAlbum(albumId: string): Promise<Result<FixableAlbum | null>> {
  return post(
    'api/v1/find_albums',
    { album_id: albumId },
    (body, ok) => {
      const albums = ok && isRecord(body) ? listOf(body.albums, fixableOf) : undefined;
      return albums === undefined ? undefined : (albums[0] ?? null);
    },
    AbortSignal.timeout(READ_TIMEOUT_MS)
  );
}

/**
 * Has the server match an album's files to another release, for the report
 * that asked. It answers before the files change, and wants a recent
 * sign-in. The report stays open.
 */
export function changeRelease(albumId: string, release: string, reportId: string): Promise<Result<null>> {
  return post('api/v1/change_release', { album_id: albumId, release, report_id: reportId }, written);
}

/** A problem to report. */
interface NewReport {
  albumId: string;
  /** Empty for the whole album. */
  trackId: string;
  kind: ReportKind;
  /** May be empty. */
  note: string;
}

/** Reports a problem to the admins. */
export function reportProblem({ albumId, trackId, kind, note }: NewReport): Promise<Result<null>> {
  return post(
    'api/v1/report_problem',
    { album_id: albumId, ...(trackId !== '' && { track_id: trackId }), kind, ...(note !== '' && { note }) },
    written
  );
}

/** A problem the caller reported. */
export interface MyReport extends Omit<WaitingReport, 'who' | 'albumId'> {
  /** How it was closed, or null while it waits. */
  closed: (ClosedReport & { at: Date; answer: string }) | null;
}

function myReportOf(value: Record<string, unknown>): MyReport | undefined {
  const { note = '', outcome, by = '', answer = '' } = value;
  const problem = problemOf(value);
  if (problem === undefined || !isText(note)) return undefined;
  if (outcome === 'open') return { ...problem, note, closed: null };
  const at = dateOf(value.closed_at);
  if (!oneOf(CLOSINGS, outcome) || at === undefined || !isText(by) || !isText(answer)) return undefined;
  return { ...problem, note, closed: { outcome, by, at, answer } };
}

/** Reads the problems the caller reported, newest first. */
export function listMyReports(): Promise<Result<MyReport[]>> {
  return post(
    'api/v1/list_my_reports',
    {},
    (body, ok) => (ok && isRecord(body) ? listOf(body.reports, myReportOf) : undefined),
    AbortSignal.timeout(READ_TIMEOUT_MS)
  );
}
