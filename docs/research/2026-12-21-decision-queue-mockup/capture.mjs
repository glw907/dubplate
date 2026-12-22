// Captures every scene in scenes.js at 390 and 1280 px into captures/, full page, by Playwright's Chromium.
// Serve this folder first (README.md), then:
//   node capture.mjs [port] [--night] [scene ...]
// --night writes <scene>-night-<width>.png in the night palette instead.
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const require = createRequire('/var/home/glw907/Projects/dubplate/web/package.json');
const { chromium } = require('playwright');
const { GROUPS } = require(path.join(here, 'scenes.js'));

const args = process.argv.slice(2);
const port = /^\d+$/.test(args[0] || '') ? args.shift() : '8744';
const night = args.includes('--night');
const only = args.filter(a => !a.startsWith('--'));
const scenes = GROUPS.flatMap(([, items]) => items).filter(([id]) => !only.length || only.includes(id));

const browser = await chromium.launch();
for (const [id, , , , params = {}, phone = {}, desk = {}] of scenes) {
  for (const width of [390, 1280]) {
    const page = await browser.newPage({ viewport: { width, height: width === 390 ? 844 : 900 }, deviceScaleFactor: 1 });
    const qs = new URLSearchParams({ scene: id, ...params, ...(width === 390 ? phone : desk), ...(night ? { theme: 'night' } : {}) });
    await page.goto(`http://127.0.0.1:${port}/app.html?${qs}`, { waitUntil: 'networkidle' });
    await page.evaluate(() => document.fonts.ready);
    const file = path.join(here, 'captures', `${id}${night ? '-night' : ''}-${width}.png`);
    // A scene with an open dialog is shot at the viewport, with the row it asks about scrolled under it.
    const dialog = await page.$('dialog[open]');
    if (dialog) await page.evaluate(() => document.querySelector('.row-panel')?.closest('li')?.scrollIntoView({ block: 'center' }));
    await page.screenshot({ path: file, fullPage: !dialog });
    await page.close();
    console.log(path.basename(file));
  }
}
await browser.close();
