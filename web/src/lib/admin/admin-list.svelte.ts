/**
 * The controller behind an admin page that reads one list and writes to
 * it: the page's gate status, the list, and the write cycle. A page
 * keeps only its own wording and its field-focus rule; the shell that
 * renders each status is `AdminPage.svelte`.
 */
import type { Failure, Result } from '#lib/api/request.js';
import { clearAnnouncements, announce } from '#lib/announcer.svelte.js';
import { announceFeedback, failureFeedback, isSignedOut, needsReauthentication, type Feedback } from '#lib/feedback.js';
import { LIST_REFRESH_FAILED } from '#lib/copy/deck.js';

/**
 * Where an admin page stands: `refused` is a non-admin's `forbidden`,
 * and `unreachable` a read that failed any other way.
 */
export type AdminPageStatus = 'loading' | 'ok' | 'refused' | 'signedOut' | 'unreachable';

/**
 * The status a failed read puts a page in: a non-admin's `forbidden` is
 * `refused`, a gone session `signedOut`, and anything else `unreachable`.
 * Every controller that reads a gated list maps its failures through
 * here.
 */
export function pageStatusOf(failure: Failure): Exclude<AdminPageStatus, 'loading' | 'ok'> {
  if (failure.kind === 'refused' && failure.code === 'forbidden') return 'refused';
  return isSignedOut(failure) ? 'signedOut' : 'unreachable';
}

/** The last write's line. `reauthenticate` is set only when the write needs a fresh sign-in. */
export interface Notice extends Feedback {
  reauthenticate: { retry: () => Promise<void> } | null;
}

/** One write, as a page describes it to {@link AdminList.write}. */
export interface AdminWrite<V> {
  call: () => Promise<Result<V>>;
  /** The success line. */
  done: (value: V) => string;
  /** What the notice's retry control runs when the write needs a fresh sign-in. */
  again: () => Promise<void>;
  /** The page's own wording for a failure, where the shared line misleads. */
  wording?: (failure: Failure) => string;
  /** Runs once the success line shows and the re-read has settled (`refreshFailed` says whether it failed), before the write leaves flight. */
  succeeded?: (value: V) => Promise<void> | void;
  /** Runs once a refusal's notice shows; never for a signed-out answer, which the shell takes over. */
  refused?: (failure: Failure) => Promise<void> | void;
}

/** The rune-backed state and operations {@link createAdminList} returns. */
export interface AdminList<T> {
  readonly status: AdminPageStatus;
  readonly entries: T[];
  /** The line the `unreachable` status shows. */
  readonly unreachableMessage: string;
  /** Set when the read after a write that went through fails; the list on screen stays. */
  readonly refreshFailed: boolean;
  readonly notice: Notice | null;
  /** True while a write is in flight, so a second cannot start. */
  readonly busy: boolean;
  load: () => Promise<void>;
  write: <V>(steps: AdminWrite<V>) => Promise<void>;
}

/**
 * Builds the controller for a page that reads its list through `read`.
 * `take` sees every list read before it replaces `entries`, with the
 * list it replaces and whether a write prompted it, so a page can keep
 * state keyed to the entries (the settings page's drafts).
 */
export function createAdminList<T>(
  read: () => Promise<Result<T[]>>,
  take?: (list: T[], prior: T[], afterWrite: boolean) => void
): AdminList<T> {
  let status = $state<AdminPageStatus>('loading');
  // Replaced whole on every read and never mutated, so it skips the deep proxy.
  let entries = $state.raw<T[]>([]);
  let unreachableMessage = $state('');
  let refreshFailed = $state(false);
  let notice = $state.raw<Notice | null>(null);
  let busy = $state(false);

  function accept(list: T[], afterWrite: boolean): void {
    take?.(list, entries, afterWrite);
    entries = list;
  }

  async function load(): Promise<void> {
    status = 'loading';
    const result = await read();
    if (result.kind === 'ok') {
      accept(result.value, false);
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

  // A write's re-read never turns the status away from `ok`: a failure
  // keeps the list on screen and says it may be stale.
  async function refresh(): Promise<void> {
    const result = await read();
    if (result.kind === 'ok') {
      accept(result.value, true);
      refreshFailed = false;
    } else {
      refreshFailed = true;
      announce(LIST_REFRESH_FAILED, 'polite');
    }
  }

  function show(feedback: Feedback, reauthenticate: Notice['reauthenticate']): void {
    notice = { ...feedback, reauthenticate };
    announceFeedback(feedback);
  }

  async function write<V>(steps: AdminWrite<V>): Promise<void> {
    if (busy) return;
    busy = true;
    // The stale notice leaves while the write is in flight, so a
    // repeated identical answer visibly arrives again.
    notice = null;
    clearAnnouncements();
    try {
      const result = await steps.call();
      if (result.kind !== 'ok') {
        if (isSignedOut(result)) {
          status = 'signedOut';
          return;
        }
        const feedback = failureFeedback(result);
        if (steps.wording) feedback.text = steps.wording(result);
        show(feedback, needsReauthentication(result) ? { retry: steps.again } : null);
        await steps.refused?.(result);
        return;
      }
      show({ text: steps.done(result.value), tone: 'status' }, null);
      await refresh();
      await steps.succeeded?.(result.value);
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
