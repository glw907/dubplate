/**
 * The root-absolute check. The server mounts the app under an operator's
 * prefix, so every page link, fetch, navigation, and asset reference must
 * compose from the runtime base; a URL that starts at `/` escapes the
 * prefix. `src` is scanned for root-absolute `href`, `src`, `srcset`,
 * `action`, and `formaction` attributes, and for the navigation and
 * request sinks that take a URL literal: `fetch`, `goto`, a `location`
 * write, `window.open`, `new URL`, `new Request`, and `sendBeacon`. A
 * URL built in a variable escapes any source scan, so the rendered leg
 * also fails every row on a request that leaves the prefix. `src`'s
 * CSS is not scanned, because an `@font-face` source must be
 * root-absolute for Vite to rewrite it; the built stylesheets are
 * scanned instead, since a root-absolute `url()` that survives the
 * build is the real defect. An absent or empty `src`, or a build with
 * no stylesheet, fails rather than passing on an empty iteration.
 */
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { stripComments } from './g1.ts';
import { fail, isMainModule, walk } from './lib.ts';

const SRC_ROOT = 'src';
const BUILT_CSS_ROOT = join('build', '_app', 'immutable', 'assets');
const SCANNED_EXTENSIONS = ['.svelte', '.ts', '.js', '.html'];

/**
 * Each opening quote may follow a Svelte expression brace, so
 * `href={'/x'}` and ``href={`/x`}`` count as well as `href="/x"`. Each
 * match runs on to the URL's end, so a failure names the URL. A
 * `srcset` is read by {@link srcsetViolations} instead, candidate by
 * candidate.
 */
const SOURCE_PATTERNS: RegExp[] = [
  /\b(?:href|src|action|formaction)\s*=\s*\{?\s*["'`]\/[^"'`\s]*/g,
  /\b(?:fetch|goto|sendBeacon|window\.open|location\.assign|location\.replace)\s*\(\s*["'`]\/[^"'`\s]*/g,
  /\bnew\s+(?:URL|Request)\s*\(\s*["'`]\/[^"'`\s]*/g,
  /\blocation(?:\.href)?\s*=\s*["'`]\/[^"'`\s]*/g
];

const CSS_URL = /\burl\(\s*["']?\/[^"')\s]*/g;

interface Violation {
  path: string;
  line: number;
  match: string;
}

function scan(path: string, contents: string, patterns: RegExp[]): Violation[] {
  const violations: Violation[] = [];
  contents.split('\n').forEach((line, i) => {
    for (const re of patterns) {
      for (const m of line.matchAll(re)) {
        violations.push({ path, line: i + 1, match: m[0] });
      }
    }
  });
  return violations;
}

const SRCSET_VALUE = /\bsrcset\s*=\s*\{?\s*["'`]([^"'`]*)/g;

/**
 * The URL of each candidate in a `srcset` value, split as the HTML
 * standard's srcset parser does: a URL runs to the next whitespace, so
 * the comma inside a `data:` URL (`data:image/jpeg;base64,/9j/...`) is
 * part of that URL and never starts a candidate. A URL that ends in
 * commas ends its candidate; otherwise its descriptors run to the next
 * comma outside parentheses.
 */
function srcsetURLs(value: string): string[] {
  const urls: string[] = [];
  let i = 0;
  while (i < value.length) {
    while (i < value.length && (/\s/.test(value[i]) || value[i] === ',')) i++;
    if (i >= value.length) break;
    let end = i;
    while (end < value.length && !/\s/.test(value[end])) end++;
    let url = value.slice(i, end);
    i = end;
    if (url.endsWith(',')) {
      url = url.replace(/,+$/, '');
    } else {
      let depth = 0;
      while (i < value.length && (depth > 0 || value[i] !== ',')) {
        if (value[i] === '(') depth++;
        if (value[i] === ')') depth = Math.max(0, depth - 1);
        i++;
      }
    }
    if (url !== '') urls.push(url);
  }
  return urls;
}

/**
 * A root-absolute URL in any `srcset` candidate. A value that
 * interpolates (`${...}`) cannot be split until it renders, since the
 * expression may end in a descriptor, so it also fails on any comma
 * followed by `/`.
 */
function srcsetViolations(path: string, contents: string): Violation[] {
  const violations: Violation[] = [];
  contents.split('\n').forEach((line, i) => {
    for (const m of line.matchAll(SRCSET_VALUE)) {
      for (const url of srcsetURLs(m[1])) {
        if (url.startsWith('/')) violations.push({ path, line: i + 1, match: `srcset candidate ${url}` });
      }
      if (m[1].includes('${') && /,\s*\//.test(m[1])) {
        violations.push({ path, line: i + 1, match: `interpolated srcset ${m[1]}` });
      }
    }
  });
  return violations;
}

/**
 * The parser's own cases, each with its expected candidate URLs as a
 * literal, checked before every scan: web/ has no unit-test runner, so
 * the gate proves its parser on each run instead.
 */
const SRCSET_CASES: { value: string; want: string[] }[] = [
  { value: 'a.png 1x, /b.png 2x', want: ['a.png', '/b.png'] },
  { value: ',/a.jpg 1x', want: ['/a.jpg'] },
  { value: ' , /a.jpg 1x', want: ['/a.jpg'] },
  { value: ' /a.jpg 1x', want: ['/a.jpg'] },
  { value: 'data:image/jpeg;base64,/9j/AAA 1x', want: ['data:image/jpeg;base64,/9j/AAA'] },
  { value: 'data:image/png;base64,/9j/x, /bad.png 2x', want: ['data:image/png;base64,/9j/x', '/bad.png'] },
  { value: 'a.png,/b.png', want: ['a.png,/b.png'] },
  { value: 'a.png (max-width: 1, 2) 1x, /b.png', want: ['a.png', '/b.png'] }
];

function checkSrcsetParser(): void {
  for (const c of SRCSET_CASES) {
    const got = srcsetURLs(c.value);
    if (JSON.stringify(got) !== JSON.stringify(c.want)) {
      fail(`root-absolute: srcset ${JSON.stringify(c.value)} split as ${JSON.stringify(got)}, want ${JSON.stringify(c.want)}`);
    }
  }
}

function scanSource(path: string, contents: string): Violation[] {
  const stripped = stripComments(path, contents);
  return [...scan(path, stripped, SOURCE_PATTERNS), ...srcsetViolations(path, stripped)];
}

function scanBuiltCSS(path: string, contents: string): Violation[] {
  return scan(path, stripComments(path, contents), [CSS_URL]);
}

function main(): void {
  checkSrcsetParser();
  const sources = walk(SRC_ROOT).filter((rel) => SCANNED_EXTENSIONS.some((ext) => rel.endsWith(ext)));
  if (sources.length === 0) {
    fail(`root-absolute: ${SRC_ROOT} holds no markup or script; an empty iteration is not a pass.`);
  }
  const stylesheets = walk(BUILT_CSS_ROOT).filter((rel) => rel.endsWith('.css'));
  if (stylesheets.length === 0) {
    fail(`root-absolute: ${BUILT_CSS_ROOT} holds no stylesheet; run the build first.`);
  }

  const violations = [
    ...sources.flatMap((rel) =>
      scanSource(join(SRC_ROOT, rel), readFileSync(join(SRC_ROOT, rel), 'utf8'))
    ),
    ...stylesheets.flatMap((rel) =>
      scanBuiltCSS(join(BUILT_CSS_ROOT, rel), readFileSync(join(BUILT_CSS_ROOT, rel), 'utf8'))
    )
  ];
  if (violations.length > 0) {
    const lines = violations.map((v) => `${v.path}:${v.line}: ${v.match}`);
    fail(
      `root-absolute: ${violations.length} root-absolute URL(s); compose each from the runtime base:\n${lines.join('\n')}`
    );
  }
  process.stdout.write(
    `root-absolute: passed, read ${sources.length} source file(s) and ${stylesheets.length} built stylesheet(s).\n`
  );
}

if (isMainModule(import.meta.url)) {
  main();
}
