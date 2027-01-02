/**
 * The rendered leg's browser half. `cmd/dubplate-server/rendered_test.go`
 * serves the real shell on loopback, runs this script under its own
 * deadline, and judges every row against the manifest it holds: this
 * script owns the browser work only. Each row is one JSON line on stdout
 * (`id`, the fixture-state result, the property's result, a detail
 * string); a row never reports a property it could not first stand up
 * the fixture state for.
 *
 * Page-level failures are not rows. A browser that does not launch, a
 * server that does not answer, a page outside 2xx, a page whose final URL
 * differs from the one requested, a page that never boots, and any Content
 * Security Policy violation or console error each end the run with exit
 * status 1 and a message naming the state.
 *
 * Environment: `DUBPLATE_RENDERED_BASE_URL`, the served app's base (the
 * owned prefix with a trailing slash); `DUBPLATE_RENDERED_REQUEST_LOG`,
 * the URL of the Go side's log of every request the server received;
 * `DUBPLATE_RENDERED_BRANDING_BASE_URL` and
 * `DUBPLATE_RENDERED_OPERATOR_BASE_URL`, G7's two extra fixture
 * servers; and `DUBPLATE_RENDERED_BRANDING_PRIMARY` and
 * `DUBPLATE_RENDERED_OPERATOR_PRIMARY`, the `--color-primary` values
 * those two fixtures declare. `DUBPLATE_RENDERED_PART` names the half of
 * the leg to run: `rows` for `TestRendered`, every row but the capture
 * matrix's, or `captures` for `TestRenderedCaptures`, the matrix and the
 * input heights measured during it. `engines` is `TestRenderedEngines`'s
 * part: the rows that also run in Firefox and WebKit.
 * `DUBPLATE_RENDERED_ONLY` takes its place for a run of one page module
 * alone. `DUBPLATE_RENDERED_ENGINE` names the browser, Chromium when unset,
 * and `DUBPLATE_RENDERED_WS` the Playwright server that runs it, when it
 * isn't this machine's own.
 */
import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { chromium, firefox, webkit } from 'playwright';
import type { Browser, BrowserContext, Cookie, Locator, Page, Request as PlaywrightRequest, Response as PlaywrightResponse } from 'playwright';
import { decodePNG, pixelHex, pixelRGBA } from './png.ts';
import {
  ADD_MEMBER_LABELS,
  ADD_MEMBER_SUBMIT,
  API_DETAILS,
  API_REFUSALS,
  AUTH_OUTCOMES,
  CONFIRM_CANCEL,
  CONFIRM_DEMOTE,
  CONFIRM_REMOVE,
  CONTINUE_LINK,
  CROSS_ORIGIN_REFUSED,
  EMAIL_ADDRESS_LABEL,
  GENERIC_FAILURE,
  INTERSTITIAL_CONTROL,
  LIST_REFRESH_FAILED,
  LOADING,
  LINK_TOKEN_MISSING,
  LOGIN_SUBLINE,
  NETWORK_FAILURE,
  OPENS_IN_NEW_TAB,
  REAUTH_SIGN_IN,
  RETRY_CONTROL,
  MEMBERS_EMPTY_STATE,
  SENT_ESCAPE_HATCH,
  SERVER_SETTINGS_LINK,
  SETTING_APPLY,
  SETTING_INVALID_VALUE,
  SETTING_SENSITIVITIES,
  SIGN_IN_PAGE_LINK,
  SIGN_OUT_CONTROL,
  TITLES,
  addedMemberLine,
  confirmDemoteLine,
  confirmRemoveLine,
  demoteControlLabel,
  environmentValueLine,
  nextStartLine,
  removeControlLabel,
  removedMemberLine,
  resetSettingLabel,
  saveSettingLabel,
  settingResetLine,
  settingSavedLine,
  unknownAddressLine
} from '../../src/lib/copy/deck.ts';
import { MEMBER_STATE } from '../../src/lib/copy/memberstate.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';
import { UPLOAD_TITLE } from '../../src/lib/copy/upload.ts';
import { ICONS, type IconName } from '../../src/lib/icons.ts';
import { albumsRows } from './albums.ts';
import { albumsAdminRows } from './albums-admin.ts';
import { playlistsRows } from './playlists.ts';
import { appPasswordsCaptures, appPasswordsRows } from './app-passwords.ts';
import { adminPlaybackCaptures, adminPlaybackRows } from './admin-playback.ts';
import { shareCaptures, shareRows } from './share.ts';
import { coversCaptures, coversRows } from './covers.ts';
import { headerRows, nameMenuRow, themeMenuRow } from './header.ts';
import { interactionRows, type OpenSpecimens } from './interaction.ts';
import { picturesCaptures, picturesRows } from './pictures.ts';
import { WAITING } from '../../src/lib/copy/waiting.ts';
import { afterFrames, guardedRow, held, json, openNameMenu, printedFrame, shadowGeometry, showsHeading, type Arrival, type Kit, type PageCapture } from './rows.ts';
import { reportRows } from './report.ts';
import { setupCaptures, setupRows } from './setup.ts';
import { uploadCaptures, uploadRows } from './upload.ts';
import { waitingRows } from './waiting.ts';

const ENGINES = { chromium, firefox, webkit };

type Engine = keyof typeof ENGINES;

/** How long a hydrated page has to show its declared `h1`. */
const BOOT_TIMEOUT_MS = 10_000;

const THEME_COOKIE = '__Host-dubplate_theme';

/** A state that ends the run: the message names it. */
class Refusal extends Error {}

interface Row {
  id: string;
  fixture: boolean;
  property: boolean;
  detail: string;
}

interface Violation {
  directive: string;
  blocked: string;
}

/** One page load, and every problem the browser reported for it. */
interface Visit {
  url: string;
  page: Page;
  consoleErrors: string[];
  /** Read before the page's context closes; empty for a JavaScript-disabled page. */
  violations: Violation[];
  /**
   * The one URL the page loads on purpose to be blocked by `img-src`:
   * the final sweep forgives that violation and its console report,
   * and nothing else.
   */
  expectedBlock: string | null;
  /**
   * True on a visit that deliberately posts to `request-link` or
   * `consume-link` and reads a non-2xx answer: Chromium logs "Failed
   * to load resource: the server responded with a status of NNN" for
   * any such fetch response regardless of whether the page's own code
   * handles it, so the auth rows' many intentional 4xx/5xx answers
   * would otherwise each end the whole run.
   */
  expectsAuthErrorStatus: boolean;
  /**
   * True on a visit that deliberately navigates client-side to a path
   * no route matches: SvelteKit's own client router logs its "Not
   * found: <path>" error to the console before rendering `+error.svelte`,
   * regardless of the page's own code.
   */
  expectsRouterNotFound: boolean;
}

/**
 * A document the unauthenticated fixture serves, and the `h1` text it
 * shows once the client boots: `ssr = false` leaves the prerendered body
 * empty, so the heading is the proof that hydration ran.
 */
interface ServedPage {
  name: string;
  path: string;
  heading: string;
}

// Populated in `namePages`, once the fixture site name is in hand: the
// login page's own heading is the group's name, and the interstitial's
// shared boot heading is the deck's own refused-state title, since
// every row that opens it with no token lands there.
const PAGES: ServedPage[] = [
  { name: 'login', path: 'login', heading: '' },
  { name: 'login-link', path: 'login/link', heading: '' }
];

/**
 * First paint per theme cookie and emulated preference. Every expected
 * pixel is base-100 of the palette the stamp should select, quoted from
 * docs/specs/2026-09-24-visual-identity-design.md: `label`
 * `#f4ead3` and `label-night` `#1c1916` ("Themes"). With no cookie the
 * `system` stamp follows the preference; a cookie pins its palette
 * under either preference.
 */
const FIRST_PAINT: {
  cookie: 'label' | 'label-night' | null;
  scheme: 'light' | 'dark';
  stamp: string;
  paint: string;
}[] = [
  { cookie: null, scheme: 'light', stamp: 'dubplate-system', paint: '#f4ead3' },
  { cookie: null, scheme: 'dark', stamp: 'dubplate-system', paint: '#1c1916' },
  { cookie: 'label', scheme: 'light', stamp: 'dubplate-label', paint: '#f4ead3' },
  { cookie: 'label', scheme: 'dark', stamp: 'dubplate-label', paint: '#f4ead3' },
  { cookie: 'label-night', scheme: 'light', stamp: 'dubplate-label-night', paint: '#1c1916' },
  { cookie: 'label-night', scheme: 'dark', stamp: 'dubplate-label-night', paint: '#1c1916' }
];

// Records every securitypolicyviolation event from the document's first
// script onward. An init script runs before any page script and outside
// the page's CSP, so the listener cannot itself be blocked.
const VIOLATION_RECORDER = `
  window.__renderedViolations = [];
  document.addEventListener('securitypolicyviolation', (e) => {
    window.__renderedViolations.push({ directive: e.effectiveDirective, blocked: e.blockedURI });
  });
`;

/** The off-origin image the listener row injects for `img-src` to block. */
const LISTENER_PROBE = 'https://example.test/rendered-probe.png';

/** One key of the production registry: its key, its description, and its sensitivity's wire name. */
interface SettingKey {
  key: string;
  description: string;
  sensitivity: keyof typeof SETTING_SENSITIVITIES;
}

/** The endpoints and fixture values the Go test hands the script. */
interface Endpoints {
  base: string;
  requestLog: string;
  brandingBase: string;
  operatorBase: string;
  brandingPrimary: string;
  operatorPrimary: string;
  /** `DUBPLATE_SITE_NAME`, carrying `"`, `<`, and `&`, so a page that rendered it unescaped would leave a stray element behind. */
  siteName: string;
  /** The fixture roster admin's display name, carrying `<` the same way. */
  adminDisplayName: string;
  /** A real minted link for the fixture admin, spent by the token-ordering row. */
  loginLinkOrdering: string;
  /** A second, distinct real minted link for the fixture admin, spent by the `signed_in` state-table row. */
  loginLinkSignedIn: string;
  /** A real minted link for the fixture admin, spent by the add-member row. */
  membersAddLink: string;
  /** A real minted link for the fixture member, spent by the non-admin row. */
  membersNonAdminLink: string;
  /**
   * A real minted link for the fixture admin, spent once to seed the
   * header's own rows (the theme menu and the members-page focus walk),
   * which then reuse the session cookie it establishes across contexts
   * rather than spending a consumption each.
   */
  membersHeaderLink: string;
  /**
   * The capture matrix's own on-demand mint endpoint (`mintServer`,
   * `rendered_test.go`): a POST `{ "kind": "admin" | "member" }`
   * answers `{ "url": "..." }`, a freshly minted, single-use link.
   */
  captureMintURL: string;
  /** A minted link for the fixture admin, never consumed: the capture matrix's `interstitial/ready` state, shared by its ten cells. */
  captureInterstitialReadyLink: string;
  /**
   * The capture matrix's roster reset endpoint (`rosterResetServer`,
   * `rendered_test.go`): a POST writes the fixture roster back to the
   * baseline the first POST recorded and answers `{ "members": n }`,
   * the baseline's member count.
   */
  captureRosterResetURL: string;
  /** Every key the production registry holds, as the Go host read it from the registry itself. */
  settingKeys: SettingKey[];
}

/**
 * The fixture roster's own addresses (`renderedEnviron`,
 * `cmd/dubplate-server/rendered_test.go`): the admin, the member, and
 * one address the roster does not carry at all.
 */
const ADMIN_ADDRESS = 'admin@example.test';
const MEMBER_ADDRESS = 'member@example.test';
const UNKNOWN_ADDRESS = 'stranger@example.test';

/**
 * An address a browser's `type="email"` constraint validation admits
 * (its local part is any run of `[a-zA-Z0-9.!#$%&'*+/=?^_\`{|}~-]`,
 * which does not forbid a repeated `.`) but Go's `net/mail.ParseAddress`
 * refuses (RFC 5322 dot-atom text forbids an empty atom between two
 * dots: `mail.ParseAddress("a..b@example.test")` answers `mail: missing
 * '@' or angle-addr`, measured against `go1.27.1`). So `invalid_address`
 * is a real answer here, not a fulfilled one.
 */
const INVALID_ADDRESS = 'a..b@example.test';

const visits: Visit[] = [];

function requiredEnv(name: string): string {
  const value = process.env[name];
  if (!value) throw new Refusal(`${name} is not set; the rendered leg runs only under its Go test`);
  return value;
}

/**
 * The owned prefix every request to the main fixture server must stay
 * under, and how far into its request log the last reported row read.
 * Set by `inBrowser`, before any page opens.
 */
let prefixWatch: { log: string; prefix: string; seen: number } | null = null;

/**
 * Writes `row`, failing it when any request the server logged since the
 * previous row left the owned prefix: a stray URL in any sink (a
 * `location` write, `window.open`, a dependency's own fetch) reaches the
 * log whichever code path built it, which a source scan cannot promise.
 *
 * Chromium probes the origin's own `/favicon.ico`, outside any owned
 * prefix, whenever a document declares no icon link (the
 * `head/no-favicon-ico` row establishes this). A row whose page has no
 * HTML head at all, the server's plain-text 404, passes
 * `faviconProbeExpected` so that one probe is not read as a leak; every
 * other row still fails on it.
 */
async function report(row: Row, { faviconProbeExpected = false }: { faviconProbeExpected?: boolean } = {}): Promise<void> {
  if (prefixWatch !== null) {
    const records = await requestLog(prefixWatch.log);
    const watch = prefixWatch;
    const outside = records
      .slice(watch.seen)
      .filter((r) => !r.path.startsWith(watch.prefix) && !(faviconProbeExpected && r.path === '/favicon.ico'));
    watch.seen = records.length;
    if (outside.length > 0) {
      row = { ...row, property: false, detail: `${row.detail}; requests outside ${watch.prefix}: ${describe(outside)}` };
    }
  }
  process.stdout.write(`${JSON.stringify(row)}\n`);
}

function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/** The engine `DUBPLATE_RENDERED_ENGINE` names, Chromium when it is unset. */
function engineName(): Engine {
  const name = process.env.DUBPLATE_RENDERED_ENGINE ?? 'chromium';
  if (!Object.hasOwn(ENGINES, name)) throw new Error(`DUBPLATE_RENDERED_ENGINE=${name} names no engine; it is one of ${Object.keys(ENGINES).join(', ')}`);
  return name as Engine;
}

async function launch(): Promise<Browser> {
  const engine = engineName();
  const server = process.env.DUBPLATE_RENDERED_WS;
  try {
    if (server !== undefined && server !== '') {
      const endpoint = new URL(server);
      endpoint.searchParams.set('browser', engine);
      return await ENGINES[engine].connect(endpoint.href);
    }
    // The "chromium" channel runs Playwright's own full Chromium in new
    // headless mode. The default headless shell never requests a
    // favicon, so a favicon row under it would pass on nothing.
    return await ENGINES[engine].launch(engine === 'chromium' ? { channel: 'chromium' } : {});
  } catch (err) {
    const text = message(err);
    if (text.includes("Executable doesn't exist at")) {
      throw new Refusal(
        `the browser did not launch: Playwright's ${engine} is not installed; run \`npx --prefix web playwright install ${engine}\`\n${text}`
      );
    }
    throw new Refusal(`the browser did not launch: ${text}`);
  }
}

/**
 * Opens a new page of `context` for `url` without loading it, and tracks
 * it for the run's final console and policy sweep ({@link refuseUnclean}).
 */
async function track(context: BrowserContext, url: string): Promise<Visit> {
  const page = await context.newPage();
  const visit: Visit = {
    url,
    page,
    consoleErrors: [],
    violations: [],
    expectedBlock: null,
    expectsAuthErrorStatus: false,
    expectsRouterNotFound: false
  };
  page.on('console', (msg) => {
    if (msg.type() !== 'error') return;
    visit.consoleErrors.push(`${msg.text()} (${msg.location().url})`);
  });
  page.on('pageerror', (err) => visit.consoleErrors.push(err.message));
  visits.push(visit);
  return visit;
}

/**
 * Opens `path` under the base URL in a new page of `context`, refusing
 * a server that does not answer, a status outside 2xx, and a final URL
 * that differs from the one requested (a redirect the harness would
 * otherwise follow and judge the wrong page by). A mailed link's URL
 * may also settle as {@link withoutLinkToken} gives it, since the client
 * hook removes a token from the address bar as the app starts. Returns
 * the visit and the served document's bytes.
 */
async function open(
  context: BrowserContext,
  url: string,
  waitUntil: 'load' | 'domcontentloaded'
): Promise<{ visit: Visit; body: string }> {
  const visit = await track(context, url);
  const page = visit.page;

  let response;
  try {
    response = await page.goto(url, { waitUntil });
  } catch (err) {
    throw new Refusal(`${url}: the server does not answer: ${message(err)}`);
  }
  if (response === null) throw new Refusal(`${url}: the server does not answer: no response`);
  const settledOn = page.url() === url || page.url() === withoutLinkToken(url);
  if (response.request().redirectedFrom() !== null || !settledOn) {
    throw new Refusal(`${url}: the final URL ${page.url()} differs from the one requested`);
  }
  if (response.status() < 200 || response.status() > 299) {
    throw new Refusal(`${url}: answered ${response.status()}, outside 2xx`);
  }
  return { visit, body: await response.text() };
}

/**
 * `url` as the client hook leaves it on the link page: a `t` in the
 * query removed, and a fragment that carries `t` removed whole. Written
 * here from record 0082 rather than imported from the hook, so a hook
 * that strips the wrong part fails {@link open}'s settle check.
 */
function withoutLinkToken(url: string): string {
  const u = new URL(url);
  u.searchParams.delete('t');
  if (new URLSearchParams(u.hash.slice(1)).has('t')) u.hash = '';
  return u.href;
}

/** {@link open}, then waits for the page's declared `h1` after hydration. */
async function openBooted(context: BrowserContext, base: string, served: ServedPage): Promise<Visit> {
  const { visit } = await open(context, new URL(served.path, base).href, 'load');
  const heading = visit.page.getByRole('heading', { level: 1, name: served.heading, exact: true });
  try {
    await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
  } catch {
    throw new Refusal(
      `${visit.url}: the page settled without its declared identity (h1 "${served.heading}") within ${BOOT_TIMEOUT_MS}ms; the client did not boot`
    );
  }
  return visit;
}

/**
 * Moves the sequential focus starting point to the top of the document,
 * leaving nothing focused, so the next Tab lands on the first tabbable
 * element. A blur alone leaves the starting point on the blurred
 * element, so a page that holds focus on its heading (or a fragment's
 * target) would start a Tab mid-page; focusing the body and then
 * dropping its tabindex moves the starting point to the document's
 * start.
 */
async function resetFocusStart(page: Page): Promise<void> {
  await page.evaluate(() => {
    (document.activeElement as HTMLElement | null)?.blur();
    const body = document.body;
    const tabindex = body.getAttribute('tabindex');
    body.tabIndex = -1;
    body.focus({ preventScroll: true });
    if (tabindex === null) body.removeAttribute('tabindex');
    else body.setAttribute('tabindex', tabindex);
  });
}

/**
 * How long a row waits for an announcement to land: past the 100ms
 * `announcer.svelte.ts` holds each write back, with room for a slow
 * frame. The announcer's module uses runes, so Node cannot import its
 * constant.
 */
const ANNOUNCE_SETTLE_MS = 300;

/** The two live regions' text, read once the announcer's pending write has landed. */
async function announced(page: Page): Promise<{ text: string; politeness: 'polite' | 'assertive' | 'none' }> {
  await page.waitForTimeout(ANNOUNCE_SETTLE_MS);
  const polite = (await page.locator('#announce-polite').textContent()) ?? '';
  const assertive = (await page.locator('#announce-assertive').textContent()) ?? '';
  return { text: polite || assertive, politeness: polite ? 'polite' : assertive ? 'assertive' : 'none' };
}

async function violations(page: Page): Promise<Violation[]> {
  return page.evaluate(
    () => (window as unknown as { __renderedViolations?: Violation[] }).__renderedViolations ?? []
  );
}

interface LoggedRequest {
  method: string;
  path: string;
  query: string;
  headers: Record<string, string[]>;
}

async function requestLog(url: string): Promise<LoggedRequest[]> {
  const response = await fetch(url);
  if (!response.ok) throw new Refusal(`the request log answered ${response.status}`);
  return (await response.json()) as LoggedRequest[];
}

/**
 * The records logged from index `from` on, polled until one satisfies
 * `until` or `timeoutMs` passes. A browser fetches an icon on its own
 * schedule after the page loads, so no page event marks the moment.
 */
async function logSince(
  url: string,
  from: number,
  until: (r: LoggedRequest) => boolean,
  timeoutMs: number
): Promise<LoggedRequest[]> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const records = (await requestLog(url)).slice(from);
    if (records.some(until) || Date.now() >= deadline) return records;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
}

/** A served document's own stylesheet links (R-5ciii6): matches the Go
 * side's `stylesheetLinkRE` (`cmd/dubplate-server/serve_test.go`). */
const STYLESHEET_LINK_RE = /<link href="([^"]*)" rel="stylesheet">/g;

/** The `<html data-theme="…">` stamp, matched the same way `firstPaintRows` reads it. */
function stampOf(body: string): string {
  return /<html\b[^>]*\sdata-theme="([^"]*)"/.exec(body)?.[1] ?? '(none)';
}

/**
 * G7 and G10's fixture state: the branding and operator stylesheets'
 * own served content, read through the served document's own tier
 * links, never a guessed path.
 */
interface TierState {
  brandingHref: string | null;
  brandingCSS: string;
  operatorHref: string | null;
  operatorCSS: string | null;
}

async function readTierState(context: BrowserContext, base: string): Promise<TierState> {
  const pageURL = new URL('login', base).href;
  const page = await (await context.request.get(pageURL)).text();
  const hrefs = [...page.matchAll(STYLESHEET_LINK_RE)].map((m) => m[1]);
  const brandingHref = hrefs.find((h) => h.endsWith('branding.css')) ?? null;
  const operatorHref = hrefs.find((h) => h.endsWith('operator.css')) ?? null;
  const brandingCSS = brandingHref
    ? await (await context.request.get(new URL(brandingHref, pageURL).href)).text()
    : '';
  const operatorCSS = operatorHref
    ? await (await context.request.get(new URL(operatorHref, pageURL).href)).text()
    : null;
  return { brandingHref, brandingCSS, operatorHref, operatorCSS };
}

/** sRGB bytes read back from a canvas: red, green, blue, alpha. */
type RGBA = [number, number, number, number];

/** The bytes a fully opaque `#rrggbb` literal paints. */
function hexRGBA(hex: string): RGBA {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex);
  if (m === null) throw new Refusal(`${hex} is not a #rrggbb literal`);
  return [parseInt(m[1], 16), parseInt(m[2], 16), parseInt(m[3], 16), 255];
}

function sameRGBA(a: RGBA, b: RGBA): boolean {
  return a.every((byte, i) => byte === b[i]);
}

/**
 * Paints `--color-primary` as the document element resolves it onto a
 * one-pixel canvas under cookie and scheme, and returns the sRGB bytes
 * read back (W12.5): the browser resolves and paints the value, so the
 * page's color syntax is never parsed here. {@link paintedColor} does
 * the painting once the resolved value is in hand.
 */
async function paintedPrimary(
  browser: Browser,
  base: string,
  cookie: 'label' | 'label-night' | null,
  scheme: 'light' | 'dark'
): Promise<RGBA> {
  const host = new URL(base).hostname;
  const context = await browser.newContext({ colorScheme: scheme });
  try {
    if (cookie !== null) {
      await context.addCookies([{ name: THEME_COOKIE, value: cookie, domain: host, path: '/', secure: true }]);
    }
    const { visit } = await open(context, new URL('login', base).href, 'load');
    const resolved = await visit.page.evaluate((): string => {
      const probe = document.createElement('div');
      probe.style.backgroundColor = 'var(--color-primary)';
      document.documentElement.append(probe);
      const resolved = getComputedStyle(probe).backgroundColor;
      probe.remove();
      return resolved;
    });
    return await paintedColor(visit.page, resolved);
  } finally {
    await context.close();
  }
}

/** Every shipped theme's own `--color-primary` (all `#c1352b`), quoted
 * from web/src/lib/themes/label.css, label-night.css, and system.css:
 * the without-branding fixture's expectation. */
const G7_UNBRANDED_PRIMARY = '#c1352b';

const G7_STATES: { id: string; cookie: 'label' | 'label-night' | null; scheme: 'light' | 'dark' }[] = [
  { id: 'label', cookie: 'label', scheme: 'light' },
  { id: 'label-night', cookie: 'label-night', scheme: 'dark' },
  { id: 'system-light', cookie: null, scheme: 'light' },
  { id: 'system-dark', cookie: null, scheme: 'dark' }
];

/**
 * G7's computed half (R-5ciii8): the with-branding and without-branding
 * fixtures' rows under every stamp and both emulated preferences, and
 * the operator fixture's one row proving tier 3 over tier 2 (R4.1).
 * Every row's fixture state is the served document's own tier links,
 * read before any color is compared.
 */
async function g7ComputedRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  const targets: { label: 'with-branding' | 'without-branding'; base: string; want: string }[] = [
    { label: 'with-branding', base: endpoints.brandingBase, want: endpoints.brandingPrimary },
    { label: 'without-branding', base: endpoints.base, want: G7_UNBRANDED_PRIMARY }
  ];
  for (const target of targets) {
    const tierContext = await browser.newContext();
    let tier: TierState;
    try {
      tier = await readTierState(tierContext, target.base);
    } finally {
      await tierContext.close();
    }
    const fixture =
      target.label === 'with-branding'
        ? tier.brandingHref !== null && tier.brandingCSS.includes(`--color-primary: ${endpoints.brandingPrimary}`)
        : tier.brandingHref !== null && tier.brandingCSS.trim() === '';
    for (const state of G7_STATES) {
      const id = `g7/computed/${target.label}/${state.id}`;
      if (!fixture) {
        await report({
          id,
          fixture,
          property: false,
          detail: `branding.css href ${tier.brandingHref}; content ${JSON.stringify(tier.brandingCSS)}`
        });
        continue;
      }
      const got = await paintedPrimary(browser, target.base, state.cookie, state.scheme);
      const want = hexRGBA(target.want);
      await report({
        id,
        fixture,
        property: sameRGBA(got, want),
        detail: `painted --color-primary [${got.join(',')}] (want [${want.join(',')}], ${target.want})`
      });
    }
  }

  const opContext = await browser.newContext();
  let opTier: TierState;
  try {
    opTier = await readTierState(opContext, endpoints.operatorBase);
  } finally {
    await opContext.close();
  }
  const opFixture =
    opTier.brandingHref !== null &&
    opTier.brandingCSS.includes(`--color-primary: ${endpoints.brandingPrimary}`) &&
    opTier.operatorHref !== null &&
    opTier.operatorCSS !== null &&
    opTier.operatorCSS.includes(`--color-primary: ${endpoints.operatorPrimary}`);
  const opID = 'g7/computed/operator/label';
  if (!opFixture) {
    await report({
      id: opID,
      fixture: opFixture,
      property: false,
      detail: `branding.css ${JSON.stringify(opTier.brandingCSS)}; operator.css href ${opTier.operatorHref} content ${JSON.stringify(opTier.operatorCSS)}`
    });
  } else {
    const got = await paintedPrimary(browser, endpoints.operatorBase, 'label', 'light');
    const want = hexRGBA(endpoints.operatorPrimary);
    await report({
      id: opID,
      fixture: opFixture,
      property: sameRGBA(got, want),
      detail: `painted --color-primary [${got.join(',')}] (want [${want.join(',')}], ${endpoints.operatorPrimary}, over branding's ${endpoints.brandingPrimary})`
    });
  }
}

/**
 * The `dubplate` match block's eleven structural declarations, quoted
 * from web/src/lib/themes/dubplate.css and confirmed against the built
 * bundle's own computed values by a probe on 2026-09-25 (Chromium 153
 * through playwright@1.63.0): both composed identities share one match
 * block, so one expectation map serves both.
 */
const STRUCTURAL: Record<string, string> = {
  '--radius-selector': '.25rem',
  '--radius-field': '.25rem',
  '--radius-box': '.25rem',
  '--size-selector': '.25rem',
  '--size-field': '.28125rem',
  '--border': '2px',
  '--depth': '0',
  '--noise': '1',
  '--font-sans': 'Work Sans, ui-sans-serif, system-ui, sans-serif',
  '--font-serif': 'Alfa Slab One, ui-serif, serif',
  '--font-mono': 'IBM Plex Mono, ui-monospace, monospace'
};

/** The built-in `light` theme's own `--radius-box`, quoted from
 * daisyui@5.8.3's theme/light.css (`0.5rem`) and confirmed against
 * the built bundle's computed value by the same probe: `light`'s
 * minified value has no leading zero. */
const LIGHT_RADIUS_BOX = '.5rem';

const G10_IDENTITIES: { id: string; cookie: 'label' | 'label-night' }[] = [
  { id: 'dubplate-label', cookie: 'label' },
  { id: 'dubplate-label-night', cookie: 'label-night' }
];

/**
 * G10 (R3.4, R-5ciii8): every structural name's computed value under
 * each composed identity, against the `dubplate` match block's own
 * declared value, plus the built-in `light` control that proves a leak
 * through the bare `:root` fallback would be caught.
 */
async function g10Rows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const identity of G10_IDENTITIES) {
    const id = `g10/structural/${identity.id}`;
    const host = new URL(endpoints.base).hostname;
    const context = await browser.newContext();
    try {
      await context.addCookies([{ name: THEME_COOKIE, value: identity.cookie, domain: host, path: '/', secure: true }]);
      const { visit, body } = await open(context, new URL('login', endpoints.base).href, 'load');
      const stamp = stampOf(body);
      const fixture = stamp === `dubplate-${identity.cookie}`;
      if (!fixture) {
        await report({ id, fixture, property: false, detail: `served stamp ${stamp}` });
        continue;
      }
      const got = await visit.page.evaluate((names: string[]) => {
        const cs = getComputedStyle(document.documentElement);
        return Object.fromEntries(names.map((n) => [n, cs.getPropertyValue(n).trim()]));
      }, Object.keys(STRUCTURAL));
      const mismatches = Object.entries(STRUCTURAL).filter(([name, want]) => got[name] !== want);
      await report({
        id,
        fixture,
        property: mismatches.length === 0,
        detail:
          mismatches.length === 0
            ? `all eleven structural names matched ${JSON.stringify(STRUCTURAL)}`
            : `mismatched: ${JSON.stringify(mismatches)}; got ${JSON.stringify(got)}`
      });
    } finally {
      await context.close();
    }
  }

  const id = 'g10/light-control';
  const context = await browser.newContext();
  try {
    const { visit, body } = await open(context, new URL('login', endpoints.base).href, 'load');
    const stamp = stampOf(body);
    const fixture = stamp.startsWith('dubplate-');
    if (!fixture) {
      await report({ id, fixture, property: false, detail: `served stamp ${stamp}, want a dubplate-* stamp` });
    } else {
      const before = (
        await visit.page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--radius-box'))
      ).trim();
      const after = (
        await visit.page.evaluate(() => {
          document.documentElement.setAttribute('data-theme', 'light');
          return getComputedStyle(document.documentElement).getPropertyValue('--radius-box');
        })
      ).trim();
      await report({
        id,
        fixture,
        property: before === STRUCTURAL['--radius-box'] && after === LIGHT_RADIUS_BOX,
        detail: `before ${before} (want ${STRUCTURAL['--radius-box']}); after stamping light, ${after} (want ${LIGHT_RADIUS_BOX})`
      });
    }
  } finally {
    await context.close();
  }
}

/**
 * First paint, per theme cookie and emulated preference. JavaScript is
 * off, so nothing but the served stamp and the stylesheet can choose
 * the palette. Chromium paints no frame before render-blocking CSS, so
 * a screenshot at `domcontentloaded` already shows the post-CSS pixel.
 * The cookie is seeded with `addCookies`, since a JavaScript-disabled
 * page cannot write it; the `url` form is refused for a `__Host-` name,
 * so the domain and path are given instead.
 */
async function firstPaintRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  const host = new URL(endpoints.base).hostname;
  for (const state of FIRST_PAINT) {
    const id = `first-paint/cookie-${state.cookie ?? 'none'}/${state.scheme}`;
    const context = await browser.newContext({
      javaScriptEnabled: false,
      colorScheme: state.scheme,
      viewport: { width: 640, height: 480 }
    });
    try {
      if (state.cookie !== null) {
        await context.addCookies([
          { name: THEME_COOKIE, value: state.cookie, domain: host, path: '/', secure: true }
        ]);
      }
      const marker = `rendered-row=${encodeURIComponent(id)}`;
      const url = new URL(`login?${marker}`, endpoints.base).href;
      const { visit, body } = await open(context, url, 'domcontentloaded');

      const stamp = /<html\b[^>]*\sdata-theme="([^"]*)"/.exec(body)?.[1] ?? '(none)';
      const logged = (await requestLog(endpoints.requestLog)).find((r) => r.query === marker);
      const sentCookie =
        (logged?.headers.Cookie ?? [])
          .flatMap((h) => h.split(';'))
          .map((c) => c.trim())
          .find((c) => c.startsWith(`${THEME_COOKIE}=`)) ?? null;
      const wantCookie = state.cookie === null ? null : `${THEME_COOKIE}=${state.cookie}`;
      const fixture = stamp === state.stamp && logged !== undefined && sentCookie === wantCookie;
      if (!fixture) {
        await report({
          id,
          fixture,
          property: false,
          detail: `served stamp ${stamp} (want ${state.stamp}); request logged ${logged !== undefined}; theme cookie sent ${sentCookie} (want ${wantCookie})`
        });
        continue;
      }

      const image = decodePNG(await visit.page.screenshot({ type: 'png' }));
      const samples = [
        pixelHex(image, image.width >> 1, image.height >> 1),
        pixelHex(image, image.width - 1, image.height - 1)
      ];
      await report({
        id,
        fixture,
        property: samples.every((s) => s === state.paint),
        detail: `stamp ${stamp}; painted ${samples.join(', ')} (want ${state.paint})`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * No served page raises a CSP violation. The fixture state puts a
 * `data:` image on the page before judging: DaisyUI's checkbox paints
 * its `--fx-noise` texture as a `data:` SVG, which `img-src` must
 * admit, so the row cannot pass on a page that loads no such image.
 */
async function cspCleanRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  const context = await browser.newContext();
  await context.addInitScript({ content: VIOLATION_RECORDER });
  try {
    for (const served of PAGES) {
      const id = `csp-clean/${served.name}`;
      const visit = await openBooted(context, endpoints.base, served);
      const background = await visit.page.evaluate(() => {
        const box = document.createElement('input');
        box.type = 'checkbox';
        box.className = 'checkbox';
        document.querySelector('main')?.append(box);
        return getComputedStyle(box).backgroundImage;
      });
      const fixture = background.includes('url("data:image/svg+xml');
      if (fixture) await visit.page.locator('input.checkbox').screenshot();
      visit.violations = await violations(visit.page);
      await report({
        id,
        fixture,
        property: fixture && visit.violations.length === 0 && visit.consoleErrors.length === 0,
        detail: `checkbox background-image data: ${fixture}; violations ${JSON.stringify(visit.violations)}; console errors ${JSON.stringify(visit.consoleErrors)}`
      });
    }
  } finally {
    await context.close();
  }
}

/**
 * The violation listener is live: an off-origin image injected into a
 * hydrated page is refused by `img-src` and recorded. Without this row
 * a listener that never fires would make every clean row pass.
 */
async function violationListenerRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'csp-violation-listener/img-src';
  const context = await browser.newContext();
  await context.addInitScript({ content: VIOLATION_RECORDER });
  try {
    const visit = await openBooted(context, endpoints.base, PAGES[0]);
    visit.expectedBlock = LISTENER_PROBE;
    const before = await violations(visit.page);
    const fixture = before.length === 0;
    let seen: Violation[] = [];
    if (fixture) {
      await visit.page.evaluate((probe: string) => {
        const img = document.createElement('img');
        img.src = probe;
        document.body.append(img);
      }, LISTENER_PROBE);
      await visit.page
        .waitForFunction(
          () =>
            ((window as unknown as { __renderedViolations?: Violation[] }).__renderedViolations ?? [])
              .length > 0,
          undefined,
          { timeout: 5_000 }
        )
        .catch(() => undefined);
      seen = await violations(visit.page);
      visit.violations = seen;
    }
    await report({
      id,
      fixture,
      property: seen.some((v) => v.directive === 'img-src' && v.blocked === LISTENER_PROBE),
      detail: `violations before injection ${JSON.stringify(before)}; after ${JSON.stringify(seen)}`
    });
  } finally {
    await context.close();
  }
}

/**
 * Whether a problem the browser reported is the one a page raised on
 * purpose: `img-src` blocking its expected URL, as the violation event
 * and as Chromium's console report of it.
 */
function isExpectedViolation(visit: Visit, v: Violation): boolean {
  return visit.expectedBlock !== null && v.directive === 'img-src' && v.blocked === visit.expectedBlock;
}

/**
 * Chromium logs "Failed to load resource" for any fetch response
 * outside 2xx, whether or not the page's own code reads the status:
 * the auth flow's intentional 4xx/5xx answers and the members page's
 * non-admin row's intentional 403 from `list_members` each need this, or the
 * console-error check below would end the whole run on a deliberate
 * refusal.
 */
const AUTH_ERROR_STATUS_RE =
  /^Failed to load resource: (the server responded with a status of \d+|net::ERR_FAILED) \(.*\/(request-link|consume-link|sign-out|api\/v1\/[a-z_]+)\)$/;

/**
 * SvelteKit's client router logs this when a client-side navigation
 * matches no route, its own minified error-name prefix ahead of the
 * colon left unanchored since a bundle rebuild can change it. The
 * router's own fallback (`server_fallback`, no matching route means no
 * client-rendered `+error.svelte`) then performs a real navigation to
 * that same URL, which Chromium logs as a plain failed top-level
 * document load, `FAILED_DOCUMENT_RE`.
 */
const ROUTER_NOT_FOUND_RE = /Not found: \//;
const FAILED_DOCUMENT_RE = /^Failed to load resource: the server responded with a status of 404 \(Not Found\)/;

function isExpectedConsoleError(visit: Visit, text: string): boolean {
  if (
    visit.expectedBlock !== null &&
    text.startsWith(`Loading the image '${visit.expectedBlock}' violates the following Content Security Policy directive: "img-src `)
  ) {
    return true;
  }
  if (visit.expectsRouterNotFound && (ROUTER_NOT_FOUND_RE.test(text) || FAILED_DOCUMENT_RE.test(text))) return true;
  return visit.expectsAuthErrorStatus && AUTH_ERROR_STATUS_RE.test(text);
}

/** Refuses the run when any page reported a problem it did not raise on purpose. */
function refuseUnclean(): void {
  for (const visit of visits) {
    const violation = visit.violations.find((v) => !isExpectedViolation(visit, v));
    if (violation !== undefined) {
      throw new Refusal(
        `${visit.url}: securitypolicyviolation: ${violation.directive} blocked ${violation.blocked}`
      );
    }
    const text = visit.consoleErrors.find((t) => !isExpectedConsoleError(visit, t));
    if (text !== undefined) {
      throw new Refusal(`${visit.url}: console error: ${text}`);
    }
  }
}

/** Refuses the run when a request left the owned prefix after the last row reported. */
async function refuseLateLeaks(endpoints: Endpoints): Promise<void> {
  if (prefixWatch === null) return;
  const watch = prefixWatch;
  const outside = (await requestLog(endpoints.requestLog)).slice(watch.seen).filter((r) => !r.path.startsWith(watch.prefix));
  if (outside.length > 0) throw new Refusal(`requests outside ${watch.prefix} after the last row: ${describe(outside)}`);
}

/** How long a row waits for the browser's own icon fetch. */
const ICON_TIMEOUT_MS = 5_000;

/**
 * The owned prefix's paths, from the base URL the test hands in: every
 * request must stay under `prefix`, and the icon links the server
 * inserts name `icons`.
 */
function prefixPaths(base: string): { prefix: string; icons: string[] } {
  return {
    prefix: new URL(base).pathname,
    icons: ['favicon.svg', 'favicon.png'].map((name) => new URL(name, base).pathname)
  };
}

function describe(records: LoggedRequest[]): string {
  return JSON.stringify(records.map((r) => `${r.method} ${r.path}`));
}

interface ThemeColorMeta {
  media: string | null;
  content: string;
}

async function themeColorMetas(page: Page): Promise<ThemeColorMeta[]> {
  return page.evaluate(() =>
    [...document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')].map((m) => ({
      media: m.getAttribute('media'),
      content: m.content
    }))
  );
}

/**
 * The theme-color metas. The expected colors are the visual
 * identity spec's neutrals, quoted from
 * docs/specs/2026-09-24-visual-identity-design.md ("Themes"):
 * "`#1f1b16` for light and `#110f0d` for dark, as a `media` pair when
 * following the system, and as one value matching the stamped palette
 * when the cookie overrides it."
 */
const THEME_COLOR = { light: '#1f1b16', dark: '#110f0d' } as const;

/**
 * The `system` stamp's pair switches with the emulated preference: one
 * page, read under light and then dark, the active meta being the one
 * whose media query matches. A pinned palette carries one meta with no
 * media query.
 */
async function themeColorRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  const context = await browser.newContext({ colorScheme: 'light' });
  try {
    const { visit, body } = await open(context, new URL('login', endpoints.base).href, 'load');
    const stamp = stampOf(body);
    const metas = await themeColorMetas(visit.page);
    const fixture = stamp === 'dubplate-system' && metas.length === 2 && metas.every((m) => m.media !== null);
    for (const scheme of ['light', 'dark'] as const) {
      const id = `head/theme-color/system/${scheme}`;
      if (!fixture) {
        await report({ id, fixture, property: false, detail: `served stamp ${stamp}; metas ${JSON.stringify(metas)}` });
        continue;
      }
      await visit.page.emulateMedia({ colorScheme: scheme });
      const active = await visit.page.evaluate(() =>
        [...document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')]
          .filter((m) => !m.media || matchMedia(m.media).matches)
          .map((m) => m.content)
      );
      await report({
        id,
        fixture,
        property: active.length === 1 && active[0] === THEME_COLOR[scheme],
        detail: `active theme-color ${JSON.stringify(active)} (want ["${THEME_COLOR[scheme]}"]); metas ${JSON.stringify(metas)}`
      });
    }
  } finally {
    await context.close();
  }

  const host = new URL(endpoints.base).hostname;
  for (const cookie of ['label', 'label-night'] as const) {
    const id = `head/theme-color/cookie-${cookie}`;
    const want = cookie === 'label' ? THEME_COLOR.light : THEME_COLOR.dark;
    const pinned = await browser.newContext();
    try {
      await pinned.addCookies([{ name: THEME_COOKIE, value: cookie, domain: host, path: '/', secure: true }]);
      const { visit, body } = await open(pinned, new URL('login', endpoints.base).href, 'load');
      const stamp = stampOf(body);
      const fixture = stamp === `dubplate-${cookie}`;
      const metas = await themeColorMetas(visit.page);
      await report({
        id,
        fixture,
        property: fixture && metas.length === 1 && metas[0].media === null && metas[0].content === want,
        detail: `served stamp ${stamp}; metas ${JSON.stringify(metas)} (want one, no media, ${want})`
      });
    } finally {
      await pinned.close();
    }
  }
}

/**
 * Every served page makes the browser fetch its icon from inside the
 * owned prefix, and nothing it loads leaves the prefix. The fixture
 * state is the page's own document request in the same stretch of the
 * log, so the row judges the requests that page caused.
 */
async function iconRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  const paths = prefixPaths(endpoints.base);
  for (const served of PAGES) {
    const id = `head/icon/${served.name}`;
    const from = (await requestLog(endpoints.requestLog)).length;
    const context = await browser.newContext();
    try {
      await openBooted(context, endpoints.base, served);
      const records = await logSince(endpoints.requestLog, from, (r) => paths.icons.includes(r.path), ICON_TIMEOUT_MS);
      const documentPath = new URL(served.path, endpoints.base).pathname;
      const fixture = records.some((r) => r.path === documentPath);
      const icons = records.filter((r) => paths.icons.includes(r.path));
      const outside = records.filter((r) => !r.path.startsWith(paths.prefix));
      await report({
        id,
        fixture,
        property: icons.length > 0 && outside.length === 0,
        detail: `icon requests ${describe(icons)}; outside ${paths.prefix}: ${describe(outside)}; all ${describe(records)}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * The client navigation row's landing identity. Its visitor carries no
 * session, so the real members page meets `list_members`'s 401
 * `unauthenticated` and shows its signed-out state, never the "Members"
 * heading, which shows only to a signed-in admin.
 */
const MEMBERS_HEADING = TITLES.signedOut;

/** How long the navigation row watches for a request outside the prefix. */
const NAVIGATION_WATCH_MS = 3_000;

/** An icon link as the server writes it into a served document. */
const ICON_LINK_RE = /<link rel="icon" href="([^"]*)"/g;

/**
 * After a same-document navigation Chromium re-resolves a depth-relative
 * icon link against the new URL and fetches it from there, outside the
 * prefix (probed 2026-09-25 with a bare `history.pushState`). SvelteKit's
 * router rewrites every icon link to its absolute URL when it starts
 * (`@sveltejs/kit` 2.70.3, `src/runtime/client/client.js`, "fix
 * link[rel=icon]"), so in a hydrated page the fetch after a navigation
 * cannot show the defect; the served bytes are read as well, and every
 * icon href there must already start with the prefix. The row loads the
 * `login/link` stub, injects a link to `../members`, and clicks it. The
 * fixture state proves the navigation stayed client-side: no document
 * request for `members` reached the server, and the address ends in
 * `/members`.
 */
async function clientNavigationRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'head/icon/client-navigation';
  const paths = prefixPaths(endpoints.base);
  const context = await browser.newContext();
  try {
    const servedHrefs = [
      ...(await (await context.request.get(new URL(PAGES[1].path, endpoints.base).href)).text()).matchAll(
        ICON_LINK_RE
      )
    ].map((m) => m[1]);
    const before = (await requestLog(endpoints.requestLog)).length;
    const visit = await openBooted(context, endpoints.base, PAGES[1]);
    await logSince(endpoints.requestLog, before, (r) => paths.icons.includes(r.path), ICON_TIMEOUT_MS);
    // This visitor carries no session, so the members page's own
    // list call meets a 401 once it mounts, a deliberate refusal.
    visit.expectsAuthErrorStatus = true;

    const from = (await requestLog(endpoints.requestLog)).length;
    await visit.page.evaluate(() => {
      const a = document.createElement('a');
      a.href = '../members';
      a.id = 'rendered-client-navigation';
      a.textContent = 'members';
      document.querySelector('main')?.append(a);
    });
    await visit.page.click('#rendered-client-navigation');
    const heading = visit.page.getByRole('heading', { level: 1, name: MEMBERS_HEADING, exact: true });
    const arrived = await heading
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const records = await logSince(
      endpoints.requestLog,
      from,
      (r) => !r.path.startsWith(paths.prefix),
      NAVIGATION_WATCH_MS
    );
    const pathname = await visit.page.evaluate(() => location.pathname);
    const membersPath = new URL('members', endpoints.base).pathname;
    const documentRequested = records.some((r) => r.path === membersPath);
    const fixture = arrived && !documentRequested && pathname.endsWith('/members');
    const outside = records.filter((r) => !r.path.startsWith(paths.prefix));
    const hrefsInPrefix = servedHrefs.length > 0 && servedHrefs.every((h) => h.startsWith(paths.prefix));
    await report({
      id,
      fixture,
      property: fixture && hrefsInPrefix && outside.length === 0,
      detail: `served icon hrefs ${JSON.stringify(servedHrefs)}; members heading shown ${arrived}; location.pathname ${pathname}; document request for ${membersPath} ${documentRequested}; outside ${paths.prefix} after the click: ${describe(outside)}; all ${describe(records)}`
    });
  } finally {
    await context.close();
  }
}

/**
 * Chromium probes the origin's `/favicon.ico` only when a document
 * declares no icon, so a probe anywhere in the run means some page lost
 * its icon links. The fixture state is at least one icon fetch in the
 * log, which proves this browser fetches icons at all.
 */
async function noFaviconProbeRow(endpoints: Endpoints): Promise<void> {
  const id = 'head/no-favicon-ico';
  const paths = prefixPaths(endpoints.base);
  const records = await requestLog(endpoints.requestLog);
  const icons = records.filter((r) => paths.icons.includes(r.path));
  const probes = records.filter((r) => r.path === '/favicon.ico');
  await report({
    id,
    fixture: icons.length > 0,
    property: probes.length === 0,
    detail: `${icons.length} icon request(s) in the run; /favicon.ico requests ${describe(probes)}`
  });
}

/**
 * The closed fixture control set (VI's component layer and printed
 * surface), each element carrying the bundle's own DaisyUI classes.
 * The class strings are literals in this file so Tailwind's content
 * scan of it emits their CSS into the built bundle, the same way
 * `cspCleanRows`' injected checkbox already does.
 */
const FIXTURE = {
  btnDefault: 'rendered-fx-btn-default',
  btnPrimary: 'rendered-fx-btn-primary',
  btnSecondary: 'rendered-fx-btn-secondary',
  btnWarning: 'rendered-fx-btn-warning',
  btnNeutral: 'rendered-fx-btn-neutral',
  btnGhost: 'rendered-fx-btn-ghost',
  btnDisabled: 'rendered-fx-btn-disabled',
  btnDisabledClass: 'rendered-fx-btn-disabled-class',
  btnLink: 'rendered-fx-btn-link',
  anchorBtn: 'rendered-fx-anchor-btn',
  input: 'rendered-fx-input',
  wrappedInput: 'rendered-fx-wrapped-input',
  select: 'rendered-fx-select',
  checkbox: 'rendered-fx-checkbox',
  radio: 'rendered-fx-radio',
  toggle: 'rendered-fx-toggle',
  fileInput: 'rendered-fx-file-input',
  inputError: 'rendered-fx-input-error',
  inputSuccess: 'rendered-fx-input-success',
  validator: 'rendered-fx-validator',
  validatorHint: 'rendered-fx-validator-hint',
  card: 'rendered-fx-card',
  alert: 'rendered-fx-alert',
  alertControls: 'rendered-fx-alert-controls',
  alertButton: 'rendered-fx-alert-btn',
  alertInput: 'rendered-fx-alert-input',
  alertWrappedInput: 'rendered-fx-alert-wrapped-input',
  proseLink: 'rendered-fx-prose-link',
  badgeUtility: 'rendered-fx-badge-utility',
  display: 'rendered-fx-display',
  pageTitle: 'rendered-fx-page-title'
} as const;

/** The status suffixes DaisyUI's badge and link modifiers take. */
const STATUSES = ['primary', 'secondary', 'accent', 'neutral', 'info', 'success', 'warning', 'error'] as const;
type Status = (typeof STATUSES)[number];

/** Every badge the badge row measures: the plain badge, then one per status. */
const BADGES: { id: string; className: string; status: Status | null }[] = [
  { id: 'rendered-fx-badge-plain', className: 'badge', status: null },
  { id: 'rendered-fx-badge-primary', className: 'badge badge-primary', status: 'primary' },
  { id: 'rendered-fx-badge-secondary', className: 'badge badge-secondary', status: 'secondary' },
  { id: 'rendered-fx-badge-accent', className: 'badge badge-accent', status: 'accent' },
  { id: 'rendered-fx-badge-neutral', className: 'badge badge-neutral', status: 'neutral' },
  { id: 'rendered-fx-badge-info', className: 'badge badge-info', status: 'info' },
  { id: 'rendered-fx-badge-success', className: 'badge badge-success', status: 'success' },
  { id: 'rendered-fx-badge-warning', className: 'badge badge-warning', status: 'warning' },
  { id: 'rendered-fx-badge-error', className: 'badge badge-error', status: 'error' }
];

/** One link per status modifier, for the link row. */
const STATUS_LINKS: { id: string; className: string; status: Status }[] = [
  { id: 'rendered-fx-link-primary', className: 'link link-primary', status: 'primary' },
  { id: 'rendered-fx-link-secondary', className: 'link link-secondary', status: 'secondary' },
  { id: 'rendered-fx-link-accent', className: 'link link-accent', status: 'accent' },
  { id: 'rendered-fx-link-neutral', className: 'link link-neutral', status: 'neutral' },
  { id: 'rendered-fx-link-info', className: 'link link-info', status: 'info' },
  { id: 'rendered-fx-link-success', className: 'link link-success', status: 'success' },
  { id: 'rendered-fx-link-warning', className: 'link link-warning', status: 'warning' },
  { id: 'rendered-fx-link-error', className: 'link link-error', status: 'error' }
];

/**
 * The plain outline button and one per status modifier, for the
 * outline keyline row: an outline button has no fill, so its border is
 * its only edge.
 */
const OUTLINE_BUTTONS: { id: string; className: string; status: Status | null }[] = [
  { id: 'rendered-fx-btn-outline', className: 'btn btn-outline', status: null },
  ...STATUSES.map((status) => ({ id: `rendered-fx-btn-outline-${status}`, className: `btn btn-outline btn-${status}`, status }))
];

/**
 * One alert per fill, each holding a focusable link, so the focus row
 * measures a ring drawn over a colored fill (the plain alert's fill is
 * base-200). The fixture adds one more info alert holding a button and
 * an input, controls that carry box-shadows of their own, so the row
 * also measures a ring on a fill where the halo must outrank them.
 */
const ALERTS: { id: string; className: string }[] = [
  { id: 'rendered-fx-alert', className: 'alert' },
  { id: 'rendered-fx-alert-info', className: 'alert alert-info' },
  { id: 'rendered-fx-alert-success', className: 'alert alert-success' },
  { id: 'rendered-fx-alert-warning', className: 'alert alert-warning' },
  { id: 'rendered-fx-alert-error', className: 'alert alert-error' }
];

/** The fixture's markup: built from literals and this file's own IDs only, so no page byte reaches it. */
function fixtureMarkup(): string {
  const f = FIXTURE;
  const button = (id: string, className: string, extra = '') =>
    `<button id="${id}" class="${className}"${extra}>${id}</button>`;
  return [
    button(f.btnDefault, 'btn'),
    button(f.btnPrimary, 'btn btn-primary'),
    button(f.btnSecondary, 'btn btn-secondary'),
    button(f.btnWarning, 'btn btn-warning'),
    button(f.btnNeutral, 'btn btn-neutral'),
    button(f.btnGhost, 'btn btn-ghost'),
    button(f.btnDisabled, 'btn btn-primary', ' disabled'),
    button(f.btnDisabledClass, 'btn btn-disabled'),
    button(f.btnLink, 'btn btn-link'),
    ...OUTLINE_BUTTONS.map((b) => button(b.id, b.className)),
    `<a id="${f.anchorBtn}" class="btn" href="#rendered-fx">${f.anchorBtn}</a>`,
    `<input id="${f.input}" type="text" class="input" aria-label="${f.input}">`,
    `<label id="${f.wrappedInput}" class="input"><span>wrapped</span><input type="text"></label>`,
    `<select id="${f.select}" class="select" aria-label="${f.select}"><option>fixture</option></select>`,
    `<input id="${f.checkbox}" type="checkbox" class="checkbox" aria-label="${f.checkbox}">`,
    `<input id="${f.radio}" type="radio" class="radio" name="rendered-fx-radio" aria-label="${f.radio}">`,
    `<input id="${f.toggle}" type="checkbox" class="toggle" aria-label="${f.toggle}">`,
    `<input id="${f.fileInput}" type="file" class="file-input" aria-label="${f.fileInput}">`,
    `<input id="${f.inputError}" type="text" class="input input-error" aria-label="${f.inputError}">`,
    `<input id="${f.inputSuccess}" type="text" class="input input-success" aria-label="${f.inputSuccess}">`,
    `<div><input id="${f.validator}" type="text" class="input validator" aria-invalid="true" aria-label="${f.validator}"><p id="${f.validatorHint}" class="validator-hint">fixture hint</p></div>`,
    `<div id="${f.card}" class="card"><div class="card-body">fixture card</div></div>`,
    ...ALERTS.map((a) => `<div id="${a.id}" class="${a.className}">fixture alert <a class="link" href="#rendered-fx">${a.id}</a></div>`),
    `<div id="${f.alertControls}" class="alert alert-info">${button(f.alertButton, 'btn')}<input id="${f.alertInput}" type="text" class="input" aria-label="${f.alertInput}"><label id="${f.alertWrappedInput}" class="input"><span>alert wrapped</span><input type="text"></label></div>`,
    `<p>Body text with <a id="${f.proseLink}" class="link text-ink-primary" href="#rendered-fx">a link</a> in it.</p>`,
    ...STATUS_LINKS.map((l) => `<a id="${l.id}" class="${l.className}" href="#rendered-fx">${l.id}</a>`),
    ...BADGES.map((b) => `<span id="${b.id}" class="${b.className}">${b.status ?? 'plain'}</span>`),
    `<span id="${f.badgeUtility}" class="badge rounded-full">utility</span>`,
    `<p id="${f.display}" class="display">Fixture display</p>`,
    `<p id="${f.pageTitle}" class="page-title">Fixture title</p>`
  ].join('');
}

/**
 * Appends the closed set (or `markup`) to the booted page's `main`,
 * under a wrapper with room above it so a focus ring's outer edge never
 * samples outside the viewport. Nothing here ships; the elements exist only
 * for this run.
 */
async function injectFixtureControls(page: Page, markup = fixtureMarkup()): Promise<void> {
  await page.evaluate((markup: string) => {
    const main = document.querySelector('main');
    if (main === null) throw new Error('no <main> to inject the fixture set into');
    const wrap = document.createElement('div');
    wrap.style.marginTop = '40px';
    wrap.style.display = 'flex';
    wrap.style.flexDirection = 'column';
    wrap.style.gap = '24px';
    // `flex-start` keeps every fixture element at its own content
    // width, so the shadow rows below always find plain background
    // to sample just past an element's right edge.
    wrap.style.alignItems = 'flex-start';
    wrap.innerHTML = markup;
    main.append(wrap);
  }, markup);
}

/**
 * A stamp and an emulated preference the component rows run under,
 * and the palette whose values the page must then show: a cookie pins
 * its palette, and the `system` stamp follows the preference.
 */
interface ThemeState {
  id: string;
  cookie: 'label' | 'label-night' | null;
  scheme: 'light' | 'dark';
  palette: 'label' | 'label-night';
  stamp: string;
}

const COOKIE_STATES: ThemeState[] = [
  { id: 'label', cookie: 'label', scheme: 'light', palette: 'label', stamp: 'dubplate-label' },
  { id: 'label-night', cookie: 'label-night', scheme: 'dark', palette: 'label-night', stamp: 'dubplate-label-night' }
];

const ALL_STATES: ThemeState[] = [
  ...COOKIE_STATES,
  { id: 'system-light', cookie: null, scheme: 'light', palette: 'label', stamp: 'dubplate-system' },
  { id: 'system-dark', cookie: null, scheme: 'dark', palette: 'label-night', stamp: 'dubplate-system' }
];

/**
 * The fixture contexts' viewport: tall enough that the whole closed set
 * paints without scrolling, so a rect read from the page and a
 * screenshot clip share one coordinate space.
 */
const FIXTURE_VIEWPORT = { width: 1280, height: 4000 };

/**
 * Opens `served` under `state` in a new context, injects the closed
 * set (or `markup`, such as the control specimen), and reports whether
 * the fixture stands: the document carries the expected stamp and the
 * set fits the viewport unscrolled. Every component row checks it
 * before measuring.
 */
async function openThemedFixture(
  browser: Browser,
  endpoints: Endpoints,
  state: ThemeState,
  served: ServedPage = PAGES[0],
  { markup, ...options }: { reducedMotion?: 'reduce'; hasTouch?: true; markup?: string } = {}
): Promise<{ context: BrowserContext; visit: Visit; stamped: boolean; problem: string }> {
  const host = new URL(endpoints.base).hostname;
  const context = await browser.newContext({ colorScheme: state.scheme, viewport: FIXTURE_VIEWPORT, ...options });
  if (state.cookie !== null) {
    await context.addCookies([{ name: THEME_COOKIE, value: state.cookie, domain: host, path: '/', secure: true }]);
  }
  const visit = await openBooted(context, endpoints.base, served);
  await injectFixtureControls(visit.page, markup);
  const { stamp, height } = await visit.page.evaluate(() => ({
    stamp: document.documentElement.dataset.theme ?? '(none)',
    height: document.documentElement.scrollHeight
  }));
  const problems: string[] = [];
  if (stamp !== state.stamp) problems.push(`the document is stamped ${stamp}, want ${state.stamp}`);
  if (height > FIXTURE_VIEWPORT.height) problems.push(`the page is ${height}px tall, over the ${FIXTURE_VIEWPORT.height}px viewport`);
  return { context, visit, stamped: problems.length === 0, problem: problems.join('; ') };
}

/** `--ink-primary`'s two palette values (VI's ink table). */
const INK_PRIMARY = { label: '#9d2f26', 'label-night': '#ec7b6a' } as const;
/** `--color-neutral-content`, the ring's color on the header's bar. */
const NEUTRAL_CONTENT = { label: '#f4ead3', 'label-night': '#efe4cc' } as const;

/**
 * The ink each status's text must paint, per palette, quoted from VI's
 * ink table. `null` marks a status with no ink (`label` secondary and
 * `label-night` neutral are fill-only, and neither palette gives
 * secondary or neutral an ink), which falls back to base-content.
 */
const STATUS_INK: Record<'label' | 'label-night', Record<Status, string | null>> = {
  label: {
    primary: '#9d2f26',
    secondary: null,
    accent: '#2d6136',
    neutral: null,
    info: '#2d5a81',
    success: '#2d6136',
    warning: '#754f00',
    error: '#a4261d'
  },
  'label-night': {
    primary: '#ec7b6a',
    secondary: null,
    accent: '#66a46e',
    neutral: null,
    info: '#6d9cc7',
    success: '#66a46e',
    warning: '#e5ad33',
    error: '#e37866'
  }
};

/** `--color-base-content` per palette (VI's palette tables). */
const BASE_CONTENT = { label: '#1f1b16', 'label-night': '#efe4cc' } as const;

/** `--color-base-100`, the plain page background surrounding the fixture set. */
const BASE_100 = { label: '#f4ead3', 'label-night': '#1c1916' } as const;

/** `--color-base-200`, the row panel's ground and a disabled field's (VI's palette tables). */
const BASE_200 = { label: '#eadcbc', 'label-night': '#24201c' } as const;

/** sRGB relative luminance (WCAG 2.2), from 0-255 channel bytes. */
function srgbToLinear(channel: number): number {
  const c = channel / 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

function relativeLuminance([r, g, b]: RGBA): number {
  return 0.2126 * srgbToLinear(r) + 0.7152 * srgbToLinear(g) + 0.0722 * srgbToLinear(b);
}

/** WCAG 2.2 contrast ratio between two painted colors. */
function contrastRatio(a: RGBA, b: RGBA): number {
  const [lighter, darker] = [relativeLuminance(a), relativeLuminance(b)].sort((x, y) => y - x);
  return (lighter + 0.05) / (darker + 0.05);
}

/** Paints a resolved CSS color string on a 1px canvas and reads the bytes back (W12.5). */
async function paintedColor(page: Page, cssColor: string): Promise<RGBA> {
  return page.evaluate((color): RGBA => {
    const canvas = document.createElement('canvas');
    canvas.width = 1;
    canvas.height = 1;
    const ctx = canvas.getContext('2d', { colorSpace: 'srgb' });
    if (ctx === null) throw new Error('the canvas has no 2d context');
    ctx.fillStyle = 'transparent';
    ctx.fillStyle = color;
    ctx.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = ctx.getImageData(0, 0, 1, 1, { colorSpace: 'srgb' }).data;
    return [r, g, b, a];
  }, cssColor);
}

/** The painted color `elementId`'s computed `property` resolves to on `page`. */
async function paintedProperty(page: Page, elementId: string, property: string): Promise<RGBA> {
  return paintedColor(page, await computedProperty(page, elementId, property));
}

async function computedProperty(page: Page, elementId: string, property: string): Promise<string> {
  return page.evaluate(
    ({ id, prop }) => {
      const el = document.getElementById(id);
      if (el === null) throw new Error(`no element #${id}`);
      return getComputedStyle(el).getPropertyValue(prop);
    },
    { id: elementId, prop: property }
  );
}

/**
 * Every element a keyboard `Tab` can reach: standard interactive tags
 * plus an explicit `tabindex`, excluding a negative `tabindex` (removed
 * from the tab order on purpose) and anything with no painted box
 * (`display: none`, `visibility: hidden`, or zero size).
 */
const TABBABLE_SELECTOR =
  'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]';

/** The attribute {@link enumerateTabbable} stamps on each queried element, read back by {@link focusedInfo}. */
const TAB_PROBE_ATTR = 'data-rendered-tab-probe';

/** One {@link TABBABLE_SELECTOR} match with a painted box: `id` is its stable identity, `label` its printable name. */
interface TabTarget {
  id: string;
  label: string;
}

/**
 * Every {@link TABBABLE_SELECTOR} match with a painted box, each
 * stamped with {@link TAB_PROBE_ATTR} so the Tab walk can name which
 * queried element it lands on by identity rather than by position in
 * a cycle that may wrap or revisit.
 */
async function enumerateTabbable(page: Page): Promise<TabTarget[]> {
  return page.evaluate(
    ({ selector, attr }: { selector: string; attr: string }) => {
      const targets: TabTarget[] = [];
      for (const el of Array.from(document.querySelectorAll<HTMLElement>(selector))) {
        if (el.tabIndex < 0) continue;
        const style = getComputedStyle(el);
        if (style.display === 'none' || style.visibility === 'hidden') continue;
        const rect = el.getBoundingClientRect();
        if (rect.width <= 0 || rect.height <= 0) continue;
        const id = String(targets.length);
        el.setAttribute(attr, id);
        const label = el.id || `${el.tagName.toLowerCase()}:${(el.textContent ?? '').trim().slice(0, 24)}`;
        targets.push({ id, label });
      }
      return targets;
    },
    { selector: TABBABLE_SELECTOR, attr: TAB_PROBE_ATTR }
  );
}

interface Outline {
  style: string;
  width: string;
  offset: string;
  color: string;
}

/**
 * The selector a control's own wrapper is queried by: DaisyUI draws a
 * wrapped input's ring on `<label class="input">`, `.select`, or
 * `.textarea`.
 */
const RING_WRAPPER_SELECTOR = '.input, .select, .textarea';

interface FocusedInfo {
  label: string;
  probe: string | null;
  /** The focused element's own outline. */
  own: Outline;
  /**
   * The outline of the DaisyUI control wrapping the focused element
   * (`<label class="input">`, `.select`, `.textarea`), or
   * `null` when nothing wraps it: DaisyUI draws a wrapped control's
   * ring on the wrapper, so the wrapper is the element the ring is
   * judged on.
   */
  wrapper: Outline | null;
  /** Whether the element stands on the header's bar, and there as a place, whose ring sits inside its box. */
  onBar: boolean;
  place: boolean;
  /** The ring-bearing element's box: the wrapper's when there is one. */
  rect: { x: number; y: number; width: number };
}

/** `document.activeElement`'s outline and geometry, or `null` once `Tab` leaves the page (a wrapped cycle). */
async function focusedInfo(page: Page): Promise<FocusedInfo | null> {
  return page.evaluate(
    ({ attr, wrapperSelector }: { attr: string; wrapperSelector: string }) => {
      const el = document.activeElement as HTMLElement | null;
      if (el === null || el === document.body) return null;
      const outline = (target: Element) => {
        const style = getComputedStyle(target);
        return {
          style: style.outlineStyle,
          width: style.outlineWidth,
          offset: style.outlineOffset,
          color: style.outlineColor
        };
      };
      const wrapperEl = el.parentElement?.closest(wrapperSelector) ?? null;
      const rect = (wrapperEl ?? el).getBoundingClientRect();
      const label = el.id || wrapperEl?.id || `${el.tagName.toLowerCase()}:${(el.textContent ?? '').trim().slice(0, 24)}`;
      return {
        label,
        probe: el.getAttribute(attr),
        own: outline(el),
        wrapper: wrapperEl === null ? null : outline(wrapperEl),
        onBar: el.closest('.site-header') !== null && el.closest('[popover]') === null,
        place: el.matches('.nav-place'),
        rect: { x: rect.x, y: rect.y, width: rect.width }
      };
    },
    { attr: TAB_PROBE_ATTR, wrapperSelector: RING_WRAPPER_SELECTOR }
  );
}

/** The element {@link settleFocusTransitions} found still animating past its bound, and what it was running. */
interface SettleTimeout {
  label: string;
  pending: string[];
}

/**
 * Waits out any transition or animation the newly focused element (or
 * the control wrapping it) runs on focus, across its whole subtree:
 * DaisyUI's `.btn` transitions `box-shadow`, so a screenshot taken at
 * once could catch it partway. Races the wait against a bound of 2s, ten
 * times DaisyUI's own 0.2s: an animation still running at the bound (an
 * infinite one never settles) is reported rather than waited out to the
 * script's own 300s deadline. A cancelled transition rejects `finished`, which
 * counts as settled, same as today.
 */
async function settleFocusTransitions(page: Page): Promise<SettleTimeout | null> {
  return page.evaluate(async (wrapperSelector: string) => {
    const el = document.activeElement;
    if (el === null) return null;
    const wrapper = el.parentElement?.closest(wrapperSelector) ?? null;
    const target = wrapper ?? el;
    const animations = target.getAnimations({ subtree: true });
    if (animations.length === 0) return null;
    const BOUND_MS = 2000;
    let timedOut = false;
    const bound = new Promise<void>((resolve) => {
      setTimeout(() => {
        timedOut = true;
        resolve();
      }, BOUND_MS);
    });
    const settled = Promise.all(animations.map((a) => a.finished.catch(() => undefined))).then(() => undefined);
    await Promise.race([settled, bound]);
    if (!timedOut) return null;
    const label =
      (el as HTMLElement).id ||
      (wrapper as HTMLElement | null)?.id ||
      `${el.tagName.toLowerCase()}:${(el.textContent ?? '').trim().slice(0, 24)}`;
    const pending = animations
      .filter((a) => a.playState === 'running')
      .map((a) => ('transitionProperty' in a ? (a as CSSTransition).transitionProperty : (a as CSSAnimation).animationName || 'animation'));
    return { label, pending };
  }, RING_WRAPPER_SELECTOR);
}

function describeOutline(o: Outline): string {
  return `${o.style} ${o.width} ${o.color} offset ${o.offset}`;
}

/**
 * `component/focus/<page>/<state>`: every tabbable element the page
 * serves, enumerated by DOM query, plus the injected closed set
 * (the icon-only exception does not apply, since the set carries no
 * icon-only control), under both cookie stamps and the `system` stamp
 * in either preference. A page must serve a nonzero tabbable count
 * and every injected control by role before any ring is judged. Each
 * element's ring is read back at `--ink-primary` by tabbing to it; a
 * control DaisyUI wraps shows one ring, on the wrapper, and none on
 * the focused element inside it. The pixel just inside the ring (the
 * offset gap) and the one just outside it each clear 3:1 against the
 * ring, both sampled above the element's top edge, where the printed
 * surface casts no shadow (the shadow's own offset is bottom-right
 * only); for a control inside a filled alert, those two pixels fall on
 * the alert's fill unless a page-colored halo covers them. The walk
 * also proves coverage by identity: every element
 * {@link enumerateTabbable} finds must be focused at least once (a
 * revisit after a wrap counts once), and the row fails, naming
 * whichever queried element the walk never reached, rather than only
 * comparing a visited count against the query's own total.
 */
async function focusRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const state of ALL_STATES) {
    for (const served of PAGES) {
      const id = `component/focus/${served.name}/${state.id}`;
      const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, state, served);
      try {
        if (!stamped) {
          await report({ id, fixture: false, property: false, detail: problem });
          continue;
        }
        const targets = await enumerateTabbable(visit.page);
        const total = targets.length;
        if (total === 0) {
          await report({ id, fixture: false, property: false, detail: 'no tabbable element found on the page' });
          continue;
        }

        const buttonNames = [
          FIXTURE.btnDefault,
          FIXTURE.btnPrimary,
          FIXTURE.btnSecondary,
          FIXTURE.btnWarning,
          FIXTURE.btnNeutral,
          FIXTURE.btnGhost
        ];
        const missingRoles: string[] = [];
        for (const name of buttonNames) {
          if ((await visit.page.getByRole('button', { name, exact: true }).count()) === 0) missingRoles.push(name);
        }
        if ((await visit.page.getByRole('textbox', { name: 'wrapped', exact: true }).count()) === 0) {
          missingRoles.push(FIXTURE.wrappedInput);
        }
        if ((await visit.page.getByRole('textbox', { name: FIXTURE.input, exact: true }).count()) === 0) {
          missingRoles.push(FIXTURE.input);
        }
        if ((await visit.page.getByRole('link', { name: ALERTS[1].id, exact: true }).count()) === 0) {
          missingRoles.push(`${ALERTS[1].id}'s link`);
        }
        if ((await visit.page.getByRole('button', { name: FIXTURE.alertButton, exact: true }).count()) === 0) {
          missingRoles.push(FIXTURE.alertButton);
        }
        if ((await visit.page.getByRole('textbox', { name: FIXTURE.alertInput, exact: true }).count()) === 0) {
          missingRoles.push(FIXTURE.alertInput);
        }
        if ((await visit.page.getByRole('textbox', { name: 'alert wrapped', exact: true }).count()) === 0) {
          missingRoles.push(FIXTURE.alertWrappedInput);
        }
        if (missingRoles.length > 0) {
          await report({ id, fixture: false, property: false, detail: `missing by role: ${missingRoles.join(', ')}` });
          continue;
        }

        const walk = await walkFocusOrder(visit.page, state.palette, targets);
        await report({ id, ...walk });
      } finally {
        await context.close();
      }
    }
  }
}

/**
 * Tabs through `page`'s whole tab order, asserting the ring (its shape,
 * its color, and its contrast on both sides) and coverage by identity
 * against `targets`, {@link enumerateTabbable}'s own result. The ring is
 * {@link INK_PRIMARY} on the page and {@link NEUTRAL_CONTENT} on the
 * header's bar, where the page's ring would be 2.34:1 on `label`, under
 * the 3:1 floor. Shared by {@link focusRows} (the closed fixture set,
 * after its own role checks) and {@link membersFocusRows} (the real
 * members page, header included).
 */
async function walkFocusOrder(
  page: Page,
  palette: 'label' | 'label-night',
  targets: TabTarget[]
): Promise<{ fixture: boolean; property: boolean; detail: string }> {
  await resetFocusStart(page);
  const problems: string[] = [];
  const visitedProbes = new Set<string>();
  let visited = 0;
  // A margin of 2 over the target count absorbs a cycle that wraps
  // back to the first element before this bound stops it; a landing
  // back on `document.body` (`focusedInfo` returning `null`) ends the
  // loop early regardless.
  for (let i = 0; i < targets.length + 2; i++) {
    await page.keyboard.press('Tab');
    const settleTimeout = await settleFocusTransitions(page);
    if (settleTimeout !== null) {
      problems.push(
        `${settleTimeout.label}: an animation never settled within 2000ms: ${settleTimeout.pending.join(', ') || '(unnamed)'}`
      );
      continue;
    }
    const focused = await focusedInfo(page);
    if (focused === null) break;
    visited++;
    if (focused.probe !== null) visitedProbes.add(focused.probe);
    if (focused.wrapper !== null && focused.own.style !== 'none') {
      problems.push(`${focused.label}: a second ring on the wrapped control itself, ${describeOutline(focused.own)} (want none)`);
      continue;
    }
    const ringOutline = focused.wrapper ?? focused.own;
    const ring = await paintedColor(page, ringOutline.color);
    const want = (focused.onBar ? NEUTRAL_CONTENT : INK_PRIMARY)[palette];
    const offset = focused.place ? -4 : 2;
    if (ringOutline.style !== 'solid' || ringOutline.width !== '2px' || ringOutline.offset !== `${offset}px` || !sameRGBA(ring, hexRGBA(want))) {
      problems.push(`${focused.label}: outline ${describeOutline(ringOutline)} (want solid 2px ${want} offset ${offset}px)`);
      continue;
    }
    const x = Math.round(focused.rect.x + focused.rect.width / 2);
    const clipY = Math.round(focused.rect.y - offset - 3);
    const shot = await page.screenshot({ clip: { x: x - 2, y: clipY, width: 4, height: 5 } });
    const image = decodePNG(shot);
    // The outline band runs from the offset to 2px past it, measured up
    // from the element's top edge, so in this clip it is rows 1 and 2:
    // row 4 is inside the ring and row 0 outside it.
    const inside = pixelRGBA(image, 2, 4);
    const outside = pixelRGBA(image, 2, 0);
    const insideC = contrastRatio(inside, ring);
    const outsideC = contrastRatio(outside, ring);
    if (insideC < 3 || outsideC < 3) {
      problems.push(
        `${focused.label}: ring contrast inside ${insideC.toFixed(2)}:1, outside ${outsideC.toFixed(2)}:1 (want 3:1 or better)`
      );
    }
  }
  if (visited === 0) {
    return { fixture: false, property: false, detail: `tabbing found no focusable element (of ${targets.length} tabbable by query)` };
  }
  const missing = targets.filter((t) => !visitedProbes.has(t.id));
  if (missing.length > 0) {
    problems.push(`never focused: ${missing.map((t) => t.label).join(', ')} (of ${targets.length} queried)`);
  }
  return {
    fixture: true,
    property: problems.length === 0,
    detail:
      problems.length === 0
        ? `${visitedProbes.size} of ${targets.length} tabbable elements visited by identity, every ring clean`
        : problems.join('; ')
  };
}

/** Whether `a` and `b` agree within a tenth of a pixel, absorbing subpixel rounding. */
function closeTo(a: number, b: number, tolerance = 0.1): boolean {
  return Math.abs(a - b) <= tolerance;
}

/**
 * `component/pressed` and `component/reduced-motion`: a pressed
 * button's box moves 2px down and right into its shadow (no motion
 * preference), and does not move under `prefers-reduced-motion:
 * reduce`. `transform` alone would miss DaisyUI's own independent
 * `translate` declaration, which composes with it, so this measures
 * the painted box's own position instead of either CSS property. The
 * fixture state itself is `.btn:active`'s `box-shadow: none`
 * (`lib/styles/buttons.css`), read back alongside the settled
 * position, so a mouse-down that never lands on the button (and so
 * never reaches `:active`) fails the row instead of silently reporting
 * an unmoved box as `fixture: true`.
 */
async function pressedRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const reduce of [false, true]) {
    const id = reduce ? 'component/reduced-motion' : 'component/pressed';
    const context = await browser.newContext(reduce ? { reducedMotion: 'reduce' } : {});
    try {
      const visit = await openBooted(context, endpoints.base, PAGES[0]);
      await injectFixtureControls(visit.page);
      const locator = visit.page.locator(`#${FIXTURE.btnDefault}`);
      const box = await locator.boundingBox();
      if (box === null) {
        await report({ id, fixture: false, property: false, detail: 'the default button has no box' });
        continue;
      }
      await visit.page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
      await visit.page.mouse.down();
      // DaisyUI's `.btn` transitions `box-shadow` (and `transform`)
      // over 0.2s but not `translate`, so the box lands at once while
      // the shadow is still fading; a read immediately after the press
      // would catch the shadow mid-transition. This waits the
      // transition out, then reads the shadow and the box as one
      // settled snapshot of the pressed state.
      await visit.page.waitForTimeout(300);
      const pressedShadow = await computedProperty(visit.page, FIXTURE.btnDefault, 'box-shadow');
      const pressedBox = await locator.boundingBox();
      await visit.page.mouse.up();
      if (pressedShadow !== 'none') {
        await report({
          id,
          fixture: false,
          property: false,
          detail: `the button's box-shadow read ${pressedShadow} while the mouse was held down, so its pressed state was never reached (want none)`
        });
        continue;
      }
      if (pressedBox === null) {
        await report({ id, fixture: false, property: false, detail: 'the default button lost its box while pressed' });
        continue;
      }
      const delta = { x: pressedBox.x - box.x, y: pressedBox.y - box.y };
      const want = reduce ? { x: 0, y: 0 } : { x: 2, y: 2 };
      const moved = closeTo(delta.x, want.x) && closeTo(delta.y, want.y);
      await report({
        id,
        fixture: true,
        property: moved,
        detail: `box moved (${delta.x.toFixed(2)}, ${delta.y.toFixed(2)}) while pressed (want (${want.x}, ${want.y}))`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * `component/pressed/flat`: a ghost button and a link button carry no
 * shadow to press into, so a press moves neither (VI: "Ghost buttons
 * carry no border or shadow"). The fixture state is each button
 * matching `:active` while the mouse is held on it.
 */
async function pressedFlatRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'component/pressed/flat';
  const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, COOKIE_STATES[0]);
  try {
    if (!stamped) {
      await report({ id, fixture: false, property: false, detail: problem });
      return;
    }
    const results: string[] = [];
    let reached = true;
    let still = true;
    for (const name of [FIXTURE.btnGhost, FIXTURE.btnLink]) {
      const locator = visit.page.locator(`#${name}`);
      const box = await locator.boundingBox();
      if (box === null) {
        reached = false;
        results.push(`${name} has no box`);
        continue;
      }
      await visit.page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
      await visit.page.mouse.down();
      await visit.page.waitForTimeout(300);
      const active = await locator.evaluate((el) => el.matches(':active'));
      const pressedBox = await locator.boundingBox();
      await visit.page.mouse.up();
      if (!active || pressedBox === null) {
        reached = false;
        results.push(`${name} never reached :active`);
        continue;
      }
      const delta = { x: pressedBox.x - box.x, y: pressedBox.y - box.y };
      if (!closeTo(delta.x, 0) || !closeTo(delta.y, 0)) still = false;
      results.push(`${name} moved (${delta.x.toFixed(2)}, ${delta.y.toFixed(2)})`);
    }
    await report({ id, fixture: reached, property: reached && still, detail: `${results.join('; ')} (want (0, 0) each)` });
  } finally {
    await context.close();
  }
}

/**
 * `component/surface/*` (VI's printed surface, `lib/themes/surface.css`):
 * the button and card/alert shadows at their documented strengths, the
 * dark keylines, a control's border, and the ghost button's absent
 * border and shadow. Every expectation is a literal computed from the
 * surface tokens' own committed values by a probe on 2026-09-25
 * (Chromium 153 through playwright@1.63.0), never read from the page.
 */
const SURFACE_EXPECTED = {
  buttonShadow: { label: '#7f796b', 'label-night': '#090807' },
  cardShadow: { label: '#948c7e', 'label-night': '#0b0a08' },
  keylineBase: { label: '#1f1b16', 'label-night': '#706a5f' },
  keylineFill: { label: '#1f1b16', 'label-night': '#000000' }
} as const;

/** The single pixel at document coordinates `(x, y)`, read back from a 1x1 screenshot clip. */
async function paintedPixelAt(page: Page, x: number, y: number): Promise<RGBA> {
  const shot = await page.screenshot({ clip: { x, y, width: 1, height: 1 } });
  return pixelRGBA(decodePNG(shot), 0, 0);
}

/**
 * One `component/surface/shadow/<name>/<theme>` row: parses the
 * element's own computed `box-shadow` geometry against `offset` (the
 * hard, unblurred `<offset>px <offset>px 0px 0px` the printed surface
 * always casts), then samples one pixel 1px right of the element's
 * right edge at mid-height (inside the shadow band, expected
 * `wantShadow`) and one pixel `offset + 1` past the right edge
 * (beyond the band, expected the page's own `base-100`).
 */
async function shadowRow(
  page: Page,
  name: string,
  theme: 'label' | 'label-night',
  elementId: string,
  offset: number,
  wantShadowHex: string
): Promise<void> {
  const id = `component/surface/shadow/${name}/${theme}`;
  const boxShadow = await computedProperty(page, elementId, 'box-shadow');
  const geometry = shadowGeometry(boxShadow);
  const wantGeometry = `${offset}px ${offset}px 0px 0px`;
  if (geometry !== wantGeometry) {
    await report({ id, fixture: geometry !== null, property: false, detail: `box-shadow "${boxShadow}" (want geometry ${wantGeometry})` });
    return;
  }
  const rect = await page.evaluate((elId) => {
    const el = document.getElementById(elId);
    if (el === null) throw new Error(`no element #${elId}`);
    const r = el.getBoundingClientRect();
    return { right: r.right, top: r.top, height: r.height };
  }, elementId);
  const midY = Math.round(rect.top + rect.height / 2);
  const insideX = Math.round(rect.right) + 1;
  const outsideX = Math.round(rect.right) + offset + 1;
  const inside = await paintedPixelAt(page, insideX, midY);
  const outside = await paintedPixelAt(page, outsideX, midY);
  const wantShadow = hexRGBA(wantShadowHex);
  const wantBg = hexRGBA(BASE_100[theme]);
  const shadowOK = sameRGBA(inside, wantShadow);
  const bgOK = sameRGBA(outside, wantBg);
  await report({
    id,
    fixture: true,
    property: shadowOK && bgOK,
    detail: `geometry ${geometry}; (${insideX},${midY})=[${inside.join(',')}] want shadow ${wantShadowHex}; (${outsideX},${midY})=[${outside.join(',')}] want bg ${BASE_100[theme]}`
  });
}

/** A computed color that paints nothing: DaisyUI's `#0000` and CSS `transparent` both resolve to it. */
const TRANSPARENT = 'rgba(0, 0, 0, 0)';

async function surfaceRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const state of COOKIE_STATES) {
    const theme = state.palette;
    const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, state);
    try {
      if (!stamped) {
        for (const row of ['keyline-base', 'keyline-fill', 'keyline-outline', 'keyline-controls', 'border-width', 'ghost', 'flat']) {
          await report({ id: `component/surface/${row}/${theme}`, fixture: false, property: false, detail: problem });
        }
        for (const name of ['button', 'card', 'alert']) {
          await report({ id: `component/surface/shadow/${name}/${theme}`, fixture: false, property: false, detail: problem });
        }
        continue;
      }
      await shadowRow(visit.page, 'button', theme, FIXTURE.btnDefault, 2, SURFACE_EXPECTED.buttonShadow[theme]);
      await shadowRow(visit.page, 'card', theme, FIXTURE.card, 3, SURFACE_EXPECTED.cardShadow[theme]);
      await shadowRow(visit.page, 'alert', theme, FIXTURE.alert, 3, SURFACE_EXPECTED.cardShadow[theme]);

      const border = (elementId: string) => paintedProperty(visit.page, elementId, 'border-top-color');
      const defaultBorder = await border(FIXTURE.btnDefault);
      const cardBorder = await border(FIXTURE.card);
      const primaryBorder = await border(FIXTURE.btnPrimary);
      const alertBorder = await border(FIXTURE.alert);
      const wantBase = hexRGBA(SURFACE_EXPECTED.keylineBase[theme]);
      const wantFill = hexRGBA(SURFACE_EXPECTED.keylineFill[theme]);
      await report({
        id: `component/surface/keyline-base/${theme}`,
        fixture: true,
        property: sameRGBA(defaultBorder, wantBase) && sameRGBA(cardBorder, wantBase),
        detail: `default button border [${defaultBorder.join(',')}], card border [${cardBorder.join(',')}] (want ${SURFACE_EXPECTED.keylineBase[theme]})`
      });
      await report({
        id: `component/surface/keyline-fill/${theme}`,
        fixture: true,
        property: sameRGBA(primaryBorder, wantFill) && sameRGBA(alertBorder, wantFill),
        detail: `primary button border [${primaryBorder.join(',')}], alert border [${alertBorder.join(',')}] (want ${SURFACE_EXPECTED.keylineFill[theme]})`
      });

      // An outline button's border is its only edge, so it paints the
      // status's ink (base-content for a status with none), never the
      // fill keyline a filled button of the same status takes.
      const outlineBorders: string[] = [];
      let outlineOK = true;
      for (const b of OUTLINE_BUTTONS) {
        const got = await border(b.id);
        const wantInk = statusInk(theme, b.status);
        if (!sameRGBA(got, hexRGBA(wantInk))) outlineOK = false;
        outlineBorders.push(`${b.id} [${got.join(',')}] want ${wantInk}`);
      }
      await report({
        id: `component/surface/keyline-outline/${theme}`,
        fixture: true,
        property: outlineOK,
        detail: outlineBorders.join(', ')
      });

      // The selection controls' own edges: DaisyUI 5.8.3 draws them at
      // 20% strength, under 3:1 on every base, and the toggle's at 50%.
      const controls = [FIXTURE.checkbox, FIXTURE.radio, FIXTURE.toggle, FIXTURE.fileInput, FIXTURE.select];
      const controlBorders: string[] = [];
      let controlsOK = true;
      for (const control of controls) {
        const got = await border(control);
        if (!sameRGBA(got, wantBase)) controlsOK = false;
        controlBorders.push(`${control} [${got.join(',')}]`);
      }
      await report({
        id: `component/surface/keyline-controls/${theme}`,
        fixture: true,
        property: controlsOK,
        detail: `${controlBorders.join(', ')} (want ${SURFACE_EXPECTED.keylineBase[theme]} each)`
      });

      const defaultBorderWidth = await computedProperty(visit.page, FIXTURE.btnDefault, 'border-top-width');
      const inputBorderWidth = await computedProperty(visit.page, FIXTURE.input, 'border-top-width');
      await report({
        id: `component/surface/border-width/${theme}`,
        fixture: true,
        property: defaultBorderWidth === '2px' && inputBorderWidth === '2px',
        detail: `default button border-top-width ${defaultBorderWidth}, input border-top-width ${inputBorderWidth} (want 2px, 2px)`
      });

      // A flat button keeps a solid border drawn transparent, never
      // `border-style: none`: forced-colors mode repaints a transparent
      // border in the system color, so the control keeps its edge there.
      const flat = async (elementId: string) => ({
        id: elementId,
        shadow: await computedProperty(visit.page, elementId, 'box-shadow'),
        style: await computedProperty(visit.page, elementId, 'border-top-style'),
        color: await computedProperty(visit.page, elementId, 'border-top-color')
      });
      const isFlat = (f: { shadow: string; style: string; color: string }) =>
        f.shadow === 'none' && f.style === 'solid' && f.color === TRANSPARENT;
      const ghost = await flat(FIXTURE.btnGhost);
      await report({
        id: `component/surface/ghost/${theme}`,
        fixture: true,
        property: isFlat(ghost),
        detail: `box-shadow ${ghost.shadow}, border ${ghost.style} ${ghost.color} (want none, solid ${TRANSPARENT})`
      });
      const flats = [
        await flat(FIXTURE.btnDisabled),
        await flat(FIXTURE.btnDisabledClass),
        await flat(FIXTURE.btnLink)
      ];
      await report({
        id: `component/surface/flat/${theme}`,
        fixture: true,
        property: flats.every(isFlat),
        detail: `${flats.map((f) => `${f.id}: box-shadow ${f.shadow}, border ${f.style} ${f.color}`).join('; ')} (want none, solid ${TRANSPARENT} each)`
      });
    } finally {
      await context.close();
    }
  }
}

/** The WCAG 2.2 text floor (SC 1.4.3) every badge and link color must clear. */
const TEXT_FLOOR = 4.5;

/** The ink a status's text paints under `palette`, or base-content for a status with none. */
function statusInk(palette: 'label' | 'label-night', status: Status | null): string {
  return (status === null ? null : STATUS_INK[palette][status]) ?? BASE_CONTENT[palette];
}

/**
 * `component/badge/<state>`: every badge (the plain badge and one per
 * status) under both cookie stamps and the `system` stamp in either
 * preference. A badge is a squared outline (VI ruling 12), so the
 * pixel painted just inside its left padding must be the page's own
 * base-100, which proves both a transparent fill and no noise layer.
 * Its text and border must paint the status's ink (base-content for
 * a status with none), and the text must clear 4.5:1 against that
 * painted ground.
 */
async function badgeRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const state of ALL_STATES) {
    const id = `component/badge/${state.id}`;
    const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, state);
    try {
      if (!stamped) {
        await report({ id, fixture: false, property: false, detail: problem });
        continue;
      }
      const wantGround = hexRGBA(BASE_100[state.palette]);
      const problems: string[] = [];
      const measured: string[] = [];
      for (const badge of BADGES) {
        const rect = await visit.page.evaluate((elId) => {
          const r = document.getElementById(elId)?.getBoundingClientRect();
          return r === undefined ? null : { left: r.left, top: r.top, height: r.height };
        }, badge.id);
        if (rect === null) {
          problems.push(`${badge.id} is absent`);
          continue;
        }
        const text = await paintedProperty(visit.page, badge.id, 'color');
        const edge = await paintedProperty(visit.page, badge.id, 'border-top-color');
        // 2px of border, then 3px into the 10px padding, clear of every glyph.
        const ground = await paintedPixelAt(visit.page, Math.round(rect.left) + 5, Math.round(rect.top + rect.height / 2));
        const wantHex = statusInk(state.palette, badge.status);
        const want = hexRGBA(wantHex);
        const ratio = contrastRatio(text, ground);
        measured.push(`${badge.status ?? 'plain'} ${ratio.toFixed(2)}:1`);
        if (!sameRGBA(ground, wantGround)) {
          problems.push(`${badge.id}: ground [${ground.join(',')}] (want ${BASE_100[state.palette]}, no fill and no noise)`);
        }
        if (!sameRGBA(text, want) || !sameRGBA(edge, want)) {
          problems.push(`${badge.id}: text [${text.join(',')}], border [${edge.join(',')}] (want ${wantHex} both)`);
        }
        if (ratio < TEXT_FLOOR) {
          problems.push(`${badge.id}: text ${ratio.toFixed(2)}:1 on its ground (want ${TEXT_FLOOR}:1 or better)`);
        }
      }
      await report({
        id,
        fixture: true,
        property: problems.length === 0,
        detail: problems.length === 0 ? `every badge clean: ${measured.join(', ')}` : problems.join('; ')
      });
    } finally {
      await context.close();
    }
  }
}

/** Each palette's `--color-error` and `--color-success` fills and `--ink-error`, quoted from VI's tables. */
const STATE_COLORS = {
  label: { error: '#a8261d', success: '#2f6b3a', inkError: '#a4261d' },
  'label-night': { error: '#e0604f', success: '#5a9e66', inkError: '#e37866' }
} as const;

/**
 * `component/input-states/<palette>`: DaisyUI's error and success
 * input modifiers and its `validator` keep their state borders under
 * the component layer's base keyline, and a shown validator hint is
 * set in the error ink rather than the raw error fill (W2.7). The
 * fixture state is the hint shown: DaisyUI makes it visible only on an
 * invalid validator.
 */
async function inputStateRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const state of COOKIE_STATES) {
    const id = `component/input-states/${state.palette}`;
    const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, state);
    try {
      const hintVisible = (await computedProperty(visit.page, FIXTURE.validatorHint, 'visibility')) === 'visible';
      if (!stamped || !hintVisible) {
        await report({ id, fixture: false, property: false, detail: `${problem}; validator hint visible ${hintVisible}` });
        continue;
      }
      const want = STATE_COLORS[state.palette];
      const border = (elementId: string) => paintedProperty(visit.page, elementId, 'border-top-color');
      const checks = [
        { what: `${FIXTURE.inputError} border`, got: await border(FIXTURE.inputError), want: want.error },
        { what: `${FIXTURE.inputSuccess} border`, got: await border(FIXTURE.inputSuccess), want: want.success },
        { what: `${FIXTURE.validator} border`, got: await border(FIXTURE.validator), want: want.error },
        {
          what: `${FIXTURE.validatorHint} text`,
          got: await paintedProperty(visit.page, FIXTURE.validatorHint, 'color'),
          want: want.inkError
        }
      ];
      await report({
        id,
        fixture: true,
        property: checks.every((c) => sameRGBA(c.got, hexRGBA(c.want))),
        detail: checks.map((c) => `${c.what} [${c.got.join(',')}] (want ${c.want})`).join('; ')
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * `component/link/<palette>`: a prose link is DaisyUI's `.link`,
 * underlined at rest, so it never relies on color alone (SC 1.4.1);
 * every `link-<status>` and `.btn-link` paints an ink (base-content
 * for a status with none) that clears 4.5:1 on base-100; and a
 * hovered `a.btn` stays free of the link underline.
 */
async function linkRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const state of COOKIE_STATES) {
    const id = `component/link/${state.palette}`;
    const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, state);
    try {
      if (!stamped) {
        await report({ id, fixture: false, property: false, detail: problem });
        continue;
      }
      const ground = hexRGBA(BASE_100[state.palette]);
      const problems: string[] = [];
      const color = (elementId: string) => paintedProperty(visit.page, elementId, 'color');

      const proseDecoration = await computedProperty(visit.page, FIXTURE.proseLink, 'text-decoration-line');
      if (proseDecoration !== 'underline') problems.push(`${FIXTURE.proseLink} text-decoration-line ${proseDecoration} at rest (want underline)`);
      const inked = [
        ...STATUS_LINKS.map((l) => ({ id: l.id, want: statusInk(state.palette, l.status) })),
        { id: FIXTURE.proseLink, want: INK_PRIMARY[state.palette] },
        { id: FIXTURE.btnLink, want: INK_PRIMARY[state.palette] }
      ];
      for (const link of inked) {
        const got = await color(link.id);
        const ratio = contrastRatio(got, ground);
        if (!sameRGBA(got, hexRGBA(link.want)) || ratio < TEXT_FLOOR) {
          problems.push(`${link.id}: [${got.join(',')}] at ${ratio.toFixed(2)}:1 (want ${link.want}, ${TEXT_FLOOR}:1 or better)`);
        }
      }

      const box = await visit.page.locator(`#${FIXTURE.anchorBtn}`).boundingBox();
      if (box === null) {
        problems.push(`${FIXTURE.anchorBtn} has no box`);
      } else {
        await visit.page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
        const hovered = await visit.page.locator(`#${FIXTURE.anchorBtn}`).evaluate((el) => el.matches(':hover'));
        const decoration = await computedProperty(visit.page, FIXTURE.anchorBtn, 'text-decoration-line');
        if (!hovered) problems.push(`${FIXTURE.anchorBtn} never reached :hover`);
        if (decoration !== 'none') problems.push(`${FIXTURE.anchorBtn} hovered text-decoration-line ${decoration} (want none)`);
      }
      await report({
        id,
        fixture: true,
        property: problems.length === 0,
        detail: problems.length === 0 ? `prose link underlined at rest; ${inked.length} inked links clean; a.btn hover plain` : problems.join('; ')
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * The control specimen: the markup of the controls the visual identity
 * spec's control system adds, injected into a booted page's `main`.
 * No page renders `ChoiceGroup.svelte` yet, so its markup is repeated
 * here element for element (the fieldset, the legend, the frame, and one
 * label per answer around a visually hidden radio, its icon, its text,
 * and its check); `uploader-ready` asserts the real component. Every
 * class is a literal in this file so Tailwind's scan emits it, which is
 * also how the specimen's primary toggle and warning-ink status line
 * (`controls.html`'s "Switches and marks" and "Messages") reach the
 * bundle before a page uses them.
 */
const SPEC = {
  choiceGroup: 'rendered-cs-choice-group',
  choice: (n: number) => `rendered-cs-choice-${n}`,
  radio: (n: number) => `rendered-cs-radio-${n}`,
  check: (n: number) => `rendered-cs-check-${n}`,
  field: 'rendered-cs-field',
  disabledField: 'rendered-cs-disabled-field',
  placeholderField: 'rendered-cs-placeholder-field',
  alert: (tone: string) => `rendered-cs-alert-${tone}`,
  button: (kind: string, status: Status | null) => `rendered-cs-${kind}-${status ?? 'plain'}`
} as const;

/** The specimen choice group's answers: three of the upload's source answers, the first one chosen. */
const SPEC_CHOICES: { value: string; label: string; icon: IconName }[] = [
  { value: 'bought', label: 'Paid download', icon: 'download-simple' },
  { value: 'free_download', label: 'Free download', icon: 'tag' },
  { value: 'cd', label: 'My CD', icon: 'disc' }
];

/** The tinted alerts the alert row reads, with the ink each tone's border must paint (`null`: the base keyline). */
const SPEC_ALERTS: { tone: string; className: string; status: Status | null }[] = [
  { tone: 'plain', className: 'alert alert-soft', status: null },
  { tone: 'info', className: 'alert alert-soft alert-info', status: 'info' },
  { tone: 'success', className: 'alert alert-soft alert-success', status: 'success' },
  { tone: 'warning', className: 'alert alert-soft alert-warning', status: 'warning' },
  { tone: 'error', className: 'alert alert-soft alert-error', status: 'error' }
];

/** The unfilled button kinds whose resting text DaisyUI paints in the raw fill. */
const UNFILLED_BUTTONS: { kind: string; className: string }[] = [
  { kind: 'dash', className: 'btn btn-dash' },
  { kind: 'outline', className: 'btn btn-outline' },
  { kind: 'ghost', className: 'btn btn-ghost' }
];

function specimenIcon(name: IconName): string {
  return `<svg xmlns="http://www.w3.org/2000/svg" aria-hidden="true" width="18" height="18" viewBox="0 0 256 256" fill="currentColor"><path d="${ICONS[name]}"></path></svg>`;
}

function specimenMarkup(): string {
  const answers = SPEC_CHOICES.map(
    (c, n) =>
      `<label id="${SPEC.choice(n)}" class="choice"><input id="${SPEC.radio(n)}" type="radio" class="sr-only" name="rendered-cs-source" value="${c.value}"${n === 0 ? ' checked' : ''}>${specimenIcon(c.icon)}<span>${c.label}</span><span id="${SPEC.check(n)}" class="choice-check">${specimenIcon('check')}</span></label>`
  ).join('');
  const buttons = UNFILLED_BUTTONS.flatMap((b) =>
    [null, ...STATUSES].map((s) => {
      const cls = s === null ? b.className : `${b.className} btn-${s}`;
      return `<button id="${SPEC.button(b.kind, s)}" class="${cls}">${b.kind} ${s ?? 'plain'}</button>`;
    })
  );
  return [
    `<fieldset class="fieldset"><legend class="fieldset-legend">Where did these files come from?</legend><div id="${SPEC.choiceGroup}" class="choice-group">${answers}</div></fieldset>`,
    `<input id="${SPEC.field}" type="text" class="input" aria-label="${SPEC.field}">`,
    `<input id="${SPEC.disabledField}" type="text" class="input" disabled aria-label="${SPEC.disabledField}">`,
    `<input id="${SPEC.placeholderField}" type="text" class="input" placeholder="A store name" aria-label="${SPEC.placeholderField}">`,
    ...SPEC_ALERTS.map((a) => `<div id="${SPEC.alert(a.tone)}" role="status" class="${a.className}"><p>A ${a.tone} message</p></div>`),
    `<div class="flex flex-wrap gap-2">${buttons.join('')}</div>`,
    `<input type="checkbox" class="toggle toggle-primary" checked aria-label="rendered-cs-toggle">`,
    `<p class="text-ink-warning">A status line in the warning ink</p>`
  ].join('');
}

/** Whether two painted colors agree within `tolerance` on every channel. */
function nearRGBA(a: RGBA, b: RGBA, tolerance = 2): boolean {
  return a.every((byte, i) => Math.abs(byte - b[i]) <= tolerance);
}

/**
 * The pixel at the horizontal middle of `elementId`, 9px below its top
 * edge: inside the answer's ground, clear of the chosen rule and of the
 * vertically centered text and icons.
 */
async function groundOf(page: Page, elementId: string): Promise<RGBA> {
  const r = await page.locator(`#${elementId}`).boundingBox();
  if (r === null) throw new Refusal(`#${elementId} has no box`);
  return paintedPixelAt(page, Math.floor(r.x + r.width / 2), Math.floor(r.y + 9));
}

/** The pixel 1px inside `elementId`'s left edge at its vertical middle, where a chosen answer draws its rule. */
async function ruleOf(page: Page, elementId: string): Promise<RGBA> {
  const r = await page.locator(`#${elementId}`).boundingBox();
  if (r === null) throw new Refusal(`#${elementId} has no box`);
  return paintedPixelAt(page, Math.floor(r.x + 1), Math.floor(r.y + r.height / 2));
}

/**
 * The 10 percent primary tint a chosen answer paints, per palette:
 * `--color-primary` mixed 10 percent into base-100 in OKLab, computed
 * outside the browser from VI's palette tables (#c1352b into #f4ead3
 * and into #1c1916) on 2026-12-10.
 */
const CHOSEN_TINT = { label: '#f1d9c2', 'label-night': '#2b1d19' } as const;

/**
 * The field fill's contrast against the page, per palette (VI's surface
 * ladder: 1.11:1 by day, 1.23:1 at night), and the placeholder's on the
 * fill, computed outside the browser on 2026-12-10 from VI's palette
 * tables: base-100 mixed 45 and 91 percent into white in OKLab, and
 * base-content at 66 percent alpha composited over that fill. The
 * placeholder value is VI's ruled recipe ("5.4:1 on the field"), so a
 * row holds it within 0.1 as well as at the 4.5:1 floor: Chromium
 * resolves the mix 0.06 to 0.07 under the outside computation, and
 * the old 62 percent sits 0.6 under it.
 */
const FIELD_FILL_RATIO = { label: 1.11, 'label-night': 1.23 } as const;
const PLACEHOLDER_RATIO = { label: 5.37, 'label-night': 5.83 } as const;

/** One palette's verdict for a specimen row: whether it stood up its fixture state, and whether the property held. */
interface Verdict {
  fixture: boolean;
  property: boolean;
  detail: string;
}

/**
 * `component/choice-group/chosen`, one palette: the chosen answer (the
 * fixture's first, checked in the markup) draws its `--ink-primary`
 * rule inside the frame over the 10 percent primary tint and shows its
 * check, its icon and check both set in the ink, while a resting answer
 * paints the frame's base-100, keeps its icon in base-content, and
 * hides its check. The fixture state is the first radio reading
 * `:checked`.
 */
async function chosenVerdict(p: Page, palette: 'label' | 'label-night'): Promise<Verdict> {
  if (!(await p.locator(`#${SPEC.radio(0)}`).isChecked())) {
    return { fixture: false, property: false, detail: `${palette}: the first answer is not checked` };
  }
  const inked = async (sel: string) => paintedColor(p, await p.locator(sel).evaluate((el) => getComputedStyle(el).color));
  const tint = await groundOf(p, SPEC.choice(0));
  const rule = await ruleOf(p, SPEC.choice(0));
  const resting = await groundOf(p, SPEC.choice(1));
  const icon = await inked(`#${SPEC.choice(0)} > svg`);
  const check = await inked(`#${SPEC.check(0)}`);
  const restingIcon = await inked(`#${SPEC.choice(1)} > svg`);
  const checkShown = await p.locator(`#${SPEC.check(0)}`).isVisible();
  const restingCheck = await p.locator(`#${SPEC.check(1)}`).isVisible();
  const property =
    nearRGBA(tint, hexRGBA(CHOSEN_TINT[palette])) &&
    nearRGBA(rule, hexRGBA(INK_PRIMARY[palette])) &&
    sameRGBA(icon, hexRGBA(INK_PRIMARY[palette])) &&
    sameRGBA(check, hexRGBA(INK_PRIMARY[palette])) &&
    sameRGBA(restingIcon, hexRGBA(BASE_CONTENT[palette])) &&
    nearRGBA(resting, hexRGBA(BASE_100[palette])) &&
    checkShown &&
    !restingCheck;
  return {
    fixture: true,
    property,
    detail: `${palette}: tint [${tint.join(',')}] want ${CHOSEN_TINT[palette]}; rule [${rule.join(',')}] want ${INK_PRIMARY[palette]}; icon [${icon.join(',')}] and check [${check.join(',')}] want ${INK_PRIMARY[palette]}; resting icon [${restingIcon.join(',')}] want ${BASE_CONTENT[palette]}; resting [${resting.join(',')}] want ${BASE_100[palette]}; check shown ${checkShown}, resting check shown ${restingCheck}`
  };
}

/**
 * `component/field-fill/<light|dark>`: an empty `.input`'s background
 * paints the field fill, whose contrast with the page's base-100 is
 * VI's ratio within 0.02, so the field sits a step lighter than the
 * page, while a disabled one keeps DaisyUI's base-200 ground and no
 * inset shadow.
 */
async function fieldFillVerdict(p: Page, palette: 'label' | 'label-night'): Promise<Verdict> {
  const fill = await paintedProperty(p, SPEC.field, 'background-color');
  const ratio = contrastRatio(fill, hexRGBA(BASE_100[palette]));
  const want = FIELD_FILL_RATIO[palette];
  const disabled = await paintedProperty(p, SPEC.disabledField, 'background-color');
  const disabledShadow = await computedProperty(p, SPEC.disabledField, 'box-shadow');
  return {
    fixture: true,
    property:
      fill[3] === 255 &&
      Math.abs(ratio - want) <= 0.02 &&
      sameRGBA(disabled, hexRGBA(BASE_200[palette])) &&
      disabledShadow === 'none',
    detail: `fill [${fill.join(',')}] at ${ratio.toFixed(3)}:1 on ${BASE_100[palette]} (want ${want}:1 within 0.02, opaque); disabled [${disabled.join(',')}] shadow ${disabledShadow} (want ${BASE_200[palette]}, none)`
  };
}

/**
 * `component/placeholder-contrast/<light|dark>`: an `.input`'s
 * placeholder, painted over the field's own fill, clears 4.5:1 and sits
 * at VI's ruled ratio. The fixture state is the placeholder showing
 * (the field is empty).
 */
async function placeholderVerdict(p: Page, palette: 'label' | 'label-night'): Promise<Verdict> {
  const field = p.locator(`#${SPEC.placeholderField}`);
  if (!(await field.evaluate((el) => el.matches(':placeholder-shown')))) {
    return { fixture: false, property: false, detail: 'the placeholder is not shown' };
  }
  const { fill, text } = await field.evaluate((el) => ({
    fill: getComputedStyle(el).backgroundColor,
    text: getComputedStyle(el, '::placeholder').color
  }));
  const ground = await paintedColor(p, fill);
  const composited = over(await paintedColor(p, text), ground);
  const ratio = contrastRatio(composited, ground);
  const want = PLACEHOLDER_RATIO[palette];
  return {
    fixture: true,
    property: ratio >= TEXT_FLOOR && Math.abs(ratio - want) <= 0.1,
    detail: `placeholder ${text} over fill ${fill}: [${composited.join(',')}] on [${ground.join(',')}] at ${ratio.toFixed(2)}:1 (want ${TEXT_FLOOR}:1 or better and ${want}:1 within 0.1)`
  };
}

/**
 * `component/alert-tint`, one palette: every tinted alert
 * (`Alert.svelte`'s `alert-soft`, plain and per status) is a panel, not
 * a fill: its background is tinted off base-100 and sits within 1.2:1
 * of it, its border paints the tone's ink (the base keyline for the
 * plain one), and its text paints base-content at 4.5:1 or better on
 * the panel.
 */
async function alertTintVerdict(p: Page, palette: 'label' | 'label-night'): Promise<Verdict> {
  const problems: string[] = [];
  const measured: string[] = [];
  for (const a of SPEC_ALERTS) {
    const elId = SPEC.alert(a.tone);
    const bg = await paintedProperty(p, elId, 'background-color');
    const border = await paintedProperty(p, elId, 'border-top-color');
    const text = await paintedProperty(p, elId, 'color');
    const wantBorder = a.status === null ? SURFACE_EXPECTED.keylineBase[palette] : statusInk(palette, a.status);
    const panel = contrastRatio(bg, hexRGBA(BASE_100[palette]));
    const legible = contrastRatio(text, bg);
    measured.push(`${palette} ${a.tone}: panel ${panel.toFixed(2)}:1, text ${legible.toFixed(2)}:1`);
    if (bg[3] !== 255 || panel > 1.2 || sameRGBA(bg, hexRGBA(BASE_100[palette]))) {
      problems.push(`${palette} ${a.tone}: background [${bg.join(',')}] at ${panel.toFixed(2)}:1 to base-100 (want a tint, not base-100, within 1.2:1)`);
    }
    if (!sameRGBA(border, hexRGBA(wantBorder))) problems.push(`${palette} ${a.tone}: border [${border.join(',')}] (want ${wantBorder})`);
    if (!sameRGBA(text, hexRGBA(BASE_CONTENT[palette])) || legible < TEXT_FLOOR) {
      problems.push(`${palette} ${a.tone}: text [${text.join(',')}] at ${legible.toFixed(2)}:1 (want ${BASE_CONTENT[palette]}, ${TEXT_FLOOR}:1 or better)`);
    }
  }
  return { fixture: true, property: problems.length === 0, detail: (problems.length === 0 ? measured : problems).join('; ') };
}

/**
 * `component/btn-dash-contrast`, one palette: every dash, outline, and
 * ghost button, plain and per status, paints its resting text in the
 * status's ink (base-content for a status with none) at 4.5:1 or better
 * on base-100. A hovered status outline button fills, and its border
 * then takes the fill keyline, never the ink. It hovers, so it runs
 * last on its page.
 */
async function btnDashVerdict(p: Page, palette: 'label' | 'label-night'): Promise<Verdict> {
  const problems: string[] = [];
  const ground = hexRGBA(BASE_100[palette]);
  let count = 0;
  for (const b of UNFILLED_BUTTONS) {
    for (const s of [null, ...STATUSES]) {
      const elId = SPEC.button(b.kind, s);
      const text = await paintedProperty(p, elId, 'color');
      const want = statusInk(palette, s);
      const ratio = contrastRatio(text, ground);
      count++;
      if (!sameRGBA(text, hexRGBA(want)) || ratio < TEXT_FLOOR) {
        problems.push(`${palette} ${elId}: text [${text.join(',')}] at ${ratio.toFixed(2)}:1 (want ${want}, ${TEXT_FLOOR}:1 or better)`);
      }
    }
  }
  const hoverId = SPEC.button('outline', 'primary');
  await p.locator(`#${hoverId}`).hover();
  // DaisyUI transitions a button's border over 0.2s; read it settled.
  await p.waitForTimeout(300);
  if (!(await p.locator(`#${hoverId}`).evaluate((el) => el.matches(':hover')))) {
    return { fixture: false, property: false, detail: `${palette} ${hoverId} never reached :hover` };
  }
  const hoverBorder = await paintedProperty(p, hoverId, 'border-top-color');
  const wantFill = SURFACE_EXPECTED.keylineFill[palette];
  if (!sameRGBA(hoverBorder, hexRGBA(wantFill))) {
    problems.push(`${palette} ${hoverId} hovered border [${hoverBorder.join(',')}] (want ${wantFill})`);
  }
  return {
    fixture: true,
    property: problems.length === 0,
    detail: problems.length === 0 ? `${palette}: ${count} resting button texts at their inks; hovered outline border at the fill keyline` : problems.join('; ')
  };
}

/** Folds one row's per-palette verdicts into the single report a palette-free row ID makes. */
function joinVerdicts(verdicts: Verdict[]): Verdict {
  const fixture = verdicts.every((v) => v.fixture);
  return { fixture, property: fixture && verdicts.every((v) => v.property), detail: verdicts.map((v) => v.detail).join('; ') };
}

/**
 * The control system's rows that read a resting page, on one specimen
 * page per stamp: both cookie stamps and the `system` stamp in either
 * preference, since `system` reaches the field fill through its own
 * `light-dark()` declaration. `component/field-fill/<scheme>` and
 * `component/placeholder-contrast/<scheme>` each fold the two stamps of
 * their scheme, and `component/choice-group/chosen`,
 * `component/alert-tint`, and `component/btn-dash-contrast` fold all
 * four. Every row's fixture state needs the document stamped first.
 */
async function controlSpecimenRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  const folded = new Map<string, Verdict[]>();
  const fold = (id: string, v: Verdict) => folded.set(id, [...(folded.get(id) ?? []), v]);
  for (const state of ALL_STATES) {
    const palette = state.palette;
    const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, state, PAGES[0], {
      markup: specimenMarkup()
    });
    try {
      const unstamped: Verdict = { fixture: false, property: false, detail: `${state.id}: ${problem}` };
      const run = async (check: (p: Page, palette: 'label' | 'label-night') => Promise<Verdict>): Promise<Verdict> => {
        const v = stamped ? await check(visit.page, palette) : unstamped;
        return { ...v, detail: `${state.id}: ${v.detail}` };
      };
      fold(`component/field-fill/${state.scheme}`, await run(fieldFillVerdict));
      fold(`component/placeholder-contrast/${state.scheme}`, await run(placeholderVerdict));
      fold('component/choice-group/chosen', await run(chosenVerdict));
      fold('component/alert-tint', await run(alertTintVerdict));
      fold('component/btn-dash-contrast', await run(btnDashVerdict));
    } finally {
      await context.close();
    }
  }
  for (const [id, verdicts] of folded) await report({ id, ...joinVerdicts(verdicts) });
}

/**
 * `component/choice-group/keys`: the group is native radios, so arrow
 * keys move the choice and the chosen recipe follows it. The fixture
 * state is the first answer focused by a click on its label.
 */
async function choiceGroupKeysRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'component/choice-group/keys';
  const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, COOKIE_STATES[0], PAGES[0], {
    markup: specimenMarkup()
  });
  try {
    const p = visit.page;
    await p.locator(`#${SPEC.choice(0)}`).click();
    const focused = await p.evaluate(() => document.activeElement?.id ?? '');
    if (!stamped || focused !== SPEC.radio(0)) {
      await report({ id, fixture: false, property: false, detail: `${problem}; focused ${JSON.stringify(focused)} (want ${SPEC.radio(0)})` });
      return;
    }
    const state = async () =>
      p.evaluate(
        (ids: string[]) => ({
          active: document.activeElement?.id ?? '',
          checked: ids.filter((i) => (document.getElementById(i) as HTMLInputElement | null)?.checked)
        }),
        SPEC_CHOICES.map((_, n) => SPEC.radio(n))
      );
    await p.keyboard.press('ArrowDown');
    const down = await state();
    // The tint arrives over the state change's 200 ms.
    await p.waitForTimeout(300);
    const tintMoved = nearRGBA(await groundOf(p, SPEC.choice(1)), hexRGBA(CHOSEN_TINT.label));
    await p.keyboard.press('ArrowUp');
    const up = await state();
    const ok =
      down.active === SPEC.radio(1) &&
      down.checked.join() === SPEC.radio(1) &&
      tintMoved &&
      up.active === SPEC.radio(0) &&
      up.checked.join() === SPEC.radio(0);
    await report({
      id,
      fixture: true,
      property: ok,
      detail: `ArrowDown: focus ${down.active}, checked ${down.checked.join()}, tint moved ${tintMoved}; ArrowUp: focus ${up.active}, checked ${up.checked.join()}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `header/wordmark-phone`: the signed-in header's first row paints the
 * mark, the wordmark, the theme menu's button, and the member's name,
 * each whole inside the viewport and none overlapping another, with no
 * sideways scroll. The home link's accessible name is "dubplate". Checked
 * at 320, 390, and 640px in both color schemes. Reuses the header's
 * signed-in session cookie.
 */
async function headerWordmarkPhoneRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'header/wordmark-phone';
  const details: string[] = [];
  let property = true;
  for (const width of [320, 390, 640]) {
    for (const scheme of ['light', 'dark'] as const) {
      const context = await browser.newContext({ viewport: { width, height: 900 }, colorScheme: scheme });
      try {
        const visit = await openMembers(context, endpoints, session);
        await visit.page.locator('#name-menu', { hasText: endpoints.adminDisplayName }).waitFor({ timeout: BOOT_TIMEOUT_MS });
        const shown = await visit.page.evaluate(() => {
          const box = (el: Element | null) => {
            if (el === null) return null;
            const r = el.getBoundingClientRect();
            const s = getComputedStyle(el);
            const painted = s.display !== 'none' && s.visibility === 'visible' && r.width > 1 && r.height > 1;
            return { left: r.left, right: r.right, painted, inside: r.left >= 0 && r.right <= window.innerWidth };
          };
          const buttons = Array.from(document.querySelectorAll('.site-header .navbar-end button')).filter((b) => box(b)?.painted);
          const controls = [
            box(document.querySelector('.site-header .navbar-start img')),
            box(document.querySelector('.site-header .navbar-start .display')),
            box(document.querySelector('#theme-menu')),
            box(document.querySelector('#name-menu'))
          ];
          const ordered = controls.every((c, i) => c !== null && c.painted && c.inside && (i === 0 || c.left >= (controls[i - 1]?.right ?? 0)));
          return {
            controls: ordered,
            buttons: buttons.map((b) => (b.textContent ?? '').trim()),
            homeName: document.querySelector('.site-header .navbar-start a')?.textContent?.trim() ?? '',
            noScroll: document.documentElement.scrollWidth <= window.innerWidth
          };
        });
        const ok = shown.controls && shown.noScroll && shown.homeName === 'dubplate' && JSON.stringify(shown.buttons) === JSON.stringify(['', endpoints.adminDisplayName]);
        property = property && ok;
        details.push(
          `${width}px ${scheme}: controls whole and apart ${shown.controls}, no sideways scroll ${shown.noScroll}, home name ${JSON.stringify(shown.homeName)}, buttons ${JSON.stringify(shown.buttons)} (want the theme menu's icon, then the name)`
        );
      } finally {
        await context.close();
      }
    }
  }
  await report({ id, fixture: true, property, detail: details.join('; ') });
}

/**
 * `component/utility-wins`: a Tailwind utility in markup beats the
 * component layer, which shares its cascade layer. The fixture state
 * is the plain badge squared by the layer (DaisyUI's own badge is
 * rounded), proving the layer's rule applies at all; the property is
 * `rounded-full` rounding a badge again.
 */
async function utilityWinsRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'component/utility-wins';
  const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, COOKIE_STATES[0]);
  try {
    const plain = await computedProperty(visit.page, BADGES[0].id, 'border-top-left-radius');
    const utility = await computedProperty(visit.page, FIXTURE.badgeUtility, 'border-top-left-radius');
    const fixture = stamped && plain === '0px';
    await report({
      id,
      fixture,
      property: fixture && utility !== '0px',
      detail: `${problem} plain badge radius ${plain} (want 0px); rounded-full badge radius ${utility} (want nonzero)`.trim()
    });
  } finally {
    await context.close();
  }
}

/**
 * The three embedded faces (VI "Type"), their files, and the family
 * name each `@font-face` rule declares, quoted from
 * web/src/lib/themes/fonts.css.
 */
const FACES: { id: string; family: string; file: string }[] = [
  { id: 'alfa-slab-one', family: 'Alfa Slab One', file: 'AlfaSlabOne-Regular.woff2' },
  { id: 'work-sans', family: 'Work Sans', file: 'WorkSans-Variable.woff2' },
  { id: 'ibm-plex-mono', family: 'IBM Plex Mono', file: 'IBMPlexMono-Regular.woff2' }
];

/**
 * `fonts/<face>`: each face loads, and its file is fetched from inside
 * the owned prefix. The fixture state is the face declared in
 * `document.fonts`. Then `.display` sets the slab face, at weight 400,
 * and that face is the one loaded (`component/display-face`).
 */
async function fontRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  const paths = prefixPaths(endpoints.base);
  // A face in use on the page (Work Sans sets the body) is fetched
  // while the page loads, so the log is read from before it opens.
  const from = (await requestLog(endpoints.requestLog)).length;
  const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, COOKIE_STATES[0]);
  try {
    for (const face of FACES) {
      const id = `fonts/${face.id}`;
      const declared = await visit.page.evaluate(
        (family) => [...document.fonts].some((f) => f.family.replace(/["']/g, '') === family),
        face.family
      );
      if (!stamped || !declared) {
        await report({ id, fixture: false, property: false, detail: `${problem}; ${face.family} declared ${declared}` });
        continue;
      }
      // `document.fonts.load` rejects when a face's file fails to load,
      // so the rejection is this row's failure, never the run's.
      const statuses = await visit.page.evaluate(async (family) => {
        try {
          return (await document.fonts.load(`400 16px "${family}"`)).map((f) => f.status);
        } catch (err) {
          return [`rejected: ${err instanceof Error ? err.message : String(err)}`];
        }
      }, face.family);
      const filePath = `${paths.prefix}fonts/${face.file}`;
      const records = await logSince(endpoints.requestLog, from, (r) => r.path === filePath, ICON_TIMEOUT_MS);
      const fetched = records.some((r) => r.method === 'GET' && r.path === filePath);
      await report({
        id,
        fixture: true,
        property: statuses.length > 0 && statuses.every((s) => s === 'loaded') && fetched,
        detail: `load statuses ${JSON.stringify(statuses)}; GET ${filePath} logged ${fetched}; all ${describe(records)}`
      });
    }

    const id = 'component/display-face';
    const family = await computedProperty(visit.page, FIXTURE.display, 'font-family');
    const weight = await computedProperty(visit.page, FIXTURE.display, 'font-weight');
    const loaded = await visit.page.evaluate(() => document.fonts.check('400 16px "Alfa Slab One"'));
    await report({
      id,
      fixture: stamped,
      property: stamped && family.startsWith('"Alfa Slab One"') && weight === '400' && loaded,
      detail: `${problem} .display font-family ${family}, font-weight ${weight} (want "Alfa Slab One" first, 400); face loaded ${loaded}`.trim()
    });
  } finally {
    await context.close();
  }
}

/**
 * `component/page-title`: the label rule sits under the title, a 3px
 * line over a 1px line (VI "Component layer"), and nothing frames it
 * from above.
 */
async function pageTitleRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'component/page-title';
  const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, COOKIE_STATES[0]);
  try {
    const got = await visit.page.evaluate((elId) => {
      const el = document.getElementById(elId);
      if (el === null) throw new Error(`no element #${elId}`);
      const after = getComputedStyle(el, '::after');
      return {
        content: after.content,
        top: after.borderTopWidth,
        bottom: after.borderBottomWidth,
        own: getComputedStyle(el).borderTopWidth
      };
    }, FIXTURE.pageTitle);
    const fixture = stamped && got.content !== 'none';
    await report({
      id,
      fixture,
      property: fixture && got.top === '3px' && got.bottom === '1px' && got.own === '0px',
      detail: `${problem} ::after content ${got.content}, border-top ${got.top}, border-bottom ${got.bottom}; the title's own border-top ${got.own} (want 3px, 1px, 0px)`.trim()
    });
  } finally {
    await context.close();
  }
}

/**
 * `component/reduced-motion/kill-switch`: under `prefers-reduced-motion:
 * reduce`, every transition and animation in the closed set lasts 0 s,
 * DaisyUI's own included (W9.3). The
 * fixture state is the default button declaring DaisyUI's transition,
 * so the row cannot pass on a set with nothing to stop.
 */
async function killSwitchRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'component/reduced-motion/kill-switch';
  const { context, visit, stamped, problem } = await openThemedFixture(browser, endpoints, COOKIE_STATES[0], PAGES[0], {
    reducedMotion: 'reduce'
  });
  try {
    const got = await visit.page.evaluate((btnId) => {
      const seconds = (list: string) => list.split(',').map((d) => parseFloat(d));
      const longest: { what: string; s: number }[] = [];
      for (const el of document.querySelectorAll('main *')) {
        for (const pseudo of [null, '::before', '::after']) {
          const style = getComputedStyle(el, pseudo);
          const worst = Math.max(...seconds(style.transitionDuration), ...seconds(style.animationDuration));
          if (worst > 0) longest.push({ what: `${el.id || el.tagName.toLowerCase()}${pseudo ?? ''}`, s: worst });
        }
      }
      const btn = document.getElementById(btnId);
      return {
        reduce: matchMedia('(prefers-reduced-motion: reduce)').matches,
        property: btn === null ? '' : getComputedStyle(btn).transitionProperty,
        longest
      };
    }, FIXTURE.btnDefault);
    const fixture = stamped && got.reduce && got.property.includes('box-shadow');
    await report({
      id,
      fixture,
      property: fixture && got.longest.length === 0,
      detail: `${problem} reduce matched ${got.reduce}; default button transition-property ${got.property}; over 0s: ${JSON.stringify(got.longest.slice(0, 8))}`.trim()
    });
  } finally {
    await context.close();
  }
}

/**
 * An outcome's announcement class (the state table's "Class" column),
 * read independently of the tone `web/src/lib/feedback.ts` gives it,
 * which cannot be imported here: that module imports
 * `#lib/copy/deck.js`, and Node resolves that subpath import literally
 * to a `.js` file that does not exist, where Vite and TypeScript map
 * it to `deck.ts`. Re-deriving it from the state table is what
 * lets this row prove the page's own classification, rather than
 * assuming it.
 */
type OutcomeClass = 'status' | 'warning' | 'error';
function outcomeClass(outcome: string): OutcomeClass {
  if (outcome === 'failed' || outcome === 'network_failure') return 'warning';
  if (
    outcome === 'sent' ||
    outcome === 'requested' ||
    outcome === 'unknown' ||
    outcome === 'rate_limited' ||
    outcome === 'signed_in' ||
    outcome === 'signed_out'
  ) {
    return 'status';
  }
  return 'error';
}

/**
 * Static markup every page must carry regardless of outcome: one
 * `h1`, no `placeholder` attribute, the login page's email input
 * declaring `autocomplete="email"`, none of the forbidden button
 * shapes (`.btn-outline`, `.btn-dash`, a status-modified
 * `.btn-ghost`: DaisyUI 5 paints their text from an unfixed
 * variable, so their text contrast cannot be trusted), no control
 * painted on `base-300`, and the skip link first in tab order.
 */
async function staticMarkupRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const served of PAGES) {
    const id = `auth/static/${served.name}`;
    const context = await browser.newContext();
    try {
      const visit = await openBooted(context, endpoints.base, served);
      const info = await visit.page.evaluate(() => ({
        h1Count: document.querySelectorAll('h1').length,
        placeholderInputs: document.querySelectorAll('input[placeholder]').length,
        emailAutocomplete: document.querySelector('input[type="email"]')?.getAttribute('autocomplete') ?? null,
        forbiddenButtons: [...document.querySelectorAll('.btn')].filter((el) => {
          const c = el.className;
          return (
            /\bbtn-outline\b/.test(c) ||
            /\bbtn-dash\b/.test(c) ||
            (/\bbtn-ghost\b/.test(c) && /\bbtn-(primary|secondary|accent|neutral|info|success|warning|error)\b/.test(c))
          );
        }).length,
        base300Controls: document.querySelectorAll('[class*="base-300"]').length
      }));
      await resetFocusStart(visit.page);
      await visit.page.keyboard.press('Tab');
      const firstFocused = await visit.page.evaluate(() => {
        const el = document.activeElement;
        return {
          tag: el?.tagName ?? null,
          href: el instanceof HTMLAnchorElement ? el.getAttribute('href') : null
        };
      });
      const skipFirst = firstFocused.tag === 'A' && firstFocused.href === '#main';
      const emailOK = served.name !== 'login' || info.emailAutocomplete === 'email';
      await report({
        id,
        fixture: true,
        property:
          info.h1Count === 1 &&
          info.placeholderInputs === 0 &&
          emailOK &&
          info.forbiddenButtons === 0 &&
          info.base300Controls === 0 &&
          skipFirst,
        detail: `h1 count ${info.h1Count}; placeholder inputs ${info.placeholderInputs}; email autocomplete ${JSON.stringify(info.emailAutocomplete)}; forbidden buttons ${info.forbiddenButtons}; base-300 controls ${info.base300Controls}; first focused ${JSON.stringify(firstFocused)}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * The login `h1` is the served site name literally, with no element
 * created from it (L2's routed rule proven again in the browser): the
 * fixture carries `"`, `<`, and `&`, so a page that rendered it with
 * `{@html}` would either fail the text match or leave a child element
 * inside the heading.
 */
async function siteNameHeadingRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/login/site-name-heading';
  const context = await browser.newContext();
  try {
    const { visit } = await open(context, new URL('login', endpoints.base).href, 'load');
    const metaPresent = await visit.page.evaluate(() => document.querySelector('meta[name="dubplate-site-name"]') !== null);
    if (!metaPresent) {
      await report({ id, fixture: false, property: false, detail: 'served document carries no dubplate-site-name meta' });
      return;
    }
    let text = '';
    let childCount = -1;
    try {
      const heading = visit.page.getByRole('heading', { level: 1, name: endpoints.siteName, exact: true });
      await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
      text = (await heading.textContent()) ?? '';
      childCount = await heading.evaluate((el: Element) => el.children.length);
    } catch {
      // leave text and childCount at their failing defaults
    }
    const title = await visit.page.title();
    const wantTitle = pageTitle(TITLES.login, endpoints.siteName);

    // The finding's other half (W4): a pristine, never-submitted address
    // field carries no `aria-describedby`, so the hidden invalid-address
    // hint contributes nothing to its accessible description.
    const addressDescribedByPristine = await visit.page.locator('#address').getAttribute('aria-describedby');

    await report({
      id,
      fixture: metaPresent,
      property: text === endpoints.siteName && childCount === 0 && title === wantTitle && addressDescribedByPristine === null,
      detail: `h1 ${JSON.stringify(text)} (want ${JSON.stringify(endpoints.siteName)}); h1 child elements ${childCount}; title ${JSON.stringify(title)} (want ${JSON.stringify(wantTitle)}); pristine address aria-describedby ${JSON.stringify(addressDescribedByPristine)}`
    });
  } finally {
    await context.close();
  }
}

/** One login-page request-link case: how the answer is produced, and what it spends. */
interface LoginCase {
  id: string;
  address: string;
  mode: 'real' | 'abort' | { status: number; body: Record<string, unknown> };
  /**
   * The outcome the page must classify by; see {@link wantOutcomeText} for the two IDs that share it.
   * `error` and `network_failure` are the two the server never answers.
   */
  outcome: keyof typeof AUTH_OUTCOMES | 'error' | 'network_failure';
  linkRequests: number;
}

const LOGIN_CASES: LoginCase[] = [
  { id: 'auth/login/sent', address: ADMIN_ADDRESS, mode: { status: 200, body: { outcome: 'sent' } }, outcome: 'sent', linkRequests: 0 },
  {
    id: 'auth/login/requested',
    address: ADMIN_ADDRESS,
    mode: { status: 200, body: { outcome: 'requested' } },
    outcome: 'requested',
    linkRequests: 0
  },
  { id: 'auth/login/unknown-with-admin', address: UNKNOWN_ADDRESS, mode: 'real', outcome: 'unknown', linkRequests: 1 },
  {
    id: 'auth/login/unknown-no-admin',
    address: UNKNOWN_ADDRESS,
    mode: { status: 200, body: { outcome: 'unknown' } },
    outcome: 'unknown',
    linkRequests: 0
  },
  {
    id: 'auth/login/rate-limited',
    address: ADMIN_ADDRESS,
    mode: { status: 429, body: { outcome: 'rate_limited' } },
    outcome: 'rate_limited',
    linkRequests: 0
  },
  { id: 'auth/login/invalid-address', address: INVALID_ADDRESS, mode: 'real', outcome: 'invalid_address', linkRequests: 1 },
  {
    id: 'auth/login/too-large',
    address: ADMIN_ADDRESS,
    mode: { status: 413, body: { outcome: 'too_large' } },
    outcome: 'too_large',
    linkRequests: 0
  },
  {
    id: 'auth/login/malformed',
    address: ADMIN_ADDRESS,
    mode: { status: 400, body: { outcome: 'malformed' } },
    outcome: 'malformed',
    linkRequests: 0
  },
  { id: 'auth/login/failed', address: MEMBER_ADDRESS, mode: 'real', outcome: 'failed', linkRequests: 1 },
  { id: 'auth/login/cross-origin', address: ADMIN_ADDRESS, mode: { status: 403, body: {} }, outcome: 'error', linkRequests: 0 },
  { id: 'auth/login/network-failure', address: ADMIN_ADDRESS, mode: 'abort', outcome: 'network_failure', linkRequests: 0 }
];

/**
 * The text a login-page case must show. `unknown-with-admin` and
 * `unknown-no-admin` share the outcome value `unknown` but not the
 * text, since only the real path's roster carries an admin contact;
 * `cross-origin` and `network-failure` are the two outcomes this
 * script's cases never let the server itself answer, so their text
 * comes from the two synthetic-outcome deck lines directly.
 */
function wantOutcomeText(c: LoginCase, endpoints: Endpoints): string {
  if (c.id === 'auth/login/unknown-with-admin') {
    return unknownAddressLine({ displayName: endpoints.adminDisplayName, address: ADMIN_ADDRESS });
  }
  if (c.id === 'auth/login/unknown-no-admin') return AUTH_OUTCOMES.unknown;
  if (c.outcome === 'error') return CROSS_ORIGIN_REFUSED;
  if (c.outcome === 'network_failure') return NETWORK_FAILURE;
  return AUTH_OUTCOMES[c.outcome];
}

/**
 * One row per login-page outcome state: a real POST, a
 * `route.fulfill`, or a `route.abort`, per {@link LoginCase.mode}.
 * `#outcome` is the one element either the sent moment's `<section>`
 * or the alert `<div>` carries, so every row reads it the same way
 * regardless of which of
 * the two the outcome renders as.
 */
async function loginOutcomeRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const c of LOGIN_CASES) {
    const id = c.id;
    const context = await browser.newContext();
    try {
      if (c.mode === 'abort') {
        await context.route('**/request-link', (route) => route.abort('failed'));
      } else if (c.mode !== 'real') {
        const { status, body } = c.mode;
        await context.route('**/request-link', (route) =>
          route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
        );
      }
      const before = c.mode === 'real' ? (await requestLog(endpoints.requestLog)).length : 0;
      const visit = await openBooted(context, endpoints.base, PAGES[0]);
      visit.expectsAuthErrorStatus = true;
      await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(c.address);
      await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();

      if (c.id === 'auth/login/invalid-address') {
        await loginInvalidAddressReport(visit, c, endpoints, before);
        continue;
      }

      const outcomeEl = visit.page.locator('#outcome');
      let appeared = true;
      try {
        await outcomeEl.first().waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        appeared = false;
      }
      if (!appeared) {
        await report({ id, fixture: false, property: false, detail: 'the #outcome element never appeared' });
        continue;
      }

      const isMoment = c.outcome === 'sent' || c.outcome === 'requested';
      // The moment's `#outcome` is a `<section>` holding a short slab
      // title, the full sentence in a Work Sans `p` (S1: never a full
      // sentence set in Alfa Slab), and the escape-hatch button. The
      // paragraph carries the outcome text every other case's
      // `#outcome` textContent already is; the title is read separately.
      const text = isMoment
        ? ((await outcomeEl.locator('p').textContent()) ?? '').trim()
        : ((await outcomeEl.textContent()) ?? '').trim();
      const momentTitle = isMoment ? ((await outcomeEl.locator('h2').textContent()) ?? '').trim() : '';
      const tag = await outcomeEl.evaluate((el) => el.tagName);
      const cls = (await outcomeEl.getAttribute('class')) ?? '';
      const childCount = await outcomeEl.evaluate((el) => el.children.length);
      const outcomeCount = await outcomeEl.count();
      const said = await announced(visit.page);
      const titleText = await visit.page.title();

      const wantText = wantOutcomeText(c, endpoints);
      const wantClass = outcomeClass(c.outcome);
      // The sent moment's heading takes focus, which reads it; the live
      // region stays silent so the line is not heard twice.
      const wantAnnounced = isMoment ? '' : wantText;
      const wantPoliteness: 'polite' | 'assertive' | 'none' = isMoment ? 'none' : wantClass === 'status' ? 'polite' : 'assertive';
      const wantModifier = wantClass === 'warning' ? 'alert-warning' : wantClass === 'error' ? 'alert-error' : null;
      const wantTitle = pageTitle(isMoment ? TITLES.loginSent : TITLES.login, endpoints.siteName);
      const classes = cls.split(/\s+/);
      const classOK = isMoment
        ? tag === 'SECTION'
        : wantModifier === null
          ? classes.includes('alert') && !classes.includes('alert-warning') && !classes.includes('alert-error')
          : classes.includes(wantModifier);
      const childOK = isMoment || childCount === 0;

      let requestsSeen = 0;
      if (c.mode === 'real') {
        const records = await requestLog(endpoints.requestLog);
        requestsSeen = records.slice(before).filter((r) => r.method === 'POST' && r.path.endsWith('/request-link')).length;
      }

      // The invalid-address case is the login page's own field-specific
      // outcome (a11y W5): the address field carries the mark and takes
      // focus, and its `aria-describedby` points only at the hint while
      // the field is invalid.
      let addressAriaInvalid: string | null = null;
      let addressDescribedBy: string | null = null;
      let addressFocused = true;
      if (c.id === 'auth/login/invalid-address') {
        const addressField = visit.page.locator('#address');
        addressAriaInvalid = await addressField.getAttribute('aria-invalid');
        addressDescribedBy = await addressField.getAttribute('aria-describedby');
        addressFocused = await visit.page.evaluate(() => document.activeElement?.id === 'address');
      }

      // Item 3's fold, checked on the sent moment only: the stale lede
      // ("Sign in with your email…") is hidden, and the moment aligns
      // to the same column the form above it used (never centered).
      // `text-align: center` never moves a block box, so comparing the
      // section's own border box against `h1` cannot catch a centered
      // moment; the escape-hatch button's left edge is what a reader's
      // eye actually lines up against the column.
      let ledeHidden = true;
      let aligned = true;
      let headingFocused = true;
      if (isMoment) {
        headingFocused = await visit.page
          .waitForFunction(() => document.activeElement === document.querySelector('#outcome h2'), undefined, { timeout: 2_000 })
          .then(() => true)
          .catch(() => false);
        ledeHidden = !(await visit.page.getByText(LOGIN_SUBLINE, { exact: true }).isVisible().catch(() => false));
        const h1X = await visit.page.locator('h1.page-title').evaluate((el) => el.getBoundingClientRect().x);
        const escapeHatch = visit.page.getByRole('button', { name: SENT_ESCAPE_HATCH });
        const escapeHatchX = await escapeHatch.evaluate((el) => el.getBoundingClientRect().x);
        // The re-read's item 3: a `.btn`'s own padding put the ink 19px
        // inside the column edge even though the button's own box
        // already sat flush against it; a `.link` control carries no
        // such padding, so the ink itself now lands on the box edge.
        const escapeHatchPaddingLeft = await escapeHatch.evaluate((el) => getComputedStyle(el).paddingLeft);
        aligned = Math.abs(h1X - escapeHatchX) < 1 && escapeHatchPaddingLeft === '0px';
      }

      await report({
        id,
        fixture: true,
        property:
          outcomeCount === 1 &&
          text === wantText &&
          classOK &&
          childOK &&
          said.text === wantAnnounced &&
          said.politeness === wantPoliteness &&
          titleText === wantTitle &&
          (!isMoment || momentTitle === TITLES.loginSent) &&
          (c.mode !== 'real' || requestsSeen === 1) &&
          ledeHidden &&
          aligned &&
          headingFocused &&
          (c.id !== 'auth/login/invalid-address' ||
            (addressAriaInvalid === 'true' && addressDescribedBy === 'address-hint' && addressFocused)),
        detail: `text ${JSON.stringify(text)} (want ${JSON.stringify(wantText)}); moment title ${JSON.stringify(momentTitle)}; moment heading focused ${headingFocused}; #outcome count ${outcomeCount} tag ${tag} class ${JSON.stringify(cls)} children ${childCount}; announced ${JSON.stringify(said.text)} as ${said.politeness} (want ${JSON.stringify(wantAnnounced)} as ${wantPoliteness}); title ${JSON.stringify(titleText)} (want ${JSON.stringify(wantTitle)}); real request-link POSTs seen ${requestsSeen}; lede hidden ${ledeHidden}; aligned to column ${aligned}; address aria-invalid ${JSON.stringify(addressAriaInvalid)} aria-describedby ${JSON.stringify(addressDescribedBy)} focused ${addressFocused}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * The `auth/login/invalid-address` case: the answer names the address
 * field, so the field says it alone. Its hint shows the outcome line, the
 * field is marked invalid, takes focus, and is described by the hint, and
 * no shared `#outcome` alert repeats the line. The live regions stay
 * silent: the focus move reads the description, so an announcement would
 * say the line twice. Before any submit, a malformed address typed and
 * left shows the same hint from the browser's own check, and the field
 * is marked and described by it, as it is after an Enter submit the
 * browser blocks; an empty field blocked that way is marked with no hint.
 * An Enter submit the server answers, which leaves focus in the field,
 * has the line announced.
 */
async function loginInvalidAddressReport(visit: Visit, c: LoginCase, endpoints: Endpoints, before: number): Promise<void> {
  const page = visit.page;
  const hint = page.locator('#address-hint');
  const hintShown = await page
    .waitForFunction(() => {
      const el = document.querySelector('#address-hint');
      return el !== null && getComputedStyle(el).visibility === 'visible' && getComputedStyle(el).display !== 'none';
    }, undefined, { timeout: BOOT_TIMEOUT_MS })
    .then(() => true)
    .catch(() => false);
  const hintText = hintShown ? ((await hint.textContent()) ?? '').trim() : '';
  const outcomeCount = await page.locator('#outcome').count();
  const field = page.locator('#address');
  const ariaInvalid = await field.getAttribute('aria-invalid');
  const describedBy = await field.getAttribute('aria-describedby');
  const focused = await page.evaluate(() => document.activeElement?.id === 'address');
  const said = await announced(page);
  const records = await requestLog(endpoints.requestLog);
  const requestsSeen = records.slice(before).filter((r) => r.method === 'POST' && r.path.endsWith('/request-link')).length;

  // The browser's own check: a fresh page, a malformed address, then the
  // focus moved away so `:user-invalid` applies.
  await page.reload();
  await page.getByRole('heading', { level: 1 }).waitFor({ timeout: BOOT_TIMEOUT_MS });
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill('not-an-address');
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).blur();
  const clientHintShown = await page.evaluate(() => {
    const el = document.querySelector('#address-hint');
    return el !== null && getComputedStyle(el).visibility === 'visible' && getComputedStyle(el).display !== 'none';
  });
  // The hint the browser's check reveals is tied to the field, as the
  // server's is: the field is marked invalid and described by it.
  const clientAriaInvalid = await field.getAttribute('aria-invalid');
  const clientDescribedBy = await field.getAttribute('aria-describedby');

  // A submit the browser blocks fires `invalid`, not blur, on the field
  // that keeps focus. An empty field is marked and shows no format hint;
  // a malformed one is marked and described by the hint.
  await page.reload();
  await page.getByRole('heading', { level: 1 }).waitFor({ timeout: BOOT_TIMEOUT_MS });
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).press('Enter');
  const emptyBlocked = await page.evaluate(() => ({
    invalid: document.querySelector('#address')?.getAttribute('aria-invalid') ?? null,
    describedBy: document.querySelector('#address')?.getAttribute('aria-describedby') ?? null,
    hint: document.querySelector('#address-hint') !== null
  }));
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill('not-an-address');
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).press('Enter');
  const malformedBlocked = await page.evaluate(() => ({
    invalid: document.querySelector('#address')?.getAttribute('aria-invalid') ?? null,
    describedBy: document.querySelector('#address')?.getAttribute('aria-describedby') ?? null,
    focused: document.activeElement?.id === 'address'
  }));

  // Enter submits from the field itself, so focus is already there and a
  // focus move reads nothing: the line is announced instead. The answer
  // is intercepted, once, so the case adds no request to the budget.
  await page.route('**/request-link', (route) =>
    route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ outcome: 'invalid_address' }) })
  );
  await page.reload();
  await page.getByRole('heading', { level: 1 }).waitFor({ timeout: BOOT_TIMEOUT_MS });
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(INVALID_ADDRESS);
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).press('Enter');
  await page.locator('#address[aria-invalid="true"]').waitFor({ timeout: BOOT_TIMEOUT_MS });
  const enterSaid = await announced(page);

  await report({
    id: c.id,
    fixture: requestsSeen === 1,
    property:
      hintShown &&
      hintText === AUTH_OUTCOMES.invalid_address &&
      outcomeCount === 0 &&
      ariaInvalid === 'true' &&
      describedBy === 'address-hint' &&
      focused &&
      said.politeness === 'none' &&
      clientHintShown &&
      clientAriaInvalid === 'true' &&
      clientDescribedBy === 'address-hint' &&
      emptyBlocked.invalid === 'true' &&
      emptyBlocked.describedBy === null &&
      !emptyBlocked.hint &&
      malformedBlocked.invalid === 'true' &&
      malformedBlocked.describedBy === 'address-hint' &&
      malformedBlocked.focused &&
      enterSaid.text === AUTH_OUTCOMES.invalid_address,
    detail: `hint shown ${hintShown} text ${JSON.stringify(hintText)}; #outcome count ${outcomeCount} (want 0); aria-invalid ${JSON.stringify(ariaInvalid)} aria-describedby ${JSON.stringify(describedBy)} focused ${focused}; announced ${JSON.stringify(said.text)} as ${said.politeness} (want none); real request-link POSTs seen ${requestsSeen}; hint shown before submit for a malformed address ${clientHintShown}, aria-invalid ${JSON.stringify(clientAriaInvalid)} aria-describedby ${JSON.stringify(clientDescribedBy)}; blocked empty Enter ${JSON.stringify(emptyBlocked)}; blocked malformed Enter ${JSON.stringify(malformedBlocked)}; announced after an Enter submit ${JSON.stringify(enterSaid.text)} as ${enterSaid.politeness}`
  });
}

/**
 * After two submits, exactly one outcome element exists: two
 * fulfilled answers in a row, each superseding the last, over one
 * page.
 */
async function loginSingleOutcomeRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/login/single-outcome';
  const context = await browser.newContext();
  try {
    let calls = 0;
    await context.route('**/request-link', (route) => {
      calls += 1;
      const outcome = calls === 1 ? 'rate_limited' : 'too_large';
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ outcome }) });
    });
    const visit = await openBooted(context, endpoints.base, PAGES[0]);
    visit.expectsAuthErrorStatus = true;
    const submit = async () => {
      await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(ADMIN_ADDRESS);
      await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();
    };

    await submit();
    await visit.page.locator('#outcome').first().waitFor({ timeout: BOOT_TIMEOUT_MS });
    const firstText = (await visit.page.locator('#outcome').textContent()) ?? '';
    const firstCount = await visit.page.locator('#outcome').count();

    await submit();
    await visit.page
      .waitForFunction((want) => document.querySelector('#outcome')?.textContent === want, AUTH_OUTCOMES.too_large, {
        timeout: BOOT_TIMEOUT_MS
      })
      .catch(() => undefined);
    const secondText = (await visit.page.locator('#outcome').textContent()) ?? '';
    const secondCount = await visit.page.locator('#outcome').count();

    await report({
      id,
      fixture: true,
      property:
        firstCount === 1 && secondCount === 1 && firstText === AUTH_OUTCOMES.rate_limited && secondText === AUTH_OUTCOMES.too_large,
      detail: `first #outcome count ${firstCount} text ${JSON.stringify(firstText)}; second #outcome count ${secondCount} text ${JSON.stringify(secondText)}`
    });
  } finally {
    await context.close();
  }
}

/** One login-page answer the page must read as `failed`, fulfilled with a raw body. */
interface FallbackCase {
  id: string;
  status: number;
  contentType: string;
  body: string;
  /** The alert modifier the class table gives the read outcome. */
  wantModifier: string;
}

const LOGIN_FALLBACK_CASES: FallbackCase[] = [
  // A name every object inherits: a plain property lookup would find
  // `Object.prototype.toString` and render a function's source. An
  // outcome outside the handlers' set is the server answering wrongly,
  // so it takes the warning a failure on the server's end takes.
  {
    id: 'auth/login/inherited-outcome',
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({ outcome: 'toString' }),
    wantModifier: 'alert-warning'
  },
  // A proxy's own error page: a 5xx whose body is not JSON is the
  // server side failing, never the member's connection.
  { id: 'auth/login/non-json-5xx', status: 502, contentType: 'text/plain', body: 'Bad Gateway', wantModifier: 'alert-warning' }
];

/** Each {@link LOGIN_FALLBACK_CASES} answer shows the deck's `failed` line. */
async function loginFallbackRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const c of LOGIN_FALLBACK_CASES) {
    const context = await browser.newContext();
    try {
      await context.route('**/request-link', (route) => route.fulfill({ status: c.status, contentType: c.contentType, body: c.body }));
      const visit = await openBooted(context, endpoints.base, PAGES[0]);
      visit.expectsAuthErrorStatus = true;
      await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(ADMIN_ADDRESS);
      await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();
      const appeared = await visit.page
        .locator('#outcome')
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      const text = appeared ? ((await visit.page.locator('#outcome').textContent()) ?? '').trim() : '';
      const cls = appeared ? ((await visit.page.locator('#outcome').getAttribute('class')) ?? '') : '';
      await report({
        id: c.id,
        fixture: appeared,
        property: text === AUTH_OUTCOMES.failed && cls.split(/\s+/).includes(c.wantModifier),
        detail: `text ${JSON.stringify(text)} (want ${JSON.stringify(AUTH_OUTCOMES.failed)}); class ${JSON.stringify(cls)} (want ${c.wantModifier})`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * The same outcome twice in a row is announced twice and visibly
 * arrives twice: the live region empties and refills (a region that
 * is set to the text it already holds announces nothing), and the
 * first answer's alert leaves while the second request is in flight,
 * so the second answer's alert is a new element. A `MutationObserver`
 * on the assertive region records every text it takes.
 */
async function loginRepeatOutcomeRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/login/repeat-outcome';
  const context = await browser.newContext();
  try {
    let release: () => void = () => undefined;
    let held: Promise<void> = Promise.resolve();
    await context.route('**/request-link', async (route) => {
      await held;
      await route.fulfill({ status: 413, contentType: 'application/json', body: JSON.stringify({ outcome: 'too_large' }) });
    });
    const visit = await openBooted(context, endpoints.base, PAGES[0]);
    visit.expectsAuthErrorStatus = true;
    await visit.page.evaluate(() => {
      const region = document.getElementById('announce-assertive');
      const seen: string[] = [];
      (window as unknown as { __renderedAssertive: string[] }).__renderedAssertive = seen;
      if (region === null) return;
      new MutationObserver(() => seen.push(region.textContent ?? '')).observe(region, {
        childList: true,
        characterData: true,
        subtree: true
      });
    });
    const want = AUTH_OUTCOMES.too_large;
    const submit = async () => {
      await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(ADMIN_ADDRESS);
      await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();
    };

    await submit();
    await visit.page.locator('#outcome').waitFor({ timeout: BOOT_TIMEOUT_MS });
    await visit.page.waitForTimeout(ANNOUNCE_SETTLE_MS);
    await visit.page.locator('#outcome').evaluate((el) => el.setAttribute('data-rendered-first', ''));

    held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await submit();
    const goneInFlight = await visit.page
      .waitForFunction(() => document.querySelector('#outcome') === null, undefined, { timeout: 2_000 })
      .then(() => true)
      .catch(() => false);
    release();
    await visit.page.locator('#outcome').waitFor({ timeout: BOOT_TIMEOUT_MS });
    await visit.page.waitForTimeout(ANNOUNCE_SETTLE_MS);

    const fresh = await visit.page.locator('#outcome').evaluate((el) => !el.hasAttribute('data-rendered-first'));
    const text = ((await visit.page.locator('#outcome').textContent()) ?? '').trim();
    const seen = await visit.page.evaluate(() => (window as unknown as { __renderedAssertive: string[] }).__renderedAssertive);
    const announcements = seen.filter((t) => t === want).length;

    await report({
      id,
      fixture: text === want,
      property: goneInFlight && fresh && announcements === 2,
      detail: `first alert gone while the second request was in flight ${goneInFlight}; second alert a new element ${fresh}; assertive region texts ${JSON.stringify(seen)} (want ${JSON.stringify(want)} twice)`
    });
  } finally {
    await context.close();
  }
}

/**
 * a11y W1: while a submit is in flight, the button never drops to a
 * native `disabled`, which would blur it to `<body>`; it stays
 * focusable and focused, marked only `aria-disabled`, and the
 * re-entrancy guard (not the attribute) is what stops a second click
 * from reaching the route.
 */
async function loginBusyFocusRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/login/busy-focus';
  const context = await browser.newContext();
  try {
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    let calls = 0;
    await context.route('**/request-link', async (route) => {
      calls += 1;
      await held;
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ outcome: 'sent' }) });
    });
    const visit = await openBooted(context, endpoints.base, PAGES[0]);
    await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(ADMIN_ADDRESS);
    const submitButton = visit.page.getByRole('button', { name: TITLES.login, exact: true });
    await submitButton.click();
    await visit.page
      .waitForFunction(() => document.activeElement?.getAttribute('aria-disabled') === 'true', undefined, { timeout: 2_000 })
      .catch(() => undefined);
    const ariaDisabled = await submitButton.getAttribute('aria-disabled');
    const nativeDisabled = await submitButton.evaluate((el) => (el as HTMLButtonElement).disabled);
    const focusedIsButton = await visit.page.evaluate((label) => document.activeElement?.textContent?.trim() === label, TITLES.login);
    // A second click while busy must never reach the route: the
    // re-entrancy guard, not the (absent) `disabled` attribute, stops it.
    await submitButton.click({ force: true });
    release();
    await visit.page.locator('#outcome').waitFor({ timeout: BOOT_TIMEOUT_MS });
    await report({
      id,
      fixture: true,
      property: ariaDisabled === 'true' && !nativeDisabled && focusedIsButton && calls === 1,
      detail: `aria-disabled ${JSON.stringify(ariaDisabled)}; native disabled ${nativeDisabled}; focus on the submit button ${focusedIsButton}; request-link calls reaching the route ${calls} (want 1)`
    });
  } finally {
    await context.close();
  }
}

/**
 * a11y W2: from the sent moment, "Use a different address" unmounts
 * the moment and focuses the reinstated email field, rather than
 * dropping focus to `<body>`.
 */
async function loginDifferentAddressFocusRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/login/different-address-focus';
  const context = await browser.newContext();
  try {
    await context.route('**/request-link', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ outcome: 'sent' }) })
    );
    const visit = await openBooted(context, endpoints.base, PAGES[0]);
    await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(ADMIN_ADDRESS);
    await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();
    await visit.page.locator('#outcome h2').waitFor({ timeout: BOOT_TIMEOUT_MS });
    await visit.page.getByRole('button', { name: SENT_ESCAPE_HATCH }).click();
    const focused = await visit.page
      .waitForFunction(() => document.activeElement?.id === 'address', undefined, { timeout: 2_000 })
      .then(() => true)
      .catch(() => false);
    const addressValue = await visit.page.locator('#address').inputValue();
    await report({
      id,
      fixture: true,
      property: focused && addressValue === ADMIN_ADDRESS,
      detail: `focus on #address after "Use a different address" ${focused}; address field kept ${JSON.stringify(addressValue)} (want ${JSON.stringify(ADMIN_ADDRESS)})`
    });
  } finally {
    await context.close();
  }
}

/**
 * a11y W9, svelte #5: a roster GET that never reaches a 404 (a network
 * failure, or a status the gate never answers with) shows the
 * unreachable state with a retry, distinct from the admin gate's own
 * refusal; retrying with the route repaired loads the roster. While
 * the first read is in flight the page is busy and says so. Reuses
 * the header's own signed-in session, spending no consumption.
 */
async function membersUnreachableRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/unreachable';
  const context = await browser.newContext();
  try {
    await context.addCookies([session]);
    let attempts = 0;
    let release: () => void = () => undefined;
    const held = new Promise<void>((done) => {
      release = done;
    });
    await context.route('**/api/v1/list_members', async (route) => {
      attempts += 1;
      if (attempts === 1) {
        await held;
        return route.abort('failed');
      }
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ members: [] }) });
    });
    const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
    // The aborted roster GET logs "Failed to load resource: net::ERR_FAILED"
    // regardless of the page's own handling.
    visit.expectsAuthErrorStatus = true;
    // While the first read is held, the page says it is loading: `main`
    // is busy, the heading already stands, and a status line names the
    // wait for a screen reader.
    const loading = await visit.page
      .waitForFunction(
        ({ title, line }) => {
          const main = document.querySelector('main');
          const h1 = main?.querySelector('h1');
          return main?.getAttribute('aria-busy') === 'true' && h1?.textContent?.trim() === title && (main.textContent ?? '').includes(line);
        },
        { title: TITLES.members, line: LOADING },
        { timeout: BOOT_TIMEOUT_MS }
      )
      .then(() => true)
      .catch(() => false);
    release();
    const alert = visit.page.locator('.alert').filter({ hasText: NETWORK_FAILURE });
    const alertShown = await alert
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const retry = visit.page.getByRole('button', { name: RETRY_CONTROL, exact: true });
    const retryPresent = (await retry.count()) > 0;
    const rosterListBeforeRetry = await visit.page.locator('#member-list').count();
    if (retryPresent) await retry.click();
    const heading = await visit.page
      .getByRole('heading', { level: 1, name: TITLES.members, exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const emptyState = await visit.page
      .getByText(MEMBERS_EMPTY_STATE, { exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    await report({
      id,
      fixture: alertShown && retryPresent,
      property: loading && rosterListBeforeRetry === 0 && attempts === 2 && heading && emptyState,
      detail: `loading state busy with heading and text ${loading}; unreachable alert shown ${alertShown}; retry control present ${retryPresent}; list_members attempts ${attempts}; recovered heading shown ${heading}; empty-state text shown ${emptyState}`
    });
  } finally {
    await context.close();
  }
}

/**
 * A 200 `list_members` answer whose body is not its shape:
 * `loadList`'s shape check answers both `{}` (no `members` key) and
 * `{ members: null }` with the unreachable state, never a thrown
 * `TypeError` on `members.length` (an uncaught exception would surface
 * as a `pageerror` and fail the whole run through {@link refuseUnclean},
 * which is what an unguarded property read would have done here).
 */
async function membersMalformedRosterRows(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const cases: { id: string; body: string }[] = [
    { id: 'members/malformed-roster/empty-object', body: '{}' },
    { id: 'members/malformed-roster/null-members', body: JSON.stringify({ members: null }) }
  ];
  for (const c of cases) {
    const context = await browser.newContext();
    try {
      await context.addCookies([session]);
      await context.route('**/api/v1/list_members', (route) =>
        route.fulfill({ status: 200, contentType: 'application/json', body: c.body })
      );
      const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
      const alert = visit.page.locator('.alert').filter({ hasText: GENERIC_FAILURE });
      const alertShown = await alert
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      const listCount = await visit.page.locator('#member-list').count();
      await report({
        id: c.id,
        fixture: true,
        property: alertShown && listCount === 0,
        detail: `body ${JSON.stringify(c.body)}; unreachable alert shown ${alertShown}; roster list rendered ${listCount}`
      });
    } finally {
      await context.close();
    }
  }
}

// Records the URL argument of every history write from the document's
// first script on, so a row can wait for kit's own writes and check
// that none carried the token. An init script runs before any page
// script, so the first write it can miss is none. It also keeps the
// tab's history length as the document starts: Playwright's new page
// holds an about:blank entry first, so a fresh tab reads 2, not 1.
const HISTORY_RECORDER = `
  window.__renderedHistoryLengthAtStart = history.length;
  window.__renderedHistoryWrites = [];
  for (const name of ['pushState', 'replaceState']) {
    const native = History.prototype[name];
    History.prototype[name] = function (state, unused, url) {
      window.__renderedHistoryWrites.push(url === undefined || url === null ? null : String(url));
      return native.call(this, state, unused, url);
    };
  }
`;

/** The `t` a link carries in its fragment (record 0082), or `''` when it carries none. */
function fragmentToken(link: string): string {
  return new URLSearchParams(new URL(link).hash.slice(1)).get('t') ?? '';
}

/** Where the link page's own address and history stand, read in the page. */
interface LinkPageState {
  search: string;
  hash: string;
  state: string;
  writes: (string | null)[];
  length: number;
  /** `history.length` as the document started, before any page script ran. */
  lengthAtStart: number | null;
}

function readLinkPageState(page: Page): Promise<LinkPageState> {
  return page.evaluate(() => ({
    search: location.search,
    hash: location.hash,
    state: JSON.stringify(history.state),
    writes: (window as unknown as { __renderedHistoryWrites?: (string | null)[] }).__renderedHistoryWrites ?? [],
    length: history.length,
    lengthAtStart: (window as unknown as { __renderedHistoryLengthAtStart?: number }).__renderedHistoryLengthAtStart ?? null
  }));
}

/** No token in the address bar, `history.state`, or any history write, for each of `tokens`. */
function addressClean(s: LinkPageState, tokens: string[]): boolean {
  return (
    s.search === '' &&
    s.hash === '' &&
    tokens.every((t) => !s.state.includes(t) && !s.writes.some((u) => u !== null && u.includes(t)))
  );
}

/**
 * The page rewrote its entry in place and pushed none: a token cleared
 * by `location.hash = ''` would leave a second entry, the one the back
 * button returns to.
 */
function noEntryAdded(s: LinkPageState): boolean {
  return s.lengthAtStart !== null && s.length === s.lengthAtStart;
}

/** Every logged request that carries `token` in its path, its query, or a header. */
function requestsCarrying(records: LoggedRequest[], token: string): LoggedRequest[] {
  return records.filter(
    (r) => r.path.includes(token) || r.query.includes(token) || Object.values(r.headers).flat().some((v) => v.includes(token))
  );
}

/**
 * The token never reaches any request, the mailed link's own document
 * GET included, since the link carries it in the fragment; nor
 * `location.search`, `location.hash`, `history.state`, or any history
 * write, after load, after the skip link takes focus, and after the
 * click. The served document carries the no-referrer meta, and exactly
 * one `consume-link` POST happens, only after the click.
 */
async function interstitialOrderingRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/interstitial/token-order';
  const context = await browser.newContext();
  try {
    await context.addInitScript(HISTORY_RECORDER);
    const link = endpoints.loginLinkOrdering;
    const token = fragmentToken(link);
    const linkPath = new URL(link).pathname;
    const sinceBeforeGoto = (await requestLog(endpoints.requestLog)).length;
    const { visit } = await open(context, link, 'load');
    await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });

    const referrerMeta = await visit.page.evaluate(
      () => document.querySelector('meta[name="referrer"]')?.getAttribute('content') ?? null
    );
    const afterLoad = await readLinkPageState(visit.page);
    await visit.page.locator('a[href="#main"]').first().focus();
    const afterSkip = await readLinkPageState(visit.page);

    const consumePOSTs = (records: LoggedRequest[]) =>
      records.filter((r) => r.method === 'POST' && r.path.endsWith('/consume-link'));
    const beforeClick = consumePOSTs((await requestLog(endpoints.requestLog)).slice(sinceBeforeGoto)).length;

    await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
    await visit.page.locator('#outcome').first().waitFor({ timeout: BOOT_TIMEOUT_MS });
    const afterClick = await readLinkPageState(visit.page);

    // Every request from before the goto on, the document GET included.
    const records = (await requestLog(endpoints.requestLog)).slice(sinceBeforeGoto);
    const documentGET = records.some((r) => r.method === 'GET' && r.path === linkPath);
    const afterClickCount = consumePOSTs(records).length;
    const carriers = requestsCarrying(records, token);
    const text = (await visit.page.locator('#outcome').textContent()) ?? '';

    await report({
      id,
      fixture: token.length > 0 && documentGET,
      property:
        addressClean(afterLoad, [token]) &&
        noEntryAdded(afterLoad) &&
        addressClean(afterSkip, [token]) &&
        addressClean(afterClick, [token]) &&
        referrerMeta === 'no-referrer' &&
        beforeClick === 0 &&
        afterClickCount === 1 &&
        carriers.length === 0 &&
        text === AUTH_OUTCOMES.signed_in,
      detail: `afterLoad ${JSON.stringify(afterLoad)}; afterSkip ${JSON.stringify(afterSkip)}; afterClick ${JSON.stringify(afterClick)}; referrer meta ${JSON.stringify(referrerMeta)}; document GET found ${documentGET}; consume-link POSTs before ${beforeClick} after ${afterClickCount}; requests carrying the token ${describe(carriers)}; outcome text ${JSON.stringify(text)}`
    });
  } finally {
    await context.close();
  }
}

/**
 * Answers every `consume-link` POST of `context` by the token its form
 * body carries, never the real handler, and records each token posted.
 * A token `answers` does not name is refused.
 */
async function recordConsumes(context: BrowserContext, answers: Record<string, 'signed_in' | 'refused'>): Promise<string[]> {
  const posted: string[] = [];
  await context.route('**/consume-link', (route) => {
    const token = new URLSearchParams(route.request().postData() ?? '').get('token') ?? '';
    posted.push(token);
    const outcome = answers[token] ?? 'refused';
    return route.fulfill({
      status: outcome === 'signed_in' ? 200 : 400,
      contentType: 'application/json',
      body: JSON.stringify({ outcome })
    });
  });
  return posted;
}

/** One link the page must not act on: it shows the missing-token line and sends nothing. */
interface MissingLinkCase {
  id: string;
  /** The link, relative to the base. */
  link: string;
  /** The token the link carries, which must leave no trace; `''` for none. */
  token: string;
}

const MISSING_LINK_CASES: MissingLinkCase[] = [
  // A query token is stripped unread (record 0082): reading it would
  // sign in from a value every front's log can hold.
  { id: 'auth/interstitial/query-token-ignored', link: 'login/link?t=fixture-query-token', token: 'fixture-query-token' },
  { id: 'auth/interstitial/empty-fragment-token', link: 'login/link#t=', token: '' }
];

/**
 * A link whose only token is in the query, or whose fragment carries an
 * empty `t`: the missing-token line, no `consume-link` POST, and an
 * address with neither query nor fragment, rewritten in place with no
 * history entry pushed. The query case's fixture state is
 * the document GET having carried the token, so the page had one to
 * ignore.
 */
async function interstitialMissingLinkRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const c of MISSING_LINK_CASES) {
    const context = await browser.newContext();
    try {
      await context.addInitScript(HISTORY_RECORDER);
      const posted = await recordConsumes(context, {});
      const sinceBeforeGoto = (await requestLog(endpoints.requestLog)).length;
      const { visit } = await open(context, new URL(c.link, endpoints.base).href, 'load');
      const settled = await visit.page
        .getByRole('heading', { level: 1, name: TITLES.loginLinkRefused, exact: true })
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      await afterFrames(visit.page);
      // A page that took the token shows the confirm control and no
      // outcome line, so the read must not wait for one.
      const text = (await visit.page.locator('#outcome').count()) > 0 ? ((await visit.page.locator('#outcome').textContent()) ?? '') : '';
      const control = await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).count();
      const after = await readLinkPageState(visit.page);
      const records = (await requestLog(endpoints.requestLog)).slice(sinceBeforeGoto);
      const documentGET = records.some(
        (r) => r.method === 'GET' && r.path.endsWith('/login/link') && (c.token === '' || r.query.includes(c.token))
      );

      await report({
        id: c.id,
        fixture: documentGET,
        property:
          settled &&
          text === LINK_TOKEN_MISSING &&
          control === 0 &&
          posted.length === 0 &&
          addressClean(after, c.token === '' ? [] : [c.token]) &&
          noEntryAdded(after),
        detail: `missing-link heading shown ${settled}; outcome text ${JSON.stringify(text)} (want ${JSON.stringify(LINK_TOKEN_MISSING)}); confirm controls ${control}; consume-link POSTs ${posted.length}; address and history ${JSON.stringify(after)} (want no search, no hash, and length equal to lengthAtStart); document GET found ${documentGET}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * A link carrying one token in the query and another in the fragment
 * signs in with the fragment's alone, and leaves neither in the
 * address bar, `history.state`, or a history write.
 */
async function interstitialBothTokensRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/interstitial/both-tokens';
  const queryToken = 'fixture-both-query-a';
  const fragmentTokenValue = 'fixture-both-fragment-b';
  const context = await browser.newContext();
  try {
    await context.addInitScript(HISTORY_RECORDER);
    const posted = await recordConsumes(context, { [fragmentTokenValue]: 'signed_in' });
    const { visit } = await open(context, new URL(`login/link?t=${queryToken}#t=${fragmentTokenValue}`, endpoints.base).href, 'load');
    await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    const afterLoad = await readLinkPageState(visit.page);
    await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
    await visit.page.locator('#outcome').first().waitFor({ timeout: BOOT_TIMEOUT_MS });
    const text = (await visit.page.locator('#outcome').textContent()) ?? '';
    const afterClick = await readLinkPageState(visit.page);

    await report({
      id,
      fixture: true,
      property:
        posted.length === 1 &&
        posted[0] === fragmentTokenValue &&
        text === AUTH_OUTCOMES.signed_in &&
        addressClean(afterLoad, [queryToken, fragmentTokenValue]) &&
        addressClean(afterClick, [queryToken, fragmentTokenValue]) &&
        noEntryAdded(afterLoad),
      detail: `tokens posted ${JSON.stringify(posted)} (want [${JSON.stringify(fragmentTokenValue)}]); outcome text ${JSON.stringify(text)}; afterLoad ${JSON.stringify(afterLoad)}; afterClick ${JSON.stringify(afterClick)}`
    });
  } finally {
    await context.close();
  }
}

/**
 * A second link opened in a tab already on the link page changes only
 * the fragment, so the browser fires `popstate` and loads nothing.
 * The page acts on it as on a first load: the first link, refused, has
 * left the refused state, and the second brings the confirm control
 * back and posts its own token. Neither token stays in the address
 * bar, `history.state`, or a history write.
 */
async function interstitialSecondLinkRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/interstitial/second-link';
  const first = 'fixture-second-link-first';
  const second = 'fixture-second-link-second';
  const context = await browser.newContext();
  try {
    await context.addInitScript(HISTORY_RECORDER);
    const posted = await recordConsumes(context, { [first]: 'refused', [second]: 'signed_in' });
    const base = new URL('login/link', endpoints.base).href;
    const { visit } = await open(context, `${base}#t=${first}`, 'load');
    visit.expectsAuthErrorStatus = true;
    await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
    const firstRefused = await visit.page
      .getByRole('heading', { level: 1, name: TITLES.loginLinkRefused, exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);

    // A keyboard user has moved on to the refused line's sign-in link,
    // which the start-over removes; the heading must not already hold
    // focus, or the focus check below would pass on nothing.
    await visit.page.locator('#outcome a').focus();
    const linkFocusedBefore = await visit.page.evaluate(() => document.activeElement?.tagName === 'A');

    // A same-document navigation: the fragment alone changes.
    await visit.page.goto(`${base}#t=${second}`);
    const reopened = await visit.page
      .getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    // The start-over is a transition under whoever is on the page, so
    // the heading takes focus (W7.16).
    const headingFocused = await visit.page
      .waitForFunction(() => document.activeElement?.tagName === 'H1', undefined, { timeout: 2_000 })
      .then(() => true)
      .catch(() => false);
    const afterSecond = await readLinkPageState(visit.page);
    if (reopened) {
      await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
      await visit.page
        .getByRole('heading', { level: 1, name: TITLES.loginLinkSignedIn, exact: true })
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .catch(() => undefined);
    }
    const text = (await visit.page.locator('#outcome').textContent()) ?? '';
    const afterClick = await readLinkPageState(visit.page);

    await report({
      id,
      fixture: firstRefused && linkFocusedBefore && posted.length >= 1 && posted[0] === first,
      property:
        reopened &&
        headingFocused &&
        posted.length === 2 &&
        posted[1] === second &&
        text === AUTH_OUTCOMES.signed_in &&
        addressClean(afterSecond, [first, second]) &&
        addressClean(afterClick, [first, second]),
      detail: `first refused ${firstRefused}; sign-in link focused before the second link ${linkFocusedBefore}; control back after the second link ${reopened}; heading focused after it ${headingFocused}; tokens posted ${JSON.stringify(posted)} (want [${JSON.stringify(first)}, ${JSON.stringify(second)}]); outcome text ${JSON.stringify(text)}; afterSecond ${JSON.stringify(afterSecond)}; afterClick ${JSON.stringify(afterClick)}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `auth/interstitial/late-answer`: the first link's `consume-link` answer
 * is held while a second link opens in the same tab and is answered. The
 * first answer, let go last, changes nothing: the page keeps the second
 * link's outcome, and Continue still leads to the second link's item.
 * Both answers are fulfilled here, never by the real handler.
 */
async function interstitialLateAnswerRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/interstitial/late-answer';
  const first = { token: 'fixture-late-answer-first', item: '0190a0000000700080000000000000a1' };
  const second = { token: 'fixture-late-answer-second', item: '0190a0000000700080000000000000b2' };
  const context = await browser.newContext();
  try {
    const { until, release } = held();
    const posted: string[] = [];
    await context.route('**/consume-link', async (route) => {
      const token = new URLSearchParams(route.request().postData() ?? '').get('token') ?? '';
      posted.push(token);
      if (token === first.token) await until;
      const item = token === first.token ? first.item : second.item;
      await route.fulfill(json({ outcome: 'signed_in', open: item }));
    });
    const base = new URL('login/link', endpoints.base).href;
    const { visit } = await open(context, `${base}#t=${first.token}`, 'load');
    const page = visit.page;
    const control = page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true });
    await control.click({ timeout: BOOT_TIMEOUT_MS });
    // The start-over puts the control back in its idle state, so this
    // read proves the first link's confirm was still unanswered.
    const waiting = (await control.getAttribute('aria-disabled')) === 'true';

    await page.goto(`${base}#t=${second.token}`);
    await page.locator('button:not([aria-disabled])', { hasText: INTERSTITIAL_CONTROL }).click({ timeout: BOOT_TIMEOUT_MS });
    const link = page.getByRole('link', { name: CONTINUE_LINK, exact: true });
    await link.waitFor({ timeout: BOOT_TIMEOUT_MS });
    const before = await link.getAttribute('href');

    const late = page.waitForResponse(
      (r) => new URLSearchParams(r.request().postData() ?? '').get('token') === first.token,
      { timeout: BOOT_TIMEOUT_MS }
    );
    release();
    await (await late).finished();
    await afterFrames(page);
    const after = (await link.count()) === 1 ? await link.getAttribute('href') : null;
    const text = (await page.locator('#outcome').textContent()) ?? '';
    const want = `${new URL('waiting', endpoints.base).pathname}?open=${second.item}`;

    await report({
      id,
      fixture: waiting && posted.length === 2 && posted[0] === first.token && posted[1] === second.token,
      property: before === want && after === want && text === AUTH_OUTCOMES.signed_in,
      detail: `first confirm unanswered ${waiting}; tokens posted ${JSON.stringify(posted)}; Continue ${JSON.stringify(before)} before the late answer, ${JSON.stringify(after)} after it, want ${JSON.stringify(want)}; outcome text ${JSON.stringify(text)}`
    });
  } finally {
    await context.close();
  }
}

/** The state-table's own `signed_in` row: its own minted link, so the token-ordering row's own link is spent once, on that row alone. */
async function interstitialSignedInRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/interstitial/signed-in';
  const context = await browser.newContext();
  try {
    const { visit } = await open(context, endpoints.loginLinkSignedIn, 'load');
    await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();

    const heading = visit.page.getByRole('heading', { level: 1, name: TITLES.loginLinkSignedIn, exact: true });
    let settled = true;
    try {
      await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
    } catch {
      settled = false;
    }
    if (!settled) {
      await report({ id, fixture: false, property: false, detail: 'the signed-in heading never appeared' });
      return;
    }

    const text = (await visit.page.locator('#outcome').textContent()) ?? '';
    const focused = await visit.page
      .waitForFunction(() => document.activeElement?.tagName === 'H1', undefined, { timeout: 2_000 })
      .then(() => true)
      .catch(() => false);
    // The focused heading reads the terminal state, so the live regions
    // stay silent rather than saying it twice.
    const said = await announced(visit.page);
    const title = await visit.page.title();
    const wantTitle = pageTitle(TITLES.loginLinkSignedIn, endpoints.siteName);
    // The consume answer says nothing of the admin flag, and the members
    // page answers not found to a non-admin, so no link leads there.
    const membersLinks = await visit.page.evaluate(
      () => Array.from(document.querySelectorAll('a[href]')).filter((a) => new URL((a as HTMLAnchorElement).href).pathname.endsWith('/members')).length
    );

    await report({
      id,
      fixture: settled,
      property: text === AUTH_OUTCOMES.signed_in && said.text === '' && title === wantTitle && focused && membersLinks === 0,
      detail: `outcome text ${JSON.stringify(text)}; announced ${JSON.stringify(said.text)} (want none); title ${JSON.stringify(title)} (want ${JSON.stringify(wantTitle)}); heading focused ${focused}; links to members ${membersLinks}`
    });
  } finally {
    await context.close();
  }
}

/** One no-token load of the interstitial: the stripped URL as reloaded, or with a fragment naming `main`. */
interface ReloadVariant {
  id: string;
  fragment: string;
  /** The settled `document.activeElement`, as its tag plus `#id`. */
  wantFocus: string;
}

const RELOAD_VARIANTS: ReloadVariant[] = [
  { id: 'auth/interstitial/refused-reload', fragment: '', wantFocus: 'BODY' },
  // A load whose fragment names `main` leaves focus on `main`, the
  // fragment's target (it carries `tabindex="-1"`); the heading still
  // must not take it.
  { id: 'auth/interstitial/refused-reload/fragment', fragment: '#main', wantFocus: 'MAIN#main' }
];

/**
 * A reload of the stripped URL (no token at all): the missing-token
 * line, never the used-link refusal (nothing was spent, so the mailed
 * link still works), and no request. Arriving here is not an async
 * transition, so the heading does not take focus (W7.16): focus
 * settles where the browser puts it, on the body, or on the fragment's
 * target when the URL names one.
 */
async function interstitialRefusedReloadRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const variant of RELOAD_VARIANTS) {
    const id = variant.id;
    const context = await browser.newContext();
    try {
      const from = (await requestLog(endpoints.requestLog)).length;
      const visit = await openBooted(context, endpoints.base, { ...PAGES[1], path: PAGES[1].path + variant.fragment });
      const text = (await visit.page.locator('#outcome').textContent()) ?? '';
      // Two frames give a mount-time focus call (an effect, a tick, a
      // frame callback) the time to have run before focus is read.
      await afterFrames(visit.page);
      const focus = await visit.page.evaluate(() => {
        const el = document.activeElement;
        return el === null ? 'null' : `${el.tagName}${el.id === '' ? '' : `#${el.id}`}`;
      });
      const records = (await requestLog(endpoints.requestLog)).slice(from);
      const consumeSent = records.some((r) => r.method === 'POST' && r.path.endsWith('/consume-link'));
      await report({
        id,
        fixture: true,
        property: text === LINK_TOKEN_MISSING && !consumeSent && focus === variant.wantFocus,
        detail: `outcome text ${JSON.stringify(text)} (want ${JSON.stringify(LINK_TOKEN_MISSING)}); consume-link POST sent ${consumeSent}; settled focus ${focus} (want ${variant.wantFocus})`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * The server's own refusal of a spent or expired link (fulfilled, so
 * no real link is spent): the refused heading, which takes focus, and
 * the deck's refused line with its link back to sign-in.
 */
async function interstitialRefusedRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'auth/interstitial/refused';
  const context = await browser.newContext();
  try {
    await context.route('**/consume-link', (route) =>
      route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ outcome: 'refused' }) })
    );
    const { visit } = await open(context, new URL('login/link#t=fixture-refused', endpoints.base).href, 'load');
    visit.expectsAuthErrorStatus = true;
    await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
    const settled = await visit.page
      .getByRole('heading', { level: 1, name: TITLES.loginLinkRefused, exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const text = (await visit.page.locator('#outcome').textContent()) ?? '';
    const linkHref = await visit.page
      .locator('#outcome a')
      .getAttribute('href', { timeout: 2_000 })
      .catch(() => null);
    const focused = await visit.page
      .waitForFunction(() => document.activeElement?.tagName === 'H1', undefined, { timeout: 2_000 })
      .then(() => true)
      .catch(() => false);
    await report({
      id,
      fixture: settled,
      property: text === AUTH_OUTCOMES.refused && linkHref !== null && focused,
      detail: `outcome text ${JSON.stringify(text)}; sign-in link href ${linkHref}; heading focused ${focused}`
    });
  } finally {
    await context.close();
  }
}

/** One consume-link case answered by `route.fulfill`, never the real handler. */
interface ConsumeCase {
  id: string;
  outcome: keyof typeof AUTH_OUTCOMES;
  status: number;
}

const CONSUME_CASES: ConsumeCase[] = [
  { id: 'auth/interstitial/rate-limited', outcome: 'rate_limited', status: 429 },
  { id: 'auth/interstitial/too-large', outcome: 'too_large', status: 413 },
  { id: 'auth/interstitial/malformed', outcome: 'malformed', status: 400 },
  { id: 'auth/interstitial/failed', outcome: 'failed', status: 500 }
];

/**
 * The interstitial's four fulfilled consume-link outcomes: the `h1`
 * stays "Confirm sign-in" (the deck names no separate title for these,
 * unlike `signed_in` and `refused`), and the control's own alert
 * appears beside it.
 */
async function interstitialFulfilledRows(browser: Browser, endpoints: Endpoints): Promise<void> {
  for (const c of CONSUME_CASES) {
    const id = c.id;
    const context = await browser.newContext();
    try {
      await context.route('**/consume-link', (route) =>
        route.fulfill({ status: c.status, contentType: 'application/json', body: JSON.stringify({ outcome: c.outcome }) })
      );
      const url = new URL(`login/link#t=fixture-${c.id}`, endpoints.base).href;
      const { visit } = await open(context, url, 'load');
      visit.expectsAuthErrorStatus = true;
      await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
      await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
      await visit.page.locator('#outcome').first().waitFor({ timeout: BOOT_TIMEOUT_MS });

      const text = (await visit.page.locator('#outcome').textContent()) ?? '';
      const cls = (await visit.page.locator('#outcome').getAttribute('class')) ?? '';
      const classes = cls.split(/\s+/);
      const wantClass = outcomeClass(c.outcome);
      const wantModifier = wantClass === 'warning' ? 'alert-warning' : wantClass === 'error' ? 'alert-error' : null;
      const classOK =
        wantModifier === null
          ? classes.includes('alert') && !classes.includes('alert-warning') && !classes.includes('alert-error')
          : classes.includes(wantModifier);
      const said = await announced(visit.page);
      const wantPoliteness: 'polite' | 'assertive' = wantClass === 'status' ? 'polite' : 'assertive';
      const headingUnchanged = await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).count();

      await report({
        id,
        fixture: true,
        property:
          text === AUTH_OUTCOMES[c.outcome] &&
          classOK &&
          said.text === AUTH_OUTCOMES[c.outcome] &&
          said.politeness === wantPoliteness &&
          headingUnchanged === 1,
        detail: `text ${JSON.stringify(text)}; class ${JSON.stringify(cls)} (want modifier ${wantModifier}); announced ${JSON.stringify(said.text)} as ${said.politeness} (want ${wantPoliteness}); h1 unchanged ${headingUnchanged === 1}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * Opens link's interstitial and clicks its one control, waiting for the
 * `signed_in` heading: the shared start every members-page row takes,
 * since the roster API's own admin gate reads the session the click
 * establishes.
 */
async function signIn(context: BrowserContext, link: string): Promise<Visit> {
  const { visit } = await open(context, link, 'load');
  await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
  await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
  await visit.page
    .getByRole('heading', { level: 1, name: TITLES.loginLinkSignedIn, exact: true })
    .waitFor({ timeout: BOOT_TIMEOUT_MS });
  return visit;
}

/** A fresh address the add-member row writes: not on the fixture roster at the run's start. */
const NEW_MEMBER_ADDRESS = 'new-member@example.test';

/** Whether the add form's address hint is on screen, and its words. */
async function addressHintState(page: Page): Promise<{ shown: boolean; text: string }> {
  return await page.evaluate(() => {
    const el = document.querySelector('#add-address-hint');
    if (el === null) return { shown: false, text: '' };
    const style = getComputedStyle(el);
    return { shown: style.visibility === 'visible' && style.display !== 'none', text: el.textContent?.trim() ?? '' };
  });
}

/**
 * The admin's add-member flow against the real roster API (R-5cii19's
 * boundary, `internal/auth/admin.go`): sign in, read the fixture
 * roster's two starting members, add a fresh address (`added`, the list
 * grows by one), repeat it (`duplicate_address`), and prove the form
 * carries no control named `admin` and the POST body's key set is a
 * subset of the three write fields.
 */
async function membersAddRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'members/add-member';
  const context = await browser.newContext();
  try {
    const visit = await signIn(context, endpoints.membersAddLink);
    // The repeat submit deliberately meets `duplicate_address`'s 409.
    visit.expectsAuthErrorStatus = true;
    await visit.page.goto(new URL('members', endpoints.base).href);
    await settledAdminPage(visit.page, TITLES.members);

    const adminControlCount = await visit.page.locator('[name="admin"]').count();
    const initialCount = await visit.page.locator('#member-list > li').count();

    // A submit the browser blocks, with every field empty and none
    // visited: each refused field is marked, the display-name field is
    // described by its hint, and the empty address shows no format hint.
    await visit.page.getByRole('button', { name: ADD_MEMBER_SUBMIT, exact: true }).click();
    await visit.page.locator('#add-display-name[aria-invalid="true"]').waitFor({ timeout: BOOT_TIMEOUT_MS }).catch(() => undefined);
    const blocked = await visit.page.evaluate(() => {
      const hint = document.querySelector('#add-display-name-hint');
      return {
        addressInvalid: document.querySelector('#add-address')?.getAttribute('aria-invalid') ?? null,
        addressHint: document.querySelector('#add-address-hint') !== null,
        nameInvalid: document.querySelector('#add-display-name')?.getAttribute('aria-invalid') ?? null,
        nameDescribedBy: document.querySelector('#add-display-name')?.getAttribute('aria-describedby') ?? '',
        nameHintShown: hint !== null && getComputedStyle(hint).visibility === 'visible' && getComputedStyle(hint).display !== 'none',
        usernameInvalid: document.querySelector('#add-username')?.getAttribute('aria-invalid') ?? null
      };
    });
    const blockedOK =
      blocked.addressInvalid === 'true' &&
      !blocked.addressHint &&
      blocked.nameInvalid === 'true' &&
      blocked.nameDescribedBy.split(' ').includes('add-display-name-hint') &&
      blocked.nameHintShown &&
      blocked.usernameInvalid === 'true';

    // The browser's own check, before any submit: a malformed address
    // typed and left shows the field's hint, in the deck's words, and the
    // field names the hint as its description.
    await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill('not-an-address');
    await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).blur();
    const addressHint = await addressHintState(visit.page);
    const blurredDescribedBy = (await visit.page.locator('#add-address').getAttribute('aria-describedby')) ?? '';
    const hintOK =
      addressHint.shown &&
      addressHint.text === API_DETAILS.invalid_address &&
      blurredDescribedBy.split(' ').includes('add-address-hint');

    const bodies = apiWrites(visit.page, 'add_member');

    await submitAddForm(visit.page, NEW_MEMBER_ADDRESS, 'New Member', 'newmember1');
    await visit.page
      .locator('#member-outcome')
      .filter({ hasText: addedMemberLine('New Member') })
      .waitFor({ timeout: BOOT_TIMEOUT_MS });

    // The re-read's item 6: the added line, naming the member, is
    // announced through the live region (also confirmed by W1's focus
    // move to the address field, checked below).
    const addedAnnounced = await announced(visit.page);

    const afterAddCount = await visit.page.locator('#member-list > li').count();

    // Item 1's fold: the reset form leaves no field invalid after a
    // successful add (the `:user-invalid` pseudo-class the component
    // layer's validator rule keys its red border on).
    const invalidAfterAdd = await visit.page
      .locator('#add-address, #add-display-name, #add-username')
      .evaluateAll((els) => els.filter((el) => el.matches(':user-invalid')).map((el) => el.id));

    // a11y W1: a successful add returns focus to the address field
    // rather than leaving it on the button the reset just cleared.
    const focusedAfterAdd = await visit.page.evaluate(() => document.activeElement?.id ?? null);

    await submitAddForm(visit.page, NEW_MEMBER_ADDRESS, 'New Member', 'newmember2');
    await visit.page
      .locator('#member-outcome')
      .filter({ hasText: API_DETAILS.duplicate_address })
      .waitFor({ timeout: BOOT_TIMEOUT_MS });

    // Item 2's fold: a duplicate-address refusal lands on the email
    // field itself, through its invalid state and its `aria-describedby`
    // pointing at the alert that names the conflict. The address is well
    // formed, so the field's hidden format hint stays out of its description.
    const addressField = visit.page.locator('#add-address');
    const addressAriaInvalid = await addressField.getAttribute('aria-invalid');
    const addressDescribedBy = await addressField.getAttribute('aria-describedby');
    // The format hint speaks for the browser's own check alone: a server
    // refusal of a well-formed address never reveals it under the field.
    const hintAfterRefusal = await addressHintState(visit.page);
    // The refused field keeps the error border though the browser's own
    // check passes: its color matches a stock `input-error` field's.
    const refusedBorder = await visit.page.evaluate(() => {
      const field = document.querySelector('#add-address');
      if (field === null || field.parentElement === null) return { field: '', error: '' };
      const probe = document.createElement('input');
      probe.className = 'input input-error';
      field.parentElement.append(probe);
      const error = getComputedStyle(probe).borderTopColor;
      probe.remove();
      return { field: getComputedStyle(field).borderTopColor, error };
    });

    // A third submit: a fresh address but a `username` already
    // taken by the first add, meeting `duplicate_username`
    // (`internal/auth/admin.go`'s `errDuplicateUsername`). Proves
    // W5's field-specific marks reach the username field too,
    // not only address, and that typing clears the mark.
    const thirdAddress = 'third-member@example.test';
    await submitAddForm(visit.page, thirdAddress, 'Third Member', 'newmember1');
    await visit.page
      .locator('#member-outcome')
      .filter({ hasText: API_DETAILS.duplicate_username })
      .waitFor({ timeout: BOOT_TIMEOUT_MS });

    const usernameField = visit.page.locator('#add-username');
    const usernameAriaInvalid = await usernameField.getAttribute('aria-invalid');
    const usernameDescribedBy = await usernameField.getAttribute('aria-describedby');
    const usernameHasErrorClass = await usernameField.evaluate((el) => el.classList.contains('input-error'));
    const focusedAfterDuplicateUsername = await visit.page.evaluate(() => document.activeElement?.id ?? null);

    // Typing into the field clears its mark (the `editField` handler),
    // independent of the other two fields' outcome-derived state.
    await usernameField.fill('newmember1x');
    const usernameAriaInvalidAfterInput = await usernameField.getAttribute('aria-invalid');
    const usernameHasErrorClassAfterInput = await usernameField.evaluate((el) => el.classList.contains('input-error'));

    const knownKeys = new Set(['address', 'display_name', 'username']);
    const bodyKeysOK = bodies.length === 3 && bodies.every((b) => Object.keys(JSON.parse(b)).every((k) => knownKeys.has(k)));

    await report({
      id,
      fixture: initialCount === 2,
      property:
        adminControlCount === 0 &&
        afterAddCount === initialCount + 1 &&
        bodyKeysOK &&
        invalidAfterAdd.length === 0 &&
        focusedAfterAdd === 'add-address' &&
        addedAnnounced.text === addedMemberLine('New Member') &&
        addedAnnounced.politeness === 'polite' &&
        blockedOK &&
        hintOK &&
        addressAriaInvalid === 'true' &&
        addressDescribedBy === 'member-outcome' &&
        !hintAfterRefusal.shown &&
        refusedBorder.error !== '' &&
        refusedBorder.field === refusedBorder.error &&
        usernameAriaInvalid === 'true' &&
        usernameDescribedBy === 'username-hint member-outcome' &&
        usernameHasErrorClass &&
        focusedAfterDuplicateUsername === 'add-username' &&
        usernameAriaInvalidAfterInput === null &&
        !usernameHasErrorClassAfterInput,
      detail: `blocked empty submit ${JSON.stringify(blocked)}; address hint before submit ${JSON.stringify(addressHint)} described by ${JSON.stringify(blurredDescribedBy)}; admin controls ${adminControlCount}; roster rows before ${initialCount} after ${afterAddCount}; POST bodies ${JSON.stringify(bodies)}; invalid fields after add ${JSON.stringify(invalidAfterAdd)}; focused element after add ${JSON.stringify(focusedAfterAdd)}; added line announced ${JSON.stringify(addedAnnounced.text)} as ${addedAnnounced.politeness}; address field aria-invalid ${JSON.stringify(addressAriaInvalid)} aria-describedby ${JSON.stringify(addressDescribedBy)} hint after refusal ${JSON.stringify(hintAfterRefusal)} border ${JSON.stringify(refusedBorder)}; username aria-invalid ${JSON.stringify(usernameAriaInvalid)} aria-describedby ${JSON.stringify(usernameDescribedBy)} input-error ${usernameHasErrorClass} focused ${JSON.stringify(focusedAfterDuplicateUsername)}; after typing aria-invalid ${JSON.stringify(usernameAriaInvalidAfterInput)} input-error ${usernameHasErrorClassAfterInput}`
    });
  } finally {
    await context.close();
  }
}

/**
 * A signed-in non-admin member reaching the members page by client
 * navigation from the interstitial's own `signed_in` state: the roster
 * API's GET meets the admin gate's 404 (`internal/auth/admin.go`'s
 * `RequireAdmin`), so the not-found state renders with no roster, no
 * form, and no leaked admin address. `loggedRequest` records no status
 * (`rendered_test.go`'s `loggedRequest`), so the 404 is read from
 * Playwright's own `response` event.
 */
async function membersNonAdminRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'members/non-admin';
  const context = await browser.newContext();
  try {
    const visit = await signIn(context, endpoints.membersNonAdminLink);
    visit.expectsAuthErrorStatus = true;

    let listStatus: number | null = null;
    const onResponse = (res: PlaywrightResponse) => {
      if (new URL(res.url()).pathname.endsWith('/api/v1/list_members')) listStatus = res.status();
    };
    visit.page.on('response', onResponse);

    const from = (await requestLog(endpoints.requestLog)).length;
    await visit.page.evaluate(() => {
      const a = document.createElement('a');
      a.href = '../members';
      a.id = 'rendered-members-nav';
      a.textContent = 'members';
      document.querySelector('main')?.append(a);
    });
    await visit.page.click('#rendered-members-nav');

    const heading = visit.page.getByRole('heading', { level: 1, name: TITLES.notFound, exact: true });
    const arrived = await heading
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    visit.page.off('response', onResponse);

    const membersPath = new URL('members', endpoints.base).pathname;
    const listPath = new URL('api/v1/list_members', endpoints.base).pathname;
    const records = (await requestLog(endpoints.requestLog)).slice(from);
    const documentRequested = records.some((r) => r.method === 'GET' && r.path === membersPath);
    const listCalls = records.filter((r) => r.method === 'POST' && r.path === listPath).length;
    const adminAddressLeaked = (await visit.page.getByText(ADMIN_ADDRESS).count()) > 0;
    const formCount = await visit.page.locator('form').count();
    const rosterListCount = await visit.page.locator('#member-list').count();
    // Item 12's fold: the not-found body stays, but the signed-in
    // header still renders (its name menu with no link to this page, and
    // sign-out kept) so the member is never stranded.
    const headerPresent = (await visit.page.locator('.site-header').count()) > 0;
    await openNameMenu(visit.page);
    const adminLinkPresent = (await visit.page.locator('.site-header').getByRole('link', { name: TITLES.members, exact: true }).count()) > 0;
    const signOutPresent = await visit.page.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }).isVisible();

    await report({
      id,
      fixture: arrived,
      property:
        listStatus === 403 &&
        listCalls === 1 &&
        !documentRequested &&
        !adminAddressLeaked &&
        formCount === 0 &&
        rosterListCount === 0 &&
        headerPresent &&
        !adminLinkPresent &&
        signOutPresent,
      detail: `list_members status ${listStatus}; list_members calls logged ${listCalls}; document request for ${membersPath} ${documentRequested}; admin address leaked ${adminAddressLeaked}; form count ${formCount}; roster list count ${rosterListCount}; header present ${headerPresent}; Members link present ${adminLinkPresent}; sign-out present ${signOutPresent}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `auth/interstitial/continue`: once a member is signed in, the
 * consumption page offers Continue, and it leads to the upload page,
 * which boots. Spends one minted member link.
 */
async function interstitialContinueRow(kit: Kit): Promise<void> {
  await guardedRow(kit, 'auth/interstitial/continue', async (context) => {
    const page = await kit.signIn(context, 'member');
    const link = page.getByRole('link', { name: CONTINUE_LINK, exact: true });
    const present = (await link.count()) === 1;
    const href = present ? new URL((await link.getAttribute('href')) ?? '', page.url()).href : '';
    const want = new URL('upload', kit.base).href;
    if (present) await link.click();
    const arrived = present && (await showsHeading(page, UPLOAD_TITLE));
    return {
      fixture: present,
      property: href === want && arrived && page.url() === want,
      detail: `Continue present ${present}; href ${href}, want ${want}; upload heading shown ${arrived}; on ${page.url()}`
    };
  });
}

/**
 * `auth/open/new-tab`: a signed-out visit to the waiting page for one
 * item lands on the login page, which posts that item's id with the
 * request. The link, opened in another context, signs in and offers
 * Continue, and that leads to the same item. The redirect, the
 * `request-link` POST, and the sign-in are real. The fixture sends no
 * mail, so the link is minted here from the id the page posted;
 * `TestRequestLink_Open` holds the mailed link to it. Spends one link
 * request and one minted member link.
 */
async function openNewTabRow(kit: Kit, endpoints: Endpoints): Promise<void> {
  const id = 'auth/open/new-tab';
  const item = '0190a0000000700080000000000000a1';
  const asking = await kit.browser.newContext();
  const signing = await kit.browser.newContext();
  try {
    // `open` refuses the redirect this row is about, so the page is
    // tracked and sent there directly.
    const visit = await track(asking, new URL(`waiting?open=${item}`, kit.base).href);
    visit.expectsAuthErrorStatus = true;
    const login = visit.page;
    await login.goto(visit.url, { waitUntil: 'load' });
    const loginURL = login.url();
    const wantLogin = new URL(`login?open=${item}`, kit.base).href;
    await login.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(MEMBER_ADDRESS);
    const request = login.waitForRequest('**/request-link', { timeout: BOOT_TIMEOUT_MS });
    await login.getByRole('button', { name: TITLES.login, exact: true }).click();
    const opens = new URLSearchParams((await request).postData() ?? '').getAll('open');
    const outcome = login.locator('#outcome').first();
    await outcome.waitFor({ timeout: BOOT_TIMEOUT_MS });
    const said = await outcome.textContent();

    const { page } = await signIn(signing, await mintCaptureLink(endpoints, 'member', opens[0]));
    const link = page.getByRole('link', { name: CONTINUE_LINK, exact: true });
    const present = (await link.count()) === 1;
    if (present) await link.click();
    const arrived = present && (await showsHeading(page, WAITING.title));
    const want = new URL(`waiting?open=${item}`, kit.base).href;
    await report({
      id,
      // The closed mail port makes "failed" the answer to a request the
      // server accepted; a refused field would answer something else.
      fixture: loginURL === wantLogin && said === AUTH_OUTCOMES.failed && present,
      property: opens.length === 1 && opens[0] === item && arrived && page.url() === want,
      detail: `login page at ${loginURL}, want ${wantLogin}; it said ${JSON.stringify(said)}; open posted ${JSON.stringify(opens)}; Continue present ${present}; waiting heading shown ${arrived}; on ${page.url()}, want ${want}`
    });
  } finally {
    await asking.close();
    await signing.close();
  }
}

/**
 * `header/wordmark-target`: the signed-in header's wordmark links to the
 * upload page, every member's landing, from an admin page as from any
 * other. Reuses the header rows' session.
 */
async function headerWordmarkTargetRow(kit: Kit, endpoints: Endpoints, session: Cookie): Promise<void> {
  await guardedRow(kit, 'header/wordmark-target', async (context) => {
    const visit = await openMembers(context, endpoints, session);
    const wordmark = visit.page.locator('.site-header').getByRole('link', { name: 'dubplate', exact: true });
    const count = await wordmark.count();
    const href = count === 1 ? new URL((await wordmark.getAttribute('href')) ?? '', visit.page.url()).href : '';
    const want = new URL('upload', kit.base).href;
    return { fixture: count === 1, property: href === want, detail: `wordmark links ${count}; href ${href}, want ${want}` };
  });
}

/**
 * The pieces of this harness a page's row module uses (`rows.ts`), so
 * each page keeps its rows in its own module.
 */
function rowKit(browser: Browser, endpoints: Endpoints): Kit {
  return {
    browser,
    base: endpoints.base,
    siteName: endpoints.siteName,
    adminName: endpoints.adminDisplayName,
    report: (row) => report(row),
    async signIn(context, kind) {
      const visit = await signIn(context, await mintCaptureLink(endpoints, kind));
      return visit.page;
    },
    async visit(context, path, notFound = false): Promise<Arrival> {
      const visit = await track(context, new URL(path, endpoints.base).href);
      // A document that answers 404 on purpose makes Chromium log its
      // failed load, the line this flag forgives.
      visit.expectsRouterNotFound = notFound;
      const page = visit.page;
      const response = await page.goto(visit.url, { waitUntil: 'load' });
      const from = response?.request().redirectedFrom() ?? null;
      const fromResponse = from === null ? null : await from.response();
      return {
        page,
        status: response?.status() ?? null,
        redirect: from === null ? null : { url: from.url(), status: fromResponse?.status() ?? null }
      };
    }
  };
}

const SESSION_COOKIE_NAME = '__Host-dubplate_session';

/**
 * The subset of `BrowserContext.addCookies`'s own parameter shape this
 * script builds by hand: a superset of what a real cookie
 * (`context.cookies()`'s own `Cookie` type) already carries, so a
 * session cookie read back from one context seeds another unchanged.
 */
interface CookieSeed {
  name: string;
  value: string;
  domain?: string;
  path?: string;
  expires?: number;
  httpOnly?: boolean;
  secure?: boolean;
  sameSite?: 'Strict' | 'Lax' | 'None';
}


/**
 * Spends `link`'s one consumption to sign in, then returns the session
 * cookie it establishes rather than the visit: every header row below
 * reuses this one cookie across its own contexts, so the header's
 * whole set of rows spends one consumption in total.
 */
async function establishSession(browser: Browser, link: string): Promise<Cookie> {
  const context = await browser.newContext();
  try {
    await signIn(context, link);
    const cookie = (await context.cookies()).find((c) => c.name === SESSION_COOKIE_NAME);
    if (!cookie) throw new Refusal('the header rows: no session cookie after sign-in');
    return cookie;
  } finally {
    await context.close();
  }
}

/**
 * `component/typography-ladder`: the re-read's item 1. Alfa Slab One
 * appears at four sizes only, per `ledger-typography.md:28` (which the
 * identity spec calls "already right"): the page title (36px), the
 * sent moment's short title (20px), and the wordmark (24px in the
 * signed-in header, 30px on the login page). All four measurements are
 * taken at a 1440px viewport, where the root's fluid `font-size`
 * (`app.css`'s `clamp()`) resolves to exactly 16px, so each Tailwind
 * step (`text-4xl`, `text-xl`, `text-2xl`, `text-3xl`) lands on its
 * ladder value precisely rather than the wider viewport's scaled-up one.
 */
async function typographyLadderRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'component/typography-ladder';
  const viewport = { width: 1440, height: 900 };

  const loginContext = await browser.newContext({ viewport });
  let h1Size = '';
  let wordmarkLoginSize = '';
  let momentTitleSize = '';
  try {
    await loginContext.route('**/request-link', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ outcome: 'sent' }) })
    );
    const visit = await openBooted(loginContext, endpoints.base, PAGES[0]);
    h1Size = await visit.page.locator('h1.page-title').evaluate((el) => getComputedStyle(el).fontSize);
    wordmarkLoginSize = await visit.page
      .locator('main span.display')
      .first()
      .evaluate((el) => getComputedStyle(el).fontSize);
    await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(ADMIN_ADDRESS);
    await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();
    await visit.page.locator('#outcome h2').waitFor({ timeout: BOOT_TIMEOUT_MS });
    momentTitleSize = await visit.page.locator('#outcome h2').evaluate((el) => getComputedStyle(el).fontSize);
  } finally {
    await loginContext.close();
  }

  const headerContext = await browser.newContext({ viewport });
  let wordmarkHeaderSize = '';
  try {
    const visit = await openMembers(headerContext, endpoints, session);
    wordmarkHeaderSize = await visit.page.locator('.site-header span.display').evaluate((el) => getComputedStyle(el).fontSize);
  } finally {
    await headerContext.close();
  }

  await report({
    id,
    fixture: h1Size !== '' && wordmarkLoginSize !== '' && momentTitleSize !== '' && wordmarkHeaderSize !== '',
    property: h1Size === '36px' && momentTitleSize === '20px' && wordmarkHeaderSize === '24px' && wordmarkLoginSize === '30px',
    detail: `h1 ${h1Size} (want 36px); sent-moment h2 ${momentTitleSize} (want 20px); header wordmark ${wordmarkHeaderSize} (want 24px); login wordmark ${wordmarkLoginSize} (want 30px)`
  });
}

/**
 * `component/focus/members/<state>`: the real members page's own tab
 * order (the header's brand link, its places, its two menus' buttons,
 * and the add-member form), under a signed-in admin session reused by
 * cookie, walked the same way {@link focusRows} walks the closed
 * fixture set (`walkFocusOrder`).
 */
async function membersFocusRows(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const host = new URL(endpoints.base).hostname;
  for (const state of ALL_STATES) {
    const id = `component/focus/members/${state.id}`;
    const context = await browser.newContext({ colorScheme: state.scheme, viewport: FIXTURE_VIEWPORT });
    try {
      const cookies: CookieSeed[] = [session];
      if (state.cookie !== null) {
        cookies.push({ name: THEME_COOKIE, value: state.cookie, domain: host, path: '/', secure: true });
      }
      await context.addCookies(cookies);
      const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
      await settledAdminPage(visit.page, TITLES.members);
      const stamp = await visit.page.evaluate(() => document.documentElement.dataset.theme ?? '(none)');
      if (stamp !== state.stamp) {
        await report({ id, fixture: false, property: false, detail: `the document is stamped ${stamp}, want ${state.stamp}` });
        continue;
      }
      const targets = await enumerateTabbable(visit.page);
      if (targets.length === 0) {
        await report({ id, fixture: false, property: false, detail: 'no tabbable element found on the members page' });
        continue;
      }
      const walk = await walkFocusOrder(visit.page, state.palette, targets);
      await report({ id, ...walk });
    } finally {
      await context.close();
    }
  }
}

/**
 * `header/contrast/<palette>`: every header foreground's painted
 * contrast against the neutral bar at rest (VI's `--color-neutral` and
 * `--color-neutral-content` pairing), the theme menu's and the name's 44px
 * targets (VI `:347`, Ruling 8), and the brand link's hover state
 * (a11y S7): its text keeps 4.5:1 on the bar, unchanged by the hover
 * itself (only the underline is new). Neither color is a literal here;
 * both are read back from the live document the way every other
 * contrast check in this file does (W12.5).
 */
async function headerContrastRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const host = new URL(endpoints.base).hostname;
  for (const palette of ['label', 'label-night'] as const) {
    const id = `header/contrast/${palette}`;
    const context = await browser.newContext();
    try {
      const cookies: CookieSeed[] = [session, { name: THEME_COOKIE, value: palette, domain: host, path: '/', secure: true }];
      await context.addCookies(cookies);
      const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
      await settledAdminPage(visit.page, TITLES.members);

      const measured = await visit.page.evaluate(() => {
        const header = document.querySelector('.site-header');
        const wordmark = document.querySelector('.site-header .display');
        const name = document.querySelector('#name-menu');
        const place = document.querySelector('.site-header .nav-place:not([aria-current])');
        const themeIcon = document.querySelector('#theme-menu svg');
        const brandLink = document.querySelector('.site-header a');
        const rect = (el: Element | null) => {
          if (el === null) return null;
          const r = el.getBoundingClientRect();
          return { width: r.width, height: r.height };
        };
        if (header === null || wordmark === null || name === null || place === null || themeIcon === null || brandLink === null) return null;
        return {
          neutral: getComputedStyle(header).backgroundColor,
          wordmark: getComputedStyle(wordmark).color,
          name: getComputedStyle(name).color,
          place: getComputedStyle(place).color,
          themeIcon: getComputedStyle(themeIcon).color,
          nameRect: rect(name),
          themeRect: rect(document.querySelector('#theme-menu')),
          brandRect: rect(brandLink)
        };
      });
      if (measured === null) {
        await report({ id, fixture: false, property: false, detail: 'one or more header elements missing' });
        continue;
      }
      const neutral = await paintedColor(visit.page, measured.neutral);
      const foregrounds: Record<string, RGBA> = {
        wordmark: await paintedColor(visit.page, measured.wordmark),
        name: await paintedColor(visit.page, measured.name),
        place: await paintedColor(visit.page, measured.place),
        themeIcon: await paintedColor(visit.page, measured.themeIcon)
      };
      const problems: string[] = [];
      for (const [name, color] of Object.entries(foregrounds)) {
        const floor = name === 'name' || name === 'place' ? TEXT_FLOOR : 3;
        const c = contrastRatio(over(color, neutral), neutral);
        if (c < floor) problems.push(`${name}: ${c.toFixed(2)}:1 against the bar (want ${floor}:1 or better)`);
      }
      for (const [name, rect] of Object.entries({ name: measured.nameRect, themeMenu: measured.themeRect, brand: measured.brandRect })) {
        if (rect === null || rect.width < 44 || rect.height < 44) {
          problems.push(`${name}: ${rect ? `${rect.width}x${rect.height}` : 'missing'} (want 44px or more)`);
        }
      }

      await visit.page.hover('.site-header a');
      const hovered = await visit.page.evaluate(() => {
        const brandLink = document.querySelector('.site-header a');
        if (brandLink === null) return null;
        const style = getComputedStyle(brandLink);
        return { color: style.color, textDecorationLine: style.textDecorationLine };
      });
      if (hovered === null) {
        problems.push('brand link: missing on hover');
      } else {
        const hoveredColor = await paintedColor(visit.page, hovered.color);
        const hoveredContrast = contrastRatio(hoveredColor, neutral);
        if (hoveredContrast < 4.5) problems.push(`brand link hover: ${hoveredContrast.toFixed(2)}:1 against the bar (want 4.5:1 or better)`);
        if (hovered.textDecorationLine === 'none') problems.push('brand link hover: no visible hover state (text-decoration-line: none)');
      }

      await report({
        id,
        fixture: true,
        property: problems.length === 0,
        detail: problems.length === 0 ? 'every header foreground clean' : problems.join('; ')
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * Ruling 4's row: the theme menu sits in `.site-header` (VI `:141`),
 * and no icon-only header control (empty text content, named only by
 * its `aria-label`) carries a primary fill:
 * DaisyUI's `btn-primary` class, or a painted background equal to the
 * computed `--color-primary`. A primary fill on an icon-only control
 * would read as the destructive or call-to-action color the inks
 * reserve for text and links, not a neutral header chrome. Asserts a
 * nonzero icon-only count so the row cannot pass on an empty set
 * (the theme menu's button is always at least one).
 */
async function rulingFourRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'header/ruling-4';
  const context = await browser.newContext();
  try {
    const visit = await openMembers(context, endpoints, session);

    const measured = await visit.page.evaluate(() => {
      const header = document.querySelector('.site-header');
      if (header === null) return null;
      const hasThemeMenu = header.querySelector('#theme-menu') !== null;
      const candidates: { classList: string[]; background: string }[] = [];
      for (const el of Array.from(header.querySelectorAll<HTMLElement>('button, a'))) {
        const ariaLabel = el.getAttribute('aria-label');
        const text = (el.textContent ?? '').trim();
        if (text === '' && ariaLabel !== null) {
          candidates.push({ classList: Array.from(el.classList), background: getComputedStyle(el).backgroundColor });
        }
      }
      const primary = getComputedStyle(document.documentElement).getPropertyValue('--color-primary').trim();
      return { hasThemeMenu, candidates, primary };
    });
    if (measured === null) {
      await report({ id, fixture: false, property: false, detail: 'the site header is missing' });
      return;
    }
    const problems: string[] = [];
    if (!measured.hasThemeMenu) problems.push('the theme menu is missing');
    if (measured.candidates.length === 0) {
      problems.push('no icon-only header control found (want at least one, the theme menu)');
    } else {
      const primary = await paintedColor(visit.page, measured.primary);
      for (const [i, candidate] of measured.candidates.entries()) {
        if (candidate.classList.includes('btn-primary')) {
          problems.push(`icon-only control ${i}: carries btn-primary`);
          continue;
        }
        const background = await paintedColor(visit.page, candidate.background);
        if (sameRGBA(background, primary)) {
          problems.push(`icon-only control ${i}: background ${candidate.background} paints as --color-primary`);
        }
      }
    }

    await report({
      id,
      fixture: true,
      property: problems.length === 0,
      detail:
        problems.length === 0
          ? `the theme menu is present and ${measured.candidates.length} icon-only control(s) carry no primary fill`
          : problems.join('; ')
    });
  } finally {
    await context.close();
  }
}

/**
 * W3.2's content measure: the header's bar and `main` are each capped
 * and centered, on the one real page that carries both (the
 * render-and-read's "W3.2" defect: the header sat at `x=8` against
 * content at `x=32`, uncapped at 768, 1440, and 2560). While the bar is
 * two rows, at 390px and 959px, they share one width and one visible
 * left edge. At 1440px the one-row bar takes 60rem, on `main`'s center.
 * Comparing the two border boxes alone cannot catch a shared box with
 * mismatched inline padding, so this row also compares the mark link's
 * left edge against `h1.page-title`'s left edge, the two elements a
 * reader's eye actually lines up against the column. Reuses the header's own
 * signed-in session cookie, spending no extra consumption.
 */
async function layoutContentMeasureRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'layout/content-measure';
  const widths = [390, 959, 1440];
  const details: string[] = [];
  let property = true;
  for (const width of widths) {
    const context = await browser.newContext({ viewport: { width, height: 900 } });
    try {
      const visit = await openMembers(context, endpoints, session);

      const measured = await visit.page.evaluate(() => {
        const headerRow = document.querySelector('.site-header > div');
        const main = document.querySelector('main');
        const mark = document.querySelector('.site-header a');
        const title = document.querySelector('h1.page-title');
        if (headerRow === null || main === null || mark === null || title === null) return null;
        const h = headerRow.getBoundingClientRect();
        const m = main.getBoundingClientRect();
        const markRect = mark.getBoundingClientRect();
        const titleRect = title.getBoundingClientRect();
        return {
          headerWidth: h.width,
          headerLeft: h.left,
          mainWidth: m.width,
          mainLeft: m.left,
          markLeft: markRect.left,
          titleLeft: titleRect.left,
          viewportWidth: window.innerWidth
        };
      });
      if (measured === null) {
        property = false;
        details.push(`${width}px: the header row, mark link, main, or page title is missing`);
        continue;
      }
      // The cap only bites once the viewport exceeds the measure
      // (40rem, 640px): a narrower viewport legitimately fills it
      // edge to edge, which is not a capping failure.
      const capped =
        width <= 640 || (measured.mainWidth < measured.viewportWidth && measured.headerWidth < measured.viewportWidth);
      const oneRow = width >= 960;
      const center = (left: number, w: number) => left + w / 2;
      const placed = oneRow
        ? Math.abs(measured.headerWidth - 960) < 1 &&
          Math.abs(center(measured.headerLeft, measured.headerWidth) - center(measured.mainLeft, measured.mainWidth)) < 1
        : Math.abs(measured.headerWidth - measured.mainWidth) < 1 &&
          Math.abs(measured.headerLeft - measured.mainLeft) < 1 &&
          Math.abs(measured.markLeft - measured.titleLeft) < 1;
      property = property && capped && placed;
      details.push(
        `${width}px: header row ${measured.headerWidth}px at x=${measured.headerLeft}; main ${measured.mainWidth}px at x=${measured.mainLeft}; mark left=${measured.markLeft}; title left=${measured.titleLeft}; viewport ${measured.viewportWidth}px`
      );
    } finally {
      await context.close();
    }
  }
  await report({ id, fixture: true, property, detail: details.join('; ') });
}

/**
 * D1: the signed-in header's wordmark and the theme menu beside it clear each
 * other by at least 8px at the narrowest two viewports, in both color
 * schemes. A render-and-read once found the wordmark's "e" at x=207 and
 * the control beside it at x=208.
 * Reuses the header's own signed-in session cookie, spending no extra
 * consumption.
 */
async function headerWordmarkClearanceRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'header/wordmark-clearance';
  const widths = [320, 390];
  const schemes: ('light' | 'dark')[] = ['light', 'dark'];
  const details: string[] = [];
  let property = true;
  for (const width of widths) {
    for (const scheme of schemes) {
      const context = await browser.newContext({ viewport: { width, height: 900 }, colorScheme: scheme });
      try {
        const visit = await openMembers(context, endpoints, session);
        const gap = await visit.page.evaluate(() => {
          const wordmark = document.querySelector('.site-header .navbar-start .display');
          const menu = document.querySelector('#theme-menu');
          if (wordmark === null || menu === null) return null;
          return menu.getBoundingClientRect().left - wordmark.getBoundingClientRect().right;
        });
        const ok = gap !== null && gap >= 8;
        property = property && ok;
        details.push(`${width}px ${scheme}: gap ${gap === null ? 'missing element' : `${gap.toFixed(1)}px`}`);
      } finally {
        await context.close();
      }
    }
  }
  await report({ id, fixture: true, property, detail: details.join('; ') });
}

/**
 * Waits for an admin page's `title` heading and for its list to load.
 * The heading renders while the list is still loading, so it alone
 * proves nothing about the rows; `main` drops `aria-busy` once the
 * load has settled.
 */
async function settledAdminPage(page: Page, title: string): Promise<void> {
  await page.locator('main:not([aria-busy])').getByRole('heading', { level: 1, name: title, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
}

/** Opens the members page under `session` and waits for its list to load. */
async function openMembers(context: BrowserContext, endpoints: Endpoints, session: Cookie): Promise<Visit> {
  await context.addCookies([session]);
  const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
  await settledAdminPage(visit.page, TITLES.members);
  return visit;
}

/**
 * A refusal whose code and detail are named after inherited members
 * (`toString`, `constructor`) shows the last-resort `failed` line: a
 * plain property lookup would find `Object.prototype.toString` and
 * render a function's source. The call is fulfilled with that refusal,
 * so the fixture roster is untouched.
 */
async function membersInheritedOutcomeRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/inherited-outcome';
  const context = await browser.newContext();
  try {
    await context.route('**/api/v1/add_member', (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ error: { code: 'toString', detail: 'constructor' } })
      })
    );
    const visit = await openMembers(context, endpoints, session);
    // The fulfilled 400 is a deliberate refusal.
    visit.expectsAuthErrorStatus = true;
    await submitAddForm(visit.page, 'inherited@example.test', 'Inherited', 'inherited');
    const appeared = await visit.page
      .locator('#member-outcome')
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const text = appeared ? ((await visit.page.locator('#member-outcome').textContent()) ?? '').trim() : '';
    await report({
      id,
      fixture: appeared,
      property: text === GENERIC_FAILURE,
      detail: `text ${JSON.stringify(text)} (want ${JSON.stringify(GENERIC_FAILURE)})`
    });
  } finally {
    await context.close();
  }
}

/** A POST to one `/api/v1` operation, as the page's own request log records it. */
function apiWrites(page: Page, operation: string): string[] {
  const seen: string[] = [];
  page.on('request', (req) => {
    if (req.method() === 'POST' && new URL(req.url()).pathname.endsWith(`/api/v1/${operation}`)) seen.push(req.postData() ?? '');
  });
  return seen;
}

/** Fills the add form with a fresh member and submits it. */
async function submitAddForm(page: Page, address: string, name: string, username: string): Promise<void> {
  await page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(address);
  await page.getByLabel(ADD_MEMBER_LABELS.displayName, { exact: true }).fill(name);
  await page.getByLabel(ADD_MEMBER_LABELS.username, { exact: true }).fill(username);
  await page.getByRole('button', { name: ADD_MEMBER_SUBMIT, exact: true }).click();
}

/** The roster row naming `address`. */
function memberRow(page: Page, address: string) {
  return page.locator('#member-list > li').filter({ hasText: address });
}

/** A refusal fulfilled in place of one write, and the copy the page must show for it. */
interface RefusalCase {
  id: string;
  operation: 'add_member' | 'remove_member' | 'demote_member';
  status: number;
  error: { code: string; detail?: string };
  want: string;
}

const REFUSAL_CASES: RefusalCase[] = [
  { id: 'forbidden', operation: 'add_member', status: 403, error: { code: 'forbidden' }, want: API_REFUSALS.forbidden },
  { id: 'busy', operation: 'add_member', status: 503, error: { code: 'unavailable', detail: 'busy' }, want: API_DETAILS.busy },
  {
    id: 'last-admin-remove',
    operation: 'remove_member',
    status: 409,
    error: { code: 'conflict', detail: 'last_admin' },
    want: API_DETAILS.last_admin
  },
  {
    id: 'last-admin-demote',
    operation: 'demote_member',
    status: 409,
    error: { code: 'conflict', detail: 'last_admin' },
    want: API_DETAILS.last_admin
  },
  {
    id: 'reauthentication-required',
    operation: 'add_member',
    status: 403,
    error: { code: 'reauthentication_required' },
    want: API_REFUSALS.reauthentication_required
  }
];

/**
 * `members/refusal/<id>`: each write's refusal, fulfilled in its place
 * as JSON, shows its own line, and a JSON 403 never shows the
 * cross-site copy (only the origin check's plain-text 403 does). Remove
 * and demote go through the confirm step first. The reauthentication
 * case also checks what the page offers: a sign-in link that opens in a
 * new tab with no opener, a retry control, and the add form still
 * holding what was typed.
 */
async function membersRefusalRows(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  for (const c of REFUSAL_CASES) {
    const id = `members/refusal/${c.id}`;
    const context = await browser.newContext();
    try {
      await context.route(`**/api/v1/${c.operation}`, (route) =>
        route.fulfill({ status: c.status, contentType: 'application/json', body: JSON.stringify({ error: c.error }) })
      );
      const visit = await openMembers(context, endpoints, session);
      visit.expectsAuthErrorStatus = true;
      if (c.operation === 'add_member') {
        await submitAddForm(visit.page, 'refused@example.test', 'Refused Member', 'refused1');
      } else {
        const control = c.operation === 'remove_member' ? 'Remove' : 'Demote';
        await memberRow(visit.page, ADMIN_ADDRESS).getByRole('button', { name: new RegExp(`^${control} `) }).click();
        await visit.page.getByRole('button', { name: c.operation === 'remove_member' ? CONFIRM_REMOVE : CONFIRM_DEMOTE, exact: true }).click();
      }
      const alert = visit.page.locator('#member-outcome');
      const shown = await alert
        .filter({ hasText: c.want })
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      const crossSite = (await visit.page.getByText(CROSS_ORIGIN_REFUSED).count()) > 0;
      let extra = '';
      let extraOK = true;
      if (c.id === 'reauthentication-required') {
        const link = alert.getByRole('link', { name: `${REAUTH_SIGN_IN} ${OPENS_IN_NEW_TAB}`, exact: true });
        const target = await link.getAttribute('target');
        const rel = await link.getAttribute('rel');
        const href = (await link.getAttribute('href')) ?? '';
        const retryShown = (await alert.getByRole('button', { name: RETRY_CONTROL, exact: true }).count()) === 1;
        const held = await visit.page.evaluate(() => ({
          address: (document.querySelector('#add-address') as HTMLInputElement).value,
          name: (document.querySelector('#add-display-name') as HTMLInputElement).value,
          username: (document.querySelector('#add-username') as HTMLInputElement).value
        }));
        extraOK =
          target === '_blank' &&
          (rel ?? '').split(' ').includes('noopener') &&
          href.endsWith('/login') &&
          retryShown &&
          held.address === 'refused@example.test' &&
          held.name === 'Refused Member' &&
          held.username === 'refused1';
        extra = `; link target ${target} rel ${rel} href ${href}; retry shown ${retryShown}; form holds ${JSON.stringify(held)}`;
      }
      await report({
        id,
        fixture: shown,
        property: shown && !crossSite && extraOK,
        detail: `copy shown ${shown} (want ${JSON.stringify(c.want)}); cross-site copy shown ${crossSite}${extra}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * `members/signed-out-write`: a write answered 401 `unauthenticated`
 * replaces the page with the signed-out state, a heading and a link to
 * sign in, and leaves no form behind. The heading takes focus: the
 * control that had it just unmounted, and a focus left on `body` tells a
 * screen-reader user nothing.
 */
async function membersSignedOutWriteRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/signed-out-write';
  const context = await browser.newContext();
  try {
    await context.route('**/api/v1/add_member', (route) =>
      route.fulfill({ status: 401, contentType: 'application/json', body: JSON.stringify({ error: { code: 'unauthenticated' } }) })
    );
    const visit = await openMembers(context, endpoints, session);
    visit.expectsAuthErrorStatus = true;
    await submitAddForm(visit.page, 'signedout@example.test', 'Signed Out', 'signedout1');
    const heading = await visit.page
      .getByRole('heading', { level: 1, name: TITLES.signedOut, exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const link = visit.page.getByRole('link', { name: SIGN_IN_PAGE_LINK, exact: true });
    const href = (await link.count()) === 1 ? ((await link.getAttribute('href')) ?? '') : '';
    const forms = await visit.page.locator('form').count();
    const headingFocused = await visit.page
      .waitForFunction(() => document.activeElement === document.querySelector('main h1'), undefined, { timeout: 2_000 })
      .then(() => true)
      .catch(() => false);
    await report({
      id,
      fixture: heading,
      property: href.endsWith('/login') && forms === 0 && headingFocused,
      detail: `signed-out heading ${heading}; sign-in link href ${JSON.stringify(href)}; forms ${forms}; heading focused ${headingFocused}`
    });
  } finally {
    await context.close();
  }
}

/** The field each add refusal's detail names, as an element id. */
const ADD_REFUSAL_FIELDS: { detail: keyof typeof API_DETAILS; status: number; code: string; field: string }[] = [
  { detail: 'duplicate_address', status: 409, code: 'conflict', field: 'add-address' },
  { detail: 'invalid_address', status: 400, code: 'invalid_request', field: 'add-address' },
  { detail: 'blank_display_name', status: 400, code: 'invalid_request', field: 'add-display-name' },
  { detail: 'invalid_display_name', status: 400, code: 'invalid_request', field: 'add-display-name' },
  { detail: 'missing_username', status: 400, code: 'invalid_request', field: 'add-username' },
  { detail: 'invalid_username', status: 400, code: 'invalid_request', field: 'add-username' },
  { detail: 'duplicate_username', status: 409, code: 'conflict', field: 'add-username' }
];

/**
 * `members/add-refusal-focus/<detail>`: each add refusal moves focus to
 * the field it names, marks it invalid, and points its description at
 * the alert, `invalid_address` included.
 */
async function membersAddRefusalFocusRows(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  for (const c of ADD_REFUSAL_FIELDS) {
    const id = `members/add-refusal-focus/${c.detail}`;
    const context = await browser.newContext();
    try {
      await context.route('**/api/v1/add_member', (route) =>
        route.fulfill({
          status: c.status,
          contentType: 'application/json',
          body: JSON.stringify({ error: { code: c.code, detail: c.detail } })
        })
      );
      const visit = await openMembers(context, endpoints, session);
      visit.expectsAuthErrorStatus = true;
      await submitAddForm(visit.page, 'focus@example.test', 'Focus Member', 'focus1');
      const shown = await visit.page
        .locator('#member-outcome')
        .filter({ hasText: API_DETAILS[c.detail] })
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      const focused = await visit.page.evaluate(() => document.activeElement?.id ?? null);
      const field = visit.page.locator(`#${c.field}`);
      const invalid = await field.getAttribute('aria-invalid');
      const describedBy = (await field.getAttribute('aria-describedby')) ?? '';
      await report({
        id,
        fixture: shown,
        property: focused === c.field && invalid === 'true' && describedBy.split(' ').includes('member-outcome'),
        detail: `refusal shown ${shown}; focused ${JSON.stringify(focused)} (want ${c.field}); aria-invalid ${JSON.stringify(invalid)}; aria-describedby ${JSON.stringify(describedBy)}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * `members/confirm-step`: asking to remove or demote opens the confirm
 * modal, an `alertdialog` named by its question, with Cancel focused and
 * calls nothing; Cancel closes it, still
 * calling nothing, and returns focus to the control that opened it. The
 * request log holds no `/api/v1` write before a confirm (nothing is
 * intercepted: the real server is reached).
 */
async function membersConfirmStepRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/confirm-step';
  const context = await browser.newContext();
  try {
    const visit = await openMembers(context, endpoints, session);
    const removes = apiWrites(visit.page, 'remove_member');
    const demotes = apiWrites(visit.page, 'demote_member');
    const dialog = visit.page.locator('dialog.modal');
    const results: string[] = [];
    let ok = true;
    for (const [kind, control, line] of [
      ['remove', removeControlLabel, confirmRemoveLine],
      ['demote', demoteControlLabel, confirmDemoteLine]
    ] as const) {
      const name = endpoints.adminDisplayName;
      const opener = visit.page.getByRole('button', { name: control(name), exact: true });
      await opener.click();
      const open = await dialog.evaluate((d) => (d as HTMLDialogElement).open);
      const question = (await dialog.locator('p').first().textContent())?.trim() ?? '';
      const role = await dialog.getAttribute('role');
      const accessibleName = await dialog.evaluate((d) => document.getElementById(d.getAttribute('aria-labelledby') ?? '')?.textContent?.trim() ?? '');
      const focusedText = await visit.page.evaluate(() => document.activeElement?.textContent?.trim() ?? null);
      await dialog.getByRole('button', { name: CONFIRM_CANCEL, exact: true }).click();
      // The dialog's close event, which returns the focus, is queued.
      await afterFrames(visit.page);
      const closed = !(await dialog.evaluate((d) => (d as HTMLDialogElement).open));
      const focusBack = await visit.page.evaluate(() => document.activeElement?.getAttribute('aria-label') ?? null);
      const good =
        open &&
        role === 'alertdialog' &&
        accessibleName === line(name) &&
        question === line(name) &&
        focusedText === CONFIRM_CANCEL &&
        closed &&
        focusBack === control(name);
      ok = ok && good;
      results.push(`${kind}: open ${open}, role ${JSON.stringify(role)}, named ${JSON.stringify(accessibleName)}, question ${JSON.stringify(question)}, focused ${JSON.stringify(focusedText)}, closed ${closed}, focus back on ${JSON.stringify(focusBack)}`);
    }
    await report({
      id,
      fixture: true,
      property: ok && removes.length === 0 && demotes.length === 0,
      detail: `${results.join('; ')}; remove writes ${removes.length}; demote writes ${demotes.length}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `members/dialog-frame`: the confirm dialog's box prints as a raised
 * object, in both schemes. It opens the remove question and cancels it.
 */
async function membersDialogFrameRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/dialog-frame';
  const context = await browser.newContext();
  try {
    const visit = await openMembers(context, endpoints, session);
    const dialog = visit.page.locator('dialog.modal');
    await visit.page.getByRole('button', { name: removeControlLabel(endpoints.adminDisplayName), exact: true }).click();
    const open = await dialog.evaluate((d) => (d as HTMLDialogElement).open);
    const found: string[] = [];
    let ok = true;
    for (const scheme of CAPTURE_SCHEMES) {
      await visit.page.emulateMedia({ colorScheme: scheme });
      const frame = await printedFrame(dialog.locator('.modal-box'));
      ok = ok && frame.ok;
      found.push(`${scheme}: ${frame.detail}`);
    }
    await dialog.getByRole('button', { name: CONFIRM_CANCEL, exact: true }).click();
    await report({ id, fixture: open, property: ok, detail: `dialog open ${open}; ${found.join(' | ')}` });
  } finally {
    await context.close();
  }
}

/** Every `.input` the capture matrix rendered: how many, in which states, and each one under 44px. */
interface InputHeights {
  measured: number;
  states: Set<string>;
  short: string[];
}

/** Adds each visible `.input` on `page` to `heights`, under `cell`'s name. */
async function measureInputs(page: Page, state: string, cell: string, heights: InputHeights): Promise<void> {
  const found = await page.locator('.input').evaluateAll((inputs) =>
    inputs
      .filter((el) => getComputedStyle(el).visibility !== 'hidden')
      .map((el) => ({ label: el.id || el.getAttribute('aria-label') || el.tagName.toLowerCase(), height: el.getBoundingClientRect().height }))
      .filter((input) => input.height > 0)
  );
  if (found.length === 0) return;
  heights.measured += found.length;
  heights.states.add(state);
  for (const input of found) if (input.height < TOUCH_ADVISORY_PX) heights.short.push(`${cell} ${input.label} ${input.height}px`);
}

/**
 * `component/input-height`: a text field is at least 44px on every page
 * the capture matrix renders.
 */
async function inputHeightRow(heights: InputHeights): Promise<void> {
  const want = ['members/populated', 'settings/loaded', 'upload-before-upload'];
  const missing = want.filter((state) => !heights.states.has(state));
  await report({
    id: 'component/input-height',
    fixture: missing.length === 0,
    property: heights.measured > 0 && heights.short.length === 0,
    detail: `${heights.measured} inputs measured over ${heights.states.size} states (${[...heights.states].join(', ')}); states expected but with none ${JSON.stringify(missing)}; under 44px ${JSON.stringify(heights.short)}`
  });
}

/**
 * `members/remove`: through the real API, a member the row adds first is
 * removed after the confirm step. The request log holds no
 * `remove_member` before the confirm and exactly one after, the list
 * returns to its starting count, and the line naming the member is
 * announced politely.
 */
async function membersRemoveRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/remove';
  const context = await browser.newContext();
  try {
    const visit = await openMembers(context, endpoints, session);
    const address = 'removable@example.test';
    const before = await visit.page.locator('#member-list > li').count();
    await submitAddForm(visit.page, address, 'Removable Member', 'removable1');
    await visit.page.locator('#member-outcome').filter({ hasText: addedMemberLine('Removable Member') }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    const writes = apiWrites(visit.page, 'remove_member');
    await memberRow(visit.page, address).getByRole('button', { name: removeControlLabel('Removable Member'), exact: true }).click();
    const writesBeforeConfirm = writes.length;
    await visit.page.getByRole('button', { name: CONFIRM_REMOVE, exact: true }).click();
    const done = await visit.page
      .locator('#member-outcome')
      .filter({ hasText: removedMemberLine('Removable Member') })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const after = await rosterRowsSettle(visit.page, before);
    const said = await announced(visit.page);
    await report({
      id,
      fixture: done,
      property:
        writesBeforeConfirm === 0 &&
        writes.length === 1 &&
        JSON.parse(writes[0]).user_id.length === 32 &&
        after === before &&
        said.text === removedMemberLine('Removable Member') &&
        said.politeness === 'polite',
      detail: `writes before the confirm ${writesBeforeConfirm}, after ${writes.length}; body ${JSON.stringify(writes[0] ?? null)}; rows ${before} before the add, ${after} after the removal; announced ${JSON.stringify(said.text)} as ${said.politeness}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `members/reauthenticate-retry`: the first add is refused for want of
 * a recent sign-in (intercepted, once); the form still holds the entry;
 * Retry, reaching the real API, adds the member.
 */
async function membersReauthenticateRetryRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/reauthenticate-retry';
  const context = await browser.newContext();
  try {
    let refused = false;
    await context.route('**/api/v1/add_member', (route) => {
      if (refused) return route.continue();
      refused = true;
      return route.fulfill({
        status: 403,
        contentType: 'application/json',
        body: JSON.stringify({ error: { code: 'reauthentication_required' } })
      });
    });
    const visit = await openMembers(context, endpoints, session);
    visit.expectsAuthErrorStatus = true;
    const before = await visit.page.locator('#member-list > li').count();
    await submitAddForm(visit.page, 'retried@example.test', 'Retried Member', 'retried1');
    const alert = visit.page.locator('#member-outcome');
    await alert.filter({ hasText: API_REFUSALS.reauthentication_required }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    const heldAddress = await visit.page.locator('#add-address').inputValue();
    await alert.getByRole('button', { name: RETRY_CONTROL, exact: true }).click();
    const added = await alert
      .filter({ hasText: addedMemberLine('Retried Member') })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const after = await rosterRowsSettle(visit.page, before + 1);
    await report({
      id,
      fixture: refused,
      property: heldAddress === 'retried@example.test' && added && after === before + 1,
      detail: `refused once ${refused}; the field held ${JSON.stringify(heldAddress)}; added after the retry ${added}; rows ${before} before, ${after} after`
    });
  } finally {
    await context.close();
  }
}

/**
 * `members/last-admin`: through the real API, the fixture's one admin
 * demotes themself and the server answers `last_admin`: the alert says
 * so, the admin badge is still on the row, and the list is unchanged.
 * The roster reset server restores no flag, so no row may demote or
 * remove a baseline address successfully.
 */
async function membersLastAdminRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/last-admin';
  const context = await browser.newContext();
  try {
    const visit = await openMembers(context, endpoints, session);
    visit.expectsAuthErrorStatus = true;
    const before = await visit.page.locator('#member-list > li').count();
    const writes = apiWrites(visit.page, 'demote_member');
    await memberRow(visit.page, ADMIN_ADDRESS).getByRole('button', { name: demoteControlLabel(endpoints.adminDisplayName), exact: true }).click();
    await visit.page.getByRole('button', { name: CONFIRM_DEMOTE, exact: true }).click();
    const refused = await visit.page
      .locator('#member-outcome')
      .filter({ hasText: API_DETAILS.last_admin })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const badgeStill = (await memberRow(visit.page, ADMIN_ADDRESS).locator('.badge').count()) === 1;
    const after = await visit.page.locator('#member-list > li').count();
    await report({
      id,
      fixture: refused,
      property: writes.length === 1 && badgeStill && after === before,
      detail: `last_admin shown ${refused}; demote writes ${writes.length}; admin badge still shown ${badgeStill}; rows ${before} before, ${after} after`
    });
  } finally {
    await context.close();
  }
}

/**
 * `members/list-rows`: a fulfilled list renders each member's address,
 * a trailing separator, and the username under its screen-reader label,
 * an admin's row carries Demote and Remove, and a member's row carries
 * Remove alone, each named for the member it acts on.
 */
async function membersListRowsRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'members/list-rows';
  const context = await browser.newContext();
  try {
    await context.addCookies([session]);
    await context.route('**/api/v1/list_members', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          members: [
            { user_id: 'a'.repeat(32), address: 'boss@example.test', display_name: 'Boss', username: 'boss', admin: true },
            { user_id: 'b'.repeat(32), address: 'plain@example.test', display_name: 'Plain', username: 'plain', admin: false }
          ]
        })
      })
    );
    const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
    await settledAdminPage(visit.page, TITLES.members);
    const metaLines = (await visit.page.locator('#member-list .text-xs').allTextContents()).map((t) => t.trim());
    const names = async (rowAddress: string) =>
      (await memberRow(visit.page, rowAddress).getByRole('button').evaluateAll((els) => els.map((el) => el.getAttribute('aria-label'))));
    const bossButtons = await names('boss@example.test');
    const plainButtons = await names('plain@example.test');
    const wantBoss = 'boss@example.test\u00a0·Username boss';
    const wantPlain = 'plain@example.test\u00a0·Username plain';
    await report({
      id,
      fixture: metaLines.length === 2,
      property:
        metaLines[0] === wantBoss &&
        metaLines[1] === wantPlain &&
        JSON.stringify(bossButtons) === JSON.stringify([demoteControlLabel('Boss'), removeControlLabel('Boss')]) &&
        JSON.stringify(plainButtons) === JSON.stringify([removeControlLabel('Plain')]),
      detail: `meta ${JSON.stringify(metaLines)} (want ${JSON.stringify([wantBoss, wantPlain])}); boss buttons ${JSON.stringify(bossButtons)}; plain buttons ${JSON.stringify(plainButtons)}`
    });
  } finally {
    await context.close();
  }
}

/** Opens the server settings page under `session`, waiting for its signed-in heading. */
async function openSettings(context: BrowserContext, endpoints: Endpoints, session: Cookie): Promise<Visit> {
  await context.addCookies([session]);
  const { visit } = await open(context, new URL('server-settings', endpoints.base).href, 'load');
  await settledAdminPage(visit.page, TITLES.serverSettings);
  return visit;
}

/** One entry of `list_settings`'s answer. */
interface ListedSetting {
  key: string;
  home: string;
  apply: keyof typeof SETTING_APPLY;
  value?: string;
  source?: string;
}

/** Calls `list_settings` from inside the page, reaching the real server. */
async function listSettings(page: Page, endpoints: Endpoints): Promise<ListedSetting[]> {
  const url = new URL('api/v1/list_settings', endpoints.base).href;
  return page.evaluate(async (target) => {
    const response = await fetch(target, { method: 'POST', body: '{}', headers: { 'Content-Type': 'application/json' } });
    return ((await response.json()) as { settings: ListedSetting[] }).settings;
  }, url);
}

/** Collapses every run of whitespace, so wrapped text compares with its source line. */
function squash(text: string): string {
  return text.replace(/\s+/g, ' ').trim();
}

/**
 * `settings/keys`: every key the production registry holds appears on
 * the page exactly once, with its description and its sensitivity. The key
 * list comes from the Go host, read off the registry itself, and
 * nothing is intercepted: the page reads the real `list_settings`.
 */
async function settingsKeysRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'settings/keys';
  const context = await browser.newContext();
  try {
    const visit = await openSettings(context, endpoints, session);
    const rows = await visit.page.evaluate(() =>
      Array.from(document.querySelectorAll('#settings-editable > li, #settings-environment > li')).map((li) => ({
        name: (li.querySelector('label, span.font-mono')?.textContent ?? '').trim(),
        text: li.textContent ?? ''
      }))
    );
    const problems: string[] = [];
    for (const key of endpoints.settingKeys) {
      const matching = rows.filter((r) => r.name === key.key);
      if (matching.length !== 1) {
        problems.push(`${key.key} appears ${matching.length} times`);
        continue;
      }
      const text = squash(matching[0].text);
      if (!text.includes(squash(key.description))) problems.push(`${key.key} lacks its description`);
      if (!text.includes(SETTING_SENSITIVITIES[key.sensitivity])) problems.push(`${key.key} lacks its sensitivity ${SETTING_SENSITIVITIES[key.sensitivity]}`);
    }
    const extra = rows.filter((r) => !endpoints.settingKeys.some((k) => k.key === r.name)).map((r) => r.name);
    await report({
      id,
      fixture: endpoints.settingKeys.length >= 20 && rows.length > 0,
      property: problems.length === 0 && extra.length === 0,
      detail: `${endpoints.settingKeys.length} registry keys, ${rows.length} rows; problems ${JSON.stringify(problems)}; rows the registry does not hold ${JSON.stringify(extra)}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `settings/restart-value`: an editable key that applies at the next
 * start names its stored value as the one that start applies. The
 * fixture sets all four restart-applied keys in its environment, so
 * none is editable: the row takes the real `list_settings` answer
 * through `route.fetch` and marks one editable key restart-applied
 * before the page reads it. Everything else in the answer is the
 * server's own.
 */
async function settingsRestartValueRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'settings/restart-value';
  const context = await browser.newContext();
  try {
    let marked: ListedSetting | undefined;
    let other: ListedSetting | undefined;
    await context.route('**/api/v1/list_settings', async (route) => {
      const response = await route.fetch();
      const body = (await response.json()) as { settings: ListedSetting[] };
      const editable = body.settings.filter((e) => e.home === 'store' && e.source !== 'environment' && e.value !== undefined);
      marked = editable[0];
      other = editable[1];
      if (marked !== undefined) {
        marked.apply = 'restart';
        marked.source = 'admin';
      }
      await route.fulfill({ response, json: body });
    });
    const visit = await openSettings(context, endpoints, session);
    if (marked === undefined || marked.value === undefined) {
      await report({ id, fixture: false, property: false, detail: 'no editable key to mark restart-applied' });
      return;
    }
    const rowOf = (name: string) =>
      visit.page.locator('#settings-editable > li').filter({ has: visit.page.getByText(name, { exact: true }) });
    const text = squash((await rowOf(marked.key).textContent()) ?? '');
    // A key that does not apply at a restart names no next-start value.
    const otherText = other === undefined ? '' : squash((await rowOf(other.key).textContent()) ?? '');
    const otherValue = other?.value ?? '';
    await report({
      id,
      fixture: other !== undefined && otherText !== '',
      property:
        text.includes(nextStartLine(marked.value)) &&
        !text.includes(SETTING_APPLY.restart) &&
        other !== undefined &&
        otherText.includes(SETTING_APPLY[other.apply]) &&
        !otherText.includes(nextStartLine(otherValue)),
      detail: `key ${marked.key} value ${JSON.stringify(marked.value)}; row text ${JSON.stringify(text)}; another key ${other?.key} row text ${JSON.stringify(otherText)}`
    });
  } finally {
    await context.close();
  }
}

/** `settings/from-members`: the members page's one link reaches the settings page. */
async function settingsFromMembersRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'settings/from-members';
  const context = await browser.newContext();
  try {
    const visit = await openMembers(context, endpoints, session);
    const link = visit.page.getByRole('link', { name: SERVER_SETTINGS_LINK, exact: true });
    const linkCount = await link.count();
    await link.click();
    const arrived = await visit.page
      .getByRole('heading', { level: 1, name: TITLES.serverSettings, exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const pathname = await visit.page.evaluate(() => location.pathname);
    await report({
      id,
      fixture: linkCount === 1,
      property: arrived && pathname.endsWith('/server-settings'),
      detail: `links named ${SERVER_SETTINGS_LINK}: ${linkCount}; arrived ${arrived}; location.pathname ${pathname}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `settings/environment-set`: a key the serving environment sets (the
 * fixture sets `DUBPLATE_MAGIC_LINK_EXPIRY`) is listed as set in the
 * environment file with its value, and has no field, no save, and no
 * reset. Nothing is intercepted.
 */
async function settingsEnvironmentSetRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'settings/environment-set';
  const key = 'DUBPLATE_MAGIC_LINK_EXPIRY';
  const context = await browser.newContext();
  try {
    const visit = await openSettings(context, endpoints, session);
    const listed = (await listSettings(visit.page, endpoints)).find((e) => e.key === key);
    const value = listed?.value;
    const row = visit.page.locator('#settings-environment > li').filter({ has: visit.page.getByText(key, { exact: true }) });
    const inEnvironment = (await row.count()) === 1;
    const text = squash(inEnvironment ? ((await row.textContent()) ?? '') : '');
    const fields = await visit.page.locator(`#setting-${key}`).count();
    const controls = await row.locator('button, input').count();
    await report({
      id,
      fixture: listed?.source === 'environment' && value !== undefined,
      property: inEnvironment && value !== undefined && text.includes(environmentValueLine(value)) && fields === 0 && controls === 0,
      detail: `listed ${JSON.stringify(listed)}; in the environment section ${inEnvironment}; row text ${JSON.stringify(text)}; fields ${fields}; controls ${controls}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `settings/invalid-value`: a value the server cannot take, written
 * through the real API, answers `invalid_request` with no detail; the
 * page words that as a refused value, not as a page to reload, marks
 * the field invalid and points its description at the alert, and
 * stores nothing. Nothing is intercepted.
 */
async function settingsInvalidValueRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'settings/invalid-value';
  const key = 'DUBPLATE_REAUTH_WINDOW';
  const context = await browser.newContext();
  try {
    const visit = await openSettings(context, endpoints, session);
    // The deliberate refusal is a 400.
    visit.expectsAuthErrorStatus = true;
    const field = visit.page.locator(`#setting-${key}`);
    await field.fill('not a duration');
    await visit.page.getByRole('button', { name: saveSettingLabel(key), exact: true }).click();
    const shown = await visit.page
      .locator('#settings-outcome')
      .filter({ hasText: SETTING_INVALID_VALUE })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const reloadAdvice = (await visit.page.getByText(API_REFUSALS.invalid_request).count()) > 0;
    const invalid = await field.getAttribute('aria-invalid');
    const describedBy = await field.getAttribute('aria-describedby');
    const listed = (await listSettings(visit.page, endpoints)).find((e) => e.key === key);
    await report({
      id,
      fixture: shown,
      property:
        !reloadAdvice &&
        invalid === 'true' &&
        (describedBy ?? '').split(' ').includes('settings-outcome') &&
        (describedBy ?? '').split(' ').includes(`setting-${key}-desc`) &&
        listed?.source === 'default',
      detail: `refused-value line shown ${shown}; reload advice shown ${reloadAdvice}; aria-invalid ${JSON.stringify(invalid)} aria-describedby ${JSON.stringify(describedBy)}; stored source after ${JSON.stringify(listed?.source)} (want default)`
    });
  } finally {
    await context.close();
  }
}

/** The yes-or-no key the server registers: whether this library takes an album with tracks missing. */
const SWITCH_KEY = 'DUBPLATE_INTAKE_ACCEPT_INCOMPLETE';

/**
 * `settings/switch`: a yes-or-no key is the control system's switch and
 * no text field. Turning it on saves `true` at once and says so; Reset
 * puts the default back and turns it off. Nothing is intercepted, and the
 * row ends with the key at its default, so no later row meets it on.
 */
async function settingsSwitchRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'settings/switch';
  const context = await browser.newContext();
  try {
    const visit = await openSettings(context, endpoints, session);
    const before = (await listSettings(visit.page, endpoints)).find((e) => e.key === SWITCH_KEY);
    const control = visit.page.locator(`#setting-${SWITCH_KEY}`);
    const shape = await control.evaluate((el) => ({
      tag: el.tagName.toLowerCase(),
      type: el.getAttribute('type'),
      role: el.getAttribute('role'),
      classes: el.className
    }));
    const named = await visit.page.getByRole('switch', { name: SWITCH_KEY, exact: true }).count();
    const textFields = await visit.page.locator(`#settings-editable input[type="text"][name="${SWITCH_KEY}"]`).count();
    const offBefore = !(await control.isChecked());
    await control.click();
    const apply = SETTING_APPLY[before?.apply ?? 'immediately'];
    const saved = await visit.page
      .locator('#settings-outcome')
      .filter({ hasText: settingSavedLine(SWITCH_KEY, apply) })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const on = (await listSettings(visit.page, endpoints)).find((e) => e.key === SWITCH_KEY);
    const onShown = await control.isChecked();
    await visit.page.getByRole('button', { name: resetSettingLabel(SWITCH_KEY), exact: true }).click();
    const reset = await visit.page
      .locator('#settings-outcome')
      .filter({ hasText: settingResetLine(SWITCH_KEY, apply) })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const after = (await listSettings(visit.page, endpoints)).find((e) => e.key === SWITCH_KEY);
    const offAfter = !(await control.isChecked());
    await report({
      id,
      fixture: before?.home === 'store' && before.source === 'default' && before.value === 'false',
      property:
        shape.tag === 'input' &&
        shape.type === 'checkbox' &&
        shape.role === 'switch' &&
        shape.classes.split(' ').includes('toggle') &&
        named === 1 &&
        textFields === 0 &&
        offBefore &&
        saved &&
        on?.value === 'true' &&
        on.source === 'admin' &&
        onShown &&
        reset &&
        after?.value === 'false' &&
        after.source === 'default' &&
        offAfter,
      detail: `before ${JSON.stringify(before)}; control ${JSON.stringify(shape)}; switches named ${named}; text fields ${textFields}; off before ${offBefore}; saved line ${saved}; stored after the turn ${JSON.stringify(on)}, shown on ${onShown}; reset line ${reset}; stored after reset ${JSON.stringify(after)}, shown off ${offAfter}`
    });
  } finally {
    await context.close();
  }
}

/**
 * `settings/reauthenticate-write`: the first sensitive write is refused
 * for want of a recent sign-in (intercepted, once); the field still
 * holds the edit; the sign-in link opens a new tab; Retry, reaching the
 * real API, commits and says when the change takes effect. The same row
 * then resets the key through `reset_setting`, so no later cell meets
 * an `admin` row. The write is `DUBPLATE_REAUTH_WINDOW` from its 2h
 * default to 3h, below the fixture's absolute cap. The notice mail
 * fails against the fixture's closed SMTP port and is logged.
 */
async function settingsReauthenticateWriteRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'settings/reauthenticate-write';
  const key = 'DUBPLATE_REAUTH_WINDOW';
  const context = await browser.newContext();
  try {
    let refused = false;
    await context.route('**/api/v1/set_setting', (route) => {
      if (refused) return route.continue();
      refused = true;
      return route.fulfill({
        status: 403,
        contentType: 'application/json',
        body: JSON.stringify({ error: { code: 'reauthentication_required' } })
      });
    });
    const visit = await openSettings(context, endpoints, session);
    visit.expectsAuthErrorStatus = true;
    const field = visit.page.locator(`#setting-${key}`);
    await field.fill('3h');
    await visit.page.getByRole('button', { name: saveSettingLabel(key), exact: true }).click();
    const alert = visit.page.locator('#settings-outcome');
    await alert.filter({ hasText: API_REFUSALS.reauthentication_required }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    const held = await field.inputValue();
    const link = alert.getByRole('link', { name: `${REAUTH_SIGN_IN} ${OPENS_IN_NEW_TAB}`, exact: true });
    const target = await link.getAttribute('target');
    const rel = (await link.getAttribute('rel')) ?? '';
    await alert.getByRole('button', { name: RETRY_CONTROL, exact: true }).click();
    const saved = await alert
      .filter({ hasText: settingSavedLine(key, SETTING_APPLY.next_operation) })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    // The refreshed list, not the alert, brings the Reset control.
    const resetButton = visit.page.getByRole('button', { name: resetSettingLabel(key), exact: true });
    const resetShown = await resetButton
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => 1)
      .catch(() => 0);
    await resetButton.click();
    const reset = await alert
      .filter({ hasText: settingResetLine(key, SETTING_APPLY.next_operation) })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const resetGone = await resetButton
      .waitFor({ state: 'detached', timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const valueAfterReset = await field.inputValue();

    // A save whose re-read fails (the next `list_settings` aborted, once)
    // still went through, so the field keeps the value just saved rather
    // than the stale list's. The wait for the Save control to leave its
    // busy state reads the field only after the write has settled.
    let readAborted = false;
    await context.route('**/api/v1/list_settings', (route) => {
      if (readAborted) return route.continue();
      readAborted = true;
      return route.abort('failed');
    });
    await field.fill('3h');
    const saveButton = visit.page.getByRole('button', { name: saveSettingLabel(key), exact: true });
    await saveButton.click();
    await alert.filter({ hasText: settingSavedLine(key, SETTING_APPLY.next_operation) }).waitFor({ timeout: BOOT_TIMEOUT_MS });
    const staleShown = await visit.page
      .getByText(LIST_REFRESH_FAILED, { exact: true })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    await visit.page
      .locator(`button[aria-label="${saveSettingLabel(key)}"]:not([aria-disabled])`)
      .waitFor({ timeout: BOOT_TIMEOUT_MS });
    const valueAfterStaleSave = await field.inputValue();
    // The reload reads the list for real, which brings the Reset control
    // back, so the key returns to its default for every later cell.
    await visit.page.reload();
    await settledAdminPage(visit.page, TITLES.serverSettings);
    await resetButton.click();
    const resetAgain = await alert
      .filter({ hasText: settingResetLine(key, SETTING_APPLY.next_operation) })
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const listed = (await listSettings(visit.page, endpoints)).find((e) => e.key === key);
    await report({
      id,
      fixture: refused,
      property:
        held === '3h' &&
        target === '_blank' &&
        rel.split(' ').includes('noopener') &&
        saved &&
        resetShown === 1 &&
        reset &&
        resetGone &&
        valueAfterReset === '2h' &&
        staleShown &&
        valueAfterStaleSave === '3h' &&
        resetAgain &&
        listed?.source === 'default',
      detail: `refused once ${refused}; the field held ${JSON.stringify(held)}; link target ${target} rel ${rel}; saved line shown ${saved}; reset control shown after the save ${resetShown}; reset line shown ${reset}; reset control gone ${resetGone}; field after the reset ${JSON.stringify(valueAfterReset)}; re-read aborted ${readAborted}, stale line shown ${staleShown}, field after that save ${JSON.stringify(valueAfterStaleSave)}, reset again ${resetAgain}; listed after the reset ${JSON.stringify(listed)}`
    });
  } finally {
    await context.close();
  }
}

/** One sign-out answer, and whether the header must leave for the login page on it. */
interface SignOutCase {
  id: string;
  mode: 'real' | 'abort' | { status: number; contentType: string; body: string };
  /** The line the header announces when it stays; `null` when it leaves. */
  stays: string | null;
}

const SIGN_OUT_CASES: SignOutCase[] = [
  { id: 'header/sign-out/network-failure', mode: 'abort', stays: NETWORK_FAILURE },
  { id: 'header/sign-out/cross-origin', mode: { status: 403, contentType: 'text/plain', body: 'Forbidden' }, stays: CROSS_ORIGIN_REFUSED },
  // The outcome alone is not enough: a non-2xx answer that names it
  // did not come from the handler that clears the cookie, so the
  // header reads it as the generic failure line, not the network line.
  {
    id: 'header/sign-out/not-ok',
    mode: { status: 500, contentType: 'application/json', body: JSON.stringify({ outcome: 'signed_out' }) },
    stays: AUTH_OUTCOMES.failed
  },
  // A 404 with no JSON body at all (a proxy's own error page, say): the
  // shared mapping in `post.ts` answers every non-JSON arrival with
  // `failed`, never `network_failure`, which is reserved for a request
  // that never reached the server.
  {
    id: 'header/sign-out/not-found',
    mode: { status: 404, contentType: 'text/html', body: '<html><body>Not Found</body></html>' },
    stays: AUTH_OUTCOMES.failed
  },
  // Last because the cases share one cookie, and the server refuses it
  // once it has signed out.
  { id: 'header/sign-out/signed-out', mode: 'real', stays: null }
];

/**
 * Sign-out from the members page: a real `signed_out` answer lands on
 * the login page's signed-out state, with the session cookie gone from
 * the browser; every other answer leaves the member on the members
 * page, the session cookie in place, with the reason announced
 * assertively.
 */
async function signOutRows(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  for (const c of SIGN_OUT_CASES) {
    const context = await browser.newContext();
    try {
      if (c.mode === 'abort') {
        await context.route('**/sign-out', (route) => route.abort('failed'));
      } else if (c.mode !== 'real') {
        const { status, contentType, body } = c.mode;
        await context.route('**/sign-out', (route) => route.fulfill({ status, contentType, body }));
      }
      const visit = await openMembers(context, endpoints, session);
      visit.expectsAuthErrorStatus = true;
      await openNameMenu(visit.page);
      await visit.page.getByRole('button', { name: SIGN_OUT_CONTROL, exact: true }).click();

      const sessionHeld = async () => (await context.cookies()).some((k) => k.name === SESSION_COOKIE_NAME);
      if (c.stays === null) {
        const landed = await visit.page
          .getByRole('heading', { level: 1, name: endpoints.siteName, exact: true })
          .waitFor({ timeout: BOOT_TIMEOUT_MS })
          .then(() => true)
          .catch(() => false);
        const text = landed ? ((await visit.page.locator('#outcome').textContent()) ?? '').trim() : '';
        const said = await announced(visit.page);
        const title = await visit.page.title();
        const wantTitle = pageTitle(TITLES.signedOut, endpoints.siteName);
        const path = new URL(visit.page.url()).pathname;
        const cookieGone = !(await sessionHeld());
        await report({
          id: c.id,
          fixture: landed,
          property:
            path.endsWith('/login') &&
            text === AUTH_OUTCOMES.signed_out &&
            said.text === AUTH_OUTCOMES.signed_out &&
            said.politeness === 'polite' &&
            title === wantTitle &&
            cookieGone,
          detail: `path ${path}; outcome text ${JSON.stringify(text)}; announced ${JSON.stringify(said.text)} as ${said.politeness}; title ${JSON.stringify(title)} (want ${JSON.stringify(wantTitle)}); session cookie gone ${cookieGone}`
        });
        continue;
      }
      const want = c.stays;
      const heard = await visit.page
        .waitForFunction((w) => document.getElementById('announce-assertive')?.textContent === w, want, { timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      const stillMembers = (await visit.page.getByRole('heading', { level: 1, name: TITLES.members, exact: true }).count()) === 1;
      const path = new URL(visit.page.url()).pathname;
      const kept = await sessionHeld();
      await report({
        id: c.id,
        fixture: true,
        property: heard && stillMembers && path.endsWith('/members') && kept,
        detail: `announced ${JSON.stringify(want)} assertively ${heard}; still on members ${stillMembers} (path ${path}); session cookie kept ${kept}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * A second sign-out click while the first request is in flight sends
 * nothing: two clicks in one task, then the held answer released,
 * reach the server's route once.
 */
async function signOutInFlightRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'header/sign-out/in-flight';
  const context = await browser.newContext();
  try {
    let calls = 0;
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await context.route('**/sign-out', async (route) => {
      calls += 1;
      await held;
      await route.fulfill({ status: 403, contentType: 'text/plain', body: 'Forbidden' });
    });
    const visit = await openMembers(context, endpoints, session);
    visit.expectsAuthErrorStatus = true;
    await visit.page.evaluate((name) => {
      const button = Array.from(document.querySelectorAll<HTMLButtonElement>('.site-header button')).find(
        (b) => (b.textContent ?? '').trim() === name
      );
      button?.click();
      button?.click();
    }, SIGN_OUT_CONTROL);
    const deadline = Date.now() + 2_000;
    while (calls === 0 && Date.now() < deadline) await new Promise((resolve) => setTimeout(resolve, 50));
    // A second request, had the guard let one through, is already on
    // its way by now: both clicks ran in one task.
    await new Promise((resolve) => setTimeout(resolve, 200));
    const firstArrived = calls >= 1;
    release();
    await visit.page
      .waitForFunction((w) => document.getElementById('announce-assertive')?.textContent === w, CROSS_ORIGIN_REFUSED, {
        timeout: BOOT_TIMEOUT_MS
      })
      .catch(() => undefined);
    await report({
      id,
      fixture: firstArrived,
      property: calls === 1,
      detail: `sign-out requests reaching the route ${calls} (want 1)`
    });
  } finally {
    await context.close();
  }
}

/** `fg` painted over `bg` at `fg`'s own alpha. */
function over(fg: RGBA, bg: RGBA): RGBA {
  const a = fg[3] / 255;
  const mix = (i: number) => Math.round(fg[i] * a + bg[i] * (1 - a));
  return [mix(0), mix(1), mix(2), 255];
}

/**
 * `header/sign-out-contrast/<palette>`: Sign out's text against what
 * paints behind it (its own fill over the name menu's panel) at rest,
 * hovered, and keyboard-focused, each at 4.5:1 or better, and a hover
 * state a reader can see (a menu item's tint).
 */
async function signOutContrastRows(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const host = new URL(endpoints.base).hostname;
  for (const palette of ['label', 'label-night'] as const) {
    const id = `header/sign-out-contrast/${palette}`;
    const context = await browser.newContext();
    try {
      await context.addCookies([{ name: THEME_COOKIE, value: palette, domain: host, path: '/', secure: true }]);
      const visit = await openMembers(context, endpoints, session);
      const button = visit.page.locator('.site-header button', { hasText: SIGN_OUT_CONTROL });
      const settle = () =>
        button.evaluate(async (el) => {
          await Promise.all(el.getAnimations().map((a) => a.finished.catch(() => undefined)));
        });
      const read = async () => {
        await settle();
        const got = await button.evaluate((el) => {
          const style = getComputedStyle(el);
          const panel = el.closest('#name-menu-panel');
          return {
            color: style.color,
            background: style.backgroundColor,
            panel: panel === null ? 'transparent' : getComputedStyle(panel).backgroundColor,
            focused: document.activeElement === el && el.matches(':focus-visible')
          };
        });
        const panel = await paintedColor(visit.page, got.panel);
        const behind = over(await paintedColor(visit.page, got.background), panel);
        const ratio = contrastRatio(over(await paintedColor(visit.page, got.color), behind), behind);
        return { ratio, fill: behind.slice(0, 3).join(' '), focused: got.focused };
      };

      await openNameMenu(visit.page);
      await button.waitFor({ timeout: BOOT_TIMEOUT_MS });
      await visit.page.mouse.move(-1, -1);
      const rest = await read();
      await button.hover();
      const hover = await read();
      await visit.page.mouse.move(-1, -1);
      let focusReached = false;
      for (let i = 0; i < 10 && !focusReached; i++) {
        await visit.page.keyboard.press('Tab');
        focusReached = await button.evaluate((el) => document.activeElement === el);
      }
      const focus = await read();

      const problems: string[] = [];
      for (const [state, m] of Object.entries({ rest, hover, focus })) {
        if (m.ratio < TEXT_FLOOR) problems.push(`${state}: ${m.ratio.toFixed(2)}:1 (want ${TEXT_FLOOR}:1 or better)`);
      }
      if (hover.fill === rest.fill) problems.push(`hover: no visible hover state (${hover.fill} behind the text at rest and hovered)`);
      await report({
        id,
        fixture: focusReached && focus.focused,
        property: problems.length === 0,
        detail: `rest ${rest.ratio.toFixed(2)}:1, hover ${hover.ratio.toFixed(2)}:1 on ${hover.fill}, focus ${focus.ratio.toFixed(2)}:1${problems.length > 0 ? `; ${problems.join('; ')}` : ''}`
      });
    } finally {
      await context.close();
    }
  }
}

/** The header's first row's pinned height (W3.4), DaisyUI's `h-16`. */
const HEADER_HEIGHT_PX = 64;

/** A place's height on a row of its own, the 44px target. */
const PLACE_HEIGHT_PX = 44;

const HEADER_PLACES = [MEMBER_STATE.nav_add, MEMBER_STATE.nav_albums, MEMBER_STATE.nav_playlists];
const HEADER_ONE_ROW = [['dubplate', ...HEADER_PLACES, 'theme-menu', 'name-menu']];
const HEADER_TWO_ROWS = [['dubplate', 'theme-menu', 'name-menu'], HEADER_PLACES];

/** Each width `header/structure` resizes to, and the controls each row must hold there, left to right. */
const HEADER_LAYOUTS: [number, string[][]][] = [
  [390, HEADER_TWO_ROWS],
  [768, HEADER_TWO_ROWS],
  [959, HEADER_TWO_ROWS],
  [960, HEADER_ONE_ROW],
  [1440, HEADER_ONE_ROW]
];

/** The header's controls grouped by the row each is centered on, left to right, and the bar's height. */
function headerLayout(page: Page): Promise<{ rows: string[][]; height: number }> {
  return page.evaluate(() => {
    const controls = [...document.querySelectorAll('.site-header :is(a, button):not([popover] *)')]
      .map((el) => ({ name: el.id || (el.textContent ?? '').trim(), box: el.getBoundingClientRect() }))
      .filter((c) => c.box.width > 0)
      .map((c) => ({ name: c.name, left: c.box.left, middle: Math.round(c.box.top + c.box.height / 2) }));
    const middles = [...new Set(controls.map((c) => c.middle))].sort((a, b) => a - b);
    return {
      rows: middles.map((m) => controls.filter((c) => c.middle === m).sort((a, b) => a.left - b.left).map((c) => c.name)),
      height: document.querySelector('.site-header')?.getBoundingClientRect().height ?? 0
    };
  });
}

/**
 * `header/structure`: the header renders while the member list is still
 * loading, and in both that state and the loaded one its first row is a
 * stock DaisyUI navbar at its pinned height, starting with the home link
 * and holding the name menu in a `nav` landmark. The list call is held
 * until the loading state has been measured, then let through to the
 * real server. Measured at 320px, the narrowest capture width. The
 * loaded page is then resized: the bar is one row at 960px and 1440px
 * and two at 390px, 768px, and 959px, with the three places in one
 * order, left to right, at each.
 */
async function headerStructureRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const id = 'header/structure';
  const context = await browser.newContext({ viewport: { width: 320, height: 900 } });
  try {
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await context.route('**/api/v1/list_members', async (route) => {
      await held;
      await route.continue();
    });
    await context.addCookies([session]);
    const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
    const measure = () =>
      visit.page.evaluate(() => {
        const header = document.querySelector('.site-header');
        const bar = header?.firstElementChild ?? null;
        const homeLink = header?.querySelector('.navbar-start a[href]') ?? null;
        return {
          header: header !== null,
          navbar: bar?.classList.contains('navbar') ?? false,
          start: header !== null && header.querySelector('.navbar-start') !== null,
          end: header !== null && header.querySelector('.navbar-end') !== null,
          homeAtStart: homeLink !== null && new URL((homeLink as HTMLAnchorElement).href).pathname.endsWith('/upload'),
          menuInNav: header !== null && header.querySelector('nav #name-menu') !== null,
          height: header?.querySelector('.navbar-start')?.getBoundingClientRect().height ?? 0,
          whole: header?.getBoundingClientRect().height ?? 0,
          busy: document.querySelector('main')?.getAttribute('aria-busy') === 'true'
        };
      });
    const headerShown = await visit.page
      .locator('.site-header')
      .waitFor({ timeout: BOOT_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const loading = await measure();
    release();
    await settledAdminPage(visit.page, TITLES.members);
    const loaded = await measure();

    const shown: string[] = [];
    const wrong: string[] = [];
    for (const [width, want] of HEADER_LAYOUTS) {
      await visit.page.setViewportSize({ width, height: 900 });
      await afterFrames(visit.page);
      const got = await headerLayout(visit.page);
      shown.push(`${width}px ${got.rows.length}`);
      if (JSON.stringify(got.rows) !== JSON.stringify(want)) wrong.push(`${width}px: rows ${JSON.stringify(got.rows)} (want ${JSON.stringify(want)})`);
      const height = want.length === 1 ? HEADER_HEIGHT_PX : HEADER_HEIGHT_PX + PLACE_HEIGHT_PX;
      if (Math.abs(got.height - height) >= 0.5) wrong.push(`${width}px: the bar is ${got.height}px tall (want ${height}px)`);
    }

    const shapeOK = (m: typeof loading) =>
      m.header && m.navbar && m.start && m.end && m.homeAtStart && m.menuInNav && Math.abs(m.height - HEADER_HEIGHT_PX) < 0.5;
    await report({
      id,
      fixture: loading.busy && !loaded.busy,
      property: headerShown && shapeOK(loading) && shapeOK(loaded) && loading.whole === loaded.whole && wrong.length === 0,
      detail: `loading ${JSON.stringify(loading)}; loaded ${JSON.stringify(loaded)} (want a navbar, start and end, the home link at its start, the name menu in nav, a first row of ${HEADER_HEIGHT_PX}px, and one whole height while loading and after); rows ${shown.join(', ')}${wrong.length > 0 ? `; ${wrong.join('; ')}` : ''}`
    });
  } finally {
    await context.close();
  }
}

/** Opens Your albums signed in, in one palette, and waits for the header to mark its place. */
async function openAlbums(context: BrowserContext, endpoints: Endpoints, session: Cookie, palette: string): Promise<Page> {
  const host = new URL(endpoints.base).hostname;
  await context.addCookies([session, { name: THEME_COOKIE, value: palette, domain: host, path: '/', secure: true }]);
  const { visit } = await open(context, new URL('albums', endpoints.base).href, 'load');
  await visit.page.locator('.place-bar [aria-current="page"]').waitFor({ timeout: BOOT_TIMEOUT_MS });
  return visit.page;
}

/** Paints the root's custom property `name`, so a token compares with a computed color. */
async function rootColor(page: Page, name: string): Promise<RGBA> {
  return paintedColor(page, await page.evaluate((n) => getComputedStyle(document.documentElement).getPropertyValue(n), name));
}

/** What a place in the header paints, read once its transitions have ended. */
function placeLook(place: Locator) {
  return place.evaluate(async (el) => {
    await Promise.allSettled(el.getAnimations().map((a) => a.finished));
    const style = getComputedStyle(el);
    const after = getComputedStyle(el, '::after');
    const box = el.getBoundingClientRect();
    return {
      current: el.getAttribute('aria-current'),
      ink: style.color,
      fill: style.backgroundColor,
      weight: style.fontWeight,
      underline: style.textDecorationLine === 'underline',
      marked: after.content !== 'none',
      ground: after.backgroundColor,
      line: `${after.borderBottomWidth} ${after.borderBottomStyle}`,
      lineColor: after.borderBottomColor,
      covers: Math.abs(parseFloat(after.width) - box.width) < 1 && Math.abs(parseFloat(after.height) - box.height) < 1,
      outline: `${after.outlineWidth} ${after.outlineStyle}`
    };
  });
}

/**
 * `header/places/<palette>`: on Your albums, at 390px and 1440px, the
 * current place alone carries `aria-current`, a black ground over its
 * whole box, a 5px line in the primary along its foot, and bold weight.
 * The others are 78 percent ink on the bar at 4.5:1 or better, and one
 * underlines and tints under the pointer. Forced colors put an outline
 * on the current place. The name takes the same mark on a page its menu
 * holds, which `site-header/admin-page-1280` checks.
 */
async function headerPlacesRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  for (const palette of ['label', 'label-night'] as const) {
    const id = `header/places/${palette}`;
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    try {
      const page = await openAlbums(context, endpoints, session, palette);
      const paint = async (css: string) => paintedColor(page, css);
      const bar = await rootColor(page, '--color-neutral');
      const full = await rootColor(page, '--color-neutral-content');
      const primary = await rootColor(page, '--color-primary');
      const wrong: string[] = [];
      const shown: string[] = [];
      const current = page.locator('.place-bar .nav-place[aria-current]');
      const others = page.locator('.place-bar .nav-place:not([aria-current])');

      for (const width of [390, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        await page.mouse.move(width / 2, 890);
        await afterFrames(page);
        if ((await current.allTextContents()).join() !== 'Your albums') wrong.push(`${width}px: current ${(await current.allTextContents()).join()} (want Your albums)`);
        const got = await placeLook(current);
        const ground = await paint(got.ground);
        const line = await paint(got.lineColor);
        const ink = await paint(got.ink);
        if (got.current !== 'page') wrong.push(`${width}px: aria-current ${got.current} (want page)`);
        if (!got.marked || !sameRGBA(ground, [0, 0, 0, 255]) || !got.covers) wrong.push(`${width}px: ground ${ground.join(' ')}, over the whole place ${got.covers} (want black over all of it)`);
        if (got.line !== '5px solid' || !sameRGBA(line, primary)) wrong.push(`${width}px: line ${got.line} ${line.join(' ')} (want 5px solid ${primary.join(' ')})`);
        if (got.weight !== '700') wrong.push(`${width}px: weight ${got.weight} (want 700)`);
        const onBlack = contrastRatio(ink, ground);
        const lineOnBlack = contrastRatio(line, ground);
        const lineOnBar = contrastRatio(line, bar);
        if (onBlack < TEXT_FLOOR || lineOnBlack < 3 || lineOnBar < 3) wrong.push(`${width}px: text ${onBlack.toFixed(2)}:1, line ${lineOnBlack.toFixed(2)}:1 on black and ${lineOnBar.toFixed(2)}:1 on the bar`);
        const rest: string[] = [];
        for (const other of await others.all()) {
          const o = await placeLook(other);
          const muted = await paint(o.ink);
          const ratio = contrastRatio(over(muted, bar), bar);
          rest.push(`${ratio.toFixed(2)}:1`);
          const mutedInk = Math.abs(muted[3] - 0.78 * 255) <= 1 && muted.slice(0, 3).every((v, i) => Math.abs(v - full[i]) <= 2);
          if (o.marked || o.weight !== '600' || o.underline || !mutedInk || ratio < TEXT_FLOOR) wrong.push(`${width}px: another place ${JSON.stringify(o)} at ${ratio.toFixed(2)}:1`);
        }
        if (rest.length !== 2) wrong.push(`${width}px: ${rest.length} other places (want 2)`);
        shown.push(`${width}px: text ${onBlack.toFixed(2)}:1, line ${lineOnBlack.toFixed(2)}:1 on black, ${lineOnBar.toFixed(2)}:1 on the bar, others ${rest.join(' and ')}`);
      }

      const pointed = others.first();
      await pointed.hover();
      const hover = await placeLook(pointed);
      const tint = over(await paint(hover.fill), bar);
      const onTint = contrastRatio(over(await paint(hover.ink), tint), tint);
      shown.push(`hover ${onTint.toFixed(2)}:1 on ${tint.slice(0, 3).join(' ')}`);
      if (!hover.underline || sameRGBA(tint, bar) || onTint < TEXT_FLOOR) wrong.push(`hover: underlined ${hover.underline}, ${onTint.toFixed(2)}:1 on ${tint.join(' ')} over ${bar.join(' ')}`);

      await page.emulateMedia({ forcedColors: 'active' });
      if (await page.evaluate(() => matchMedia('(forced-colors: active)').matches)) {
        const forced = [(await placeLook(current)).outline, (await placeLook(others.last())).marked];
        shown.push(`forced colors: outline ${forced[0]}`);
        if (forced[0] !== '2px solid' || forced[1] !== false) wrong.push(`forced colors: outline ${forced[0]} (want 2px solid), another place marked ${forced[1]}`);
      } else if (browser.browserType().name() === 'webkit') {
        shown.push('forced colors: not in this engine');
      } else {
        wrong.push('forced colors never matched');
      }
      await report({ id, fixture: true, property: wrong.length === 0, detail: [...wrong, ...shown].join('; ') });
    } finally {
      await context.close();
    }
  }
}

/**
 * `header/focus/<palette>`: focused from the keyboard at 390px and
 * 1440px, each of the bar's six controls draws a solid 2px outline in
 * the bar's ink, at 3:1 or better on what it stands on, with no
 * `box-shadow` behind it. A menu's items keep the page's ring.
 */
async function headerFocusRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  for (const palette of ['label', 'label-night'] as const) {
    const id = `header/focus/${palette}`;
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    try {
      const page = await openAlbums(context, endpoints, session, palette);
      const bar = await rootColor(page, '--color-neutral');
      const want = await rootColor(page, '--color-neutral-content');
      const pageRing = await rootColor(page, '--ink-primary');
      const ring = (control: Locator) =>
        control.evaluate(async (el) => {
          await Promise.allSettled(el.getAnimations().map((a) => a.finished));
          const s = getComputedStyle(el);
          return {
            name: el.id || (el.textContent ?? '').trim(),
            visible: el.matches(':focus-visible'),
            outline: `${s.outlineWidth} ${s.outlineStyle}`,
            color: s.outlineColor,
            shadow: s.boxShadow,
            ground: el.hasAttribute('aria-current') ? getComputedStyle(el, '::after').backgroundColor : null
          };
        });
      const wrong: string[] = [];
      const shown: string[] = [];
      let reached = true;
      for (const width of [390, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        await afterFrames(page);
        // Firefox rings a scripted focus only after Tab.
        await page.keyboard.press('Tab');
        const controls = await page.locator('.site-header :is(a, button):visible').all();
        if (controls.length !== 6) wrong.push(`${width}px: ${controls.length} controls (want 6)`);
        const ratios: string[] = [];
        for (const control of controls) {
          await control.focus();
          const got = await ring(control);
          reached &&= got.visible;
          const color = await paintedColor(page, got.color);
          const ratio = contrastRatio(color, got.ground === null ? bar : await paintedColor(page, got.ground));
          ratios.push(`${got.name} ${ratio.toFixed(2)}:1`);
          if (got.outline !== '2px solid' || !sameRGBA(color, want) || ratio < 3) wrong.push(`${width}px: ${got.name}: ring ${got.outline} ${color.join(' ')} at ${ratio.toFixed(2)}:1`);
          if (got.shadow !== 'none') wrong.push(`${width}px: ${got.name}: box-shadow ${got.shadow} (want none)`);
        }
        shown.push(`${width}px: ${ratios.join(', ')}`);
      }
      await page.locator('#name-menu').focus();
      await page.keyboard.press('Enter');
      const item = page.locator('#name-menu-panel :focus-visible');
      await item.waitFor({ timeout: BOOT_TIMEOUT_MS });
      const inside = await ring(item);
      if (!sameRGBA(await paintedColor(page, inside.color), pageRing)) wrong.push(`in the menu: ${inside.name}: ring ${inside.color} (want the page's)`);
      await report({ id, fixture: reached, property: wrong.length === 0, detail: [...wrong, ...shown].join('; ') });
    } finally {
      await context.close();
    }
  }
}

/** One choice in the theme menu, and the start it is made from, which shows the other theme. */
interface ThemeCase {
  id: string;
  choice: string;
  writes: 'label' | 'label-night' | 'system';
  /** What the page starts on: the cookie, or none, and the device's preference. */
  cookie: 'label-night' | null;
  scheme: 'light' | 'dark';
  wantInitial: string;
}

const THEME_CASES: ThemeCase[] = [
  { id: 'header/theme/light', choice: 'Light', writes: 'label', cookie: null, scheme: 'dark', wantInitial: 'Match device' },
  { id: 'header/theme/dark', choice: 'Dark', writes: 'label-night', cookie: null, scheme: 'light', wantInitial: 'Match device' },
  { id: 'header/theme/device', choice: 'Match device', writes: 'system', cookie: 'label-night', scheme: 'light', wantInitial: 'Dark' }
];

/** Opens the header's theme menu and picks an item by its words. */
async function chooseTheme(page: Page, choice: string): Promise<void> {
  await page.getByRole('button', { name: 'Theme', exact: true }).click();
  await page.getByRole('menuitemradio', { name: choice, exact: true }).click();
}

/** The theme menu's checked items, read a frame after the last change with the panel closed, and the page's stamp, painted bar color, and button icon. */
async function themeState(page: Page): Promise<{ checked: string[]; stamp: string; neutral: string; icon: string }> {
  await afterFrames(page);
  return page.evaluate(() => ({
    checked: [...document.querySelectorAll('#theme-menu-panel [aria-checked="true"]')].map((el) => (el.textContent ?? '').trim()),
    stamp: document.documentElement.dataset.theme ?? '(none)',
    neutral: getComputedStyle(document.documentElement).getPropertyValue('--color-neutral').trim(),
    icon: document.querySelector('#theme-menu svg')?.innerHTML ?? '(none)'
  }));
}

/** How Phosphor's bold sun and moon paths begin. */
const SUN_PATH = 'M116,36V20';
const MOON_PATH = 'M236.37,139.4';

/**
 * The theme menu, one row for each choice in {@link THEME_CASES}: the
 * cookie it writes, the stamp, and that a reload serves that stamp from
 * the server with the same item checked. The metas are read for the two
 * pinned themes; `head/theme-color/device-after-dark` reads the
 * device's. After the reload the button shows a sun on a light page and a
 * moon on a dark one, and Match device follows the device both ways.
 */
async function themeMenuRows(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const host = new URL(endpoints.base).hostname;
  for (const c of THEME_CASES) {
    const context = await browser.newContext({ colorScheme: c.scheme });
    try {
      const cookies: CookieSeed[] = [session];
      if (c.cookie !== null) cookies.push({ name: THEME_COOKIE, value: c.cookie, domain: host, path: '/', secure: true });
      await context.addCookies(cookies);
      const { visit } = await open(context, new URL('members', endpoints.base).href, 'load');
      const { page } = visit;
      await settledAdminPage(page, TITLES.members);
      const initial = await themeState(page);
      await chooseTheme(page, c.choice);

      const wantStamp = `dubplate-${c.writes}`;
      const chosen = await themeState(page);
      const themeCookies = (await context.cookies()).filter((k) => k.name === THEME_COOKIE);
      const wantExpiry = Date.now() / 1000 + 365 * 24 * 3600;
      const cookieOK =
        themeCookies.length === 1 &&
        themeCookies[0].value === c.writes &&
        themeCookies[0].secure &&
        Math.abs(themeCookies[0].expires - wantExpiry) < 3600;
      const metas = await themeColorMetas(page);
      const pinned = c.writes === 'label' ? 'light' : 'dark';
      const wantColor = THEME_COLOR[pinned];
      const metaOK = c.writes === 'system' || (metas.length === 1 && metas[0].media === null && metas[0].content === wantColor);

      const reloadResponse = await page.reload({ waitUntil: 'load' });
      const served = reloadResponse === null ? '(no answer)' : stampOf(await reloadResponse.text());
      await settledAdminPage(page, TITLES.members);
      const reloaded = await themeState(page);
      const agrees = (state: { checked: string[]; stamp: string }) =>
        state.stamp === wantStamp && state.checked.length === 1 && state.checked[0] === c.choice;

      await page.emulateMedia({ colorScheme: 'dark' });
      const underDark = await themeState(page);
      await page.emulateMedia({ colorScheme: 'light' });
      const underLight = await themeState(page);
      const shows = (state: { neutral: string; icon: string }, theme: 'light' | 'dark') =>
        state.neutral === THEME_COLOR[theme] && state.icon.includes(theme === 'dark' ? MOON_PATH : SUN_PATH);
      const followed = shows(underDark, 'dark') && shows(underLight, 'light');
      const held = shows(underDark, pinned) && shows(underLight, pinned);

      await report({
        id: c.id,
        fixture: initial.checked.length === 1 && initial.checked[0] === c.wantInitial,
        property: agrees(chosen) && cookieOK && metaOK && served === wantStamp && agrees(reloaded) && (c.writes === 'system' ? followed : held),
        detail: `first checked ${JSON.stringify(initial.checked)} (want ${c.wantInitial}); after ${c.choice} ${chosen.stamp}, checked ${JSON.stringify(chosen.checked)}; theme cookies ${JSON.stringify(themeCookies)} (want ${c.writes}); metas ${JSON.stringify(metas)}; reload served ${served}, checked ${JSON.stringify(reloaded.checked)}; device dark then light paints ${underDark.neutral} then ${underLight.neutral}, icons ${underDark.icon.slice(0, 24)} then ${underLight.icon.slice(0, 24)}`
      });
    } finally {
      await context.close();
    }
  }
}

/**
 * The `theme-color` metas a member's choices leave: one after Dark, then
 * after Match device the pair the server sent on the first visit. The
 * last step stands in for `DUBPLATE_BRANDING` with a neutral on the root
 * element, where the server sends one meta for both schemes.
 */
async function deviceAfterDarkRow(browser: Browser, endpoints: Endpoints, session: Cookie): Promise<void> {
  const context = await browser.newContext({ colorScheme: 'light' });
  try {
    await context.addCookies([session]);
    const { visit, body } = await open(context, new URL('members', endpoints.base).href, 'load');
    const { page } = visit;
    await settledAdminPage(page, TITLES.members);
    const first = await themeColorMetas(page);
    await chooseTheme(page, 'Dark');
    const dark = await themeColorMetas(page);
    await chooseTheme(page, 'Match device');
    const device = await themeColorMetas(page);
    await page.evaluate(() => document.documentElement.style.setProperty('--color-neutral', '#123456'));
    await chooseTheme(page, 'Match device');
    const branded = await themeColorMetas(page);
    await report({
      id: 'head/theme-color/device-after-dark',
      fixture: stampOf(body) === 'dubplate-system' && first.length === 2 && first.every((m) => m.media !== null),
      property:
        dark.length === 1 && dark[0].media === null && dark[0].content === THEME_COLOR.dark &&
        JSON.stringify(device) === JSON.stringify(first) &&
        branded.length === 1 && branded[0].media === null && branded[0].content === '#123456',
      detail: `first visit ${JSON.stringify(first)}; after Dark ${JSON.stringify(dark)}; after Match device ${JSON.stringify(device)}; with a branding neutral ${JSON.stringify(branded)}`
    });
  } finally {
    await context.close();
  }
}

/**
 * The capture matrix's own five CSS-pixel widths (W4.1) and two
 * emulated color-scheme preferences: every capture state is rendered
 * at all ten combinations.
 */
const CAPTURE_WIDTHS = [320, 390, 768, 1440, 2560] as const;
const CAPTURE_SCHEMES = ['light', 'dark'] as const;
type CaptureScheme = (typeof CAPTURE_SCHEMES)[number];

/** The two widths kept as their own full-resolution PNG files. */
const CAPTURE_NATIVE_WIDTHS = new Set<number>([390, 1440]);

/** A tall-enough viewport that a full-page screenshot need not grow it further for any state this matrix renders. */
const CAPTURE_HEIGHT = 900;

/** Where every capture and contact sheet lands, relative to `web/` (`.gitignore`'s own entry). */
const CAPTURE_DIR = 'rendered-captures';

/** The square-test floor and advisory sizes (Ruling 8, W4.10). */
const TOUCH_FLOOR_PX = 24;
const TOUCH_ADVISORY_PX = 44;

/** The height every visible button must reach at the two narrow widths: a plain `.btn` is 45px, `.btn-sm` 36px. */
const BUTTON_MIN_HEIGHT_PX = 44;

/** Every element a touch-target row measures: the same activation shapes {@link TABBABLE_SELECTOR} enumerates, minus the catch-all `[tabindex]`, which also matches non-interactive landmarks. */
const ACTIVATION_SELECTOR =
  'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])';

/**
 * SC 2.5.8's named suppressions this harness recognizes. "Inline" is
 * not a fixed selector: SC 2.5.8 exempts a target "in a sentence", so
 * {@link touchTargetReport} excepts an `<a>` only when it is
 * `display: inline` and its nearest non-inline ancestor also holds
 * text of its own, outside every control (the login page's "the
 * sign-in page" link inside the refused-outcome sentence, among
 * others). An inline link standing alone in its block is an isolated
 * tap target and meets the floor like any other control. This list is
 * the exceptions with no general rule: today only the skip link, named
 * explicitly since its own reason (an off-screen control shown only on
 * focus) differs from a visible text link's.
 */
const TOUCH_EXCEPTIONS: { selector: string; exception: string; reason: string }[] = [
  { selector: 'a[href="#main"]', exception: 'Inline', reason: 'the skip link sits inline in a line of text' }
];

interface TouchViolation {
  label: string;
  width: number;
  height: number;
}

interface TouchReport {
  count: number;
  failures: TouchViolation[];
  advisories: TouchViolation[];
  excepted: { label: string; exception: string }[];
}

/**
 * The touch-target floor (W4.10 at Ruling 8's tiers): every activation
 * region's shorter side, against {@link TOUCH_FLOOR_PX} (a failure) and
 * {@link TOUCH_ADVISORY_PX} (an advisory only), skipping
 * {@link TOUCH_EXCEPTIONS}' named suppressions.
 */
async function touchTargetReport(page: Page): Promise<TouchReport> {
  return page.evaluate(
    ({ selector, floor, advisory, exceptions, wrapperSelector, controlSelector }) => {
      const failures: TouchViolation[] = [];
      const advisories: TouchViolation[] = [];
      const excepted: { label: string; exception: string }[] = [];
      let count = 0;
      for (const el of Array.from(document.querySelectorAll<HTMLElement>(selector))) {
        const style = getComputedStyle(el);
        if (style.display === 'none' || style.visibility === 'hidden') continue;
        // DaisyUI draws a wrapped control on its wrapper, not the bare input inside it,
        // the same substitution `RING_WRAPPER_SELECTOR` makes for the
        // focus ring: the wrapper is the activation region a pointer
        // actually taps.
        const wrapper = el.closest<HTMLElement>(wrapperSelector);
        const target = wrapper ?? el;
        const rect = target.getBoundingClientRect();
        if (rect.width <= 0 || rect.height <= 0) continue;
        count += 1;
        const label = target.id || el.id || `${el.tagName.toLowerCase()}:${(el.textContent ?? '').trim().slice(0, 24)}`;
        const match = exceptions.find((e) => el.matches(e.selector));
        if (match) {
          excepted.push({ label, exception: match.exception });
          continue;
        }
        if (el.tagName === 'A' && style.display === 'inline') {
          let block = el.parentElement;
          while (block !== null && getComputedStyle(block).display === 'inline') block = block.parentElement;
          let sentence = false;
          if (block !== null) {
            const walker = document.createTreeWalker(block, NodeFilter.SHOW_TEXT);
            for (let node = walker.nextNode(); node !== null && !sentence; node = walker.nextNode()) {
              const owner = node.parentElement;
              sentence = (node.textContent ?? '').trim() !== '' && owner !== null && owner.closest(controlSelector) === null;
            }
          }
          if (sentence) {
            excepted.push({ label, exception: 'Inline' });
            continue;
          }
        }
        const side = Math.min(rect.width, rect.height);
        if (side < floor) failures.push({ label, width: rect.width, height: rect.height });
        else if (side < advisory) advisories.push({ label, width: rect.width, height: rect.height });
      }
      return { count, failures, advisories, excepted };
    },
    {
      selector: ACTIVATION_SELECTOR,
      floor: TOUCH_FLOOR_PX,
      advisory: TOUCH_ADVISORY_PX,
      exceptions: TOUCH_EXCEPTIONS,
      wrapperSelector: RING_WRAPPER_SELECTOR,
      controlSelector: `${ACTIVATION_SELECTOR}, label`
    }
  );
}

/**
 * Every visible `button` and `.btn`, measured against
 * {@link BUTTON_MIN_HEIGHT_PX}; the visibility test is
 * {@link touchTargetReport}'s, so a closed modal's buttons are skipped.
 */
async function buttonHeightFailures(page: Page): Promise<TouchViolation[]> {
  return page.evaluate((min) => {
    const failures: { label: string; width: number; height: number }[] = [];
    for (const el of Array.from(document.querySelectorAll<HTMLElement>('button, .btn'))) {
      const style = getComputedStyle(el);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      const rect = el.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) continue;
      if (rect.height < min) {
        const label = el.id || `${el.tagName.toLowerCase()}:${(el.textContent ?? '').trim().slice(0, 24)}`;
        failures.push({ label, width: rect.width, height: rect.height });
      }
    }
    return failures;
  }, BUTTON_MIN_HEIGHT_PX);
}

/**
 * The viewport-overflow floor (W12.4): the document's own scrolling
 * element must not scroll horizontally. `null` when it does not.
 */
async function overflowReport(page: Page): Promise<{ scrollWidth: number; clientWidth: number } | null> {
  const { scrollWidth, clientWidth } = await page.evaluate(() => {
    const el = document.scrollingElement as Element;
    return { scrollWidth: el.scrollWidth, clientWidth: el.clientWidth };
  });
  return scrollWidth > clientWidth ? { scrollWidth, clientWidth } : null;
}

/**
 * The secondary-control guard: every `.btn-outline`, `.btn-dash`, or status-modified
 * `.btn-ghost` on the page, named by tag and class. The outlined error button is
 * the one exception: it is the visual identity spec's destructive confirm.
 */
async function secondaryControlViolations(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const bad: string[] = [];
    for (const el of Array.from(document.querySelectorAll('.btn'))) {
      const c = el.className;
      const forbidden =
        (/\bbtn-outline\b/.test(c) && !/\bbtn-error\b/.test(c)) ||
        /\bbtn-dash\b/.test(c) ||
        (/\bbtn-ghost\b/.test(c) && /\bbtn-(primary|secondary|accent|neutral|info|success|warning|error)\b/.test(c));
      if (forbidden) bad.push(`${el.tagName.toLowerCase()}.${c}`);
    }
    return bad;
  });
}

/** Mints one fresh, single-use link from the capture matrix's own mint endpoint, carrying the submission id `opens` if given. */
async function mintCaptureLink(endpoints: Endpoints, kind: 'admin' | 'member', opens?: string): Promise<string> {
  const response = await fetch(endpoints.captureMintURL, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind, open: opens })
  });
  if (!response.ok) throw new Refusal(`the capture mint endpoint answered ${response.status}`);
  const body = (await response.json()) as { url: string };
  return body.url;
}

/**
 * One capture state's roster address. Each scheme's arrangement writes
 * the same one, so both render the same list: the roster is reset to
 * its baseline before each arrangement ({@link resetCaptureRoster}), so
 * no arrangement meets another's write.
 */
function captureAddress(kind: string): string {
  return `capture-${kind}@example.test`;
}

/** One capture state's username, shared by its arrangements as {@link captureAddress} is. */
function captureUsername(kind: string): string {
  return `capture-${kind}`;
}

/**
 * Writes the fixture roster back to the capture matrix's baseline and
 * returns the baseline's member count, which each members state's
 * rendered list is checked against.
 */
async function resetCaptureRoster(endpoints: Endpoints): Promise<number> {
  const response = await fetch(endpoints.captureRosterResetURL, { method: 'POST' });
  if (!response.ok) throw new Refusal(`the capture roster reset endpoint answered ${response.status}`);
  const body = (await response.json()) as { members: number };
  return body.members;
}

/**
 * Waits until the roster list shows exactly `want` rows, bounded by
 * {@link BOOT_TIMEOUT_MS}, and returns the count it last read: a list
 * still loading after an add, or one another arrangement's write had grown,
 * reads as a count other than `want`.
 */
async function rosterRowsSettle(page: Page, want: number): Promise<number> {
  const rows = page.locator('#member-list > li');
  try {
    await page.waitForFunction((n) => document.querySelectorAll('#member-list > li').length === n, want, { timeout: BOOT_TIMEOUT_MS });
  } catch {
    // The count below reports what the list held instead.
  }
  return rows.count();
}

/**
 * One capture arrangement's result: the booted page each width
 * screenshots, whether its fixture state stood up, and why. An
 * arrangement that performs a request-link, consume-link, or roster
 * POST that can answer outside 2xx sets `visit.expectsAuthErrorStatus`
 * on its own [Visit] directly, the same way every other row does.
 */
interface CaptureArrangement {
  page: Page;
  ok: boolean;
  detail: string;
}

/**
 * One of the capture matrix's twenty-two page states: an ID matching
 * `renderedCaptureStates` (`rendered_test.go`), and how to reach it in a
 * fresh, schemed context, once for all five widths. `rosterBaseline` is the member count
 * the roster was just reset to.
 */
interface CaptureState {
  id: string;
  arrange(context: BrowserContext, endpoints: Endpoints, rosterBaseline: number): Promise<CaptureArrangement>;
  /**
   * True for a state whose arrangement is not the hydrated app at all
   * (`error/not-found`'s served not-found document, which carries no
   * control but one inline link): the secondary-control guard, the
   * overflow floor, and the touch-target floor, including its
   * nonzero-count assertion, do not apply to a response with no
   * application UI.
   */
  skipUIFloors?: boolean;
  /** True for a state whose page has no HTML head, so Chromium probes `/favicon.ico` (see {@link report}). */
  faviconProbeExpected?: boolean;
}

/**
 * One capture arrangement that fills the login address field, submits, and
 * waits for `#outcome` to read `want`: the shape shared by every
 * login-page outcome state below except `sent` (its own moment
 * `<section>` needs `#outcome h2`, not `#outcome` itself). Always sets
 * `expectsAuthErrorStatus`, since every one of these either hits the
 * real server's non-2xx answer or is fulfilled to look like one.
 */
async function loginAddressOutcomeArrange(
  context: BrowserContext,
  endpoints: Endpoints,
  address: string,
  want: string,
  label: string
): Promise<CaptureArrangement> {
  const visit = await openBooted(context, endpoints.base, PAGES[0]);
  visit.expectsAuthErrorStatus = true;
  const requestState = watchLinkRequest(visit.page);
  await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(address);
  await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();
  const outcomeEl = visit.page.locator('#outcome');
  let text = '';
  let ok = true;
  try {
    await outcomeEl.first().waitFor({ timeout: BOOT_TIMEOUT_MS });
    text = ((await outcomeEl.textContent()) ?? '').trim();
  } catch {
    ok = false;
  }
  ok = ok && text === want;
  const detail = `${label} text ${JSON.stringify(text)} (want ${JSON.stringify(want)})`;
  return { page: visit.page, ok, detail: ok ? detail : `${detail}; ${await loginFormState(visit, requestState)}` };
}

/**
 * Follows `page`'s `request-link` requests from now on. The function it
 * returns says how far the newest one has got, without waiting for it.
 */
function watchLinkRequest(page: Page): () => string {
  let state = 'never sent';
  const isLinkRequest = (request: PlaywrightRequest): boolean => new URL(request.url()).pathname.endsWith('/request-link');
  page.on('request', (request) => {
    if (isLinkRequest(request)) state = 'sent, not answered';
  });
  page.on('requestfailed', (request) => {
    if (isLinkRequest(request)) state = `failed with ${request.failure()?.errorText ?? 'no reason given'}`;
  });
  page.on('response', async (response) => {
    if (!isLinkRequest(response.request())) return;
    state = `answered ${response.status()}, body not read`;
    const body = await response.text().catch((err: unknown) => `unreadable: ${message(err)}`);
    state = `answered ${response.status()} ${JSON.stringify(body)}`;
  });
  return () => state;
}

/** What a login page that never showed its outcome was doing instead, for the failing row's detail. */
async function loginFormState(visit: Visit, requestState: () => string): Promise<string> {
  const read = (value: Promise<string | null>): Promise<string> =>
    value.then((text) => JSON.stringify(text), (err: unknown) => `unreadable: ${message(err)}`);
  const timeout = 1_000;
  const busy = await read(visit.page.locator('form button[type="submit"]').getAttribute('aria-disabled', { timeout }));
  const text = await read(visit.page.locator('body').innerText({ timeout }));
  return `request-link ${requestState()}; button aria-disabled ${busy}; page text ${text}; console errors ${JSON.stringify(visit.consoleErrors)}`;
}

const CAPTURE_STATES: CaptureState[] = [
  {
    id: 'login/empty',
    async arrange(context, endpoints) {
      const visit = await openBooted(context, endpoints.base, PAGES[0]);
      const value = await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).inputValue();
      return { page: visit.page, ok: value === '', detail: `address field value ${JSON.stringify(value)}` };
    }
  },
  {
    id: 'login/sent',
    async arrange(context, endpoints) {
      await context.route('**/request-link', (route) =>
        route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ outcome: 'sent' }) })
      );
      const visit = await openBooted(context, endpoints.base, PAGES[0]);
      await visit.page.getByLabel(EMAIL_ADDRESS_LABEL, { exact: true }).fill(ADMIN_ADDRESS);
      await visit.page.getByRole('button', { name: TITLES.login, exact: true }).click();
      // S1: the moment's `h2` carries only the short slab title now; the
      // full sentence sits in the paragraph beside it.
      const heading = visit.page.locator('#outcome h2');
      let text = '';
      let ok = true;
      try {
        await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
        text = ((await heading.textContent()) ?? '').trim();
      } catch {
        ok = false;
      }
      return { page: visit.page, ok: ok && text === TITLES.loginSent, detail: `sent moment heading ${JSON.stringify(text)}` };
    }
  },
  {
    id: 'login/unknown-with-admin',
    async arrange(context, endpoints) {
      const want = unknownAddressLine({ displayName: endpoints.adminDisplayName, address: ADMIN_ADDRESS });
      return loginAddressOutcomeArrange(context, endpoints, UNKNOWN_ADDRESS, want, 'unknown-address');
    }
  },
  {
    id: 'login/failed',
    async arrange(context, endpoints) {
      return loginAddressOutcomeArrange(context, endpoints, MEMBER_ADDRESS, AUTH_OUTCOMES.failed, 'failed');
    }
  },
  {
    id: 'login/rate-limited',
    async arrange(context, endpoints) {
      await context.route('**/request-link', (route) =>
        route.fulfill({ status: 429, contentType: 'application/json', body: JSON.stringify({ outcome: 'rate_limited' }) })
      );
      return loginAddressOutcomeArrange(context, endpoints, ADMIN_ADDRESS, AUTH_OUTCOMES.rate_limited, 'rate-limited');
    }
  },
  {
    id: 'login/malformed',
    async arrange(context, endpoints) {
      await context.route('**/request-link', (route) =>
        route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ outcome: 'malformed' }) })
      );
      return loginAddressOutcomeArrange(context, endpoints, ADMIN_ADDRESS, AUTH_OUTCOMES.malformed, 'malformed');
    }
  },
  {
    id: 'login/network-failure',
    async arrange(context, endpoints) {
      await context.route('**/request-link', (route) => route.abort('failed'));
      const arranged = await loginAddressOutcomeArrange(context, endpoints, ADMIN_ADDRESS, NETWORK_FAILURE, 'network-failure');
      if (!arranged.ok) return arranged;
      const cls = (await arranged.page.locator('#outcome').getAttribute('class')) ?? '';
      const warning = cls.split(/\s+/).includes('alert-warning');
      return { ...arranged, ok: warning, detail: `${arranged.detail}; #outcome class ${JSON.stringify(cls)} (want alert-warning)` };
    }
  },
  {
    id: 'interstitial/ready',
    async arrange(context, endpoints) {
      const { visit } = await open(context, endpoints.captureInterstitialReadyLink, 'load');
      const heading = visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true });
      let ok = true;
      try {
        await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        ok = false;
      }
      const controlVisible = ok && (await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).isVisible());
      const noOutcomeYet = (await visit.page.locator('#outcome').count()) === 0;
      return {
        page: visit.page,
        ok: ok && controlVisible && noOutcomeYet,
        detail: `interstitial booted ${ok}; control visible ${controlVisible}; no outcome yet ${noOutcomeYet}`
      };
    }
  },
  {
    id: 'interstitial/refused',
    // The server's refusal of a spent link, fulfilled so no real link
    // is spent; a page with no token at all shows the missing-token
    // line instead.
    async arrange(context, endpoints) {
      await context.route('**/consume-link', (route) =>
        route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ outcome: 'refused' }) })
      );
      const { visit } = await open(context, new URL('login/link#t=capture-refused', endpoints.base).href, 'load');
      visit.expectsAuthErrorStatus = true;
      await visit.page.getByRole('heading', { level: 1, name: TITLES.loginLink, exact: true }).waitFor({ timeout: BOOT_TIMEOUT_MS });
      await visit.page.getByRole('button', { name: INTERSTITIAL_CONTROL, exact: true }).click();
      const settled = await visit.page
        .getByRole('heading', { level: 1, name: TITLES.loginLinkRefused, exact: true })
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      const text = settled ? ((await visit.page.locator('#outcome').textContent()) ?? '').trim() : '';
      return { page: visit.page, ok: text === AUTH_OUTCOMES.refused, detail: `refused text ${JSON.stringify(text)}` };
    }
  },
  {
    id: 'interstitial/signed-in',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      const text = ((await visit.page.locator('#outcome').textContent()) ?? '').trim();
      return { page: visit.page, ok: text === AUTH_OUTCOMES.signed_in, detail: `signed-in text ${JSON.stringify(text)}` };
    }
  },
  {
    id: 'members/populated',
    async arrange(context, endpoints, rosterBaseline) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.goto(new URL('members', endpoints.base).href);
      const heading = visit.page.getByRole('heading', { level: 1, name: TITLES.members, exact: true });
      let ok = true;
      try {
        await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        ok = false;
      }
      const count = ok ? await rosterRowsSettle(visit.page, rosterBaseline) : 0;
      return {
        page: visit.page,
        ok: ok && rosterBaseline > 0 && count === rosterBaseline,
        detail: `roster rows ${count} (want the baseline ${rosterBaseline})`
      };
    }
  },
  {
    id: 'members/empty',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await context.route('**/api/v1/list_members', (route) =>
        route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ members: [] }) })
      );
      await visit.page.goto(new URL('members', endpoints.base).href);
      const heading = visit.page.getByRole('heading', { level: 1, name: TITLES.members, exact: true });
      let ok = true;
      try {
        await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        ok = false;
      }
      const text = ok ? ((await visit.page.getByText(MEMBERS_EMPTY_STATE, { exact: true }).textContent()) ?? '').trim() : '';
      return { page: visit.page, ok: ok && text === MEMBERS_EMPTY_STATE, detail: `empty-roster text ${JSON.stringify(text)}` };
    }
  },
  {
    id: 'members/network-failure',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await context.route('**/api/v1/list_members', (route) => route.abort('failed'));
      await visit.page.goto(new URL('members', endpoints.base).href);
      const alert = visit.page.locator('.alert.alert-warning').filter({ hasText: NETWORK_FAILURE });
      let ok = true;
      try {
        await alert.waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        ok = false;
      }
      const count = ok ? await alert.count() : 0;
      return { page: visit.page, ok: ok && count === 1, detail: `network-failure alert-warning count ${count} (want 1)` };
    }
  },
  {
    id: 'members/added',
    async arrange(context, endpoints, rosterBaseline) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.goto(new URL('members', endpoints.base).href);
      await settledAdminPage(visit.page, TITLES.members);
      const address = captureAddress('added');
      await submitAddForm(visit.page, address, 'Capture Member', captureUsername('added'));
      const outcomeEl = visit.page.locator('#member-outcome').filter({ hasText: addedMemberLine('Capture Member') });
      let ok = true;
      try {
        await outcomeEl.waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        ok = false;
      }
      const want = rosterBaseline + 1;
      const count = ok ? await rosterRowsSettle(visit.page, want) : 0;
      return {
        page: visit.page,
        ok: ok && count === want,
        detail: `added outcome shown ${ok} for ${address}; roster rows ${count} (want the baseline ${rosterBaseline} plus the added member)`
      };
    }
  },
  {
    id: 'members/duplicate-address',
    async arrange(context, endpoints, rosterBaseline) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.goto(new URL('members', endpoints.base).href);
      await settledAdminPage(visit.page, TITLES.members);
      const address = captureAddress('dup');
      // Both submits use the same address (the point of this state)
      // and the same username: the roster checks a duplicate address
      // before a duplicate username, so the second submit still meets
      // `duplicate_address` regardless.
      const username = captureUsername('dup');
      const submit = async () => {
        await submitAddForm(visit.page, address, 'Capture Member', username);
      };
      await submit();
      try {
        await visit.page
          .locator('#member-outcome')
          .filter({ hasText: addedMemberLine('Capture Member') })
          .waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch (err) {
        return { page: visit.page, ok: false, detail: `the first submit never showed "added": ${message(err)}` };
      }
      await submit();
      const outcomeEl = visit.page.locator('#member-outcome').filter({ hasText: API_DETAILS.duplicate_address });
      let ok = true;
      try {
        await outcomeEl.waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        ok = false;
      }
      const want = rosterBaseline + 1;
      const count = ok ? await rosterRowsSettle(visit.page, want) : 0;
      return {
        page: visit.page,
        ok: ok && count === want,
        detail: `duplicate-address outcome shown ${ok} for ${address}; roster rows ${count} (want the baseline ${rosterBaseline} plus the first submit's member)`
      };
    }
  },
  {
    id: 'members/non-admin',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'member');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.evaluate(() => {
        const a = document.createElement('a');
        a.href = '../members';
        a.id = 'rendered-capture-members-nav';
        a.textContent = 'members';
        document.querySelector('main')?.append(a);
      });
      await visit.page.click('#rendered-capture-members-nav');
      const heading = visit.page.getByRole('heading', { level: 1, name: TITLES.notFound, exact: true });
      let ok = true;
      try {
        await heading.waitFor({ timeout: BOOT_TIMEOUT_MS });
      } catch {
        ok = false;
      }
      return { page: visit.page, ok, detail: `not-found heading shown ${ok}` };
    }
  },
  {
    id: 'members/confirm',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.goto(new URL('members', endpoints.base).href);
      await settledAdminPage(visit.page, TITLES.members);
      await visit.page.getByRole('button', { name: /^Remove / }).first().click();
      const open = await visit.page.locator('dialog.modal').evaluate((d) => (d as HTMLDialogElement).open);
      return { page: visit.page, ok: open, detail: `the confirm modal is open ${open}` };
    }
  },
  {
    id: 'settings/loaded',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.goto(new URL('server-settings', endpoints.base).href);
      let ok = true;
      try {
        await settledAdminPage(visit.page, TITLES.serverSettings);
      } catch {
        ok = false;
      }
      const rows = ok ? await visit.page.locator('#settings-editable > li, #settings-environment > li').count() : 0;
      return { page: visit.page, ok: ok && rows > 0, detail: `settings rows ${rows}` };
    }
  },
  {
    id: 'settings/invalid-value',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.goto(new URL('server-settings', endpoints.base).href);
      await settledAdminPage(visit.page, TITLES.serverSettings);
      const key = 'DUBPLATE_REAUTH_WINDOW';
      await visit.page.locator(`#setting-${key}`).fill('not a duration');
      await visit.page.getByRole('button', { name: saveSettingLabel(key), exact: true }).click();
      const shown = await visit.page
        .locator('#settings-outcome')
        .filter({ hasText: SETTING_INVALID_VALUE })
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      return { page: visit.page, ok: shown, detail: `refused-value line shown ${shown}` };
    }
  },
  {
    // The yes-or-no key drawn on: the list's answer marks it set to true
    // by an admin, so the switch and its Reset show without a write.
    id: 'settings/switch',
    async arrange(context, endpoints) {
      await context.route('**/api/v1/list_settings', async (route) => {
        const response = await route.fetch();
        const body = (await response.json()) as { settings: ListedSetting[] };
        const key = body.settings.find((e) => e.key === SWITCH_KEY);
        if (key !== undefined) {
          key.value = 'true';
          key.source = 'admin';
        }
        await route.fulfill({ response, json: body });
      });
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await visit.page.goto(new URL('server-settings', endpoints.base).href);
      await settledAdminPage(visit.page, TITLES.serverSettings);
      const on = await visit.page.getByRole('switch', { name: SWITCH_KEY, exact: true }).isChecked().catch(() => false);
      return { page: visit.page, ok: on, detail: `the switch shown on ${on}` };
    }
  },
  {
    id: 'settings/reauthenticate',
    async arrange(context, endpoints) {
      const link = await mintCaptureLink(endpoints, 'admin');
      const visit = await signIn(context, link);
      visit.expectsAuthErrorStatus = true;
      await context.route('**/api/v1/set_setting', (route) =>
        route.fulfill({
          status: 403,
          contentType: 'application/json',
          body: JSON.stringify({ error: { code: 'reauthentication_required' } })
        })
      );
      await visit.page.goto(new URL('server-settings', endpoints.base).href);
      await settledAdminPage(visit.page, TITLES.serverSettings);
      const key = 'DUBPLATE_REAUTH_WINDOW';
      await visit.page.locator(`#setting-${key}`).fill('3h');
      await visit.page.getByRole('button', { name: saveSettingLabel(key), exact: true }).click();
      const shown = await visit.page
        .locator('#settings-outcome')
        .filter({ hasText: API_REFUSALS.reauthentication_required })
        .waitFor({ timeout: BOOT_TIMEOUT_MS })
        .then(() => true)
        .catch(() => false);
      return { page: visit.page, ok: shown, detail: `re-authentication line shown ${shown}` };
    }
  },
  {
    id: 'error/not-found',
    skipUIFloors: true,
    // A path this build's router has no entry for takes the client
    // router's native-navigation branch (`server_fallback`) rather than
    // rendering `+error.svelte`, so this state is the real served
    // answer for that case: the shell's styled not-found document
    // (`internal/webapp/notfound.go`), which runs no script.
    async arrange(context, endpoints) {
      const visit = await openBooted(context, endpoints.base, PAGES[1]);
      visit.expectsRouterNotFound = true;
      let status: number | null = null;
      const onResponse = (res: PlaywrightResponse) => {
        if (new URL(res.url()).pathname.endsWith('/rendered-capture-nowhere')) status = res.status();
      };
      visit.page.on('response', onResponse);
      await visit.page.evaluate(() => {
        const a = document.createElement('a');
        a.href = '../rendered-capture-nowhere';
        a.id = 'rendered-capture-notfound-nav';
        a.textContent = 'nowhere';
        document.querySelector('main')?.append(a);
      });
      await Promise.all([
        visit.page.waitForURL('**/rendered-capture-nowhere', { timeout: BOOT_TIMEOUT_MS }).catch(() => null),
        visit.page.click('#rendered-capture-notfound-nav')
      ]);
      visit.page.off('response', onResponse);
      const heading = ((await visit.page.locator('h1').first().textContent().catch(() => null)) ?? '').trim();
      const ok = status === 404 && heading === TITLES.notFound;
      return { page: visit.page, ok, detail: `native-fallback status ${status}; heading ${JSON.stringify(heading)}` };
    }
  }
];

/** How long a capture waits for a pending control or a running animation to settle. */
const CAPTURE_SETTLE_MS = 2_000;

/**
 * Settles a capture cell so its screenshot shows the resting page:
 * parks the pointer outside the viewport, so nothing stays hovered after
 * a click; waits, bounded by {@link CAPTURE_SETTLE_MS}, for every
 * `.btn` to leave its disabled (pending) state and for every running
 * animation or transition in the document to finish; then checks each
 * visible `.btn-primary` against its resting fill. The resting fill is
 * read from a hidden, enabled clone inserted beside the button, which no
 * pointer hovers and no transition has touched. Returns the problem, or
 * `null` once the page has settled.
 */
async function settleCapture(page: Page): Promise<string | null> {
  await page.mouse.move(-1, -1);
  try {
    // The app marks a pending control with `aria-disabled`, never the
    // native `disabled` attribute (`SiteHeader.svelte`'s own in-flight
    // guard comment): `.btn:disabled` never matches anything the app
    // renders, so this waited on nothing.
    await page.waitForFunction(() => document.querySelector('.btn[aria-disabled="true"]') === null, undefined, {
      timeout: CAPTURE_SETTLE_MS
    });
  } catch {
    return `a control stayed disabled (pending) past ${CAPTURE_SETTLE_MS}ms`;
  }
  const running = await page.evaluate(async (bound) => {
    // A scroll-driven animation (an open DaisyUI modal runs
    // `set-page-has-scroll` on the scroll timeline) advances with scroll
    // position, never with time, so it has no end to wait for.
    const timed = () => document.getAnimations().filter((a) => a.timeline instanceof DocumentTimeline);
    const timeout = new Promise<void>((resolve) => setTimeout(resolve, bound));
    await Promise.race([Promise.all(timed().map((a) => a.finished.catch(() => undefined))), timeout]);
    return timed()
      .filter((a) => a.playState === 'running' || a.pending)
      .map((a) => ('transitionProperty' in a ? (a as CSSTransition).transitionProperty : (a as CSSAnimation).animationName || 'animation'));
  }, CAPTURE_SETTLE_MS);
  if (running.length > 0) return `animations still running past ${CAPTURE_SETTLE_MS}ms: ${running.join(', ')}`;
  const unrested = await page.evaluate(() => {
    const problems: string[] = [];
    for (const btn of Array.from(document.querySelectorAll<HTMLElement>('.btn-primary'))) {
      if (btn.getClientRects().length === 0) continue;
      const clone = btn.cloneNode(true) as HTMLElement;
      clone.removeAttribute('id');
      clone.removeAttribute('disabled');
      clone.style.position = 'absolute';
      clone.style.visibility = 'hidden';
      btn.after(clone);
      const resting = getComputedStyle(clone).backgroundColor;
      clone.remove();
      const shown = getComputedStyle(btn).backgroundColor;
      if (shown !== resting) problems.push(`"${(btn.textContent ?? '').trim()}" fill ${shown}, resting ${resting}`);
    }
    return problems;
  });
  if (unrested.length > 0) return `primary button off its resting fill: ${unrested.join('; ')}`;
  return null;
}

/**
 * {@link settleCapture}'s own self-test: seeds a booted page with a
 * control stuck `aria-disabled="true"`, the only pending marker the app
 * ever sets, and checks that the guard actually reports it rather than
 * waiting on an attribute nothing sets.
 */
async function settleGuardSelfTestRow(browser: Browser, endpoints: Endpoints): Promise<void> {
  const id = 'harness/settle-guard';
  const context = await browser.newContext();
  try {
    const visit = await openBooted(context, endpoints.base, PAGES[0]);
    await visit.page.evaluate(() => {
      document.querySelector('.btn')?.setAttribute('aria-disabled', 'true');
    });
    const unsettled = await settleCapture(visit.page);
    await report({
      id,
      fixture: true,
      property: unsettled !== null,
      detail: `settleCapture on a seeded stuck control reported ${JSON.stringify(unsettled)} (want a non-null problem)`
    });
  } finally {
    await context.close();
  }
}

/**
 * Composes a contact sheet in the browser: a fresh page with one
 * `<img>` per cell, its `src` a data URI (no image-encoding dependency,
 * no file:// page), laid out in a row and screenshotted whole.
 */
async function composeContactSheet(browser: Browser, cells: { width: number; scheme: CaptureScheme; png: Buffer }[]): Promise<Buffer> {
  const page = await browser.newPage();
  try {
    const figures = cells
      .map(
        (c) =>
          `<figure><figcaption>${c.width}px ${c.scheme}</figcaption><img src="data:image/png;base64,${c.png.toString('base64')}" style="width:${c.width}px;display:block;border:1px solid #333;"></figure>`
      )
      .join('\n');
    const html = `<!doctype html><html><head><meta charset="utf-8"><style>
      body { margin: 0; padding: 16px; background: #fff; display: flex; flex-wrap: wrap; gap: 16px; font: 12px sans-serif; }
      figure { margin: 0; }
    </style></head><body>${figures}</body></html>`;
    await page.setContent(html, { waitUntil: 'load' });
    await page.waitForFunction(() => Array.from(document.images).every((img) => img.complete && img.naturalWidth > 0));
    return await page.screenshot({ fullPage: true });
  } finally {
    await page.close();
  }
}

/**
 * Each page module's own capture states, in the order
 * `renderedCaptureStates` (`rendered_test.go`) lists them, as matrix
 * states.
 */
function pageCaptureStates(kit: Kit): CaptureState[] {
  return asCaptureStates(
    [...uploadCaptures, ...coversCaptures, ...picturesCaptures, ...setupCaptures, ...appPasswordsCaptures, ...adminPlaybackCaptures, ...shareCaptures],
    kit
  );
}

/** Page modules' capture states as matrix states, each arranged with `kit`. */
function asCaptureStates(pages: PageCapture[], kit: Kit): CaptureState[] {
  return pages.map((capture) => ({
    id: capture.id,
    skipUIFloors: capture.skipUIFloors,
    arrange: (context) => capture.arrange(context, kit)
  }));
}

/**
 * The capture matrix: every one of {@link CAPTURE_STATES}' twenty-two
 * shared page states and each page module's own, at every
 * {@link CAPTURE_WIDTHS} width in both {@link CAPTURE_SCHEMES}, from one
 * browser context per state and scheme. Each
 * state and scheme resets the fixture roster to its baseline, opens one
 * schemed context, and stands up and asserts the state once; each width
 * then resizes that page and settles it ({@link settleCapture}) before
 * screenshotting: the settle, the secondary-control guard, the
 * viewport-overflow floor (at 320 and 390), and the touch-target floor
 * all gate the cell's own `property` result. The two native widths (390,
 * 1440) each write their own PNG; the other three compose into one
 * contact sheet per state.
 */
async function captureRows(browser: Browser, endpoints: Endpoints, states: CaptureState[]): Promise<InputHeights> {
  const heights: InputHeights = { measured: 0, states: new Set(), short: [] };
  await mkdir(CAPTURE_DIR, { recursive: true });
  let contexts = 0;
  for (const state of states) {
    const slug = state.id.replace(/\//g, '-');
    const dir = path.join(CAPTURE_DIR, slug);
    await mkdir(dir, { recursive: true });
    const reportOptions = { faviconProbeExpected: state.faviconProbeExpected ?? false };
    const sheetCells: { width: number; scheme: CaptureScheme; png: Buffer }[] = [];
    for (const scheme of CAPTURE_SCHEMES) {
      const rosterBaseline = await resetCaptureRoster(endpoints);
      const context = await browser.newContext({ viewport: { width: CAPTURE_WIDTHS[0], height: CAPTURE_HEIGHT }, colorScheme: scheme });
      contexts += 1;
      const reported = new Set<number>();
      try {
        const arranged = await state.arrange(context, endpoints, rosterBaseline);
        for (const width of CAPTURE_WIDTHS) {
          const id = `capture/${state.id}/${width}/${scheme}`;
          if (!arranged.ok) {
            await report({ id, fixture: false, property: false, detail: arranged.detail }, reportOptions);
            reported.add(width);
            continue;
          }
          await arranged.page.setViewportSize({ width, height: CAPTURE_HEIGHT });
          const unsettled = await settleCapture(arranged.page);
          const png = await arranged.page.screenshot({ fullPage: true });
          if (CAPTURE_NATIVE_WIDTHS.has(width)) {
            await writeFile(path.join(dir, `${width}-${scheme}.png`), png);
          } else {
            sheetCells.push({ width, scheme, png });
          }
          const settled = `settle ${unsettled ?? 'clean'}`;
          if (state.skipUIFloors) {
            await report(
              { id, fixture: true, property: unsettled === null, detail: `${arranged.detail}; ${settled}; UI floors skipped (no application UI)` },
              reportOptions
            );
            reported.add(width);
          } else {
            await measureInputs(arranged.page, state.id, id, heights);
            const secondary = await secondaryControlViolations(arranged.page);
            const overflow = width === 320 || width === 390 ? await overflowReport(arranged.page) : null;
            const touch = await touchTargetReport(arranged.page);
            const shortButtons = width === 320 || width === 390 ? await buttonHeightFailures(arranged.page) : [];
            const property =
              unsettled === null &&
              secondary.length === 0 &&
              overflow === null &&
              touch.count > 0 &&
              touch.failures.length === 0 &&
              shortButtons.length === 0;
            await report(
              {
                id,
                fixture: true,
                property,
                detail: `${arranged.detail}; ${settled}; secondary-control violations ${JSON.stringify(secondary)}; overflow ${overflow ? JSON.stringify(overflow) : 'none'}; touch targets ${touch.count} controls, failures ${JSON.stringify(touch.failures)}, advisory (<${TOUCH_ADVISORY_PX}px) ${JSON.stringify(touch.advisories)}, excepted ${JSON.stringify(touch.excepted)}; buttons under ${BUTTON_MIN_HEIGHT_PX}px ${JSON.stringify(shortButtons)}`
              },
              reportOptions
            );
            reported.add(width);
          }
        }
      } catch (err) {
        // A throw (a locator timeout, a closed page) fails this state's
        // remaining cells in this scheme rather than ending the run.
        for (const width of CAPTURE_WIDTHS) {
          if (reported.has(width)) continue;
          const id = `capture/${state.id}/${width}/${scheme}`;
          await report({ id, fixture: false, property: false, detail: `the capture threw: ${message(err)}` }, reportOptions);
        }
      } finally {
        await context.close();
      }
    }
    // The sheet keeps its width-major order, each width's light cell
    // before its dark one, though the cells arrive scheme by scheme.
    sheetCells.sort((a, b) => a.width - b.width || CAPTURE_SCHEMES.indexOf(a.scheme) - CAPTURE_SCHEMES.indexOf(b.scheme));
    if (sheetCells.length > 0) {
      const sheet = await composeContactSheet(browser, sheetCells);
      await writeFile(path.join(dir, 'contact-sheet.png'), sheet);
    }
  }
  // stderr, since every stdout line must parse as a row (`parseRows`,
  // `rendered_test.go`).
  process.stderr.write(`capture contexts: ${contexts}\n`);
  return heights;
}

/**
 * The page modules a run may take alone, by the `DUBPLATE_RENDERED_ONLY`
 * value its Go test sets: the app passwords page for
 * `TestRenderedAppPasswords` (`rendered_apppass_test.go`), the admin's
 * playback pages for `TestRenderedAdminPlayback`
 * (`rendered_admin_playback_test.go`), the share page for
 * `TestRenderedShare` (`rendered_share_test.go`), "Your albums" for
 * `TestRenderedAlbums` and an admin's view of it for
 * `TestRenderedAlbumsAdmin` (`rendered_albums_test.go`), "Playlists" for
 * `TestRenderedPlaylists` (`rendered_playlists_test.go`), "Waiting on you"
 * for `TestRenderedWaiting` (`rendered_waiting_test.go`), "Report a problem"
 * for `TestRenderedReport` (`rendered_report_test.go`), and the signed-in
 * header's navigation for `TestRenderedHeader` (`rendered_header_test.go`).
 */
interface PageModule {
  rows: (kit: Kit) => Promise<void>;
  captures: PageCapture[];
}

const PAGES_ALONE: Record<string, PageModule> = {
  header: { rows: headerRows, captures: [] },
  albums: { rows: albumsRows, captures: [] },
  'albums-admin': { rows: albumsAdminRows, captures: [] },
  playlists: { rows: playlistsRows, captures: [] },
  waiting: { rows: waitingRows, captures: [] },
  report: { rows: reportRows, captures: [] },
  'app-passwords': { rows: appPasswordsRows, captures: appPasswordsCaptures },
  'admin-playback': { rows: adminPlaybackRows, captures: adminPlaybackCaptures },
  share: { rows: shareRows, captures: shareCaptures }
};

/** What every run reads: the base, the request log, the site's and the admin's names, and the two capture endpoints. The rest is empty. */
function sharedEndpoints(): Endpoints {
  return {
    base: requiredEnv('DUBPLATE_RENDERED_BASE_URL'),
    requestLog: requiredEnv('DUBPLATE_RENDERED_REQUEST_LOG'),
    siteName: requiredEnv('DUBPLATE_RENDERED_SITE_NAME'),
    captureMintURL: requiredEnv('DUBPLATE_RENDERED_CAPTURE_MINT_URL'),
    captureRosterResetURL: requiredEnv('DUBPLATE_RENDERED_CAPTURE_ROSTER_RESET_URL'),
    brandingBase: '',
    operatorBase: '',
    brandingPrimary: '',
    operatorPrimary: '',
    adminDisplayName: requiredEnv('DUBPLATE_RENDERED_ADMIN_DISPLAY_NAME'),
    loginLinkOrdering: '',
    loginLinkSignedIn: '',
    membersAddLink: '',
    membersNonAdminLink: '',
    membersHeaderLink: '',
    captureInterstitialReadyLink: '',
    settingKeys: []
  };
}

/**
 * Runs `body`'s steps in one browser, then the refusals every run ends
 * on: an unclean page, a late leak outside the prefix, and a thrown step.
 */
async function inBrowser(endpoints: Endpoints, body: (browser: Browser, kit: Kit) => Promise<void>): Promise<void> {
  const base = new URL(endpoints.base);
  prefixWatch = { log: endpoints.requestLog, prefix: base.pathname, seen: 0 };
  const browser = await launch();
  if (base.protocol === 'https:') {
    // The fixture signs its own certificate, and rows open contexts of their own.
    const newContext = browser.newContext.bind(browser);
    browser.newContext = (options) => newContext({ ...options, ignoreHTTPSErrors: true });
  }
  try {
    await body(browser, rowKit(browser, endpoints));
    refuseUnclean();
    await refuseLateLeaks(endpoints);
  } finally {
    await browser.close();
  }
  refuseThrownSteps();
}

/** One page module's rows and capture states alone. */
async function pageAlone(name: string, page: PageModule): Promise<void> {
  const endpoints = sharedEndpoints();
  await inBrowser(endpoints, async (browser, kit) => {
    await step(`${name} rows`, () => page.rows(kit));
    await step('captureRows', () => captureRows(browser, endpoints, asCaptureStates(page.captures, kit)));
  });
}

/** The capture matrix, and `component/input-height`, which is measured on the pages it renders. */
async function capturesHalf(): Promise<void> {
  const endpoints: Endpoints = {
    ...sharedEndpoints(),
    captureInterstitialReadyLink: requiredEnv('DUBPLATE_RENDERED_CAPTURE_INTERSTITIAL_READY_LINK')
  };
  namePages(endpoints);
  await inBrowser(endpoints, async (browser, kit) => {
    const heights = await step('captureRows', () => captureRows(browser, endpoints, [...CAPTURE_STATES, ...pageCaptureStates(kit)]));
    if (heights !== undefined) await step('inputHeightRow', () => inputHeightRow(heights));
  });
}

/** Sets the headings {@link PAGES} can't hold as literals: the served site name, and the refused link's title. */
function namePages(endpoints: Endpoints): void {
  PAGES[0].heading = endpoints.siteName;
  PAGES[1].heading = TITLES.loginLinkRefused;
}

/** Opens {@link interactionRows}' markup on the login page, in the palette's theme. */
function specimenOpener(browser: Browser, endpoints: Endpoints): OpenSpecimens {
  return async (palette, markup, media) => {
    const state = COOKIE_STATES[palette === 'label' ? 0 : 1];
    const { context, visit, problem } = await openThemedFixture(browser, endpoints, state, PAGES[0], { markup, ...media });
    return { context, page: visit.page, problem };
  };
}

/** The rows that depend on how an engine draws a control or runs the header's menus. */
async function enginesPart(): Promise<void> {
  const endpoints = sharedEndpoints();
  namePages(endpoints);
  await inBrowser(endpoints, async (browser, kit) => {
    process.stderr.write(`engine: ${browser.browserType().name()} ${browser.version()}\n`);
    await step('interactionRows', () => interactionRows(kit, specimenOpener(browser, endpoints)));
    const session = await step('establishSession', async () => establishSession(browser, await mintCaptureLink(endpoints, 'admin')));
    if (session !== undefined) {
      await step('themeMenuRows', () => themeMenuRows(browser, endpoints, session));
      await step('deviceAfterDarkRow', () => deviceAfterDarkRow(browser, endpoints, session));
      await step('headerPlacesRow', () => headerPlacesRow(browser, endpoints, session));
      await step('headerFocusRow', () => headerFocusRow(browser, endpoints, session));
    }
    await step('themeMenuRow', () => themeMenuRow(kit));
    await step('nameMenuRow', () => nameMenuRow(kit));
  });
}

/** Every row but {@link capturesHalf}'s. */
async function rowsHalf(): Promise<void> {
  const endpoints: Endpoints = {
    ...sharedEndpoints(),
    brandingBase: requiredEnv('DUBPLATE_RENDERED_BRANDING_BASE_URL'),
    operatorBase: requiredEnv('DUBPLATE_RENDERED_OPERATOR_BASE_URL'),
    brandingPrimary: requiredEnv('DUBPLATE_RENDERED_BRANDING_PRIMARY'),
    operatorPrimary: requiredEnv('DUBPLATE_RENDERED_OPERATOR_PRIMARY'),
    loginLinkOrdering: requiredEnv('DUBPLATE_RENDERED_LOGIN_LINK_ORDERING'),
    loginLinkSignedIn: requiredEnv('DUBPLATE_RENDERED_LOGIN_LINK_SIGNED_IN'),
    membersAddLink: requiredEnv('DUBPLATE_RENDERED_MEMBERS_ADD_LINK'),
    membersNonAdminLink: requiredEnv('DUBPLATE_RENDERED_MEMBERS_NON_ADMIN_LINK'),
    membersHeaderLink: requiredEnv('DUBPLATE_RENDERED_MEMBERS_HEADER_LINK'),
    settingKeys: JSON.parse(requiredEnv('DUBPLATE_RENDERED_SETTING_KEYS')) as SettingKey[]
  };
  namePages(endpoints);
  await inBrowser(endpoints, async (browser, kit) => {
    await step('firstPaintRows', () => firstPaintRows(browser, endpoints));
    await step('g7ComputedRows', () => g7ComputedRows(browser, endpoints));
    await step('g10Rows', () => g10Rows(browser, endpoints));
    await step('cspCleanRows', () => cspCleanRows(browser, endpoints));
    await step('violationListenerRow', () => violationListenerRow(browser, endpoints));
    await step('themeColorRows', () => themeColorRows(browser, endpoints));
    await step('iconRows', () => iconRows(browser, endpoints));
    await step('clientNavigationRow', () => clientNavigationRow(browser, endpoints));
    await step('noFaviconProbeRow', () => noFaviconProbeRow(endpoints));
    await step('focusRows', () => focusRows(browser, endpoints));
    await step('pressedRows', () => pressedRows(browser, endpoints));
    await step('pressedFlatRow', () => pressedFlatRow(browser, endpoints));
    await step('killSwitchRow', () => killSwitchRow(browser, endpoints));
    await step('interactionRows', () => interactionRows(kit, specimenOpener(browser, endpoints)));
    await step('surfaceRows', () => surfaceRows(browser, endpoints));
    await step('badgeRows', () => badgeRows(browser, endpoints));
    await step('inputStateRows', () => inputStateRows(browser, endpoints));
    await step('linkRows', () => linkRows(browser, endpoints));
    await step('controlSpecimenRows', () => controlSpecimenRows(browser, endpoints));
    await step('choiceGroupKeysRow', () => choiceGroupKeysRow(browser, endpoints));
    await step('utilityWinsRow', () => utilityWinsRow(browser, endpoints));
    await step('fontRows', () => fontRows(browser, endpoints));
    await step('pageTitleRow', () => pageTitleRow(browser, endpoints));
    await step('staticMarkupRows', () => staticMarkupRows(browser, endpoints));
    await step('siteNameHeadingRow', () => siteNameHeadingRow(browser, endpoints));
    await step('loginOutcomeRows', () => loginOutcomeRows(browser, endpoints));
    await step('loginSingleOutcomeRow', () => loginSingleOutcomeRow(browser, endpoints));
    await step('loginFallbackRows', () => loginFallbackRows(browser, endpoints));
    await step('loginRepeatOutcomeRow', () => loginRepeatOutcomeRow(browser, endpoints));
    await step('loginBusyFocusRow', () => loginBusyFocusRow(browser, endpoints));
    await step('loginDifferentAddressFocusRow', () => loginDifferentAddressFocusRow(browser, endpoints));
    await step('interstitialOrderingRow', () => interstitialOrderingRow(browser, endpoints));
    await step('interstitialMissingLinkRows', () => interstitialMissingLinkRows(browser, endpoints));
    await step('interstitialBothTokensRow', () => interstitialBothTokensRow(browser, endpoints));
    await step('interstitialSecondLinkRow', () => interstitialSecondLinkRow(browser, endpoints));
    await step('interstitialLateAnswerRow', () => interstitialLateAnswerRow(browser, endpoints));
    await step('interstitialSignedInRow', () => interstitialSignedInRow(browser, endpoints));
    await step('interstitialRefusedReloadRows', () => interstitialRefusedReloadRows(browser, endpoints));
    await step('interstitialRefusedRow', () => interstitialRefusedRow(browser, endpoints));
    await step('interstitialFulfilledRows', () => interstitialFulfilledRows(browser, endpoints));
    await step('interstitialContinueRow', () => interstitialContinueRow(kit));
    await step('openNewTabRow', () => openNewTabRow(kit, endpoints));
    await step('membersAddRow', () => membersAddRow(browser, endpoints));
    await step('membersNonAdminRow', () => membersNonAdminRow(browser, endpoints));
    // The header rows share one admin session. When it cannot be
    // stood up, they never report, and the Go side names each one.
    const headerSession = await step('establishSession', () => establishSession(browser, endpoints.membersHeaderLink));
    if (headerSession !== undefined) {
      await step('typographyLadderRow', () => typographyLadderRow(browser, endpoints, headerSession));
      await step('membersFocusRows', () => membersFocusRows(browser, endpoints, headerSession));
      await step('headerContrastRow', () => headerContrastRow(browser, endpoints, headerSession));
      await step('rulingFourRow', () => rulingFourRow(browser, endpoints, headerSession));
      await step('layoutContentMeasureRow', () => layoutContentMeasureRow(browser, endpoints, headerSession));
      await step('headerWordmarkClearanceRow', () => headerWordmarkClearanceRow(browser, endpoints, headerSession));
      await step('headerWordmarkPhoneRow', () => headerWordmarkPhoneRow(browser, endpoints, headerSession));
      await step('headerWordmarkTargetRow', () => headerWordmarkTargetRow(kit, endpoints, headerSession));
      await step('membersListRowsRow', () => membersListRowsRow(browser, endpoints, headerSession));
      await step('membersUnreachableRow', () => membersUnreachableRow(browser, endpoints, headerSession));
      await step('membersMalformedRosterRows', () => membersMalformedRosterRows(browser, endpoints, headerSession));
      await step('themeMenuRows', () => themeMenuRows(browser, endpoints, headerSession));
      await step('deviceAfterDarkRow', () => deviceAfterDarkRow(browser, endpoints, headerSession));
      await step('headerStructureRow', () => headerStructureRow(browser, endpoints, headerSession));
      await step('headerPlacesRow', () => headerPlacesRow(browser, endpoints, headerSession));
      await step('headerFocusRow', () => headerFocusRow(browser, endpoints, headerSession));
      await step('signOutContrastRows', () => signOutContrastRows(browser, endpoints, headerSession));
      await step('membersInheritedOutcomeRow', () => membersInheritedOutcomeRow(browser, endpoints, headerSession));
      await step('membersRefusalRows', () => membersRefusalRows(browser, endpoints, headerSession));
      await step('membersSignedOutWriteRow', () => membersSignedOutWriteRow(browser, endpoints, headerSession));
      await step('membersAddRefusalFocusRows', () => membersAddRefusalFocusRows(browser, endpoints, headerSession));
      await step('membersConfirmStepRow', () => membersConfirmStepRow(browser, endpoints, headerSession));
      await step('membersDialogFrameRow', () => membersDialogFrameRow(browser, endpoints, headerSession));
      await step('membersRemoveRow', () => membersRemoveRow(browser, endpoints, headerSession));
      await step('membersReauthenticateRetryRow', () => membersReauthenticateRetryRow(browser, endpoints, headerSession));
      await step('membersLastAdminRow', () => membersLastAdminRow(browser, endpoints, headerSession));
      await step('settingsKeysRow', () => settingsKeysRow(browser, endpoints, headerSession));
      await step('settingsRestartValueRow', () => settingsRestartValueRow(browser, endpoints, headerSession));
      await step('settingsFromMembersRow', () => settingsFromMembersRow(browser, endpoints, headerSession));
      await step('settingsEnvironmentSetRow', () => settingsEnvironmentSetRow(browser, endpoints, headerSession));
      await step('settingsInvalidValueRow', () => settingsInvalidValueRow(browser, endpoints, headerSession));
      await step('settingsReauthenticateWriteRow', () => settingsReauthenticateWriteRow(browser, endpoints, headerSession));
      await step('settingsSwitchRow', () => settingsSwitchRow(browser, endpoints, headerSession));
      await step('signOutInFlightRow', () => signOutInFlightRow(browser, endpoints, headerSession));
      await step('signOutRows', () => signOutRows(browser, endpoints, headerSession));
    }
    await step('headerRows', () => headerRows(kit));
    await step('albumsRows', () => albumsRows(kit));
    await step('albumsAdminRows', () => albumsAdminRows(kit));
    await step('playlistsRows', () => playlistsRows(kit));
    await step('waitingRows', () => waitingRows(kit));
    await step('reportRows', () => reportRows(kit));
    await step('uploadRows', () => uploadRows(kit));
    await step('coversRows', () => coversRows(kit));
    await step('picturesRows', () => picturesRows(kit));
    await step('setupRows', () => setupRows(kit));
    await step('appPasswordsRows', () => appPasswordsRows(kit));
    await step('adminPlaybackRows', () => adminPlaybackRows(kit));
    await step('shareRows', () => shareRows(kit));
    await step('settleGuardSelfTestRow', () => settleGuardSelfTestRow(browser, endpoints));
  });
}

async function main(): Promise<void> {
  const alone = process.env.DUBPLATE_RENDERED_ONLY;
  if (alone !== undefined && alone !== '') {
    const page = PAGES_ALONE[alone];
    if (page === undefined) throw new Error(`DUBPLATE_RENDERED_ONLY=${alone} names no page module`);
    await pageAlone(alone, page);
    return;
  }
  const part = requiredEnv('DUBPLATE_RENDERED_PART');
  if (part === 'rows') await rowsHalf();
  else if (part === 'captures') await capturesHalf();
  else if (part === 'engines') await enginesPart();
  else throw new Error(`DUBPLATE_RENDERED_PART=${part} names no part of the leg; it is rows, captures, or engines`);
}

/** The name of each {@link step} that threw, in run order. */
const thrownSteps: string[] = [];

/** Ends a run that had a step throw with one error naming every such step. */
function refuseThrownSteps(): void {
  if (thrownSteps.length > 0) {
    throw new Error(`${thrownSteps.length} row steps threw: ${thrownSteps.join(', ')}`);
  }
}

/**
 * Runs one of a run's row steps. A throw (a locator timeout, a closed
 * page) is written to stderr and recorded rather than ending the run, so
 * one broken row never hides the rows after it (BACKLOG #152). The rows
 * the step never reported fail on the Go side by name, and the run
 * exits non-zero once every step has run.
 */
async function step<T>(name: string, run: () => Promise<T>): Promise<T | undefined> {
  try {
    return await run();
  } catch (err) {
    thrownSteps.push(name);
    process.stderr.write(`rendered: ${name} threw: ${message(err)}\n`);
    return undefined;
  }
}

main().catch((err: unknown) => {
  process.stderr.write(`rendered: ${message(err)}\n`);
  process.exit(1);
});
