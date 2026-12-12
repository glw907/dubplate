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
 * slot is taken. A finished upload that failed (`rejected`, `expired`)
 * and an accepted one from before the page loaded are not this list's.
 */
import * as tus from 'tus-js-client';
import {
  cancelSubmission,
  getSubmission,
  listSubmissions,
  tusBase,
  type CreatedSubmission,
  type NewSubmission,
  type State,
  type Submission,
  type SubmissionSummary
} from '#lib/api/submissions.js';
import type { Failure } from '#lib/api/request.js';
import { isSignedOut } from '#lib/feedback.js';
import type { Kind, PickedFile } from './picked.svelte.js';
import { sleeveArt } from './sleeve-art.js';

/** How many submissions send their bytes at once. */
export const SENDING_AT_ONCE = 3;

// How often the page reads the list again while a row is open, so a
// row's state follows the server's.
const REFRESH_MS = 3_000;

/** States whose journey has ended; the list leaves them out. */
const ENDED: State[] = ['rejected', 'cancelled', 'expired'];

/**
 * The states of a row the page did not create that the list takes in:
 * every open one. An accepted upload from before the page loaded is
 * finished, and not this list's.
 */
const ADOPTABLE: State[] = ['uploading', 'checking', 'check_unfinished', 'matching', 'pushed_back', 'match_unavailable'];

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
  /** Bytes the server has confirmed during this page's send. */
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
  /** The album's own picture as a `data:` URL, or null for the no-cover sleeve. */
  art = $state<string | null>(null);
  /** Whether a cancel is on its way to the server. */
  cancelling = $state(false);
  /** The in-flight tus uploads, aborted on a cancel or a sign-out. */
  inFlight: tus.Upload[] = [];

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
function unauthorized(error: Error): boolean {
  return error instanceof tus.DetailedError && error.originalResponse?.getStatus() === 401;
}

class Uploads {
  list = $state<Upload[]>([]);
  /** Whether the server has answered that this browser is signed out; {@link noteFailure} sets it. */
  signedOut = $state(false);
  /** Whether the list has been read from the server once. */
  loaded = $state(false);
  private timer: ReturnType<typeof setTimeout> | undefined;

  /**
   * Records the album named `name`, sent as `sent`, as created by `created`, from the
   * request rather than the form, so the record is what the server holds.
   * Each file the server named is paired with the picked file at the same
   * path; the server names only the paths it was sent, so a pairing never
   * fails. The new row waits its turn, then sends.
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
    this.list.unshift(row);
    void this.drawArt(row, sent.container, picked);
    this.pump();
    this.schedule();
  }

  private async drawArt(row: Upload, container: 'files' | 'zip', picked: PickedFile[]): Promise<void> {
    const art = await sleeveArt(container, picked);
    row.art = art;
  }

  /** Reads the member's list from the server and merges it in, then keeps reading while a row is open. */
  async load(): Promise<void> {
    await this.refresh();
    this.loaded = true;
  }

  /** Reads the list again in a moment while some row's state can still change: every row but an accepted one. */
  private schedule(): void {
    clearTimeout(this.timer);
    if (this.signedOut || this.list.every((r) => r.state === 'accepted')) return;
    this.timer = setTimeout(() => void this.refresh(), REFRESH_MS);
  }

  /** Takes in a failed call's answer: a 401 signs the page out. */
  noteFailure(failure: Failure): void {
    if (isSignedOut(failure)) this.signOut();
  }

  /** Stops every send: the server has said the session is gone. */
  private signOut(): void {
    this.signedOut = true;
    clearTimeout(this.timer);
    for (const row of this.list) {
      for (const t of row.inFlight) void t.abort(false);
      row.inFlight = [];
      if (row.phase === 'sending' || row.phase === 'waiting') row.phase = 'stopped';
    }
  }

  private async refresh(): Promise<void> {
    const result = await listSubmissions();
    if (result.kind !== 'ok') {
      this.noteFailure(result);
      this.schedule();
      return;
    }
    const before = new Set(this.list.map((r) => r.submissionId));
    const adopted = await Promise.all(
      result.value.filter((s) => !before.has(s.submissionId) && ADOPTABLE.includes(s.state)).map((s) => this.adopt(s))
    );
    // Merged into the list as it stands after the reads, so a row added meanwhile stays.
    const listed = new Map(result.value.map((s) => [s.submissionId, s]));
    for (const row of this.list) {
      const summary = listed.get(row.submissionId);
      if (summary) this.merge(row, summary);
    }
    const have = new Set(this.list.map((r) => r.submissionId));
    this.list = [...this.list, ...adopted.filter((r) => !have.has(r.submissionId))].filter((r) => !ENDED.includes(r.state));
    this.schedule();
  }

  /** Brings a row the server listed up to date, keeping what this page entered when the server has no names yet. */
  private merge(row: Upload, summary: SubmissionSummary): void {
    if (row.state !== summary.state && summary.state !== 'uploading') row.phase = 'idle';
    row.state = summary.state;
    if (summary.artist) row.artist = summary.artist;
    if (summary.album) row.album = summary.album;
  }

  /** A row the page did not create: an upload from before a reload, or from another device. */
  private async adopt(summary: SubmissionSummary): Promise<Upload> {
    const row = new Upload(summary.submissionId);
    row.kind = kindOf(summary.verdictUnit, summary.route);
    this.merge(row, summary);
    if (summary.state === 'uploading') {
      row.phase = 'paused';
      const read = await getSubmission(summary.submissionId);
      if (read.kind === 'ok') this.takeFiles(row, read.value);
      else this.noteFailure(read);
    }
    return row;
  }

  private takeFiles(row: Upload, s: Submission): void {
    row.container = s.container;
    row.files = s.files.map((f) => new UploadFile(f.fileId, f.path, f.size, f.received, null));
  }

  /** How many rows are sending now. */
  private get sending(): number {
    return this.list.filter((r) => r.phase === 'sending').length;
  }

  /** Starts waiting rows, oldest first, while fewer than {@link SENDING_AT_ONCE} send. */
  private pump(): void {
    if (this.signedOut) return;
    const waiting = this.list.filter((r) => r.phase === 'waiting').reverse();
    for (const row of waiting) {
      if (this.sending >= SENDING_AT_ONCE) return;
      void this.send(row);
    }
  }

  /** Sends each of the row's unreceived files in turn, then reads the row back. */
  private async send(row: Upload): Promise<void> {
    row.phase = 'sending';
    try {
      for (const f of row.files) {
        if (f.received || f.file === null) continue;
        try {
          await this.sendFile(row, f, f.file);
        } catch (error) {
          // A final answer lost on its way back leaves the client unsure;
          // the server may hold every byte already.
          if (!(error instanceof Error && unauthorized(error)) && !row.cancelling && (await this.receivedOnServer(row, f))) {
            f.received = true;
            continue;
          }
          throw error;
        }
        f.received = true;
      }
      if (row.files.every((f) => f.received)) {
        row.phase = 'idle';
        const read = await getSubmission(row.submissionId);
        if (read.kind === 'ok') {
          row.state = read.value.state;
        } else {
          this.noteFailure(read);
        }
      } else {
        row.phase = 'paused';
      }
    } catch (error) {
      if (row.cancelling) return;
      if (error instanceof Error && unauthorized(error)) {
        this.signOut();
      } else if (row.phase === 'sending') {
        row.phase = 'stopped';
      }
    } finally {
      row.inFlight = [];
      this.pump();
      this.schedule();
    }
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
      row.inFlight.push(upload);
      upload.start();
    });
  }

  /** Sends a stopped row again from where the server's bytes end. */
  resume(row: Upload): void {
    if (row.phase !== 'stopped' || this.signedOut) return;
    row.phase = 'waiting';
    this.pump();
  }

  /**
   * Binds re-picked `files` to a paused row by path and size. A file
   * that is none of the row's names the row's mismatch and binds
   * nothing; otherwise each binds to its unreceived file, and the row
   * waits its turn once every unreceived file has its bytes.
   */
  pickAgain(row: Upload, files: File[]): void {
    const open = new Map(row.files.filter((f) => !f.received).map((f) => [f.path, f]));
    const all = new Map(row.files.map((f) => [f.path, f]));
    const bound: [UploadFile, File][] = [];
    for (const file of files) {
      const known = all.get(pathOf(file)) ?? byName(row.files, file);
      if (!known || known.size !== file.size) {
        row.mismatch = file.name;
        return;
      }
      const target = open.get(known.path);
      if (target) bound.push([target, file]);
    }
    row.mismatch = null;
    for (const [target, file] of bound) target.file = file;
    if (row.files.every((f) => f.received || f.file !== null)) {
      row.phase = 'waiting';
      this.pump();
    }
  }

  /**
   * Ends the row's upload on the server and takes it off the list. A
   * refusal leaves the row as it was; a 401 signs the page out.
   */
  async cancel(row: Upload): Promise<Failure | null> {
    if (row.cancelling) return null;
    row.cancelling = true;
    for (const t of row.inFlight) await t.abort(false);
    row.inFlight = [];
    const result = await cancelSubmission(row.submissionId);
    row.cancelling = false;
    if (result.kind === 'ok') {
      this.list = this.list.filter((r) => r !== row);
      this.pump();
      return null;
    }
    this.noteFailure(result);
    if (row.phase === 'sending') row.phase = 'stopped';
    return result;
  }
}

/** The page's one upload list. */
export const uploads = new Uploads();
