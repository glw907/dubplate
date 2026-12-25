// What the library pages and the builder share: small helpers, the libraries and who can see a playlist, and the bar at the top.
const nb = '\u00a0';
const icon = (n, s = 18, c = '') => `<svg class="${c}" viewBox="0 0 256 256" width="${s}" height="${s}" fill="currentColor" aria-hidden="true">${ICONS[n]}</svg>`;
const esc = s => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g, '&quot;');
const plural = (n, w) => `${n.toLocaleString()}${nb}${w}${n === 1 ? '' : 's'}`;
const dur = s => s < 3600 ? `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}` : `${Math.floor(s / 3600)}:${String(Math.floor(s % 3600 / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;
const say = t => { $('#live').textContent = ''; setTimeout(() => $('#live').textContent = t, 30); };
// What the music was released on, as every filter and list names it.
const FORMAT = [['7-inch', '7-inch records'], ['vinyl', 'Other vinyl'], ['cassette', 'Cassettes'], ['CD', 'CDs'], ['download', 'Downloads']];
// "Other vinyl" needs 7-inch records beside it to mean anything.
const formatsIn = has => FORMAT.filter(([k]) => has(k)).map(([k, t]) => [k, k === 'vinyl' && !has('7-inch') ? 'Vinyl' : t]);
const formatOf = m => /7"/.test(m) ? '7-inch' : /12"|Vinyl/.test(m) ? 'vinyl' : /Cassette/.test(m) ? 'cassette' : /CD/.test(m) ? 'CD' : 'download';
const NAV_ME = 'Geoff', NAV_AS = new URLSearchParams(location.search).get('as') || sessionStorage.getItem('dub3-as'), NAV_ADMIN = NAV_AS !== 'member'; if (NAV_AS) sessionStorage.setItem('dub3-as', NAV_AS); // the mockup's member view lasts from page to page
// Every library this person can see. `about` is the owner's own line, shown under the title. `add` is who may add: own (theirs alone), ask (after the owner approves), open (any member), shut (the owner only).
const LIBS = [
  { k: 'mine', t: 'Your music', owner: NAV_ME, see: 'me', add: 'shut', about: '' },
  { k: 'family', t: 'Wright Family', owner: NAV_ADMIN ? NAV_ME : 'Geoff', see: 'group', add: 'ask', about: 'Music the whole family shares.' },
  { k: 'cabin', t: 'Cabin tapes', owner: 'June', see: 'group', add: 'ask', about: 'Tapes we keep at the cabin.' },
  { k: 'sets', t: 'Tomas’s DJ sets', owner: 'Tomas', see: 'group', add: 'shut', about: 'My sets and practice mixes.' },
];
// ?libs=10 shows the largest group this has to hold; ?libs=4 goes back.
const NAV_CREW = ['Church choir', 'Grandpa’s 78s', 'Holiday records', 'Mara’s vinyl', 'Road trip 2019', 'Ski team mixes'];
{ const n = new URLSearchParams(location.search).get('libs'); if (n) sessionStorage.setItem('dub2-libs', n);
  if (sessionStorage.getItem('dub2-libs') === '10') LIBS.splice(3, 0, ...NAV_CREW.map((t, i) => ({ k: 'crew' + i, t, owner: ['June', 'Tomas', 'Mara'][i % 3], see: 'group', add: 'ask', about: ['Rehearsal and concert recordings.', 'Old family tapes.', '', 'Transfers from my records.', 'Music from the road trip.', 'Music for ski trips.'][i] }))); }
const HOME = 'family', libOf = k => LIBS.find(l => l.k === k), inQ = k => k === HOME ? '' : '?in=' + k;
// Each person arranges a library for themselves: the order of its kinds and the page it opens on.
const arrOf = what => JSON.parse(localStorage.getItem('dub2-' + what) || '{}'), libHref = k => { const s = arrOf('start')[k]; return '#library' + (s && s !== 'home' ? '/' + s : '') + inQ(k); };
// A playlist belongs to one library. Everyone who uses the library can change its songs; its name and its end are for whoever started it and the library's owner.
const long = s => { const m = Math.round(s / 60), h = Math.floor(m / 60); return [h && `${h} hr`, (m % 60 || !h) && `${m % 60} min`].filter(Boolean).join(' ').replaceAll(' ', '\u00a0'); };
const plHref = k => '#library/playlists' + inQ(k), plOwn = p => p.by === NAV_ME || (libOf(p.lib).owner === NAV_ME && (p.lib !== HOME || NAV_ADMIN)), plWho = p => p.lib === 'mine' ? '' : p.solo ? 'Only you' : `Started by ${p.by === NAV_ME ? 'you' : p.by}`,
  plMark = p => p.solo ? `<span class="inline-flex items-center gap-1.5">${icon('lock-simple', 14)}Only you</span>` : plWho(p),
  // A playlist its starter keeps to themselves. Nobody else sees it, the library's owner and the admins included.
  plSeen = p => !p.solo || p.by === NAV_ME, plHides = p => p.by === NAV_ME && libOf(p.lib).see !== 'me',
  plSaved = (was, now) => was === now ? 'Saved the name and description.' : now ? 'Only you can see this playlist now.' : 'Everyone in the group can see this playlist now.',
  // Others lose sight of a playlist they helped with, so the choice says so.
  plSee = (p, helped) => [['group', 'Everyone in the group'], ['me', 'Only you', helped.length && !p.solo ? `${helped.length > 1 ? helped.slice(0, -1).join(', ') + ' and ' + helped.at(-1) : helped[0]} added songs, and won’t see it anymore.` : '']];

const HOLD = { '79b63ed2': ['mine'], '40612ee6': ['mine'], '6a8b0c3b': [], 'f31aad46': [], 'ae000006': [] }; // Not in the group's library, so there is something to add and something to approve.
const CABIN = ['aa000002', 'ac000004', '9c91c7c1', '6cfa4270', '542add83', 'e8c71736', '6226dfe4', 'aa000001'], SETS = ['aa000007', '315cbbb9', 'ab6bc17d'];
// The album a loose song's file names. A song from an album in another library keeps that album's name too.
const FROM = { '865ab110': 'Transformers: Revenge of the Fallen – The Album' }, albumOf = s => FROM[s.a.id] || (/^song/.test(TYPES[s.a.id]?.[0] ?? 'song') ? s.a.from || '' : s.a.title);
// A star belongs to the library it was given in, so each library starts with its own.
const seedStars = (libs, h, n) => libs.filter(k => (h + (k === HOME ? 0 : 5 * (1 + LIBS.findIndex(l => l.k === k)))) % n === 0);
const placeLibs = a => { a.libs = HOLD[a.id] ? [...HOLD[a.id]] : [HOME, ...(a.by === NAV_ME ? ['mine'] : []), ...(CABIN.includes(a.id) ? ['cabin'] : []), ...(SETS.includes(a.id) ? ['sets'] : []), ...LIBS.filter(l => l.k.startsWith('crew') && parseInt(a.id.slice(-2), 16) % 6 === +l.k.slice(4)).map(l => l.k)]; };
// Who added an album, the same answer on every page.
const NAV_MEMBERS = ['Geoff', 'Ana', 'June', 'Mara', 'Rob', 'Tomas'], addedBy = a => a.made && NAV_MEMBERS.includes(a.artist) ? a.artist : NAV_MEMBERS[[0, 0, 1, 0, 4, 3, 0, 2][parseInt(a.id.slice(0, 6), 16) % 8]];
const navWaiting = () => window.waitingCount ? window.waitingCount() + (/^#waiting\?.*s=(offer|stuck)/.test(location.hash) ? 1 : 0) : +(sessionStorage.getItem('dub2-wait') ?? (NAV_ADMIN ? 8 : 0));
const navLibs = (l, cur) => l.map(x => ({ t: x.t, href: libHref(x.k), on: cur === 'lib:' + x.k }));
// Light, dark, or whatever the device is set to, which is where everyone starts. The icon shows the theme on the page.
const THEMES = [['light', 'Light', 'sun'], ['dark', 'Dark', 'moon'], ['device', 'Match device', 'device']], deviceDark = matchMedia('(prefers-color-scheme: dark)');
let theme = { night: 'dark', day: 'light' }[new URLSearchParams(location.search).get('theme')] ?? localStorage.getItem('dub2-theme') ?? 'device';
const paintTheme = () => { document.documentElement.dataset.theme = theme === 'dark' || (theme === 'device' && deviceDark.matches) ? 'dubplate-label-night' : 'dubplate-label'; };
deviceDark.addEventListener('change', paintTheme); paintTheme();
const themeButton = () => `<button type="button" class="nav-swap" data-nav="theme" data-at="" aria-expanded="false" aria-label="Theme">${icon('sun')}${icon('moon')}</button>`;
const NAV_MENUS = {
  theme: () => THEMES.map(([k, t, ic]) => ({ t, ic, theme: k, on: k === theme })),
  libs: cur => navLibs(LIBS, cur),
  more: cur => navLibs(LIBS.slice(2), cur),
  me: cur => [
    { head: 'Music' }, { t: 'Waiting on you', href: '#waiting', n: navWaiting(), on: cur === 'waiting' }, { t: 'Your favorites', href: '#library/all?in=any&fav=1' },
    { t: 'Music you added', href: '#library/all?in=any&by=' + NAV_ME }, { t: 'Shared links', href: '#shares', on: cur === 'shares' }, { t: 'New library', href: '#library', act: 'newlib' },
    { head: 'Settings' }, { t: 'Connect a music app', href: '#connect', on: cur === 'connect' }, { t: 'Report a problem', href: '#report', on: cur === 'report' },
    ...(NAV_ADMIN ? [{ head: 'Run the server' }, { t: 'Members', href: '#members', on: cur === 'members' }, { t: 'Genres', href: '#genres', on: cur === 'genres' }, { t: 'Covers and photos', href: '#covers', on: cur === 'covers' }, { t: 'Streaming', href: '#streaming', on: cur === 'streaming' }, { t: 'Server settings', href: '#settings', on: cur === 'settings' }] : []),
    '-', { t: 'Sign out', href: '#login?s=out' }],
};
const navStub = t => `data-act="stub" data-arg="${t} isn’t part of this mockup yet."`;
const navRow = (i, at) => i === '-' ? '<li></li>' : i.theme ? `<li><button type="button" data-theme-pick="${i.theme}" ${i.on ? 'aria-current="true"' : ''}>${icon(i.ic, 20)}${i.t}${i.on ? `<span class="ms-auto">${icon('check')}</span>` : ''}</button></li>` : i.act && !at ? `<li><button type="button" data-act="${i.act}" data-arg="${i.arg ?? ''}">${i.t}</button></li>` : i.head ? `<li class="menu-title">${i.head}</li>`
  : `<li>${i.href ? `<a href="${at}${i.href}" ${i.on ? 'aria-current="page"' : ''}><span>${i.t}</span>${i.n ? `<span class="nav-count">${i.n}</span>` : ''}</a>` : `<button type="button" ${navStub(i.t)}>${i.t}</button>`}</li>`;
let navCur = '';
function topbar(cur, { at = '', exact = true } = {}) {
  navCur = cur;
  const lib = LIBS.find(l => cur === 'lib:' + l.k), extra = LIBS.slice(2), inMore = extra.includes(lib), n = navWaiting();
  const now = on => on ? `aria-current="${exact ? 'page' : 'true'}"` : '';
  const place = (on, t, to, c = '') => `<li class="${c}"><a href="${at}${to}" class="nav-place" ${now(on)}><span class="truncate">${t}</span></a></li>`;
  queueMicrotask(fitBar);
  const drop = (k, t, on, c) => `<li class="${c}"><button type="button" class="nav-place gap-1.5" data-nav="${k}" data-at="${at}" aria-expanded="false" ${on ? 'aria-current="true"' : ''}><span class="truncate">${t}</span>${icon('caret-down', 16)}</button></li>`;
  return `<header class="site-header bg-neutral text-neutral-content"><div class="bar content-measure content-wide">
    <a href="${at}#library" class="bar-mark flex min-h-11 shrink-0 items-center gap-2 text-neutral-content"><img src="mark/mark-medium.svg" alt="" class="size-8"><span class="display text-2xl">dubplate</span></a>
    <nav aria-label="Main"><ul class="place-bar">${drop('libs', lib ? lib.t : 'Libraries', !!lib, 'at-narrow')}${LIBS.slice(0, 2).map(l => place(l === lib, l.t, libHref(l.k), 'at-bar')).join('')}${extra.map(l => place(l === lib, l.t, libHref(l.k), 'at-tabs')).join('')}${extra.length ? drop('more', inMore ? lib.t : 'More libraries', inMore, 'at-more') : ''}</ul></nav>
    <div class="bar-end">${themeButton()}
    <button type="button" class="nav-place gap-2" data-nav="me" data-at="${at}" aria-expanded="false" ${NAV_MENUS.me(cur).some(i => i.on) ? 'aria-current="true"' : ''}><span class="nav-who" aria-hidden="true"><span class="mark mark-nav">${NAV_ME[0]}</span>${n ? `<span class="nav-count">${n}</span>` : ''}</span><span class="max-sm:sr-only">${NAV_ME}</span>${n ? `<span class="sr-only">, ${n} waiting on you</span>` : ''}${icon('caret-down', 16)}</button></div></div></header>`;
}
// Up to two more libraries stand in the bar when their names fit whole. Otherwise all of them go in one menu, so none is ever the odd one out.
function fitBar() {
  const bar = document.querySelector('.bar'); if (!bar) return;
  const was = bar.classList.contains('is-more'), list = bar.querySelector('.place-bar'); if (!list) return; // The sign-in pages have no list of places.
  bar.classList.remove('is-more'); bar.classList.add('is-sizing');
  const more = LIBS.length > 4 || [...list.children].reduce((n, li) => n + li.offsetWidth, 0) > list.clientWidth;
  bar.classList.remove('is-sizing'); bar.classList.toggle('is-more', more);
  if (was !== more) for (const p of bar.querySelectorAll('.place-bar .nav-menu')) p.hidePopover();
}
addEventListener('resize', fitBar); document.fonts.addEventListener('loadingdone', fitBar);
// One answer in a choice between a few, with a note under it when the difference needs one.
const radio = (name, value, label, note, on, off) => `<label class="choice"><input type="radio" class="absolute inset-0 m-0 size-full cursor-pointer appearance-none opacity-0" name="${name}" value="${value}" ${on ? 'checked' : ''} ${off ? 'disabled' : ''}><span class="min-w-0 flex-1"><span class="block font-semibold">${label}</span>${note ? `<span class="block text-sm text-muted">${note}</span>` : ''}</span><span class="choice-check">${icon('check')}</span></label>`;
// In any open menu, the arrow keys move through it, and Home and End go to its ends.
document.addEventListener('keydown', e => { const m = e.target.closest?.('.menu-panel[popover]'), way = { ArrowDown: 1, ArrowUp: -1, Home: 0, End: 0 }[e.key]; if (!m || way === undefined || e.altKey || e.target.matches('input:not([type=checkbox])')) return; const l = [...m.querySelectorAll('a, button, input')].filter(x => !x.disabled), i = l.indexOf(document.activeElement); e.preventDefault(); l[way ? (i + way + l.length) % l.length : e.key === 'Home' ? 0 : l.length - 1]?.focus(); });
document.addEventListener('click', e => {
  const b = e.target.closest('[data-nav]'), inside = e.target.closest('.nav-menu');
  const pick = e.target.closest('[data-theme-pick]')?.dataset.themePick;
  if (pick) { theme = pick; localStorage.setItem('dub2-theme', pick); paintTheme(); }
  if (inside && e.target.closest('a, button')) return inside.hidePopover();
  if (!b) return;
  const k = b.dataset.nav, id = 'nav-' + k, old = document.getElementById(id);
  if (old) return old.hidePopover();
  b.style.anchorName = '--' + id;
  b.insertAdjacentHTML('afterend', `<ul popover id="${id}" class="nav-menu dropdown ${['me', 'theme'].includes(k) ? 'dropdown-end' : ''} menu menu-panel text-base-content" style="position-anchor:--${id}">${NAV_MENUS[k](navCur).map(i => navRow(i, b.dataset.at)).join('')}</ul>`);
  const p = document.getElementById(id);
  b.setAttribute('aria-expanded', 'true');
  p.addEventListener('toggle', t => { if (t.newState !== 'closed') return; b.setAttribute('aria-expanded', 'false'); const f = p.contains(document.activeElement) || document.activeElement === document.body; p.remove(); if (f) b.focus({ preventScroll: true }); });
  p.addEventListener('focusout', t => { if (t.relatedTarget && !p.contains(t.relatedTarget) && t.relatedTarget !== b) p.hidePopover(); });
  p.showPopover();
  p.querySelector('a, button, input').focus({ preventScroll: true });
});

// A name written by hand. The marker face covers Western European letters only, so any other name is set whole in the body face.
const MARKER = /^[\x20-\x7e\u00a0-\u00ff\u0152\u0153\u0160\u0161\u0178\u017d\u017e\u2013\u2014\u2018\u2019\u201c\u201d\u2026]*$/;
const face = t => MARKER.test(t) ? 'font-family="Permanent Marker"' : 'font-family="Work Sans" font-weight="700"';
// A paper sleeve is a sheet with a hole cut in it, so the record behind it can slide out.
const holed = (s, r, fill, x = 0, y = 0) => { const c = s / 2; return `<path fill-rule="evenodd" fill="${fill}" d="M${x} ${y}h${s}v${s}h${-s}zM${x + c - r} ${y + c}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0z"/>`; };
