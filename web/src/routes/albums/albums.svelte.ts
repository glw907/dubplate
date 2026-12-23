/**
 * The controller behind "Your albums": the page's status, the albums
 * read so far, the member's name, and the note writes. `PageShell.svelte`
 * renders each status but `ok`.
 *
 * A note that saves is put on its album here rather than read back, so
 * the pages a member has opened with "Show more" stay as they are. Once
 * the list is on screen no failure takes it down, an ended session
 * included, since a row may hold a note not yet saved.
 */
import { cleanNote, listMyAlbums, readMyName, setAlbumNote, type AlbumPage, type NotedAlbum } from '#lib/api/notes.js';
import type { Failure, Result } from '#lib/api/request.js';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import { pageStatusOf, type AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { announceFeedback, failureFeedback, type Feedback } from '#lib/feedback.js';
import { API_REFUSALS } from '#lib/copy/deck.js';
import { MEMBER_STATE } from '#lib/copy/memberstate.js';

/**
 * What this page says for a failure. The shared `not_found` line names a
 * member, where here it is an album the caller can no longer see.
 */
export function refusalOf(failure: Failure): Feedback {
  const feedback = failureFeedback(failure);
  if (failure.kind === 'refused' && failure.code === 'not_found') feedback.text = API_REFUSALS.invalid_request;
  return feedback;
}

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
  /** Why the last "Show more" failed, or null. */
  readonly moreFailed: Failure | null;
  load: () => Promise<void>;
  /** Reads the next page and answers the first album past those shown, or null when there is none. */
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
  let moreFailed = $state.raw<Failure | null>(null);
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

  /**
   * Reads from the first page until every album in `shown` has come by
   * and one past them, or the list ends. The offset counts what the
   * server sent, so an album that comes in between two reads only repeats
   * one on the next page.
   */
  async function readPast(shown: ReadonlySet<string>): Promise<Result<AlbumPage>> {
    const albums: NotedAlbum[] = [];
    const missing = new Set(shown);
    for (;;) {
      const page = await listMyAlbums(albums.length);
      if (page.kind !== 'ok') return page;
      const { albums: next, total: all } = page.value;
      albums.push(...next);
      for (const album of next) missing.delete(album.albumId);
      const past = missing.size === 0 && albums.length > shown.size;
      if (past || next.length === 0 || albums.length >= all) return { kind: 'ok', value: { albums, total: all } };
    }
  }

  async function more(): Promise<NotedAlbum | null> {
    if (reading) return null;
    reading = true;
    moreFailed = null;
    clearAnnouncements();
    try {
      const shown = new Set(entries.map((album) => album.albumId));
      let page = await listMyAlbums(entries.length);
      // A changed total, or an album already here, means the list has
      // moved under the offset, so appending would skip or repeat some.
      const moved = page.kind === 'ok' && (page.value.total !== total || page.value.albums.some((album) => shown.has(album.albumId)));
      if (moved) page = await readPast(shown);
      if (page.kind !== 'ok') {
        moreFailed = page;
        announceFeedback(refusalOf(page));
        return null;
      }
      // Each album once, since the list's rows are keyed by it. One
      // already on screen stays as it is, with any note saved meanwhile.
      const held = new Map(entries.map((album) => [album.albumId, album]));
      const read = moved ? page.value.albums : [...entries, ...page.value.albums];
      entries = [...new Map(read.map((album) => [album.albumId, held.get(album.albumId) ?? album])).values()];
      total = page.value.total;
      announce(MEMBER_STATE.al_shown(entries.length, total), 'polite');
      return entries[entries.findLastIndex((album) => shown.has(album.albumId)) + 1] ?? null;
    } finally {
      reading = false;
    }
  }

  async function write(album: NotedAlbum, note: string): Promise<Failure | null> {
    // The last line leaves while the write is in flight, so a repeated
    // identical one visibly arrives again.
    saved = null;
    clearAnnouncements();
    const text = cleanNote(note);
    const result = await setAlbumNote(album.albumId, text);
    if (result.kind !== 'ok') return result;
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
