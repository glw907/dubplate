# Notes for the library specs

What Geoff settled, and the facts in the code that each spec has to deal with. Collected 2026-12-23 to 2026-12-25,
while the mockup was drawn. `RULINGS.md` has his words in full, and `SYSTEM.md` has the design rules.

## Settled by Geoff

- The playlist builder's structure.
- The library page: the index at the left, grouped by type, artist A to Z, no month headings. The index is the way back from "Show all"; the separate link is gone (suggestion 3).
- The icon set, the amp for Live, and the crate for Everything.
- The top bar: Your music, the group's library, other libraries. Playlists is not in it. Admin items sit in the menu under the name. The theme icon beside the name opens a menu: Light, Dark, Match device.
- The album page's Credits and Store list. Geoff has not commented on the rebuilt crowd rule.
- Every member has a "Your music" library, stars belong to one library, and a music app connects to one library. The sections below hold each.
- Any music can go to another library, single songs included, with the owner's approval.

- dubplate is primarily for collectors. No project document says so yet; the spec must.
- No suggestions engine. "Goes with this playlist" is deleted from the builder. `IDEAS.md` "What the group has on repeat" sits close to this; ask before drawing it.
- Overview sections use the printed strip, made lighter than the first version.
- Download links only to lossless stores: iTunes and Amazon are out as places to buy, and stay as answers to "How did you buy it?".
- One or two major sources of records and CDs are built in. The rest are added by hand, each with a name, a link, and a description.
- Plus adds a song at the end of a playlist; a dragged song goes where it is dropped. Favorites can be dragged into order too.
- The builder's song search filters by format.
- If one icon type moves, all of them do, and movement is restrained. Only one record slides from a stack or a compilation.
- Playlists belong to a library, and the people who use that library are the contributors. This replaces the older playlist notes in `COVERAGE.md`.
- A person can keep a playlist made from a shared library's music to themselves. Drawn: "Who can see it" in Edit details. The rules are in `SYSTEM.md`, "Playlists".
- Discogs is a built-in source. This reverses `BACKLOG.md` #329's exclusion of its marketplace, for the collector audience.
- The section strip stays as it is at night, a 9% tint. Geoff: "It looks fine."
- A library owner's approval is on by default. Geoff: "Yes, I think so." The configuration-homes spec has it off, so the library spec changes it.
- Every star belongs to one library, an artist's included. Geoff: "Like everthing else, starts belong to collections. It might be logical to start an artist in one context, but not another." Built in the mockup for artists, albums, and songs.
- The index's default order is Overview, Everything, Playlists, Albums, then the rest. There is no Tapes row.
- Each person can reorder a library's index, with Overview and Everything on top, and choose its default view.
- A playlist is a tape, never a record.
- What separates an album, a single, and a loose song is explained on Add music alone. Geoff: "Maybe just on the intake portion of the tool?" The specs carry the name "Loose songs" into the shipped upload page, which says "Separate tracks" (`web/src/lib/copy/upload.ts`, `deck.ts`), and its first choice needs to know the "Accept albums with tracks missing" setting.

- Any page that states a format, a quality, or a size limit reads it from the server settings. Geoff: "admin can control what formats and quality of music users can upload." The shipped upload page fixes them in its copy (BACKLOG #469).

## Work the specs still owe

- Three specs: groundwork (kinds, formats, genres, original year, discs and sides, what music apps receive), library pages, and playlists. `REFACTORS.md` holds the CSS work and what the build must keep.
- The specs must amend the visual identity spec on motion and on where Permanent Marker is allowed (line 162 permits one place), ship that font, and say what happens to letters it lacks: Polish, Czech, Turkish, Cyrillic, Greek, and Japanese.
- Open: how a loose song reaches a music app. Today it goes as an album of one track, named for the song, so the album in its tags is lost (`internal/intake/admit.go:685`, BACKLOG #467). The mockup shows that album.
- Theme: the choice is a cookie per browser today. The spec decides whether it follows the account.
- The shared player: an iPhone may refuse to start the next song without a tap. Test on a real one. A full web player stays a non-goal (BACKLOG #93).
- From the older note: refresh the decision-queue draft (branch `worktree-agent-ac9ef4aa781d93479`), slice 8's scope, and disk space on orpheus.

## Facts for the specs

- **Spec amendments owed** are listed in `RULINGS.md` under "Round of 2026-12-23/24": hover tint, the "only other motion" sentence, W9.3's timing, the one-row header, and libraries in the bar.
- **Contributing from your library to another, with approval,** has no verb in any spec. A move mints a new album id and loses stars, playlist entries, and history; a copy links the files. A private library is never hidden from the admin, so "Only you can see it" needs care.
- **Buy links:** BACKLOG #329's store order leaves out iTunes, 7digital, and Discogs, and the mockup shows iTunes and Amazon as samples. The stores' logo terms are unread. The Qobuz logo came from its public web player.
- **The catalog:** `albums` has no kind or format column. `internal/catalog/browse.go:146` sorts an artist's albums with a missing year as 0. Record 0075 refuses a second copy of a release within one collection.
- **MusicBrainz genres:** the names are CC0, but users' genre assignments are CC BY-NC-SA. Look them up per album and never bundle them.
- **Covers in music apps:** `getCoverArt` (`internal/subsonic/art.go`) answers one shared placeholder for anything without a cover, so a handwritten title there needs a picture the server draws.
- **The page build:** keep the skip link in `web/src/routes/+layout.svelte`, put search, filters, and order in the address, and remeasure the index plate when a font changes the tab widths. Dozens of playlists will need a find box.

## Album page rulings, 2026-12-24

Geoff picked **Credits** for the facts and the **Store list** for buyers, and asked for a store with five buyers to hold up. Both are built into `pages.js`. `ledger()` in `pages.js` holds the list, the crowd rule (four or more buyers fold to two names and a count), and the "I bought this" menu. For the spec: where a plain "download" with no store belongs, and iTunes and Amazon are samples that BACKLOG #329's store order leaves out.

## Header and library description, 2026-12-24

- **Light/dark switch:** an icon in the header beside the name, not in the name menu. It opens a menu of Light, Dark, and Match device (Geoff, 2026-12-24), so the spec amends the identity spec's icon-only swap named "Dark theme".
- **Many libraries:** Your music and the group's library always have tabs. One or two others get tabs if they fit. With more, they all go in one "More libraries" menu, and its button takes the current library's name. `?libs=10` before the hash shows it.
- **Description:** the line under a library's title is what its owner wrote. Your music starts with "Geoff's personal music collection." (the member's name). An empty one shows nothing.
- **For the spec:** no migration gives `collections` a description column, so the spec adds one.

## Every member gets "Your music" (Geoff, 2026-12-24)

Ruled: "Yes. Also, people will frequently just want to browse through their own music." It is a core page, reached from the first tab.

- **Spec text this replaces:** `docs/specs/2026-09-11-configuration-homes-design.md:277-280` ("Do not solve curation by minting a collection per member"). That is a living spec, so the library task edits it in place. The same spec already lets any member create a library.
- **Follows from it, Claude's proposals, told to Geoff:** the library is made with the account, private to start. Adding music to a shared library keeps it in Your music unless the member unticks "Keep a copy". On the day this ships, each member's Your music is filled with what they have already added, so nobody opens an empty page.
- **Stars belong to the album in that library (Geoff, 2026-12-24):** "I might star an album in context of a family library, but not in a collection a share with a group of friends with different taste." This replaces Claude's idea of making the two copies behave as one album. It needs no new tables: each copy is its own album row, and `stars` points at the row. Ratings follow the same rule (Claude's reading, told to Geoff).
- **The spec must settle:** the Starred view inside a library shows that library's stars only, and any view across libraries names the library beside each album. Adding an album to another library starts it with no star there. An artist's star follows the same rule (Geoff, 2026-12-24). It does need a schema change: `artists` has no library column, and `stars` is unique on `(artist_id, user_id)` (`internal/store/migrations/0021_member_state.sql`), so the star row and that index need the library. The spec also decides which library an artist star made before this belongs to.

## A music app connects to one library (Geoff, 2026-12-24)

"Also, a subsonic app should connect to a collection rather than a server." Today an app password signs in to every library the member can see, and the app may or may not offer a picker.

- **Claude's design, told to Geoff:** each app password belongs to one library, chosen when it is made. The server enforces it: that password's browse, search, stars, playlists, streams and covers reach that library only. "Connect a music app" asks for the library first, and a library's page offers the same action with it filled in. For a second library, the member makes a second connection.
- **What it settles:** an album in two libraries never lists twice in an app, and an app's Starred list is that library's.
- **Where it lands:** `app_passwords` has no collection column. `internal/subsonic/credential.go:26` (`Member`) carries no collection, and `catalog.Viewer` is a username, so its `visible` query needs the library as a second limit. `getMusicFolders` answers that one library.
- **The spec must settle:**
  - Playlists: settled, because each belongs to one library.
  - The saved play queue and now-playing are per member, so a queue saved in one library must not surface in another.
  - Artist stars: settled, because each belongs to one library. An app's Starred list shows that library's.
  - What the app is told when the member loses access or the library is deleted.
  - Which library an app password made before this belongs to (Claude's pick: the group's).
  - The cap on app passwords, now that each library takes one per app.
  - Whether each library also gets its own server address. Two connections with the same address and username may confuse an app. Test on the roster's apps: Amperfy 2.1.0 lists several accounts, Feishin holds several servers, Symfonium's forum advises against a second provider for one server.
- **The full mockup** draws "Connect a music app" this way.

## Where the design disagrees with what is written or built

- `docs/specs/2026-09-11-configuration-homes-design.md` has a library owner's approval off, and its lines 277 to 280
  argue against a library for each member. The library spec edits both.
- Record 0092 sets who can edit a playlist. A playlist that belongs to a library needs a record that supersedes it.
- `app_passwords` and `internal/subsonic/credential.go:26` need a library, `collections` needs a description, and
  `stars` and its unique index need a library for artists.
- The identity spec (`docs/specs/2026-09-24-visual-identity-design.md`) needs amending on motion, the hover tint, the
  one-row header, the theme menu, and where Permanent Marker is allowed.
- Backlog items that came out of the mockup: #467 (a loose song's album is thrown away), #468 (theme choice), #469
  (the upload page's fixed limits), #470 (a rendered check that races).
- The draft decision-queue spec is on branch `worktree-agent-ac9ef4aa781d93479`. The mockup's `#waiting` page is newer.

## Not tried

No real phone or tablet and no screen reader has been used on the mockup. An iPhone may refuse to start the next
song of a shared album without a tap.
