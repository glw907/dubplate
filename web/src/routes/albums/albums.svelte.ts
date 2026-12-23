/**
 * The controller behind "Your albums": the page's status, who the member
 * is, the list on screen, and the note writes. A member has one list, the
 * albums they added. An admin has a second, every album, read the first
 * time they open it. `PageShell.svelte` renders each status but `ok`.
 *
 * A note that saves is put on its album here rather than read back, so
 * the pages a member has opened with "Show more" stay as they are.
 *
 * What a member has open, typed, and failed to save is held here by
 * album, so it outlives the album's row when a search or the other tab
 * takes the row away. A failed save stays until that album is typed in,
 * cancelled, or sent again, and nothing done to another album drops it.
 */
import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import { cleanNote, readReader, setAlbumNote, type NotedAlbum } from '#lib/api/notes.js';
import type { Failure } from '#lib/api/request.js';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import { pageStatusOf, type AdminPageStatus, type Notice } from '#lib/admin/admin-list.svelte.js';
import { announceFeedback, failureFeedback, isSignedOut, type Feedback } from '#lib/feedback.js';
import { API_REFUSALS } from '#lib/copy/deck.js';
import { MEMBER_STATE } from '#lib/copy/memberstate.js';
import { createAlbumList, type AlbumList } from './album-list.svelte.js';

/**
 * What this page says for a failure. The shared `not_found` line names a
 * member, where here it is an album the caller can no longer see.
 */
function feedbackOf(failure: Failure): Feedback {
  const feedback = failureFeedback(failure);
  if (failure.kind === 'refused' && failure.code === 'not_found') feedback.text = API_REFUSALS.invalid_request;
  return feedback;
}

/** The page's line for a failure, with a sign-in and `retry` when the session has ended. */
export function noticeOf(failure: Failure, retry: () => Promise<void>): Notice {
  return { ...feedbackOf(failure), reauthenticate: isSignedOut(failure) ? { retry } : null };
}

/** Which albums the page shows: those the member added, or every one. */
export type View = 'mine' | 'all';

/** A note that did not save. */
export interface Unsaved {
  album: NotedAlbum;
  /** The text sent, empty for a removal. */
  note: string;
  failure: Failure;
}

/** How long typing in the search field pauses before the search is sent. */
const SEARCH_PAUSE_MS = 300;

/** The rune-backed state and operations {@link createAlbums} returns. */
export interface Albums {
  readonly status: AdminPageStatus;
  /** The member's display name. */
  readonly name: string;
  /** Whether the member is an admin, who alone may open the `all` view. */
  readonly admin: boolean;
  readonly view: View;
  /** The list `view` shows. */
  readonly list: AlbumList;
  /** What the search field holds, which the list follows once typing pauses. */
  readonly query: string;
  /** The line the `unreachable` status shows. */
  readonly unreachableMessage: string;
  /** The last write's success line, or null. */
  readonly saved: string | null;
  /** The notes that did not save, by album. */
  readonly unsaved: ReadonlyMap<string, Unsaved>;
  /** Those of `unsaved` whose form is not on screen to say so. */
  readonly lost: Unsaved[];
  /** The albums whose form is open. */
  readonly opened: ReadonlySet<string>;
  /** What the member typed and has not saved, by album. */
  readonly drafts: ReadonlyMap<string, string>;
  /** The albums whose note is on its way. */
  readonly sending: ReadonlySet<string>;
  load: () => Promise<void>;
  open: (view: View) => void;
  /** Takes what the search field now holds, and searches once typing pauses. */
  type: (query: string) => void;
  /** Searches now for what the field holds, again if the list already shows it. */
  find: () => Promise<void>;
  /** Reads the next page and answers the first album past those shown, or null when there is none. */
  more: () => Promise<NotedAlbum | null>;
  /**
   * Writes `note` on `album`, or deletes the album's note when `note` is
   * blank. It answers null once the note is saved, and otherwise the
   * failure, announced and kept in `unsaved`.
   */
  write: (album: NotedAlbum, note: string) => Promise<Failure | null>;
  /** Holds what the member typed on an album, or with null drops it. */
  draft: (albumId: string, text: string | null) => void;
  /** Opens an album's form or closes it, keeping what was typed. */
  toggle: (albumId: string) => void;
  /** Closes an album's form and drops what was typed. */
  close: (albumId: string) => void;
  /** Drops a search not yet sent and silences the answers still to come, for a page that is leaving. */
  stop: () => void;
}

export function createAlbums(): Albums {
  let status = $state<AdminPageStatus>('loading');
  let name = $state('');
  let admin = $state(false);
  let view = $state<View>('mine');
  let query = $state('');
  let unreachableMessage = $state('');
  let saved = $state<string | null>(null);
  const lists = { mine: createAlbumList(false), all: createAlbumList(true) };
  const drafts = new SvelteMap<string, string>();
  const sending = new SvelteSet<string>();
  const opened = new SvelteSet<string>();
  const unsaved = new SvelteMap<string, Unsaved>();
  /** What the last search sent asked for, or null before the first. */
  let asked: string | null = null;
  let pause: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;

  const lost = $derived.by(() => {
    const { failed, entries } = lists[view];
    const shown = failed === null ? entries : [];
    return [...unsaved.values()].filter(({ album: { albumId } }) => !opened.has(albumId) || !shown.some((entry) => entry.albumId === albumId));
  });

  async function load(): Promise<void> {
    status = 'loading';
    const [reader, page] = await Promise.all([readReader(), lists.mine.read()]);
    // A later load owns the status.
    if (page === null) return;
    if (reader.kind === 'ok' && page.kind === 'ok') {
      ({ name, admin } = reader.value);
      status = 'ok';
      return;
    }
    const failure = page.kind !== 'ok' ? page : (reader as Failure);
    status = pageStatusOf(failure);
    if (status === 'unreachable') {
      const feedback = failureFeedback(failure);
      unreachableMessage = feedback.text;
      announceFeedback(feedback);
    }
  }

  /** Takes down the last write's success and announcement, so a repeated identical line visibly arrives again. */
  function clearLines(): void {
    saved = null;
    clearAnnouncements();
  }

  /** Leaves a reader the server no longer takes for an admin with their own list. */
  function demote(failure: Failure): void {
    if (pageStatusOf(failure) !== 'refused') return;
    admin = false;
    view = 'mine';
  }

  function open(next: View): void {
    if (next === view) return;
    clearTimeout(pause);
    clearLines();
    view = next;
    if (next === 'all' && query.trim() !== asked) void find();
  }

  function type(next: string): void {
    query = next;
    clearTimeout(pause);
    if (next.trim() !== asked) pause = setTimeout(() => void find(), SEARCH_PAUSE_MS);
  }

  function stop(): void {
    clearTimeout(pause);
    stopped = true;
  }

  async function find(): Promise<void> {
    clearTimeout(pause);
    clearLines();
    asked = query.trim();
    const page = await lists.all.read(asked);
    // An answer that lands on the other tab is for later.
    if (page === null || view !== 'all' || stopped) return;
    if (page.kind !== 'ok') {
      announceFeedback(feedbackOf(page));
      demote(page);
    } else if (page.value.total === 0 && asked !== '') announce(MEMBER_STATE.al_none_found(asked), 'polite');
    else announce(MEMBER_STATE.al_count(page.value.total), 'polite');
  }

  async function more(): Promise<NotedAlbum | null> {
    const list = lists[view];
    clearAnnouncements();
    const next = await list.more();
    if (next === 'skipped') return null;
    if (list === lists[view] && !stopped) {
      if (next.kind === 'ok') {
        announce(MEMBER_STATE.al_shown(list.entries.length, list.total), 'polite');
      } else {
        announceFeedback(feedbackOf(next));
        if (list === lists.all) demote(next);
      }
    }
    return next.kind === 'ok' ? next.value : null;
  }

  async function write(album: NotedAlbum, note: string): Promise<Failure | null> {
    clearLines();
    const text = cleanNote(note);
    unsaved.delete(album.albumId);
    sending.add(album.albumId);
    try {
      const result = await setAlbumNote(album.albumId, text);
      if (result.kind !== 'ok') {
        unsaved.set(album.albumId, { album, note, failure: result });
        announceFeedback(feedbackOf(result));
        return result;
      }
    } finally {
      sending.delete(album.albumId);
    }
    for (const list of Object.values(lists)) list.put(album.albumId, text);
    drafts.delete(album.albumId);
    saved = text === '' ? MEMBER_STATE.al_removed(album.title) : MEMBER_STATE.al_saved(album.title);
    announce(saved, 'polite');
    return null;
  }

  function draft(albumId: string, text: string | null): void {
    // Its "Try again" sends the text that failed, which would drop what is typed now.
    unsaved.delete(albumId);
    if (text === null) drafts.delete(albumId);
    else drafts.set(albumId, text);
  }

  function toggle(albumId: string): void {
    if (!opened.delete(albumId)) opened.add(albumId);
  }

  function close(albumId: string): void {
    opened.delete(albumId);
    draft(albumId, null);
  }

  return {
    get status() {
      return status;
    },
    get name() {
      return name;
    },
    get admin() {
      return admin;
    },
    get view() {
      return view;
    },
    get list() {
      return lists[view];
    },
    get query() {
      return query;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get saved() {
      return saved;
    },
    get lost() {
      return lost;
    },
    drafts,
    sending,
    opened,
    unsaved,
    load,
    open,
    type,
    find,
    more,
    write,
    draft,
    toggle,
    close,
    stop
  };
}
