/**
 * The setup pages' rendered rows and capture states. Each reaches the
 * real server for the admin gate and the page's document. The server
 * lists no Spotify token until Spotify's adapter ships, and a real save
 * would send it to the service, which the leg's network guard fails, so a
 * row intercepts `list_source_tokens` wherever it needs Spotify or a
 * sign-in state, and intercepts every `set_source_token` and
 * `clear_source_token` it could send. Each intercepted answer is a JSON
 * file under `fixtures/<operation>/`.
 */
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Page, Request } from 'playwright';
import { OPENS_IN_NEW_TAB, TITLES } from '../../src/lib/copy/deck.ts';
import {
  COPIED_VALUE,
  DOTS_ERROR,
  FIELD_HINTS,
  FIELD_LABELS,
  FRESH_HEAD,
  REFUSED_HEADS,
  REMOVE_TOKEN,
  SAVE_AND_CHECK,
  SETUP_TITLES,
  STEPS_HEADINGS
} from '../../src/lib/copy/setup.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';
import { SESSION_COOKIE, guardedRow, showsHeading, styledNotFound, type Kit, type PageCapture } from './rows.ts';

/** How long the page has to render its steps after its heading shows. */
const READY_TIMEOUT_MS = 10_000;

/** How long a press has to find its control, and a write to be answered. */
const WRITE_TIMEOUT_MS = 5_000;

/**
 * Values of Spotify's shape, 32 hexadecimal characters, that no service
 * is ever asked about. The revealed Client secret's stand-in is named and
 * built so the secret scan doesn't read a placeholder as a credential.
 */
const SPOTIFY_ID = '8e256fadc60948f6828d58da0dd0f544';
const SPOTIFY_REVEALED = '0123456789abcdef'.repeat(2);

/** What a hidden Client secret pastes as: the dots the dashboard draws. */
const DOTS = '•'.repeat(32);

/** The redirect address step 4 asks the admin to enter, as a literal. */
const REDIRECT = 'http://127.0.0.1:3000/callback';

type Operation = 'list_source_tokens' | 'set_source_token' | 'clear_source_token';

function fixturePath(operation: Operation, name: string): string {
  return fileURLToPath(new URL(`./fixtures/${operation}/${name}.json`, import.meta.url));
}

/** Answers every `operation` call `context` makes with the fixture `name`, at `status`. */
async function intercept(context: BrowserContext, operation: Operation, name: string, status = 200): Promise<void> {
  await context.route(`**/api/v1/${operation}`, (route) =>
    route.fulfill({ status, contentType: 'application/json', path: fixturePath(operation, name) })
  );
}

/** A write log for a row's detail line, with every typed value replaced by its length. */
function redacted(log: WriteLog): string {
  return JSON.stringify(log.writes, (key, value: unknown) =>
    typeof value === 'string' && ['token', 'client_id', 'client_secret'].includes(key) ? `<${value.length} characters>` : value
  );
}

/** Every write request a page sends, by operation, with its parsed body. */
interface WriteLog {
  writes: { operation: string; body: unknown }[];
}

function logWrites(context: BrowserContext): WriteLog {
  const log: WriteLog = { writes: [] };
  context.on('request', (request: Request) => {
    const match = /\/api\/v1\/(set_source_token|clear_source_token)$/.exec(request.url());
    if (match === null || request.method() !== 'POST') return;
    let body: unknown = null;
    try {
      body = JSON.parse(request.postData() ?? '');
    } catch {
      body = request.postData();
    }
    log.writes.push({ operation: match[1], body });
  });
  return log;
}

/**
 * Opens `service`'s setup page, signing in as the admin first, and waits
 * for its steps.
 */
async function openSetup(
  kit: Kit,
  context: BrowserContext,
  service: keyof typeof SETUP_TITLES
): Promise<{ page: Page; status: number | null; ready: boolean }> {
  await kit.signIn(context, 'admin');
  const arrival = await kit.visit(context, `set-up?service=${service}`);
  const shown = await showsHeading(arrival.page, SETUP_TITLES[service]);
  const steps = await arrival.page
    .getByRole('heading', { level: 2, name: STEPS_HEADINGS[service], exact: true })
    .waitFor({ timeout: READY_TIMEOUT_MS })
    .then(() => true)
    .catch(() => false);
  return { page: arrival.page, status: arrival.status, ready: arrival.status === 200 && shown && steps };
}

/**
 * Opens Spotify's setup page for a row whose save the server refuses on
 * purpose. Chromium logs every 4xx fetch as a console error, and the
 * harness's console sweep, which `Kit.visit` enrolls a page in, has no
 * way for a page module to forgive one. So this page stays out of the
 * sweep and keeps its own: `unexpected` lists every console error but the
 * one failed load of `set_source_token`, and a row fails on any.
 */
async function openRefusedSetup(
  kit: Kit,
  context: BrowserContext
): Promise<{ page: Page; ready: boolean; unexpected: () => string[] }> {
  await kit.signIn(context, 'admin');
  const page = await context.newPage();
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(`${msg.text()} (${msg.location().url})`);
  });
  page.on('pageerror', (err) => errors.push(err.message));
  const response = await page.goto(new URL('set-up?service=spotify', kit.base).href, { waitUntil: 'load' });
  const shown = await showsHeading(page, SETUP_TITLES.spotify);
  const expected = /^Failed to load resource: the server responded with a status of 40[03] \(.*\/api\/v1\/set_source_token\)$/;
  return { page, ready: response?.status() === 200 && shown, unexpected: () => errors.filter((text) => !expected.test(text)) };
}

/** Types Spotify's two values and presses "Save and check". */
async function fillSpotify(page: Page, secret: string): Promise<void> {
  await page.getByLabel(FIELD_LABELS.client_id, { exact: true }).fill(SPOTIFY_ID, { timeout: WRITE_TIMEOUT_MS });
  await page.getByLabel(FIELD_LABELS.client_secret, { exact: true }).fill(secret, { timeout: WRITE_TIMEOUT_MS });
  await page.getByRole('button', { name: SAVE_AND_CHECK, exact: true }).click({ timeout: WRITE_TIMEOUT_MS });
}

/** The text of the field note `label`'s input names in `aria-describedby`, and whether the input is marked invalid. */
async function fieldNote(page: Page, label: string): Promise<{ note: string; invalid: string | null }> {
  const input = page.getByLabel(label, { exact: true });
  const described = (await input.getAttribute('aria-describedby', { timeout: WRITE_TIMEOUT_MS })) ?? '';
  const note = described === '' ? '' : ((await page.locator(`[id="${described}"]`).textContent()) ?? '').trim();
  return { note, invalid: await input.getAttribute('aria-invalid') };
}

/** The tag, role, and heading text of each of `main`'s children, in order: the page's landmark order. */
async function landmarks(page: Page): Promise<string[]> {
  return page.locator('main').evaluate((main) =>
    [...main.children].map((child) => {
      const role = child.getAttribute('role');
      const heading = child.querySelector('h2')?.textContent?.trim();
      const kind = child.tagName.toLowerCase() + (role ? `[${role}]` : '') + (child.classList.contains('rounded-box') ? '.panel' : '');
      return heading ? `${kind}:h2` : kind;
    })
  );
}

/** Every row this module reports, as `rendered_setup_test.go` lists them. */
export async function setupRows(kit: Kit): Promise<void> {
  // The one static route reads its source from the query: Discogs's
  // page boots with Discogs's title over the real server.
  await guardedRow(kit, 'setup/boots', async (context) => {
    await kit.signIn(context, 'admin');
    const arrival = await kit.visit(context, 'set-up?service=discogs');
    const heading = SETUP_TITLES.discogs;
    const shown = await showsHeading(arrival.page, heading);
    const title = await arrival.page.title();
    const want = pageTitle(heading, kit.siteName);
    return {
      fixture: arrival.status === 200,
      property: shown && title === want,
      detail: `status ${arrival.status}; heading ${JSON.stringify(heading)} shown ${shown}; title ${JSON.stringify(title)}, want ${JSON.stringify(want)}`
    };
  });

  await guardedRow(kit, 'setup/non-admin', async (context) => {
    await kit.signIn(context, 'member');
    const arrival = await kit.visit(context, 'set-up?service=discogs', true);
    const notFound = await styledNotFound(kit, arrival, TITLES.notFound);
    const signedIn = (await context.cookies()).some((c) => c.name === SESSION_COOKIE);
    return { fixture: signedIn, property: notFound.ok, detail: `member session ${signedIn}; ${notFound.detail}` };
  });

  // A service the server's list omits has no setup page: over a
  // list_source_tokens answer that names Discogs alone, Spotify's page is
  // the not-found state. Only list_source_tokens is intercepted.
  await guardedRow(kit, 'setup/unlisted-service', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-discogs-not-set-up');
    await kit.signIn(context, 'admin');
    const arrival = await kit.visit(context, 'set-up?service=spotify');
    const notFound = await showsHeading(arrival.page, TITLES.notFound);
    const leaked = await arrival.page.getByText(SETUP_TITLES.spotify).count();
    return {
      fixture: arrival.status === 200,
      property: notFound && leaked === 0,
      detail: `status ${arrival.status}; not-found heading ${notFound}; Spotify title rendered ${leaked} times`
    };
  });

  // Over a fixture whose sign-in is too old, the sign-in alert shows
  // before the first step, so the admin signs in before doing the work.
  await guardedRow(kit, 'setup/stale-asks-first', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-stale');
    const { page, ready } = await openSetup(kit, context, 'spotify');
    const order = await page.evaluate((head) => {
      const alert = [...document.querySelectorAll('main .alert')].find((el) => el.textContent?.includes(head));
      const firstStep = document.querySelector('main ol li');
      if (!alert || !firstStep) return 'missing';
      return alert.compareDocumentPosition(firstStep) & Node.DOCUMENT_POSITION_FOLLOWING ? 'before' : 'after';
    }, FRESH_HEAD);
    const link = await page.locator('main .alert').getByRole('link').getAttribute('href').catch(() => null);
    return {
      fixture: ready,
      property: order === 'before' && link !== null && new URL(link, page.url()).href === new URL('login', kit.base).href,
      detail: `alert ${order} the first step; sign-in link ${link}`
    };
  });

  // Pasting the hidden dots as the secret shows the dots error at the
  // field, and nothing is sent.
  await guardedRow(kit, 'setup/dots-stay-in-the-browser', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    await intercept(context, 'set_source_token', 'setup-spotify-saved');
    const log = logWrites(context);
    const { page, ready } = await openSetup(kit, context, 'spotify');
    await fillSpotify(page, DOTS);
    await page.waitForTimeout(250);
    const { note, invalid } = await fieldNote(page, FIELD_LABELS.client_secret);
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    return {
      fixture: ready,
      property: note === DOTS_ERROR && invalid === 'true' && focused === 'spotify-client-secret' && log.writes.length === 0,
      detail: `secret note ${JSON.stringify(note)}; aria-invalid ${invalid}; focused #${focused}; writes ${redacted(log)}`
    };
  });

  // A 31-character secret shows the field's own hint as its error, and
  // nothing is sent.
  await guardedRow(kit, 'setup/wrong-shape-stays-in-the-browser', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    await intercept(context, 'set_source_token', 'setup-spotify-saved');
    const log = logWrites(context);
    const { page, ready } = await openSetup(kit, context, 'spotify');
    await fillSpotify(page, SPOTIFY_REVEALED.slice(1));
    await page.waitForTimeout(250);
    const { note, invalid } = await fieldNote(page, FIELD_LABELS.client_secret);
    const idNote = await fieldNote(page, FIELD_LABELS.client_id);
    const errorInk = await page.locator('#spotify-client-secret-error').evaluate((el) => el.classList.contains('text-ink-error'));
    return {
      fixture: ready,
      property:
        note === FIELD_HINTS.client_secret &&
        invalid === 'true' &&
        errorInk &&
        idNote.invalid === null &&
        log.writes.length === 0,
      detail: `secret note ${JSON.stringify(note)} in error ink ${errorInk}; aria-invalid ${invalid}; Client ID aria-invalid ${idNote.invalid}; writes ${redacted(log)}`
    };
  });

  // A service's refusal shows the error alert above the fields, with the
  // typed values kept.
  await guardedRow(kit, 'setup/refused', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    await intercept(context, 'set_source_token', 'setup-refused', 400);
    const log = logWrites(context);
    const { page, ready, unexpected } = await openRefusedSetup(kit, context);
    await fillSpotify(page, SPOTIFY_REVEALED);
    const alert = page.locator('main [role="alert"]');
    const shown = await alert
      .waitFor({ timeout: WRITE_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const head = shown ? ((await alert.locator('p').first().textContent()) ?? '').trim() : '';
    const above = await page.evaluate(() => {
      const a = document.querySelector('main [role="alert"]');
      const form = document.querySelector('main form');
      return a !== null && form !== null && (a.compareDocumentPosition(form) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
    });
    const kept = await page.getByLabel(FIELD_LABELS.client_id, { exact: true }).inputValue();
    const body = log.writes[0]?.body;
    return {
      fixture: ready && log.writes.length === 1,
      property:
        head === REFUSED_HEADS.spotify &&
        above &&
        unexpected().length === 0 &&
        kept === SPOTIFY_ID &&
        JSON.stringify(body) === JSON.stringify({ source: 'spotify', values: { client_id: SPOTIFY_ID, client_secret: SPOTIFY_REVEALED } }),
      detail: `alert head ${JSON.stringify(head)}; above the fields ${above}; Client ID kept ${JSON.stringify(kept)}; writes ${redacted(log)}; other console errors ${JSON.stringify(unexpected())}`
    };
  });

  // A save the server refuses for a too-old sign-in shows the sign-in
  // alert above the fields and keeps both typed values.
  await guardedRow(kit, 'setup/reauthenticate-keeps-values', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    await intercept(context, 'set_source_token', 'setup-reauthenticate', 403);
    const { page, ready, unexpected } = await openRefusedSetup(kit, context);
    await fillSpotify(page, SPOTIFY_REVEALED);
    const alert = page.locator('main [role="alert"]');
    const head = await alert
      .locator('p')
      .first()
      .textContent({ timeout: WRITE_TIMEOUT_MS })
      .then((t) => (t ?? '').trim())
      .catch(() => '');
    const link = await alert.getByRole('link').getAttribute('target').catch(() => null);
    const id = await page.getByLabel(FIELD_LABELS.client_id, { exact: true }).inputValue();
    const secret = await page.getByLabel(FIELD_LABELS.client_secret, { exact: true }).inputValue();
    return {
      fixture: ready,
      property:
        head === FRESH_HEAD && link === '_blank' && id === SPOTIFY_ID && secret === SPOTIFY_REVEALED && unexpected().length === 0,
      detail: `alert head ${JSON.stringify(head)}; sign-in link target ${link}; values kept ${id === SPOTIFY_ID} and ${secret === SPOTIFY_REVEALED}; other console errors ${JSON.stringify(unexpected())}`
    };
  });

  // The service's yes returns to "Covers and photos", naming Spotify.
  await guardedRow(kit, 'setup/saved-returns', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    await intercept(context, 'set_source_token', 'setup-spotify-saved');
    const { page, ready } = await openSetup(kit, context, 'spotify');
    await fillSpotify(page, SPOTIFY_REVEALED);
    const landed = await page
      .waitForURL(/covers-and-photos/, { timeout: WRITE_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const url = new URL(page.url());
    const at = url.pathname + url.search;
    return {
      fixture: ready,
      property: landed && at === '/rendered/covers-and-photos?connected=spotify',
      detail: `landed ${landed} at ${at}`
    };
  });

  // With a token saved, "Remove token" posts the source alone and
  // returns to "Covers and photos"; with none saved, it isn't offered.
  await guardedRow(kit, 'setup/remove-token', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-saved');
    await intercept(context, 'clear_source_token', 'setup-spotify-cleared');
    const log = logWrites(context);
    const { page, ready } = await openSetup(kit, context, 'spotify');
    await page.getByRole('button', { name: REMOVE_TOKEN, exact: true }).click({ timeout: WRITE_TIMEOUT_MS });
    const landed = await page
      .waitForURL(/covers-and-photos/, { timeout: WRITE_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const url = new URL(page.url());
    const unsaved = await kit.visit(context, 'set-up?service=discogs');
    await showsHeading(unsaved.page, SETUP_TITLES.discogs);
    const offered = await unsaved.page.getByRole('button', { name: REMOVE_TOKEN, exact: true }).count();
    return {
      fixture: ready,
      property:
        JSON.stringify(log.writes) === JSON.stringify([{ operation: 'clear_source_token', body: { source: 'spotify' } }]) &&
        landed &&
        url.pathname + url.search === '/rendered/covers-and-photos' &&
        offered === 0,
      detail: `writes ${redacted(log)}; landed ${landed} at ${url.pathname + url.search}; Remove token on an unsaved page ${offered}`
    };
  });

  // A saved token is never read back: each field starts empty.
  await guardedRow(kit, 'setup/never-filled', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-saved');
    const { page, ready } = await openSetup(kit, context, 'spotify');
    const saved = await page.getByRole('button', { name: REMOVE_TOKEN, exact: true }).count();
    const filled = await page.locator('main form input').evaluateAll((inputs) => inputs.map((input) => (input as HTMLInputElement).value));
    // The secret stays a password field that password managers are told to leave alone.
    const secret = await page.getByLabel(FIELD_LABELS.client_secret, { exact: true }).evaluate((input) => ({
      type: input.getAttribute('type'),
      ignored: ['data-1p-ignore', 'data-lpignore', 'data-bwignore', 'data-protonpass-ignore'].every((name) => input.hasAttribute(name))
    }));
    return {
      fixture: ready && saved === 1 && filled.length === 2,
      property: filled.every((value) => value === '') && secret.type === 'password' && secret.ignored,
      detail: `Remove token shown ${saved}; field values ${JSON.stringify(filled)}; secret field ${JSON.stringify(secret)}`
    };
  });

  // Dots in a field no service hides, the Discogs token, take the
  // field's hint as their error, not the Spotify secret's dots line, and
  // nothing is sent.
  await guardedRow(kit, 'setup/dots-only-where-masked', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-discogs-not-set-up');
    await intercept(context, 'set_source_token', 'setup-spotify-saved');
    const log = logWrites(context);
    const { page, ready } = await openSetup(kit, context, 'discogs');
    await page.getByLabel(FIELD_LABELS.token, { exact: true }).fill(DOTS, { timeout: WRITE_TIMEOUT_MS });
    await page.getByRole('button', { name: SAVE_AND_CHECK, exact: true }).click({ timeout: WRITE_TIMEOUT_MS });
    await page.waitForTimeout(250);
    const { note, invalid } = await fieldNote(page, FIELD_LABELS.token);
    return {
      fixture: ready,
      property: note === FIELD_HINTS.token && invalid === 'true' && log.writes.length === 0,
      detail: `token note ${JSON.stringify(note)}; aria-invalid ${invalid}; writes ${redacted(log)}`
    };
  });

  // After a save refused for an old sign-in, an admin who signs in again
  // in another tab and comes back finds the sign-in alert gone.
  await guardedRow(kit, 'setup/recheck-clears-sign-in', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    await intercept(context, 'set_source_token', 'setup-reauthenticate', 403);
    const { page, ready, unexpected } = await openRefusedSetup(kit, context);
    await fillSpotify(page, SPOTIFY_REVEALED);
    const before = await page
      .getByText(FRESH_HEAD, { exact: true })
      .waitFor({ timeout: WRITE_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    // The admin left from the alert's own link, so it holds focus.
    await page.locator('[data-sign-in-alert] a').focus({ timeout: WRITE_TIMEOUT_MS });
    // The first read answered fresh, so the recheck reads the same fixture's
    // fresh sign-in. Headless Chromium reports the page visible.
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    const gone = await page
      .getByText(FRESH_HEAD, { exact: true })
      .waitFor({ state: 'detached', timeout: WRITE_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    return {
      fixture: ready && before,
      property: gone && focused === 'spotify-client-id' && unexpected().length === 0,
      detail: `sign-in alert shown ${before}, gone after the recheck ${gone}; focused #${focused}; other console errors ${JSON.stringify(unexpected())}`
    };
  });

  // Copy puts the redirect address on the clipboard and reads "Copied".
  await guardedRow(kit, 'setup/copy-button', async (context) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    const { page, ready } = await openSetup(kit, context, 'spotify');
    const field = await page.getByLabel('the redirect address', { exact: true }).inputValue();
    const button = page.getByRole('button', { name: 'Copy the redirect address', exact: true });
    await button.click({ timeout: WRITE_TIMEOUT_MS });
    // The label changes once the clipboard write resolves, after the click returns.
    await page
      .waitForFunction((want) => document.querySelector('main .join button')?.textContent?.trim() === want, `${COPIED_VALUE} the redirect address`, {
        timeout: WRITE_TIMEOUT_MS
      })
      .catch(() => undefined);
    // The name follows the label, so the button is read by place, not by its old name.
    const label = ((await page.locator('main .join button').textContent()) ?? '').trim();
    const clipboard = await page.evaluate(() => navigator.clipboard.readText());
    return {
      fixture: ready && field === REDIRECT,
      property: clipboard === REDIRECT && label === `${COPIED_VALUE} the redirect address`,
      detail: `field ${JSON.stringify(field)}; clipboard ${JSON.stringify(clipboard)}; button reads ${JSON.stringify(label)}`
    };
  });

  // Every link that leaves dubplate opens a new tab, carries `noopener`,
  // and tells a screen reader so, on both pages.
  await guardedRow(kit, 'setup/leaving-links', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    const found: { service: string; href: string; rel: string | null; hidden: string }[] = [];
    await kit.signIn(context, 'admin');
    let ready = true;
    for (const service of ['spotify', 'discogs'] as const) {
      const { page } = await kit.visit(context, `set-up?service=${service}`);
      ready &&= await showsHeading(page, SETUP_TITLES[service]);
      const links = await page.locator('main a[target="_blank"]').evaluateAll((anchors) =>
        anchors.map((a) => ({
          href: a.getAttribute('href') ?? '',
          rel: a.getAttribute('rel'),
          hidden: a.querySelector('.sr-only')?.textContent ?? ''
        }))
      );
      found.push(...links.map((link) => ({ service, ...link })));
    }
    const external = found.filter((link) => link.href.startsWith('https://'));
    return {
      fixture: ready && external.length === 4,
      // The note keeps its leading space, so the name reads "dashboard (opens in a new tab)".
      property: found.every((link) => link.rel === 'noopener' && link.hidden === ` ${OPENS_IN_NEW_TAB}`),
      detail: `links ${JSON.stringify(found)}`
    };
  });

  // Both pages come from one template: the same parts in the same order.
  await guardedRow(kit, 'setup/one-template', async (context) => {
    await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
    const spotify = await openSetup(kit, context, 'spotify');
    const discogs = await kit.visit(context, 'set-up?service=discogs');
    const discogsShown = await showsHeading(discogs.page, SETUP_TITLES.discogs);
    const a = await landmarks(spotify.page);
    const b = await landmarks(discogs.page);
    const want = ['nav', 'h1', 'p', 'div.panel', 'section:h2', 'section:h2'];
    return {
      fixture: spotify.ready && discogsShown,
      property: JSON.stringify(a) === JSON.stringify(want) && JSON.stringify(b) === JSON.stringify(want),
      detail: `Spotify ${JSON.stringify(a)}; Discogs ${JSON.stringify(b)}; want ${JSON.stringify(want)}`
    };
  });
}

/**
 * Stands Spotify's page up over the `list_source_tokens` fixture
 * `tokens`, then runs `act` on it, for one capture state.
 */
async function arrangeSetup(
  context: BrowserContext,
  kit: Kit,
  service: keyof typeof SETUP_TITLES,
  tokens: string,
  act?: (page: Page) => Promise<boolean>
): Promise<{ page: Page; ok: boolean; detail: string }> {
  await intercept(context, 'list_source_tokens', tokens);
  const { page, status, ready } = await openSetup(kit, context, service);
  const acted = act === undefined ? true : await act(page).catch(() => false);
  return { page, ok: ready && acted, detail: `status ${status}; steps ready ${ready}; acted ${acted}; list_source_tokens from ${tokens}.json` };
}

/**
 * The pages' own capture-matrix states, as `rendered_setup_test.go` lists
 * them: the mockup's five setup scenes.
 */
export const setupCaptures: PageCapture[] = [
  {
    id: 'setup-spotify',
    arrange: (context, kit) => arrangeSetup(context, kit, 'spotify', 'setup-spotify-not-set-up')
  },
  {
    id: 'setup-spotify-stale',
    arrange: (context, kit) =>
      arrangeSetup(context, kit, 'spotify', 'setup-spotify-stale', async (page) =>
        page.getByText(FRESH_HEAD, { exact: true }).isVisible()
      )
  },
  {
    id: 'setup-spotify-dots',
    arrange: async (context, kit) => {
      await intercept(context, 'set_source_token', 'setup-spotify-saved');
      return arrangeSetup(context, kit, 'spotify', 'setup-spotify-not-set-up', async (page) => {
        await fillSpotify(page, DOTS);
        return page.getByText(DOTS_ERROR, { exact: true }).isVisible();
      });
    }
  },
  {
    id: 'setup-spotify-refused',
    arrange: async (context, kit) => {
      await intercept(context, 'list_source_tokens', 'setup-spotify-not-set-up');
      await intercept(context, 'set_source_token', 'setup-refused', 400);
      const { page, ready, unexpected } = await openRefusedSetup(kit, context);
      const shown = await fillSpotify(page, SPOTIFY_REVEALED)
        .then(() => page.getByText(REFUSED_HEADS.spotify, { exact: true }).waitFor({ timeout: WRITE_TIMEOUT_MS }))
        .then(() => true)
        .catch(() => false);
      // The capture shows the page, not the focus ring the refusal moved to its alert.
      await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      const others = unexpected();
      return {
        page,
        ok: ready && shown && others.length === 0,
        detail: `steps ready ${ready}; refusal shown ${shown}; other console errors ${JSON.stringify(others)}`
      };
    }
  },
  {
    id: 'setup-discogs',
    arrange: (context, kit) => arrangeSetup(context, kit, 'discogs', 'setup-discogs-not-set-up')
  }
];
