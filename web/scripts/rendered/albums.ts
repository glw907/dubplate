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
import type { BrowserContext, Locator, Page } from 'playwright';
import { API_REFUSALS, GENERIC_FAILURE, RETRY_CONTROL } from '../../src/lib/copy/deck.ts';
import { imagesLoaded } from './pictures.ts';
import {
  action,
  alertText,
  answerCovers,
  answerWrite,
  appears,
  captureScene,
  focused,
  guardedRow,
  json,
  openAs,
  politeAnnouncement,
  press,
  reported,
  same,
  type Answering,
  type Kit,
  type RowResult
} from './rows.ts';

const SCENE_DIR = 'rendered-captures/albums';

/** The mockup's two scene widths. */
export const WIDTHS = [390, 1280];
export const DESKTOP = { width: 1280, height: 900 };
const NOW = new Date('2026-12-20T20:00:00Z');

/** One album as `list_my_albums` answers it (`ops.NotedAlbum`). */
export interface WireAlbum {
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

/** One album the reader added, as `list_my_albums` answers it in their own list. */
export function wire(id: string, artist: string, title: string, source: string, added: string, note = '', cover: string | null = null): WireAlbum {
  return { album_id: id, title, artist, cover_hash: cover, added_at: added, source, note, yours: true, adder_display_name: null };
}

export const CULTURE_NOTE = 'Ripped from Dad’s copy, the 1977 Joe Gibbs pressing. Start with “See Them a Come” and play it loud.';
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

/** What the page asked `list_my_albums` for; only an admin's page sends `all` and `search`. */
interface ListRequest {
  all?: boolean;
  search?: string;
  offset?: number;
}

export interface Served extends Answering {
  /** Every `list_my_albums` body the page sent, in order. */
  reads: ListRequest[];
  /** Every `set_album_note` body the page sent, in order. */
  writes: { album_id: string; note: string }[];
}

interface Serving {
  admin?: boolean;
  /** The count a list of every album answers with no search, when it is not the list's length. */
  total?: number;
}

/**
 * Answers the page's operations and pictures in `context` over `list`, 50
 * albums to a page as the server does: the reader's own, or for `all`
 * every one that `search` finds.
 */
export async function serve(context: BrowserContext, list: WireAlbum[], { admin = false, total }: Serving = {}): Promise<Served> {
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

/** `n` numbered albums the reader added, the highest first. */
export const numbered = (from: number, n: number): WireAlbum[] =>
  Array.from({ length: n }, (_, i) => wire(`n${from - i}`, 'Artist', `Number ${from - i}`, 'cd', '2026-12-01T20:00:00Z'));

const openPage = (kit: Kit, context: BrowserContext, viewport: { width: number; height: number }, kind: 'admin' | 'member' = 'member') =>
  openAs(kit, context, kind, 'albums', 'Your albums', viewport);

export const rowOf = (page: Page, title: string) => page.locator('main ul.list > li').filter({ has: page.getByText(title, { exact: true }) });
export const fieldOf = (row: Locator) => row.getByRole('textbox');

/** Leaves a filled field unfocused and scrolled to its first line, as the mockup draws it. */
const toTop = (field: Locator) =>
  field.evaluate((el) => {
    el.blur();
    el.scrollTop = 0;
  });

/** What each row shows: its artist, title, meta line, and note, in order. */
export const linesOf = (page: Page) =>
  page.locator('main ul.list > li').evaluateAll((rows) => rows.map((row) => [...row.querySelectorAll(':scope > .list-col-grow p')].map((p) => p.textContent?.trim())));

const lettersTo = (n: number) => 'x'.repeat(n);

/** The rows' lines as the `albums` scene shows them; an open row drops its note. */
const SCENE_LINES = [
  ['Culture', 'Two Sevens Clash', 'Added December\u00a014, from your vinyl', CULTURE_NOTE],
  ['The Skatalites', 'Ska Authentic', 'Added December\u00a014, from your CD'],
  ['Augustus Pablo', 'King Tubbys Meets Rockers Uptown', 'Added December\u00a012, from your download', PABLO_NOTE],
  ['Millie Small', 'My Boy Lollipop', 'Added December\u00a010']
];

/** A scene's steps once the page has loaded, and whether it then shows what the mockup does. */
interface Scene {
  name: string;
  night?: boolean;
  /** True to take a second screenshot at night, named `<scene>-night`. */
  nightToo?: boolean;
  /** True to leave every operation to the real server. */
  real?: boolean;
  widths?: number[];
  arrange(page: Page, served: Served): Promise<{ ok: boolean; detail: string }>;
}

/** Opens `title`'s form through `name` and reports its hint and buttons. */
export async function openForm(page: Page, title: string, name: string): Promise<{ row: Locator; hint: string; buttons: string[]; expanded: string | null }> {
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
    nightToo: true,
    async arrange(page) {
      const lines = await linesOf(page);
      const count = await page.getByText('4 albums', { exact: true }).count();
      await imagesLoaded(page);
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
      await toTop(fieldOf(row));
      const count = await row.getByText('400 of 500 characters', { exact: true }).count();
      return { ok: count === 1, detail: `count shown ${count}` };
    }
  },
  {
    name: 'albums-too-long',
    async arrange(page, served) {
      const { row } = await openForm(page, 'King Tubbys Meets Rockers Uptown', 'Edit note');
      await fieldOf(row).fill((PABLO_NOTE + LONGER).slice(0, 520));
      await press(row, 'Save');
      const error = await appears(row.getByText('This note is 520 characters. Shorten it to 500 or fewer.', { exact: true }));
      const count = await row.getByText('520 of 500 characters', { exact: true }).count();
      await toTop(fieldOf(row));
      return { ok: error && count === 1 && served.writes.length === 0, detail: `error shown ${error}; count shown ${count}; writes ${served.writes.length}` };
    }
  },
  {
    name: 'albums-saved',
    async arrange(page) {
      const { row } = await openForm(page, 'Two Sevens Clash', 'Edit note');
      await press(row, 'Save');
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
 *   code points over the text the server would keep.
 * - `albums/too-long-sends-nothing`: Save at 501 characters puts the line
 *   above the field, marks it, focuses it, and sends nothing; typing
 *   takes the line away, and 500 characters send.
 * - `albums/save-and-remove`: Save sends the note, closes the form,
 *   reports it, and puts focus on the row's action; so does Remove note;
 *   and a blank note on an album with none sends nothing.
 * - `albums/write-refused`: a busy server's refusal shows in the form,
 *   which keeps the text; a length the server refuses reads as the page's;
 *   and an album gone from view never reads as a member.
 * - `albums/session-ended`: an ended session's refusal keeps the form and
 *   its text, offers a sign-in, and sends the note again on Try again.
 * - `albums/in-flight`: until a save is answered, Cancel, Remove note, a
 *   second Save, and the row's action do nothing, and the text stays.
 * - `albums/draft`: closing the form with its action keeps the text, and
 *   Cancel drops it and puts focus back.
 * - `albums/list-moved`: albums added or removed since the last read leave
 *   no gap, no repeat, and no dead "Show more", and focus stays in the list.
 * - `albums/list-moves-between-reads`: an album that comes in between two
 *   pages of one re-read shows no album twice, and a note saved during it
 *   stays.
 * - `albums/more-session-ended`: "Show more" after the session ended
 *   offers a sign-in, and a Try again that fails too keeps focus on it.
 * - `albums/more-refused`: a refused "Show more" says so and keeps the
 *   list, and one answered late leaves a member who moved on where they are.
 * - `albums/narrow`: at 320px nothing scrolls sideways, every control is
 *   44px, and the pencil keeps the action's name.
 * - `albums/row-shape`: the list is plain, with no shadow and no border but
 *   its lines; an open row's panel runs from the row's left edge to its
 *   right; and the actions sit under the words on a phone and beside them
 *   on a desktop.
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
        const served = scene.real ? { reads: [], writes: [], refuse: null, hold: null } : await serve(context, albums());
        const { page, ready } = await openPage(kit, context, { width, height: 1400 });
        await page.emulateMedia({ colorScheme: scene.night ? 'dark' : 'light' });
        const { ok, detail } = await scene.arrange(page, served);
        await captureScene(page, SCENE_DIR, name);
        if (scene.nightToo) {
          await page.emulateMedia({ colorScheme: 'dark' });
          await captureScene(page, SCENE_DIR, `${scene.name}-night-${width}`);
        }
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
      ['374 and hidden marks', `${lettersTo(374)}\u200f\u0007`],
      ['375 discs', '💿'.repeat(375)]
    ]) {
      await fieldOf(form).fill(text);
      shown[name] = await form.getByText(/ of 500 characters$/).allTextContents().then((all) => all.map((t) => t.trim()));
    }
    const described = await fieldOf(form).evaluate((el) =>
      (el.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent?.trim() ?? 'missing')
    );
    const spoken = await politeAnnouncement(page);
    return {
      property:
        same(shown, { '374': [], '375': ['375 of 500 characters'], '374 and spaces': [], '374 and hidden marks': [], '375 discs': ['375 of 500 characters'] }) &&
        same(described, ['Music apps show your note with the album, followed by “From Geoff’s CD.”', '375 of 500 characters']) &&
        spoken === '375 of 500 characters',
      detail: `counts ${JSON.stringify(shown)}; described by ${JSON.stringify(described)}; announced ${JSON.stringify(spoken)}`
    };
  });

  await row('albums/too-long-sends-nothing', async (page, served) => {
    const form = (await openForm(page, 'Ska Authentic', 'Add note')).row;
    const field = fieldOf(form);
    const error = form.getByText('This note is 501 characters. Shorten it to 500 or fewer.', { exact: true });
    await field.fill(lettersTo(501));
    await press(form, 'Save');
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
    await press(form, 'Save');
    const saved = await reported(page, 'Saved the note on Ska Authentic.');
    return {
      property: above && sent === 0 && same(state, { invalid: 'true', focused: true, described: true }) && cleared && saved && same(served.writes, [{ album_id: 'skatalites', note: lettersTo(500) }]),
      detail: `line shown ${shown}, above the field ${above}; writes at 501: ${sent}; field ${JSON.stringify(state)}; cleared on typing ${cleared}; saved at 500 ${saved}, writes ${served.writes.length}`
    };
  });

  await row('albums/save-and-remove', async (page, served) => {
    const add = await openForm(page, 'Ska Authentic', 'Add note');
    await fieldOf(add.row).fill('  Bought at the show.\nSigned. ');
    await press(add.row, 'Save');
    await reported(page, 'Saved');
    const afterSave = {
      alerts: await alertText(page),
      forms: await page.locator('main form').count(),
      focused: await focused(action(page, 'Edit note Ska Authentic')),
      note: (await linesOf(page))[1][3]
    };
    const edit = await openForm(page, 'Ska Authentic', 'Edit note');
    await press(edit.row, 'Remove note');
    await reported(page, 'Removed');
    const afterRemove = {
      alerts: await alertText(page),
      forms: await page.locator('main form').count(),
      focused: await focused(action(page, 'Add note Ska Authentic')),
      lines: (await linesOf(page))[1].length
    };
    const writes = [...served.writes];
    const blank = await openForm(page, 'Ska Authentic', 'Add note');
    await fieldOf(blank.row).fill('  \u200f ');
    await press(blank.row, 'Save');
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
    await press(form, 'Save');
    const busy = await appears(form.locator('.alert.alert-warning').filter({ hasText: API_REFUSALS.unavailable }));
    const kept = await fieldOf(form).inputValue();
    served.refuse = { status: 400, code: 'invalid_request', detail: 'note_too_long' };
    await press(form, 'Save');
    const tooLong = await appears(form.getByText('This note is 9 characters. Shorten it to 500 or fewer.', { exact: true }));
    const alerts = await form.locator('.alert').count();
    const refocused = await focused(fieldOf(form));
    await fieldOf(form).fill('Newer text');
    served.refuse = { status: 404, code: 'not_found' };
    await press(form, 'Save');
    const gone = await appears(form.locator('.alert').filter({ hasText: API_REFUSALS.invalid_request }));
    await fieldOf(form).fill('Newer still');
    const cleared = (await form.locator('.alert').count()) === 0;
    return {
      fixture: ready && served.writes.length === 3,
      property: busy && kept === 'Kept text' && tooLong && alerts === 0 && refocused && gone && cleared,
      detail: `an album out of view ${gone}, its line gone on typing ${cleared}; writes ${served.writes.length}; busy line ${busy}; field kept ${JSON.stringify(kept)}; the server's length refusal ${tooLong}, alerts beside it ${alerts}`
    };
  });

  await guardedRow(kit, 'albums/session-ended', async (context) => {
    const served = await serve(context, albums());
    await kit.signIn(context, 'member');
    // Untracked, since Chromium logs the refusal this row makes as a console error.
    const page = await context.newPage();
    await page.goto(new URL('albums', kit.base).href);
    const ready = await appears(page.getByText('4 albums', { exact: true }));
    const form = (await openForm(page, 'Ska Authentic', 'Add note')).row;
    await fieldOf(form).fill('Kept text');
    served.refuse = { status: 401, code: 'unauthenticated' };
    await press(form, 'Save');
    const said = await appears(form.locator('.alert').filter({ hasText: API_REFUSALS.unauthenticated }));
    const kept = await fieldOf(form).inputValue();
    const link = await form.locator('.alert a').evaluateAll((all) => all.map((a) => [(a as HTMLAnchorElement).pathname.endsWith('/login'), (a as HTMLAnchorElement).target]));
    served.refuse = null;
    await press(form, RETRY_CONTROL);
    const saved = await reported(page, 'Saved the note on Ska Authentic.');
    const back = await focused(action(page, 'Edit note Ska Authentic'));
    return {
      fixture: ready && served.writes.length === 2,
      property: said && kept === 'Kept text' && same(link, [[true, '_blank']]) && saved && back,
      detail: `signed-out line in the form ${said}; field kept ${JSON.stringify(kept)}; link ${JSON.stringify(link)}; saved on Try again ${saved}, focus back ${back}`
    };
  });

  await row('albums/in-flight', async (page, served) => {
    const { row: form } = await openForm(page, 'Two Sevens Clash', 'Edit note');
    await fieldOf(form).fill('On its way');
    let release: () => void = () => undefined;
    served.hold = new Promise<void>((resolve) => {
      release = resolve;
    });
    await press(form, 'Save');
    const held = await appears(form.locator('button[type="submit"][aria-disabled="true"]'));
    // Dispatched, since Playwright waits for an `aria-disabled` control to turn enabled.
    for (const name of ['Cancel', 'Remove note', 'Save']) await form.getByRole('button', { name, exact: true }).dispatchEvent('click');
    await action(page, 'Edit note Two Sevens Clash').dispatchEvent('click');
    await page.waitForTimeout(250);
    const during = { forms: await page.locator('main form').count(), text: await fieldOf(form).inputValue(), editable: await fieldOf(form).isEditable(), writes: served.writes.length };
    release();
    const saved = await reported(page, 'Saved the note on Two Sevens Clash.');
    const after = { note: (await linesOf(page))[0][3], forms: await page.locator('main form').count(), writes: served.writes.length };
    return {
      fixture: held,
      property: same(during, { forms: 1, text: 'On its way', editable: false, writes: 1 }) && saved && same(after, { note: 'On its way', forms: 0, writes: 1 }),
      detail: `while held ${JSON.stringify(during)}; saved ${saved}; then ${JSON.stringify(after)}`
    };
  });

  const titlesOf = async (page: Page) => (await linesOf(page)).map((lines) => lines[1]);

  await guardedRow(kit, 'albums/list-moved', async (context) => {
    const list: WireAlbum[] = [];
    await serve(context, list);
    await kit.signIn(context, 'member');
    const cases: { name: string; move: () => void; titles: WireAlbum[]; focused: string }[] = [
      { name: '51 added', move: () => list.unshift(...numbered(111, 51)), titles: numbered(111, 111), focused: 'Number 10' },
      { name: 'one added, the oldest removed', move: () => list.unshift(...numbered(61, 1), ...list.splice(0).slice(0, 59)), titles: numbered(61, 60), focused: 'Number 10' },
      { name: 'the unread ones removed', move: () => void (list.length = 50), titles: numbered(60, 50), focused: 'Number 11' }
    ];
    const wrong: string[] = [];
    let shown = 0;
    for (const { name, move, titles, focused: at } of cases) {
      list.splice(0, list.length, ...numbered(60, 60));
      const { page } = await kit.visit(context, 'albums');
      const button = action(page, 'Show more');
      if (await appears(button)) shown += 1;
      move();
      await button.click();
      await button.waitFor({ state: 'detached', timeout: 5_000 }).catch(() => undefined);
      const got = await titlesOf(page);
      const onRow = await focused(rowOf(page, at));
      if (!same(got, titles.map((a) => a.title)) || !onRow) wrong.push(`${name}: ${got.length} rows, ${new Set(got).size} distinct, ${got[0]} to ${got.at(-1)}; ${at} focused ${onRow}`);
    }
    return { fixture: shown === cases.length, property: wrong.length === 0, detail: `${cases.length} moves; wrong ${JSON.stringify(wrong)}` };
  });

  await guardedRow(kit, 'albums/list-moves-between-reads', async (context) => {
    const list = numbered(60, 60);
    const served = await serve(context, list);
    const { page, ready } = await openPage(kit, context, DESKTOP);
    const crashes: string[] = [];
    page.on('pageerror', (err) => crashes.push(err.message));
    list.unshift(...numbered(61, 1));
    const { row: form } = await openForm(page, 'Number 60', 'Add note');
    await fieldOf(form).fill('Saved meanwhile');
    // The re-read's second page waits for a save and one more album.
    let reads = 0;
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await context.route('**/api/v1/list_my_albums', async (route) => {
      reads += 1;
      if (reads === 3) await held;
      return route.fallback();
    });
    // The first page is answered with what the list held before the save.
    const third = page.waitForRequest((r) => r.url().endsWith('/api/v1/list_my_albums') && reads === 2);
    await action(page, 'Show more').click();
    await third;
    await press(form, 'Save');
    const saved = await reported(page, 'Saved the note on Number 60.');
    list.unshift(...numbered(62, 1));
    release();
    await appears(rowOf(page, 'Number 1'));
    const titles = await titlesOf(page);
    const note = (await rowOf(page, 'Number 60').locator('p').allTextContents()).at(-1)?.trim();
    return {
      fixture: ready && reads === 3 && saved && served.writes.length === 1,
      property: crashes.length === 0 && same(titles, numbered(61, 61).map((a) => a.title)) && note === 'Saved meanwhile',
      detail: `reads ${reads}; ${titles.length} rows, ${new Set(titles).size} distinct; page errors ${JSON.stringify(crashes)}; the note saved meanwhile ${JSON.stringify(note)}`
    };
  });

  await guardedRow(kit, 'albums/more-session-ended', async (context) => {
    await serve(context, numbered(60, 60));
    await kit.signIn(context, 'member');
    // Untracked, since Chromium logs the refusals this row makes as console errors.
    const page = await context.newPage();
    await page.goto(new URL('albums', kit.base).href);
    const ready = await appears(page.getByText('60 albums', { exact: true }));
    let ended = 0;
    await context.route('**/api/v1/list_my_albums', (route) => {
      ended += 1;
      return ended > 2 ? route.fallback() : route.fulfill({ status: 401, contentType: 'application/json', body: JSON.stringify({ error: { code: 'unauthenticated' } }) });
    });
    const alert = page.locator('main .alert').filter({ hasText: API_REFUSALS.unauthenticated });
    await action(page, 'Show more').click();
    const said = await appears(alert);
    const answered = page.waitForResponse((r) => r.url().endsWith('/api/v1/list_my_albums'));
    await action(page, RETRY_CONTROL).click();
    await answered;
    const again = await appears(alert);
    const kept = await focused(action(page, 'Show more'));
    await action(page, RETRY_CONTROL).click();
    await appears(rowOf(page, 'Number 1'));
    const after = { rows: await page.locator('main ul.list > li').count(), alerts: await page.locator('main .alert').count(), focused: await focused(rowOf(page, 'Number 10')) };
    return {
      fixture: ready && ended === 3,
      property: said && again && kept && same(after, { rows: 60, alerts: 0, focused: true }),
      detail: `signed-out line ${said}, again ${again} with focus on Show more ${kept}; then ${JSON.stringify(after)}`
    };
  });

  await guardedRow(kit, 'albums/more-refused', async (context) => {
    await serve(context, numbered(60, 60));
    const { page, ready } = await openPage(kit, context, DESKTOP);
    // An answer out of shape, which the client reads as a failure and Chromium logs no error for.
    await context.route('**/api/v1/list_my_albums', (route) => route.fulfill({ status: 200, contentType: 'application/json', body: '{}' }), { times: 1 });
    await action(page, 'Show more').click();
    const said = await appears(page.locator('main .alert.alert-warning').filter({ hasText: GENERIC_FAILURE }));
    const kept = { rows: await page.locator('main ul.list > li').count(), focused: await focused(action(page, 'Show more')) };
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await context.route('**/api/v1/list_my_albums', async (route) => {
      await held;
      return route.fallback();
    }, { times: 1 });
    await action(page, 'Show more').click();
    const { row: form } = await openForm(page, 'Number 60', 'Add note');
    await fieldOf(form).focus();
    release();
    await appears(rowOf(page, 'Number 1'));
    const after = { rows: await page.locator('main ul.list > li').count(), alerts: await page.locator('main .alert').count(), typing: await focused(fieldOf(form)) };
    return {
      fixture: ready,
      property: said && same(kept, { rows: 50, focused: true }) && same(after, { rows: 60, alerts: 0, typing: true }),
      detail: `line shown ${said}; list kept ${JSON.stringify(kept)}; after a late answer ${JSON.stringify(after)}`
    };
  });

  await row('albums/draft', async (page, served) => {
    const { row: form } = await openForm(page, 'Ska Authentic', 'Add note');
    await fieldOf(form).fill('Half a thought');
    await action(page, 'Add note Ska Authentic').click();
    const closed = await page.locator('main form').count();
    await openForm(page, 'Ska Authentic', 'Add note');
    const kept = await fieldOf(form).inputValue();
    await press(form, 'Cancel');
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

  await row('albums/row-shape', async (page) => {
    await openForm(page, 'Two Sevens Clash', 'Edit note');
    const found: string[] = [];
    let good = true;
    for (const width of WIDTHS) {
      await page.setViewportSize({ width, height: 900 });
      const frame = await page.locator('main ul.list').evaluate((el) => {
        const s = getComputedStyle(el);
        return { shadow: s.boxShadow, borders: [s.borderTopWidth, s.borderRightWidth, s.borderBottomWidth, s.borderLeftWidth], radius: s.borderTopLeftRadius };
      });
      const lines = await page.locator('main ul.list > li').evaluateAll((all) =>
        all.map((el) => {
          const s = getComputedStyle(el);
          return [s.borderTopWidth, s.borderRightWidth, s.borderBottomWidth, s.borderLeftWidth, s.boxShadow];
        })
      );
      const box = await rowOf(page, 'Two Sevens Clash').evaluate((li) => {
        const row = li.getBoundingClientRect();
        const panel = li.querySelector('form')?.closest('li > *')?.getBoundingClientRect();
        const words = li.querySelector('p')?.parentElement?.getBoundingClientRect();
        const press = li.querySelector('button[aria-expanded]')?.getBoundingClientRect();
        if (!panel || !words || !press) return null;
        return {
          panel: [panel.left - row.left, row.right - panel.right].map(Math.round),
          under: press.top >= words.bottom && press.left < words.right,
          beside: press.left >= words.right && press.top < words.bottom
        };
      });
      const plain =
        frame.shadow === 'none' && same(frame.borders, ['1px', '0px', '0px', '0px']) && frame.radius === '0px' && lines.length === 4 && lines.every((l) => same(l, ['0px', '0px', '1px', '0px', 'none']));
      const placed = box !== null && same(box.panel, [0, 0]) && box.under === (width === 390) && box.beside === (width === 1280);
      good = good && plain && placed;
      found.push(`${width}px: list ${JSON.stringify(frame)}, rows ${JSON.stringify(lines[0])}, open row ${JSON.stringify(box)}`);
    }
    return { property: good, detail: found.join('; ') };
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
    await press(form, 'Save');
    const saved = await reported(page, 'Saved the note on Album 02.');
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
