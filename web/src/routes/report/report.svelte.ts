import { pageStatusOf, type AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { announce } from '#lib/announcer.svelte.js';
import { findAlbums, listMyReports, reportProblem, type FoundAlbum, type MyReport, type ReportKind } from '#lib/api/queue.js';
import type { Failure } from '#lib/api/request.js';
import { LIST_REFRESH_FAILED } from '#lib/copy/deck.js';
import { MEMBER_STATE } from '#lib/copy/memberstate.js';
import { REPORT } from '#lib/copy/report.js';
import { announceFeedback, failureFeedback, type Feedback } from '#lib/feedback.js';

/** How long after the last key the search goes out, and the fewest characters it goes out for. */
const SEARCH_DELAY_MS = 250;
const SEARCH_MIN = 2;

/** What the member has filled in about the chosen album. */
export interface Draft {
  kind: ReportKind | undefined;
  /** The track's id, or empty for the whole album. */
  trackId: string;
  note: string;
}

const blank = (): Draft => ({ kind: undefined, trackId: '', note: '' });

/** The albums a search found. */
interface Found {
  query: string;
  albums: FoundAlbum[];
}

export interface Report {
  readonly status: AdminPageStatus;
  readonly unreachableTitle: string;
  readonly unreachableMessage: string;
  /** Whether the read after a report failed, so that `mine` leaves it out. */
  readonly refreshFailed: boolean;
  /** The member's reports, newest first. */
  readonly mine: readonly MyReport[];
  /** Reads the member's reports, with the page showing that it is loading. */
  load(): Promise<void>;

  readonly query: string;
  /** The last answer, which stays until the next one, or null before a search. */
  readonly found: Found | null;
  /** Why the last search failed, or null. */
  readonly searchFailure: Feedback | null;
  /** Takes the search field's text, and searches once the typing stops. */
  type(query: string): void;
  /** Searches at once. */
  search(): Promise<void>;

  /** The album the report is about, or null while it is being found. */
  readonly chosen: FoundAlbum | null;
  draft: Draft;
  choose(album: FoundAlbum): void;
  /** Goes back to the search. What was filled in stays, except the track, which belongs to the album. */
  another(): void;
  /** Goes back to the search and drops what was filled in. */
  cancel(): void;

  readonly sending: boolean;
  /** The album the last report was about, or empty. */
  readonly sent: string;
  /**
   * Sends the draft as a problem of `kind`, then clears the page and reads
   * the list again. Answers why the server refused it, which keeps the draft.
   */
  send(kind: ReportKind): Promise<Failure | null>;
}

export function createReport(): Report {
  let status = $state<AdminPageStatus>('loading');
  let unreachableMessage = $state('');
  let refreshFailed = $state(false);
  let mine = $state.raw<readonly MyReport[]>([]);

  let query = $state('');
  let found = $state.raw<Found | null>(null);
  let searchFailure = $state.raw<Feedback | null>(null);
  let latest = 0;
  let latestRead = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  let chosen = $state.raw<FoundAlbum | null>(null);
  let draft = $state<Draft>(blank());
  let sending = $state(false);
  let sent = $state('');

  $effect(() => () => {
    stopSearch();
    latestRead++;
  });

  /** Drops the search that is due and the answer to any on its way. */
  function stopSearch(): void {
    clearTimeout(timer);
    latest++;
  }

  const longEnough = (text: string): boolean => [...text].length >= SEARCH_MIN;

  function type(text: string): void {
    query = text;
    stopSearch();
    searchFailure = null;
    if (longEnough(text.trim())) timer = setTimeout(() => void search(), SEARCH_DELAY_MS);
    else found = null;
  }

  async function search(): Promise<void> {
    stopSearch();
    const asked = query.trim();
    if (!longEnough(asked)) return;
    const turn = latest;
    const result = await findAlbums(asked);
    if (turn !== latest) return;
    if (result.kind !== 'ok') {
      searchFailure = failureFeedback(result);
      announceFeedback(searchFailure);
      return;
    }
    searchFailure = null;
    found = { query: asked, albums: result.value };
    const count = result.value.length;
    announce(count === 0 ? MEMBER_STATE.al_none_found(asked) : MEMBER_STATE.al_count(count), 'polite');
  }

  /** Reads the member's reports. After a report, a read that fails on the way keeps the list the page has. */
  async function read(afterReport: boolean): Promise<void> {
    const turn = ++latestRead;
    if (!afterReport) status = 'loading';
    const result = await listMyReports();
    if (turn !== latestRead) return;
    if (result.kind === 'ok') {
      mine = result.value;
      status = 'ok';
      return;
    }
    const failed = pageStatusOf(result);
    if (afterReport && failed === 'unreachable') {
      refreshFailed = true;
      announce(LIST_REFRESH_FAILED, 'polite');
      return;
    }
    status = failed;
    if (failed === 'unreachable') {
      const feedback = failureFeedback(result);
      unreachableMessage = feedback.text;
      announceFeedback(feedback);
    }
  }

  function choose(album: FoundAlbum): void {
    stopSearch();
    sent = '';
    chosen = album;
  }

  /** Sends the search that choosing an album dropped, if the field has moved on from the answer. */
  function resumeSearch(): void {
    if (found?.query !== query.trim()) void search();
  }

  function another(): void {
    chosen = null;
    draft.trackId = '';
    resumeSearch();
  }

  function cancel(): void {
    chosen = null;
    draft = blank();
    resumeSearch();
  }

  async function send(kind: ReportKind): Promise<Failure | null> {
    if (chosen === null) return null;
    const album = chosen;
    sending = true;
    const result = await reportProblem({
      albumId: album.albumId,
      // The form asks for no track when the cover is wrong.
      trackId: kind === 'cover' ? '' : draft.trackId,
      kind,
      note: draft.note.trim()
    });
    sending = false;
    if (result.kind !== 'ok') {
      if (result.kind === 'refused' && result.detail === 'album_gone' && found !== null) {
        found = { ...found, albums: found.albums.filter((one) => one !== album) };
      }
      return result;
    }
    query = '';
    searchFailure = null;
    found = null;
    cancel();
    refreshFailed = false;
    sent = album.title;
    announce(REPORT.sent(album.title), 'polite');
    void read(true);
    return null;
  }

  return {
    get status() {
      return status;
    },
    unreachableTitle: REPORT.unread,
    get unreachableMessage() {
      return unreachableMessage;
    },
    get refreshFailed() {
      return refreshFailed;
    },
    get mine() {
      return mine;
    },
    load: () => read(false),
    get query() {
      return query;
    },
    get found() {
      return found;
    },
    get searchFailure() {
      return searchFailure;
    },
    type,
    search,
    get chosen() {
      return chosen;
    },
    get draft() {
      return draft;
    },
    set draft(value) {
      draft = value;
    },
    choose,
    another,
    cancel,
    get sending() {
      return sending;
    },
    get sent() {
      return sent;
    },
    send
  };
}
