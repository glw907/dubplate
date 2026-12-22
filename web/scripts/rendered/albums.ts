/**
 * The rows of "Your albums": the member mockup's scenes, and how the
 * note's form behaves. Each signs in through a freshly minted link and
 * loads the page's document from the real server. Unless a row says
 * otherwise it answers `list_my_albums`, `set_album_note`, and `get_me`
 * itself, holding the mockup's four albums and applying each note as the
 * server would, with the clock set to the mockup's week. The header reads
 * the same `get_me`. `albums/albums-empty-*` and `albums/real-server`
 * answer nothing themselves. The scene rows write a screenshot each under
 * `rendered-captures/albums/`, named for the mockup's captures.
 */
import { mkdir, readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Locator, Page } from 'playwright';
import { API_REFUSALS } from '../../src/lib/copy/deck.ts';
import { appears, guardedRow, showsHeading, type Kit, type RowResult } from './rows.ts';

const SCENE_DIR = 'rendered-captures/albums';

/** The mockup's two scene widths. */
const WIDTHS = [390, 1280];
const DESKTOP = { width: 1280, height: 900 };
const NOW = new Date('2026-12-20T20:00:00Z');

/** The covers the mockup's scenes show, by the hash the fixture gives each. */
const COVERS: Record<string, string> = {
  ['a'.repeat(64)]: 'the-skatalites-live-at-fabrik-hamburg.webp',
  ['b'.repeat(64)]: 'millie-small-arrives-at-schiphol.webp'
};
const COVERS_DIR = new URL('../../../docs/research/2026-12-09-uploader-mockup/img/covers/', import.meta.url);

/** One album as `list_my_albums` answers it (`ops.NotedAlbum`). */
interface WireAlbum {
  album_id: string;
  title: string;
  artist: string;
  cover_hash: string | null;
  added_at: string;
  source: string;
  note: string;
  yours: boolean;
  adder_display_name: string | null;
}

function wire(id: string, artist: string, title: string, source: string, added: string, note = '', cover: string | null = null): WireAlbum {
  return { album_id: id, title, artist, cover_hash: cover, added_at: added, source, note, yours: true, adder_display_name: null };
}

const CULTURE_NOTE = 'Ripped from Dad’s copy, the 1977 Joe Gibbs pressing. Start with “See Them a Come” and play it loud.';
const PABLO_NOTE =
  'The best headphone album ever made. I bought the reissue from the label’s own store, and the mastering is a real step up from the old CD. Put it on after dark with the lights low.';
const LONGER =
  ' I first heard it on a pirate station out of Peckham in 1989, taped it off the radio, and wore the tape out within a year. When the reissue came out I bought it twice, once for me and once for my brother, who had borrowed my tape and never given it back. It still sounds like nothing else, and I have never found a pressing that beats the one my uncle brought back from Kingston.';

/** The mockup's four albums, the newest first. */
const albums = (): WireAlbum[] => [
  wire('culture', 'Culture', 'Two Sevens Clash', 'vinyl', '2026-12-14T21:00:00Z', CULTURE_NOTE),
  wire('skatalites', 'The Skatalites', 'Ska Authentic', 'cd', '2026-12-14T20:00:00Z', '', 'a'.repeat(64)),
  wire('pablo', 'Augustus Pablo', 'King Tubbys Meets Rockers Uptown', 'bought', '2026-12-12T20:00:00Z', PABLO_NOTE),
  wire('millie', 'Millie Small', 'My Boy Lollipop', 'gift', '2026-12-10T20:00:00Z', '', 'b'.repeat(64))
];

interface Served {
  /** Every `set_album_note` body the page sent, in order. */
  writes: { album_id: string; note: string }[];
  /** What `set_album_note` answers next in place of saving, or null to save. */
  refuse: { status: number; code: string; detail?: string } | null;
}

/** Answers the page's operations and pictures in `context` over `list`. */
async function serve(context: BrowserContext, list: WireAlbum[]): Promise<Served> {
  const served: Served = { writes: [], refuse: null };
  await context.clock.setFixedTime(NOW);
  const json = (body: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body) });
  await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ display_name: 'Geoff', admin: false })));
  await context.route('**/api/v1/list_my_albums', (route) => route.fulfill(json({ albums: list, total: list.length })));
  await context.route('**/api/v1/set_album_note', (route) => {
    const body = route.request().postDataJSON() as Served['writes'][number];
    served.writes.push(body);
    if (served.refuse !== null) {
      const { status, ...error } = served.refuse;
      return route.fulfill(json({ error }, status));
    }
    const album = list.find((a) => a.album_id === body.album_id);
    if (album !== undefined) album.note = body.note.trim();
    return route.fulfill(json({}));
  });
  await context.route('**/pictures/*.jpg', async (route) => {
    const name = COVERS[/([0-9a-f]{64})\.jpg$/.exec(route.request().url())?.[1] ?? ''];
    if (name === undefined) return route.abort();
    return route.fulfill({ status: 200, contentType: 'image/webp', body: await readFile(fileURLToPath(new URL(name, COVERS_DIR))) });
  });
  return served;
}

/** Signs `context` in, opens the page at `viewport`, and waits for its list or its empty line. */
async function openPage(
  kit: Kit,
  context: BrowserContext,
  viewport: { width: number; height: number },
  kind: 'admin' | 'member' = 'member'
): Promise<{ page: Page; ready: boolean }> {
  await kit.signIn(context, kind);
  const { page } = await kit.visit(context, 'albums');
  await page.setViewportSize(viewport);
  const ready = (await showsHeading(page, 'Your albums')) && (await appears(page.locator('main:not([aria-busy])')));
  return { page, ready };
}

const rowOf = (page: Page, title: string) => page.locator('main ul.list > li').filter({ has: page.getByText(title, { exact: true }) });
const action = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const fieldOf = (row: Locator) => row.getByRole('textbox');
const alertText = async (page: Page) => (await page.locator('main .alert').allTextContents()).map((t) => t.trim());
const focused = (locator: Locator) => locator.evaluate((el) => el === document.activeElement);

/** What each row shows: its artist, title, meta line, and note, in order. */
const linesOf = (page: Page) =>
  page.locator('main ul.list > li').evaluateAll((rows) => rows.map((row) => [...row.querySelectorAll(':scope > div:first-child p')].map((p) => p.textContent?.trim())));

const same = (got: unknown, want: unknown): boolean => JSON.stringify(got) === JSON.stringify(want);
const lettersTo = (n: number) => 'x'.repeat(n);

/** The rows' lines as the `albums` scene shows them; an open row drops its note. */
const SCENE_LINES = [
  ['Culture', 'Two Sevens Clash', 'Added December\u00a014, from your vinyl', CULTURE_NOTE],
  ['The Skatalites', 'Ska Authentic', 'Added December\u00a014, from your CD'],
  ['Augustus Pablo', 'King Tubbys Meets Rockers Uptown', 'Added December\u00a012, from your download', PABLO_NOTE],
  ['Millie Small', 'My Boy Lollipop', 'Added December\u00a010']
];

/** Writes the scene to `<name>.png` once its pictures and animations have settled. */
async function capture(page: Page, name: string): Promise<void> {
  await mkdir(SCENE_DIR, { recursive: true });
  await page.mouse.move(0, 0);
  await page.evaluate(async () => {
    await Promise.all([...document.images].map((img) => img.decode().catch(() => undefined)));
    await Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined)));
  });
  await page.screenshot({ path: `${SCENE_DIR}/${name}.png` });
}

/** A scene's steps once the page has loaded, and whether it then shows what the mockup does. */
interface Scene {
  name: string;
  night?: boolean;
  /** True to leave every operation to the real server. */
  real?: boolean;
  widths?: number[];
  arrange(page: Page, served: Served): Promise<{ ok: boolean; detail: string }>;
}

/** Opens `title`'s form through `name` and reports its hint and buttons. */
async function openForm(page: Page, title: string, name: string): Promise<{ row: Locator; hint: string; buttons: string[]; expanded: string | null }> {
  await action(page, `${name} ${title}`).click();
  const row = rowOf(page, title);
  await fieldOf(row).waitFor();
  return {
    row,
    hint: ((await row.locator('form p').first().textContent()) ?? '').trim(),
    buttons: (await row.locator('form button').allTextContents()).map((t) => t.trim()),
    expanded: await action(page, `${name} ${title}`).getAttribute('aria-expanded')
  };
}

const editScene = async (page: Page) => {
  const form = await openForm(page, 'Two Sevens Clash', 'Edit note');
  const value = await fieldOf(form.row).inputValue();
  const name = await form.row.getByRole('textbox', { name: 'Note Two Sevens Clash', exact: true }).count();
  await fieldOf(form.row).blur();
  const lines = (await linesOf(page))[0];
  return {
    ok:
      form.expanded === 'true' &&
      form.hint === 'Music apps show your note with the album, followed by “From Geoff’s vinyl.”' &&
      same(form.buttons, ['Save', 'Cancel', 'Remove note']) &&
      value === CULTURE_NOTE &&
      name === 1 &&
      same(lines, SCENE_LINES[0].slice(0, 3)),
    detail: `expanded ${form.expanded}; hint ${JSON.stringify(form.hint)}; buttons ${JSON.stringify(form.buttons)}; field ${JSON.stringify(value)}, named ${name}; row ${JSON.stringify(lines)}`
  };
};

const SCENES: Scene[] = [
  {
    name: 'albums',
    async arrange(page) {
      const lines = await linesOf(page);
      const count = await page.getByText('4 albums', { exact: true }).count();
      const covers = await page.locator('main img').evaluateAll((all) => all.map((img) => (img as HTMLImageElement).naturalWidth > 0));
      const squares = await page.locator('main .thumb').evaluateAll((all) => all.map((el) => [el.getBoundingClientRect().width, el.getBoundingClientRect().height]));
      return {
        ok: same(lines, SCENE_LINES) && count === 1 && same(covers, [true, true]) && squares.length === 4 && squares.every((s) => same(s, [56, 56])),
        detail: `rows ${JSON.stringify(lines)}; count shown ${count}; covers loaded ${JSON.stringify(covers)}; squares ${JSON.stringify(squares)}`
      };
    }
  },
  {
    name: 'albums-write',
    async arrange(page) {
      const form = await openForm(page, 'Ska Authentic', 'Add note');
      const value = await fieldOf(form.row).inputValue();
      return {
        ok: form.expanded === 'true' && form.hint === 'Music apps show your note with the album, followed by “From Geoff’s CD.”' && same(form.buttons, ['Save', 'Cancel']) && value === '',
        detail: `expanded ${form.expanded}; hint ${JSON.stringify(form.hint)}; buttons ${JSON.stringify(form.buttons)}; field ${JSON.stringify(value)}`
      };
    }
  },
  { name: 'albums-edit', arrange: editScene },
  { name: 'albums-edit-night', night: true, widths: [1280], arrange: editScene },
  {
    name: 'albums-near-limit',
    async arrange(page) {
      const { row } = await openForm(page, 'King Tubbys Meets Rockers Uptown', 'Edit note');
      await fieldOf(row).fill((PABLO_NOTE + LONGER).slice(0, 400));
      await fieldOf(row).blur();
      const count = await row.getByText('400 of 500 characters', { exact: true }).count();
      return { ok: count === 1, detail: `count shown ${count}` };
    }
  },
  {
    name: 'albums-too-long',
    async arrange(page, served) {
      const { row } = await openForm(page, 'King Tubbys Meets Rockers Uptown', 'Edit note');
      await fieldOf(row).fill((PABLO_NOTE + LONGER).slice(0, 520));
      await row.getByRole('button', { name: 'Save', exact: true }).click();
      const error = await appears(row.getByText('This note is 520 characters. Shorten it to 500 or fewer.', { exact: true }));
      const count = await row.getByText('520 of 500 characters', { exact: true }).count();
      await fieldOf(row).evaluate((el) => {
        el.blur();
        el.scrollTop = 0;
      });
      return { ok: error && count === 1 && served.writes.length === 0, detail: `error shown ${error}; count shown ${count}; writes ${served.writes.length}` };
    }
  },
  {
    name: 'albums-saved',
    async arrange(page) {
      const { row } = await openForm(page, 'Two Sevens Clash', 'Edit note');
      await row.getByRole('button', { name: 'Save', exact: true }).click();
      const shown = await appears(page.getByText('Saved the note on Two Sevens Clash.', { exact: true }).last());
      const alerts = await alertText(page);
      const lines = await linesOf(page);
      await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      return {
        ok: shown && same(alerts, ['Saved the note on Two Sevens Clash.']) && same(lines, SCENE_LINES),
        detail: `alerts ${JSON.stringify(alerts)}; rows ${JSON.stringify(lines)}`
      };
    }
  },
  {
    name: 'albums-empty',
    real: true,
    async arrange(page) {
      const line = await page.getByText('No albums yet.', { exact: true }).count();
      const link = await page.locator('main a').evaluateAll((all) => all.map((a) => [a.textContent?.trim(), (a as HTMLAnchorElement).pathname]));
      const lists = await page.locator('main ul').count();
      return {
        ok: line === 1 && link.length === 1 && link[0][0] === 'Add music' && link[0][1]?.endsWith('/upload') === true && lists === 0,
        detail: `line shown ${line}; links ${JSON.stringify(link)}; lists ${lists}`
      };
    }
  }
];

/** How many lines of text the field stands tall, by its content box. */
const linesTall = (field: Locator) =>
  field.evaluate((el) => {
    const s = getComputedStyle(el);
    return Number(((el.clientHeight - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom)) / parseFloat(s.lineHeight)).toFixed(2));
  });

/**
 * The page's rows. Each scene row holds the mockup's words and shape at
 * one width; the rest hold the note's rules:
 *
 * - `albums/field-grows`: the field stands three lines tall for one line
 *   of text, grows with it to twelve, and stops there, or at 40 percent
 *   of a short screen.
 * - `albums/count`: no count at 374 characters and one at 375, by Unicode
 *   code points with the text trimmed, as the server counts.
 * - `albums/too-long-sends-nothing`: Save at 501 characters puts the line
 *   above the field, marks it, focuses it, and sends nothing; typing
 *   takes the line away, and 500 characters send.
 * - `albums/save-and-remove`: Save sends the note, closes the form,
 *   reports it, and puts focus on the row's action; so does Remove note;
 *   and a blank note on an album with none sends nothing.
 * - `albums/write-refused`: a busy server's refusal shows in the form,
 *   which keeps the text; a length the server refuses reads as the page's.
 * - `albums/draft`: closing the form with its action keeps the text, and
 *   Cancel drops it and puts focus back.
 * - `albums/narrow`: at 320px nothing scrolls sideways, every control is
 *   44px, and the pencil keeps the action's name.
 * - `albums/meta-line`: every source's words, and the year of an album
 *   from another one.
 * - `albums/real-server`: an admin with 52 albums reads both pages, and a
 *   note saved to the real store is there after a reload.
 */
export async function albumsRows(kit: Kit): Promise<void> {
  for (const scene of SCENES) {
    for (const width of scene.widths ?? WIDTHS) {
      const name = `${scene.name}-${width}`;
      await guardedRow(kit, `albums/${name}`, async (context) => {
        const served = scene.real ? { writes: [], refuse: null } : await serve(context, albums());
        const { page, ready } = await openPage(kit, context, { width, height: 1400 });
        await page.emulateMedia({ colorScheme: scene.night ? 'dark' : 'light' });
        const { ok, detail } = await scene.arrange(page, served);
        await capture(page, name);
        return { fixture: ready, property: ok, detail };
      });
    }
  }

  /** A row over the mockup's albums at the desktop width. */
  const row = (id: string, body: (page: Page, served: Served) => Promise<Omit<RowResult, 'id' | 'fixture'> & { fixture?: boolean }>) =>
    guardedRow(kit, id, async (context) => {
      const served = await serve(context, albums());
      const { page, ready } = await openPage(kit, context, DESKTOP);
      const got = await body(page, served);
      return { ...got, fixture: ready && (got.fixture ?? true) };
    });

  await row('albums/field-grows', async (page) => {
    const field = fieldOf((await openForm(page, 'Ska Authentic', 'Add note')).row);
    const tall: number[] = [];
    for (const lines of [1, 3, 5, 12, 20]) {
      await field.fill(Array(lines).fill('line').join('\n'));
      tall.push(await linesTall(field));
    }
    await page.setViewportSize({ width: 1280, height: 500 });
    const short = await field.evaluate((el) => el.getBoundingClientRect().height);
    return { property: same(tall, [3, 3, 5, 12, 12]) && short === 200, detail: `lines tall for 1, 3, 5, 12, 20: ${JSON.stringify(tall)}; ${short}px on a 500px screen` };
  });

  await row('albums/count', async (page) => {
    const form = (await openForm(page, 'Ska Authentic', 'Add note')).row;
    const shown: Record<string, string[]> = {};
    for (const [name, text] of [
      ['374', lettersTo(374)],
      ['375', lettersTo(375)],
      ['374 and spaces', `${lettersTo(374)}   `],
      ['375 discs', '💿'.repeat(375)]
    ]) {
      await fieldOf(form).fill(text);
      shown[name] = await form.getByText(/ of 500 characters$/).allTextContents().then((all) => all.map((t) => t.trim()));
    }
    const described = await fieldOf(form).evaluate((el) =>
      (el.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent?.trim() ?? 'missing')
    );
    const spoken = await page
      .waitForFunction(() => document.getElementById('announce-polite')?.textContent?.trim() === '375 of 500 characters', null, { timeout: 5_000 })
      .then(() => true)
      .catch(() => false);
    return {
      property:
        same(shown, { '374': [], '375': ['375 of 500 characters'], '374 and spaces': [], '375 discs': ['375 of 500 characters'] }) &&
        same(described, ['Music apps show your note with the album, followed by “From Geoff’s CD.”', '375 of 500 characters']) &&
        spoken,
      detail: `counts ${JSON.stringify(shown)}; described by ${JSON.stringify(described)}; announced ${spoken}`
    };
  });

  await row('albums/too-long-sends-nothing', async (page, served) => {
    const form = (await openForm(page, 'Ska Authentic', 'Add note')).row;
    const field = fieldOf(form);
    const error = form.getByText('This note is 501 characters. Shorten it to 500 or fewer.', { exact: true });
    await field.fill(lettersTo(501));
    await form.getByRole('button', { name: 'Save', exact: true }).click();
    const shown = await appears(error);
    await page.waitForTimeout(250);
    const sent = served.writes.length;
    const above = shown && ((await error.boundingBox())?.y ?? NaN) < ((await field.boundingBox())?.y ?? NaN);
    const state = {
      invalid: await field.getAttribute('aria-invalid'),
      focused: await focused(field),
      described: ((await field.getAttribute('aria-describedby')) ?? '').split(' ').includes((await error.getAttribute('id')) ?? 'none')
    };
    await field.fill(lettersTo(500));
    const cleared = (await error.count()) === 0 && (await field.getAttribute('aria-invalid')) === null;
    await form.getByRole('button', { name: 'Save', exact: true }).click();
    const saved = await appears(page.locator('main .alert').filter({ hasText: 'Saved the note on Ska Authentic.' }));
    return {
      property: above && sent === 0 && same(state, { invalid: 'true', focused: true, described: true }) && cleared && saved && same(served.writes, [{ album_id: 'skatalites', note: lettersTo(500) }]),
      detail: `line shown ${shown}, above the field ${above}; writes at 501: ${sent}; field ${JSON.stringify(state)}; cleared on typing ${cleared}; saved at 500 ${saved}, writes ${served.writes.length}`
    };
  });

  await row('albums/save-and-remove', async (page, served) => {
    const add = await openForm(page, 'Ska Authentic', 'Add note');
    await fieldOf(add.row).fill('  Bought at the show.\nSigned. ');
    await add.row.getByRole('button', { name: 'Save', exact: true }).click();
    await appears(page.locator('main .alert').filter({ hasText: 'Saved' }));
    const afterSave = {
      alerts: await alertText(page),
      forms: await page.locator('main form').count(),
      focused: await focused(action(page, 'Edit note Ska Authentic')),
      note: (await linesOf(page))[1][3]
    };
    const edit = await openForm(page, 'Ska Authentic', 'Edit note');
    await edit.row.getByRole('button', { name: 'Remove note', exact: true }).click();
    await appears(page.locator('main .alert').filter({ hasText: 'Removed' }));
    const afterRemove = {
      alerts: await alertText(page),
      forms: await page.locator('main form').count(),
      focused: await focused(action(page, 'Add note Ska Authentic')),
      lines: (await linesOf(page))[1].length
    };
    const writes = [...served.writes];
    const blank = await openForm(page, 'Ska Authentic', 'Add note');
    await fieldOf(blank.row).fill('  ');
    await blank.row.getByRole('button', { name: 'Save', exact: true }).click();
    await page.waitForTimeout(250);
    const afterBlank = { writes: served.writes.length - writes.length, forms: await page.locator('main form').count(), focused: await focused(action(page, 'Add note Ska Authentic')) };
    return {
      property:
        same(afterSave, { alerts: ['Saved the note on Ska Authentic.'], forms: 0, focused: true, note: 'Bought at the show.\nSigned.' }) &&
        same(afterRemove, { alerts: ['Removed the note from Ska Authentic.'], forms: 0, focused: true, lines: 3 }) &&
        same(writes, [{ album_id: 'skatalites', note: 'Bought at the show.\nSigned.' }, { album_id: 'skatalites', note: '' }]) &&
        same(afterBlank, { writes: 0, forms: 0, focused: true }),
      detail: `after Save ${JSON.stringify(afterSave)}; after Remove ${JSON.stringify(afterRemove)}; writes ${JSON.stringify(writes)}; after a blank Save ${JSON.stringify(afterBlank)}`
    };
  });

  await guardedRow(kit, 'albums/write-refused', async (context) => {
    const served = await serve(context, albums());
    await kit.signIn(context, 'member');
    // Untracked, since Chromium logs the refusals this row makes as console errors.
    const page = await context.newPage();
    await page.goto(new URL('albums', kit.base).href);
    const ready = await appears(page.getByText('4 albums', { exact: true }));
    const form = (await openForm(page, 'Ska Authentic', 'Add note')).row;
    await fieldOf(form).fill('Kept text');
    served.refuse = { status: 503, code: 'unavailable' };
    await form.getByRole('button', { name: 'Save', exact: true }).click();
    const busy = await appears(form.locator('.alert.alert-warning').filter({ hasText: API_REFUSALS.unavailable }));
    const kept = await fieldOf(form).inputValue();
    served.refuse = { status: 400, code: 'invalid_request', detail: 'note_too_long' };
    await form.getByRole('button', { name: 'Save', exact: true }).click();
    const tooLong = await appears(form.getByText('This note is 9 characters. Shorten it to 500 or fewer.', { exact: true }));
    const alerts = await form.locator('.alert').count();
    return {
      fixture: ready && served.writes.length === 2,
      property: busy && kept === 'Kept text' && tooLong && alerts === 0 && (await focused(fieldOf(form))),
      detail: `writes ${served.writes.length}; busy line ${busy}; field kept ${JSON.stringify(kept)}; the server's length refusal ${tooLong}, alerts beside it ${alerts}`
    };
  });

  await row('albums/draft', async (page, served) => {
    const { row: form } = await openForm(page, 'Ska Authentic', 'Add note');
    await fieldOf(form).fill('Half a thought');
    await action(page, 'Add note Ska Authentic').click();
    const closed = await page.locator('main form').count();
    await openForm(page, 'Ska Authentic', 'Add note');
    const kept = await fieldOf(form).inputValue();
    await form.getByRole('button', { name: 'Cancel', exact: true }).click();
    const back = await focused(action(page, 'Add note Ska Authentic'));
    await openForm(page, 'Ska Authentic', 'Add note');
    const dropped = await fieldOf(form).inputValue();
    return {
      property: closed === 0 && kept === 'Half a thought' && back && dropped === '' && served.writes.length === 0,
      detail: `forms once closed ${closed}; reopened with ${JSON.stringify(kept)}; focus back after Cancel ${back}; then ${JSON.stringify(dropped)}; writes ${served.writes.length}`
    };
  });

  await row('albums/narrow', async (page) => {
    await page.setViewportSize({ width: 320, height: 900 });
    await openForm(page, 'Two Sevens Clash', 'Edit note');
    const sizes = await page.locator('main :is(button, textarea)').evaluateAll((all) => all.map((el) => [Math.round(el.getBoundingClientRect().width), Math.round(el.getBoundingClientRect().height)]));
    const width = await page.evaluate(() => document.documentElement.scrollWidth);
    const pencil = await action(page, 'Add note Ska Authentic').evaluate((el) => [...el.querySelectorAll('svg')].filter((svg) => svg.getBoundingClientRect().width > 0).length);
    return {
      property: width === 320 && sizes.length === 8 && sizes.every(([w, h]) => w >= 44 && h >= 44) && pencil === 1,
      detail: `page width ${width}; controls ${JSON.stringify(sizes)}; icons drawn on a narrow action ${pencil}`
    };
  });

  await guardedRow(kit, 'albums/meta-line', async (context) => {
    await serve(context, [
      wire('a', 'Artist', 'CD', 'cd', '2026-12-01T20:00:00Z'),
      wire('b', 'Artist', 'Tape', 'own_recording', '2026-12-01T20:00:00Z'),
      wire('c', 'Artist', 'Free', 'free_download', '2026-12-01T20:00:00Z'),
      wire('d', 'Artist', 'Folder', 'folder_admit', '2025-03-02T20:00:00Z')
    ]);
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const meta = (await linesOf(page)).map((lines) => lines[2]);
    return {
      fixture: ready,
      property: same(meta, [
        'Added December\u00a01, from your CD',
        'Added December\u00a01, from your own recording',
        'Added December\u00a01',
        'Added March\u00a02,\u00a02025'
      ]),
      detail: `meta lines ${JSON.stringify(meta)}`
    };
  });

  await guardedRow(kit, 'albums/real-server', async (context) => {
    const { page, ready } = await openPage(kit, context, DESKTOP, 'admin');
    const rows = page.locator('main ul.list > li');
    const first = { rows: await rows.count(), newest: (await linesOf(page))[0]?.[1], count: await page.getByText('52 albums', { exact: true }).count() };
    const shown = await page.getByText('Showing 50 of 52', { exact: true }).count();
    await action(page, 'Show more').click();
    await appears(rows.nth(51));
    const second = { rows: await rows.count(), focused: await focused(rows.nth(50)), more: await action(page, 'Show more').count() };
    const note = `Saved for real ${Date.now()}`;
    const form = (await openForm(page, 'Album 02', 'Add note')).row;
    await fieldOf(form).fill(note);
    await form.getByRole('button', { name: 'Save', exact: true }).click();
    const saved = await appears(page.locator('main .alert').filter({ hasText: 'Saved the note on Album 02.' }));
    const kept = await rows.count();
    await page.reload({ waitUntil: 'load' });
    await appears(action(page, 'Show more'));
    await action(page, 'Show more').click();
    const there = await appears(rowOf(page, 'Album 02').getByText(note, { exact: true }));
    return {
      fixture: ready && first.rows === 50,
      property:
        same(first, { rows: 50, newest: 'Album 52', count: 1 }) && shown === 1 && same(second, { rows: 52, focused: true, more: 0 }) && saved && kept === 52 && there,
      detail: `first page ${JSON.stringify(first)}, shown line ${shown}; second ${JSON.stringify(second)}; saved ${saved}, rows kept ${kept}; there after a reload ${there}`
    };
  });
}
