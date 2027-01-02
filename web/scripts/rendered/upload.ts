/**
 * The upload page's rendered rows and capture states. Every row reaches
 * the real server: the member gate, the upload document, and, for the
 * rows that upload, the real `create_submission`, always on the unlisted
 * route (or as separate tracks, which the server routes there), so no
 * row starts a MusicBrainz lookup. Nothing is intercepted. A row that
 * creates a submission reads it back through `get_submission` and then
 * cancels it, so the fixture member's three open uploads stay free for
 * the next row.
 *
 * Files reach the page two ways: the file input, through Playwright's
 * `setInputFiles`, and a drop, as a `DataTransfer` built in the page and
 * dispatched as the drag events a real drag fires. The FLAC files are generated here: the
 * `fLaC` marker, a STREAMINFO block, and a Vorbis comment block when the
 * row names tags, which is all the page's tag reader reads.
 */
import type { BrowserContext, Locator, Page, Request, Route } from 'playwright';
import { API_DETAILS } from '../../src/lib/copy/deck.ts';
import { readdir, readFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  DROP,
  EARLIER,
  IOS,
  INTRO_IOS,
  KINDS,
  LIST,
  NAMES,
  READY,
  REFUSED,
  SENDING,
  SOURCE,
  STATUS_LINES,
  UPLOAD_TITLE,
  WAITING,
  WRONG
} from '../../src/lib/copy/upload.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';
import { captureScene, focused, guardedRow, press, printedFrame, same, showsHeading, type Kit, type PageCapture } from './rows.ts';

/** An iPhone's Safari, as `ios-choose-from-files` presents itself. */
const IPHONE_UA =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1';

const WAIT_MS = 10_000;

/** A FLAC file's bytes: the marker, STREAMINFO, and a Vorbis comment block when `tags` is given. */
function flac(tags?: Record<string, string>): Buffer {
  const header = (last: boolean, type: number, length: number): Buffer =>
    Buffer.from([(last ? 0x80 : 0) | type, (length >> 16) & 0xff, (length >> 8) & 0xff, length & 0xff]);
  const streaminfo = Buffer.alloc(34);
  if (tags === undefined) return Buffer.concat([Buffer.from('fLaC'), header(true, 0, 34), streaminfo]);
  const u32 = (n: number): Buffer => {
    const b = Buffer.alloc(4);
    b.writeUInt32LE(n);
    return b;
  };
  const vendor = Buffer.from('dubplate rendered');
  const comments = Object.entries(tags).map(([k, v]) => Buffer.from(`${k}=${v}`));
  const body = Buffer.concat([u32(vendor.length), vendor, u32(comments.length), ...comments.flatMap((c) => [u32(c.length), c])]);
  return Buffer.concat([Buffer.from('fLaC'), header(false, 0, 34), streaminfo, header(true, 4, body.length), body]);
}

interface Payload {
  name: string;
  mimeType: string;
  buffer: Buffer;
}

const flacFile = (name: string, tags?: Record<string, string>): Payload => ({ name, mimeType: 'audio/flac', buffer: flac(tags) });

/** The "Ready to upload" heading, present while albums wait to be sent. */
const readyHeading = (page: Page) => page.getByRole('heading', { level: 2, name: READY.heading });

/** Every album row's "Add as" select. */
const kindSelect = (page: Page) => page.locator(`#ready-heading ~ fieldset ul select[aria-label$=": ${READY.addAs}"]`);

/** Where the unlisted forms' captures go, and the widths they are read at. */
const FORM_DIR = 'rendered-captures/upload';
const FORM_WIDTHS = [390, 1280];

/** The unlisted form's select of what kind of album it is. */
const enteredKind = (scope: Page | Locator) => scope.getByLabel(NAMES.kind, { exact: true });

/**
 * Captures the unlisted form in `scope` as `<name>-<width>`, and reports
 * whether its kind is the field after its year, starts on Album, and sits
 * on a page that does not scroll sideways.
 */
async function captureForm(page: Page, scope: Page | Locator, name: string, width: number): Promise<{ holds: boolean; detail: string }> {
  await page.setViewportSize({ width, height: 2000 });
  await captureScene(page, FORM_DIR, `${name}-${width}`);
  const next = await scope.getByLabel(/^Year/).evaluate((year) => {
    const fields = [...document.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input, select')];
    return fields[fields.indexOf(year as HTMLInputElement) + 1]?.labels?.[0]?.textContent.trim();
  });
  const shown = await enteredKind(scope).locator('option:checked').innerText();
  const wide = await page.evaluate(() => document.documentElement.scrollWidth);
  return { holds: next === 'Kind' && shown === 'Album' && wide === width, detail: `after the year ${json(next)}, showing ${json(shown)}; ${wide} px wide` };
}

/** The states a journey ends in, which "Earlier" holds. */
const EARLIER_STATES = ['accepted', 'admitted', 'rejected', 'cancelled', 'expired'];

/**
 * Leaves out of the real `list_submissions` every finished upload made
 * before now, and lists `extra` after the rest. The fixture member's
 * earlier rows leave finished uploads behind them, and "Earlier" would
 * show however many there were; an upload this row or scene makes stays
 * listed.
 */
async function hideFinishedBefore(context: BrowserContext, extra: unknown[] = []): Promise<void> {
  const since = Date.now();
  await context.route('**/api/v1/list_submissions', async (route) => {
    try {
      const real = await route.fetch();
      if (!real.ok()) return await route.fulfill({ response: real });
      const body = (await real.json()) as { submissions: { state: string; created_at: string }[] };
      const kept = body.submissions.filter((s) => !EARLIER_STATES.includes(s.state) || Date.parse(s.created_at) >= since);
      return await route.fulfill({ response: real, json: { submissions: [...kept, ...extra] } });
    } catch {
      // The page or its context closed while the read was out; nobody waits for the answer.
    }
  });
}

/**
 * Signs the member in and opens the page over the member's real list,
 * its earlier finished uploads left out; whether it booted, and a detail.
 */
async function openUpload(kit: Kit, context: BrowserContext): Promise<{ page: Page; ok: boolean; detail: string }> {
  await hideFinishedBefore(context);
  await kit.signIn(context, 'member');
  const arrival = await kit.visit(context, 'upload');
  const shown = await showsHeading(arrival.page, UPLOAD_TITLE);
  return { page: arrival.page, ok: arrival.status === 200 && shown, detail: `status ${arrival.status}; heading shown ${shown}` };
}

/**
 * The console lines Chromium logs for `create_submission`'s deliberate
 * refusals, a refused manifest's 400 and a limit's 409; the message's
 * location names the operation.
 */
const REFUSED_CREATE = /^Failed to load resource: the server responded with a status of (400 \(Bad Request\)|409 \(Conflict\))$/;

/**
 * Signs the member in and opens the page outside the harness's visit
 * tracking, for a state that draws a deliberate refusal: the harness's sweep
 * forgives a refused `/api/v1` call only on visits a page module cannot
 * mark. The page keeps the same rule itself: `unexpected` gathers every
 * console error and page error but those refusals and any line
 * `alsoExpected` accepts (a tus request a row holds or breaks on
 * purpose), and the caller fails on any. Over the real list, `real`,
 * the member's earlier finished uploads are left out; a caller that
 * answers the list from a fixture passes false.
 */
async function openUntracked(
  kit: Kit,
  context: BrowserContext,
  alsoExpected: (text: string, url: string) => boolean = () => false,
  real = true
): Promise<{ page: Page; ok: boolean; detail: string; unexpected: string[] }> {
  if (real) await hideFinishedBefore(context);
  await kit.signIn(context, 'member');
  const page = await context.newPage();
  const unexpected: string[] = [];
  page.on('console', (m) => {
    const expected =
      (REFUSED_CREATE.test(m.text()) && m.location().url.endsWith('/api/v1/create_submission')) || alsoExpected(m.text(), m.location().url);
    if (m.type() === 'error' && !expected) unexpected.push(`${m.text()} (${m.location().url})`);
  });
  page.on('pageerror', (e) => unexpected.push(e.message));
  const response = await page.goto(new URL('upload', kit.base).href, { waitUntil: 'load' });
  const shown = await showsHeading(page, UPLOAD_TITLE);
  const status = response?.status() ?? null;
  return { page, ok: status === 200 && shown, detail: `status ${status}; heading shown ${shown}`, unexpected };
}

/** Picks `files` through the file input and waits for "Ready to upload". */
async function pick(page: Page, files: Payload[]): Promise<void> {
  await page.setInputFiles('#upload-files', files);
  await readyHeading(page).waitFor({ timeout: WAIT_MS });
}

/**
 * Picks `count` loose FLAC files as one album, the first named `name`,
 * which names the album. The folder picker cannot stand a scene up here:
 * Playwright's folder upload, which works against a bare page, hangs in
 * this harness's context.
 */
async function pickLoose(page: Page, name: string, count: number): Promise<void> {
  const files = Array.from({ length: count }, (_, n) => flacFile(n === 0 ? `${name}.flac` : `${String(n + 1).padStart(2, '0')}.flac`));
  await pick(page, files);
}

/** A file as the page builds it for a drop: its name and its bytes as numbers, which cross into the page. */
interface DropFile {
  name: string;
  bytes: number[];
}

const dropFile = (p: Payload): DropFile => ({ name: p.name, bytes: Array.from(p.buffer) });

/**
 * Fires `events` at `selector` with one `DataTransfer` built in the
 * page, holding `files` or, with none, the text `text`. `toward` names
 * the element a `dragleave` moves to, as a real one inside the page
 * does; without it the leave moves toward nothing, out of the window.
 */
async function drag(page: Page, selector: string, events: string[], files: DropFile[], text = '', toward = ''): Promise<void> {
  await page.evaluate(
    ({ selector, events, files, text, toward }) => {
      const data = new DataTransfer();
      for (const f of files) data.items.add(new File([new Uint8Array(f.bytes)], f.name, { type: 'audio/flac' }));
      if (files.length === 0) data.setData('text/plain', text);
      const target = document.querySelector(selector);
      if (target === null) throw new Error(`no ${selector} to drag over`);
      const relatedTarget = toward ? document.querySelector(toward) : null;
      for (const type of events) target.dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer: data, relatedTarget }));
    },
    { selector, events, files, text, toward }
  );
}

/** Drops `files` on `selector`, as a drag that enters, moves, and lets go. */
async function dropOn(page: Page, selector: string, files: DropFile[]): Promise<void> {
  await drag(page, selector, ['dragenter', 'dragover', 'drop'], files);
}

/**
 * Chooses an answer of the batch's source question by its stored value.
 * Each radio lies over its whole answer, so a pointer lands on the radio
 * itself, as Playwright's check does.
 */
async function answer(page: Page, value: string): Promise<void> {
  await page.locator(`input[name="source"][value="${value}"]`).check();
}

/** Picks one album of loose files and names it as Unlisted music. */
async function fillUnlisted(page: Page): Promise<void> {
  await pickLoose(page, 'LKJ Rainbow 81', 12);
  await kindSelect(page).selectOption('unlisted');
  await page.getByLabel(/^Artist/).fill('Linton Kwesi Johnson');
  await page.getByLabel(/^Album/).fill('Live at the Rainbow, 1981');
}

/** Waits until `locator`'s input holds a non-empty value, the prefill's mark. */
async function filled(page: Page, selector: string): Promise<void> {
  await page.waitForFunction((s) => (document.querySelector<HTMLInputElement>(s)?.value ?? '') !== '', selector, { timeout: WAIT_MS });
}

/**
 * The browser's log of every `create_submission` the page sends from
 * now on: each request body, parsed, and each submission id the server
 * answered, in the order the answers arrive.
 */
interface CreateLog {
  bodies: Record<string, unknown>[];
  ids: string[];
  /** The path each reserved file id names. */
  files: Map<string, string>;
}

function createLog(page: Page): CreateLog {
  const log: CreateLog = { bodies: [], ids: [], files: new Map() };
  const isCreate = (r: Request) => r.method() === 'POST' && r.url().endsWith('/api/v1/create_submission');
  page.on('request', (request) => {
    if (isCreate(request)) log.bodies.push(JSON.parse(request.postData() ?? 'null') as Record<string, unknown>);
  });
  page.on('response', async (response) => {
    if (!isCreate(response.request()) || !response.ok()) return;
    const body = (await response.json()) as { submission_id?: string; files?: { path: string; file_id: string }[] };
    if (typeof body.submission_id === 'string') log.ids.push(body.submission_id);
    for (const f of body.files ?? []) log.files.set(f.file_id, f.path);
  });
  return log;
}

/**
 * Holds every tus request `context` makes, so a row that proves the
 * create keeps its uploads open and sends no bytes: a real send would
 * finish a small file and free the member's slot mid-row, and its first
 * HEAD answers 404 for an upload not yet made.
 */
async function holdSends(context: BrowserContext): Promise<void> {
  await context.route('**/tus/**', () => {
    // Held until the context closes.
  });
}

/** Posts one `/api/v1` operation from the page, with its session; the status and the parsed answer. */
async function op(page: Page, kit: Kit, name: string, body: object): Promise<{ status: number; body: Record<string, unknown> }> {
  return page.evaluate(
    async ({ url, body }) => {
      const r = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      return { status: r.status, body: (await r.json()) as Record<string, unknown> };
    },
    { url: new URL(`api/v1/${name}`, kit.base).href, body }
  );
}

/**
 * Waits for the page to answer its uploads (the ready list gone), reads
 * each submission the log saw created back from the server, then
 * cancels it. The read-backs come in the order the page sent them.
 */
async function readBackAndCancel(page: Page, kit: Kit, log: CreateLog): Promise<Record<string, unknown>[]> {
  await readyHeading(page).waitFor({ state: 'detached', timeout: WAIT_MS });
  // Each answer's body is read in its own event handler, so the last id may land just after the list goes.
  for (let waited = 0; log.ids.length < log.bodies.length && waited < WAIT_MS; waited += 100) {
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  const read: Record<string, unknown>[] = [];
  for (const id of log.ids) {
    read.push((await op(page, kit, 'get_submission', { submission_id: id })).body);
    await op(page, kit, 'cancel_submission', { submission_id: id });
  }
  return read;
}

const json = (v: unknown): string => JSON.stringify(v);

/** Whether `got` holds every field of `want` at the same value. */
const matches = (got: Record<string, unknown> | undefined, want: Record<string, unknown>): boolean =>
  got !== undefined && Object.entries(want).every(([k, v]) => got[k] === v);

/** Every row this module reports, as `rendered_upload_test.go` lists them. */
export async function uploadRows(kit: Kit): Promise<void> {
  // A signed-in member opens the page: it boots with its title.
  await guardedRow(kit, 'upload/boots', async (context) => {
    await kit.signIn(context, 'member');
    const arrival = await kit.visit(context, 'upload');
    const shown = await showsHeading(arrival.page, UPLOAD_TITLE);
    const title = await arrival.page.title();
    const want = pageTitle(UPLOAD_TITLE, kit.siteName);
    const header = await arrival.page.locator('.site-header').count();
    return {
      fixture: arrival.status === 200,
      property: shown && title === want && header === 1,
      detail: `status ${arrival.status}; heading shown ${shown}; title ${JSON.stringify(title)}, want ${JSON.stringify(want)}; headers ${header}`
    };
  });

  // A visitor with no session asks for the page: the member gate sends
  // them to the sign-in page with a 303, before any document loads.
  await guardedRow(kit, 'upload/signed-out', async (context) => {
    const cookies = await context.cookies();
    const arrival = await kit.visit(context, 'upload');
    const shown = await showsHeading(arrival.page, kit.siteName);
    const fromURL = new URL('upload', kit.base).href;
    const wantURL = new URL('login', kit.base).href;
    const hop = arrival.redirect;
    return {
      fixture: cookies.length === 0,
      property:
        hop !== null && hop.url === fromURL && hop.status === 303 && arrival.page.url() === wantURL && arrival.status === 200 && shown,
      detail: `cookies before ${cookies.length}; redirect ${JSON.stringify(hop)}; landed on ${arrival.page.url()} (${arrival.status}), want ${wantURL}; sign-in heading shown ${shown}`
    };
  });

  // Upload with the source question unanswered: nothing is sent, the
  // question shows its error, its radio group is invalid and described
  // by the error, and focus lands on the group's first radio.
  await guardedRow(kit, 'upload/source-required', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('Pressure Drop.flac')]);
    await page.getByRole('button', { name: READY.uploadOne, exact: true }).click();
    const error = page.getByText(SOURCE.required, { exact: true });
    const shown = await error.waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    const group = await page.locator('[role="radiogroup"]').evaluate((g) => ({
      invalid: g.getAttribute('aria-invalid'),
      describedBy: g.getAttribute('aria-describedby') ?? '',
      errorId: document.querySelector('#source-error')?.id ?? ''
    }));
    const focused = await page.evaluate(() => {
      const el = document.activeElement as HTMLInputElement | null;
      return el?.type === 'radio' && el.name === 'source' && el.closest('[role="radiogroup"]')?.querySelector('input') === el;
    });
    return {
      fixture: ok,
      property: shown && group.invalid === 'true' && group.describedBy.split(' ').includes('source-error') && focused && sent.bodies.length === 0,
      detail: `${detail}; error shown ${shown}; group ${json(group)}; first radio focused ${focused}; creates sent ${sent.bodies.length}`
    };
  });

  // A batch of two, both to Unlisted music: loose FLACs and a .zip. The
  // batch answers "Paid download" with a store link; the .zip takes its
  // own source through "Choose a different source". Each request carries
  // its own answer, and the server stores each.
  await guardedRow(kit, 'upload/create', async (context) => {
    await holdSends(context);
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [
      flacFile('01.flac', { ARTIST: 'The Congos', ALBUM: 'Heart of the Congos' }),
      flacFile('02.flac'),
      { name: 'Two Sevens Clash.zip', mimeType: 'application/zip', buffer: Buffer.from('PK\u0005\u0006' + '\u0000'.repeat(18)) }
    ]);
    const rows = page.locator('#ready-heading ~ fieldset ul > li');
    const count = await rows.count();
    for (let n = 0; n < count; n++) await rows.nth(n).locator('select').selectOption('unlisted');
    await page.waitForFunction(() => Array.from(document.querySelectorAll<HTMLInputElement>('main input[id$="-artist"]')).some((i) => i.value === 'The Congos'), undefined, { timeout: WAIT_MS });
    const zipRow = rows.filter({ hasText: 'Two Sevens Clash.zip' });
    await zipRow.getByRole('button', { name: `${READY.more} Two Sevens Clash.zip` }).click();
    await zipRow.getByRole('button', { name: READY.differentSource }).click();
    await zipRow.locator('input[type="radio"][value="cd"]').check();
    const zipNames = page.getByRole('group', { name: /Unlisted music.*Two Sevens Clash\.zip/ });
    await zipNames.getByLabel('Artist').fill('Culture');
    await answer(page, 'bought');
    await page.locator('#source-store').fill('https://shop.example.test/heart-of-the-congos');
    const label = `${READY.uploadLead}2${READY.albums}`;
    await page.getByRole('button', { name: label, exact: true }).click();
    const read = await readBackAndCancel(page, kit, sent);
    const [loose, zip] = sent.bodies;
    const wantLoose = {
      source: 'bought',
      store_url: 'https://shop.example.test/heart-of-the-congos',
      route: 'unlisted',
      container: 'files',
      entered_artist: 'The Congos',
      entered_album: 'Heart of the Congos'
    };
    const wantZip = { source: 'cd', route: 'unlisted', container: 'zip', entered_artist: 'Culture', entered_album: 'Two Sevens Clash' };
    const stored = read.map((r) => ({ source: r.source, route: r.route, artist: r.artist, album: r.album }));
    const storedOK =
      read.length === 2 &&
      matches(read[0], { source: 'bought', route: 'unlisted', artist: 'The Congos' }) &&
      matches(read[1], { source: 'cd', route: 'unlisted', artist: 'Culture' });
    return {
      fixture: ok && count === 2,
      property: sent.bodies.length === 2 && matches(loose, wantLoose) && matches(zip, wantZip) && zip.store_url === undefined && storedOK,
      detail: `${detail}; rows ${count}; sent ${json(sent.bodies)}; stored ${json(stored)}`
    };
  });

  // One album to Unlisted music, its names prefilled from the tags and
  // then changed: the request and the stored submission carry the
  // member's literals, the year as a number and the kind as its wire value.
  await guardedRow(kit, 'upload/create-unlisted', async (context) => {
    await holdSends(context);
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('01 Inglan Is a Bitch.flac', { ARTIST: 'LKJ', ALBUM: 'Rainbow 81' }), flacFile('02 Sonny’s Lettah.flac')]);
    await kindSelect(page).selectOption('unlisted');
    await filled(page, 'main input[id$="-artist"]');
    await page.getByLabel(/^Artist/).fill('Linton Kwesi Johnson');
    await page.getByLabel(/^Album/).fill('Live at the Rainbow, 1981');
    await page.getByLabel(/^Year/).fill('1981');
    await enteredKind(page).selectOption({ label: 'Live' });
    await answer(page, 'own_recording');
    await page.getByRole('button', { name: READY.uploadOne, exact: true }).click();
    const [read] = await readBackAndCancel(page, kit, sent);
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    const body = sent.bodies[0] ?? {};
    const want = { route: 'unlisted', source: 'own_recording', entered_artist: 'Linton Kwesi Johnson', entered_album: 'Live at the Rainbow, 1981', entered_year: 1981, entered_kind: 'live', verdict_unit: 'album' };
    const sentOK = matches(body, want);
    const storedOK = matches(read, { route: 'unlisted', artist: 'Linton Kwesi Johnson', album: 'Live at the Rainbow, 1981', source: 'own_recording', entered_kind: 'live' });
    return {
      fixture: ok,
      property: sent.bodies.length === 1 && sentOK && storedOK && focused === 'upload-choose',
      detail: `${detail}; sent ${json(sent.bodies)}; stored ${json(read && { route: read.route, artist: read.artist, album: read.album, source: read.source, entered_kind: read.entered_kind })}; focus after on #${focused}`
    };
  });

  // The kind shows Album with nothing picked, and the request and the
  // stored submission then carry no kind at all.
  await guardedRow(kit, 'upload/kind-default', async (context) => {
    await holdSends(context);
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('01 Inglan Is a Bitch.flac', { ARTIST: 'Linton Kwesi Johnson', ALBUM: 'Rainbow 81' })]);
    await kindSelect(page).selectOption('unlisted');
    await filled(page, 'main input[id$="-artist"]');
    const shown = await enteredKind(page).locator('option:checked').innerText();
    const offered = await enteredKind(page).locator('option').allInnerTexts();
    await answer(page, 'own_recording');
    await page.getByRole('button', { name: READY.uploadOne, exact: true }).click();
    const [read] = await readBackAndCancel(page, kit, sent);
    const body = sent.bodies[0] ?? {};
    return {
      fixture: ok && body.route === 'unlisted' && read?.route === 'unlisted' && read.album === 'Rainbow 81',
      property:
        shown === 'Album' &&
        offered.join('|') === 'Album|EP|Single|Live|Compilation|Mixtape|DJ mix|Soundtrack|Remixes|Demo|Spoken word' &&
        sent.bodies.length === 1 &&
        !('entered_kind' in body) &&
        read !== undefined &&
        !('entered_kind' in read),
      detail: `${detail}; shows ${json(shown)} of ${json(offered)}; sent ${json(sent.bodies)}; stored route ${json(read?.route)}, kind ${json(read?.entered_kind)}`
    };
  });

  for (const width of FORM_WIDTHS) {
    await guardedRow(kit, `upload/unlisted-form-${width}`, async (context) => {
      const { page, ok, detail } = await openUpload(kit, context);
      await pick(page, [flacFile('01 Inglan Is a Bitch.flac', { ARTIST: 'Linton Kwesi Johnson', ALBUM: 'Rainbow 81' })]);
      await kindSelect(page).selectOption('unlisted');
      await filled(page, 'main input[id$="-artist"]');
      const form = await captureForm(page, page, 'unlisted', width);
      await enteredKind(page).selectOption({ label: 'Compilation' });
      await captureScene(page, FORM_DIR, `unlisted-kind-${width}`);
      return { fixture: ok, property: form.holds, detail: `${detail}; ${form.detail}` };
    });
  }

  // A kind picked as Unlisted music goes no further once the album turns
  // into separate tracks: no field shows it and the request leaves it out.
  await guardedRow(kit, 'upload/kind-not-for-tracks', async (context) => {
    await holdSends(context);
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('01.flac', { ARTIST: 'Desmond Dekker', TITLE: 'Israelites' }), flacFile('02.flac', { ARTIST: 'Toots', TITLE: 'Pressure Drop' })]);
    await kindSelect(page).selectOption('unlisted');
    await enteredKind(page).selectOption({ label: 'Live' });
    const before = await enteredKind(page).count();
    await kindSelect(page).selectOption('tracks');
    await filled(page, 'main input[id$="-title-1"]');
    const drawn = await enteredKind(page).count();
    await answer(page, 'gift');
    await page.getByRole('button', { name: `${READY.uploadLead}2${READY.tracks}`, exact: true }).click();
    const [read] = await readBackAndCancel(page, kit, sent);
    const body = sent.bodies[0] ?? {};
    return {
      fixture: ok && before === 1 && body.verdict_unit === 'track' && read?.verdict_unit === 'track',
      property: drawn === 0 && sent.bodies.length === 1 && !json(body).includes('entered_kind'),
      detail: `${detail}; Kind fields ${before} as unlisted, ${drawn} as tracks; sent ${json(sent.bodies)}`
    };
  });

  // Separate tracks: each track's names fill from its tags or its file
  // name, one is changed, and each file carries its names. The request
  // names no route, and the server files the tracks under Unlisted music.
  await guardedRow(kit, 'upload/create-tracks', async (context) => {
    await holdSends(context);
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('01.flac', { ARTIST: 'Desmond Dekker', TITLE: 'Israelites' }), flacFile('02 Toots and the Maytals - Pressure Drop.flac')]);
    await kindSelect(page).selectOption('tracks');
    await filled(page, 'main input[id$="-title-1"]');
    await page.locator('main input[id$="-title-0"]').fill('Israelites (single)');
    await answer(page, 'gift');
    await page.getByRole('button', { name: `${READY.uploadLead}2${READY.tracks}`, exact: true }).click();
    const [read] = await readBackAndCancel(page, kit, sent);
    const body = sent.bodies[0] ?? {};
    const files = (body.files ?? []) as Record<string, unknown>[];
    const want = [
      { path: '01.flac', entered_artist: 'Desmond Dekker', entered_title: 'Israelites (single)' },
      { path: '02 Toots and the Maytals - Pressure Drop.flac', entered_artist: 'Toots and the Maytals', entered_title: 'Pressure Drop' }
    ];
    const sentOK =
      body.verdict_unit === 'track' &&
      body.route === '' &&
      body.source === 'gift' &&
      want.every((w, i) => matches(files[i], w));
    const storedFiles = ((read?.files ?? []) as Record<string, unknown>[]).map((f) => ({ path: f.path, artist: f.entered_artist, title: f.entered_title }));
    const storedOK =
      read?.route === 'unlisted' &&
      want.every((w) => storedFiles.some((f) => f.path === w.path && f.artist === w.entered_artist && f.title === w.entered_title));
    return {
      fixture: ok,
      property: sent.bodies.length === 1 && sentOK && storedOK,
      detail: `${detail}; sent ${json(sent.bodies)}; stored route ${json(read?.route)}, files ${json(storedFiles)}`
    };
  });

  // The real ChoiceGroup: a chosen answer shows its check and takes the
  // primary tint, and the arrow keys move the choice within the group.
  await guardedRow(kit, 'upload/choice-group', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    await pick(page, [flacFile('Pressure Drop.flac')]);
    const group = page.locator('[role="radiogroup"][aria-labelledby="source-legend"]');
    const labels = group.locator('label.choice');
    const before = await labels.nth(0).evaluate((l) => getComputedStyle(l).backgroundColor);
    await answer(page, 'bought');
    const chosen = await labels.nth(0).evaluate((l) => ({
      checked: (l.querySelector('input') as HTMLInputElement).checked,
      check: getComputedStyle(l.querySelector('.choice-check') as Element).display,
      ground: getComputedStyle(l).backgroundColor
    }));
    const other = await labels.nth(1).evaluate((l) => getComputedStyle(l).backgroundColor);
    const otherCheck = await labels.nth(1).evaluate((l) => getComputedStyle(l.querySelector('.choice-check') as Element).display);
    await page.keyboard.press('ArrowDown');
    const moved = await page.evaluate(() => {
      const el = document.activeElement as HTMLInputElement | null;
      return { value: el?.value, checked: el?.checked === true };
    });
    const store = await page.locator('#source-store').count();
    return {
      fixture: ok,
      property:
        chosen.checked &&
        chosen.check !== 'none' &&
        otherCheck === 'none' &&
        chosen.ground !== before &&
        chosen.ground !== other &&
        moved.value === 'free_download' &&
        moved.checked &&
        store === 0,
      detail: `${detail}; unchosen ground ${before}; chosen ${json(chosen)}; neighbor ground ${other}, check ${otherCheck}; after ArrowDown ${json(moved)}; store field ${store}`
    };
  });

  // A dropped FLAC whose comments name an artist, an album, and a title
  // fills the forms with those literals; after "Start over", one with no
  // comments fills them from its file name.
  await guardedRow(kit, 'upload/prefill-from-tags', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    await dropOn(page, 'main h1', [dropFile(flacFile('track.flac', { ARTIST: 'Dawn Penn', ALBUM: 'No, No, No', TITLE: 'You Don’t Love Me', DATE: '1994-03-01' }))]);
    await readyHeading(page).waitFor({ timeout: WAIT_MS });
    const select = kindSelect(page);
    await select.selectOption('unlisted');
    await filled(page, 'main input[id$="-artist"]');
    const tagged = {
      artist: await page.getByLabel(/^Artist/).inputValue(),
      album: await page.getByLabel(/^Album/).inputValue(),
      year: await page.getByLabel(/^Year/).inputValue()
    };
    await select.selectOption('tracks');
    const taggedTitle = await page.locator('main input[id$="-title-0"]').inputValue();
    await page.getByRole('button', { name: READY.startOver }).click();
    await dropOn(page, 'main h1', [dropFile(flacFile('03 Phyllis Dillon - Perfidia.flac'))]);
    await readyHeading(page).waitFor({ timeout: WAIT_MS });
    await kindSelect(page).selectOption('tracks');
    await filled(page, 'main input[id$="-title-0"]');
    const named = {
      artist: await page.locator('main input[id$="-artist-0"]').inputValue(),
      title: await page.locator('main input[id$="-title-0"]').inputValue()
    };
    return {
      fixture: ok,
      property:
        tagged.artist === 'Dawn Penn' &&
        tagged.album === 'No, No, No' &&
        tagged.year === '1994' &&
        taggedTitle === 'You Don’t Love Me' &&
        named.artist === 'Phyllis Dillon' &&
        named.title === 'Perfidia',
      detail: `${detail}; from tags ${json(tagged)}, title ${json(taggedTitle)}; from the file name ${json(named)}`
    };
  });

  // Under an iPhone's user agent: "Choose from Files", its hint, the
  // intro's iPhone line, and no folder button or folder input.
  await guardedRow(kit, 'upload/ios-choose-from-files', async () => {
    const context = await kit.browser.newContext({ userAgent: IPHONE_UA, viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
    try {
      const { page, ok, detail } = await openUpload(kit, context);
      const choose = await page.getByRole('button', { name: IOS.choose, exact: true }).count();
      const hint = await page.getByText(IOS.hintLead.trim()).count();
      const intro = await page.getByText(INTRO_IOS.lead.trim()).count();
      const folderButton = await page.getByRole('button', { name: DROP.chooseFolder }).count();
      const folderInput = await page.locator('input[webkitdirectory]').count();
      const desktopFiles = await page.getByRole('button', { name: DROP.chooseFiles, exact: true }).count();
      return {
        fixture: ok,
        property: choose === 1 && hint === 1 && intro === 1 && folderButton === 0 && folderInput === 0 && desktopFiles === 0,
        detail: `${detail}; Choose from Files ${choose}; hint ${hint}; intro line ${intro}; folder buttons ${folderButton}, inputs ${folderInput}; desktop Choose files ${desktopFiles}`
      };
    } finally {
      await context.close();
    }
  });

  // The picker keeps FLAC files and .zip files, several at a time.
  await guardedRow(kit, 'upload/accept-list', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    const input = await page.locator('#upload-files').evaluate((i: HTMLInputElement) => ({ type: i.type, accept: i.accept, multiple: i.multiple }));
    return {
      fixture: ok,
      property: input.type === 'file' && input.accept === '.flac,.zip' && input.multiple,
      detail: `${detail}; input ${json(input)}`
    };
  });

  // W6.10's single-pointer path: a real file input sits in the page, and
  // each button opens the browser's own picker through it.
  await guardedRow(kit, 'upload/file-input-present', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    const inputs = await page.locator('input[type="file"]').count();
    const files = page.waitForEvent('filechooser', { timeout: WAIT_MS });
    await page.getByRole('button', { name: DROP.chooseFiles, exact: true }).click();
    const filesChooser = await files;
    const filesId = await filesChooser.element().evaluate((i) => (i as HTMLInputElement).id);
    const folder = page.waitForEvent('filechooser', { timeout: WAIT_MS });
    await page.getByRole('button', { name: DROP.chooseFolder, exact: true }).click();
    const folderChooser = await folder;
    const folderId = await folderChooser.element().evaluate((i) => (i as HTMLInputElement).id);
    return {
      fixture: ok,
      property: inputs === 2 && filesId === 'upload-files' && filesChooser.isMultiple() && folderId === 'upload-folder',
      detail: `${detail}; file inputs ${inputs}; Choose files opens #${filesId} (multiple ${filesChooser.isMultiple()}); Choose a folder opens #${folderId}`
    };
  });

  // "Add to" stays hidden while one collection can be picked: the only
  // selects on the page are each album's "Add as".
  await guardedRow(kit, 'upload/no-collection-picker', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    await pick(page, [flacFile('a.flac'), { name: 'b.zip', mimeType: 'application/zip', buffer: Buffer.from('PK') }]);
    const selects = await page.locator('main select').evaluateAll((list) => list.map((s) => s.getAttribute('aria-label') ?? ''));
    const addTo = await page.getByText('Add to', { exact: true }).count();
    const answers = await page.locator('main select').first().locator('option').allTextContents();
    return {
      fixture: ok,
      property: selects.length === 2 && selects.every((l) => l.endsWith(`: ${READY.addAs}`)) && addTo === 0 && answers.join('|') === [KINDS.album, KINDS.unlisted, KINDS.tracks].join('|'),
      detail: `${detail}; selects ${json(selects)}; "Add to" ${addTo}; first select's answers ${json(answers)}`
    };
  });

  // The drop target's states (W7.19): idle; a file drag shows the cover;
  // leaving a child keeps it (the dragleave trap); leaving the page hides
  // it; a text drag shows nothing and its drop changes nothing; a file
  // dropped outside the dashed target, on the title, is taken, and the
  // browser stays on the page.
  await guardedRow(kit, 'upload/drop-states', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    const cover = page.locator('.drag-cover');
    const file = [dropFile(flacFile('Perfidia.flac'))];
    const idle = await cover.count();
    await drag(page, 'main', ['dragenter'], file);
    const over = await cover.isVisible();
    const coverText = await cover.textContent();
    await drag(page, 'main h1', ['dragenter'], file);
    await drag(page, 'main', ['dragleave'], file, '', 'main h1');
    const trapped = await cover.isVisible();
    await drag(page, 'main h1', ['dragleave'], file);
    const left = await cover.count();
    await drag(page, 'main', ['dragenter', 'dragover'], [], 'some text');
    const textCover = await cover.count();
    await drag(page, 'main', ['drop'], [], 'some text');
    const textList = await readyHeading(page).count();
    const url = page.url();
    await dropOn(page, 'main h1', file);
    const taken = await readyHeading(page).waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    const name = await page.locator('#ready-heading ~ fieldset ul li p').first().textContent();
    const afterCover = await cover.count();
    return {
      fixture: ok && idle === 0,
      property: over && coverText?.trim() === DROP.cover && trapped && left === 0 && textCover === 0 && textList === 0 && taken && name === 'Perfidia' && afterCover === 0 && page.url() === url,
      detail: `${detail}; idle cover ${idle}; over ${over} (${json(coverText)}); after leaving a child ${trapped}; after leaving ${left}; text drag cover ${textCover}, list after its drop ${textList}; file dropped on the title taken ${taken} as ${json(name)}, cover after ${afterCover}; url kept ${page.url() === url}`
    };
  });

  // Focus never drops to the page: Remove moves it to the next row's
  // menu button, and Start over to the picker button.
  await guardedRow(kit, 'upload/remove-focus', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    await pick(page, [flacFile('Perfidia.flac'), { name: 'Two Sevens Clash.zip', mimeType: 'application/zip', buffer: Buffer.from('PK') }]);
    const rows = page.locator('#ready-heading ~ fieldset ul > li');
    const count = await rows.count();
    await rows.first().locator('button[aria-expanded]').click();
    await page.getByRole('button', { name: READY.remove, exact: true }).click();
    const afterRemove = await page.evaluate(() => {
      const el = document.activeElement;
      return { tag: el?.tagName ?? '', label: el?.getAttribute('aria-label') ?? '' };
    });
    const left = await rows.count();
    await page.getByRole('button', { name: READY.startOver, exact: true }).click();
    const afterStartOver = await page.evaluate(() => document.activeElement?.id ?? '');
    return {
      fixture: ok && count === 2,
      property: left === 1 && afterRemove.tag === 'BUTTON' && afterRemove.label === `${READY.more} Two Sevens Clash.zip` && afterStartOver === 'upload-choose',
      detail: `${detail}; rows ${count} then ${left}; focus after Remove ${json(afterRemove)}; after Start over #${afterStartOver}`
    };
  });

  // A row menu's items are 44px with their text centered, and its panel
  // prints as a raised object, in both schemes.
  await guardedRow(kit, 'upload/menu-geometry', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    await pick(page, [flacFile('Perfidia.flac'), { name: 'Two Sevens Clash.zip', mimeType: 'application/zip', buffer: Buffer.from('PK') }]);
    const trigger = page.getByRole('button', { name: `${READY.more} Two Sevens Clash.zip` });
    const collapsed = await trigger.getAttribute('aria-expanded');
    await trigger.click();
    const expanded = await trigger.getAttribute('aria-expanded');
    const panel = page.locator('ul.menu-panel');
    await panel.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)));
    const found: string[] = [];
    let good = collapsed === 'false' && expanded === 'true';
    let count = 0;
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      const items = await panel.locator('li > button').evaluateAll((buttons) =>
        buttons.map((button) => {
          const box = button.getBoundingClientRect();
          const range = document.createRange();
          range.selectNodeContents(button);
          const text = range.getBoundingClientRect();
          return { height: box.height, above: text.top - box.top, below: box.bottom - text.bottom };
        })
      );
      const frame = await printedFrame(panel);
      count = items.length;
      good = good && frame.ok && items.every((i) => i.height >= 44 && i.height < 45 && Math.abs(i.above - i.below) <= 2);
      found.push(`${scheme}: ${items.map((i) => `${i.height}px, text ${i.above.toFixed(1)} above and ${i.below.toFixed(1)} below`).join('; ')}; ${frame.detail}`);
    }
    await page.keyboard.press('Escape');
    const closed = (await panel.count()) === 0;
    const focused = await trigger.evaluate((el) => el === document.activeElement);
    await trigger.click();
    await page.locator('#ready-heading').click();
    const closedOutside = (await panel.count()) === 0;
    // Opening another row's menu closes this one, and so does tabbing out.
    await trigger.click();
    await page.getByRole('button', { name: `${READY.more} Perfidia` }).click();
    const oneAtATime = (await panel.count()) === 1 && (await trigger.getAttribute('aria-expanded')) === 'false';
    for (let n = 0; n < 3; n++) await page.keyboard.press('Tab');
    const closedByTab = (await panel.count()) === 0;
    return {
      fixture: ok && count === 2,
      property: good && closed && focused && closedOutside && oneAtATime && closedByTab,
      detail: `${detail}; aria-expanded ${collapsed} then ${expanded}; ${found.join(' | ')}; after Escape closed ${closed}, focus on the button ${focused}; closed by an outside click ${closedOutside}, by another menu ${oneAtATime}, by Tab ${closedByTab}`
    };
  });

  // An upload row's words start 16px past its sleeve, and its panel runs
  // from under the sleeve to the row's end, at every width.
  await guardedRow(kit, 'upload/row-indent', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE);
    const cleared = await clearOpen(page, kit);
    const log = createLog(page);
    await holdSends(context);
    await uploadUnlisted(page, [flacFile('01 Cherry Oh Baby.flac')], 'Eric Donaldson', 'Cherry Oh Baby');
    await createsAnswered(page, log, 1);
    const id = log.ids[0] ?? '';
    // Reloaded, the page holds no bytes, so the row is paused and carries a panel.
    await page.reload({ waitUntil: 'load' });
    const row = page.locator(`#upload-${id}`);
    const panel = row.locator('.row-panel');
    await panel.waitFor({ timeout: WAIT_MS });
    const found: string[] = [];
    let good = true;
    for (const width of [390, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      const rowBox = await row.boundingBox();
      const panelBox = await panel.boundingBox();
      const rowLeft = rowBox?.x ?? NaN;
      const text = ((await row.getByText('Cherry Oh Baby', { exact: true }).boundingBox())?.x ?? NaN) - rowLeft;
      const left = (panelBox?.x ?? NaN) - rowLeft;
      const right = rowLeft + (rowBox?.width ?? NaN) - ((panelBox?.x ?? NaN) + (panelBox?.width ?? NaN));
      good = good && Math.abs(text - TEXT_LEFT) < 0.5 && Math.abs(left - BAR_SPACE) < 0.5 && Math.abs(right) < 0.5;
      found.push(`${width}px: text ${text.toFixed(1)}, panel ${left.toFixed(1)} from the left and ${right.toFixed(1)} from the right`);
    }
    await op(page, kit, 'cancel_submission', { submission_id: id });
    return {
      fixture: ok && id !== '',
      property: good && unexpected.length === 0,
      detail: `${detail}; cleared ${cleared}; ${found.join('; ')}; console ${json(unexpected)}`
    };
  });

  // A limit is no refusal of the files: with the member's three open
  // uploads taken by the first three albums, the fourth is answered 409
  // and stays on the list, under the reason's own words.
  await guardedRow(kit, 'upload/limit-keeps-album', async (context) => {
    await holdSends(context);
    const { page, ok, detail, unexpected } = await openUntracked(kit, context);
    const sent = createLog(page);
    const zip = (name: string): Payload => ({ name, mimeType: 'application/zip', buffer: Buffer.from('PK') });
    await pick(page, ['The Congos - Heart of the Congos.zip', 'Culture - Two Sevens Clash.zip', 'Junior Murvin - Police and Thieves.zip', 'Max Romeo - War Ina Babylon.zip'].map(zip));
    const selects = kindSelect(page);
    const count = await selects.count();
    for (let n = 0; n < count; n++) await selects.nth(n).selectOption('unlisted');
    await answer(page, 'bought');
    await page.getByRole('button', { name: `${READY.uploadLead}4${READY.albums}`, exact: true }).click();
    const warning = page.locator('main .alert-warning');
    const shown = await warning.waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    const text = shown ? ((await warning.textContent()) ?? '').trim() : '';
    const left = await page.locator('#ready-heading ~ fieldset ul > li').allTextContents();
    const refusal = await page.locator('#upload-refused').count();
    for (const id of sent.ids) await op(page, kit, 'cancel_submission', { submission_id: id });
    return {
      fixture: ok && count === 4,
      property:
        sent.bodies.length === 4 && sent.ids.length === 3 && shown && text !== '' && left.length === 1 && left[0].includes('Max Romeo') && refusal === 0 && unexpected.length === 0,
      detail: `${detail}; albums ${count}; sent ${sent.bodies.length}, created ${sent.ids.length}; warning ${json(text)}; left on the list ${json(left)}; refusal alert ${refusal}; console errors past the refusals ${json(unexpected)}`
    };
  });

  // The server's name rule holds on every track before sending: a tab in
  // the second track's title is refused at that track's own field.
  await guardedRow(kit, 'upload/track-name-rule', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('01 Dawn Penn - No No No.flac'), flacFile('02 Phyllis Dillon - Perfidia.flac')]);
    await kindSelect(page).selectOption('tracks');
    await filled(page, 'main input[id$="-title-1"]');
    await page.locator('main input[id$="-title-1"]').fill('Perfidia\tlive');
    await answer(page, 'gift');
    await page.getByRole('button', { name: `${READY.uploadLead}2${READY.tracks}`, exact: true }).click();
    const marks = await page.evaluate(() => ({
      first: document.querySelector('main input[id$="-title-0"]')?.getAttribute('aria-invalid') ?? null,
      second: document.querySelector('main input[id$="-title-1"]')?.getAttribute('aria-invalid') ?? null,
      focused: document.activeElement?.id ?? ''
    }));
    const line = await page.getByText(API_DETAILS.invalid_entered_title, { exact: true }).count();
    return {
      fixture: ok,
      property: marks.first === null && marks.second === 'true' && marks.focused.endsWith('-title-1') && line === 1 && sent.bodies.length === 0,
      detail: `${detail}; marks ${json(marks)}; error lines ${line}; creates sent ${sent.bodies.length}`
    };
  });

  // A store link the server would refuse is caught at its own field
  // before any album is sent, once for the batch.
  await guardedRow(kit, 'upload/store-link-rule', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('LKJ - Rainbow.flac'), { name: 'Culture - Two Sevens Clash.zip', mimeType: 'application/zip', buffer: Buffer.from('PK') }]);
    const selects = kindSelect(page);
    for (let n = 0; n < (await selects.count()); n++) await selects.nth(n).selectOption('unlisted');
    await answer(page, 'bought');
    await page.locator('#source-store').fill('shop.example.test/album');
    await page.getByRole('button', { name: `${READY.uploadLead}2${READY.albums}`, exact: true }).click();
    const lines = await page.getByText(API_DETAILS.store_url, { exact: true }).count();
    const mark = await page.locator('#source-store').getAttribute('aria-invalid');
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    // A capital scheme, as a phone keyboard types it, which the server refuses.
    await page.locator('#source-store').fill('Https://shop.example.test/album');
    await page.getByRole('button', { name: `${READY.uploadLead}2${READY.albums}`, exact: true }).click();
    const capital = await page.getByText(API_DETAILS.store_url, { exact: true }).count();
    return {
      fixture: ok,
      property: lines === 1 && mark === 'true' && focused === 'source-store' && capital === 1 && sent.bodies.length === 0,
      detail: `${detail}; store errors shown ${lines}; aria-invalid ${mark}; focused #${focused}; capital-scheme errors ${capital}; creates sent ${sent.bodies.length}`
    };
  });

  // A refused manifest (#228's twin is proved in Go): three MP3s sent to
  // Unlisted music come back as not FLAC, and the page says so in the
  // deck's words with the reason's own next step, with the list gone.
  await guardedRow(kit, 'upload/refused-manifest', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context);
    await arrangeWrongFiles(page);
    const alert = page.locator('#upload-refused');
    const shown = await alert.waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    const text = shown ? ((await alert.textContent()) ?? '') : '';
    const list = await readyHeading(page).count();
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    return {
      fixture: ok,
      property:
        shown && text.includes(`3 of these files aren’t FLAC, and the ${kit.siteName} library accepts only lossless FLAC.`) && text.includes(WRONG.next) && list === 0 && focused === 'upload-refused' && unexpected.length === 0,
      detail: `${detail}; alert shown ${shown}: ${json(text)}; ready list ${list}; focus on #${focused}; console errors past the refusal ${json(unexpected)}`
    };
  });

  // A refused name lands at its field: a year the server's rule refuses
  // is caught before sending, with the deck's line for it.
  await guardedRow(kit, 'upload/name-error', async (context) => {
    const { page, ok, detail } = await openUpload(kit, context);
    const sent = createLog(page);
    await pick(page, [flacFile('Perfidia.flac')]);
    await kindSelect(page).selectOption('unlisted');
    await filled(page, 'main input[id$="-album"]');
    await page.getByLabel(/^Artist/).fill('');
    await page.getByLabel(/^Year/).fill('81');
    await answer(page, 'other');
    await page.getByRole('button', { name: READY.uploadOne, exact: true }).click();
    const artistError = await page.getByText(API_DETAILS.blank_entered_artist, { exact: true }).count();
    const yearError = await page.getByText(API_DETAILS.entered_year, { exact: true }).count();
    const focused = await page.evaluate(() => (document.activeElement as HTMLElement | null)?.id ?? '');
    return {
      fixture: ok,
      property: artistError === 1 && yearError === 1 && focused.endsWith('-artist') && sent.bodies.length === 0,
      detail: `${detail}; artist error ${artistError}; year error ${yearError}; focused #${focused}; creates sent ${sent.bodies.length}`
    };
  });
  await sendingRows(kit);
  await verdictRows(kit);
  await catalogRows(kit);
}

/** Three MP3s as one album to Unlisted music, named, from a paid download, then Upload. */
async function arrangeWrongFiles(page: Page): Promise<void> {
  const mp3 = (name: string): Payload => ({ name, mimeType: 'audio/mpeg', buffer: Buffer.from('ID3') });
  await pick(page, [mp3('01 Funky Kingston.mp3'), mp3('02 Pressure Drop.mp3'), mp3('03 Time Tough.mp3')]);
  await kindSelect(page).selectOption('unlisted');
  await page.getByLabel(/^Artist/).fill('Toots and the Maytals');
  await page.getByLabel(/^Album/).fill('Funky Kingston');
  await answer(page, 'bought');
  await page.getByRole('button', { name: READY.uploadOne, exact: true }).click();
  await page.locator('#upload-refused').waitFor({ timeout: WAIT_MS });
}

/** A capture's arrangement: open the page, then stand the scene up in it. */
function scene(id: string, build: (page: Page) => Promise<string>): PageCapture {
  return {
    id,
    async arrange(context, kit) {
      const opened = await openUpload(kit, context);
      if (!opened.ok) return opened;
      const detail = await build(opened.page);
      return { page: opened.page, ok: true, detail: `${opened.detail}; ${detail}` };
    }
  };
}

/** The tracks of the `separate-tracks` scene, as the mockup names them. */
const SINGLES = [
  ['Desmond Dekker', 'Israelites'],
  ['Toots & the Maytals', 'Pressure Drop'],
  ['Dawn Penn', 'You Don’t Love Me (No, No, No)']
];

/**
 * The page's own capture-matrix states, as `rendered_upload_test.go`
 * lists them, each a scene of the uploader mockup: `first-visit`,
 * `drag-over`, `wrong-files`, `before-upload`, `unlisted-at-selection`,
 * and `separate-tracks`. Each answers the source question "Paid
 * download", as every mockup scene with a list does.
 */
const readyCaptures: PageCapture[] = [
  scene('upload-first-visit', async (page) => {
    await page.locator('main .film img').evaluate((img: HTMLImageElement) => img.decode());
    return 'empty state photo decoded';
  }),
  scene('upload-drag-over', async (page) => {
    await page.locator('main .film img').evaluate((img: HTMLImageElement) => img.decode());
    await drag(page, 'main', ['dragenter', 'dragover'], [dropFile(flacFile('a.flac'))]);
    await page.locator('.drag-cover').waitFor({ timeout: WAIT_MS });
    return 'a file drag over the page';
  }),
  {
    id: 'upload-wrong-files',
    async arrange(context, kit) {
      const opened = await openUntracked(kit, context);
      if (!opened.ok) return opened;
      await arrangeWrongFiles(opened.page);
      return {
        page: opened.page,
        ok: opened.unexpected.length === 0,
        detail: `${opened.detail}; three MP3s refused; console errors past the refusal ${json(opened.unexpected)}`
      };
    }
  },
  scene('upload-before-upload', async (page) => {
    await pickLoose(page, 'Heart of the Congos', 10);
    await page.setInputFiles('#upload-files', [{ name: 'Two Sevens Clash.zip', mimeType: 'application/zip', buffer: Buffer.from('PK') }]);
    await page.locator('#ready-heading ~ fieldset ul > li').nth(1).waitFor({ timeout: WAIT_MS });
    await answer(page, 'bought');
    return 'loose files and a .zip picked';
  }),
  scene('upload-unlisted', async (page) => {
    await fillUnlisted(page);
    await answer(page, 'bought');
    return 'one album of loose files as Unlisted music';
  }),
  scene('upload-unlisted-kind', async (page) => {
    await fillUnlisted(page);
    await page.getByLabel(/^Year/).fill('1981');
    await enteredKind(page).selectOption({ label: 'Compilation' });
    await answer(page, 'bought');
    return 'one album as Unlisted music with its kind picked';
  }),
  scene('upload-tracks', async (page) => {
    await pick(
      page,
      SINGLES.map(([artist, title], n) => flacFile(n === 0 ? 'Rocksteady singles.flac' : `0${n + 1}.flac`, { ARTIST: artist, TITLE: title }))
    );
    await kindSelect(page).selectOption('tracks');
    await filled(page, 'main input[id$="-title-2"]');
    await answer(page, 'bought');
    return 'three loose files as separate tracks';
  })
];

// ---------------------------------------------------------------------
// "Your uploads": the bytes in flight.

/** How long a real upload has to reach the state a row waits for. */
const SEND_MS = 30_000;

/** The CRC-8 a FLAC frame header ends with (polynomial 0x07). */
function crc8(bytes: Uint8Array): number {
  let c = 0;
  for (const b of bytes) {
    c ^= b;
    for (let i = 0; i < 8; i++) c = c & 0x80 ? ((c << 1) ^ 0x07) & 0xff : (c << 1) & 0xff;
  }
  return c;
}

/** The CRC-16 a FLAC frame ends with (polynomial 0x8005). */
function crc16(bytes: Uint8Array): number {
  let c = 0;
  for (const b of bytes) {
    c ^= b << 8;
    for (let i = 0; i < 8; i++) c = c & 0x8000 ? ((c << 1) ^ 0x8005) & 0xffff : (c << 1) & 0xffff;
  }
  return c;
}

/**
 * A FLAC file the server's gate accepts: 44.1 kHz, 16-bit mono,
 * STREAMINFO with no MD5 and no total (both optional), a Vorbis comment
 * block with `tags`, and four 4,096-sample frames of an `hz` tone, each
 * a verbatim subframe, so every byte is placed here and the decoder reads
 * it as written. Two files with one tone are the same music to the library.
 */
export function decodableFlac(tags: Record<string, string>, hz = 440): Buffer {
  const BLOCK = 4096;
  const RATE = 44100;
  const header = (last: boolean, type: number, length: number): Buffer =>
    Buffer.from([(last ? 0x80 : 0) | type, (length >> 16) & 0xff, (length >> 8) & 0xff, length & 0xff]);
  const streaminfo = Buffer.alloc(34);
  streaminfo.writeUInt16BE(BLOCK, 0);
  streaminfo.writeUInt16BE(BLOCK, 2);
  // The rate's 20 bits, then channels less one (0), then bits less one (15) across two bytes.
  streaminfo[10] = (RATE >> 12) & 0xff;
  streaminfo[11] = (RATE >> 4) & 0xff;
  streaminfo[12] = ((RATE & 0xf) << 4) | (15 >> 4);
  streaminfo[13] = (15 & 0xf) << 4;
  const u32 = (n: number): Buffer => {
    const b = Buffer.alloc(4);
    b.writeUInt32LE(n);
    return b;
  };
  const vendor = Buffer.from('dubplate rendered');
  const comments = Object.entries(tags).map(([k, v]) => Buffer.from(`${k}=${v}`));
  const vorbis = Buffer.concat([u32(vendor.length), vendor, u32(comments.length), ...comments.flatMap((c) => [u32(c.length), c])]);
  const frames: Buffer[] = [];
  for (let n = 0; n < 4; n++) {
    // Sync and fixed blocking; 4,096 samples (0xc) at 44.1 kHz (0x9); mono, 16 bits; frame number n.
    const head = Buffer.from([0xff, 0xf8, 0xc9, 0x08, n]);
    const body = Buffer.alloc(1 + BLOCK * 2);
    body[0] = 0x02; // a verbatim subframe
    for (let i = 0; i < BLOCK; i++) {
      body.writeInt16BE(Math.round(8000 * Math.sin(((n * BLOCK + i) * 2 * Math.PI * hz) / RATE)), 1 + i * 2);
    }
    const frame = Buffer.concat([head, Buffer.from([crc8(head)]), body]);
    const crc = crc16(frame);
    frames.push(Buffer.concat([frame, Buffer.from([crc >> 8, crc & 0xff])]));
  }
  return Buffer.concat([Buffer.from('fLaC'), header(false, 0, 34), streaminfo, header(true, 4, vorbis.length), vorbis, ...frames]);
}

/** A FLAC-named file of `bytes` bytes whose contents never reach the server: the marker, STREAMINFO, and padding. */
function sizedFile(name: string, bytes: number): Payload {
  const head = flac();
  return { name, mimeType: 'audio/flac', buffer: Buffer.concat([head, Buffer.alloc(Math.max(0, bytes - head.length))]) };
}

/** The mockup's cover for The Skatalites, as a loose `cover.webp`. */
async function skatalitesCover(): Promise<Payload> {
  const path = fileURLToPath(new URL('../../../docs/research/2026-12-09-uploader-mockup/img/covers/the-skatalites-live-at-fabrik-hamburg.webp', import.meta.url));
  return { name: 'cover.webp', mimeType: 'image/webp', buffer: await readFile(path) };
}

/** The open states a member may cancel. */
const CANCELLABLE = ['uploading', 'check_unfinished', 'pushed_back', 'asked', 'match_unavailable'];

/**
 * Cancels every upload the member still has open, so the next real
 * create has the member's three slots: rows and scenes that hold a send
 * leave their uploads open behind them.
 */
export async function clearOpen(page: Page, kit: Kit): Promise<number> {
  const listed = await op(page, kit, 'list_submissions', {});
  const rows = Array.isArray(listed.body.submissions) ? (listed.body.submissions as { submission_id: string; state: string }[]) : [];
  let cancelled = 0;
  for (const r of rows) {
    if (!CANCELLABLE.includes(r.state)) continue;
    if ((await op(page, kit, 'cancel_submission', { submission_id: r.submission_id })).status === 200) cancelled += 1;
  }
  return cancelled;
}

/**
 * Picks `files` as one album, sends it to Unlisted music as `artist` and
 * `album` with the source "A gift", and waits for "Ready to upload" to
 * go: the album was created and handed to "Your uploads".
 */
async function uploadUnlisted(page: Page, files: Payload[], artist: string, album: string): Promise<void> {
  await pick(page, files);
  await kindSelect(page).selectOption('unlisted');
  await page.getByLabel(/^Artist/).fill(artist);
  await page.getByLabel(/^Album/).fill(album);
  await answer(page, 'gift');
  await page.getByRole('button', { name: READY.uploadOne, exact: true }).click();
  await readyHeading(page).waitFor({ state: 'detached', timeout: WAIT_MS });
}

/** "Your uploads"' rows, without the ones under "Earlier". */
const uploadRowsOf = (page: Page) => page.locator('section[aria-labelledby="uploads-heading"] ul.list:not(details.earlier *) > li');

/** The status line of every row, in order. */
async function statusLines(page: Page): Promise<string[]> {
  return uploadRowsOf(page).locator('p.text-sm').allTextContents().then((t) => t.map((s) => s.trim()));
}

/** The space a row that needs the member keeps beside its edge bar, where its sleeve and its panel start. */
const BAR_SPACE = 16;

/** How far such a row's words start from its left edge: that space, the 77.6px sleeve, and the 16px gap. */
const TEXT_LEFT = 109.6;

/** The uploads `upload/refresh-keeps-focus` lists, all paused; the first and last have a refusal's fixture to read. */
const REFRESHED: Record<string, string> = {
  '5d0c000000000000000000000000000c': 'uploading',
  '5d0c0000000000000000000000000001': 'uploading',
  '5d0c000000000000000000000000000b': 'uploading'
};

/** What each of those uploads' list entries shares. */
const LISTED = { verdict_unit: 'album', artist: 'Prince Far I', album: 'Under Heavy Manners', route: 'unlisted', created_at: '2026-12-11T20:14:03Z', updated_at: '2026-12-11T20:31:47Z' };

/** Whether a tus request: the mount sits at the base's `tus/`. */
const isTus = (url: string): boolean => new URL(url).pathname.includes('/tus/');

/** The console lines a held or broken tus request and a deliberate 401 draw. */
const TUS_NOISE = (text: string, url: string): boolean =>
  (isTus(url) && /^Failed to load resource/.test(text)) ||
  (url.endsWith('/api/v1/list_submissions') && /status of 401/.test(text));

/** Polls `get_submission` from the page until the submission's state is one of `want`; the last answer. */
async function awaitState(page: Page, kit: Kit, id: string, want: string[]): Promise<Record<string, unknown>> {
  let last: Record<string, unknown> = {};
  for (let waited = 0; waited < SEND_MS; waited += 250) {
    last = (await op(page, kit, 'get_submission', { submission_id: id })).body;
    if (want.includes(String(last.state))) return last;
    await page.waitForTimeout(250);
  }
  return last;
}

/** Every file of a `get_submission` answer was received. */
const allReceived = (body: Record<string, unknown>): boolean =>
  Array.isArray(body.files) && body.files.length > 0 && (body.files as { received: boolean }[]).every((f) => f.received);

/** Waits until `count` creates have answered. */
async function createsAnswered(page: Page, log: { ids: string[] }, count: number): Promise<void> {
  for (let waited = 0; log.ids.length < count && waited < WAIT_MS; waited += 100) await page.waitForTimeout(100);
}

/** Puts the member's open-upload limit to `value`, as the admin, through a context of its own; the status. */
async function setSessions(kit: Kit, value: string | null): Promise<number> {
  const context = await kit.browser.newContext();
  try {
    const page = await kit.signIn(context, 'admin');
    const [name, body] = value === null
      ? ['reset_setting', { key: 'DUBPLATE_INTAKE_SESSIONS_PER_MEMBER' }]
      : ['set_setting', { key: 'DUBPLATE_INTAKE_SESSIONS_PER_MEMBER', value }];
    return (await op(page, kit, name as string, body)).status;
  } finally {
    await context.close();
  }
}

/** The rows of "Your uploads" this module reports, as `rendered_upload_test.go` lists them. */
async function sendingRows(kit: Kit): Promise<void> {
  // A decodable FLAC and its cover go to Unlisted music through the real
  // tus mount, and the server takes it in: `get_submission` answers
  // `accepted` with every file received. The sleeve shows the album's
  // own cover, drawn from the loose `cover.webp` as a `data:` URL.
  await guardedRow(kit, 'upload/sends-an-album', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE);
    const cleared = await clearOpen(page, kit);
    const log = createLog(page);
    const tus: string[] = [];
    page.on('request', (r) => {
      if (isTus(r.url())) tus.push(r.method());
    });
    const track = { name: '01 Perfidia.flac', mimeType: 'audio/flac', buffer: decodableFlac({ TRACKNUMBER: '1', ARTIST: 'Phyllis Dillon', TITLE: 'Perfidia' }) };
    await uploadUnlisted(page, [track, await skatalitesCover()], 'Phyllis Dillon', 'Perfidia Sessions');
    await createsAnswered(page, log, 1);
    const id = log.ids[0] ?? '';
    const read = id ? await awaitState(page, kit, id, ['accepted', 'rejected']) : {};
    // The page's own copy of the cover until the server's arrives from the pictures route.
    const art = await uploadRowsOf(page).first().locator('img[src^="data:image/jpeg"], img[src*="/pictures/"]').count();
    const line = page.getByText(STATUS_LINES.acceptedUnlisted, { exact: true });
    const shown = await line.waitFor({ timeout: SEND_MS }).then(() => true, () => false);
    return {
      fixture: ok && id !== '',
      property: read.state === 'accepted' && allReceived(read) && tus.includes('PATCH') && art === 1 && shown && unexpected.length === 0,
      detail: `${detail}; cleared ${cleared}; submission ${id}; state ${json(read.state)}; files ${json(read.files)}; tus requests ${json(tus)}; sleeve art ${art}; accepted line shown ${shown}; console ${json(unexpected)}`
    };
  });

  // With the member's limit raised to four, four albums sent at once:
  // three send their bytes and the fourth reads "Waiting to upload". The
  // bytes are held at the tus mount so the sends stay in flight.
  await guardedRow(kit, 'upload/session-cap', async (context) => {
    const raised = await setSessions(kit, '4');
    try {
      const { page, ok, detail } = await openUntracked(kit, context, TUS_NOISE);
      const cleared = await clearOpen(page, kit);
      const log = createLog(page);
      await holdSends(context);
      const zips = ['Culture - Two Sevens Clash', 'The Congos - Heart of the Congos', 'Junior Murvin - Police and Thieves', 'Max Romeo - War Ina Babylon'];
      await pick(page, zips.map((n) => ({ name: `${n}.zip`, mimeType: 'application/zip', buffer: Buffer.from('PK') })));
      const selects = kindSelect(page);
      for (let n = 0; n < (await selects.count()); n++) await selects.nth(n).selectOption('unlisted');
      await answer(page, 'gift');
      await page.getByRole('button', { name: `${READY.uploadLead}4${READY.albums}`, exact: true }).click();
      await createsAnswered(page, log, 4);
      await page.waitForFunction(() => document.querySelectorAll('section[aria-labelledby="uploads-heading"] ul.list > li').length === 4, undefined, { timeout: WAIT_MS }).catch(() => undefined);
      const lines = await statusLines(page);
      const uploading = lines.filter((l) => l.startsWith(SENDING.uploadingLead)).length;
      const waiting = lines.filter((l) => l === SENDING.waiting).length;
      await clearOpen(page, kit);
      return {
        fixture: ok && raised === 200 && log.ids.length === 4,
        property: uploading === 3 && waiting === 1,
        detail: `${detail}; limit raised ${raised}; cleared ${cleared}; created ${log.ids.length}; status lines ${json(lines)}`
      };
    } finally {
      await setSessions(kit, null);
    }
  });

  // One PATCH reaches the server and its answer is lost on the way back;
  // the client asks where the upload stands and finishes: every file is
  // received and the row moves on from uploading.
  await guardedRow(kit, 'upload/dropped-response', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE);
    const cleared = await clearOpen(page, kit);
    const log = createLog(page);
    const seen: string[] = [];
    let dropped = 0;
    await context.route('**/tus/**', async (route) => {
      const method = route.request().method();
      seen.push(method);
      if (method === 'PATCH' && dropped === 0) {
        dropped += 1;
        await route.fetch();
        await route.abort('connectionreset');
        return;
      }
      await route.continue();
    });
    await uploadUnlisted(page, [flacFile('01 Pressure Drop.flac')], 'Toots and the Maytals', 'Funky Kingston');
    await createsAnswered(page, log, 1);
    const id = log.ids[0] ?? '';
    const read = id ? await awaitState(page, kit, id, ['checking', 'rejected', 'accepted', 'check_unfinished']) : {};
    const lines = await statusLines(page);
    const afterDrop = seen.slice(seen.indexOf('PATCH') + 1);
    return {
      fixture: ok && id !== '' && dropped === 1,
      property: allReceived(read) && afterDrop.includes('HEAD') && !lines.includes(SENDING.stopped) && unexpected.length === 0,
      detail: `${detail}; cleared ${cleared}; tus requests ${json(seen)}; state ${json(read.state)}; files ${json(read.files)}; status lines ${json(lines)}; console ${json(unexpected)}`
    };
  });

  // The create's answer is lost: the server made the upload, the client
  // never heard. The client asks the file's own URL again, finds it, and
  // sends there; the file is received.
  await guardedRow(kit, 'upload/lost-201', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE);
    const cleared = await clearOpen(page, kit);
    const log = createLog(page);
    const seen: string[] = [];
    let lost = 0;
    await context.route('**/tus/**', async (route) => {
      const r = route.request();
      seen.push(`${r.method()} ${new URL(r.url()).pathname.split('/').pop()}`);
      if (r.method() === 'POST' && lost === 0) {
        lost += 1;
        await route.fetch();
        await route.abort('connectionreset');
        return;
      }
      await route.continue();
    });
    await uploadUnlisted(page, [flacFile('01 Israelites.flac')], 'Desmond Dekker', 'Israelites');
    await createsAnswered(page, log, 1);
    const id = log.ids[0] ?? '';
    const read = id ? await awaitState(page, kit, id, ['checking', 'rejected', 'accepted', 'check_unfinished']) : {};
    const fileId = [...log.files.keys()][0] ?? '';
    const posts = seen.filter((s) => s.startsWith('POST')).length;
    const afterLoss = seen.slice(seen.findIndex((s) => s.startsWith('POST')) + 1);
    return {
      fixture: ok && id !== '' && lost === 1,
      property: allReceived(read) && posts === 1 && afterLoss.includes(`HEAD ${fileId}`) && afterLoss.includes(`PATCH ${fileId}`) && unexpected.length === 0,
      detail: `${detail}; cleared ${cleared}; file ${fileId}; tus requests ${json(seen)}; state ${json(read.state)}; files ${json(read.files)}; console ${json(unexpected)}`
    };
  });

  // A reload mid-send: the row comes back from the server as "Paused when
  // the page closed", the member picks the same file, and it binds by
  // path and size and finishes at its own URL, with no second create.
  await guardedRow(kit, 'upload/resume-after-reload', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE);
    const cleared = await clearOpen(page, kit);
    const log = createLog(page);
    await holdSends(context);
    const file = flacFile('01 Satta Massagana.flac');
    await uploadUnlisted(page, [file], 'The Abyssinians', 'Satta Massagana');
    await createsAnswered(page, log, 1);
    const id = log.ids[0] ?? '';
    let creates = 0;
    page.on('request', (r) => {
      if (r.url().endsWith('/api/v1/create_submission')) creates += 1;
    });
    await page.reload({ waitUntil: 'load' });
    const row = page.locator(`#upload-${id}`);
    const paused = await row.getByText(SENDING.paused, { exact: true }).waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    if (!paused) {
      return { fixture: false, property: false, detail: `${detail}; no paused row after the reload; list ${json(await statusLines(page))}; console ${json(unexpected)}` };
    }
    // Released only now: a held request let go before the reload would reach the server and finish the file.
    await context.unrouteAll({ behavior: 'ignoreErrors' });
    await row.locator('input[type="file"]').setInputFiles([file]);
    const read = id ? await awaitState(page, kit, id, ['checking', 'rejected', 'accepted', 'check_unfinished']) : {};
    return {
      fixture: ok && id !== '',
      property: paused && allReceived(read) && creates === 0 && unexpected.length === 0,
      detail: `${detail}; cleared ${cleared}; paused after reload ${paused}; state ${json(read.state)}; files ${json(read.files)}; creates after reload ${creates}; console ${json(unexpected)}`
    };
  });

  // A paused row given a file that is none of its own names that file in
  // the deck's words and sends nothing.
  await guardedRow(kit, 'upload/mismatch', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE);
    const cleared = await clearOpen(page, kit);
    const log = createLog(page);
    await holdSends(context);
    await uploadUnlisted(page, [flacFile('01 Marcus Garvey.flac'), flacFile('02 Slavery Days.flac')], 'Burning Spear', 'Marcus Garvey');
    await createsAnswered(page, log, 1);
    const id = log.ids[0] ?? '';
    await page.reload({ waitUntil: 'load' });
    const row = page.locator(`#upload-${id}`);
    await row.getByText(SENDING.paused, { exact: true }).waitFor({ timeout: WAIT_MS });
    const tus: string[] = [];
    page.on('request', (r) => {
      if (isTus(r.url())) tus.push(r.method());
    });
    await row.locator('input[type="file"]').setInputFiles([flacFile('Shining Star (live).flac')]);
    const want = `${SENDING.mismatchLead}Shining Star (live).flac${SENDING.mismatchMiddle}2${SENDING.mismatchTail}`;
    const named = await row.getByText(want, { exact: true }).waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    await page.waitForTimeout(500);
    await clearOpen(page, kit);
    return {
      fixture: ok && id !== '',
      property: named && tus.length === 0 && unexpected.length === 0,
      detail: `${detail}; cleared ${cleared}; mismatch named ${named} (${json(want)}); tus requests after the pick ${json(tus)}; console ${json(unexpected)}`
    };
  });

  // Cancel on a row in flight posts `cancel_submission`, the row leaves
  // the list, focus moves to the picker button (the list is empty), and the server reads
  // the upload as cancelled. At 390 px the action is the × named
  // "Cancel this upload".
  await guardedRow(kit, 'upload/cancel', async (context) => {
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE);
    const cleared = await clearOpen(page, kit);
    const log = createLog(page);
    await holdSends(context);
    await uploadUnlisted(page, [flacFile('01 Cherry Oh Baby.flac')], 'Eric Donaldson', 'Cherry Oh Baby');
    await createsAnswered(page, log, 1);
    const id = log.ids[0] ?? '';
    const row = page.locator(`#upload-${id}`);
    await page.setViewportSize({ width: 390, height: 844 });
    const narrow = await row.getByRole('button', { name: LIST.cancelNarrow, exact: true }).isVisible();
    await page.setViewportSize({ width: 1280, height: 900 });
    const posted = page.waitForRequest((r) => r.url().endsWith('/api/v1/cancel_submission'), { timeout: WAIT_MS });
    await row.getByRole('button', { name: LIST.cancel, exact: true }).click();
    const body = JSON.parse((await posted).postData() ?? '{}') as { submission_id?: string };
    const gone = await row.waitFor({ state: 'detached', timeout: WAIT_MS }).then(() => true, () => false);
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    const read = (await op(page, kit, 'get_submission', { submission_id: id })).body;
    return {
      fixture: ok && id !== '',
      property: narrow && body.submission_id === id && gone && focused === 'upload-choose' && read.state === 'cancelled' && unexpected.length === 0,
      detail: `${detail}; cleared ${cleared}; narrow × shown ${narrow}; posted ${json(body)}; row gone ${gone}; focus #${focused}; state ${json(read.state)}; console ${json(unexpected)}`
    };
  });

  // A refresh keeps focus where the member put it. The second and third
  // answers each turn another row into a refusal, which moves it to the
  // top past the focused Cancel; the last takes the focused row's own
  // Cancel away, and then the row itself, and focus goes to the row and
  // then to the heading, never the page. Then, with two uploads listed, a
  // refusal of the second keeps focus on the first's Cancel. Last, "Cancel
  // the upload" under Decide takes its own row away, the last of those
  // listed, and focus goes to the heading. Every answer is a fixture, and the
  // page's own 3-second refresh reads it.
  await guardedRow(kit, 'upload/refresh-keeps-focus', async (context) => {
    await interceptList(context, 'resume');
    const states = { ...REFRESHED };
    let reads = 0;
    await context.route('**/api/v1/list_submissions', async (route) => {
      reads += 1;
      const submissions = Object.entries(states).map(([id, state]) => ({ ...LISTED, submission_id: id, state }));
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ submissions }) });
    });
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE, false);
    await uploadRowsOf(page).nth(2).waitFor({ timeout: WAIT_MS });
    const order = () => uploadRowsOf(page).evaluateAll((rows) => rows.map((row) => row.id));
    const [first, middle, last] = Object.keys(REFRESHED);
    const cancel = await page.locator(`#upload-${middle}`).getByRole('button', { name: LIST.cancel, exact: true }).elementHandle();
    await cancel?.focus();
    const held = () => page.evaluate((el) => el !== null && el.isConnected && document.activeElement === el, cancel);
    const kept: boolean[] = [await held()];
    const orders: string[][] = [await order()];
    for (const id of [last, first]) {
      const before = reads;
      states[id] = 'rejected';
      await page.locator(`#upload-${id}`).getByText(REFUSED.dismiss, { exact: true }).waitFor({ timeout: SEND_MS });
      kept.push(reads > before && (await held()));
      orders.push(await order());
    }
    states[middle] = 'checking';
    await cancel?.waitForElementState('hidden', { timeout: SEND_MS }).catch(() => undefined);
    const focusOn = () => page.evaluate(() => document.activeElement?.id ?? '');
    const landed = await focusOn();
    delete states[middle];
    const left = await page.locator(`#upload-${middle}`).waitFor({ state: 'detached', timeout: SEND_MS }).then(() => true, () => false);
    const after = await focusOn();
    const moved = same(orders, [[first, middle, last], [last, first, middle], [first, last, middle]].map((ids) => ids.map((id) => `upload-${id}`)));
    // Of two rows, it is the focused one that Svelte moves in the document, which drops its focus.
    // The page starts over, because it stops reading the list once every upload is settled.
    for (const id of [first, last]) delete states[id];
    for (const id of [middle, last]) states[id] = 'uploading';
    await page.reload();
    await uploadRowsOf(page).nth(1).waitFor({ timeout: WAIT_MS });
    const again = page.locator(`#upload-${middle}`).getByRole('button', { name: LIST.cancel, exact: true });
    await again.focus({ timeout: SEND_MS });
    const pair = [await order()];
    states[last] = 'rejected';
    await page.locator(`#upload-${last}`).getByText(REFUSED.dismiss, { exact: true }).waitFor({ timeout: SEND_MS });
    pair.push(await order());
    const swapped = same(pair, [[middle, last], [last, middle]].map((ids) => ids.map((id) => `upload-${id}`)));
    const keptOfTwo = await again.evaluate((el) => document.activeElement === el);
    const cancelled = (await submissionFixtures()).get(FIXTURE.pushedBack);
    await context.route('**/api/v1/cancel_submission', async (route) => {
      delete states[FIXTURE.pushedBack];
      await route.fulfill({ status: 200, contentType: 'application/json', body: cancelled });
    });
    states[FIXTURE.pushedBack] = 'pushed_back';
    const notFound = rowOf(page, FIXTURE.pushedBack);
    await decide(notFound);
    await pickMove(notFound, 'Cancel the upload');
    await notFound.getByRole('button', { name: 'Cancel the upload', exact: true }).focus();
    await page.keyboard.press('Enter');
    await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel the upload', exact: true }).click();
    const fixed = await notFound.waitFor({ state: 'detached', timeout: SEND_MS }).then(() => true, () => false);
    await page.waitForFunction(() => document.activeElement !== document.body, undefined, { timeout: WAIT_MS }).catch(() => undefined);
    // Long enough for a late move of focus to show.
    await page.waitForTimeout(250);
    const remaining = await uploadRowsOf(page).count();
    const heading = await focusOn();
    return {
      fixture: ok && moved && swapped && fixed && remaining === 2,
      property: kept.every(Boolean) && landed === `upload-${middle}` && left && after === 'uploads-heading' && keptOfTwo && heading === 'uploads-heading' && unexpected.length === 0,
      detail: `${detail}; reads ${reads}; row order ${json(orders)}; the same Cancel focused ${json(kept)}; with Cancel gone, focus on ${json(landed)}; row gone ${left}, focus on ${json(after)}; of two rows ${json(pair)}, Cancel focused ${keptOfTwo}; canceled under Decide, row gone ${fixed}, ${remaining} left, focus on ${json(heading)}; console ${json(unexpected)}`
    };
  });

  // A page signed out mid-session finishes once the member signs in
  // again elsewhere: while the list answers 401 the alert shows, and the
  // next good read clears it with the page still open.
  await guardedRow(kit, 'upload/signed-out-recovers', async (context) => {
    await interceptList(context, 'signed-out', true);
    const { page, ok, detail, unexpected } = await openUntracked(kit, context, TUS_NOISE, false);
    const alert = page.getByText(SENDING.signedOutHeading, { exact: true });
    const shown = await alert.waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    // The session never ended: letting the real list answer stands in for signing in again.
    await context.unrouteAll({ behavior: 'ignoreErrors' });
    const cleared = await alert.waitFor({ state: 'detached', timeout: SEND_MS }).then(() => true, () => false);
    return {
      fixture: ok && shown,
      property: cleared && unexpected.length === 0,
      detail: `${detail}; alert shown ${shown}; cleared by a good read ${cleared}; console ${json(unexpected)}`
    };
  });

  // After a reload, a main-route album the server has no names for yet
  // (its check reads the tags only once the bytes are in) goes by its
  // first file's name, so the member knows which files to pick again.
  await guardedRow(kit, 'upload/unnamed-paused', async (context) => {
    const page = await arrangeFixtures(kit, context, 'unnamed');
    const row = uploadRowsOf(page).first();
    const names = (await row.locator('[id$="-name"]').innerText()).trim();
    const paused = await row.getByText(SENDING.paused, { exact: true }).count();
    return {
      fixture: paused === 1,
      property: names === '01 Heavy Manners',
      detail: `paused rows ${paused}; the row's name ${json(names)}`
    };
  });

  // Under reduced motion the record's slide is cut to the page's 0.01 ms;
  // with motion it slides in 300 ms, so the row can fail.
  await guardedRow(kit, 'upload/reduced-motion', async (context) => {
    const durations: Record<string, string> = {};
    for (const motion of ['no-preference', 'reduce'] as const) {
      const ctx = motion === 'reduce' ? await kit.browser.newContext({ reducedMotion: 'reduce' }) : context;
      try {
        const page = await arrangeFixtures(kit, ctx, 'resume');
        durations[motion] = await page.locator('.record').first().evaluate((el) => getComputedStyle(el).transitionDuration);
      } finally {
        if (ctx !== context) await ctx.close();
      }
    }
    // The page's reduced-motion rule (`daisyui-overrides.css`) cuts every transition to 0.01 ms.
    const seconds = (d: string | undefined): number => (d === undefined ? NaN : parseFloat(d));
    return {
      fixture: durations['no-preference'] === '0.3s',
      property: seconds(durations.reduce) <= 0.00001,
      detail: `transition durations ${json(durations)}`
    };
  });
}

/** The submission id a request to one submission's operation posted. */
const submissionIdOf = (route: Route): string =>
  (JSON.parse(route.request().postData() ?? '{}') as { submission_id?: string }).submission_id ?? '';

/** The path of one fixture file of `operation`. */
function fixturePath(operation: string, name: string): string {
  return fileURLToPath(new URL(`./fixtures/${operation}/${name}.json`, import.meta.url));
}

/**
 * Each `get_submission` fixture, keyed by the submission id it answers
 * for; with `after`, the ones named `*-after.json`, which answer once a
 * scene's journey has moved on, and otherwise every other one.
 */
async function submissionFixtures(after = false): Promise<Map<string, string>> {
  const byId = new Map<string, string>();
  const dir = fileURLToPath(new URL('./fixtures/get_submission/', import.meta.url));
  for (const file of await readdir(dir)) {
    if (file.endsWith('-after.json') !== after) continue;
    const body = await readFile(path.join(dir, file), 'utf8');
    byId.set((JSON.parse(body) as { submission_id: string }).submission_id, body);
  }
  return byId;
}

/**
 * Answers `list_submissions` from the fixture `list` (the first call
 * only, when `then401` is set, after which the session reads as gone)
 * and `get_submission` from the fixture for the id posted. The rest
 * reach the real server.
 */
async function interceptList(context: BrowserContext, list: string, then401 = false): Promise<void> {
  const body = await readFile(fixturePath('list_submissions', list), 'utf8');
  const details = await submissionFixtures();
  let calls = 0;
  await context.route('**/api/v1/list_submissions', (route) => {
    calls += 1;
    if (then401 && calls > 1) {
      return route.fulfill({ status: 401, contentType: 'application/json', body: JSON.stringify({ error: { code: 'unauthenticated' } }) });
    }
    return route.fulfill({ status: 200, contentType: 'application/json', body });
  });
  await context.route('**/api/v1/get_submission', (route) => {
    const id = submissionIdOf(route);
    const answer = details.get(id);
    return answer === undefined ? route.continue() : route.fulfill({ status: 200, contentType: 'application/json', body: answer });
  });
}

/** Opens the page over the `list_submissions` fixture `list` and waits for its rows. */
async function arrangeFixtures(kit: Kit, context: BrowserContext, list: string): Promise<Page> {
  await interceptList(context, list);
  const { page } = await openUntracked(kit, context, TUS_NOISE, false);
  await uploadRowsOf(page).first().waitFor({ timeout: WAIT_MS });
  return page;
}

/** A capture whose page opens outside the visit tracking, for scenes that hold or break a request on purpose. */
function untrackedScene(id: string, build: (page: Page, context: BrowserContext, kit: Kit) => Promise<string>, before?: (context: BrowserContext) => Promise<void>): PageCapture {
  return {
    id,
    async arrange(context, kit) {
      if (before) await before(context);
      const opened = await openUntracked(kit, context, TUS_NOISE, before === undefined);
      if (!opened.ok) return opened;
      const detail = await build(opened.page, context, kit);
      return { page: opened.page, ok: opened.unexpected.length === 0, detail: `${opened.detail}; ${detail}; console ${json(opened.unexpected)}` };
    }
  };
}

/**
 * Holds each tus upload at the share of its file `shares` gives, by
 * path: the HEAD answers that offset, and the PATCH that follows never
 * answers, so the row shows that progress and stays in flight. A file
 * `shares` does not name is held at nothing.
 */
async function holdAt(context: BrowserContext, log: { files: Map<string, string> }, sizes: Map<string, number>, shares: Map<string, number>): Promise<void> {
  await context.route('**/tus/**', async (route) => {
    const r = route.request();
    if (r.method() !== 'HEAD') return; // Held.
    const fileId = new URL(r.url()).pathname.split('/').pop() ?? '';
    // The create's answer is read in its own handler, which may land just after this HEAD leaves.
    for (let waited = 0; !log.files.has(fileId) && waited < WAIT_MS; waited += 50) await new Promise((resolve) => setTimeout(resolve, 50));
    const path = log.files.get(fileId) ?? '';
    const size = sizes.get(path) ?? 0;
    const offset = Math.floor(size * (shares.get(path) ?? 0));
    await route.fulfill({
      status: 200,
      headers: { 'Tus-Resumable': '1.0.0', 'Upload-Offset': String(offset), 'Upload-Length': String(size), 'Cache-Control': 'no-store' }
    });
  });
}

/**
 * Answers `list_submissions` with the real list, its earlier finished
 * uploads left out, and the trouble fixture's two held rows after it,
 * and `get_submission` for those two from their fixtures.
 */
async function withHeldRows(context: BrowserContext): Promise<void> {
  const extra = JSON.parse(await readFile(fixturePath('list_submissions', 'trouble'), 'utf8')) as { submissions: unknown[] };
  await hideFinishedBefore(context, extra.submissions);
  // The held rows are read on their own too; the real server holds neither.
  const details = await submissionFixtures();
  await context.route('**/api/v1/get_submission', (route) => {
    const id = submissionIdOf(route);
    const answer = details.get(id);
    return answer === undefined ? route.continue() : route.fulfill({ status: 200, contentType: 'application/json', body: answer });
  });
}

/** Cancels the member's open uploads, then reloads, so the list starts with none of them. */
async function freshList(page: Page, kit: Kit): Promise<number> {
  const cleared = await clearOpen(page, kit);
  await page.reload({ waitUntil: 'load' });
  await showsHeading(page, UPLOAD_TITLE);
  return cleared;
}

/** Sends `albums` one after another to Unlisted music, each one file and an optional cover, and waits for every create. */
async function sendAlbums(page: Page, log: { ids: string[] }, albums: { artist: string; album: string; files: Payload[] }[]): Promise<void> {
  for (const [n, a] of albums.entries()) {
    await uploadUnlisted(page, a.files, a.artist, a.album);
    await createsAnswered(page, log, n + 1);
  }
}

/**
 * "Your uploads"' capture states, each a scene of the uploader mockup:
 * `batch-sending` (real creates, the sends held at the mockup's shares),
 * `trouble` (one real send whose connection keeps dropping, beside two
 * fixture rows the server holds for the member), `resume` and
 * `signed-out` (fixture rows the page holds no files for).
 */
const sendingCaptures: PageCapture[] = [
  untrackedScene('upload-batch-sending', async (page, context, kit) => {
    const cleared = await freshList(page, kit);
    const log = createLog(page);
    const files = {
      skatalites: sizedFile('01 Ska Authentic.flac', 3_800_000),
      culture: sizedFile('01 Two Sevens Clash.flac', 3_880_000),
      slits: sizedFile('01 Cut.flac', 2_500_000)
    };
    const sizes = new Map(Object.values(files).map((f) => [f.name, f.buffer.length]));
    await holdAt(context, log, sizes, new Map([[files.skatalites.name, 0.56], [files.culture.name, 0.18]]));
    await sendAlbums(page, log, [
      { artist: 'The Slits', album: 'Cut', files: [files.slits] },
      { artist: 'Culture', album: 'Two Sevens Clash', files: [files.culture] },
      { artist: 'The Skatalites', album: 'Ska Authentic', files: [files.skatalites, await skatalitesCover()] }
    ]);
    await page.waitForFunction(() => document.querySelectorAll('section[aria-labelledby="uploads-heading"] progress[value]').length >= 2, undefined, { timeout: WAIT_MS });
    await page.locator('img[src^="data:image/jpeg"]').first().waitFor({ timeout: WAIT_MS });
    return `cleared ${cleared}; three albums sending, held at 56, 18, and 0 percent; status ${json(await statusLines(page))}`;
  }),
  untrackedScene(
    'upload-trouble',
    async (page, context, kit) => {
      const cleared = await clearOpen(page, kit);
      await withHeldRows(context);
      await page.reload({ waitUntil: 'load' });
      await uploadRowsOf(page).first().waitFor({ timeout: WAIT_MS });
      const log = createLog(page);
      const file = sizedFile('01 King Tubbys Meets Rockers Uptown.flac', 3_560_000);
      await context.route('**/tus/**', async (route) => {
        const r = route.request();
        if (r.method() === 'HEAD') {
          await route.fulfill({
            status: 200,
            headers: { 'Tus-Resumable': '1.0.0', 'Upload-Offset': String(Math.floor(file.buffer.length * 0.64)), 'Upload-Length': String(file.buffer.length), 'Cache-Control': 'no-store' }
          });
          return;
        }
        await route.abort('internetdisconnected');
      });
      await sendAlbums(page, log, [{ artist: 'Augustus Pablo', album: 'King Tubbys Meets Rockers Uptown', files: [file] }]);
      await page.getByText(SENDING.stopped, { exact: true }).waitFor({ timeout: SEND_MS });
      return `cleared ${cleared}; one send stopped after its retries, beside the trouble fixture's two rows`;
    },
  ),
  untrackedScene(
    'upload-resume',
    async (page) => {
      const rows = uploadRowsOf(page);
      await rows.nth(1).waitFor({ timeout: WAIT_MS });
      await rows.nth(1).locator('input[type="file"]').setInputFiles([flacFile('Shining Star (live).flac')]);
      await rows.nth(1).getByText(/isn’t part of this upload/).waitFor({ timeout: WAIT_MS });
      return 'two paused rows from the resume fixture, the second given a file that is none of its own';
    },
    (context) => interceptList(context, 'resume')
  ),
  untrackedScene(
    'upload-signed-out',
    async (page) => {
      await page.getByText(SENDING.signedOutHeading, { exact: true }).waitFor({ timeout: WAIT_MS });
      return 'a paused row from the signed-out fixture, then a list read answered 401';
    },
    (context) => interceptList(context, 'signed-out', true)
  )
];

/** The id of the verdict fixtures' submission `n` (`fixtures/list_submissions/*.json`). */
const fixtureId = (n: number): string => `5d0c${'0'.repeat(24)}${n.toString(16).padStart(4, '0')}`;

/** The verdict fixtures' submissions, by the number in their id. */
const FIXTURE = {
  checking: fixtureId(1),
  matching: fixtureId(3),
  stalled: fixtureId(4),
  millie: fixtureId(5),
  perryUnlisted: fixtureId(6),
  pushedBack: fixtureId(10),
  misty: fixtureId(11),
  duplicate: fixtureId(12),
  unavailable: fixtureId(13),
  unfinished: fixtureId(14),
  uploading: fixtureId(16),
  asked: fixtureId(23)
};

/** The operations a journey scene answers from a fixture besides the list and the reads. */
type JourneyOp = 'retry_submission' | 'route_unlisted';

interface Journey {
  /** The `list_submissions` fixture the page reads first. */
  list: string;
  /**
   * What moves the journey on: the page's second list read, or a post of
   * one operation. From then the list reads `<list>-after` and each
   * `get_submission` its `-after` fixture where one exists.
   */
  moveOn?: 'read' | JourneyOp;
  /** The fixture each operation answers with. */
  answers?: Partial<Record<JourneyOp, string>>;
}

/** Each body the page posted to an intercepted operation. */
type Posted = Record<JourneyOp, Record<string, unknown>[]>;

/**
 * Answers the upload list, every `get_submission`, and the operations
 * `journey` names from fixture files, so a scene can stand up a state no
 * rendered server reaches (a lookup needs MusicBrainz), and every
 * `get_submission_pictures` from the quiet fixture. Nothing else is
 * intercepted. A read of a submission no fixture names answers 404, which
 * the page logs and the row fails on.
 */
async function interceptJourney(context: BrowserContext, journey: Journey): Promise<Posted> {
  const before = await readFile(fixturePath('list_submissions', journey.list), 'utf8');
  const after = journey.moveOn ? await readFile(fixturePath('list_submissions', `${journey.list}-after`), 'utf8') : before;
  const reads = await submissionFixtures();
  // A moved-on read answers only for a submission the moved-on list
  // shows in that read's state, so the two never disagree.
  const movedStates = new Map(
    (JSON.parse(after) as { submissions: { submission_id: string; state: string }[] }).submissions.map((r) => [r.submission_id, r.state])
  );
  const movedReads = new Map(
    [...(await submissionFixtures(true))].filter(([id, body]) => movedStates.get(id) === (JSON.parse(body) as { state: string }).state)
  );
  const posted: Posted = { retry_submission: [], route_unlisted: [] };
  let moved = false;
  let lists = 0;
  await context.route('**/api/v1/list_submissions', (route) => {
    lists += 1;
    if (journey.moveOn === 'read' && lists > 1) moved = true;
    return route.fulfill({ status: 200, contentType: 'application/json', body: moved ? after : before });
  });
  await context.route('**/api/v1/get_submission', (route) => {
    const id = submissionIdOf(route);
    const answer = (moved ? movedReads.get(id) : undefined) ?? reads.get(id);
    return answer === undefined
      ? route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ error: { code: 'not_found' } }) })
      : route.fulfill({ status: 200, contentType: 'application/json', body: answer });
  });
  // An accepted row reads its pictures, which no fixture submission has on the
  // real server: the quiet answer has no cover and no new artist, so the row
  // shows what it showed before pictures existed.
  const quiet = await readFile(fixturePath('get_submission_pictures', 'quiet'), 'utf8');
  await context.route('**/api/v1/get_submission_pictures', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: quiet })
  );
  for (const [op, name] of Object.entries(journey.answers ?? {}) as [JourneyOp, string][]) {
    const body = await readFile(fixturePath(op, name), 'utf8');
    const status = (JSON.parse(body) as { error?: unknown }).error === undefined ? 200 : 400;
    await context.route(`**/api/v1/${op}`, (route) => {
      posted[op].push(JSON.parse(route.request().postData() ?? '{}') as Record<string, unknown>);
      if (journey.moveOn === op && status === 200) moved = true;
      return route.fulfill({ status, contentType: 'application/json', body });
    });
  }
  return posted;
}

/** The console line a refused `route_unlisted` fixture draws. */
const REFUSED_ROUTE = (text: string, url: string): boolean =>
  url.endsWith('/api/v1/route_unlisted') && /status of 400/.test(text);

/** Opens the page over `journey` and waits for its first row; the page, its posts, and the console's unexpected lines. */
async function openJourney(
  kit: Kit,
  context: BrowserContext,
  journey: Journey,
  alsoExpected: (text: string, url: string) => boolean = () => false
): Promise<{ page: Page; ok: boolean; detail: string; unexpected: string[]; posted: Posted }> {
  const posted = await interceptJourney(context, journey);
  const opened = await openUntracked(kit, context, (t, u) => TUS_NOISE(t, u) || alsoExpected(t, u), false);
  const shown = await uploadRowsOf(opened.page)
    .first()
    .waitFor({ timeout: WAIT_MS })
    .then(() => true, () => false);
  return { ...opened, ok: opened.ok && shown, detail: `${opened.detail}; first row shown ${shown}`, posted };
}

/** The row of submission `id`. */
const rowOf = (page: Page, id: string) => page.locator(`#upload-${id}`);

/** Whether `text` shows, exactly, inside `scope` within the wait. */
const shows = (scope: Page | ReturnType<Page['locator']>, text: string, timeout = WAIT_MS): Promise<boolean> =>
  scope
    .getByText(text, { exact: true })
    .first()
    .waitFor({ timeout })
    .then(() => true, () => false);

/**
 * Holds every indeterminate bar still, so the capture can settle: its
 * animation runs forever. Reduced motion would stop it, but the page's
 * reduced-motion rule gives every element a short transition, and the
 * capture's resizes then start one on each.
 */
async function holdBars(page: Page): Promise<void> {
  await page.evaluate(() => {
    for (const a of document.getAnimations()) if (a.effect instanceof KeyframeEffect && a.effect.target?.matches('progress')) a.pause();
  });
}

/** Opens the "Earlier" fold. */
async function openEarlier(page: Page): Promise<void> {
  await page.locator('details.earlier > summary').click();
}

/** A text with each run of whitespace, a date's fixed space included, as one plain space. */
const plain = (text: string): string => text.replace(/\s+/g, ' ').trim();

/** A fixture's day as the page writes it: with its year once that is not the current one. */
function onDay(day: string, year = 2026): string {
  return new Date().getFullYear() === year ? day : `${day}, ${year}`;
}

/** Opens the choices of a row that waits on the member. */
async function decide(row: Locator): Promise<void> {
  await row.getByRole('button', { name: 'Decide', exact: true }).click({ timeout: SEND_MS });
}

/** Picks the choice `label` of an open Decide panel. */
async function pickMove(row: Locator, label: string): Promise<void> {
  await row.getByRole('radio', { name: label, exact: true }).click({ timeout: SEND_MS });
}

/**
 * Whether `row` goes to `status` with no refusal on the way. The list's
 * next refresh would bring the status too, but only after the refusal
 * had shown.
 */
async function wentTo(row: Locator, status: string): Promise<boolean> {
  const arrived = row.getByText(status, { exact: true });
  const refusal = row.locator('.alert, .text-ink-error');
  await arrived.or(refusal).first().waitFor({ timeout: WAIT_MS });
  return (await arrived.isVisible()) && (await refusal.count()) === 0;
}

/** A submission as the server answers it, by the fields these rows set. */
type Wire = Record<string, unknown> & { submission_id: string; state: string };

type DecideOp = 'ask_admin' | 'name_release' | 'route_unlisted' | 'cancel_submission';

/** How a stood-up operation answers: its fixture, held for `holdMs`, and what the upload then is. */
interface DecideAnswer {
  fixture?: string;
  /** Refuses with this code alone, as the server does where it names no reason. */
  refuse?: string;
  holdMs?: number;
  /** The fields an accepted post changes, or `gone` once it is canceled. */
  then?: Partial<Wire> | 'gone';
}

/** The status `internal/ops/opshttp` gives each code the fixtures hold. */
const CODE_STATUS: Record<string, number> = { invalid_request: 400, conflict: 409, unavailable: 503 };

/** The pushed-back fixture's upload under the id of its own numbered `n`. */
const PUSHED: Wire = JSON.parse(await readFile(fixturePath('get_submission', 'perry-pushed'), 'utf8')) as Wire;
const waiting = (n: number): Wire => ({ ...PUSHED, submission_id: fixtureId(0x40 + n) });
/** The fixture's upload that waits for an admin. */
const asked = async (): Promise<Wire> => JSON.parse(await readFile(fixturePath('get_submission', 'pablo-asked'), 'utf8')) as Wire;

/**
 * Opens the page over `uploads`, listed in that order. The list, each
 * read, and the four operations of Decide are answered here, and the
 * pictures from the quiet fixture; the sign-in
 * and the page are the real server's. `answers` is read at each post, so
 * a row can change what comes next, and `posted` keeps every body as it
 * was sent.
 */
async function openStoodUp(kit: Kit, context: BrowserContext, uploads: Wire[], answers: Partial<Record<DecideOp, DecideAnswer>>) {
  const byId = new Map(uploads.map((u) => [u.submission_id, u]));
  const quiet = JSON.parse(await readFile(fixturePath('get_submission_pictures', 'quiet'), 'utf8')) as unknown;
  const posted: Record<DecideOp, string[]> = { ask_admin: [], name_release: [], route_unlisted: [], cancel_submission: [] };
  /** Moves an upload on without the page, as an admin does. */
  const change = (id: string, fields: Partial<Wire>): void => {
    const now = byId.get(id);
    if (now) byId.set(id, { ...now, ...fields });
  };
  const fulfill = (route: Route, status: number, body: unknown) =>
    route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
  await context.route('**/api/v1/list_submissions', (route) => fulfill(route, 200, { submissions: [...byId.values()] }));
  await context.route('**/api/v1/get_submission', (route) => {
    const id = submissionIdOf(route);
    return fulfill(route, 200, byId.get(id) ?? { ...uploads.find((u) => u.submission_id === id), state: 'cancelled' });
  });
  await context.route('**/api/v1/get_submission_pictures', (route) => fulfill(route, 200, quiet));
  for (const op of Object.keys(posted) as DecideOp[]) {
    await context.route(`**/api/v1/${op}`, async (route) => {
      posted[op].push(route.request().postData() ?? '');
      const { fixture, refuse, holdMs = 0, then } = answers[op] ?? {};
      const id = submissionIdOf(route);
      await new Promise((resolve) => setTimeout(resolve, holdMs));
      const stored = fixture ? (JSON.parse(await readFile(fixturePath(op, fixture), 'utf8')) as Record<string, unknown>) : null;
      const answer = refuse ? { error: { code: refuse } } : stored;
      const read = byId.get(id);
      if (read && then === 'gone') byId.delete(id);
      else if (typeof then === 'object') change(id, then);
      const code = (answer?.error as { code: string } | undefined)?.code;
      if (code) return fulfill(route, CODE_STATUS[code], answer);
      if (op === 'cancel_submission') return fulfill(route, 200, { ...read, state: 'cancelled' });
      return fulfill(route, 200, op === 'route_unlisted' ? { ...answer, submission_id: id } : answer);
    });
  }
  const refused = (text: string, url: string): boolean => /\/api\/v1\/(name_release|route_unlisted|ask_admin|cancel_submission)$/.test(url) && /status of (400|409|503)/.test(text);
  const opened = await openUntracked(kit, context, (t, u) => TUS_NOISE(t, u) || refused(t, u), false);
  const shown = await uploadRowsOf(opened.page).nth(uploads.length - 1).waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
  return { ...opened, ok: opened.ok && shown, detail: `${opened.detail}; ${uploads.length} rows shown ${shown}`, posted, change };
}

/** Whether the polite live region comes to say `text`. */
const says = (page: Page, text: string): Promise<boolean> => shows(page.locator('#announce-polite'), text);

/** Moves a refusal to "Earlier". */
async function dismissRow(page: Page, id: string): Promise<void> {
  await rowOf(page, id).getByRole('button', { name: REFUSED.dismiss, exact: true }).click({ timeout: SEND_MS });
}

/** The "Earlier" fold's lines, each its names, how it ended, and any note, leaving out the count of tracks. */
async function earlierLines(page: Page): Promise<string[]> {
  const rows = await page.locator('details.earlier ul.rows > li').evaluateAll((items) =>
    items.map((li) => {
      const said = Array.from(li.querySelectorAll('.list-col-grow > p:not([id$="-name"])'), (p) => ({ facts: p.matches('.opacity-80'), text: p.textContent ?? '' }));
      return {
        album: li.querySelector('[id$="-name"]')?.textContent ?? '',
        facts: said.find((p) => p.facts)?.text ?? '',
        rest: said.filter((p) => !p.facts).map((p) => p.text)
      };
    })
  );
  return rows.map(({ album, facts, rest }) => {
    const artist = facts.trim().replace(/(^|, )\d+ tracks?$/, '');
    return [[artist, album.trim()].filter(Boolean).join(', '), ...rest].map(plain).join(' | ');
  });
}

/** The counted line of the misty fixture: 2 of its 8 tracks are below CD quality. */
const MISTY_LINE = '2 of 8 tracks are below CD quality';

/**
 * The name the misty fixture goes by: a main-route album refused at the
 * check, which the server has no names for, named by its first file.
 */
const MISTY_NAME = '01 Man Kind';

/**
 * A journey scene: the page over `journey`, then `build` stands the rest
 * up and says whether the scene's state was reached.
 */
function journeyScene(id: string, journey: Journey, build: (page: Page) => Promise<{ reached: boolean; detail: string }>): PageCapture {
  return {
    id,
    async arrange(context, kit) {
      const opened = await openJourney(kit, context, journey);
      if (!opened.ok) return opened;
      const { reached, detail } = await build(opened.page);
      return { page: opened.page, ok: reached && opened.unexpected.length === 0, detail: `${opened.detail}; ${detail}; console ${json(opened.unexpected)}` };
    }
  };
}

/**
 * The verdicts' capture states, each a scene of the uploader mockup. Each
 * answers `list_submissions` and `get_submission` from fixture files and
 * reaches nothing else; `matched`, `history`, and `every-state` move on
 * at the page's second list read, so their albums are accepted while the
 * page watches.
 */
const verdictCaptures: PageCapture[] = [
  journeyScene('upload-checking-matching', { list: 'checking-matching' }, async (page) => {
    const slow = await shows(page, STATUS_LINES.slow);
    const zip = await shows(page, STATUS_LINES.checkingZip);
    await holdBars(page);
    return { reached: slow && zip, detail: `checking, a .zip checking, matching, and a stalled check; slow line ${slow}; zip line ${zip}; status ${json(await statusLines(page))}` };
  }),
  journeyScene('upload-matched', { list: 'matched', moveOn: 'read' }, async (page) => {
    const found = await shows(page, STATUS_LINES.accepted, SEND_MS);
    const unlisted = await shows(page, STATUS_LINES.acceptedUnlisted, SEND_MS);
    await openEarlier(page);
    return { reached: found && unlisted, detail: `two albums accepted while the page watched, and three earlier; found ${found}; unlisted ${unlisted}` };
  }),
  journeyScene('upload-push-back', { list: 'decided', moveOn: 'read' }, async (page) => {
    const found = await shows(page, 'It’s the release you chose: London Calling, 1979, UK, CBS.', SEND_MS);
    const note = await shows(rowOf(page, DECIDED_ROWS.handedBack), 'Ana left you a note');
    await holdBars(page);
    return { reached: found && note, detail: `uploads asked about, handed back, turned away, and under a chosen release; release line ${found}; note ${note}` };
  }),
  journeyScene('upload-push-back-published', { list: 'push-back' }, async (page) => {
    const row = rowOf(page, FIXTURE.pushedBack);
    await decide(row);
    await pickMove(row, 'It’s a published album');
    const field = await row.getByLabel('MusicBrainz release', { exact: true }).isVisible();
    return { reached: field, detail: `the published choice picked; its address field shown ${field}` };
  }),
  journeyScene('upload-push-back-unlisted', { list: 'push-back' }, async (page) => {
    const row = rowOf(page, FIXTURE.pushedBack);
    await decide(row);
    await pickMove(row, 'It isn’t a published album');
    const artist = await row.getByLabel(NAMES.artist, { exact: true }).isVisible();
    return { reached: artist, detail: `the unpublished choice picked; its names shown ${artist}` };
  }),
  {
    id: 'upload-decide-ask',
    async arrange(context, kit) {
      const [asks, picks, open] = [waiting(1), waiting(2), waiting(3)];
      const { page, ok, detail, unexpected } = await openStoodUp(kit, context, [asks, picks, open], {});
      for (const one of [asks, picks, open]) await decide(rowOf(page, one.submission_id));
      await pickMove(rowOf(page, asks.submission_id), 'Ask an admin');
      await pickMove(rowOf(page, picks.submission_id), 'Cancel the upload');
      const note = await rowOf(page, asks.submission_id).getByLabel(/^Note for the admin/).isVisible();
      const cancel = await rowOf(page, picks.submission_id).getByRole('button', { name: 'Cancel the upload', exact: true }).isVisible();
      return { page, ok: ok && note && cancel && unexpected.length === 0, detail: `${detail}; "Ask an admin" with its note ${note}, "Cancel the upload" ${cancel}, and nothing picked; console ${json(unexpected)}` };
    }
  },
  {
    id: 'upload-cancel-dialog',
    async arrange(context, kit) {
      const { page, ok, detail, unexpected } = await openStoodUp(kit, context, [await asked()], {});
      await press(rowOf(page, FIXTURE.asked), LIST.cancel);
      const open = await page.getByRole('alertdialog').isVisible();
      return { page, ok: ok && open && unexpected.length === 0, detail: `${detail}; the cancel dialog open ${open}; console ${json(unexpected)}` };
    }
  },
  journeyScene('upload-rejected', { list: 'rejected' }, async (page) => {
    const counted = await shows(page, MISTY_LINE);
    const twin = await shows(page, REFUSED.duplicate);
    return { reached: counted && twin, detail: `two refusals on top; counted line ${counted}; twin line ${twin}` };
  }),
  journeyScene('upload-history', { list: 'history', moveOn: 'read' }, async (page) => {
    const found = await shows(page, STATUS_LINES.accepted, SEND_MS);
    await dismissRow(page, fixtureId(0x2d));
    await openEarlier(page);
    const lines = await earlierLines(page);
    const naming = [
      'Ana matched it to London Calling, 1979, UK, CBS.',
      'Ana added it as music that wasn’t published, under these names.',
      `Not added. Ana decided on ${onDay('December 9')}.`
    ].map((said) => lines.some((line) => line.includes(said)));
    return {
      reached: found && !naming.includes(false),
      detail: `one album accepted while the page watched, and the settled ones under Earlier; found ${found}; lines naming the admin ${json(naming)}; earlier ${json(lines)}`
    };
  }),
  journeyScene('upload-every-state', { list: 'every-state', moveOn: 'read' }, async (page) => {
    const found = await shows(page, STATUS_LINES.accepted, SEND_MS);
    const slow = await shows(page, STATUS_LINES.slow);
    await openEarlier(page);
    await holdBars(page);
    return { reached: found && slow, detail: `every server state, and three earlier; found ${found}; slow ${slow}; status ${json(await statusLines(page))}` };
  })
];

interface StateRow {
  state: string;
  id: string;
  name: string;
  line: string;
  stage: number;
  /** Every button the row shows, checked whole where `words` is given. */
  actions: string[];
  /** What the row says under its status line, in order. */
  words?: string[];
  earlier?: string;
}

/**
 * One row a state of the journey (`STATES` in `submissions.ts`), each
 * over the `states` fixture, which holds a submission in every state;
 * its accepted album moves on at the second list read. The page holds
 * no bytes for the uploading one, so it reads as paused, and the
 * cancelled and expired ones fold into "Earlier".
 */
const STATE_ROWS: StateRow[] = [
  { state: 'uploading', id: FIXTURE.uploading, name: 'Prince Far I / Under Heavy Manners', line: 'Paused because the page was closed', stage: 0, actions: ['Choose the files again'] },
  { state: 'checking', id: FIXTURE.checking, name: 'Junior Murvin / Police and Thieves', line: 'Checking the files', stage: 1, actions: [] },
  { state: 'check_unfinished', id: FIXTURE.unfinished, name: 'Junior Murvin / Police and Thieves', line: 'The check didn’t finish', stage: 1, actions: ['Check again', 'Cancel the upload'] },
  { state: 'matching', id: FIXTURE.matching, name: '01 Fisherman', line: 'Looking up the album', stage: 2, actions: [] },
  { state: 'pushed_back', id: FIXTURE.pushedBack, name: 'Lee “Scratch” Perry / Black Ark Dubplates, Vol. 2', line: 'MusicBrainz doesn’t have a match', stage: 2, actions: ['Decide', 'Look it up again'],
    words: [`MusicBrainz is the music database dubplate gets album names from. If the names in your files are wrong, fix them and upload the album again. If nothing changes by ${onDay('December 31')}, dubplate deletes the upload.`] },
  { state: 'asked', id: FIXTURE.asked, name: 'Augustus Pablo / Rockers Dubplates', line: `Waiting for an admin. You asked on ${onDay('December 11')}, and the upload doesn’t expire while it waits.`, stage: 2, actions: ['Cancel'],
    words: ['You: “The label says <b>Vol. 2</b>, 1979.”'] },
  { state: 'match_unavailable', id: FIXTURE.unavailable, name: '01 War Ina Babylon', line: 'Can’t look up albums right now', stage: 2, actions: ['Look it up again', 'Cancel the upload'] },
  { state: 'accepted', id: FIXTURE.millie, name: 'Millie Small / My Boy Lollipop', line: 'Found. It’s being added to this library.', stage: 3, actions: [] },
  { state: 'rejected', id: FIXTURE.misty, name: MISTY_NAME, line: MISTY_LINE, stage: 1, actions: ['Show the 8 tracks', 'Dismiss'] },
  { state: 'cancelled', id: '', name: '', line: `You canceled this on ${onDay('December 11')}.`, stage: 0, actions: [], earlier: 'Burning Spear, Marcus Garvey' },
  { state: 'expired', id: '', name: '', line: `Expired on ${onDay('December 11')}. The upload didn’t finish in time, so dubplate deleted its files.`, stage: 0, actions: [], earlier: 'The Abyssinians, Satta Massagana' }
];

/** The `decided` fixtures' submissions: uploads a person has had a part in. */
const DECIDED_ROWS = {
  notAdded: fixtureId(0x18),
  /** Turned away by an admin whom the member never asked. */
  notAddedUnasked: fixtureId(0x19),
  handedBack: fixtureId(0x1a),
  namedDropped: fixtureId(0x1b),
  checkingYours: fixtureId(0x1d),
  /** An ask closed with a release while the album is still looked up, as the spec's table words it. */
  checkingTheirs: fixtureId(0x1e),
  /** The state the server sends for that: the ask stays open until the release is taken. */
  checkingAdmins: fixtureId(0x22),
  londonCalling: fixtureId(0x1f)
};

/** A row's words under its names, each paragraph with its whitespace made plain, and the buttons it shows. */
async function rowReads(page: Page, id: string): Promise<{ words: string[]; buttons: string[] }> {
  const row = rowOf(page, id);
  const words = await row.locator('[id$="-name"] ~ p').allTextContents();
  const buttons = await row.getByRole('button').evaluateAll((all) => all.map((b) => b.getAttribute('aria-label') ?? b.textContent ?? ''));
  return { words: words.map(plain), buttons: buttons.map(plain) };
}

/**
 * What each row a person decided on says, and its buttons, over the
 * `decided` list, and the lines `dismissed` leaves under "Earlier".
 */
const DECIDED_WANT: { row: string; reads: [id: string, words: string[], buttons: string[]][]; dismissed?: string[] }[] = [
  {
    row: 'not_added',
    reads: [
      [
        DECIDED_ROWS.notAdded,
        ['Ana didn’t add this', '“This is a recording of a radio broadcast, which the group agreed not to keep.” dubplate deleted the uploaded files.'],
        ['Dismiss']
      ],
      [DECIDED_ROWS.notAddedUnasked, ['Ana didn’t add this', 'dubplate deleted the uploaded files.'], ['Dismiss']]
    ],
    dismissed: [
      `Prince Far I, Radio 1 session, 1978 | Not added. Ana decided on ${onDay('December 9')}. | Ana: “This is a recording of a radio broadcast, which the group agreed not to keep.”`,
      `Sugar Minott, Ghetto-ology | Not added. Ana decided on ${onDay('December 11')}.`
    ]
  },
  {
    row: 'handed_back',
    reads: [
      [
        DECIDED_ROWS.handedBack,
        [
          'Ana left you a note',
          'Ana: “MusicBrainz is right: the reissue has 14 tracks. Tracks 13 and 14 are on a bonus 7-inch. Rip that too and upload all 14.”',
          `If nothing changes by ${onDay('January 4', 2027)}, dubplate deletes the upload.`
        ],
        ['Decide', 'Look it up again']
      ]
    ]
  },
  {
    row: 'named_dropped',
    reads: [
      [
        DECIDED_ROWS.namedDropped,
        [
          'dubplate couldn’t add this album under the release you chose.',
          `Try another release, or ask an admin. If nothing changes by ${onDay('December 31')}, dubplate deletes the upload.`
        ],
        ['Decide', 'Look it up again']
      ]
    ]
  },
  {
    row: 'checking_named',
    reads: [
      [DECIDED_ROWS.checkingYours, ['Checking the release you chose'], []],
      [DECIDED_ROWS.checkingTheirs, ['Checking the release Ana chose'], []],
      [DECIDED_ROWS.checkingAdmins, ['Checking the release an admin chose'], []],
      [DECIDED_ROWS.londonCalling, ['Found. It’s being added to this library.', 'It’s the release you chose: London Calling, 1979, UK, CBS.'], []]
    ]
  }
];

/** The verdicts' rows: a row a state, then the actions a row past its bytes offers. */
async function verdictRows(kit: Kit): Promise<void> {
  for (const want of STATE_ROWS) {
    await guardedRow(kit, `upload/state/${want.state}`, async (context) => {
      const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'states', moveOn: 'read' });
      if (want.earlier !== undefined) {
        await openEarlier(page);
        const lines = await earlierLines(page);
        const line = `${want.earlier} | ${want.line}`;
        return {
          fixture: ok,
          property: lines.includes(line) && unexpected.length === 0,
          detail: `${detail}; earlier ${json(lines)}, want ${json(line)}; console ${json(unexpected)}`
        };
      }
      const row = rowOf(page, want.id);
      const shown = await shows(row, want.line, want.state === 'accepted' ? SEND_MS : WAIT_MS);
      const found: string[] = [];
      for (const name of want.actions) if ((await row.getByRole('button', { name, exact: true }).count()) === 1) found.push(name);
      const reads = await rowReads(page, want.id);
      const whole = want.words === undefined || (json(reads.words) === json([want.line, ...want.words]) && json(reads.buttons) === json(want.actions));
      const name = (await row.locator('[id$="-name"] p').allTextContents()).map((t) => t.trim()).join(' / ');
      // The asked upload shares its list with every other state, and each open one's row still shows.
      const missing: string[] = [];
      if (want.state === 'asked') {
        for (const other of STATE_ROWS) if (other.id !== '' && !(await rowOf(page, other.id).isVisible())) missing.push(other.state);
      }
      const stage = await row.locator('.sleeve').getAttribute('class');
      const staged = (stage ?? '').split(' ').includes(`stage-${want.stage}`);
      // A refusal gives its reason in the server's words and lists its tracks with theirs.
      let refusal = true;
      let refusalDetail = '';
      if (want.state === 'rejected') {
        const reason = await shows(row, 'This FLAC is below CD quality. Next: Get a CD-quality or better FLAC and upload that instead.');
        await row.getByRole('button', { name: 'Show the 8 tracks', exact: true }).click();
        const tracks = await row.locator(`#upload-${want.id}-tracks li`).evaluateAll((items) =>
          items.filter((li) => (li as HTMLElement).offsetParent !== null).map((li) => Array.from(li.children, (c) => c.textContent?.trim() ?? '').join(' | '))
        );
        const refused = tracks.filter((t) => t.endsWith(' | below CD quality'));
        refusal = reason && tracks.length === 8 && refused.length === 2 && refused[0] === '03 Almighty I.flac | below CD quality';
        refusalDetail = `; reason shown ${reason}; tracks shown ${json(tracks)}`;
      }
      return {
        fixture: ok,
        property: shown && name === want.name && staged && refusal && found.length === want.actions.length && missing.length === 0 && whole && unexpected.length === 0,
        detail: `${detail}; name ${json(name)}, want ${json(want.name)}; line ${json(want.line)} shown ${shown}; sleeve ${json(stage)}, want stage-${want.stage}${refusalDetail}; actions found ${json(found)} of ${json(want.actions)}; reads ${json(reads)}; rows missing ${json(missing)}; console ${json(unexpected)}`
      };
    });
  }

  // Each upload a person has had a part in, over one list: its words and
  // its buttons whole, so a quotation mark or a button too many fails.
  for (const want of DECIDED_WANT) {
    await guardedRow(kit, `upload/state/${want.row}`, async (context) => {
      const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'decided', moveOn: 'read' });
      const got: { words: string[]; buttons: string[] }[] = [];
      for (const [id, words] of want.reads) {
        await shows(rowOf(page, id), words[0], SEND_MS);
        got.push(await rowReads(page, id));
      }
      const wanted = want.reads.map(([, words, buttons]) => ({ words, buttons }));
      let earlier: string[] = [];
      if (want.dismissed !== undefined) {
        for (const [id] of want.reads) await dismissRow(page, id);
        await openEarlier(page);
        earlier = await earlierLines(page);
      }
      const settled = want.dismissed ?? [];
      return {
        fixture: ok,
        property: json(got) === json(wanted) && json(earlier) === json(settled) && unexpected.length === 0,
        detail: `${detail}; rows ${json(got)}, want ${json(wanted)}; earlier ${json(earlier)}, want ${json(settled)}; console ${json(unexpected)}`
      };
    });
  }

  // The files an album lost read as a count that opens their names, a
  // name holding markup drawn as its text; past the server's hundred names
  // a last line counts the rest.
  await guardedRow(kit, 'upload/not-kept', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'not-kept' });
    await openEarlier(page);
    const read = async (album: string) => {
      const kept = page.locator('details.earlier ul.rows > li', { hasText: album }).locator('details');
      const closed = !(await kept.locator('ul').isVisible());
      await kept.locator('summary').click();
      const items = (await kept.locator('li').allTextContents()).map(plain);
      return {
        closed,
        summary: plain((await kept.locator('summary').textContent()) ?? ''),
        names: items.length,
        last: items.slice(-2),
        keeps: plain((await kept.locator('p').textContent()) ?? ''),
        markup: await kept.locator('b').count()
      };
    };
    const got = [await read('Plastic Beach'), await read('CB 200')];
    const keeps = 'The library keeps music, pictures, rip logs, and PDF booklets.';
    const want = [
      { closed: true, summary: '112 files weren’t kept', names: 101, last: ['Thumbs <b>small</b>.db', 'and 12 more'], keeps, markup: 0 },
      { closed: true, summary: '1 file wasn’t kept', names: 1, last: ['playlist.m3u'], keeps, markup: 0 }
    ];
    return {
      fixture: ok,
      property: json(got) === json(want) && unexpected.length === 0,
      detail: `${detail}; got ${json(got)}, want ${json(want)}; console ${json(unexpected)}`
    };
  });

  // The page's second list read says the album now goes to Unlisted
  // music; the row follows it with no reload.
  await guardedRow(kit, 'upload/route-follows', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'reroute', moveOn: 'read' });
    const loads = await page.evaluate(() => performance.timeOrigin);
    const shown = await shows(rowOf(page, fixtureId(0x12)), 'Being added to Unlisted music', SEND_MS);
    const reads = await rowReads(page, fixtureId(0x12));
    const reloaded = (await page.evaluate(() => performance.timeOrigin)) !== loads;
    return {
      fixture: ok,
      property: shown && !reloaded && unexpected.length === 0,
      detail: `${detail}; unlisted line ${shown}; row ${json(reads)}; reloaded ${reloaded}; console ${json(unexpected)}`
    };
  });

  // A chosen release's country reads as the page's short name for it: the
  // two regions no country list holds by their words, an unknown one left out.
  await guardedRow(kit, 'upload/release-text', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'releases' });
    await openEarlier(page);
    const lines = await earlierLines(page);
    const want = ['1977, UK, CBS', '1977, Jamaica, Studio One', '1977, worldwide, Island', '1977, Europe, Trojan', '1977, Greensleeves', '1977, UK'].map(
      (tail, i) => `The Heptones, Release ${i + 1} | Added to ${kit.siteName} on ${onDay('December 11')}. It’s the release you chose: Party Time, ${tail}.`
    );
    return {
      fixture: ok,
      property: json(lines) === json(want) && unexpected.length === 0,
      detail: `${detail}; earlier ${json(lines)}, want ${json(want)}; console ${json(unexpected)}`
    };
  });

  // An album accepted before the page opened sits in "Earlier" while the
  // library still takes it in, so its line says it is on its way, with
  // its count when tracks are missing, and never that it is there.
  await guardedRow(kit, 'upload/earlier-accepted', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'accepted-earlier' });
    await openEarlier(page);
    const lines = await earlierLines(page);
    const want = [
      'Ruts, The Crack | Found. It’s being added to this library.',
      'Gregory Isaacs, Cool Ruler | Found, with 9 of 10 tracks. It’s being added to this library.',
      'Prince Far I, Dub to Africa | Being added to Unlisted music'
    ];
    return {
      fixture: ok,
      property: json(lines) === json(want) && unexpected.length === 0,
      detail: `${detail}; earlier ${json(lines)}, want ${json(want)}; console ${json(unexpected)}`
    };
  });

  // "Check again" on a check that didn't finish posts `retry_submission`
  // for that submission; the row reads "Checking the files" and takes focus.
  await guardedRow(kit, 'upload/retry', async (context) => {
    const { page, ok, detail, unexpected, posted } = await openJourney(kit, context, {
      list: 'unfinished',
      moveOn: 'retry_submission',
      answers: { retry_submission: 'check-again' }
    });
    const row = rowOf(page, FIXTURE.unfinished);
    await row.getByRole('button', { name: WAITING.checkAgain, exact: true }).click();
    const checking = await shows(row, STATUS_LINES.checking);
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    const gone = await row.getByRole('button', { name: WAITING.checkAgain, exact: true }).count();
    return {
      fixture: ok,
      property:
        posted.retry_submission.length === 1 &&
        posted.retry_submission[0].submission_id === FIXTURE.unfinished &&
        checking &&
        gone === 0 &&
        focused === `upload-${FIXTURE.unfinished}` &&
        unexpected.length === 0,
      detail: `${detail}; posted ${json(posted.retry_submission)}; checking line ${checking}; Check again left ${gone}; focus #${focused}; console ${json(unexpected)}`
    };
  });

  // Under Decide, "It isn’t a published album" opens the form filled from the names the
  // server read; the member changes the album and adds a year, and the
  // post carries those literals. The row reads as on its way into
  // Unlisted music. The operation itself is held by its own Go tests.
  await guardedRow(kit, 'upload/route-unlisted', async (context) => {
    const { page, ok, detail, unexpected, posted } = await openJourney(kit, context, {
      list: 'push-back',
      moveOn: 'route_unlisted',
      answers: { route_unlisted: 'to-unlisted' }
    });
    const row = rowOf(page, FIXTURE.pushedBack);
    await decide(row);
    await pickMove(row, 'It isn’t a published album');
    const artist = row.getByLabel(NAMES.artist, { exact: true });
    const filledArtist = await artist.inputValue();
    const filledAlbum = await row.getByLabel(NAMES.album, { exact: true }).inputValue();
    await row.getByLabel(NAMES.album, { exact: true }).fill('Black Ark Dubplates');
    await row.getByLabel(new RegExp(`^${NAMES.year}`)).fill('1978');
    await row.getByRole('button', { name: 'Add the album', exact: true }).click();
    const done = await shows(row, STATUS_LINES.acceptedUnlisted);
    const want = { submission_id: FIXTURE.pushedBack, entered_artist: 'Lee “Scratch” Perry', entered_album: 'Black Ark Dubplates', entered_year: 1978 };
    const body = posted.route_unlisted[0] ?? {};
    return {
      fixture: ok && filledArtist === 'Lee “Scratch” Perry' && filledAlbum === 'Black Ark Dubplates, Vol. 2',
      property: posted.route_unlisted.length === 1 && json(body) === json(want) && done && unexpected.length === 0,
      detail: `${detail}; filled ${json([filledArtist, filledAlbum])}; posted ${json(posted.route_unlisted)}, want ${json(want)}; unlisted line ${done}; console ${json(unexpected)}`
    };
  });

  // The member's own move carries the kind they pick, after the year, and
  // the form starts on Album.
  await guardedRow(kit, 'upload/route-unlisted-kind', async (context) => {
    const { page, ok, detail, unexpected, posted } = await openJourney(kit, context, {
      list: 'push-back',
      moveOn: 'route_unlisted',
      answers: { route_unlisted: 'to-unlisted' }
    });
    const row = rowOf(page, FIXTURE.pushedBack);
    await decide(row);
    await pickMove(row, 'It isn’t a published album');
    const shown = await enteredKind(row).locator('option:checked').innerText();
    await enteredKind(row).selectOption({ label: 'DJ mix' });
    await row.getByRole('button', { name: 'Add the album', exact: true }).click();
    const done = await shows(row, STATUS_LINES.acceptedUnlisted);
    const want = { submission_id: FIXTURE.pushedBack, entered_artist: 'Lee “Scratch” Perry', entered_album: 'Black Ark Dubplates, Vol. 2', entered_kind: 'dj_mix' };
    return {
      fixture: ok && shown === 'Album',
      property: json(posted.route_unlisted) === json([want]) && done && unexpected.length === 0,
      detail: `${detail}; starts on ${json(shown)}; posted ${json(posted.route_unlisted)}, want ${json(want)}; unlisted line ${done}; console ${json(unexpected)}`
    };
  });

  for (const width of FORM_WIDTHS) {
    await guardedRow(kit, `upload/route-unlisted-form-${width}`, async (context) => {
      const { page, ok, detail } = await openJourney(kit, context, { list: 'push-back' });
      const row = rowOf(page, FIXTURE.pushedBack);
      await decide(row);
      await pickMove(row, 'It isn’t a published album');
      const form = await captureForm(page, row, 'route-unlisted', width);
      return { fixture: ok, property: form.holds, detail: `${detail}; ${form.detail}` };
    });
  }

  // A refused route names its field: the server's detail lands as that
  // field's line under it, the field reads invalid and is described by
  // it, focus moves there, and the row still waits on the member.
  await guardedRow(kit, 'upload/route-unlisted-refused', async (context) => {
    const { page, ok, detail, unexpected, posted } = await openJourney(
      kit,
      context,
      { list: 'push-back', answers: { route_unlisted: 'refused-artist' } },
      REFUSED_ROUTE
    );
    const row = rowOf(page, FIXTURE.pushedBack);
    await decide(row);
    await pickMove(row, 'It isn’t a published album');
    await row.getByRole('button', { name: 'Add the album', exact: true }).click();
    const line = await shows(row, API_DETAILS.invalid_entered_artist);
    const field = await row.getByLabel(NAMES.artist, { exact: true }).evaluate((el) => {
      const describedBy = el.getAttribute('aria-describedby') ?? '';
      return {
        invalid: el.getAttribute('aria-invalid'),
        description: describedBy ? (document.getElementById(describedBy)?.textContent ?? '') : '',
        focused: document.activeElement === el
      };
    });
    const waits = await shows(row, STATUS_LINES.pushed_back);
    return {
      fixture: ok,
      property:
        posted.route_unlisted.length === 1 &&
        line &&
        field.invalid === 'true' &&
        field.description === API_DETAILS.invalid_entered_artist &&
        field.focused &&
        waits &&
        unexpected.length === 0,
      detail: `${detail}; posted ${posted.route_unlisted.length}; error line ${line}; field ${json(field)}; still pushed back ${waits}; console ${json(unexpected)}`
    };
  });

  // Each choice under Decide sends its one request and says what came of
  // it, and no send button stands before a choice. The bodies are compared
  // as the text the page posted, so an empty note or year would show.
  await guardedRow(kit, 'upload/decide-each', async (context) => {
    const uploads = [1, 2, 3, 4, 5].map(waiting);
    const [named, unlisted, blank, noted, canceled] = uploads.map((u) => u.submission_id);
    const { page, ok, detail, unexpected, posted } = await openStoodUp(kit, context, uploads, {
      name_release: { fixture: 'checking', then: { state: 'matching', named_release: { release_id: 'c0ffee00-0000-4000-8000-00000000000a' }, expires_at: undefined } },
      route_unlisted: { fixture: 'to-unlisted', then: { state: 'accepted', route: 'unlisted', album: 'Black Ark Dubplates', expires_at: undefined } },
      ask_admin: { fixture: 'sent', then: { state: 'asked', ask: { asked_at: '2026-12-11T20:36:12Z', note: '' }, expires_at: undefined } },
      cancel_submission: { then: 'gone' }
    });
    const early: number[] = [];
    const open = async (id: string, choice: string): Promise<Locator> => {
      const row = rowOf(page, id);
      await decide(row);
      early.push(await row.locator('button[type="submit"]').count());
      await pickMove(row, choice);
      return row;
    };
    const said: Record<string, boolean> = {};

    let row = await open(named, 'It’s a published album');
    await row.getByLabel('MusicBrainz release', { exact: true }).fill('https://musicbrainz.org/release/c0ffee00-0000-4000-8000-00000000000a');
    await press(row, 'Check this release');
    said.release = (await says(page, 'Checking the release you chose.')) && (await shows(row, 'Checking the release you chose'));

    row = await open(unlisted, 'It isn’t a published album');
    await row.getByLabel(NAMES.album, { exact: true }).fill('Black Ark Dubplates');
    await press(row, 'Add the album');
    said.unlisted = await says(page, 'Black Ark Dubplates is being added.');

    row = await open(blank, 'Ask an admin');
    await row.getByLabel(/^Note for the admin/).fill('   ');
    await press(row, 'Send to an admin');
    said.ask = await says(page, 'Sent to the admins. The answer shows up here.');

    row = await open(noted, 'Ask an admin');
    const max = await row.getByLabel(/^Note for the admin/).getAttribute('maxlength');
    await row.getByLabel(/^Note for the admin/).fill('It’s a <b>live</b> tape.');
    await press(row, 'Send to an admin');
    const askedAgain = await row.getByRole('button', { name: 'Decide', exact: true }).waitFor({ state: 'detached', timeout: WAIT_MS }).then(() => true, () => false);

    row = await open(canceled, 'Cancel the upload');
    await press(row, 'Cancel the upload');
    await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel the upload', exact: true }).click();
    said.cancel = await says(page, 'Canceled the upload.');

    const want: Record<DecideOp, string[]> = {
      ask_admin: [`{"submission_id":"${blank}"}`, `{"submission_id":"${noted}","note":"It’s a <b>live</b> tape."}`],
      name_release: [`{"submission_id":"${named}","release":"https://musicbrainz.org/release/c0ffee00-0000-4000-8000-00000000000a"}`],
      route_unlisted: [`{"submission_id":"${unlisted}","entered_artist":"Lee “Scratch” Perry","entered_album":"Black Ark Dubplates"}`],
      cancel_submission: [`{"submission_id":"${canceled}"}`]
    };
    return {
      fixture: ok,
      property: same(posted, want) && Object.values(said).every(Boolean) && askedAgain && max === '1000' && same(early, [0, 0, 0, 0, 0]) && unexpected.length === 0,
      detail: `${detail}; posted ${json(posted)}, want ${json(want)}; said ${json(said)}; second ask taken ${askedAgain}; note holds ${max}; send buttons before a choice ${json(early)}; console ${json(unexpected)}`
    };
  });

  // Each answer is held for a second, with the send button pressed again
  // meanwhile: one request a choice, and focus stays on the button, which
  // keeps its words.
  await guardedRow(kit, 'upload/decide-once', async (context) => {
    const uploads = [1, 2, 3, 4].map(waiting);
    const { page, ok, detail, unexpected, posted } = await openStoodUp(kit, context, uploads, {
      name_release: { fixture: 'checking', holdMs: 1000, then: { state: 'matching', expires_at: undefined } },
      route_unlisted: { fixture: 'to-unlisted', holdMs: 1000, then: { state: 'accepted', route: 'unlisted', expires_at: undefined } },
      ask_admin: { fixture: 'sent', holdMs: 1000, then: { state: 'asked', ask: { asked_at: '2026-12-11T20:36:12Z', note: '' }, expires_at: undefined } },
      cancel_submission: { holdMs: 1000, then: 'gone' }
    });
    const choices: [op: DecideOp, choice: string, send: string][] = [
      ['name_release', 'It’s a published album', 'Check this release'],
      ['route_unlisted', 'It isn’t a published album', 'Add the album'],
      ['ask_admin', 'Ask an admin', 'Send to an admin'],
      ['cancel_submission', 'Cancel the upload', 'Cancel the upload']
    ];
    const seen: unknown[] = [];
    for (const [i, [op, choice, send]] of choices.entries()) {
      const row = rowOf(page, uploads[i].submission_id);
      await decide(row);
      await pickMove(row, choice);
      if (op === 'name_release') await row.getByLabel('MusicBrainz release', { exact: true }).fill('https://musicbrainz.org/release/c0ffee00-0000-4000-8000-00000000000a');
      const button = row.getByRole('button', { name: send, exact: true });
      await button.focus();
      await page.keyboard.press('Enter');
      if (op === 'cancel_submission') await page.getByRole('alertdialog').getByRole('button', { name: send, exact: true }).click();
      await row.locator('button[type="submit"][aria-disabled="true"]').waitFor({ timeout: WAIT_MS });
      await page.keyboard.press('Enter');
      await page.keyboard.press('Enter');
      const during = await page.evaluate(() => ({ focus: document.activeElement?.textContent?.trim(), spins: document.activeElement?.querySelector('.loading') !== null, dialog: document.querySelector('dialog[open]') !== null }));
      const settled = await row.locator('form').waitFor({ state: 'detached', timeout: WAIT_MS }).then(() => true, () => false);
      seen.push([op, posted[op].length, during, settled]);
    }
    const want = choices.map(([op, , send]) => [op, 1, { focus: send, spins: true, dialog: false }, true]);
    return {
      fixture: ok,
      property: same(seen, want) && unexpected.length === 0,
      detail: `${detail}; requests, focus while held, and form gone ${json(seen)}, want ${json(want)}; console ${json(unexpected)}`
    };
  });

  // A refused address keeps the form: its line stands under the field,
  // which is described by it and has focus with the address still typed,
  // and goes on the next key. The two that say nothing about the address
  // show as the form's notice. Last, an upload that stopped waiting is
  // read again, and its row says where it went, whether or not the server
  // names the reason.
  await guardedRow(kit, 'upload/decide-refusals', async (context) => {
    const [upload, names] = [waiting(1), waiting(2)];
    const answers: Partial<Record<DecideOp, DecideAnswer>> = {
      route_unlisted: { refuse: 'conflict', then: { state: 'accepted', route: 'unlisted', expires_at: undefined } }
    };
    const { page, ok, detail, unexpected } = await openStoodUp(kit, context, [upload, names], answers);
    const row = rowOf(page, upload.submission_id);
    const typed = 'https://musicbrainz.org/release/c0ffee00-0000-4000-8000-00000000000b';
    const field = row.getByLabel('MusicBrainz release', { exact: true });
    const send = row.getByRole('button', { name: 'Check this release', exact: true });
    await decide(row);
    await pickMove(row, 'It’s a published album');
    const lines: [fixture: string, line: string][] = [
      ['not-a-release-link', 'That isn’t a MusicBrainz release address. Copy it from the release’s page. It starts with https://musicbrainz.org/release/.'],
      ['no-such-release', 'MusicBrainz has no release at that address. Check that you copied all of it.'],
      ['release-weak', 'That release doesn’t match your files closely enough to add them under it. Check that it’s the same edition, or ask an admin.'],
      ['release-held', 'That release is already in this library.'],
      ['wrong-count', 'That release doesn’t match your files. It has 14 tracks, and the upload has 12.']
    ];
    const wrong: unknown[] = [];
    for (const [fixture, line] of lines) {
      answers.name_release = { fixture };
      await field.fill(typed);
      await send.click();
      const shown = await shows(row, line);
      const at = await field.evaluate((el: HTMLInputElement) => ({
        invalid: el.getAttribute('aria-invalid'),
        described: (el.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent?.trim() ?? ''),
        focused: document.activeElement === el,
        value: el.value
      }));
      await page.keyboard.press('End');
      await page.keyboard.type('x');
      const after = { left: await row.getByText(line, { exact: true }).count(), invalid: await field.getAttribute('aria-invalid') };
      if (!shown || at.invalid !== 'true' || !at.described.includes(line) || !at.focused || at.value !== typed || after.left !== 0 || after.invalid !== null) {
        wrong.push({ fixture, shown, at, after });
      }
    }
    for (const [fixture, line] of [
      ['musicbrainz-unreachable', 'dubplate can’t reach MusicBrainz right now. Try again in a few minutes.'],
      ['busy', 'That didn’t go through. Try again.']
    ]) {
      answers.name_release = { fixture };
      await field.fill(typed);
      await send.click();
      const shown = await shows(row.locator('.alert'), line);
      const at = { invalid: await field.getAttribute('aria-invalid'), value: await field.inputValue(), times: await row.getByText(line, { exact: true }).count() };
      if (!shown || !same(at, { invalid: null, value: typed, times: 1 })) wrong.push({ fixture, shown, at });
    }
    // Enter in the field moves no focus, so the line has to be announced.
    answers.name_release = { fixture: 'no-such-release' };
    await field.press('Enter');
    const heard = await shows(page.locator('#announce-assertive'), 'MusicBrainz has no release at that address. Check that you copied all of it.');
    answers.name_release = { fixture: 'not-waiting', then: { state: 'accepted', route: 'unlisted', expires_at: undefined } };
    await send.click();
    const moved = await wentTo(row, STATUS_LINES.acceptedUnlisted);
    const form = await row.locator('form').count();
    const other = rowOf(page, names.submission_id);
    await decide(other);
    await pickMove(other, 'It isn’t a published album');
    await press(other, 'Add the album');
    const namesMoved = (await wentTo(other, STATUS_LINES.acceptedUnlisted)) && (await other.locator('form').count()) === 0;
    return {
      fixture: ok,
      property: wrong.length === 0 && heard && moved && namesMoved && form === 0 && unexpected.length === 0,
      detail: `${detail}; refusals that did not hold ${json(wrong)}; announced after Enter in the field ${heard}; read again once it stopped waiting ${moved}, and after a refusal with no reason ${namesMoved}, forms left ${form}; console ${json(unexpected)}`
    };
  });

  // Decide moves focus to its first choice, and Close back to Decide. A
  // canceled row hands focus to the next row's first control, and the last
  // one to the heading. Enter on a radio sends too, and a refusal leaves
  // focus on the send button.
  await guardedRow(kit, 'upload/decide-focus', async (context) => {
    const [stays, goes] = [waiting(1), waiting(2)];
    const { page, ok, detail, unexpected } = await openStoodUp(kit, context, [stays, goes, await asked()], { cancel_submission: { then: 'gone' }, ask_admin: { refuse: 'unavailable', holdMs: 500 } });
    const focus = () =>
      page.evaluate(() => {
        const el = document.activeElement;
        const text = el instanceof HTMLInputElement ? el.closest('label')?.querySelector('span span, span')?.textContent : (el?.getAttribute('aria-label') ?? el?.textContent);
        return `${el?.closest('[id^="upload-"]')?.id ?? el?.id ?? ''} ${el?.tagName} ${text?.trim()}`;
      });
    const row = rowOf(page, goes.submission_id);
    await decide(row);
    await page.waitForTimeout(100);
    const first = await focused(row.getByRole('radio').first());
    await row.getByRole('button', { name: 'Close', exact: true }).click();
    await page.waitForTimeout(100);
    const back = await row.getByRole('button', { name: 'Decide', exact: true }).evaluate((el) => document.activeElement === el && el.getAttribute('aria-expanded') === 'false');
    await decide(row);
    await pickMove(row, 'Cancel the upload');
    const confirm = async (from: Locator, name: string, id: string): Promise<string> => {
      await from.getByRole('button', { name, exact: true }).click();
      await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel the upload', exact: true }).click();
      await rowOf(page, id).waitFor({ state: 'detached', timeout: WAIT_MS });
      // Long enough for a late move of focus to show.
      await page.waitForTimeout(250);
      return focus();
    };
    const next = await confirm(row, 'Cancel the upload', goes.submission_id);
    const last = await confirm(rowOf(page, FIXTURE.asked), LIST.cancel, FIXTURE.asked);
    const left = await uploadRowsOf(page).count();
    const other = rowOf(page, stays.submission_id);
    await decide(other);
    await pickMove(other, 'Ask an admin');
    await other.getByRole('radio', { name: 'Ask an admin', exact: true }).press('Enter');
    await other.locator('.alert').waitFor({ timeout: WAIT_MS });
    const entered = await focused(other.getByRole('button', { name: 'Send to an admin', exact: true }));
    return {
      fixture: ok && left === 1,
      property: first && back && entered && next.startsWith(`upload-${FIXTURE.asked} BUTTON`) && last.startsWith('uploads-heading ') && unexpected.length === 0,
      detail: `${detail}; opened on its first choice ${first}; closed to Decide ${back}; canceled with a row after it, focus on ${json(next)}; canceled last, focus on ${json(last)}; ${left} row left; sent from the radio and refused, focus on the send button ${entered}; console ${json(unexpected)}`
    };
  });

  // Canceling an upload that waits on a person asks first, with "Keep it"
  // focused and the dialog described by what canceling does. An upload
  // still being sent ends at once, with no dialog, so it never takes focus
  // on its Cancel from the row before it. The dialog closes by itself when
  // the upload moves on, and a cancel refused with no reason shows where
  // the upload went.
  await guardedRow(kit, 'upload/cancel-asks', async (context) => {
    const first = await asked();
    const sending: Wire = { ...LISTED, submission_id: FIXTURE.uploading, state: 'uploading' };
    await context.addInitScript(() => {
      addEventListener('DOMContentLoaded', () => {
        const open = HTMLDialogElement.prototype.showModal;
        HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
          document.documentElement.dataset.dialogs = String(Number(document.documentElement.dataset.dialogs ?? 0) + 1);
          open.call(this);
        };
      });
    });
    const [answered, taken] = [5, 6].map((n) => ({ ...first, submission_id: fixtureId(0x40 + n) }));
    const answers: Partial<Record<DecideOp, DecideAnswer>> = { cancel_submission: { then: 'gone' } };
    const { page, ok, detail, unexpected, posted, change } = await openStoodUp(kit, context, [first, sending, answered, taken], answers);
    const cancel = rowOf(page, FIXTURE.asked).getByRole('button', { name: LIST.cancel, exact: true });
    const dialog = page.getByRole('alertdialog');
    await cancel.click();
    const opened = await dialog.evaluate((el) => ({
      name: document.getElementById(el.getAttribute('aria-labelledby') ?? '')?.textContent,
      description: document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent,
      buttons: Array.from(el.querySelectorAll('button'), (b) => b.textContent),
      focus: document.activeElement?.textContent,
      outlined: el.querySelector('button:last-child')?.matches('.btn-error.btn-outline')
    }));
    await page.keyboard.press('Enter');
    await dialog.waitFor({ state: 'hidden', timeout: WAIT_MS });
    await page.waitForTimeout(250);
    const kept = { sent: posted.cancel_submission.length, back: await focused(cancel) };
    await cancel.click();
    await dialog.getByRole('button', { name: 'Cancel the upload', exact: true }).click();
    const gone = await rowOf(page, FIXTURE.asked).waitFor({ state: 'detached', timeout: WAIT_MS }).then(() => true, () => false);
    const afterAsked = [...posted.cancel_submission];
    await page.waitForTimeout(250);
    const passed = await focused(rowOf(page, FIXTURE.uploading));
    await rowOf(page, FIXTURE.uploading).getByRole('button', { name: LIST.cancel, exact: true }).click();
    const ended = await rowOf(page, FIXTURE.uploading).waitFor({ state: 'detached', timeout: WAIT_MS }).then(() => true, () => false);
    const dialogs = await page.evaluate(() => document.documentElement.dataset.dialogs);
    const accepted = { state: 'accepted', route: 'unlisted', ask: undefined, expires_at: undefined };
    await press(rowOf(page, answered.submission_id), LIST.cancel);
    await dialog.waitFor({ timeout: WAIT_MS });
    change(answered.submission_id, accepted);
    await dialog.waitFor({ state: 'hidden', timeout: WAIT_MS });
    await page.waitForTimeout(250);
    const overtaken = { sent: posted.cancel_submission.length, onRow: await focused(rowOf(page, answered.submission_id)) };
    answers.cancel_submission = { refuse: 'conflict', then: accepted };
    await press(rowOf(page, taken.submission_id), LIST.cancel);
    await press(dialog, 'Cancel the upload');
    const went = await wentTo(rowOf(page, taken.submission_id), STATUS_LINES.acceptedUnlisted);
    await page.waitForTimeout(250);
    const refusedCancel = { sent: posted.cancel_submission.length, went, onRow: await focused(rowOf(page, taken.submission_id)) };
    const want = {
      name: 'Cancel “Rockers Dubplates”?',
      description: 'dubplate deletes the uploaded files. Your own copies stay where they are.',
      buttons: ['Keep it', 'Cancel the upload'],
      focus: 'Keep it',
      outlined: true
    };
    return {
      fixture: ok,
      property:
        same(opened, want) &&
        same(kept, { sent: 0, back: true }) &&
        gone &&
        same(afterAsked, [`{"submission_id":"${FIXTURE.asked}"}`]) &&
        ended &&
        passed &&
        dialogs === '2' &&
        same(overtaken, { sent: 2, onRow: true }) &&
        same(refusedCancel, { sent: 3, went: true, onRow: true }) &&
        unexpected.length === 0,
      detail: `${detail}; dialog ${json(opened)}, want ${json(want)}; after "Keep it" ${json(kept)}; canceled ${gone} by ${json(afterAsked)}; focus passed to the sending row and not its Cancel ${passed}; the sending one ended ${ended}, ${dialogs} dialogs opened by then; one moved on under its dialog ${json(overtaken)}; one refused with no reason ${json(refusedCancel)}; console ${json(unexpected)}`
    };
  });

  // Dismiss moves a refusal to "Earlier" and focus to the heading; after a
  // reload the browser still holds the dismissal, so the refusal sits in
  // "Earlier" with its counted line and no longer on top.
  await guardedRow(kit, 'upload/dismiss-persists', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'rejected' });
    const row = rowOf(page, FIXTURE.misty);
    await shows(row, MISTY_LINE);
    await row.getByRole('button', { name: REFUSED.dismiss, exact: true }).click();
    const left = await row.waitFor({ state: 'detached', timeout: WAIT_MS }).then(() => true, () => false);
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    await page.reload({ waitUntil: 'load' });
    await rowOf(page, FIXTURE.duplicate).waitFor({ timeout: WAIT_MS });
    const back = await rowOf(page, FIXTURE.misty).count();
    await openEarlier(page);
    const lines = await earlierLines(page);
    const want = `${MISTY_NAME} | Not added on ${onDay('December 11')}. ${MISTY_LINE}.`;
    const counted = await page.locator('details.earlier').getByText('6 tracks').count();
    return {
      fixture: ok,
      property: left && focused === 'uploads-heading' && back === 0 && lines.includes(want) && counted === 0 && unexpected.length === 0,
      detail: `${detail}; left the rows ${left}; focus #${focused}; on top after reload ${back}; counts of the tracks that passed ${counted}; earlier ${json(lines)}, want ${json(want)}; console ${json(unexpected)}`
    };
  });

  // With two or more uploads waiting on the member, the summary above the
  // list links to each, the refusal and the pushed-back album, in the
  // row's own words; the twin of what the library holds asks nothing and
  // is left out. Following a link focuses its row.
  await guardedRow(kit, 'upload/summary-links', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, { list: 'every-state' });
    const summary = page.locator('section[aria-labelledby="uploads-heading"] .alert');
    await summary.waitFor({ timeout: WAIT_MS });
    await shows(page, MISTY_LINE);
    const heading = (await summary.locator('p.font-semibold').textContent())?.trim() ?? '';
    const links = await summary.locator('a').evaluateAll((as) => as.map((a) => ({ href: a.getAttribute('href'), text: a.textContent?.trim() })));
    const want = [
      { href: `#upload-${FIXTURE.misty}`, text: `${MISTY_NAME}: ${MISTY_LINE}` },
      { href: `#upload-${FIXTURE.pushedBack}`, text: 'Black Ark Dubplates, Vol. 2: MusicBrainz doesn’t have a match' }
    ];
    await summary.locator(`a[href="#upload-${FIXTURE.pushedBack}"]`).click();
    const focused = await page.evaluate(() => document.activeElement?.id ?? '');
    return {
      fixture: ok,
      property: heading === '2 uploads need your attention' && json(links) === json(want) && focused === `upload-${FIXTURE.pushedBack}` && unexpected.length === 0,
      detail: `${detail}; heading ${json(heading)}; links ${json(links)}, want ${json(want)}; focus after the link #${focused}; console ${json(unexpected)}`
    };
  });
}

/**
 * The catalog fixtures' submissions (`fixtures/list_submissions/catalog*.json`):
 * four albums the page watches move on from their lookup, and two
 * already in this library when it opens.
 */
const CATALOG = {
  /** Accepted with 20 of its release's 24 tracks. */
  tightenUp: fixtureId(0x11),
  /** Admitted whole. */
  funkyKingston: fixtureId(0x12),
  /** Admitted with 20 of 24 tracks, over two discs. */
  foundationSka: fixtureId(0x13),
  /** Accepted, then refused at admission as a twin of what the library holds. */
  twoSevensClash: fixtureId(0x14)
};

/** The catalog journey: the page's second list read moves every album on. */
const CATALOG_JOURNEY: Journey = { list: 'catalog', moveOn: 'read' };

/** What a row shows: its status line whole, that line's ink, its sleeve's stage, and its missing tracks' list. */
async function rowShows(page: Page, id: string, line: string): Promise<{ shown: boolean; status: string; ink: string; stage: string; label: string; missing: string[]; markup: number }> {
  const row = rowOf(page, id);
  const shown = await shows(row, line, SEND_MS);
  const status = row.locator('[id$="-name"] + p');
  const list = row.locator(`#upload-${id}-missing + ul`);
  return {
    shown,
    status: ((await status.textContent()) ?? '').trim(),
    ink: (await status.getAttribute('class'))?.split(' ').find((c) => c.startsWith('text-ink-')) ?? '',
    stage: (await row.locator('.sleeve').getAttribute('class'))?.split(' ').find((c) => c.startsWith('stage-')) ?? '',
    label: (await list.count()) === 1 ? await list.evaluate((ul) => document.getElementById(ul.getAttribute('aria-labelledby') ?? '')?.textContent?.trim() ?? '') : '',
    missing: (await list.locator('li').allTextContents()).map((t) => t.trim()),
    markup: await list.locator('i, b').count()
  };
}

/** What a row with a missing tracks' list shows once its list has arrived, read after its status line. */
async function listedRow(page: Page, id: string, line: string): Promise<Awaited<ReturnType<typeof rowShows>>> {
  await rowShows(page, id, line);
  await rowOf(page, id).locator(`#upload-${id}-missing + ul li`).first().waitFor({ timeout: SEND_MS }).catch(() => undefined);
  return rowShows(page, id, line);
}

/**
 * The catalog's rows: an album in this library, an album with tracks
 * missing on its way in and in, and an accepted album admission refused.
 * Each reads the catalog journey from fixtures that
 * `TestUploadFixturesMatchTheServer` holds to the server's real answers,
 * and asserts each line whole, with its curly apostrophe.
 */
async function catalogRows(kit: Kit): Promise<void> {
  // An album the page watched go in names the library in the good
  // ink at the last stage and stays above "Earlier"; one already in when
  // the page opened sits in "Earlier" with the same line and its day.
  // Once every upload is in, the section says the page can close.
  await guardedRow(kit, 'upload/admitted', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, CATALOG_JOURNEY);
    const line = `Added to ${kit.siteName}`;
    const seen = await rowShows(page, CATALOG.funkyKingston, line);
    const onTop = await uploadRowsOf(page).filter({ has: page.locator(`#upload-${CATALOG.funkyKingston}-name`) }).count();
    await openEarlier(page);
    const earlier = await earlierLines(page);
    const wantEarlier = `Dennis Brown, Visions of Dennis Brown | ${line} on ${onDay('December 14')}`;
    const doneEarly = await page.getByText('All done. You can close this page.', { exact: true }).count();
    await interceptJourney(context, { list: 'done', moveOn: 'read' });
    await page.reload({ waitUntil: 'load' });
    await rowShows(page, CATALOG.funkyKingston, line);
    const done = await shows(page, 'All done. You can close this page.');
    return {
      fixture: ok,
      property:
        seen.shown &&
        seen.status === line &&
        doneEarly === 0 &&
        done &&
        seen.ink === 'text-ink-success' &&
        seen.stage === 'stage-3' &&
        seen.missing.length === 0 &&
        onTop === 1 &&
        earlier.includes(wantEarlier) &&
        unexpected.length === 0,
      detail: `${detail}; row ${json(seen)}; above Earlier ${onTop}; all done ${doneEarly} before, ${done} once it is the only upload; earlier ${json(earlier)}, want ${json(wantEarlier)}; console ${json(unexpected)}`
    };
  });

  // An accepted album with tracks missing gives its count in the found
  // line and lists the missing tracks under their label, in the release's
  // order; a title holding markup is drawn as its text.
  await guardedRow(kit, 'upload/accepted-incomplete', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, CATALOG_JOURNEY);
    const line = 'Found, with 20 of 24 tracks. It’s being added to this library.';
    const after = await listedRow(page, CATALOG.tightenUp, line);
    const want = ['5. Long Shot (Bus’ Me Bet)', '11. Fattie Bum-Bum <i>Version</i>', '18. Return of Django', '23. Wreck a Buddy'];
    return {
      fixture: ok,
      property:
        after.shown &&
        after.status === line &&
        after.ink === 'text-ink-success' &&
        after.stage === 'stage-3' &&
        after.label === 'Missing tracks' &&
        json(after.missing) === json(want) &&
        after.markup === 0 &&
        unexpected.length === 0,
      detail: `${detail}; row ${json(after)}; want line ${json(line)} and missing ${json(want)}; console ${json(unexpected)}`
    };
  });

  // An admitted album with tracks missing reads its count in the
  // library's line, and a two-disc album names each missing track's disc;
  // one already in when the page opened gives its count in "Earlier".
  await guardedRow(kit, 'upload/admitted-incomplete', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, CATALOG_JOURNEY);
    const line = 'In this library, with 20 of 24 tracks';
    const seen = await listedRow(page, CATALOG.foundationSka, line);
    const want = ['1-5. Freedom Sounds', '1-9. Guns of Navarone', '2-3. Eastern Standard Time', '2-12. Confucius'];
    await openEarlier(page);
    const earlier = await earlierLines(page);
    const wantEarlier = 'Gregory Isaacs, Cool Ruler | In this library, with 9 of 10 tracks';
    return {
      fixture: ok,
      property:
        seen.shown &&
        seen.status === line &&
        seen.ink === 'text-ink-success' &&
        seen.stage === 'stage-3' &&
        seen.label === 'Missing tracks' &&
        json(seen.missing) === json(want) &&
        earlier.includes(wantEarlier) &&
        unexpected.length === 0,
      detail: `${detail}; row ${json(seen)}; want line ${json(line)} and missing ${json(want)}; earlier ${json(earlier)}, want ${json(wantEarlier)}; console ${json(unexpected)}`
    };
  });

  // An accepted album that admission refused reads as any refusal of a
  // twin: "Already in this library" in the error ink, at the lookup's
  // stage, with the twin's reassurance and Dismiss.
  await guardedRow(kit, 'upload/rejected-at-admission', async (context) => {
    const { page, ok, detail, unexpected } = await openJourney(kit, context, CATALOG_JOURNEY);
    const seen = await rowShows(page, CATALOG.twoSevensClash, 'Already in this library');
    const row = rowOf(page, CATALOG.twoSevensClash);
    const more = await shows(row, 'You don’t need to upload it again.');
    const dismiss = await row.getByRole('button', { name: 'Dismiss', exact: true }).count();
    const first = await uploadRowsOf(page).first().getAttribute('id');
    return {
      fixture: ok,
      property:
        seen.shown &&
        seen.status === 'Already in this library' &&
        seen.ink === 'text-ink-error' &&
        seen.stage === 'stage-2' &&
        more &&
        dismiss === 1 &&
        first === `upload-${CATALOG.twoSevensClash}` &&
        unexpected.length === 0,
      detail: `${detail}; row ${json(seen)}; reassurance ${more}; Dismiss ${dismiss}; first row #${first}; console ${json(unexpected)}`
    };
  });
}

/** The catalog's capture states, one a row, each over the catalog journey once it has moved on. */
const catalogCaptures: PageCapture[] = [
  journeyScene('upload-admitted', { list: 'done', moveOn: 'read' }, async (page) => {
    const done = await shows(page, LIST.allDone, SEND_MS);
    return { reached: done, detail: `the only upload gone into this library while the page watched; all done ${done}` };
  }),
  journeyScene('upload-accepted-incomplete', CATALOG_JOURNEY, async (page) => {
    await rowShows(page, CATALOG.tightenUp, 'Found, with 20 of 24 tracks. It’s being added to this library.');
    const listed = await shows(rowOf(page, CATALOG.tightenUp), '5. Long Shot (Bus’ Me Bet)', SEND_MS);
    return { reached: listed, detail: `an accepted album with four tracks missing; list shown ${listed}` };
  }),
  journeyScene('upload-admitted-incomplete', CATALOG_JOURNEY, async (page) => {
    await rowShows(page, CATALOG.foundationSka, 'In this library, with 20 of 24 tracks');
    const listed = await shows(rowOf(page, CATALOG.foundationSka), '1-5. Freedom Sounds', SEND_MS);
    await openEarlier(page);
    return { reached: listed, detail: `an admitted two-disc album with four tracks missing, and two earlier; list shown ${listed}` };
  }),
  journeyScene('upload-rejected-at-admission', CATALOG_JOURNEY, async (page) => {
    const seen = await rowShows(page, CATALOG.twoSevensClash, 'Already in this library');
    return { reached: seen.shown, detail: `an accepted album refused at admission as a twin; ${json(seen)}` };
  })
];

/** The page's capture states: the ones before upload, then "Your uploads"', then the verdicts', then the catalog's. */
export const uploadCaptures: PageCapture[] = [...readyCaptures, ...sendingCaptures, ...verdictCaptures, ...catalogCaptures];
