/**
 * What an upload row says: its one status line, the line's tone, its
 * progress bar, and how far home its record sits, read from where the
 * row's bytes stand on this page and its state on the server.
 */
import { LIST, SENDING, STATUS_LINES } from '#lib/copy/upload.js';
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
    case 'accepted':
      return { status: row.kind === 'album' ? STATUS_LINES.accepted : STATUS_LINES.acceptedUnlisted, tone: 'good', bar: null, stage: 3 };
    default:
      return { status: '', tone: '', bar: null, stage: 0 };
  }
}

/** Whether the row waits on the member's decision, so the summary above the list links to it. */
export function needsDecision(row: Upload): boolean {
  return row.state === 'pushed_back';
}
