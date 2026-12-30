/**
 * The rows of "Playlists": the member mockup's scenes, and how its two
 * writes behave. Each signs in through a freshly minted link and loads
 * the page's document from the real server. Unless a row says otherwise
 * it answers `list_playlists`, `set_playlist_editors`, `leave_playlist`,
 * and `get_me` itself, holding the mockup's playlists and applying each
 * write as the server would. The header reads the same `get_me`.
 * `playlists/playlists-empty-*` and `playlists/real-server` answer nothing
 * themselves. The scene rows write a screenshot each under
 * `rendered-captures/playlists/`, named for the mockup's captures.
 */
import type { BrowserContext, Locator, Page } from 'playwright';
import { API_DETAILS, API_REFUSALS, RETRY_CONTROL } from '../../src/lib/copy/deck.ts';
import { imagesLoaded } from './pictures.ts';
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
  openAs,
  politeAnnouncement,
  press,
  reported,
  resolvedColor,
  same,
  type Answering,
  type Kit,
  type RowResult
} from './rows.ts';

const SCENE_DIR = 'rendered-captures/playlists';

/** The mockup's two scene widths. */
const WIDTHS = [390, 1280];
const DESKTOP = { width: 1280, height: 900 };

/** Another member as `list_playlists` answers one (`ops.OtherMember`). */
interface WireMember {
  user_id: string;
  display_name: string;
}

/** One playlist as `list_playlists` answers it: `ops.OwnPlaylist` with `editors`, else `ops.SharedPlaylist`. */
interface WirePlaylist {
  playlist_id: string;
  name: string;
  song_count: number;
  duration: number;
  cover_hashes: string[];
  owned: boolean;
  editors?: WireMember[];
  owner_display_name?: string;
}

/** What `list_playlists` answers. */
interface WireList {
  yours: WirePlaylist[];
  shared: WirePlaylist[];
  members: WireMember[];
}

const memberNamed = (name: string): WireMember => ({ user_id: name.toLowerCase(), display_name: name });

/** A playlist lasting `minutes`, its covers the ones the digits of `covers` name. */
function wire(id: string, name: string, songs: number, minutes: number, covers: string): WirePlaylist {
  return { playlist_id: id, name, song_count: songs, duration: minutes * 60, cover_hashes: [...covers].map(coverHash), owned: true };
}

const own = (playlist: WirePlaylist, ...editors: string[]): WirePlaylist => ({ ...playlist, editors: editors.map(memberNamed) });
const sharedBy = (owner: string, playlist: WirePlaylist): WirePlaylist => ({ ...playlist, owned: false, owner_display_name: owner });

/** The mockup's playlists and members. */
const mockup = (): WireList => ({
  yours: [
    own(wire('sunday', 'Sunday dub', 24, 98, 'adbe'), 'Ana', 'Rob'),
    own(wire('kitchen', 'Kitchen ska', 41, 122, 'f')),
    own(wire('road', 'Road trip to Homer', 63, 231, 'cefd'), 'June')
  ],
  shared: [
    sharedBy('Ana', wire('lovers', 'Lovers rock for Mara', 18, 69, 'b')),
    sharedBy('Rob', wire('rob', 'Rob’s deep cuts', 112, 460, 'dacf'))
  ],
  members: ['Ana', 'June', 'Mara', 'Rob', 'Tomas'].map(memberNamed)
});

interface Served extends Answering {
  /** The `list_playlists` requests so far. */
  reads: number;
  /** Every `set_playlist_editors` body the page sent, in order. */
  sets: { playlist_id: string; user_ids: string[] }[];
  /** Every playlist the page asked to leave, in order. */
  leaves: string[];
}

/** Answers the page's operations and pictures in `context` over `list`. */
async function serve(context: BrowserContext, list: WireList): Promise<Served> {
  const served: Served = { reads: 0, sets: [], leaves: [], refuse: null, hold: null };
  await context.route('**/api/v1/get_me', (route) => route.fulfill(json({ display_name: 'Geoff', admin: false })));
  await context.route('**/api/v1/list_playlists', (route) => {
    served.reads += 1;
    return route.fulfill(json(list));
  });
  await answerWrite<Served['sets'][number]>(
    context,
    'set_playlist_editors',
    served,
    (body) => void served.sets.push(body),
    (body) => {
      const playlist = list.yours.find((p) => p.playlist_id === body.playlist_id);
      if (playlist !== undefined) playlist.editors = list.members.filter((m) => body.user_ids.includes(m.user_id));
    }
  );
  await answerWrite<{ playlist_id: string }>(
    context,
    'leave_playlist',
    served,
    (body) => void served.leaves.push(body.playlist_id),
    (body) => {
      list.shared = list.shared.filter((p) => p.playlist_id !== body.playlist_id);
    }
  );
  await answerCovers(context);
  return served;
}

const openPage = (kit: Kit, context: BrowserContext, viewport: { width: number; height: number }, kind: 'admin' | 'member' = 'member') =>
  openAs(kit, context, kind, 'playlists', 'Playlists', viewport);

const rowOf = (page: Page, name: string) => page.locator('main ul.list > li').filter({ has: page.getByText(name, { exact: true }) });
const boxOf = (scope: Locator, name: string) => scope.getByRole('checkbox', { name, exact: true });

/** Each section's rows, by its heading: a row's name, meta line, and who can edit it. */
const linesOf = (page: Page) =>
  page.locator('main section').evaluateAll((sections) =>
    sections.map((section) => [
      section.querySelector('h2')?.textContent?.trim(),
      ...[...section.querySelectorAll('ul.list > li')].map((row) => [...row.querySelectorAll(':scope > .list-col-grow p')].map((p) => p.textContent?.trim()))
    ])
  );

/** The names checked in an open form, in order. */
const checkedIn = (row: Locator) =>
  row.locator('label:has(:checked)').allTextContents().then((all) => all.map((t) => t.trim()));

/** How many dialogs stand open; a closed one fades out and would still match by its role. */
const openDialogs = (page: Page) => page.locator('dialog[open]').count();

const NBSP = '\u00a0';
const YOURS_LINES = [
  ['Sunday dub', `24 songs, 1${NBSP}hr${NBSP}38${NBSP}min`, 'Ana and Rob can also edit this playlist.'],
  ['Kitchen ska', `41 songs, 2${NBSP}hr${NBSP}2${NBSP}min`, 'Only you can edit this playlist.'],
  ['Road trip to Homer', `63 songs, 3${NBSP}hr${NBSP}51${NBSP}min`, 'June can also edit this playlist.']
];
const SHARED_LINES = [
  ['Lovers rock for Mara', `18 songs, 1${NBSP}hr${NBSP}9${NBSP}min`, 'Ana’s playlist. You can edit it.'],
  ['Rob’s deep cuts', `112 songs, 7${NBSP}hr${NBSP}40${NBSP}min`, 'Rob’s playlist. You can edit it.']
];
const SCENE_LINES = [
  ['Your playlists', ...YOURS_LINES],
  ['Shared with you', ...SHARED_LINES]
];
const HINT = 'Editors can add, remove, and reorder songs in their music app. Only you can rename or delete the playlist or change who can edit it.';
const LEAVE_QUESTION = 'Leave Lovers rock for Mara? You can’t edit it again unless Ana adds you.';

/** Opens `name`'s editors panel through its action. */
async function openPanel(page: Page, name: string): Promise<Locator> {
  await action(page, `Who can edit ${name}`).click();
  const row = rowOf(page, name);
  await row.locator('form').waitFor();
  return row;
}

/** A scene's steps once the page has loaded, and whether it then shows what the mockup does. */
interface Scene {
  name: string;
  night?: boolean;
  /** True to take a second screenshot at night, named `<scene>-night`. */
  nightToo?: boolean;
  /** True to leave every operation to the real server. */
  real?: boolean;
  widths?: number[];
  /** What the page is served, when it is not {@link mockup}. */
  list?: () => WireList;
  arrange(page: Page): Promise<{ ok: boolean; detail: string }>;
}

const whoScene = async (page: Page) => {
  const row = await openPanel(page, 'Sunday dub');
  const before = await checkedIn(row);
  await boxOf(row, 'Mara').check();
  const group = row.getByRole('group', { name: 'Who can edit Sunday dub', exact: true });
  const described = await group.evaluate((el) => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent?.trim());
  const answers = (await group.locator('label').allTextContents()).map((t) => t.trim());
  const after = await checkedIn(row);
  const buttons = (await row.locator('form button').allTextContents()).map((t) => t.trim());
  const expanded = await action(page, 'Who can edit Sunday dub').getAttribute('aria-expanded');
  const ink = await resolvedColor(group, 'var(--ink-primary)');
  const box = await boxOf(row, 'Ana').evaluate((el) => getComputedStyle(el).borderTopColor);
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
  return {
    ok:
      same(before, ['Ana', 'Rob']) &&
      same(after, ['Ana', 'Mara', 'Rob']) &&
      same(answers, ['Ana', 'June', 'Mara', 'Rob', 'Tomas']) &&
      described === HINT &&
      same(buttons, ['Save', 'Cancel']) &&
      expanded === 'true' &&
      box === ink,
    detail: `checked ${JSON.stringify(before)}, then ${JSON.stringify(after)} of ${JSON.stringify(answers)}; hint ${JSON.stringify(described)}; buttons ${JSON.stringify(buttons)}; expanded ${expanded}; a checked box's border ${box}, ink ${ink}`
  };
};

const SCENES: Scene[] = [
  {
    name: 'playlists',
    nightToo: true,
    async arrange(page) {
      const lines = await linesOf(page);
      const settled = await imagesLoaded(page);
      const pictures = await page.locator('main .thumb').evaluateAll((all) =>
        all.map((el) => {
          const images = el instanceof HTMLImageElement ? [el] : [...el.querySelectorAll('img')];
          return { loaded: images.filter((img) => img.naturalWidth > 0).length, side: [el.getBoundingClientRect().width, el.getBoundingClientRect().height] };
        })
      );
      return {
        ok: same(lines, SCENE_LINES) && settled && same(pictures.map((p) => p.loaded), [4, 1, 4, 1, 4]) && pictures.every((p) => same(p.side, [56, 56])),
        detail: `sections ${JSON.stringify(lines)}; pictures ${JSON.stringify(pictures)}; all loaded ${settled}`
      };
    }
  },
  { name: 'playlists-who', arrange: whoScene },
  { name: 'playlists-who-night', night: true, widths: [1280], arrange: whoScene },
  {
    name: 'playlists-saved',
    async arrange(page) {
      const row = await openPanel(page, 'Sunday dub');
      await boxOf(row, 'Mara').check();
      await press(row, 'Save');
      const shown = await reported(page, 'Ana, Mara, and Rob can now edit Sunday dub.');
      const line = (await linesOf(page))[0][1]?.[2];
      await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      return { ok: shown && line === 'Ana, Mara, and Rob can also edit this playlist.', detail: `alert shown ${shown}; the row's line ${JSON.stringify(line)}` };
    }
  },
  {
    name: 'playlists-leave',
    async arrange(page) {
      await action(page, 'Leave Lovers rock for Mara').click();
      const dialog = page.getByRole('alertdialog', { name: LEAVE_QUESTION, exact: true });
      const shown = await appears(dialog);
      const buttons = (await dialog.locator('button').allTextContents()).map((t) => t.trim());
      const cancel = await focused(dialog.getByRole('button', { name: 'Cancel', exact: true }));
      const layer = await dialog.evaluate((el) => {
        const { x, y, width, height } = el.getBoundingClientRect();
        return x === 0 && y === 0 && width === innerWidth && height === innerHeight;
      });
      return {
        ok: shown && same(buttons, ['Cancel', 'Leave playlist']) && cancel && layer,
        detail: `dialog named by its question ${shown}; buttons ${JSON.stringify(buttons)}; Cancel focused ${cancel}; its layer covers the screen ${layer}`
      };
    }
  },
  {
    name: 'playlists-alone',
    list: () => ({ ...mockup(), shared: [], members: [] }),
    async arrange(page) {
      await action(page, 'Who can edit Sunday dub').click();
      const row = rowOf(page, 'Sunday dub');
      const said = await appears(row.getByText('There are no other members yet.', { exact: true }));
      const head = await row.locator('p').filter({ hasText: /^Who can edit Sunday dub$/ }).count();
      const forms = await page.locator('main form').count();
      const none = await page.getByText('No one has shared a playlist with you yet.', { exact: true }).count();
      return { ok: said && head === 1 && forms === 0 && none === 1, detail: `line shown ${said}; heading ${head}; forms ${forms}; nothing-shared line ${none}` };
    }
  },
  {
    name: 'playlists-empty',
    real: true,
    async arrange(page) {
      const text = await page.locator('main section p').allTextContents();
      const lists = await page.locator('main ul').count();
      return {
        ok: same(text, ['You don’t have any playlists yet.', 'Playlists you make in a music app appear here.', 'No one has shared a playlist with you yet.']) && lists === 0,
        detail: `lines ${JSON.stringify(text)}; lists ${lists}`
      };
    }
  }
];

/**
 * The page's rows. Each scene row holds the mockup's words and shape at
 * one width; the rest hold what the page does:
 *
 * - `playlists/editors-save-as-one`: Save sends one request with the whole
 *   list however many boxes changed, closes the panel, reports it, and
 *   puts focus on the row's action; so does a save that names no one.
 * - `playlists/leave-asks-first`: Leave sends nothing until confirmed, and
 *   Cancel and Escape put focus back; confirming sends one request, drops
 *   the row, and moves focus to the section's heading.
 * - `playlists/save-refused`: a busy server's refusal shows in the form
 *   and keeps the choice; a chosen member who has gone leaves the answers,
 *   and the next save goes through; with no member left, focus goes to the
 *   row's action; a playlist gone from view never reads as a member.
 * - `playlists/leave-refused`: a refused leave says so, keeps the row, and
 *   puts focus back on its action.
 * - `playlists/session-ended`: either write after the session ended offers
 *   a sign-in and goes through on Try again.
 * - `playlists/in-flight`: until a save is answered, the form's controls
 *   and the row's action do nothing; nor does a second Leave.
 * - `playlists/draft`: closing the panel with its action keeps the choice,
 *   and Cancel drops it and puts focus back.
 * - `playlists/keyboard`: each answer is a tab stop that Space checks, its
 *   ring is drawn inside the frame, and Enter saves, with focus on Save
 *   until the answer.
 * - `playlists/narrow`: at 320px nothing scrolls sideways, every control
 *   is 44px, the answers take one column, and each icon keeps its action's
 *   name; at 1280px they take two, an odd last one spanning both.
 * - `playlists/long-names`: at 320px a long name with no spaces wraps in
 *   the panel, the alert, and the dialog.
 * - `playlists/covers-and-lengths`: the square for no cover, one, three,
 *   and four, the grid's four quarters equal; and a length's words.
 * - `playlists/real-server`: the admin names the member an editor in the
 *   real store, a reload keeps it, and the member sees the playlist and
 *   leaves it.
 */
export async function playlistsRows(kit: Kit): Promise<void> {
  for (const scene of SCENES) {
    for (const width of scene.widths ?? WIDTHS) {
      const name = `${scene.name}-${width}`;
      await guardedRow(kit, `playlists/${name}`, async (context) => {
        if (!scene.real) await serve(context, (scene.list ?? mockup)());
        const { page, ready } = await openPage(kit, context, { width, height: 1400 });
        await page.emulateMedia({ colorScheme: scene.night ? 'dark' : 'light' });
        const { ok, detail } = await scene.arrange(page);
        await captureScene(page, SCENE_DIR, name);
        if (scene.nightToo) {
          await page.emulateMedia({ colorScheme: 'dark' });
          await captureScene(page, SCENE_DIR, `${scene.name}-night-${width}`);
        }
        return { fixture: ready, property: ok, detail };
      });
    }
  }

  /** A row over the mockup's playlists at the desktop width. */
  const row = (id: string, body: (page: Page, served: Served, list: WireList) => Promise<Omit<RowResult, 'id' | 'fixture'> & { fixture?: boolean }>) =>
    guardedRow(kit, id, async (context) => {
      const list = mockup();
      const served = await serve(context, list);
      const { page, ready } = await openPage(kit, context, DESKTOP);
      const got = await body(page, served, list);
      return { ...got, fixture: ready && (got.fixture ?? true) };
    });

  /** A row that refuses writes, on an untracked page, since Chromium logs each refusal as a console error. */
  const refusedRow = (id: string, body: (page: Page, served: Served, list: WireList) => Promise<Omit<RowResult, 'id'>>) =>
    guardedRow(kit, id, async (context) => {
      const list = mockup();
      const served = await serve(context, list);
      await kit.signIn(context, 'member');
      const page = await context.newPage();
      await page.goto(new URL('playlists', kit.base).href);
      const ready = await appears(rowOf(page, 'Sunday dub'));
      const got = await body(page, served, list);
      return { ...got, fixture: ready && got.fixture };
    });

  /** Whether the page has settled with no request to come. */
  const beat = (page: Page) => page.waitForTimeout(250);

  await row('playlists/editors-save-as-one', async (page, served) => {
    const first = await openPanel(page, 'Sunday dub');
    await boxOf(first, 'Tomas').check();
    await boxOf(first, 'June').check();
    await boxOf(first, 'Ana').uncheck();
    await press(first, 'Save');
    await reported(page, 'can now edit');
    await beat(page);
    const spoken = await politeAnnouncement(page);
    const named = {
      sets: [...served.sets],
      alerts: await alertText(page),
      forms: await page.locator('main form').count(),
      focused: await focused(action(page, 'Who can edit Sunday dub')),
      line: await rowOf(page, 'Sunday dub').locator('p').nth(2).textContent()
    };
    const second = await openPanel(page, 'Sunday dub');
    const kept = await checkedIn(second);
    for (const name of kept) await boxOf(second, name).uncheck();
    await press(second, 'Save');
    await reported(page, 'Only you can edit');
    await beat(page);
    const none = {
      sets: served.sets.slice(1),
      alerts: await alertText(page),
      focused: await focused(action(page, 'Who can edit Sunday dub')),
      line: await rowOf(page, 'Sunday dub').locator('p').nth(2).textContent()
    };
    return {
      property:
        same(named, {
          sets: [{ playlist_id: 'sunday', user_ids: ['june', 'rob', 'tomas'] }],
          alerts: ['June, Rob, and Tomas can now edit Sunday dub.'],
          forms: 0,
          focused: true,
          line: 'June, Rob, and Tomas can also edit this playlist.'
        }) &&
        spoken === 'June, Rob, and Tomas can now edit Sunday dub.' &&
        same(kept, ['June', 'Rob', 'Tomas']) &&
        same(none, { sets: [{ playlist_id: 'sunday', user_ids: [] }], alerts: ['Only you can edit Sunday dub now.'], focused: true, line: 'Only you can edit this playlist.' }) &&
        served.reads === 1,
      detail: `three changes ${JSON.stringify(named)}, announced ${JSON.stringify(spoken)}; reopened with ${JSON.stringify(kept)}; none named ${JSON.stringify(none)}; reads ${served.reads}`
    };
  });

  await row('playlists/leave-asks-first', async (page, served) => {
    const leave = action(page, 'Leave Lovers rock for Mara');
    const dialog = page.getByRole('alertdialog', { name: LEAVE_QUESTION, exact: true });
    const back: boolean[] = [];
    for (const dismiss of [() => dialog.getByRole('button', { name: 'Cancel', exact: true }).click(), () => page.keyboard.press('Escape')]) {
      await leave.click();
      await dialog.waitFor();
      await dismiss();
      await dialog.waitFor({ state: 'hidden' });
      back.push(await focused(leave));
    }
    await beat(page);
    const unsent = served.leaves.length;
    await leave.click();
    await dialog.getByRole('button', { name: 'Leave playlist', exact: true }).click();
    const said = await reported(page, 'You left Lovers rock for Mara.');
    await beat(page);
    const after = {
      leaves: served.leaves,
      rows: (await linesOf(page))[1].length - 1,
      focused: await focused(page.getByRole('heading', { name: 'Shared with you', exact: true })),
      dialogs: await openDialogs(page)
    };
    return {
      property: same(back, [true, true]) && unsent === 0 && said && same(after, { leaves: ['lovers'], rows: 1, focused: true, dialogs: 0 }),
      detail: `focus back after Cancel and Escape ${JSON.stringify(back)}; sent before confirming ${unsent}; reported ${said}; then ${JSON.stringify(after)}`
    };
  });

  await refusedRow('playlists/save-refused', async (page, served, list) => {
    const form = await openPanel(page, 'Sunday dub');
    await boxOf(form, 'Tomas').check();
    served.refuse = { status: 503, code: 'unavailable' };
    await press(form, 'Save');
    const busy = await appears(form.locator('.alert.alert-warning').filter({ hasText: API_REFUSALS.unavailable }));
    const kept = await checkedIn(form);
    list.members = list.members.filter((m) => m.user_id !== 'tomas' && m.user_id !== 'ana');
    served.refuse = { status: 400, code: 'invalid_request', detail: 'unknown_member' };
    await press(form, 'Save');
    const unknown = await appears(form.locator('.alert').filter({ hasText: API_DETAILS.unknown_member }));
    const left = { answers: (await form.locator('form label').allTextContents()).map((t) => t.trim()), checked: await checkedIn(form), line: await form.locator('p').nth(2).textContent() };
    served.refuse = { status: 404, code: 'not_found' };
    await press(form, 'Save');
    const gone = await appears(form.locator('.alert').filter({ hasText: API_REFUSALS.invalid_request }));
    await boxOf(form, 'June').check();
    const cleared = (await form.locator('.alert').count()) === 0;
    served.refuse = null;
    await press(form, 'Save');
    const saved = await reported(page, 'June and Rob can now edit Sunday dub.');
    list.members = [];
    served.refuse = { status: 400, code: 'invalid_request', detail: 'unknown_member' };
    await press(await openPanel(page, 'Sunday dub'), 'Save');
    const alone = await appears(form.getByText('There are no other members yet.', { exact: true }));
    const held = await focused(action(page, 'Who can edit Sunday dub'));
    return {
      fixture: served.sets.length === 5,
      property:
        busy &&
        same(kept, ['Ana', 'Rob', 'Tomas']) &&
        unknown &&
        same(left, { answers: ['June', 'Mara', 'Rob'], checked: ['Rob'], line: 'Rob can also edit this playlist.' }) &&
        gone &&
        cleared &&
        saved &&
        same(served.sets.at(-2)?.user_ids, ['june', 'rob']) &&
        alone &&
        held,
      detail: `writes ${JSON.stringify(served.sets)}; busy line ${busy}, kept ${JSON.stringify(kept)}; unknown member ${unknown}, then ${JSON.stringify(left)}; a playlist out of view ${gone}, its line gone on choosing ${cleared}; saved ${saved}; the last member gone ${alone}, focus on the action ${held}`
    };
  });

  /** Confirms leaving `Lovers rock for Mara`. */
  const confirmLeave = async (page: Page) => {
    await action(page, 'Leave Lovers rock for Mara').click();
    await action(page, 'Leave playlist').click();
  };

  await refusedRow('playlists/leave-refused', async (page, served) => {
    served.refuse = { status: 404, code: 'not_found' };
    await confirmLeave(page);
    const said = await appears(page.locator('main .alert').filter({ hasText: API_REFUSALS.invalid_request }));
    const after = { rows: await rowOf(page, 'Lovers rock for Mara').count(), focused: await focused(action(page, 'Leave Lovers rock for Mara')), leaves: served.leaves };
    return { fixture: true, property: said && same(after, { rows: 1, focused: true, leaves: ['lovers'] }), detail: `line shown ${said}; then ${JSON.stringify(after)}` };
  });

  await refusedRow('playlists/session-ended', async (page, served) => {
    const ended = { status: 401, code: 'unauthenticated' };
    const alert = page.locator('main .alert').filter({ hasText: API_REFUSALS.unauthenticated });
    const signIn = () => alert.locator('a').evaluateAll((all) => all.map((a) => [(a as HTMLAnchorElement).pathname.endsWith('/login'), (a as HTMLAnchorElement).target]));
    const form = await openPanel(page, 'Kitchen ska');
    await boxOf(form, 'Mara').check();
    served.refuse = ended;
    await press(form, 'Save');
    const saveSaid = await appears(alert);
    const save = { link: await signIn(), kept: await checkedIn(form) };
    served.refuse = null;
    await press(form, RETRY_CONTROL);
    const saved = await reported(page, 'Mara can now edit Kitchen ska.');
    const back = await focused(action(page, 'Who can edit Kitchen ska'));
    served.refuse = ended;
    await confirmLeave(page);
    const leaveSaid = await appears(alert);
    const leaveLink = await signIn();
    // Another row's Leave, pressed and cancelled, takes neither the retry nor its focus.
    await action(page, 'Leave Rob’s deep cuts').click();
    await page.locator('dialog[open]').getByRole('button', { name: 'Cancel', exact: true }).click();
    served.refuse = null;
    await action(page, RETRY_CONTROL).click();
    const left = await reported(page, 'You left Lovers rock for Mara.');
    const heading = await focused(page.getByRole('heading', { name: 'Shared with you', exact: true }));
    return {
      fixture: served.sets.length === 2 && served.leaves.length === 2,
      property: saveSaid && same(save, { link: [[true, '_blank']], kept: ['Mara'] }) && saved && back && leaveSaid && same(leaveLink, [[true, '_blank']]) && left && heading,
      detail: `on Save ${saveSaid} ${JSON.stringify(save)}, saved on Try again ${saved}, focus back ${back}; on Leave ${leaveSaid} ${JSON.stringify(leaveLink)}, left on Try again ${left}, heading focused ${heading}`
    };
  });

  await row('playlists/in-flight', async (page, served) => {
    /** Holds the next writes until the returned function runs. */
    const hold = (): (() => void) => {
      const { promise, resolve } = Promise.withResolvers<void>();
      served.hold = promise;
      return resolve;
    };
    const form = await openPanel(page, 'Sunday dub');
    await boxOf(form, 'Mara').check();
    const releaseSave = hold();
    await press(form, 'Save');
    const held = await appears(form.locator('button[type="submit"][aria-disabled="true"]'));
    // Dispatched, since Playwright waits for an `aria-disabled` control to turn enabled.
    for (const name of ['Cancel', 'Save']) await form.getByRole('button', { name, exact: true }).dispatchEvent('click');
    await action(page, 'Who can edit Sunday dub').dispatchEvent('click');
    await beat(page);
    const during = { forms: await page.locator('main form').count(), enabled: await form.locator('input:enabled').count(), sets: served.sets.length };
    releaseSave();
    const saved = await reported(page, 'Ana, Mara, and Rob can now edit Sunday dub.');
    const releaseLeave = hold();
    await confirmLeave(page);
    await appears(page.locator('button[aria-disabled="true"]').first());
    await action(page, 'Leave Rob’s deep cuts').dispatchEvent('click');
    await beat(page);
    const asked = await openDialogs(page);
    releaseLeave();
    const left = await reported(page, 'You left Lovers rock for Mara.');
    return {
      fixture: held,
      property: same(during, { forms: 1, enabled: 0, sets: 1 }) && saved && asked === 0 && left && same(served.leaves, ['lovers']),
      detail: `while held ${JSON.stringify(during)}; saved ${saved}; a second Leave asked ${asked}; left ${left}, leaves ${JSON.stringify(served.leaves)}`
    };
  });

  await row('playlists/draft', async (page, served) => {
    const form = await openPanel(page, 'Kitchen ska');
    await boxOf(form, 'June').check();
    await action(page, 'Who can edit Kitchen ska').click();
    const closed = await page.locator('main form').count();
    await openPanel(page, 'Kitchen ska');
    const kept = await checkedIn(form);
    await press(form, 'Cancel');
    const back = await focused(action(page, 'Who can edit Kitchen ska'));
    await openPanel(page, 'Kitchen ska');
    const dropped = await checkedIn(form);
    return {
      property: closed === 0 && same(kept, ['June']) && back && dropped.length === 0 && served.sets.length === 0,
      detail: `forms once closed ${closed}; reopened with ${JSON.stringify(kept)}; focus back after Cancel ${back}; then ${JSON.stringify(dropped)}; writes ${served.sets.length}`
    };
  });

  await row('playlists/keyboard', async (page, served) => {
    const form = await openPanel(page, 'Kitchen ska');
    const stops: string[] = [];
    for (let i = 0; i < 5; i++) {
      await page.keyboard.press('Tab');
      stops.push(await page.evaluate(() => document.activeElement?.closest('label')?.textContent?.trim() ?? ''));
    }
    const ring = await boxOf(form, 'Tomas').evaluate((el) => {
      const label = getComputedStyle(el.closest('label') as Element);
      return { label: `${label.outlineStyle} ${label.outlineWidth} ${label.outlineOffset}`, box: getComputedStyle(el).outlineStyle };
    });
    await page.keyboard.press('Space');
    const { promise, resolve: release } = Promise.withResolvers<void>();
    served.hold = promise;
    await page.keyboard.press('Enter');
    const waiting = (await appears(form.locator('button[type="submit"][aria-disabled="true"]'))) && (await focused(form.getByRole('button', { name: 'Save', exact: true })));
    release();
    const saved = await reported(page, 'Tomas can now edit Kitchen ska.');
    const back = await focused(action(page, 'Who can edit Kitchen ska'));
    return {
      property: same(stops, ['Ana', 'June', 'Mara', 'Rob', 'Tomas']) && same(ring, { label: 'solid 2px -3px', box: 'none' }) && waiting && saved && back && served.sets.length === 1,
      detail: `tab stops ${JSON.stringify(stops)}; ring ${JSON.stringify(ring)}; focus on Save while it is sent ${waiting}; saved by Enter ${saved}, focus back ${back}, writes ${served.sets.length}`
    };
  });

  await row('playlists/narrow', async (page) => {
    const form = await openPanel(page, 'Sunday dub');
    const lefts = async () =>
      form.locator('.choice').evaluateAll((all) => {
        const frame = all[0].closest('.choice-group')?.getBoundingClientRect();
        return { columns: new Set(all.map((el) => Math.round(el.getBoundingClientRect().left))).size, last: Math.round((all.at(-1)?.getBoundingClientRect().width ?? 0) - (frame?.width ?? 0)) };
      });
    const wide = await lefts();
    await page.setViewportSize({ width: 320, height: 900 });
    const slim = await lefts();
    const sizes = await page.locator('main section :is(button, .choice)').evaluateAll((all) => all.map((el) => [Math.round(el.getBoundingClientRect().width), Math.round(el.getBoundingClientRect().height)]));
    const width = await page.evaluate(() => document.documentElement.scrollWidth);
    const drawn = (name: string) => action(page, name).evaluate((el) => [...el.querySelectorAll('svg')].filter((svg) => svg.getBoundingClientRect().width > 0).length);
    const icons = [await drawn('Who can edit Kitchen ska'), await drawn('Leave Rob’s deep cuts')];
    return {
      // The last answer is the frame less its two 2px borders, plus the 1px the grid runs past it.
      property: same(wide, { columns: 2, last: -3 }) && slim.columns === 1 && width === 320 && sizes.length === 12 && sizes.every(([w, h]) => w >= 44 && h >= 44) && same(icons, [1, 1]),
      detail: `at 1280 ${JSON.stringify(wide)}; at 320 ${JSON.stringify(slim)}, page width ${width}; controls ${JSON.stringify(sizes)}; icons drawn ${JSON.stringify(icons)}`
    };
  });

  await guardedRow(kit, 'playlists/long-names', async (context) => {
    const long = 'Kitchen_ska_and_rocksteady_favourites_2026_volume_two';
    await serve(context, { yours: [own(wire('mine', long, 1, 4, ''))], shared: [sharedBy('Ana', wire('theirs', `${long}_shared`, 1, 4, ''))], members: [memberNamed(`${long}_member`)] });
    const { page, ready } = await openPage(kit, context, { width: 320, height: 900 });
    /** How far the widest text or box in `scope` reaches past the screen's end or its own scroller's. */
    const over = (scope: Locator) => scope.evaluate((el) => Math.max(0, document.documentElement.scrollWidth - innerWidth, el.scrollWidth - el.clientWidth));
    const form = await openPanel(page, long);
    const panel = await over(form.locator('form'));
    await form.getByRole('checkbox').check();
    await press(form, 'Save');
    const saved = await reported(page, `can now edit ${long}.`);
    const alert = await over(page.locator('main .alert'));
    await action(page, `Leave ${long}_shared`).click();
    const box = page.locator('dialog[open] .modal-box');
    const asked = await appears(box);
    const dialog = await over(box);
    return {
      fixture: ready && saved && asked,
      property: same([panel, alert, dialog], [0, 0, 0]),
      detail: `px past the edge: panel ${panel}, alert ${alert}, dialog ${dialog}`
    };
  });

  await guardedRow(kit, 'playlists/covers-and-lengths', async (context) => {
    const seconds = (id: string, songs: number, duration: number, covers: string) => own({ ...wire(id, id, songs, 0, covers), duration });
    await serve(context, {
      yours: [seconds('none', 0, 0, ''), seconds('one', 1, 20, 'a'), seconds('three', 3, 2280, 'abc'), seconds('four', 9, 7170, 'abcd'), seconds('long', 2, 3600, 'ab')],
      shared: [],
      members: []
    });
    const { page, ready } = await openPage(kit, context, DESKTOP);
    await appears(page.locator('main .mosaic'));
    const metas = (await linesOf(page))[0].slice(1).map((lines) => lines?.[1]);
    const squares = await page.locator('main .thumb').evaluateAll((all) =>
      all.map((el) => (el.classList.contains('mosaic') ? [...el.querySelectorAll('img')].map((img) => `${img.getBoundingClientRect().width}x${img.getBoundingClientRect().height}`) : el.classList.contains('blank') ? 'blank' : 'whole'))
    );
    return {
      fixture: ready,
      property:
        same(metas, [`0 songs, 0${NBSP}min`, `1 song, 1${NBSP}min`, `3 songs, 38${NBSP}min`, `9 songs, 2${NBSP}hr`, `2 songs, 1${NBSP}hr`]) &&
        same(squares, ['blank', 'whole', 'whole', ['26x26', '26x26', '26x26', '26x26'], 'whole']),
      detail: `meta lines ${JSON.stringify(metas)}; squares ${JSON.stringify(squares)}`
    };
  });

  await guardedRow(kit, 'playlists/real-server', async (context) => {
    const { page, ready } = await openPage(kit, context, DESKTOP, 'admin');
    const before = (await linesOf(page))[0];
    const form = await openPanel(page, 'Fixture playlist');
    await boxOf(form, 'Fixture Member').check();
    await press(form, 'Save');
    const saved = await reported(page, 'Fixture Member can now edit Fixture playlist.');
    await page.reload({ waitUntil: 'load' });
    const kept = await appears(page.getByText('Fixture Member can also edit this playlist.', { exact: true }));
    const other = await kit.browser.newContext();
    try {
      const { page: theirs } = await openPage(kit, other, DESKTOP);
      const shared = (await linesOf(theirs))[1];
      await action(theirs, 'Leave Fixture playlist').click();
      await action(theirs, 'Leave playlist').click();
      const left = await reported(theirs, 'You left Fixture playlist.');
      await page.reload({ waitUntil: 'load' });
      const gone = await appears(page.getByText('Only you can edit this playlist.', { exact: true }));
      return {
        fixture: ready,
        property:
          same(before, ['Your playlists', ['Fixture playlist', `3 songs, 5${NBSP}min`, 'Only you can edit this playlist.']]) &&
          saved &&
          kept &&
          same(shared, ['Shared with you', ['Fixture playlist', `3 songs, 5${NBSP}min`, 'Fixture <Admin>’s playlist. You can edit it.']]) &&
          left &&
          gone,
        detail: `the admin's ${JSON.stringify(before)}; saved ${saved}, there after a reload ${kept}; the member's ${JSON.stringify(shared)}; left ${left}, gone from the admin's ${gone}`
      };
    } finally {
      await other.close();
    }
  });
}
