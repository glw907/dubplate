/**
 * One of the lists "Your albums" shows: the albums the member added, or,
 * for an admin, every album they can see, narrowed by a search. It holds
 * the pages read so far and reads the next; the page's controller
 * (`albums.svelte.ts`) says what a read or a note came to.
 */
import { listMyAlbums, type AlbumPage, type NotedAlbum } from '#lib/api/notes.js';
import type { Failure, Result } from '#lib/api/request.js';

/** The rune-backed state and operations {@link createAlbumList} returns. */
export interface AlbumList {
  /** The albums read so far, the newest first. */
  readonly entries: NotedAlbum[];
  /** How many albums the list holds, those not yet read included. */
  readonly total: number;
  /** What `entries` were searched for, or empty. */
  readonly search: string;
  /** False until a first page has been read. */
  readonly loaded: boolean;
  /** True while a first page is on its way; the list before it stays up. */
  readonly reading: boolean;
  /** How many first pages have been answered, which rises as one replaces the list. */
  readonly answers: number;
  /** Why the last first page failed, or null. */
  readonly failed: Failure | null;
  /** Why the last "Show more" failed, or null. */
  readonly moreFailed: Failure | null;
  /** Reads the first page of what `search` finds; answers null when a later read overtook this one. */
  read: (search?: string) => Promise<Result<AlbumPage> | null>;
  /**
   * Reads the next page. It answers the first album past those shown, or
   * null when there is none, the failure, or `skipped` when another read
   * is on its way or overtook it.
   */
  more: () => Promise<Result<NotedAlbum | null> | 'skipped'>;
  /** Shows `note` on the album, if the list holds it. */
  put: (albumId: string, note: string) => void;
}

/** Builds a list of the albums the member added, or, with `all`, of every album. */
export function createAlbumList(all: boolean): AlbumList {
  // Replaced whole on every change and never mutated, so it skips the deep proxy.
  let entries = $state.raw<NotedAlbum[]>([]);
  let total = $state(0);
  let search = $state('');
  let loaded = $state(false);
  let reading = $state(false);
  let answers = $state(0);
  let failed = $state.raw<Failure | null>(null);
  let moreFailed = $state.raw<Failure | null>(null);
  /** The latest first-page read, which every read checks it still belongs to. */
  let turn = 0;
  /** The turn whose next page is on its way, or 0. */
  let paging = 0;
  /** The notes saved since the latest read or page was sent, which its answer may predate. */
  const written = new Map<string, string>();

  /** The album with the note this page last saved on it, where `album` may predate that. */
  const latest = (album: NotedAlbum): NotedAlbum => ({ ...album, note: written.get(album.albumId) ?? album.note });

  async function read(wanted = ''): Promise<Result<AlbumPage> | null> {
    const mine = ++turn;
    reading = true;
    written.clear();
    const page = await listMyAlbums(0, { all, search: wanted });
    if (mine !== turn) return null;
    reading = false;
    answers += 1;
    moreFailed = null;
    if (page.kind !== 'ok') {
      failed = page;
      return page;
    }
    failed = null;
    entries = page.value.albums.map(latest);
    total = page.value.total;
    search = wanted;
    loaded = true;
    return page;
  }

  /**
   * Reads from the first page until every album in `shown` has come by
   * and one past them, or the list ends. The offset counts what the
   * server sent, so an album that comes in between two reads only repeats
   * one on the next page. It stops, with null, once another read has
   * overtaken `mine`.
   */
  async function readPast(shown: ReadonlySet<string>, mine: number): Promise<Result<AlbumPage> | null> {
    const albums: NotedAlbum[] = [];
    const missing = new Set(shown);
    for (;;) {
      const page = await listMyAlbums(albums.length, { all, search });
      if (mine !== turn) return null;
      if (page.kind !== 'ok') return page;
      const { albums: next, total: count } = page.value;
      albums.push(...next);
      for (const album of next) missing.delete(album.albumId);
      const past = missing.size === 0 && albums.length > shown.size;
      if (past || next.length === 0 || albums.length >= count) return { kind: 'ok', value: { albums, total: count } };
    }
  }

  async function more(): Promise<Result<NotedAlbum | null> | 'skipped'> {
    const mine = turn;
    if (reading || paging === mine) return 'skipped';
    paging = mine;
    moreFailed = null;
    written.clear();
    try {
      const shown = new Set(entries.map((album) => album.albumId));
      let page: Result<AlbumPage> | null = await listMyAlbums(entries.length, { all, search });
      if (mine !== turn) return 'skipped';
      // A changed total, or an album already here, means the list has
      // moved under the offset, so appending would skip or repeat some.
      const moved = page.kind === 'ok' && (page.value.total !== total || page.value.albums.some((album) => shown.has(album.albumId)));
      if (moved) page = await readPast(shown, mine);
      if (page === null) return 'skipped';
      if (page.kind !== 'ok') {
        moreFailed = page;
        return page;
      }
      // Each album once, since the list's rows are keyed by it. One
      // already on screen stays as it is, with any note saved meanwhile.
      const held = new Map(entries.map((album) => [album.albumId, album]));
      const next = moved ? page.value.albums : [...entries, ...page.value.albums];
      entries = [...new Map(next.map((album) => [album.albumId, held.get(album.albumId) ?? latest(album)])).values()];
      total = page.value.total;
      return { kind: 'ok', value: entries[entries.findLastIndex((album) => shown.has(album.albumId)) + 1] ?? null };
    } finally {
      if (paging === mine) paging = 0;
    }
  }

  function put(albumId: string, note: string): void {
    written.set(albumId, note);
    entries = entries.map((entry) => (entry.albumId === albumId ? { ...entry, note } : entry));
  }

  return {
    get entries() {
      return entries;
    },
    get total() {
      return total;
    },
    get search() {
      return search;
    },
    get loaded() {
      return loaded;
    },
    get reading() {
      return reading;
    },
    get answers() {
      return answers;
    },
    get failed() {
      return failed;
    },
    get moreFailed() {
      return moreFailed;
    },
    read,
    more,
    put
  };
}
