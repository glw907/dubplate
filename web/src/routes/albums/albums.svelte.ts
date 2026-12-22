/**
 * The controller behind "Your albums": the page's status, the albums
 * read so far, the member's name, and the note writes. `PageShell.svelte`
 * renders each status but `ok`.
 *
 * A note that saves is put on its album here rather than read back, so
 * the pages a member has opened with "Show more" stay as they are.
 */
import { listMyAlbums, readMyName, setAlbumNote, type NotedAlbum } from '#lib/api/notes.js';
import type { Failure } from '#lib/api/request.js';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import { pageStatusOf, type AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { announceFeedback, failureFeedback, isSignedOut, type Feedback } from '#lib/feedback.js';
import { MEMBER_STATE } from '#lib/copy/memberstate.js';

/** The rune-backed state and operations {@link createAlbums} returns. */
export interface Albums {
  readonly status: AdminPageStatus;
  /** The albums read so far, the newest first. */
  readonly entries: NotedAlbum[];
  /** How many albums the member added, those not yet read included. */
  readonly total: number;
  /** The member's display name. */
  readonly name: string;
  /** The line the `unreachable` status shows. */
  readonly unreachableMessage: string;
  /** The last write's success line, or null. */
  readonly saved: string | null;
  /** The line for a refused "Show more", or null. */
  readonly moreFailed: Feedback | null;
  load: () => Promise<void>;
  /** Reads the next page and answers the first album it added, or null when it added none. */
  more: () => Promise<NotedAlbum | null>;
  /**
   * Writes `note` on `album`, or deletes the album's note when `note` is
   * blank. It answers null once the note is saved, and otherwise the
   * failure, unshown and unannounced: the album's row says it.
   */
  write: (album: NotedAlbum, note: string) => Promise<Failure | null>;
}

export function createAlbums(): Albums {
  let status = $state<AdminPageStatus>('loading');
  // Replaced whole on every change and never mutated, so it skips the deep proxy.
  let entries = $state.raw<NotedAlbum[]>([]);
  let total = $state(0);
  let name = $state('');
  let unreachableMessage = $state('');
  let saved = $state<string | null>(null);
  let moreFailed = $state.raw<Feedback | null>(null);
  let reading = false;

  async function load(): Promise<void> {
    status = 'loading';
    const [mine, page] = await Promise.all([readMyName(), listMyAlbums(0)]);
    if (mine.kind === 'ok' && page.kind === 'ok') {
      name = mine.value;
      ({ albums: entries, total } = page.value);
      status = 'ok';
      return;
    }
    const failure = page.kind !== 'ok' ? page : (mine as Failure);
    status = pageStatusOf(failure);
    if (status === 'unreachable') {
      const feedback = failureFeedback(failure);
      unreachableMessage = feedback.text;
      announceFeedback(feedback);
    }
  }

  async function more(): Promise<NotedAlbum | null> {
    if (reading) return null;
    reading = true;
    moreFailed = null;
    clearAnnouncements();
    try {
      const page = await listMyAlbums(entries.length);
      if (page.kind !== 'ok') {
        if (isSignedOut(page)) {
          status = 'signedOut';
          return null;
        }
        moreFailed = failureFeedback(page);
        announceFeedback(moreFailed);
        return null;
      }
      // An album added since the last read pushes one already here onto this page.
      const held = new Set(entries.map((album) => album.albumId));
      const fresh = page.value.albums.filter((album) => !held.has(album.albumId));
      entries = [...entries, ...fresh];
      total = page.value.total;
      announce(MEMBER_STATE.al_shown(entries.length, total), 'polite');
      return fresh[0] ?? null;
    } finally {
      reading = false;
    }
  }

  async function write(album: NotedAlbum, note: string): Promise<Failure | null> {
    // The last line leaves while the write is in flight, so a repeated
    // identical one visibly arrives again.
    saved = null;
    clearAnnouncements();
    const text = note.trim();
    const result = await setAlbumNote(album.albumId, text);
    if (result.kind !== 'ok') {
      if (isSignedOut(result)) status = 'signedOut';
      return result;
    }
    entries = entries.map((entry) => (entry.albumId === album.albumId ? { ...entry, note: text } : entry));
    saved = text === '' ? MEMBER_STATE.al_removed(album.title) : MEMBER_STATE.al_saved(album.title);
    announce(saved, 'polite');
    return null;
  }

  return {
    get status() {
      return status;
    },
    get entries() {
      return entries;
    },
    get total() {
      return total;
    },
    get name() {
      return name;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get saved() {
      return saved;
    },
    get moreFailed() {
      return moreFailed;
    },
    load,
    more,
    write
  };
}
