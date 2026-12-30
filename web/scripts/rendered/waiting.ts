/**
 * The rows of "Waiting on you": the library mockup's scenes, the order of
 * the list, what an email's link lands on, and how the page reads again.
 * Each signs in through a freshly minted link and loads the page's
 * document from the real server. Unless a row says otherwise it answers
 * `list_waiting`, `get_me`, and the stored pictures itself, from
 * `fixtures/list_waiting/`, which `TestQueueFixturesMatchTheServer` holds
 * to the server's answer, with the clock set to the mockup's week. The
 * scene rows write a screenshot each under `rendered-captures/waiting/`.
 */
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Page } from 'playwright';
import {
  alertText,
  answerCovers,
  appears,
  callOperation,
  captureScene,
  focused,
  guardedRow,
  json,
  openAs,
  politeAnnouncement,
  reported,
  same,
  type Kit
} from './rows.ts';

const SCENE_DIR = 'rendered-captures/waiting';
const TITLE = 'Waiting on you';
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

const fixture = (name: string): Promise<string> =>
  readFile(fileURLToPath(new URL(`./fixtures/list_waiting/${name}.json`, import.meta.url)), 'utf8');

/** What a row's intercepts answer and saw. */
interface Served {
  /** Each `list_waiting` body the page sent, in order. */
  reads: unknown[];
  /** The fixture the next read answers. */
  name: string;
  /** Answers the next reads with this instead: a dropped connection, or an ended session. */
  fail: 'offline' | 'signed-out' | null;
}

/** Answers the page's reads in `context` with the fixture `name`, to an admin called `viewer`. */
async function serve(context: BrowserContext, name: string, viewer = 'Geoff'): Promise<Served> {
  const served: Served = { reads: [], name, fail: null };
  await context.clock.setFixedTime(NOW);
  await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ display_name: viewer, admin: true })));
  await context.route('**/api/v1/list_waiting', async (route) => {
    served.reads.push(route.request().postDataJSON());
    if (served.fail === 'offline') return route.abort();
    if (served.fail === 'signed-out') return route.fulfill(json({ error: { code: 'unauthenticated', message: '' } }, 401));
    return route.fulfill({ status: 200, contentType: 'application/json', body: await fixture(served.name) });
  });
  await answerCovers(context);
  return served;
}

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
 * - `waiting/words`: each line a row can say that no scene shows.
 * - `waiting/open-item`: an email's link sends its id and lands on its row.
 * - `waiting/open-settled`: a link to an ask that no longer waits says how
 *   it ended, by each outcome.
 * - `waiting/open-bad-id`: a link whose id is no id sends none.
 * - `waiting/reads-again`: the page reads again when it is shown again,
 *   and a read that fails leaves the last list up and says so.
 * - `waiting/member`: a member with a good link, all from the real server.
 * - `waiting/real-server`: nothing is intercepted. The member reports a
 *   seeded album and the admin sees the report, which the row dismisses.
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
        const none = (await page.getByText(NONE, { exact: true }).count()) === 1;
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
      const said = await reported(page, 'We couldn’t reach the server. Check your connection and try again.');
      await captureScene(page, SCENE_DIR, `offline-${width}`);
      served.fail = null;
      await page.getByRole('button', { name: 'Try again', exact: true }).click();
      const back = await appears(page.locator('main .rows'));
      return { fixture: served.reads.length === 2, property: said && back, detail: `said ${said}; the list after "Try again" ${back}` };
    });
  }

  await guardedRow(kit, 'waiting/order', async (context) => {
    await serve(context, 'order');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const rows = await rowsOf(page);
    const section = page.getByRole('region', { name: 'For you to decide', exact: true });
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
    const served = await serve(context, 'rows', 'Ana');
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
    const causes: string[] = [];
    for (const cause of ['held', 'other']) {
      served.name = cause;
      await page.reload({ waitUntil: 'load' });
      await page.locator('main .rows').waitFor();
      causes.push((await rowsOf(page))[0].at(-1) ?? '');
    }
    return {
      fixture: ready,
      property:
        same(rows, wantRows) &&
        same(causes, [
          `${kit.siteName} already has Mile High or one of its tracks, so dubplate stopped adding the album. No other uploads can be added until you settle this one.`,
          'dubplate couldn’t finish adding Mile High, and the server’s log has the error. No other uploads can be added until you settle this one.'
        ]),
      detail: `rows ${JSON.stringify(rows)}; causes ${JSON.stringify(causes)}`
    };
  });

  await guardedRow(kit, 'waiting/open-item', async (context) => {
    const served = await serve(context, 'list');
    // Short enough that the row, the last one, starts below the screen's end.
    const { page, ready } = await openPage(kit, context, { width: 390, height: 500 }, `waiting?open=${askId(3)}`);
    // Again, so that the page opens at that height.
    await page.reload({ waitUntil: 'load' });
    await page.locator('main .rows').waitFor();
    const row = page.locator('main .rows > li').filter({ hasText: 'Heart of the Congos' });
    const lands = await focused(row);
    const { top, bottom } = await row.evaluate((el) => el.getBoundingClientRect().toJSON() as DOMRect);
    const seen = top < 500 && bottom > 0;
    const tabindex = await row.getAttribute('tabindex');
    const others = await page.locator('main .rows > li[tabindex]').count();
    const alerts = await alertText(page);
    return {
      fixture: ready && same(await namesOf(page), LIST),
      property: lands && seen && tabindex === '-1' && others === 1 && alerts.length === 0 && same(served.reads, [{ submission_id: askId(3) }, { submission_id: askId(3) }]),
      detail: `focused ${lands}, from ${top} to ${bottom} px, tabindex ${tabindex} on ${others} row; alerts ${JSON.stringify(alerts)}; sent ${JSON.stringify(served.reads)}`
    };
  });

  await guardedRow(kit, 'waiting/open-settled', async (context) => {
    const served = await serve(context, 'settled-release');
    let viewer = '';
    await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ display_name: viewer, admin: true })));
    const said: { alerts: string[]; spoken: string; names: string[] }[] = [];
    let page: Page | undefined;
    let ready = true;
    for (const [name, as] of SETTLED) {
      served.name = name;
      viewer = as;
      if (page === undefined) ({ page, ready } = await openPage(kit, context, DESKTOP, `waiting?open=${askId(1)}`));
      else await page.reload({ waitUntil: 'load' });
      await page.locator('main .alert').waitFor();
      await page.locator('#name-menu').filter({ hasText: as }).waitFor();
      said.push({ alerts: await alertText(page), spoken: await politeAnnouncement(page), names: await namesOf(page) });
    }
    return {
      fixture: ready && said.every(({ names }) => same(names, ['Dub to Africa'])) && served.reads.every((read) => same(read, { submission_id: askId(1) })),
      property: same(
        said.map(({ alerts, spoken }) => [alerts, spoken]),
        SETTLED.map(([, , line]) => [[line], line])
      ),
      detail: JSON.stringify(said)
    };
  });

  await guardedRow(kit, 'waiting/open-bad-id', async (context) => {
    // The answer to an id sent: it names an ask that no longer waits, so a page that sent the value would show an alert.
    const served = await serve(context, 'settled-back');
    const { page, ready } = await openPage(kit, context, DESKTOP, 'waiting?open=../upload');
    served.name = 'list';
    const bare = served.reads.slice();
    await comeBack(page);
    const listed = await appears(page.getByText(LIST[0], { exact: true }));
    const alerts = await alertText(page);
    return {
      fixture: ready && listed,
      property: same(bare, [{}]) && same(served.reads, [{}, {}]) && alerts.length === 0,
      detail: `sent ${JSON.stringify(served.reads)}; alerts ${JSON.stringify(alerts)}`
    };
  });

  await guardedRow(kit, 'waiting/reads-again', async (context) => {
    const served = await serve(context, 'list');
    const STALE = 'We couldn’t check for changes, so this list may be out of date. Check your connection and reload the page.';
    const page = await openUntracked(kit, context, DESKTOP);
    await page.goto(new URL(`waiting?open=${askId(3)}`, kit.base).href, { waitUntil: 'load' });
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
    const heading = await focused(page.getByRole('heading', { name: 'For you to decide', exact: true }));
    const reads = served.reads.length - before;

    served.fail = 'signed-out';
    await comeBack(page);
    const out = await appears(page.locator('main').getByRole('link', { name: 'Go to the sign-in page', exact: true }));
    return {
      fixture: landed,
      property: told && kept && same(names, ['Mile High', 'Live at Fabrik Hamburg', 'Dub to Africa']) && cleared && heading && reads === 2 && out,
      detail: `failed read told ${told}, list and focus kept ${kept}; then ${JSON.stringify(names)}, alert gone ${cleared}, focus on the heading ${heading}, ${reads} reads; a sign-in offered once the session ends ${out}`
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
      const [row] = await rowsOf(page);
      const dismissed = await callOperation(page, kit.base, 'dismiss_report', { report_id: sent.json.report_id });
      await page.reload({ waitUntil: 'load' });
      const gone = await appears(page.getByText(NONE, { exact: true }));
      return {
        fixture: ready && sent.status === 200 && dismissed.status === 200,
        property:
          shown &&
          same(row.slice(0, 2), ['Album 05', 'by Fixture Artist']) &&
          /^Fixture Member reported a wrong cover\. Sent [A-Z][a-z]+\u00a0\d{1,2}\.$/.test(row[2]) &&
          row[3] === '“The cover is of another album.”' &&
          gone,
        detail: `report ${sent.status}, dismissal ${dismissed.status}; row ${JSON.stringify(row)}; gone after ${gone}`
      };
    } finally {
      await other.close();
    }
  });
}
