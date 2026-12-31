/**
 * What a page's row module (`upload.ts`, `covers.ts`, `pictures.ts`,
 * `setup.ts`, `app-passwords.ts`) takes from `run.ts`: the browser, the served base, and
 * the harness's own reporting, sign-in, and visit tracking, so a module
 * shares no file with its siblings and imports nothing back from
 * `run.ts`.
 */
import { mkdir, readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { Browser, BrowserContext, Locator, Page, Request } from 'playwright';

/** One row's report, as `run.ts` writes it to stdout. */
export interface RowResult {
  id: string;
  fixture: boolean;
  property: boolean;
  detail: string;
}

/** A page load a row made, the status its final document answered, and the redirect that led there. */
export interface Arrival {
  page: Page;
  status: number | null;
  /** The request the browser was redirected from, with that answer's status, or null for none. */
  redirect: { url: string; status: number | null } | null;
}

/** The harness pieces a page's rows use. */
export interface Kit {
  browser: Browser;
  /** The served app's base: the owned prefix with a trailing slash. */
  base: string;
  /** The fixture's site name, which every page title carries. */
  siteName: string;
  /** The fixture admin's display name. */
  adminName: string;
  report(row: RowResult): Promise<void>;
  /**
   * Signs `context` in as the fixture's admin or member through a freshly
   * minted link, spending one consumption, and returns the signed-in page.
   */
  signIn(context: BrowserContext, kind: 'admin' | 'member'): Promise<Page>;
  /**
   * Opens `path` under the base in a new page of `context`, following any
   * redirect and refusing no status, and tracks the page for the run's
   * console and policy sweep. `notFound` marks a page that answers 404 on
   * purpose, so Chromium's failed-load line for it is not read as a fault.
   */
  visit(context: BrowserContext, path: string, notFound?: boolean): Promise<Arrival>;
}

/**
 * One of a page's own capture-matrix states. The matrix renders it at
 * every capture width in both schemes, from one context per scheme, and
 * its id matches the page's `rendered<Page>Captures` list in Go.
 */
export interface PageCapture {
  id: string;
  /** True for a state with no application UI, so the matrix's UI floors do not apply. */
  skipUIFloors?: boolean;
  /**
   * Stands the state up in `context`, a fresh context in one scheme, and
   * returns the page to capture, whether the state was reached, and a
   * detail naming what was checked.
   */
  arrange(context: BrowserContext, kit: Kit): Promise<{ page: Page; ok: boolean; detail: string }>;
}

/** The session cookie a signed-in context carries (`internal/auth/session.go`). */
export const SESSION_COOKIE = '__Host-dubplate_session';

/** How long a booted page has to show its `h1`. */
export const HEADING_TIMEOUT_MS = 10_000;

/** How long a press has to find its control, and a write to be answered. */
export const WRITE_TIMEOUT_MS = 5_000;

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
export async function settingWrites(page: Page, act: () => Promise<void>): Promise<{ bodies: SettingBody[]; status: number | null }> {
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
export async function settingCall(page: Page, op: 'set_setting' | 'reset_setting', body: object): Promise<number> {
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
export async function resettingAfter<T>(page: Page, key: string, body: () => Promise<T>): Promise<{ result: T; reset: number }> {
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
export async function politeAnnouncement(page: Page): Promise<string> {
  await page
    .waitForFunction(() => (document.getElementById('announce-polite')?.textContent ?? '').trim() !== '', null, {
      timeout: WRITE_TIMEOUT_MS
    })
    .catch(() => undefined);
  return ((await page.locator('#announce-polite').textContent()) ?? '').trim();
}

/**
 * Runs one row in a fresh browser context and reports it. A throw (a
 * locator timeout, a closed page) reports the row as failed with the
 * error's message rather than ending the whole run, so one broken row
 * never hides the rows after it.
 */
export async function guardedRow(
  kit: Kit,
  id: string,
  body: (context: BrowserContext) => Promise<Omit<RowResult, 'id'>>
): Promise<void> {
  const context = await kit.browser.newContext();
  let result: Omit<RowResult, 'id'>;
  try {
    result = await body(context);
  } catch (err) {
    const text = err instanceof Error ? err.message : String(err);
    result = { fixture: false, property: false, detail: `the row threw: ${text}` };
  } finally {
    await context.close();
  }
  await kit.report({ id, ...result });
}

/** Whether two values read back from a page are the same data. */
export function same(got: unknown, want: unknown): boolean {
  return JSON.stringify(got) === JSON.stringify(want);
}

/**
 * Writes the page as it stands to `<name>.png` in `dir`, with nothing hovered and its pictures and animations
 * settled. An engine other than Chromium writes to a folder named for it inside `dir`.
 */
export async function captureScene(page: Page, dir: string, name: string): Promise<void> {
  const engine = page.context().browser()?.browserType().name() ?? 'chromium';
  const folder = engine === 'chromium' ? dir : `${dir}/${engine}`;
  await mkdir(folder, { recursive: true });
  await page.mouse.move(0, (page.viewportSize()?.height ?? 1) - 1);
  await page.evaluate(async () => {
    await Promise.all([...document.images].map((img) => img.decode().catch(() => undefined)));
    // Only an animation that runs on time ends: DaisyUI's scroll lock under an open dialog runs on a scroll timeline.
    const timed = document.getAnimations().filter((a) => a.timeline === document.timeline);
    await Promise.all(timed.map((a) => a.finished.catch(() => undefined)));
  });
  await page.screenshot({ path: `${folder}/${name}.png` });
}

/** Whether `locator` shows within the boot timeout. */
export function appears(locator: Locator): Promise<boolean> {
  return locator
    .waitFor({ timeout: HEADING_TIMEOUT_MS })
    .then(() => true)
    .catch(() => false);
}

/** Waits out every animation on `locator`'s element. */
export const animationsEnd = (locator: Locator): Promise<unknown> =>
  locator.evaluate((el) => Promise.allSettled(el.getAnimations().map((a) => a.finished)));

/** Opens the header's name menu, waits out the panel's entrance, and returns the panel. */
export async function openNameMenu(page: Page): Promise<Locator> {
  await page.locator('#name-menu').click();
  const panel = page.locator('#name-menu-panel');
  await panel.waitFor({ state: 'visible' });
  await animationsEnd(panel);
  return panel;
}

/** Signs `context` in and opens `path` under `title`, at `viewport`. */
export async function openAs(
  kit: Kit,
  context: BrowserContext,
  kind: 'admin' | 'member',
  path: string,
  title: string,
  viewport: { width: number; height: number }
): Promise<{ page: Page; ready: boolean }> {
  await kit.signIn(context, kind);
  const { page } = await kit.visit(context, path);
  await page.setViewportSize(viewport);
  const ready = (await showsHeading(page, title)) && (await appears(page.locator('main:not([aria-busy])')));
  return { page, ready };
}

/** The button of `page` named `name`. */
export const action = (page: Page, name: string): Locator => page.getByRole('button', { name, exact: true });

/** Whether `locator`'s element holds the focus. */
export const focused = (locator: Locator): Promise<boolean> => locator.evaluate((el) => el === document.activeElement);

/** What each alert in `main` says, in order. */
export const alertText = async (page: Page): Promise<string[]> => (await page.locator('main .alert').allTextContents()).map((t) => t.trim());

/** Whether an alert saying `text` shows in `main`. */
export const reported = (page: Page, text: string): Promise<boolean> => appears(page.locator('main .alert').filter({ hasText: text }));

/** Presses the button in `scope` named `name`. */
export const press = (scope: Locator, name: string): Promise<void> => scope.getByRole('button', { name, exact: true }).click();

/** A wait a row ends itself, for an answer it holds back. */
export function held(): { until: Promise<void>; release: () => void } {
  let release: () => void = () => undefined;
  const until = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { until, release };
}

/** How the writes a row answers itself behave, which the row changes as it goes. */
export interface Answering {
  /** What a write answers next in place of going through, or null to let it. All but the status goes in the error. */
  refuse: { status: number; code: string; detail?: string; [fact: string]: unknown } | null;
  /** What a write waits on before it answers, or null to answer at once. */
  hold: Promise<void> | null;
}

/** A route's JSON answer. */
export const json = (body: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body) });

/**
 * Answers the write `operation` in `context` as the server would: it
 * hands `record` the body, waits out the hold, and then refuses or hands
 * the body to `apply` and answers an empty object.
 */
export async function answerWrite<T>(
  context: BrowserContext,
  operation: string,
  answering: Answering,
  record: (body: T) => void,
  apply: (body: T) => void
): Promise<void> {
  await context.route(`**/api/v1/${operation}`, async (route) => {
    const body = route.request().postDataJSON() as T;
    record(body);
    await answering.hold;
    if (answering.refuse !== null) {
      const { status, ...error } = answering.refuse;
      return route.fulfill(json({ error }, status));
    }
    apply(body);
    return route.fulfill(json({}));
  });
}

/** The pictures the member mockup's scenes show as covers, by the one hex digit a fixture repeats for each one's hash. */
const COVERS: Record<string, string> = {
  a: 'covers/the-skatalites-live-at-fabrik-hamburg.webp',
  b: 'covers/millie-small-arrives-at-schiphol.webp',
  c: 'covers/rough-trade-notting-hill.webp',
  d: 'artists/jah-shaka-sound-system-reds-stage.webp',
  e: 'artists/notting-hill-carnival-crowd.webp',
  f: 'artists/the-skatalites-live-njoki-summer-festival.webp'
};
const COVERS_DIR = new URL('../../../docs/research/2026-12-09-uploader-mockup/img/', import.meta.url);

/** The hash that {@link answerCovers} answers with the cover `digit` names. */
export const coverHash = (digit: string): string => digit.repeat(64);

/** Answers each stored picture `context` asks for with the mockup's cover of that hash, and refuses any other. */
export async function answerCovers(context: BrowserContext): Promise<void> {
  await context.route('**/pictures/*.jpg', async (route) => {
    const name = COVERS[/([0-9a-f])\1{63}\.jpg$/.exec(route.request().url())?.[1] ?? ''];
    if (name === undefined) return route.abort();
    return route.fulfill({ status: 200, contentType: 'image/webp', body: await readFile(fileURLToPath(new URL(name, COVERS_DIR))) });
  });
}

/** Calls one `/api/v1` operation under `base` from `page`, under the session `page` carries. */
export async function callOperation(page: Page, base: string, operation: string, body: object): Promise<{ status: number; json: Record<string, unknown> }> {
  return page.evaluate(
    async ({ url, body }) => {
      const response = await fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body)
      });
      return { status: response.status, json: (await response.json()) as Record<string, unknown> };
    },
    { url: new URL(`api/v1/${operation}`, base).href, body }
  );
}

/** Whether `page` shows `name` as its one `h1` within the boot timeout. */
export async function showsHeading(page: Page, name: string): Promise<boolean> {
  return page
    .getByRole('heading', { level: 1, name, exact: true })
    .waitFor({ timeout: HEADING_TIMEOUT_MS })
    .then(() => true)
    .catch(() => false);
}

/** An element's own `<top>px <right>px 0px 0px` offset-only box-shadow, with its color token stripped. */
export function shadowGeometry(boxShadow: string): string | null {
  const m = /^\S+\([^)]*\)\s*(.+)$/.exec(boxShadow);
  return m === null ? null : m[1].trim();
}

/** What the CSS color `value` (a token's `var()`, say) computes to on `el`. */
export function resolvedColor(el: Locator, value: string): Promise<string> {
  return el.evaluate((node, color) => {
    const probe = document.createElement('span');
    probe.style.color = color;
    node.append(probe);
    const computed = getComputedStyle(probe).color;
    probe.remove();
    return computed;
  }, value);
}

/**
 * Whether a raised surface prints as the identity's object does: the 2px
 * base keyline and the 3px hard shadow (`pages.css`). A menu's
 * panel and a dialog's box are held to it here, since DaisyUI draws each
 * with a surface of its own.
 */
export async function printedFrame(surface: Locator): Promise<{ ok: boolean; detail: string }> {
  const keyline = await resolvedColor(surface, 'var(--keyline-base)');
  const got = await surface.evaluate((el) => {
    const style = getComputedStyle(el);
    return { shadow: style.boxShadow, width: style.borderTopWidth, style: style.borderTopStyle, color: style.borderTopColor };
  });
  const ok = shadowGeometry(got.shadow) === '3px 3px 0px 0px' && got.width === '2px' && got.style === 'solid' && got.color === keyline;
  return { ok, detail: `shadow ${got.shadow}; border ${got.width} ${got.style} ${got.color}, keyline ${keyline}` };
}

/**
 * Proves a page is the server's styled not-found document: its `h1` is
 * `heading`, the bundle's display face renders it, `main` keeps the
 * content measure, the sign-in link takes the link ink, and the link
 * resolves under the base, so the document is the app's own and not the
 * 19 bytes of plain text the shell once answered.
 */
export async function styledNotFound(kit: Kit, arrival: Arrival, heading: string): Promise<{ ok: boolean; detail: string }> {
  const shown = await showsHeading(arrival.page, heading);
  const face = shown
    ? await arrival.page.getByRole('heading', { level: 1 }).evaluate((el) => getComputedStyle(el).fontFamily)
    : '';
  const signIn = await arrival.page.locator('main a').first().getAttribute('href').catch(() => null);
  const signInResolved = signIn === null ? '' : new URL(signIn, arrival.page.url()).href;
  // The Go document's classes reach the bundle only through the Svelte
  // error page's use of them, so the row checks the measure and the
  // link ink they paint, not their names.
  const styled = await arrival.page
    .locator('main')
    .evaluate((main) => {
      const link = main.querySelector('a');
      return {
        measure: getComputedStyle(main).maxWidth,
        linkInk: link === null ? '' : getComputedStyle(link).color,
        bodyInk: getComputedStyle(document.body).color
      };
    })
    .catch(() => ({ measure: '', linkInk: '', bodyInk: '' }));
  const painted = styled.measure !== '' && styled.measure !== 'none' && styled.linkInk !== '' && styled.linkInk !== styled.bodyInk;
  const ok =
    arrival.status === 404 && shown && face.includes('Alfa Slab One') && painted && signInResolved === new URL('login', kit.base).href;
  return {
    ok,
    detail: `status ${arrival.status}; heading shown ${shown}; face ${JSON.stringify(face)}; main max-width ${styled.measure}; link ink ${styled.linkInk} on body ink ${styled.bodyInk}; sign-in link ${signInResolved}`
  };
}

/**
 * Resolves after two animation frames, so a render, a tick, or a focus
 * call a page queued has run before a row reads the page.
 */
export async function afterFrames(page: Page): Promise<void> {
  await page.evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
}
