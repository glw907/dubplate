// Compiles web/src/app.css against the mockup's HTML so every class the
// mockup uses exists in the real theme and component layer.
import { readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';

const here = new URL('.', import.meta.url).pathname, web = path.resolve(here, '../../../web');
const htmlDir = here.slice(0, -1), outFile = path.join(here, 'css/app.css');
const require = createRequire(path.join(web, 'package.json'));
const { compile } = await import(require.resolve('@tailwindcss/node'));
const { Scanner } = await import(require.resolve('@tailwindcss/oxide'));

const base = path.join(web, 'src');
const css = (await readFile(path.join(base, 'app.css'), 'utf8')) + `\n@theme { --breakpoint-split: 44rem; }\n@source "${htmlDir}/*.{html,js}";\n`;
const compiler = await compile(css, { base, onDependency() {} });
const scanner = new Scanner({
  sources: [
    { base: htmlDir, pattern: '*.{html,js}', negated: false },
    { base, pattern: '**/*.{svelte,ts}', negated: false }
  ]
});
const out = compiler.build(scanner.scan());
await writeFile(outFile, out);
console.log('wrote', outFile, out.length, 'bytes');
