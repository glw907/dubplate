// The icons for the kinds of music. One rule: each is dubplate's own mark, an object already on the shelves, or the gear it was played through (an amp for Live, a deck for Mixes), in the page's colors, with one
// physical thing changed per kind. Handwriting on a blank label means homemade. No lettering.
const KIND_ICONS = (() => {
  const V = '#0b0a09', G = '#302a25', C = '#f4ead3', R = 'var(--color-primary)', T = 'var(--color-base-300)', K = 'var(--K)', hole = 'var(--ground, var(--color-base-100))';
  const c = (x, y, r, f, e = '') => `<circle cx="${x}" cy="${y}" r="${r}" fill="${f}" ${e}/>`, box = (x, y, w, h, f, e = '') => `<rect x="${x}" y="${y}" width="${w}" height="${h}" fill="${f}" ${e}/>`;
  // The mark's construction: a smooth lead-in with a cream rim, a grooved band, a dark run-out, the label at 38 percent, the spindle hole.
  const mark = (x, y, r, o = {}) => { const l = o.l ?? .38; return c(x, y, r, V, `stroke="${C}" stroke-opacity=".55" stroke-width="${r * .055}"`) + c(x, y, r * .9, G) + (r > 14 ? [.82, .7, .58] : [.76, .6]).map(q => c(x, y, r * q, 'none', `stroke="#000" stroke-opacity=".5" stroke-width="${r * .035}"`)).join('') + c(x, y, r * (l + .07), V) + c(x, y, r * l, o.f || R) + (o.h === 0 ? '' : c(x, y, r * (o.h ?? .07), o.hf || V)); };
  // A plain disc looks the same at every angle, so a bare record shows it is turning by the light on its grooves.
  const slide = s => `<g class="slide">${s}</g>`, lift = s => `<g class="lift">${s}</g>`;
  const holedSleeve = (x, y, s, r, inside) => box(x + 1.4, y + 1.4, s, s, '', 'rx="1" class="shade"') + slide(c(x + s / 2, y + s / 2, s * .48, V) + inside) + holed(s, r, T, x, y) + box(x, y, s, s, 'none', `rx="1" stroke="${K}" stroke-width="1.6"`);
  const hub = x => `<g class="hub" style="transform-origin:${x}px 12.8px">${c(x, 12.8, 2.9, C)}<path d="M${x} 9.700v2M${x} 13.900v2M${x - 3.1} 12.800h2M${x + 1.1} 12.800h2" stroke="${V}" stroke-width="1.1"/></g>`;
  const sleeve = (x, y, s) => box(x + 1.4, y + 1.4, s, s, '', 'rx="1" class="shade"') + box(x, y, s, s, T, `rx="1" stroke="${K}" stroke-width="1.6"`);
  const pen = (d, w = 2.4) => `<path d="${d}" fill="none" stroke="${V}" stroke-width="${w}" stroke-linecap="round"/>`;
  const scrawl = pen('M15.500 24.500c1.500-4 3.500-5.500 4.200-4.500.8 1.200-1.900 5.500-.6 6 1.300.5 3-5 4.400-4.700 1.300.3-.9 4.400.4 4.700 1.300.3 2.700-4.300 4.100-4 1.300.3-.6 3.600.6 3.900 1 .2 2-.6 4-1.900', 2);
  const cassette = (x, y, k) => `<g transform="translate(${x} ${y}) scale(${k})">` + box(1.5, 0, 45, 28.8, V, `rx="2.7" stroke="${C}" stroke-opacity=".55" stroke-width="1.35"`) + box(4.4, 2.7, 39.2, 17.9, C, 'rx="1.1"') + box(4.4, 10.4, 39.2, 3.6, R) + box(12.2, 8.6, 23.6, 8.3, V, 'rx="4.15"') + hub(17.2) + hub(30.8) + `<path d="M11.600 28.800l2-5.600h20.800l2 5.600z" fill="${G}"/></g>`;
  const line = (d, s, w) => `<path d="${d}" fill="none" stroke="${s}" stroke-width="${w}"/>`;
  const W = '#c4965a', D = '#7d5630', st = `stroke="${K}" stroke-width="1.6"`;
  const tilt = (x, y, s, a, f) => `<g transform="rotate(${a} ${x + s / 2} 44)">${box(x, y, s, 30, f, `rx=".8" ${st}`)}</g>`;
  // The homemade tape: the same cassette with no printed stripes, and handwriting on its label.
  const mixtape = (x, y, w) => `<g transform="translate(${x} ${y}) scale(${w})">` + box(1.5, 0, 45, 28.8, V, `rx="2.7" stroke="${C}" stroke-opacity=".55" stroke-width="1.35"`) + box(4.4, 2.7, 39.2, 17.9, C, 'rx="1.1"') + `<path d="M9 7.600c1.500-3.400 2.600-3.400 3-1s1.600 1.400 2.600-.6 2-1.400 2.400.4 1.600 1.200 2.600-.8 2-1 2.600.6 1.800.8 2.800-.8 2-.8 2.600.4 2 .6 3-.6 2.400-.6 4.400 0" fill="none" stroke="${V}" stroke-width="1.9" stroke-linecap="round"/>` + box(12.2, 10.6, 23.6, 8.3, V, 'rx="4.15"') + `<g transform="translate(0 2)">${hub(17.2)}${hub(30.8)}</g><path d="M11.600 28.800l2-5.600h20.800l2 5.600z" fill="${G}"/></g>`;
  const art = {
    home: box(1.4, 4.6, 7, 34.6, R, `stroke="${K}" stroke-width="1.6"`) + box(8.4, 8.6, 7, 30.6, C, `stroke="${K}" stroke-width="1.6"`) + mark(31.4, 23.6, 15) + box(2.2, 41, 45, 4.6, '', 'class="shade"') + box(.8, 39.4, 45.4, 4.6, V, `stroke="${C}" stroke-opacity=".55" stroke-width="1"`),
    // Everything: a wooden crate with sleeves in it, drawn smaller because it fills its square and a record does not.
    all: `<g transform="translate(24 24) scale(0.9) translate(-24.5 -24.5)">${(box(4.4, 25.4, 42, 21, '', 'class="shade"') + lift(tilt(16, 5, 25, 9, '#d9a53c')) + lift(tilt(12, 4, 25, 2, C)) + lift(tilt(7, 6.5, 25, -5, R)) + box(3, 24, 42, 21, W, 'rx="1" ' + st) + box(3.8, 30.4, 40.4, 1.5, D) + box(3.8, 37.4, 40.4, 1.5, D) + box(17.5, 26, 13, 3.4, V, 'rx="1.7"')).replaceAll('stroke-width="1.6"', 'stroke-width="1.78"')}</g>`,
    // A playlist is a mixtape: a homemade tape with a handwritten label.
    playlists: mixtape(0, 9.5, 1),
    new: slide(mark(29.5, 24, 17, { in: 1 })) + sleeve(1.5, 6.5, 33) + c(27.5, 13.5, 4, R),
    albums: mark(24, 24, 22.5),
    eps: mark(24, 24, 19.5, { l: .44, f: 'var(--color-secondary)' }),
    singles: mark(24, 24, 16.5, { l: .6, h: .34, hf: hole }),
    live: (() => { const cab = (x, y, w, h) => box(x + 1.4, y + 1.4, w, h, '', 'rx="2.7" class="shade"') + box(x, y, w, h, V, `rx="2.7" stroke="${C}" stroke-opacity=".55" stroke-width="1.35"`), cone = x => c(x, 30.6, 8.4, V) + c(x, 30.6, 6.7, G) + c(x, 30.6, 2.9, V); return cab(5, 2.6, 36, 11.4) + box(8.2, 5.4, 29.6, 5.8, C, 'rx="1"') + [12.2, 17.2, 22.2].map(x => c(x, 8.3, 1.6, V)).join('') + c(33.6, 8.3, 2, '', 'class="lamp"') + cab(1.6, 15.6, 43, 30) + box(4.8, 18.8, 36.6, 23.6, '#dccba2', 'rx="1"') + cone(14) + cone(32.2); })(),
    comps: mark(31.5, 16.5, 15.5, { f: C }) + c(17.5, 30.5, 17.3, hole) + mark(17.5, 30.5, 15.7),
    // Mixes: the deck they were played on. It shares nothing with Demos, whose sleeve and handwriting stay its alone.
    mixes: box(2.9, 5.9, 45, 38, '', 'rx="2.7" class="shade"') + box(1.5, 4.5, 45, 38, R, `rx="2.7" ${st}`) + mark(19.5, 23.5, 15.5, { f: C }) + `<path d="M39.5 11.5v15l-7.5 7.5" fill="none" stroke="${C}" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>` + c(39.5, 11.5, 3.7, C) + c(39.5, 11.5, 1.4, V),
    demos: holedSleeve(3, 3, 41, 16.6, c(23.5, 23.5, 14.9, 'none', `stroke="${G}" stroke-width="1.8"`) + c(23.5, 23.5, 12, C) + `<g transform="translate(-.5 -.5)">${scrawl}</g>`),
    spoken: mark(24, 24, 21, { f: 'var(--color-accent)' }),
    songs: sleeve(13, 2.5, 31) + holedSleeve(2.5, 12.5, 31, 11.8, mark(18, 28, 11.8, { l: .5, h: .24, hf: T, in: 1 })),
  };
  return Object.fromEntries(Object.entries(art).map(([k, s]) => [k, `<svg class="stamp" viewBox="0 0 48 48" aria-hidden="true" focusable="false">${s}</svg>`]));
})();
