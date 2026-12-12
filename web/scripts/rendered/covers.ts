/**
 * The "Covers and photos" page's rendered rows and capture states. Each
 * reaches the real server: the admin gate, the page's document,
 * `list_settings`, and `set_setting`. A row or a state that needs a token
 * saved intercepts `list_source_tokens` alone, answering one of the JSON
 * files under `fixtures/list_source_tokens/`, since the fixture server
 * can save no token without calling Discogs. A row that writes a setting
 * resets it before it ends, so no later row or capture meets its write.
 */
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Page, Request } from 'playwright';
import { CONNECTED, CONNECTED_LINES, COVERS_TITLE, NOT_SET_UP, ORDER_HEADINGS, SET_UP_LINK, CHANGE_LINK } from '../../src/lib/copy/covers.ts';
import { TITLES } from '../../src/lib/copy/deck.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';
import { SESSION_COOKIE, guardedRow, showsHeading, styledNotFound, type Kit, type PageCapture } from './rows.ts';

const COVER_ORDER = 'DUBPLATE_PICTURES_COVER_ORDER';
const COVER_SOURCES = 'DUBPLATE_PICTURES_COVER_SOURCES';

/** How long the page has to render its lists after its heading shows. */
const LISTS_TIMEOUT_MS = 10_000;

/** How long a press has to find its control, and a write to be answered. */
const WRITE_TIMEOUT_MS = 5_000;

/** The path of one `list_source_tokens` fixture this page's rows answer with. */
function tokensFixture(name: string): string {
  return fileURLToPath(new URL(`./fixtures/list_source_tokens/${name}.json`, import.meta.url));
}

/** Answers every `list_source_tokens` call `context` makes with the fixture `name`. */
async function interceptTokens(context: BrowserContext, name: string): Promise<void> {
  await context.route('**/api/v1/list_source_tokens', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', path: tokensFixture(name) })
  );
}

/**
 * Opens the page at `query`, signing in as the admin first unless
 * `context` already holds a session, and waits for both order lists.
 */
async function openCovers(
  kit: Kit,
  context: BrowserContext,
  query = '',
  signIn = true
): Promise<{ page: Page; status: number | null; ready: boolean }> {
  if (signIn) await kit.signIn(context, 'admin');
  const arrival = await kit.visit(context, `covers-and-photos${query}`);
  const shown = await showsHeading(arrival.page, COVERS_TITLE);
  const lists = await arrival.page
    .locator('ol.list')
    .nth(1)
    .waitFor({ timeout: LISTS_TIMEOUT_MS })
    .then(() => true)
    .catch(() => false);
  return { page: arrival.page, status: arrival.status, ready: arrival.status === 200 && shown && lists };
}

/** The order list headed `heading`. */
function orderList(page: Page, heading: string) {
  return page.locator('section', { has: page.getByRole('heading', { level: 2, name: heading, exact: true }) }).locator('ol.list');
}

/** The source names `heading`'s list shows, top to bottom. */
async function orderNames(page: Page, heading: string): Promise<string[]> {
  return orderList(page, heading).locator('li.list-row .font-semibold').allTextContents();
}

/** A `set_setting` request's JSON body, as the page sent it. */
type SettingBody = { key?: unknown; value?: unknown };

/** The parsed JSON body of a `set_setting` request. */
function settingBody(request: Request): SettingBody {
  try {
    return JSON.parse(request.postData() ?? '') as SettingBody;
  } catch {
    return {};
  }
}

/**
 * Presses `act` and returns every `set_setting` request the page sent
 * and the status of the first answer, or null when none came. A press
 * that throws (a control the page lacks) ends the wait at once.
 */
async function settingWrites(page: Page, act: () => Promise<void>): Promise<{ bodies: SettingBody[]; status: number | null }> {
  const bodies: SettingBody[] = [];
  const listener = (request: Request): void => {
    if (request.method() === 'POST' && request.url().endsWith('/api/v1/set_setting')) bodies.push(settingBody(request));
  };
  page.on('request', listener);
  const answered = page
    .waitForResponse((response) => response.url().endsWith('/api/v1/set_setting'), { timeout: WRITE_TIMEOUT_MS })
    .then(
      (response) => response.status(),
      () => null
    );
  try {
    await act();
  } catch {
    page.off('request', listener);
    return { bodies, status: null };
  }
  const status = await answered;
  // A second write a slip might send would leave within this beat.
  await page.waitForTimeout(250);
  page.off('request', listener);
  return { bodies, status };
}

/** Posts `body` to the settings operation `op` through the page's own session, and answers the status. */
async function settingCall(page: Page, op: 'set_setting' | 'reset_setting', body: object): Promise<number> {
  return page.evaluate(
    async ([o, b]) => {
      const response = await fetch(new URL(`api/v1/${o}`, document.baseURI), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(b)
      });
      return response.status;
    },
    [op, body] as const
  );
}

/** Puts `key` back to its default through the page's own session, so a row leaves no write behind. */
async function resetSetting(page: Page, key: string): Promise<number> {
  return settingCall(page, 'reset_setting', { key });
}

/**
 * Runs `body`, then puts `key` back to its default even when `body`
 * throws, so a row that fails after its write still leaves the shared
 * server's settings as the later rows and captures expect them.
 */
async function resettingAfter<T>(page: Page, key: string, body: () => Promise<T>): Promise<{ result: T; reset: number }> {
  let result: T;
  try {
    result = await body();
  } catch (err) {
    // A dead page can't reset either; the row is red whatever happens here.
    await resetSetting(page, key).catch(() => 0);
    throw err;
  }
  return { result, reset: await resetSetting(page, key) };
}

/** The text the layout's polite live region holds once an announcement has landed. */
async function politeAnnouncement(page: Page): Promise<string> {
  await page
    .waitForFunction(() => (document.getElementById('announce-polite')?.textContent ?? '').trim() !== '', null, {
      timeout: WRITE_TIMEOUT_MS
    })
    .catch(() => undefined);
  return ((await page.locator('#announce-polite').textContent()) ?? '').trim();
}

/** One property of every switch named `name`, in both order lists, top list first. */
async function switchStates(page: Page, name: string, property: 'checked' | 'disabled'): Promise<boolean[]> {
  return page
    .getByRole('checkbox', { name, exact: true })
    .evaluateAll((boxes, p) => boxes.map((box) => (box as HTMLInputElement)[p as 'checked' | 'disabled']), property);
}

/** Every row this module reports, as `rendered_covers_test.go` lists them. */
export async function coversRows(kit: Kit): Promise<void> {
  await guardedRow(kit, 'covers/boots', async (context) => {
    await kit.signIn(context, 'admin');
    const arrival = await kit.visit(context, 'covers-and-photos');
    const shown = await showsHeading(arrival.page, COVERS_TITLE);
    const title = await arrival.page.title();
    const want = pageTitle(COVERS_TITLE, kit.siteName);
    return {
      fixture: arrival.status === 200,
      property: shown && title === want,
      detail: `status ${arrival.status}; heading shown ${shown}; title ${JSON.stringify(title)}, want ${JSON.stringify(want)}`
    };
  });

  // A signed-in member who is no admin meets the styled 404, and the
  // page's own title never renders.
  await guardedRow(kit, 'covers/non-admin', async (context) => {
    await kit.signIn(context, 'member');
    const arrival = await kit.visit(context, 'covers-and-photos', true);
    const notFound = await styledNotFound(kit, arrival, TITLES.notFound);
    const leaked = await arrival.page.getByText(COVERS_TITLE).count();
    return {
      fixture: (await context.cookies()).some((c) => c.name === SESSION_COOKIE),
      property: notFound.ok && leaked === 0,
      detail: `${notFound.detail}; page title rendered ${leaked} times`
    };
  });

  // Moving "Uploaded files" up once writes the whole cover order to the
  // real server, and a reload reads the same order back. Nothing is
  // intercepted.
  await guardedRow(kit, 'covers/reorder', async (context) => {
    const { page, ready } = await openCovers(kit, context);
    const { result, reset } = await resettingAfter(page, COVER_ORDER, async () => {
      const before = ready ? await orderNames(page, ORDER_HEADINGS.cover) : [];
      const writes = await settingWrites(page, () =>
        page.getByRole('button', { name: 'Move up: Uploaded files', exact: true }).click({ timeout: WRITE_TIMEOUT_MS })
      );
      await page.reload({ waitUntil: 'load' });
      await orderList(page, ORDER_HEADINGS.cover)
        .waitFor({ timeout: LISTS_TIMEOUT_MS })
        .catch(() => undefined);
      return { before, writes, after: await orderNames(page, ORDER_HEADINGS.cover) };
    });
    const { before, writes, after } = result;
    const wantBefore = ['Cover Art Archive', 'Uploaded files', 'Discogs', 'Deezer', 'Spotify'];
    const wantAfter = ['Uploaded files', 'Cover Art Archive', 'Discogs', 'Deezer', 'Spotify'];
    const body = writes.bodies[0] ?? {};
    return {
      fixture: ready && JSON.stringify(before) === JSON.stringify(wantBefore) && reset === 200,
      property:
        writes.bodies.length === 1 &&
        body.key === COVER_ORDER &&
        body.value === 'files,cover_art_archive,discogs,deezer,spotify' &&
        writes.status === 200 &&
        JSON.stringify(after) === JSON.stringify(wantAfter),
      detail: `before ${JSON.stringify(before)}; set_setting bodies ${JSON.stringify(writes.bodies)} (${writes.status}); after reload ${JSON.stringify(after)}; reset ${reset}`
    };
  });

  // Pressing "Move down" on the first cover source moves its row to
  // second, which moves the row's element. The pressed button holds focus
  // after the move, and the polite live region names the source and its
  // new place. Nothing is intercepted.
  await guardedRow(kit, 'covers/move-focus', async (context) => {
    const { page, ready } = await openCovers(kit, context);
    const { result, reset } = await resettingAfter(page, COVER_ORDER, async () => {
      const writes = await settingWrites(page, () =>
        page.getByRole('button', { name: 'Move down: Cover Art Archive', exact: true }).click({ timeout: WRITE_TIMEOUT_MS })
      );
      const focused = await page.evaluate(() => document.activeElement?.id ?? '');
      return { writes, focused, announced: await politeAnnouncement(page), order: await orderNames(page, ORDER_HEADINGS.cover) };
    });
    const { writes, focused, announced, order } = result;
    return {
      fixture: ready && reset === 200,
      property:
        writes.status === 200 &&
        JSON.stringify(order) === JSON.stringify(['Uploaded files', 'Cover Art Archive', 'Discogs', 'Deezer', 'Spotify']) &&
        focused === 'cover-cover_art_archive-down' &&
        announced === 'Cover Art Archive: 2',
      detail: `write ${writes.status}; order ${JSON.stringify(order)}; focused #${focused}; polite region ${JSON.stringify(announced)}; reset ${reset}`
    };
  });

  // Turning "Uploaded files" off writes the cover sources with the
  // Cover Art Archive alone, and the write asks for no sign-in. Nothing
  // is intercepted.
  await guardedRow(kit, 'covers/toggle', async (context) => {
    const { page, ready } = await openCovers(kit, context);
    const toggle = orderList(page, ORDER_HEADINGS.cover).getByRole('checkbox', { name: 'Use Uploaded files', exact: true });
    const { result, reset } = await resettingAfter(page, COVER_SOURCES, async () => {
      const wasOn = ready && (await toggle.isChecked({ timeout: WRITE_TIMEOUT_MS }).catch(() => false));
      const writes = await settingWrites(page, () => toggle.click({ timeout: WRITE_TIMEOUT_MS }));
      const nowOn = await toggle.isChecked({ timeout: WRITE_TIMEOUT_MS }).catch(() => null);
      return { wasOn, writes, nowOn, alerts: await page.locator('main .alert').count() };
    });
    const { wasOn, writes, nowOn, alerts } = result;
    const body = writes.bodies[0] ?? {};
    return {
      fixture: ready && wasOn && reset === 200,
      property:
        writes.bodies.length === 1 &&
        body.key === COVER_SOURCES &&
        body.value === 'cover_art_archive' &&
        writes.status === 200 &&
        nowOn === false &&
        alerts === 0,
      detail: `was on ${wasOn}; set_setting bodies ${JSON.stringify(writes.bodies)} (${writes.status}); now on ${nowOn}; alerts ${alerts}; reset ${reset}`
    };
  });

  // Discogs left on with no token saved (its token cleared after it was
  // turned on) keeps a live switch, so the admin can turn it off. Turning
  // it off disables the switch under focus, and focus moves to the row's
  // Move up button rather than to `body`. Nothing is intercepted: the
  // real server has no Discogs token.
  await guardedRow(kit, 'covers/clear-without-token', async (context) => {
    await kit.signIn(context, 'admin');
    // The seed page stays open until the reset, which covers the seed itself.
    const seed = await kit.visit(context, 'covers-and-photos');
    const { result, reset } = await resettingAfter(seed.page, COVER_SOURCES, async () => {
      const seeded = await settingCall(seed.page, 'set_setting', { key: COVER_SOURCES, value: 'cover_art_archive,files,discogs' });
      const { page, ready } = await openCovers(kit, context, '', false);
      const toggle = orderList(page, ORDER_HEADINGS.cover).getByRole('checkbox', { name: 'Use Discogs', exact: true });
      const before = await switchStates(page, 'Use Discogs', 'disabled');
      const writes = await settingWrites(page, () => toggle.click({ timeout: WRITE_TIMEOUT_MS }));
      const focused = await page.evaluate(() => document.activeElement?.id ?? '');
      return { seeded, ready, before, writes, focused, after: await switchStates(page, 'Use Discogs', 'disabled') };
    });
    const { seeded, ready, before, writes, focused, after } = result;
    const body = writes.bodies[0] ?? {};
    return {
      fixture: ready && seeded === 200 && reset === 200 && JSON.stringify(before) === '[false,true]',
      property:
        writes.status === 200 &&
        body.value === 'cover_art_archive,files' &&
        JSON.stringify(after) === '[true,true]' &&
        focused === 'cover-discogs-up',
      detail: `seeded ${seeded}; switches disabled before ${JSON.stringify(before)}; set_setting bodies ${JSON.stringify(writes.bodies)} (${writes.status}); after ${JSON.stringify(after)}; focused #${focused}; reset ${reset}`
    };
  });

  // The real server has no Discogs token: the terms list reads "Not set
  // up" and links "Set up", and Discogs' switches are disabled. Over a
  // fixture whose Discogs token is set, it reads "Connected" and links
  // "Change", and the switches are live. Each link opens the setup page.
  await guardedRow(kit, 'covers/token-state', async (context) => {
    const want = '/rendered/set-up?service=discogs';
    const realPage = await openCovers(kit, context);
    const real = await accountState(realPage.page, SET_UP_LINK);
    const realDisabled = await switchStates(realPage.page, 'Use Discogs', 'disabled');
    await realPage.page.close();
    await interceptTokens(context, 'covers-discogs-connected');
    const fixturePage = await openCovers(kit, context, '', false);
    const saved = await accountState(fixturePage.page, CHANGE_LINK);
    const savedDisabled = await switchStates(fixturePage.page, 'Use Discogs', 'disabled');
    return {
      fixture: realPage.ready && fixturePage.ready,
      property:
        real.state === NOT_SET_UP &&
        real.link === want &&
        JSON.stringify(realDisabled) === '[true,true]' &&
        saved.state === CONNECTED &&
        saved.link === want &&
        JSON.stringify(savedDisabled) === '[false,false]',
      detail: `real server: ${JSON.stringify(real)}, switches disabled ${JSON.stringify(realDisabled)}; saved fixture: ${JSON.stringify(saved)}, switches disabled ${JSON.stringify(savedDisabled)}; want link ${want}`
    };
  });

  // Back from Spotify's setup page over a fixture that lists Spotify
  // with a token saved: the success line names Spotify, and both of
  // Spotify's switches are off.
  await guardedRow(kit, 'covers/connected-alert', async (context) => {
    await interceptTokens(context, 'covers-spotify-connected');
    let arrivalWrites = 0;
    context.on('request', (request) => {
      if (request.url().endsWith('/api/v1/set_setting')) arrivalWrites += 1;
    });
    const { page, ready } = await openCovers(kit, context, '?connected=spotify');
    const announced = await politeAnnouncement(page);
    const alert = (await page.locator('main [role="status"].alert').allTextContents()).map((t) => t.trim());
    const checked = await switchStates(page, 'Use Spotify', 'checked');
    return {
      fixture: ready && checked.length === 2,
      property:
        JSON.stringify(alert) === JSON.stringify(['Spotify is connected. Turn it on in the lists below when you’re ready.']) &&
        JSON.stringify(checked) === '[false,false]' &&
        announced === CONNECTED_LINES.spotify &&
        arrivalWrites === 0,
      detail: `alerts ${JSON.stringify(alert)}; Spotify switches checked ${JSON.stringify(checked)}; polite region ${JSON.stringify(announced)}; set_setting requests on arrival ${arrivalWrites}`
    };
  });

  // The page holds no field a token could be typed into.
  await guardedRow(kit, 'covers/no-token-field', async (context) => {
    const { page, ready } = await openCovers(kit, context);
    const fields = await page.locator('main input:not([type="checkbox"]), main textarea, main [contenteditable]').count();
    const switches = await page.locator('main input[type="checkbox"]').count();
    return {
      fixture: ready && switches > 0,
      property: fields === 0,
      detail: `text fields ${fields}; switches ${switches}`
    };
  });
}

/** Discogs' account line in the terms list: its state text and the address its `linkText` link opens. */
async function accountState(page: Page, linkText: string): Promise<{ state: string; link: string }> {
  const item = page.locator('li', { has: page.getByRole('heading', { level: 3, name: 'Discogs', exact: true }) });
  const state = ((await item.locator('.flex > span').first().textContent({ timeout: WRITE_TIMEOUT_MS }).catch(() => '')) ?? '').trim();
  const href = await item.getByRole('link', { name: linkText, exact: true }).getAttribute('href', { timeout: WRITE_TIMEOUT_MS }).catch(() => null);
  if (href === null) return { state, link: '' };
  const url = new URL(href, page.url());
  return { state, link: url.pathname + url.search };
}

/**
 * Stands the page up over the `list_source_tokens` fixture `fixture`,
 * from the real server's default settings, for one capture state.
 */
async function arrangeCovers(context: BrowserContext, kit: Kit, fixture: string, query = '') {
  await interceptTokens(context, fixture);
  const { page, status, ready } = await openCovers(kit, context, query);
  return { page, ok: ready, detail: `status ${status}; lists ready ${ready}; list_source_tokens from ${fixture}.json` };
}

/**
 * The page's own capture-matrix states, as `rendered_covers_test.go`
 * lists them: the mockup's `art-sources` scene, where Discogs has a
 * token and Spotify has none, and `art-sources-connected`, the return
 * from Spotify's setup page.
 */
export const coversCaptures: PageCapture[] = [
  {
    id: 'covers-art-sources',
    arrange: (context, kit) => arrangeCovers(context, kit, 'covers-spotify-not-set-up')
  },
  {
    id: 'covers-art-sources-connected',
    arrange: (context, kit) => arrangeCovers(context, kit, 'covers-spotify-connected', '?connected=spotify')
  }
];
