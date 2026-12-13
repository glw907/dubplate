/**
 * Reads a setup step's three marks (`#lib/copy/setup.ts`) into runs of
 * plain, bold, italic, and link text, so the page renders every step by
 * text interpolation and no string becomes markup.
 */

/** One run of a step's text. */
export interface Run {
  kind: 'text' | 'bold' | 'italic' | 'link';
  text: string;
}

// A mark with no closing partner stays literal text, so a typo in the
// deck shows as itself rather than swallowing the rest of the step.
const MARK = /\*\*(.+?)\*\*|_(.+?)_|\[(.+?)\]/g;

/** The runs of `source`, in order, with no empty run. */
export function runs(source: string): Run[] {
  const out: Run[] = [];
  let last = 0;
  for (const match of source.matchAll(MARK)) {
    if (match.index > last) out.push({ kind: 'text', text: source.slice(last, match.index) });
    const [, bold, italic, link] = match;
    if (bold !== undefined) out.push({ kind: 'bold', text: bold });
    else if (italic !== undefined) out.push({ kind: 'italic', text: italic });
    else out.push({ kind: 'link', text: link });
    last = match.index + match[0].length;
  }
  if (last < source.length) out.push({ kind: 'text', text: source.slice(last) });
  return out;
}
