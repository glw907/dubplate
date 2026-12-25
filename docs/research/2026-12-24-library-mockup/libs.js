// Several libraries: which one is open, what each holds, and the way music gets from one person's library into another.
const REQ = [
  { id: 1, on: 'December 21', at: 21.2, a: '6a8b0c3b', from: 'Rob', to: 'family', state: 'wait', note: 'June asked for this one at dinner.' },
  { id: 2, on: 'December 22', at: 22, a: 'f31aad46', from: 'Mara', to: 'family', state: 'wait' },
  { id: 3, on: 'December 22', at: 22.1, a: 'ae000006', from: 'Tomas', to: 'family', state: 'wait', note: 'Recorded on the porch in October.' },
  { id: 4, on: 'December 20', at: 20, a: '79b63ed2', from: 'Geoff', to: 'cabin', state: 'wait', note: '' },
  { id: 5, on: 'December 12', at: 12, a: 'aa000001', from: 'Geoff', to: 'cabin', state: 'in' },
  { id: 6, on: 'December 10', at: 10, a: '0ee600f9', from: 'Geoff', to: 'cabin', state: 'no', why: 'Too loud for the cabin.' },
];
const seen = a => a.libs.length > 0, inLib = a => S.f.in === 'any' ? seen(a) : a.libs.includes(S.f.in || HOME);
const curLib = () => libOf(S.f.in || HOME) || libOf(HOME), libTitle = () => S.f.in === 'any' ? 'All libraries' : curLib().t, libQ = () => S.f.in ? '?in=' + S.f.in : '';
const libList = l => l.length < 3 ? l.join(' and ') : l.slice(0, -1).join(', ') + ' and ' + l.at(-1);
const ownerOf = l => l.owner === ME && (l.k !== HOME || NAV_ADMIN), toDecide = () => REQ.filter(r => r.state === 'wait' && r.from !== ME && ownerOf(libOf(r.to)));
// The place the top bar marks. An album that isn't in the open library opens the first library that holds it.
function navKey() {
  const [p, id] = route(), a = p === 'album' && ALB[id];
  if (a && (S.f.in === 'any' || !inLib(a)) && a.libs.length) { const k = libFor(a); S.f.in = k === HOME ? '' : k; }
  return { genres: 'genres', waiting: 'waiting', ...(typeof APP_KEYS === 'undefined' ? {} : APP_KEYS) }[p] ?? 'lib:' + (S.f.in || HOME);
}
const canAdd = l => l.add === 'open' || l.add === 'ask' || ownerOf(l);
const addMusic = c => `<a class="btn btn-primary gap-2 ${c}" href="#add?to=${curLib().k}">${icon('plus')}Add music</a>`;
// When this library has no match and another one does, say so.
const elsewhere = hit => { if (S.f.in === 'any') return ''; const was = S.f.in; S.f.in = 'any'; const n = LIB.filter(hit).length, q = qf(); S.f.in = was; return n ? `<p><a class="link" href="#library/all${esc(q)}">Show ${n === 1 ? 'the match' : `all ${n} matches`} in other libraries</a></p>` : ''; };
const addTop = () => S.f.in === 'any' || !canAdd(curLib()) ? '' : addMusic('mast-add');
const libLine = () => { if (S.f.in === 'any') return ''; const l = curLib(), n = toDecide().filter(r => r.to === l.k).length;
  const acts = `${n ? `<a href="#waiting" class="btn btn-ghost px-3">${n} to approve</a>` : ''}<a href="#connect?lib=${l.k}" class="btn btn-ghost px-3">Connect a music app</a>${ownerOf(l) || NAV_ADMIN ? B('libset', 'Library settings', { c: 'btn-ghost px-3' }) : ''}`;
  return `<div class="lib-line">${l.about ? `<p>${esc(l.about)}</p>` : ''}<div class="lib-acts">${acts}</div></div>`; };
const whereLine = a => { const w = REQ.filter(r => r.a === a.id && !r.ids && r.state === 'wait'), mine = w.filter(r => r.from === ME), theirs = w.find(r => toDecide().includes(r)), at = libFor(a), also = LIBS.map(l => l.k).filter(k => k !== at && a.libs.includes(k));
  return `<p class="where mt-1 text-sm text-muted">${theirs ? `${theirs.from} sent this for ${libOf(theirs.to).t}. <a href="#waiting" class="link">Approve or decline it</a>` : a.libs.length ? `In <a href="${libHref(at)}" class="link">${libOf(at).t}</a>${also.length ? `. Also in ${libList(also.map(k => `<a href="#album/${a.id}?in=${k}" class="link">${libOf(k).t}</a>`))}` : ''}${mine.map(r => `. Waiting for ${libOf(r.to).owner} to approve it for ${libOf(r.to).t}`).join('')}` : mine.length ? `Not in a library yet. ${mine.map(r => `Waiting for ${libOf(r.to).owner} to approve it for ${libOf(r.to).t}`).join('. ')}` : 'Not in a library'}</p>`; };

// What the dialog was asked to add: a whole record, or songs from one or more.
const songsOf = v => v === 'sel' ? SONGS.filter(s => S.sel.has(s.id)).map(s => s.id) : v.startsWith('album-') ? ALB[v.slice(6)].songs.map(s => s.id) : /^disc-/.test(v) ? (([, i, d]) => ALB[i].songs.filter(s => s.disc === +d).map(s => s.id))(v.match(/^disc-(.+)-(\d+)$/)) : [v];
function offer() {
  const ids = S.adding, songs = ids.map(i => SONGS.find(s => s.id === i)), a = songs[0].a, whole = songs.every(s => s.a === a) && songs.length === a.songs.length;
  return { a, whole, songs, what: whole ? a.title : songs.length === 1 ? songs[0].title : `${songs.length} songs` };
}
const libState = (o, l) => o.songs.every(s => s.a.libs.includes(l.k)) ? ['Already there', 1] : REQ.some(r => r.state === 'wait' && r.from === ME && r.to === l.k && o.songs.every(s => r.ids ? r.ids.includes(s.id) : r.a === s.a.id)) ? [`Waiting for ${l.owner}`, 1]
  : ownerOf(l) || l.add === 'open' ? ['Added right away', 0] : l.add === 'shut' ? [`Only ${l.owner} can add music`, 1] : [`${l.owner} approves it first`, 0];
function dialog(id, title, body, buttons) {
  const from = document.activeElement, asked = askerKey(from); document.getElementById(id)?.remove();
  document.body.insertAdjacentHTML('beforeend', `<dialog id="${id}" class="modal" aria-labelledby="${id}-t"><form class="modal-box" data-form="${id}" novalidate><h2 class="text-xl font-bold" id="${id}-t">${title}</h2>${body}<div class="modal-action">${buttons}</div></form></dialog>`);
  const d = document.getElementById(id); d.addEventListener('close', () => { if (d.contains($('#notice'))) document.body.append($('#notice'), $('#live')); d.remove(); if (from?.isConnected) from.focus({ preventScroll: true }); else land(asked || ['']); });
  d.addEventListener('click', e => { if (e.target === d || e.target.closest('[data-shut]')) d.close(); });
  d.showModal(); return d;
}
const shut = `<button type="button" class="btn btn-ghost px-3" data-shut>Cancel</button>`;
function askLib() {
  const o = offer(), rows = LIBS.map(l => [l, ...libState(o, l)]).sort((a, b) => a[2] - b[2]), first = rows.find(r => !r[2]);
  const d = dialog('tolib', `Add ${o.songs.length > 1 && !o.whole ? o.what : `“${esc(o.what)}”`} to a library`, `<div class="mt-4">${group('Library', 'to', rows.map(([l, t, off]) => [l.k, l.t, t, off]), first?.[0].k, true)}</div>
    <label class="mt-4 flex min-h-11 items-center gap-3" data-if="keep"><input type="checkbox" class="checkbox checkbox-primary" name="keep" checked><span data-keep></span></label><p class="mt-4 text-sm text-muted" data-if="stays">The original stays where it is.</p>
    <label class="mt-3 block" data-if="ask"><span class="mb-1 block font-semibold"><span data-to></span> <span class="font-normal text-muted">(optional)</span></span><input class="input w-full" name="note" maxlength="140" autocomplete="off"></label>`, `${shut}<button class="btn btn-primary" data-go ${first ? '' : 'disabled'}>Add</button>`);
  const sync = () => { const k = d.querySelector('[name=to]:checked')?.value, l = k && libOf(k), ask = !!l && !ownerOf(l) && l.add !== 'open';
    d.querySelector('[data-if=ask]').hidden = !ask; d.querySelector('[data-if=keep]').hidden = !(l && o.whole && o.a.libs.includes('mine') && k !== 'mine'); const box = !!l && !d.querySelector('[data-if=keep]').hidden; d.querySelector('[data-if=stays]').hidden = !l || box; d.querySelector('[data-keep]').textContent = `Keep a copy in Your music${ask ? ` after ${l.owner} approves it` : ''}`; d.querySelector('[data-to]').textContent = `Message to ${l ? l.owner : ''}`; d.querySelector('[data-go]').textContent = ask ? `Send to ${l.owner}` : 'Add'; };
  d.addEventListener('change', sync); sync(); d.querySelector('[name=to]:checked')?.focus(); d.offer = o;
}
// Songs on their own become records of their own in the library they go to.
function putSongs(songs, k, by = ME) { for (const s of songs) { const id = 'af' + String(LIB.length).padStart(6, '0'), n = { ...ALB.ab000003, id, title: s.title, artist: s.artist, sort: s.artist, year: s.a.year, art: s.a.art, genres: [...s.a.genres], by, src: '', days: 0, n: LIB.length + 1, from: albumOf(s), key: fold(s.title + ' ' + s.artist + ' ' + albumOf(s)), len: s.len, libs: [k] }; canStar(n); n.songs = [canStar({ ...s, id: id + '-0', a: n, no: 1, n: 1, disc: 1 })]; LIB.unshift(n); ALB[id] = n; SONGS.push(n.songs[0]); } }
function putIn(o, k, keep) { if (o.whole) { o.a.libs.push(k); if (!keep) o.a.libs = o.a.libs.filter(x => x !== 'mine'); } else putSongs(o.songs.filter(s => !s.a.libs.includes(k)), k); }
const thing = r => { const a = ALB[r.a], s = r.ids?.map(i => SONGS.find(x => x.id === i)); return { a, title: s ? s.length === 1 ? s[0].title : `${s.length} songs from ${a.title}` : a.title, kind: s ? s.length === 1 ? 'Song' : 'Songs' : a.kind, songs: s || a.songs, whole: !s }; };
let waitingPage; // app-more.js
const settle = (id, text, link) => { const list = [...document.querySelectorAll('.rows > li[data-req]')], at = list.findIndex(l => l.dataset.req === String(id)); draw(false); notice(text, true, link); const left = [...document.querySelectorAll('.rows > li[data-req]')]; (left[Math.min(at, left.length - 1)]?.querySelector('button, .link') || $('h1')).focus({ preventScroll: true }); };
// Arranging a library: its kinds in the order this person wants, and the page it opens on. Overview and Everything stay on top.
const placeRow = k => `<li data-place="${k}"><span class="grip" data-handle aria-hidden="true">${icon('dots-six-vertical', 20)}</span>${stamp(k)}<span class="name">${placeTitle(k)}</span><button type="button" class="btn btn-square btn-ghost" data-act="placeby" data-arg="${k}:-1" aria-label="Move ${placeTitle(k)} up">${icon('arrow-up')}</button><button type="button" class="btn btn-square btn-ghost" data-act="placeby" data-arg="${k}:1" aria-label="Move ${placeTitle(k)} down">${icon('arrow-down')}</button></li>`;
const placeEnds = () => $$('[data-place]').forEach((li, i, l) => { const [up, down] = li.querySelectorAll('button'); up.setAttribute('aria-disabled', i === 0); down.setAttribute('aria-disabled', i === l.length - 1); });
function movePlace(k, to) { const l = $$('[data-place]'), li = l.find(x => x.dataset.place === k), from = l.indexOf(li); if (to === from || to === from + 1 || to < 0 || to > l.length) return; li.parentNode.insertBefore(li, l[to] || null); placeEnds(); $('#place-said').textContent = `${placeTitle(k)} is number ${$$('[data-place]').indexOf(li) + 1} of ${l.length}.`; }
const nudgePlace = (k, by) => { const i = $$('[data-place]').findIndex(x => x.dataset.place === k); movePlace(k, by < 0 ? i - 1 : i + 2); };
function arrangeDialog(l) {
  const rows = kindsHere(), now = arrOf('start')[l.k] || 'home';
  dialog('arrange', `Arrange ${esc(l.t)}`, `<p class="mt-2 text-muted">Only you see this order.</p><input type="hidden" name="k" value="${l.k}"><ul role="list" class="arrange-list mt-4">${rows.map(placeRow).join('')}</ul><p id="place-said" class="sr-only" aria-live="polite"></p><div class="field mt-5"><label class="font-semibold" for="arrange-start">Open this library on</label><select class="select mt-2" id="arrange-start" name="start">${['home', 'all', ...KINDS.filter(k => rows.includes(k))].map(k => `<option value="${k}" ${k === now ? 'selected' : ''}>${placeTitle(k, F0())}</option>`).join('')}</select></div>`, `<button type="button" class="btn btn-ghost me-auto -ms-3" data-act="placereset">Default order</button>${shut}<button class="btn btn-primary">Save</button>`);
  placeEnds(); $('#arrange h2').tabIndex = -1; $('#arrange h2').focus();
}
const LIB_ACTS = {
  arrange: () => arrangeDialog(curLib()),
  placeby: (v, b) => { const [k, by] = v.split(':'); if (b.getAttribute('aria-disabled') === 'true') return; nudgePlace(k, +by); b.focus(); },
  placereset: () => { const ul = $('.arrange-list'); KINDS.forEach(k => { const li = ul.querySelector(`[data-place="${k}"]`); if (li) ul.append(li); }); $('#arrange-start').value = 'home'; placeEnds(); $('#place-said').textContent = 'Back to the default order.'; },
  tolib: v => { S.adding = songsOf(v); askLib(); },
  accept: id => { const r = REQ.find(x => x.id === +id), t = thing(r), l = libOf(r.to); r.state = 'in'; if (t.whole) t.a.libs.push(r.to); else putSongs(t.songs, r.to, r.from); settle(id, `Approved. ${t.title} is in ${l.t}, and ${r.from} sees that you approved it.`, [libHref(l.k), l.t]); },
  takeback: id => { const r = REQ.find(x => x.id === +id); REQ.splice(REQ.indexOf(r), 1); settle(id, `You canceled your request to add ${thing(r).title} to ${libOf(r.to).t}.`); },
  decline: id => { const r = REQ.find(x => x.id === +id); dialog('decline', `Decline “${esc(thing(r).title)}”`, `<div class="form mt-3"><p>It won’t be added to ${libOf(r.to).t}.</p>${field('Reason', inp('why', 'maxlength="140"'), `${r.from} will see it.`, '', true)}<input type="hidden" name="id" value="${id}"></div>`, `${shut}${send('Decline')}`).querySelector('[name=why]').focus(); },
  libset: () => libDialog(curLib()),
};
document.addEventListener('submit', e => {
  const k = e.target.dataset.form, d = e.target.closest('dialog'), v = Object.fromEntries(new FormData(e.target)); if (!d) return;
  if (k === 'tolib') { const l = libOf(v.to), o = d.offer; if (!l) return; d.close();
    if (ownerOf(l) || l.add === 'open') { const keep = !o.whole || !o.a.libs.includes('mine') || !!v.keep; putIn(o, l.k, keep); draw(false); notice(`${o.what} ${o.songs.length > 1 && !o.whole ? 'are' : 'is'} in ${l.t}.`, true, [libHref(l.k), l.t]); }
    else { const by = o.whole ? [[o.a, 0]] : [...new Set(o.songs.map(s => s.a))].map(a => [a, o.songs.filter(s => s.a === a).map(s => s.id)]); by.forEach(([a, ids], i) => REQ.unshift({ id: Date.now() + i, on: 'December 23', at: 23, a: a.id, ...(ids ? { ids } : {}), from: ME, to: l.k, state: 'wait', note: v.note, keep: !!v.keep })); draw(false); notice(`Sent ${o.what} to ${l.owner}. You’ll see the answer in Waiting on you.`, true, ['#waiting', 'Waiting on you']); } }
  if (k === 'arrange') { const put = (what, x) => localStorage.setItem('dub2-' + what, JSON.stringify({ ...arrOf(what), [v.k]: x })), shown = $$('[data-place]').map(x => x.dataset.place), rest = arranged().filter(x => !shown.includes(x)); put('order', [...shown, ...rest]); put('start', v.start); d.close(); draw(false); return notice('Order saved.'); }
  if (k === 'decline') { const r = REQ.find(x => x.id === +v.id); d.close(); r.state = 'no'; r.why = v.why; settle(v.id, `You declined ${thing(r).title}. ${r.from} sees that.`); }
  if (k === 'libset') { if ('t' in v && !v.t.trim()) return refuse(e.target, 't', 'Enter a name.'); const about = v.about.trim().replace(/\s+/g, ' '), was = LIBS.find(l => l.k === v.k); d.close(); delete v.k; if (was) { const to = v.owner && v.owner !== was.owner ? v.owner : ''; if (to && !NAV_ADMIN) delete v.owner; Object.assign(was, v, { about }); draw(false); return notice(!to ? 'Library settings saved.' : NAV_ADMIN ? `${to === ME ? 'You own' : to + ' owns'} ${was.t} now.` : `Asked ${to} to take over ${was.t}. You own it until they accept.`, true); } const l = { k: 'new' + LIBS.length, owner: ME, ...v, about }; LIBS.push(l); location.hash = '#library?in=' + l.k; setTimeout(() => notice(`Made ${l.t}. Add music to it, or send music from another library.`)); }
});
