// Pictures of every page and state. Usage: node capture.mjs <outdir> [widths] [themes] [filter]
// e.g. node capture.mjs /tmp/before 390,834,1200,1900 label,night library
import { createRequire } from 'node:module'; import { mkdirSync } from 'node:fs';
const pw = createRequire(process.env.PWDIR || new URL('../../../../web/package.json', import.meta.url))('playwright');
const [out, ws = '390,834,1200,1900', ts = 'label,night', filt = ''] = process.argv.slice(2), U = (process.env.BASE || 'http://127.0.0.1:8744/');
const b = await pw.chromium.launch(); const p0 = await b.newPage(); await p0.goto(U + 'pages.html#map'); await p0.waitForSelector('main h1');
const base = await p0.evaluate(() => { const l = []; for (const [, xs] of MAP) for (const [h, , k] of xs) { if (h.includes('.html')) { l.push(h); continue; } l.push('#' + h); for (const [s] of STATES[k || h] || []) if (s) l.push(`#${h}?s=${s}`); } for (const m of MAILS) l.push('#mail/' + m[0]); for (const s of SHARES) l.push('#shared/' + s.id); return [...new Set(l)]; });
const extra = ['#library', '#library?in=mine', '#library?in=cabin', '#library/all', '#library/all?in=any', '#library/playlists', '#library/playlists?in=any', '#library/albums', '#library/songs', '#library/all?in=any&fav=1', '#library/all?q=clash', '#album/c6ef8cb5', '#album/f1483df7', '#album/79b63ed2', '#album/aa000001', '#album/ab000003', 'builder.html?p=homer', 'builder.html?empty=1'];
const list = [...new Set([...base, ...extra])].filter(h => h.includes(filt)), jobs = [];
for (const w of ws.split(',')) for (const t of ts.split(',')) for (const h of list) for (const as of ['admin', 'member']) { if (as === 'member' && (h.includes('?s=') || !h.startsWith('#') || !/^#(library|waiting|add|album\/f1483df7|settings|covers|members|playlists)/.test(h))) continue; jobs.push([+w, t, h, as]); }
const n = jobs.length; const slow = [];
await Promise.all(Array.from({ length: 6 }, async () => { const c = await b.newContext({ reducedMotion: 'reduce' }), p = await c.newPage(); p.setDefaultTimeout(40000);
  while (jobs.length) { const [w, t, h, as] = jobs.shift(), d = `${out}/${w}-${t}`; mkdirSync(d, { recursive: true });
    const q = (as === 'member' ? 'as=member' : 'as=admin') + (t === 'night' ? '&theme=night' : ''), u = h.startsWith('#') ? `pages.html?${q}${h}` : h + (h.includes('?') ? '&' : '?') + (t === 'night' ? 'theme=night' : '');
    try { await p.setViewportSize({ width: w, height: 900 }); await p.goto('about:blank'); await p.goto(U + u); await p.waitForSelector('main h1, #playlist h1'); await p.waitForLoadState('networkidle'); await p.evaluate(() => document.fonts.ready); await p.waitForTimeout(80);
      await p.screenshot({ path: `${d}/${h.replace(/^#/, '').replace(/[^a-z0-9]+/gi, '_')}${as === 'member' ? '.member' : ''}.png`, fullPage: true, animations: 'disabled' }); } catch (e) { slow.push(`${w} ${t} ${h}: ${e.message.split('\n')[0]}`); } } await c.close(); }));
console.log(n + ' pictures'); slow.forEach(x => console.log(x)); await b.close();
