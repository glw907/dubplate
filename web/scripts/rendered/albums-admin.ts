/**
 * The rows of an admin's view of "Your albums": the mockup's two admin
 * scenes, and how the tabs, the search, and a note on another member's
 * album behave. Each loads the page's document from the real server and,
 * unless it says otherwise, answers `list_my_albums`, `set_album_note`,
 * and `get_me` itself, searching and paging as the server does. The scene
 * rows write a screenshot each under `rendered-captures/albums-admin/`,
 * named for the mockup's captures.
 *
 * One sign-in serves every admin row, since the full run's sign-ins near
 * the fixture's limit.
 */
import type { BrowserContext, Page } from 'playwright';
import { API_REFUSALS, GENERIC_FAILURE, RETRY_CONTROL } from '../../src/lib/copy/deck.ts';
import { CULTURE_NOTE, DESKTOP, fieldOf, linesOf, NOW, openForm, rowOf, WIDTHS, wire, type WireAlbum } from './albums.ts';
import {
  action,
  alertText,
  answerCovers,
  answerWrite,
  appears,
  captureScene,
  coverHash,
  focused,
  guardedRow,
  json,
  politeAnnouncement,
  press,
  reported,
  same,
  showsHeading,
  type Answering,
  type Kit,
  type RowResult
} from './rows.ts';

const SCENE_DIR = 'rendered-captures/albums-admin';

/** `album` as another member's, whom an admin's list names. */
const addedBy = (adder: string, album: WireAlbum): WireAlbum => ({ ...album, yours: false, adder_display_name: adder });
/** `album` as the reader's, as an admin's list of every album names it. */
const mine = (album: WireAlbum): WireAlbum => ({ ...album, adder_display_name: 'Geoff' });

const PERRY_NOTE = 'Black Ark at its peak. The whole thing sounds like it was recorded underwater, on purpose.';

/** The mockup's list of every album, in the order it draws them. */
const everyAlbum = (): WireAlbum[] => [
  addedBy('Ana', wire('perry', 'Lee “Scratch” Perry', 'Super Ape', 'vinyl', '2026-11-30T20:00:00Z', PERRY_NOTE, coverHash('c'))),
  addedBy('Rob', wire('murvin', 'Junior Murvin', 'Police and Thieves', 'cd', '2026-11-28T20:00:00Z')),
  mine(wire('culture', 'Culture', 'Two Sevens Clash', 'vinyl', '2026-12-14T21:00:00Z', CULTURE_NOTE)),
  mine(wire('romeo', 'Max Romeo', 'War Ina Babylon', 'folder_admit', '2026-11-02T20:00:00Z')),
  mine(wire('skatalites', 'The Skatalites', 'Ska Authentic', 'cd', '2026-12-14T20:00:00Z', '', coverHash('a')))
];

/** `n` numbered albums Ana added, the highest first. */
const numbered = (n: number): WireAlbum[] =>
  Array.from({ length: n }, (_, i) => addedBy('Ana', wire(`n${n - i}`, 'Artist', `Number ${n - i}`, 'cd', '2026-12-01T20:00:00Z')));

interface ListRequest {
  all?: boolean;
  search?: string;
  offset?: number;
}

interface Served extends Answering {
  /** Every `list_my_albums` body the page sent, in order. */
  reads: ListRequest[];
  writes: { album_id: string; note: string }[];
}

interface Serving {
  admin?: boolean;
  /** The count the server answers for a list with no search, when it is not the list's length. */
  total?: number;
}

/** Answers the page's operations and pictures in `context` over `list`, as the server does. */
async function serve(context: BrowserContext, list: WireAlbum[], { admin = true, total }: Serving = {}): Promise<Served> {
  const served: Served = { reads: [], writes: [], refuse: null, hold: null };
  await context.clock.setFixedTime(NOW);
  await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ display_name: 'Geoff', admin })));
  await context.route('**/api/v1/list_my_albums', (route) => {
    const body = route.request().postDataJSON() as ListRequest;
    served.reads.push(body);
    const { all = false, search = '', offset = 0 } = body;
    const found = all
      ? list.filter((a) => `${a.artist} ${a.title}`.toLowerCase().includes(search.toLowerCase()))
      : list.filter((a) => a.yours).map((a) => ({ ...a, adder_display_name: null }));
    return route.fulfill(json({ albums: found.slice(offset, offset + 50), total: all && search === '' ? (total ?? found.length) : found.length }));
  });
  await answerWrite<Served['writes'][number]>(
    context,
    'set_album_note',
    served,
    (body) => void served.writes.push(body),
    (body) => {
      const album = list.find((a) => a.album_id === body.album_id);
      if (album !== undefined) album.note = body.note.trim();
    }
  );
  await answerCovers(context);
  return served;
}

const tab = (page: Page, name: string) => page.getByRole('tab', { name, exact: true });
const finder = (page: Page) => page.getByRole('searchbox', { name: 'Find an album by artist or title', exact: true });
const countLine = (page: Page, text: string) => page.locator('#album-count').getByText(text, { exact: true });
const searches = (served: Served) => served.reads.filter((r) => r.all === true).map((r) => r.search);

/** Opens "All albums" and waits for its list to show `count`. */
async function openAll(page: Page, count: string): Promise<boolean> {
  await tab(page, 'All albums').click();
  return appears(countLine(page, count));
}

/** A scene over {@link everyAlbum}, once "All albums" is open. */
interface Scene {
  name: string;
  arrange(page: Page): Promise<{ ok: boolean; detail: string }>;
}

const SCENES: Scene[] = [
  {
    name: 'albums-admin',
    async arrange(page) {
      const lines = await linesOf(page);
      const shown = await page.getByText('Showing 5 of 1,214', { exact: true }).count();
      const more = await action(page, 'Show more').count();
      const height = await page.locator('main .input').evaluate((el) => el.getBoundingClientRect().height);
      return {
        ok:
          same(lines, [
            ['Lee “Scratch” Perry', 'Super Ape', 'Added November\u00a030, from Ana’s vinyl', PERRY_NOTE],
            ['Junior Murvin', 'Police and Thieves', 'Added November\u00a028, from Rob’s CD'],
            ['Culture', 'Two Sevens Clash', 'Added by you December\u00a014, from your vinyl', CULTURE_NOTE],
            ['Max Romeo', 'War Ina Babylon', 'Added by you November\u00a02'],
            ['The Skatalites', 'Ska Authentic', 'Added by you December\u00a014, from your CD']
          ]) &&
          shown === 1 &&
          more === 1 &&
          height >= 44,
        detail: `rows ${JSON.stringify(lines)}; shown line ${shown}; Show more ${more}; the search field is ${height}px high`
      };
    }
  },
  {
    name: 'albums-admin-edit',
    async arrange(page) {
      await finder(page).fill('super ape');
      const found = await appears(countLine(page, '1 album'));
      const form = await openForm(page, 'Super Ape', 'Edit note');
      const value = await fieldOf(form.row).inputValue();
      await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      return {
        ok:
          found &&
          form.expanded === 'true' &&
          form.hint === 'Ana added this album. Music apps show the note followed by “From Ana’s vinyl.”' &&
          same(form.buttons, ['Save', 'Cancel', 'Remove note']) &&
          value === PERRY_NOTE,
        detail: `one album found ${found}; expanded ${form.expanded}; hint ${JSON.stringify(form.hint)}; buttons ${JSON.stringify(form.buttons)}; field ${JSON.stringify(value)}`
      };
    }
  }
];

/**
 * The admin's rows. Each scene row holds the mockup's words and shape at
 * one width; the rest hold the view's rules:
 *
 * - `albums-admin/member`: a member who is no admin gets no tabs, no
 *   search field, and a page that never asks for `all`.
 * - `albums-admin/more`: "Show more" asks for the search on screen from
 *   offset 50, adds the rows, and puts focus on the first of them.
 * - `albums-admin/search`: typing sends one search once it pauses, Enter
 *   sends one at once, and the count or the no-match line is announced.
 * - `albums-admin/search-overtaken`: an answer that lands after a newer
 *   search's changes nothing, and neither does a late "Show more".
 * - `albums-admin/tabs`: the arrow keys move between the tabs and ask for
 *   nothing, Enter opens one, and each opened list is read once.
 * - `albums-admin/note-in-both-lists`: a note saved under "All albums"
 *   shows under "Added by you", and one on another member's album sends.
 * - `albums-admin/draft`: text not yet saved outlives a search and a move
 *   to the other tab that take its row away.
 * - `albums-admin/lost-write`: a save refused after its row has gone says
 *   so above the list, and Try again sends it.
 * - `albums-admin/read-refused`: a list that cannot be read says why, and
 *   Try again reads it and puts focus in the search field.
 * - `albums-admin/session-ended`: the same after the session ended, with a
 *   sign-in beside Try again.
 * - `albums-admin/narrow`: at 320px nothing scrolls sideways or is under
 *   44px, a long name included.
 * - `albums-admin/real-server`: the real operation answers every album and
 *   a title's search.
 */
export async function albumsAdminRows(kit: Kit): Promise<void> {
  let session: Awaited<ReturnType<BrowserContext['cookies']>> | undefined;

  /** Signs `context` in as the admin, through the one sign-in every row shares, and opens the page. */
  async function openPage(context: BrowserContext, viewport = DESKTOP): Promise<{ page: Page; ready: boolean }> {
    if (session === undefined) {
      await kit.signIn(context, 'admin');
      session = await context.cookies();
    } else {
      await context.addCookies(session);
    }
    const { page } = await kit.visit(context, 'albums');
    await page.setViewportSize(viewport);
    const ready = (await showsHeading(page, 'Your albums')) && (await appears(tab(page, 'All albums')));
    return { page, ready };
  }

  for (const scene of SCENES) {
    for (const width of WIDTHS) {
      const name = `${scene.name}-${width}`;
      await guardedRow(kit, `albums-admin/${name}`, async (context) => {
        await serve(context, everyAlbum(), { total: 1214 });
        const { page, ready } = await openPage(context, { width, height: 1400 });
        await page.emulateMedia({ colorScheme: 'light' });
        const listed = await openAll(page, '1,214 albums');
        const { ok, detail } = await scene.arrange(page);
        await captureScene(page, SCENE_DIR, name);
        return { fixture: ready && listed, property: ok, detail };
      });
    }
  }

  await guardedRow(kit, 'albums-admin/member', async (context) => {
    const served = await serve(context, everyAlbum(), { admin: false });
    await kit.signIn(context, 'member');
    const { page } = await kit.visit(context, 'albums');
    const ready = await appears(countLine(page, '3 albums'));
    const got = {
      tablists: await page.getByRole('tablist').count(),
      panels: await page.getByRole('tabpanel').count(),
      searches: await page.getByRole('searchbox').count(),
      meta: (await linesOf(page))[0][2]
    };
    return {
      fixture: ready,
      property: same(got, { tablists: 0, panels: 0, searches: 0, meta: 'Added December\u00a014, from your vinyl' }) && same(served.reads, [{ offset: 0 }]),
      detail: `page ${JSON.stringify(got)}; reads ${JSON.stringify(served.reads)}`
    };
  });

  /** A row over `list` with "All albums" open at the desktop width. */
  const row = (id: string, list: WireAlbum[], count: string, body: (page: Page, served: Served, context: BrowserContext) => Promise<Omit<RowResult, 'id' | 'fixture'>>) =>
    guardedRow(kit, id, async (context) => {
      const served = await serve(context, list);
      const { page, ready } = await openPage(context);
      const listed = await openAll(page, count);
      return { fixture: ready && listed, ...(await body(page, served, context)) };
    });

  await row('albums-admin/more', numbered(120), '120 albums', async (page, served) => {
    const rows = page.locator('main ul.list > li');
    const first = await rows.count();
    await action(page, 'Show more').click();
    await appears(rows.nth(99));
    const second = { rows: await rows.count(), focused: await focused(rowOf(page, 'Number 70')), shown: await page.getByText('Showing 100 of 120', { exact: true }).count() };
    await finder(page).fill('Number 1');
    // 1, 10 to 19, and 100 to 120.
    await appears(countLine(page, '32 albums'));
    const reads = served.reads.filter((r) => r.all === true);
    await finder(page).fill('Number');
    await appears(countLine(page, '120 albums'));
    await action(page, 'Show more').click();
    await appears(rows.nth(99));
    return {
      property:
        first === 50 &&
        same(second, { rows: 100, focused: true, shown: 1 }) &&
        same(reads.slice(0, 2), [{ all: true, search: '', offset: 0 }, { all: true, search: '', offset: 50 }]) &&
        same(served.reads.at(-1), { all: true, search: 'Number', offset: 50 }),
      detail: `first page ${first} rows; then ${JSON.stringify(second)}; reads ${JSON.stringify(served.reads)}`
    };
  });

  await row('albums-admin/search', everyAlbum(), '5 albums', async (page, served) => {
    const field = finder(page);
    await field.pressSequentially('murvin', { delay: 20 });
    const found = await appears(countLine(page, '1 album'));
    const said = await politeAnnouncement(page);
    const typed = searches(served);
    // Enter does not wait for typing to pause, and its search is the only one sent.
    await field.fill('  zzz ');
    await field.press('Enter');
    const none = await appears(page.getByText('No albums match “zzz”.', { exact: true }).first());
    await page.waitForFunction(() => document.getElementById('announce-polite')?.textContent?.includes('zzz'));
    const saidNone = await politeAnnouncement(page);
    await page.waitForTimeout(500);
    const entered = searches(served);
    const uploads = await page.locator('main a').count();
    await field.fill('');
    const back = await appears(countLine(page, '5 albums'));
    return {
      property:
        found &&
        said === '1 album' &&
        same(typed, ['', 'murvin']) &&
        none &&
        saidNone === 'No albums match “zzz”.' &&
        same(entered, ['', 'murvin', 'zzz']) &&
        uploads === 0 &&
        back &&
        (await focused(field)),
      detail: `found ${found}, announced ${JSON.stringify(said)}; searches after typing ${JSON.stringify(typed)}, after Enter ${JSON.stringify(entered)}; no match shown ${none}, announced ${JSON.stringify(saidNone)}, links beside it ${uploads}; every album back ${back}`
    };
  });

  await row('albums-admin/search-overtaken', numbered(60), '60 albums', async (page, _served, context) => {
    const releases: (() => void)[] = [];
    const landed: Promise<unknown>[] = [];
    /** Holds the next read until its release is called. */
    const holdNext = () => {
      const held = new Promise<void>((resolve) => releases.push(resolve));
      return context.route('**/api/v1/list_my_albums', async (route) => {
        await held;
        return route.fallback();
      }, { times: 1 });
    };
    const answer = async (n: number) => {
      landed.push(page.waitForResponse((r) => r.url().endsWith('/api/v1/list_my_albums')));
      releases[n]();
      await landed.at(-1);
      await page.waitForTimeout(100);
    };
    await holdNext();
    const more = page.waitForRequest((r) => r.url().endsWith('/api/v1/list_my_albums'));
    await action(page, 'Show more').click();
    await more;
    await finder(page).fill('Number 60');
    const one = await appears(countLine(page, '1 album'));
    await answer(0);
    const afterMore = (await linesOf(page)).length;
    await holdNext();
    const slow = page.waitForRequest((r) => r.url().endsWith('/api/v1/list_my_albums'));
    await finder(page).fill('Number 5');
    await slow;
    await finder(page).fill('Number 42');
    await appears(rowOf(page, 'Number 42'));
    await answer(1);
    const titles = (await linesOf(page)).map((lines) => lines[1]);
    return {
      property: one && afterMore === 1 && same(titles, ['Number 42']),
      detail: `one album found ${one}, rows once the late page landed ${afterMore}; rows once the late search landed ${JSON.stringify(titles)}`
    };
  });

  await guardedRow(kit, 'albums-admin/tabs', async (context) => {
    const served = await serve(context, everyAlbum());
    const { page, ready } = await openPage(context);
    const state = async () => ({
      selected: await page.getByRole('tab').evaluateAll((all) => all.map((el) => `${el.getAttribute('aria-selected')} ${(el as HTMLElement).tabIndex}`)),
      panel: await page.getByRole('tabpanel').evaluate((el) => document.getElementById(el.getAttribute('aria-labelledby') ?? '')?.textContent?.trim()),
      controls: await page.getByRole('tab', { selected: true }).evaluate((el) => document.getElementById(el.getAttribute('aria-controls') ?? '')?.getAttribute('role')),
      rows: await page.locator('main ul.list > li').count()
    });
    const first = await state();
    const name = await page.getByRole('tablist', { name: 'Albums to show', exact: true }).count();
    await tab(page, 'Added by you').focus();
    const walked: boolean[] = [];
    for (const [key, at] of [['ArrowRight', 'All albums'], ['ArrowRight', 'Added by you'], ['ArrowLeft', 'All albums'], ['Home', 'Added by you'], ['End', 'All albums']]) {
      await page.keyboard.press(key);
      walked.push(await focused(tab(page, at)));
    }
    const asked = served.reads.length;
    await page.keyboard.press('Enter');
    await appears(countLine(page, '5 albums'));
    const second = await state();
    const bars = await page.getByRole('tab').evaluateAll((all) =>
      all.map((el) => {
        const bar = getComputedStyle(el, '::after');
        return bar.content === 'none' ? 'none' : bar.borderBlockEndWidth;
      })
    );
    await tab(page, 'Added by you').click();
    await appears(countLine(page, '3 albums'));
    await openAll(page, '5 albums');
    return {
      fixture: ready,
      property:
        same(first, { selected: ['true 0', 'false -1'], panel: 'Added by you', controls: 'tabpanel', rows: 3 }) &&
        name === 1 &&
        walked.every(Boolean) &&
        asked === 1 &&
        same(second, { selected: ['false -1', 'true 0'], panel: 'All albums', controls: 'tabpanel', rows: 5 }) &&
        same(bars, ['none', '4px']) &&
        same(served.reads, [{ offset: 0 }, { all: true, search: '', offset: 0 }]),
      detail: `first ${JSON.stringify(first)}; tablist named ${name}; focus walked ${JSON.stringify(walked)}, reads by then ${asked}; second ${JSON.stringify(second)}; bars ${JSON.stringify(bars)}; reads ${JSON.stringify(served.reads)}`
    };
  });

  await row('albums-admin/note-in-both-lists', everyAlbum(), '5 albums', async (page, served) => {
    const theirs = (await openForm(page, 'Police and Thieves', 'Add note')).row;
    await fieldOf(theirs).fill('Rob’s own copy.');
    await press(theirs, 'Save');
    const saved = await reported(page, 'Saved the note on Police and Thieves.');
    const back = await focused(action(page, 'Edit note Police and Thieves'));
    const ours = await openForm(page, 'Ska Authentic', 'Add note');
    await fieldOf(ours.row).fill('Bought at the show.');
    await press(ours.row, 'Save');
    await reported(page, 'Saved the note on Ska Authentic.');
    await tab(page, 'Added by you').click();
    await appears(countLine(page, '3 albums'));
    const got = { alerts: await alertText(page), lines: (await linesOf(page)).at(-1) };
    return {
      property:
        saved &&
        back &&
        ours.hint === 'Music apps show your note with the album, followed by “From Geoff’s CD.”' &&
        same(served.writes, [{ album_id: 'murvin', note: 'Rob’s own copy.' }, { album_id: 'skatalites', note: 'Bought at the show.' }]) &&
        same(got, { alerts: [], lines: ['The Skatalites', 'Ska Authentic', 'Added December\u00a014, from your CD', 'Bought at the show.'] }),
      detail: `another's saved ${saved}, focus back ${back}; hint on the admin's own ${JSON.stringify(ours.hint)}; writes ${JSON.stringify(served.writes)}; the other tab ${JSON.stringify(got)}`
    };
  });

  await row('albums-admin/draft', everyAlbum(), '5 albums', async (page, served) => {
    await fieldOf((await openForm(page, 'Police and Thieves', 'Add note')).row).fill('Half a thought');
    await finder(page).fill('ape');
    await appears(countLine(page, '1 album'));
    await finder(page).fill('');
    await appears(countLine(page, '5 albums'));
    const afterSearch = await fieldOf((await openForm(page, 'Police and Thieves', 'Add note')).row).inputValue();
    await tab(page, 'Added by you').click();
    await appears(countLine(page, '3 albums'));
    await openAll(page, '5 albums');
    const { row: form } = await openForm(page, 'Police and Thieves', 'Add note');
    const afterTab = await fieldOf(form).inputValue();
    await press(form, 'Cancel');
    const dropped = await fieldOf((await openForm(page, 'Police and Thieves', 'Add note')).row).inputValue();
    return {
      property: afterSearch === 'Half a thought' && afterTab === 'Half a thought' && dropped === '' && served.writes.length === 0,
      detail: `after a search ${JSON.stringify(afterSearch)}; after the other tab ${JSON.stringify(afterTab)}; after Cancel ${JSON.stringify(dropped)}; writes ${served.writes.length}`
    };
  });

  /**
   * As `row`, in a page the run's console sweep does not track, since
   * Chromium logs the refusals these rows make as console errors.
   */
  const refusedRow = (id: string, body: (page: Page, served: Served, context: BrowserContext) => Promise<Omit<RowResult, 'id' | 'fixture'>>) =>
    guardedRow(kit, id, async (context) => {
      const served = await serve(context, everyAlbum());
      await context.addCookies(session ?? []);
      const page = await context.newPage();
      await page.goto(new URL('albums', kit.base).href);
      return { fixture: await appears(tab(page, 'All albums')), ...(await body(page, served, context)) };
    });

  await refusedRow('albums-admin/lost-write', async (page, served) => {
    await openAll(page, '5 albums');
    const { row: form } = await openForm(page, 'Police and Thieves', 'Add note');
    await fieldOf(form).fill('Kept text');
    let release: () => void = () => undefined;
    served.hold = new Promise<void>((resolve) => {
      release = resolve;
    });
    served.refuse = { status: 401, code: 'unauthenticated' };
    await press(form, 'Save');
    await finder(page).fill('ape');
    await appears(countLine(page, '1 album'));
    const before = await alertText(page);
    release();
    const alert = page.locator('#album-note-failed').filter({ hasText: API_REFUSALS.unauthenticated });
    const said = await appears(alert);
    served.refuse = null;
    await press(alert, RETRY_CONTROL);
    const saved = await reported(page, 'Saved the note on Police and Thieves.');
    const alerts = (await alertText(page)).length;
    return {
      property: same(before, []) && said && saved && alerts === 1 && same(served.writes.map((w) => w.note), ['Kept text', 'Kept text']),
      detail: `alerts before the answer ${JSON.stringify(before)}; the refusal shown ${said}; saved on Try again ${saved}, alerts then ${alerts}; writes ${JSON.stringify(served.writes)}`
    };
  });

  for (const { id, answer, line, signIn } of [
    { id: 'albums-admin/read-refused', answer: json({}), line: GENERIC_FAILURE, signIn: 0 },
    { id: 'albums-admin/session-ended', answer: json({ error: { code: 'unauthenticated' } }, 401), line: API_REFUSALS.unauthenticated, signIn: 1 }
  ]) {
    await refusedRow(id, async (page, served, context) => {
      await context.route('**/api/v1/list_my_albums', (route) => route.fulfill(answer), { times: 1 });
      await tab(page, 'All albums').click();
      const said = await appears(page.locator('main .alert').filter({ hasText: line }));
      const got = { links: await page.locator('main a[target="_blank"]').count(), rows: await page.locator('main ul.list > li').count(), field: await finder(page).count() };
      await action(page, RETRY_CONTROL).click();
      const listed = await appears(countLine(page, '5 albums'));
      const after = { alerts: await alertText(page), focused: await focused(finder(page)) };
      return {
        property: said && same(got, { links: signIn, rows: 0, field: 1 }) && listed && same(after, { alerts: [], focused: true }) && served.reads.length === 2,
        detail: `line shown ${said} with ${JSON.stringify(got)}; listed on Try again ${listed}, then ${JSON.stringify(after)}`
      };
    });
  }

  await row(
    'albums-admin/narrow',
    [addedBy('Bartholomew'.repeat(5), wire('long', 'Artist', 'Long', 'vinyl', '2025-12-01T20:00:00Z', 'A note.')), ...everyAlbum()],
    '6 albums',
    async (page) => {
      await page.setViewportSize({ width: 320, height: 900 });
      await openForm(page, 'Long', 'Edit note');
      const width = await page.evaluate(() => document.documentElement.scrollWidth);
      const past = await page.locator('main ul.list > li').first().evaluate((li) => {
        const edge = li.getBoundingClientRect().right;
        const range = document.createRange();
        return [...li.querySelectorAll('p')].filter((p) => {
          range.selectNodeContents(p);
          return range.getBoundingClientRect().right > edge;
        }).length;
      });
      const small = await page.locator('main :is(button, textarea, .input)').evaluateAll((all) =>
        all.map((el) => [el.textContent?.trim(), Math.round(el.getBoundingClientRect().width), Math.round(el.getBoundingClientRect().height)]).filter(([, w, h]) => Number(w) < 44 || Number(h) < 44)
      );
      const lines = await page.getByRole('tab').evaluateAll((all) => all.map((el) => el.getClientRects().length));
      return {
        property: width === 320 && past === 0 && small.length === 0 && same(lines, [1, 1]),
        detail: `page width ${width}; lines past the row's edge ${past}; controls under 44px ${JSON.stringify(small)}`
      };
    }
  );

  await guardedRow(kit, 'albums-admin/real-server', async (context) => {
    const { page, ready } = await openPage(context);
    const all = await openAll(page, '52 albums');
    const newest = (await linesOf(page))[0];
    await finder(page).fill('lantern');
    const found = await appears(countLine(page, '1 album'));
    const titles = (await linesOf(page)).map((lines) => lines[1]);
    await finder(page).fill('no such album');
    const none = await appears(page.locator('main').getByText('No albums match “no such album”.', { exact: true }));
    return {
      fixture: ready,
      property: all && newest[1] === 'Album 52' && newest[2].startsWith('Added by you ') && newest[2].endsWith(', from your vinyl') && found && same(titles, ['Lantern Rock']) && none,
      detail: `every album ${all}, the newest ${JSON.stringify(newest)}; a title's search ${found} ${JSON.stringify(titles)}; no match said ${none}`
    };
  });
}
