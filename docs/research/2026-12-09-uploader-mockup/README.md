# Uploader mockup, 2026-12-09

A throwaway HTML mockup of `intake`'s upload page, built in the 2026-12-09 brainstorm. It is design evidence, not app
code. The hand-off that explains it is `docs/research/2026-12-09-uploader-brainstorm.md`.

## Open it

The pages load fonts and images by relative path, so serve the folder rather than opening a file:

```sh
python3 -m http.server 8742 --bind 127.0.0.1 --directory docs/research/2026-12-09-uploader-mockup
```

Then open `http://127.0.0.1:8742/` in Chromium.

| Page | What it shows |
| --- | --- |
| `index.html` | The viewer: every scene of `app.html` at phone and desktop width, with switches for the palette, the phone header, and the alert style |
| `app.html` | The upload page itself; `?scene=`, `?theme=night`, `?ios=1`, `?alerts=solid`, and `?gaps=0` set what it renders |
| `copy.html` | Every string on the page, with its source and the reason it reads as it does |
| `sleeves.html` | Round 1 of the album picture: options A to D |
| `card-v2.html` | Round 2 of the upload row, after the prior-art study, with a "Play one upload" demo |
| `compare-source.html` | The source question as picture tiles and as a sentence, side by side at phone and desktop width |
| `tiles-probe.html` | Three label treatments for the picture tiles; Geoff picked the first, one column on a phone |

`COMPOSITION.md` rules the page's composition: which daisyUI component carries each part, the type scale, and the
spacing scale. `src-icons.js` holds the Phosphor bold icons (MIT) for the source tiles.

`copy.js` is the copy deck that `app.html`, `copy.html`, and `tiles-probe.html` read.

## Rebuild the CSS

`css/app.css` is the app's real stylesheet (`web/src/app.css`) compiled against the classes these pages use. After
changing a page's classes, rebuild it from the repo root with `web/node_modules` installed:

```sh
node docs/research/2026-12-09-uploader-mockup/build-css.mjs \
  "$PWD/docs/research/2026-12-09-uploader-mockup" \
  "$PWD/docs/research/2026-12-09-uploader-mockup/css/app.css"
```

## Assets

The fonts, the mark, and the photos are copies of the repo's own: `web/static/fonts/`, `web/static/mark/`, and
`photos/` (each photo's credit and license sit beside it there as a `.json` file). The covers are stand-ins cut from
those photos, because real album art can't be committed. Permanent Marker, the handwriting face the identity spec
names for the no-cover sleeve, comes from Google Fonts under the Apache License 2.0
(`fonts/PermanentMarker-LICENSE.txt`). The app doesn't ship it yet.
