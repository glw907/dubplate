// The fresh reader's faults, each held by a check.
import { createRequire } from 'node:module';
const pw = createRequire(process.env.PWDIR || new URL('../../../../web/package.json', import.meta.url))('playwright');
const kind = process.argv[2] || 'chromium', U = (process.env.BASE || 'http://127.0.0.1:8744/'), b = await pw[kind].launch(), shots = process.argv[3];
let bad = 0, good = 0; const is = (t, got, want) => { const g = JSON.stringify(got), w = JSON.stringify(want); g === w ? good++ : (bad++, console.log('FAIL', kind, t, 'got', g, 'want', w)); };
const at = async (u, w, f, o = {}) => { const c = await b.newContext({ viewport: { width: w, height: 900 }, ...o }), p = await c.newPage(); p.setDefaultTimeout(8000); p.on('pageerror', e => is(u, e.message, '')); await p.goto(U + u); await p.waitForSelector('main h1'); try { await f(p); } catch (e) { is(u + ' ' + w, e.message.split('\n').slice(0, 3).join(' / '), ''); } await c.close(); };
const two = 'pages.html#album/c6ef8cb5', still = p => p.waitForFunction(() => { const m = document.querySelector('[popover]:popover-open'); if (!m) return false; const r = JSON.stringify(m.getBoundingClientRect()), s = window.__r === r; window.__r = r; return s && !m.getAnimations({ subtree: true }).length; }, null, { polling: 50 });
const picked = async p => (await p.locator('#picked').innerText()).replaceAll('\u00a0', ' ');
const touch = { hasTouch: true, ...(kind === 'firefox' ? {} : { isMobile: true }) };
await Promise.all([
  at('pages.html#library/all?by=Geoff', 1200, async p => {
    is('music you added is named for it', await p.locator('main h1, main .whole h2').allInnerTexts().then(l => l.some(x => x.trim() === 'Music you added')), true);
    await p.locator('nav a.nav-place', { hasText: 'Wright Family', visible: true }).first().click(); await p.waitForTimeout(500);
    is('Library opens all of it', await p.evaluate(() => location.hash), '#library'); await p.goBack(); await p.waitForTimeout(400);
    is('Back returns to the filtered view', await p.evaluate(() => location.hash), '#library/all?by=Geoff');
  }),
  at(two, 1200, async p => {
    const mine = await p.evaluate(() => Object.values(ALB).filter(a => a.by === ME).map(a => a.id).slice(0, 1)[0]); await p.goto(U + 'pages.html#album/' + mine); await p.waitForTimeout(500);
    await p.locator('[data-act=panel][data-arg=note]').click(); await p.fill('[name=note]', 'Half a thought'); await p.locator('[data-act=favalbum]').click(); is('a note survives Favorite', await p.inputValue('[name=note]'), 'Half a thought');
    await p.locator('[data-act=panel][data-arg=genres]').click(); is('a note survives Edit', await p.inputValue('[name=note]'), 'Half a thought');
    await p.locator('[data-form=note] [data-act=close]').click(); await p.locator('[data-act=panel][data-arg=note]').click(); is('Cancel does drop it', (await p.inputValue('[name=note]')).includes('Half a thought'), false);
  }),
  at('pages.html?libs=10#library', 900, async p => {
    const n = p.locator('[data-nav=more]'), m = p.locator('[data-nav=me]'); await n.click(); await still(p); await m.click(); await p.waitForTimeout(350);
    is('one press changes menus', await p.evaluate(() => [...document.querySelectorAll('.nav-menu')].map(x => x.id)), ['nav-me']); await m.click(); await p.waitForTimeout(350); is('a second press shuts it', await p.locator('.nav-menu').count(), 0);
    await n.click(); await still(p); const k = await p.locator('.nav-menu :is(a, button, input)').count(); for (let i = 0; i < k; i++) await p.keyboard.press(kind === 'webkit' ? 'Alt+Tab' : 'Tab'); await p.waitForTimeout(350); is('tabbing past the end shuts it', await p.locator('.nav-menu').count(), 0);
    is('every album has a number of its own', await p.evaluate(() => { const l = LIB.map(a => a.n); return [Math.min(...l) > 0, new Set(l).size === l.length]; }), [true, true]);
  }),
  at(two, 390, async p => {
    if (kind !== 'firefox') await p.locator('[data-act=picksongs]').tap(); else return;
    is('the boxes show', await p.evaluate(() => getComputedStyle(document.querySelector('[data-pick]')).opacity), '1'); await p.locator('[data-pick]').nth(1).tap(); await p.locator('[data-pick]').nth(2).tap(); is('two are chosen', (await picked(p)).startsWith('2 songs selected'), true);
    await p.locator('[data-act=unsel]').tap(); is('Done clears the count', await p.locator('#picked').count(), 0); is('Done puts the button back', /Add all to a playlist/.test(await p.locator('.release-main').innerText()), true);
  }, touch),
  at(two, 1200, async p => is('a mouse needs no button', await p.locator('[data-act=picksongs]').isVisible(), false)),
  at('pages.html#library/playlists', 1200, async p => {
    const art = q => p.evaluate(q => [...document.querySelectorAll(q)].map(i => i.getAttribute('href')), q), cell = await art('main a[href="#smart/month"] image, main li:has(a[href="#smart/month"]) image'); await p.goto(U + 'pages.html#smart/month'); await p.waitForSelector('#left image'); await p.waitForTimeout(300);
    const page = await art('#left image'); is('the sleeve is the same in both places', [cell.length > 0, cell], [true, page.slice(0, cell.length)]);
  }),
  at('pages.html#smart/loud', 390, async p => { await p.locator('[data-act=rulesopen]').first().click(); await p.waitForTimeout(500); is('the rules sheet takes focus', await p.evaluate(() => !!document.activeElement.closest('#pane[open]')), true); }),
  at('pages.html#smart/new', 390, async p => { await p.waitForTimeout(500); is('a new one takes focus', await p.evaluate(() => [!!document.activeElement.closest('#pane[open]'), document.querySelector('#rules h2').innerText.trim()]), [true, 'New smart playlist']); }),
  at('builder.html', 390, async p => { await p.locator('[data-act=sheet]').first().click(); await p.waitForTimeout(500); is('the builder sheet takes focus', await p.evaluate(() => !!document.activeElement.closest('#pane[open]')), true); }),
  at('pages.html#library', 1440, async p => {
    const top = () => p.evaluate(() => { scrollTo(0, 0); return Math.round(document.querySelector('.indexed > :first-child').getBoundingClientRect().top); }); const a = await top(); await p.goto(U + two); await p.waitForTimeout(500); const c = await top(); console.log(kind, 'index top: library', a, 'album', c);
  }),
  ...(shots ? [[two, 390], [two, 1440], [two, 1440, 1], [two, 768], ['pages.html#album/84899cad', 390], ['pages.html#album/84899cad', 1440], ['pages.html#library/all?by=Geoff', 1440], ['pages.html#smart/month', 1440], ['pages.html#smart/new', 390], ['pages.html#artist/The%20Clash', 1440]].map(([u, w, night], i) => at(night ? u.replace('#', '?theme=night#') : u, w, async p => { await p.waitForTimeout(700); await p.screenshot({ path: `${shots}/r${i}.png` }); }, w < 900 ? touch : {})) : []),
]);
await b.close(); console.log(kind, good, 'passed,', bad, 'failed');
process.exit(bad ? 1 : 0);
