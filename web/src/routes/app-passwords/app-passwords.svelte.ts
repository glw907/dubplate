/**
 * The controller behind the app passwords page: the page's status, the
 * member's list and cap, and the write cycle. It reads the list as the
 * admin pages' controller does (`#lib/admin/admin-list.svelte.ts`), and
 * `PageShell.svelte` renders each status but `ok`. A write shows no
 * line of its own when it goes through: the made password and the
 * shorter list are the outcome. A refused write shows the deck's line
 * for its failure.
 */
import { listMyAppPasswords, type AppPassword } from '#lib/api/apppass.js';
import type { Failure, Result } from '#lib/api/request.js';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import type { AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { announceFeedback, failureFeedback, isSignedOut, type Feedback } from '#lib/feedback.js';
import { LIST_REFRESH_FAILED } from '#lib/copy/deck.js';

/** The rune-backed state and operations {@link createAppPasswords} returns. */
export interface AppPasswords {
  readonly status: AdminPageStatus;
  /** The member's live app passwords, oldest first, as the server lists them. */
  readonly entries: AppPassword[];
  /** The most app passwords the member may hold at once. */
  readonly cap: number;
  /** When the list on screen was read, in milliseconds since the epoch: the page's clock for the 90-day tag. */
  readonly readAt: number;
  /** The line the `unreachable` status shows. */
  readonly unreachableMessage: string;
  /** Set when the read after a write that went through fails; the list on screen stays. */
  readonly refreshFailed: boolean;
  /** The last refused write's line, or null. */
  readonly notice: Feedback | null;
  /** True while a write is in flight, so a second cannot start. */
  readonly busy: boolean;
  load: () => Promise<void>;
  /**
   * Runs `call`, then reads the list again and hands `succeeded` the
   * answer. A signed-out answer turns the page to its signed-out state.
   * Any other failure shows its line, reads the list again, since a
   * refusal often means another tab changed it, and reaches `refused`.
   * While a write is in flight it does nothing, so a caller checks
   * `busy` before it changes state of its own.
   */
  write: <V>(
    call: () => Promise<Result<V>>,
    succeeded: (value: V) => Promise<void> | void,
    refused?: (failure: Failure) => Promise<void> | void
  ) => Promise<void>;
}

export function createAppPasswords(): AppPasswords {
  let status = $state<AdminPageStatus>('loading');
  // Replaced whole on every read and never mutated, so it skips the deep proxy.
  let entries = $state.raw<AppPassword[]>([]);
  let cap = $state(0);
  let readAt = $state(Date.now());
  let unreachableMessage = $state('');
  let refreshFailed = $state(false);
  let notice = $state.raw<Feedback | null>(null);
  let busy = $state(false);

  // Reads the list and takes it on success, so load and refresh differ
  // only in what a failure does.
  async function read(): Promise<Failure | null> {
    const result = await listMyAppPasswords();
    if (result.kind !== 'ok') return result;
    ({ appPasswords: entries, cap } = result.value);
    readAt = Date.now();
    return null;
  }

  async function load(): Promise<void> {
    status = 'loading';
    const result = await read();
    if (result === null) {
      status = 'ok';
      return;
    }
    if (result.kind === 'refused' && result.code === 'forbidden') {
      status = 'refused';
    } else if (isSignedOut(result)) {
      status = 'signedOut';
    } else {
      const feedback = failureFeedback(result);
      unreachableMessage = feedback.text;
      status = 'unreachable';
      announceFeedback(feedback);
    }
  }

  // A write's re-read never turns the status away from `ok`: a failure
  // keeps the list on screen and says it may be stale.
  async function refresh(): Promise<void> {
    if ((await read()) === null) {
      refreshFailed = false;
    } else {
      refreshFailed = true;
      announce(LIST_REFRESH_FAILED, 'polite');
    }
  }

  async function write<V>(
    call: () => Promise<Result<V>>,
    succeeded: (value: V) => Promise<void> | void,
    refused?: (failure: Failure) => Promise<void> | void
  ): Promise<void> {
    if (busy) return;
    busy = true;
    // The stale line leaves while the write is in flight, so a repeated
    // identical answer visibly arrives again.
    notice = null;
    clearAnnouncements();
    try {
      const result = await call();
      if (result.kind !== 'ok') {
        if (isSignedOut(result)) {
          status = 'signedOut';
          return;
        }
        notice = failureFeedback(result);
        announceFeedback(notice);
        await refresh();
        await refused?.(result);
        return;
      }
      await refresh();
      await succeeded(result.value);
    } finally {
      busy = false;
    }
  }

  return {
    get status() {
      return status;
    },
    get entries() {
      return entries;
    },
    get cap() {
      return cap;
    },
    get readAt() {
      return readAt;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get refreshFailed() {
      return refreshFailed;
    },
    get notice() {
      return notice;
    },
    get busy() {
      return busy;
    },
    load,
    write
  };
}
