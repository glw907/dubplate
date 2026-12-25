// The round of 2026-12-23: the top bar, the playlist pages, and the album page's discs and note.
import { createRequire } from 'node:module';
// Playwright scrolls the page when it presses something that is still moving, and that scroll shuts a menu. Wait for the menu to hold still.
const settled = p => p.waitForFunction(() => { const m = document.querySelector('[popover]:popover-open'); if (!m) return false; const r = JSON.stringify(m.getBoundingClientRect()), same = window.__r === r; window.__r = r; return same && !m.getAnimations({ subtree: true }).length; }, null, { polling: 50 });
const pw = createRequire(process.env.PWDIR || new URL('../../../../web/package.json', import.meta.url))('playwright');
const kind = process.argv[2] || 'chromium', U = (process.env.BASE || 'http://127.0.0.1:8744/'), b = await pw[kind].launch();
let bad = 0, good = 0; const ok = (c, t, x = '') => { c ? good++ : bad++; if (!c) console.log('FAIL', kind, t, x); };
// At most 16 pages at a time: opening them all at once passes the container's process limit and crashes WebKit.
let open = 0; const line = [], turn = async () => { if (open >= 16) await new Promise(r => line.push(r)); else open++; }, done = () => { const n = line.shift(); n ? n() : open--; };
const at = async (...x) => { await turn(); try { await visit(...x); } finally { done(); } };
const visit = async (u, w, f) => { const c = await b.newContext({ viewport: { width: w, height: 900 } }), p = await c.newPage(); p.on('pageerror', e => ok(false, u, e.message)); await p.goto(U + u); await p.waitForSelector('main h1'); try { await f(p); } catch (e) { ok(false, u + ' ' + w, e.message.split('\n').slice(0, 4).join(' / ')); } await c.close(); };
const text = (p, s) => p.locator(s).first().innerText();
const two = 'pages.html#album/c6ef8cb5', gone = p => p.waitForFunction(() => !document.querySelector('.nav-menu'));
await Promise.all([
  ...[320, 390, 768, 1200].map(w => at('pages.html#library/playlists', w, async p => {
    ok(await p.locator('main .cell').count() === 7, 'seven playlists at ' + w, await p.locator('main .cell').count());
    ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no sideways scroll ' + w);
    ok(await p.evaluate(async () => (await Promise.all([...document.querySelectorAll('main image')].map(i => fetch(i.href.baseVal).then(r => r.ok)))).every(Boolean)), 'every cover loads ' + w);
    ok(await p.locator('header .place-bar').isVisible(), 'places show ' + w);
    const small = await p.evaluate(() => [...document.querySelectorAll('.site-header :is(a, button, label)')].map(e => [e.textContent.trim().slice(0, 20), e.getBoundingClientRect()]).filter(([, r]) => r.width && (r.width < 40 || r.height < 40 || r.right > innerWidth)).map(([t, r]) => `${t} ${r.width | 0}x${r.height | 0}`));
    ok(!small.length, 'bar targets ' + w, small.join('; '));
  })),
  at('pages.html#library', 1200, async p => {
    const places = (await p.locator('.place-bar > li').filter({ visible: true }).allInnerTexts()).map(t => t.trim()).join('|'); ok(places === 'Your music|Wright Family|Cabin tapes|Tomas’s DJ sets', 'places', places);
    const me = p.locator('[data-nav=me]'); await me.click(); ok(await me.getAttribute('aria-expanded') === 'true', 'name menu says open');
    await p.keyboard.press('Escape'); await gone(p); ok(await p.evaluate(() => document.activeElement.dataset.nav === 'me'), 'Escape returns to the name'); ok(await me.getAttribute('aria-expanded') === 'false', 'name menu says closed');
    await me.click(); await me.click(); await p.waitForTimeout(150); ok(!await p.locator('.nav-menu').count(), 'second press closes');
    await me.click(); await settled(p); await p.click('.nav-menu a:has-text("Waiting on you")'); await p.waitForTimeout(400); ok(p.url().endsWith('#waiting'), 'waiting opens', p.url()); ok(await p.locator('main h1', { hasText: /^Waiting on you$/ }).waitFor({ timeout: 5000 }).then(() => true, () => false), 'waiting is named');
    await me.click(); await settled(p); await p.click('.nav-menu a:has-text("Your favorites")'); await p.waitForTimeout(400); ok(p.url().endsWith('fav=1'), 'favorites', p.url()); const n = await p.locator('main .cell').count(); ok(n > 0 && n < 107, 'favorites narrow the library', n);
    await p.click('[data-nav=me]'); await settled(p); await p.click('.nav-menu a:has-text("Members")'); await p.waitForTimeout(400); ok(await text(p, 'main h1') === 'Members', 'members opens');
    await p.click('[data-nav=me]'); await settled(p); await p.click('.nav-menu a:has-text("Genres")'); await p.waitForTimeout(400); ok(await text(p, 'main h1') === 'Genres', 'genres opens');
  }),
  at('builder.html?p=lovers', 1200, async p => { await p.waitForURL(/builder\.html\?p=lovers/); await p.waitForSelector('.trk');
    ok(/Started by Ana\./.test(await text(p, '#playlist')), 'a playlist says who started it'); ok(await p.locator('[data-act=edit]').count() === 1 && await p.locator('[data-act=share]').count() === 0, 'the library’s owner can edit it, and nothing is shared by hand'); }),
  at('builder.html?as=member&p=lovers', 1200, async p => { await p.waitForSelector('.trk'); ok(await p.locator('[data-act=edit]').count() === 0 && await p.locator('#results [data-act=addalbum]').count() > 0, 'another member can add songs and can’t rename it');
    await p.click('[data-act=plmore]'); await settled(p); const m = await p.locator('.menu-panel').filter({ visible: true }).last().innerText(); ok(/Make a copy/.test(m) && !/Delete/.test(m), 'another member can copy it and can’t delete it', m); }),
  at('builder.html?p=nothing', 1200, async p => { await p.waitForURL(/pages\.html#/); await p.waitForFunction(() => document.querySelector('main h1')?.textContent === 'Not found'); await p.click('main a.btn'); await p.waitForFunction(() => /playlists/.test(location.hash) && document.querySelector('main .cell')); ok(true, 'an unknown playlist says so and leads to Playlists'); }),
  ...[320, 390].map(w => at('pages.html#smart/loud', w, async p => ok(await p.evaluate(() => (h => h.scrollWidth <= h.clientWidth + 1 && h.getBoundingClientRect().right <= innerWidth)(document.querySelector('main h1'))), 'a smart playlist title fits beside its tape ' + w))),
  at('builder.html?p=kitchen', 1200, async p => {
    await p.waitForURL(/builder\.html\?p=kitchen/); await p.waitForSelector('.trk'); ok(/Kitchen/.test(await text(p, 'main h1')), 'a playlist address opens cold', await text(p, 'main h1'));
    await p.click('[data-nav=me]'); await settled(p); await p.click('.nav-menu a:has-text("Sign out")'); await p.waitForURL(/#login/); await p.getByText('You’re signed out in this browser.').waitFor(); ok(true, 'builder menu signs out');
    await p.goto(U + 'builder.html?p=kitchen'); await p.waitForSelector('.trk');
    await p.click('[data-nav=me]'); await settled(p); await p.click('.nav-menu a:has-text("Your favorites")'); await p.waitForURL(/pages\.html#library\/all\?.*fav=1/); ok(true, 'builder to your favorites');
  }),
  ...[320, 390, 820, 1280].map(w => at('pages.html#library', w, async p => {
    const sw = p.locator('.nav-swap'), pick = async t => { await sw.click(); await settled(p); await p.click(`.nav-menu button:has-text("${t}")`); await gone(p); }, night = () => p.evaluate(() => document.documentElement.dataset.theme.endsWith('night'));
    const [a, m] = [await sw.boundingBox(), await p.locator('[data-nav=me]').boundingBox()]; ok(a.width >= 44 && a.height >= 44, 'the theme button is a full target ' + w); ok(a.x + a.width <= m.x + 1 && Math.abs(a.y + a.height / 2 - m.y - m.height / 2) < 1.5, 'it sits beside the name ' + w, JSON.stringify([a, m]));
    ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'the bar still fits ' + w); ok(!await night(), 'starts light ' + w); await pick('Dark'); ok(await night(), 'turns dark ' + w);
    if (w !== 1280) return; await p.goto(p.url().replace(/pages\.html.*/, 'builder.html?p=kitchen')); await p.waitForSelector('.trk'); ok(await night(), 'the builder keeps it dark');
    await sw.focus(); await p.keyboard.press('Enter'); await settled(p); await p.keyboard.press('Home'); await p.keyboard.press('Enter'); await gone(p); ok(!await night(), 'the keyboard turns it back'); await p.click('[data-nav=me]'); await settled(p); ok(!/Theme|Dark/.test(await text(p, '.nav-menu')), 'it is not in the menu too');
  })),
  ...[4, 10].map(n => at('pages.html?libs=' + n + '#library', 1280, async p => {
    for (const w of [320, 360, 390, 639, 640, 768, 832, 900, 959, 960, 1024, 1100, 1280, 1440, 1920]) {
      await p.setViewportSize({ width: w, height: 760 }); await p.waitForTimeout(60);
      const r = await p.evaluate(() => { const v = e => e.offsetParent && e.getBoundingClientRect(), q = s => [...document.querySelectorAll(s)].filter(v), mark = v(document.querySelector('.bar-mark')), me = v(document.querySelector('[data-nav=me]')); return { h: document.querySelector('.bar').offsetHeight, x: document.documentElement.scrollWidth - innerWidth, same: me.top < mark.bottom && mark.right <= document.querySelector('.bar-end').getBoundingClientRect().left + 1, cut: q('.place-bar .truncate').filter(e => e.scrollWidth > e.clientWidth + 1).length, n: q('.place-bar > li').length, more: q('[data-nav=more]').length, two: v(document.querySelector('.place-bar')).top >= mark.bottom - 2 }; });
      ok(r.x <= 0 && r.same && !r.cut && r.h <= (w < 960 ? 100 : 68) && r.two === w < 960 && r.n <= 5, `the bar holds ${n} libraries at ${w}`, JSON.stringify(r)); ok(!r.more || w >= 640, 'phones use one library menu ' + w); if (n === 10 && w >= 640) ok(r.more === 1 && r.n === 3, 'ten go in the menu ' + w, JSON.stringify(r));
    }
    if (n !== 10) return; await p.setViewportSize({ width: 1280, height: 760 }); await p.waitForTimeout(80);
    await p.click('[data-nav=more]'); await settled(p); ok(await p.locator('.nav-menu a').count() === 8, 'the menu lists the other eight'); await p.click('.nav-menu a:has-text("Mara’s vinyl")'); await p.waitForFunction(() => /Mara/.test(document.querySelector('main h1')?.textContent)); ok(/Mara’s vinyl/.test(await p.locator('[data-nav=more]').innerText()) && await p.locator('[data-nav=more]').getAttribute('aria-current') === 'true', 'the menu button takes the name of the library you are in');
    await p.setViewportSize({ width: 390, height: 500 }); await p.click('[data-nav=libs]'); await settled(p); const m = await p.locator('.nav-menu').evaluate(e => { const r = e.getBoundingClientRect(); return [r.top >= 0, r.bottom <= innerHeight, e.querySelectorAll('a').length, e.scrollHeight >= e.clientHeight]; }); ok(m.every(Boolean) && m[2] === 10, 'all ten are reachable on a short phone', m.join());
  })),
  ...[[390, 640], [1280, 560]].map(([w, h]) => at('pages.html?libs=10#album/79b63ed2', w, async p => {
    await p.setViewportSize({ width: w, height: h }); await p.locator('main button:has-text("to a library")').first().click(); await p.waitForTimeout(350);
    const seen = () => p.evaluate(() => { const g = document.querySelector('#tolib [data-go]'), r = g.getBoundingClientRect(); return r.bottom <= innerHeight && document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2) === g; }); ok(await seen(), 'Add stays in reach over ten libraries ' + w);
    const off = await p.locator('#tolib input[name=to]').evaluateAll(e => e.map(x => +x.disabled).join('')); ok(/^0+1*$/.test(off), 'libraries that take it come first ' + w, off);
    await p.evaluate(() => { const m = document.querySelector('#tolib .modal-box'); m.scrollTop = m.scrollHeight; }); ok(await seen(), 'and at the end of the list ' + w);
  })),
  ...[320, 390, 820, 1280].map(w => at('pages.html?libs=4#library?in=mine', w, async p => {
    const line = () => text(p, '.lib-line > p'); ok(await p.locator('.lib-line > p').count() === 0, 'your music starts with no description ' + w);
    await p.click('[data-act=libset]'); await p.waitForTimeout(300); ok(await p.locator('#libset [name=about]').inputValue() === '', 'and the owner can change it ' + w);
    ok(await p.evaluate(() => { const d = document.querySelector('#libset .modal-box'); return d.scrollWidth <= d.clientWidth && document.documentElement.scrollWidth <= innerWidth; }), 'settings fit ' + w); await p.setViewportSize({ width: w, height: 560 }); ok(await p.evaluate(() => { const g = document.querySelector('#libset .btn-primary'), r = g.getBoundingClientRect(); return r.bottom <= innerHeight && document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2) === g; }), 'Save stays in reach ' + w); ok(await p.evaluate(() => { const m = document.querySelector('#libset .modal-box').getBoundingClientRect(), h = document.querySelector('#libset .modal-action'); return h.contains(document.elementFromPoint(m.x + 40, m.bottom - 5)); }), 'nothing shows under the buttons ' + w);
    await p.fill('#libset [name=about]', '  Loud <b>things</b>\nfirst.  '); await p.click('#libset .btn-primary'); await p.waitForFunction(() => /Loud/.test(document.querySelector('.lib-line > p')?.textContent)); ok(await line() === 'Loud <b>things</b> first.', 'a new description shows as typed ' + w, await line());
    await p.click('[data-act=libset]'); await p.waitForTimeout(300); await p.fill('#libset [name=about]', ''); await p.click('#libset .btn-primary'); await p.waitForFunction(() => !document.querySelector('.lib-line > p')); ok(await p.locator('[data-act=libset]').isVisible(), 'with none, settings stay ' + w);
  })),
  at('pages.html?as=member&libs=10#library?in=crew2', 390, async p => { ok(await p.locator('.lib-line > p').count() === 0 && await p.locator('.lib-acts a').innerText() === 'Connect a music app', 'a member sees no empty description, and can connect an app'); }),
  at('pages.html?libs=4#library', 390, async p => { ok(/family shares/.test(await text(p, '.lib-line > p')) && await p.locator('.lib-acts a[href="#waiting"]').isVisible(), 'the group library has its description, and what waits'); }),
  at('builder.html?empty=1', 390, async p => ok(/New/i.test(await p.locator('svg.pl-sleeve').textContent()), 'an empty playlist has its name written on it')),
  ...[390, 1200].map(w => at(two, w, async p => {
    ok((await p.locator('.disc-part h2').allInnerTexts()).join() === 'Disc 1,Disc 2', 'two discs ' + w);
    const nums = await p.evaluate(() => [...document.querySelectorAll('.disc-part')].map(d => [...d.querySelectorAll('.list-number')].map(n => n.textContent).join())); ok(nums[0] === '1,2,3,4,5,6,7,8' && nums[1].startsWith('1,2,3') && nums[1].endsWith(',18'), 'numbers start again ' + w, nums.join(' / '));
    ok(/26\s+songs\s+on\s+2\s+discs/.test(await text(p, 'main')), 'total ' + w); ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'no sideways scroll album ' + w);
    ok(await p.evaluate(() => [...document.querySelectorAll('.release .trk')].every(r => { const a = r.getBoundingClientRect(); return a.height >= 44; })), 'rows keep 44px ' + w);
    ok(await p.locator('.release svg.object').first().locator('g[style*=transform-origin]').count() === 2, 'two records in the sleeve ' + w);
    const count = () => p.evaluate(() => JSON.parse(sessionStorage['dub3-pl']).find(x => x.id === 'dishes')?.ids.length), was = await count();
    await p.click('[aria-label="Add disc 1 to a playlist"]'); await settled(p); await p.click('.menu-panel :is(button, a):has-text("Dishes")'); await p.waitForTimeout(200); const now = await count(); ok(now - was === 8, 'adding disc 1 adds its eight songs ' + w, `${was} to ${now}`);
  })),
  at('pages.html#album/16fb224d', 1200, async p => { ok(!await p.locator('.disc-part').count(), 'one disc has no disc heading'); ok(await p.locator('[data-act=panel][data-arg=note]').count() === 1, 'an admin edits any note'); }),
  at('pages.html?as=member#album/16fb224d', 1200, async p => { ok(!await p.locator('[data-act=panel][data-arg=note]').count(), 'a member edits only their own note'); }),
  at('pages.html#library/all?by=Geoff', 1200, async p => {
    await p.locator('main .cell a').first().click(); await p.waitForSelector('.release'); const btn = p.locator('[data-act=panel][data-arg=note]'); await btn.click();
    ok(await p.evaluate(() => document.activeElement.name === 'note'), 'the note takes focus'); await p.fill('[name=note]', 'Found this <b>in</b> a bin.'); await p.click('[data-form=note] button:has-text("Save")');
    ok(/Found this <b>in<\/b> a bin\./.test(await text(p, 'main')), 'the note shows as typed'); ok(await p.evaluate(() => document.activeElement.dataset.arg === 'note'), 'focus returns to the note button'); ok(await btn.innerText() === 'Edit note', 'button now edits');
    await btn.click(); await p.fill('[name=note]', ''); await p.click('[data-form=note] button:has-text("Save")'); ok(!/Found this/.test(await text(p, '.release')) && await btn.innerText() === 'Add a note', 'an emptied note goes');
  }),
]);
console.log(kind, good, 'passed', bad, 'failed'); await b.close();
process.exit(bad ? 1 : 0);
