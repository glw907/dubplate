# Evidence for the shared look

This file backs `docs/specs/2026-12-25-shared-look.md`. It was measured on 2026-12-25 at master `8f1aeed2`, and the
CI facts at `622c8794`, the merge of pull request #182. Every probe ran in a scratch copy, never in the checkout.
A task session copies what it needs from here and doesn't edit this file.

## The rendered suite, and where the 300 comes from

`renderedConsumptionAttemptsPerClient = 300` is in `cmd/dubplate-server/rendered_test.go:64`. The test hands it to its
own fixture server as `DUBPLATE_LINK_CONSUMPTION_ATTEMPTS_PER_CLIENT_PER_HOUR` (`:452`). The limiter that enforces it
is `internal/auth/limit.go:32,53`, and it counts sign-ins from one address in an hour. It is a setting of a server
that lives for one test, so a second test with its own server has its own 300.

CI run 51879825735, the first with two jobs:

| Reading | Value |
| --- | --- |
| `suite-gate` | 25 min 4 s of 75 |
| `suite-race` | 28 min 53 s of 75 |
| `make web-rendered` | 1,054 s |
| `TestRendered` | 1,031.59 s of the script's 1,140 s (`renderedScriptTimeout = 19m`) |
| Sign-ins | 283 of 300 |
| Link requests | 7 |

A probe test printed the manifest and its spending:

| Part | Rows | Sign-ins | Link requests |
| --- | --- | --- | --- |
| Capture matrix: 72 states, 5 widths, 2 schemes | 720 | 112 | 4 |
| Every other row | 362 | 171 | 3 |
| Total | 1,082 | 283 | 7 |

In the last local full run the first image was written at 22:58:49, and the captures ran from 23:02:06 to 23:10:13.
They took at most 71 percent of the 11 min 24 s seen. That share of CI's 1,031 s is about 730 s for the
captures and 300 s for the rest. `component/input-height` is measured while the captures run, so it moves with them.

`web/scripts/rendered/test-events.ts` holds `const TEST_NAME = 'TestRendered'` and fails without that test's own pass
event. `init()` functions in the admin playback, app password, and share test files append capture states.

### Launch check 3 doesn't guard this limit

`launching.md` check 3 refuses a chain whose newest jobs used over 80 percent of `timeout-minutes`. After #182 the gate
job uses 33 percent of its 75 minutes, so the check passes. The suite's own 19-minute limit sits inside that job,
at 90 percent, and nothing reads it.

## daisyUI 5.8.3 and Tailwind 4.3.5, from their source

Read in `web/node_modules/daisyui/components/` and `web/node_modules/tailwindcss/theme.css`.

| Part | What the source says |
| --- | --- |
| Tailwind | `theme.css:435` `--ease-out: cubic-bezier(0, 0, 0.2, 1);` and `:492` `--default-transition-duration: 150ms` |
| `button` | `transition-duration:.2s; transition-timing-function:cubic-bezier(0,0,.2,1)`. Hover, in `(hover:hover)`: `--btn-bg:color-mix(in oklab, var(--btn-color,var(--color-base-200)), #000 7%)`. Press: `#000 5%` and `translate:0 .5px` |
| `menu` | `.2s cubic-bezier(0,0,.2,1)`. Hover is `base-content 10%` under a plain `:hover`, outside `(hover:hover)`. The current item is `[aria-current]:not([aria-current=false],[aria-current=""])`, painted `--menu-active-bg:var(--color-neutral)`. Keyboard focus drops the outline and uses the 10 percent fill |
| `dropdown` | `position-area:var(--anchor-v,block-end) var(--anchor-h,span-inline-end)`. Opens in `.2s cubic-bezier(.4,0,.2,1)` from `scale .95`. `@supports not (position-area:bottom){margin:auto; …&::backdrop{background-color:oklab(0% none none/.3)}}` |
| `tab` | Unchosen ink is `base-content 50%`. `tabs-border` draws a 3px bar `width:calc(100% - var(--tab-p) * 2)`. Focus is `outline-offset:-5px; outline:2px solid` |
| `table` | `tr.row-hover:hover` in `(hover:hover)`, `background-color:var(--color-base-200)` |
| `select` | No hover on the control. An option row of a customizable select tints 10 percent |
| `toggle`, `checkbox`, `file-input` | No hover. Transitions of .1s to .3s |
| `progress` | A determinate bar moves in `.3s`. The indeterminate bar loops in 5s, only under `no-preference` |
| `filter` | Hides the answers not chosen, so it can't draw a group that shows them all |
| `validator` | `:user-valid` sets `--input-color:var(--color-success)`, a green border |

The design's two timing claims hold. The curve is the same in Tailwind and in daisyUI's `button`, `menu`, and
`tab`. It isn't the same in `dropdown`.

### Which rule beats daisyUI

daisyUI puts its rules in sublayers of `utilities`. A rule written straight in `@layer utilities` beats every
sublayer, whatever its specificity. `components.css` ships that way today, and the gate reports one unlayered rule in
the whole app: `unlayered-count: passed, 1 unlayered rule(s)`. W5.8 states the layer order correctly and then draws
the wrong conclusion from it.

MDN, "@layer": "all normal declarations within CSS layers have a lower priority than declarations declared outside of a
layer." The same holds one level down, for a sublayer and the layer around it. For `!important` the order turns
around: "all important declarations within CSS layers take precedence over any important declarations declared outside
of a layer". So the unlayered reduced-motion switch works because daisyUI's transitions aren't `!important`, and an
unlayered place isn't what gives an `!important` rule its strength.

## Menus: probes in three browsers

What the documents say:

- MDN, "Using the Popover API": "you do not need to name the anchor using `anchor-name`. The implicit anchor is adopted
  automatically when you position the popover with `position-area`."
- The same page on the button: "exposes an expanded or collapsed state (equivalent to `aria-expanded`)", and "you should
  only add `aria-haspopup` when building a widget pattern (such as a menu or listbox) whose role expects it."
- ARIA Authoring Practices Guide, "Menu Button Pattern": "opens the menu and places focus on the first menu item."
- The same guide, "Menu and Menubar Pattern": the arrow keys move focus, "optionally wrapping from the last to the
  first".

A page with two `popovertarget` buttons and two `popover` panels ran in Chromium 161.0.8219.4, Firefox 162.0.1, and
WebKit 27.2, from `mcr.microsoft.com/playwright:v1.66.1-noble`. All three gave the same answers.

| Question | Answer |
| --- | --- |
| Does the panel open under its button with no `anchor-name` written? | Yes, end-aligned |
| Does `getAttribute('aria-expanded')` show the state? | No, it is `null` throughout |
| Is the state there for a screen reader? | Yes in Chromium: `Accessibility.getFullAXTree` reads `expanded` false, then true. The other two engines have no such reading, so their rows use `:popover-open` |
| Can a `toggle` listener move focus into the panel? | Yes |
| Does Escape close it and return focus to the button? | Yes |
| Does opening one close the other? | Yes |
| Does tabbing out close it? | Only with a `focusout` handler |
| Does daisyUI paint `[aria-current]` with no other class? | Yes |

MDN's browser-compat-data, fetched 2026-12-25:

| Feature | Chrome and Edge | Firefox | Safari |
| --- | --- | --- | --- |
| `position-area` | 129 | 147 | 26 |
| `popover` | 114 | 125 | 17; on iOS a tap outside doesn't close it until 18.3 (WebKit bug 267688) |

## Firefox and WebKit: probes

**Secure cookies over plain http.** The fixture server is `http://127.0.0.1`. The session and theme cookies are
`__Host-` cookies, which must be `Secure`. A small server set one, a page wrote one, and Playwright seeded one:

| Engine | `http://127.0.0.1` | `http://localhost` | `https://127.0.0.1`, own certificate, `ignoreHTTPSErrors` |
| --- | --- | --- | --- |
| Chromium 161 | all three kept | all three kept | all three kept |
| Firefox 162 | all three kept | all three kept | all three kept |
| WebKit 27.2 | none kept | none kept | all three kept |

So no one can sign in under WebKit until the fixture serves TLS. `go doc net/http/httptest.Server.StartTLS`:
"StartTLS starts TLS on a server on a local loopback network interface." Both starters in `rendered_test.go` use
`NewUnstartedServer`, which it asks for.

**Running them on this workstation.** Playwright doesn't support Fedora. Its Docker page says of a remote server:
"This is useful for running tests on unsupported Linux distributions or remote execution scenarios", and warns that
"The Playwright Server has no authentication", so the port binds to 127.0.0.1. This ran, and the table above came
through it:

```bash
podman run -d --rm --network=host --ipc=host --security-opt label=disable \
  mcr.microsoft.com/playwright:v1.66.1-noble \
  npx -y playwright@1.66.1 run-server --port 39417 --host 127.0.0.1
# in the script: await playwright.webkit.connect('ws://127.0.0.1:39417/?browser=webkit')
```

**In CI.** Ubuntu is supported: `npx playwright install --with-deps firefox webkit`
(<https://playwright.dev/docs/browsers>). Not proven here: how long those two installs take on GitHub's runner.

## Splitting components.css

SYSTEM.md's sections, in its order, gave nine files. Every rule found a place.

| File | Lines | Holds |
| --- | --- | --- |
| `words.css` | 244 | Inks, display type, mono text, numerals, badges, links, selection |
| `pages.css` | 142 | Page title, measure, flow, the focus ring, framed surfaces |
| `rows.css` | 10 | Lists; the table frame joins it later |
| `buttons.css` | 157 | Every `btn` rule |
| `fields.css` | 164 | Inputs, notes, labels, error borders |
| `messages.css` | 63 | Alerts |
| `choosing.css` | 156 | Choice groups and `swap` |
| `places.css` | 164 | The bar, menus, tabs, the skip link, `link-target` |
| `motion.css` | 14 | `slide-home` |

The built sheets were then compared, declaration by declaration:

```text
declarations 3558 3558 lost 0 added 0
flipped pairs that set one property: 161
class lists read 513 flipped 161 on one element 22
```

A flipped pair is two rules that set one property and changed places. Of the 161, only 22 have classes that some
list in `src` could put on one element. All 22 pair a rule for `.menu`, `.menu-title`, `.nav-place`, `.place-bar`,
`.page-tabs`, or `.site-header` with one for `.choice`, `.choice-group`, `.badge`, or `.link-hover`. No element carries
one of each, so none can change.

The comparison can fail. With the button press changed from `translate:2px 2px` to `0 0`, it printed
`@layer utilities ## :where(.btn:active) ## translate ## 2px 2px` as lost.

Run it from `web/` with the two built root sheets, before and after, as `node order.mjs <before.css> <after.css>`:

```js
import postcss from 'postcss'; import fs from 'node:fs';
const flat=f=>{const L=[];const seen=new Map();postcss.parse(fs.readFileSync(f,'utf8')).walkDecls(d=>{const c=[];let p=d.parent;const sel=[];while(p&&p.type!=='root'){if(p.type==='rule')sel.unshift(p.selector);else c.unshift('@'+p.name+' '+p.params);p=p.parent;}
 const ks=splitSel(sel[sel.length-1]||'');for(const s of ks){let k=[c.join('|'),[...sel.slice(0,-1),s].join(' >> '),d.prop,d.value,d.important?'!':''].join(' ## ');const n=(seen.get(k)||0)+1;seen.set(k,n);L.push({k:k+' #'+n,ctx:c.filter(x=>x.startsWith('@layer')).join('|'),sel:[...sel.slice(0,-1),s].join(' '),prop:d.prop});}});return L;};
function splitSel(s){const o=[];let d=0,b='';for(const ch of s){if('(['.includes(ch))d++;if(')]'.includes(ch))d--;if(ch===','&&!d){o.push(b.trim());b='';}else b+=ch;}o.push(b.trim());return o;}
const A=flat(process.argv[2]),B=flat(process.argv[3]);const pa=new Map(A.map((x,i)=>[x.k,i])),pb=new Map(B.map((x,i)=>[x.k,i]));
const lost=A.filter(x=>!pb.has(x.k)),got=B.filter(x=>!pa.has(x.k));console.log('declarations',A.length,B.length,'lost',lost.length,'added',got.length);for(const x of[...lost.slice(0,5),...got.slice(0,5)])console.log('  ',x.k.slice(0,200));
const fam=p=>p.startsWith('--')?p:p.replace(/^-(webkit|moz)-/,'');const clash=(p,q)=>p===q||(!p.startsWith('--')&&!q.startsWith('--')&&(p.startsWith(q+'-')||q.startsWith(p+'-')));
const C=A.filter(x=>pb.has(x.k));const by=new Map();for(const x of C){if(!by.has(x.ctx))by.set(x.ctx,[]);by.get(x.ctx).push(x);}
const pairs=new Set();for(const[c,l]of by){for(let i=0;i<l.length;i++)for(let j=i+1;j<l.length;j++)if(clash(fam(l[i].prop),fam(l[j].prop))&&pb.get(l[i].k)>pb.get(l[j].k)&&l[i].sel!==l[j].sel)pairs.add(`${l[i].prop} | ${l[i].sel} | ${l[j].sel}`);}
console.log('flipped pairs that set one property:',pairs.size);for(const p of[...pairs].slice(0,+process.argv[4]||40))console.log('  ',p);
```

This one keeps only the pairs whose classes can meet on one element. It calls `order.mjs`:

```js
import fs from 'node:fs'; import {execFileSync} from 'node:child_process';
const out=execFileSync('node',['order.mjs',process.argv[2],process.argv[3],'9999'],{encoding:'utf8'});
const pairs=out.split('\n').filter(l=>l.startsWith('   ')&&l.includes(' | ')).map(l=>l.trim().split(' | '));
const lists=[];const walk=d=>{for(const e of fs.readdirSync(d,{withFileTypes:true})){const p=d+'/'+e.name;if(e.isDirectory())walk(p);else if(/\.(svelte|ts)$/.test(p)){const s=fs.readFileSync(p,'utf8');for(const m of s.matchAll(/class(?:Name)?=(?:"([^"]*)"|\{([^}]*)\})|class: ?'([^']*)'|Class=(?:"([^"]*)"|\{([^}]*)\})/g))lists.push(new Set((m[1]||m[2]||m[3]||m[4]||m[5]||'').split(/[^\w-]+/)));}}};walk('src');
const subj=s=>{let t=s.trim();const pe=(t.match(/::[\w-]+$/)||[''])[0];t=t.replace(/::[\w-]+$/,'');if(t.startsWith(':where(')&&t.endsWith(')')&&!t.slice(7,-1).includes('):where('))t=t.slice(7,-1);
 const alts=[];let d=0,b='';for(const c of t){if('(['.includes(c))d++;if(')]'.includes(c))d--;if(c===','&&!d){alts.push(b);b='';}else b+=c;}alts.push(b);
 return{pe,alts:alts.map(a=>{let d=0,k=0;for(let i=0;i<a.length;i++){if('(['.includes(a[i]))d++;if(')]'.includes(a[i]))d--;if(!d&&' >+~'.includes(a[i]))k=i+1;}const l=a.slice(k).replace(/:(has|not)\((?:[^()]|\([^()]*\))*\)/g,'');return{raw:l,cls:[...l.matchAll(/\.([\w-]+)/g)].map(m=>m[1]),tag:(l.match(/^[a-z][\w]*/)||[''])[0]};})};};
const keep=pairs.filter(([p,a,b])=>{const A=subj(a),B=subj(b);if(A.pe!==B.pe)return false;return A.alts.some(x=>B.alts.some(y=>{const c=[...x.cls,...y.cls];if(x.tag&&y.tag&&x.tag!==y.tag)return false;if(!x.cls.length||!y.cls.length)return true;return lists.some(l=>c.every(k=>l.has(k)));}));});
console.log('class lists read',lists.length,'flipped',pairs.length,'on one element',keep.length);for(const k of keep)console.log('  ',k.join(' | ').slice(0,200));
```

## The tokens

This file was added after `field.css` in `app.css`. `g1`, `g2`, `g3`, `g4`, `theme-bundle`, and `unlayered-count` all
passed with it, and Tailwind built `duration-object`, `ease-object`, `bg-tint`, `bg-tint-press`, `bg-tile-hover`, and
`bg-bar-current` from it.

```css
@theme {
  --ease-object: cubic-bezier(0.2, 0.7, 0.2, 1);
  --transition-duration-state: 200ms;
  --transition-duration-object: 300ms;
  --default-transition-duration: var(--transition-duration-state);
  --default-transition-timing-function: var(--ease-out);
  --color-tint: color-mix(in oklab, currentColor 8%, transparent);
  --color-tint-press: color-mix(in oklab, currentColor 14%, transparent);
  --color-tile-hover: color-mix(in oklab, var(--color-base-content) 8%, var(--color-base-100));
  --color-bar-current: #000;
}
```

`g2` holds exact name sets for the palette files, so these can't sit there. `field.css` is the precedent for a token
file of its own. `g1` exempts `lib/themes/`, so the literal black is allowed.

Contrast on the bar, from the shipped palettes:

| Pair | Light | Dark | Floor |
| --- | --- | --- | --- |
| Light focus ring on the bar | 14.31 | 15.15 | 3 |
| Unchosen place, 70 percent, on the bar | 7.59 | 7.74 | 4.5 |
| The same on the hover tint | 6.61 | 7.04 | 4.5 |
| Current place on black | 17.56 | 16.64 | 4.5 |
| Red line on black | 3.81 | 3.81 | 3 |
| Red line on the bar | 3.11 | 3.47 | 3 |
| Black rectangle on the bar | 1.23 | 1.10 | none |

The black rectangle can't mark the current page alone. The red line, the bold weight, and `aria-current` do.

## What breaks the grammar today

A prototype of the gate read 582 declarations in `web/src`, scoped `<style>` blocks included, and the utilities in
every class list. These are its findings:

| Place | Finding |
| --- | --- |
| `SiteHeader.svelte:156,163` | `hover:bg-neutral-content/8` |
| `SiteHeader.svelte:168`, `AlbumRow.svelte:114`, `OwnRow.svelte:105` | A caret turns with `transition-transform duration-200` |
| `components.css:257,258` | `300ms` and the slide curve, written out |
| `components.css:459,660` | Hover outside `(hover: hover)` |
| `components.css:974` | A 6 percent hover fill |
| `daisyui-overrides.css:23,25` | The kill switch's `0.01ms` |
| `lib/upload/pictures/Picker.svelte:362` | `backdrop-filter: brightness(1.06)` on hover |

`ViewTabs.svelte:51` also has `hover:text-ink-primary`, a hover the grammar replaces. The mixes of 10, 30, and 66
percent never matched, because the gate reads a mix only when its rule is a hover or a press.

**Reduced motion (#306).** Today's kill switch gives every element a `0.01ms` transition, so each layout change starts
one. Three window resizes in Chromium:

```text
today transitions started by three resizes: 3
proposed transitions started by three resizes: 0
```

The proposal is `transition-duration: 0s`, `transition-delay: 0s`, and `animation-delay: 0s`. The switch's comment keeps
`0.01ms` so that `transitionend` still fires. A search of `web/src` for `transitionend`, `animationend`, and
`ontransition` finds only that comment.

## Theme

| Claim | Source |
| --- | --- |
| The server accepts `system` as a cookie value | `internal/webapp/document.go:337-338` takes any value that keys `cfg.variants`, and `system` is one |
| It ships as the default | `config.go:47`, default `"system"` |
| The member's name is sent | `internal/ops/me.go:19`, `DisplayName string` with `json:"display_name"`; at most 200 bytes (`internal/member/roster.go:29`) |
| Both `theme-color` values can be read without repeating them | A hidden element stamped with each palette reads `--color-neutral` as `#1f1b16` and `#110f0d` |

## Searches behind the file list

Hits are in `web/src` unless a row says otherwise.

| Search | Hits | Use |
| --- | --- | --- |
| `components\.css` in `web` | 9 | `css-files` updates each: `app.css`, `g1.ts`, `g9.ts`, `list-numerals.ts`, `single-home.ts`, `unlayered-count.ts`, `rows.ts`, `run.ts` |
| `5\.8\.1` in `web/src`, `web/scripts` | 5 | Stale daisyUI version; `css-files` measures again and corrects |
| `hover:` in markup | 3 lines | Two in `SiteHeader`, one in `ViewTabs`; `interaction-tokens` |
| `:hover` in CSS | 4 in 2 files | Three in `components.css`, one in `Picker`, which stays |
| `page-tabs` | 4 in 2 files | `daisyui-parts` deletes all |
| `table-frame` | 2, `DataTable.svelte:38,55` | `daisyui-parts` moves the rule |
| `<progress` | 5 in 3 files | All under `lib/upload`; dismissed, filed |
| `validator` | 13 in 3 files | Sign-in, members, and setup; dismissed, no change |
| `aria-invalid` | 24 in 15 files | Read for a missing border; the three without one are Add music's |
| `<Menu` | 3 | Two in `SiteHeader`; `ReadyList.svelte:106` stays |
| `swap` | 15 in 5 files | `theme-menu` deletes the header's |
| `:active` outside `Picker` and `transition-` utilities | the gate prototype above | `interaction-tokens` |
| `opacity-80` | 25 in 17 files | 12 are Add music's; all dismissed, filed |
| `color-mix` | 20 in 6 files | Hover and press mixes only |
| `row-hover` | 0 | No table row opens anything today |
| `THEME_TOGGLE_LABEL`, `nav_dark`, `nav_menu`, `nav_admin` in `web/scripts` | 10 in 3 files | `header.ts`, `run.ts`, `admin-playback.ts` |
| `transitionend` | 1, a comment | `interaction-tokens` rewords it |

### Error borders

`input-error` or its kin already draws the border in the listening volume, server settings, app passwords, setup, and
note forms. `validator` there would add a green border that no one sees today. Three fields set `aria-invalid` and draw no
border: `routes/upload/AlbumNames.svelte:38`, `routes/upload/SourceFields.svelte:48`, and
`lib/upload/rows/NoMatch.svelte:125`. All three belong to Add music.

## Checks run today in the checkout

```text
g1: passed, read 130 file(s)
g2: passed
g9: passed
single-home: passed, 11 rows over 126 files
unlayered-count: passed, 1 unlayered rule(s)
theme-bundle: passed
deck-coverage: passed, 506 value(s) from 7 copy module(s) checked, 130 src file(s)
ai-tells: passed, 1044 scanned string(s) across 115 file(s)
```

## Minutes, denials, and usage

`task-report --repo dubplate`, 2026-11-26 to 2026-12-26: planned path median 85 and p90 90; actual median 85 and p90
150; local gates median 27.4 minutes; fix rounds median 1. The commonest planning miss is a wrong file list, 55 of them.

The denials log for the last 30 days has 61 rows. One refused `podman`, in cairn-cms on 2026-12-09, for an apt lock
experiment. One refused `playwright` on 2026-12-13, when the classifier was down. One refused a `go test`. None names
`make web`, `gate.sh`, `check.sh`, or a script under `web/scripts/gates`.

`claude -p "/usage"` on 2026-12-25: all models 78 percent, on the last day of the week, resetting at 11 pm
America/Anchorage; Fable 19 percent.

## Proposed records

The scratch copy of `docs/decisions/` with both added printed `check-records.sh: 96 records checked, 0 problems.`
0095 to 0097 belong to the queue spec. `docs/specs/2026-12-21-launch-hardening.md:210` still reserves 0095 to
0099, but that spec was written before the queue took its three, and nothing else claims 0098 or 0099.

### 0098, written by `theme-menu`

```markdown
# 98. Header menus open through the popover API and place themselves by CSS

## Status

Accepted

## Context

The header needs two menus. The plainest option is to reuse `Menu.svelte`, whose script writes `aria-expanded`,
listens for outside clicks, and places its panel by hand. The other is the platform's popover API with CSS anchor
positioning. It does all three in the browser, and daisyUI's `dropdown` class is written for it.

## Decision

A header menu is a `popovertarget` button and a `popover` panel with daisyUI's `dropdown` and `menu` classes.
Script moves focus and handles the arrow keys. It never writes `aria-expanded`. The floor for a placed panel is
Chrome 129, Firefox 147, and Safari 26. An older browser that has popovers shows the same menu centered over a
dimmed page.

## Consequences

Outside clicks, Escape, and one open menu at a time come from the browser. Holding it costs a browser floor and a
Firefox and WebKit run in CI. Undoing it means going back to `Menu.svelte`, which upload still uses. The rendered
`site-header/theme-menu` row holds it.
```

### 0099, written by `interaction-gate`

```markdown
# 99. Hover, press, focus, and motion follow one grammar

## Status

Accepted

## Context

Hover is drawn in several ways, and a press moves flat buttons that have no shadow to move into. Geoff asked for rules
that are "clear and consistant accross the interface". The plainest option is a written rule that reviewers apply.
The other adds tokens and a gate that refuses a value written anywhere else.

## Decision

A place underlines, a line or a flat button tints, an object that opens moves, and only a raised button presses
down. The visual identity spec holds the full rule. Its values are Tailwind theme variables in
`web/src/lib/themes/interaction.css`. The gate `web/scripts/gates/interaction.ts` refuses an authored duration,
curve, or hover fill outside them.

## Consequences

One edit retunes the whole app. Holding it costs one gate and a named exception for each file that must differ.
Undoing it means deleting the gate and writing values where they are used. The rendered `component/interaction`
rows measure the result in both themes.
```
