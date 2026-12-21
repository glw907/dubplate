// Compiles web/src/app.css against the mockup's HTML so every class the
// mockup uses exists in the real theme and component layer.
import { readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';

const web = '/var/home/glw907/Projects/dubplate/web';
const [, , htmlDir, outFile] = process.argv;
const require = createRequire(path.join(web, 'package.json'));
const { compile } = await import(require.resolve('@tailwindcss/node'));
const { Scanner } = await import(require.resolve('@tailwindcss/oxide'));

const base = path.join(web, 'src');
const css = (await readFile(path.join(base, 'app.css'), 'utf8')) + `\n@source "${htmlDir}/*.html";\n`;
const compiler = await compile(css, { base, onDependency() {} });
const scanner = new Scanner({
  sources: [
    { base: htmlDir, pattern: '*.html', negated: false },
    { base, pattern: '**/*.{svelte,ts}', negated: false }
  ]
});
const out = compiler.build(scanner.scan());
await writeFile(outFile, out);
console.log('wrote', outFile, out.length, 'bytes');
