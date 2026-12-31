import { pageStatusOf, type AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { SvelteSet } from 'svelte/reactivity';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import { decideAsk, listWaiting, type Decision, type WaitingList } from '#lib/api/queue.js';
import { readMe } from '#lib/api/me.svelte.js';
import { isId, type Failure } from '#lib/api/request.js';
import { WAITING } from '#lib/copy/waiting.js';
import { announceFeedback, failureFeedback } from '#lib/feedback.js';

export interface Waiting {
  readonly status: AdminPageStatus;
  /** Why the last read failed, for the `unreachable` status. */
  readonly unreachableMessage: string;
  /** The last list read, or null before one is. */
  readonly list: WaitingList | null;
  /** The ask the page was opened on, or null when its address names none. */
  readonly opened: string | null;
  /**
   * The ask that each read asks after, so that the list says how it ended:
   * the opened one, then one that somebody else settled first. Null once
   * the reader settles an ask, since the page then says what they did.
   */
  readonly named: string | null;
  /** What the reader's last decision did, or empty. */
  readonly said: string;
  /** Whether the last read failed, so that `list` may be out of date. */
  readonly stale: boolean;
  /** Whether the address names another ask than `opened`, as after a link from this page to itself. */
  readonly moved: boolean;
  /**
   * Reads the list for the ask the address names, with the page showing
   * that it is loading. It overtakes a read sent for another ask.
   */
  load(): Promise<void>;
  /** Reads the list again with the last one in place, which a failed read keeps. */
  refresh(): Promise<void>;
  /** Whether a decision on the ask is on its way. */
  deciding(id: string): boolean;
  /**
   * Settles the ask and takes it off the list, with `outcome` as `said`.
   * An ask that was settled first leaves too, once the list says how it
   * ended. Answers the failure of an ask that stays.
   */
  decide(id: string, decision: Decision, outcome: string): Promise<Failure | null>;
}

/** The ask the page's address names. Anything else there is dropped, and never sent. */
function openedAsk(): string | null {
  const open = new URLSearchParams(location.search).get('open');
  return isId(open) ? open : null;
}

export function createWaiting(): Waiting {
  let status = $state<AdminPageStatus>('loading');
  let unreachableMessage = $state('');
  let list = $state.raw<WaitingList | null>(null);
  let opened = $state<string | null>(null);
  let named = $state<string | null>(null);
  let said = $state('');
  let stale = $state(false);
  const sent = new SvelteSet<string>();
  let reading = false;
  let latest = 0;

  async function read(quiet: boolean): Promise<void> {
    const turn = ++latest;
    reading = true;
    if (!quiet) status = 'loading';
    const result = await listWaiting(named);
    if (turn !== latest) return;
    reading = false;
    if (result.kind === 'ok') {
      list = result.value;
      // The header's count was read before this list, or on an earlier page.
      readMe();
      if (stale) clearAnnouncements();
      stale = false;
      status = 'ok';
      return;
    }
    const failed = pageStatusOf(result);
    // A quiet read can overtake a load, and then there is no page to keep.
    if (quiet && status === 'ok' && failed === 'unreachable') {
      if (!stale) announce(WAITING.stale, 'assertive');
      stale = true;
      return;
    }
    status = failed;
    if (failed === 'unreachable') {
      const feedback = failureFeedback(result);
      unreachableMessage = feedback.text;
      announceFeedback(feedback);
    }
  }

  const waits = (id: string): boolean => list !== null && list.asks.some((ask) => ask.submissionId === id);

  async function settle(id: string, decision: Decision, outcome: string): Promise<Failure | null> {
    const result = await decideAsk(id, decision);
    if (result.kind === 'ok') {
      if (list !== null) list = { ...list, asks: list.asks.filter((ask) => ask.submissionId !== id) };
      named = null;
      said = outcome;
      // The read below says again when the server is out of reach, and otherwise must not clear this line.
      stale = false;
      announce(said, 'polite');
      // Any read on its way may have left before the decision, and this one overtakes it.
      void read(true);
      return null;
    }
    if (result.kind !== 'refused') return result;
    // An ask that another admin decided is refused with `decided` and no detail.
    if (result.detail !== 'not_waiting' && result.decided === undefined) return result;
    named = id;
    said = '';
    await read(true);
    return waits(id) ? result : null;
  }

  return {
    get status() {
      return status;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get list() {
      return list;
    },
    get opened() {
      return opened;
    },
    get named() {
      return named;
    },
    get said() {
      return said;
    },
    get stale() {
      return stale;
    },
    get moved() {
      return openedAsk() !== opened;
    },
    async load() {
      const asked = openedAsk();
      if (reading && asked === opened) return;
      opened = asked;
      named = asked;
      said = '';
      await read(false);
    },
    async refresh() {
      if (!reading) await read(status === 'ok');
    },
    deciding: (id) => sent.has(id),
    async decide(id, decision, outcome) {
      sent.add(id);
      try {
        return await settle(id, decision, outcome);
      } finally {
        sent.delete(id);
      }
    }
  };
}
