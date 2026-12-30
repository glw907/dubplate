import { pageStatusOf, type AdminPageStatus } from '#lib/admin/admin-list.svelte.js';
import { announce, clearAnnouncements } from '#lib/announcer.svelte.js';
import { listWaiting, type WaitingList } from '#lib/api/queue.js';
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
  /** Reads the list, with the page showing that it is loading. */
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

  async function read(quiet: boolean): Promise<void> {
    if (reading) return;
    reading = true;
    if (!quiet) status = 'loading';
    const result = await listWaiting(opened);
    reading = false;
    if (result.kind === 'ok') {
      list = result.value;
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
    load() {
      opened = openedAsk();
      return read(false);
    },
    refresh() {
      return read(status === 'ok');
    }
  };
}
