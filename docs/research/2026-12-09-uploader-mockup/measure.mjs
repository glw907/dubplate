// Renders every mockup scene at 390 and 1280 px in both palettes, saves a full-page PNG of each, and measures layout
// defects: sideways scrolling, elements past the right edge, clipped text, and tap targets under 44 px.
//
// Run from the repo root with the mockup served on 127.0.0.1:8742 (README.md) and web/node_modules installed:
//   node docs/research/2026-12-09-uploader-mockup/measure.mjs <out-dir> [scene,scene,...]
// SRC=<group|tiles|select|sentence> picks the source question's layout (default group).
//
// Known false positives, filtered from the summary line: a radio or toggle input whose wrapping label is the
// target ("INPUT", "<input> Use"), a screen-reader-only legend or label ("<legend>", "<span> Artist", "(opens in a new tab)",
// "<span> Title"), and the Discogs credit link, a 24 px inline target that meets WCAG 2.2's minimum.
import { createRequire } from 'node:module';
import { mkdir, writeFile } from 'node:fs/promises';

const require = createRequire(new URL('../../../web/package.json', import.meta.url));
const { chromium } = require('playwright');
const out = process.argv[2];
const only = process.argv[3] ? process.argv[3].split(',') : null;
await mkdir(out, { recursive: true });

const SCENES = ['first-visit', 'drag-over', 'wrong-files', 'before-upload', 'unlisted-at-selection', 'separate-tracks',
  'batch-sending', 'trouble', 'resume', 'signed-out', 'checking-matching', 'matched', 'push-back', 'push-back-published',
  'push-back-unlisted', 'rejected', 'history', 'every-state', 'pic-finding', 'pic-found', 'pic-compilation', 'pic-unlisted',
  'pick-photo', 'pick-cover', 'pick-none', 'art-sources', 'art-sources-connected', 'setup-spotify', 'setup-spotify-stale', 'setup-spotify-dots', 'setup-spotify-refused', 'setup-discogs', 'collection-14b'].filter(s => !only || only.includes(s));
const WIDTHS = [[390, 844, '1'], [1280, 900, '0']];
const THEMES = ['day', 'night'];

const browser = await chromium.launch();
const report = [];
for (const scene of SCENES) for (const [w, h, ios] of WIDTHS) for (const theme of THEMES) {
  const page = await browser.newPage({ viewport: { width: w, height: h } });
  const errors = [];
  page.on('pageerror', e => errors.push(String(e)));
  await page.goto(`http://127.0.0.1:8742/app.html?scene=${scene}&theme=${theme}&ios=${ios}&gaps=0&source=${process.env.SRC || 'group'}`);
  await page.waitForLoadState('networkidle');
  const name = `${scene}-${w}-${theme}`;
  if (theme === 'day' || scene.startsWith('pic') || scene.startsWith('pick') || scene.startsWith('art-sources') || scene.startsWith('setup'))
    await page.screenshot({ path: `${out}/${name}.png`, fullPage: true });
  const m = await page.evaluate(() => {
    const vw = document.documentElement.clientWidth;
    const issues = [];
    if (document.documentElement.scrollWidth > vw) issues.push(`page scrolls sideways: ${document.documentElement.scrollWidth} > ${vw}`);
    const label = el => (el.getAttribute('aria-label') || el.textContent || el.tagName).trim().replace(/\s+/g, ' ').slice(0, 40);
    for (const el of document.querySelectorAll('main *')) {
      const r = el.getBoundingClientRect();
      if (r.width === 0) continue;
      if (r.right > vw + 0.5) issues.push(`past the right edge by ${Math.round(r.right - vw)}px: <${el.tagName.toLowerCase()}> ${label(el)}`);
      if (el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).overflowX === 'hidden' && !el.matches('.jacket,.bar,.sl'))
        issues.push(`clips text: <${el.tagName.toLowerCase()}> ${label(el)}`);
    }
    for (const el of document.querySelectorAll('main button, main a, main summary, main input, main select, main label.btn')) {
      if (el.matches('input.sr-only, input[type=file]')) continue;
      const r = el.getBoundingClientRect();
      if (r.width === 0) continue;
      const inline = el.matches('a') && getComputedStyle(el).display === 'inline';
      if (!inline && (r.height < 44 || r.width < 24)) issues.push(`target ${Math.round(r.width)}x${Math.round(r.height)}: <${el.tagName.toLowerCase()}> ${label(el)}`);
    }
    return issues;
  });
  report.push({ name, issues: [...new Set(m)], errors });
  await page.close();
}
await browser.close();
await writeFile(`${out}/report.json`, JSON.stringify(report, null, 1));
const FALSE = /INPUT|<input> Use|<legend>|<span> (Artist|Title|\(opens in a new tab\))|Data provided/;
const real = report.flatMap(r => [...r.errors, ...r.issues.filter(i => !FALSE.test(i))].map(i => `${r.name}: ${i}`));
for (const line of real) console.log(line);
console.log(`scenes captured: ${report.length}; real defects: ${real.length}`);
