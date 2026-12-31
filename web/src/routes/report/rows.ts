import type { MyReport } from '#lib/api/queue.js';
import { REPORT } from '#lib/copy/report.js';
import { dayOf } from '#lib/dates.js';

/** What the row about one of the member's reports draws. */
export interface ReportRow {
  id: string;
  name: string;
  facts: string;
  line: string;
  /** What was said last, with who said it, or empty. */
  note: string;
  coverHash: string | null;
}

/** The row for `report`, as the member named `reader` reads it on the day of `now`. */
export function rowOf(report: MyReport, reader: string, now: Date): ReportRow {
  const { track, closed } = report;
  const problem = REPORT[`short_${report.kind}`];
  const by = closed === null || closed.by === '' ? REPORT.an_admin : closed.by === reader ? REPORT.you : closed.by;
  return {
    id: report.reportId,
    name: report.title,
    facts: [
      report.artist,
      track === null ? problem : REPORT.on_track(problem, track.number),
      REPORT.sent_on(dayOf(report.reportedAt, now))
    ]
      .filter((fact) => fact !== '')
      .join(', '),
    line: closed === null ? REPORT.waits : REPORT[closed.outcome](by, dayOf(closed.at, now)),
    note: closed !== null && closed.answer !== '' ? REPORT.said(by, closed.answer) : report.note && REPORT.said(REPORT.you, report.note),
    coverHash: report.coverHash
  };
}
