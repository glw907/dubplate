/**
 * The signed-in header's navigation rows: the member mockup's three
 * header scenes, how its three menus behave, and who sees the admin pages.
 * Each signs in through a freshly minted link and reads `get_me` from the
 * real server, except where a row answers that one call itself to stand
 * up a failed, refused, or late read. The scene rows write a screenshot
 * each, in both palettes, under `rendered-captures/site-header/`, named
 * for the mockup's captures.
 */
import type { Locator, Page } from 'playwright';
import { AUTH_OUTCOMES, SIGN_OUT_CONTROL, TITLES } from '../../src/lib/copy/deck.ts';
import { COVERS_TITLE } from '../../src/lib/copy/covers.ts';
import { MEMBER_STATE } from '../../src/lib/copy/memberstate.ts';
import { APP_PASSWORDS_TITLE, LISTENING_VOLUME_TITLE, MEMBERS_APP_PASSWORDS_TITLE } from '../../src/lib/copy/playback.ts';
import { UPLOAD_TITLE } from '../../src/lib/copy/upload.ts';
import { SESSION_COOKIE, afterFrames, appears, captureScene, guardedRow, openAs, printedFrame, resolvedColor, same, showsHeading, type Kit } from './rows.ts';

const SCENE_DIR = 'rendered-captures/site-header';

/** The mockup's desktop scene width, and the height both of its scene widths were captured at. */
const DESKTOP = { width: 1280, height: 900 };
const PHONE = { width: 390, height: 900 };

/** Each header label whose words a page or a control holds elsewhere, with that string. */
const REPEATED = [
  [MEMBER_STATE.nav_add, UPLOAD_TITLE],
  [MEMBER_STATE.nav_apps, APP_PASSWORDS_TITLE],
  [MEMBER_STATE.nav_sign_out, SIGN_OUT_CONTROL]
];

/** The member's four destinations in order: label, and path under the base. */
const PLACES = [
  ['Add music', 'upload'],
  ['Your albums', 'albums'],
  ['Playlists', 'playlists'],
  ['App passwords', 'app-passwords']
];

/** The admin's five in order: label, path under the base, and the title the page shows. */
const ADMIN_PLACES = [
  ['Members', 'members', TITLES.members],
  ['Server settings', 'server-settings', TITLES.serverSettings],
  ['Covers and photos', 'covers-and-photos', COVERS_TITLE],
  ['Listening volume', 'listening-volume', LISTENING_VOLUME_TITLE],
  ['Members’ app passwords', 'app-passwords/admin', MEMBERS_APP_PASSWORDS_TITLE]
];

const menuButton = (page: Page) => page.locator('.site-header').getByRole('button', { name: MEMBER_STATE.nav_menu, exact: true });
const adminButton = (page: Page) => page.locator('.site-header').getByRole('button', { name: MEMBER_STATE.nav_admin, exact: true });
const panelOf = (page: Page) => page.locator('.site-header ul.menu-panel');
const themeButton = (page: Page) => page.locator('.site-header').getByRole('button', { name: 'Theme', exact: true });

/** Opens a menu by its `button` and waits out the panel's entrance, which would otherwise scale what a row measures. */
async function openMenu(page: Page, button: Locator): Promise<Locator> {
  await button.click();
  const panel = panelOf(page);
  await panel.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)));
  return panel;
}

/** Whether `locator` leaves the page soon after a step that removes it. */
function gone(locator: Locator): Promise<boolean> {
  return locator
    .waitFor({ state: 'detached', timeout: 2_000 })
    .then(() => true)
    .catch(() => false);
}

/** A menu's items in order, its group title included. */
const itemsOf = async (panel: Locator) => (await panel.locator('li').allTextContents()).map((t) => t.trim());

/** Each visible link in `scope`, as its label and its path under the base. */
function links(scope: Locator, base: string): Promise<string[][]> {
  return scope
    .locator('a:visible')
    .evaluateAll((all, root) => all.map((a) => [(a.textContent ?? '').trim(), (a as HTMLAnchorElement).href.replace(root, '')]), base);
}

/** The labels `scope` marks as the current page, in order. */
const currentIn = (scope: Locator) => scope.locator('[aria-current="page"]:visible').allTextContents();

/** The current mark painted under a place in the header's second row: its height and color, and the primary it must be. */
async function placeBar(place: Locator): Promise<{ height: string; color: string; primary: string }> {
  const primary = await resolvedColor(place, 'var(--color-primary)');
  const bar = await place.evaluate((el) => {
    const after = getComputedStyle(el, '::after');
    return { height: after.content === 'none' ? '0px' : after.borderBottomWidth, color: after.borderBottomColor };
  });
  return { ...bar, primary };
}

/** The current mark on a menu's item: the bar at its start, its ink, and whether a tint fills it. */
async function itemMark(item: Locator): Promise<{ bar: string; barColor: string; primary: string; ink: string; content: string; tinted: boolean }> {
  const primary = await resolvedColor(item, 'var(--color-primary)');
  const content = await resolvedColor(item, 'var(--color-base-content)');
  const mark = await item.evaluate((el) => {
    const s = getComputedStyle(el);
    return {
      bar: s.borderInlineStartWidth,
      barColor: s.borderInlineStartColor,
      ink: s.color,
      tinted: s.backgroundColor !== 'rgba(0, 0, 0, 0)' && s.backgroundImage === 'none'
    };
  });
  return { ...mark, primary, content };
}

const markOK = (m: Awaited<ReturnType<typeof itemMark>>) => m.bar === '4px' && m.barColor === m.primary && m.ink === m.content && m.tinted;
const barOK = (b: Awaited<ReturnType<typeof placeBar>>) => b.height === '4px' && b.color === b.primary;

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
  // Another engine's pictures sit apart, so they never replace Chromium's.
  const engine = page.context().browser()?.browserType().name() ?? 'chromium';
  const dir = engine === 'chromium' ? SCENE_DIR : `${SCENE_DIR}/${engine}`;
  for (const [scheme, suffix] of [['light', ''], ['dark', '-night']] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await captureScene(page, dir, `${name}${suffix}`);
  }
  await page.emulateMedia({ colorScheme: 'light' });
}

/**
 * The header's navigation rows:
 *
 * - `site-header/menu-390`: an admin's phone Menu lists the four member
 *   pages, the five admin pages under Admin, and Sign out, marks the
 *   current page, and leads to every admin page.
 * - `site-header/admin-menu-1280`: the second row lists the four pages
 *   with the current one on its bar, and Admin opens the five, its panel
 *   ending on the content's edge.
 * - `site-header/admin-page-1280`: on an admin page the Admin button
 *   carries the bar and the menu marks the page.
 * - `site-header/disclosure`: Admin sets `aria-expanded`, closes on
 *   Escape with focus back on it and on an outside click, and closes on a
 *   link to the page it is already on.
 * - `site-header/item-geometry`: every menu item is 44px and one line at
 *   320px, and so is every place in the second row at 640px, where it
 *   first shows.
 * - `site-header/member`: a member who is no admin sees the four pages
 *   and Sign out, and nothing of the admin's, at both widths.
 * - `site-header/failed-read`: with `get_me` failing the header shows the
 *   member's pages alone; an admin already read keeps the admin menu
 *   through a later failure.
 * - `site-header/refused-read`: the server's own error on `get_me` keeps
 *   the admin menu an earlier read put up, and a 401 drops it.
 * - `site-header/overtaken-read`: an answer that a later read overtook
 *   changes nothing.
 * - `site-header/sign-out-order`: Sign out waits for every `get_me` still
 *   on its way, an overtaken one included, since an answer would set the
 *   session cookie again; a page opened meanwhile sends none; and a header
 *   shown afterwards has forgotten the admin.
 * - `site-header/phone-sign-out`: Sign out in the Menu leaves the menu up
 *   when the server refuses it, and ends the session when it does not.
 * - `site-header/theme-menu`: the theme menu opens on its checked item,
 *   walks by the arrow keys, Home, and End, and closes on Escape and on a
 *   choice with focus back on its button, on tabbing out, and on an
 *   outside click. Its state in the accessibility tree is the browser's.
 *   Every item is 44px, and the panel fits a 320px page.
 */
export async function headerRows(kit: Kit): Promise<void> {
  await guardedRow(kit, 'site-header/menu-390', async (context) => {
    const { page, ready } = await openAs(kit, context, 'admin', 'app-passwords', APP_PASSWORDS_TITLE, PHONE);
    const panel = await openMenu(page, menuButton(page));
    const adminRead = await appears(panel.getByRole('link', { name: 'Members', exact: true }));
    const got = await links(panel, kit.base);
    const items = await itemsOf(panel);
    const want = [...PLACES, ...ADMIN_PLACES.map(([label, path]) => [label, path])];
    const wantItems = [...PLACES.map((p) => p[0]), 'Admin', ...ADMIN_PLACES.map((p) => p[0]), 'Sign out'];
    const current = await currentIn(panel);
    const mark = await itemMark(panel.locator('[aria-current="page"]'));
    const frame = await printedFrame(panel);
    const signOutShown = await page.locator('.site-header .navbar-end > button', { hasText: SIGN_OUT_CONTROL }).isVisible();
    await capture(page, 'header-menu-390');
    await page.keyboard.press('Escape');

    const reached: string[] = [];
    for (const [label, path, title] of ADMIN_PLACES) {
      const open = await openMenu(page, menuButton(page));
      await open.getByRole('link', { name: label, exact: true }).click();
      if ((await showsHeading(page, title)) && page.url() === new URL(path, kit.base).href && label === title) reached.push(label);
      // The new page's header is a new one, its menu closed.
      if ((await panelOf(page).count()) > 0) reached.push(`${label}: the menu stayed open`);
    }
    return {
      fixture: ready && adminRead,
      property:
        REPEATED.every(([label, shown]) => label === shown) && same(got, want) && same(items, wantItems) && same(current, ['App passwords']) && markOK(mark) && frame.ok && !signOutShown &&
        same(reached, ADMIN_PLACES.map((p) => p[0])),
      detail: `links ${JSON.stringify(got)}; items ${JSON.stringify(items)}; current ${JSON.stringify(current)}; mark ${JSON.stringify(mark)}; ${frame.detail}; Sign out in the bar ${signOutShown}; reached ${JSON.stringify(reached)}`
    };
  });

  await guardedRow(kit, 'site-header/admin-menu-1280', async (context) => {
    const { page, ready } = await openAs(kit, context, 'admin', 'app-passwords', APP_PASSWORDS_TITLE, DESKTOP);
    const adminRead = await appears(adminButton(page));
    const nav = page.getByRole('navigation', { name: MEMBER_STATE.nav_label, exact: true });
    const places = await links(nav, kit.base);
    const current = await currentIn(nav);
    const bar = await placeBar(nav.locator('[aria-current="page"]'));
    const adminMark = await adminButton(page).getAttribute('aria-current');
    const menuShown = await menuButton(page).isVisible();
    const panel = await openMenu(page, adminButton(page));
    const got = await links(panel, kit.base);
    const frame = await printedFrame(panel);
    const edges = await panel.evaluate((el) => ({
      panel: el.getBoundingClientRect().right,
      content: document.querySelector('h1')?.getBoundingClientRect().right ?? NaN
    }));
    await capture(page, 'header-admin-menu-1280');
    return {
      fixture: ready && adminRead,
      property:
        same(places, PLACES) && same(current, ['App passwords']) && barOK(bar) && adminMark === null && !menuShown &&
        same(got, ADMIN_PLACES.map(([label, path]) => [label, path])) && frame.ok && Math.abs(edges.panel - edges.content) < 1,
      detail: `places ${JSON.stringify(places)}; current ${JSON.stringify(current)}, bar ${JSON.stringify(bar)}; Admin aria-current ${adminMark}; Menu shown ${menuShown}; admin links ${JSON.stringify(got)}; ${frame.detail}; right edges ${JSON.stringify(edges)}`
    };
  });

  await guardedRow(kit, 'site-header/admin-page-1280', async (context) => {
    const { page, ready } = await openAs(kit, context, 'admin', 'members', TITLES.members, DESKTOP);
    const adminRead = await appears(adminButton(page));
    const adminMark = await adminButton(page).getAttribute('aria-current');
    const bar = await placeBar(adminButton(page));
    const panel = await openMenu(page, adminButton(page));
    const current = await currentIn(page.locator('.site-header'));
    const mark = await itemMark(panel.locator('[aria-current="page"]'));
    await capture(page, 'header-admin-page-1280');
    // A setup page is an admin page the menu does not list.
    const setup = await kit.visit(context, 'set-up?service=discogs');
    const setupRead = await appears(adminButton(setup.page));
    const setupMark = setupRead ? await adminButton(setup.page).getAttribute('aria-current') : null;
    return {
      fixture: ready && adminRead && setupRead,
      property: adminMark === 'true' && barOK(bar) && same(current, ['Members']) && markOK(mark) && setupMark === 'true',
      detail: `Admin aria-current ${adminMark}, bar ${JSON.stringify(bar)}; current ${JSON.stringify(current)}; mark ${JSON.stringify(mark)}; on a setup page ${setupMark}`
    };
  });

  await guardedRow(kit, 'site-header/disclosure', async (context) => {
    const { page, ready } = await openAs(kit, context, 'admin', 'members', TITLES.members, DESKTOP);
    const button = adminButton(page);
    const adminRead = await appears(button);
    const expanded = () => button.getAttribute('aria-expanded');
    const before = await expanded();
    await openMenu(page, button);
    const opened = await expanded();
    await page.keyboard.press('Escape');
    const escaped = { expanded: await expanded(), panels: await panelOf(page).count(), focused: await button.evaluate((el) => el === document.activeElement) };
    await openMenu(page, button);
    await page.getByRole('heading', { level: 1 }).click();
    const outside = { expanded: await expanded(), panels: await panelOf(page).count() };
    const panel = await openMenu(page, button);
    await panel.getByRole('link', { name: 'Members', exact: true }).click();
    const closedOnLink = await gone(panel);
    return {
      fixture: ready && adminRead,
      property:
        before === 'false' && opened === 'true' && same(escaped, { expanded: 'false', panels: 0, focused: true }) &&
        same(outside, { expanded: 'false', panels: 0 }) && closedOnLink,
      detail: `aria-expanded ${before} then ${opened}; after Escape ${JSON.stringify(escaped)}; after an outside click ${JSON.stringify(outside)}; closed on a link to the same page ${closedOnLink}`
    };
  });

  await guardedRow(kit, 'site-header/item-geometry', async (context) => {
    const { page, ready } = await openAs(kit, context, 'admin', 'app-passwords', APP_PASSWORDS_TITLE, { width: 320, height: 900 });
    const phone = await openMenu(page, menuButton(page));
    const adminRead = await appears(phone.getByRole('link', { name: 'Members', exact: true }));
    const phoneItems = await lineBoxes(phone.locator('li > :is(a, button)'));
    const phoneFits = await fits(page, phone);
    await page.keyboard.press('Escape');
    await page.setViewportSize({ width: 640, height: 900 });
    const places = await lineBoxes(page.locator('.nav-place'));
    const admin = await openMenu(page, adminButton(page));
    const adminItems = await lineBoxes(admin.locator('li > a'));
    const adminFits = await fits(page, admin);
    const items = [...phoneItems, ...adminItems];
    const oneLine = (b: { height: number; lines: number }) => Math.abs(b.height - 44) < 0.5 && b.lines === 1;
    return {
      fixture: ready && adminRead && phoneItems.length === 10 && adminItems.length === 5 && places.length === 5,
      property: items.every((b) => oneLine(b) && Math.abs(b.above - b.below) <= 2) && places.every(oneLine) && phoneFits && adminFits,
      detail: `320px: ${JSON.stringify(phoneItems)}, fits ${phoneFits}; 640px: places ${JSON.stringify(places)}, admin ${JSON.stringify(adminItems)}, fits ${adminFits}`
    };
  });

  await guardedRow(kit, 'site-header/member', async (context) => {
    await kit.signIn(context, 'member');
    const answered = context.waitForEvent('response', { predicate: (r) => r.url().endsWith('/api/v1/get_me'), timeout: 10_000 });
    const { page } = await kit.visit(context, 'app-passwords');
    await page.setViewportSize(DESKTOP);
    const ready = await showsHeading(page, APP_PASSWORDS_TITLE);
    const body = (await (await answered).json()) as Record<string, unknown>;
    // The answer has landed; give the page a beat to render what it says.
    await page.waitForTimeout(250);
    const places = await links(page.getByRole('navigation', { name: MEMBER_STATE.nav_label, exact: true }), kit.base);
    const adminShown = await adminButton(page).count();
    const signOut = await page.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }).isVisible();
    const themes = await themeButton(page).count();
    await page.setViewportSize(PHONE);
    const panel = await openMenu(page, menuButton(page));
    const items = await itemsOf(panel);
    return {
      fixture: ready && body.admin === false,
      property: same(places, PLACES) && adminShown === 0 && signOut && themes === 1 && same(items, [...PLACES.map((p) => p[0]), 'Sign out']),
      detail: `get_me admin ${String(body.admin)}; places ${JSON.stringify(places)}; Admin buttons ${adminShown}; Sign out ${signOut}; Theme buttons ${themes}; phone items ${JSON.stringify(items)}`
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
    const places = await links(page.locator('.site-header nav'), kit.base);
    const adminUnread = await adminButton(page).count();
    await context.unroute('**/api/v1/get_me');
    await page.reload({ waitUntil: 'load' });
    const adminRead = await appears(adminButton(page));
    await failReads();
    await page.locator('.site-header').getByRole('link', { name: 'Add music', exact: true }).click();
    const moved = await showsHeading(page, UPLOAD_TITLE);
    await page.waitForTimeout(250);
    const adminKept = await adminButton(page).count();
    return {
      fixture: ready && first > 0 && adminRead && moved && failed > first,
      property: same(places, PLACES) && adminUnread === 0 && adminKept === 1,
      detail: `failed reads ${first} then ${failed - first}; places ${JSON.stringify(places)}; Admin buttons ${adminUnread} unread, ${adminKept} after a later failure`
    };
  });

  await guardedRow(kit, 'site-header/refused-read', async (context) => {
    await kit.signIn(context, 'admin');
    // Untracked, since Chromium logs the refusals this row makes as console errors.
    const page = await context.newPage();
    await page.setViewportSize(DESKTOP);
    await page.goto(new URL('app-passwords', kit.base).href);
    const adminRead = await appears(adminButton(page));
    let refusal = { status: 503, code: 'unavailable' };
    await context.route('**/api/v1/get_me', (route) =>
      route.fulfill({ status: refusal.status, contentType: 'application/json', body: JSON.stringify({ error: { code: refusal.code } }) })
    );
    const go = async (label: string, title: string) => {
      const answered = page.waitForResponse((r) => r.url().endsWith('/api/v1/get_me'));
      await page.locator('.site-header').getByRole('link', { name: label, exact: true }).click();
      const moved = await showsHeading(page, title);
      return moved && (await answered).status() === refusal.status;
    };
    const busy = await go('Add music', UPLOAD_TITLE);
    await page.waitForTimeout(250);
    const kept = await adminButton(page).count();
    refusal = { status: 401, code: 'unauthenticated' };
    const refused = await go('App passwords', APP_PASSWORDS_TITLE);
    const dropped = await gone(adminButton(page));
    return {
      fixture: adminRead && busy && refused,
      property: kept === 1 && dropped,
      detail: `Admin read ${adminRead}; answered 503 ${busy}, Admin buttons ${kept}; answered 401 ${refused}, Admin dropped ${dropped}`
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
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ display_name: 'Late', admin: true }) });
    });
    const { page, ready } = await openAs(kit, context, 'member', 'app-passwords', APP_PASSWORDS_TITLE, DESKTOP);
    const second = page.waitForResponse((r) => r.url().endsWith('/api/v1/get_me'));
    await page.locator('.site-header').getByRole('link', { name: 'Add music', exact: true }).click();
    const moved = await showsHeading(page, UPLOAD_TITLE);
    await second;
    const late = page.waitForResponse((r) => r.url().endsWith('/api/v1/get_me'));
    release();
    const lateAdmin = ((await (await late).json()) as Record<string, unknown>).admin;
    await page.waitForTimeout(250);
    const shown = await adminButton(page).count();
    return { fixture: ready && moved && reads === 2 && lateAdmin === true, property: shown === 0, detail: `reads ${reads}; late answer admin ${String(lateAdmin)}; Admin buttons ${shown}` };
  });

  await guardedRow(kit, 'site-header/sign-out-order', async (context) => {
    await kit.signIn(context, 'admin');
    // Untracked, since the page left behind meets a 401 once its session has ended.
    const page = await context.newPage();
    await page.setViewportSize(DESKTOP);
    await page.goto(new URL('app-passwords', kit.base).href);
    const adminRead = await appears(adminButton(page));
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
    moved = (await go('App passwords', APP_PASSWORDS_TITLE)) && moved;
    await second;
    await page.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }).click();
    moved = (await go('Add music', UPLOAD_TITLE)) && moved;
    await page.waitForTimeout(300);
    const early = signOuts;
    const meanwhile = reads - 2;
    release();
    const landed = await showsHeading(page, kit.siteName);
    const cookieHeld = (await context.cookies()).some((c) => c.name === SESSION_COOKIE);
    await page.goBack();
    const back = await appears(page.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }));
    const adminShown = await adminButton(page).count();
    return {
      fixture: adminRead && moved && back && reads - meanwhile === 3,
      property: early === 0 && meanwhile === 0 && signOuts === 1 && landed && !cookieHeld && adminShown === 0,
      detail: `reads ${reads}, ${meanwhile} of them during the sign-out; sign-outs sent before the first read settled ${early}, after ${signOuts}; landed ${landed}; session cookie held ${cookieHeld}; Admin buttons on the page left behind ${adminShown}`
    };
  });

  await guardedRow(kit, 'site-header/phone-sign-out', async (context) => {
    const { page, ready } = await openAs(kit, context, 'member', 'app-passwords', APP_PASSWORDS_TITLE, PHONE);
    const panel = await openMenu(page, menuButton(page));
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

/** `site-header/theme-menu` alone, which also runs in Firefox and WebKit. */
export async function themeMenuRow(kit: Kit): Promise<void> {
  await guardedRow(kit, 'site-header/theme-menu', async (context) => {
    const { page, ready } = await openAs(kit, context, 'member', 'app-passwords', APP_PASSWORDS_TITLE, DESKTOP);
    const button = themeButton(page);
    const panel = page.locator('#theme-menu-panel');
    // Playwright reads an accessibility tree from Chromium alone.
    const cdp = kit.browser.browserType().name() === 'chromium' ? await context.newCDPSession(page) : null;
    const expanded = async () => {
      if (cdp === null) return panel.evaluate((el) => el.matches(':popover-open'));
      const { nodes } = await cdp.send('Accessibility.getFullAXTree');
      const node = nodes.find((n) => n.role?.value === 'button' && n.name?.value === 'Theme');
      return node?.properties?.find((p) => p.name === 'expanded')?.value.value ?? null;
    };
    const focused = () => page.evaluate(() => document.activeElement?.id || (document.activeElement?.textContent ?? '').trim());
    // A press that closes the panel fires its events a task later, so each read waits for the state it wants.
    const settles = async (open: boolean) => {
      const done = await page
        .waitForFunction((want) => document.querySelector('#theme-menu-panel')?.matches(':popover-open') === want, open, { timeout: 2_000 })
        .then(() => true)
        .catch(() => false);
      await afterFrames(page);
      await panel.evaluate((el) => Promise.allSettled(el.getAnimations().map((a) => a.finished)));
      return done;
    };
    const marks = () => panel.locator('button:has(svg)').evaluateAll((all) => all.map((el) => (el.textContent ?? '').trim()));
    const problems: string[] = [];
    const want = (what: string, got: unknown, wanted: unknown) => {
      if (!same(got, wanted)) problems.push(`${what}: ${JSON.stringify(got)} (want ${JSON.stringify(wanted)})`);
    };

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
    const ink = await resolvedColor(panel, 'var(--ink-primary)');
    const ring = await panel.evaluate((el) => {
      const item = el.querySelector(':focus-visible');
      if (item === null) return 'no item has focus';
      const s = getComputedStyle(item);
      return `${s.outlineStyle} ${s.outlineWidth} ${s.outlineOffset} ${s.outlineColor}`;
    });
    want('ring', ring, `solid 2px 2px ${ink}`);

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
    await page.getByRole('heading', { level: 1 }).click();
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
    await capture(page, 'header-theme-menu-1280');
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
