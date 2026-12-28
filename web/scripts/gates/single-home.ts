/**
 * The single-home check. Each shared piece of the interface has one home
 * that writes it: the page shell's `main`, the alert component's alert
 * class, the confirm dialog's `alertdialog` role, and the rest of the
 * rows below. A copy written outside that home drifts from it, as the
 * setup page's copied status branches did from the admin shell's. Each
 * row names a pattern, the files allowed to carry it, and a ceiling: the
 * matches outside those files that are allowed to stand, which is none
 * unless the row says why. The scan fails when a row's count outside its
 * home rises past its ceiling, and passes when it falls, so a task that
 * moves copies home stays green and lowers the ceiling when it lands.
 *
 * `src` is scanned with comments blanked once per file through `g1.ts`'s
 * `stripComments`. The counter's own cases are checked before every
 * scan, since web/ has no unit-test runner, and an absent or empty `src`
 * fails rather than passing on an empty iteration.
 *
 * The interaction check (`interaction.ts`) runs last. Its values have
 * one home too, but a pattern cannot tell a hover rule from another, so
 * it reads the stylesheets instead.
 */
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { stripComments } from './g1.ts';
import { checkInteraction } from './interaction.ts';
import { fail, isMainModule, walk } from './lib.ts';

const SRC_ROOT = 'src';

const SCANNED = ['.svelte', '.ts', '.js', '.css'];

interface Row {
  name: string;
  /** Global; every match is one copy. */
  pattern: RegExp;
  /** Paths under `src` allowed to carry the pattern; one ending in `/` is a folder. */
  homes: string[];
  /** The extensions the row reads, when narrower than every scanned file. */
  extensions?: string[];
  ceiling: number;
}

const ROWS: Row[] = [
  { name: 'one-alert', pattern: /(?<![\w-])alert\s+alert-/g, homes: ['lib/components/Alert.svelte'], ceiling: 0 },
  { name: 'one-dialog', pattern: /role="alertdialog"/g, homes: ['lib/components/ConfirmDialog.svelte'], ceiling: 0 },
  { name: 'one-main', pattern: /<main(?![\w-])/g, homes: ['lib/components/PageShell.svelte'], ceiling: 0 },
  // The two left join a list of names and strip a file extension; neither derives the base root.
  { name: 'one-base-root', pattern: /\.slice\(0, -/g, homes: ['lib/api/request.ts'], ceiling: 2 },
  {
    name: 'one-printed-shadow',
    pattern: /--shadow-strength-card/g,
    homes: ['lib/styles/pages.css', 'lib/themes/'],
    ceiling: 0
  },
  // The two left are admin pages' reads, which tell the header the caller is no admin.
  { name: 'one-status-map', pattern: /code === 'forbidden'/g, homes: ['lib/admin/admin-list.svelte.ts'], ceiling: 2 },
  { name: 'scale-flow-space', pattern: /\[--flow-space:/g, homes: [], ceiling: 0 },
  { name: 'scale-text-wrap', pattern: /\[text-wrap:/g, homes: [], ceiling: 0 },
  { name: 'scale-text-px', pattern: /text-\[\d+px\]/g, homes: [], ceiling: 0 },
  // Hand-drawn glyphs; an `Icon.svelte` glyph in their place would change their shapes (BACKLOG #275).
  { name: 'one-icon', pattern: /<svg(?![\w-])/g, homes: ['lib/components/Icon.svelte'], ceiling: 8 },
  // 12px mono lines with no utility; moving them to `mono-data` changes their size.
  {
    name: 'one-mono',
    pattern: /(?<![\w-])font-mono(?![\w-])/g,
    homes: [],
    extensions: ['.svelte'],
    ceiling: 8
  }
];

/** The line of each match of `pattern` in `text`, whose comments the caller has blanked. */
function copies(text: string, pattern: RegExp): number[] {
  const lines: number[] = [];
  let line = 1;
  let from = 0;
  for (const m of text.matchAll(pattern)) {
    for (let i = text.indexOf('\n', from); i !== -1 && i < m.index; i = text.indexOf('\n', i + 1)) line++;
    from = m.index;
    lines.push(line);
  }
  return lines;
}

function rowNamed(name: string): Row {
  const row = ROWS.find((r) => r.name === name);
  if (row === undefined) fail(`single-home: no row named ${name}`);
  return row;
}

/**
 * Each case's row, file, and source, and the lines it must yield. A
 * literal on each side: the cases cannot pass by building their
 * expectation with `copies` itself.
 */
const CASES: { name: string; row: string; path: string; source: string; want: number[] }[] = [
  { name: 'a main', row: 'one-main', path: 'a.svelte', source: '<main id="main" tabindex="-1">', want: [1] },
  { name: 'a main in a comment', row: 'one-main', path: 'a.svelte', source: '<!-- <main id="main"> -->', want: [] },
  { name: 'a longer tag', row: 'one-main', path: 'a.svelte', source: '<main-nav>', want: [] },
  { name: 'two mains', row: 'one-main', path: 'a.svelte', source: '<main>\n</main>\n<main>', want: [1, 3] },
  { name: 'an alert class', row: 'one-alert', path: 'a.svelte', source: '<div class="alert alert-soft">', want: [1] },
  { name: 'an alert role', row: 'one-alert', path: 'a.svelte', source: '<div role="alert">', want: [] },
  { name: 'a modifier alone', row: 'one-alert', path: 'a.svelte', source: "'alert-warning'", want: [] },
  { name: 'an svg', row: 'one-icon', path: 'a.svelte', source: '<svg viewBox="0 0 24 24">', want: [1] },
  { name: 'a ts line comment', row: 'one-status-map', path: 'a.ts', source: "// code === 'forbidden'", want: [] },
  { name: 'a mono utility', row: 'one-mono', path: 'a.svelte', source: '<code class="font-mono text-sm">', want: [1] },
  { name: 'a mono-ish name', row: 'one-mono', path: 'a.svelte', source: '<code class="font-mono-tight">', want: [] },
  { name: 'a pixel size', row: 'scale-text-px', path: 'a.svelte', source: '<span class="text-[13px]">', want: [1] },
  { name: 'a flow space', row: 'scale-flow-space', path: 'a.svelte', source: '<div class="flow [--flow-space:.5rem]">', want: [1] },
  { name: 'a text wrap', row: 'scale-text-wrap', path: 'a.svelte', source: '<p class="[text-wrap:pretty]">', want: [1] },
  { name: 'a dialog role', row: 'one-dialog', path: 'a.svelte', source: '<div role="alertdialog">', want: [1] },
  { name: 'a card shadow', row: 'one-printed-shadow', path: 'a.css', source: 'var(--shadow-strength-card)', want: [1] }
];

function checkCounter(): void {
  for (const c of CASES) {
    const got = copies(stripComments(c.path, c.source), rowNamed(c.row).pattern);
    if (JSON.stringify(got) !== JSON.stringify(c.want)) {
      fail(`single-home: case "${c.name}" gave ${JSON.stringify(got)}, want ${JSON.stringify(c.want)}`);
    }
  }
}

function isHome(file: string, homes: string[]): boolean {
  return homes.some((home) => (home.endsWith('/') ? file.startsWith(home) : file === home));
}

function main(): void {
  checkCounter();
  const files = walk(SRC_ROOT).filter((p) => SCANNED.some((ext) => p.endsWith(ext)));
  if (files.length === 0) fail(`single-home: no scanned files under ${SRC_ROOT}`);
  const contents = new Map(
    files.map((file) => [file, stripComments(file, readFileSync(join(SRC_ROOT, file), 'utf8'))])
  );
  const over: string[] = [];
  const counts: string[] = [];
  for (const row of ROWS) {
    const found: string[] = [];
    for (const [file, text] of contents) {
      if (isHome(file, row.homes)) continue;
      if (row.extensions !== undefined && !row.extensions.some((ext) => file.endsWith(ext))) continue;
      for (const line of copies(text, row.pattern)) found.push(`${join(SRC_ROOT, file)}:${line}`);
    }
    counts.push(`single-home: ${row.name}: ${found.length}, ceiling ${row.ceiling}`);
    if (found.length > row.ceiling) {
      const home = row.homes.length === 0 ? 'no home' : row.homes.join(', ');
      over.push(`${row.name}: ${found.length} outside ${home}, ceiling ${row.ceiling}:\n  ${found.join('\n  ')}`);
    }
  }
  if (over.length > 0) fail(`single-home: ${over.join('\nsingle-home: ')}`);
  const interaction = checkInteraction(SRC_ROOT);
  process.stdout.write(`${counts.join('\n')}\n${interaction}\nsingle-home: passed, ${ROWS.length} rows over ${files.length} files\n`);
}

if (isMainModule(import.meta.url)) main();
