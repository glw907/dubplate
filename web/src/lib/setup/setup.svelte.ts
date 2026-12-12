/**
 * The controller behind a setup page: whether the server lists the
 * page's source, whether a token is saved, whether the admin's sign-in is
 * recent enough to save one, and the save and the removal.
 */
import { clearSourceToken, setSourceToken } from '#lib/api/token-setup.js';
import { listSourceTokens, type SourceToken } from '#lib/api/tokens.js';
import type { Failure, Result } from '#lib/api/request.js';
import type { AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { clearAnnouncements } from '#lib/announcer.svelte.js';
import { announceFeedback, failureFeedback, isSignedOut, needsReauthentication, type Feedback } from '#lib/feedback.js';
import type { Service } from './services.js';

/**
 * What the last save or removal left to show: the service's refusal, a
 * sign-in too old to write, or any other failure's line. Null when there
 * is nothing to show.
 */
export type Outcome = { kind: 'refused' } | { kind: 'reauthenticate' } | { kind: 'failed'; feedback: Feedback } | null;

/** The rune-backed state {@link createSetup} returns. */
export interface Setup {
  readonly status: AdminPageStatus;
  readonly unreachableMessage: string;
  /** Whether the admin's sign-in passes the re-authentication gate, as of the last read. */
  readonly fresh: boolean;
  /** Whether the source has a token saved. */
  readonly saved: boolean;
  readonly busy: boolean;
  readonly outcome: Outcome;
  load(): Promise<void>;
  /**
   * Reads the sign-in check again, for an admin back from signing in in
   * another tab. A fresh sign-in clears the sign-in alert a refused save
   * left; a session that ended or lost its admin meanwhile takes the
   * page's status as a first read would.
   */
  recheck(): Promise<void>;
  /** Saves `values` once the service accepts them, and answers whether it did. */
  save(values: Record<string, string>): Promise<boolean>;
  /** Clears the saved token, and answers whether the server did. */
  remove(): Promise<boolean>;
}

/**
 * Builds the controller for `service`'s page; nothing is read until
 * {@link Setup.load}. A service the server doesn't list, such as Spotify
 * before its adapter ships, reads as `refused`, the not-found state.
 */
export function createSetup(service: Service): Setup {
  let status = $state<AdminPageStatus>('loading');
  let unreachableMessage = $state('');
  let fresh = $state(true);
  let saved = $state(false);
  let busy = $state(false);
  let outcome = $state.raw<Outcome>(null);
  // Counts the writes begun, so a recheck can tell one overlapped its read.
  let writes = 0;

  function fail(failure: Failure): void {
    if (failure.kind === 'refused' && failure.code === 'forbidden') {
      status = 'refused';
    } else if (isSignedOut(failure)) {
      status = 'signedOut';
    } else {
      const feedback = failureFeedback(failure);
      unreachableMessage = feedback.text;
      status = 'unreachable';
      announceFeedback(feedback);
    }
  }

  async function load(): Promise<void> {
    status = 'loading';
    const result = await listSourceTokens();
    if (result.kind !== 'ok') return fail(result);
    const token = result.value.tokens.find((entry) => entry.source === service);
    if (token === undefined) {
      status = 'refused';
      return;
    }
    fresh = result.value.fresh;
    saved = token.set;
    status = 'ok';
  }

  async function recheck(): Promise<void> {
    // A write answers for the sign-in itself, so a recheck that overlapped
    // any write, even one that started and ended during its read, drops
    // its older answer.
    if (status !== 'ok' || fresh || busy) return;
    const before = writes;
    const result = await listSourceTokens();
    if (busy || writes !== before) return;
    if (result.kind !== 'ok') {
      if (isSignedOut(result) || (result.kind === 'refused' && result.code === 'forbidden')) fail(result);
      return;
    }
    fresh = result.value.fresh;
    if (fresh && outcome?.kind === 'reauthenticate') outcome = null;
  }

  // A write's refusal stays on the page; a signed-out answer hands the
  // page to the shell's sign-in state, which unmounts the form, as every
  // admin page does once the session is gone.
  function refuse(failure: Failure, serviceMayRefuse: boolean): void {
    if (isSignedOut(failure)) {
      status = 'signedOut';
      return;
    }
    if (needsReauthentication(failure)) {
      fresh = false;
      outcome = { kind: 'reauthenticate' };
      return;
    }
    if (serviceMayRefuse && failure.kind === 'refused' && failure.code === 'invalid_request') {
      outcome = { kind: 'refused' };
      return;
    }
    const feedback = failureFeedback(failure);
    outcome = { kind: 'failed', feedback };
    announceFeedback(feedback);
  }

  async function write(call: () => Promise<Result<SourceToken>>, serviceMayRefuse: boolean): Promise<boolean> {
    if (busy) return false;
    busy = true;
    writes += 1;
    outcome = null;
    clearAnnouncements();
    try {
      const result = await call();
      if (result.kind === 'ok') return true;
      refuse(result, serviceMayRefuse);
      return false;
    } finally {
      busy = false;
    }
  }

  return {
    get status() {
      return status;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get fresh() {
      return fresh;
    },
    get saved() {
      return saved;
    },
    get busy() {
      return busy;
    },
    get outcome() {
      return outcome;
    },
    load,
    recheck,
    // The browser has checked each value's shape, so an `invalid_request`
    // here is the service's no.
    save: (values) => write(() => setSourceToken(service, values), true),
    remove: () => write(() => clearSourceToken(service), false)
  };
}
