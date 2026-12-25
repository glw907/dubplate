# Library mockup, 2026-12-24

A clickable mockup of every page in dubplate, shipped and coming, drawn from 2026-12-23 to 2026-12-25. Geoff went
through it as it was built, and no decision on it is open. It is part of the requirements for the library specs. It
isn't app code, and it doesn't change after a spec is approved.

## Open it

```sh
python3 docs/research/2026-12-24-library-mockup/serve.py
```

Then open `http://127.0.0.1:8744/pages.html`. Every page and state is listed at `pages.html#map`, and
[PAGES.md](PAGES.md) has the same list with the spec each one belongs to. `serve.py` takes another port as its one
argument.

These albums show the awkward cases:

| Address | Case |
|---|---|
| `pages.html#album/c6ef8cb5` | Two discs |
| `pages.html#album/f1483df7` | Five buyers from one store |
| `pages.html#album/79b63ed2` | Only in Your music |
| `pages.html#album/aa000001` | A mixtape |
| `pages.html#album/ab000003` | A song with no cover |

## How a spec uses it

The mockup decides layout, wording, and how each state looks. The spec's text decides permissions, data, errors, and
anything the mockup fakes. When the two disagree, the text wins. Once a page ships, the app replaces the mockup as
the reference for it.

A build task names the addresses from [PAGES.md](PAGES.md) that it must match. Its reviewer opens each one beside the
app, at phone and desktop widths, by day and at night.

| Part of the mockup | What the app does with it |
|---|---|
| `system.css` | Moves into the app's shared styles: `web/src/lib/styles/components.css` and `web/src/lib/themes/surface.css`. This is groundwork. |
| `library.css` | Moves over with the library and playlist pages. |
| `icons.js`, `icons-more.js`, `types.js`, `tapes.js`, `stores.js` | The drawings are copied as they are. |
| The words on each page | Copied word for word into the app's copy files. `copy.js` already comes from them, and `copy-changes.js` lists what the mockup changed. |
| The HTML each page makes | Rewritten as Svelte components that keep the same elements and classes. |
| `checks/` | A list of behaviors for the app's tests to cover. |
| The page scripts | Not reused. They run on sample data and rebuild whole pages. |

## Read before writing a spec

1. [SYSTEM.md](SYSTEM.md) has the design rules. It wins over any page that breaks one.
2. [SPEC-NOTES.md](SPEC-NOTES.md) has what Geoff settled, what the code can't do yet, and which specs and records
   change.
3. [PAGES.md](PAGES.md) has the pages, and what the mockup fakes.
4. [COVERAGE.md](COVERAGE.md) has what was checked against the shipped app and the backlog. Its last section lists
   what is still not drawn.
5. [REFACTORS.md](REFACTORS.md) has the CSS and daisyUI work.
6. [RULINGS.md](RULINGS.md) is the full log, with Geoff's words. Search it when a reason is missing.

`docs/research/2026-12-22-library-brainstorm.md` holds the rulings from before the mockup.

## Change or check it

`css/app.css` is the app's stylesheet, built with the classes the mockup uses. Rebuild it after using a new class, and
rebuild `copy.js` after the app's wording changes:

```sh
node docs/research/2026-12-24-library-mockup/build-css.mjs
node docs/research/2026-12-24-library-mockup/build-copy.mjs
```

The checks need `npm ci --prefix web`, and `podman` for Firefox and WebKit:

```sh
docs/research/2026-12-24-library-mockup/checks/run.sh          # every suite
docs/research/2026-12-24-library-mockup/checks/run.sh r2test   # one suite
```

They aren't part of the repo's gate. On a busy machine a step can time out, so rerun a failed suite by itself before
you believe it. `checks/capture.mjs` takes pictures of every page, and `checks/audit.mjs` checks each page against
`SYSTEM.md`.

## What is in here that isn't ours

`library.js` and `covers/` come from Geoff's music folder, and the album covers belong to their labels and artists.
The store marks in `stores.js` belong to the stores, and their logo terms are unread. `fonts` and `mark` are links to
the uploader mockup's copies.
