/**
 * The admin's playback pages' rendered rows and capture states: the
 * admin's app passwords list (`app-passwords/admin`) and the listening
 * volume view (`listening-volume`). Each signs in as the fixture admin
 * through a freshly minted link, except the member row, and reaches the
 * admin gate, the page's document, and every operation on the real
 * server. Two states can't stand up for real inside one run, so they
 * intercept one read each: three members' app passwords
 * (`fixtures/list_app_passwords/three-members.json`, which also turns on
 * the address count, the trusted-proxy mode the fixture server lacks)
 * and a full volume view (`fixtures/served_volume/full.json`), since no
 * row streams audio. Every row and state first removes every member's
 * app passwords through the real API, so none meets another's.
 */
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Page } from 'playwright';
import { CONFIRM_CANCEL, SETTING_APPLY, SETTING_SAVE } from '../../src/lib/copy/deck.ts';
import { MEMBER_STATE } from '../../src/lib/copy/memberstate.ts';
import {
  ADMIN_APP_PASSWORDS_EMPTY,
  ADMIN_LIST_COLUMNS,
  APP_PASSWORDS_TITLE,
  CAP_LABEL,
  LISTENING_VOLUME_TITLE,
  MEMBERS_APP_PASSWORDS_TITLE,
  NEVER_USED,
  SAVED,
  SHARED_LINK,
  VOLUME_COLUMNS,
  VOLUME_EMPTY,
  VOLUME_NOTICE_LABEL,
  capHintLine,
  capSavedLine,
  confirmAdminRemoveLine,
  removedAppPasswordLine,
  weekStreamsLine
} from '../../src/lib/copy/playback.ts';
import { appears, callOperation as call, guardedRow, showsHeading, type Kit, type PageCapture } from './rows.ts';

/** How long a step has to show what it waits for. */
const WAIT_MS = 10_000;

/** The library's limit the fixture leaves in force: `DUBPLATE_APP_PASSWORD_CAP`'s default. */
const LIBRARY_CAP = 10;

/** The notice floor the fixture leaves in force: `DUBPLATE_VOLUME_NOTICE_FLOOR`'s default. */
const NOTICE_FLOOR = '1000';

/** The name the removal row gives the admin's own app password. */
const REMOVED_NAME = 'Feishin on the desktop';

/** The three-members fixture's names and members, in the order the page must show them. */
const THREE_ROWS = [
  ['Amperfy on my phone', 'Dana Okafor'],
  ['Feishin on the desktop', 'Dana Okafor'],
  ['Symfonium on the tablet', 'Lee Marsh'],
  ['Substreamer in the car', 'Sam Ruiz']
];

/** The full volume fixture's rows as the page must show them: member, source, sent, tracks. */
const FULL_ROWS = [
  ['Dana Okafor', 'Amperfy on my phone', '1.2 GB', '125'],
  ['Dana Okafor', SHARED_LINK, '40 MB', '25'],
  ['Sam Ruiz', 'Substreamer in the car', '310 MB', '50']
];

/**
 * Reads the signed-in member's cap until it is `want` or the wait runs
 * out, and returns the last cap read, since a save that just left the
 * page may still be in flight.
 */
async function pollCap(page: Page, base: string, want: number): Promise<unknown> {
  const deadline = Date.now() + WAIT_MS;
  let cap: unknown;
  do {
    cap = (await call(page, base, 'list_my_app_passwords', {})).json.cap;
    if (cap === want) return cap;
    await page.waitForTimeout(100);
  } while (Date.now() < deadline);
  return cap;
}

/** Removes every member's app passwords through the admin's real API. */
async function clearEveryAppPassword(page: Page, base: string): Promise<void> {
  const list = await call(page, base, 'list_app_passwords', {});
  if (list.status !== 200) throw new Error(`list_app_passwords answered ${list.status}`);
  for (const p of list.json.app_passwords as { app_password_id: string }[]) {
    const removed = await call(page, base, 'remove_app_password', { app_password_id: p.app_password_id });
    if (removed.status !== 200) throw new Error(`removing an app password answered ${removed.status}`);
  }
}

/** Answers every call `context` makes to `operation` with the fixture at `path`. */
async function intercept(context: BrowserContext, operation: string, path: string): Promise<void> {
  const body = await readFile(fileURLToPath(new URL(path, import.meta.url)), 'utf8');
  await context.route(`**/api/v1/${operation}`, (route) => route.fulfill({ status: 200, contentType: 'application/json', body }));
}

/**
 * Signs `context` in as the fixture admin, clears every app password,
 * runs `before` when given, then opens `path` and waits for its read to
 * settle under `title`. `ready` is false when the page never settled.
 */
async function openAdminPage(
  context: BrowserContext,
  kit: Kit,
  path: string,
  title: string,
  before?: (page: Page, base: string) => Promise<void>
): Promise<{ page: Page; ready: boolean; status: number | null }> {
  const signedIn = await kit.signIn(context, 'admin');
  await clearEveryAppPassword(signedIn, kit.base);
  await before?.(signedIn, kit.base);
  const arrival = await kit.visit(context, path);
  const ready = (await showsHeading(arrival.page, title)) && (await appears(arrival.page.locator('main:not([aria-busy])')));
  return { page: arrival.page, ready, status: arrival.status };
}

/** Intercepts the admin list's read with three members' app passwords. */
const threeMembers = (context: BrowserContext) => intercept(context, 'list_app_passwords', './fixtures/list_app_passwords/three-members.json');

/** Intercepts the volume view's read with three rows and a week's total. */
const fullVolume = (context: BrowserContext) => intercept(context, 'served_volume', './fixtures/served_volume/full.json');

const openList = (context: BrowserContext, kit: Kit, before?: (page: Page, base: string) => Promise<void>) =>
  openAdminPage(context, kit, 'app-passwords/admin', MEMBERS_APP_PASSWORDS_TITLE, before);

const openVolume = (context: BrowserContext, kit: Kit, before?: (page: Page, base: string) => Promise<void>) =>
  openAdminPage(context, kit, 'listening-volume', LISTENING_VOLUME_TITLE, before);

/** The table's body rows as their cells' text, row by row. */
function tableRows(page: Page, id: string): Promise<string[][]> {
  return page
    .locator(`#${id} tbody tr`)
    .evaluateAll((rows) => rows.map((tr) => Array.from(tr.children).map((cell) => (cell.textContent ?? '').trim())));
}

/** The table's column headings' text. */
function tableHeadings(page: Page, id: string): Promise<string[]> {
  return page.locator(`#${id} thead th`).evaluateAll((cells) => cells.map((th) => (th.textContent ?? '').trim()));
}

/** Whether every element `selector` matches lies inside the scroll region `regionId` with no scrolling. */
function insideRegion(page: Page, regionId: string, selector: string): Promise<boolean> {
  return page.evaluate(
    ({ regionId, selector }) => {
      const region = document.getElementById(regionId)?.getBoundingClientRect();
      const items = Array.from(document.querySelectorAll(selector));
      return region !== undefined && items.length > 0 && items.every((el) => el.getBoundingClientRect().right <= region.right);
    },
    { regionId, selector }
  );
}

/** Whether no two of the header's controls overlap. */
function headerClear(page: Page): Promise<boolean> {
  return page.evaluate(() => {
    const boxes = Array.from(document.querySelectorAll('.site-header a, .site-header button, .site-header label')).map((el) => el.getBoundingClientRect());
    return boxes.every((a, i) =>
      boxes.every((b, j) => j <= i || a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top)
    );
  });
}

/**
 * The listening volume link in the header's Admin menu, which this opens
 * where an admin has one: its count, and the current page mark on the
 * first. It leaves the menu closed.
 */
async function volumeNav(page: Page, admin: boolean): Promise<{ count: number; current: string | null }> {
  const nav = page.locator('.site-header nav');
  const button = nav.getByRole('button', { name: MEMBER_STATE.nav_admin, exact: true });
  if (admin) await button.click({ timeout: WAIT_MS });
  const link = nav.getByRole('link', { name: LISTENING_VOLUME_TITLE, exact: true });
  const count = await link.count();
  const current = count > 0 ? await link.first().getAttribute('aria-current') : null;
  if (admin) await page.keyboard.press('Escape');
  return { count, current };
}

/**
 * The pages' rows:
 *
 * - `admin-playback/empty`: with no app password anywhere, the admin's
 *   list shows its empty state and no limit field, and the header's Admin
 *   menu carries the listening volume link.
 * - `admin-playback/three-members`: three members' app passwords show in
 *   the server's order under the six columns, a never-used one reads
 *   Never, and each member has one limit field whose hint names the
 *   library's limit.
 * - `admin-playback/removal`: the admin's own app password, made for
 *   real, is removed after a confirm step that opens on Cancel; the row
 *   and the server's copy both go. Before that, the admin's limit field
 *   saves 5, the server's cap for the admin reads 5, and saving the
 *   field empty puts the library's limit back.
 * - `admin-playback/volume-empty`: with nothing streamed, the view shows
 *   its empty state and a week total of 0, the header marks its link as
 *   the current page, and the notice setting saves a new number, which
 *   the server's settings list then holds, before the row resets it.
 * - `admin-playback/volume-full`: three rows show their member, their
 *   app password or a shared link, their size, and their tracks, with
 *   the week total, and no cell names a track or a time.
 * - `admin-playback/member-nav`: a member who is no admin sees no
 *   listening volume link on their own app passwords page.
 */
export async function adminPlaybackRows(kit: Kit): Promise<void> {
  await guardedRow(kit, 'admin-playback/empty', async (context) => {
    const { page, ready, status } = await openList(context, kit);
    const empty = await page.getByText(ADMIN_APP_PASSWORDS_EMPTY, { exact: true }).isVisible();
    const fields = await page.getByLabel(CAP_LABEL).count();
    const nav = await volumeNav(page, true);
    const property = empty && fields === 0 && nav.count === 1 && nav.current === null;
    return { fixture: ready && status === 200, property, detail: `status ${status}; empty state ${empty}; limit fields ${fields}; nav ${JSON.stringify(nav)}` };
  });

  await guardedRow(kit, 'admin-playback/three-members', async (context) => {
    const { page, ready } = await openList(context, kit, () => threeMembers(context));
    const headings = await tableHeadings(page, 'admin-app-password-list');
    const rows = await tableRows(page, 'admin-app-password-list');
    const shown = rows.map((cells) => [cells[0], cells[1]]);
    const neverUsed = rows[1]?.[3] ?? '';
    const addresses = rows.map((cells) => cells[4]);
    const legends = await page.locator('form legend').allTextContents();
    const fields = await page.getByLabel(CAP_LABEL).count();
    const hints = await page.getByText(capHintLine(LIBRARY_CAP), { exact: true }).count();
    const wideInView = await insideRegion(page, 'admin-app-password-list', '#admin-app-password-list tbody button');
    // The narrowest width the table widens at must still show every Remove control.
    await page.setViewportSize({ width: 768, height: 900 });
    const removeInView = wideInView && (await insideRegion(page, 'admin-app-password-list', '#admin-app-password-list tbody button'));
    const header = await headerClear(page);
    const wantHeadings = Object.values(ADMIN_LIST_COLUMNS);
    const property =
      removeInView &&
      header &&
      headings.join('|') === wantHeadings.join('|') &&
      JSON.stringify(shown) === JSON.stringify(THREE_ROWS) &&
      neverUsed === NEVER_USED &&
      addresses.join() === '2,0,1,5' &&
      legends.map((l) => l.trim()).join('|') === 'Dana Okafor|Lee Marsh|Sam Ruiz' &&
      fields === 3 &&
      hints === 3;
    return {
      fixture: ready && rows.length === 4,
      property,
      detail: `headings ${JSON.stringify(headings)}; rows ${JSON.stringify(shown)}; last used ${JSON.stringify(neverUsed)}; addresses ${JSON.stringify(addresses)}; legends ${JSON.stringify(legends)}; fields ${fields}; hints ${hints}; remove controls in view ${removeInView}; header clear ${header}`
    };
  });

  await guardedRow(kit, 'admin-playback/removal', async (context) => {
    let adminName = '';
    const { page, ready } = await openList(context, kit, async (p, base) => {
      const made = await call(p, base, 'create_app_password', { name: REMOVED_NAME });
      if (made.status !== 200) throw new Error(`making the admin's app password answered ${made.status}`);
      const list = await call(p, base, 'list_app_passwords', {});
      adminName = ((list.json.app_passwords as { display_name: string }[] | undefined) ?? [])[0]?.display_name ?? '';
    });
    const before = await tableRows(page, 'admin-app-password-list');

    // The limit field: save 5, read it back as the admin's own cap, then clear it.
    const field = page.getByLabel(CAP_LABEL, { exact: true });
    const save = page.getByRole('button', { name: `${SETTING_SAVE} ${CAP_LABEL}, ${adminName}`, exact: true });
    await field.fill('5');
    await save.click();
    const capSaved = await appears(page.getByText(capSavedLine(adminName), { exact: true }));
    const capFive = (await call(page, kit.base, 'list_my_app_passwords', {})).json.cap;
    await field.fill('');
    await save.click();
    const capBack = await pollCap(page, kit.base, LIBRARY_CAP);

    await page.getByRole('button', { name: `${ADMIN_LIST_COLUMNS.remove} ${REMOVED_NAME}, ${adminName}`, exact: true }).click();
    const question = page.getByRole('alertdialog', { name: confirmAdminRemoveLine(REMOVED_NAME, adminName) });
    const asked = await appears(question);
    const cancelFocused = await page.evaluate((cancel) => document.activeElement?.textContent?.trim() === cancel, CONFIRM_CANCEL);
    if (asked) await question.getByRole('button', { name: ADMIN_LIST_COLUMNS.remove, exact: true }).click();
    const done = await appears(page.getByText(removedAppPasswordLine(REMOVED_NAME, adminName), { exact: true }));
    const emptyAfter = await appears(page.getByText(ADMIN_APP_PASSWORDS_EMPTY, { exact: true }));
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    const server = await call(page, kit.base, 'list_app_passwords', {});
    const serverCount = ((server.json.app_passwords as unknown[] | undefined) ?? []).length;
    const property =
      capSaved && capFive === 5 && capBack === LIBRARY_CAP && asked && cancelFocused && done && emptyAfter && focused === 'admin-app-password-count' && serverCount === 0;
    return {
      fixture: ready && before.length === 1 && adminName !== '',
      property,
      detail: `rows before ${before.length}; admin ${JSON.stringify(adminName)}; cap saved ${capSaved}, read ${String(capFive)}, after clearing ${String(capBack)}; asked ${asked}; cancel focused ${cancelFocused}; removed line ${done}; empty after ${emptyAfter}; focus ${focused}; server rows ${serverCount}`
    };
  });

  await guardedRow(kit, 'admin-playback/volume-empty', async (context) => {
    const { page, ready, status } = await openVolume(context, kit);
    const empty = await page.getByText(VOLUME_EMPTY, { exact: true }).isVisible();
    const week = await page.getByText(weekStreamsLine(0), { exact: true }).isVisible();
    const nav = await volumeNav(page, true);
    const header = await headerClear(page);
    const wordmarkWidth = (await page.locator('.site-header .display').boundingBox())?.width ?? 0;
    const field = page.getByLabel(VOLUME_NOTICE_LABEL, { exact: true });
    const shownFloor = await field.inputValue();
    await field.fill('1500');
    await page.getByRole('button', { name: SETTING_SAVE, exact: true }).click();
    const saved = await appears(page.getByText(`${SAVED} ${SETTING_APPLY.next_operation}`, { exact: true }));
    const settings = await call(page, kit.base, 'list_settings', {});
    const stored = ((settings.json.settings as { key: string; value?: string }[] | undefined) ?? []).find((s) => s.key === 'DUBPLATE_VOLUME_NOTICE_FLOOR')?.value;
    const reset = await call(page, kit.base, 'reset_setting', { key: 'DUBPLATE_VOLUME_NOTICE_FLOOR' });
    const property =
      empty && week && nav.count === 1 && nav.current === 'page' && header && wordmarkWidth > 40 && shownFloor === NOTICE_FLOOR && saved && stored === '1500';
    return {
      fixture: ready && status === 200 && reset.status === 200,
      property,
      detail: `status ${status}; empty state ${empty}; week line ${week}; nav ${JSON.stringify(nav)}; header clear ${header}; wordmark width ${wordmarkWidth}; field ${JSON.stringify(shownFloor)}; saved line ${saved}; stored ${JSON.stringify(stored)}; reset ${reset.status}`
    };
  });

  await guardedRow(kit, 'admin-playback/volume-full', async (context) => {
    const { page, ready } = await openVolume(context, kit, () => fullVolume(context));
    const headings = await tableHeadings(page, 'volume-rows');
    const rows = await tableRows(page, 'volume-rows');
    const week = await page.getByText(weekStreamsLine(1450), { exact: true }).isVisible();
    const property = headings.join('|') === Object.values(VOLUME_COLUMNS).join('|') && JSON.stringify(rows) === JSON.stringify(FULL_ROWS) && week;
    return { fixture: ready && rows.length === 3, property, detail: `headings ${JSON.stringify(headings)}; rows ${JSON.stringify(rows)}; week line ${week}` };
  });

  await guardedRow(kit, 'admin-playback/member-nav', async (context) => {
    await kit.signIn(context, 'member');
    const arrival = await kit.visit(context, 'app-passwords');
    const ready = (await showsHeading(arrival.page, APP_PASSWORDS_TITLE)) && (await appears(arrival.page.locator('main:not([aria-busy])')));
    const nav = await volumeNav(arrival.page, false);
    return { fixture: ready && arrival.status === 200, property: nav.count === 0, detail: `status ${arrival.status}; nav ${JSON.stringify(nav)}` };
  });
}

/**
 * The pages' capture states, the four the spec names: an empty list,
 * three members, an empty volume view, and a full one.
 */
export const adminPlaybackCaptures: PageCapture[] = [
  {
    id: 'admin-app-passwords-empty',
    arrange: async (context, kit) => {
      const { page, ready } = await openList(context, kit);
      const empty = await page.getByText(ADMIN_APP_PASSWORDS_EMPTY, { exact: true }).isVisible();
      return { page, ok: ready && empty, detail: `ready ${ready}; empty state shown ${empty}` };
    }
  },
  {
    id: 'admin-app-passwords-three',
    arrange: async (context, kit) => {
      const { page, ready } = await openList(context, kit, () => threeMembers(context));
      const rows = (await tableRows(page, 'admin-app-password-list')).length;
      return { page, ok: ready && rows === 4, detail: `ready ${ready}; rows ${rows}` };
    }
  },
  {
    id: 'listening-volume-empty',
    arrange: async (context, kit) => {
      const { page, ready } = await openVolume(context, kit);
      const empty = await page.getByText(VOLUME_EMPTY, { exact: true }).isVisible();
      return { page, ok: ready && empty, detail: `ready ${ready}; empty state shown ${empty}` };
    }
  },
  {
    id: 'listening-volume-full',
    arrange: async (context, kit) => {
      const { page, ready } = await openVolume(context, kit, () => fullVolume(context));
      const rows = (await tableRows(page, 'volume-rows')).length;
      return { page, ok: ready && rows === 3, detail: `ready ${ready}; rows ${rows}` };
    }
  }
];
