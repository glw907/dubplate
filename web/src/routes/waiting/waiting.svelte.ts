import { pageStatusOf, type AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { SvelteMap } from 'svelte/reactivity';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import {
  answerReport,
  changeRelease,
  closedFirst,
  decideAsk,
  dismissReport,
  dropStopped,
  listWaiting,
  readAlbum,
  retryStopped,
  type AlbumRepair,
  type Decision,
  type FixableAlbum,
  type StoppedAlbum,
  type WaitingAsk,
  type WaitingList,
  type WaitingReport
} from '#lib/api/queue.js';
import { me, readMe } from '#lib/api/me.svelte.js';
import { isId, type Failure } from '#lib/api/request.js';
import { API_DETAILS } from '#lib/copy/deck.js';
import { WAITING } from '#lib/copy/waiting.js';
import { announceFeedback, failureFeedback } from '#lib/feedback.js';
import { releaseAddress, releaseText } from '#lib/release.js';
import { closedLine } from './rows.js';

/** How often the page reads how the server gets on, with a stopped album or with an album's files. */
const POLL_MS = 3000;
/** How long the page waits for a stopped album's new try. */
const RETRY_MS = 60_000;

/** What the reader can have on its way for a row. */
export type Sending = 'decide' | 'answer' | 'dismiss' | 'retry' | 'drop' | 'fix';

/** A line over the list about what the reader just did: `success` when it went through as asked. */
export interface Said {
  tone: 'success' | 'status';
  text: string;
}

/** How a reported album's files get on after a fix. */
export type Fixing =
  | AlbumRepair
  /** They match `release`, and this page saw them get there. */
  | { state: 'done'; release: string };

export interface Waiting {
  readonly status: AdminPageStatus;
  /** Why the last read failed, for the `unreachable` status. */
  readonly unreachableMessage: string;
  /** The last list read, or null before one is. */
  readonly list: WaitingList | null;
  /** The ask the page was opened on, or null when its address names none. */
  readonly opened: string | null;
  /**
   * The ask that each read asks after, so that the list says how it ended:
   * the opened one, then one that somebody else settled first. Null once
   * the reader does anything else, since the page then says what came of it.
   */
  readonly named: string | null;
  /** What the reader's last press did, or null. */
  readonly said: Said | null;
  /** Whether the last read failed, so that `list` may be out of date. */
  readonly stale: boolean;
  /** Whether the address names another ask than `opened`, as after a link from this page to itself. */
  readonly moved: boolean;
  /**
   * Reads the list for the ask the address names, with the page showing
   * that it is loading. It overtakes a read sent for another ask.
   */
  load(): Promise<void>;
  /** Reads the list again with the last one in place, which a failed read keeps. */
  refresh(): Promise<void>;
  /** What is on its way for the row, or undefined. A retry is until the server has tried. */
  sending(id: string): Sending | undefined;
  /**
   * Settles the ask and takes it off the list, with `outcome` as `said`.
   * An ask that was settled first leaves too, once the list says how it
   * ended. Answers the failure of an ask that stays.
   */
  decide(ask: WaitingAsk, decision: Decision, outcome: string): Promise<Failure | null>;
  /**
   * Closes the report and takes it off the list, also when somebody else
   * closed it first. Answers the failure of one that stays.
   */
  answer(report: WaitingReport, note: string): Promise<Failure | null>;
  dismiss(report: WaitingReport, note: string): Promise<Failure | null>;
  /**
   * Has the server try a stopped album again, and reads the list until it
   * has. An album that stopped again stays, with a line that says so.
   * Answers the failure of a retry that was not sent.
   */
  retry(album: StoppedAlbum): Promise<Failure | null>;
  /** Gives up on a stopped album and takes it off the list. Answers the failure of one that stays. */
  drop(album: StoppedAlbum): Promise<Failure | null>;
  /** The MusicBrainz address of the album's release, or empty for one that has none or isn't read yet. */
  releaseOf(albumId: string): string;
  /** How the album's files get on, or undefined when no fix is under way. */
  fixing(albumId: string): Fixing | undefined;
  /**
   * Changes the release of the report's album. The report stays, and
   * `fixing` follows the files. One that was closed first leaves the
   * list. Answers the failure of a change the reader can try again.
   */
  fix(report: WaitingReport, release: string): Promise<Failure | null>;
}

/** The ask the page's address names. Anything else there is dropped, and never sent. */
function openedAsk(): string | null {
  const open = new URLSearchParams(location.search).get('open');
  return isId(open) ? open : null;
}

export function createWaiting(): Waiting {
  let status = $state<AdminPageStatus>('loading');
  let unreachableMessage = $state('');
  let list = $state.raw<WaitingList | null>(null);
  let opened = $state<string | null>(null);
  let named = $state<string | null>(null);
  let said = $state.raw<Said | null>(null);
  /** The album whose files `said` calls updating. The line goes when they are not. */
  let savedFor: string | null = null;
  let stale = $state(false);
  const sent = new SvelteMap<string, Sending>();
  let reading = false;
  let newest: Promise<void> = Promise.resolve();
  let latest = 0;
  let left = false;
  /** The address of each reported album's release, and how its files get on, by album id. */
  const addresses = new SvelteMap<string, string>();
  const files = new SvelteMap<string, Fixing>();
  /** The latest read of each album, for which an earlier answer is dropped. An album with none was not read since the page was shown. */
  const looks = new Map<string, number>();
  let looked = 0;
  let watching = false;

  $effect(() => () => {
    left = true;
  });

  /** The time between two reads of how the server gets on. Whoever waits checks `left` after it. */
  const pause = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, POLL_MS));

  /** Reads the list. A read that a later one overtakes ends with that one, so the list is never older than the call. */
  function read(quiet: boolean): Promise<void> {
    newest = readOnce(quiet);
    return newest;
  }

  async function readOnce(quiet: boolean): Promise<void> {
    const turn = ++latest;
    reading = true;
    if (!quiet) status = 'loading';
    const result = await listWaiting(named);
    if (turn !== latest) return newest;
    reading = false;
    if (result.kind === 'ok') {
      list = result.value;
      // The header's count was read before this list, or on an earlier page.
      readMe();
      if (stale) clearAnnouncements();
      stale = false;
      status = 'ok';
      if (left) return;
      for (const { albumId } of list.reports) if (!looks.has(albumId)) void look(albumId);
      void watch();
      return;
    }
    const failed = pageStatusOf(result);
    // A quiet read can overtake a load, and then there is no page to keep.
    if (quiet && status === 'ok' && failed === 'unreachable') {
      if (!stale) announce(WAITING.stale, 'assertive');
      stale = true;
      return;
    }
    status = failed;
    if (failed === 'unreachable') {
      const feedback = failureFeedback(result);
      unreachableMessage = feedback.text;
      announceFeedback(feedback);
    }
  }

  function tell(tone: Said['tone'], text: string): void {
    named = null;
    savedFor = null;
    said = { tone, text };
    announce(text, 'polite');
  }

  /** Takes the row off the list, with `text` to say why. */
  function remove(id: string, tone: Said['tone'], text: string): void {
    if (list !== null) {
      list = {
        ...list,
        asks: list.asks.filter((ask) => ask.submissionId !== id),
        reports: list.reports.filter((report) => report.reportId !== id),
        stopped: list.stopped.filter((album) => album.submissionId !== id)
      };
    }
    // The read below says again when the server is out of reach, and otherwise must not clear this line.
    stale = false;
    tell(tone, text);
    // Any read on its way may have left before the row was settled, and this one overtakes it.
    void read(true);
  }

  const waits = (id: string): boolean => list !== null && list.asks.some((ask) => ask.submissionId === id);

  async function settle(id: string, decision: Decision, outcome: string): Promise<Failure | null> {
    const result = await decideAsk(id, decision);
    if (result.kind === 'ok') {
      remove(id, 'success', outcome);
      return null;
    }
    if (result.kind !== 'refused') return result;
    // An ask that another admin decided is refused with `decided` and no detail.
    if (result.detail !== 'not_waiting' && result.decided === undefined) return result;
    named = id;
    said = null;
    await read(true);
    return waits(id) ? result : null;
  }

  async function close(report: WaitingReport, write: typeof answerReport, note: string, outcome: string): Promise<Failure | null> {
    const result = await write(report.reportId, note);
    if (result.kind === 'ok') {
      remove(report.reportId, 'success', outcome);
      return null;
    }
    const first = closedFirst(result);
    if (first === null) return result;
    remove(report.reportId, 'status', closedLine(first, me.name));
    return null;
  }

  /** Whether `failure` says that the album is not stopped anymore. If so, it leaves the list. */
  function settledElsewhere(failure: Failure, { submissionId, album }: StoppedAlbum): boolean {
    if (failure.kind !== 'refused' || failure.detail !== 'not_waiting') return false;
    remove(submissionId, 'status', WAITING.stop_settled(album));
    return true;
  }

  async function giveUp(album: StoppedAlbum): Promise<Failure | null> {
    const result = await dropStopped(album.submissionId);
    if (result.kind !== 'ok') return settledElsewhere(result, album) ? null : result;
    remove(album.submissionId, 'success', WAITING.dropped_stopped(album.album));
    return null;
  }

  const stoppedAs = ({ submissionId }: StoppedAlbum): StoppedAlbum | undefined =>
    list?.stopped.find((album) => album.submissionId === submissionId);

  async function tryAgain(album: StoppedAlbum): Promise<Failure | null> {
    said = null;
    // The album may have stopped again since the list was read, and that stop is not this try's.
    await read(true);
    const held = stoppedAs(album) ?? album;
    const result = await retryStopped(album.submissionId);
    if (result.kind !== 'ok') return settledElsewhere(result, album) ? null : result;
    await follow(held);
    return null;
  }

  /** Reads the list until the server has tried `album` again, or for as long as a reader waits, and says how it went. */
  async function follow(album: StoppedAlbum): Promise<void> {
    const deadline = Date.now() + RETRY_MS;
    while (!left) {
      await pause();
      if (left || document.visibilityState !== 'visible') continue;
      await read(true);
      if (left || status !== 'ok' || list === null) return;
      const now = stoppedAs(album);
      if (now === undefined) return tell('success', WAITING.restarted(album.album));
      if (now.stoppedAt.getTime() !== album.stoppedAt.getTime()) {
        const same = album.cause === 'changed' && now.cause === 'changed';
        return tell('status', same ? WAITING.stopped_same : WAITING.stopped_again);
      }
      if (Date.now() >= deadline) return tell('status', WAITING.still_trying);
    }
  }

  /** Reads how the files of a reported album get on. Answers false when the read failed. */
  async function look(albumId: string): Promise<boolean> {
    const turn = ++looked;
    looks.set(albumId, turn);
    const result = await readAlbum(albumId);
    if (left || looks.get(albumId) !== turn) return true;
    const watched = files.get(albumId)?.state;
    if (result.kind !== 'ok') {
      // `watch` reads an updating album again. For any other, the next read of the list does.
      if (watched !== 'updating') looks.delete(albumId);
      return false;
    }
    const album = result.value;
    if (savedFor === albumId && album?.repair?.state !== 'updating') said = null;
    if (album === null) {
      addresses.delete(albumId);
      files.delete(albumId);
      return true;
    }
    addresses.set(albumId, releaseAddress(album.releaseId));
    if (album.repair !== null) {
      files.set(albumId, album.repair);
      if (album.repair.state === 'updating') void watch();
      else if (watched === 'updating') announce(WAITING.fix_failed, 'assertive');
    } else if (watched === 'updating') {
      finish(albumId, album);
    } else if (watched === 'failed') {
      files.delete(albumId);
    }
    return true;
  }

  /** Says that the files went through, and reads the list, whose row may have a new name and cover. */
  function finish(albumId: string, { release }: FixableAlbum): void {
    const named = release === null ? '' : releaseText(release);
    if (named === '') {
      files.delete(albumId);
    } else {
      files.set(albumId, { state: 'done', release: named });
      announce(WAITING.fix_done(named), 'polite');
    }
    void read(true);
  }

  /** The reported albums whose files are updating, each once. */
  const updating = (): string[] =>
    [...new Set(list?.reports.map((report) => report.albumId))].filter((albumId) => files.get(albumId)?.state === 'updating');

  /** Follows the files that are updating until none is, one album a turn, so that several cost no more reads than one. */
  async function watch(): Promise<void> {
    if (watching) return;
    watching = true;
    let unread = false;
    for (let turn = 0; !left && status === 'ok' && updating().length > 0; turn++) {
      await pause();
      const waits = updating();
      if (left || document.visibilityState !== 'visible' || waits.length === 0) continue;
      if (stale || unread) {
        // After a read that failed, the list says whether the server is out of reach, and the page shows that.
        await read(true);
        unread = false;
      } else {
        unread = !(await look(waits[turn % waits.length] ?? ''));
      }
    }
    watching = false;
  }

  async function change({ reportId, albumId, title }: WaitingReport, release: string): Promise<Failure | null> {
    const result = await changeRelease(albumId, release, reportId);
    if (result.kind === 'ok') {
      files.set(albumId, { state: 'updating', done: 0, total: 0 });
      tell('success', WAITING.fix_saved(title));
      savedFor = albumId;
      void look(albumId);
      void watch();
      return null;
    }
    if (result.kind !== 'refused') {
      // The save may have gone through with its answer lost, and then the files are updating.
      void look(albumId);
      return result;
    }
    if (result.detail === 'album_gone') {
      remove(reportId, 'status', API_DETAILS.album_gone);
      return null;
    }
    // The server says neither who closed the report nor how.
    if (result.code === 'not_found') {
      remove(reportId, 'status', WAITING.closed_already);
      return null;
    }
    if (result.detail === 'album_busy') void look(albumId);
    return result;
  }

  /** Runs `write` with the row marked as busy. */
  async function send(id: string, what: Sending, write: () => Promise<Failure | null>): Promise<Failure | null> {
    sent.set(id, what);
    try {
      return await write();
    } finally {
      sent.delete(id);
    }
  }

  return {
    get status() {
      return status;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get list() {
      return list;
    },
    get opened() {
      return opened;
    },
    get named() {
      return named;
    },
    get said() {
      return said;
    },
    get stale() {
      return stale;
    },
    get moved() {
      return openedAsk() !== opened;
    },
    async load() {
      const asked = openedAsk();
      if (reading && asked === opened) return;
      opened = asked;
      named = asked;
      said = null;
      looks.clear();
      await read(false);
    },
    async refresh() {
      if (reading) return;
      looks.clear();
      await read(status === 'ok');
    },
    sending: (id) => sent.get(id),
    decide: (ask, decision, outcome) => send(ask.submissionId, 'decide', () => settle(ask.submissionId, decision, outcome)),
    answer: (report, note) =>
      send(report.reportId, 'answer', () => close(report, answerReport, note, WAITING.answered(report.who, report.title))),
    dismiss: (report, note) => send(report.reportId, 'dismiss', () => close(report, dismissReport, note, WAITING.dismissed(report.who, report.title))),
    retry: (album) => send(album.submissionId, 'retry', () => tryAgain(album)),
    drop: (album) => send(album.submissionId, 'drop', () => giveUp(album)),
    releaseOf: (albumId) => addresses.get(albumId) ?? '',
    fixing: (albumId) => files.get(albumId),
    fix: (report, release) => send(report.reportId, 'fix', () => change(report, release))
  };
}
