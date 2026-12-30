/**
 * What an upload row says: its one status line, the line's tone, its
 * progress bar, and how far home its record sits, read from where the
 * row's bytes stand on this page and its state on the server.
 */
import type { Ask, MissingTrack, Reason } from '#lib/api/submissions.js';
import { servedSiteName } from '#lib/copy/title.js';
import { DECIDED, EARLIER, INCOMPLETE, LIST, REFUSED, SENDING, STATUS_LINES } from '#lib/copy/upload.js';
import { dayOf } from '#lib/dates.js';
import { releaseText } from '#lib/release.js';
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

/** How an accepted album reads until the library has taken it in: where it is going, or its count when tracks are missing. */
function acceptedLine(row: Upload): string {
  if (row.kind !== 'album') return STATUS_LINES.acceptedUnlisted;
  return row.missingCount > 0 ? heldOf(row, INCOMPLETE.foundLead, INCOMPLETE.foundTail) : STATUS_LINES.accepted;
}

/** How an album in a library reads: which library it is and, given `at`, since what day, or its count when tracks are missing. */
function inLibraryLine(row: Upload, at: Date | null = null): string {
  if (row.missingCount > 0) return heldOf(row, INCOMPLETE.inLead, INCOMPLETE.inTail);
  const library = row.kind === 'album' ? servedSiteName() : EARLIER.unlisted;
  if (library === '') return EARLIER.inLibrary;
  return `${EARLIER.addedLead}${library}${at === null ? '' : `${EARLIER.on}${dayOf(at, new Date())}`}`;
}

/** A person's note as a line quotes it. */
function quoted(note: string): string {
  return `${DECIDED.quoteOpen}${note}${DECIDED.quoteClose}`;
}

/**
 * The admin who turned the upload away, or empty when a check refused it.
 * The server names one who dropped a stopped upload, and leaves one who
 * said no to an ask on the ask.
 */
function turnedAwayBy({ state, afterwards }: Upload): string {
  if (state !== 'rejected' || afterwards === null) return '';
  return afterwards.notAddedBy || (afterwards.ask?.outcome === 'reject' ? afterwards.ask.by : '');
}

/** Whether an admin turned the upload away, where a check refused any other rejected one. */
export function turnedAway(row: Upload): boolean {
  return turnedAwayBy(row) !== '';
}

/** The ask an admin handed back, or null. A dropped release is the later news, so it wins over one. */
function handedBack({ afterwards }: Upload): Ask | null {
  return afterwards?.ask?.outcome === 'back' && !afterwards.namedDropped ? afterwards.ask : null;
}

/** Who chose the album's release, and which it is, or empty when dubplate matched it by itself. */
function chosenLine({ afterwards }: Upload): string {
  if (!afterwards?.namedRelease) return '';
  const release = releaseText(afterwards.namedRelease);
  if (release === '') return '';
  const lead = afterwards.ask?.outcome === 'release' ? `${afterwards.ask.by}${DECIDED.theirRelease}` : DECIDED.yourRelease;
  return `${lead}${release}.`;
}

/**
 * What a row says under its status line, as text the page draws as text:
 * a person's note, with whose it is, then the rest. Either is empty when
 * there is none.
 */
export function wordsOf(row: Upload): { note: string; more: string } {
  const { afterwards } = row;
  const ask = afterwards?.ask ?? null;
  if (afterwards === null || row.phase !== 'idle') return { note: '', more: '' };
  switch (row.state) {
    case 'asked':
      return { note: ask?.note ? `${DECIDED.you}${DECIDED.whose}${quoted(ask.note)}` : '', more: '' };
    case 'pushed_back': {
      const back = handedBack(row);
      const lead = afterwards.namedDropped ? DECIDED.droppedMore : back === null ? DECIDED.noMatchMore : '';
      const { expiresAt } = afterwards;
      const expiry = expiresAt === null ? '' : `${DECIDED.expiresLead}${dayOf(expiresAt, new Date())}${DECIDED.expiresTail}`;
      return {
        note: back?.answer ? `${back.by}${DECIDED.whose}${quoted(back.answer)}` : '',
        more: [lead, expiry].filter(Boolean).join(' ')
      };
    }
    case 'accepted':
      return { note: '', more: row.kind === 'album' ? chosenLine(row) : '' };
    case 'rejected': {
      if (!turnedAway(row)) return { note: '', more: '' };
      const note = ask?.outcome === 'reject' && ask.answer ? quoted(ask.answer) : '';
      return { note: '', more: [note, DECIDED.deleted].filter(Boolean).join(' ') };
    }
    default:
      return { note: '', more: '' };
  }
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

/** How a finished upload reads in "Earlier": what became of it, the day, and who decided. */
export function earlierLine(row: Upload): string {
  const { afterwards } = row;
  if (afterwards === null) return '';
  const { ask, addedAt, updatedAt } = afterwards;
  const on = (at: Date): string => dayOf(at, new Date());
  switch (row.state) {
    case 'accepted':
      return acceptedLine(row);
    case 'admitted': {
      const line = inLibraryLine(row, addedAt ?? updatedAt);
      const who = ask?.outcome === 'unlisted' ? `${ask.by}${EARLIER.addedUnlisted}` : chosenLine(row);
      return who === '' ? line : `${line}. ${who}`;
    }
    case 'cancelled':
      return `${EARLIER.cancelledLead}${on(updatedAt)}.`;
    case 'expired':
      return `${EARLIER.expiredLead}${on(updatedAt)}${EARLIER.expiredTail}`;
    case 'rejected': {
      const by = turnedAwayBy(row);
      const decidedAt = ask?.outcome === 'reject' ? ask.decidedAt : null;
      if (by !== '') return `${EARLIER.decidedLead}${by}${EARLIER.decided}${on(decidedAt ?? updatedAt)}.`;
      const why = refusalOf(row)?.status ?? '';
      return `${EARLIER.notAddedLead}${on(updatedAt)}.${why === '' ? '' : ` ${why}.`}`;
    }
    default:
      return '';
  }
}

/** The admin's note on an upload they turned away, for its line in "Earlier", or empty. */
export function earlierNote(row: Upload): string {
  const ask = row.afterwards?.ask;
  if (!turnedAway(row) || ask?.outcome !== 'reject' || !ask.answer) return '';
  return `${ask.by}${DECIDED.whose}${quoted(ask.answer)}`;
}

/**
 * The status of an album the server is looking up: any release, or the
 * one a person chose. An ask stays open while the release an admin chose
 * for it is checked, and until it closes the server doesn't name them.
 */
function matchingLine({ afterwards }: Upload): string {
  if (afterwards?.ask?.outcome === '') return DECIDED.checkingAdmins;
  if (afterwards?.ask?.outcome === 'release') return `${DECIDED.checkingLead}${afterwards.ask.by}${DECIDED.checkingTail}`;
  return afterwards?.namedRelease ? DECIDED.checkingYours : STATUS_LINES.matching;
}

/** The status of an album that waits on the member, by what sent it back to them. */
function pushedBackLine(row: Upload): string {
  if (row.afterwards?.namedDropped) return DECIDED.dropped;
  const back = handedBack(row);
  return back === null ? STATUS_LINES.pushed_back : `${back.by}${DECIDED.leftNote}`;
}

function askedLine({ afterwards }: Upload): string {
  if (!afterwards?.ask) return '';
  return `${DECIDED.askedLead}${dayOf(afterwards.ask.askedAt, new Date())}${DECIDED.askedTail}`;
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
      return { status: matchingLine(row), tone: '', bar: 'busy', stage: 2 };
    case 'match_unavailable':
      return { status: STATUS_LINES.match_unavailable, tone: 'need', bar: null, stage: 2 };
    case 'pushed_back':
      return { status: pushedBackLine(row), tone: 'need', bar: null, stage: 2 };
    case 'asked':
      return { status: askedLine(row), tone: '', bar: null, stage: 2 };
    case 'accepted':
      return { status: acceptedLine(row), tone: 'good', bar: null, stage: 3 };
    case 'admitted':
      return { status: inLibraryLine(row), tone: 'good', bar: null, stage: 3 };
    case 'rejected': {
      const by = turnedAwayBy(row);
      if (by !== '') return { status: `${by}${DECIDED.notAdded}`, tone: 'bad', bar: null, stage: 2 };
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
 * the member can act on. A twin of what the library holds asks nothing,
 * and neither does an upload an admin turned away.
 */
export function needsDecision(row: Upload): boolean {
  if (row.state === 'pushed_back') return true;
  if (turnedAway(row)) return false;
  // Until its reasons arrive, a refusal can't say whether it asks anything.
  const refusal = row.state === 'rejected' ? refusalOf(row) : null;
  return refusal !== null && !refusal.duplicate;
}
