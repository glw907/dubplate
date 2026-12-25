// A working sketch of the playlist builder on the real library. Throwaway: nothing here is app code.
const $ = s => document.querySelector(s), $$ = s => [...document.querySelectorAll(s)];
const q = new URLSearchParams(location.search);
const fold = s => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/[’‘']/g, '').toLowerCase();

// ------------------------------------------------------------ the library, with broad genres set by hand for the sketch
const G = { 'Hip-Hop': '19aeebc5 8d395d48 f1483df7 76dd166d 6bf51b7b 53fb642d b5933f5e 315cbbb9 3c090ca2', Electronic: '5a4b1aef dbdab698 0632da15 ab6bc17d 9f8ab745 c6ef8cb5 d07b8a89 9997a0f5 8083dd4f 8d8a523e 0ee600f9 84a75fa2 53cec734 93f1aaf5 fc19fd8e a00d47e7 82e8e002 7ad52aed',
  Punk: '15880659 594ba562 5cae2686 9acdc3da 0b914ab7 65401ea1 b7b91e84 ac6b0e85 b30b9f6c c6d84597 e4af8739 ea4b4191 542add83 034b8c88 e23cf04c 16fb224d c4583c7a 0c0c6468 671af7c2 bdadde72', 'Reggae & Ska': '0f2007f7 13cebec8 8c513d13 84899cad 8fba7caa 38900023 ba47e92a',
  Metal: '6cfa4270 5d3b7e82 e469c92b c6884138 40612ee6 ae1ba048', Folk: 'b5553c13 acb1feed 9c91c7c1 45a665a9 b06fbd36 11336dae 2f9a4d99', 'Funk & Soul': '65abc317 47ff616c c5b0d470', Rock: '722d3284 f31aad46 865ab110 a07f6351 e26397cd c1a6059a 906d2876 e1578fe7', Country: '49f9e66d', Soundtrack: '2daa922f', Classical: 'c9398dca' };
const genreOf = {}; for (const [g, ids] of Object.entries(G)) for (const i of ids.split(' ')) genreOf[i] = g;
const SONGS = [], byId = {}, ALB = {};
for (const a of LIB) { ALB[a.id] = a; a.by = addedBy(a); placeLibs(a); a.genre = genreOf[a.id] || 'Alternative & Indie'; a.songs = a.tracks.map((t, i) => { const s = { id: a.id + '-' + i, a, n: t[1], title: t[2], artist: t[3] || a.artist, len: t[4], stars: seedStars(a.libs, parseInt(a.id.slice(0, 6), 16) + i * 7, 23), get fav() { return this.stars.includes(LIBK); } };
  s.key = fold(s.title + ' ' + s.artist + ' ' + a.title + ' ' + albumOf(s)); s.st = fold(s.title); SONGS.push(s); byId[s.id] = s; return s; }); a.key = fold(a.title + ' ' + a.artist); }
LIB.sort((x, y) => y.mt - x.mt);
const find = (artist, title) => SONGS.find(s => s.a.artist === artist && s.title === title);

const ME = NAV_ME;
let uid = 1;
const E = (s, by) => ({ k: 'e' + uid++, id: s.id, by });
const START = [['The Clash', 'Train in Vain'], ['The Beat', 'Save It for Later', 'Ana'], ['The Shins', 'Kissing the Lipless'], ['De La Soul', 'The Magic Number'], ['The White Stripes', 'My Doorbell', 'Rob'], ['Gorillaz', 'On Melancholy Hill'],
  ['Sublime', 'Badfish', 'Rob'], ['David Gray', 'Babylon', 'Ana'], ['Band of Horses', 'The Funeral'], ['Rancid', 'Ruby Soho', 'Rob'], ['Led Zeppelin', 'D’yer Mak’er'], ['The Pogues', 'Dirty Old Town', 'Ana'], ['Aesop Rock', 'None Shall Pass']];
const S = { name: 'Road trip to Homer', note: 'For the drive down in June. Start it at the Girdwood turnoff.',
  list: START.map(([a, t, by]) => { const s = find(a, t); if (!s) console.warn('missing', a, t); return s && E(s, by || ME); }).filter(Boolean),
  sel: new Set(), last: null, view: 'order', q: '', genre: '', decade: '', format: '', fav: false, album: null, menu: null, panel: null, notice: null, sheet: false, back: [], fwd: [], fresh: new Set(), more: 1, picking: false, sheetAdds: [] };
if (q.get('empty')) { S.list = []; S.name = 'New playlist'; S.note = ''; }
// Playlists are shared with the library pages for as long as the tab lives. CUT holds songs this page has no row for.
let PID = q.get('empty') ? null : q.get('p') || 'homer', KEY = 'dub3-pl', EARLY = 'dub3-pl-new', CUT = [];
const stored = key => JSON.parse(sessionStorage.getItem(key) || 'null');
const mine = () => (stored(KEY) || stored(EARLY) || []).find(p => p.id === PID && plSeen(p));
function store(p) { const key = stored(KEY) ? KEY : EARLY, all = stored(key) || [], at = all.findIndex(x => x.id === p.id); if (at < 0) all.push(p); else Object.assign(all[at], p); sessionStorage.setItem(key, JSON.stringify(all)); }
// A new playlist is kept from its first change, and gets its address then.
function save() { if (!PID) { PID = 'p' + Date.now().toString(36); history.replaceState(history.state, '', 'builder.html?p=' + PID); } store({ id: PID, name: S.name, note: S.note, solo: S.solo, lib: LIBK, by: BY, ids: [...S.list.map(e => e.id), ...CUT], adders: S.list.map(e => e.by), built: 1 }); }
// A playlist belongs to one library and holds that library's songs. Everyone who uses the library can change the songs.
// Whoever started it, and the library's owner, can also rename or delete it.
const HERE = PID && mine(), LIBR = libOf(HERE?.lib || q.get('in')) || libOf(HOME), LIBK = LIBR.k, BY = HERE?.by || ME, OWNED = plOwn({ lib: LIBK, by: BY });
const POOL = LIB.filter(a => a.libs.includes(LIBK)), POOLED = SONGS.filter(s => s.a.libs.includes(LIBK));
{ const p = PID && mine();
  if (PID && PID !== 'homer' && !p) location.replace(`pages.html?open=${encodeURIComponent(PID)}#library/playlists`);
  if (p?.ids) { const had = new Set(S.list.map(e => e.id)), ids = PID === 'homer' && !p.built ? p.ids.filter(i => !had.has(i)) : (S.list = [], p.ids); ids.forEach((i, n) => byId[i] ? S.list.push(E(byId[i], p.adders?.[n] || BY)) : CUT.push(i)); }
  if (p && (PID !== 'homer' || p.built)) Object.assign(S, { name: p.name, note: p.note || '' }); S.solo = !!p?.solo; }

const has = id => S.list.findIndex(e => e.id === id);
const time = es => es.reduce((n, e) => n + byId[e.id || e].len, 0);

// ------------------------------------------------------------ every change goes through here, so every change can be undone
let noticeTimer;
let asker;
function notice(n, ms = 7000) { clearTimeout(noticeTimer); if (n?.acts || n?.ask) asker = askerKey(); if (n?.acts || n?.ask || n?.undo || n?.redo) ms = 0; const had = S.notice?.acts || S.notice?.ask; S.notice = n; const inside = $('#notice').contains(document.activeElement); drawNotice(); if (n && !(n.acts || n.ask)) say(n.text);
  if (n?.acts) $('#notice [data-act="nact"]').focus(); else if (!n && (had || inside)) land(asker); if (n && ms) hold(ms); }
const hold = ms => { clearTimeout(noticeTimer); noticeTimer = setTimeout(() => { if ($('#notice').matches(':hover, :focus-within')) return hold(2000); S.notice = null; drawNotice(); }, ms); };
const askerKey = () => { const f = document.activeElement?.closest?.('[data-act]'); return f && !f.closest('#notice') ? [f.dataset.act, f.dataset.arg, !!f.closest('#pane')] : asker; };
// Focus never falls to the page: back to the control that asked, or to the list.
function land(key) { const el = key && $$(`[data-act="${key[0]}"]`).find(x => x.dataset.arg === key[1]); (el || (S.sheet || key?.[2] ? $('#results') : $('#tracks')))?.focus({ preventScroll: true }); }
const snap = () => ({ list: [...S.list], name: S.name, note: S.note, solo: S.solo });
function change(text, fn, fresh = []) { asker = askerKey(); S.back.push({ ...snap(), text }); S.fwd = []; fn(); S.fresh = new Set(fresh); S.sel = new Set([...S.sel].filter(k => S.list.some(e => e.k === k))); save(); draw(); notice({ text, undo: true }); }
const stay = (on, act) => on && $(`#notice [data-act="${act}"]`)?.focus();
function undo() { const s = S.back.pop(); if (!s) return; const on = $('#notice').contains(document.activeElement); S.fwd.push({ ...snap(), text: s.text }); Object.assign(S, s); S.fresh = new Set(); save(); draw(); notice({ text: 'Undone: ' + s.text, redo: true }); stay(on, 'redo'); }
function redo() { const s = S.fwd.pop(); if (!s) return; const on = $('#notice').contains(document.activeElement); S.back.push({ ...snap(), text: s.text }); Object.assign(S, s); save(); draw(); notice({ text: s.text, undo: true }); stay(on, 'undo'); }

function add(ids, { at = null, name = null, force = false } = {}) {
  const dup = ids.filter(i => has(i) >= 0);
  if (dup.length && !force) {
    const rest = ids.filter(i => has(i) < 0);
    const again = () => add(ids, { at, name, force: true });
    if (ids.length === 1) return notice({ text: `“${byId[ids[0]].title}” is already number ${has(ids[0]) + 1}.`, acts: [['Add it again', again], ['Show it', () => reveal(S.list[has(ids[0])].k)]] });
    if (!rest.length) return notice({ text: `All ${ids.length} songs are already in this playlist.`, acts: [['Add them again', again]] });
    return notice({ text: `${dup.length} of these ${ids.length} songs ${dup.length === 1 ? 'is' : 'are'} already here.`, acts: [[`Add the other ${rest.length}`, () => add(rest, { at, name, force: true })], [`Add all ${ids.length}`, again]] });
  }
  const es = ids.map(i => E(byId[i], ME));
  const i = at ?? S.list.length;
  const where = at === null ? '' : ` at number ${i + 1}`;
  if (S.sheet) S.sheetAdds.push(...es);
  change(ids.length === 1 ? `Added “${byId[ids[0]].title}”${where}.` : `Added ${plural(ids.length, 'song')}${name ? ` from ${name}` : ''}${where}.`, () => { S.list.splice(i, 0, ...es); }, es.map(e => e.k));
  pulse();
}
function move(keys, idx) { // idx counts places in the list as it stands
  const set = new Set(keys), moving = S.list.filter(e => set.has(e.k)); if (!moving.length) return;
  const to = S.list.slice(0, idx).filter(e => !set.has(e.k)).length;
  const rest = S.list.filter(e => !set.has(e.k)); const next = [...rest.slice(0, to), ...moving, ...rest.slice(to)];
  if (next.every((e, i) => e === S.list[i])) return;
  change(moving.length === 1 ? `Moved “${byId[moving[0].id].title}” to number ${to + 1}.` : `Moved ${moving.length} songs to numbers ${to + 1} to ${to + moving.length}.`, () => { S.list = next; }, keys);
}
function nudge(k, d) { const keys = S.sel.has(k) ? S.list.filter(e => S.sel.has(e.k)).map(e => e.k) : [k]; const is = keys.map(x => S.list.findIndex(e => e.k === x)); const a = Math.min(...is), b = Math.max(...is); if (d < 0 ? a > 0 : b < S.list.length - 1) move(keys, d < 0 ? a - 1 : b + 2); else say(d < 0 ? 'Already first.' : 'Already last.'); refocus(k); }
function remove(keys) { const n = keys.length, one = byId[S.list.find(e => e.k === keys[0]).id].title; const at = S.list.findIndex(e => e.k === keys[0]); change(n === 1 ? `Removed “${one}” from this playlist.` : `Removed ${n} songs from this playlist.`, () => { S.list = S.list.filter(e => !keys.includes(e.k)); }); const nx = S.list[Math.min(at, S.list.length - 1)]; if (nx) refocus(nx.k); }
function reorder(text, fn) { change(text, () => { S.list = fn([...S.list]); S.view = 'order'; }); }
const shuffle = l => { for (let i = l.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [l[i], l[j]] = [l[j], l[i]]; } return l; };
function spread(l) { const out = []; while (l.length) { const prev = out.at(-1) && byId[out.at(-1).id].artist; const count = {}; l.forEach(e => count[byId[e.id].artist] = (count[byId[e.id].artist] || 0) + 1); let best = -1; l.forEach((e, i) => { const a = byId[e.id].artist; if (a !== prev && (best < 0 || count[a] > count[byId[l[best].id].artist])) best = i; }); out.push(...l.splice(Math.max(best, 0), 1)); } return out; }
const refocus = k => { $(`[data-k="${k}"] [data-act="rowmenu"]`)?.focus({ preventScroll: true }); $(`[data-k="${k}"]`)?.scrollIntoView({ block: 'nearest' }); };
function reveal(k) { S.sheet = false; S.fresh = new Set([k]); notice(null); draw(); $(`[data-k="${k}"]`)?.scrollIntoView({ block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' }); refocus(k); }
function pulse() { const s = $('.sleeve'); if (!s) return; s.classList.add('stage-2'); setTimeout(() => $('.sleeve')?.classList.remove('stage-2'), 320); }

// ------------------------------------------------------------ drawing
const VIEWS = { artist: ['Artist', e => fold(byId[e.id].a.sort || byId[e.id].artist)], title: ['Title', e => byId[e.id].st], year: ['Year', e => byId[e.id].a.year], len: ['Length', e => byId[e.id].len], by: ['Who added it', e => e.by] };
const shown = () => S.view === 'order' ? S.list : [...S.list].sort((x, y) => { const f = VIEWS[S.view][1], a = f(x), b = f(y); return a < b ? -1 : a > b ? 1 : 0; });
const drawHeader = () => { $('#header').innerHTML = topbar('lib:' + LIBK, { at: 'pages.html', exact: false }); };
function sleeve() {
  const arts = [...new Set(S.list.filter(e => byId[e.id].a.art).map(e => byId[e.id].a.id))];
  return `<svg class="object pl-sleeve" viewBox="${arts.length ? '0 0 213 199' : '0 52 227 148'}" aria-hidden="true">${plArt({ name: S.name }, arts)}</svg>`;
}
const thumb = (src, size = 'size-10') => `<img class="thumb printed ${size}" src="${src}" alt="" draggable="false" loading="lazy">`;
const names = l => l.length < 2 ? l.join('') : l.slice(0, -1).join(', ') + ' and ' + l.at(-1);
const seeChoice = () => { const now = S.draft?.see ?? (S.solo ? 'me' : 'group'), helped = [...new Set(S.list.map(e => e.by))].filter(m => m !== ME); return `<fieldset><legend>Who can see it</legend><div class="choice-group">${plSee(S, helped).map(([v, t, note]) => radio('see', v, t, note, v === now)).join('')}</div></fieldset>`; };
const contributors = () => { if (LIBK === 'mine') return ''; const more = [...new Set(S.list.map(e => e.by))].filter(m => m !== BY).map(m => m === ME ? 'you' : m).sort((x, y) => (y === 'you') - (x === 'you')), t = names(more); return `${S.solo ? plMark(S) : `${plWho({ lib: LIBK, by: BY })}. Anyone in ${esc(LIBR.t)} can change it.`}${t && !S.solo ? ` ${t[0].toUpperCase() + t.slice(1)} ${more.length > 1 || more[0] === 'you' ? 'have' : 'has'} added songs.` : ''}`; };
// A daisyUI menu in a popover: daisyUI places it by its anchor, and the browser closes it on Escape or a press outside.
function menuHtml(items, id) { return `<ul popover id="${id}" class="dropdown dropdown-end menu menu-panel text-base-content" style="position-anchor:--${id}">${items.map(i => i === '-' ? '<li></li>' : i.head ? `<li class="menu-title">${i.head}</li>` : i.href ? `<li><a href="${i.href}">${icon(i.ic)}${i.t}</a></li>` : `<li><button type="button" ${i.kbd ? `aria-keyshortcuts="${i.kbd.replace(' ↑', '+ArrowUp').replace(' ↓', '+ArrowDown').replace('Del', 'Delete')}"` : ''} data-act="${i.act}" ${i.arg ? `data-arg="${esc(i.arg)}"` : ''} ${i.on ? 'aria-current="true"' : ''}>${i.ic ? icon(i.ic) : ''}${i.t}${i.kbd ? `<kbd class="kbd kbd-sm pointer-coarse:hidden" aria-hidden="true">${i.kbd}</kbd>` : ''}</button></li>`).join('')}</ul>`; }
function rowMenu(e) {
  const many = S.sel.has(e.k) && S.sel.size > 1;
  const i = S.list.indexOf(e), moves = S.view !== 'order' ? [] : [{ t: 'Move up', act: 'up', arg: e.k, ic: 'arrow-up', kbd: 'Alt ↑' }, { t: 'Move down', act: 'down', arg: e.k, ic: 'arrow-down', kbd: 'Alt ↓' }, { t: 'Move to the top', act: 'top', arg: e.k, ic: 'arrow-line-up' }, { t: 'Move to the end', act: 'end', arg: e.k, ic: 'arrow-line-down' }, { t: 'Move to a number', act: 'askno', arg: e.k, ic: 'hash' }];
  return menuHtml([...moves, { t: 'Show the album here', act: 'goalbum', arg: byId[e.id].a.id + '|' + e.k, ic: 'disc' }, { t: 'Open the album’s page', href: 'pages.html#album/' + byId[e.id].a.id, ic: 'caret-right' }, { t: 'Select songs', act: 'pick', arg: e.k, ic: 'check-square' }, '-',
    { t: many ? `Remove ${S.sel.size} songs from this playlist` : 'Remove from this playlist', act: 'remove', arg: e.k, ic: 'x', kbd: 'Del' }], 'row-menu');
}
function track(e) {
  const s = byId[e.id], on = S.sel.has(e.k), pick = S.picking || S.sel.size, by = LIBK !== 'mine' && e.by !== BY;
  return `<li class="list-row trk" data-k="${e.k}" data-drag="entry:${e.k}" ${on ? 'data-on' : ''} ${S.fresh.has(e.k) ? 'data-fresh' : ''}>
    <label class="group/n relative grid h-11 w-6 cursor-pointer items-center before:absolute before:inset-y-0 before:-inset-x-2.5"><input type="checkbox" class="checkbox checkbox-sm absolute ${pick ? '' : 'opacity-0 group-hover/n:opacity-100 focus-visible:opacity-100'} peer" data-act="sel" data-arg="${e.k}" ${on ? 'checked' : ''} aria-label="Select ${esc(s.title)}"><span class="list-number ${pick ? 'invisible' : 'peer-focus-visible:invisible group-hover/n:invisible'}"><span class="sr-only">Track </span>${S.list.indexOf(e) + 1}</span></label>
    ${thumb(s.a.art)}
    <div class="list-col-grow min-w-0 leading-snug"><div class="flex items-baseline gap-2"><span class="font-semibold @lg:truncate">${esc(s.title)}</span><span class="leader @max-lg:hidden" aria-hidden="true"></span><span class="mono-data @max-lg:hidden"><span class="sr-only">Duration </span>${dur(s.len)}</span></div>
      <div class="flex justify-between gap-x-2 text-sm text-muted @max-lg:block"><span class="@lg:truncate">${esc(s.artist)}<span class="@lg:hidden">, ${dur(s.len)}</span></span>${by ? `<span class="shrink-0 @max-lg:block">Added by ${e.by === ME ? 'you' : e.by}</span>` : ''}</div></div>
    <button type="button" class="btn btn-square btn-ghost -me-3 @max-lg:-me-2 @max-xs:w-9" data-act="rowmenu" data-arg="${e.k}" aria-expanded="false" aria-label="Actions for ${esc(s.title)}">${icon('dots-three', 20)}</button>
    <span class="grip ${S.view === 'order' ? '' : 'invisible'} grid h-11 w-6 place-items-center text-muted pointer-coarse:-me-3 pointer-coarse:w-9" data-handle aria-hidden="true">${icon('dots-six-vertical', 20)}</span></li>`;
}
const tip = (act, name, ic, on, text) => `<span class="pointer-fine:tooltip pointer-fine:tooltip-end" data-tip="${text}"><button type="button" class="btn btn-square btn-ghost" data-act="${act}" ${on ? '' : 'aria-disabled="true"'} aria-label="${name}">${icon(ic, 20)}</button></span>`;
function drawList() {
  const n = S.list.length, sorted = S.view !== 'order', rows = shown(), es = S.list.filter(e => S.sel.has(e.k));
  const tools = S.sel.size || S.picking
    ? `<div class="flex min-h-11 flex-wrap items-center gap-2"><strong class="me-2 tabular-nums">${es.length ? `${plural(es.length, 'song')}, ${long(time(es))}` : 'Choose songs'}</strong>${es.length ? `<button type="button" class="btn" data-act="topsel">Move to the top</button><button type="button" class="btn" data-act="asksel">Move to a number</button><button type="button" class="btn" data-act="removesel">Remove</button>` : ''}<button type="button" class="btn btn-ghost ms-auto px-3" data-act="clear">Done</button></div>`
    : `<div class="flex min-h-11 items-center gap-1"><span class="me-auto text-sm text-muted tabular-nums">${n ? `${plural(n, 'song')}, ${long(time(S.list))}` : 'No songs yet'}</span>${tip('undo', 'Undo', 'arrow-u-up-left', S.back.length, 'Undo (Ctrl+Z)')}${tip('redo', 'Redo', 'arrow-u-up-right', S.fwd.length, 'Redo (Ctrl+Shift+Z)')}
      ${n ? `<button type="button" class="btn btn-ghost gap-2 px-3" data-act="order" aria-expanded="false" style="anchor-name:--order-menu">${icon('arrows-down-up')}<span class="@max-lg:sr-only">Order</span></button>` : ''}</div>`;
  const banner = new URLSearchParams(location.search).get('stale') ? '<div class="alert alert-soft alert-warning items-start"><div class="grid gap-1"><p class="font-semibold">Your change wasn’t saved</p><p>Ana changed this playlist while you had it open. You’re seeing the new version now. Check it, then make your change again.</p><div class="do mt-1"><button type="button" class="btn" data-act="seen">OK</button></div></div></div>' : sorted ? `<div class="alert alert-soft bg-base-200 @max-xl:flex @max-xl:flex-wrap"><p><strong>Sorted by ${VIEWS[S.view][0].toLowerCase()}.</strong> Music apps still play the playlist’s order.</p><div class="flex flex-wrap gap-2"><button type="button" class="btn" data-act="keeporder">Make this the order</button><button type="button" class="btn btn-ghost px-3" data-act="view" data-arg="order">Show playlist order</button></div></div>` : '';
  const body = !n ? `<div class="flow flow-tight rounded-box border-2 border-dashed border-base-content px-6 py-10 text-center" id="tracks" tabindex="-1"><p class="font-semibold">Start with a song or an album</p><p class="text-sm text-muted text-balance">Select + beside anything in ${esc(LIBR.t)}<span class="max-split:hidden">, or drag it here</span>. Changes save automatically.</p></div>`
    : `<ol class="list list-dense relative bg-base-100 py-1.5 text-base" id="tracks" tabindex="-1" role="list" aria-label="Songs in ${esc(S.name)}">${rows.map(track).join('')}</ol>`;
  const head = S.panel === 'edit' ? `<div class="panel w-full"><form class="form" data-form="edit"><h1 class="sr-only">${esc(S.name)}</h1><div class="field"><label class="field-label" for="f-name">Name</label><input id="f-name" class="input validator w-full text-base" required pattern=".*\\S.*" value="${esc(S.draft?.name ?? S.name)}"><p class="validator-hint mt-0 hidden text-sm">Enter a name for the playlist.</p></div>
      <div class="field"><label class="field-label" for="f-note">Description</label><p class="hint" id="f-hint">Music apps show it under the name.</p><textarea id="f-note" class="textarea note-field w-full text-base" aria-describedby="f-hint">${esc(S.draft?.note ?? S.note)}</textarea></div>${plHides({ lib: LIBK, by: BY }) ? seeChoice() : ''}<div class="do"><button class="btn btn-primary">Save</button><button type="button" class="btn btn-ghost" data-act="closepanel">Cancel</button></div></form></div>`
    : `<div class="flow flow-row min-w-0 flex-1"><h1 class="display page-title text-4xl @max-lg:text-3xl">${esc(S.name)}</h1>${S.note ? `<p class="@max-lg:hidden">${esc(S.note)}</p>` : ''}${contributors() ? `<p class="text-sm text-muted">${contributors()}</p>` : ''}
      <div class="-ms-3 flex flex-wrap">${OWNED ? `<button type="button" class="btn btn-ghost gap-2 px-3 @max-lg:px-2.5" data-act="edit">${icon('pencil-simple')}<span>Edit<span class="@max-lg:sr-only"> details</span></span></button>` : ''}<button type="button" class="btn btn-square btn-ghost" data-act="plmore" aria-expanded="false" style="anchor-name:--pl-menu" aria-label="More for this playlist">${icon('dots-three', 20)}</button></div></div>`;
  document.title = `${S.name} - dubplate mockup`; $('#playlist').innerHTML = `<div class="flow flow-1rem"><a href="pages.html${plHref(LIBK)}" class="btn btn-ghost -ms-3 max-w-full justify-self-start gap-2 self-start px-3">${icon('caret-left')}Playlists</a><div class="flex items-start gap-3 @lg:gap-6">${S.panel === 'edit' ? '' : sleeve()}${head}</div>${S.note && S.panel !== 'edit' ? `<p class="@lg:hidden">${esc(S.note)}</p>` : ''}<div class="flow flow-row">${tools}${banner}${body}</div></div>`;
  S.fresh = new Set();
  if (S.menu) openMenu();
}
function openMenu() {
  const m = S.menu, row = m.startsWith('row:') && m.slice(4), btn = row ? $(`[data-act="rowmenu"][data-arg="${row}"]`) : $(m === 'order' ? '[data-act="order"]' : '[data-act="plmore"]'); if (!btn) { S.menu = null; return; }
  const id = row ? 'row-menu' : m === 'order' ? 'order-menu' : 'pl-menu'; if (row) btn.style.anchorName = '--row-menu';
  btn.insertAdjacentHTML('afterend', row ? rowMenu(S.list.find(e => e.k === row)) : m === 'order' ? menuHtml([{ head: 'Sort this view by' }, { t: 'Playlist order', act: 'view', arg: 'order', on: S.view === 'order' }, ...Object.entries(VIEWS).map(([k, v]) => ({ t: v[0], act: 'view', arg: k, on: S.view === k })), { head: 'Change the order' }, { t: 'Keep each artist’s songs apart', act: 'spread', ic: 'arrows-out-line-vertical' }, { t: 'Shuffle once', act: 'shuffle', ic: 'shuffle' }], id)
    : menuHtml([{ t: 'Make a copy', act: 'copypl', ic: 'playlist' }, ...(OWNED ? [{ t: 'Delete playlist', act: 'delpl', ic: 'trash' }] : [])], id));
  const p = $('#' + id); btn.setAttribute('aria-expanded', 'true'); p.showPopover(); p.querySelector('button').focus({ preventScroll: true });
  p.addEventListener('focusout', e => { if (e.relatedTarget && !p.contains(e.relatedTarget) && e.relatedTarget !== btn) p.hidePopover(); });
  p.addEventListener('toggle', e => { if (e.newState === 'closed') { btn.setAttribute('aria-expanded', 'false'); if (S.menu === m) S.menu = null; const f = p.contains(document.activeElement) || document.activeElement === document.body; p.remove(); if (f) btn.focus({ preventScroll: true }); } });
}

const addBtn = (s, at) => `<button type="button" class="btn btn-square btn-ghost -me-2 ${at >= 0 ? 'text-ink-accent' : ''}" data-act="add" data-arg="${s.id}" aria-label="${at >= 0 ? `${esc(s.title)}, number ${at + 1} in this playlist. Add again` : `Add ${esc(s.title)}`}">${icon(at >= 0 ? 'check' : 'plus', 20)}</button>`;
const songRow = (s, { noart = false } = {}) => `<li class="list-row ${noart ? 'by-number' : ''}" data-drag="song:${s.id}">${noart ? `<span class="list-number ${new Set(s.a.tracks.map(t => t[0])).size > 1 ? 'w-[4ch]' : 'w-[2ch]'}">${new Set(s.a.tracks.map(t => t[0])).size > 1 ? s.a.tracks[s.a.songs.indexOf(s)][0] + '-' : ''}${s.n}</span>` : thumb(s.a.art)}
    <div class="list-col-grow min-w-0 leading-snug"><div class="flex items-baseline gap-2"><span class="${noart ? '' : 'truncate'} font-semibold">${esc(s.title)}${s.fav ? ` <span class="text-ink-warning">${icon('star-fill', 14, 'inline align-[-.1em]')}</span><span class="sr-only">, a favorite</span>` : ''}</span>${noart ? '<span class="leader" aria-hidden="true"></span>' : ''}</div>${noart && s.artist === s.a.artist ? '' : `<div class="truncate text-sm text-muted">${esc([s.artist, noart ? '' : albumOf(s)].filter(Boolean).join(', '))}</div>`}</div>
    <span class="mono-data text-muted">${dur(s.len)}</span>${addBtn(s, has(s.id))}</li>`;
const songs = (rows, tag = 'ul') => `<${tag} role="list" class="list list-dense bg-base-100 py-1.5 text-base">${rows}</${tag}>`;
const inCount = a => a.songs.filter(s => has(s.id) >= 0).length;
const tile = a => { const c = inCount(a);
  return `<li class="tile min-w-0" data-drag="album:${a.id}"><div class="indicator w-full"><button type="button" class="indicator-item indicator-bottom indicator-end btn btn-square btn-sm before:absolute before:-inset-1 [--indicator-x:.375rem] [--indicator-y:.375rem]" data-act="addalbum" data-arg="${a.id}" aria-label="Add all ${plural(a.songs.length, 'song')} from ${esc(a.title)}">${icon('plus', 16)}</button>
    <button type="button" class="block w-full cursor-pointer" data-act="album" data-arg="${a.id}" aria-label="${esc(a.title)}, ${esc(a.artist)}" aria-describedby="t-${a.id}">${thumb(a.art, 'w-full aspect-square')}</button></div>
    <div class="mt-2.5 text-sm leading-snug" aria-hidden="true"><p class="line-clamp-2 font-semibold">${esc(a.title)}</p><p class="truncate text-muted">${esc(a.artist)}</p><div id="t-${a.id}">${kindName(a) ? `<p>${kindName(a)}</p>` : ''}${c ? `<p class="font-semibold text-ink-accent">${c === a.songs.length ? 'All added' : `${c} of ${a.songs.length} added`}</p>` : ''}</div></div></li>`; };
const kindName = a => { const t = TYPES[a.id]?.[0] || ''; return ([[/mixtape/, 'Mixtape'], [/dj-mix/, 'DJ mix'], [/live/, 'Live recording'], [/demo/, 'Demo'], [/compilation/, 'Compilation'], [/remix/, 'Remixes'], [/^ep/, 'EP'], [/^single/, 'Single'], [/soundtrack/, 'Soundtrack']].find(([x]) => x.test(t)) || ['', ''])[1]; };
const covers = l => `<ul role="list" class="grid grid-cols-[repeat(auto-fill,minmax(6rem,1fr))] gap-x-4 gap-y-5 @md:grid-cols-[repeat(auto-fill,minmax(7rem,1fr))]">${l.map(tile).join('')}</ul>`;
const section = (h, body, more = '') => `<section class="flow flow-heading"><div class="flex min-h-11 items-center"><h3 class="me-auto font-semibold">${h}</h3>${more}</div>${body}</section>`;
const pass = a => (!S.genre || a.genre === S.genre) && (!S.decade || a.year.slice(0, 3) === S.decade) && (!S.format || formatOf(TYPES[a.id]?.[1] || '') === S.format);
function paneBody() {
  if (S.album) { const a = ALB[S.album], c = inCount(a);
    return `<div class="flow flow-1rem"><button type="button" class="btn btn-ghost -ms-3 gap-2 px-3" data-act="closealbum">${icon('caret-left')}${esc(LIBR.t)}</button>
      <div class="flex gap-4" data-drag="album:${a.id}">${thumb(a.art, 'size-32')}<div class="flow flow-tight min-w-0"><h3 class="text-lg leading-tight font-semibold text-balance" tabindex="-1">${esc(a.title)}</h3><p>${esc(a.artist)}</p><p class="text-sm text-muted">${kindName(a) ? kindName(a) + ', ' : ''}${a.genre}, ${a.year}</p>${c ? `<p class="text-sm font-semibold text-ink-accent">${c} of ${a.songs.length} added</p>` : ''}</div></div>
      <button type="button" class="btn gap-2" data-act="addalbum" data-arg="${a.id}">${icon('plus')}Add all ${plural(a.songs.length, 'song')}, ${long(a.songs.reduce((n, s) => n + s.len, 0))}</button>${songs(a.songs.map(s => songRow(s, { noart: true })).join(''), 'ol')}</div>`; }
  const w = fold(S.q).split(/\s+/).filter(Boolean), active = w.length || S.genre || S.decade || S.format || S.fav, hit = k => w.every(x => k.includes(x));
  const albums = S.fav ? [] : POOL.filter(a => pass(a) && hit(a.key));
  if (!active) return section('Everything, newest first', covers(albums));
  const found = POOLED.filter(s => pass(s.a) && (!S.fav || s.fav) && hit(s.key)).sort((x, y) => { const p = s => w.length && s.st.startsWith(fold(S.q).trim()) ? 0 : w.length && w.every(t => s.st.includes(t)) ? 1 : 2; return p(x) - p(y); });
  if (!albums.length && !found.length) return `<div class="flow flow-row py-4"><p class="font-semibold">Nothing in ${esc(LIBR.t)} matches${S.q ? ` “${esc(S.q)}”` : ' these filters'}.</p>${S.genre || S.decade || S.format || S.fav ? `<button type="button" class="btn" data-act="nofilter">Clear the filters</button>` : `<p class="text-sm text-muted">Check the spelling, or search by artist.</p>`}</div>`;
  const cap = w.length ? 4 : 8, lim = 20 * S.more;
  return `${albums.length ? section(albums.every(a => !kindName(a)) ? plural(albums.length, 'album') : `${albums.length}${nb}${albums.length === 1 ? 'release' : 'releases'}`, covers(S.allAlbums ? albums : albums.slice(0, cap)), albums.length > cap ? `<button type="button" class="btn btn-ghost -me-3 px-3" data-act="allalbums" aria-expanded="${!!S.allAlbums}">${S.allAlbums ? 'Show fewer' : 'Show all'}</button>` : '') : ''}
    ${found.length ? section(plural(found.length, S.fav ? 'favorite song' : 'song'), songs(found.slice(0, lim).map(s => songRow(s)).join('')) + (found.length > lim ? `<button type="button" class="btn" data-act="more">Show more</button>` : '')) : ''}`;
}
let telling;
const tell = () => { clearTimeout(telling); telling = setTimeout(() => say($$('#results h3').map(h => h.textContent).join(', ') || 'Nothing matches.'), 600); };
function drawPane(first) {
  if (first) { const gs = [...new Set(POOL.map(a => a.genre))].sort(), ds = [...new Set(POOL.map(a => a.year.slice(0, 3)))].sort();
    $('#pane').innerHTML = `<div class="flex h-full flex-col max-split:h-dvh max-split:max-h-none max-split:w-full max-split:max-w-none max-split:rounded-none max-split:border-0 max-split:bg-base-100 max-split:px-(--gutter) max-split:pt-4 max-split:pb-0 max-split:shadow-none"><div class="flow flow-row pb-3"><div class="flex min-h-11 items-center"><h2 id="pane-h" class="display me-auto text-2xl">${esc(LIBR.t)}</h2><button type="button" class="btn btn-primary split:hidden" data-act="sheetdone">Done</button></div>
      <label class="input w-full"><span class="sr-only">Search ${esc(LIBR.t)}</span>${icon('magnifying-glass')}<input id="search" type="search" placeholder="Find a song, album, or artist" autocomplete="off"></label>
      <div class="grid grid-cols-2 gap-2"><select class="select w-full" id="genre" aria-label="Genre"><option value="">Any genre</option>${gs.map(g => `<option>${g}</option>`).join('')}</select><select class="select w-full" id="decade" aria-label="Decade"><option value="">Any decade</option>${ds.map(d => `<option value="${d}">${d}0s</option>`).join('')}</select><select class="select w-full" id="format" aria-label="Format"><option value="">Any format</option>${formatsIn(k => POOL.some(a => formatOf(TYPES[a.id]?.[1] || '') === k)).map(([k, t]) => `<option value="${k}">${t}</option>`).join('')}</select>
      <button type="button" class="btn gap-2" id="fav" data-act="fav" aria-pressed="false">${icon('star')}Favorites</button></div></div><div class="results flow min-h-0 flex-1 overflow-y-auto overscroll-contain pb-28 split:pb-4" id="results" tabindex="-1"></div></div>`;
    $('#search').addEventListener('input', e => { S.q = e.target.value; S.album = null; S.more = 1; S.allAlbums = false; drawPane(); $('#results').scrollTop = 0; tell(); });
    $('#genre').addEventListener('change', e => { S.genre = e.target.value; S.album = null; S.allAlbums = false; drawPane(); tell(); }); $('#decade').addEventListener('change', e => { S.decade = e.target.value; S.album = null; S.allAlbums = false; drawPane(); tell(); }); $('#format').addEventListener('change', e => { S.format = e.target.value; S.album = null; S.allAlbums = false; drawPane(); tell(); }); }
  $('#fav').setAttribute('aria-pressed', S.fav); $('#fav').firstElementChild.outerHTML = icon(S.fav ? 'star-fill' : 'star'); $('#genre').value = S.genre; $('#decade').value = S.decade; $('#format').value = S.format;
  const st = $('#results').scrollTop; $('#results').innerHTML = paneBody(); $('#results').scrollTop = st;
}
// daisyUI's toast holding its alert, whose text and trailing button lay themselves out since 5.8.
function drawNotice() { const n = S.notice, host = S.sheet ? $('#pane') : document.body; if ($('#notice').parentNode !== host) host.append($('#notice'), $('#live'));
  $('#notice').className = `toast toast-center z-50 ${n ? '' : 'hidden'} max-sm:w-[calc(100vw-2rem)] ${S.sheet ? '' : 'max-split:bottom-20 split:left-[calc(50%-9.5rem)] lg:left-[calc(50%-17rem)]'}`;
  $('#notice').innerHTML = !n ? '' : `<div class="alert alert-soft ${n.acts || n.ask ? 'alert-warning' : 'bg-base-200'} max-sm:flex max-sm:flex-wrap max-sm:justify-between max-sm:gap-x-3 max-sm:gap-y-1" role="group" aria-label="${n.acts || n.ask ? 'Question' : 'Last change'}"><p>${esc(n.text)}</p><div class="flex flex-wrap items-center gap-1">${n.ask ? `<form data-form="no" class="join"><input id="no" class="input join-item w-20" inputmode="numeric" aria-label="Number" value="${n.ask.at}"><button class="btn join-item">Move</button></form>` : ''}${n.link ? `<a class="btn btn-ghost px-3" href="${n.link[1]}">${n.link[0]}</a>` : ''}${n.undo ? '<button type="button" class="btn btn-ghost px-3" data-act="undo">Undo</button>' : ''}${n.redo ? '<button type="button" class="btn btn-ghost px-3" data-act="redo">Redo</button>' : ''}${(n.acts || []).map((a, i) => `<button type="button" class="btn ${i ? 'btn-ghost px-3' : ''}" data-act="nact" data-arg="${i}">${a[0]}</button>`).join('')}${n.acts || n.ask || n.undo || n.redo ? `<button type="button" class="btn btn-square btn-ghost" data-act="nclose" aria-label="Close">${icon('x')}</button>` : ''}</div></div>`; if (n?.ask) { $('#no').focus(); $('#no').select(); } }
// Beside the playlist the library is a region; under 1,024 px it is a modal dialog, so focus stays in it and comes back.
function syncPane() { const d = $('#pane'), wide = matchMedia('(min-width: 44rem)').matches, want = wide ? 'side' : S.sheet ? 'modal' : 'shut'; if (d.dataset.as === want) return; if (d.open) d.close(); d.dataset.as = want; d.classList.toggle('modal', want !== 'side'); d.firstElementChild.classList.toggle('modal-box', want !== 'side'); if (want === 'side') { S.sheet = false; d.setAttribute('role', 'region'); d.show(); document.activeElement?.closest?.('#pane') && document.activeElement.blur(); } else { d.removeAttribute('role'); if (want === 'modal') d.showModal(); } }
addEventListener('resize', () => { syncPane(); });
function draw() { const f = document.activeElement?.closest?.('[data-act]'), key = f && [f.dataset.act, f.dataset.arg]; syncPane(); drawList(); drawPane(); if (key && document.activeElement === document.body) { const el = $$(`[data-act="${key[0]}"]`).find(x => x.dataset.arg === key[1]); el?.focus({ preventScroll: true }); } }

// ------------------------------------------------------------ actions
const askNumber = keys => { const i = S.list.findIndex(e => e.k === keys[0]); notice({ text: keys.length === 1 ? `Move “${byId[S.list[i].id].title}” to number` : `Move ${keys.length} songs to number`, ask: { keys, at: i + 1 } }, 0); };
const selKeys = () => S.list.filter(e => S.sel.has(e.k)).map(e => e.k);
const target = k => S.sel.has(k) && S.sel.size > 1 ? selKeys() : [k];
const toggleMenu = m => { if (S.menu === m) return $('.menu-panel[popover]')?.hidePopover(); S.menu = m; openMenu(); };
let eat = null; document.addEventListener('pointerdown', e => { const m = $('.menu-panel[popover]'); eat = m?.matches(':popover-open') && !m.contains(e.target) && [undefined, m.id.slice(4)].includes(e.target.closest('[data-nav]')?.dataset.nav) ? m : null; }, true); document.addEventListener('mousedown', e => eat && e.preventDefault(), true); document.addEventListener('keydown', () => { eat = null; }, true);
document.addEventListener('click', e => { if (!eat) return; e.preventDefault(); e.stopImmediatePropagation(); if (eat.isConnected && eat.matches(':popover-open')) eat.hidePopover(); eat = null; }, true);
// On a phone the library covers the page, so each step into it is a step Back can undo.
let depth = 0; if (history.state?.d) history.replaceState(null, '');
const step = () => S.sheet && history.pushState({ d: ++depth }, ''), leave = n => { if (depth > n) { const by = n - depth; depth = n; history.go(by); } };
addEventListener('popstate', e => { const d = e.state?.d || 0; depth = d; if (!S.sheet) return; if (!d) shutSheet(); else if (d < 2 && S.album) shutAlbum(); });
function shutSheet() { S.sheet = false; const n = S.sheetAdds.filter(e => S.list.includes(e)); S.fresh = new Set(n.map(e => e.k)); draw(); if (n.length) { notice({ text: `Added ${plural(n.length, 'song')}. The playlist is ${long(time(S.list))} long.` }); $(`[data-k="${n[0].k}"]`)?.scrollIntoView({ block: 'center' }); } const row = S.asked && $(`[data-k="${S.asked}"]`); S.asked = null; ((row && [...row.querySelectorAll('button')].at(-1)) || $('[data-act="sheet"]')).focus({ preventScroll: true }); }
function shutAlbum() { const i = S.album; S.album = null; drawPane(); ($(`#pane [data-act="album"][data-arg="${i}"]`) || $('#results')).focus(); }
const A = {
  seen: () => { history.replaceState(null, '', location.href.replace(/[?&]stale=1/, '')); drawList(); $('main h1').focus?.(); },
  delpl: () => { sessionStorage.setItem('dub2-pl-gone', PID || ''); location.href = 'pages.html' + plHref(LIBK); },
  add: i => { if (matchMedia('(pointer: coarse)').matches && document.activeElement?.id === 'search') document.activeElement.blur(); add([i]); }, addalbum: i => add(ALB[i].songs.map(s => s.id), { name: ALB[i].title }), album: i => { S.album = i; drawPane(); step(); $('#results').scrollTop = 0; $('#pane h3').focus({ preventScroll: true }); }, closealbum: () => { shutAlbum(); leave(1); },
  goalbum: x => { const [i, k] = x.split('|'); S.menu = null; S.album = i; if ($('#pane').dataset.as !== 'side') { S.sheet = true; S.sheetAdds = []; S.asked = k; step(); } draw(); $('#results').scrollTop = 0; $('#pane h3').focus({ preventScroll: true }); }, undo, redo, more: () => { S.more++; drawPane(); }, allalbums: () => { S.allAlbums = !S.allAlbums; drawPane(); $('[data-act="allalbums"]').focus({ preventScroll: true }); }, fav: () => { S.fav = !S.fav; S.album = null; drawPane(); tell(); }, nofilter: () => { S.genre = S.decade = S.format = ''; S.fav = false; drawPane(); tell(); },
  rowmenu: k => toggleMenu('row:' + k), order: () => toggleMenu('order'),
  plmore: () => toggleMenu('pl'), copypl: () => { S.menu = null; const id = 'p' + Date.now().toString(36), name = S.name + ' copy'; store({ id, name, note: S.note, solo: S.solo, lib: LIBK, by: ME, ids: [...S.list.map(e => e.id), ...CUT], built: 1 }); drawList(); notice({ text: `Made “${name}”.`, link: ['Open it', 'builder.html?p=' + id] }); },
  stub: t => { S.menu = null; drawList(); notice({ text: t }); },
  up: k => { S.menu = null; nudge(k, -1); }, down: k => { S.menu = null; nudge(k, 1); }, top: k => { S.menu = null; move(target(k), 0); draw(); refocus(k); }, end: k => { S.menu = null; move(target(k), S.list.length); draw(); refocus(k); }, askno: k => { S.menu = null; drawList(); askNumber(target(k)); }, asksel: () => askNumber(selKeys()), topsel: () => move(selKeys(), 0),
  pick: k => { S.menu = null; S.picking = true; S.sel.add(k); draw(); }, clear: () => { S.sel.clear(); S.picking = false; draw(); }, remove: k => { S.menu = null; remove(target(k)); }, removesel: () => { const k = selKeys(); S.picking = false; remove(k); },
  view: v => { S.menu = null; S.view = v; S.sel.clear(); draw(); $('[data-act="order"]').focus(); say(v === 'order' ? 'Showing the playlist’s order.' : `Sorted by ${VIEWS[v][0].toLowerCase()}.`); }, keeporder: () => { const l = shown(), n = VIEWS[S.view][0].toLowerCase(); change(`The playlist’s order is now by ${n}.`, () => { S.list = [...l]; S.view = 'order'; }); }, shuffle: () => { S.menu = null; reorder('Shuffled the playlist.', shuffle); }, spread: () => { S.menu = null; reorder('Spread each artist’s songs through the playlist.', spread); },
  edit: () => { S.panel = 'edit'; drawList(); $('#f-name').focus(); $('#f-name').select(); }, closepanel: () => { const p = S.panel; S.panel = S.draft = null; drawList(); $(`[data-act="${p}"]`).focus(); },
  sheet: () => { S.sheet = true; S.sheetAdds = []; S.asked = null; notice(null); step(); draw(); $('[data-act="sheetdone"]').focus(); }, sheetdone: () => { shutSheet(); leave(0); },
  nact: i => { const f = S.notice.acts[i][1]; notice(null); f(); }, nclose: () => notice(null)
};
function pickSel(k, ev) { const order = shown().map(e => e.k); if (ev.shiftKey && S.last) { const [a, b] = [order.indexOf(S.last), order.indexOf(k)].sort((x, y) => x - y); order.slice(a, b + 1).forEach(x => S.sel.add(x)); } else { S.sel.has(k) ? S.sel.delete(k) : S.sel.add(k); S.last = k; } if (!S.sel.size) S.picking = false; drawList(); $(`[data-act="sel"][data-arg="${k}"]`)?.focus({ preventScroll: true }); }
let suppress = false;
document.addEventListener('click', ev => {
  if (suppress) { suppress = false; ev.preventDefault(); ev.stopPropagation(); return; }
  const b = ev.target.closest('[data-act]');
  if (b?.dataset.act === 'sel') { ev.preventDefault(); return setTimeout(() => pickSel(b.dataset.arg, ev)); }
  if (b) { ev.preventDefault(); if (b.getAttribute('aria-disabled') === 'true') return; const act = b.dataset.act, side = !!b.closest('#pane'); if (b.closest('.menu-panel[popover]')) { S.menu = null; b.closest('.menu-panel').hidePopover(); } A[act]?.(b.dataset.arg); if (document.activeElement === document.body) land([act, b.dataset.arg, side]); return; }
  const li = ev.target.closest('.trk'); if (li && !ev.target.closest('label') && (ev.shiftKey || ev.ctrlKey || ev.metaKey || S.picking || S.sel.size)) pickSel(li.dataset.k, ev);
}, true);
document.addEventListener('input', e => { if (e.target.closest('[data-form="edit"]')) S.draft = { name: $('#f-name').value, note: $('#f-note').value, see: $('[name=see]:checked')?.value }; });
document.addEventListener('submit', ev => { ev.preventDefault(); const f = ev.target.dataset.form;
  if (f === 'edit') { const n = $('#f-name').value.trim(); if (!n) return; const t = $('#f-note').value.trim(); const solo = $('[name=see]:checked')?.value === 'me'; S.panel = S.draft = null; change(plSaved(!!S.solo, solo), () => { S.name = n; S.note = t; S.solo = solo; }); $('[data-act="edit"]').focus(); }
  if (f === 'no') { const { keys } = S.notice.ask, v = Math.max(1, Math.min(S.list.length, parseInt($('#no').value) || 1)); notice(null); const set = new Set(keys); const rest = S.list.filter(e => !set.has(e.k)); const anchor = rest[v - 1]; move(keys, anchor ? S.list.indexOf(anchor) : S.list.length); $(`[data-k="${keys[0]}"]`)?.scrollIntoView({ block: 'nearest' }); refocus(keys[0]); } });
document.addEventListener('keydown', ev => {
  const typing = ev.target.matches?.('input:not([type=checkbox]):not([type=radio]), textarea, select');
  if (ev.key === 'Escape') { if (drag) return endDrag(false); if (S.menu) return; if (ev.target.id === 'search' && ev.target.value) { ev.preventDefault(); ev.target.value = ''; ev.target.dispatchEvent(new Event('input')); return; } if (S.notice?.ask || S.notice?.acts) return notice(null); if (S.sel.size) return A.clear(); if (S.sheet) return depth > 1 ? A.closealbum() : A.sheetdone(); }
  if (typing) return;
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'z') { ev.preventDefault(); return ev.shiftKey ? redo() : undo(); }
  const li = ev.target.closest?.('.trk');
  if (li && S.view === 'order' && ev.altKey && ['ArrowUp', 'ArrowDown'].includes(ev.key)) { ev.preventDefault(); nudge(li.dataset.k, ev.key === 'ArrowUp' ? -1 : 1); $(`[data-k="${li.dataset.k}"]`).scrollIntoView({ block: 'nearest' }); }
  else if (li && (ev.key === 'Delete' || ev.key === 'Backspace')) remove(target(li.dataset.k));
});

// ------------------------------------------------------------ dragging: a mouse takes the whole row, a finger only the handle
let drag = null, press = null, scroller;
document.addEventListener('pointerdown', ev => { if (ev.button) return; const d = ev.target.closest('[data-drag]'); if (!d) return; const [kind, id] = d.dataset.drag.split(':'); const ctl = ev.target.closest('button, input, label, .menu-panel');
  if (ctl && !(kind === 'album' && ctl.dataset.act === 'album')) return; if (kind === 'entry' && S.view !== 'order') return; const touch = ev.pointerType !== 'mouse', held = touch, grip = !!ev.target.closest('[data-handle]'); if (held && !grip && $('#pane').dataset.as !== 'side') return;
  press = { kind, id, x: ev.clientX, y: ev.clientY, touch, held, grip }; if (held) { const p = press; holding = setTimeout(() => { if (press !== p) return; lift(ev); }, grip ? 150 : 450); } });
let holding;
document.addEventListener('touchmove', ev => { if (drag) ev.preventDefault(); }, { passive: false });
document.addEventListener('contextmenu', ev => { if (press?.touch || drag?.touch) ev.preventDefault(); });
function lift(ev) { drag = press; drag.cx = ev.clientX; drag.cy = ev.clientY; S.menu = null; drag.ids = drag.kind === 'entry' ? target(drag.id) : drag.kind === 'song' ? [drag.id] : ALB[drag.id].songs.map(s => s.id);
    const s0 = drag.kind === 'entry' ? byId[S.list.find(e => e.k === drag.id).id] : drag.kind === 'song' ? byId[drag.id] : null, art = s0 ? s0.a.art : ALB[drag.id].art, n = drag.ids.length;
    $('#ghost').innerHTML = `${thumb(art, 'size-9')}<span class="truncate">${esc(n > 1 ? (drag.kind === 'album' ? `${ALB[drag.id].title}, ${plural(n, 'song')}` : plural(n, 'song')) : s0 ? s0.title : ALB[drag.id].title)}</span>`; $('#ghost').hidden = false; document.body.classList.add('dragging');
    if (drag.kind === 'entry') drag.ids.forEach(k => $(`[data-k="${k}"]`)?.setAttribute('data-lifted', '')); if (S.view !== 'order') { S.view = 'order'; drawList(); } scroller = setInterval(() => { if (!drag) return; const foot = innerHeight - ($('#phonebar').offsetHeight || 0), z = 56, v = drag.cy < z ? drag.cy - z : drag.cy > foot - z ? Math.min(drag.cy - (foot - z), z) : 0; if (v && drag.over) { scrollBy(0, v / z * 9); place(); } }, 16); if (drag.touch) follow(ev); }
function follow(ev) { drag.cx = ev.clientX; drag.cy = ev.clientY; const g = $('#ghost'); g.style.left = Math.max(8, Math.min(ev.clientX + (drag.touch ? -120 : 14), innerWidth - 260)) + 'px'; g.style.top = ev.clientY + (drag.touch ? -76 : 10) + 'px'; place(); }
document.addEventListener('pointermove', ev => {
  if (press && !drag) { const far = Math.hypot(ev.clientX - press.x, ev.clientY - press.y); if (press.held) { if (far > 10 && !press.grip) { clearTimeout(holding); press = null; } } else if (far > 5) lift(ev); }
  if (drag) follow(ev); });
function place() { const box = $('#tracks'), r = box.getBoundingClientRect(); drag.over = drag.cx > r.left - 60 && drag.cx < r.right + 24; $('.drop-line')?.remove(); drag.idx = null; if (!drag.over) return;
  const rows = $$('.trk'); let i = rows.findIndex(x => { const b = x.getBoundingClientRect(); return drag.cy < b.top + b.height / 2; }); if (i < 0) i = rows.length; drag.idx = i;
  const y = !rows.length ? 8 : i < rows.length ? rows[i].offsetTop : rows.at(-1).offsetTop + rows.at(-1).offsetHeight; box.insertAdjacentHTML('beforeend', `<li class="drop-line" aria-hidden="true" style="top:${y}px"></li>`); }
function endDrag(ok) { const d = drag; drag = press = null; clearInterval(scroller); $('#ghost').hidden = true; document.body.classList.remove('dragging'); $('.drop-line')?.remove(); $$('[data-lifted]').forEach(x => x.removeAttribute('data-lifted')); if (!d) return; suppress = true; setTimeout(() => suppress = false, 50);
  if (ok && d.idx !== null && d.idx !== undefined) d.kind === 'entry' ? move(d.ids, d.idx) : add(d.ids, { at: d.idx, name: d.kind === 'album' ? ALB[d.id].title : null }); }
document.addEventListener('pointerup', () => { clearTimeout(holding); if (drag) endDrag(true); press = null; }); document.addEventListener('pointercancel', () => { clearTimeout(holding); endDrag(false); });
$('#phonebar button').innerHTML = icon('plus') + 'Add songs';
document.addEventListener('dragstart', e => e.preventDefault());

$('#pane').addEventListener('cancel', e => { e.preventDefault(); depth > 1 ? A.closealbum() : A.sheetdone(); });
drawHeader(); drawPane(true); draw();
