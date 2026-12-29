/**
 * The interaction rows: each kind of control in the visual identity
 * spec's two tables, held to its row by what the browser paints.
 *
 * Every expected value is a literal. The tints are the ink at 8 and 14
 * percent composited over base-100 in sRGB, as a browser composites, and
 * the tile, field, and raised fills are oklab mixes, all worked out by hand from
 * the palette's hex values and never read from the page.
 */
import type { BrowserContext, Locator, Page } from 'playwright';
import type { Kit } from './rows.ts';

/** The two palettes a cookie can pin. */
type Palette = 'label' | 'label-night';

/** The media the fixture page is opened under. */
interface FixtureMedia {
  reducedMotion?: 'reduce';
  /** A touch screen's context, where `(hover: hover)` doesn't match. */
  hasTouch?: true;
}

/** Opens a themed page holding `markup`. `problem` is empty when the page stands as asked. */
export type OpenSpecimens = (
  palette: Palette,
  markup: string,
  media?: FixtureMedia
) => Promise<{ context: BrowserContext; page: Page; problem: string }>;

/** What one control shows in one state. */
interface Look {
  /** Its fill as painted over the page's ground. */
  fill: string;
  underline: boolean;
  translate: string;
  shadow: boolean;
  /** Its focus ring, as `<width> <style> <offset> <painted color>`, or `none`. */
  ring: string;
}

/** A look to hold a control to, where a null ring goes unread. */
type Wanted = Omit<Look, 'ring'> & { ring: string | null };

const GROUND = { label: '#f4ead3', 'label-night': '#1c1916' } as const;
const FIELD = { label: '#faf6eb', 'label-night': '#2d2a27' } as const;
const TINT = { label: '#e3d9c4', 'label-night': '#2d2925' } as const;
const TINT_PRESS = { label: '#d6cdb9', 'label-night': '#3a352f' } as const;
const TILE_HOVER = { label: '#e1d7c2', 'label-night': '#2a2622' } as const;
const RAISED = { label: '#eadcbc', 'label-night': '#24201c' } as const;
const RAISED_HOVER = { label: '#d4c8aa', 'label-night': '#201c18' } as const;
const RAISED_PRESS = { label: '#dbcdaf', 'label-night': '#211d19' } as const;
/** The header bar's own ink, which its focus ring takes. */
const NEUTRAL_CONTENT = { label: '#f4ead3', 'label-night': '#efe4cc' } as const;
const INK_PRIMARY = { label: '#9d2f26', 'label-night': '#ec7b6a' } as const;

/** A change of state: 200 ms on Tailwind's `ease-out`. */
const STATE_CHANGE = '0.2s cubic-bezier(0, 0, 0.2, 1)';

/** How far a painted byte may sit from its literal: one for the mix's rounding, one for the canvas's. */
const BYTE_TOLERANCE = 2;

type Fills = Record<Palette, string>;

/** One row of the control table, as the browser must paint it. */
interface Kind {
  name: string;
  markup: string;
  /** What takes the keyboard's focus, when the control wraps it. */
  focusable?: string;
  /** The transition it declares, or null where no fill of its own changes. */
  transition: string | null;
  rest: { fill: Fills; shadow?: true };
  /** What each state changes from rest. Focus always adds the ring. */
  hover: { fill?: Fills; underline?: true };
  press: { fill?: Fills; underline?: true; translate?: string; shadow?: false };
  focus: { fill?: Fills; underline?: true };
  /** Its focus ring's color, where that is not the page's. */
  ring?: Fills;
}

const KINDS: Kind[] = [
  {
    name: 'raised',
    markup: '<button type="button" id="ix-raised" class="btn">Raised</button>',
    transition: STATE_CHANGE,
    rest: { fill: RAISED, shadow: true },
    hover: { fill: RAISED_HOVER },
    press: { fill: RAISED_PRESS, translate: '2px 2px', shadow: false },
    focus: {}
  },
  {
    name: 'flat',
    markup: '<button type="button" id="ix-flat" class="btn btn-ghost">Flat</button>',
    transition: STATE_CHANGE,
    rest: { fill: GROUND },
    hover: { fill: TINT },
    press: { fill: TINT_PRESS },
    focus: { fill: TINT }
  },
  {
    // The header's places are the shipped links that rest without an underline.
    name: 'link',
    markup: '<div class="site-header"><a id="ix-link" href="#ix-link">Link</a></div>',
    transition: null,
    rest: { fill: GROUND },
    hover: { underline: true },
    press: { underline: true },
    focus: { underline: true },
    ring: NEUTRAL_CONTENT
  },
  {
    name: 'choice',
    markup:
      '<div class="choice-group"><label id="ix-choice" class="choice"><input type="radio" class="sr-only" name="ix-choice"><span>Choice</span></label></div>',
    focusable: '#ix-choice input',
    transition: STATE_CHANGE,
    rest: { fill: GROUND },
    hover: { fill: TILE_HOVER },
    press: { fill: TILE_HOVER },
    focus: { fill: TILE_HOVER }
  },
  {
    name: 'tab',
    markup: '<div class="tabs tabs-border" role="tablist"><button type="button" id="ix-tab" class="tab" role="tab" aria-selected="false">Tab</button></div>',
    transition: STATE_CHANGE,
    rest: { fill: GROUND },
    hover: { fill: TINT },
    press: { fill: TINT_PRESS },
    focus: { fill: TINT }
  },
  {
    name: 'select',
    markup: '<select id="ix-select" class="select" aria-label="Select"><option>One</option></select>',
    transition: null,
    rest: { fill: FIELD, shadow: true },
    hover: {},
    press: {},
    focus: {}
  },
  {
    name: 'field',
    markup: '<input id="ix-field" type="text" class="input" aria-label="Text field">',
    transition: null,
    rest: { fill: FIELD, shadow: true },
    hover: {},
    press: {},
    focus: {}
  }
];

/** Waits out the control's transitions, then reads what it shows. */
async function look(control: Locator): Promise<Look> {
  return control.evaluate(async (el) => {
    await Promise.all(el.getAnimations().map((a) => a.finished.catch(() => undefined)));
    const canvas = document.createElement('canvas');
    canvas.width = 1;
    canvas.height = 1;
    const ctx = canvas.getContext('2d', { colorSpace: 'srgb' });
    if (ctx === null) throw new Error('the canvas has no 2d context');
    const painted = (color: string): string => {
      for (const layer of [getComputedStyle(document.documentElement).backgroundColor, color]) {
        ctx.fillStyle = layer;
        ctx.fillRect(0, 0, 1, 1);
      }
      const bytes = [...ctx.getImageData(0, 0, 1, 1, { colorSpace: 'srgb' }).data].slice(0, 3);
      return `#${bytes.map((b) => b.toString(16).padStart(2, '0')).join('')}`;
    };
    const style = getComputedStyle(el);
    return {
      fill: painted(style.backgroundColor),
      underline: style.textDecorationLine === 'underline',
      translate: style.translate,
      shadow: style.boxShadow !== 'none',
      ring:
        style.outlineStyle === 'none' || style.outlineWidth === '0px'
          ? 'none'
          : `${style.outlineWidth} ${style.outlineStyle} ${style.outlineOffset} ${painted(style.outlineColor)}`
    };
  });
}

function nearHex(a: string, b: string): boolean {
  const bytes = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
  const want = bytes(b);
  return bytes(a).every((byte, i) => Math.abs(byte - want[i]) <= BYTE_TOLERANCE);
}

/** What `got` shows that the table doesn't say, each named with its state. */
function differences(state: string, got: Look, want: Wanted): string[] {
  const out: string[] = [];
  if (!nearHex(got.fill, want.fill)) out.push(`${state} fill ${got.fill} (want ${want.fill})`);
  if (got.underline !== want.underline) out.push(`${state} underline ${got.underline} (want ${want.underline})`);
  if (got.translate !== want.translate) out.push(`${state} translate ${got.translate} (want ${want.translate})`);
  if (got.shadow !== want.shadow) out.push(`${state} shadow ${got.shadow} (want ${want.shadow})`);
  if (want.ring === null) return out;
  const split = (ring: string) => (ring === 'none' ? { shape: ring, color: '#000000' } : { shape: ring.slice(0, -8), color: ring.slice(-7) });
  const [g, w] = [split(got.ring), split(want.ring)];
  if (g.shape !== w.shape || !nearHex(g.color, w.color)) out.push(`${state} ring ${got.ring} (want ${want.ring})`);
  return out;
}

/**
 * `component/interaction/<kind>/<palette>`: a control's look at rest,
 * hovered, held down, and focused from the keyboard, then hovered on a
 * touch screen, where it stays at rest. The fixture state is the browser
 * matching `:hover`, `:active`, and `:focus-visible` in turn, and
 * `(hover: hover)` matching on the first page alone.
 */
async function interactionRow(kit: Kit, open: OpenSpecimens, kind: Kind, palette: Palette): Promise<void> {
  const id = `component/interaction/${kind.name}/${palette}`;
  const unmet: string[] = [];
  const wrong: string[] = [];
  const shown: string[] = [];

  const rest: Look = {
    fill: kind.rest.fill[palette],
    underline: false,
    translate: 'none',
    shadow: kind.rest.shadow ?? false,
    ring: 'none'
  };
  const check = async (control: Locator, state: string, want: Wanted) => {
    const got = await look(control);
    shown.push(`${state} ${got.fill}${got.underline ? ' underlined' : ''}${got.translate === 'none' ? '' : ` moved ${got.translate}`}`);
    wrong.push(...differences(state, got, want));
  };
  const reach = async (control: Locator, selector: string) => {
    if (!(await control.evaluate((el, s) => el.matches(s), selector))) unmet.push(`the control never matched ${selector}`);
  };
  const hovers = (page: Page) => page.evaluate(() => matchMedia('(hover: hover)').matches);

  const mouse = await open(palette, kind.markup);
  try {
    if (mouse.problem !== '') unmet.push(mouse.problem);
    if (!(await hovers(mouse.page))) unmet.push('(hover: hover) does not match under a mouse');
    const control = mouse.page.locator(`#ix-${kind.name}`);
    await check(control, 'rest', rest);
    if (kind.transition !== null) {
      const declared = await control.evaluate((el) => {
        const style = getComputedStyle(el);
        const curves = style.transitionTimingFunction.match(/[a-z-]+(\([^)]*\))?/g) ?? [];
        return [...new Set(style.transitionDuration.split(', '))].flatMap((d) => [...new Set(curves)].map((c) => `${d} ${c}`)).join('; ');
      });
      shown.push(`transition ${declared}`);
      if (declared !== kind.transition) wrong.push(`transition ${declared} (want ${kind.transition})`);
    }

    const target = mouse.page.locator(kind.focusable ?? `#ix-${kind.name}`);
    // Firefox rings a scripted focus only after Tab, where any key does for the others.
    await mouse.page.keyboard.press('Tab');
    await target.focus();
    await reach(target, ':focus-visible');
    await check(control, 'focus', {
      ...rest,
      fill: (kind.focus.fill ?? kind.rest.fill)[palette],
      underline: kind.focus.underline ?? false,
      ring: `2px solid 2px ${(kind.ring ?? INK_PRIMARY)[palette]}`
    });
    await target.blur();

    await control.hover();
    await reach(control, ':hover');
    await check(control, 'hover', {
      ...rest,
      fill: (kind.hover.fill ?? kind.rest.fill)[palette],
      underline: kind.hover.underline ?? false
    });

    await mouse.page.mouse.down();
    await reach(control, ':active');
    await check(control, 'press', {
      fill: (kind.press.fill ?? kind.rest.fill)[palette],
      underline: kind.press.underline ?? false,
      translate: kind.press.translate ?? 'none',
      shadow: kind.press.shadow ?? rest.shadow,
      // A press also focuses, and a browser rings a text field however it was focused.
      ring: null
    });
  } finally {
    await mouse.context.close();
  }

  const touch = await open(palette, kind.markup, { hasTouch: true });
  try {
    if (touch.problem !== '') unmet.push(touch.problem);
    if (await hovers(touch.page)) unmet.push('(hover: hover) matches on a touch screen');
    const control = touch.page.locator(`#ix-${kind.name}`);
    await control.hover();
    await reach(control, ':hover');
    await check(control, 'touch hover', rest);
  } finally {
    await touch.context.close();
  }

  await kit.report({
    id,
    fixture: unmet.length === 0,
    property: unmet.length === 0 && wrong.length === 0,
    detail: [...unmet, ...wrong, shown.join(', ')].join('; ')
  });
}

/** An element whose width follows the window's, with a length and a delay of its own on both kinds of motion. */
const RESIZE_SPECIMEN =
  '<div id="ix-resize" style="width: 50vw; height: 20px; transition: width 200ms 100ms; animation: spin 200ms 100ms"></div>';

/** The widths the resize row takes the window through. */
const RESIZE_WIDTHS = [900, 600, 1100];

/**
 * `component/reduced-motion/resize`: three resizes start no transition
 * under `prefers-reduced-motion: reduce`, on the page's elements or on
 * one that declares a length and a delay itself (#306). The fixture
 * state is the same three resizes starting transitions with no
 * preference set.
 */
async function resizeRow(kit: Kit, open: OpenSpecimens): Promise<void> {
  const started = async (media?: FixtureMedia) => {
    const { context, page, problem } = await open('label', RESIZE_SPECIMEN, media);
    try {
      await page.evaluate(() => {
        document.documentElement.dataset.started = '0';
        document.addEventListener('transitionrun', () => {
          const root = document.documentElement;
          root.dataset.started = String(Number(root.dataset.started) + 1);
        });
      });
      for (const width of RESIZE_WIDTHS) {
        await page.setViewportSize({ width, height: 900 });
        // Two frames: one lays out at the new width, and the next has sent its events.
        await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
      }
      return await page.evaluate(() => {
        const el = document.getElementById('ix-resize');
        if (el === null) throw new Error('no resize specimen');
        const style = getComputedStyle(el);
        return {
          count: Number(document.documentElement.dataset.started),
          delays: `${style.transitionDelay} ${style.animationDelay}`,
          lengths: `${style.transitionDuration} ${style.animationDuration}`
        };
      }).then((got) => ({ ...got, problem }));
    } finally {
      await context.close();
    }
  };
  const free = await started();
  const reduced = await started({ reducedMotion: 'reduce' });
  const problem = free.problem || reduced.problem;
  const fixture = problem === '' && free.count > 0;
  await kit.report({
    id: 'component/reduced-motion/resize',
    fixture,
    property: fixture && reduced.count === 0 && reduced.delays === '0s 0s' && reduced.lengths === '0s 0s',
    detail: `${problem} three resizes started ${reduced.count} transitions under reduce (want 0) and ${free.count} without; lengths ${reduced.lengths}, delays ${reduced.delays} (want 0s each)`.trim()
  });
}

/** Every `component/interaction` row and `component/reduced-motion/resize`. */
export async function interactionRows(kit: Kit, open: OpenSpecimens): Promise<void> {
  for (const kind of KINDS) {
    for (const palette of ['label', 'label-night'] as const) await interactionRow(kit, open, kind, palette);
  }
  await resizeRow(kit, open);
}
