/**
 * The share page's rendered rows and capture states (`listen`, record
 * 0088). The page needs no sign-in, and no row spends a consumption.
 * Every row opens the real `listen` document at `listen#s=<token>`.
 * The expired row reaches the real share route. There a token that
 * names no share answers 404.
 *
 * A share the route would answer needs a member's album, its lossy
 * copies, and a share row. The fixture server holds none of them. The
 * album, song, paused, and not-ready rows therefore intercept two reads:
 * the share's data, with `share-fixtures/*.json`, and its cover, with
 * the mockup's Skatalites picture. Those fixtures sit outside
 * `fixtures/`, whose folders each name an `/api/v1` operation, since the
 * share route is no operation. No row plays audio. A player asks for
 * nothing until it is pressed, and each row checks the address it would
 * ask.
 */
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import type { BrowserContext, Page } from 'playwright';
import { LOADING } from '../../src/lib/copy/deck.ts';
import { SHARE_EXPIRED, SHARE_PAUSED, SHARED_BY, TRACK_NOT_READY, TRACKS_HEADING } from '../../src/lib/copy/playback.ts';
import { appears, guardedRow, HEADING_TIMEOUT_MS, showsHeading, type Arrival, type Kit, type PageCapture } from './rows.ts';

/** One token for each intercepted share: 22 characters of base64url, the shape a real token has. */
const TOKENS = {
  album: 'AlbumShareFixture00001',
  song: 'SongShareFixture000001',
  paused: 'PausedShareFixture0001',
  notReady: 'NotReadyShareFixture01',
  // Never intercepted: the real route answers it as a share that does not stand.
  expired: 'ExpiredShareFixture001'
} as const;

/** The cover the intercepted shares answer, from the uploader mockup. */
const COVER = fileURLToPath(new URL('../../../docs/research/2026-12-09-uploader-mockup/img/covers/the-skatalites-live-at-fabrik-hamburg.webp', import.meta.url));

/** The cover's bytes, read once for every row and capture that answers it. */
const coverBytes = readFile(COVER);

/** The share page's `main`, settled once its read has answered. */
const SETTLED = 'main:not([aria-busy])';

/**
 * Answers `context`'s read of the share `token` names with the fixture
 * at `fixture`, and its cover with the mockup picture. The document,
 * its bundle, and every other request reach the real server.
 */
async function interceptShare(context: BrowserContext, token: string, fixture: string, withCover = true): Promise<void> {
  const [body, cover] = await Promise.all([readFile(fileURLToPath(new URL(`./share-fixtures/${fixture}.json`, import.meta.url)), 'utf8'), coverBytes]);
  await context.route(new RegExp(`/share/${token}$`), (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', headers: { 'Cache-Control': 'no-store' }, body })
  );
  // A share with no cover answers 404 for its art, as the route does.
  await context.route(new RegExp(`/share/${token}/art$`), (route) =>
    withCover
      ? route.fulfill({ status: 200, contentType: 'image/webp', body: cover })
      : route.fulfill({ status: 404, contentType: 'application/json', body: '{"state":"not_found"}' })
  );
}

/** Whether the page shows the die-cut sleeve: its hole, no record peeking, and no picture. */
async function dieCut(page: Page): Promise<boolean> {
  return (
    (await appears(page.locator('main .sleeve.blank .hole'))) &&
    (await page.locator('main .sleeve .record').count()) === 0 &&
    (await page.locator('main .sleeve img').count()) === 0
  );
}

/** Makes every page `context` opens answer no Opus support, as Safari's player does. */
async function withoutOpus(context: BrowserContext): Promise<void> {
  await context.addInitScript(() => {
    const own = HTMLMediaElement.prototype.canPlayType;
    HTMLMediaElement.prototype.canPlayType = function (type: string): CanPlayTypeResult {
      return type.includes('opus') ? '' : own.call(this, type);
    };
  });
}

/** Opens the share page on `token` and waits for its read to settle. */
async function openShare(context: BrowserContext, kit: Kit, token: string, notFound = false): Promise<{ arrival: Arrival; ready: boolean }> {
  const arrival = await kit.visit(context, `listen#s=${token}`, notFound);
  const ready = await appears(arrival.page.locator(SETTLED));
  return { arrival, ready };
}

/** Each player on the page: its address, its preload, and the title its name reads. */
function players(page: Page): Promise<{ src: string; preload: string; name: string }[]> {
  return page.locator('main audio').evaluateAll((list) =>
    list.map((el) => {
      const audio = el as HTMLAudioElement;
      const label = document.getElementById(audio.getAttribute('aria-labelledby') ?? '');
      return { src: audio.src, preload: audio.preload, name: label?.firstChild?.textContent?.trim() ?? '' };
    })
  );
}

/** The tracklist's rows as their visible text: number, title, and length. */
function trackRows(page: Page): Promise<string[]> {
  return page
    .locator('main ol li')
    .evaluateAll((rows) =>
      rows.map((li) =>
        Array.from(li.children)
          .filter((c) => c.tagName === 'SPAN')
          .map((c) => (c as HTMLElement).innerText.replace(/\s+/g, ' ').trim())
          .filter((t) => t !== '')
          .join(' | ')
      )
    );
}

/** Whether the cover drew its picture: a loaded image with a natural width. */
function coverDrawn(page: Page): Promise<boolean> {
  return page
    .waitForFunction(
      () => {
        const img = document.querySelector<HTMLImageElement>('main .sleeve img');
        return img !== null && img.complete && img.naturalWidth > 0;
      },
      undefined,
      { timeout: HEADING_TIMEOUT_MS }
    )
    .then(() => true)
    .catch(() => false);
}

/** The share's audio address for `track` under the base, as the page must compose it. */
function audioAddress(kit: Kit, token: string, track: string, mp3: boolean): string {
  return new URL(`share/${token}/audio/${track}${mp3 ? '?f=mp3' : ''}`, kit.base).href;
}

/** The fixture's three album tracks' ids. */
const ALBUM_TRACKS = ['5a1e0000000000000000000000000a01', '5a1e0000000000000000000000000a02', '5a1e0000000000000000000000000a03'];

/**
 * The page's rows:
 *
 * - `share/album`: an album of three tracks shows its cover, its title
 *   as the `h1` and the page title, the tracklist's heading naming the
 *   list, its artist, `Shared by` and the
 *   member, and the member's note. The tracklist numbers each track and
 *   prints its length, `1:02:05` for the one past an hour, and names the
 *   guest artist under the third. Each track has a player that asks for
 *   nothing until pressed, at the Opus address, since Chromium plays
 *   Opus. The fragment stays in the address bar.
 * - `share/song`: one song, in a browser that answers no Opus support,
 *   has one player at the MP3 address.
 * - `share/expired`: a token the real route knows nothing of, and a
 *   link with no token at all, each show the expired line under the
 *   library's name, with no cover and no player.
 * - `share/skip-link`: following the layout's skip link, which changes
 *   the fragment to `#main`, moves focus to `main`, leaves the album and
 *   its players in place, and puts `#s=<token>` back in the address bar,
 *   so a reload opens the same share.
 * - `share/second-link`: a second link opened in the same tab replaces
 *   the album with the song, and focus moves to the song's `h1`.
 * - `share/no-cover`: a share whose cover answers 404 draws the die-cut
 *   sleeve, with the record inside and none peeking.
 * - `share/paused`: a paused share lists its tracks under the paused
 *   alert and has no player.
 * - `share/not-ready`: of two tracks, the one whose copies are not made
 *   shows the not-ready line in place of its player, and the other
 *   keeps its player.
 */
export async function shareRows(kit: Kit): Promise<void> {
  await guardedRow(kit, 'share/album', async (context) => {
    await interceptShare(context, TOKENS.album, 'album');
    const { arrival, ready } = await openShare(context, kit, TOKENS.album);
    const page = arrival.page;
    const heading = await showsHeading(page, 'Live at Fabrik, Hamburg');
    const tracksHeading = await page.getByRole('heading', { level: 2, name: TRACKS_HEADING, exact: true }).isVisible();
    const listName = await page.getByRole('region', { name: TRACKS_HEADING, exact: true }).locator('ol').count();
    const title = await page.title();
    const sharedBy = await page.getByText(`${SHARED_BY} Dana Okafor`, { exact: true }).isVisible();
    const artist = await page.getByText('The Skatalites', { exact: true }).first().isVisible();
    const note = await page.getByText('The set from the second night. Track two is the one.', { exact: true }).isVisible();
    const bylines = await page.locator('main ol li p').allTextContents();
    const cover = await coverDrawn(page);
    const rows = await trackRows(page);
    const list = await players(page);
    const want = ALBUM_TRACKS.map((t) => audioAddress(kit, TOKENS.album, t, false));
    const fragment = new URL(page.url()).hash;
    const property =
      heading &&
      tracksHeading &&
      listName === 1 &&
      title === `Live at Fabrik, Hamburg · ${kit.siteName}` &&
      sharedBy &&
      artist &&
      note &&
      JSON.stringify(bylines) === JSON.stringify(['The Skatalites featuring Doreen Shaffer']) &&
      cover &&
      rows.join('\n') ===
        ['Track 1 | Freedom Sounds | Duration 4:34', 'Track 2 | Guns of Navarone | Duration 6:01', 'Track 3 | Phoenix City | Duration 1:02:05'].join('\n') &&
      JSON.stringify(list.map((p) => p.src)) === JSON.stringify(want) &&
      list.every((p) => p.preload === 'none') &&
      list.map((p) => p.name).join('|') === 'Freedom Sounds|Guns of Navarone|Phoenix City' &&
      fragment === `#s=${TOKENS.album}`;
    return {
      fixture: ready && arrival.status === 200,
      property,
      detail: `status ${arrival.status}; heading ${heading}; tracklist heading ${tracksHeading}, lists in the named region ${listName}; title ${JSON.stringify(title)}; shared by ${sharedBy}; artist ${artist}; note ${note}; bylines ${JSON.stringify(bylines)}; cover drawn ${cover}; rows ${JSON.stringify(rows)}; players ${JSON.stringify(list)}; fragment ${JSON.stringify(fragment)}`
    };
  });

  await guardedRow(kit, 'share/song', async (context) => {
    await withoutOpus(context);
    await interceptShare(context, TOKENS.song, 'song');
    const { arrival, ready } = await openShare(context, kit, TOKENS.song);
    const page = arrival.page;
    const heading = await showsHeading(page, 'My Boy Lollipop');
    const sharedBy = await page.getByText(`${SHARED_BY} Lee Marsh`, { exact: true }).isVisible();
    const list = await players(page);
    const want = audioAddress(kit, TOKENS.song, '5a1e0000000000000000000000000b01', true);
    const property = heading && sharedBy && list.length === 1 && list[0]?.src === want && list[0]?.preload === 'none';
    return {
      fixture: ready && arrival.status === 200,
      property,
      detail: `status ${arrival.status}; heading ${heading}; shared by ${sharedBy}; players ${JSON.stringify(list)}; want ${want}`
    };
  });

  await guardedRow(kit, 'share/expired', async (context) => {
    const known = await openShare(context, kit, TOKENS.expired, true);
    const knownState = await expiredState(kit, known.arrival.page);
    const bare = await kit.visit(context, 'listen');
    const bareReady = await appears(bare.page.locator(SETTLED));
    const bareState = await expiredState(kit, bare.page);
    return {
      fixture: known.ready && bareReady && known.arrival.status === 200 && bare.status === 200,
      property: knownState.ok && bareState.ok,
      detail: `unknown token: ${knownState.detail}; no token: ${bareState.detail}`
    };
  });

  await guardedRow(kit, 'share/skip-link', async (context) => {
    await interceptShare(context, TOKENS.album, 'album');
    const { arrival, ready } = await openShare(context, kit, TOKENS.album);
    const page = arrival.page;
    // The skip link is first in tab order; following it changes the fragment to #main.
    await page.keyboard.press('Tab');
    const skipFocused = await page.evaluate(() => document.activeElement?.getAttribute('href') === '#main');
    await page.keyboard.press('Enter');
    const want = `#s=${TOKENS.album}`;
    const restored = await page
      .waitForFunction((hash) => location.hash === hash, want, { timeout: HEADING_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const hash = new URL(page.url()).hash;
    const mainFocused = await page.evaluate(() => document.activeElement?.id === 'main');
    const heading = await showsHeading(page, 'Live at Fabrik, Hamburg');
    const expired = await page.getByText(SHARE_EXPIRED, { exact: true }).count();
    const list = await players(page);
    // A reload of the address the page left must open the same share.
    await page.reload({ waitUntil: 'load' });
    const reloaded = (await showsHeading(page, 'Live at Fabrik, Hamburg')) && (await players(page)).length === 3;
    const property = restored && mainFocused && heading && expired === 0 && list.length === 3 && reloaded;
    return {
      fixture: ready && skipFocused,
      property,
      detail: `skip link focused ${skipFocused}; hash after ${JSON.stringify(hash)} (restored ${restored}); main focused ${mainFocused}; heading ${heading}; expired lines ${expired}; players ${list.length}; after reload ${reloaded}`
    };
  });

  await guardedRow(kit, 'share/second-link', async (context) => {
    await interceptShare(context, TOKENS.album, 'album');
    await interceptShare(context, TOKENS.song, 'song');
    const { arrival, ready } = await openShare(context, kit, TOKENS.album);
    const page = arrival.page;
    const first = await showsHeading(page, 'Live at Fabrik, Hamburg');
    // A second link opened in the same tab changes only the fragment.
    await page.evaluate((token) => {
      location.hash = `s=${token}`;
    }, TOKENS.song);
    const second = await showsHeading(page, 'My Boy Lollipop');
    const focused = await page
      .waitForFunction(() => document.activeElement?.tagName === 'H1', undefined, { timeout: HEADING_TIMEOUT_MS })
      .then(() => true)
      .catch(() => false);
    const list = await players(page);
    const property = second && focused && list.length === 1 && list[0]?.name === 'My Boy Lollipop';
    return { fixture: ready && first, property, detail: `first heading ${first}; second heading ${second}; h1 focused ${focused}; players ${JSON.stringify(list)}` };
  });

  await guardedRow(kit, 'share/no-cover', async (context) => {
    await interceptShare(context, TOKENS.song, 'song', false);
    const { arrival, ready } = await openShare(context, kit, TOKENS.song, true);
    const sleeve = await dieCut(arrival.page);
    return { fixture: ready && arrival.status === 200, property: sleeve, detail: `die-cut sleeve ${sleeve}` };
  });

  await guardedRow(kit, 'share/paused', async (context) => {
    await interceptShare(context, TOKENS.paused, 'paused');
    const { arrival, ready } = await openShare(context, kit, TOKENS.paused);
    const page = arrival.page;
    const alert = await page.locator('main .alert').filter({ hasText: SHARE_PAUSED }).isVisible();
    const rows = (await trackRows(page)).length;
    const list = await players(page);
    const property = alert && rows === 2 && list.length === 0;
    return { fixture: ready && arrival.status === 200, property, detail: `paused alert ${alert}; tracks ${rows}; players ${list.length}` };
  });

  await guardedRow(kit, 'share/not-ready', async (context) => {
    await interceptShare(context, TOKENS.notReady, 'not-ready');
    const { arrival, ready } = await openShare(context, kit, TOKENS.notReady);
    const page = arrival.page;
    const second = page.locator('main ol li').nth(1);
    const waiting = await second.getByText(TRACK_NOT_READY, { exact: true }).isVisible();
    const secondPlayers = await second.locator('audio').count();
    const list = await players(page);
    const property =
      waiting && secondPlayers === 0 && list.length === 1 && list[0]?.src === audioAddress(kit, TOKENS.notReady, ALBUM_TRACKS[0], false);
    return {
      fixture: ready && arrival.status === 200,
      property,
      detail: `not-ready line ${waiting}; players on that track ${secondPlayers}; players ${JSON.stringify(list)}`
    };
  });
}

/** Whether `page` shows the expired state: the library's name, the expired line, and no cover or player. */
async function expiredState(kit: Kit, page: Page): Promise<{ ok: boolean; detail: string }> {
  const heading = await showsHeading(page, kit.siteName);
  const line = await page.getByText(SHARE_EXPIRED, { exact: true }).isVisible();
  const loading = await page.getByText(LOADING, { exact: true }).count();
  const covers = await page.locator('main .sleeve').count();
  const audio = await page.locator('main audio').count();
  const title = await page.title();
  const ok = heading && line && loading === 0 && covers === 0 && audio === 0 && title === `${SHARE_EXPIRED} · ${kit.siteName}`;
  return { ok, detail: `heading ${heading}; expired line ${line}; loading ${loading}; covers ${covers}; players ${audio}; title ${JSON.stringify(title)}` };
}

/** One capture state: the page on `token`, intercepted with `fixture` unless it is null. */
function shareCapture(id: string, token: string, fixture: string | null, check: (page: Page) => Promise<boolean>, withCover = true): PageCapture {
  return {
    id,
    arrange: async (context, kit) => {
      if (fixture !== null) await interceptShare(context, token, fixture, withCover);
      const { arrival, ready } = await openShare(context, kit, token, fixture === null || !withCover);
      const shown = ready && (await check(arrival.page));
      // The cover is the slowest part to draw; a capture taken before it
      // lands shows the no-cover sleeve instead.
      const cover = fixture === null || !withCover || (await coverDrawn(arrival.page));
      return { page: arrival.page, ok: shown && cover, detail: `ready ${ready}; state shown ${shown}; cover drawn ${cover}` };
    }
  };
}

/** The page's capture states, one for each row's state. */
export const shareCaptures: PageCapture[] = [
  shareCapture('share-album', TOKENS.album, 'album', async (page) => (await players(page)).length === 3),
  shareCapture('share-song', TOKENS.song, 'song', async (page) => (await players(page)).length === 1),
  shareCapture('share-expired', TOKENS.expired, null, (page) => page.getByText(SHARE_EXPIRED, { exact: true }).isVisible()),
  shareCapture('share-paused', TOKENS.paused, 'paused', (page) => page.getByText(SHARE_PAUSED, { exact: true }).isVisible()),
  shareCapture('share-not-ready', TOKENS.notReady, 'not-ready', (page) => page.getByText(TRACK_NOT_READY, { exact: true }).isVisible()),
  shareCapture('share-no-cover', TOKENS.song, 'song', dieCut, false)
];
