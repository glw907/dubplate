/**
 * The interaction check, which `single-home.ts` runs. Record 0099 gives
 * every control one grammar of hover, press, and motion, and its values
 * are the tokens in `lib/themes/interaction.css`. This check refuses
 * three things written anywhere else:
 *
 * - `timing`: an authored duration or curve, and any delay, since the
 *   grammar has none.
 * - `fill`: a hover or press fill that is not one of the tokens. Only a
 *   hover or press rule is read, so a tint at rest is free.
 * - `hover-media`: a hover outside `@media (hover: hover)`, which a
 *   touch screen would leave stuck on.
 *
 * It reads every stylesheet and component `<style>` block under `src` through
 * PostCSS, and every class name in markup and script, as written: a
 * name joined from parts at run time is not seen, and Tailwind compiles
 * none either. A `style` attribute or directive, a Svelte transition, and
 * motion started from script are outside it, and the reviewer holds them.
 */
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import postcss, { type AtRule, type ChildNode, type Container, type Rule } from 'postcss';
import { parse } from 'svelte/compiler';
import { stripComments } from './g1.ts';
import { fail, walk } from './lib.ts';

/** The tokens' home. Its `@theme` block is the one place a value may be written. */
const TOKENS_FILE = 'lib/themes/interaction.css';

/** Each file the check passes over, and why. One that no longer needs its excuse fails the check. */
const EXCUSED: { file: string; reason: string }[] = [
  {
    file: 'lib/styles/daisyui-overrides.css',
    reason: 'the reduced-motion switch (W9.3) sets every duration and delay to 0 s, which no token should offer'
  },
  {
    file: 'lib/upload/pictures/Picker.svelte',
    reason: 'a picture tile brightens on hover, and it is the only one, so the value has no token yet'
  }
];

type Kind = 'timing' | 'fill' | 'hover-media';

interface Finding {
  line: number;
  kind: Kind;
  text: string;
}

interface Tokens {
  /** Durations and curves, as custom property names. */
  timing: Set<string>;
  /** Hover and press fills, as custom property names. */
  fill: Set<string>;
}

/** What one file, or one part of it, gave: its findings and how much was read. */
interface Reading {
  findings: Finding[];
  declarations: number;
}

const TIMING_PROPERTY = /^(?:-webkit-)?(?:transition|animation)(?:-(?:duration|delay|timing-function))?$/;
const TIMING_CUSTOM_PROPERTY = /^--(?:[\w-]+-)?(?:transition|animation|animate|duration|delay|ease)(?:-|$)/;
const TIME = /(?<![\w.#-])[-+]?(?:\d*\.)?\d+m?s(?![\w-])/i;
const CURVE_FUNCTION = /(?<![\w-])(?:cubic-bezier|steps|linear)\(/i;
const CURVE_KEYWORD = /(?<![\w-])(?:linear|ease|ease-in|ease-out|ease-in-out|step-start|step-end)(?![\w-])/i;

const FILL_PROPERTY = /^(?:background(?:-color|-image)?|(?:-webkit-)?(?:backdrop-)?filter|--color-[\w-]+|--[\w-]+-(?:bg|color))$/;
/** A value that paints nothing of its own. */
const NO_FILL = /^(?:none|transparent|inherit|initial|unset|revert|revert-layer)$/;

// An underscore ends the name, because Tailwind writes a space as one.
const HOVER = /(?<!\\|:not\():hover(?![a-z\d-])/i;
const INTERACTING = /(?<!\\|:not\():(?:hover|active)(?![a-z\d-])/i;
/** Tailwind's own variants; it compiles each hover one inside `(hover: hover)`. */
const HOVER_VARIANT = /^(?:(?:group|peer|in|has)-)*hover(?:\/[\w-]+)?$/;
const INTERACTING_VARIANT = /^(?:(?:group|peer|in|has)-)*(?:hover|active)(?:\/[\w-]+)?$/;
const FILL_UTILITY = /^-?(?:(?:bg|btn|from|via|to|brightness|contrast|saturate|hue-rotate|filter)-|(?:grayscale|invert|sepia)(?:-|$)|backdrop-)/;

function isAuthoredTiming(property: string, value: string, tokens: Tokens): boolean {
  const written = value.replace(/"[^"]*"|'[^']*'/g, '');
  if (TIME.test(written) || CURVE_FUNCTION.test(written)) return true;
  if (!TIMING_PROPERTY.test(property) && !TIMING_CUSTOM_PROPERTY.test(property)) return false;
  // The second time in one layer of a shorthand is its delay.
  const allowed = /-delay(?:-|$)/.test(property) ? 0 : 1;
  return postcss.list.comma(written).some((layer) => {
    let durations = 0;
    const rest = layer.replace(/var\((--[\w-]+)\)/g, (whole, name: string) => {
      if (!tokens.timing.has(name)) return whole;
      if (name.includes('duration')) durations++;
      return ' ';
    });
    return /var\(|calc\(/.test(rest) || CURVE_KEYWORD.test(rest) || durations > allowed;
  });
}

function isAuthoredFill(property: string, value: string, tokens: Tokens): boolean {
  if (!FILL_PROPERTY.test(property) || NO_FILL.test(value)) return false;
  const token = /^var\((--[\w-]+)\)$/.exec(value);
  return token === null || !tokens.fill.has(token[1]);
}

function isHoverMedia(node: AtRule): boolean {
  return node.name === 'media' && node.params.split(',').every((query) => /^(?!.*\b(?:not|or)\b).*\(hover:\s*hover\)/.test(query));
}

/** One class name. A variant's brackets may hold a delimiter, and an array's opening bracket, which a quote follows, is not one. */
const CLASS_NAME = /(?:(?:(?<=-)\[|\[(?!["'`]))(?:[^\s[\]]|\[[^\s[\]]*\])*\]|[^\s"'`<>{}=;])+/g;

/** Splits a class name on the colons outside its brackets: its variants, then its utility. */
function splitClass(name: string): string[] {
  const parts = [''];
  let depth = 0;
  for (const ch of name) {
    if (ch === '[' || ch === '(') depth++;
    else if (ch === ']' || ch === ')') depth = Math.max(0, depth - 1);
    if (ch === ':' && depth === 0) parts.push('');
    else parts[parts.length - 1] += ch;
  }
  return parts;
}

/** What is wrong with one class name. `interacting` says that the rule applying it is a hover or press rule. */
function classFaults(name: string, tokens: Tokens, interacting = false): Kind[] {
  const variants = splitClass(name);
  const utility = (variants.pop() ?? '').replace(/^!|!$/g, '');
  const faults: Kind[] = [];
  // A selector in a variant's brackets, which Tailwind wraps in no query.
  if (variants.some((v) => HOVER.test(v))) faults.push('hover-media');
  const active = interacting || variants.some((v) => INTERACTING.test(v) || INTERACTING_VARIANT.test(v));

  const arbitrary = /^\[([\w-]+):(.*)\]$/.exec(utility);
  if (arbitrary !== null) {
    const value = arbitrary[2].replaceAll('_', ' ');
    if (isAuthoredTiming(arbitrary[1], value, tokens)) faults.push('timing');
    if (active && isAuthoredFill(arbitrary[1], value, tokens)) faults.push('fill');
    return faults;
  }
  const timing = /^-?(duration|ease|delay|animate)-(.+)$/.exec(utility);
  if (timing !== null) {
    const [, family, value] = timing;
    const named =
      (family === 'duration' && tokens.timing.has(`--transition-duration-${value}`)) ||
      (family === 'ease' && tokens.timing.has(`--ease-${value}`)) ||
      (family === 'animate' && value === 'none');
    if (!named) faults.push('timing');
  }
  if (active && FILL_UTILITY.test(utility)) {
    const value = utility.replace(/^(?:bg|(?:backdrop-)?filter)-/, '');
    if (!NO_FILL.test(value) && !tokens.fill.has(`--color-${value}`)) faults.push('fill');
  }
  return faults;
}

/** Reads one stylesheet, or a `<style>` block whose text starts on `firstLine`. */
function readStyles(css: string, tokens: Tokens, inTokensFile = false, firstLine = 1): Reading {
  const findings: Finding[] = [];
  let declarations = 0;
  const lineOf = (node: ChildNode) => firstLine - 1 + (node.source?.start?.line ?? 1);

  function visit(parent: Container<ChildNode>, hover: boolean, interacting: boolean, media: boolean): void {
    const theme = inTokensFile && parent.type === 'atrule' && (parent as AtRule).name === 'theme';
    const direct = parent.some((child) => child.type === 'decl' || (child.type === 'atrule' && child.name === 'apply'));
    if (hover && !media && direct) {
      const text = parent.type === 'rule' ? (parent as Rule).selector : `@${(parent as AtRule).name} ${(parent as AtRule).params}`;
      findings.push({ line: lineOf(parent as ChildNode), kind: 'hover-media', text: text.replace(/\s+/g, ' ') });
    }
    parent.each((node) => {
      const line = lineOf(node);
      if (node.type === 'decl') {
        declarations++;
        const text = `${node.prop}: ${node.value}`;
        if (!(theme && node.prop.startsWith('--')) && isAuthoredTiming(node.prop, node.value, tokens)) {
          findings.push({ line, kind: 'timing', text });
        }
        const redefines = !theme && tokens.fill.has(node.prop);
        if (redefines || (interacting && isAuthoredFill(node.prop, node.value, tokens))) findings.push({ line, kind: 'fill', text });
      } else if (node.type === 'rule') {
        visit(node, hover || HOVER.test(node.selector), interacting || INTERACTING.test(node.selector), media);
      } else if (node.type === 'atrule') {
        if (node.name === 'apply') {
          for (const name of node.params.split(/\s+/)) {
            for (const kind of classFaults(name, tokens, interacting)) findings.push({ line, kind, text: name });
          }
        } else if (node.name === 'custom-variant' && HOVER.test(node.params)) {
          findings.push({ line, kind: 'hover-media', text: `@custom-variant ${node.params}` });
        } else if (node.nodes !== undefined) {
          const variants = node.name === 'variant' ? postcss.list.comma(node.params).flatMap(splitClass) : [];
          const hovers = variants.some((v) => HOVER_VARIANT.test(v));
          visit(
            node as Container<ChildNode>,
            hover || hovers || variants.some((v) => HOVER.test(v)),
            interacting || variants.some((v) => INTERACTING.test(v) || INTERACTING_VARIANT.test(v)),
            media || hovers || isHoverMedia(node)
          );
        }
      }
    });
  }

  visit(postcss.parse(css) as Container<ChildNode>, false, false, false);
  return { findings, declarations };
}

/** Reads every class name in `text`, whose comments the caller has blanked. */
function readClasses(text: string, tokens: Tokens): Finding[] {
  const findings: Finding[] = [];
  text.split('\n').forEach((content, i) => {
    for (const [name] of content.matchAll(CLASS_NAME)) {
      for (const kind of classFaults(name, tokens)) findings.push({ line: i + 1, kind, text: name });
    }
  });
  return findings;
}

const blank = (text: string) => text.replace(/[^\n]/g, ' ');

function readSvelte(source: string, tokens: Tokens): Reading {
  const ast = parse(source, { modern: true });
  let text = source;
  const replace = (start: number, end: number, by: string) => {
    text = text.slice(0, start) + by + text.slice(end);
  };
  for (const script of [ast.instance, ast.module]) {
    if (script) replace(script.start, script.end, stripComments('script.ts', source.slice(script.start, script.end)));
  }
  let styles: Reading = { findings: [], declarations: 0 };
  if (ast.css) {
    const { start, end } = ast.css.content;
    styles = readStyles(source.slice(start, end), tokens, false, source.slice(0, start).split('\n').length);
    replace(ast.css.start, ast.css.end, blank(source.slice(ast.css.start, ast.css.end)));
  }
  text = text.replace(/<!--[\s\S]*?-->/g, blank);
  return { findings: [...styles.findings, ...readClasses(text, tokens)], declarations: styles.declarations };
}

function readFile(file: string, source: string, tokens: Tokens): Reading {
  if (file.endsWith('.css')) return readStyles(source, tokens, file === TOKENS_FILE);
  if (file.endsWith('.svelte')) return readSvelte(source, tokens);
  return { findings: readClasses(stripComments(file, source), tokens), declarations: 0 };
}

/** The names the tokens file declares, with Tailwind's `--ease-out`, the curve it gives a change of state. */
function readTokens(css: string): Tokens {
  const names: string[] = [];
  postcss.parse(css).walkAtRules('theme', (theme) => theme.walkDecls(/^--/, (decl) => void names.push(decl.prop)));
  return {
    timing: new Set(['--ease-out', ...names.filter((n) => /^--(?:transition-duration|default-transition|ease)-/.test(n))]),
    fill: new Set(names.filter((n) => n.startsWith('--color-')))
  };
}

const CASE_TOKENS: Tokens = {
  timing: new Set(['--ease-out', '--ease-object', '--transition-duration-state']),
  fill: new Set(['--color-tint'])
};

/** Each case's file and source, and the findings it must yield, as `line:kind`. */
const CASES: { name: string; file: string; source: string; want: string[] }[] = [
  { name: 'a duration', file: 'a.css', source: '.a {\n  transition-duration: 180ms;\n}', want: ['2:timing'] },
  { name: 'a duration in a style block', file: 'a.svelte', source: '<p>x</p>\n<style>\n  p { transition-duration: 180ms; }\n</style>', want: ['3:timing'] },
  { name: 'a zero duration', file: 'a.css', source: '.a { transition-duration: 0s; }', want: ['1:timing'] },
  { name: 'a duration in a custom property', file: 'a.css', source: '.a { --wait: .2s; }', want: ['1:timing'] },
  { name: 'a curve', file: 'a.css', source: '.a { transition-timing-function: cubic-bezier(0, 0, 1, 1); }', want: ['1:timing'] },
  { name: 'a curve keyword', file: 'a.css', source: '.a { transition: color var(--transition-duration-state) ease-in; }', want: ['1:timing'] },
  { name: 'a scaled token', file: 'a.css', source: '.a { transition-duration: calc(var(--transition-duration-state) * 2); }', want: ['1:timing'] },
  { name: 'a token as a delay', file: 'a.css', source: '.a { transition-delay: var(--transition-duration-state); }', want: ['1:timing'] },
  { name: 'a negative delay', file: 'a.css', source: '.a { animation-delay: -1s; }', want: ['1:timing'] },
  { name: 'a delay in a shorthand', file: 'a.css', source: '.a { transition: color var(--transition-duration-state) var(--ease-out) var(--transition-duration-state); }', want: ['1:timing'] },
  { name: 'a delay beside a spare layer', file: 'a.css', source: '.a { transition: color var(--transition-duration-state) var(--ease-out) var(--transition-duration-state), top; }', want: ['1:timing'] },
  { name: 'tokens in a shorthand', file: 'a.css', source: '.a { transition: color var(--transition-duration-state) var(--ease-out), top var(--transition-duration-state) var(--ease-object); }', want: [] },
  { name: 'no transition', file: 'a.css', source: '.a { transition: none; }', want: [] },
  { name: 'a gradient', file: 'a.css', source: '.a { background: linear-gradient(red, blue); }', want: [] },
  { name: 'a duration in a comment', file: 'a.css', source: '/* transition: 180ms */ .a { color: red; /* 180ms */ }', want: [] },
  { name: 'a token at home', file: TOKENS_FILE, source: '@theme { --ease-object: cubic-bezier(0, 0, 1, 1); }', want: [] },
  { name: 'a rule at home', file: TOKENS_FILE, source: '.a { transition-duration: 180ms; }', want: ['1:timing'] },
  { name: 'a theme elsewhere', file: 'a.css', source: '@theme { --ease-out: cubic-bezier(0, 0, 1, 1); }', want: ['1:timing'] },
  { name: 'a hover outside the query', file: 'a.css', source: '.a:hover {\n  color: red;\n}', want: ['1:hover-media'] },
  { name: 'a hover under another query', file: 'a.css', source: '@media (hover: none) { .a:hover { color: red; } }', want: ['1:hover-media'] },
  { name: 'a hover inside the query', file: 'a.css', source: '@media (hover: hover) { .a { &:where(:hover) { background-color: var(--color-tint); } } }', want: [] },
  { name: 'a query inside the hover', file: 'a.css', source: '.a:hover { @media (hover: hover) { color: red; } }', want: [] },
  { name: 'a hover around another query', file: 'a.css', source: '.a:hover {\n  @media (min-width: 40rem) { color: red; }\n}', want: ['2:hover-media'] },
  { name: 'a custom hover variant', file: 'a.css', source: '@custom-variant hot (&:hover);', want: ['1:hover-media'] },
  { name: 'a token written again', file: 'a.css', source: '.a { --color-tint: red; }', want: ['1:fill'] },
  { name: 'a hover fill', file: 'a.css', source: '@media (hover: hover) {\n  .a:hover { background-color: color-mix(in oklab, currentColor 6%, transparent); }\n}', want: ['2:fill'] },
  { name: 'a hover brighten', file: 'a.css', source: '@media (hover: hover) { .a:hover { backdrop-filter: brightness(1.1); } }', want: ['1:fill'] },
  { name: 'a press fill', file: 'a.css', source: '.a:active { --btn-bg: var(--color-base-200); }', want: ['1:fill'] },
  { name: 'a press token', file: 'a.css', source: '.a:active { background: var(--color-tint); }', want: [] },
  { name: 'a rule for no hover', file: 'a.css', source: '.a:not(:hover) { background: red; }', want: [] },
  { name: 'a fill at rest', file: 'a.css', source: '.a { background-color: color-mix(in oklab, currentColor 10%, transparent); }', want: [] },
  { name: 'an applied class', file: 'a.css', source: '.a:active { @apply bg-base-200 duration-150; }', want: ['1:fill', '1:timing'] },
  { name: 'a variant rule', file: 'a.css', source: '.a { @variant hover { background-color: red; } }', want: ['1:fill'] },
  { name: 'a variant rule with two variants', file: 'a.css', source: '.a { @variant hover, focus { background-color: red; } }', want: ['1:fill'] },
  { name: 'a selector variant rule', file: 'a.css', source: '.a { @variant [&:hover] { background-color: red; } }', want: ['1:hover-media', '1:fill'] },
  { name: 'a duration class', file: 'a.svelte', source: '<p\n  class="flex duration-150">x</p>', want: ['2:timing'] },
  { name: 'a duration class in a script', file: 'a.svelte', source: '<script lang="ts">\n  // duration-150\n  const c = \'md:duration-150\';\n</script>', want: ['3:timing'] },
  { name: 'a duration class in a module', file: 'a.ts', source: "export const c = ['duration-150'];", want: ['1:timing'] },
  { name: 'a class directive', file: 'a.svelte', source: '<p class:duration-150={true}>x</p>', want: ['1:timing'] },
  { name: 'a duration class in a comment', file: 'a.svelte', source: '<!-- duration-150 --><p>x</p>', want: [] },
  { name: 'token classes', file: 'a.svelte', source: '<p class="duration-state ease-object animate-none">x</p>', want: [] },
  { name: 'a curve class', file: 'a.svelte', source: '<p class="ease-[cubic-bezier(0,0,1,1)]">x</p>', want: ['1:timing'] },
  { name: 'a delay class', file: 'a.svelte', source: '<p class="delay-state">x</p>', want: ['1:timing'] },
  { name: 'a looping class', file: 'a.svelte', source: '<p class="animate-pulse">x</p>', want: ['1:timing'] },
  { name: 'an arbitrary property', file: 'a.svelte', source: '<p class="[transition:color_180ms]">x</p>', want: ['1:timing'] },
  { name: 'a hover class', file: 'a.svelte', source: '<p class="hover:bg-base-200">x</p>', want: ['1:fill'] },
  { name: 'a group hover class', file: 'a.svelte', source: '<p class="md:group-hover/row:bg-tint/50!">x</p>', want: ['1:fill'] },
  { name: 'a hover filter class', file: 'a.svelte', source: '<p class="hover:grayscale active:filter-none">x</p>', want: ['1:fill'] },
  { name: 'a hover token class', file: 'a.svelte', source: '<p class="hover:bg-tint active:bg-tint hover:underline bg-base-200">x</p>', want: [] },
  { name: 'a hover selector class', file: 'a.svelte', source: '<p class="[&:hover]:underline">x</p>', want: ['1:hover-media'] },
  { name: 'a group hover selector class', file: 'a.svelte', source: '<p class="group-[:hover]:underline">x</p>', want: ['1:hover-media'] },
  { name: 'a hover selector with a space', file: 'a.svelte', source: '<p class="[&:hover_img]:bg-base-200">x</p>', want: ['1:hover-media', '1:fill'] },
  { name: 'a delimiter in a selector', file: 'a.svelte', source: '<p class="[&>a:hover]:bg-base-200">x</p>', want: ['1:hover-media', '1:fill'] },
  { name: 'a delimiter in a variant', file: 'a.svelte', source: '<p class="data-[state=open]:duration-150 aria-[current=\'page\']:hover:btn-primary">x</p>', want: ['1:timing', '1:fill'] }
];

function checkCases(): void {
  for (const c of CASES) {
    const got = readFile(c.file, c.source, CASE_TOKENS).findings.map((f) => `${f.line}:${f.kind}`);
    if (JSON.stringify(got) !== JSON.stringify(c.want)) {
      fail(`interaction: case "${c.name}" gave ${JSON.stringify(got)}, want ${JSON.stringify(c.want)}`);
    }
  }
}

const FIX: Record<Kind, string> = {
  timing: `takes a duration or a curve from ${TOKENS_FILE}, and no delay`,
  fill: `takes a hover or press fill from ${TOKENS_FILE}`,
  'hover-media': 'belongs inside @media (hover: hover)'
};

/** Runs the check over `root` and returns its summary line, or fails naming each finding. */
export function checkInteraction(root: string): string {
  checkCases();
  const files = walk(root).filter((p) => ['.css', '.svelte', '.ts', '.js', '.html'].some((ext) => p.endsWith(ext)));
  for (const file of [TOKENS_FILE, ...EXCUSED.map((e) => e.file)]) {
    if (!files.includes(file)) fail(`interaction: ${join(root, file)} is missing`);
  }
  const tokens = readTokens(readFileSync(join(root, TOKENS_FILE), 'utf8'));
  const faults: string[] = [];
  let declarations = 0;
  for (const file of files) {
    const reading = readFile(file, readFileSync(join(root, file), 'utf8'), tokens);
    declarations += reading.declarations;
    if (EXCUSED.some((e) => e.file === file)) {
      if (reading.findings.length === 0) faults.push(`${join(root, file)}: needs no excuse now, so take it off the list`);
      continue;
    }
    for (const f of reading.findings) faults.push(`${join(root, file)}:${f.line}: "${f.text}" ${FIX[f.kind]}`);
  }
  if (faults.length > 0) fail(`interaction: ${faults.length} fault(s):\n${faults.join('\n')}`);
  return `interaction: ${declarations} declarations read over ${files.length} files, ${EXCUSED.length} files excused`;
}
