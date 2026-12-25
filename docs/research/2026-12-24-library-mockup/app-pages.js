// Every page around the library: signing in, connecting a music app, members, streaming, settings, covers, and shares.
// Words the app already ships come from copy.js (build-copy.mjs), so a rewording there shows up here. All markup comes from parts.js.

/* The states each page can be in. The strip under the page switches between them, and All pages lists them. */
const STATES = {
  library: [['', 'Every day'], ['new', 'First visit, no music app connected'], ['empty', 'A new library with no music'], ['offline', 'No connection'], ['out', 'Signed out while the page was open'], ['stale', 'Someone else changed its settings first']],
  login: [['', 'Sign in'], ['sent', 'Link sent'], ['requested', 'Link sent, when the server doesn’t say who is a member'], ['unknown', 'Address not recognized, when the setting says to tell them'], ['invalid', 'Not an email address'], ['limited', 'Too many tries'], ['failed', 'Server trouble'], ['offline', 'No connection'], ['out', 'After signing out']],
  confirm: [['', 'Finish signing in'], ['used', 'The link didn’t work'], ['missing', 'The link is cut short'], ['other', 'Someone else is signed in here'], ['offline', 'No connection']],
  connect: [['', 'With connections'], ['made', 'A new password'], ['none', 'No connections yet'], ['cap', 'At the limit'], ['name', 'A name is missing'], ['restored', 'After a restore'], ['fresh', 'Needs a recent sign-in']],
  members: [['', 'Members'], ['taken', 'Username taken'], ['full', 'No room for another member'], ['fresh', 'Needs a recent sign-in'], ['last', 'The last admin'], ['one', 'Only you so far']],
  streaming: [['', 'A normal day'], ['quiet', 'Nothing streamed'], ['env', 'The alert is set in the environment file']],
  settings: [['', 'Settings'], ['bad', 'A value was refused'], ['fresh', 'Needs a recent sign-in'], ['stale', 'Someone else changed it first']],
  setup: [['', 'Set up a source'], ['dots', 'Pasted the hidden dots'], ['shape', 'Not the right kind of value'], ['refused', 'The service said no'], ['connected', 'Already connected'], ['fresh', 'Needs a recent sign-in']],
  shared: [['', 'Shared album'], ['song', 'Shared song'], ['notready', 'One track isn’t ready'], ['busy', 'Too many people listening'], ['paused', 'Paused'], ['expired', 'Expired'], ['offline', 'No connection']],
  shares: [['', 'With links'], ['none', 'No links yet'], ['older', 'After the server’s key was replaced']],
  error: [['', 'Something went wrong'], ['notfound', 'Page not found'], ['member', 'A page only admins can open'], ['offline', 'No connection'], ['out', 'Signed out']],
};

/* ---- Signing in. No bar: there is nowhere else to go yet. */
const door = b => `<div class="content-measure door"><div><img src="mark/mark-medium.svg" alt="" class="size-20">${b}</div></div>`;
const fine = t => `<p class="text-sm text-muted">${t}</p>`;
const loginForm = (err = '', v = '') => form('login', field(D.EMAIL_ADDRESS_LABEL, `<input class="input ${err ? 'input-error' : ''}" name="address" type="email" autocomplete="email" value="${v}">`, '', err), send('Sign in'));
function login() {
  const s = sOf(), O = D.AUTH_OUTCOMES, ask = (err, v, top = '') => door(`${h1(GROUP)}${top}${para(D.LOGIN_SUBLINE)}${loginForm(err, v)}`);
  if (s === 'sent' || s === 'requested') return door(`${h1(D.TITLES.loginSent)}${para(O[s])}${fine('The link works once and expires after 15 minutes. If it doesn’t show up, look in your spam folder.')}<p>${go('#login', D.SENT_ESCAPE_HATCH, 'link')}</p>`);
  return s === 'unknown' ? ask(D.unknownAddressLine({ displayName: NAV_ME, address: MAIL(NAV_ME) }), 'anna@example.com') : s === 'invalid' ? ask(O.invalid_address, 'geoff@') : s === 'limited' ? ask('', '', alertBox('warning', '', O.rate_limited))
    : s === 'failed' ? ask('', '', alertBox('error', '', O.failed)) : s === 'offline' ? ask('', '', alertBox('error', '', D.NETWORK_FAILURE)) : s === 'out' ? ask('', '', alertBox('info', '', O.signed_out)) : ask();
}
function confirmIn() {
  const s = sOf(), again = c => `<p>${go('#login', 'Get a new link', c)}</p>`;
  return s === 'used' ? door(`${h1(D.TITLES.loginLinkRefused)}${para('Each link works once and expires after a short time.')}${again('btn btn-primary')}`)
    : s === 'missing' ? door(`${h1(D.TITLES.loginLinkRefused)}${para(D.LINK_TOKEN_MISSING)}${again('btn btn-primary')}`)
    : door(`${h1(GROUP)}${s === 'offline' ? alertBox('error', '', `${D.NETWORK_FAILURE} Your link still works.`) : s === 'other' ? alertBox('info', '', 'June is signed in on this browser. Signing in signs June out here.') : ''}${para('Sign in as <strong>g***@wrightfamily.example</strong>.')}<p>${go('#library', s === 'offline' ? 'Try again' : D.INTERSTITIAL_CONTROL, 'btn btn-primary')}</p>${fine(`Not you? ${go('#login', 'Use another address', 'link')}`)}`);
}

/* ---- Connect a music app. One connection opens one library, so the library comes first. */
const CONN = [
  { id: 1, who: 'Geoff', name: 'Amperfy on my phone', lib: 'family', made: 212, used: 0, ips: 3, mb: 1240, tracks: 31 },
  { id: 2, who: 'Geoff', name: 'Kitchen tablet', lib: 'family', made: 160, used: 1, ips: 1, mb: 610, tracks: 18 },
  { id: 3, who: 'Geoff', name: 'Old laptop', lib: 'mine', made: 402, used: 131, ips: 0, mb: 0, tracks: 0 },
  { id: 4, who: 'June', name: 'June’s phone', lib: 'family', made: 88, used: 0, ips: 4, mb: 2310, tracks: 64 },
  { id: 5, who: 'Tomas', name: 'DJ booth', lib: 'family', made: 40, used: 0, ips: 1, mb: 41200, tracks: 1184 },
  { id: 6, who: 'Mara', name: 'Living room', lib: 'family', made: 300, used: 6, ips: 1, mb: 0, tracks: 0 },
  { id: 7, who: 'Ana', name: 'Car', lib: 'cabin', made: 12, used: -1, ips: 0, mb: 0, tracks: 0 },
];
let MADE = null, CAP = 10; const CAPS = { Tomas: 3 };
const ago = d => d < 0 ? 'Never used' : d === 0 ? 'Used today' : d === 1 ? 'Used yesterday' : `Last used ${when(d)}`;
const size = mb => mb >= 1000 ? `${(mb / 1000).toFixed(1)}${nb}GB` : `${mb}${nb}MB`;
const mineC = () => sOf() === 'none' ? [] : CONN.filter(c => c.who === NAV_ME);
// Opened from a library, the page is about that library alone: its details, a password for it, and what you have connected to it.
function connect() {
  const s = sOf(), L = libOf(route()[2].get('lib')), all = mineC(), l = all.filter(c => !L || c.lib === L.k), atCap = s === 'cap' || all.length >= CAP;
  const one = c => row({ name: esc(c.name), badge: c.used > 90 ? badge(COPY.playback.NOT_USED_TAG) : '', facts: [L ? '' : libOf(c.lib)?.t, ago(c.used).toLowerCase().replace(/last used (\w)/, (m, x) => 'last used ' + x.toUpperCase())], tight: true, edge: s === 'restored' && c.id === 2 ? 'failed' : '', say: s === 'restored' && c.id === 2 ? 'This connection stopped working when dubplate was restored. Remove it and make a new one.' : '', acts: B('unconnect', 'Remove', { arg: c.id, x: `aria-label="Remove ${esc(c.name)}"` }) });
  const made = (!L || MADE?.lib === L.k) && MADE || (s === 'made' ? { name: 'Amperfy on my iPad', lib: L?.k || HOME, pw: 'tulip-harbor-seven-maple' } : null);
  const top = made ? sect('Finish in your music app', `${para(`Enter these where the app asks for a server. If it asks for the type, choose Subsonic. It will open <strong>${libOf(made.lib).t}</strong>.`)}${copyRows([['Server address', SERVER], ['Username', 'geoff'], ['Password', made.pw]])}<p class="font-semibold">${COPY.playback.SHOWN_ONCE}</p><div class="do">${B('madeok', 'Done', { c: 'btn-primary' })}</div>`, { id: 'made' })
    : atCap ? alertBox('info', '', `You have ${plural(CAP, 'connection')}, the most this server allows. Remove one to make another.`)
    : sect('New connection', `${s === 'fresh' ? freshBox('make a connection') : ''}${form('connect', `${L ? `<input type="hidden" name="lib" value="${L.k}">` : libPick('Library to play from', HOME, () => '')}${field('Name', inp('name', 'maxlength="60"', s === 'name' ? 'input-error' : ''), COPY.playback.NAME_HINT, s === 'name' ? D.API_DETAILS.blank_display_name : '')}`, send('Make a connection'))}`);
  const have = l.length ? sect('Your connections', rows(l.map(one)) + fine('Admins can see how much each connection streams, but not which songs.')) : '';
  const apps = 'To listen, you need a music app that works with Subsonic, such as Amperfy on an iPhone, Symfonium on Android, or Feishin on a computer.', known = made ? '' : sect('Your sign-in details for music apps', copyRows([['Server address', SERVER], ['Username', 'geoff']]) + fine('Each connection you make gets its own password.'));
  return L ? page(`Connect a music app to ${esc(L.t)}`, apps, made ? top + have : known + top + have, { up: [libHref(L.k), esc(L.t)] })
    : page('Connect a music app', `${apps} Each connection opens one library.`, `${made || atCap ? top + have : have + top}${known}`);
}

/* ---- Members. */
const MEM = ['Geoff', 'Ana', 'June', 'Mara', 'Rob', 'Tomas'].map((n, i) => ({ n, admin: n === 'Ana' || (n === NAV_ME && NAV_ADMIN), u: n.toLowerCase(), seen: [0, 3, 0, 6, 21, 0][i] }));
const SEATS = 20;
function members() {
  const s = sOf(), l = s === 'one' ? MEM.slice(0, 1) : MEM, t = s === 'taken', you = m => m.n === NAV_ME;
  const one = m => row({ id: 'mem-' + m.n, pic: mark(m.n), name: `${m.n}${you(m) ? ' (you)' : ''}`, badge: m.admin ? badge('Admin') : '', facts: [MAIL(m.n), `username <span class="mono-data">${m.u}</span>`], tight: true, acts: more('member', m.n, m.n) });
  return page('Members', '', `${s === 'fresh' ? freshBox('change who is in the group') : ''}${s === 'last' ? alertBox('error', '', D.API_DETAILS.last_admin) : ''}
    ${sect('In the group', rows(l.map(one), { small: true }), { more: s === 'full' ? `${SEATS} of ${SEATS}` : D.memberCountLine(l.length).replace(/\.$/, '') })}
    ${sect('Add a member', s === 'full' ? alertBox('info', '', `This server is set to hold ${SEATS} members. Remove someone, or ${go('#settings', 'raise the number in Server settings', 'link')}.`)
      : form('addmember', `${field('Name', inp('n', `maxlength="200" required ${t ? 'value="Anders"' : ''}`))}${field('Email address', inp('address', `type="email" required ${t ? 'value="anders@example.com"' : ''}`), 'Where the sign-in link goes.')}${field('Username', inp('u', `maxlength="64" required ${t ? 'value="ana"' : ''}`, t ? 'input-error' : ''), 'What they type into a music app. Letters, numbers, and . _ - + @', t ? D.API_DETAILS.duplicate_username : '')}`, send('Add member')))}`);
}

/* ---- Streaming: who streams how much, and through what. The old Listening volume and Members' app passwords pages in one. */
let NOTICE = 1000;
function streaming() {
  const s = sOf(), l = [...CONN].sort((a, b) => b.tracks - a.tracks || a.used - b.used), quiet = s === 'quiet', td = (h, v, c = '') => `<td data-h="${h}" class="${c}"><span>${v}</span></td>`;
  const lastly = d => d < 0 ? 'Never' : d === 0 ? 'Today' : d === 1 ? 'Yesterday' : when(d);
  const cells = (who, sub, vals, end, hot) => `<tr class="${hot ? 'is-hot' : ''}"><th scope="row"><span class="block font-semibold">${who}</span><span class="block text-sm font-normal text-muted">${sub}</span></th>${vals}<td class="tbl-end">${end}</td></tr>`;
  const line = c => { const hot = !quiet && c.tracks > NOTICE; return cells(c.who, esc(c.name), `${td('Library', c.lib === 'mine' ? c.who === NAV_ME ? 'Your music' : `${c.who}’s music` : libOf(c.lib)?.t || '')}${td('Last used', lastly(c.used))}${td('Internet addresses in 7 days', c.ips, 'num')}${td('Data sent in 24 hours', quiet ? '0' : size(c.mb), 'num')}${td('Tracks in 24 hours', quiet ? 0 : `${hot ? badge('Over your limit', 'badge-warning') + ' ' : ''}${c.tracks.toLocaleString()}`, 'num')}`, B('unconnect', 'Remove', { arg: c.id, x: `aria-label="Remove ${esc(c.name)}, ${c.who}"` }), hot); };
  const cap = Object.entries(CAPS).map(([m, n]) => `${m} can have ${n}.`).join(' ');
  return page('Streaming', `${quiet ? COPY.playback.VOLUME_EMPTY : `${COPY.playback.weekStreamsLine(4812)}.`}`, `
    ${sect('Connections', `${stackable(`<table class="table table-stack"><thead><tr>${['Member', 'Library', 'Last used', 'Internet addresses in 7 days', 'Data sent in 24 hours', 'Tracks in 24 hours'].map((t, i) => `<th scope="col" class="${i > 2 ? 'num' : ''}">${t}</th>`).join('')}<th><span class="sr-only">Remove</span></th></tr></thead><tbody>${l.map(line).join('')}${cells('Shared links', '2 working', `${td('Library', '')}${td('Last used', 'Today')}${td('Internet addresses in 7 days', 5, 'num')}${td('Data sent in 24 hours', quiet ? '0' : size(180), 'num')}${td('Tracks in 24 hours', quiet ? 0 : 9, 'num')}`, go('#shares', 'See them', 'btn btn-ghost px-3'))}</tbody></table>`)}${fine('The totals don’t show which songs anyone played. Music saved to a phone counts when it’s saved, not when it’s played later.')}`)}
    ${sect('Limits', `${s === 'env' ? field('Email the admins when a member streams more tracks in a day than', inp('notice', `value="${NOTICE}" disabled`, 'input-short'), D.environmentValueLine('1000')) : form('notice', field('Email the admins when a member streams more tracks in a day than', inp('v', `type="number" min="1" value="${NOTICE}"`, 'input-short'), 'In a small library, the alert waits until half the library’s tracks have played.'), `<button class="btn set-save" hidden>Save<span class="sr-only"> the email limit</span></button>`)}
    ${form('caps', field('Connections each member can have', inp('v', `type="number" min="1" max="100" value="${CAP}"`, 'input-short'), cap), `<button class="btn set-save" hidden>Save<span class="sr-only"> the number of connections</span></button>`, B('capfor', 'Set a different number for one member'))}`)}`, { run: wide });
}

/* ---- Server settings: every key an admin can change, in groups, in words. The key itself stays in reach for the environment file. */
const SRV_SETS = [
  ['Signing in', [['MEMBER_CAP', 'Members this server holds', '20', 'members', '', 1], ['MAGIC_LINK_EXPIRY', 'Sign-in links expire after', '15', 'minutes'], ['SESSION_LIFETIME', 'Stay signed in for', '90', 'days', 'Each visit starts the count again.'], ['SESSION_ABSOLUTE_CAP', 'Always sign in again after', '180', 'days'], ['UNKNOWN_ADDRESS_ANSWER', 'Tell people when an address isn’t a member’s', false, 'switch', 'When this is off, the sign-in page gives every address the same answer, so nobody can use it to find out who is a member.'], ['REAUTH_WINDOW', 'Ask an admin to sign in again after', '2', 'hours', 'For changes to members and to settings marked Sensitive.', 1], ['LINK_REQUESTS_PER_ADDRESS_PER_HOUR', 'Sign-in links one address can ask for', '5', 'an hour', '', 0, 'restart'], ['LINK_REQUESTS_PER_CLIENT_PER_HOUR', 'Sign-in links one device can ask for', '20', 'an hour', '', 0, 'restart'], ['LINK_MAIL_CEILING_PER_HOUR', 'Sign-in emails the server sends', '60', 'an hour', 'To everyone together.', 0, 'restart']]],
  ['Uploads', [['INTAKE_ACCEPT_INCOMPLETE', 'Accept albums with tracks missing', false, 'switch', 'When this is off, members can add part of an album only as loose songs.'], ['INTAKE_MAX_ALBUM_BYTES', 'Largest album', '4', 'GB'], ['INTAKE_MAX_FILES', 'Most files in one upload', '500', 'files'], ['INTAKE_SESSIONS_PER_MEMBER', 'Uploads a member can have open', '3', 'at once'], ['INTAKE_MIN_SAMPLE_RATE', 'Lowest sample rate', '44100', 'Hz'], ['INTAKE_MIN_BITS_PER_SAMPLE', 'Lowest bit depth', '16', 'bits'], ['INTAKE_GROUP_QUOTA_BYTES', 'Most music waiting to be accepted', '0', 'GB', '0 means no limit.'], ['INTAKE_FREE_SPACE_FLOOR', 'Always keep this much disk space free', '5', 'GB'], ['INTAKE_RESUME_WINDOW', 'Keep a paused upload for', '7', 'days'], ['INTAKE_HOLD', 'Keep an upload that needs an answer for', '7', 'days'], ['INTAKE_STALL_AFTER', 'Tell admins when a check runs longer than', '30', 'minutes'], ['INTAKE_CHECK_WORKERS', 'Uploads checked at once', '1', 'uploads', '', 0, 'restart']]],
  ['Backups', [['BACKUP_SNAPSHOT_KEEP', 'Snapshots to keep', '14', 'snapshots'], ['BACKUP_ARCHIVE_RETENTION', 'Keep removed music for', '90', 'days'], ['BACKUP_GUARD_FRACTION', 'Stop a backup when more than this much of the library is missing', '50', '% of tracks', 'If a disk fails to mount, this keeps the backup from being emptied.'], ['STORE_LOCAL_SNAPSHOT_KEEP', 'Database copies kept before an update', '3', 'copies'], ['JOB_RETENTION', 'Keep finished job records for', '90', 'days']]],
], ENVS = [['SITE_NAME', 'The group’s name', GROUP], ['PUBLIC_URL', 'Server address', SERVER], ['INTAKE_FORMAT_ALLOWLIST', 'Formats members can upload', 'flac'], ['LIBRARY_ROOT', 'Where the music is kept', '/srv/dubplate/library'], ['STATE_DIR', 'Where the server keeps its records', '/var/lib/dubplate'], ['ADMIN_EMAIL', 'The server’s contact address', MAIL(NAV_ME)]];
const CHANGED = { INTAKE_SESSIONS_PER_MEMBER: '5', INTAKE_ACCEPT_INCOMPLETE: true }, setting = k => CHANGED[k] ?? SRV_SETS.flatMap(x => x[1]).find(x => x[0] === k)[2], setName = k => SRV_SETS.flatMap(x => x[1]).find(x => x[0] === k)[1];
const keyLine = k => `<p class="set-key mono-data">DUBPLATE_${k}</p>`;
function settings() {
  const s = sOf();
  const one = ([k, t, d, unit, note = '', sens = 0, apply = '']) => { const sw = unit === 'switch', v = CHANGED[k] ?? d, ch = k in CHANGED, bad = s === 'bad' && k === 'INTAKE_MAX_FILES', id = 'set-' + k, why = [note, apply === 'restart' ? D.SETTING_APPLY.restart : ''].filter(Boolean).join(' ');
    const ctl = sw ? `<input type="checkbox" class="toggle toggle-primary" id="${id}-v" data-set="${k}" ${v ? 'checked' : ''}>` : `<form data-form="set:${k}" class="set-field" novalidate><input class="input ${bad ? 'input-error' : ''}" id="${id}-v" name="v" inputmode="decimal" value="${bad ? '-20' : v}" autocomplete="off" ${bad ? `aria-invalid="true" aria-describedby="${id}-e"` : ''}><span class="set-unit">${unit}</span><button class="btn set-save" ${bad ? '' : 'hidden'}>Save</button></form>`;
    return row({ id, name: `<label for="${id}-v">${t}</label>`, badge: sens ? badge('Sensitive') : '', extra: `${why ? fine(why) : ''}${bad ? `<p class="err" id="${id}-e">Enter a number, 1 or more.</p>` : ''}${ch ? `<p class="text-sm">Changed. The default is ${sw ? (d ? 'on' : 'off') : `${d} ${unit}`}. <button type="button" class="link" data-act="unset" data-arg="${k}">Reset to default</button></p>` : ''}${keyLine(k)}`, tight: sw, acts: ctl }); };
  return page('Server settings', '', `${s === 'fresh' ? freshBox('change a setting marked Sensitive') : s === 'stale' ? staleBox('Ana', 'a setting') : ''}
    ${SRV_SETS.map(([t, l]) => sect(t, rows(l.map(one)))).join('')}
    ${sect('Record stores', `${para('Every album links to these stores. A link opens the store’s website, not the album.')}${rows(shops().map(x => row({ id: x.id, name: esc(x.n), facts: [esc(x.d), esc(new URL(x.url).host)].filter(Boolean), acts: `${B('editshop', 'Edit', { arg: x.id, x: `aria-label="Edit ${esc(x.n)}"` })}${B('dropshop', 'Remove', { arg: x.id, x: `aria-label="Remove ${esc(x.n)}"` })}` })), { none: 'No record stores.' })}<div class="do">${B('editshop', 'Add a record store', { ic: 'plus', c: '', x: 'id="addshop"' })}</div>`)}
    ${sect('Email', `${para('Sign-in links and notices go out by email. Send yourself one to check that it arrives.')}<div class="do">${B('testmail', 'Send a test email', { c: '' })}</div>`)}
    ${sect('On other pages', rows([['#streaming', 'Streaming alerts and connection limits', 'Streaming'], ['#covers', 'Where covers and photos come from', 'Covers and photos'], ['#genres', 'The genre list', 'Genres']].map(([h, t, p]) => row({ name: t, tight: true, acts: go(h, p, 'link inline-flex min-h-11 items-center') }))))}
    ${sect('Set on the server', `${para('The server’s environment file sets these. Whoever runs the server changes them there, then restarts it.')}${rows(ENVS.map(([k, t, v]) => row({ name: t, extra: `<p class="mono-data">${v}</p>${keyLine(k)}` })))}`)}`);
}

/* ---- Covers and photos, and the page that sets up a source. */
const V = COPY.covers, ORDER = { cover: [['files', 1], ['cover_art_archive', 1], ['discogs', 0], ['deezer', 0], ['spotify', 0]], photo: [['wikimedia_commons', 1], ['discogs', 0], ['deezer', 0], ['spotify', 0]] }, ACCOUNT = { discogs: false, spotify: false };
function covers() {
  const order = k => sect(V.ORDER_HEADINGS[k], `${rows(ORDER[k].map(([s, on], i, l) => { const need = s in ACCOUNT && !ACCOUNT[s], n = V.SOURCE_NAMES[s], mv = (d, w, off) => `<button type="button" class="btn btn-square btn-ghost" data-act="srcmove" data-arg="${k}:${i}:${d}" aria-label="Move ${n} ${w}, ${low(V.ORDER_HEADINGS[k], 1)}" ${off ? 'disabled' : ''}>${icon(d < 0 ? 'arrow-up' : 'arrow-down')}</button>`;
    return row({ name: n, tight: true, x: `data-src="${k}:${s}"`, say: need ? `${V.NOT_SET_UP}. ${go('#setup/' + s, `Set it up<span class="sr-only">, ${n}</span>`, 'link')}` : '', acts: `${mv(-1, 'up', !i)}${mv(1, 'down', i === l.length - 1)}<input type="checkbox" class="toggle toggle-primary" data-srcon="${k}:${i}" aria-label="Use ${n}, ${low(V.ORDER_HEADINGS[k], 1)}" ${on && !need ? 'checked' : ''} ${need ? 'disabled' : ''}>` }); }), { tag: 'ol' })}${k === 'photo' ? fine(V.PHOTO_FALLBACK) : ''}`);
  return page('Covers and photos', V.COVERS_INTRO, `${sOf() === 'updating' ? sect('Updating files', `${para('Your music apps show the new covers when this finishes.')}<div><p>${Q.fix_updating(7, 66)}</p><progress class="progress progress-primary mt-2" value="7" max="66" aria-label="Files updated"></progress></div>`) : sect('New covers to put in the files', `${para('These albums have a new cover here, but their files still hold the old one. Some music apps show the cover in the file.')}${rows(['65e38d7e', '16fb224d', 'f1483df7'].map(k => ALB[k]).filter(Boolean).map(a => row({ pic: small(a, 'size-12'), name: esc(a.title), href: '#album/' + a.id, facts: [esc(a.artist), plural(a.songs.length, 'file')], tight: true })), { small: true })}<div class="do">${go('#covers?s=updating', 'Update the files', 'btn btn-primary')}</div>`)}${order('cover')}${order('photo')}
    ${sect(V.TERMS_HEADING, `${para(V.TERMS_INTRO)}${rows(Object.keys(V.SOURCE_NAMES).map(s => row({ name: V.SOURCE_NAMES[s], badge: s in ACCOUNT ? badge(ACCOUNT[s] ? V.CONNECTED : V.NOT_SET_UP) : '', say: V.SOURCE_TERMS[s], extra: s === 'files' ? '' : `<p class="flex flex-wrap gap-x-5 [&>a]:min-h-11">${ext(TERMS[s], `${V.READ_TERMS}<span class="sr-only">, ${V.SOURCE_NAMES[s]}</span>`)}${s in ACCOUNT ? go('#setup/' + s, `${ACCOUNT[s] ? 'Change' : 'Set up'} ${V.SOURCE_NAMES[s]}`, 'link inline-flex items-center') : ''}</p>` })))}`)}`);
}
const TERMS = { cover_art_archive: 'https://musicbrainz.org/doc/Cover_Art_Archive', wikimedia_commons: 'https://commons.wikimedia.org/wiki/Commons:Reusing_content_outside_Wikimedia', discogs: 'https://support.discogs.com/hc/en-us/articles/360009334593', deezer: 'https://developers.deezer.com/termsofuse', spotify: 'https://developer.spotify.com/terms' };
const rich = (t, href) => t.replace(/\[(.+?)\]/, `<a class="link" href="${href}" target="_blank" rel="noopener">$1<span class="sr-only"> ${D.OPENS_IN_NEW_TAB}</span></a>`).replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>').replace(/_([^_]+)_/g, '<em>$1</em>');
function setup(a) {
  const k = a || 'discogs', U = COPY.setup, s = sOf(); if (!(k in ACCOUNT)) return missing('source', '#covers', 'Go to Covers and photos');
  const T = U.SETUP_STEPS, w = t => `<div class="mt-2">${alertBox('warning', '', t)}</div>`, st = (t, x = '') => `<li><p>${rich(t, k === 'spotify' ? 'https://developer.spotify.com/dashboard' : 'https://www.discogs.com/settings/developers')}</p>${x}</li>`, on = ACCOUNT[k] || s === 'connected';
  const steps = k === 'spotify' ? [st(T.su_sp_1), st(T.su_sp_2), st(T.su_sp_3), st(T.su_sp_4, `<div class="mt-2">${copyRows([['Redirect address', SERVER + '/set-up/spotify']])}<p class="mt-2 text-sm">${T.su_sp_4_note}</p></div>`), st(T.su_sp_5), st(T.su_sp_6, `<p class="mt-2 text-sm">${rich(T.su_sp_6_note)}</p>`), st(T.su_sp_7, w(T.su_sp_7_warn))] : [st(T.su_dc_1), st(T.su_dc_2, w(T.su_dc_2_warn)), st(T.su_dc_3)];
  const f = (n, v = '', err = '') => field(U.FIELD_LABELS[n], inp(n, `value="${v}"`, `mono-data ${err ? 'input-error' : ''}`), U.FIELD_HINTS[n], err);
  const shape = s === 'shape' ? `That doesn’t look like a ${V.SOURCE_NAMES[k]} ${k === 'spotify' ? 'client secret' : 'token'}. Copy all of it, with no spaces.` : s === 'dots' ? (k === 'spotify' ? U.DOTS_ERROR : U.DOTS_DISCOGS) : '';
  return page(U.SETUP_TITLES[k], U.SETUP_PURPOSES[k], `${s === 'fresh' ? freshBox(`connect ${V.SOURCE_NAMES[k]}`) : ''}
    ${on ? sect('', `<p>${badge(V.CONNECTED, 'badge-success')} ${V.CONNECTED_LINES[k].split('. ')[1]}</p><div class="do">${B('untoken', k === 'spotify' ? 'Disconnect Spotify' : U.REMOVE_TOKEN, { arg: k, c: '' })}</div>`) : ''}
    ${sect(U.STEPS_HEADINGS[k], `<ol class="steps-list">${steps.join('')}</ol>`)}
    ${sect(U.CONNECT_HEADING, `${s === 'refused' ? alertBox('error', U.REFUSED_HEADS[k], U.REFUSED_BODIES[k]) : ''}${form('source', `<input type="hidden" name="k" value="${k}">${k === 'spotify' ? f('client_id', s ? '4f1c0e8ab29d4d6f9a77' : '') + f('client_secret', shape ? '••••••••••••••••' : '', shape) : f('token', s === 'refused' || shape ? 'kQzbTwAaLm' : '', shape)}`, send(U.SAVE_AND_CHECK), go('#covers', U.SETUP_CANCEL, 'btn btn-ghost'))}`)}
    ${sect('Terms', `${para(V.SOURCE_TERMS[k])}<p>${ext(TERMS[k], V.READ_TERMS)}</p>`)}`, { up: ['#covers', V.COVERS_TITLE || 'Covers and photos'] });
}

/* ---- What someone sees who opens a shared link. They may not be a member, so there is no bar. */
const SHARES = [{ id: 'p1', a: 'c6ef8cb5', by: NAV_ME, ends: 'December 31', plays: 9 }, { id: 'p2', a: 'ab000003', get song() { return ALB['ab000003'].songs[0].id; }, by: 'June', ends: 'January 10', plays: 2 }, { id: 'p3', a: '84899cad', by: NAV_ME, ends: 'January 4', plays: 212, paused: 1 }];
// One player for the whole release. The next song starts when one ends, past any that isn't ready, and the last one stops.
// The mockup has no music to send, so each song is silence of its real length.
let CUE = null; const silence = sec => { const n = sec * 8000, b = new Uint8Array(44 + n).fill(128), v = new DataView(b.buffer), w = (o, t) => [...t].forEach((c, i) => b[o + i] = c.charCodeAt(0)); w(0, 'RIFF'); v.setUint32(4, 36 + n, true); w(8, 'WAVEfmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true); v.setUint32(24, 8000, true); v.setUint32(28, 8000, true); v.setUint16(32, 1, true); v.setUint16(34, 8, true); w(36, 'data'); v.setUint32(40, n, true); let t = ''; for (let i = 0; i < b.length; i += 30000) t += String.fromCharCode(...b.subarray(i, i + 30000)); return 'data:audio/wav;base64,' + btoa(t); };
const load = t => { CUE = { t, url: silence(t.len) }; };
const playKey = (t, on, going) => `<button type="button" class="btn btn-square ${on ? 'btn-primary' : 'btn-ghost'}" data-act="play" data-arg="${t.id}" ${on ? 'aria-current="true"' : ''} aria-label="${going ? 'Pause' : 'Play'} ${esc(t.title)}">${icon(going ? 'pause-fill' : 'play-fill', 20)}</button>`;
const player = t => { load(t); return `<section class="player" aria-label="Player"><div class="content-measure"><p class="truncate font-semibold">${esc(t.title)}</p><audio controls src="${CUE.url}" aria-label="${esc(t.title)}"></audio></div></section>`; };
// The keys follow the player, so its own controls and a song's key never disagree.
const keys = () => $$('[data-act="play"]').forEach(b => { const t = SONGS.find(s => s.id === b.dataset.arg), on = t === CUE.t, had = b === document.activeElement; b.outerHTML = playKey(t, on, on && !$('.player audio').paused); if (had) $(`[data-act="play"][data-arg="${t.id}"]`).focus({ preventScroll: true }); });
const cue = t => { load(t); const a = $('.player audio'); $('.player p').textContent = t.title; a.setAttribute('aria-label', t.title); a.src = CUE.url; a.play().catch(() => {}); keys(); };
for (const k of ['play', 'pause', 'ended']) document.addEventListener(k, e => { if (!e.target.closest?.('.player')) return; const l = $$('[data-act="play"]'), next = k === 'ended' && l[l.findIndex(b => b.dataset.arg === CUE.t.id) + 1]; if (next) cue(SONGS.find(s => s.id === next.dataset.arg)); else keys(); }, true);
function shared(id) {
  const s = sOf(), x = SHARES.find(q => q.id === id) || SHARES[s === 'song' ? 1 : 0], a = ALB[x.a], frame = b => `<div class="content-measure py-8"><div class="@container">${b}<p class="mt-10 flex items-center gap-2 text-sm text-muted"><img src="mark/mark-medium.svg" alt="" class="size-6">Shared from ${GROUP} with dubplate</p></div></div>`;
  const dead = (t, b, x = '') => frame(`<div class="page"><div class="page-head">${h1(t)}${para(b, 'lead')}${x}</div></div>`), P = COPY.playback, bare = t => t.replace(/\.$/, '');
  CUE = null;
  if (s === 'expired') return dead(bare(P.SHARE_EXPIRED), 'Ask the person who sent it for a new one.');
  if (s === 'paused' || x.paused) return dead(bare(P.SHARE_PAUSED), 'Ask the person who sent it to turn it back on.');
  if (s === 'offline') return dead('Can’t load this link', D.NETWORK_FAILURE, `<div class="do">${B('stub', 'Try again', { arg: 'Still can’t reach dubplate.', c: 'btn-primary' })}</div>`);
  const one = s === 'song' || !!x.song, songs = one ? [a.songs.find(t => t.id === x.song) || a.songs[0]] : a.songs, late = t => s === 'notready' && t === songs[1], first = songs.find(t => !late(t));
  return frame(`<div class="page"><div class="share-head"><div class="w-56">${object(a)}</div><div class="page-head"><h1 class="display page-title text-4xl" tabindex="-1">${esc(one ? songs[0].title : a.title)}</h1><p class="text-xl">${esc(a.artist)}</p>${fine(`Shared by ${x.by}. The link works until ${x.ends}.`)}</div></div>
    ${s === 'busy' ? alertBox('warning', '', 'Too many people are listening right now. Try again shortly.') : ''}
    ${(!one && a.discs ? [...new Set(songs.map(t => t.disc))].map(d => [`Disc ${d}`, songs.filter(t => t.disc === d)]) : [[one ? 'Listen' : 'Tracklist', songs]]).map(([head, l]) => sect(head, rows(l.map((t, i) => row({ tight: !one, pic: `<span class="mono-data">${t.no ?? i + 1}</span>`, name: esc(t.title), facts: late(t) ? '' : [dur(t.len)], say: late(t) ? P.TRACK_NOT_READY : '', acts: late(t) ? '' : one ? `<audio controls preload="none" aria-label="${esc(t.title)}"></audio>` : playKey(t, t === first) })), { tag: 'ol', small: true }))).join('')}
    ${a.made ? '' : sect('Buy the music', `<div class="do">${out(siteOf(a.artist), 'Artist’s website', 'globe')}${['Bandcamp', 'Qobuz', 'Discogs'].map(n => out(storeAt(a, n), `Search ${n}`, n.toLowerCase())).join('')}${shops().map(x => out(esc(x.url), esc(x.n), 'storefront')).join('')}</div>`)}</div>`) + (one ? '' : player(first));
}
/* The links a member has out. Nothing in the app lists them today. */
const shareName = x => (x.song && ALB[x.a].songs.find(s => s.id === x.song)?.title) || ALB[x.a].title;
const shares = () => { const l = sOf() === 'none' ? [] : SHARES.filter(x => NAV_ADMIN || x.by === NAV_ME); return page('Shared links', 'Anyone with a link can play its music without signing in.', (sOf() === 'older' ? alertBox('info', 'Links made before December 20 aren’t listed', 'The server got a new security key that day. Those links still work until they expire.') : '') + rows(l.map(x => { const own = x.by === NAV_ME; return row({ id: 'share-' + x.id, pic: object(ALB[x.a]), href: '#album/' + x.a, name: esc(shareName(x)), edge: x.paused ? 'needs' : '', facts: [esc(ALB[x.a].artist), ...(x.song ? ['one song'] : []), `shared by ${own ? 'you' : x.by}`, x.paused ? 'paused' : `works until ${x.ends}`, `played ${plural(x.plays, 'time')}`], say: x.paused ? `dubplate paused this link because it was played far more than usual. ${own ? 'You can turn it back on once.' : `Only ${x.by} can turn it back on.`}` : '', acts: `${x.paused ? (own ? B('unpause', 'Turn it back on', { arg: x.id, c: '' }) : '') : B('copy', `Copy link<span class="sr-only">, ${esc(shareName(x))}</span>`, { arg: SERVER + '/listen#s=' + x.id, c: '' })}${more('share', x.id, shareName(x))}` }); }), { none: 'You haven’t shared anything. To share an album, open it, select the three dots, then select Share outside the group. To share one song, select it on its album first.' })); };

/* ---- When something is wrong. */
const error = () => { const s = sOf(), lib = (c = 'btn') => go('#library', 'Go to the library', c), P = 'btn btn-primary', at = (t, b, acts) => page(t, b, `<div class="do">${acts}</div>`);
  return s === 'notfound' ? at(D.TITLES.notFound, D.NOT_FOUND_BODY, `${lib(P)}`) : s === 'member' ? at('Only admins can open this page', 'If you need something changed here, ask an admin.', lib(P))
    : s === 'offline' ? at('Can’t reach dubplate', 'Check your internet connection, then try again. Music saved in your music app still plays.', B('stub', 'Try again', { arg: 'Still can’t reach dubplate.', c: 'btn-primary' })) : s === 'out' ? at('You’re signed out', 'Sign in to go back to the page you were on.', go('#login', 'Sign in', P))
    : at(D.TITLES.error, D.GENERIC_FAILURE, `${B('stub', 'Try again', { arg: 'Still not working. Give it a few minutes.', c: 'btn-primary' })}${lib()}`); };
