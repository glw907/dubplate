/**
 * The page's uploads ("Your uploads"): each submission the member has
 * open, as `list_submissions` lists it, with the bytes the page still
 * holds for it. The Upload button adds each album `create_submission`
 * accepted; this store sends its files through tus, three submissions at
 * a time with the rest waiting their turn, and follows each one's state
 * on the server.
 *
 * The list survives a reload because it comes from the server. A row the
 * page holds no files for is paused, and the member picks the files
 * again: each binds to the submission's file list by path and size, and
 * uploads at that file's own tus URL, so no second reservation or upload
 * slot is taken.
 *
 * Past its bytes, each open row's journey is read from `get_submission`
 * on the same beat, for the `stalled` event and, once each, for a refused
 * upload's reasons and an album's missing tracks. The member answers a row that waits on them here:
 * a check or a lookup tried again, a pushed-back album sent to Unlisted
 * music, a refusal dismissed. Finished uploads stay on the list, and
 * {@link Uploads.rows} and {@link Uploads.earlier} divide it: the
 * uploads still under way, the ones that finished while this page
 * watched, and each refusal not yet dismissed, against "Earlier".
 */
import * as tus from 'tus-js-client';
import {
  askAdmin,
  cancelSubmission,
  getSubmission,
  listSubmissions,
  nameRelease,
  retrySubmission,
  routeUnlisted,
  tusBase,
  type Afterwards,
  type UnlistedNames,
  type CreatedSubmission,
  type MissingTrack,
  type NewSubmission,
  type State,
  type Submission,
  type SubmissionSummary
} from '#lib/api/submissions.js';
import { pictureURL, type SubmissionPictures } from '#lib/api/pictures.js';
import type { Failure, Result } from '#lib/api/request.js';
import { announce } from '#lib/announcer.svelte.js';
import { DECIDE } from '#lib/copy/decide.js';
import { SENDING } from '#lib/copy/upload.js';
import { failureText, isSignedOut } from '#lib/feedback.js';
import { withoutExtension } from './names.js';
import type { Kind, PickedFile } from './picked.svelte.js';
import { turnedAway, viewOf } from './rows/status.js';
import { sleeveArt } from './sleeve-art.js';

/** How many submissions send their bytes at once. */
export const SENDING_AT_ONCE = 3;

// How often the page reads the list again while a row is open, so a
// row's state follows the server's.
const REFRESH_MS = 3_000;

// How often a signed-out page reads the list, so a member who signs in
// again in another tab finishes here.
const SIGNED_OUT_REFRESH_MS = 15_000;

/** States whose journey has ended with nothing more to send or decide. */
const ENDED: State[] = ['rejected', 'cancelled', 'expired'];

/** States a journey ends in: the ended ones, `accepted`, and `admitted`. */
const FINISHED: State[] = ['accepted', 'admitted', ...ENDED];

/** Whether a submission in `state` found its album: accepted, or in this library. */
export function isFound(state: State): boolean {
  return state === 'accepted' || state === 'admitted';
}

/** Whether a submission in `state` is still under way. */
export function isOpen(state: State): boolean {
  return !FINISHED.includes(state);
}

/** The browser's record of the refusals the member dismissed, by submission id. */
const DISMISSED_KEY = 'dubplate.upload.dismissed';

// Browser storage can be absent or refuse a read or write (a private
// window, blocked site data); a dismissal then lasts only this visit.
function readDismissed(): Set<string> {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(DISMISSED_KEY) ?? '[]');
    return new Set(Array.isArray(stored) ? stored.filter((v): v is string => typeof v === 'string') : []);
  } catch {
    return new Set();
  }
}

function writeDismissed(ids: Set<string>): void {
  try {
    localStorage.setItem(DISMISSED_KEY, JSON.stringify([...ids]));
  } catch {
    // Kept for this visit only.
  }
}

/**
 * Where a row's bytes stand on this page. `idle` is a row with nothing
 * left to send, whose server state speaks for it.
 */
export type Phase = 'waiting' | 'sending' | 'stopped' | 'paused' | 'idle';

/** One file of an upload: the server's record of it and the picked bytes, when the page holds them. */
export class UploadFile {
  readonly fileId: string;
  readonly path: string;
  readonly size: number;
  received = $state(false);
  file = $state<File | null>(null);
  /** Bytes of the file sent so far, counted from its start, during this page's send. */
  sent = $state(0);

  constructor(fileId: string, path: string, size: number, received: boolean, file: File | null) {
    this.fileId = fileId;
    this.path = path;
    this.size = size;
    this.received = received;
    this.file = file;
  }
}

/** One submission on the list. */
export class Upload {
  readonly submissionId: string;
  /** The name the member saw on the ready list, shown until the server names the album. */
  name = $state('');
  kind = $state<Kind>('album');
  container = $state<'files' | 'zip'>('files');
  state = $state<State>('uploading');
  artist = $state('');
  album = $state('');
  files = $state<UploadFile[]>([]);
  phase = $state<Phase>('idle');
  /** The picked file that matched none of this upload's files, by name, or null. */
  mismatch = $state<string | null>(null);
  /** The album's picture as the page drew it from the picked files, a `data:` URL, or null. */
  drawn = $state<string | null>(null);
  /** The library's cover as the latest pictures read that found one named it, kept while a later read looks again. */
  libraryCover = $state<string | null>(null);
  /**
   * The sleeve's picture: the library's cover once there is one, in
   * place of the page's own copy of it, or null for the no-cover sleeve.
   */
  art = $derived(this.libraryCover ?? this.drawn);
  /** Whether a cancel is on its way to the server. */
  cancelling = $state(false);
  /** Whether a retry or a route to Unlisted music is on its way to the server. */
  acting = $state(false);
  /** The line saying why the member's last action on this row was refused, or empty. */
  error = $state('');
  /**
   * Counts the answers this row has taken from the member's own actions;
   * a read of its journey sent before one of them is dropped, since it
   * answers for an older state.
   */
  epoch = 0;
  /** Whether the submission's latest event is `stalled`: its step is taking longer than it should. */
  stalled = $state(false);
  /** A refused upload's journey and files, read once for its reasons; null until then. */
  detail = $state<Submission | null>(null);
  /** The audio files the server holds for the album, past any its check refused. */
  trackCount = $state(0);
  /** How many tracks of the album's release no file matched. */
  missingCount = $state(0);
  /** Those tracks, read once from the album's journey; null until then. */
  missingTracks = $state.raw<MissingTrack[] | null>(null);
  /** What people and the library decided about the upload, as the server last answered; null until it is asked. */
  afterwards = $state.raw<Afterwards | null>(null);
  /**
   * Whether the page saw the row under way: added here, or open when the
   * list first named it. Such a row stays above "Earlier" once it is
   * accepted.
   */
  fresh = $state(false);
  /** Whether the row left the list, so no later file of it starts. */
  left = false;
  /** The in-flight tus uploads, each with the way to settle its send when it is aborted. */
  sends: { upload: tus.Upload; reject: (error: Error) => void }[] = [];

  constructor(submissionId: string) {
    this.submissionId = submissionId;
  }

  /** The upload's whole size in bytes. */
  get total(): number {
    return this.files.reduce((n, f) => n + f.size, 0);
  }

  /** The bytes the server holds: every received file and what this page has sent of the rest. */
  get arrived(): number {
    return this.files.reduce((n, f) => n + (f.received ? f.size : f.sent), 0);
  }
}

function kindOf(unit: 'album' | 'track', route: '' | 'unlisted'): Kind {
  return unit === 'track' ? 'tracks' : route === 'unlisted' ? 'unlisted' : 'album';
}

/** Takes in what the server says of the submission itself, apart from its names, which the page may know first. */
function takeSummary(row: Upload, summary: SubmissionSummary): void {
  row.state = summary.state;
  row.kind = kindOf(summary.verdictUnit, summary.route);
  row.trackCount = summary.trackCount;
  row.missingCount = summary.missingCount;
  row.afterwards = summary;
}

/** Whether a refusal still waits for its journey to say why. An admin's needs none: the list says who decided. */
function lacksReasons(row: Upload): boolean {
  return row.state === 'rejected' && row.detail === null && !turnedAway(row);
}

/** The key a picked file binds by: its path inside its folder, or its name when it was picked loose. */
function pathOf(file: File): string {
  const rel = file.webkitRelativePath;
  const slash = rel.indexOf('/');
  return slash > 0 ? rel.slice(slash + 1) : file.name;
}

/**
 * The one file of `files` whose name and size are `file`'s, for a file
 * picked loose that sat in a folder inside the album; null when none or
 * more than one is.
 */
function byName(files: UploadFile[], file: File): UploadFile | null {
  const hits = files.filter((f) => f.path.slice(f.path.lastIndexOf('/') + 1) === file.name && f.size === file.size);
  return hits.length === 1 ? hits[0] : null;
}

/** Whether a tus failure is the server's 401: the session is gone. */
function unauthorized(error: unknown): boolean {
  return error instanceof tus.DetailedError && error.originalResponse?.getStatus() === 401;
}

/** A send this page stopped itself, by a cancel, a sign-out, or the row leaving the list. */
class Aborted extends Error {}

/**
 * Stops every send of `row`. tus-js-client calls no handler after an
 * abort, so each send's promise is settled here, as {@link Aborted}.
 */
function stopSends(row: Upload): void {
  for (const { upload, reject } of row.sends) {
    void upload.abort(false);
    reject(new Aborted());
  }
  row.sends = [];
}

/**
 * Whether the row has nothing to go by: a main-route album the server
 * has no names for until its lookup commits, adopted after a reload.
 */
function unnamed(row: Upload): boolean {
  return !row.artist && !row.album && !row.name;
}

/** Names an unnamed row by its first file, as the ready list named loose files. */
function nameFromFiles(row: Upload, s: Submission): void {
  const first = s.files[0]?.path ?? '';
  if (unnamed(row) && first) row.name = withoutExtension(first.slice(first.lastIndexOf('/') + 1));
}

/** The name a row goes by in an announcement. */
function nameOf(row: Upload): string {
  return row.album || row.name;
}

class Uploads {
  list = $state<Upload[]>([]);
  /**
   * Whether the server has answered that this browser is signed out;
   * {@link noteFailure} sets it, and the next list read that succeeds
   * clears it, so a member who signs in again finishes here.
   */
  signedOut = $state(false);
  /**
   * Whether this page's first list read since it opened has answered,
   * or the member has added an upload here: until then the list may
   * still hold rows from before a sign-out in this tab, which are not
   * shown.
   */
  current = $state(false);
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** Whether the page is open, so the list is read again in a moment. */
  private watching = false;
  /** The number of the latest list read; an older answer is dropped. */
  private reads = 0;
  /** The refusals the member dismissed, which the browser keeps. */
  private dismissed = $state(readDismissed());

  /** Whether `row` is a refusal the member has not dismissed, which stays at the top. */
  private refusedOnTop(row: Upload): boolean {
    return row.state === 'rejected' && !this.dismissed.has(row.submissionId);
  }

  /**
   * The rows above "Earlier": every refusal not yet dismissed first,
   * then each upload under way or accepted while this page watched it.
   */
  rows = $derived.by(() => [
    ...this.list.filter((r) => this.refusedOnTop(r)),
    ...this.list.filter((r) => isOpen(r.state) || (isFound(r.state) && r.fresh))
  ]);

  /** The finished uploads, folded into "Earlier". */
  earlier = $derived.by(() => {
    const rows = new Set(this.rows);
    return this.list.filter((r) => !rows.has(r));
  });

  /**
   * Records the album named `name`, sent as `sent`, as created by
   * `created`, from the request rather than the form, so the record is
   * what the server holds. Each file the server named is paired with the
   * picked file at the same path; the server names only the paths it was
   * sent, so a pairing never fails. The new row waits its turn, then sends.
   */
  add(name: string, sent: NewSubmission, picked: PickedFile[], created: CreatedSubmission): void {
    const byPath = new Map(picked.map((f) => [f.path, f.file]));
    const sizes = new Map(sent.files.map((f) => [f.path, f.size]));
    const row = new Upload(created.submissionId);
    row.name = name;
    row.kind = kindOf(sent.verdictUnit, sent.route);
    row.container = sent.container;
    row.artist = sent.enteredArtist ?? '';
    row.album = sent.enteredAlbum ?? '';
    row.files = created.files.map(({ path, fileId }) => new UploadFile(fileId, path, sizes.get(path) ?? 0, false, byPath.get(path) ?? null));
    row.phase = 'waiting';
    row.fresh = true;
    this.list.unshift(row);
    this.current = true;
    void this.drawArt(row, sent.container, picked);
    this.pump();
    this.schedule();
  }

  private async drawArt(row: Upload, container: 'files' | 'zip', picked: PickedFile[]): Promise<void> {
    row.drawn = await sleeveArt(container, picked);
  }

  /** Takes a read of the pictures of the upload `submissionId`, whose found cover the row's sleeve shows. */
  picturesRead(submissionId: string, pictures: SubmissionPictures): void {
    const row = this.list.find((r) => r.submissionId === submissionId);
    if (!row) return;
    const { cover } = pictures;
    if (cover.state === 'found' && cover.hash !== null) row.libraryCover = pictureURL(cover.hash);
  }

  /** Reads the member's list from the server and keeps reading it while the page is open. */
  async load(): Promise<void> {
    this.watching = true;
    await this.refresh();
  }

  /** Stops reading the list when the page closes; sends already running go on. */
  leave(): void {
    this.watching = false;
    this.current = false;
    clearTimeout(this.timer);
  }

  /** Reads the list at once when a signed-out page shows again, so a member back from signing in finishes here. */
  async shown(): Promise<void> {
    if (this.watching && this.signedOut && !document.hidden) await this.refresh();
  }

  /**
   * Reads the list again in a moment while the page is open and some
   * row's state can still change (one under way, or one with bytes this
   * page still holds). A hidden page waits until it shows.
   */
  private schedule(): void {
    clearTimeout(this.timer);
    const settled = (r: Upload) => !isOpen(r.state) && r.phase === 'idle' && !lacksReasons(r);
    if (!this.watching || (!this.signedOut && this.list.every(settled))) return;
    this.timer = setTimeout(
      () => {
        if (document.hidden) this.schedule();
        else void this.refresh();
      },
      this.signedOut ? SIGNED_OUT_REFRESH_MS : REFRESH_MS
    );
  }

  /** Takes in a failed call's answer: a 401 signs the page out. */
  noteFailure(failure: Failure): void {
    if (isSignedOut(failure)) this.signOut();
  }

  /**
   * Stops every send: the server has said the session is gone. The
   * page's alert says so; the list is still read, slowly, so the rows
   * start again once the member signs in.
   */
  private signOut(): void {
    // A list read already on its way answered for the session that ended.
    this.reads += 1;
    // Only the change into the state stops sends: a row resumed while
    // signed out keeps waiting through each later 401.
    if (!this.signedOut) {
      this.signedOut = true;
      for (const row of this.list) {
        stopSends(row);
        if (row.phase === 'sending' || row.phase === 'waiting') row.phase = 'stopped';
      }
    }
    this.schedule();
  }

  /**
   * Reads the list and merges it in: each listed row is brought up to
   * date, one the page does not hold is adopted, a row the server no
   * longer lists leaves, and a row whose journey ended has its sends
   * stopped. Each open row past its bytes, and each refusal not yet
   * read, is then read on its own. The merge is into the list as it
   * stands after the reads, so a row added meanwhile stays.
   */
  private async refresh(): Promise<void> {
    const read = ++this.reads;
    const before = new Set(this.list.map((r) => r.submissionId));
    // A row the member acts on while this read is out takes the action's
    // answer, which is newer than anything this read can say of it.
    const epochs = new Map(this.list.map((r) => [r, r.epoch]));
    const result = await listSubmissions();
    if (read !== this.reads) return;
    if (result.kind !== 'ok') {
      this.noteFailure(result);
      this.schedule();
      return;
    }
    const listed = new Map(result.value.map((s) => [s.submissionId, s]));
    const [adopted] = await Promise.all([
      Promise.all(result.value.filter((s) => !before.has(s.submissionId)).map((s) => this.adopt(s))),
      Promise.all(this.list.filter((r) => r.phase === 'paused' && r.files.length === 0).map((r) => this.readFiles(r)))
    ]);
    if (read !== this.reads) return;
    this.signedOut = false;
    const changed = new Set<Upload>();
    for (const row of this.list) {
      const summary = listed.get(row.submissionId);
      const acted = epochs.has(row) && epochs.get(row) !== row.epoch;
      if (summary && !acted && !row.acting && !row.cancelling && this.merge(row, summary)) changed.add(row);
    }
    const gone = this.list.filter((r) => before.has(r.submissionId) && !listed.has(r.submissionId));
    for (const row of [...gone, ...this.list.filter((r) => ENDED.includes(r.state))]) {
      row.left = true;
      stopSends(row);
    }
    const have = new Set(this.list.map((r) => r.submissionId));
    this.list = [...this.list.filter((r) => !gone.includes(r)), ...adopted.filter((r) => !have.has(r.submissionId))];
    this.current = true;
    this.pump();
    this.schedule();
    for (const row of await this.readJourneys(read)) changed.add(row);
    // One announcement a read, made once the journeys are in, so a
    // refusal is heard with its reason and a second row's change never
    // cuts off the first's.
    // A refusal whose reasons did not arrive is heard once they do.
    const lines = [...changed]
      .filter((r) => this.list.includes(r) && !lacksReasons(r))
      .map((r) => `${nameOf(r)}: ${viewOf(r).status}`);
    if (lines.length > 0) announce(lines.join('. '), 'polite');
  }

  /**
   * Reads each row the server is checking or looking up for its latest
   * event (a stall happens only there), each refusal not yet read for
   * its reasons, and each album above "Earlier" with tracks missing not
   * yet read for them ("Earlier" gives only the count). A row that waits on the member changes only by an
   * action, whose answer the row takes in.
   */
  private async readJourneys(read: number): Promise<Upload[]> {
    const due = this.list.filter(
      (r) =>
        ((r.state === 'checking' || r.state === 'matching') && r.phase === 'idle' && !r.acting && !r.cancelling) ||
        lacksReasons(r) ||
        (isFound(r.state) && r.fresh && r.missingCount > 0 && r.missingTracks === null) ||
        unnamed(r)
    );
    const changed: Upload[] = [];
    await Promise.all(
      due.map(async (row) => {
        const epoch = row.epoch;
        const answer = await getSubmission(row.submissionId);
        // A newer list read, a sign-out, or the member's own action has
        // moved past what this read answers for.
        if (read !== this.reads || epoch !== row.epoch) return;
        if (answer.kind !== 'ok') {
          this.noteFailure(answer);
          return;
        }
        const wasStalled = row.stalled;
        const wasRefused = row.state === 'rejected' && row.detail !== null;
        if (!this.takeJourney(row, answer.value)) return;
        const refused = row.state === 'rejected' && row.detail !== null;
        if (row.stalled !== wasStalled || (refused && !wasRefused)) changed.push(row);
      })
    );
    return changed;
  }

  /**
   * Takes in what the server answered for one row: what the list says,
   * then its container, its latest event, and a refusal's reasons.
   */
  private takeJourney(row: Upload, s: Submission): boolean {
    // An answer for another submission is not this row's.
    if (s.submissionId !== row.submissionId) return false;
    this.merge(row, s);
    row.container = s.container;
    row.stalled = s.events.at(-1)?.kind === 'stalled';
    if (s.state === 'rejected') row.detail = s;
    if (isFound(s.state) && s.missingCount > 0) row.missingTracks = s.missingTracks;
    nameFromFiles(row, s);
    return true;
  }

  /**
   * Brings a row the server listed up to date, keeping what this page
   * entered when the server has no names yet. Whether the row's state
   * moved on, for the read's one announcement, is the answer.
   */
  private merge(row: Upload, summary: SubmissionSummary): boolean {
    const changed = row.state !== summary.state;
    if (changed && summary.state !== 'uploading') row.phase = 'idle';
    // A stall, and a refused action's line, belong to the step they happened in.
    if (changed) {
      row.stalled = false;
      row.error = '';
    }
    takeSummary(row, summary);
    if (summary.artist) row.artist = summary.artist;
    if (summary.album) row.album = summary.album;
    return changed && row.phase === 'idle';
  }

  /**
   * A row the page did not create: an upload from before a reload, from
   * another device, or one that finished before the page opened.
   */
  private async adopt(summary: SubmissionSummary): Promise<Upload> {
    const row = new Upload(summary.submissionId);
    takeSummary(row, summary);
    row.fresh = isOpen(summary.state);
    row.artist = summary.artist;
    row.album = summary.album;
    if (summary.state === 'uploading') {
      row.phase = 'paused';
      await this.readFiles(row);
    }
    return row;
  }

  /**
   * Reads a paused row's files from the server. A row with no names yet
   * (a main-route album before its check reads the tags) goes by its
   * first file's name, as the ready list named loose files.
   */
  private async readFiles(row: Upload): Promise<void> {
    const read = await getSubmission(row.submissionId);
    if (read.kind !== 'ok') {
      this.noteFailure(read);
      return;
    }
    // An answer for another submission is not this row's.
    if (read.value.submissionId !== row.submissionId) return;
    this.takeFiles(row, read.value);
  }

  private takeFiles(row: Upload, s: Submission): void {
    row.container = s.container;
    row.files = s.files.map((f) => new UploadFile(f.fileId, f.path, f.size, f.received, null));
    nameFromFiles(row, s);
  }

  /** How many rows are sending now. */
  private get sending(): number {
    return this.list.filter((r) => r.phase === 'sending').length;
  }

  /** Starts waiting rows, oldest first, while fewer than {@link SENDING_AT_ONCE} send. */
  private pump(): void {
    if (this.signedOut) return;
    const waiting = this.list.filter((r) => r.phase === 'waiting' && !r.cancelling).reverse();
    for (const row of waiting) {
      if (this.sending >= SENDING_AT_ONCE) return;
      void this.send(row);
    }
  }

  /** Sends each of the row's unreceived files in turn, then reads the list back. */
  private async send(row: Upload): Promise<void> {
    row.phase = 'sending';
    try {
      for (const f of row.files) {
        if (f.received || f.file === null) continue;
        if (row.cancelling || row.left || this.signedOut) throw new Aborted();
        try {
          await this.sendFile(row, f, f.file);
        } catch (error) {
          // A final answer lost on its way back leaves the client unsure;
          // the server may hold every byte already.
          if (error instanceof Aborted || unauthorized(error) || !(await this.receivedOnServer(row, f))) throw error;
        }
        f.received = true;
      }
      if (row.files.every((f) => f.received)) {
        row.phase = 'idle';
        void this.refresh();
      } else {
        row.phase = 'paused';
      }
    } catch (error) {
      // Whoever aborted the send has set the row's phase.
      if (error instanceof Aborted) return;
      if (unauthorized(error)) {
        this.signOut();
      } else {
        row.phase = 'stopped';
        announce(`${nameOf(row)}: ${SENDING.stopped}`, 'polite');
      }
    } finally {
      row.sends = [];
      this.pump();
      this.schedule();
    }
  }

  /**
   * Sends a row whose check didn't finish back to its check, or one
   * whose lookup couldn't run or found nothing back to its lookup. A
   * refusal is the answer, for the row to say; a 401 signs the page out.
   */
  async retry(row: Upload): Promise<Failure | null> {
    const failure = await this.act(row, () => retrySubmission(row.submissionId));
    if (failure) row.error = failureText(failure);
    return failure;
  }

  /**
   * Takes a pushed-back album into Unlisted music under `names`. A
   * refusal is the answer, whose detail names the field it was about.
   */
  async routeUnlisted(row: Upload, names: UnlistedNames): Promise<Failure | null> {
    return this.act(row, () => routeUnlisted(row.submissionId, names), DECIDE.added(names.enteredAlbum.trim()));
  }

  /** Checks a pushed-back album against the release at `address`. A refusal is the answer. */
  async nameRelease(row: Upload, address: string): Promise<Failure | null> {
    return this.act(row, () => nameRelease(row.submissionId, address), DECIDE.checking);
  }

  /** Asks the admins about a pushed-back album. A refusal is the answer. */
  async askAdmin(row: Upload, note: string): Promise<Failure | null> {
    return this.act(row, () => askAdmin(row.submissionId, note), DECIDE.asked);
  }

  /**
   * Makes one call on a row and takes in where the upload then stands,
   * read again when the call answers nothing. `said` is announced in
   * place of the row's status. An upload that no longer waits is read
   * again too, and one that has moved on is no failure to answer.
   */
  private async act(row: Upload, call: () => Promise<Result<Submission | null>>, said?: string): Promise<Failure | null> {
    if (row.acting || row.cancelling) return null;
    row.acting = true;
    row.error = '';
    const before = row.state;
    const result = await call();
    if (result.kind !== 'ok') {
      const moved = await this.movedOn(row, result, before);
      this.acted(row);
      if (moved) return null;
      this.noteFailure(result);
      return result;
    }
    const read = result.value === null ? await getSubmission(row.submissionId) : { kind: 'ok' as const, value: result.value };
    this.acted(row);
    const taken = read.kind === 'ok' && this.takeJourney(row, read.value);
    // The change was made, so a read that fails after it is the next refresh's to mend.
    if (!taken && result.value !== null) return { kind: 'failed' };
    if (read.kind !== 'ok') this.noteFailure(read);
    announce(said ?? `${nameOf(row)}: ${viewOf(row).status}`, 'polite');
    if (taken) this.schedule();
    else void this.refresh();
    return null;
  }

  /** Ends an action: a list read that began before it now says nothing of the row. */
  private acted(row: Upload): void {
    row.acting = false;
    row.epoch += 1;
  }

  /**
   * Whether `failure` says the upload had left `before`, and reading it
   * again shows where it went, which is then announced. The server names
   * the reason for two of the moves and answers the rest with a bare conflict.
   */
  private async movedOn(row: Upload, failure: Failure, before: Upload['state']): Promise<boolean> {
    if (failure.kind !== 'refused' || failure.code !== 'conflict' || !['', 'not_waiting'].includes(failure.detail)) return false;
    const read = await getSubmission(row.submissionId);
    if (read.kind !== 'ok' || !this.takeJourney(row, read.value) || row.state === before) return false;
    announce(`${nameOf(row)}: ${viewOf(row).status}`, 'polite');
    this.schedule();
    return true;
  }

  /** Moves a refusal to "Earlier"; the browser keeps the dismissal, since the server holds nothing for it. */
  dismiss(row: Upload): void {
    this.dismissed = new Set([...this.dismissed, row.submissionId]);
    writeDismissed(this.dismissed);
  }

  /** Whether the server reads `f` as received, after a send that failed. */
  private async receivedOnServer(row: Upload, f: UploadFile): Promise<boolean> {
    const read = await getSubmission(row.submissionId);
    return read.kind === 'ok' && read.value.files.some((file) => file.fileId === f.fileId && file.received);
  }

  /**
   * Sends one file at its own tus URL, the base plus its file id. The
   * client asks that URL first and creates the upload only when the
   * server has none, which covers a lost create answer and a reload.
   * `chunkSize` keeps its default, one request a file, as the intake
   * design reads tus-js-client's own advice.
   */
  private sendFile(row: Upload, f: UploadFile, file: File): Promise<void> {
    return new Promise((resolve, reject) => {
      const base = tusBase();
      const upload = new tus.Upload(file, {
        endpoint: base,
        uploadUrl: base + f.fileId,
        metadata: { submission: row.submissionId, file: f.fileId },
        storeFingerprintForResuming: false,
        onProgress: (sent) => {
          f.sent = sent;
        },
        onSuccess: () => resolve(),
        onError: (error) => reject(error)
      });
      row.sends.push({ upload, reject });
      upload.start();
    });
  }

  /**
   * Sends a stopped row again from where the server's bytes end. While
   * the page is signed out the row waits its turn, and starts once the
   * member signs in again.
   */
  resume(row: Upload): void {
    if (row.phase !== 'stopped') return;
    row.phase = 'waiting';
    this.pump();
  }

  /**
   * Binds re-picked `files` to a paused row by path and size. A file
   * that is none of the row's names the row's mismatch and binds
   * nothing; otherwise each binds to its unreceived file, and the row
   * waits its turn once every unreceived file has its bytes (while the
   * page is signed out, until the member signs in again). Whether the
   * row now waits is the answer.
   */
  pickAgain(row: Upload, files: File[]): boolean {
    const open = new Map(row.files.filter((f) => !f.received).map((f) => [f.path, f]));
    const all = new Map(row.files.map((f) => [f.path, f]));
    const bound: [UploadFile, File][] = [];
    for (const file of files) {
      const known = all.get(pathOf(file)) ?? byName(row.files, file);
      if (!known || known.size !== file.size) {
        row.mismatch = file.name;
        return false;
      }
      const target = open.get(known.path);
      if (target) bound.push([target, file]);
    }
    row.mismatch = null;
    for (const [target, file] of bound) target.file = file;
    if (!row.files.every((f) => f.received || f.file !== null)) return false;
    row.phase = 'waiting';
    this.pump();
    return true;
  }

  /**
   * Ends the row's upload on the server and takes it off the list. A
   * refusal leaves the row to send again; a 401 signs the page out.
   */
  async cancel(row: Upload): Promise<Failure | null> {
    if (row.cancelling || row.acting) return null;
    row.cancelling = true;
    row.error = '';
    stopSends(row);
    const before = row.state;
    const result = await cancelSubmission(row.submissionId);
    const moved = result.kind !== 'ok' && (await this.movedOn(row, result, before));
    row.cancelling = false;
    row.epoch += 1;
    if (moved) return null;
    if (result.kind === 'ok') {
      this.list = this.list.filter((r) => r !== row);
      this.pump();
      return null;
    }
    this.noteFailure(result);
    row.error = failureText(result);
    if (row.phase === 'sending') row.phase = 'stopped';
    this.pump();
    return result;
  }
}

/** The page's one upload list. */
export const uploads = new Uploads();
