# How the mockup was decided

This is the working log, copied as it was kept. Where two entries disagree, the later one holds, and
`SPEC-NOTES.md` has the settled list. Paths beginning `v2/` are this folder's files. Lines that say nothing here is
committed, or that `library.js` and `covers/` must never be, are out of date: Geoff said on 2026-12-25, "Any of this
info can be public." Some files the log names were working files and were not kept.

## Playlist builder arc, 2026-12-23

Geoff on the playback: "The playlist interface needs to be truly excellent, since it will be a central features. You
should look at how best-of-breed web tools do this, and make use of all of our house skills". He raised nothing else.

Serve: `python3 -m http.server 8744 --bind 127.0.0.1 --directory <this folder>`; open `builder.html`
(`?theme=night`, `?empty=1`). Tests: `node run.mjs test-builder.mjs`, `node run.mjs test-drag.mjs`.
`library.js` and `covers/` come from ~/Music through `extract.py` and hold third-party art: never commit them.

Round 1 (probe, no verdict yet): one always-editable page with the library beside it; saves as you go; undo and redo;
a "New songs go here" marker; duplicates asked about; sorted view apart from the saved order; full-screen library on a phone.
Genres and favorites are invented for the sketch. Copy and delete playlist are stubs. No accessibility review yet.

Round 1 verdict, Geoff: "That's fantasitc. I think the only step left is a design polish round, and making sure that the
css integrated perfectly with the rest of interface. And note that we can refactor existing css as needed to keep things clean."

Round 2 (polish), in `v2/`: rebuilt on daisyUI 5.8.3 and dubplate's shared layer; two audits folded in; iPad and phone touch;
Chrome, Firefox, and WebKit checked by `v2/all.sh`. `v2/REFACTORS.md` lists the CSS work for the spec. Awaiting Geoff's verdict.

Geoff, 2026-12-23: "The builder is settled." `v2/builder.html` is the benchmark for the library, album, smart playlist, and
genre pages, which come next and use its parts. Nothing here is committed; the mockups land with the spec, without
`library.js` or `covers/`.

Round 3, `v2/pages.html`: the library, album, artist, playlists, smart playlist, and genre pages, on the builder's parts.
Checked by `v2/pall.sh` in Chrome, Firefox, and WebKit. Awaiting Geoff's verdict, then the accessibility and design audits.
Claude's calls in it: Library is the front page and Playlists is second; a rule takes several genres or members in place of nested groups;
the short list and the complete list are two tabs; unticking a genre that has albums asks where they go; an artist page shows
an album cover until artist photos are wired; favorites, plays, dates, and supporters are invented for the sketch.

Geoff, 2026-12-23, on the pages: "Note that we might have individual soungs for formats other than albums." "Mixtape, 7", etc."
"Look at other tools and consider all likely formats that users prefer."
Kinds settled from the research (Claude's call): album, EP, single, live recording, compilation, mixtape, DJ mix, soundtrack, remixes, demo,
spoken word, and a song on its own. A release keeps one main kind and any others. Formats: 7-inch, other vinyl, cassette, CD, download.
Spec needs: columns for kinds, medium format, and MusicBrainz's side-and-track number (the catalog stores none; the client reads type and
media already); a kind question on the unlisted upload form; the kind editable by the adder or an admin; `releaseTypes` and
`isCompilation` sent to apps, with "mixtape/street" and "dj-mix" tried in Symfonium and Feishin. Open: how loose songs reach music
apps, today a one-track album each. Left out: cue-sheet splitting, editions grouping, bootleg as a kind, box set as a kind.

Geoff, same day: "Look at how best-of-breed tools handle the varied formats from a display and sorting standpoin."
Display and sorting, from the research: tiles read title, artist, then year and kind; the list view is a sortable table with Kind and Format;
newest, artist, title, year, and kind orders, each member's last one kept; original year, never the edition's; no year goes last; articles
ignored and numbers under #; months, decades, and kinds get headings in the grid, letters get "Jump to" alone; loose songs last.
Fixes for the spec: `internal/catalog/browse.go:146` orders an artist's albums by `a.year` with a missing year as 0; it should use
`original_year`, then `year`, with none last. The member's own answer about the copy outranks MusicBrainz's medium when they differ.

Geoff: "This needs effort needs to continue the high quality design. With the different formats, the page should still feel clean and
balanced and while maintaining the dubplate feel." Round 4: the object shows the format (a 7-inch or a cassette peeks from its sleeve;
music with no cover is drawn as a one-off dubplate or a tape, its label handwritten); kinds become tabs with counts in place of a select and
a sentence; one row of controls; slab headings for months and decades; one quiet line of facts under each title.

Geoff: "Why does a tape look like an album? Each format should have it's own clear visual identity." Ruling: each format is drawn as its own
object. Album keeps ruling 2 of 2026-09-24 (sleeve and record) whatever its medium; sizes follow the real ones (12, 10, 7 inch); a tape is
a cassette, a DJ mix a bare dubplate, a home live recording a reel, a demo a white label, songs on their own a stack of 45s.

Geoff: "But the need to look good next to one another." "You might need front-end design and some examples for this." "And you'll need a
variey of ways of showing formats: mixed together, sorted by format, etc." "Probably grouped by type should be the default, but you can do
the research on that." References looked at: Numero Group (mixed objects, equal cells, even weight), Ghostly and Stones Throw (one square mat).
Taken: objects at even weight, flush with the caption, standing on one line; the library opens grouped by kind, with "Together" and "List"
one press away and remembered; no sideways scrolling; a mixed "Just added" row first. `pages.html#formats` keeps the examples.

Geoff: "Why is sub-sorting by month the default?" then "yes, default to artist A to Z and drop the month headings". Together, List, and
"Show all" open by artist; newest first stays in the menu with no month headings; decades keep theirs. By kind has no order menu and
shows each shelf's six newest.

Geoff: "Also, each "type" group needs a carefully-created header design." Round 7: a shelf's header is a record bin's divider tab, printed
as its format was: album spine, EP label, jukebox title strip, stacked cards, ticket, cassette spine, dubplate, rubber stamp, paper sleeve.

Geoff: "And we'll need some kind of "quick jump" to type." "We'll also need to think of that the order of the groups should be." By kind, the
row of kinds jumps to a shelf, stays at the top, and marks the shelf in view; a phone gets one menu that stays. Order, fixed: albums, EPs, singles,
live, compilations (as Apple Music lists them), then mixes, tapes, demos, spoken word, and songs on their own. Empty kinds don't show.

Geoff: "And it might be woth a front-end design effort rather than simply reacting to all of this and building piece-by-piece, since the
design should be wholistic." Piecemeal edits stopped. `DESIGN-BRIEF.md` holds the rulings, the faults, the proposed idea, and the method.
The divider tabs and the jump row (edit_heads.py, edit_jump.py) are in the mockup but were never run through `pall.sh`.

Geoff approved the idea ("Yes."): the objects are loud, everything around them is one quiet family. Three whole-page directions are in
`v2/directions.html` (`#d/a|b|c/library|kind|release`, `?theme=night`; `dshots.mjs` captures them): A the bins, B the index, C the counter.
All share the order of kinds, one printed band per kind (the `.k-*` table in directions.css), rows that always fill, and nothing shown twice.
Claude recommends C's front page with A's divider row on the inside pages. Known faults: B runs 20 px wide at 820; C's list of other kinds takes
three rows on a phone; black records sink into the dark palette in all three. Seen in Chrome only. Awaiting Geoff's pick.

Geoff: "Probably the index, just on utility." Direction B chosen. The composed pass over every library page is `edit_index.py`.

Geoff: "But you need to give more design consideration to the patterns. There're a good idea, but they don't quite gel together." One grammar:
every band is a 2px frame and a centre, and the centre is the object's label. Pressed kinds are solid inks (albums red, EPs green, singles
gold, live blue, compilations all three in blocks), tapes the cassette's stripe, one-offs black marks on paper. Tapes moved beside the pressed kinds.

The composed pass is done in `v2/pages.html`: library (by kind, together, list), one kind (`#library/singles`), a release, an artist, loose songs.
92 checks pass in Chrome, Firefox, and WebKit (`pall.sh`); `ishots.mjs` captures every page. `directions.html` leaned on code this pass
replaced and is no longer kept working. Playlists, smart playlists, and genres keep their earlier design. Awaiting Geoff's verdict, then the
accessibility, design, and copy reviews, then three specs: groundwork, library pages, playlists.

Geoff on the bands and index: "The patterns look better, but still don't fill fully coherent. And they don't need to be as completely
"Island". And the index mousover doesn't quite work. Focus the design work on this task, and come up with a few options. Use any helpful skills."

Geoff: "Also the the selected option in the index doesn't work either." "It end up looking awkwardly staggered." Three options on the real page
(`bands.css`, switch at the foot, `?band=rules|inks|stamps`): 1 printer's rules, 2 label inks, 3 stamps. In all three nothing moves.

Geoff picked the stamps over rules and inks: "The icons is the best take, but it looks to generic." Three redrawn sets (`stamps.js`,
`?stamp=mini|cut|own`): two-ink miniatures, woodblocks, and the newest record of each kind.

Geoff: "It needs to capture the flavor of the rest of the interface." "Also, we need good movement between the items. Some kind scrolling, so
it doesn't just jump." Kept the two-ink stamps, now with kraft, cream, outlines, and the printed shadow; dropped the woodblocks and real covers.
The page glides and one black plate slides in the index; opening a kind uses a view transition; reduced motion turns all of it off.

The plate holds a reversed copy of the index, so a line flips at its edge. One rAF clock moves page and plate. In WebKit a first trip stalled up
to 314 ms while covers decoded, then ran at 60 fps; the page now decodes them ahead. An earlier note blaming the SVG shadow filter was wrong.

Geoff on the stamps: "Yikes. That's terrible. Are any skills or other options we can bring into play to improve the process?" What was terrible:
"The icons." The page and the glide stay. The index and headers are type alone for now (stamps kept in `*.with-stamps.*`). Next: a page of
real references and free-to-use artwork for him to point at; no more drawings of Claude's own, and stills before anything is built.

Geoff: "The page is a whole is good." The type-alone index and headers are Claude's recommendation; the reference page is not built (Wikimedia
Commons rate-limited the search) and is only needed if he wants marks back.

Icon round (2026-12-23). Geoff: "It looks too generic without the icons." Then: "We need the icons, just much better options that tie in effecitly with dublate. The first set was too generic. The second was just ... odd." He is "not an artist", so outside readers judged the drawings, not him.
- Rule: each icon is dubplate's own mark, or an object already on the shelves, in the page's colors, with one physical thing changed per kind. Handwriting on a blank label means homemade. No lettering. Source: `v2/kinds.js`.
- A cold reader and an art director judged version 3: right for dubplate, with Mixes and Live odd. A second cold reader judged the redraw: Live's paper strip muddied it, Singles needed a wide 45 hole. Both changed. Live is now the shelf's own reel, scaled down; no outside reader has seen that last drawing.
- Two slanted strokes on a round label looked like the Spotify logo; one scrawl replaced them.
- Upright iPad (44 to 52rem): paired shelves put "Show all" under the name, because "Compilations" overflowed. `ptest.mjs` now also checks 704px.
- Mistake: `v2/icons.js` (the interface glyphs both pages share) was overwritten with no backup, then rebuilt from the same sources. Every route of both pages was checked for missing icons.
- Awaiting Geoff's verdict on the set.

Geoff on the icon set: "MUCH better." The icons are kept.
Geoff: "the rolling record animation seems odd", then "the reel-to-reel tape can turn, but probalby shouldn't roll." Cause: every record slid 8px and turned 50 degrees on hover, so a bare record or reel rolled off its own label, strip, and shadow. Rule now: what is in a sleeve slides straight out in 300 ms with no turn; what is bare turns in place, near 33 rpm, and stops looking as it started (record once around in 1.8 s with its handwriting, reel 240 degrees in 1.2 s, cassette hubs 180 in 0.9 s). Awaiting his verdict.
For the spec: the identity spec says the record "slides further out and turns", and that 300 ms is the only slide. Reconcile both. It also has the no-art die-cut sleeve slide its record out; the mockup leaves that sleeve still.

Geoff, 2026-12-23: "The reel-to-reel icon is a bit of a miss. It looks like a car emblem. Also, we need an "everthing option" so somebody can see their whole library." Then: "when we get to a "Show all" view, the only way I can find to get back to the summary view is by clicking on "Just added"." "That seems like a subtle but major interface miss." "I'm wondering if we can get a review to attempt to find other misses of that category."

Geoff, same turn: "This is less of a design issue, and more of an "interface logic" issue." So the review looks at logic (where am I, how did I get here, how do I get back, what does this control mean here), not looks.

Geoff, 2026-12-23: "Maybe live should look like an amp? That would make sense given the dubplate vibe." Live's index icon becomes an amp; the reel stays as the shelf object for a live tape.
Outcome, 2026-12-23: Live is a two-speaker amp stack (head with a cream knob panel and one red pilot light, cabinet with plain dark cones). Unlabelled drawings went to fresh readers, one each, all rough impressions: four red-centered speakers read as amp first, stove 35-40%; the sloped four-speaker cabinet read as a stove first; two speakers with a carrying handle, amp 60%, boombox 25-30%; one speaker with a cable, amp 60%, radio 25%, washing machine 10%; one speaker with a microphone, amp first, karaoke machine 30%; two plain speakers and no handle, amp 65-70% with every wrong guess still audio gear. Rule: red on a speaker reads as a burner, so red is only the pilot light.
Interface logic, 2026-12-23: "Everything" is in the index, and every "Show all" page has a "< Overview" way back. Three fresh reviewers (desktop, keyboard and screen reader, touch) looked for more of the same kind; LOGIC-PASS.md lists the 13 groups of fixes, all built. `v2/ltest.mjs`, run by `v2/lall.sh`, holds the 40 checks. Left out on purpose: a warning on leaving an unsaved form, highlighting a found song on its album page, and saying "a few of 74" in the overview's headings. The builder's menu gained the missing "Admin". `pages.js` and `builder.js` now carry edits that no edit script holds (`savePL()` on load, Admin), so change them directly and do not re-run the edit_logic chain. Awaiting Geoff's verdict.
Checks after the last icon and menu change, 2026-12-23: lall.sh 40 in each engine, pall.sh 132 in each, all.sh 64 in Chrome and 42 each in Firefox and WebKit, all passing. Throwaway sheets and review1/ deleted.
Geoff, 2026-12-23, on the amp and the way back: "Good, but the overview icon is a mess."
Geoff, same turn: "Any you need to replace the rotating car emblem logo." Read as the turning reel on the shelf (Open mic at the Sitzmark), the same three-spoke shape he rejected as the icon.
Overview icon: now one shelf holding two spines and a record facing out (`home` in kinds.js). The old one put six tiny objects where every other icon has one or two. Rejected: a crate of sleeves (reads as a drawer, goes black at night) and a crate with a record (same shape as Everything). Awaiting Geoff.
Live on the shelf, no cover: the reel is gone from the mockup. It is now the same amp as the icon, title handwritten on a strip of tape. It does not move; on hover or focus its pilot light comes on. Its speaker cloth is a fixed tan so the speakers show at night. Backups: *.before-shelf-amp.*, kinds.before-shelf.js. Pages 132, logic 40 in all three engines (run one suite at a time: both together overload the machine and time out). Awaiting Geoff.

Geoff, 2026-12-23: "now bring the playlist pages in line with the library. And are you going to be able to do the handwring on each item?" No complaint about the redrawn Overview icon or the shelf amp.

Geoff, 2026-12-23, mid-turn: "Also, I'm note sure about the overview vs everthing icon. They look a little to similar." Joins the playlist round: the two icons must differ in silhouette, not in detail.

Geoff, 2026-12-23: "Let me know if I should just continue to give you items as I find them." Answer: yes; small ones join the round in hand, a change to something approved is checked with him first.
Geoff, 2026-12-23: "The actual album detail page needs a round of design, and when there's a disc 1 and a disc 2 (for example, London Calling), those should be obvious. Also the top level nav needs attention. For example, what is the difference between Library and Your albums. And why "Your albums" and not "Your compilations", "Your singles", etc."
Round in hand: playlist pages as shelf objects (plan shown to Geoff), Everything icon = crate (v2/pli.mjs draws it), album page redesign with discs, top nav. Backups are *.before-playlists.*
Geoff, 2026-12-23, mid-turn: "Is Library the library for everybody?" (yes) "That should have been caught in the iterface logic sweep." "And why is App passwords in the primary nav?" Agreed on both. Why missed: the reviewers were told to test moving inside pages, and the header was treated as given. A fresh Opus reader is sweeping the whole app's structure and names.
Nav ruling (mine, for his look): places = Library, Playlists. Add music is an action, so a button. App passwords and Sign out go under the member's name. "Your albums" goes: "added by you" crosses every kind, so it is a who switch on the library, and notes are written on the album page.
Discs: his London Calling files are one CD, 19 songs, DISCTOTAL=1; the 1979 LP was two records.
Geoff, 2026-12-23, mid-turn: "That also should have been caught." (App passwords in the main nav.) "And let me know if we should be working in a fresh session at any point." Told him: yes, right after this round. "If you put together a full interface mockup, I could probably find plenty of issues." Agreed: the fresh session's first job is every page of the app, shipped and coming, clickable in one mockup, with no stub links.
Geoff, same: "And I expect they're cheaper to find now than later." Agreed.

Structure review (fresh Opus reader, 2026-12-23), adopted for the mockup unless Geoff objects:
- Top bar: Library, Playlists, Add music (a button), Admin menu (Members, Genres, Covers and photos, Streaming, Server settings), and the member's name (Connect a music app, Dark theme, Sign out). "Your albums" becomes the library's "Added by" filter plus a "Music you added" link on Add music; notes move to the album page.
- "App passwords" becomes "Connect a music app" and always shows the server address and username. Nothing a member browses says that playing happens in a separate app.
- For the full mockup: "Songs" counts only loose songs and misleads; no way to browse by artist, and search never returns an artist; Favorites are buried in Filters; "Unlisted music" in the upload copy names a section that does not exist; a finished upload has no link to its album; Listening volume reads as loudness, so "Streaming"; settings appear twice (own page and raw key in Server settings); wordmark, site root and Continue should go to Library; the error page offers only sign-in.
- Shipped faults, to file in BACKLOG whatever happens to the design: the listening-volume warning email names the wrong page (internal/volume/notice.go); an admin cannot make a current member an admin on the web (record 0070).
- Risks: uploads needing attention are seen today because members land on Add music, so the button needs a count; me.svelte.ts keeps only the admin flag, not the name; /albums and /app-passwords need redirects.

Round outcome, 2026-12-23 (playlist pages, album page with discs, top bar, Everything icon): built and tested. A fresh Opus reader found 16 faults in the first version and all are fixed. The ones that changed a rule:
- "Library" and the wordmark always open the plain overview. This replaces LOGIC-PASS P2's "Library restores last library view": a member who had filtered got a filtered page from a link that says Library. Back still restores the filtered view.
- Album and artist pages carry the way back above the same double rule as the library, so the index starts at the same height on every library page (227px at 1440).
- Touch has no hover, so boxes appear after "Select songs" and "Done" puts them away. With a mouse they appear on hover.
- A page redraw keeps what is typed in an open form.
- "Music you added" is a named view (`#library/all?by=Geoff`), linked from Add music.
Checks, one suite at a time: rall.sh 18 Chromium, 15 Firefox, 18 WebKit; nall.sh 62 each; pall.sh 138 each; lall.sh 40 each; all.sh 64 Chromium, 42 Firefox, 42 WebKit. No real iPhone, iPad or screen reader has been used.
Filed: dubplate BACKLOG #463 (warning email names the wrong page) and #464 (no way to make a member an admin on the web).
All of it awaits Geoff's verdict.

Geoff, 2026-12-23: "The everything icon is much better, but seems just a smidge too large relative to the others." The crate is now drawn at 90 percent (36.6 x 34.6 px down to 33 x 31.1 in a 40 px slot), same keyline weight, because it fills its square and a record does not. 84 percent was tried and looked shrunken. Checked in light, night, phone and the page heading; `pall.sh` 138 in each engine. The drawing is accepted; the new size awaits his look. Undo: `kinds.before-crate-size.js`.

Geoff, 2026-12-23: "Also the purchase links should have the correct icons for the organizations. (But in the correct style.)", then "Currect style for the dubplate interface, that is." Each store link carries the store's real logo in one color, the page's ink, at 20 px beside its written name (`v2/stores.js`). Bandcamp, iTunes and Amazon have logos. A store with no trustworthy drawing keeps the shopping bag, and the artist's website keeps the globe. Qobuz is on the bag: neither Font Awesome nor Simple Icons has it, and its own press kit (community.qobuz.com/press) has not been downloaded. For the library spec: choose the logo by the link's host, never redraw or tint part of a logo, and settle each drawing's source and license. Simple Icons 16.41.0 (CC0) has Bandcamp, Beatport, Discogs, iTunes and Apple Music, and lacks Amazon and Qobuz.

Geoff, 2026-12-23: "Artist website should get top billing, and then sorted by which organization will pay the artist the most. (The answer to that will obviously require a litttle bit of research.", "Yes, we need the Qobuz logo.", "The itunes icon didn't work very well. Maybe invert?" One round on "Support the artist":
- Order: the artist's website, Bandcamp, Qobuz, iTunes, Amazon. `STORE_ORDER` in `v2/stores.js` is its only home. This supersedes the order paragraph in `docs/specs/2026-09-25-group-scale-principles-design.md`, "Money points toward buying"; the library spec's task edits that living reference.
- Links are stacked one to a row (`.outlets`), because wrapped buttons hid the ranking.
- Figures, share of a sale reaching the artist or label. Bandcamp: average 82%, its own claim (bandcamp.com/artists); fee 15% digital, 10% physical, plus processing (get.bandcamp.help article 23020665520663). Qobuz: about 70%, but Unstream's source for the download figure is a Reddit comment (unstream.stream/faq), so weak. iTunes: about 70%, from 2015-era reports and an old TuneCore page; dated. The two tie; Qobuz goes first for lossless files, which is Claude's call. Amazon: no published figure, so last. A signed artist gets only their contract's share of any of these.
- For the spec, other hosts: Subvert 97%, Ampwall 92-95%, Mirlo 86-90%, Jam.coop 82-85% (all Unstream) sort by figure beside Bandcamp; Beatport about 55-70% (Unstream, wide) after iTunes; no figure (7digital, HDtracks, Juno, Boomkat, Bleep) after those, by name; Discogs last, mostly resale. An artist's own shop on another host (Big Cartel) ranks with the website. Open: where mail-order links sort, since a physical sale pays differently.
- Logos: Qobuz's "qbz" letters are the outline in play.qobuz.com/favicon.svg, without its tile. The press-kit Drive folder needs a Google sign-in, so its usage terms are unread; the spec settles them. iTunes is now the ring and note from the logo's own outlines, without the solid square.
Checked in light, night, 390 px and full page; `pall.sh` 138 in each engine. Awaits his look. Undo: `pages.before-store-order.js`, `pages.before-store-order.css`, `stores.before-order.js`.

Geoff, 2026-12-23, mid-turn (during the motion and hover review): "Another issues: the right site of the top bar has add music, and light-dark switch, and account menu, and then and admin dropdown. They all seem somewhat randomly scattered around. UI/UX should never be haphazord. All placement needs to be considered."
Also this round, before it: "We'll also need a consistance review for motion, mouseover effect, etc, so make sure there's consistant logic an standards applied accross the entire interface."
Geoff, same turn: "For example, where on the the page *should* add music be?" "My guess would be the sidebar, but there are probably UI/UX design rules that would back particular placements of these items."
Geoff, same turn: "Can you pull up the current mockup again?" Opened the slate and the library.
Geoff, 2026-12-23, mid-turn: "The amin items could probably go in the user menu for a person who is an admin." "Just to clean up the interface." "But that menu would need to be well-organized." This replaces the plan of Admin as a third place in the bar.
Geoff, 2026-12-23, mid-turn: "Also, I'm wondering if the top menu shoud be Your music, Wright Family, <additional Library(s)>, Playlists"
Geoff, 2026-12-23, mid-turn, on several libraries in the top menu, told that the server already has "collections" with group or private visibility: "That is what I'm describing." "And the interface will need to handle the process of adding my music to a collection, including the approval of the collection owner."
Geoff, 2026-12-23, mid-turn: "And it's not just albums. Any music can move to a collection." So the add-to-a-library action sits on every kind, single songs and selections of songs included, never on albums alone.

### Round of 2026-12-23/24, built and waiting for his verdict

His notes this round, quoted. Supporters: "Also the "Rob bought bought the download" doesn't work, because you don't buy a download. Also, the supporters interface needs substantially reconsidered. I'm not sure what, but you can explore a variety of directions. The "I bought this" button also needs some design and better placement on the page." "The supporters could be smaller, but placed closer to the album, even abover the support the artist buttons." Logos: "The logos for itunews and qobuz are way too light. The circle aorund the note may be too much at that size." "THe artit's website and bandcamp logos both look good. They other icons should take a similar style." "The suppor the artist icons just need to have similar weight." "They don't all need to be round." Icons: "The mixes and demos icons are too similar to one another." Facts: "the area that contains format, date, genre, "Added by Rob", 26 songs on 2 discs, etc. needs more thoughtful design so it feels more cohesive as a section, and better integrated into the broader design." Motion: "We'll also need a consistance review for motion, mouseover effect, etc, so make sure there's consistant logic an standards applied accross the entire interface."

- Slate: `v2/supporters.html#album/c6ef8cb5` (supporters `d=now|a|b|c|d`, facts `f=now|head|cred|stick`). Recommended and default: B "Under the cover" with the Header. The live album page changes only after his yes.
- Bar: one row; libraries, Playlists, then the name menu (Music, Settings, Run the server, Sign out). Rule: a control sits next to what it acts on, and the bar holds only what is the same on every page. Add music is in the library's heading. `?add=side` shows his sidebar guess.
- Libraries (`v2/libs.js`): Your music, Wright Family, Cabin tapes, Tomas's DJ sets. "Add to a library" is on every kind and on single songs; the owner approves or declines at `#waiting` ("Approvals"); settings choose who sees and who adds.
- Motion and hover grammar: `v2/states.css`. Measured on 183 controls. Muted text over the 8 percent tint is 7.1:1 by day and 7.9:1 at night.
- Open forks for him: is owner approval on by default; does every member get "Your music".
- Spec amendments owed: hover 6 to 8 percent; the "only other motion" sentence; W9.3's 150-250 ms against the 300 ms record slide; the theme switch's place; the one-row header; admin items in the name menu; libraries in the bar and the phone switcher; "don't mint a collection per member"; a verb for contributing any music (songs included) from one collection to another with approval; what a move loses; private libraries are never hidden from the admin, so "Only you can see it" needs care; #329 excludes iTunes while the mockup shows it; store usage terms are unread.
- App backlog owed: `.site-header` hover outside `(hover: hover)`; flat toggles that press like raised buttons; `bought: 'Paid download'` in `web/src/lib/copy/upload.ts`.
- Copy review 2026-12-24, all 12 findings taken except one part: `accept` still ignores a sender's unticked "Keep a copy" (mockup only).
- Open from an earlier copy review: the album page's "Edit" sits after kind, year and genre but does not change the year; "DBP-0017, FLAC 16/44.1" is unlabeled on purpose per the identity spec.
- Fixed: the index's black tab sat off its line in Safari.
- Checks 2026-12-24: every mockup suite passes in Chrome, Firefox and Safari engines. No real iPhone, iPad or screen reader used.
Geoff, 2026-12-24, on the album-page slate: "Credits for the header." Ruling: the facts area is the Credits version, not the Header I recommended. He named no change to direction B, so it stays.
Geoff, 2026-12-24, mid-turn: "For supporters, the store list looks good, altough of we had five people buy from the same source that might be an issue".

Built 2026-12-24: the album page (pages.js, pages.css) carries Credits for the facts and the Store list for buyers. One list holds the artist's website, the stores in payout order, and "Bought another way". A row names up to three buyers. From four on it shows two marks and "+N", and "Bought by Mara, Ana, and 3 others" opens the full list, so the row keeps one height. "I bought this" sits under the list, and the pick moves your mark to that row. Sample crowd: album f1483df7, five Bandcamp buyers. A plain "download" has no store, so the samples count it as Bandcamp; the spec needs a rule. Checks: pall 155, nall 62, rall 19/15/19, lall 40, sall 119 a browser, flow 22. The slate (supporters.html) still shows every version from the .before-cred copies.
Open for Geoff: does every member get a "Your music" library; is owner approval on by default.
Geoff, 2026-12-24: "The new header line looks good, but we should probably add back a dark/light toggle (unless that's bad UI for some reason)".
Geoff, 2026-12-24, mid-turn: "Also, what happens to the top bar if we have a larger number of collections (say 10, as a large outer-bound)".
Geoff, 2026-12-24, mid-turn: "For the currently collection, the line underneath the title should be a description of the collection that somebody enters when they create it. (The personal one can just be something like: "Geoff's personal music collection."

Built, 2026-12-24, for the three messages above. (1) The light/dark switch is an icon in the header beside the name, and out of the name menu. (2) Many libraries: Your music, the group's library, and Playlists always keep tabs. One or two more get tabs if they fit; with more, all of them go in one "More libraries" menu, alphabetical, and its button takes the current library's name and the red bar. Phones keep the single library menu. (3) The line under a library's title is the owner's description, plain text, 140 characters at most, edited in Library settings; empty shows nothing. Your music starts with "<name>'s personal music collection." Who can see it and who approves are no longer in that line: settings says so to the owner, "Add to a library" to a member. Save and Add stay in reach in long dialogs. Checks: nall 195 in each engine after the last edit; pall 155, lall 40, rall 19/15/19, sall 119, flow 22, run before one last change to the dialogs' button row. "waiting is named" failed once in Safari's engine and passed on the next run; cause not looked into. No real phone or iPad.

Geoff, 2026-12-24, on "Should every member get their own 'Your music' library?": "Yes. Also, people will frequently just want to browse through their own music. I'm surprised the spec advises against it, since that seems like a core function." RULED: every member gets a "Your music" library.

Geoff, 2026-12-24, on making an album in two libraries behave as one: "That might not make sense in terms of staring an album. I might star an album in context of a family library, but not in a collection a share with a group of friends with different taste."

Geoff, 2026-12-24: "Also, a subsonic app should connect to a collection rather than a server."

Geoff, 2026-12-24, mid-turn, a goal for the full mockup: "One other goal for the prototype: Any truly great interface has consistant internal design and logic across all elements of the interface. Since so far we've create the interface on a piece-by-piece basis, this is our opporunity to consider all elements wholisticly and make sure the the UI/UX is truely unified." Taken as: SYSTEM.md holds one set of rules for every page; new pages are built to it, every existing page is checked against it, and a change to something he approved goes to him first.
Geoff, 2026-12-24, mid-turn, on SYSTEM.md's rules: "The CSS should refect this." Taken as: one shared stylesheet, `v2/system.css`, holds one class for each rule, and pages stop setting their own spacing, type, and panels.

## 2026-12-24, second half: gaps, words, and one shared row

Built since the last entry, none of it seen by Geoff yet:

- **Gaps.** Every upload, picture, note, and decision state the shipped app has and the mockup lacked; the page "Every message", which holds the rare ones; `playlists?s=none`; `covers?s=updating`; `shares?s=older`; two emails (`pausedadmin`, `stuck`); an admin can edit any album's note; one album in a batch can have its own source.
- **Waiting on you.** `offer` (June offers Cabin tapes) and `stuck` (a stopped add, #358). The way out of a stuck add is "Don't add it", the same words and the same result as in the decision panel. It was "Send it back", which read like "Hand it back" and did something else.
- **Libraries.** An admin sees Library settings on every library. A new owner takes over at once when an admin changes it, and must accept when a member offers it.
- **Search.** Up to four artist rows above the shelves; "Search this library" and "Search every library".
- **Other.** "Add a link" under "I bought this"; `stale` states on settings, library, and builder; "Stop editing" on someone else's playlist; sharing one song; a two-disc shared album; the bar's fit at narrow widths.
- **The row rule.** A row with a long explanation (over 80 characters) and two actions puts the actions under the words. `row()` decides it. The audit now fails a row whose words are squeezed under 130px: a longer button label had crushed an album's name on a phone, and no check saw it.
- **Upload rows.** "Choose a different source" and "Remove" sit behind the dots, as they do in the shipped uploader.

Copy review (17 findings): 14 taken, some reworded; every shipped line that changes is in `copy-changes.js`. Not taken:

- "If nothing changes by December 31": it's in the decision queue's approved wording.
- "dubplate saves the images it uses" beside Deezer's and Spotify's terms: a true-or-false claim about each source, so it goes to the Covers and photos spec, not a wording pass.
- "Change where it came from" for the source button: the shipped label already exists.

Test note: `ntest.mjs` opens at most 16 pages at once. All at once passed the container's 2,048-process limit and crashed WebKit.

**2026-12-24, last additions before Geoff's pass.** Pixel sizes and photo credits under picture choices; one new artist whose photo was found; an artist page while its photo is looked for; who may change a cover; too-long album and song names; an album's source as its own "From" fact; the name MusicBrainz gave a matched upload; the "An admin was removed" email. Picture captions now align at the top. Verdicts are merged in `COVERAGE.md`. Chrome, Firefox, and Safari pass `nall.sh` and `pall.sh`; the click-through flows were rerun in Chrome and Firefox, not Safari. Open: `#smart/new` has two solid red buttons at 390px, against SYSTEM.md's one-red rule.

**2026-12-24, Geoff's pass, note 1.** "The top-right corner looks a bit messy when there are queued items." Two red shapes competed. The account mark is now a quiet outline, the count sits on its corner, and counts are round in the bar and the menu. Verdict: waiting.

**Note 2, same pass.** "The selected item needs to be more obvious", then "Consider the various options for achiving that goal that would look good in contex." Four on `v2/bar-options.html`, live with `?bar=tab|kraft|block|line`; the divider tab is the default and the pick. Dropped: a red tab (competes with the count and Add music), a larger name (moves its neighbors). In every option a menu's current row is filled like the index instead of carrying a red edge, which means failed elsewhere, and your name is marked when you're on one of its pages. Verdict: "How about 4, but perhaps with the whole area underneath the collection darkened as well. (Effectively a rectangel where the button is the red line.)" Built in `layer.css` as the only treatment, and the option files are gone. Black in both themes; a lighter rectangle at night was tried and left out, because a lighter tint already means hover. In the app the black needs a theme token.

**iTunes and Amazon.** He asked how they treat artists. Told him: iTunes about 70% (no current Apple statement found), Amazon 60 to 70% (one distributor's estimate), neither lossless as far as found. Recommended dropping both as places to buy and keeping both as answers to "How did you buy it?". Verdict: waiting.

**Note 3, same pass.** "Some of the verbiage reads a bit "AI". Here's an example: Playlists you make here also appear in your music app." and "We *definitely* don't want anything to read like a product tour or marketing copy." Cause: SYSTEM.md's rule that every place gets one sentence. The rule is gone; its replacement is under Words and Pages. Lines cut or shortened on every page, in empty states, emails, and sample text. Shipped lines the spec must change: `COVERS_INTRO`, `TERMS_INTRO` (deleted), `SETUP_PURPOSES`, `unfinishedMore`, `unavailableMore`, `slowMore` (all in `copy-changes.js`).

**Note 4, same pass.** "look at the overview page. The underlined sections don't look great. We obvioulsy need some way to visually distingish the section, but ideally something better that still fits well in the dubplate visual idiom." Four on `v2/sect-options.html`, live with `?sect=shelf|card|strip|open` (`sect-options.css`): a shelf the records stand on, a cardboard divider, a printed strip, no line. The shelf is the default and the pick: the line becomes an object, and shelves side by side share one height. If kept, Playlists takes it too and the CSS moves into `pages.css`. Verdict: waiting.

Geoff, on Note 4: "Can you show examples when two sections fit on the same line?" Added to `sect-options.html` as "Sections side by side" under each option (desktop, tablet, dark). The divider needed a fix: on a tablet "Show all" now goes under its line. Verdict: waiting.

**Notes 5 to 12, same pass, 2026-12-24.**
- Sections: "The printed strip is probably the best of the bunch, but in the current iteration, the strip is too visually heavy. We don't want it to distract overly from the content." Now a pale tint, no outline, no shadow. The four-option page is deleted. Verdict: waiting.
- Buying: "Only lossless for digital downloads. However, consider sources of phyicsal records and CDs."; "And we'll need a link/description for independet record store."; "If there are one or two majors we can inlcude them. The rest the user can add, with a name and link to for each."; "Dubplate is for the "collector" audience primarily, so consider where they source their records." Built: "Support the artist" (artist's site, Bandcamp, Qobuz) and "Records and CDs" (Discogs, then the group's stores). They are separate because a used copy pays the artist nothing. Rough Trade was the earlier pick and lost to the collector note. Verdict: waiting.
- Order: favorites drag like a playlist. Private to each member. Whether a music app follows the order is unchecked.
- Builder: "narrow by media type" read as format (vinyl, cassette, CD). "Goes with this playlist" deleted: no suggestions engine. "New songs go here" deleted with the insertion point behind it.
- Bug, mine: removing the suggestions left a dead variable, so any search or filter in the builder threw and kept the old list. Fixed the same day; `flows2.mjs` now covers it.
- Motion: every kind of icon and object moves, by pointer and by keyboard focus; `flows2.mjs` checks each.
- Motion, narrowed the same day. Geoff: "we don't want to over-animate, so consider carefully when the mouseover animations should occur" and, on the Songs stack, "all three records coming out at the same time is too much." Now only covers you can open move, after a 120 ms rest, by 4px or 20 degrees, in 300 ms, one part each. Icons and headings never move, which still meets "animations for all of them" by treating every icon alike. The shine on bare icons is gone.
- Bug, mine: the short "All 9" label dropped the space in "Show all 9". Fixed; `ptest.mjs` now reads the text on screen.

## 2026-12-24, third part: playlists move into libraries

Built, none of it judged by Geoff yet. His words first, then what was drawn.

- "Same issue for compilations": only the front record slides.
- "a record doesn't represent a playlist well. / A tape is a better icon. / When you consider what a playlist acutually is.": a playlist is a cassette with its covers and a handwritten label, on shelves and on its page, and the icon is a tape.
- "The independent record store icon could be better.": a record hanging from a bracket, as a shop sign.
- "Playlists reads as another collection. Ulitimately, playlists should belong to collections, where the contributers are the people who use that collections.": Playlists leaves the top bar and becomes a section of each library. A playlist belongs to one library and holds only its songs. Everyone who uses the library can add, remove, and reorder songs, and change a smart playlist's rules. Whoever started it, and the library's owner, can also rename or delete it. Anyone can make a copy, which stays in that library. The sharing panel is gone. Private playlists live in Your music. Deleting a library deletes its playlists.
- "I'm guessing that tapes aren't really a music form that are likely to end up the the libray, so we could potentially use that spot for playlists. / Correct me if you think that's wrong.": agreed. Tapes was the only index row named for a format. A cassette goes under its kind, and the Cassettes filter finds it.
- "the default order should be overview, everything, playlists, albums.": then EPs, Singles, Live, Compilations, Mixes, Demos, Spoken word, Songs. Just added stays first on the Overview page.
- "for each collection, a user should be able to re-order the formats (Overview and Everthing stay on top) and select a default view.": Arrange, at the foot of the index. "Default view" was read as the page a library opens on. Each person's order and start page are theirs alone, for that library.
- Fixed on the way: Overview rows always fill their width in any order; deleting the library you are in no longer stops the page; New playlist is outlined, because Add music is the page's red button; the mockup's member view (`?as=member`) now lasts from page to page until `?as=admin`.
- Checks, all passing: `pall` (155), `nall` (197), `lall` (40), `rall`, and `all` (the builder) in three browsers; `flow`; both drag scripts; and `flows2.mjs` in Chromium at 1200 and 390, Firefox at 1200, and WebKit at 390. `audit.mjs 390` reports only known stubs and two solid red buttons on some pages. `sall.sh` fails, because it tests the old buyers comparison (`supporters.html`), which stopped loading when shared scripts changed.

Effects on the specs: a record must replace 0092 (owner and named editors). BACKLOG #431 and #447 fall away, #432 changes, and a playlist never spans two libraries, so a music app never has to hide songs from one.

Geoff's answers, 2026-12-24, to three questions. (1) Private playlists made from a shared library's music, drawn as no: "Yes", they are needed. (2) Discogs as a built-in source: "Yes." (3) Is the strip light enough: "I think so, but the next reviewer can consider the question and any other possible design improvments for the strip." Nothing was redrawn; `ROUND-2.md` carries all three.

## 2026-12-24, fourth part: round 2

All six passes of `ROUND-2.md` are done. Geoff hasn't given a verdict yet.

- Removed: seven stylesheets became `system.css` and `library.css`. Dead code, the old comparison page and its suite, and earlier rounds' backups are gone. One-off picture scripts moved to `old-scripts/`; they expect to run from `v2`.
- Added: private playlists in a shared library ("Who can see it" in Edit details); Add music in a new, empty library; a new connection shows in the list at once; arrow keys in every menu; the strip on an album's discs; "N to approve" on the library's line.
- Fixed: the top bar folded at widths where it fit; Playlists scrolled sideways; adding a member stopped the page; focus and scroll position were lost after closing boxes; messages weren't spoken inside a dialog; stacked tables lost their roles.
- Decided by Claude: the strip marks one shelf among several, so a page with one kind has none. Favorite albums are a grid with a sort menu, never hand-ordered. The current place in the bar at night is clear enough (name contrast 16.6 against 7.7 for the others; the red line is 3.47).
- Waiting for Geoff: suggestions 1 to 7 on `round-2/index.html`; the night strip; and the two questions in `HANDOVER.md` "Open for Geoff".
- Checks on the finished mockup, each suite in Chromium, Firefox, and WebKit: `r2all` (688), `pall` (155), `nall` (197), `lall` (40), `rall` (19, 15, 19), and `all` (64, 42, 42) pass. `lall` failed once while `nall` ran beside it, because one check counted songs before the page had drawn; it waits now. `flow.mjs`, `flows2.mjs` (Chromium at 1200 and 390, Firefox at 1200, WebKit at 390), and `audit.mjs` at 390 and 1200 passed before the last two edits, which were an edge on upload covers and one check's wording. Four checks in `r2test.mjs` were never seen to fail. Not tried on a real phone, tablet, or screen reader.

## 2026-12-24, fifth part: Geoff's answers to round 2

- Suggestions: "2-7 are fine. Tell me more about 1.", then "build the single player with songs playing on". All seven are built. Number 3 removes the link back to Overview that he had settled earlier.
- "One other item: each collection needs to give a user the info needed to sign up a opensubsonic client." Each library's page has "Connect a music app", with the address, the username, and a new connection for that library. The page never says "collection".
- "I'm guessing loose songs from in incomplete album? (As opposed to a single.) If so, they should probably indicate what album they're from." An incomplete album stays on the Albums shelf with its missing tracks listed (record 0078). A loose song was added by itself. It now names its album when its tags do. The server drops that name today: BACKLOG #467.
- "Also, a user should be able to select a light mode default, a dark mode default, or whether to follow the system settings." The header icon opens Light, Dark, Match device.
- "The independent record store icon still isn't working. You can give me four or five good suggestions." Claude first drew five. "These look like icons you're drawing." "That's exactly your greatest talent." Then five from professional sets (`round-2/store-icon.html`), and: "One of the remix store icons would probably work." "Adapted to fit in nicely with the existing icons." Built: `store-2-fill`, 216 units wide, 24-unit lines, rounded corners. It covers 43.1 percent of its square; the outlined one covered 31.2, too light beside the logos.
- Claude's fix: the loose songs on Overview cut album names short from 704 to 1280 wide, so they take two lines at every width.
- Checks after the last edit, in Chromium, Firefox, and WebKit: `pall` 155, `s3all` 90, `r2all` 693, `nall` 197, `lall` 40, `rall` 19/15/19, and `all` 64/42/42, all passed. Not tried on a real phone, tablet, or screen reader.
- Two of those suites first failed. Page loads timed out while suites ran side by side, and passed when each ran alone. `test.mjs` "range" counted the selected songs before the page had drawn them, so it now waits up to a second. The page itself was right in 30 of 30 tries.

## 2026-12-24, sixth part: what each kind of upload means

- "So I guess I don't understand the difference between a single, a loose song, and a song on an incomplete album." Explained in the terminal. Then: "I understand that now. But it occurs to me that the interface should be a little better at self-documenting." "I'm not sure where to put that info." "New users should be able to find it, but they really only need to have the question answered once." "Maybe just on the intake portion of the tool?"
- Built on Add music alone. The three choices now answer the question, "Separate songs" became "Loose songs", the empty page's list names the kinds, and an album refused for missing tracks points at loose songs.
- Claude's calls: the mockup's server now has "Accept albums with tracks missing" turned on, because its library already shows an incomplete album. The shipped default stays off (record 0078). With it off, the first choice says "with all its tracks". That setting gained a line of help text.
- Checks: ten new ones in `s3test.mjs` were seen to fail on the copy from before the change. One more, that the library's pages don't repeat the wording, has only been seen to pass.

## 2026-12-24, seventh part: what the server accepts

- "This is terrible writing: MP3s and other kinds of music file don't go in. It's also objectively not true, since admin can control what formats and quality of music users can upload."
- The line is gone. Add music now takes the format, lowest quality, largest album, and most files from the server settings, on the intro, the iPhone page, the list, and the refusals. The rule is in `SYSTEM.md`.
- "Goes in", "adds here", and "approves what goes in" had the same fault in other places. They now read "Added right away", "Only Tomas can add music", and "June approves it first".
- Claude's call: Server settings lists "Formats members can upload" under "Set on the server", because the shipped server reads it from its environment file (`DUBPLATE_INTAKE_FORMAT_ALLOWLIST`). It can hold only `flac` until 1.0 adds other formats (BACKLOG #95). A library's narrower list (#190) isn't drawn.
- Every suite passed in the three engines after the change, run one after another.

## 2026-12-24, eighth part: the three open questions

- "1. It looks fine. 2. Yes, I think so. 3. Like everthing else, starts belong to collections. It might be logical to start an artist in one context, but not another."
- The strip stays at 9% at night. The owner's approval is on by default, as the mockup has it.
- Stars are per library in the mockup now, for artists, albums, and songs. Favorites gained a Favorite artists section. An artist page shows one library's albums and star, with "Also in" links to the same artist elsewhere.
- Views across libraries name the library on each item. In the list's table it sits under the title, because a column of its own pushed the table past its frame.
- An older fault fixed on the way: near 1300 pixels wide the table ran 25 pixels past its frame. It now waits for more room, and the narrower list shows until then.
- Every suite passed in the three engines. Two of them time out when they share the computer with r2all, so run those alone.

## 2026-12-25: the mockup is the reference for the specs

- "Note that we now have a good UI mockup for reference. That should help clarify requirements. A few items to consider: We want the design to feel unified, and the CSS should be exceptionally clean and well organized. As always, we want to lean heavily on DaisyUI and avoid hand-rolling UI compoenets unless it's necessary."
- Added the same day: "That's not to say that we need to be slavishly devoted to the mockup as a spec. When you find ways in which the existing spec and mockup contradict one another, you can ask for clarification." Then: "The mockup should _probably_ win." and "But we can still look for ways to refine and improve both the UI/UX and all the language." Taken as: the mockup is the default where it and a spec disagree. A contradiction goes to Geoff as a question when there is a real reason to doubt the mockup. Each spec also looks for a better flow or better words than the mockup has, and lists what it would change.
- Taken as, for the decision queue: its server tasks are checked against `#waiting`, `#report`, and the `#add` states an admin's decision reaches, so the server supplies every fact and action those screens show. Its web tasks wait for the shared styles.
- Taken as, for library groundwork: the shared styles come before any new page. The app's shared layer, `web/src/lib/styles/components.css`, is reorganized to one class for each part in `SYSTEM.md`, in that order, and rules that daisyUI already covers are deleted. `REFACTORS.md` is the starting list. The spec names each part's daisyUI component, and gives the reason wherever it uses none.
