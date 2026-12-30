/**
 * The picture rows and capture states of an accepted upload's row.
 *
 * Every scene and every row but `pictures/real-server` stands up over
 * fixture files and reaches only the sign-in, the page's document, and
 * its bundle for real. The upload list and each `get_submission` answer
 * from the `matched` journey (`fixtures/list_submissions/matched*.json`),
 * kept to the submissions a scene names: Millie Small's album, which is
 * matching at the first read and accepted at the second, and Lee
 * "Scratch" Perry's unlisted album beside it. The four picture operations
 * answer from `fixtures/<operation>/`, and the pictures route serves an
 * image generated here, since no stored picture exists for a fixture.
 * `pictures/real-server` intercepts nothing.
 */
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { crc32, deflateSync } from 'node:zlib';
import type { BrowserContext, Page, Request, Route } from 'playwright';
import { API_DETAILS, OPENS_IN_NEW_TAB } from '../../src/lib/copy/deck.ts';
import { PICKER, ROW_PICTURES } from '../../src/lib/copy/pictures.ts';
import { READY, STATUS_LINES, UPLOAD_TITLE } from '../../src/lib/copy/upload.ts';
import { guardedRow, showsHeading, type Kit, type PageCapture, type RowResult } from './rows.ts';
import { decodableFlac } from './upload.ts';

/** How long a step has to show what it waits for. */
const WAIT_MS = 10_000;

/**
 * How long the accepted read takes to arrive: the page reads the list
 * again on a 3-second beat, and the journey moves on at that read.
 */
const ACCEPT_MS = 15_000;

/** How long a real upload has to be accepted and its cover found. */
const REAL_MS = 45_000;

/** The journey's submissions, by the number in their id. */
const MILLIE = '5d0c0000000000000000000000000005';
const PERRY = '5d0c0000000000000000000000000006';

/** Each submission's `get_submission` fixtures, before and after the journey moves on. */
const READS: Record<string, { before: string; after: string }> = {
  [MILLIE]: { before: 'millie-matching', after: 'millie-matching-after' },
  [PERRY]: { before: 'perry-unlisted-checking', after: 'perry-unlisted-checking-after' }
};

/** The artist ids the fixtures carry (`fixtures/get_submission_pictures/*.json`). */
const MILLIE_ARTIST = 'c60f75f504c3acb1465faa029154c407';

/** The candidate ids the picker fixtures carry (`fixtures/search_pictures/*.json`). */
const DEEZER_CANDIDATE = 'J4NPLMDAEY65KOAA3MIRTIW5DU';

/** The hashes a changed photo takes (`fixtures/set_picture`, `fixtures/upload_picture`). */
const DEEZER_HASH = 'fe7dc94a2cc821c462b77038829d66e7c04a3764005a18be71eb3e7deef92a3e';
const UPLOADED_HASH = '7d7c78bd66f2e47ccc4fc308f23601c7ebc4b8c5fe1b69543ae56512d10c62bb';

/** The credit link the in-use photo carries (`fixtures/get_submission_pictures/millie-found.json`). */
const COMMONS_URL = 'https://commons.wikimedia.org/wiki/File:Millie_Small_(1964).jpg';

type Search = Record<string, string | 'hold' | Promise<string>>;

/** What a scene or a row answers the picture operations with. */
interface Answers {
  /** The `get_submission_pictures` fixture for each submission the scene keeps, which the list is cut to. */
  pictures: Record<string, string>;
  /** The `get_submission_pictures` fixture each submission reads once a change was posted. */
  changed?: Record<string, string>;
  /** The `search_pictures` fixture each source answers with, `hold` for one that never answers, or a promise of one. */
  search?: Search;
  set?: string;
  upload?: string;
}

/** Each body the page posted to the picture operations a scene answers. */
interface Posted {
  search: Record<string, unknown>[];
  set: Record<string, unknown>[];
  upload: Record<string, unknown>[];
  /** The id of every picture the page asked the pictures route for. */
  images: string[];
}

/** The path of one fixture file of `operation`. */
function fixturePath(operation: string, name: string): string {
  return fileURLToPath(new URL(`./fixtures/${operation}/${name}.json`, import.meta.url));
}

const fixtures = new Map<string, Promise<string>>();

/** One fixture file's body, read once for the whole run. */
function fixture(operation: string, name: string): Promise<string> {
  const key = `${operation}/${name}`;
  let body = fixtures.get(key);
  if (body === undefined) {
    body = readFile(fixturePath(operation, name), 'utf8');
    fixtures.set(key, body);
  }
  return body;
}

/** The status the mount answers a fixture's body with: its error code's, else 200. */
function statusOf(body: string): number {
  const code = (JSON.parse(body) as { error?: { code?: string } }).error?.code;
  if (code === undefined) return 200;
  return code === 'invalid_request' ? 400 : code === 'not_found' ? 404 : code === 'forbidden' ? 403 : 500;
}

const posted = (request: Request): Record<string, unknown> => JSON.parse(request.postData() ?? '{}') as Record<string, unknown>;

const answerWith = (route: Route, body: string): Promise<void> =>
  route.fulfill({ status: statusOf(body), contentType: 'application/json', body });

/** One PNG chunk: its length, type, data, and CRC. */
function chunk(type: string, data: Buffer): Buffer {
  const head = Buffer.alloc(4);
  head.writeUInt32BE(data.length);
  const body = Buffer.concat([Buffer.from(type, 'ascii'), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body));
  return Buffer.concat([head, body, crc]);
}

/**
 * A `side`-pixel square PNG for `key`: two inks from the key's bytes in
 * diagonal bands, so each picture reads apart from its neighbors in a
 * capture without standing in for any real photo.
 */
function generatedImage(key: string, side = 96): Buffer {
  const seed = crc32(Buffer.from(key));
  const inks = [
    [(seed >> 16) & 0xff, (seed >> 8) & 0xff, seed & 0xff],
    [((seed >> 16) & 0xff) ^ 0x80, ((seed >> 8) & 0xff) ^ 0x60, (seed & 0xff) ^ 0x40]
  ];
  const rows: Buffer[] = [];
  for (let y = 0; y < side; y++) {
    const row = Buffer.alloc(1 + side * 3);
    for (let x = 0; x < side; x++) {
      const ink = inks[Math.floor((x + y) / Math.max(1, side / 6)) % 2];
      row.set(ink, 1 + x * 3);
    }
    rows.push(row);
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(side, 0);
  ihdr.writeUInt32BE(side, 4);
  ihdr[8] = 8;
  ihdr[9] = 2;
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(Buffer.concat(rows))),
    chunk('IEND', Buffer.alloc(0))
  ]);
}

/**
 * Answers the upload list and each `get_submission` from the matched
 * journey, cut to the submissions `answers` names, and the picture
 * operations and the pictures route as `answers` says. Nothing else is
 * intercepted.
 */
async function intercept(context: BrowserContext, answers: Answers): Promise<Posted> {
  const keep = Object.keys(answers.pictures);
  const cut = async (name: string): Promise<string> => {
    const list = JSON.parse(await fixture('list_submissions', name)) as { submissions: { submission_id: string }[] };
    return JSON.stringify({ submissions: list.submissions.filter((s) => keep.includes(s.submission_id)) });
  };
  const before = await cut('matched');
  const after = await cut('matched-after');
  const out: Posted = { search: [], set: [], upload: [], images: [] };
  let lists = 0;
  let changed = false;
  await context.route('**/api/v1/list_submissions', (route) => {
    lists += 1;
    return route.fulfill({ status: 200, contentType: 'application/json', body: lists > 1 ? after : before });
  });
  await context.route('**/api/v1/get_submission', async (route) => {
    const reads = READS[String(posted(route.request()).submission_id)];
    if (reads === undefined) return answerWith(route, JSON.stringify({ error: { code: 'not_found' } }));
    return answerWith(route, await fixture('get_submission', lists > 1 ? reads.after : reads.before));
  });
  await context.route('**/api/v1/get_submission_pictures', async (route) => {
    const id = String(posted(route.request()).submission_id);
    const name = (changed ? answers.changed?.[id] : undefined) ?? answers.pictures[id];
    if (name === undefined) return answerWith(route, JSON.stringify({ error: { code: 'not_found' } }));
    return answerWith(route, await fixture('get_submission_pictures', name));
  });
  await context.route('**/api/v1/search_pictures', async (route) => {
    const body = posted(route.request());
    out.search.push(body);
    const answer = answers.search?.[String(body.source)] ?? 'not-turned-on';
    if (answer === 'hold') return;
    const name = await answer;
    try {
      await answerWith(route, await fixture('search_pictures', name));
    } catch {
      // The page closed while a delayed answer was out; nobody waits for it.
    }
  });
  for (const [op, key] of [
    ['set_picture', 'set'],
    ['upload_picture', 'upload']
  ] as const) {
    await context.route(`**/api/v1/${op}`, async (route) => {
      out[key].push(posted(route.request()));
      const body = await fixture(op, answers[key] ?? 'too-complex');
      if (statusOf(body) === 200) changed = true;
      return answerWith(route, body);
    });
  }
  await context.route('**/pictures/**', (route) => {
    const id = new URL(route.request().url()).pathname.split('/').pop()?.replace(/\.jpg$/, '') ?? '';
    out.images.push(id);
    let body = images.get(id);
    if (body === undefined) {
      body = generatedImage(id);
      images.set(id, body);
    }
    return route.fulfill({ status: 200, contentType: 'image/png', body });
  });
  return out;
}

/** Each picture the pictures route has served, by id, generated once. */
const images = new Map<string, Buffer>();

/** The console lines a deliberate refusal draws: a source turned off, a refused image. */
const REFUSED = (text: string, url: string): boolean =>
  /\/api\/v1\/(search_pictures|upload_picture)$/.test(url) && /status of 400/.test(text);

/**
 * Signs the member in and opens the upload page outside the harness's
 * visit tracking, since a scene draws deliberate refusals; `unexpected`
 * gathers every other console error and page error, and the caller fails
 * on any.
 */
async function openPage(kit: Kit, context: BrowserContext, alsoExpected: (text: string, url: string) => boolean = REFUSED) {
  await kit.signIn(context, 'member');
  const page = await context.newPage();
  const unexpected: string[] = [];
  page.on('console', (m) => {
    if (m.type() === 'error' && !alsoExpected(m.text(), m.location().url)) unexpected.push(`${m.text()} (${m.location().url})`);
  });
  page.on('pageerror', (e) => unexpected.push(e.message));
  const response = await page.goto(new URL('upload', kit.base).href, { waitUntil: 'load' });
  const shown = await showsHeading(page, UPLOAD_TITLE);
  const status = response?.status() ?? null;
  return { page, ok: status === 200 && shown, detail: `status ${status}; heading shown ${shown}`, unexpected };
}

/** The row of submission `id`. */
const rowOf = (page: Page, id: string) => page.locator(`#upload-${id}`);

/** Whether `text` shows, exactly, inside `scope` within the wait. */
const shows = (scope: Page | ReturnType<Page['locator']>, text: string, timeout = WAIT_MS): Promise<boolean> =>
  scope
    .getByText(text, { exact: true })
    .first()
    .waitFor({ timeout })
    .then(
      () => true,
      () => false
    );

/** Opens the page over `answers` and waits for each kept submission's accepted line. */
async function openAccepted(kit: Kit, context: BrowserContext, answers: Answers) {
  const out = await intercept(context, answers);
  const opened = await openPage(kit, context);
  const lines = await Promise.all(
    Object.keys(answers.pictures).map((id) => shows(rowOf(opened.page, id), id === PERRY ? STATUS_LINES.acceptedUnlisted : STATUS_LINES.accepted, ACCEPT_MS))
  );
  const accepted = opened.ok && lines.every(Boolean);
  return { ...opened, ok: accepted, detail: `${opened.detail}; accepted ${accepted}`, posted: out };
}

/** Holds every indeterminate bar still, so the capture can settle. */
async function holdBars(page: Page): Promise<void> {
  await page.evaluate(() => {
    for (const a of document.getAnimations()) if (a.effect instanceof KeyframeEffect && a.effect.target?.matches('progress')) a.pause();
  });
}

/** Waits until every image on the page has loaded, so a capture shows the pictures. */
export async function imagesLoaded(page: Page): Promise<boolean> {
  return page
    .waitForFunction(() => Array.from(document.images).every((i) => i.complete && i.naturalWidth > 0), undefined, { timeout: WAIT_MS })
    .then(
      () => true,
      () => false
    );
}

const json = (v: unknown): string => JSON.stringify(v);

/** The picker's photo searches for Millie Small: Commons and Deezer answer, Discogs never does, Spotify is off. */
const PHOTO_SEARCH: Search = { wikimedia_commons: 'photo-commons', deezer: 'photo-deezer', discogs: 'hold' };

/** The picker's cover searches for My Boy Lollipop; Spotify is off. */
const COVER_SEARCH: Search = {
  cover_art_archive: 'cover-caa',
  files: 'cover-files',
  discogs: 'cover-discogs',
  deezer: 'cover-deezer'
};

/** A capture over `answers`: the page with its rows accepted, then `build` stands the rest up. */
function scene(id: string, answers: Answers, build: (page: Page) => Promise<{ reached: boolean; detail: string }>): PageCapture {
  return {
    id,
    async arrange(context, kit) {
      const opened = await openAccepted(kit, context, answers);
      if (!opened.ok) return opened;
      const { reached, detail } = await build(opened.page);
      const loaded = await imagesLoaded(opened.page);
      await holdBars(opened.page);
      return {
        page: opened.page,
        ok: reached && loaded && opened.unexpected.length === 0,
        detail: `${opened.detail}; ${detail}; images loaded ${loaded}; console ${json(opened.unexpected)}`
      };
    }
  };
}

/** The button of `name` in submission `id`'s row. */
const button = (page: Page, id: string, name: string) => rowOf(page, id).getByRole('button', { name, exact: true });

/** The picker heading for Millie Small's photo. */
const PHOTO_HEAD = `${PICKER.photoHeadLead}Millie Small`;

/** Opens Millie Small's photo picker from "Change photo" and waits for its heading. */
async function openPhotoPicker(page: Page): Promise<boolean> {
  await button(page, MILLIE, ROW_PICTURES.changePhoto).click();
  return shows(rowOf(page, MILLIE), PHOTO_HEAD);
}

/**
 * Picks `file` the way a member does: "Choose a picture" opens the file
 * chooser, which takes the file. A button that opens no chooser fails
 * the wait.
 */
async function chooseOwn(page: Page, file: { name: string; mimeType: string; buffer: Buffer }): Promise<void> {
  const [chooser] = await Promise.all([
    page.waitForEvent('filechooser', { timeout: WAIT_MS }),
    rowOf(page, MILLIE).getByRole('button', { name: 'Choose a picture', exact: true }).click()
  ]);
  await chooser.setFiles(file);
}

/** The picker tile whose source line reads `name`. */
const tile = (page: Page, name: string) => rowOf(page, MILLIE).locator('div.tile', { hasText: name });

/** The page's capture states, each a picture scene of the uploader mockup. */
export const picturesCaptures: PageCapture[] = [
  scene('pictures-pic-finding', { pictures: { [MILLIE]: 'millie-finding' } }, async (page) => {
    const finding = await shows(rowOf(page, MILLIE), `${ROW_PICTURES.findingLead}Millie Small`);
    const isNew = await shows(rowOf(page, MILLIE), `Millie Small${ROW_PICTURES.newTail}`);
    return { reached: finding && isNew, detail: `a new artist still looked for; finding line ${finding}; new line ${isNew}` };
  }),
  scene('pictures-pic-found', { pictures: { [MILLIE]: 'millie-found', [PERRY]: 'perry-fallback' } }, async (page) => {
    const change = await button(page, MILLIE, ROW_PICTURES.changePhoto).isVisible();
    const add = await shows(rowOf(page, PERRY), ROW_PICTURES.addPhoto);
    return { reached: change && add, detail: `a found photo beside an artist with none; change photo ${change}; add photo ${add}` };
  }),
  scene('pictures-pic-compilation', { pictures: { [MILLIE]: 'millie-compilation' } }, async (page) => {
    const count = await shows(rowOf(page, MILLIE), `14${ROW_PICTURES.compilationMiddle}9${ROW_PICTURES.compilationTail}`);
    const strip = await rowOf(page, MILLIE).getByRole('list', { name: ROW_PICTURES.photosFound }).getByRole('img').count();
    return { reached: count && strip === 9, detail: `14 new artists, 9 with photos; count line ${count}; strip ${strip}` };
  }),
  scene('pictures-pic-unlisted', { pictures: { [PERRY]: 'perry-unlisted' } }, async (page) => {
    const line = await shows(rowOf(page, PERRY), `${ROW_PICTURES.unlistedLead}Lee “Scratch” Perry${ROW_PICTURES.unlistedTail}`);
    const cover = await button(page, PERRY, ROW_PICTURES.changeCover).isVisible();
    return { reached: line && cover, detail: `unlisted music; unlisted line ${line}; change cover ${cover}` };
  }),
  scene('pictures-pick-photo', { pictures: { [MILLIE]: 'millie-found' }, search: PHOTO_SEARCH }, async (page) => {
    const opened = await openPhotoPicker(page);
    await tile(page, 'Deezer').waitFor({ timeout: WAIT_MS });
    await tile(page, 'Deezer').click();
    const still = await shows(rowOf(page, MILLIE), `${PICKER.searchingLead}Discogs`);
    const chosen = await tile(page, 'Deezer').locator('input').isChecked();
    return { reached: opened && still && chosen, detail: `the photo picker, Deezer chosen; opened ${opened}; Discogs still out ${still}; Deezer checked ${chosen}` };
  }),
  scene('pictures-pick-cover', { pictures: { [MILLIE]: 'millie-found' }, search: COVER_SEARCH }, async (page) => {
    await button(page, MILLIE, ROW_PICTURES.changeCover).click();
    const opened = await shows(rowOf(page, MILLIE), `${PICKER.coverHeadLead}My Boy Lollipop`);
    await tile(page, 'Deezer').waitFor({ timeout: WAIT_MS });
    const tiles = await rowOf(page, MILLIE).locator('div.tile').count();
    const settled = await rowOf(page, MILLIE).getByRole('status').locator('progress').waitFor({ state: 'detached', timeout: WAIT_MS }).then(() => true, () => false);
    return { reached: opened && tiles === 4 && settled, detail: `the cover picker, every source answered; opened ${opened}; tiles ${tiles}; searching done ${settled}` };
  }),
  scene('pictures-pick-none', { pictures: { [MILLIE]: 'millie-compilation' }, search: { wikimedia_commons: 'photo-fallback-only' } }, async (page) => {
    await rowOf(page, MILLIE).getByRole('link', { name: 'Joe Higgs', exact: true }).click();
    const none = await shows(rowOf(page, MILLIE), `${PICKER.noneLead}Joe Higgs${PICKER.noneTail}`);
    const keep = await button(page, MILLIE, PICKER.keepAlbum).isVisible();
    return { reached: none && keep, detail: `a photo search that found only the album cover; none line ${none}; keep album ${keep}` };
  })
];

/** A row over `answers`: the page with its rows accepted, then `body` checks the property. */
async function fixtureRow(
  kit: Kit,
  id: string,
  answers: Answers,
  body: (page: Page, out: Posted) => Promise<{ property: boolean; detail: string }>
): Promise<void> {
  await guardedRow(kit, id, async (context): Promise<Omit<RowResult, 'id'>> => {
    const opened = await openAccepted(kit, context, answers);
    if (!opened.ok) return { fixture: false, property: false, detail: `${opened.detail}; console ${json(opened.unexpected)}` };
    const { property, detail } = await body(opened.page, opened.posted);
    return {
      fixture: true,
      property: property && opened.unexpected.length === 0,
      detail: `${opened.detail}; ${detail}; console ${json(opened.unexpected)}`
    };
  });
}

/** Whether the photo thumbnail beside Millie Small's line shows the picture `hash`. */
async function thumbShows(page: Page, hash: string): Promise<boolean> {
  return rowOf(page, MILLIE)
    .locator(`img[src$="/pictures/${hash}.jpg"]`)
    .first()
    .waitFor({ timeout: WAIT_MS })
    .then(
      () => true,
      () => false
    );
}

/** Whether keyboard focus sits on the button named `name` in Millie Small's row. */
async function focusedOn(page: Page, name: string): Promise<boolean> {
  return button(page, MILLIE, name)
    .evaluate((el) => el === document.activeElement)
    .catch(() => false);
}

/** A PNG the member uploads as their own photo. */
const OWN_PHOTO = generatedImage('own-photo', 600);

/** The per-source row: Deezer's candidates show while Commons's answer is held by `commons`. */
async function resultsArrive(kit: Kit, commons: Promise<string>, release: () => void): Promise<void> {
  await fixtureRow(kit, 'pictures/results-arrive-per-source', { pictures: { [MILLIE]: 'millie-found' }, search: { ...PHOTO_SEARCH, wikimedia_commons: commons, discogs: 'not-turned-on' } }, async (page, out) => {
    const opened = await openPhotoPicker(page);
    const deezer = await tile(page, 'Deezer').waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    const commonsTile = await tile(page, 'Wikimedia Commons').count();
    const still = await shows(rowOf(page, MILLIE), `${PICKER.searchingLead}Wikimedia Commons`);
    release();
    const later = await tile(page, 'Wikimedia Commons').waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    // Each search names Millie Small's photo, and the sources are the photo sources, each once.
    const bodies = out.search.every((b) => b.kind === 'photo' && b.artist_id === MILLIE_ARTIST && b.submission_id === undefined);
    const sources = json(out.search.map((b) => b.source).sort());
    const wanted = json(['deezer', 'discogs', 'spotify', 'wikimedia_commons']);
    return {
      property: opened && deezer && commonsTile === 0 && still && later && bodies && sources === wanted,
      detail: `Deezer shown while Commons was held ${deezer}; Commons tiles then ${commonsTile}; still looking on Commons ${still}; Commons shown once released ${later}; search bodies ${json(out.search)}`
    };
  });
}

/** Every row this module reports, as `rendered_pictures_test.go` lists them. */
export async function picturesRows(kit: Kit): Promise<void> {
  // Neither change button shows on pictures the member may not change.
  await fixtureRow(kit, 'pictures/no-right-no-button', { pictures: { [MILLIE]: 'millie-no-right' } }, async (page) => {
    const isNew = await shows(rowOf(page, MILLIE), `Millie Small${ROW_PICTURES.newTail}`);
    const photo = await button(page, MILLIE, ROW_PICTURES.changePhoto).count();
    const cover = await button(page, MILLIE, ROW_PICTURES.changeCover).count();
    return { property: isNew && photo === 0 && cover === 0, detail: `can_change false on both; new line ${isNew}; change photo ${photo}; change cover ${cover}` };
  });

  // Commons is held back until Deezer's candidates show: each source's
  // answer shows as it arrives, not after the slowest.
  let release = (): void => undefined;
  const commons = new Promise<string>((resolve) => {
    release = () => resolve('photo-commons');
  });
  try {
    await resultsArrive(kit, commons, release);
  } finally {
    release();
  }

  // "Use this photo" posts the chosen candidate, the row shows the new
  // photo, and focus returns to the button that opened the picker.
  await fixtureRow(
    kit,
    'pictures/use-this',
    { pictures: { [MILLIE]: 'millie-found' }, changed: { [MILLIE]: 'millie-changed' }, search: PHOTO_SEARCH, set: 'photo-deezer' },
    async (page, out) => {
      await openPhotoPicker(page);
      await tile(page, 'Deezer').click();
      await button(page, MILLIE, PICKER.usePhoto).click();
      const shown = await thumbShows(page, DEEZER_HASH);
      const sent = out.set[0] ?? {};
      const exact = sent.kind === 'photo' && sent.artist_id === MILLIE_ARTIST && sent.candidate_id === DEEZER_CANDIDATE;
      const focus = await focusedOn(page, ROW_PICTURES.changePhoto);
      return { property: out.set.length === 1 && exact && shown && focus, detail: `set_picture bodies ${json(out.set)}; new photo shown ${shown}; focus back ${focus}` };
    }
  );

  // The member's own image goes to upload_picture, in base64, for the artist.
  await fixtureRow(
    kit,
    'pictures/upload-own',
    { pictures: { [MILLIE]: 'millie-found' }, changed: { [MILLIE]: 'millie-uploaded' }, search: PHOTO_SEARCH, upload: 'photo-uploaded' },
    async (page, out) => {
      await openPhotoPicker(page);
      await chooseOwn(page, { name: 'millie.png', mimeType: 'image/png', buffer: OWN_PHOTO });
      const shown = await thumbShows(page, UPLOADED_HASH);
      const sent = out.upload[0] ?? {};
      const exact = sent.kind === 'photo' && sent.artist_id === MILLIE_ARTIST && sent.image === OWN_PHOTO.toString('base64');
      return { property: out.upload.length === 1 && exact && shown, detail: `upload_picture posts ${out.upload.length}; body matches ${exact}; new photo shown ${shown}` };
    }
  );

  // A refused image shows the server's reason, and the picker stays open.
  await fixtureRow(kit, 'pictures/upload-refused', { pictures: { [MILLIE]: 'millie-found' }, search: PHOTO_SEARCH, upload: 'too-complex' }, async (page, out) => {
    await openPhotoPicker(page);
    const choose = rowOf(page, MILLIE).getByRole('button', { name: 'Choose a picture', exact: true });
    const before = await choose.evaluate((el) => el === document.activeElement).catch(() => true);
    await chooseOwn(page, { name: 'huge.png', mimeType: 'image/png', buffer: OWN_PHOTO });
    const line = await shows(rowOf(page, MILLIE), 'That image is too large to process. Try a smaller copy of it.');
    const open = await shows(rowOf(page, MILLIE), PHOTO_HEAD);
    // Focus moves to the button that opened the file picker, with the refusal.
    const focus = !before && (await choose.evaluate((el) => el === document.activeElement).catch(() => false));
    return {
      property: out.upload.length === 1 && line && open && focus && API_DETAILS.picture_too_complex === 'That image is too large to process. Try a smaller copy of it.',
      detail: `refusal line ${line}; picker open ${open}; focus moved to the Choose a picture button ${focus} (on it before the upload ${before})`
    };
  });

  // Keeping the current photo closes the picker, posts nothing, and puts focus back.
  await fixtureRow(kit, 'pictures/keep', { pictures: { [MILLIE]: 'millie-found' }, search: PHOTO_SEARCH }, async (page, out) => {
    await openPhotoPicker(page);
    await button(page, MILLIE, PICKER.keepPhoto).click();
    const closed = await rowOf(page, MILLIE).getByRole('heading', { name: PHOTO_HEAD }).count();
    const focus = await focusedOn(page, ROW_PICTURES.changePhoto);
    return { property: closed === 0 && out.set.length === 0 && out.upload.length === 0 && focus, detail: `picker headings ${closed}; posts ${out.set.length + out.upload.length}; focus back ${focus}` };
  });

  // The in-use photo's credit links to the page it came from, in a new tab.
  await fixtureRow(kit, 'pictures/credit-link', { pictures: { [MILLIE]: 'millie-found' }, search: PHOTO_SEARCH }, async (page) => {
    await openPhotoPicker(page);
    const link = rowOf(page, MILLIE).getByRole('link', { name: `Photo: Harry Pot, CC BY-SA 3.0 NL ${OPENS_IN_NEW_TAB}` });
    const shown = await link.waitFor({ timeout: WAIT_MS }).then(() => true, () => false);
    const href = shown ? await link.getAttribute('href') : null;
    const target = shown ? await link.getAttribute('target') : null;
    return { property: shown && href === COMMONS_URL && target === '_blank', detail: `credit link shown ${shown}; href ${href}; target ${target}` };
  });

  // The candidates are one radio group (Commons in use, then Deezer, then the album cover):
  // an arrow key moves the choice, and "Use this photo" sends the one it moved to.
  await fixtureRow(
    kit,
    'pictures/radio-keys',
    { pictures: { [MILLIE]: 'millie-found' }, search: { ...PHOTO_SEARCH, discogs: 'not-turned-on' }, set: 'photo-deezer' },
    async (page, out) => {
      await openPhotoPicker(page);
      await rowOf(page, MILLIE).getByRole('status').locator('progress').waitFor({ state: 'detached', timeout: WAIT_MS });
      const radios = rowOf(page, MILLIE).getByRole('radio');
      const before = await radios.evaluateAll((els) => els.map((e) => (e as HTMLInputElement).checked));
      await radios.first().focus();
      await page.keyboard.press('ArrowRight');
      const checked = await radios.evaluateAll((els) => els.map((e) => (e as HTMLInputElement).checked));
      await button(page, MILLIE, PICKER.usePhoto).click();
      const sent = out.set[0] ?? {};
      return {
        property: json(before) === json([true, false, false]) && json(checked) === json([false, true, false]) && sent.candidate_id === DEEZER_CANDIDATE,
        detail: `checked before ${json(before)}; after ArrowRight ${json(checked)}; set_picture bodies ${json(out.set)}`
      };
    }
  );

  await realServerRow(kit);
}

/** Posts `body` to `name` through the page's own session. */
async function op(page: Page, kit: Kit, name: string, body: object): Promise<{ status: number; body: Record<string, unknown> }> {
  return page.evaluate(
    async ({ url, body }) => {
      const r = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      return { status: r.status, body: (await r.json()) as Record<string, unknown> };
    },
    { url: new URL(`api/v1/${name}`, kit.base).href, body }
  );
}

/** The mockup's cover for The Skatalites, as a loose `cover.webp`: 1,024 by 685, above the walk's 500 px floor. */
async function looseCover(): Promise<{ name: string; mimeType: string; buffer: Buffer }> {
  const path = fileURLToPath(new URL('../../../docs/research/2026-12-09-uploader-mockup/img/covers/the-skatalites-live-at-fabrik-hamburg.webp', import.meta.url));
  return { name: 'cover.webp', mimeType: 'image/webp', buffer: await readFile(path) };
}

/** The sleeve image's path in the row of `id`, or empty. */
const sleeveSrc = (page: Page, id: string): Promise<string> =>
  rowOf(page, id)
    .locator('.jacket img')
    .getAttribute('src', { timeout: 1_000 })
    .then((s) => s ?? '', () => '');

/** Waits until the sleeve of `id` shows a picture from the pictures route other than `not`; its path. */
async function sleeveFromRoute(page: Page, id: string, not = ''): Promise<string> {
  for (let waited = 0; waited < REAL_MS; waited += 500) {
    const src = await sleeveSrc(page, id);
    if (/\/pictures\/[0-9a-f]{64}\.jpg$/.test(src) && src !== not) return src;
    await page.waitForTimeout(500);
  }
  return await sleeveSrc(page, id);
}

/**
 * Intercepts nothing: an unlisted album with a loose cover is uploaded,
 * accepted, and its cover found by the walk's `files` source; the sleeve
 * reads it through the real `get_submission_pictures` and pictures route;
 * then "Change cover" sends the member's own image through the real
 * `upload_picture`, and the sleeve takes the new picture. The picker's
 * searches reach the real server too, where the sources this fixture
 * leaves off answer `invalid_request`.
 */
async function realServerRow(kit: Kit): Promise<void> {
  await guardedRow(kit, 'pictures/real-server', async (context): Promise<Omit<RowResult, 'id'>> => {
    const isTus = (url: string): boolean => new URL(url).pathname.includes('/tus/');
    const opened = await openPage(kit, context, (t, u) => REFUSED(t, u) || (isTus(u) && /^Failed to load resource/.test(t)));
    const { page } = opened;
    if (!opened.ok) return { fixture: false, property: false, detail: opened.detail };
    const trace: string[] = [];
    try {
      return await realServerSteps(kit, page, opened.unexpected, trace);
    } catch (err) {
      const text = err instanceof Error ? err.message.split('\n')[0] : String(err);
      return { fixture: false, property: false, detail: `threw after ${json(trace)}: ${text}; console ${json(opened.unexpected)}` };
    }
  });
}

/** The real-server row's steps, each noted in `trace` as it passes. */
async function realServerSteps(kit: Kit, page: Page, unexpected: string[], trace: string[]): Promise<Omit<RowResult, 'id'>> {
  // Earlier rows leave uploads open; the member needs a free slot.
  const listed = await op(page, kit, 'list_submissions', {});
  for (const s of (listed.body.submissions ?? []) as { submission_id: string; state: string }[]) {
    if (['uploading', 'check_unfinished', 'pushed_back', 'asked', 'match_unavailable'].includes(s.state)) {
      await op(page, kit, 'cancel_submission', { submission_id: s.submission_id });
    }
  }
  // Each wait is settled where it starts, so a row that throws before awaiting one leaves no rejection loose.
  const created = page
    .waitForResponse((r) => r.url().endsWith('/api/v1/create_submission') && r.ok(), { timeout: WAIT_MS })
    .then((r) => r.json() as Promise<{ submission_id?: string }>, () => ({}) as { submission_id?: string });
  // A tone of its own, so the library does not take it for another row's upload.
  const track = { name: '01 Bam Bam.flac', mimeType: 'audio/flac', buffer: decodableFlac({ TRACKNUMBER: '1', ARTIST: 'Sister Nancy', TITLE: 'Bam Bam' }, 523) };
  await page.setInputFiles('#upload-files', [track, await looseCover()]);
  await page.getByRole('heading', { level: 2, name: READY.heading }).waitFor({ timeout: WAIT_MS });
  await page.locator('#ready-heading ~ fieldset ul select').first().selectOption('unlisted');
  await page.getByLabel(/^Artist/).fill('Sister Nancy');
  await page.getByLabel(/^Album/).fill('One Two');
  await page.locator('input[name="source"][value="gift"]').check();
  await page.getByRole('button', { name: READY.uploadOne, exact: true }).click();
  const id = String((await created).submission_id ?? '');
  trace.push(`created ${id}`);
  const accepted = await shows(rowOf(page, id), STATUS_LINES.acceptedUnlisted, REAL_MS);
  trace.push(`accepted ${accepted}`);
  if (!accepted) {
    const state = await op(page, kit, 'get_submission', { submission_id: id });
    const line = await rowOf(page, id).locator('p.text-sm').first().textContent().catch(() => null);
    trace.push(`state ${json(state.body.state)}; events ${json(state.body.events)}; status line ${json(line)}`);
  }
  const first = accepted ? await sleeveFromRoute(page, id) : '';
  const firstLoaded = first !== '' && (await imagesLoaded(page));
  const read = accepted ? await op(page, kit, 'get_submission_pictures', { submission_id: id }) : { status: 0, body: {} };
  const cover = (read.body.cover ?? {}) as { state?: string; hash?: string; source?: string };
  trace.push(`sleeve ${first}; read ${json(read.body)}`);
  const changed = page.waitForResponse((r) => r.url().endsWith('/api/v1/upload_picture'), { timeout: REAL_MS }).then(
    (r) => r.status(),
    () => null
  );
  await button(page, id, ROW_PICTURES.changeCover).click({ timeout: WAIT_MS });
  trace.push('picker opened');
  await rowOf(page, id).locator('input[type="file"]').setInputFiles({ name: 'own.png', mimeType: 'image/png', buffer: OWN_PHOTO });
  const answer = await changed;
  const second = await sleeveFromRoute(page, id, first);
  const reread = await op(page, kit, 'get_submission_pictures', { submission_id: id });
  const after = (reread.body.cover ?? {}) as { hash?: string };
  const property =
    accepted &&
    cover.state === 'found' &&
    cover.source === 'files' &&
    first.endsWith(`/pictures/${cover.hash}.jpg`) &&
    firstLoaded &&
    answer === 200 &&
    after.hash !== cover.hash &&
    second.endsWith(`/pictures/${after.hash}.jpg`) &&
    unexpected.length === 0;
  return {
    fixture: id !== '',
    property,
    detail: `submission ${id}; accepted ${accepted}; cover ${json(cover)}; sleeve ${first} loaded ${firstLoaded}; upload_picture ${answer}; cover after ${json(after.hash)}; sleeve after ${second}; console ${json(unexpected)}`
  };
}
