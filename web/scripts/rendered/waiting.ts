/**
 * The rows of "Waiting on you": the library mockup's scenes, the order of
 * the list, what an email's link lands on, and how the page reads again.
 * Each signs in through a freshly minted link and loads the page's
 * document from the real server. Unless a row says otherwise it answers
 * `list_waiting`, `get_me`, `find_albums`, and the stored pictures
 * itself, from `fixtures/list_waiting/` and `fixtures/find_albums/`, which
 * `TestQueueFixturesMatchTheServer` and `TestReportFixturesMatchTheServer`
 * hold to the server's answers, with the clock set to the mockup's week. The
 * scene rows write a screenshot each under `rendered-captures/waiting/`.
 */
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Locator, Page } from 'playwright';
import {
  alertText,
  answerCovers,
  answerWrite,
  appears,
  callOperation,
  captureScene,
  focused,
  guardedRow,
  held,
  json,
  openAs,
  politeAnnouncement,
  press,
  reported,
  same,
  type Answering,
  type Kit
} from './rows.ts';

const SCENE_DIR = 'rendered-captures/waiting';
const TITLE = 'Waiting on you';
const HEADING = 'For you to decide';
const NONE = 'Nothing is waiting on you.';

/** The mockup's two scene widths. */
const WIDTHS = [390, 1280];
const DESKTOP = { width: 1280, height: 900 };
const NOW = new Date('2026-12-22T20:00:00Z');

const NBSP = '\u00a0';
/** A day of this December as a line says it. */
const december = (day: number): string => `December${NBSP}${day}`;

/** The upload fixtures give the ask in place `n` this id, which is well formed and names nothing on the test server. */
const askId = (n: number): string => `0190a000000070008000${n.toString(16).padStart(12, '0')}`;

const fixture = (name: string, operation = 'list_waiting'): Promise<string> =>
  readFile(fileURLToPath(new URL(`./fixtures/${operation}/${name}.json`, import.meta.url)), 'utf8');

/** What a row's intercepts answer and saw. */
interface Served {
  /** Each `list_waiting` body the page sent, in order. */
  reads: unknown[];
  /** The fixture the next read answers. */
  name: string;
  /** The album each `find_albums` asked for, in order. */
  looks: string[];
  /** The `find_albums` fixture that answers for an album, by its id. One that is left out isn't in the library. */
  albums: Record<string, string>;
  /** The display name `get_me` answers. */
  viewer: string;
  /** Answers the next reads with this instead: a dropped connection, or an ended session. */
  fail: 'offline' | 'signed-out' | null;
  /** The settled ask's album, in place of the fixture's. */
  album?: string;
  /** Holds back `get_me` until it resolves. */
  meWaits?: Promise<void>;
  /** How many things `get_me` says wait on the viewer, one fewer after each one settled. Left out, it says nothing of them. */
  waiting?: number;
  /** The ids of the asks, reports, and stopped albums that no later read lists. */
  settled: Set<string>;
  /** When and why the stopped album stopped, in place of the fixture's. */
  stop?: { stopped_at: string; cause: string };
  /** The title of every report's album, in place of the fixture's. */
  title?: string;
}

/** Answers the page's reads in `context` with the fixture `name`, to an admin called `viewer`. */
async function serve(context: BrowserContext, name: string, viewer = 'Geoff'): Promise<Served> {
  const served: Served = { reads: [], name, looks: [], albums: {}, viewer, fail: null, settled: new Set() };
  await context.clock.setFixedTime(NOW);
  await context.route('**/api/v1/get_me', async (route) => {
    await served.meWaits;
    return route.fulfill(json({ display_name: served.viewer, admin: true, ...(served.waiting !== undefined && { waiting: served.waiting }) }));
  });
  await context.route('**/api/v1/list_waiting', async (route) => {
    const sent = route.request().postDataJSON() as { submission_id?: string };
    served.reads.push(sent);
    if (served.fail === 'offline') return route.abort();
    if (served.fail === 'signed-out') return route.fulfill(json({ error: { code: 'unauthenticated', message: '' } }, 401));
    const { settled, ...answer } = JSON.parse(await fixture(served.name)) as {
      asks: { submission_id: string }[];
      reports: { report_id: string; album: object }[];
      stopped: { submission_id: string }[];
      settled?: { album: string };
    };
    const rest = {
      ...answer,
      asks: answer.asks.filter((ask) => !served.settled.has(ask.submission_id)),
      reports: answer.reports
        .filter((report) => !served.settled.has(report.report_id))
        .map((report) => ({ ...report, album: { ...report.album, ...(served.title !== undefined && { title: served.title }) } })),
      stopped: answer.stopped.filter((album) => !served.settled.has(album.submission_id)).map((album) => ({ ...album, ...served.stop }))
    };
    // The server says how an ask ended only to a request that names one.
    if (settled === undefined || sent.submission_id === undefined) return route.fulfill(json(rest));
    return route.fulfill(json({ ...rest, settled: { ...settled, album: served.album ?? settled.album } }));
  });
  await context.route('**/api/v1/find_albums', async (route) => {
    const { album_id: albumId } = route.request().postDataJSON() as { album_id: string };
    served.looks.push(albumId);
    return route.fulfill({ status: 200, contentType: 'application/json', body: await fixture(served.albums[albumId] ?? 'none', 'find_albums') });
  });
  await answerCovers(context);
  return served;
}

/** What the intercept of one write saw, and what it answers next. */
interface Writes extends Answering {
  /** Each body the page sent, in order. */
  sent: unknown[];
}

/**
 * Answers `operation` in `context`, and drops what it settles from what
 * `served` lists. A retry settles nothing: the server answers it first
 * and tries the album later. A new release settles no report either.
 */
async function takeWrites(
  context: BrowserContext,
  served: Served,
  operation: 'decide_ask' | 'answer_report' | 'dismiss_report' | 'retry_stopped' | 'drop_stopped' | 'change_release'
): Promise<Writes> {
  const writes: Writes = { sent: [], refuse: null, hold: null };
  await answerWrite<{ submission_id: string } | { report_id: string }>(
    context,
    operation,
    writes,
    (body) => void writes.sent.push(body),
    (body) => {
      if (operation === 'retry_stopped' || operation === 'change_release') return;
      served.settled.add('report_id' in body ? body.report_id : body.submission_id);
      if (served.waiting !== undefined) served.waiting--;
    }
  );
  return writes;
}

const rowAt = (page: Page, n: number): Locator => page.locator(`#waiting-${askId(n)}`);

const buttonOf = (row: Locator, name: string): Locator => row.getByRole('button', { name, exact: true });

const decideButton = (row: Locator): Locator => buttonOf(row, 'Decide');

/** Presses a busy `button` by the keyboard, which reaches it where a click falls through to the page behind. */
const pressBusy = (button: Locator): Promise<void> => button.press('Enter');

/** The stopped album's place in the fixtures. */
const STOPPED = 0x15;

/** The report on "Live at Fabrik Hamburg" in the `list` fixture, its album, and the album of the report after it. */
const REPORTED = 0x0b;
const REPORTED_ALBUM = askId(0x6f);
const OTHER_ALBUM = askId(0x70);

/** The address of the release that the `fix` fixtures name. */
const RELEASE = 'https://musicbrainz.org/release/6f0b4a9e-2c1d-4b7e-9a53-1d2e3f405162';

const fixDialog = (page: Page): Locator => page.getByRole('dialog', { name: 'Fix “Live at Fabrik Hamburg”', exact: true });

const releaseField = (page: Page): Locator => fixDialog(page).getByRole('textbox', { name: 'MusicBrainz release', exact: true });

/** Opens the report's panel, and the dialog from there. */
async function openFix(page: Page): Promise<void> {
  const row = rowAt(page, REPORTED);
  await buttonOf(row, 'Answer').click();
  await press(row, 'Fix this album');
  await fixDialog(page).waitFor();
}

/** Hides `page`'s tab, or shows it again, without telling the page. */
const hide = (page: Page, hidden: boolean): Promise<void> =>
  page.evaluate((on) => {
    if (on) Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' });
    else Reflect.deleteProperty(document, 'visibilityState');
  }, hidden);

/** Moves a paused clock three seconds on `times` times, and gives each read it starts time to land. */
async function passThrees(page: Page, times: number): Promise<void> {
  for (let i = 0; i < times; i++) {
    await page.clock.runFor(3000);
    await page.waitForTimeout(100);
  }
}

/** Opens `row`'s form and picks `choice` there. */
async function choose(row: Locator, choice: string): Promise<void> {
  await decideButton(row).click();
  await row.getByRole('radio', { name: choice, exact: true }).click();
}

/** Whether `locator`'s element comes to hold the focus. */
const takesFocus = (locator: Locator): Promise<boolean> => appears(locator.and(locator.page().locator(':focus')));

const openPage = (kit: Kit, context: BrowserContext, viewport: { width: number; height: number }, path = 'waiting') =>
  openAs(kit, context, 'admin', path, TITLE, viewport);

/**
 * Opens the page in a tab the run's console sweep does not track, since
 * Chromium logs every request that fails.
 */
async function openUntracked(kit: Kit, context: BrowserContext, viewport: { width: number; height: number }): Promise<Page> {
  await kit.signIn(context, 'admin');
  const page = await context.newPage();
  await page.setViewportSize(viewport);
  await page.goto(new URL('waiting', kit.base).href, { waitUntil: 'load' });
  return page;
}

/** Each row's lines as they read, the bar's tone first where it has one. */
const rowsOf = (page: Page): Promise<string[][]> =>
  page.locator('main .rows > li').evaluateAll((rows) =>
    rows.map((row) => [
      ...['need', 'bad'].filter((tone) => row.classList.contains(tone)),
      ...[...row.querySelectorAll('p')].map((p) => p.textContent.trim().replace(/[^\S\u00a0]+/g, ' '))
    ])
  );

const namesOf = async (page: Page): Promise<string[]> => (await rowsOf(page)).map((lines) => lines.find((l) => l !== 'need' && l !== 'bad') ?? '');

/** Tells `page` that its tab was hidden and shown again. */
const comeBack = (page: Page): Promise<unknown> => page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));

interface Scene {
  name: string;
  fixture: string;
  /** The names on the page's rows. */
  names: string[];
  /** True to take a second screenshot at night, named `<scene>-night`. */
  nightToo?: boolean;
}

const LIST = [
  'Black Ark Dubplates, Vol. 2',
  'Live at Fabrik Hamburg',
  'Dub to Africa',
  'My Boy Lollipop',
  'Heart of the Congos (live at the Rainbow, 1977)'
];

const SCENES: Scene[] = [
  { name: 'list', fixture: 'list', names: LIST, nightToo: true },
  { name: 'stopped', fixture: 'stopped', names: ['Mile High', ...LIST] },
  { name: 'empty', fixture: 'empty', names: [] }
];

/** What the page says of an ask that no longer waits, by its fixture and the reader's name. */
const SETTLED: [fixture: string, viewer: string, line: string][] = [
  ['settled-release', 'Geoff', 'Ana already chose a release for “Black Ark Dubplates, Vol. 2”.'],
  ['settled-unlisted', 'Geoff', 'Ana already chose Unlisted music for “Black Ark Dubplates, Vol. 2”.'],
  ['settled-back', 'Geoff', 'Ana already asked for a change to “Black Ark Dubplates, Vol. 2”.'],
  ['settled-reject', 'Geoff', 'Ana already decided not to add “Black Ark Dubplates, Vol. 2”.'],
  ['settled-cancelled', 'Geoff', 'Ana canceled “Black Ark Dubplates, Vol. 2”, so there’s nothing left to decide.'],
  ['settled-gone', 'Geoff', 'dubplate no longer has the files for “Black Ark Dubplates, Vol. 2”, so there’s nothing left to decide.'],
  ['settled-back', 'Ana', 'You already asked for a change to “Black Ark Dubplates, Vol. 2”.']
];

/**
 * Runs the page's rows:
 *
 * - `waiting/{list,stopped,empty,offline}-*`: the mockup's scenes, the
 *   list at night too. In `offline` the read never reaches the server.
 * - `waiting/order`: the stopped album leads, and a report older than an
 *   ask comes before it.
 * - `waiting/words`: each line an ask or a report can say that no scene
 *   shows.
 * - `waiting/causes`: why an album stopped, by each cause.
 * - `waiting/open-item`: an email's link sends its id and lands on its row.
 * - `waiting/open-settled`: a link to an ask that no longer waits says how
 *   it ended, by each outcome.
 * - `waiting/open-bad-id`: a link whose id is no id sends none.
 * - `waiting/reads-again`: the page reads again when it is shown again,
 *   and a read that fails leaves the last list up and says so.
 * - `waiting/decide-{390,1280}`, `waiting/dropped-{390,1280}`: the mockup's
 *   scenes of an open form, which an email's link opens, and of an ask
 *   back from a release that failed. `decide` also takes a screenshot
 *   of the names and of the note.
 * - `waiting/decide-each`: what each choice sends and says, and where the
 *   focus goes as each row leaves.
 * - `waiting/unlisted-kind`: the kind an admin picks goes out with the move,
 *   and a kind already given fills the form and goes out again.
 * - `waiting/note-required`: a blank note is refused before it is sent.
 * - `waiting/reject`: the question first, then a sign-in too old for it.
 * - `waiting/decided-first`: another admin's decision, and an upload that
 *   its member canceled, each while the form was open.
 * - `waiting/count-follows`: the header's count after a decision.
 * - `waiting/dropped`: whose release failed, the names an earlier
 *   decision left, and a release with the wrong number of tracks.
 * - `waiting/report-{390,1280}`, `waiting/drop-dialog-{390,1280}`: the
 *   mockup's scenes of a report's open form, and of the question that
 *   giving up on a stopped album asks.
 * - `waiting/report-each`: what an answer and a dismissal send and say, a
 *   blank answer, and where the focus goes.
 * - `waiting/report-closed`: another admin's answer, and a dismissal, each
 *   while the form was open.
 * - `waiting/fix-{390,1280}`, `waiting/fix-progress-{390,1280}`: the
 *   mockup's scenes of the dialog that changes an album's release, and of
 *   a report whose album's files are updating, each at night too.
 * - `waiting/fix-prefill`: the address the dialog starts from, by what
 *   the library holds as the release's id, what Save sends, and the ways
 *   out of the dialog.
 * - `waiting/fix-progress`: the files' progress after a save, on a clock
 *   the row moves, and when the page reads it.
 * - `waiting/fix-failed`: an update that fails, seen as it happens and by
 *   a page opened later.
 * - `waiting/fix-refusals`: where each refusal shows, and what it keeps.
 * - `waiting/retry`: how a new try of a stopped album ends, on a clock the
 *   row moves, and when the page reads the list meanwhile.
 * - `waiting/drop-stopped`: the question first, then a sign-in too old for
 *   it, and an album that another admin settled.
 * - `waiting/member`: a member with a good link, all from the real server.
 * - `waiting/real-server`: nothing is intercepted. The member reports a
 *   seeded album, the admin answers in the page, and the member's reports
 *   hold the answer.
 */
export async function waitingRows(kit: Kit): Promise<void> {
  for (const scene of SCENES) {
    for (const width of WIDTHS) {
      const name = `${scene.name}-${width}`;
      await guardedRow(kit, `waiting/${name}`, async (context) => {
        await serve(context, scene.fixture);
        const { page, ready } = await openPage(kit, context, { width, height: 1400 });
        await page.emulateMedia({ colorScheme: 'light' });
        const names = await namesOf(page);
        const section = page.getByRole('region', { name: HEADING, exact: true });
        const none = (await section.getByText(NONE, { exact: true }).count()) === 1;
        await captureScene(page, SCENE_DIR, name);
        if (scene.nightToo) {
          await page.emulateMedia({ colorScheme: 'dark' });
          await captureScene(page, SCENE_DIR, `${scene.name}-night-${width}`);
        }
        return {
          fixture: ready,
          property: same(names, scene.names) && none === (scene.names.length === 0),
          detail: `rows ${JSON.stringify(names)}; says nothing is waiting ${none}`
        };
      });
    }
  }

  for (const width of WIDTHS) {
    await guardedRow(kit, `waiting/offline-${width}`, async (context) => {
      const served = await serve(context, 'list');
      served.fail = 'offline';
      const page = await openUntracked(kit, context, { width, height: 1400 });
      const panel = page.locator('main .alert-error').filter({ hasText: 'This page didn’t load' });
      const said = await appears(panel.getByText('We couldn’t reach the server. Check your connection and try again.', { exact: true }));
      await captureScene(page, SCENE_DIR, `offline-${width}`);
      served.fail = null;
      await panel.getByRole('button', { name: 'Try again', exact: true }).click();
      const back = await appears(page.locator('main .rows'));
      return { fixture: served.reads.length === 2, property: said && back, detail: `said ${said}; the list after "Try again" ${back}` };
    });
  }

  await guardedRow(kit, 'waiting/order', async (context) => {
    await serve(context, 'order');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const rows = await rowsOf(page);
    const section = page.getByRole('region', { name: HEADING, exact: true });
    const counted = (await section.getByText('3, oldest first', { exact: true }).count()) === 1;
    return {
      fixture: ready,
      property:
        counted &&
        same(rows, [
          [
            'bad',
            'Mile High',
            'by Millie Small, uploaded by Rob',
            `This album stopped partway into ${kit.siteName} on ${december(22)} because one of its files changed on the server. No other uploads can be added until you settle this one.`
          ],
          ['Live at Fabrik Hamburg', 'by The Skatalites', `Rob reported wrong names. Sent ${december(18)}.`],
          ['Dub to Africa', 'by Prince Far I, 10 tracks', `Tomas uploaded this, and MusicBrainz doesn’t have a match. Sent ${december(20)}.`]
        ]),
      detail: `"3, oldest first" ${counted}; rows ${JSON.stringify(rows)}`
    };
  });

  await guardedRow(kit, 'waiting/words', async (context) => {
    await serve(context, 'rows', 'Ana');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const dropped = (chose: string, day: number): string =>
      `Rob uploaded this, and dubplate couldn’t add it under the release ${chose} chose. Try another release, or choose something else. Sent ${december(day)}.`;
    const live = ['Live at Fabrik Hamburg', 'by The Skatalites'];
    const rows = await rowsOf(page);
    const wantRows = [
      ['need', 'Dub to Africa', 'by Prince Far I, 1 track', dropped('you', 10)],
      ['need', 'Dub to Africa', 'by Prince Far I, 10 tracks', dropped('Lucia', 11)],
      ['An upload with no name', `Tomas uploaded this, and MusicBrainz doesn’t have a match. Sent ${december(12)}.`],
      ['Heart of the Congos', 'by The Congos, 3 tracks', `Tomas uploaded this, and MusicBrainz doesn’t have a match. Sent ${december(13)}.`],
      [...live, `Mara reported wrong names. Sent ${december(14)}.`],
      [...live, `Mara reported missing or misplaced tracks. Sent ${december(15)}.`],
      [...live, `Mara reported another problem on track 4, “Latin Goes Ska”. Sent ${december(16)}.`],
      [...live, `Mara reported bad audio. Sent ${december(17)}.`]
    ];
    return { fixture: ready, property: same(rows, wantRows), detail: `rows ${JSON.stringify(rows)}` };
  });

  await guardedRow(kit, 'waiting/causes', async (context) => {
    const served = await serve(context, 'stopped');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const causes: string[] = [];
    for (const name of ['stopped', 'held', 'other']) {
      served.name = name;
      await page.reload({ waitUntil: 'load' });
      await page.locator('main .rows').waitFor();
      causes.push((await rowsOf(page))[0].at(-1) ?? '');
    }
    return {
      fixture: ready,
      property: same(causes, [
        `This album stopped partway into ${kit.siteName} on ${december(17)} because one of its files changed on the server. No other uploads can be added until you settle this one.`,
        `${kit.siteName} already has Mile High or one of its tracks, so dubplate stopped adding the album. No other uploads can be added until you settle this one.`,
        'dubplate couldn’t finish adding Mile High, and the server’s log has the error. No other uploads can be added until you settle this one.'
      ]),
      detail: `causes ${JSON.stringify(causes)}`
    };
  });

  await guardedRow(kit, 'waiting/open-item', async (context) => {
    const served = await serve(context, 'list');
    // Tall enough for the row with its form open, and short enough that the row, the last one, ends below the screen until the page scrolls.
    const { page, ready } = await openPage(kit, context, { width: 390, height: 700 }, `waiting?open=${askId(3)}`);
    // Again, so that the page opens at that height.
    await page.reload({ waitUntil: 'load' });
    await page.locator('main .rows').waitFor();
    const row = page.locator('main .rows > li').filter({ hasText: 'Heart of the Congos' });
    const lands = await focused(row);
    const { top, bottom } = await row.evaluate((el) => el.getBoundingClientRect().toJSON() as DOMRect);
    const scrolled = await page.evaluate(() => window.scrollY);
    const seen = top >= 0 && bottom <= 700 && bottom + scrolled > 700;
    const opens = await row.getByRole('radio').count();
    const tabindex = await row.getAttribute('tabindex');
    const others = await page.locator('main .rows > li[tabindex]').count();
    // On a screen shorter than the row, its name is what shows.
    await page.setViewportSize({ width: 390, height: 100 });
    await page.reload({ waitUntil: 'load' });
    await row.waitFor();
    const tall = await row.evaluate((el) => {
      const box = el.getBoundingClientRect();
      return { over: box.height > window.innerHeight, top: box.top };
    });
    const alerts = await alertText(page);
    return {
      fixture: ready && tall.over && same(await namesOf(page), LIST),
      property: lands && seen && opens === 4 && tall.top >= 0 && tall.top < 100 && tabindex === '-1' && others === 1 && alerts.length === 0 && served.reads.length === 3 && served.reads.every((read) => same(read, { submission_id: askId(3) })),
      detail: `focused ${lands}, ${opens} choices open, from ${top} to ${bottom} px after scrolling ${scrolled}, or from ${tall.top} px on a short screen, tabindex ${tabindex} on ${others} row; alerts ${JSON.stringify(alerts)}; sent ${JSON.stringify(served.reads)}`
    };
  });

  await guardedRow(kit, 'waiting/open-settled', async (context) => {
    const served = await serve(context, 'settled-release');
    const said: { alerts: string[]; spoken: string; names: string[] }[] = [];
    let page: Page | undefined;
    let ready = true;
    for (const [name, as] of SETTLED) {
      served.name = name;
      served.viewer = as;
      if (page === undefined) ({ page, ready } = await openPage(kit, context, DESKTOP, `waiting?open=${askId(1)}`));
      else await page.reload({ waitUntil: 'load' });
      await page.locator('main .alert').waitFor();
      await page.locator('#name-menu').filter({ hasText: as }).waitFor();
      said.push({ alerts: await alertText(page), spoken: await politeAnnouncement(page), names: await namesOf(page) });
    }
    const info = await page!.locator('main .alert-info').count();

    // The line waits for the reader's own name, and a long album name wraps on a phone.
    const me = held();
    served.meWaits = me.until;
    served.album = 'Prince_Far_I_-_Cry_Tuff_Dub_Encounter_Chapter_One_1978_Vinyl_Rip_FLAC';
    await page!.setViewportSize({ width: 390, height: 900 });
    await page!.reload({ waitUntil: 'load' });
    await page!.locator('main .rows').waitFor();
    const early = await alertText(page!);
    me.release();
    const late = await reported(page!, `You already asked for a change to “${served.album}”.`);
    const wide = await page!.evaluate(() => document.documentElement.scrollWidth);
    return {
      fixture: ready && said.every(({ names }) => same(names, ['Dub to Africa'])) && served.reads.every((read) => same(read, { submission_id: askId(1) })),
      property:
        same(
          said.map(({ alerts, spoken }) => [alerts, spoken]),
          SETTLED.map(([, , line]) => [[line], line])
        ) &&
        info === 1 &&
        early.length === 0 &&
        late &&
        wide === 390,
      detail: `${JSON.stringify(said)}; an info alert ${info}; before the reader's name ${JSON.stringify(early)}, after it ${late}; ${wide} px wide at 390`
    };
  });

  await guardedRow(kit, 'waiting/open-bad-id', async (context) => {
    // An id sent would be answered with how that ask ended, and show an alert.
    const served = await serve(context, 'settled-back');
    const { page, ready } = await openPage(kit, context, DESKTOP, 'waiting?open=../upload');
    const names = await namesOf(page);
    const alerts = await alertText(page);
    return {
      fixture: ready && same(names, ['Dub to Africa']),
      property: same(served.reads, [{}]) && alerts.length === 0,
      detail: `sent ${JSON.stringify(served.reads)}; alerts ${JSON.stringify(alerts)}`
    };
  });

  await guardedRow(kit, 'waiting/reads-again', async (context) => {
    const served = await serve(context, 'list');
    const STALE = 'We couldn’t check for changes, so this list may be out of date. Check your connection and reload the page.';
    const page = await openUntracked(kit, context, DESKTOP);
    // The first read fails, so coming back is what brings the list, and it lands on the row all the same.
    served.fail = 'offline';
    await page.goto(new URL(`waiting?open=${askId(3)}`, kit.base).href, { waitUntil: 'load' });
    await page.locator('main .alert-error').waitFor();
    served.fail = null;
    await comeBack(page);
    const row = page.locator('main .rows > li').filter({ hasText: 'Heart of the Congos' });
    await row.waitFor();
    const landed = await focused(row);
    const before = served.reads.length;

    served.fail = 'offline';
    await comeBack(page);
    const told = await reported(page, STALE);
    const kept = same(await namesOf(page), LIST) && (await focused(row));

    // The row in focus is gone from the next answer, so its focus goes to the section's heading.
    served.fail = null;
    served.name = 'order';
    await comeBack(page);
    await row.waitFor({ state: 'detached' });
    const names = await namesOf(page);
    const cleared = (await alertText(page)).length === 0;
    const heading = await focused(page.getByRole('heading', { name: HEADING, exact: true }));
    const reads = served.reads.length - before;

    served.fail = 'signed-out';
    await comeBack(page);
    const out = await appears(page.locator('main').getByRole('link', { name: 'Go to the sign-in page', exact: true }));
    return {
      fixture: true,
      property: landed && told && kept && same(names, ['Mile High', 'Live at Fabrik Hamburg', 'Dub to Africa']) && cleared && heading && reads === 2 && out,
      detail: `landed after a failed first read ${landed}; failed read told ${told}, list and focus kept ${kept}; then ${JSON.stringify(names)}, alert gone ${cleared}, focus on the heading ${heading}, ${reads} reads; a sign-in offered once the session ends ${out}`
    };
  });

  for (const width of WIDTHS) {
    await guardedRow(kit, `waiting/decide-${width}`, async (context) => {
      await serve(context, 'list');
      const { page, ready } = await openPage(kit, context, { width, height: 1400 }, `waiting?open=${askId(1)}`);
      await page.emulateMedia({ colorScheme: 'light' });
      const row = rowAt(page, 1);
      const choices = await row.getByRole('radio').evaluateAll((radios) => radios.map((radio) => (radio as HTMLInputElement).labels?.[0]?.textContent.trim().replace(/\s+/g, ' ')));
      const forms = await page.locator('main .rows form').count();
      await captureScene(page, SCENE_DIR, `decide-${width}`);
      await row.getByRole('radio', { name: 'It isn’t a published album', exact: true }).click();
      await captureScene(page, SCENE_DIR, `decide-names-${width}`);
      await row.getByRole('radio', { name: 'Ask Ana to change it', exact: true }).click();
      const hint = (await row.getByText('Ana sees it on Add music and has 30 more days to act on it.', { exact: true }).count()) === 1;
      await captureScene(page, SCENE_DIR, `decide-note-${width}`);
      const wide = await page.evaluate(() => document.documentElement.scrollWidth);
      return {
        fixture: ready && same(await namesOf(page), LIST),
        property:
          forms === 1 &&
          hint &&
          wide === width &&
          same(choices, [
            'It’s a published album Find the album’s release page on MusicBrainz and paste its address. dubplate checks it against the files.',
            'It isn’t a published album It’s added to Unlisted music under the names you enter here.',
            'Ask Ana to change it With a note saying what to change.',
            'Don’t add it dubplate deletes the uploaded files.'
          ]),
        detail: `${forms} form open, choices ${JSON.stringify(choices)}; the note's hint ${hint}; ${wide} px wide`
      };
    });

    await guardedRow(kit, `waiting/dropped-${width}`, async (context) => {
      await serve(context, 'dropped');
      const { page, ready } = await openPage(kit, context, { width, height: 1400 }, `waiting?open=${askId(1)}`);
      await page.emulateMedia({ colorScheme: 'light' });
      const rows = await rowsOf(page);
      await captureScene(page, SCENE_DIR, `dropped-${width}`);
      return {
        fixture: ready && rows.length === 2,
        property: rows.every(([tone]) => tone === 'need'),
        detail: `rows ${JSON.stringify(rows)}`
      };
    });
  }

  await guardedRow(kit, 'waiting/decide-each', async (context) => {
    const served = await serve(context, 'rows');
    const decisions = await takeWrites(context, served, 'decide_ask');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const said: string[][] = [];
    const landed: boolean[] = [];
    /** Notes what the page says once the row in place `n` is gone, and whether `next` has the focus. */
    const leaves = async (n: number, next: Locator): Promise<void> => {
      await rowAt(page, n).waitFor({ state: 'detached' });
      landed.push(await takesFocus(next));
      said.push([...(await alertText(page)), await politeAnnouncement(page)]);
    };

    await decideButton(rowAt(page, 0x29)).click();
    const first = await focused(rowAt(page, 0x29).getByRole('radio').first());
    await press(rowAt(page, 0x29), 'Close');
    const back = await takesFocus(decideButton(rowAt(page, 0x29)));

    await choose(rowAt(page, 0x29), 'It’s a published album');
    await rowAt(page, 0x29).getByLabel('MusicBrainz release', { exact: true }).fill('https://musicbrainz.org/release/c0ffee00-0000-4000-8000-00000000000a');
    await press(rowAt(page, 0x29), 'Check this release');
    await leaves(0x29, decideButton(rowAt(page, 0x2a)));

    await choose(rowAt(page, 0x2a), 'Ask Rob to change it');
    await rowAt(page, 0x2a).getByLabel(/^Note for Rob/).fill('Track 3 is <b>cut off</b>. Send it again.');
    await press(rowAt(page, 0x2a), 'Ask Rob to change it');
    await leaves(0x2a, decideButton(rowAt(page, 0x2b)));

    await choose(rowAt(page, 0x2b), 'Don’t add it');
    await rowAt(page, 0x2b).getByLabel(/^Note for Tomas/).fill('We have this one.');
    await press(rowAt(page, 0x2b), 'Don’t add it');
    await press(page.getByRole('alertdialog'), 'Don’t add it');
    await leaves(0x2b, decideButton(rowAt(page, 0x2c)));

    // The names stand as an earlier decision left them.
    await choose(rowAt(page, 0x2c), 'It isn’t a published album');
    await press(rowAt(page, 0x2c), 'Add the album');
    await leaves(0x2c, buttonOf(rowAt(page, 0x33), 'Answer'));

    const left = await namesOf(page);
    const wantSaid = [
      'Checking the release you chose for Dub to Africa. Rob sees that on Add music.',
      'Sent your note to Rob about Dub to Africa.',
      'An upload with no name wasn’t added. Tomas sees your note on Add music.',
      'Heart of the Congos is being added. Tomas sees that on Add music.'
    ];
    return {
      fixture: ready && served.settled.size === 4,
      property:
        first &&
        back &&
        same(decisions.sent, [
          { submission_id: '0190a000000070008000000000000029', move: 'release', release: 'https://musicbrainz.org/release/c0ffee00-0000-4000-8000-00000000000a' },
          { submission_id: '0190a00000007000800000000000002a', move: 'back', note: 'Track 3 is <b>cut off</b>. Send it again.' },
          { submission_id: '0190a00000007000800000000000002b', move: 'reject', note: 'We have this one.' },
          { submission_id: '0190a00000007000800000000000002c', move: 'unlisted', artist: 'The Congos', album: 'Heart of the Congos' }
        ]) &&
        same(
          said,
          wantSaid.map((line) => [line, line])
        ) &&
        landed.every(Boolean) &&
        same(left, Array(4).fill('Live at Fabrik Hamburg')),
      detail: `opening goes to the first choice ${first}, Close back to Decide ${back}; sent ${JSON.stringify(decisions.sent)}; said ${JSON.stringify(said)}; focus went on ${JSON.stringify(landed)}; left ${JSON.stringify(left)}`
    };
  });

  await guardedRow(kit, 'waiting/unlisted-kind', async (context) => {
    const served = await serve(context, 'dropped');
    const decisions = await takeWrites(context, served, 'decide_ask');
    const page = await openUntracked(kit, context, DESKTOP);
    const starts: string[] = [];
    const ungiven = rowAt(page, 1);
    const given = rowAt(page, 2);
    for (const row of [ungiven, given]) {
      await choose(row, 'It isn’t a published album');
      starts.push(await row.getByLabel('Kind', { exact: true }).locator('option:checked').innerText());
      if (row === ungiven) await row.getByLabel('Kind', { exact: true }).selectOption({ label: 'Spoken word' });
      await press(row, 'Add the album');
      await row.waitFor({ state: 'detached' });
    }
    return {
      fixture: served.settled.size === 2,
      property:
        same(starts, ['Album', 'Live']) &&
        same(decisions.sent, [
          { submission_id: '0190a000000070008000000000000001', move: 'unlisted', artist: 'Lee “Scratch” Perry', album: 'Black Ark Dubplates, Vol. 2', entered_kind: 'spoken_word' },
          { submission_id: '0190a000000070008000000000000002', move: 'unlisted', artist: 'Prince Far I', album: 'Dub to Africa', year: 1979, entered_kind: 'live' }
        ]),
      detail: `the kinds start as ${JSON.stringify(starts)}; sent ${JSON.stringify(decisions.sent)}`
    };
  });

  await guardedRow(kit, 'waiting/note-required', async (context) => {
    const served = await serve(context, 'list');
    const decisions = await takeWrites(context, served, 'decide_ask');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const row = rowAt(page, 1);
    const note = row.getByLabel(/^Note for Ana/);
    const seen: Record<string, boolean> = {};
    await decideButton(row).click();
    for (const [choice, line] of [
      ['Ask Ana to change it', 'Write a note so Ana knows what to change.'],
      ['Don’t add it', 'Write a note so Ana knows why.']
    ]) {
      await row.getByRole('radio', { name: choice, exact: true }).click();
      await note.fill('   ');
      await press(row, choice);
      seen[`${choice}: says why`] = await appears(row.getByText(line, { exact: true }));
      seen[`${choice}: focus on the note`] = await takesFocus(note);
      seen[`${choice}: marked wrong`] = (await note.getAttribute('aria-invalid')) === 'true';
      seen[`${choice}: asks nothing`] = (await page.locator('dialog[open]').count()) === 0;
      await note.fill('T');
      seen[`${choice}: typing clears it`] = (await row.getByText(line, { exact: true }).count()) === 0;
    }
    return {
      fixture: ready,
      property: Object.values(seen).every(Boolean) && decisions.sent.length === 0,
      detail: `${JSON.stringify(seen)}; sent ${JSON.stringify(decisions.sent)}`
    };
  });

  await guardedRow(kit, 'waiting/reject', async (context) => {
    const served = await serve(context, 'list');
    const decisions = await takeWrites(context, served, 'decide_ask');
    const page = await openUntracked(kit, context, DESKTOP);
    const row = rowAt(page, 1);
    const send = row.getByRole('button', { name: 'Don’t add it', exact: true });
    const note = row.getByLabel(/^Note for Ana/);
    const dialog = page.getByRole('alertdialog');
    await choose(row, 'Don’t add it');
    await note.fill('We have this one.');
    await send.click();
    await dialog.waitFor();
    const asked = await dialog.locator('p').allTextContents();
    await press(dialog, 'Cancel');
    await dialog.waitFor({ state: 'hidden' });
    const kept = (await takesFocus(send)) && decisions.sent.length === 0;

    decisions.refuse = { status: 403, code: 'reauthentication_required' };
    await send.click();
    await press(dialog, 'Don’t add it');
    const told = await reported(page, 'This change needs a recent sign-in. Sign in again in this browser, then try it again.');
    const link = await row.getByRole('link', { name: /^Sign in again/ }).count();
    const typed = await note.inputValue();

    decisions.refuse = null;
    await press(row, 'Try again');
    await row.waitFor({ state: 'detached' });
    const next = await takesFocus(buttonOf(rowAt(page, 0x0b), 'Answer'));
    const body = { submission_id: '0190a000000070008000000000000001', move: 'reject', note: 'We have this one.' };
    return {
      fixture: served.settled.size === 1,
      property:
        same(asked, ['Don’t add “Black Ark Dubplates, Vol. 2”?', 'dubplate deletes the uploaded files, and Ana sees your note.']) &&
        kept &&
        told &&
        link === 1 &&
        typed === 'We have this one.' &&
        same(decisions.sent, [body, body]) &&
        next,
      detail: `asked ${JSON.stringify(asked)}; Cancel sends nothing and gives the focus back ${kept}; told to sign in ${told}, ${link} link, note still ${JSON.stringify(typed)}; sent ${JSON.stringify(decisions.sent)}; focus on the next row's Answer ${next}`
    };
  });

  await guardedRow(kit, 'waiting/decided-first', async (context) => {
    const served = await serve(context, 'list');
    const decisions = await takeWrites(context, served, 'decide_ask');
    const page = await openUntracked(kit, context, DESKTOP);
    const seen: unknown[] = [];
    const cases = [
      // The server's answer for a decided ask carries no detail (askWaits in internal/intake/decideops.go).
      { refusal: { decided: { by: 'Ana', outcome: 'release' } }, then: 'settled-release' },
      { refusal: { detail: 'not_waiting', decided: { by: 'Ana', outcome: 'release' } }, then: 'settled-release' },
      { refusal: { detail: 'not_waiting', closed: { outcome: 'cancelled', who: 'Ana' } }, then: 'settled-cancelled' }
    ];
    for (const { refusal, then } of cases) {
      served.name = 'list';
      await page.reload({ waitUntil: 'load' });
      const row = rowAt(page, 1);
      await choose(row, 'Ask Ana to change it');
      await row.getByLabel(/^Note for Ana/).fill('Track 3 is cut off.');
      served.reads = [];
      served.name = then;
      decisions.refuse = { status: 409, code: 'conflict', ...refusal };
      await press(row, 'Ask Ana to change it');
      await row.waitFor({ state: 'detached' });
      await page.locator('main .alert').waitFor();
      seen.push([[...served.reads], await alertText(page), await politeAnnouncement(page), await namesOf(page), await takesFocus(decideButton(rowAt(page, 2)))]);
    }
    const released = 'Ana already chose a release for “Black Ark Dubplates, Vol. 2”.';
    const canceled = 'Ana canceled “Black Ark Dubplates, Vol. 2”, so there’s nothing left to decide.';
    const read = [{ submission_id: '0190a000000070008000000000000001' }];
    return {
      fixture: decisions.sent.length === 3,
      property: same(seen, [
        [read, [released], released, ['Dub to Africa'], true],
        [read, [released], released, ['Dub to Africa'], true],
        [read, [canceled], canceled, ['Dub to Africa'], true]
      ]),
      detail: `read, alerts, spoken, rows, focus on the next Decide: ${JSON.stringify(seen)}`
    };
  });

  await guardedRow(kit, 'waiting/count-follows', async (context) => {
    const served = await serve(context, 'list');
    served.waiting = 3;
    await takeWrites(context, served, 'decide_ask');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const count = page.locator('#name-menu .nav-count');
    const before = (await count.textContent())?.trim();
    const row = rowAt(page, 2);
    await choose(row, 'It isn’t a published album');
    await press(row, 'Add the album');
    await row.waitFor({ state: 'detached' });
    const follows = await appears(count.filter({ hasText: /^2$/ }));
    return { fixture: ready && before === '3', property: follows, detail: `the header says ${before}, then ${(await count.textContent())?.trim()}` };
  });

  await guardedRow(kit, 'waiting/dropped', async (context) => {
    const served = await serve(context, 'dropped');
    const decisions = await takeWrites(context, served, 'decide_ask');
    const page = await openUntracked(kit, context, DESKTOP);
    await page.locator('main .rows').waitFor();
    const lines = (await rowsOf(page)).map((row) => row[3]);

    const mine = rowAt(page, 1);
    await choose(mine, 'It’s a published album');
    await mine.getByLabel('MusicBrainz release', { exact: true }).fill('c0ffee00-0000-4000-8000-00000000000a');
    decisions.refuse = { status: 400, code: 'invalid_request', tracks: { release: 14, upload: 12 } };
    await press(mine, 'Check this release');
    const counted = await appears(mine.getByText('That release doesn’t match Rob’s files. It has 14 tracks, and the upload has 12.', { exact: true }));

    const theirs = rowAt(page, 2);
    await choose(theirs, 'It isn’t a published album');
    const names = await theirs.locator('input[type="text"]').evaluateAll((inputs) => inputs.map((input) => (input as HTMLInputElement).value));
    return {
      fixture: decisions.sent.length === 1,
      property:
        counted &&
        same(names, ['Prince Far I', 'Dub to Africa', '1979']) &&
        same(lines, [
          `Rob uploaded this, and dubplate couldn’t add it under the release you chose. Try another release, or choose something else. Sent ${december(18)}.`,
          `Rob uploaded this, and dubplate couldn’t add it under the release Ana chose. Try another release, or choose something else. Sent ${december(18)}.`
        ]),
      detail: `lines ${JSON.stringify(lines)}; the wrong count names Rob ${counted}; the names start as ${JSON.stringify(names)}`
    };
  });

  for (const width of WIDTHS) {
    await guardedRow(kit, `waiting/report-${width}`, async (context) => {
      await serve(context, 'list');
      const { page, ready } = await openPage(kit, context, { width, height: 1400 });
      await page.emulateMedia({ colorScheme: 'light' });
      const row = rowAt(page, 0x0b);
      await buttonOf(row, 'Answer').click();
      const hint = await appears(row.getByText('Rob sees it on Report a problem. If you dismiss the report, you can leave this empty.', { exact: true }));
      const buttons = await row.locator('form').getByRole('button').allInnerTexts();
      const wide = await page.evaluate(() => document.documentElement.scrollWidth);
      await captureScene(page, SCENE_DIR, `report-${width}`);
      return {
        fixture: ready && same(await namesOf(page), LIST),
        property: hint && same(buttons, ['Send the answer', 'Dismiss the report', 'Close']) && wide === width,
        detail: `the note's hint ${hint}; buttons ${JSON.stringify(buttons)}; ${wide} px wide`
      };
    });

    await guardedRow(kit, `waiting/drop-dialog-${width}`, async (context) => {
      await serve(context, 'stopped');
      const { page, ready } = await openPage(kit, context, { width, height: 900 });
      await page.emulateMedia({ colorScheme: 'light' });
      await buttonOf(rowAt(page, STOPPED), 'Don’t add it').click();
      const dialog = page.getByRole('alertdialog');
      const shown = await appears(dialog);
      await captureScene(page, SCENE_DIR, `drop-dialog-${width}`);
      const buttons = await dialog.getByRole('button').allInnerTexts();
      return { fixture: ready, property: shown && buttons.includes('Don’t add it') && buttons.includes('Cancel'), detail: `dialog ${shown}, buttons ${JSON.stringify(buttons)}` };
    });
  }

  await guardedRow(kit, 'waiting/report-each', async (context) => {
    const served = await serve(context, 'list');
    const answers = await takeWrites(context, served, 'answer_report');
    const dismissals = await takeWrites(context, served, 'dismiss_report');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const row = rowAt(page, 0x0b);
    const note = row.getByLabel(/^Answer for Rob/);
    const blank = row.getByText('Write an answer for Rob, or dismiss the report.', { exact: true });
    const seen: Record<string, boolean> = {};
    const said: string[][] = [];
    const leaves = async (n: number, next: Locator): Promise<void> => {
      await rowAt(page, n).waitFor({ state: 'detached' });
      seen[`focus goes on from ${n}`] = await takesFocus(next);
      said.push([...(await alertText(page)), await politeAnnouncement(page)]);
    };

    await buttonOf(row, 'Answer').click();
    seen['opening goes to the answer'] = await takesFocus(note);
    await press(row, 'Close');
    seen['Close goes back'] = await takesFocus(buttonOf(row, 'Answer'));
    await buttonOf(row, 'Answer').click();
    await note.fill('   ');
    await press(row, 'Send the answer');
    seen['a blank answer says why'] = await appears(blank);
    seen['focus on the answer'] = await takesFocus(note);
    seen['marked wrong'] = (await note.getAttribute('aria-invalid')) === 'true';
    seen['sends nothing'] = answers.sent.length === 0;
    await note.fill('The names are <b>fixed</b> now.');
    seen['typing clears it'] = (await blank.count()) === 0;
    const answering = held();
    answers.hold = answering.until;
    await press(row, 'Send the answer');
    seen['a spinner while it sends'] = await appears(row.locator('.loading'));
    await pressBusy(buttonOf(row, 'Send the answer'));
    await pressBusy(buttonOf(row, 'Dismiss the report'));
    // An impatient second click takes the focus off the button, and the next row still gets it.
    await buttonOf(row, 'Send the answer').click({ force: true });
    seen['a second click leaves the button'] = !(await focused(buttonOf(row, 'Dismiss the report')));
    answering.release();
    await leaves(0x0b, decideButton(rowAt(page, 2)));

    await buttonOf(rowAt(page, 0x0c), 'Answer').click();
    await press(rowAt(page, 0x0c), 'Dismiss the report');
    await leaves(0x0c, decideButton(rowAt(page, 3)));

    // The last row on the page, so the focus has no row to go on to.
    served.name = 'rows';
    await comeBack(page);
    await buttonOf(rowAt(page, 0x36), 'Answer').click();
    await rowAt(page, 0x36).getByLabel(/^Answer for Mara/).fill('It plays fine here.');
    await press(rowAt(page, 0x36), 'Dismiss the report');
    await leaves(0x36, page.getByRole('heading', { name: HEADING, exact: true }));

    const wantSaid = [
      'Sent your answer to Rob about Live at Fabrik Hamburg.',
      'Dismissed the report on My Boy Lollipop. Mara sees that.',
      'Dismissed the report on Live at Fabrik Hamburg. Mara sees that.'
    ];
    return {
      fixture: ready,
      property:
        Object.values(seen).every(Boolean) &&
        same(answers.sent, [{ report_id: '0190a00000007000800000000000000b', note: 'The names are <b>fixed</b> now.' }]) &&
        same(dismissals.sent, [
          { report_id: '0190a00000007000800000000000000c' },
          { report_id: '0190a000000070008000000000000036', note: 'It plays fine here.' }
        ]) &&
        same(
          said,
          wantSaid.map((line) => [line, line])
        ),
      detail: `${JSON.stringify(seen)}; answers ${JSON.stringify(answers.sent)}; dismissals ${JSON.stringify(dismissals.sent)}; said ${JSON.stringify(said)}`
    };
  });

  await guardedRow(kit, 'waiting/report-closed', async (context) => {
    const served = await serve(context, 'list');
    const answers = await takeWrites(context, served, 'answer_report');
    const page = await openUntracked(kit, context, DESKTOP);
    const row = rowAt(page, 0x0b);
    const seen: unknown[] = [];
    for (const decided of [
      { outcome: 'answered', by: 'Ana' },
      { outcome: 'dismissed', by: 'Ana' },
      { outcome: 'answered', by: 'Geoff' }
    ]) {
      served.settled.clear();
      await page.reload({ waitUntil: 'load' });
      await buttonOf(row, 'Answer').click();
      await row.getByLabel(/^Answer for Rob/).fill('The names are fixed now.');
      served.reads = [];
      served.settled.add(askId(0x0b));
      answers.refuse = { status: 409, code: 'conflict', decided };
      await press(row, 'Send the answer');
      await row.waitFor({ state: 'detached' });
      const next = await takesFocus(decideButton(rowAt(page, 2)));
      seen.push([await alertText(page), await politeAnnouncement(page), served.reads.length, (await namesOf(page)).length, next]);
    }
    // Somebody else settles the next row too, so the read that follows takes the row that just got the focus.
    served.settled.clear();
    answers.refuse = null;
    await page.reload({ waitUntil: 'load' });
    await buttonOf(row, 'Answer').click();
    await row.getByLabel(/^Answer for Rob/).fill('The names are fixed now.');
    served.settled.add(askId(2));
    await press(row, 'Send the answer');
    await rowAt(page, 2).waitFor({ state: 'detached' });
    const kept = await takesFocus(page.getByRole('heading', { name: HEADING, exact: true }));
    const want = ['Ana already answered this report.', 'Ana already dismissed this report.', 'You already answered this report.'];
    return {
      fixture: answers.sent.length === 4,
      property:
        kept &&
        same(
          seen,
          want.map((line) => [[line], line, 1, 4, true])
        ),
      detail: `alerts, spoken, reads, rows left, focus on the next Decide: ${JSON.stringify(seen)}; focus kept when the next row leaves too: ${kept}`
    };
  });

  for (const width of WIDTHS) {
    await guardedRow(kit, `waiting/fix-${width}`, async (context) => {
      const served = await serve(context, 'list');
      served.albums[REPORTED_ALBUM] = 'fix';
      const { page, ready } = await openPage(kit, context, { width, height: 900 });
      await page.emulateMedia({ colorScheme: 'light' });
      await openFix(page);
      const focus = await takesFocus(releaseField(page));
      const link = await fixDialog(page).getByRole('link', { name: /^Search MusicBrainz for it/ }).getAttribute('href');
      const buttons = await fixDialog(page).getByRole('button').allInnerTexts();
      // daisyUI keeps the scroll bar's room while a dialog is open.
      const fits = await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);
      await captureScene(page, SCENE_DIR, `fix-${width}`);
      await page.emulateMedia({ colorScheme: 'dark' });
      await captureScene(page, SCENE_DIR, `fix-night-${width}`);
      return {
        fixture: ready,
        property:
          focus &&
          link === 'https://musicbrainz.org/search?type=release&query=The%20Skatalites%20Live%20at%20Fabrik%20Hamburg' &&
          same(buttons, ['Cancel', 'Save']) &&
          fits,
        detail: `focus on the address ${focus}; search ${link}; buttons ${JSON.stringify(buttons)}; fits the width ${fits}`
      };
    });

    await guardedRow(kit, `waiting/fix-progress-${width}`, async (context) => {
      const served = await serve(context, 'list');
      served.albums[REPORTED_ALBUM] = 'fix-updating';
      const { page, ready } = await openPage(kit, context, { width, height: 1400 });
      await page.emulateMedia({ colorScheme: 'light' });
      const row = rowAt(page, REPORTED);
      const line = await appears(row.getByText('Updating the files, 7 of 31', { exact: true }));
      await buttonOf(row, 'Answer').click();
      const bar = row.getByRole('progressbar', { name: 'Updating the files, 7 of 31', exact: true });
      const filled = same([await bar.getAttribute('value'), await bar.getAttribute('max')], ['7', '31']);
      const wide = await page.evaluate(() => document.documentElement.scrollWidth);
      await captureScene(page, SCENE_DIR, `fix-progress-${width}`);
      await page.emulateMedia({ colorScheme: 'dark' });
      await captureScene(page, SCENE_DIR, `fix-progress-night-${width}`);
      return { fixture: ready, property: line && filled && wide === width, detail: `the line ${line}; the bar at 7 of 31 ${filled}; ${wide} px wide` };
    });
  }

  await guardedRow(kit, 'waiting/fix-prefill', async (context) => {
    const served = await serve(context, 'list');
    const fixes = await takeWrites(context, served, 'change_release');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const field = releaseField(page);
    const opener = buttonOf(rowAt(page, REPORTED), 'Fix this album');
    const starts: string[] = [];
    for (const name of ['fix', 'fix-hostile', 'fix-none']) {
      served.albums[REPORTED_ALBUM] = name;
      served.looks = [];
      await page.reload({ waitUntil: 'networkidle' });
      await openFix(page);
      starts.push(await field.inputValue());
    }
    const looked = same(served.looks, [REPORTED_ALBUM, OTHER_ALBUM]);

    const seen: Record<string, boolean> = {};
    await field.fill('typed');
    await press(fixDialog(page), 'Cancel');
    seen['Cancel goes back'] = await takesFocus(opener);
    await opener.click();
    seen['a new dialog starts over'] = (await field.inputValue()) === '';
    await page.keyboard.press('Escape');
    await fixDialog(page).waitFor({ state: 'detached' });
    seen['Escape goes back'] = await takesFocus(opener);
    await opener.click();
    await page.mouse.click(5, 5);
    await fixDialog(page).waitFor({ state: 'detached' });
    seen['a press outside goes back'] = await takesFocus(opener);
    await opener.click();
    await field.hover();
    await page.mouse.down();
    await page.mouse.move(5, 5);
    await page.mouse.up();
    seen['a press that began in the field stays'] = await fixDialog(page).isVisible();
    await press(fixDialog(page), 'Save');
    seen['a blank address says why'] = await appears(fixDialog(page).getByText('That isn’t a MusicBrainz release address.'));
    seen['and is not sent'] = fixes.sent.length === 0;

    const saving = held();
    fixes.hold = saving.until;
    const typed = 'https://musicbrainz.org/release/<b>&"';
    await field.fill(typed);
    await field.press('Enter');
    seen['a spinner while it saves'] = await appears(fixDialog(page).locator('.loading'));
    await pressBusy(buttonOf(fixDialog(page), 'Save'));
    await pressBusy(buttonOf(fixDialog(page), 'Cancel'));
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    await page.mouse.click(5, 5);
    // With the focus on the body, the dialog hears no key and the browser closes it, as Back does on a phone.
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    await page.waitForTimeout(200);
    seen['stays while it saves'] = await fixDialog(page).isVisible();
    served.albums[REPORTED_ALBUM] = 'fix-queued';
    saving.release();
    seen['says it saved'] = await reported(page, 'Saved. dubplate is updating the files of Live at Fabrik Hamburg.');
    seen['goes back'] = (await fixDialog(page).count()) === 0 && (await takesFocus(opener));
    return {
      fixture: ready && looked,
      property:
        same(starts, [RELEASE, '', '']) &&
        same(fixes.sent, [{ album_id: '0190a00000007000800000000000006f', release: typed, report_id: '0190a00000007000800000000000000b' }]) &&
        Object.values(seen).every(Boolean),
      detail: `starts from ${JSON.stringify(starts)}; one look at each album ${looked}; sent ${JSON.stringify(fixes.sent)}; ${JSON.stringify(seen)}`
    };
  });

  await guardedRow(kit, 'waiting/fix-progress', async (context) => {
    const served = await serve(context, 'list');
    served.albums[REPORTED_ALBUM] = 'fix';
    const fixes = await takeWrites(context, served, 'change_release');
    await context.clock.install({ time: NOW });
    const page = await openUntracked(kit, context, DESKTOP);
    const row = rowAt(page, REPORTED);
    const fix = buttonOf(row, 'Fix this album');
    const shows = (line: string): Promise<boolean> => appears(row.getByText(line, { exact: true }));
    await row.waitFor();
    await openFix(page);
    // From here only the row moves the page's clock.
    await page.clock.pauseAt(new Date(NOW.getTime() + 60_000));
    const seen: Record<string, boolean> = {};
    const looks: number[] = [];

    served.albums[REPORTED_ALBUM] = 'fix-queued';
    served.looks = [];
    await press(fixDialog(page), 'Save');
    seen['says it saved'] = await reported(page, 'Saved. dubplate is updating the files of Live at Fabrik Hamburg.');
    seen['no count yet'] = await shows('Updating the files');
    await page.waitForTimeout(100);
    looks.push(served.looks.length);
    served.albums[REPORTED_ALBUM] = 'fix-updating';
    await passThrees(page, 1);
    seen['the count'] = await shows('Updating the files, 7 of 31');
    looks.push(served.looks.length);
    seen['Fix this album is off'] = (await fix.getAttribute('aria-disabled')) === 'true';
    await pressBusy(fix);
    seen['and opens nothing'] = (await page.locator('dialog[open]').count()) === 0;
    const note = row.getByLabel('Answer for Rob');
    await note.fill('The names are fixed now.');

    await hide(page, true);
    await passThrees(page, 3);
    looks.push(served.looks.length);
    await hide(page, false);
    await passThrees(page, 2);
    looks.push(served.looks.length);

    served.reads = [];
    served.albums[REPORTED_ALBUM] = 'fix';
    await passThrees(page, 1);
    seen['the last line'] = await shows('The files now match London Calling, 1979, UK, CBS.');
    await page.clock.runFor(100);
    seen['and says it'] = (await politeAnnouncement(page)) === 'The files now match London Calling, 1979, UK, CBS.';
    seen['no bar'] = (await row.locator('progress').count()) === 0;
    seen['nothing says it still updates'] = (await alertText(page)).length === 0;
    seen['reads the list once'] = served.reads.length === 1;
    looks.push(served.looks.length);
    await passThrees(page, 3);
    looks.push(served.looks.length);
    seen['the list too'] = served.reads.length === 1;
    seen['Fix this album works again'] = (await fix.getAttribute('aria-disabled')) !== 'true';
    seen['the answer is still there'] = (await note.inputValue()) === 'The names are fixed now.' && (await buttonOf(row, 'Send the answer').isVisible());

    // The files end while the page is hidden, and the list it reads first has the album's new title.
    served.albums[REPORTED_ALBUM] = 'fix-queued';
    await fix.click();
    await press(fixDialog(page), 'Save');
    seen['says it saved again'] = await reported(page, 'Saved. dubplate is updating the files of Live at Fabrik Hamburg.');
    await page.waitForTimeout(100);
    served.albums[REPORTED_ALBUM] = 'fix';
    served.title = 'London Calling';
    await comeBack(page);
    seen['the new title'] = await appears(row.getByText('London Calling', { exact: true }).first());
    seen['a renamed album ends too'] = (await shows('The files now match London Calling, 1979, UK, CBS.')) && (await alertText(page)).length === 0;
    delete served.title;

    // A page opened meanwhile follows the files of both reports' albums, and reads one of them at a time.
    served.albums = { [REPORTED_ALBUM]: 'fix-updating', [OTHER_ALBUM]: 'fix-updating' };
    await page.reload({ waitUntil: 'load' });
    seen['a new page shows it'] = (await shows('Updating the files, 7 of 31')) && (await buttonOf(row, 'Answer').isVisible());
    await rowAt(page, 0x0c).locator('progress').waitFor();
    served.looks = [];
    await passThrees(page, 4);
    const both = [...served.looks].sort();
    return {
      fixture: fixes.sent.length === 2,
      property:
        Object.values(seen).every(Boolean) &&
        same(looks, [1, 2, 2, 4, 5, 5]) &&
        same(both, [REPORTED_ALBUM, REPORTED_ALBUM, OTHER_ALBUM, OTHER_ALBUM]),
      detail: `${JSON.stringify(seen)}; reads so far ${JSON.stringify(looks)}; four turns with two albums read ${JSON.stringify(both)}`
    };
  });

  await guardedRow(kit, 'waiting/fix-failed', async (context) => {
    const served = await serve(context, 'list');
    served.albums[REPORTED_ALBUM] = 'fix-updating';
    await context.clock.install({ time: NOW });
    const page = await openUntracked(kit, context, DESKTOP);
    const row = rowAt(page, REPORTED);
    await row.locator('progress').waitFor();
    await page.clock.pauseAt(new Date(NOW.getTime() + 60_000));
    const line = 'dubplate couldn’t update this album’s files, and the server’s log has the error. The files haven’t changed.';
    const shown = row.getByText(line, { exact: true });
    const seen: Record<string, boolean> = {};
    served.albums[REPORTED_ALBUM] = 'fix-failed';
    await passThrees(page, 1);
    seen['says so'] = await appears(shown);
    seen['in the error ink'] = await shown.evaluate((p) => p.classList.contains('text-ink-error'));
    await page.clock.runFor(100);
    seen['aloud'] = (await page.locator('#announce-assertive').textContent()) === line;
    const looks = served.looks.length;
    await passThrees(page, 3);
    seen['reads stop'] = served.looks.length === looks;
    await openFix(page);
    seen['Fix this album works again'] = (await releaseField(page).inputValue()) === RELEASE;

    await page.reload({ waitUntil: 'load' });
    seen['a new page says so'] = await appears(shown);
    seen['and offers the fix'] = (await buttonOf(row, 'Answer').isVisible()) && (await row.locator('progress').count()) === 0;
    return { fixture: served.looks.length > 0, property: Object.values(seen).every(Boolean), detail: JSON.stringify(seen) };
  });

  await guardedRow(kit, 'waiting/fix-refusals', async (context) => {
    const served = await serve(context, 'list');
    served.albums[REPORTED_ALBUM] = 'fix';
    const fixes = await takeWrites(context, served, 'change_release');
    const page = await openUntracked(kit, context, DESKTOP);
    const dialog = fixDialog(page);
    const field = releaseField(page);
    const save = buttonOf(dialog, 'Save');
    const typed = 'https://musicbrainz.org/release/0f0e0d0c-0b0a-4908-8706-050403020100';
    const wrong: string[] = [];
    const check = (what: string, held: boolean): void => {
      if (!held) wrong.push(what);
    };
    await openFix(page);
    await field.fill(typed);

    const onField: [refuse: NonNullable<Writes['refuse']>, line: string][] = [
      [
        { status: 400, code: 'invalid_request', detail: 'not_a_release_link' },
        'That isn’t a MusicBrainz release address. Copy it from the release’s page. It starts with https://musicbrainz.org/release/.'
      ],
      [{ status: 400, code: 'invalid_request', detail: 'no_such_release' }, 'MusicBrainz has no release at that address. Check that you copied all of it.'],
      [{ status: 409, code: 'conflict', detail: 'release_held' }, 'That release is already in this library.'],
      [
        { status: 400, code: 'invalid_request', detail: 'release_weak' },
        'That release doesn’t match your files closely enough to add them under it. Check that it’s the same edition, or ask an admin.'
      ],
      [
        { status: 400, code: 'invalid_request', tracks: { release: 14, upload: 12 } },
        'That release doesn’t match the album’s files. It has 14 tracks, and the album has 12.'
      ]
    ];
    for (const [refuse, line] of onField) {
      fixes.refuse = refuse;
      await save.click();
      check(`${line} shows`, await appears(dialog.getByText(line, { exact: true })));
      check(`${line} describes the field`, (await field.getAttribute('aria-invalid')) === 'true' && (await takesFocus(field)));
      check(`${line} is no alert`, (await dialog.locator('.alert').count()) === 0);
      check(`${line} keeps the address`, (await field.inputValue()) === typed);
    }
    await field.press('End');
    await field.press('Space');
    check('typing clears the error', (await field.getAttribute('aria-invalid')) === null);
    await field.fill(typed);

    const inDialog: [refuse: NonNullable<Writes['refuse']>, line: string][] = [
      [{ status: 409, code: 'conflict', detail: 'album_busy' }, 'dubplate is still updating this album’s files. Try again when it finishes.'],
      [{ status: 503, code: 'unavailable', detail: 'musicbrainz_unreachable' }, 'dubplate can’t reach MusicBrainz right now. Try again in a few minutes.'],
      [{ status: 403, code: 'reauthentication_required' }, 'This change needs a recent sign-in. Sign in again in this browser, then try it again.']
    ];
    for (const [refuse, line] of inDialog) {
      fixes.refuse = refuse;
      await save.click();
      check(`${line} is an alert`, await appears(dialog.getByRole('alert').getByText(line, { exact: true })));
      check(`${line} keeps the address`, (await field.inputValue()) === typed && (await field.getAttribute('aria-invalid')) === null);
      check(`${line} keeps Save`, await save.isVisible());
    }
    check('a sign-in link', (await dialog.getByRole('link', { name: /^Sign in again/ }).count()) === 1);
    fixes.refuse = { status: 400, code: 'invalid_request' };
    await press(dialog, 'Try again');
    const separate = dialog.getByText('This is a separate track, not an album, so its release can’t change.', { exact: true });
    check('a separate track is an alert', await appears(dialog.getByRole('alert').getByText('This is a separate track, not an album, so its release can’t change.', { exact: true })));
    check('its line has the focus', await takesFocus(separate));
    check('Save goes', (await save.count()) === 0 && (await buttonOf(dialog, 'Cancel').isVisible()));
    check('its address stays', (await field.inputValue()) === typed);
    await field.press('Enter');
    const tries = fixes.sent.length;
    await press(dialog, 'Cancel');

    served.reads = [];
    fixes.refuse = { status: 404, code: 'not_found', detail: 'album_gone' };
    await press(rowAt(page, REPORTED), 'Fix this album');
    await save.click();
    check('a gone album', await reported(page, 'That album isn’t in this library anymore. Search again.'));
    check('closes the dialog', (await dialog.count()) === 0);
    check('hands the focus on', await takesFocus(decideButton(rowAt(page, 2))));
    await page.waitForTimeout(200);
    check('and reads the list', served.reads.length === 1);

    // The list still has the report, whose row that read brings back with its panel closed.
    await openFix(page);
    served.settled.add(askId(REPORTED));
    served.reads = [];
    fixes.refuse = { status: 404, code: 'not_found' };
    await save.click();
    check('a closed report', await reported(page, 'This report is already closed.'));
    check('leaves with the dialog', (await dialog.count()) === 0 && (await rowAt(page, REPORTED).count()) === 0);
    check('focus goes on', await takesFocus(decideButton(rowAt(page, 2))));
    check('and reads the list again', served.reads.length === 1);
    return {
      fixture: tries === onField.length + inDialog.length + 1 && fixes.sent.length === tries + 2,
      property: wrong.length === 0,
      detail: `${fixes.sent.length} saves; wrong: ${JSON.stringify(wrong)}`
    };
  });

  await guardedRow(kit, 'waiting/retry', async (context) => {
    const served = await serve(context, 'stopped');
    const retries = await takeWrites(context, served, 'retry_stopped');
    await context.clock.install({ time: NOW });
    const page = await openUntracked(kit, context, DESKTOP);
    const row = rowAt(page, STOPPED);
    const retry = buttonOf(row, 'Try again');
    await row.waitFor();
    // From here only the row moves the page's clock.
    await page.clock.pauseAt(new Date(NOW.getTime() + 60_000));
    const seen: Record<string, boolean> = {};
    const reads: number[] = [];
    const pass = (times: number): Promise<void> => passThrees(page, times);
    /** Presses "Try again", and counts the reads from there. */
    const begin = async (): Promise<void> => {
      served.reads = [];
      await retry.click();
      await row.locator('.loading').waitFor();
      await page.waitForTimeout(100);
    };
    /** Notes how many reads the wait made, and that none follows it. */
    const ends = async (name: string, line: string): Promise<void> => {
      seen[name] = await reported(page, line);
      reads.push(served.reads.length);
      await pass(3);
      seen[`${name}: reads stop`] = served.reads.length === reads.at(-1);
    };

    const answering = held();
    retries.hold = answering.until;
    await begin();
    await pressBusy(buttonOf(row, 'Don’t add it'));
    await pressBusy(retry);
    seen['a second press does nothing'] = (await page.locator('dialog[open]').count()) === 0;
    answering.release();
    await page.waitForTimeout(100);
    await pass(1);
    seen['still waiting'] = (await alertText(page)).length === 0;
    served.stop = { stopped_at: '2026-12-22T20:01:05Z', cause: 'changed' };
    await pass(1);
    await ends('same file', 'It stopped again, on the same file.');
    seen['focus stays'] = await focused(retry);

    await begin();
    served.stop = { stopped_at: '2026-12-22T20:01:20Z', cause: 'held' };
    await pass(1);
    await ends('another cause', 'It stopped again.');

    await begin();
    await buttonOf(rowAt(page, 0x0b), 'Answer').click();
    await rowAt(page, 0x0b).getByLabel('Answer for Rob').fill('Which track?');
    served.settled.add(askId(0x0b));
    await pass(2);
    seen['focus outlives a row that a read takes'] = await focused(page.getByRole('heading', { name: HEADING, exact: true }));
    await hide(page, true);
    await pass(3);
    seen['no read while hidden'] = served.reads.length === 3;
    await hide(page, false);
    await pass(14);
    seen['nothing said before the minute is up'] = (await alertText(page)).length === 0;
    await pass(1);
    await ends('a minute', 'dubplate is still trying. Reload the page to see where it is.');

    // The try before this one stops the album after the page has given up on it.
    served.stop = { stopped_at: '2026-12-22T20:02:30Z', cause: 'held' };
    await begin();
    await pass(1);
    seen['an earlier try’s stop is not this one’s'] = (await alertText(page)).length === 0;
    served.settled.add(askId(STOPPED));
    await pass(1);
    await ends('admitted', 'Mile High isn’t stopped anymore. Other uploads have started again.');
    seen['focus goes on'] = await takesFocus(decideButton(rowAt(page, 1)));
    const tried = [...retries.sent];

    served.settled.clear();
    await comeBack(page);
    await row.waitFor();
    served.reads = [];
    served.settled.add(askId(STOPPED));
    retries.refuse = { status: 409, code: 'conflict', detail: 'not_waiting' };
    await retry.click();
    await row.waitFor({ state: 'detached' });
    await ends('settled first', 'Another admin already settled “Mile High”.');

    const body = { submission_id: '0190a000000070008000000000000015' };
    return {
      fixture: retries.sent.length === 5,
      property: Object.values(seen).every(Boolean) && same(tried, [body, body, body, body]) && same(reads, [3, 2, 18, 3, 2]),
      detail: `${JSON.stringify(seen)}; reads by wait ${JSON.stringify(reads)}; sent ${JSON.stringify(tried)}`
    };
  });

  await guardedRow(kit, 'waiting/drop-stopped', async (context) => {
    const served = await serve(context, 'stopped');
    const drops = await takeWrites(context, served, 'drop_stopped');
    const page = await openUntracked(kit, context, DESKTOP);
    const row = rowAt(page, STOPPED);
    const drop = buttonOf(row, 'Don’t add it');
    const dialog = page.getByRole('alertdialog');
    await drop.click();
    await dialog.waitFor();
    const asked = await dialog.locator('p').allTextContents();
    await press(dialog, 'Cancel');
    await dialog.waitFor({ state: 'hidden' });
    const kept = (await takesFocus(drop)) && drops.sent.length === 0;

    drops.refuse = { status: 403, code: 'reauthentication_required' };
    await drop.click();
    await press(dialog, 'Don’t add it');
    const told = await reported(page, 'This change needs a recent sign-in. Sign in again in this browser, then try it again.');
    const link = await row.getByRole('link', { name: /^Sign in again/ }).count();

    drops.refuse = null;
    const dropping = held();
    drops.hold = dropping.until;
    // The retry deletes the album, so it asks again, and its title tells it from the row's own "Try again".
    const titled = await appears(row.locator('.alert').getByText('Don’t add “Mile High”?', { exact: true }));
    await press(row.locator('.alert'), 'Try again');
    await dialog.waitFor();
    const askedAgain = titled && drops.sent.length === 1;
    await press(dialog, 'Don’t add it');
    const busy = (await appears(drop.locator('.loading'))) && (await focused(drop));
    await pressBusy(drop);
    const once = (await page.locator('dialog[open]').count()) === 0;
    dropping.release();
    await row.waitFor({ state: 'detached' });
    const gone = await reported(page, 'Mile High wasn’t added. Other uploads have started again.');
    const next = await takesFocus(decideButton(rowAt(page, 1)));
    const sent = [...drops.sent];

    served.settled.clear();
    await page.reload({ waitUntil: 'load' });
    await drop.click();
    drops.refuse = { status: 409, code: 'conflict', detail: 'not_waiting' };
    served.reads = [];
    served.settled.add(askId(STOPPED));
    await press(dialog, 'Don’t add it');
    await row.waitFor({ state: 'detached' });
    const settled = (await reported(page, 'Another admin already settled “Mile High”.')) && served.reads.length === 1;

    // Somebody else settles the album while the dialog is open, so Cancel has no button to go back to.
    served.settled.clear();
    await page.reload({ waitUntil: 'load' });
    await drop.click();
    await dialog.waitFor();
    served.settled.add(askId(STOPPED));
    await comeBack(page);
    await row.waitFor({ state: 'detached' });
    await press(dialog, 'Cancel');
    const landed = await takesFocus(page.getByRole('heading', { name: HEADING, exact: true }));
    const body = { submission_id: '0190a000000070008000000000000015' };
    return {
      fixture: drops.sent.length === 3,
      property:
        same(asked, [
          'Don’t add “Mile High”?',
          `dubplate takes its files back out of ${kit.siteName} and deletes them, and Rob would have to upload it again. Other uploads start again right away.`
        ]) &&
        kept &&
        askedAgain &&
        told &&
        link === 1 &&
        busy &&
        once &&
        gone &&
        next &&
        settled &&
        landed &&
        same(sent, [body, body]),
      detail: `asked ${JSON.stringify(asked)}; Cancel sends nothing and gives the focus back ${kept}; told to sign in ${told}, ${link} link; busy ${busy}, no second question ${once}; said so ${gone}; focus on the next Decide ${next}; settled first ${settled}; Cancel after the row left focuses the heading ${landed}; sent ${JSON.stringify(sent)}`
    };
  });

  await guardedRow(kit, 'waiting/member', async (context) => {
    const { page, ready } = await openAs(kit, context, 'member', `waiting?open=${askId(1)}`, TITLE, DESKTOP);
    const none = await appears(page.getByText(NONE, { exact: true }));
    const alerts = await alertText(page);
    const rows = await rowsOf(page);
    return { fixture: ready, property: none && alerts.length === 0 && rows.length === 0, detail: `says nothing is waiting ${none}; alerts ${JSON.stringify(alerts)}; rows ${rows.length}` };
  });

  await guardedRow(kit, 'waiting/real-server', async (context) => {
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const other = await kit.browser.newContext();
    try {
      const theirs = await kit.signIn(other, 'member');
      const found = await callOperation(theirs, kit.base, 'find_albums', { q: 'Album 05' });
      const album = (found.json.albums as { album_id: string; title: string }[]).find(({ title }) => title === 'Album 05');
      if (album === undefined) throw new Error('the test server has no Album 05');
      const sent = await callOperation(theirs, kit.base, 'report_problem', { album_id: album.album_id, kind: 'cover', note: 'The cover is of another album.' });
      await page.reload({ waitUntil: 'load' });
      const shown = await appears(page.locator('main .rows'));
      const [lines] = await rowsOf(page);
      const row = page.locator('main .rows > li');
      await buttonOf(row, 'Answer').click();
      await row.getByLabel(/^Answer for Fixture Member/).fill('The cover is right now. <b>Thanks</b>.');
      await press(row, 'Send the answer');
      const said = await reported(page, 'Sent your answer to Fixture Member about Album 05.');
      const gone = await appears(page.getByText(NONE, { exact: true }));
      const mine = await callOperation(theirs, kit.base, 'list_my_reports', {});
      const [{ outcome, answer }] = mine.json.reports as { outcome: string; answer: string }[];
      return {
        fixture: ready && sent.status === 200 && mine.status === 200,
        property:
          shown &&
          same(lines.slice(0, 2), ['Album 05', 'by Fixture Artist']) &&
          /^Fixture Member reported a wrong cover\. Sent [A-Z][a-z]+\u00a0\d{1,2}\.$/.test(lines[2]) &&
          lines[3] === '“The cover is of another album.”' &&
          said &&
          gone &&
          outcome === 'answered' &&
          answer === 'The cover is right now. <b>Thanks</b>.',
        detail: `report ${sent.status}; row ${JSON.stringify(lines)}; said so ${said}, gone ${gone}; the member's report ${outcome}, answer ${JSON.stringify(answer)}`
      };
    } finally {
      await other.close();
    }
  });
}
