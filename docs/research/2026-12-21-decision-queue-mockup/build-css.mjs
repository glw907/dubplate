// Compiles web/src/app.css against the mockup's HTML, so every class the mockup uses exists in the app's own
// theme and component layer. The sources are this checkout's web/src; Tailwind's compiler comes from the first
// web/node_modules found, this checkout's or the primary checkout's.
//   node build-css.mjs            writes css/app.css beside this file
import fs from 'node:fs';
import { access, readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const web = path.resolve(here, '../../../web');
const tools = [web, '/var/home/glw907/Projects/dubplate/web'];
let nodeModules = null;
for (const dir of tools) {
  try { await access(path.join(dir, 'node_modules/@tailwindcss/node')); nodeModules = dir; break; } catch { /* next */ }
}
if (!nodeModules) throw new Error('no web/node_modules with @tailwindcss/node; run npm ci in web/');
const require = createRequire(path.join(nodeModules, 'package.json'));
const { compile } = await import(require.resolve('@tailwindcss/node'));
const { Scanner } = await import(require.resolve('@tailwindcss/oxide'));

// A bare import (`tailwindcss`, the `daisyui` plugin) resolves from the node_modules found above, so a checkout
// without its own can still be the source.
const resolve = require('enhanced-resolve');
const resolver = (conditions, mainFields) => resolve.ResolverFactory.createResolver({
  fileSystem: new resolve.CachedInputFileSystem(fs, 4000), useSyncFileSystemCalls: true,
  extensions: ['.css', '.js', '.json', '.mjs'], conditionNames: conditions, mainFields });
const cssResolver = resolver(['style', 'import'], ['style']);
const jsResolver = resolver(['node', 'import'], ['module', 'main']);
const bare = id => !id.startsWith('.') && !path.isAbsolute(id);
const from = r => (id, dir) => bare(id) ? new Promise(ok => r.resolve({}, nodeModules, id, {}, (e, p) => ok(e ? undefined : p))) : undefined;

const base = path.join(web, 'src');
const css = (await readFile(path.join(base, 'app.css'), 'utf8')) + `\n@source "${here}/*.html";\n`;
const compiler = await compile(css, { base, onDependency() {}, customCssResolver: from(cssResolver), customJsResolver: from(jsResolver) });
const scanner = new Scanner({
  sources: [
    { base: here, pattern: '*.{html,js}', negated: false },
    { base, pattern: '**/*.{svelte,ts}', negated: false }
  ]
});
const out = compiler.build(scanner.scan());
const outFile = path.join(here, 'css/app.css');
await writeFile(outFile, out);
console.log('wrote', outFile, out.length, 'bytes, from', base);
