import type { ClosedReport, SettledAsk, StoppedAlbum, WaitingAsk, WaitingList, WaitingReport } from '#lib/api/queue.js';
import { WAITING } from '#lib/copy/waiting.js';
import { dayOf } from '#lib/dates.js';

/** One thing that waits, as its row draws it. */
export interface WaitingRow {
  /** The ask's or album's submission id, or the report's id. */
  id: string;
  tone: 'need' | 'bad' | undefined;
  name: string;
  /** Who the album is by and what else identifies it, or empty when nothing does. */
  facts: string;
  line: string;
  /** The member's note in quotation marks, or empty. */
  note: string;
  coverHash: string | null;
  /** What the row is about. Exactly one of the three is set. */
  ask: WaitingAsk | null;
  report: WaitingReport | null;
  stopped: StoppedAlbum | null;
}

const factsOf = (artist: string, more = ''): string => [artist && WAITING.by(artist), more].filter((fact) => fact !== '').join(', ');

const noteOf = (note: string): string => (note === '' ? '' : WAITING.note(note));

/** The album as its row names it, or empty when it has no name. */
export const albumOf = (ask: WaitingAsk): string => ask.album || ask.enteredAlbum;

function askRow(ask: WaitingAsk, reader: string, now: Date): WaitingRow {
  const on = dayOf(ask.askedAt, now);
  const dropped = ask.droppedBy !== '';
  return {
    id: ask.submissionId,
    tone: dropped ? 'need' : undefined,
    name: albumOf(ask) || WAITING.no_name,
    facts: factsOf(ask.artist || ask.enteredArtist, ask.trackCount > 0 ? WAITING.tracks(ask.trackCount) : ''),
    line: dropped ? WAITING.dropped(ask.who, ask.droppedBy === reader ? null : ask.droppedBy, on) : WAITING.ask(ask.who, on),
    note: noteOf(ask.note),
    coverHash: null,
    ask,
    report: null,
    stopped: null
  };
}

function reportRow(report: WaitingReport, now: Date): WaitingRow {
  const { who, track } = report;
  const problem = WAITING[`kind_${report.kind}`];
  const on = dayOf(report.reportedAt, now);
  return {
    id: report.reportId,
    tone: undefined,
    name: report.title,
    facts: factsOf(report.artist),
    line: track === null ? WAITING.report(who, problem, on) : WAITING.report_track(who, problem, track.number, track.title, on),
    note: noteOf(report.note),
    coverHash: report.coverHash,
    ask: null,
    report,
    stopped: null
  };
}

function stopLine(stopped: StoppedAlbum, library: string, now: Date): string {
  switch (stopped.cause) {
    case 'changed':
      return WAITING.stop_changed(library, dayOf(stopped.stoppedAt, now));
    case 'held':
      return WAITING.stop_held(library, stopped.album);
    case 'other':
      return WAITING.stop_other(stopped.album);
  }
}

/** The rows of `list`, any stopped album first, then the asks and reports together, oldest first. */
export function rowsOf(list: WaitingList, reader: string, library: string, now: Date): WaitingRow[] {
  const stopped = list.stopped.map(
    (album): WaitingRow => ({
      id: album.submissionId,
      tone: 'bad',
      name: album.album || WAITING.no_name,
      facts: factsOf(album.artist, WAITING.uploaded_by(album.who)),
      line: stopLine(album, library, now),
      note: '',
      coverHash: null,
      ask: null,
      report: null,
      stopped: album
    })
  );
  const sent = [
    ...list.asks.map((ask) => ({ at: ask.askedAt, row: askRow(ask, reader, now) })),
    ...list.reports.map((report) => ({ at: report.reportedAt, row: reportRow(report, now) }))
  ].sort((a, b) => a.at.getTime() - b.at.getTime());
  return [...stopped, ...sent.map(({ row }) => row)];
}

/** Whoever settled something first, as a line about it opens. */
const firstOf = (who: string, reader: string): string => (who !== '' && who === reader ? WAITING.you : who || WAITING.someone);

/** How an ask that no longer waits ended. */
export const settledLine = (ask: SettledAsk, reader: string): string =>
  WAITING[`settled_${ask.outcome}`](firstOf(ask.who, reader), WAITING.quoted(ask.album));

/** How a report that was closed first ended. */
export const closedLine = ({ by, outcome }: ClosedReport, reader: string): string => WAITING[`closed_${outcome}`](firstOf(by, reader));
