import type { Notice } from '#lib/admin/admin-list.svelte.js';
import type { Failure } from '#lib/api/request.js';
import { announceFeedback, failureFeedback, needsReauthentication } from '#lib/feedback.js';

/**
 * Announces why a write sent from `button` failed, and answers the notice
 * to show for it. When only a recent sign-in was missing, the notice sends
 * the write again with `again`.
 */
export function noticeOf(failure: Failure, button: HTMLElement | null, again: () => Promise<void>): Notice {
  // The notice leaves with its button, so focus goes to the one that stays.
  const retry = (): Promise<void> => {
    button?.focus();
    return again();
  };
  const notice = { ...failureFeedback(failure), reauthenticate: needsReauthentication(failure) ? { retry } : null };
  announceFeedback(notice);
  return notice;
}
