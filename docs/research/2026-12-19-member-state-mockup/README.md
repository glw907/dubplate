# Member-state mockup, 2026-12-19

A throwaway HTML mockup of "Your albums", "Playlists", and the shared header, built in the 2026-12-19 brainstorm
and settled by Geoff on 2026-12-20 ("It looks good. Fold it into the spec."). It is design evidence, not app code.

## Open it

The pages load fonts and images by absolute path, so serve the folder:

```sh
python3 -m http.server 8743 --bind 127.0.0.1 --directory docs/research/2026-12-19-member-state-mockup
```

Then open `http://127.0.0.1:8743/` in Chromium. `index.html` shows every scene at phone and desktop width, with
switches for the palette and an admin's view; `app.html?scene=<id>` renders one scene.

| File | What it holds |
| --- | --- |
| `COMPOSITION.md` | The rules for both pages and the header, and where each part lands in the app |
| `copy.js` | Every string the pages show, the copy deck the page tasks ship |
| `captures/` | Each scene at 390 and 1280 px, the reference images the visual verifier reads |
| `research-uiux.md` | The published practice behind the rules, with sources |
| `audit-taste.md`, `audit-measure.md` | The fresh-context audits of the settled mockup, and what they measured |
| `audit-web.md` | The audit of the web layer, the source of the consolidation tasks |

`fonts`, `mark`, and `img` link to the uploader mockup's copies. `css/app.css` is the app's stylesheet compiled
against these pages; rebuild it with `node build-css.mjs "$PWD" "$PWD/css/app.css"` from this folder after
changing a class.
