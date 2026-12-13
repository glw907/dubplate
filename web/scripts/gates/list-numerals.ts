/**
 * The list-numeral check. A numbered or ranked list marks each row with
 * a numeral, and every numeral takes the one `list-number` utility
 * (`src/lib/styles/components.css`): mono, tabular, semibold, and
 * start-aligned, so the numerals of every list sit on the list's left
 * edge and read as the same marker. A numeral that hand-rolls its own
 * type (`font-mono text-[13px] text-end`) drifts from that, as two did
 * before this check. A numeral is an element whose only content is a
 * counter expression such as `{i + 1}`. `src` is scanned for those in
 * `.svelte` files, with comments blanked, and each one whose opening
 * tag lacks the `list-number` class fails. The parser's own cases are
 * checked before every scan, since web/ has no unit-test runner. An
 * absent or empty `src` fails rather than passing on an empty
 * iteration, and the scan counts the numerals it saw.
 */
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { stripComments } from './g1.ts';
import { fail, isMainModule, walk } from './lib.ts';

const SRC_ROOT = 'src';

/** An element holding nothing but `{name + 1}`; group 1 is its tag, group 2 its attributes. */
const NUMERAL = /<([a-z][\w-]*)\b([^>]*)>\s*\{\s*[A-Za-z_$][\w$]*\s*\+\s*1\s*\}\s*<\/\1>/g;

const UTILITY = /(?:^|[\s"'{`])list-number(?=$|[\s"'}`])/;

interface Numeral {
  line: number;
  tag: string;
  styled: boolean;
}

/** Every numeral in `contents`, with whether its opening tag carries `list-number`. */
export function numerals(path: string, contents: string): Numeral[] {
  const text = stripComments(path, contents);
  const found: Numeral[] = [];
  for (const m of text.matchAll(NUMERAL)) {
    const line = text.slice(0, m.index).split('\n').length;
    found.push({ line, tag: m[0].slice(0, m[0].indexOf('>') + 1), styled: UTILITY.test(m[2]) });
  }
  return found;
}

/**
 * Each case's source and the numerals it must yield, as `styled`
 * flags, in order. A literal on each side: the cases cannot pass by
 * building their expectation with `numerals` itself.
 */
const CASES: { name: string; source: string; want: boolean[] }[] = [
  { name: 'the utility', source: '<span class="list-number w-[2ch]" aria-hidden="true">{i + 1}</span>', want: [true] },
  { name: 'the utility first', source: '<span class="list-number">{n+1}</span>', want: [true] },
  { name: 'a hand-rolled numeral', source: '<span class="text-end font-mono text-[13px] tabular-nums">{i + 1}</span>', want: [false] },
  { name: 'no spaces', source: '<span class="x">{index+1}</span>', want: [false] },
  { name: 'a dynamic class', source: '<span class={[\'list-number\', x]}>{i + 1}</span>', want: [true] },
  { name: 'a near-miss class', source: '<span class="not-list-number">{i + 1}</span>', want: [false] },
  { name: 'not a counter', source: '<span class="x">{total + 2}</span>', want: [] },
  { name: 'a sum with text around it', source: '<span class="x">Step {i + 1}</span>', want: [] },
  { name: 'a comment', source: '<!-- <span class="x">{i + 1}</span> -->', want: [] },
  { name: 'two in a file', source: '<li><b class="list-number">{i + 1}</b></li>\n<li><b class="y">{j + 1}</b></li>', want: [true, false] }
];

function checkParser(): void {
  for (const c of CASES) {
    const got = numerals('case.svelte', c.source).map((n) => n.styled);
    if (JSON.stringify(got) !== JSON.stringify(c.want)) {
      fail(`list-numerals: case "${c.name}" gave ${JSON.stringify(got)}, want ${JSON.stringify(c.want)}`);
    }
  }
}

function main(): void {
  checkParser();
  const files = walk(SRC_ROOT).filter((p) => p.endsWith('.svelte'));
  if (files.length === 0) fail(`list-numerals: no .svelte files under ${SRC_ROOT}`);
  let seen = 0;
  const bad: string[] = [];
  for (const file of files) {
    const path = join(SRC_ROOT, file);
    for (const n of numerals(path, readFileSync(path, 'utf8'))) {
      seen++;
      if (!n.styled) bad.push(`${path}:${n.line}: ${n.tag} hand-rolls a list numeral; give it the list-number class`);
    }
  }
  if (bad.length > 0) fail(`list-numerals:\n${bad.join('\n')}`);
  process.stdout.write(`list-numerals: ${seen} list numerals in ${files.length} .svelte files, all list-number\n`);
}

if (isMainModule(import.meta.url)) main();
