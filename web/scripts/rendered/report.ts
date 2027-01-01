/**
 * The rows of "Report a problem". Every row but `report/real-server`
 * answers `get_me`, `find_albums`, `report_problem`, and
 * `list_my_reports` itself, from the files under `fixtures/`, which
 * `TestReportFixturesMatchTheServer` holds to the server's own types. The
 * scene rows write their screenshots under `rendered-captures/report/`,
 * the form's in both palettes.
 */
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Page } from 'playwright';
import {
  action,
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
  reported,
  same,
  type Answering,
  type Kit
} from './rows.ts';

const SCENE_DIR = 'rendered-captures/report';
const WIDTHS = [390, 1280];
const DESKTOP = { width: 1280, height: 900 };

/** The day the pages under test think it is, which the fixtures' dates sit before. */
const NOW = new Date('2026-12-22T20:00:00Z');

/** Longer than the page waits after the last key before it searches. */
const PAST_THE_DELAY_MS = 600;

const TITLE = 'Report a problem';
const FIND = 'Find an album by artist or title';
const COAST = 'Coast to Coast Motel';
const SENT = `Sent your report on ${COAST}.`;

/** `coast.json`'s first album, and its third track. */
const COAST_ID = '0190b0000000700080000000' + '00000001';
const NANCY_ID = '0190b0000000700080000000' + '00000102';

/** Each kind of problem as the page words it, with the value the server takes. */
const KINDS = [
  ['The names are wrong', 'names'],
  ['The audio is bad', 'audio'],
  ['The cover is wrong', 'cover'],
  ['Tracks are missing, or belong to another album', 'missing'],
  ['Something else', 'other']
];

/** A day in December, with the no-break space the page sets before the number. */
const december = (day: number): string => `December\u00a0${day}`;

const fixture = async (operation: string, name: string): Promise<unknown> =>
  JSON.parse(await readFile(fileURLToPath(new URL(`./fixtures/${operation}/${name}.json`, import.meta.url)), 'utf8'));

/** What the page asked for, and how its answers behave, which a row changes as it goes. */
interface Served {
  /** Each search's words, in the order they arrived. */
  searches: string[];
  /** What the search for the words waits on before it answers. */
  holds: Map<string, Promise<void>>;
  /** The words whose search is refused as busy. */
  busyFor: string;
  /** How many times the member's reports were read. */
  reads: number;
  /** The `list_my_reports` fixture the next read answers. */
  mine: string;
  /** Each report's body. */
  sent: unknown[];
  reports: Answering;
}

/** Stands the server in for `context`: a search for `zzz` finds nothing, one for `beat` one album, and any other two. */
async function serve(context: BrowserContext, mine: string): Promise<Served> {
  const served: Served = { searches: [], holds: new Map(), busyFor: '', reads: 0, mine, sent: [], reports: { refuse: null, hold: null } };
  await context.clock.setFixedTime(NOW);
  await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ display_name: 'Mara', admin: false })));
  await context.route('**/api/v1/find_albums', async (route) => {
    const { q } = route.request().postDataJSON() as { q: string };
    served.searches.push(q);
    await served.holds.get(q);
    if (q === served.busyFor) return route.fulfill(json({ error: { code: 'unavailable', detail: 'busy' } }, 503));
    await route.fulfill(json(await fixture('find_albums', { zzz: 'none', beat: 'older' }[q] ?? 'coast')));
  });
  await context.route('**/api/v1/list_my_reports', async (route) => {
    served.reads++;
    await route.fulfill(json(await fixture('list_my_reports', served.mine)));
  });
  await context.route('**/api/v1/report_problem', async (route) => {
    served.sent.push(route.request().postDataJSON());
    await served.reports.hold;
    if (served.reports.refuse === null) return route.fulfill(json(await fixture('report_problem', 'sent')));
    const { status, ...error } = served.reports.refuse;
    return route.fulfill(json({ error }, status));
  });
  await answerCovers(context);
  return served;
}

const openPage = (kit: Kit, context: BrowserContext, viewport: { width: number; height: number }) =>
  openAs(kit, context, 'member', 'report', TITLE, viewport);

const findField = (page: Page) => page.getByRole('searchbox', { name: FIND, exact: true });
const whichPart = (page: Page) => page.getByRole('region', { name: 'Which album?', exact: true });
const whatPart = (page: Page) => page.getByRole('region', { name: 'What’s wrong?', exact: true });
const minePart = (page: Page) => page.getByRole('region', { name: 'Your reports', exact: true });
const noteField = (page: Page) => page.locator('#report-note');

/** Each paragraph of each row in `part`. */
const linesOf = (part: ReturnType<typeof minePart>): Promise<string[][]> =>
  part.locator('.rows > li').evaluateAll((rows) => rows.map((row) => [...row.querySelectorAll('p')].map((p) => (p.textContent ?? '').trim())));

/** Whether the polite live region comes to say `text`. */
const announced = (page: Page, text: string): Promise<boolean> => appears(page.locator('#announce-polite').getByText(text, { exact: true }));

/** Finds the fixture's first album and opens its form. */
async function chooseCoast(page: Page): Promise<void> {
  await findField(page).fill('coast');
  await action(page, `Choose ${COAST}`).click();
  await whatPart(page).waitFor();
}

const pick = (page: Page, kind: string): Promise<void> => page.getByRole('radio', { name: kind, exact: true }).click();

/**
 * The rows of "Report a problem":
 *
 * - `report/find-*`, `form-*`, `mine-*`, `none-*`: the scenes, beside the
 *   mockup's `#report`, `#report?a=`, and `#report?s=none`.
 * - `report/find`: one letter sends nothing, typing on sends one search,
 *   and an answer held past the next one never replaces it.
 * - `report/send`: each kind for a whole album and for one track, as the
 *   request's literal body. Two presses send one request.
 * - `report/refusals`: each reason a report isn't taken, where it shows,
 *   with the note still typed. A search that fails keeps the last albums,
 *   and an album that left the library leaves them.
 * - `report/mine`: an open report, an answered one, and a dismissed one
 *   with and without the admin's note.
 * - `report/real-server`: nothing is intercepted. A member reports a
 *   seeded album in the page, and the admin dismisses it through the API.
 */
export async function reportRows(kit: Kit): Promise<void> {
  for (const width of WIDTHS) {
    const viewport = { width, height: 1400 };

    await guardedRow(kit, `report/find-${width}`, async (context) => {
      await serve(context, 'list');
      const { page, ready } = await openPage(kit, context, viewport);
      await page.emulateMedia({ colorScheme: 'light' });
      await findField(page).fill('coast');
      const rows = whichPart(page).locator('.rows > li');
      const found = await appears(rows.first());
      await captureScene(page, SCENE_DIR, `find-${width}`);
      return { fixture: ready, property: found && (await rows.count()) === 2, detail: `${await rows.count()} albums found` };
    });

    await guardedRow(kit, `report/form-${width}`, async (context) => {
      await serve(context, 'list');
      const { page, ready } = await openPage(kit, context, viewport);
      await chooseCoast(page);
      const onKind = await focused(page.getByRole('radio').first());
      for (const [scheme, name] of [['light', 'form'], ['dark', 'form-night']] as const) {
        await page.emulateMedia({ colorScheme: scheme });
        await captureScene(page, SCENE_DIR, `${name}-${width}`);
      }
      const maxLength = await noteField(page).getAttribute('maxlength');
      return { fixture: ready, property: onKind && maxLength === '1000', detail: `focus on the first kind ${onKind}; the note takes ${maxLength}` };
    });

    for (const [name, count] of [['mine', 3], ['none', 0]] as const) {
      await guardedRow(kit, `report/${name}-${width}`, async (context) => {
        await serve(context, name === 'mine' ? 'list' : 'none');
        const { page, ready } = await openPage(kit, context, viewport);
        await page.emulateMedia({ colorScheme: 'light' });
        const rows = await linesOf(minePart(page));
        const none = (await minePart(page).getByText('You haven’t reported anything.', { exact: true }).count()) === 1;
        await captureScene(page, SCENE_DIR, `${name}-${width}`);
        return { fixture: ready, property: rows.length === count && none === (count === 0), detail: `${rows.length} reports; says there are none ${none}` };
      });
    }
  }

  await guardedRow(kit, 'report/find', async (context) => {
    const served = await serve(context, 'none');
    const slow = held();
    served.holds.set('beat', slow.until);
    const { page, ready } = await openPage(kit, context, DESKTOP);
    await findField(page).fill('c');
    await page.waitForTimeout(PAST_THE_DELAY_MS);
    const afterOne = [...served.searches];

    await findField(page).fill('beat');
    await page.waitForRequest('**/api/v1/find_albums');
    await findField(page).fill('');
    await findField(page).pressSequentially('coast', { delay: 30 });
    const counted = await announced(page, '2 albums');
    const newer = await linesOf(whichPart(page));
    const olderLands = page.waitForResponse((response) => response.request().postData()?.includes('beat') ?? false);
    slow.release();
    await (await olderLands).finished();
    await page.waitForTimeout(PAST_THE_DELAY_MS);
    const kept = await linesOf(whichPart(page));

    await findField(page).fill('zzz');
    const none = await appears(whichPart(page).getByText('No albums match “zzz”.', { exact: true }));
    const saidNone = await announced(page, 'No albums match “zzz”.');
    const want = [
      [COAST, 'G. Love & Special Sauce, 1995'],
      ['Coasting <b>Home</b>', 'Various Artists']
    ];
    return {
      fixture: ready && same(served.searches, ['beat', 'coast', 'zzz']),
      property: same(afterOne, []) && counted && same(newer, want) && same(kept, want) && none && saidNone,
      detail: `after one letter ${JSON.stringify(afterOne)}; searches ${JSON.stringify(served.searches)}; announced the count ${counted}; rows ${JSON.stringify(newer)}, then ${JSON.stringify(kept)} once the older answer landed; none ${none}, announced ${saidNone}`
    };
  });

  await guardedRow(kit, 'report/send', async (context) => {
    const served = await serve(context, 'none');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const problems: string[] = [];
    const want: object[] = [];
    for (const [label, kind] of KINDS) {
      for (const track of [false, true]) {
        // A wrong cover belongs to the whole album, so its form asks for no track.
        if (kind === 'cover' && track) continue;
        await chooseCoast(page);
        if (kind === 'cover') await page.locator('#report-where').selectOption({ label: 'Track 3, Nancy' });
        await pick(page, label);
        const asks = (await page.locator('#report-where').count()) === 1;
        if (asks !== (kind !== 'cover')) problems.push(`${kind} asks where ${asks}`);
        if (track) await page.locator('#report-where').selectOption({ label: 'Track 3, Nancy' });
        // The whole album goes with a blank note, and a track with one that has space around it.
        await noteField(page).fill(track ? '  It says <b>Nanci</b>.  ' : '   ');
        await action(page, 'Send the report').click();
        if (!(await reported(page, SENT))) problems.push(`${kind} never said it was sent`);
        want.push({ album_id: COAST_ID, ...(track && { track_id: NANCY_ID }), kind, ...(track && { note: 'It says <b>Nanci</b>.' }) });
      }
    }
    const sorted = (bodies: unknown[]): unknown[] => bodies.map((body) => Object.entries(body as object).sort(([a], [b]) => a.localeCompare(b)));
    if (!same(sorted(served.sent), sorted(want))) problems.push(`bodies ${JSON.stringify(served.sent)}`);

    served.sent.length = 0;
    const slow = held();
    served.reports.hold = slow.until;
    await chooseCoast(page);
    await pick(page, 'Something else');
    const reads = served.reads;
    served.mine = 'list';
    const button = page.getByRole('button', { name: 'Send the report', exact: true });
    await button.focus();
    await button.press('Enter');
    const spinner = await appears(button.locator('.loading'));
    await button.press('Enter');
    const stays = await focused(button);
    await page.waitForTimeout(PAST_THE_DELAY_MS);
    const requests = served.sent.length;
    slow.release();
    if (!(await announced(page, SENT))) problems.push('the sent report was never announced');
    const listed = await appears(minePart(page).getByText(COAST, { exact: true }));
    if (!spinner || !stays) problems.push(`busy: spinner ${spinner}, focus stays ${stays}`);
    if (requests !== 1 || served.sent.length !== 1) problems.push(`two presses sent ${served.sent.length}`);
    if (!listed || served.reads !== reads + 1) problems.push(`the list was read ${served.reads - reads} times, shows the report ${listed}`);
    const cleared = [await findField(page).inputValue(), await whichPart(page).locator('.rows').count()];
    if (!same(cleared, ['', 0])) problems.push(`left behind ${JSON.stringify(cleared)}`);
    await chooseCoast(page);
    const blank = [await page.getByRole('radio', { checked: true }).count(), await noteField(page).inputValue()];
    if (!same(blank, [0, ''])) problems.push(`the next form opens with ${JSON.stringify(blank)}`);
    return { fixture: ready, property: problems.length === 0, detail: problems.length === 0 ? `${want.length} literal bodies; two presses, one request` : problems.join('; ') };
  });

  await guardedRow(kit, 'report/refusals', async (context) => {
    const served = await serve(context, 'none');
    // A tab the run's console sweep does not track, since Chromium logs every request that fails.
    await kit.signIn(context, 'member');
    const page = await context.newPage();
    await page.setViewportSize(DESKTOP);
    await page.goto(new URL('report', kit.base).href, { waitUntil: 'load' });
    await chooseCoast(page);
    const problems: string[] = [];
    const note = 'Track 3 is cut short.';
    await noteField(page).fill(note);
    const kindError = page.locator('#report-kind-error');
    const kindSays = (text: string): Promise<boolean> => appears(kindError.filter({ hasText: text }));
    const send = action(page, 'Send the report');
    const stillTyped = async (when: string): Promise<void> => {
      if ((await noteField(page).inputValue()) !== note) problems.push(`${when} lost the note`);
    };

    await send.click();
    if (!(await kindSays('Choose what’s wrong.'))) problems.push('no kind: the question says nothing');
    // A report that went out took the form with it, so nothing below could be read.
    if (served.sent.length > 0) return { fixture: true, property: false, detail: `no kind sent ${JSON.stringify(served.sent)}` };
    if (!(await focused(page.getByRole('radio').first()))) problems.push('no kind: focus is elsewhere');
    await stillTyped('no kind');
    await pick(page, 'The audio is bad');
    if ((await kindError.count()) !== 0) problems.push('no kind: the error outlives the answer');

    const already = 'You already reported this problem on this album. The answer appears under Your reports.';
    served.reports.refuse = { status: 409, code: 'conflict', detail: 'already_reported' };
    await send.click();
    if (!(await kindSays(already))) problems.push('already_reported: not on the question');
    if ((await alertText(page)).length !== 0) problems.push(`already_reported: also alerts ${JSON.stringify(await alertText(page))}`);
    if (!(await focused(page.getByRole('radio', { name: 'The audio is bad', exact: true })))) problems.push('already_reported: focus left the kind that was sent');
    await stillTyped('already_reported');

    for (const [status, code, name, line] of [
      [404, 'not_found', 'album_gone', 'That album isn’t in this library anymore. Search again.'],
      [503, 'unavailable', 'busy', 'That didn’t go through. Try again.']
    ] as const) {
      served.reports.refuse = { status, code, detail: name };
      await send.click();
      const alert = page.locator('main form .alert.alert-warning').filter({ hasText: line });
      if (!(await appears(alert))) problems.push(`${name}: alerts ${JSON.stringify(await alertText(page))}`);
      if ((await kindError.count()) !== 0) problems.push(`${name}: the last error stays`);
      if (!(await page.getByRole('radio', { name: 'The audio is bad', exact: true }).isChecked())) problems.push(`${name} lost the kind`);
      await stillTyped(name);
    }

    served.reports.refuse = null;
    await send.click();
    if (!(await reported(page, SENT))) problems.push('a report after the refusals never went through');
    if (!(await focused(page.getByRole('heading', { name: 'Which album?', exact: true })))) problems.push('a sent report: focus is elsewhere');

    const titles = async (): Promise<string[]> => (await linesOf(whichPart(page))).map(([title]) => title);
    await chooseCoast(page);
    await action(page, 'Cancel').click();
    if (!(await focused(action(page, `Choose ${COAST}`)))) problems.push('Cancel: focus is elsewhere');
    served.busyFor = 'coast mo';
    await findField(page).fill('coast mo');
    const searchBusy = whichPart(page).locator('.alert.alert-warning').filter({ hasText: 'That didn’t go through. Try again.' });
    if (!(await appears(searchBusy))) problems.push('a failed search says nothing');
    if (!same(await titles(), [COAST, 'Coasting <b>Home</b>'])) problems.push(`a failed search leaves ${JSON.stringify(await titles())}`);

    served.busyFor = '';
    const slow = held();
    served.holds.set('beat', slow.until);
    await findField(page).fill('beat');
    await page.waitForRequest('**/api/v1/find_albums');
    await action(page, `Choose ${COAST}`).focus();
    slow.release();
    if (!(await appears(action(page, 'Choose Special Beat Service')))) problems.push('the search after a failed one never answered');
    if (!(await focused(findField(page)))) problems.push('an answer that took the focused button left focus nowhere');

    await chooseCoast(page);
    await pick(page, 'The audio is bad');
    served.reports.refuse = { status: 404, code: 'not_found', detail: 'album_gone' };
    await action(page, 'Send the report').click();
    await page.locator('main form .alert').waitFor();
    await action(page, 'Choose another').click();
    if (!(await focused(findField(page)))) problems.push('back from a gone album: focus is elsewhere');
    if (!same(await titles(), ['Coasting <b>Home</b>'])) problems.push(`back from a gone album: finds ${JSON.stringify(await titles())}`);

    served.reports.refuse = null;
    served.busyFor = 'coast mo';
    await findField(page).fill('coast mo');
    if (!(await appears(searchBusy))) problems.push('a second failed search says nothing');
    await action(page, 'Choose Coasting <b>Home</b>').click();
    await pick(page, 'The audio is bad');
    await action(page, 'Send the report').click();
    if (!(await reported(page, 'Sent your report on Coasting <b>Home</b>.'))) problems.push('a report after a failed search never went through');
    if ((await searchBusy.count()) !== 0) problems.push('a sent report: the search’s old failure stays beside it');
    return { fixture: served.sent.length === 6, property: problems.length === 0, detail: problems.length === 0 ? 'four reasons, each in its place, the note kept; a failed search keeps its albums' : problems.join('; ') };
  });

  await guardedRow(kit, 'report/mine', async (context) => {
    await serve(context, 'each');
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const rows = await linesOf(minePart(page));
    return {
      fixture: ready,
      property: same(rows, [
        [COAST, `G. Love & Special Sauce, wrong names on track 3, sent ${december(22)}`, 'Waiting for an admin.', 'You: “The title is missing its second half.”'],
        [
          'Special Beat Service',
          `The Beat, wrong names, sent ${december(8)}`,
          `Ana answered it on ${december(10)}.`,
          'Ana: “Fixed. It now matches the 1982 UK release, so the track titles are right.”'
        ],
        [
          'Speak & Spell',
          `Depeche Mode, wrong cover, sent ${december(3)}`,
          `Ana dismissed it on ${december(5)}.`,
          'Ana: “That’s how the original sleeve looks. I checked it against my copy.”'
        ],
        [
          'Heart of the Congos',
          `The Congos, bad audio on track 4, sent ${december(1)}`,
          `Ana dismissed it on ${december(2)}.`,
          'You: “It <i>clicks</i> near the end.”'
        ]
      ]),
      detail: `rows ${JSON.stringify(rows)}`
    };
  });

  await guardedRow(kit, 'report/real-server', async (context) => {
    const typed = 'The cover is of <b>another</b> album.';
    const { page, ready } = await openPage(kit, context, DESKTOP);
    await findField(page).fill('Album 05');
    await action(page, 'Choose Album 05').click();
    await pick(page, 'The cover is wrong');
    await noteField(page).fill(typed);
    await action(page, 'Send the report').click();
    const said = await reported(page, 'Sent your report on Album 05.');
    const shown = await appears(minePart(page).getByText('Waiting for an admin.', { exact: true }));
    const [open] = await linesOf(minePart(page));

    const other = await kit.browser.newContext();
    try {
      const theirs = await kit.signIn(other, 'admin');
      const waiting = await callOperation(theirs, kit.base, 'list_waiting', {});
      const waits = waiting.json.reports as { report_id: string; note: string }[];
      const report = waits.find((r) => r.note === typed);
      if (report === undefined) return { fixture: true, property: false, detail: `the admin has ${JSON.stringify(waits)}` };
      const dismissed = await callOperation(theirs, kit.base, 'dismiss_report', { report_id: report.report_id });
      await page.reload({ waitUntil: 'load' });
      await minePart(page).locator('.rows > li').first().waitFor();
      const [closed] = await linesOf(minePart(page));
      const facts = /^Fixture Artist, wrong cover, sent [A-Z][a-z]+\u00a0\d{1,2}$/;
      const note = 'You: “The cover is of <b>another</b> album.”';
      return {
        fixture: ready && waiting.status === 200 && dismissed.status === 200,
        property:
          said &&
          shown &&
          open[0] === 'Album 05' &&
          facts.test(open[1]) &&
          same(open.slice(2), ['Waiting for an admin.', note]) &&
          closed[2].startsWith(`${kit.adminName} dismissed it on `) &&
          closed[3] === note,
        detail: `said so ${said}; the report ${JSON.stringify(open)}; dismissed ${dismissed.status}, then ${JSON.stringify(closed)}`
      };
    } finally {
      await other.close();
    }
  });
}
