/**
 * The controller behind "Playlists": the page's status, the playlists the
 * member may edit, the members they may name, and the two writes.
 * `PageShell.svelte` renders each status but `ok`.
 *
 * A write that goes through is applied to the list here rather than read
 * back, so a choice still open in another row stays as it is. Once the
 * list is on screen no failure takes it down, an ended session included,
 * since a row may hold a choice not yet saved.
 */
import {
  leavePlaylist,
  listPlaylists,
  setPlaylistEditors,
  type OtherMember,
  type OwnPlaylist,
  type SharedPlaylist
} from '#lib/api/playlists.js';
import type { Failure } from '#lib/api/request.js';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import { pageStatusOf, type AdminPageStatus, type Notice } from '#lib/admin/admin-list.svelte.js';
import { announceFeedback, failureFeedback, isSignedOut } from '#lib/feedback.js';
import { API_REFUSALS } from '#lib/copy/deck.js';
import { MEMBER_STATE } from '#lib/copy/memberstate.js';

/**
 * What this page says for a failed write, with a sign-in and `retry` when
 * the session has ended. The shared `not_found` line names a member, where
 * here it is a playlist the caller can no longer change.
 */
export function noticeOf(failure: Failure, retry: () => Promise<void>): Notice {
  const notice: Notice = { ...failureFeedback(failure), reauthenticate: isSignedOut(failure) ? { retry } : null };
  if (failure.kind === 'refused' && failure.code === 'not_found') notice.text = API_REFUSALS.invalid_request;
  return notice;
}

/** The rune-backed state and operations {@link createPlaylists} returns. */
export interface PlaylistsPage {
  readonly status: AdminPageStatus;
  /** The playlists the member owns, by name. */
  readonly yours: OwnPlaylist[];
  /** The playlists other members let this one edit, by name. */
  readonly shared: SharedPlaylist[];
  /** Every other member, each of whom may be named an editor. */
  readonly members: OtherMember[];
  /** The line the `unreachable` status shows. */
  readonly unreachableMessage: string;
  /** The last write's success line, or null. */
  readonly saved: string | null;
  load: () => Promise<void>;
  /**
   * Makes `editors` the whole list of members who may edit `playlist`. It
   * answers null once the list is saved, and otherwise the failure,
   * unshown and unannounced: the playlist's row says it.
   */
  setEditors: (playlist: OwnPlaylist, editors: OtherMember[]) => Promise<Failure | null>;
  /** Takes the member off `playlist`, which leaves the list. A failure comes back as {@link setEditors}' does. */
  leave: (playlist: SharedPlaylist) => Promise<Failure | null>;
}

export function createPlaylists(): PlaylistsPage {
  let status = $state<AdminPageStatus>('loading');
  // Each list is replaced whole on every change and never mutated, so it skips the deep proxy.
  let yours = $state.raw<OwnPlaylist[]>([]);
  let shared = $state.raw<SharedPlaylist[]>([]);
  let members = $state.raw<OtherMember[]>([]);
  let unreachableMessage = $state('');
  let saved = $state<string | null>(null);

  async function load(): Promise<void> {
    status = 'loading';
    const result = await listPlaylists();
    if (result.kind === 'ok') {
      ({ yours, shared, members } = result.value);
      status = 'ok';
      return;
    }
    status = pageStatusOf(result);
    if (status === 'unreachable') {
      const feedback = failureFeedback(result);
      unreachableMessage = feedback.text;
      announceFeedback(feedback);
    }
  }

  // The last line leaves while a write is in flight, so a repeated
  // identical one visibly arrives again.
  function begin(): void {
    saved = null;
    clearAnnouncements();
  }

  function report(line: string): void {
    saved = line;
    announce(line, 'polite');
  }

  /** Reads who is still a member and drops the rest from every editor list. A read that fails changes nothing. */
  async function refreshMembers(): Promise<void> {
    const result = await listPlaylists();
    if (result.kind !== 'ok') return;
    members = result.value.members;
    const live = new Set(members.map((member) => member.userId));
    yours = yours.map((playlist) => ({ ...playlist, editors: playlist.editors.filter((editor) => live.has(editor.userId)) }));
  }

  async function setEditors(playlist: OwnPlaylist, editors: OtherMember[]): Promise<Failure | null> {
    begin();
    const result = await setPlaylistEditors(
      playlist.playlistId,
      editors.map((editor) => editor.userId)
    );
    if (result.kind !== 'ok') {
      // Someone chosen has left the library, and would be refused again.
      if (result.kind === 'refused' && result.detail === 'unknown_member') await refreshMembers();
      return result;
    }
    yours = yours.map((entry) => (entry.playlistId === playlist.playlistId ? { ...entry, editors } : entry));
    report(
      MEMBER_STATE.pl_saved(
        playlist.name,
        editors.map((editor) => editor.displayName)
      )
    );
    return null;
  }

  async function leave(playlist: SharedPlaylist): Promise<Failure | null> {
    begin();
    const result = await leavePlaylist(playlist.playlistId);
    if (result.kind !== 'ok') return result;
    shared = shared.filter((entry) => entry.playlistId !== playlist.playlistId);
    report(MEMBER_STATE.pl_left(playlist.name));
    return null;
  }

  return {
    get status() {
      return status;
    },
    get yours() {
      return yours;
    },
    get shared() {
      return shared;
    },
    get members() {
      return members;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get saved() {
      return saved;
    },
    load,
    setEditors,
    leave
  };
}
