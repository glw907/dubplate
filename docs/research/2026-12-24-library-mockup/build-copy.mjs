// Bundles the app's own copy files into copy.js, so the mockup says what the app says, word for word.
import { createRequire } from 'node:module';
import { writeFile, rm } from 'node:fs/promises';
const web = new URL('../../../web/', import.meta.url).pathname, r = createRequire(web + 'package.json');
const { build } = await import(r.resolve('vite'));
const f = ['deck', 'covers', 'setup', 'upload', 'playback', 'memberstate', 'pictures'], entry = new URL('./copy-entry.tmp.js', import.meta.url).pathname;
await writeFile(entry, f.map(x => `export * as ${x} from '${web}src/lib/copy/${x}.ts';`).join('\n'));
try {
  const out = await build({ configFile: false, logLevel: 'warn', root: new URL('.', import.meta.url).pathname, resolve: { alias: { $lib: web + 'src/lib' } },
    build: { write: false, minify: false, lib: { entry, formats: ['iife'], name: 'COPY', fileName: 'copy' } } });
  await writeFile(new URL('./copy.js', import.meta.url), (Array.isArray(out) ? out[0] : out).output[0].code);
} finally { await rm(entry, { force: true }); }
