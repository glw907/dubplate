/**
 * What an upload row says: its one status line, the line's tone, its
 * progress bar, and how far home its record sits, read from where the
 * row's bytes stand on this page and its state on the server.
 */
import type { MissingTrack, Reason } from '#lib/api/submissions.js';
import { EARLIER, INCOMPLETE, LIST, REFUSED, SENDING, STATUS_LINES } from '#lib/copy/upload.js';
import type { Upload } from '../store.svelte.js';

/** A status line's tone: one that needs the member, one that failed, one that went in, or none. */
export type RowTone = 'need' | 'bad' | 'good' | '';

export interface RowView {
  status: string;
  tone: RowTone;
  /** The bar's percent, `busy` for an indeterminate bar, or null for none. */
  bar: number | 'busy' | null;
  stage: 0 | 1 | 2 | 3;
}

const MB = 1_000_000;

/** Bytes as whole megabytes, grouped as the deck writes them ("1,149"). */
export function megabytes(bytes: number): string {
  return Math.round(bytes / MB).toLocaleString('en-US');
}

/** "212 of 380 MB": `arrived` of `total`, in megabytes. */
export function countOf(arrived: number, total: number): string {
  return `${megabytes(arrived)}${LIST.of}${megabytes(total)}${LIST.mb}`;
}

function percent(row: Upload): number {
  return row.total === 0 ? 0 : Math.round((row.arrived / row.total) * 100);
}

/** One track of a refused upload, for "Show the 8 tracks": its file name and the reason it was refused, or null. */
export interface RefusedTrack {
  name: string;
  reason: Reason | null;
}

/**
 * Why an upload didn't go in, read from its journey: the counted line,
 * each distinct reason it carried, its tracks, and the stage it reached.
 * A refusal of the whole upload (a twin, one too big) has no tracks.
 */
export interface Refusal {
  status: string;
  reasons: Reason[];
  tracks: RefusedTrack[];
  /** Whether the reason is a twin of what the library holds, which the deck words itself. */
  duplicate: boolean;
  stage: 1 | 2;
}

const DUPLICATE = 'already_in_library';
const TRACK = /\.flac$/i;

/** A reason's label as the start of a line ("too big" reads "Too big"). */
function sentence(label: string): string {
  return label.charAt(0).toUpperCase() + label.slice(1);
}

/** The deck's counted line: "2 of 8 tracks are below CD quality", with its singulars. */
export function countedLine(count: number, total: number, label: string): string {
  const verb = total === 1 ? REFUSED.trackIs : count === 1 ? REFUSED.tracksIs : REFUSED.tracksAre;
  return `${count}${REFUSED.of}${total}${verb}${label}`;
}

/**
 * The refusal of a rejected row, or null until its journey is read. Its
 * tracks are the FLAC files and any file the check refused; the line
 * counts the reason most of them carry.
 */
export function refusalOf(row: Upload): Refusal | null {
  const s = row.detail;
  if (s === null) return null;
  const states = s.events.map((e) => e.kind).filter((k) => k !== 'stalled' && k !== 'rejected');
  const stage = states.includes('matching') ? 2 : 1;
  const tracks = s.files
    .filter((f) => f.reason !== null || TRACK.test(f.path))
    .map((f) => ({ name: f.path.slice(f.path.lastIndexOf('/') + 1), reason: f.reason }));
  const byCode = new Map<string, { reason: Reason; count: number }>();
  for (const t of tracks) {
    if (t.reason === null) continue;
    const seen = byCode.get(t.reason.code);
    byCode.set(t.reason.code, { reason: t.reason, count: (seen?.count ?? 0) + 1 });
  }
  if (byCode.size > 0) {
    const top = [...byCode.values()].reduce((a, b) => (b.count > a.count ? b : a));
    return {
      status: countedLine(top.count, tracks.length, top.reason.label),
      reasons: [...byCode.values()].map((v) => v.reason),
      tracks,
      duplicate: false,
      stage
    };
  }
  const whole = s.events.findLast((e) => e.kind === 'rejected')?.reason ?? null;
  if (whole === null) return { status: '', reasons: [], tracks: [], duplicate: false, stage };
  const duplicate = whole.code === DUPLICATE;
  return { status: duplicate ? REFUSED.duplicate : sentence(whole.label), reasons: [whole], tracks: [], duplicate, stage };
}

/** `lead`, the tracks the album holds, of the tracks its release has, then `tail`. */
function heldOf(row: Upload, lead: string, tail: string): string {
  return `${lead}${row.trackCount}${INCOMPLETE.of}${row.trackCount + row.missingCount}${tail}`;
}

/** How an album in this library reads: with its count when tracks are missing. */
function inLibraryLine(row: Upload): string {
  return row.missingCount > 0 ? heldOf(row, INCOMPLETE.inLead, INCOMPLETE.inTail) : EARLIER.accepted;
}

/**
 * One line of the missing tracks' list: "5. Title", or "2-7. Title" when
 * the album has more than one disc. The title is the release's, outside
 * text the page draws as text.
 */
export function missingLine(track: MissingTrack, multiDisc: boolean): string {
  const place = multiDisc ? `${track.disc}${INCOMPLETE.disc}${track.position}` : `${track.position}`;
  return `${place}${INCOMPLETE.title}${track.title}`;
}

/** How a finished upload reads in "Earlier". */
export function earlierLine(row: Upload): string {
  switch (row.state) {
    case 'accepted':
    case 'admitted':
      return inLibraryLine(row);
    case 'cancelled':
      return EARLIER.cancelled;
    case 'expired':
      return EARLIER.expired;
    case 'rejected':
      return refusalOf(row)?.status ?? '';
    default:
      return '';
  }
}

/** The row's status line, tone, bar, and record position. */
export function viewOf(row: Upload): RowView {
  switch (row.phase) {
    case 'sending':
      return { status: `${SENDING.uploadingLead}${countOf(row.arrived, row.total)}`, tone: '', bar: percent(row), stage: 0 };
    case 'waiting':
      return { status: SENDING.waiting, tone: '', bar: null, stage: 0 };
    case 'stopped':
      return { status: SENDING.stopped, tone: 'need', bar: percent(row), stage: 0 };
    case 'paused':
      return { status: SENDING.paused, tone: row.mismatch === null ? 'need' : 'bad', bar: percent(row), stage: 0 };
    case 'idle':
      break;
  }
  if (row.stalled && (row.state === 'checking' || row.state === 'matching')) {
    return { status: STATUS_LINES.slow, tone: '', bar: 'busy', stage: row.state === 'checking' ? 1 : 2 };
  }
  switch (row.state) {
    case 'uploading':
    case 'checking':
      return { status: row.container === 'zip' ? STATUS_LINES.checkingZip : STATUS_LINES.checking, tone: '', bar: 'busy', stage: 1 };
    case 'check_unfinished':
      return { status: STATUS_LINES.check_unfinished, tone: 'need', bar: null, stage: 1 };
    case 'matching':
      return { status: STATUS_LINES.matching, tone: '', bar: 'busy', stage: 2 };
    case 'match_unavailable':
      return { status: STATUS_LINES.match_unavailable, tone: 'need', bar: null, stage: 2 };
    case 'pushed_back':
      return { status: STATUS_LINES.pushed_back, tone: 'need', bar: null, stage: 2 };
    case 'asked':
      return { status: STATUS_LINES.asked, tone: '', bar: null, stage: 2 };
    case 'accepted': {
      if (row.kind !== 'album') return { status: STATUS_LINES.acceptedUnlisted, tone: 'good', bar: null, stage: 3 };
      const status = row.missingCount > 0 ? heldOf(row, INCOMPLETE.foundLead, INCOMPLETE.foundTail) : STATUS_LINES.accepted;
      return { status, tone: 'good', bar: null, stage: 3 };
    }
    case 'admitted':
      return { status: inLibraryLine(row), tone: 'good', bar: null, stage: 3 };
    case 'rejected': {
      const refusal = refusalOf(row);
      return { status: refusal?.status ?? '', tone: 'bad', bar: null, stage: refusal?.stage ?? 1 };
    }
    case 'cancelled':
    case 'expired':
      return { status: earlierLine(row), tone: '', bar: null, stage: 0 };
  }
}

/**
 * Whether a row on top waits on the member, so the summary above the
 * list can link to it: an album MusicBrainz didn't find, or a refusal
 * the member can act on. A twin of what the library holds asks nothing.
 */
export function needsDecision(row: Upload): boolean {
  if (row.state === 'pushed_back') return true;
  // Until its reasons arrive, a refusal can't say whether it asks anything.
  const refusal = row.state === 'rejected' ? refusalOf(row) : null;
  return refusal !== null && !refusal.duplicate;
}
