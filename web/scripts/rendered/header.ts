/**
 * The signed-in header's navigation rows: how its two menus look and
 * behave, what each member's name menu holds, and how a long name fits.
 * Each signs in through a freshly minted link and reads `get_me` from the
 * real server, except where a row answers that one call itself to stand
 * up a failed, refused, or late read, or a count of what waits. The scene rows write a screenshot
 * each, in both palettes, under `rendered-captures/site-header/`.
 */
import type { BrowserContext, Locator, Page } from 'playwright';
import { AUTH_OUTCOMES, SIGN_OUT_CONTROL, TITLES } from '../../src/lib/copy/deck.ts';
import { COVERS_TITLE } from '../../src/lib/copy/covers.ts';
import { MEMBER_STATE } from '../../src/lib/copy/memberstate.ts';
import { APP_PASSWORDS_TITLE, LISTENING_VOLUME_TITLE, MEMBERS_APP_PASSWORDS_TITLE } from '../../src/lib/copy/playback.ts';
import { REPORT } from '../../src/lib/copy/report.ts';
import { UPLOAD_TITLE } from '../../src/lib/copy/upload.ts';
import { WAITING } from '../../src/lib/copy/waiting.ts';
import {
  HEADING_TIMEOUT_MS,
  SESSION_COOKIE,
  afterFrames,
  animationsEnd,
  appears,
  captureScene,
  guardedRow,
  held,
  json,
  openAs,
  openNameMenu,
  printedFrame,
  resolvedColor,
  same,
  showsHeading,
  type Kit
} from './rows.ts';

const SCENE_DIR = 'rendered-captures/site-header';

const DESKTOP = { width: 1280, height: 900 };
const WIDE = { width: 1440, height: 900 };
const PHONE = { width: 390, height: 900 };

/** Each header label whose words a page or a control holds elsewhere, with that string. */
const REPEATED = [
  [MEMBER_STATE.nav_add, UPLOAD_TITLE],
  [MEMBER_STATE.nav_apps, APP_PASSWORDS_TITLE],
  [MEMBER_STATE.nav_report, REPORT.title],
  [MEMBER_STATE.nav_waiting, WAITING.title],
  [MEMBER_STATE.nav_sign_out, SIGN_OUT_CONTROL]
];

/** The header's three places in order: label, and path under the base. */
const PLACES = [
  ['Add music', 'upload'],
  ['Your albums', 'albums'],
  ['Playlists', 'playlists']
];

/** What every member's name menu links to. */
const MEMBER_LINKS = [
  ['App passwords', 'app-passwords'],
  ['Report a problem', 'report']
];

/** What the button says until a read gives it the member's name. */
const UNREAD_NAME = 'Account';

/** The most bytes the roster takes for a display name (`internal/member/roster.go`). */
const NAME_MAX_BYTES = 200;

/** The admin's five in order: label, path under the base, and the title the page shows. */
const ADMIN_PLACES = [
  ['Members', 'members', TITLES.members],
  ['Server settings', 'server-settings', TITLES.serverSettings],
  ['Covers and photos', 'covers-and-photos', COVERS_TITLE],
  ['Listening volume', 'listening-volume', LISTENING_VOLUME_TITLE],
  ['Members’ app passwords', 'app-passwords/admin', MEMBERS_APP_PASSWORDS_TITLE]
];

const ADMIN_LINKS = ADMIN_PLACES.map(([label, path]) => [label, path]);
const MEMBER_ITEMS = ['App passwords', 'Report a problem', 'Sign out'];
/** An admin's items when the server's answer counts nothing for them. */
const UNCOUNTED_ITEMS = ['App passwords', 'Report a problem', 'Run the server', ...ADMIN_PLACES.map((p) => p[0]), 'Sign out'];
/** An admin's items, with `count` after "Waiting on you". */
const adminItems = (count = '') => ['Music', `Waiting on you${count === '' ? '' : ` ${count}`}`, 'Settings', ...UNCOUNTED_ITEMS];
const ADMIN_ITEMS = adminItems();

const nameButton = (page: Page) => page.locator('#name-menu');
const panelOf = (page: Page) => page.locator('#name-menu-panel');
/** The name menu's admin links, open or closed. */
const adminLinks = (page: Page) => panelOf(page).locator('a', { hasText: /^Server settings$/ });
const themeButton = (page: Page) => page.locator('.site-header').getByRole('button', { name: 'Theme', exact: true });

/** Whether `locator` is in the page soon, shown or not. */
function attached(locator: Locator): Promise<boolean> {
  return locator
    .first()
    .waitFor({ state: 'attached', timeout: HEADING_TIMEOUT_MS })
    .then(() => true)
    .catch(() => false);
}

/** What the header knows of its reader: the button's text, and the menu's items. */
const reader = async (page: Page) => ({ name: ((await nameButton(page).textContent()) ?? '').trim(), items: await itemsOf(panelOf(page)) });

/** Answers `get_me` in `context` as the server does, with what waits as `waiting` says at each read. */
const countWaiting = (context: BrowserContext, waiting: () => number | undefined) =>
  context.route('**/api/v1/get_me', async (route) => {
    const response = await route.fetch();
    return route.fulfill({ response, json: { ...((await response.json()) as object), waiting: waiting() } });
  });

/** The name button's accessible name with a count. A browser puts the space in where one part of the name's flex row ends. */
const counted = (name: string, count: number): string => `${name} , ${count} waiting on you`;

/** The count marked on the name, with its fill, its ink, and the solid red pair they must be; null with no mark. */
async function countMark(page: Page): Promise<{ text: string; solid: boolean } | null> {
  const mark = nameButton(page).locator('.nav-count');
  if ((await mark.count()) === 0) return null;
  const red = await resolvedColor(mark, 'var(--color-primary)');
  const ink = await resolvedColor(mark, 'var(--color-primary-content)');
  return mark.evaluate(
    (el, [red, ink]) => {
      const s = getComputedStyle(el);
      return { text: (el.textContent ?? '').trim(), solid: s.backgroundColor === red && s.color === ink };
    },
    [red, ink]
  );
}

/** A menu's items in order, its group title included, whether it is open or not. */
const itemsOf = async (panel: Locator) => (await panel.locator('li').allTextContents()).map((t) => t.trim());

/** Signs `context` in as the member and opens Your albums, with what `get_me` answered and whether the header shows it. */
async function visitAsMember(kit: Kit, context: BrowserContext) {
  await kit.signIn(context, 'member');
  const answered = context.waitForEvent('response', { predicate: (r) => r.url().endsWith('/api/v1/get_me'), timeout: 10_000 });
  const { page: theirs } = await kit.visit(context, 'albums');
  const body = (await (await answered).json()) as Record<string, unknown>;
  const memberReady = await appears(theirs.locator('.site-header').getByRole('button', { name: String(body.display_name), exact: true }));
  return { theirs, body, memberReady };
}

/** Each visible link in `scope`, as its label and its path under the base. */
function links(scope: Locator, base: string): Promise<string[][]> {
  return scope
    .locator('a:visible')
    .evaluateAll((all, root) => all.map((a) => [(a.textContent ?? '').trim(), (a as HTMLAnchorElement).href.replace(root, '')]), base);
}

/** The labels `scope` marks as the current page, in order. */
const currentIn = (scope: Locator) => scope.locator('[aria-current="page"]:visible').allTextContents();

/** The red line painted along the foot of a place in the header: its height and color, and the primary it must be. */
async function placeBar(place: Locator): Promise<{ height: string; color: string; primary: string }> {
  const primary = await resolvedColor(place, 'var(--color-primary)');
  const bar = await place.evaluate((el) => {
    const after = getComputedStyle(el, '::after');
    return { height: after.content === 'none' ? '0px' : after.borderBottomWidth, color: after.borderBottomColor };
  });
  return { ...bar, primary };
}

/** The current mark on a menu's item: the fill and ink it has, and daisyUI's for a menu's active item. */
async function itemMark(item: Locator): Promise<{ fill: string; ink: string; wantFill: string; wantInk: string }> {
  const wantFill = await resolvedColor(item, 'var(--color-neutral)');
  const wantInk = await resolvedColor(item, 'var(--color-neutral-content)');
  const mark = await item.evaluate((el) => ({ fill: getComputedStyle(el).backgroundColor, ink: getComputedStyle(el).color }));
  return { ...mark, wantFill, wantInk };
}

const markOK = (m: Awaited<ReturnType<typeof itemMark>>) => m.fill === m.wantFill && m.ink === m.wantInk;
const barOK = (b: Awaited<ReturnType<typeof placeBar>>) => b.height === '5px' && b.color === b.primary;

/** Each control `scope` matches: its height, and its text's line count and distance from the box's top and bottom. */
function lineBoxes(scope: Locator): Promise<{ name: string; height: number; lines: number; above: number; below: number }[]> {
  return scope.evaluateAll((all) =>
    all.map((el) => {
      const box = el.getBoundingClientRect();
      // The label's own text node: a range over the whole control would count its icon as a line.
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT, (n) =>
        (n.textContent ?? '').trim() === '' ? NodeFilter.FILTER_SKIP : NodeFilter.FILTER_ACCEPT
      );
      const label = walker.nextNode();
      const range = document.createRange();
      if (label !== null) range.selectNodeContents(label);
      const text = range.getBoundingClientRect();
      return {
        name: (el.textContent ?? '').trim(),
        height: box.height,
        lines: range.getClientRects().length,
        above: text.top - box.top,
        below: box.bottom - text.bottom
      };
    })
  );
}

/** Whether `panel` lies inside the viewport and the page scrolls sideways nowhere. */
function fits(page: Page, panel: Locator): Promise<boolean> {
  return panel.evaluate((el) => {
    const box = el.getBoundingClientRect();
    return box.left >= 0 && box.right <= window.innerWidth && document.documentElement.scrollWidth <= window.innerWidth;
  });
}

/** Writes the scene as it stands to `<name>.png`, and to `<name>-night.png` in the night palette. */
async function capture(page: Page, name: string): Promise<void> {
  for (const [scheme, suffix] of [['light', ''], ['dark', '-night']] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await captureScene(page, SCENE_DIR, `${name}${suffix}`);
  }
  await page.emulateMedia({ colorScheme: 'light' });
}

/**
 * The header's navigation rows:
 *
 * - `site-header/name-menu`: the name opens a list of links, an admin's
 *   and a member's each in order. It says so with no `role="menu"`, marks
 *   the page it is on, leads to every admin page, and takes the theme
 *   menu's keys. The three places stand beside it, between the mark and
 *   the theme menu in the Tab order, at both widths.
 * - `site-header/name-width`: a 200-byte name with a count of 128 is cut on screen at 320px,
 *   390px, and 960px, with every header target 44px and no sideways scroll, and
 *   the button's accessible name keeps all of it.
 * - `site-header/waiting-count`: with 3 things waiting an admin's name
 *   and "Waiting on you" both show 3, and the name says so to a screen
 *   reader. At 0 the marks go and the link stays. An admin the server
 *   counts nothing for has neither, and nor does a member. The scene
 *   `site-header/waiting` is the header at 3.
 * - `site-header/waiting-stale`: the page reads the count again after its
 *   list, so a count the header read earlier gives way. The menu's link
 *   from an ask's address to the bare page reads the list again, and so
 *   does going back.
 * - `site-header/admin-page-1280`: on an admin page, a setup page
 *   included, the name carries the bar, and the menu marks the page.
 * - `site-header/item-geometry`: every menu item and every place in the
 *   header is 44px and one line at 320px, and a menu taller than its
 *   window scrolls to its last item.
 * - `site-header/failed-read`: with `get_me` failing the button says
 *   Account and the menu holds a member's own items, which still
 *   signs out; an admin already read keeps their name and links through a
 *   later failure.
 * - `site-header/refused-read`: the server's own error on `get_me` keeps
 *   the name and links an earlier read put up, and a 401 drops both.
 * - `site-header/overtaken-read`: an answer that a later read overtook
 *   changes nothing.
 * - `site-header/sign-out-order`: Sign out waits for every `get_me` still
 *   on its way, an overtaken one included, since an answer would set the
 *   session cookie again; a page opened meanwhile sends none; and a header
 *   shown afterwards has forgotten the member.
 * - `site-header/phone-sign-out`: Sign out leaves the menu up when the
 *   server refuses it, and ends the session when it does not.
 * - `site-header/theme-menu`: the theme menu opens on its checked item,
 *   walks by the arrow keys, Home, and End, and closes on Escape and on a
 *   choice with focus back on its button, on tabbing out, and on an
 *   outside click. Its state in the accessibility tree is the browser's.
 *   Every item is 44px, and the panel fits a 320px page.
 */
export async function headerRows(kit: Kit): Promise<void> {
  await nameMenuRow(kit);

  await guardedRow(kit, 'site-header/name-width', async (context) => {
    // Two bytes a letter, so the limit is in bytes. Its first word alone overruns the bar.
    const long = 'é'.repeat(60) + ' ñandú'.repeat(10);
    const bytes = Buffer.byteLength(long);
    await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ display_name: long, admin: true, waiting: 128 })));
    const { page, ready } = await openAs(kit, context, 'member', 'app-passwords', APP_PASSWORDS_TITLE, { width: 320, height: 900 });
    const named = await appears(page.locator('.site-header').getByRole('button', { name: counted(long, 128), exact: true }));
    const problems: string[] = [];
    for (const width of [320, 390, 960]) {
      await page.setViewportSize({ width, height: 900 });
      await afterFrames(page);
      const got = await page.evaluate(() => {
        const label = document.querySelector('#name-menu span');
        const targets = [...document.querySelectorAll('.site-header a, .site-header button')].filter((el) => el.getClientRects().length > 0);
        return {
          sideways: document.documentElement.scrollWidth - window.innerWidth,
          cut: label !== null && label.scrollWidth > label.clientWidth && getComputedStyle(label).textOverflow === 'ellipsis',
          shown: label?.clientWidth ?? 0,
          count: (document.querySelector('#name-menu .nav-count') as HTMLElement | null)?.innerText ?? '',
          targets: targets.map((el) => {
            const box = el.getBoundingClientRect();
            return { width: box.width, height: box.height, inside: box.left >= 0 && box.right <= window.innerWidth };
          })
        };
      });
      if (got.sideways > 0) problems.push(`${width}px scrolls sideways by ${got.sideways}px`);
      if (!got.cut) problems.push(`${width}px does not cut the name`);
      if (got.shown < 24) problems.push(`${width}px shows ${got.shown}px of the name`);
      if (got.count !== '128') problems.push(`${width}px counts ${JSON.stringify(got.count)}`);
      // The mark, the theme button, the name, and the three places.
      if (got.targets.length !== 6) problems.push(`${width}px shows ${got.targets.length} targets`);
      // A hundredth's allowance for a laid-out 44px that a flex row rounds.
      if (!got.targets.every((t) => t.width >= 43.99 && t.height >= 43.99 && t.inside)) problems.push(`${width}px targets ${JSON.stringify(got.targets)}`);
      await capture(page, `header-long-name-${width}`);
    }
    return {
      fixture: ready && bytes === NAME_MAX_BYTES,
      property: named && problems.length === 0,
      detail: `a ${bytes}-byte name, whole in the accessible name ${named}; ${problems.length === 0 ? 'cut, 44px, and no sideways scroll at 320px, 390px, and 960px' : problems.join('; ')}`
    };
  });

  await guardedRow(kit, 'site-header/waiting-count', async (context) => {
    let waiting: number | undefined = 3;
    await countWaiting(context, () => waiting);
    const { page, ready } = await openAs(kit, context, 'admin', 'waiting', WAITING.title, DESKTOP);
    const adminRead = await attached(adminLinks(page));
    const says = (name: string) => appears(page.locator('.site-header').getByRole('button', { name, exact: true }));
    const state = async (name: string) => ({ says: await says(name), mark: await countMark(page), items: await itemsOf(panelOf(page)) });

    const three = await state(counted(kit.adminName, 3));
    for (const size of [DESKTOP, PHONE]) {
      await page.setViewportSize(size);
      await afterFrames(page);
      await capture(page, `waiting-${size.width}`);
      await openNameMenu(page);
      await capture(page, `waiting-menu-${size.width}`);
      await page.keyboard.press('Escape');
    }
    const again = async (count: number | undefined) => {
      waiting = count;
      await page.reload({ waitUntil: 'load' });
      await attached(adminLinks(page));
      return state(kit.adminName);
    };
    const none = await again(0);
    const absent = await again(undefined);

    const other = await kit.browser.newContext();
    try {
      const { theirs, body, memberReady } = await visitAsMember(kit, other);
      const member = { mark: await countMark(theirs), items: await itemsOf(panelOf(theirs)) };
      return {
        fixture: ready && adminRead && memberReady && body.admin === false,
        property:
          same(three, { says: true, mark: { text: '3', solid: true }, items: adminItems('3') }) &&
          same(none, { says: true, mark: null, items: ADMIN_ITEMS }) &&
          same(absent, { says: true, mark: null, items: UNCOUNTED_ITEMS }) &&
          same(member, { mark: null, items: MEMBER_ITEMS }),
        detail: `at 3 ${JSON.stringify(three)}; at 0 ${JSON.stringify(none)}; absent ${JSON.stringify(absent)}; a member ${JSON.stringify(member)}`
      };
    } finally {
      await other.close();
    }
  });

  await guardedRow(kit, 'site-header/waiting-stale', async (context) => {
    const ask = '0190a000000070008000000000000003';
    let listed = false;
    const reads: unknown[] = [];
    const list = held();
    await countWaiting(context, () => (listed ? 1 : 3));
    await context.route('**/api/v1/list_waiting', async (route) => {
      reads.push(route.request().postDataJSON());
      await list.until;
      const response = await route.fetch();
      listed = true;
      return route.fulfill({ response });
    });
    await kit.signIn(context, 'admin');
    // The page's heading waits for its list, which this row holds.
    const { page } = await kit.visit(context, `waiting?open=${ask}`);
    const marked = (text: string) => appears(nameButton(page).locator('.nav-count').filter({ hasText: new RegExp(`^${text}$`) }));
    const early = await marked('3');
    list.release();
    const ready = await showsHeading(page, WAITING.title);
    const late = await marked('1');

    const readAgain = async (go: () => Promise<unknown>) => {
      const answered = page.waitForResponse((r) => r.url().endsWith('/api/v1/list_waiting'), { timeout: 5_000 }).catch(() => null);
      await go();
      return (await answered) !== null;
    };
    const panel = await openNameMenu(page);
    const bare = await readAgain(() => panel.getByRole('link', { name: 'Waiting on you 1', exact: true }).click());
    const atBare = new URL(page.url()).search === '';
    const back = await readAgain(() => page.goBack());
    return {
      fixture: ready && early,
      property: late && bare && atBare && back && same(reads, [{ submission_id: ask }, {}, { submission_id: ask }]),
      detail: `the mark read 3 before the list ${early}, and 1 after it ${late}; read again on the bare page ${bare}, and on going back ${back}; sent ${JSON.stringify(reads)}`
    };
  });

  await guardedRow(kit, 'site-header/admin-page-1280', async (context) => {
    const { page, ready } = await openAs(kit, context, 'admin', 'members', TITLES.members, DESKTOP);
    const adminRead = await attached(adminLinks(page));
    const nameMark = await nameButton(page).getAttribute('aria-current');
    const bar = await placeBar(nameButton(page));
    await openNameMenu(page);
    const current = await currentIn(page.locator('.site-header'));
    const mark = await itemMark(panelOf(page).locator('[aria-current="page"]'));
    await capture(page, 'header-admin-page-1280');
    // A setup page is an admin page the menu does not list.
    const setup = await kit.visit(context, 'set-up?service=discogs');
    const setupRead = await attached(adminLinks(setup.page));
    const setupMark = setupRead ? await nameButton(setup.page).getAttribute('aria-current') : null;
    // A page in the places is none of the menu's.
    const albums = await kit.visit(context, 'albums');
    const albumsRead = await attached(adminLinks(albums.page));
    const albumsMark = await nameButton(albums.page).getAttribute('aria-current');
    return {
      fixture: ready && adminRead && setupRead && albumsRead,
      property: nameMark === 'true' && barOK(bar) && same(current, ['Members']) && markOK(mark) && setupMark === 'true' && albumsMark === null,
      detail: `the name's aria-current ${nameMark}, bar ${JSON.stringify(bar)}; current ${JSON.stringify(current)}; mark ${JSON.stringify(mark)}; on a setup page ${setupMark}, on Your albums ${albumsMark}`
    };
  });

  await guardedRow(kit, 'site-header/item-geometry', async (context) => {
    const { page, ready } = await openAs(kit, context, 'admin', 'app-passwords', APP_PASSWORDS_TITLE, { width: 320, height: 900 });
    const adminRead = await attached(adminLinks(page));
    const panel = await openNameMenu(page);
    const items = await lineBoxes(panel.locator('li > :is(a, button)'));
    const places = await lineBoxes(page.locator('.place-bar .nav-place'));
    const panelFits = await fits(page, panel);
    // A phone on its side.
    await page.setViewportSize({ width: 640, height: 320 });
    await afterFrames(page);
    await page.keyboard.press('End');
    const short = await panel.evaluate((el) => {
      const last = el.querySelector('li:last-child button')?.getBoundingClientRect();
      const box = el.getBoundingClientRect();
      return { scrolls: el.scrollHeight > el.clientHeight, panel: box.bottom <= window.innerHeight && box.top >= 0, last: last !== undefined && last.bottom <= box.bottom && last.top >= box.top };
    });
    const oneLine = (b: { height: number; lines: number }) => Math.abs(b.height - 44) < 0.5 && b.lines === 1;
    return {
      fixture: ready && adminRead && items.length === 9 && places.length === 3,
      property: items.every((b) => oneLine(b) && Math.abs(b.above - b.below) <= 2) && places.every(oneLine) && panelFits && same(short, { scrolls: true, panel: true, last: true }),
      detail: `320px: items ${JSON.stringify(items)}, places ${JSON.stringify(places)}, fits ${panelFits}; in a 320px-high window ${JSON.stringify(short)}`
    };
  });

  await guardedRow(kit, 'site-header/failed-read', async (context) => {
    // An answer out of shape, which the client reads as a failure and Chromium logs no error for.
    let failed = 0;
    const failReads = () =>
      context.route('**/api/v1/get_me', (route) => {
        failed += 1;
        return route.fulfill({ status: 200, contentType: 'application/json', body: '{}' });
      });
    await failReads();
    const { page, ready } = await openAs(kit, context, 'admin', 'app-passwords', APP_PASSWORDS_TITLE, DESKTOP);
    const first = failed;
    const unread = await reader(page);
    await context.unroute('**/api/v1/get_me');
    await page.reload({ waitUntil: 'load' });
    const adminRead = await attached(adminLinks(page));
    await failReads();
    await page.locator('.site-header').getByRole('link', { name: 'Add music', exact: true }).click();
    const moved = await showsHeading(page, UPLOAD_TITLE);
    await page.waitForTimeout(250);
    const kept = await reader(page);
    await page.reload({ waitUntil: 'load' });
    await showsHeading(page, UPLOAD_TITLE);
    const panel = await openNameMenu(page);
    const signOut = panel.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true });
    const offered = await signOut.isVisible();
    if (offered) await signOut.click();
    const landed = offered && (await showsHeading(page, kit.siteName));
    const held = (await context.cookies()).some((c) => c.name === SESSION_COOKIE);
    return {
      fixture: ready && first > 0 && adminRead && moved && failed > first,
      property: same(unread, { name: UNREAD_NAME, items: MEMBER_ITEMS }) && same(kept, { name: kit.adminName, items: ADMIN_ITEMS }) && landed && !held,
      detail: `failed reads ${first} then ${failed - first}; unread ${JSON.stringify(unread)}; after a later failure ${JSON.stringify(kept)}; signed out while unread ${landed}, session cookie held ${held}`
    };
  });

  await guardedRow(kit, 'site-header/refused-read', async (context) => {
    await kit.signIn(context, 'admin');
    // Untracked, since Chromium logs the refusals this row makes as console errors.
    const page = await context.newPage();
    await page.setViewportSize(DESKTOP);
    await page.goto(new URL('app-passwords', kit.base).href);
    const adminRead = await attached(adminLinks(page));
    let refusal = { status: 503, code: 'unavailable' };
    await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ error: { code: refusal.code } }, refusal.status)));
    const go = async (label: string, title: string) => {
      const answered = page.waitForResponse((r) => r.url().endsWith('/api/v1/get_me'));
      await page.locator('.site-header').getByRole('link', { name: label, exact: true }).click();
      const moved = await showsHeading(page, title);
      return moved && (await answered).status() === refusal.status;
    };
    const busy = await go('Add music', UPLOAD_TITLE);
    await page.waitForTimeout(250);
    const kept = await reader(page);
    refusal = { status: 401, code: 'unauthenticated' };
    const refused = await go('Playlists', MEMBER_STATE.pl_title);
    // A link that stays fails the read of the header below.
    await adminLinks(page).waitFor({ state: 'detached', timeout: 2_000 }).catch(() => undefined);
    const dropped = await reader(page);
    return {
      fixture: adminRead && busy && refused,
      property: same(kept, { name: kit.adminName, items: ADMIN_ITEMS }) && same(dropped, { name: UNREAD_NAME, items: MEMBER_ITEMS }),
      detail: `admin read ${adminRead}; answered 503 ${busy}, then ${JSON.stringify(kept)}; answered 401 ${refused}, then ${JSON.stringify(dropped)}`
    };
  });

  await guardedRow(kit, 'site-header/overtaken-read', async (context) => {
    let reads = 0;
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    // The first read's answer, which calls the member an admin, waits until the second has landed.
    await context.route('**/api/v1/get_me', async (route) => {
      reads += 1;
      if (reads > 1) return route.continue();
      await held;
      return route.fulfill(json({ display_name: 'Late', admin: true }));
    });
    const { page, ready } = await openAs(kit, context, 'member', 'app-passwords', APP_PASSWORDS_TITLE, DESKTOP);
    const second = page.waitForResponse((r) => r.url().endsWith('/api/v1/get_me'));
    await page.locator('.site-header').getByRole('link', { name: 'Add music', exact: true }).click();
    const moved = await showsHeading(page, UPLOAD_TITLE);
    const { display_name: name } = (await (await second).json()) as Record<string, unknown>;
    const late = page.waitForResponse((r) => r.url().endsWith('/api/v1/get_me'));
    release();
    const lateAdmin = ((await (await late).json()) as Record<string, unknown>).admin;
    await page.waitForTimeout(250);
    const shown = await reader(page);
    return { fixture: ready && moved && reads === 2 && lateAdmin === true, property: same(shown, { name, items: MEMBER_ITEMS }), detail: `reads ${reads}; late answer admin ${String(lateAdmin)}; the header shows ${JSON.stringify(shown)}` };
  });

  await guardedRow(kit, 'site-header/sign-out-order', async (context) => {
    await kit.signIn(context, 'admin');
    // Untracked, since the page left behind meets a 401 once its session has ended.
    const page = await context.newPage();
    await page.setViewportSize(DESKTOP);
    await page.goto(new URL('app-passwords', kit.base).href);
    const adminRead = await attached(adminLinks(page));
    let reads = 0;
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    // From here the first read waits on `release`, the second is answered, and the third never is.
    await context.route('**/api/v1/get_me', async (route) => {
      reads += 1;
      if (reads > 2) return;
      if (reads === 1) await held;
      return route.continue();
    });
    let signOuts = 0;
    page.on('request', (r) => {
      if (r.url().endsWith('/sign-out')) signOuts += 1;
    });
    const go = async (label: string, title: string) => {
      await page.locator('.site-header').getByRole('link', { name: label, exact: true }).click();
      return showsHeading(page, title);
    };
    let moved = await go('Add music', UPLOAD_TITLE);
    const second = page.waitForResponse((r) => r.url().endsWith('/api/v1/get_me'));
    moved = (await go('Playlists', MEMBER_STATE.pl_title)) && moved;
    await second;
    await (await openNameMenu(page)).getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }).click();
    moved = (await go('Add music', UPLOAD_TITLE)) && moved;
    await page.waitForTimeout(300);
    const early = signOuts;
    const meanwhile = reads - 2;
    release();
    const landed = await showsHeading(page, kit.siteName);
    const cookieHeld = (await context.cookies()).some((c) => c.name === SESSION_COOKIE);
    await page.goBack();
    const back = await appears(nameButton(page));
    const after = await reader(page);
    return {
      fixture: adminRead && moved && back && reads - meanwhile === 3,
      property: early === 0 && meanwhile === 0 && signOuts === 1 && landed && !cookieHeld && same(after, { name: UNREAD_NAME, items: MEMBER_ITEMS }),
      detail: `reads ${reads}, ${meanwhile} of them during the sign-out; sign-outs sent before the first read settled ${early}, after ${signOuts}; landed ${landed}; session cookie held ${cookieHeld}; the page left behind shows ${JSON.stringify(after)}`
    };
  });

  await guardedRow(kit, 'site-header/phone-sign-out', async (context) => {
    const { page, ready } = await openAs(kit, context, 'member', 'app-passwords', APP_PASSWORDS_TITLE, PHONE);
    const panel = await openNameMenu(page);
    // A 200 that does not say `signed_out`, which the client reads as a failed sign-out and Chromium logs no error for.
    await context.route('**/sign-out', (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '{}' }));
    await panel.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }).click();
    const said = await page
      .waitForFunction((w) => document.getElementById('announce-assertive')?.textContent === w, AUTH_OUTCOMES.failed, { timeout: 5_000 })
      .then(() => true)
      .catch(() => false);
    const stillUp = await panel.isVisible();
    await context.unroute('**/sign-out');
    await panel.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }).click();
    const landed = await showsHeading(page, kit.siteName);
    const path = new URL(page.url()).pathname;
    const held = (await context.cookies()).some((c) => c.name === SESSION_COOKIE);
    return { fixture: ready, property: said && stillUp && landed && path.endsWith('/login') && !held, detail: `refused: announced ${said}, menu up ${stillUp}; landed ${landed} on ${path}; session cookie held ${held}` };
  });

  await themeMenuRow(kit);
}

/** What a row reads of one header menu, by its button's `id` and accessible `name`, and the list its failures collect in. */
async function menuProbe(kit: Kit, context: BrowserContext, page: Page, id: string, name: string) {
  const panel = page.locator(`#${id}-panel`);
  // Playwright reads an accessibility tree from Chromium alone.
  const cdp = kit.browser.browserType().name() === 'chromium' ? await context.newCDPSession(page) : null;
  const expanded = async () => {
    if (cdp === null) return panel.evaluate((el) => el.matches(':popover-open'));
    const { nodes } = await cdp.send('Accessibility.getFullAXTree');
    const node = nodes.find((n) => n.role?.value === 'button' && n.name?.value === name);
    return node?.properties?.find((p) => p.name === 'expanded')?.value.value ?? null;
  };
  const focused = () => page.evaluate(() => document.activeElement?.id || (document.activeElement?.textContent ?? '').trim());
  // A press that closes the panel fires its events a task later, so each read waits for the state it wants.
  const settles = async (open: boolean) => {
    const done = await page
      .waitForFunction(([panelId, wanted]) => document.getElementById(String(panelId))?.matches(':popover-open') === wanted, [`${id}-panel`, open], { timeout: 2_000 })
      .then(() => true)
      .catch(() => false);
    await afterFrames(page);
    await animationsEnd(panel);
    return done;
  };
  const problems: string[] = [];
  const want = (what: string, got: unknown, wanted: unknown) => {
    if (!same(got, wanted)) problems.push(`${what}: ${JSON.stringify(got)} (want ${JSON.stringify(wanted)})`);
  };
  return { expanded, focused, settles, want, problems };
}

/** The focus ring on the item of `panel` that has one. */
/**
 * A menu item's underline and whether it carries a fill, once its
 * transitions end.
 */
const itemAnswer = async (item: Locator): Promise<{ line: string; tinted: boolean }> => {
  await animationsEnd(item);
  return item.evaluate((el) => {
    const s = getComputedStyle(el);
    const probe = document.createElement('canvas').getContext('2d');
    if (probe) {
      probe.fillStyle = s.backgroundColor;
      probe.fillRect(0, 0, 1, 1);
    }
    return { line: s.textDecorationLine, tinted: (probe?.getImageData(0, 0, 1, 1).data[3] ?? 0) > 0 };
  });
};

const ringIn = (panel: Locator): Promise<string> =>
  panel.evaluate((el) => {
    const item = el.querySelector(':focus-visible');
    if (item === null) return 'no item has focus';
    const s = getComputedStyle(item);
    return `${s.outlineStyle} ${s.outlineWidth} ${s.outlineOffset} ${s.outlineColor}`;
  });

/** `site-header/name-menu` alone, which also runs in Firefox and WebKit. */
export async function nameMenuRow(kit: Kit): Promise<void> {
  await guardedRow(kit, 'site-header/name-menu', async (context) => {
    await countWaiting(context, () => 128);
    const { page, ready } = await openAs(kit, context, 'admin', 'app-passwords', APP_PASSWORDS_TITLE, DESKTOP);
    const button = nameButton(page);
    const panel = panelOf(page);
    const adminRead = await attached(adminLinks(page));
    const { expanded, focused, settles, want, problems } = await menuProbe(kit, context, page, 'name-menu', counted(kit.adminName, 128));

    want('labels a page or control repeats', REPEATED.filter(([label, shown]) => label !== shown), []);
    want('places', await links(page.getByRole('navigation', { name: MEMBER_STATE.nav_label, exact: true }), kit.base), PLACES);
    want('bar order', await page.locator('.site-header .navbar :is(a, button):visible').evaluateAll((all) => all.map((el) => el.id || (el.textContent ?? '').trim())), ['dubplate', ...PLACES.map(([label]) => label), 'theme-menu', 'name-menu']);
    want('the items', await itemsOf(panel), adminItems('128'));
    want('the mark', await countMark(page), { text: '128', solid: true });
    want('the button aria-current', await button.getAttribute('aria-current'), 'true');
    want('a menu role', await page.locator('.site-header nav [role^="menu"], #name-menu[aria-haspopup]').count(), 0);
    want('the panel role', await panel.getAttribute('role'), 'list');
    want('expanded at first', await expanded(), false);
    const caret = () => button.locator('svg').evaluateAll((all) => all.map((el) => el.getClientRects().length > 0));
    want('caret when closed', await caret(), [true, false]);

    await button.focus();
    await page.keyboard.press('Enter');
    want('Enter opens', await settles(true), true);
    want('expanded when open', await expanded(), true);
    want('caret when open', await caret(), [false, true]);
    want('aria-expanded attribute when open', await button.getAttribute('aria-expanded'), null);
    want('links', await links(panel, kit.base), [['Waiting on you 128', 'waiting'], ...MEMBER_LINKS, ...ADMIN_LINKS]);
    want('current', await currentIn(page.locator('.site-header')), ['App passwords']);
    const mark = await itemMark(panel.locator('[aria-current="page"]'));
    want('current item in daisyUI colors', markOK(mark) ? 'yes' : mark, 'yes');
    const frame = await printedFrame(panel);
    want('printed frame', frame.ok ? 'yes' : frame.detail, 'yes');
    const edges = await panel.evaluate((el) => (document.querySelector('.site-header .navbar')?.getBoundingClientRect().right ?? NaN) - el.getBoundingClientRect().right);
    const gutter = await page.locator('.site-header .navbar').evaluate((el) => parseFloat(getComputedStyle(el).paddingInlineEnd));
    want('ends on the content edge', Math.abs(edges - gutter) < 1 ? 'yes' : `${edges}px in, gutter ${gutter}px`, 'yes');
    want('focus on opening', await focused(), 'App passwords');
    const steps: [string, string][] = [
      ['ArrowDown', 'Report a problem'],
      ['ArrowDown', 'Members'],
      ['ArrowDown', 'Server settings'],
      ['ArrowUp', 'Members'],
      ['Home', 'Waiting on you 128'],
      ['ArrowUp', 'Sign out'],
      ['ArrowDown', 'Waiting on you 128'],
      ['ArrowDown', 'App passwords'],
      ['End', 'Sign out']
    ];
    for (const [key, item] of steps) {
      await page.keyboard.press(key);
      want(`${key} moves to`, await focused(), item);
    }
    want('ring', await ringIn(panel), `solid 2px 2px ${await resolvedColor(panel, 'var(--ink-primary)')}`);

    // At rest, then each way an item answers. Sign out is a button, so it tints alone.
    const members = panel.getByRole('link', { name: TITLES.members, exact: true });
    const signOut = panel.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true });
    await page.mouse.move(3, 3);
    want('a link at rest', await itemAnswer(members), { line: 'none', tinted: false });
    want('Sign out focused', await itemAnswer(signOut), { line: 'none', tinted: true });
    await page.keyboard.press('Home');
    for (let i = 0; i < 3; i++) await page.keyboard.press('ArrowDown');
    want('a link focused', await itemAnswer(members), { line: 'underline', tinted: true });
    await page.keyboard.press('Home');
    await members.hover();
    want('a link hovered', await itemAnswer(members), { line: 'underline', tinted: true });
    await signOut.hover();
    want('Sign out hovered', await itemAnswer(signOut), { line: 'none', tinted: true });
    await page.mouse.move(3, 3);

    await page.keyboard.press('Escape');
    want('Escape closes', await settles(false), true);
    want('focus after Escape', await focused(), 'name-menu');
    want('expanded after Escape', await expanded(), false);

    await page.keyboard.press('Enter');
    want('opens again', await settles(true), true);
    await page.keyboard.press('End');
    await page.keyboard.press('Tab');
    want('tabbing out closes', await settles(false), true);
    want('tabbing out leaves the menu', [...adminItems('128'), 'name-menu'].includes(await focused()), false);

    await button.click();
    want('a click opens', await settles(true), true);
    await page.getByRole('heading', { level: 1 }).click({ position: { x: 3, y: 3 } });
    want('an outside click closes', await settles(false), true);

    await button.click();
    want('opens before a link to its page', await settles(true), true);
    await panel.getByRole('link', { name: 'App passwords', exact: true }).click();
    want('a link to its page closes', await settles(false), true);

    await button.click();
    await settles(true);
    await page.setViewportSize(WIDE);
    await afterFrames(page);
    await capture(page, 'header-name-menu-1440');
    await page.setViewportSize(PHONE);
    await afterFrames(page);
    want('fits 390px', await fits(page, panel), true);
    want('places at 390px', await links(page.getByRole('navigation', { name: MEMBER_STATE.nav_label, exact: true }), kit.base), PLACES);
    await capture(page, 'header-name-menu-390');
    await page.keyboard.press('Escape');
    await settles(false);

    // A place the bar marks, with the name menu closed and then open.
    const { page: albums } = await kit.visit(context, 'albums');
    await attached(adminLinks(albums));
    for (const size of [PHONE, WIDE]) {
      await albums.setViewportSize(size);
      await afterFrames(albums);
      await capture(albums, `header-albums-${size.width}`);
      await openNameMenu(albums);
      await capture(albums, `header-albums-name-menu-${size.width}`);
      await albums.keyboard.press('Escape');
    }
    await albums.close();

    const reached: string[] = [];
    for (const [label, path, title] of ADMIN_PLACES) {
      await (await openNameMenu(page)).getByRole('link', { name: label, exact: true }).click();
      if ((await showsHeading(page, title)) && page.url() === new URL(path, kit.base).href && label === title) reached.push(label);
      // The new page's header is a new one, its menu closed.
      if (await panel.isVisible()) reached.push(`${label}: the menu stayed open`);
    }
    want('reached', reached, ADMIN_PLACES.map((p) => p[0]));

    const other = await kit.browser.newContext();
    try {
      const { theirs, body, memberReady } = await visitAsMember(kit, other);
      want('the member is read', [memberReady, body.admin], [true, false]);
      want("a member's menu", await reader(theirs), { name: String(body.display_name), items: MEMBER_ITEMS });
      const theirPanel = await openNameMenu(theirs);
      want("a member's links", await links(theirPanel, kit.base), MEMBER_LINKS);
      want("a member's current page", await currentIn(theirs.locator('.site-header')), ['Your albums']);
      const bar = await placeBar(theirs.locator('.place-bar [aria-current="page"]'));
      want("the current place's bar", barOK(bar) ? 'yes' : bar, 'yes');
    } finally {
      await other.close();
    }
    return {
      fixture: ready && adminRead,
      property: problems.length === 0,
      detail: problems.length === 0 ? `an admin's items ${JSON.stringify(adminItems('128'))}, a member's ${JSON.stringify(MEMBER_ITEMS)}; opened, walked, and closed each way` : problems.join('; ')
    };
  });
}

/** `site-header/theme-menu` alone, which also runs in Firefox and WebKit. */
export async function themeMenuRow(kit: Kit): Promise<void> {
  await guardedRow(kit, 'site-header/theme-menu', async (context) => {
    const { page, ready } = await openAs(kit, context, 'member', 'app-passwords', APP_PASSWORDS_TITLE, DESKTOP);
    const button = themeButton(page);
    const panel = page.locator('#theme-menu-panel');
    const { expanded, focused, settles, want, problems } = await menuProbe(kit, context, page, 'theme-menu', 'Theme');
    const marks = () => panel.locator('button:has(svg)').evaluateAll((all) => all.map((el) => (el.textContent ?? '').trim()));

    const roles = await panel.evaluate((el) => [el.getAttribute('role'), ...[...el.querySelectorAll('button')].map((b) => b.getAttribute('role'))]);
    want('roles', roles, ['menu', 'menuitemradio', 'menuitemradio', 'menuitemradio']);
    want('button haspopup', await button.getAttribute('aria-haspopup'), 'menu');
    want('expanded at first', await expanded(), false);
    await button.focus();
    await page.keyboard.press('Enter');
    want('Enter opens', await settles(true), true);
    want('expanded when open', await expanded(), true);
    want('aria-expanded attribute when open', await button.getAttribute('aria-expanded'), null);
    want('check marks', await marks(), ['Match device']);
    want('items', await itemsOf(panel), ['Light', 'Dark', 'Match device']);
    want('focus on opening', await focused(), 'Match device');
    const steps: [string, string][] = [
      ['ArrowDown', 'Light'],
      ['ArrowDown', 'Dark'],
      ['ArrowUp', 'Light'],
      ['ArrowUp', 'Match device'],
      ['Home', 'Light'],
      ['End', 'Match device']
    ];
    for (const [key, item] of steps) {
      await page.keyboard.press(key);
      want(`${key} moves to`, await focused(), item);
    }
    want('ring', await ringIn(panel), `solid 2px 2px ${await resolvedColor(panel, 'var(--ink-primary)')}`);

    await page.keyboard.press('Escape');
    want('Escape closes', await settles(false), true);
    want('focus after Escape', await focused(), 'theme-menu');
    want('expanded after Escape', await expanded(), false);

    await page.keyboard.press('Enter');
    want('opens again', await settles(true), true);
    await page.keyboard.press('Tab');
    want('Tab closes', await settles(false), true);
    want('Tab leaves the button', (await focused()) !== 'theme-menu', true);
    want('expanded after Tab', await expanded(), false);

    await button.focus();
    await page.keyboard.press('Enter');
    want('opens before Shift+Tab', await settles(true), true);
    await page.keyboard.press('Shift+Tab');
    want('Shift+Tab closes', await settles(false), true);
    want('Shift+Tab leaves the menu', ['Light', 'Dark', 'Match device', 'theme-menu'].includes(await focused()), false);

    await button.click();
    want('a click opens', await settles(true), true);
    want('focus after a click', await focused(), 'Match device');
    await page.getByRole('heading', { level: 1 }).click({ position: { x: 3, y: 3 } });
    want('an outside click closes', await settles(false), true);

    await button.click();
    want('opens before focus moves', await settles(true), true);
    await page.locator('.site-header a').first().focus();
    want('focus moving elsewhere closes', await settles(false), true);

    // Safari on a Mac gives a pressed button no focus.
    await button.evaluate((el) => el.addEventListener('mousedown', (event) => event.preventDefault(), { once: true }));
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
    await button.click();
    want('opens by a press that gives no focus', await settles(true), true);
    await page.keyboard.press('Escape');
    want('Escape closes after that press', await settles(false), true);
    want('focus after that Escape', await focused(), 'theme-menu');

    await button.click();
    await settles(true);
    await panel.click({ position: { x: 3, y: 3 } });
    await page.keyboard.press('ArrowDown');
    want('ArrowDown after a press on the padding', await focused(), 'Light');
    await panel.click({ position: { x: 3, y: 3 } });
    await page.keyboard.press('Escape');
    want('Escape closes after a press on the padding', await settles(false), true);
    want('focus after a press on the padding', await focused(), 'theme-menu');

    await button.click();
    await settles(true);
    await button.click();
    want('a second click on the button closes', await settles(false), true);

    await button.click();
    await settles(true);
    await page.setViewportSize(WIDE);
    await afterFrames(page);
    await capture(page, 'header-theme-menu-1440');
    await page.setViewportSize({ width: 320, height: 900 });
    const heights = await panel.locator('li > button').evaluateAll((all) => all.map((el) => el.getBoundingClientRect().height >= 44));
    want('items 44px', heights, [true, true, true]);
    want('fits 320px', await fits(page, panel), true);
    await page.setViewportSize(PHONE);
    await capture(page, 'header-theme-menu-390');
    await panel.getByRole('menuitemradio', { name: 'Dark', exact: true }).click();
    want('a choice closes', await settles(false), true);
    want('focus after a choice', await focused(), 'theme-menu');
    want('expanded after a choice', await expanded(), false);
    want('aria-expanded attribute', await button.getAttribute('aria-expanded'), null);
    await button.click();
    await settles(true);
    want('focus on the new choice', await focused(), 'Dark');
    want('check marks after a choice', await marks(), ['Dark']);
    return { fixture: ready, property: problems.length === 0, detail: problems.length === 0 ? 'opened, walked, and closed each way' : problems.join('; ') };
  });
}
