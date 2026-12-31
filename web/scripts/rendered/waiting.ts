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
import type { BrowserContext, Locator, Page } from 'playwright';
import {
  alertText,
  answerCovers,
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
  WRITE_TIMEOUT_MS,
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

const fixture = (name: string): Promise<string> =>
  readFile(fileURLToPath(new URL(`./fixtures/list_waiting/${name}.json`, import.meta.url)), 'utf8');

/** What a row's intercepts answer and saw. */
interface Served {
  /** Each `list_waiting` body the page sent, in order. */
  reads: unknown[];
  /** The fixture the next read answers. */
  name: string;
  /** The display name `get_me` answers. */
  viewer: string;
  /** Answers the next reads with this instead: a dropped connection, or an ended session. */
  fail: 'offline' | 'signed-out' | null;
  /** The settled ask's album, in place of the fixture's. */
  album?: string;
  /** Holds back `get_me` until it resolves. */
  meWaits?: Promise<void>;
  /** How many things `get_me` says wait on the viewer, one fewer after each decision. Left out, it says nothing of them. */
  waiting?: number;
  /** The asks a decision took, which no later read lists. */
  decided: Set<string>;
}

/** Answers the page's reads in `context` with the fixture `name`, to an admin called `viewer`. */
async function serve(context: BrowserContext, name: string, viewer = 'Geoff'): Promise<Served> {
  const served: Served = { reads: [], name, viewer, fail: null, decided: new Set() };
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
    const { settled, ...answer } = JSON.parse(await fixture(served.name)) as { asks: { submission_id: string }[]; settled?: { album: string } };
    const rest = { ...answer, asks: answer.asks.filter((ask) => !served.decided.has(ask.submission_id)) };
    // The server says how an ask ended only to a request that names one.
    if (settled === undefined || sent.submission_id === undefined) return route.fulfill(json(rest));
    return route.fulfill(json({ ...rest, settled: { ...settled, album: served.album ?? settled.album } }));
  });
  await answerCovers(context);
  return served;
}

/** What the `decide_ask` intercept saw, and what it answers next. */
interface Decisions {
  /** Each body the page sent, in order. */
  sent: unknown[];
  /** The error the next decisions get, or null to take them. */
  refuse: { status: number; error: Record<string, unknown> } | null;
}

/** Answers `decide_ask` in `context` as the server would, and drops each ask it takes from what `served` lists. */
async function takeDecisions(context: BrowserContext, served: Served): Promise<Decisions> {
  const decisions: Decisions = { sent: [], refuse: null };
  await context.route('**/api/v1/decide_ask', (route) => {
    const body = route.request().postDataJSON() as { submission_id: string };
    decisions.sent.push(body);
    if (decisions.refuse !== null) return route.fulfill(json({ error: { message: '', ...decisions.refuse.error } }, decisions.refuse.status));
    served.decided.add(body.submission_id);
    if (served.waiting !== undefined) served.waiting--;
    return route.fulfill(json({}));
  });
  return decisions;
}

const rowAt = (page: Page, n: number): Locator => page.locator(`#waiting-${askId(n)}`);

const decideButton = (row: Locator): Locator => row.getByRole('button', { name: 'Decide', exact: true });

/** Opens `row`'s form and picks `choice` there. */
async function choose(row: Locator, choice: string): Promise<void> {
  await decideButton(row).click();
  await row.getByRole('radio', { name: choice, exact: true }).click();
}

/** Whether `locator`'s element comes to hold the focus. */
const takesFocus = (locator: Locator): Promise<boolean> =>
  locator
    .and(locator.page().locator(':focus'))
    .waitFor({ timeout: WRITE_TIMEOUT_MS })
    .then(() => true)
    .catch(() => false);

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
 * - `waiting/decide-{390,1280}`, `waiting/dropped-{390,1280}`: the mockup's
 *   scenes of an open form, which an email's link opens, and of an ask
 *   back from a release that failed. `decide` also takes a screenshot
 *   of the names and of the note.
 * - `waiting/decide-each`: what each choice sends and says, and where the
 *   focus goes as each row leaves.
 * - `waiting/note-required`: a blank note is refused before it is sent.
 * - `waiting/reject`: the question first, then a sign-in too old for it.
 * - `waiting/decided-first`: another admin's decision, and an upload that
 *   its member canceled, each while the form was open.
 * - `waiting/count-follows`: the header's count after a decision.
 * - `waiting/dropped`: whose release failed, the names an earlier
 *   decision left, and a release with the wrong number of tracks.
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
    const decisions = await takeDecisions(context, served);
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const heading = page.getByRole('heading', { name: HEADING, exact: true });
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
    await leaves(0x2c, heading);

    const left = await namesOf(page);
    const wantSaid = [
      'Checking the release you chose for Dub to Africa. Rob sees that on Add music.',
      'Sent your note to Rob about Dub to Africa.',
      'An upload with no name wasn’t added. Tomas sees your note on Add music.',
      'Heart of the Congos is being added. Tomas sees that on Add music.'
    ];
    return {
      fixture: ready && served.decided.size === 4,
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

  await guardedRow(kit, 'waiting/note-required', async (context) => {
    const served = await serve(context, 'list');
    const decisions = await takeDecisions(context, served);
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
    const decisions = await takeDecisions(context, served);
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

    decisions.refuse = { status: 403, error: { code: 'reauthentication_required' } };
    await send.click();
    await press(dialog, 'Don’t add it');
    const told = await reported(page, 'This change needs a recent sign-in. Sign in again in this browser, then try it again.');
    const link = await row.getByRole('link', { name: /^Sign in again/ }).count();
    const typed = await note.inputValue();

    decisions.refuse = null;
    await press(row, 'Try again');
    await row.waitFor({ state: 'detached' });
    const next = await takesFocus(decideButton(rowAt(page, 2)));
    const body = { submission_id: '0190a000000070008000000000000001', move: 'reject', note: 'We have this one.' };
    return {
      fixture: served.decided.size === 1,
      property:
        same(asked, ['Don’t add “Black Ark Dubplates, Vol. 2”?', 'dubplate deletes the uploaded files, and Ana sees your note.']) &&
        kept &&
        told &&
        link === 1 &&
        typed === 'We have this one.' &&
        same(decisions.sent, [body, body]) &&
        next,
      detail: `asked ${JSON.stringify(asked)}; Cancel sends nothing and gives the focus back ${kept}; told to sign in ${told}, ${link} link, note still ${JSON.stringify(typed)}; sent ${JSON.stringify(decisions.sent)}; focus on the next Decide ${next}`
    };
  });

  await guardedRow(kit, 'waiting/decided-first', async (context) => {
    const served = await serve(context, 'list');
    const decisions = await takeDecisions(context, served);
    const page = await openUntracked(kit, context, DESKTOP);
    const seen: unknown[] = [];
    const cases = [
      { facts: { decided: { by: 'Ana', outcome: 'release' } }, then: 'settled-release' },
      { facts: { closed: { outcome: 'cancelled', who: 'Ana' } }, then: 'settled-cancelled' }
    ];
    for (const { facts, then } of cases) {
      served.name = 'list';
      await page.reload({ waitUntil: 'load' });
      const row = rowAt(page, 1);
      await choose(row, 'Ask Ana to change it');
      await row.getByLabel(/^Note for Ana/).fill('Track 3 is cut off.');
      served.reads = [];
      served.name = then;
      decisions.refuse = { status: 409, error: { code: 'conflict', detail: 'not_waiting', ...facts } };
      await press(row, 'Ask Ana to change it');
      await row.waitFor({ state: 'detached' });
      await page.locator('main .alert').waitFor();
      seen.push([[...served.reads], await alertText(page), await politeAnnouncement(page), await namesOf(page), await takesFocus(decideButton(rowAt(page, 2)))]);
    }
    const released = 'Ana already chose a release for “Black Ark Dubplates, Vol. 2”.';
    const canceled = 'Ana canceled “Black Ark Dubplates, Vol. 2”, so there’s nothing left to decide.';
    const read = [{ submission_id: '0190a000000070008000000000000001' }];
    return {
      fixture: decisions.sent.length === 2,
      property: same(seen, [
        [read, [released], released, ['Dub to Africa'], true],
        [read, [canceled], canceled, ['Dub to Africa'], true]
      ]),
      detail: `read, alerts, spoken, rows, focus on the next Decide: ${JSON.stringify(seen)}`
    };
  });

  await guardedRow(kit, 'waiting/count-follows', async (context) => {
    const served = await serve(context, 'list');
    served.waiting = 3;
    await takeDecisions(context, served);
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
    const decisions = await takeDecisions(context, served);
    const page = await openUntracked(kit, context, DESKTOP);
    await page.locator('main .rows').waitFor();
    const lines = (await rowsOf(page)).map((row) => row[3]);

    const mine = rowAt(page, 1);
    await choose(mine, 'It’s a published album');
    await mine.getByLabel('MusicBrainz release', { exact: true }).fill('c0ffee00-0000-4000-8000-00000000000a');
    decisions.refuse = { status: 400, error: { code: 'invalid_request', tracks: { release: 14, upload: 12 } } };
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
