import { pageStatusOf, type AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import { listWaiting, type WaitingList } from '#lib/api/queue.js';
import { readMe } from '#lib/api/me.svelte.js';
import { isId } from '#lib/api/request.js';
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
  let stale = $state(false);
  let reading = false;
  let latest = 0;

  async function read(quiet: boolean): Promise<void> {
    const turn = ++latest;
    reading = true;
    if (!quiet) status = 'loading';
    const result = await listWaiting(opened);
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
    if (quiet && failed === 'unreachable') {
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
      await read(false);
    },
    async refresh() {
      if (!reading) await read(status === 'ok');
    }
  };
}
