// Measures every scene at 390 and 1280 px in both palettes, by Playwright's Chromium, and prints each failure:
//   targets   a control under 44 by 44 px (a button, a link styled as one, a field, a choice, a menu item)
//   overflow  a page wider than its viewport
//   contrast  text under 4.5:1 against the surface it sits on (the text's own opacity and its fill composited),
//             busy and disabled controls included
//   nontext   a raised button, busy and guarded ones included, whose fill and rule both sit under 3:1 (1.4.11)
//   classes   a class in the markup that no loaded stylesheet names
// Serve this folder first (README.md), then: node measure.mjs [port]
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const require = createRequire('/var/home/glw907/Projects/dubplate/web/package.json');
const { chromium } = require('playwright');
const { GROUPS } = require(path.join(here, 'scenes.js'));
const port = process.argv[2] || '8744';

function probe() {
  const out = { targets: [], overflow: null, contrast: [], nontext: [], classes: [] };
  // Any CSS color (oklab and color-mix included) to sRGB with alpha, through a 1 px canvas.
  const cx = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext('2d', { willReadFrequently: true });
  const parse = c => { cx.clearRect(0, 0, 1, 1); cx.fillStyle = '#000'; cx.fillStyle = c; cx.fillRect(0, 0, 1, 1); const [r, g, b, a] = cx.getImageData(0, 0, 1, 1).data; return { r, g, b, a: a / 255 }; };
  const over = (top, under) => ({ r: top.r * top.a + under.r * (1 - top.a), g: top.g * top.a + under.g * (1 - top.a), b: top.b * top.a + under.b * (1 - top.a), a: 1 });
  const lum = ({ r, g, b }) => [r, g, b].map(v => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; })
    .reduce((s, v, i) => s + v * [0.2126, 0.7152, 0.0722][i], 0);
  const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
  const visible = el => { const r = el.getBoundingClientRect(); const s = getComputedStyle(el); return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && !el.closest('.sr-only'); };
  // The surface under an element: every ancestor's fill, composited from the page up.
  const ground = el => {
    const fills = [];
    for (let n = el; n; n = n.parentElement) { const c = parse(getComputedStyle(n).backgroundColor); if (c.a > 0) fills.push(c); if (c.a === 1) break; }
    let g = { r: 255, g: 255, b: 255, a: 1 };
    for (const f of fills.reverse()) g = over(f, g);
    return g;
  };
  const opacity = el => { let o = 1; for (let n = el; n; n = n.parentElement) o *= Number(getComputedStyle(n).opacity); return o; };
  const name = el => `${el.tagName.toLowerCase()}${el.id ? '#' + el.id : ''} “${(el.textContent || el.getAttribute('aria-label') || '').trim().slice(0, 40)}”`;

  for (const el of document.querySelectorAll('main .btn, header .btn, main input:not([type=radio]):not([type=checkbox]):not(.input > input), main .input:has(> input), main select, main textarea, .choice, .menu li > :is(a,button), .nav-place, .swap')) {
    if (!visible(el)) continue;
    const r = el.getBoundingClientRect();
    if (r.height < 43.5 || r.width < 43.5) out.targets.push(`${name(el)} ${r.width.toFixed(0)}x${r.height.toFixed(1)}`);
  }
  // An action group whose buttons wrap so that one stands alone on a line (the upload page's rule).
  for (const g of document.querySelectorAll('main .flex.flex-wrap.gap-2')) {
    const kids = [...g.children].filter(visible);
    if (kids.length < 2) continue;
    const lines = new Map();
    for (const k of kids) { const t = Math.round(k.getBoundingClientRect().top); lines.set(t, (lines.get(t) || 0) + 1); }
    if (lines.size > 1 && [...lines.values()].includes(1) && innerWidth >= 1000) out.targets.push(`lone button in “${kids.map(k => k.textContent.trim()).join(' | ').slice(0, 80)}”`);
  }
  if (document.documentElement.scrollWidth > innerWidth) out.overflow = `${document.documentElement.scrollWidth} > ${innerWidth}`;
  const seen = new Set();
  for (const el of document.querySelectorAll('body *')) {
    if (!visible(el) || el.closest('svg, .mail-stage')) continue;
    const own = [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim());
    if (!own) continue;
    const s = getComputedStyle(el);
    const fg = parse(s.color); fg.a *= opacity(el);
    const bg = ground(el);
    const r = ratio(over(fg, bg), bg);
    if (r < 4.5) { const k = name(el); if (!seen.has(k)) { seen.add(k); out.contrast.push(`${k} ${r.toFixed(2)}:1`); } }
  }
  // Non-text contrast (1.4.11) of every raised button, busy and guarded ones included: its fill or its rule must
  // stand 3:1 off the surface under it.
  for (const el of document.querySelectorAll('main .btn:not(.btn-ghost):not(.btn-link), dialog .btn')) {
    if (!visible(el)) continue;
    const under = ground(el.parentElement);
    const s = getComputedStyle(el);
    const fill = over(parse(s.backgroundColor), under);
    const edge = over(parse(s.borderTopColor), under);
    const best = Math.max(ratio(fill, under), parseFloat(s.borderTopWidth) > 0 ? ratio(edge, under) : 1);
    if (best < 3) out.nontext.push(`${name(el)} ${best.toFixed(2)}:1`);
  }
  const known = new Set();
  const walk = rules => { for (const rule of rules) { if (rule.selectorText) for (const m of rule.selectorText.matchAll(/\.((?:\\.|[\w-])+)/g)) known.add(m[1].replace(/\\(.)/g, '$1')); if (rule.cssRules) walk(rule.cssRules); } };
  for (const sheet of document.styleSheets) walk(sheet.cssRules);
  const used = new Set([...document.querySelectorAll('[class]')].flatMap(e => [...e.classList]));
  out.classes = [...used].filter(c => !known.has(c));
  return out;
}

const browser = await chromium.launch();
const missing = new Set();
let fails = 0;
for (const [id, , , , params = {}, phone = {}, desk = {}] of GROUPS.flatMap(([, i]) => i)) {
  for (const theme of ['day', 'night']) for (const width of [390, 1280]) {
    const page = await browser.newPage({ viewport: { width, height: 900 } });
    const qs = new URLSearchParams({ scene: id, theme, ...params, ...(width === 390 ? phone : desk) });
    await page.goto(`http://127.0.0.1:${port}/app.html?${qs}`, { waitUntil: 'networkidle' });
    const r = await page.evaluate(probe);
    const tag = `${id} ${theme} ${width}`;
    for (const t of r.targets) { console.log(`targets   ${tag}: ${t}`); fails++; }
    if (r.overflow) { console.log(`overflow  ${tag}: ${r.overflow}`); fails++; }
    for (const c of r.contrast) { console.log(`contrast  ${tag}: ${c}`); fails++; }
    for (const c of r.nontext) { console.log(`nontext   ${tag}: ${c}`); fails++; }
    for (const c of r.classes) missing.add(c);
    await page.close();
  }
}
await browser.close();
if (missing.size) console.log(`classes   no rule names: ${[...missing].sort().join(' ')}`);
console.log(`${fails} failures`);
