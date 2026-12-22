# Decision-queue mockup, 2026-12-21

A throwaway HTML mockup of the decision queue: what an uploader can do with an album MusicBrainz didn't find, the
email each admin gets when an uploader asks for help, the admins' "Albums to settle" page with its asks, reports,
and repairs, the members' "Report a problem" page, and the header's count. Geoff settled the design on 2026-12-21
("Let an admin settle albums the uploader can't match"). It is design evidence, not app code, finished to the level
of the member-state mockup it builds on (`docs/research/2026-12-19-member-state-mockup/`).

## Open it

The pages load fonts and images by absolute path, so serve the folder:

```sh
python3 -m http.server 8744 --bind 127.0.0.1 --directory docs/research/2026-12-21-decision-queue-mockup
```

Then open `http://127.0.0.1:8744/` in Chromium. `index.html` shows every scene at phone and desktop width, with
switches for the palette and an admin's view; `app.html?scene=<id>` renders one scene.

| File | What it holds |
| --- | --- |
| `COMPOSITION.md` | The rules for each page and part, the shared part each one uses, the two new rules, and where each lands in the app |
| `copy.js` | Every string the pages show, accessible names included: the copy deck the page tasks ship |
| `app.html` | The pages, one scene at a time |
| `index.html`, `scenes.js` | The scene switcher, and the scene list it shares with the capture script |
| `css/app.css` | The app's stylesheet compiled against these pages; rebuild it with `node build-css.mjs` after changing a class |
| `member-state.css` | A link to member-state's parts, which these pages reuse unchanged |
| `app-scoped.css` | Copies of the app's scoped styles the pages draw (the sleeve, the row edges) |
| `proposed-components.css` | The two proposed component-layer rules |
| `mockup.css` | Scaffolding only: the switcher and the stand-in mail client |
| `icons.js` | Phosphor bold path data, from the package the app's `icons.ts` copies |
| `captures/` | Each scene at 390 and 1280 px, and seven scenes in the night palette, the reference images the visual verifier reads |
| `capture.mjs`, `measure.mjs` | Write the captures; measure targets, overflow, contrast, and unknown classes in both palettes |

`fonts`, `mark`, and `img` link to the uploader mockup's copies. With the folder served, `node capture.mjs` rewrites
every capture (`--night` for the night palette), and `node measure.mjs` prints each failure and a count. The last run
measured 0 failures over every scene, at both widths, in both palettes.

## Calls the design needed

Geoff's brief left these open. Each was settled here as the cheapest call to undo, and each can be reopened.

1. **The count shows on the bar, not only in the menu.** The brief puts "Albums to settle" in the header's admin
   area, which is the closed Admin menu. A count only inside it would show nothing until opened, so Admin (and Menu
   on a phone) carries the same count.
2. **"Report a problem" sits beside Sign out, and in Menu on a phone.** A fifth place in the second row breaks
   member-state's "four, shown" rule and doesn't fit at 640 px with Admin. The first row has room at every width
   from 640 px.
3. **An ask carries an optional note.** The uploader often knows why the match failed ("my copy has 12 tracks"),
   and the admin decides better with it. The email and the admin's row show it.
4. **The pushed-back row says when the upload expires.** "Asking stops the clock" means nothing to a member who
   can't see the clock, so the panel gains one line with the date, from the hold setting.
5. **The release field lives under "It's a published album"; Ask an admin sits beside it.** Naming a release is a
   published album's fix. Asking is a third way out, parallel to the other two.
6. **While an ask waits, the uploader can only cancel.** No taking the ask back and no naming a release meanwhile,
   so an admin never settles an album that changed under them.
7. **Handing back restarts the full hold.** The brief says the clock restarts; the hint tells the admin how many
   days the uploader gets.
8. **"Don't add it" asks once more.** It deletes the uploaded files, so it takes the confirm dialog (W7.7). The other
   three moves are undoable and don't.
9. **A note is needed to hand back, to reject, and to answer a report, and optional to dismiss one.** Each of the
   first three is a message the member must act on or understand.
10. **Reports send no email.** The brief names one email per ask. A report waits on no one, so the header's count
    carries it.
11. **"Waiting" lists asks and reports together, oldest first, and every row carries the warning edge.** Each is a
    judgment item (W7.11); none can be swept.
12. **Moving between collections is Library and Unlisted music only, and an unlisted album needs a release to move
    into Library.** Those are the two collections the server has (`internal/catalog/collection.go`), and Library
    holds an album per release (record 0075).
13. **A report names the whole album or one track, through a select.** A select holds an album of any length in one
    control; one report covers one track.
14. **The same member can't report the same problem on the same album twice while it's open.** The second report
    is refused and points to the first.
15. **An admin's answer shows whole on "Your reports", and a member's note shows whole once a row is open.** Both are
    the words the reader came for; a closed admin row clamps the note to two lines, as member-state's rows do.
16. **The outcomes name the admin who acted** ("June handed this album back"). The identity spec bars a hardcoded
    admin's name in fixed copy; this name is data, and it tells the member whom to ask.
17. **The extra-files verdict lists only the dropped files.** It says what the library keeps in one line and that
    pictures went into the Artwork folder. A `.cue` sheet is dropped, since the ruling keeps images, rip logs, and
    PDF booklets.
