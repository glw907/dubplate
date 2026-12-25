// Loads every page in every state and checks it against SYSTEM.md. Usage: node audit.mjs [width] [theme]
import { createRequire } from 'node:module';
import { existsSync, writeFileSync } from 'node:fs';
const pw = createRequire(process.env.PWDIR || new URL('../../../../web/package.json', import.meta.url))('playwright');
const W = +(process.argv[2] || 1200), T = process.argv[3] || '', U = (process.env.BASE || 'http://127.0.0.1:8744/'), b = await pw.chromium.launch();
const tab = async () => { const c = await b.newContext({ viewport: { width: W, height: 900 } }), p = await c.newPage(); p.setDefaultTimeout(8000); p.errs = []; p.on('pageerror', e => p.errs.push('script: ' + e.message)); p.on('response', r => r.status() >= 400 && p.errs.push(r.status() + ' ' + r.url().slice(U.length))); return p; };
const p = await tab();
const out = {}, fail = (at, t) => { (out[t] ??= []).push(at); };
await p.goto(U + 'pages.html#map'); await p.waitForSelector('main h1');
const base = await p.evaluate(() => { const l = []; for (const [, xs] of MAP) for (const [h, , k] of xs) { if (h.includes('.html')) { l.push(h); continue; } l.push('#' + h); for (const [s] of STATES[k || h] || []) if (s) l.push(`#${h}?s=${s}`); } for (const m of MAILS) l.push('#mail/' + m[0]); for (const s of SHARES) l.push('#shared/' + s.id); return l; });
const seenHref = new Set(base), queue = [...base], from = {}; const stats = [];
const visit = async (p, h, as) => { p.errs = []; const u = h.startsWith('#') ? `pages.html?as=${as}${T ? '&theme=' + T : ''}${h}` : h;
  try { await p.goto('about:blank'); await p.goto(U + u); await p.waitForSelector('main h1'); await p.waitForTimeout(40); } catch (e) { fail(`${h} (${as})`, 'did not load: ' + (p.errs[0] || e.message.split('\n')[0])); return []; }
  const r = await p.evaluate(() => { const m = document.querySelector('main'), vis = e => e.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) && !e.closest("dialog:not([open])"), q = s => [...m.querySelectorAll(s)].filter(vis), bad = [], mock = e => e.closest('.mock');
    const h1 = q('h1'); if (h1.length !== 1) bad.push(`${h1.length} h1s`);
    if (document.documentElement.scrollWidth > innerWidth + 1) bad.push('wider than the window by ' + (document.documentElement.scrollWidth - innerWidth));
    q('.row-words').forEach(e => { const w = e.getBoundingClientRect().width; if (w < 130) bad.push(`a row's words squeezed to ${Math.round(w)}px: ` + e.textContent.trim().slice(0, 30)); });
    const pr = q('.btn-primary').filter(e => !mock(e)); if (pr.length > 1) bad.push(`${pr.length} solid red buttons: ` + pr.map(e => e.textContent.trim()).join(' / '));
    q('.btn').forEach(e => { const t = e.textContent.trim(); if (!t && !e.getAttribute('aria-label')) bad.push('a button with no name'); if (e.getBoundingClientRect().height + (getComputedStyle(e, '::before').position === 'absolute' ? 8 : 0) < 43.5) bad.push('short button: ' + t); });
    q('input:not([type=hidden]),select,textarea').forEach(e => { if (!e.labels?.length && !e.getAttribute('aria-label') && !e.getAttribute('aria-labelledby')) bad.push('a field with no label: ' + (e.name || e.type)); });
    const ids = [...document.querySelectorAll('[id]')].map(e => e.id), dup = ids.filter((x, i) => ids.indexOf(x) !== i); if (dup.length) bad.push('id used twice: ' + [...new Set(dup)].join());
    const names = LIB.flatMap(a => [a.title, a.artist, ...a.songs.map(t => t.title)]).filter(t => /collection|['’]/i.test(t)); let tx = m.innerText.replaceAll('Geoff’s personal music collection.', '').replaceAll("Geoff's personal music collection.", ''); for (const t of names) tx = tx.replaceAll(t, ''); for (const w of [/undefined|\bNaN\b|\[object/, /Unlisted/, /unlisted music/, /collection\b/i, /app password/i, /listening volume/i, /\bApprovals\b/, /\u2014/, /\w'\w/, /mid3v2/, / · /, /→/]) { const k = tx.match(w); if (k) bad.push(`word: “${k[0]}” in “${tx.slice(Math.max(0, k.index - 30), k.index + 30).replace(/\n/g, ' ')}”`); }
    const hs = q('h1,h2,h3,h4').map(e => +e.tagName[1]); hs.forEach((n, i) => { if (i && n > hs[i - 1] + 1) bad.push(`heading jumps from h${hs[i - 1]} to h${n}`); });
    const acts = [...document.querySelectorAll('[data-act]')].filter(e => !A[e.dataset.act]).map(e => e.dataset.act); if (acts.length) bad.push('nothing handles: ' + [...new Set(acts)].join());
    q('[data-act=stub]').forEach(e => bad.push('stub: ' + (e.textContent.trim() || e.getAttribute('aria-label')) + ' | ' + e.dataset.arg));
    q('form[data-form]').forEach(e => { const k = e.dataset.form; if (!FORMS[k] && !k.startsWith('set:') && !['genres', 'note', 'libset', 'tolib', 'decline'].includes(k)) bad.push('form nothing handles: ' + k); });
    return { bad, h: h1[0]?.textContent.trim(), miss: !!m.querySelector('[data-missing]') || /couldn’t find|isn’t here|No such/i.test(h1[0]?.textContent || ''), links: [...document.querySelectorAll('a[href]')].map(a => a.getAttribute('href')) }; }).catch(e => ({ bad: ['audit: ' + e.message.split('\n')[0]], links: [] }));
  [...p.errs, ...r.bad].forEach(x => fail(`${h} (${as})`, x)); if (r.miss && !/error/.test(h)) fail(`${h} from ${from[h] || 'the map'}`, 'leads to a missing page'); return r.links; };
let n = 0; const kinds = {};
const todo = queue.map(h => [h, 'admin']).concat(base.filter(x => x.startsWith('#') && !x.includes('?s=')).map(h => [h, 'member'])); let busy = 0;
const work = async p => { while (todo.length || busy) { const j = todo.shift(); if (!j) { await new Promise(r => setTimeout(r, 30)); continue; } busy++; n++; const [h, as] = j, links = await visit(p, h, as); busy--; for (const l of links) { if (l === '#' || l === '') { fail(h, 'link to nowhere'); continue; } if (/^(https?:|mailto:|\?)/.test(l)) continue; const k = l.replace(/^pages\.html/, ''); if (seenHref.has(k) || k === '') continue; seenHref.add(k); from[k] = h; const shape = k.replace(/(album|artist)\/.*/, '$1').replace(/=[^&]*/g, '='); kinds[shape] = (kinds[shape] || 0) + 1; if (kinds[shape] <= 3) todo.push([k, 'admin']); } } };
await Promise.all([p, ...await Promise.all([...Array(5)].map(tab))].map(work));
console.log(`${n} pages at ${W}`); for (const [t, l] of Object.entries(out).sort((a, b) => b[1].length - a[1].length)) console.log(`${l.length}x ${t.slice(0, 230)}\n     ${l.slice(0, 4).join('  ')}`);
await b.close();
