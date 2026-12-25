// The parts every page is made of. Each writes one class set from system.css, so no page sets its own spacing or type.
const D = COPY.deck, GROUP = 'Wright Family', SERVER = 'https://music.wrightfamily.example', MAIL = n => n.toLowerCase() + '@wrightfamily.example';
const sOf = () => route()[2]?.get('s') || '';
const page = (t, lead, body, { acts = '', run = narrow, up = '', top = '' } = {}) => run(`<div class="page">${up ? `<div class="-mb-6">${back(...up)}</div>` : ''}<div class="page-head"><div><div class="mast"><h1 class="display" tabindex="-1">${t}</h1>${acts}</div><div class="title-rule"></div></div>${lead ? `<p class="lead">${lead}</p>` : ''}</div>${top}${body}</div>`);
const sect = (t, body, { more = '', id = '' } = {}) => `<section class="sect" ${id ? `id="${id}"` : ''}>${t ? `<header><h2 class="display text-2xl">${t}</h2>${more ? `<p class="text-sm text-muted">${more}</p>` : ''}</header>` : ''}${body}</section>`;
const para = (t, c = '') => t ? `<p class="${c}">${t}</p>` : '';
const rows = (l, { none = '', small: sm = false, tag = 'ul' } = {}) => l.length ? `<${tag} role="list" class="rows ${sm ? 'rows-small' : ''}">${l.join('')}</${tag}>` : para(none);
// A long explanation beside two buttons would be squeezed into a thin column, so the buttons go under it.
const isLong = (t, acts) => t.replace(/<[^>]*>/g, '').length > 80 && (acts.match(/<(button|a) /g) || []).length > 1;
const row = ({ id = '', pic = '', name, href = '', badge = '', facts = '', say = '', note = '', whose = '', extra = '', acts = '', panel = '', edge = '', tight = false, x = '' }) => `<li class="row ${edge} ${tight ? 'row-tight' : ''} ${isLong(say + extra, acts) ? 'row-stack' : ''}" ${id ? `id="${id}"` : ''} ${x}>${pic ? `<div class="row-pic">${href ? `<a href="${href}" tabindex="-1" aria-hidden="true">${pic}</a>` : pic}</div>` : ''}<div class="row-words"><p class="name">${href ? `<a href="${href}" class="link link-hover">${name}</a>` : name}${badge ? ` ${badge}` : ''}</p>${facts ? `<p class="facts-line">${[facts].flat().filter(Boolean).join(', ')}</p>` : ''}${say ? `<p class="say">${say}</p>` : ''}${note ? `<p class="note">${whose ? whose + ': ' : ''}“${esc(note)}”</p>` : ''}${extra}</div>${acts ? `<div class="row-do">${acts}</div>` : ''}${panel}</li>`;
// A stacked table is no longer laid out as one, so each part says what it is.
const stackable = h => h.replace(/<(table|thead|tbody|tr|td)\b/g, (m, t) => `${m} role="${{ table: 'table', thead: 'rowgroup', tbody: 'rowgroup', tr: 'row', td: 'cell' }[t]}"`).replace(/<th scope="row"/g, '<th role="rowheader" scope="row"').replace(/<th(?= scope="col"|>)/g, '<th role="columnheader"');
const badge = (t, c = 'badge-soft') => `<span class="badge ${c}">${t}</span>`;
const more = (kind, arg, label) => `<button type="button" class="btn btn-square btn-ghost" id="more-${kind}-${arg}" data-act="menu" data-arg="${kind}:${arg}" aria-label="More for ${esc(label)}" aria-expanded="false">${icon('dots-three', 22)}</button>`;
const alertBox = (tone, head, body, acts = '') => `<div class="alert alert-soft alert-${tone} items-start" ${tone === 'error' ? 'role="alert"' : tone === 'warning' ? 'role="status"' : ''}><div class="grid gap-1">${head ? `<p class="font-semibold">${head}</p>` : ''}${body ? `<p>${body}</p>` : ''}${acts ? `<div class="do mt-1">${acts}</div>` : ''}</div></div>`;
let fieldN = 0;
const field = (label, input, hint = '', err = '', opt = false) => { const n = 'f' + ++fieldN; return `<div class="field"><label class="field-label" for="${n}">${label}${opt ? ' <span class="font-normal text-muted">(optional)</span>' : ''}</label>${hint ? `<span class="hint" id="${n}-h">${hint}</span>` : ''}${input.replace(/^<(\w+)/, `<$1 id="${n}" ${err ? 'aria-invalid="true"' : ''} aria-describedby="${[err && n + '-e', hint && n + '-h'].filter(Boolean).join(' ')}"`)}${err ? `<span class="err" id="${n}-e">${err}</span>` : ''}</div>`; };
const inp = (name, x = '', c = '') => `<input class="input ${c}" name="${name}" autocomplete="off" data-1p-ignore ${x}>`;
const area = (name, v = '', x = '') => `<textarea class="textarea" name="${name}" rows="3" ${x}>${esc(v)}</textarea>`;
const pick = (name, l, cur) => `<select class="select" name="${name}">${l.map(([v, t]) => `<option value="${v}" ${v === cur ? 'selected' : ''}>${t}</option>`).join('')}</select>`;
const form = (k, body, go, cancel = '') => `<form data-form="${k}" class="form" novalidate>${body}<div class="do">${go}${cancel}</div></form>`;
const send = t => `<button class="btn btn-primary">${t}</button>`;
const group = (legend, name, l, cur, sr = false) => `<fieldset><legend class="${sr ? 'sr-only' : ''}">${legend}</legend><div class="choice-group">${l.map(([v, t, note, off]) => radio(name, v, t, note, v === cur, off)).join('')}</div></fieldset>`;
const says = l => ownerOf(l) || l.add === 'open' ? 'Added right away' : l.add === 'shut' ? `Only ${l.owner} can add music` : `${l.owner} approves it first`;
const libPick = (legend, cur, note = says, off = () => false) => group(legend, 'lib', LIBS.map(l => [l.k, l.t, note(l), off(l)]), cur);
const go = (href, t, c = 'btn') => `<a class="${c}" href="${href}">${t}</a>`;
const ext = (href, t) => `<a class="link inline-flex items-center gap-1" href="${href}" target="_blank" rel="noopener">${t}${icon('arrow-square-out', 16)}<span class="sr-only"> ${D.OPENS_IN_NEW_TAB}</span></a>`;
const copyRow = (label, v) => `<div class="copy-row"><span class="text-sm text-muted">${label}</span><span class="mono-data copy-value">${esc(v)}</span><button type="button" class="btn" data-act="copy" data-arg="${esc(v)}" aria-label="Copy ${label.toLowerCase()}">Copy</button></div>`;
const copyRows = l => `<div class="copy-rows">${l.map(([a, b]) => copyRow(a, b)).join('')}</div>`;
const freshBox = (what = 'make this change') => alertBox('warning', 'Sign in again first', `To ${what}, you need a recent sign-in. Sign in again in a new tab, then come back and try again.`, `<a class="btn" href="#login" target="_blank" rel="noopener">${D.REAUTH_SIGN_IN}<span class="sr-only"> ${D.OPENS_IN_NEW_TAB}</span></a>${B('said', 'Try again', { arg: 'You’re signed in. Try the change now.' })}`);
// Someone else saved first. The page shows what they saved, and says yours didn't go in.
const staleBox = (who, what, note = 'Check it, then make your change again.') => alertBox('warning', 'Your change wasn’t saved', `${who} changed ${what} while you had this page open. You’re seeing the new version now. ${note}`, B('seen', 'OK', { c: '' }));
// A change that can't be undone. One that can is done at once, and the notice offers Undo.
let sureYes = null;
const sure = (title, body, verb, yes, keep = 'Cancel') => { sureYes = yes; dialog('sure', title, `<p class="mt-2">${body}</p>`, `${shut.replace('>Cancel<', `>${keep}<`)}<button class="btn btn-error btn-outline">${verb}</button>`).querySelector('[data-shut]').focus(); };
