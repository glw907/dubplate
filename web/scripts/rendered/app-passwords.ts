/**
 * The app passwords page's rendered rows and capture states. Each signs
 * in as the fixture member, who is no admin, through a freshly minted
 * link. It reaches the member gate, the page's document, and every app
 * password operation on the real server, and the page and the row both
 * write through them. The restored state (`app-passwords/restored` and
 * `app-passwords-restored`) is the one exception. No real key change can
 * stand up inside one run, so it intercepts `list_my_app_passwords` with
 * `fixtures/list_my_app_passwords/restored.json`, its dates moved so the
 * fixture's 2026-12-01 is today. Every row and state first removes the
 * member's app passwords through the real API, so none meets another's.
 */
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Page } from 'playwright';
import { CONFIRM_CANCEL } from '../../src/lib/copy/deck.ts';
import {
  ADMIN_SEES,
  APP_PASSWORDS_EMPTY,
  APP_PASSWORDS_LEAD,
  APP_PASSWORDS_TITLE,
  MAKE_APP_PASSWORD,
  NAME_HINT,
  NAME_LABEL,
  NOT_USED_TAG,
  REMOVE_APP_PASSWORD,
  SHOWN_ONCE,
  UNREADABLE_LINE,
  atCapLine,
  confirmRemoveAppPasswordLine,
  serverAddressLine,
  usernameLine
} from '../../src/lib/copy/playback.ts';
import { guardedRow, showsHeading, type Kit, type PageCapture } from './rows.ts';

/** How long a step has to show what it waits for. */
const WAIT_MS = 10_000;

/** The fixture member's username (`seedRenderedMembers`, `rosterreset_test.go`). */
const MEMBER_USERNAME = 'fixturemember';

/** The cap the fixture leaves in force: `DUBPLATE_APP_PASSWORD_CAP`'s default. */
const CAP = 10;

/** The name the made rows type. */
const MADE_NAME = 'Amperfy on my phone';

/** A made password's shape: 24 characters of the server's 32-letter alphabet. */
const PASSWORD_RE = /^[0-9a-hjkmnp-tv-z]{24}$/;

/** The restored fixture's names, in the order the page must show them. */
const RESTORED_ORDER = ['Amperfy on my phone', 'Symfonium on the tablet', 'Substreamer in the car', 'Feishin on the desktop'];

/** The day the restored fixture's dates are written against, which the row moves to today. */
const RESTORED_ANCHOR = Date.parse('2026-12-01T00:00:00Z');

/** Every name the page shows, in order. */
function shownNames(page: Page): Promise<string[]> {
  return page.locator('#app-password-list > li .font-medium').allTextContents();
}

/** Calls one app password operation from `page`, which carries the member's session. */
async function call(page: Page, operation: string, body: object): Promise<{ status: number; json: Record<string, unknown> }> {
  return page.evaluate(
    async ({ operation, body }) => {
      const response = await fetch(`api/v1/${operation}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body)
      });
      return { status: response.status, json: (await response.json()) as Record<string, unknown> };
    },
    { operation, body }
  );
}

/** Removes every app password the member holds, through the real API, and reports how many there were. */
async function clearAppPasswords(page: Page): Promise<number> {
  const list = await call(page, 'list_my_app_passwords', {});
  const held = (list.json.app_passwords as { app_password_id: string }[] | undefined) ?? [];
  for (const p of held) {
    const removed = await call(page, 'remove_my_app_password', { app_password_id: p.app_password_id });
    if (removed.status !== 200) throw new Error(`removing a held app password answered ${removed.status}`);
  }
  return held.length;
}

/**
 * Signs `context` in as the fixture member, clears the member's app
 * passwords, runs `before` (a page under the member's session) when
 * given, then opens the app passwords page and waits for its list to
 * load. `ready` is false when the page never settled.
 */
async function openPage(context: BrowserContext, kit: Kit, before?: (page: Page) => Promise<void>): Promise<{ page: Page; ready: boolean; status: number | null }> {
  const signedIn = await kit.signIn(context, 'member');
  await signedIn.goto(new URL('app-passwords', kit.base).href, { waitUntil: 'load' });
  await signedIn.locator('main:not([aria-busy])').waitFor({ timeout: WAIT_MS });
  await clearAppPasswords(signedIn);
  await before?.(signedIn);
  const arrival = await kit.visit(context, 'app-passwords');
  const ready =
    (await showsHeading(arrival.page, APP_PASSWORDS_TITLE)) &&
    (await arrival.page
      .locator('main:not([aria-busy])')
      .waitFor({ timeout: WAIT_MS })
      .then(() => true)
      .catch(() => false));
  return { page: arrival.page, ready, status: arrival.status };
}

/** Makes `n` app passwords through the real API from `page`. */
async function makeThrough(page: Page, n: number): Promise<void> {
  for (let i = 1; i <= n; i++) {
    const made = await call(page, 'create_app_password', { name: `Player ${i}` });
    if (made.status !== 200) throw new Error(`making app password ${i} answered ${made.status}`);
  }
}

/** Types a name and presses the make button, then waits for the shown-once line. */
async function makeThroughForm(page: Page, name: string): Promise<boolean> {
  await page.getByLabel(NAME_LABEL, { exact: true }).fill(name);
  await page.getByRole('button', { name: MAKE_APP_PASSWORD, exact: true }).click();
  return page
    .getByText(SHOWN_ONCE, { exact: true })
    .waitFor({ timeout: WAIT_MS })
    .then(() => true)
    .catch(() => false);
}

/** Answers every `list_my_app_passwords` call `context` makes with the restored fixture, its dates moved so the anchor is today. */
async function interceptRestored(context: BrowserContext): Promise<void> {
  const raw = await readFile(fileURLToPath(new URL('./fixtures/list_my_app_passwords/restored.json', import.meta.url)), 'utf8');
  const shift = Date.now() - RESTORED_ANCHOR;
  const moved = (iso: string | null) => (iso === null ? null : new Date(Date.parse(iso) + shift).toISOString());
  const body = JSON.parse(raw) as { app_passwords: { created_at: string; last_used_at: string | null }[] };
  for (const p of body.app_passwords) {
    p.created_at = moved(p.created_at) as string;
    p.last_used_at = moved(p.last_used_at);
  }
  await context.route('**/api/v1/list_my_app_passwords', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
  );
}

/**
 * The page's rows:
 *
 * - `app-passwords/empty`: a member with none sees the lead, ruling 5's
 *   sentence, the empty state, and the form, and the header's
 *   `App passwords` link marks the page as current.
 * - `app-passwords/made-once`: a made password shows once, with the
 *   username and the server address, and a reload shows its name and
 *   no password; the server's own list then holds it.
 * - `app-passwords/at-cap`: at the cap the form gives way to the cap
 *   line, and a confirmed removal brings the form back with one fewer.
 * - `app-passwords/restored`: the unreadable line marks each unreadable
 *   app password, the tag marks the one unused for 90 days, and that
 *   one leads the list, the rest by last use.
 */
export async function appPasswordsRows(kit: Kit): Promise<void> {
  await guardedRow(kit, 'app-passwords/empty', async (context) => {
    const { page, ready, status } = await openPage(context, kit);
    const text = (s: string) => page.getByText(s, { exact: true }).isVisible();
    const shown = {
      lead: await text(APP_PASSWORDS_LEAD),
      adminSees: await text(ADMIN_SEES),
      empty: await text(APP_PASSWORDS_EMPTY),
      hint: await text(NAME_HINT),
      button: await page.getByRole('button', { name: MAKE_APP_PASSWORD, exact: true }).isVisible()
    };
    const nav = page.locator('.site-header nav').getByRole('link', { name: APP_PASSWORDS_TITLE, exact: true });
    const current = await nav.getAttribute('aria-current').catch(() => null);
    const href = await nav.evaluate((a) => (a as HTMLAnchorElement).href).catch(() => '');
    const property = Object.values(shown).every(Boolean) && current === 'page' && href === new URL('app-passwords', kit.base).href;
    return { fixture: ready && status === 200, property, detail: `status ${status}; shown ${JSON.stringify(shown)}; nav aria-current ${current}, href ${href}` };
  });

  await guardedRow(kit, 'app-passwords/made-once', async (context) => {
    const { page, ready } = await openPage(context, kit);
    const shownOnce = await makeThroughForm(page, MADE_NAME);
    const password = await page.locator('section[aria-labelledby="made-line"] input').inputValue().catch(() => '');
    const username = await page.getByText(usernameLine(MEMBER_USERNAME), { exact: true }).isVisible();
    const address = await page.getByText(serverAddressLine(kit.base.replace(/\/$/, '')), { exact: true }).isVisible();
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    await page.reload({ waitUntil: 'load' });
    await page.locator('main:not([aria-busy])').waitFor({ timeout: WAIT_MS });
    const afterReload = {
      names: await shownNames(page),
      panel: await page.getByText(SHOWN_ONCE, { exact: true }).count(),
      passwordInPage: password !== '' && (await page.content()).includes(password)
    };
    const server = await call(page, 'list_my_app_passwords', {});
    const serverNames = ((server.json.app_passwords as { name: string }[] | undefined) ?? []).map((p) => p.name);
    const property =
      shownOnce &&
      PASSWORD_RE.test(password) &&
      username &&
      address &&
      focused === 'made-line' &&
      afterReload.names.join() === MADE_NAME &&
      afterReload.panel === 0 &&
      !afterReload.passwordInPage &&
      serverNames.join() === MADE_NAME;
    return {
      fixture: ready,
      property,
      detail: `shown once ${shownOnce}; password shape ${PASSWORD_RE.test(password)}; username ${username}; server address ${address}; focus ${focused}; after reload ${JSON.stringify(afterReload)}; server list ${JSON.stringify(serverNames)}`
    };
  });

  await guardedRow(kit, 'app-passwords/at-cap', async (context) => {
    const { page, ready } = await openPage(context, kit, (p) => makeThrough(p, CAP));
    const capLine = await page.getByText(atCapLine(CAP), { exact: true }).isVisible();
    const formAtCap = await page.getByRole('button', { name: MAKE_APP_PASSWORD, exact: true }).count();
    const before = (await shownNames(page)).length;
    const target = (await shownNames(page))[0] ?? '';
    await page.getByRole('button', { name: `${REMOVE_APP_PASSWORD} ${target}`, exact: true }).click();
    const question = page.getByRole('alertdialog', { name: confirmRemoveAppPasswordLine(target) });
    const asked = await question
      .waitFor({ timeout: WAIT_MS })
      .then(() => true)
      .catch(() => false);
    const cancelFocused = await page.evaluate((cancel) => document.activeElement?.textContent?.trim() === cancel, CONFIRM_CANCEL);
    await question.getByRole('button', { name: REMOVE_APP_PASSWORD, exact: true }).click();
    const formBack = await page
      .getByRole('button', { name: MAKE_APP_PASSWORD, exact: true })
      .waitFor({ timeout: WAIT_MS })
      .then(() => true)
      .catch(() => false);
    const after = await shownNames(page);
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    const property =
      capLine && formAtCap === 0 && before === CAP && asked && cancelFocused && formBack && after.length === CAP - 1 && !after.includes(target) && focused === 'app-password-list';
    return {
      fixture: ready && before === CAP,
      property,
      detail: `cap line ${capLine}; make buttons at the cap ${formAtCap}; rows ${before} then ${after.length}; removed ${JSON.stringify(target)}; asked ${asked}; cancel focused ${cancelFocused}; form back ${formBack}; focus ${focused}`
    };
  });

  await guardedRow(kit, 'app-passwords/restored', async (context) => {
    const { page, ready } = await openPage(context, kit, () => interceptRestored(context));
    const names = await shownNames(page);
    const rows = page.locator('#app-password-list > li');
    const marks = await rows.evaluateAll(
      (items, [tag, line]) =>
        items.map((li) => ({
          tag: Array.from(li.querySelectorAll('.badge')).some((b) => b.textContent?.trim() === tag),
          unreadable: Array.from(li.querySelectorAll('p')).some((p) => p.textContent?.trim() === line)
        })),
      [NOT_USED_TAG, UNREADABLE_LINE]
    );
    const want = [
      { tag: true, unreadable: true },
      { tag: false, unreadable: false },
      { tag: false, unreadable: true },
      { tag: false, unreadable: false }
    ];
    const property = names.join('|') === RESTORED_ORDER.join('|') && JSON.stringify(marks) === JSON.stringify(want);
    return { fixture: ready && names.length === 4, property, detail: `order ${JSON.stringify(names)}; marks ${JSON.stringify(marks)}` };
  });
}

/**
 * The page's capture states, the four the spec names: empty, one made
 * and shown once, at the cap, and restored (one unreadable, one unused
 * for 90 days).
 */
export const appPasswordsCaptures: PageCapture[] = [
  {
    id: 'app-passwords-empty',
    arrange: async (context, kit) => {
      const { page, ready } = await openPage(context, kit);
      const empty = await page.getByText(APP_PASSWORDS_EMPTY, { exact: true }).isVisible();
      return { page, ok: ready && empty, detail: `ready ${ready}; empty state shown ${empty}` };
    }
  },
  {
    id: 'app-passwords-made',
    arrange: async (context, kit) => {
      const { page, ready } = await openPage(context, kit, (p) => makeThrough(p, 1));
      const shown = await makeThroughForm(page, MADE_NAME);
      // The capture shows the page, not the focus ring on the moved-to line.
      await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      return { page, ok: ready && shown, detail: `ready ${ready}; shown once ${shown}` };
    }
  },
  {
    id: 'app-passwords-at-cap',
    arrange: async (context, kit) => {
      const { page, ready } = await openPage(context, kit, (p) => makeThrough(p, CAP));
      const capLine = await page.getByText(atCapLine(CAP), { exact: true }).isVisible();
      return { page, ok: ready && capLine, detail: `ready ${ready}; cap line shown ${capLine}` };
    }
  },
  {
    id: 'app-passwords-restored',
    arrange: async (context, kit) => {
      const { page, ready } = await openPage(context, kit, () => interceptRestored(context));
      const unreadable = await page.getByText(UNREADABLE_LINE, { exact: true }).count();
      const tagged = await page.getByText(NOT_USED_TAG, { exact: true }).count();
      return { page, ok: ready && unreadable === 2 && tagged === 1, detail: `ready ${ready}; unreadable lines ${unreadable}; tags ${tagged}` };
    }
  }
];
