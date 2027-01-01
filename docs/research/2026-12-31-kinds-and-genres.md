# Research: kinds and genres

Evidence for `docs/specs/2026-12-31-kinds-and-genres.md`. Every fact here was read on `4934ea73`, where `HEAD` and
`origin/master` were level and the tree was clean. The one open pull request was #228, a draft from
`worktree-snapshot-verb`. Nothing under `.claude/worktrees/` was opened. One early search, `grep -rn queueops -l .`,
walked the whole tree and printed file names under `.claude/worktrees/snapshot-verb/`; it read no contents, and every
later search used `git grep` or named paths. No gate, no server, no browser, and no reviewer ran. The rendered tests
and `bash scripts/gate.sh --merge` are listed as not run wherever the spec names them.

The genre list's start data is `docs/research/2026-12-31-genre-seed.tsv`. "How the seed was made" gives its
sources. "The design in full" gives the two-level design, genres and styles, that replaced the spec's first one
after Geoff read it and reopened it. By then `origin/master` was 13 commits ahead of this checkout, from the other
chain's merges. The revision's new facts were read on `4934ea73`, and four of them on `origin/master` as well,
where they were the same: `tableOwners` and its two round entries, the 41 details, line 38 of `go.mod`, and the 24
migrations.

## Where the code differs from the confirmed design

| Design | Code | Spec |
| --- | --- | --- |
| The 53-key pin is in the engine's `applied_test.go` | It is `TestAppliedFieldsAgreeWithCorpus`, `internal/harness/corpus/conform/applied_test.go:63`. The engine's file holds `TestAppliedReleaseLinks` | `mb-genres` leaves that folder alone and proves it with a diff |
| 258 recorded releases, 84 without the `genres` field | 256 and 82 by recount. 174 carry the field and 137 have a release-group genre | The spec quotes the recount |
| `move_album` may set the kind | `moveops.go` carries no entered field | Three channels, named under "The entered form" |
| The page needs `page-tabs`, `text-muted`, and `list-dense` | The mockup's Genres page uses `page-tabs` once, `text-muted` three times, and `list-dense` never. The app already draws tabs with daisyUI's `tabs tabs-border` in `web/src/routes/albums/ViewTabs.svelte` | `shared-tabs` lifts that component; `text-muted` lands with the page; `list-dense` is not built |
| A ruling names `web/src/lib/styles/components.css` | That file is gone. The folder holds `buttons`, `choosing`, `daisyui-overrides`, `fields`, `messages`, `motion`, `pages`, `places`, `rows`, and `words` | `text-muted` goes in `words.css`, its token in `web/src/lib/themes/surface.css` |
| A missing year sorts last | `internal/catalog/browse.go:146` sorts `coalesce(a.year, 0)`, so it sorts first. The mockup's `SPEC-NOTES.md` says the sort "should use `original_year`, then `year`, with none last" | `app-dates` follows `SPEC-NOTES.md` |
| The main kind follows `RULINGS.md` where it rules | `RULINGS.md:40` says only "A release keeps one main kind and any others". The mockup's code, `pages.js:16`, tests mixtape, DJ mix, live, demo, compilation, remix, spoken word, EP, single, soundtrack | The spec's order is a call Claude made, and the difference is held for Geoff |
| `releaseDate` stops carrying the original date | `internal/subsonic/browse.go:335` sends `ReleaseDate: itemDate{Year: a.Year}` and nothing in `originalReleaseDate`. `itemDate` has a year only | `app-dates` moves the date and adds month and day |
| A new admin operation edits `servewire.go` | True of a new operations package, which is wired at `cmd/dubplate-server/servewire.go:192-193`. A new field on an existing operation edits no wiring | `entered-kind` waits only for `backup-out`; `genre-list-ops` waits for the other spec |
| Raw MusicBrainz and file genres sit in one JSON column | The file's genre is already a column, `tracks.genre` (`internal/catalog/admit.go:178`) | The column holds MusicBrainz's genres only; the file step reads `tracks.genre` |
| Suggested tasks `admit-fill`, `genre-ops`, `genres-page`, "shared styles" | `admit-fill` covers two migrations and three writers; the page and its operations each pass 90 minutes as one task | Sixteen tasks, listed under "Minutes" |

Two differences from what Geoff confirmed come from a second read of the design against the code, and the spec states both under
"Held for Geoff": nothing marks a genre as set by hand this round, and an album may have no genre. A third point there, moving a
style to another genre, was never put to him.

## Code read

### The MusicBrainz engine

`internal/engine/musicbrainz/client.go:38-43` asks for `genres` and `tags` in `releaseIncludes`. `release.go` decodes
neither: `git grep -c 'Genres' -- internal/engine/musicbrainz/applied.go internal/engine/musicbrainz/release.go`
prints nothing. `applied.go` holds `AlbumType` (`json:"albumtype"`), `AlbumTypes` (`json:"albumtypes"`: the primary
type lowercased, then each secondary type lowercased), `Comp`, `OriginalYear`, `OriginalMonth`, `OriginalDay`, and
`Links []ArtistLink` (`json:"links"`), which is no tag. `AppliedTrack` holds `DiscTitle`.

`libraryApply` is `ApplyConfig{OriginalDate: true, PerDiscNumbering: true}`, and the apply step reads
`if cfg.OriginalDate && a.OriginalYear != 0 { a.Year, a.Month, a.Day = a.OriginalYear, a.OriginalMonth,
a.OriginalDay }`. So `albums.year`, `month`, and `day` hold the original date when the release group has one, and the
release's own date otherwise.

The 53-key test compares the keys in its own list, `appliedKeys`, and `links` is not in it. A new field that is no
tag joins the same way and changes no count there.

The probe stores the whole applied release: `internal/intake/probe.go:54` is `Release *musicbrainz.AppliedRelease
json:"release,omitempty"` inside `matchCandidate`. `readStoredMatch` in `admit_matched.go` passes every string of
the stored JSON through `cleanText`, so a stored genre name is cleaned on the way out as every other stored name is.

### The recorded replies

By unique release the corpus holds 256 recorded replies. 174 were recorded with a release-group `genres` field, and
137 of those have at least one release-group genre. 82 were recorded without the field, so they say nothing about
genres. Of the 174, 32 have a genre on the release itself, 152 have one on a credited artist, 162 have one on the
album or the artist, and 12 have neither. A genre object holds `count`, `disambiguation`, `id`, and `name`.

The 162 releases with a genre carry 267 distinct names in 1,613 name-on-release pairs. The commonest 25 names cover
41 percent of the pairs, 50 cover 60 percent, 100 cover 82, 150 cover 92, and 200 cover 96.

Against the seed file, 151 of the 267 names fold to a genre's or a style's own name, and those names make up 1,145
of the pairs, 71 percent. With the file's other names, 255 of the 267 lead to a row, and they make up 1,590 of the
pairs, 98.6 percent. The twelve that lead nowhere are `post-britpop`, `space rock revival`, `pigfuck`, `quiet
storm`, `symphonic poem`, `theme and variations`, `church music`, `drill and bass`, `pilón`, `jùjú`, `estrada`, and
`visual kei`.

A scratch script ran the pick of "The design in full" over the 162, with an album's names as the release group's
and the release's counts added. Every one of them gets a genre: 130 get one, 24 get two, and 8 get three. The
album's names decide for 142 and the artist's for 20. The styles picked for an album, ticked or not, number none
on 20 albums, one on 55, two on 47, three on 27, four on 6, five on 6, and six on 1. With the 18 styles ticked at
the start, a music app is sent one name for 92 of the albums, two for 48, three for 9, four for 11, and five for 2.
The script is not checked in. `TestRecordedRepliesPick` holds three of its results as literals, and "Picking"
works them through.

The primary types are Album 244, EP 8, Single 3, and Other 1. The secondary types are Compilation 44, Live 14,
Soundtrack 2, and Remix 1. No recorded reply is a DJ mix, a mixtape, a spoken-word release, or a demo, so those rows
of `TestKindsFromReleaseTypes` rest on invented fixtures.

### Admission

`internal/intake/admit_matched.go:62-84`, `matchAlbum`, builds the catalog's album from the stored release and drops
`AlbumType`, `AlbumTypes`, `Comp`, and every `DiscTitle`. `admit.go:708` reads `entered_artist`, `entered_album`,
`entered_year`, and `verdict_unit`; `:734` sets `OneTrack: s.unit == gate.UnitTrack`; `:756` keeps the matched path
away from a one-track album; `:876-882` names a one-track album for its track.

`internal/catalog/admit.go:77-78` holds `Genre string`, "the file's first genre tag", written at `:178` as
`tracks.genre`. `facts.go` lists every stored fact, and `TestAdmissionFacts` (`facts_test.go:125`) checks each one.
`retag.go` holds `RenameAlbum` and `RenameTrack`, which rewrite an album's facts when its release changes (record
0097); `internal/intake/repair.go` is their one caller.

### The schema

`internal/store/migrations` holds 24 files, the newest `0024_decision_queue.sql`. `0012_catalog.sql` makes `albums`
and `tracks`, with `albums.unit` checked against `'album'` and `'track'`. `0013_matched.sql` adds `month`, `day`,
`original_year`, `missing_tracks`, and `release_links TEXT CHECK (release_links IS NULL OR
json_valid(release_links))`. No column holds a kind, a compilation flag, a disc title, or a genre other than
`tracks.genre`. `albums.original_year` is written at `internal/catalog/admit.go:118` and `retag.go:50` and read by no
query.

A migration's footprint, from `git show --stat 6c20c412`: the migration, its fixture under
`internal/store/testdata/fixtures/`, a new `<name>_schema_test.go`, `internal/store/{inspect_test.go,
invariant_test.go, open_test.go, owners_test.go, respell_test.go, restore_test.go, schema_test.go, swap_test.go}`,
and `cmd/dubplate-server/olderstore_test.go`. `owners_test.go` says of `tableOwners` that "a table lands here with its
first writer". Two entries there name a round in place of a directory, `"member_overrides": {round: "library"}`
and `"device_credentials": {round: "playback"}`: a table that a migration made and no Go code writes yet.

The genre tables can't wait for their writers. The seed has to be in before anything reads it, and a migration is
the one place a seed can go (record 0059 bars editing a shipped one). So 0026 makes all three tables, and
`genre-seed` lists them as `{round: "library"}`. The first write to `album_genres` comes in `genre-fill`, which
moves that table under `internal/catalog`. `genre-list-ops` does the same for `genres` and `genre_names`.

The migration's own inserts aren't a write to the test: its comment says "The scan reads Go alone". Nor are the
`INSERT` lines that `tools/genre-seed` prints, since the test scans `internal` and `cmd` only
(`owners_test.go:321`). Under either of those two directories the program would fail the test, as a writer of
tables no package owns yet. The spec has three migrations:
0025 for kinds, 0026 for genres, and 0027 for the entered kind.

Record 0041 names a foreign key for its table. `0024_decision_queue.sql:82` has `to_collection_id BLOB REFERENCES
collections (id)`, so a prefix in front of the table's name is in use, and `style_of_genre_id` follows it.

### The entered form

Record 0065: "`create_submission` takes `entered_artist`, `entered_album`, and `entered_year` on every route, and the
unlisted route requires the first two." "The catalog reads entered names only for a submission with no release."
Three channels write the entered fields, and the kind joins each:

| Channel | Where |
| --- | --- |
| `create_submission` | `internal/intake/service.go:114`, `checkEntered(...)`; the insert is `submission.go:262` |
| `route_unlisted` | `service.go:316`; the update is `submission.go:411` |
| `decide_ask`, the admin's unlisted move | `decideops.go:88`, then `decide.go:55`, `acceptUnlisted` |

`probe.go:458` fills an empty `entered_album` from the files' tags; the probe sets no kind. `move_album` carries no
entered field. The readers are `names.go:102` and `internal/queue/queueops/waiting.go:38` and `:80`, and the answer types
are `internal/ops/submissions.go:57-63` and `:273` and `internal/ops/queue.go:49-63`.

On the web the upload page already asks "Add as", with the answers `An album`, `Unlisted music`, and `Separate
tracks` (`web/src/lib/copy/upload.ts`, `KINDS`), and its code calls that answer `Kind`
(`web/src/lib/upload/picked.svelte.ts:11`). The new field's type needs another name in code. The unlisted names are
typed in `web/src/routes/upload/AlbumNames.svelte` and in the unlisted choice of
`web/src/lib/upload/DecideForm.svelte`, which the upload row and the Waiting page both draw.

### What music apps are sent

`internal/subsonic/browse.go:302-324` is the album type. It has `genre`, `genres`, `discTitles`,
`originalReleaseDate`, `releaseDate`, and `releaseTypes`, and no `isCompilation`. `wireAlbum` (`:330-338`) sends one
genre, `DiscTitles: []discTitle{}`, `ReleaseDate: itemDate{Year: a.Year}`, and `ReleaseTypes: []string{}`.

The catalog reads a genre in five places: `browse.go:120` (an album's genre is its first track's), `:190` (a song's),
`:267-268` (`Genres`, grouped over `tracks.genre` inside the visibility filter), `lists.go:77` (`ByGenre`), and
`lists.go:118` (`SongsByGenre`, which random songs by genre also use). `git grep -c -E 't\.genre|genre IS NOT NULL'
-- internal/catalog/browse.go internal/catalog/lists.go` prints 3 and 2.

The literal answers are in `TestBrowse` (`browse_test.go:52`), `TestAlbumLists` (`lists_test.go:123`), and
`TestSearch` (`search_test.go:152`). `cmd/harness/rest_contract_lists_test.go` asks `byGenre`, `getRandomSongs`, and
`getSongsByGenre` for `Jazz`, which its seed supplies as a file tag.

No recorded dubplate session is committed: `internal/harness/subsonic/data/sessions` holds only gonic's and
Navidrome's. So no gate leg pins dubplate's dates against a reference server. A manual grade will show the empty
`releaseDate` as a difference from Navidrome, whose recorded replies send `"originalReleaseDate":{}` beside
`"releaseDate":{"year":2001}`.

### How music apps read genres and kinds

Read on 2027-01-01 from each app's published code, at the commit named. No app was run.

| App | Commit | A genre's name | Kinds |
| --- | --- | --- | --- |
| Feishin | `a221aa8` | Whole, from `genres`, else `genre` (`src/shared/api/subsonic/subsonic-normalize.ts:101-135`). Its page address encodes a slash | Knows every kind sent, in any case (`src/renderer/utils/normalize-release-types.tsx`) |
| Supersonic | `dfa3b6b` | Whole (`backend/mediaprovider/subsonic/subsonicmediaprovider.go:606-612`) | Knows `djmix` and `mixtape`, not `dj-mix` or `mixtape/street`, so those show as Album (`:726-768`) |
| airsonic-refix | `f5a14e3` | Whole. vue-router encodes a slash | The first value, with an unknown one capitalized: "Dj Mix", "Mixtape Street" (`src/shared/api.ts:605-617`) |
| Tempus | `6f81217` | Whole, as a query value (`AlbumSongListService.java:25`) | Files by the first value, with a section for an unknown one: "Dj-mix" (`ArtistPageViewModel.java:91-99`) |
| Substreamer | `9ed2eb0` | Whole (`src/utils/genreHelpers.ts:36`) | Stored, and no screen shows them |
| Amperfy | `dd74c68` | Whole (`SsAlbumParserDelegate.swift:104-114`) | Not read |
| DSub | `449a6dc` | Whole, encoded (`RESTMusicService.java:1860`) | Not read |
| Strawberry | `f038363` | Whole, encoded (`src/subsonic/subsonicrequest.cpp:571`) | Not read |
| Aonsoku | `13343e3` | Whole, encoded in its page address (`src/routes/routesList.ts:29`) | Typed, and no screen shows them (`src/types/responses/album.ts:41`) |

Symfonium is closed source, and its developer answers on its forum. It splits a genre's name at a comma whatever the
server sends. On a Navidrome server: "Yes the interface always split by ,."
(<https://support.symfonium.app/t/14399>, 2026-07-07). Another member's "60s, 70s & 80s" came apart on artist pages and
was missing from the genre list (<https://support.symfonium.app/t/13636>, 2026-04-27). The developer gave the cause for
Emby's tags: they are stored as one text, parted by a comma and a space, and there is no plan to change that
(<https://support.symfonium.app/t/16144>, 2026-12-30). That answer suggests a slash in the comma's place.

A slash is safe there. The separators a person sets, " / " among them, belong to file providers, and "Server
providers such as Plex, Jellyfin, and Subsonic supply their own library metadata."
(<https://docs.symfonium.app/wiki/other/symfonium-custom-tag-parser/>). The one report of a slash failing was in
Android Auto with a Kodi server, and it is tagged `fixed` (<https://support.symfonium.app/t/3157>, 2024-01-07).

So apps get names with no comma, and slashes stay. In the seed only `Folk, World, & Country` holds a comma.

Two searches found nothing published about Arpeggi, Narjo, Nautiline, or play:Sub on either point. Arpeggi's public
repository holds only a README.

### Operations and layers

`internal/ops/opshttp/mount.go:93-146` mounts each operation, and `cmd/dubplate-server/servewire.go:192-193` builds
the two sibling packages, `notesops` and `queueops`. `internal/archtest/layering_test.go` bars `internal/catalog`
from importing `internal/ops`, and gives `queue/queueops` its own row (`:125`), so the genre operations take a
sibling package with its own row. The SQL stays in `internal/catalog`, which owns the tables (record 0072).

### The web

`web/src/routes/albums/ViewTabs.svelte` is the one tab list in the app (`git grep -l 'role="tablist"' -- web/src`).
It holds the arrow, Home, and End keys and manual activation, and its tabs are hard-wired to the albums page. The
rendered rows `albums-admin/tabs` and `albums-admin/member` in `web/scripts/rendered/albums-admin.ts` read it.

`web/scripts/rendered/run.ts` imports each page's rows and registers them by page. A row added to a page's own file
edits no `run.ts`; a new page adds three lines there. The commit that added the report page, `d24aa728`, shows a new
page's footprint: `cmd/dubplate-server/{routes.go, routes_test.go, serve_test.go, web_test.go, rendered_test.go}`, a
new `rendered_<page>_test.go`, `internal/webapp/{webapp.go, document.go, document_test.go}`,
`web/scripts/gates/deck-coverage.ts`, `web/scripts/rendered/{header.ts, run.ts}`, the page's rows and fixtures,
`web/src/lib/components/SiteHeader.svelte`, and `web/src/lib/copy/memberstate.ts`.

The admin's menu today is Members, Server settings, Covers and photos, Listening volume, and Members' app passwords
(`SiteHeader.svelte:69-73`). The mockup puts Genres after Members (`nav.js:63`).

A refused operation reaches a page as a code and, for some refusals, a detail. `internal/ops/details.go` holds 41
details, and `web/scripts/gates/deck-coverage.ts` fails on one that has no line in the deck. Its check 1b reads
"Every `Detail<Name>` constant in `internal/ops/details.go` has a line in `API_DETAILS`", the table at
`web/src/lib/copy/deck.ts:196`. With no detail, `invalid_request` reads `The server didn’t accept that. Reload the
page and try again.` (`deck.ts:184`), which tells an admin nothing about a name they typed. So `genre-list-ops`
adds two details and their deck lines in one task, and takes the web reviewers for it.

The native `<details>` element is the app's one fold: `git grep -l '<details' -- web/src` finds
`web/src/lib/upload/rows/Earlier.svelte` and `NotKept.svelte`. No file under `web/src` normalizes a string (`git grep
-n "normalize('NF" -- web/src` prints nothing), so the page's copy of the fold is new TypeScript.

### The mockup's Genres page

`docs/research/2026-12-24-library-mockup/pages.js:311-323`, handlers near 387 to 445. It is served by `python3
docs/research/2026-12-24-library-mockup/serve.py` at `http://127.0.0.1:8744/pages.html#genres`. It draws the design
before this one: one flat list, sorted by name, with no control that reorders it. Each row has a checkbox, the name,
and a count, and only a ticked row has the actions menu. Its counts come through `seen(a)`, so they count only music
the viewer can see. The table gives the mockup's copy word for word, and beside it the words this spec uses.

| Part | The mockup's words | This spec's words |
| --- | --- | --- |
| Title and line | `Genres`; `Members and music apps see only the genres that have music.` | `Genres`; the line is dropped, since it leaves out styles |
| Search | label `Find or add a genre`; `No genre is called “X”.`; `Add “X” as a genre` | `Find or add a genre or style`; `No genre or style is called “X”.`; a select labelled `Under`, from `Choose one` to `A genre of its own`, then `Add “X”` |
| Tabs | list named `Genres to show`; `Short list, N` and `Every genre` | the same name; `Shown, N` and `All, N` |
| A genre's styles on `All` | none | a fold with the summary `N styles` or `1 style` |
| Row | a count that reads `N in the library` to a screen reader | the same |
| Row menu | named `Actions for <name>`; `Rename or merge`; `Remove from the short list` | the same name; a style's: `Rename or merge`, `Move to another genre`; a genre's: `Rename or merge`, `Remove` |
| Remove | a tally by kind, as in `3 albums and 1 EP have this genre. Move them to:`, with `has` and `it` for one; select named `Move to`; `Move and remove`, `Cancel`; with no albums, `Removed <name> from the short list.` | `N albums have this genre. Move them to:`, `1 album has this genre. Move it to:`; the same select and buttons; with no album to see, `Merge it into:` and `Remove` |
| Move | none | a select labelled `Under`; `Move`, `Cancel` |
| Add | the same tally, then `are tagged <name>. Move them to this genre?`; `Move them`, `Leave them` | none: matching albums get the new name at once |
| Rename | label `New name`; `Its music and smart playlists move with it. Use a name that’s already on the list to merge the two.`; `Save`, `Cancel` | the same, with `Its music moves with it.` |
| Notices | `Added <name> to the short list.`; `Moved everything in <n> to <to>.`; `Moved <c> to <n>.`; `Merged <n> into <v>.`; `Renamed <n> to <v>.` | `Added <name>.`; `Moved everything in <n> to <to>.`; for a moved style, `Moved <n> to <to>.` or `<n> is now a genre.`; `Merged <n> into <v>.`; `Renamed <n> to <v>.` |
| Refusals | none | `That name can’t be used.`; `The list is full.` |

The mockup's tally is `tally` at `pages.js:19`, which counts each kind apart. The spec's removal line counts
albums of every kind together, since `list_genres` answers one number a row. The mockup closes an open panel on
Escape, and the page keeps that.

The mockup's add panel also says `Music whose genres a member set stays where it is.` Nothing sets a genre by hand
this round, and the panel itself is gone, so that line waits. No smart playlist exists, so the rename line loses
those words.

`pages.js:15` names the kinds: Album, EP, Single, Live, Compilation, Mixtape, DJ mix, Soundtrack, Remixes, Demo,
Spoken word, and Song.

## Documentation quoted

OpenSubsonic, `https://opensubsonic.github.io/docs/responses/albumid3/`:

- `genre`: "The album genre". `genres`: "The list of all genres of the album."
- `originalReleaseDate`: "Date the album was originally released."
- `releaseDate`: "Date the specific edition of the album was released." "_Note:_ for files using ID3 tags,
  releaseDate should generally be read from the **TDRL** tag." "Servers that use a different source for this field
  should document the behavior."
- `releaseTypes`: "The types of this album release. (Album, Compilation, EP, Remix, …)." Its example is
  `"releaseTypes": [ "Album", "Remixes" ]`. The page fixes no list of strings and no letter case.
- `isCompilation`: "True if the album is a compilation." `discTitles`: "The list of all disc titles of the album."
- ItemDate: "A date for a media item that may be just a year, or year-month, or full date."

Navidrome, `server/subsonic/helpers.go`: `dir.ReleaseTypes = album.Tags.Values(model.TagReleaseType)`,
`dir.IsCompilation = album.Compilation`, `dir.OriginalReleaseDate = toItemDate(album.OriginalDate)`, and
`dir.ReleaseDate = toItemDate(album.ReleaseDate)`. Its `resources/mappings.yaml` reads `releasetype` from
`musicbrainz_albumtype` and `compilation` from `tcmp`, `compilation`, `cpil`, and `wm/iscompilation`. So Navidrome
sends the release-type tag as a tagger wrote it, and `isCompilation` from the compilation tag. dubplate's `Comp` is
the value that tag carries.

MusicBrainz, "Release Group/Type": the primary types are Album, Single, EP, Broadcast, and Other; the secondary types
are Compilation, Soundtrack, Spokenword, Interview, Audiobook, Audio drama, Live, Remix, DJ-mix, Mixtape/Street,
Demo, and Field recording.

MusicBrainz, `https://musicbrainz.org/doc/MusicBrainz_API`: "you can use inc=genres to get all the genres everyone has
proposed for the entity". "Since genres are tags, all the genres are also served with inc=tags with all the other
tags." "Downvoting is the inverse operation, and will subtract 1 from the tag's vote count." A count can therefore
be zero or less, and the fill counts only a genre whose count is 1 or more.

MusicBrainz licensing: "The core data of the database is licensed under the CC0", and the core data lists genres by
"Name, aliases, disambiguation comment, MBID." "Supplementary data includes: user submitted annotations, tags
(including genre associations) and ratings", under CC BY-NC-SA 3.0. So a genre's name may be checked in, and which
album has which genre may not. The mockup's `SPEC-NOTES.md` says the same: "Look them up per album and never bundle
them."

Discogs, Database Guidelines 9, `https://support.discogs.com/hc/articles/360005055213-Database-Guidelines-9-Genres-Styles`:
it lists the 15 genres and says a style is "basically the same as a sub-genre".

Discogs' data, `https://data.discogs.com/`: "This data is made available under the CC0 No Rights Reserved license".

`https://github.com/hastefuI/discogs-dataset-genres-styles`: its README names the dump
`discogs_20261201_releases.xml.gz`, and says the dataset in `dist/` "is derived from the official" Discogs data dump
"and is released under" CC0 1.0 Universal. `dist/genres.json` holds 15 names and `dist/styles.json` holds 757.
Neither file says which genre a style belongs to.

AllMusic, `https://www.allmusic.com/faq/topic/styles`, uses the same two words, genre and style.

beets: its `LICENSE` is "The MIT License", "Copyright (c) 2010-2016 Adrian Sampson". Its `lastgenre` plugin "fetches
tags from Last.fm and assigns them as genres to your albums and items", and of its own list the documentation says
"the default genre list is generated by a script that scrapes Wikipedia". The seed copies nothing from beets.

Not verified: the two quotes from Discogs' guideline and from AllMusic's page, since both addresses answered 403
to this session's fetch, so they stand as the session that ordered this revision gave them; Picard's documentation of
the lowercase release-type values (three addresses returned 404); and any MusicBrainz statement that a release
group's first release date is the earliest date among its releases. No app was run; "How music apps read genres
and kinds" rests on their code and on Symfonium's forum and documentation.

## How the seed was made

`docs/research/2026-12-31-genre-seed.tsv` is 46,951 bytes, and its SHA-256 begins `99308863`. Its first two lines
explain its three kinds of line. It holds 15 `genre` lines; 752 `style` lines, each with its genre and a 1 or a 0
for ticked; and 805 `name` lines, each a name and the genres or styles it leads to, 880 targets in all. No task
edits the file.

| Part | Where it came from | Checked for this note |
| --- | --- | --- |
| The 15 genres | Discogs' own list | Equal to `dist/genres.json` of the dataset above, in the same order |
| The styles | Discogs' 757, less seven, plus two | The file lacks exactly seven of the 757 in `dist/styles.json` and adds exactly two |
| The seven left out | Classical, Hip Hop, Latin, and Reggae are also genres' names, and one key can't be two rows. `Crossover thrash` and `Bossanova` double `Crossover Thrash` and `Bossa Nova`. `Bultrón` is on no master release, so no count gives it a genre | The seven are the whole difference |
| The two added | Metal, under Rock, and Singer-Songwriter, under Folk, World, & Country. Both are MusicBrainz genre names | `singer-songwriter` is a name in 23 of the recorded replies' folders |
| Each style's genre | The session that made the file streamed Discogs' December 2026 masters dump, 2,619,228 masters. For each style it counted the genre on the masters that carry exactly one genre, and the commonest won. Ska had Reggae on 3,355 such masters and Rock on 3,000 | Not recounted. An older public mapping, `https://gist.github.com/quantixed/d33a2ab9bcc3c4d10e97475a6b12ac6f`, agrees on 568 of the 581 styles it can be checked against, by that session's count |
| The 18 ticked styles | Claude's pick, not Discogs' | The spec's Intent table lists them by genre |
| The `name` lines | A hand-written table of other spellings and common file tags; `rnb` and `ost` are lines of that kind. Then, for MusicBrainz's genre names, three rules: the last word or two when they name a genre or a style, so `chicago house` leads to House; a name that ends in `folk music` leads to Folk; and a regional name that ends in `music` leads to Folk, World, & Country. A name whose last word is Metal, Punk, House, Techno, Ambient, Country, Soul, Funk, Folk, Gospel, or Ska also leads to that style, so `heavy metal` leads to Heavy Metal and to Metal | 75 of the 805 lines name two targets, and none names more |

Discogs files some styles where a collector may not: Country under Folk, World, & Country, Metal and Punk under
Rock, and, by the counts, Ska and Dub under Reggae. `move_style` is there for the admin who disagrees. Six
names were set by hand because the last-word rule missed their style: `punk rock` leads to Punk, `gothic rock` to
Goth Rock, `modal jazz` to Modal, `crust punk` to Crust and Punk, `candombe beat` to Candombe, and `son cubano` to
Son and Cubano. A fusion such as `country soul` or `folk punk` still leads to its last word's style alone.

The file holds names only. Discogs' data is CC0, and so are MusicBrainz's genre names. Which album has which genre
is MusicBrainz's users' work, under CC BY-NC-SA, and it is checked in nowhere but the recorded replies the repo
already has.

These figures were read from the file by a scratch script that isn't checked in. The 767 names fold to 767
different keys. With the `name` lines, `genre_names` starts at 1,600 pairs over 1,520 keys; 80 keys lead to two
rows, and none leads to more. The longest name is 27 bytes. Of the 1,772 lines in MusicBrainz's genre list, at
least 1,137 lead to a row: that count is from before about 50 more recorded names joined the file, and wasn't taken
again.

## Searches behind the file list

| Search | Hits |
| --- | --- |
| `git grep -l 'AppliedRelease' -- '*.go'` | 11 files; the engine's `applied.go`, `applied_test.go`, and `client.go`, and intake's `admit.go`, `admit_matched.go`, and `probe.go` are the ones a genre field passes through |
| `git grep -l 'itemDate' -- '*.go'` | 1: `internal/subsonic/browse.go` |
| `git grep -c 'releaseDate\|ReleaseDate' -- 'internal/subsonic/*.go'` | `browse.go` 3, `browse_test.go` 3, `lists_test.go` 3, `search_test.go` 1 |
| `git grep -l 'AlbumView' -- '*.go'` | 9: catalog's `browse.go`, `byid.go`, `lists.go`, `search.go`; `internal/share/route.go`; subsonic's `browse.go`, `lists.go`, `plays.go`, `stars.go`. All read through `albumColumns` and `scanAlbum` in `browse.go` |
| `git grep -l 'matchAlbum' -- '*.go'` | 3: intake's `admit.go`, `admit_matched.go`, `repair_release.go` |
| `git grep -l 'RenameAlbum' -- '*.go'` | 2: `internal/catalog/retag.go`, `internal/intake/repair.go` |
| `git grep -l 'admissionFacts' -- '*.go'` | 3: catalog's `admit.go`, `facts.go`, `facts_test.go` |
| `git grep -l 'AddAlbum(' -- '*.go'` | 18; `internal/catalog/admit.go` and `internal/intake/admit.go` are production, `internal/harness/subsonic/record/dubplate/dubplate.go` is the harness seed, and the rest are tests |
| `git grep -l 'releaseTypes\|isCompilation\|discTitles' -- '*.go'` | 6: subsonic's `browse.go` and its three tests, and two harness tests that read reference servers |
| `git grep -l 'checkEntered\|acceptUnlisted' -- '*.go'` | 4: intake's `decide.go`, `decideops.go`, `service.go`, `submission.go` |
| `git grep -l 'EnteredYear' -- '*.go'` | 11: intake's `service.go` and two tests; `internal/ops/{details.go, errors_test.go, queue.go, submissions.go}`; two `opshttp` tests; `queueops/waiting.go` and its test |
| `git grep -l 'entered_year\|enteredYear' -- web internal/ops/opshttp/openapi.yaml` | 9: `openapi.yaml`, one `list_waiting` fixture, `web/scripts/rendered/upload.ts`, `web/src/lib/api/{queue.ts, submissions.ts}`, `web/src/lib/copy/deck.ts`, `DecideForm.svelte`, `manifest.ts`, `web/src/routes/waiting/+page.svelte` |
| `git grep -l 'OpDismissReport\|dismiss_report' -- .` | 14; for one operation the code files are `internal/ops/{privilege.go, privilege_test.go, queue.go}`, `internal/ops/opshttp/{mount.go, opshttp.go, openapi.yaml, document_test.go, queue_test.go}`, and `web/src/lib/api/queue.ts` |
| `git grep -l 'nav_members\|nav_covers' -- web` | 2: `SiteHeader.svelte`, `memberstate.ts` |
| `git grep -l 'role="tablist"' -- web/src` | 1: `web/src/routes/albums/ViewTabs.svelte`; `ViewTabs` is named twice, both in `web/src/routes/albums/+page.svelte` |
| `git grep -l 'text-muted' -- web/src`; the same for `page-tabs` and `list-dense` | 0 each |
| `git grep -l 'opacity-80' -- web/src` | 20 files; their sweep is #414 and stays out |
| `git grep -l 'entered_kind' -- internal cmd web` | 0 |
| `git ls-files internal/catalog/genreops web/src/routes/genres web/src/lib/genres tools/genre-seed` | 0 |
| `git ls-files internal/catalog/genrekey.go internal/catalog/genres.go internal/catalog/genrelist.go` | 0 |
| `grep -n 'golang.org/x/text' go.mod` | `38:	golang.org/x/text v0.45.0 // indirect`; `git grep -l 'golang.org/x/text' -- '*.go'` finds only a string in `internal/archtest/layering_test.go`, so `genrekey.go` is its first import |
| `git grep -l '^package main' -- '*.go'`, by directory | 3: `cmd/dubplate-server`, `cmd/harness`, `tools/close-evidence`; `tools/` also holds `photos`, `unidecode-table`, and `venv` |
| `git grep -c -E 'invalid_genre_name\|genre_list_full' -- internal/ops/details.go web/src/lib/copy/deck.ts` | nothing, exit 1 |
| `git grep -l '<details' -- web/src` | 2: `web/src/lib/upload/rows/Earlier.svelte`, `NotKept.svelte` |
| `ls internal/catalog/*_test.go` | 13 files, none named `browse_test.go`, `lists_test.go`, or `genres_test.go` |

## The design in full

### Tables

```sql
-- 0026
CREATE TABLE genres (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL CHECK (length(CAST(name AS BLOB)) BETWEEN 1 AND 64),
	name_key TEXT NOT NULL UNIQUE,
	style_of_genre_id INTEGER REFERENCES genres (id),
	ticked INTEGER NOT NULL CHECK (ticked IN (0, 1)),
	CHECK (style_of_genre_id IS NOT NULL OR ticked = 1)
) STRICT;
CREATE TABLE genre_names (
	name_key TEXT NOT NULL,
	genre_id INTEGER NOT NULL REFERENCES genres (id),
	PRIMARY KEY (name_key, genre_id)
) STRICT;
CREATE TABLE album_genres (
	album_id BLOB NOT NULL REFERENCES albums (id) ON DELETE CASCADE,
	genre_id INTEGER NOT NULL REFERENCES genres (id),
	position INTEGER NOT NULL CHECK (position BETWEEN 1 AND 9),
	PRIMARY KEY (album_id, genre_id),
	UNIQUE (album_id, position)
) STRICT;
ALTER TABLE albums ADD COLUMN mb_genres TEXT CHECK (mb_genres IS NULL OR json_valid(mb_genres));
```

This is the shape, not the migration's text: the builder matches the key types and the house form the other
migrations use.

A genre is a row whose `style_of_genre_id` is NULL, and a style is a row that names its genre there. Both levels
share the one table so that `name_key` is unique across them and a read for a music app joins one table. The check
keeps a genre ticked, since a genre always shows. No check can say that the row a style names is itself a genre,
because a check reads one row. The operations hold that rule, and `TestStylesStayUnderGenres` proves it.

`genre_names` holds every name that leads to a row: the row's own key, MusicBrainz's other spellings, common file
tags, a row's old names after a rename, and a merged row's names. One key may lead to several rows. `heavy metal`
leads to Heavy Metal and to Metal, and `deep house` to Deep House and to House, so that a broad ticked style
gathers its kin.

`album_genres` holds an album's picked genres from position 1, then every picked style, ticked or not: nine rows
at most, three genres and six styles. A read shows a row when it is a genre or a ticked style. So a tick changes
one column of one row, rewrites no album, and asks nothing, and an unticked style can still say how many albums
have it.

The migration seeds `genres` and `genre_names` from the file: genres at ids 1 to 15 in file order, styles at 16 to
767. Blues is 1, Stage & Screen is 15, Boogie Woogie is 16, Heavy Metal is 690, Metal is 704, and Video Game Music
is 767.

`mb_genres` is `{"album":[{"name":"…","count":N}],"artist":[…]}`: at most 50 a list, highest count first, a name
of 64 bytes at most, and only counts of 1 or more. `album` sums the release group's and the release's counts by
name. `artist` sums the credited artists', and is empty for a Various Artists release.

Migration 0025 adds to `albums`: `kind` (twelve values, `album` by default), `other_kinds` (a JSON list), `compilation`
(0 or 1), and `disc_titles` (a JSON list of `{"disc":N,"title":"…"}`, titled discs only). It sets `kind` to `song`
on every album whose `unit` is `track`. Migration 0027 adds `submissions.entered_kind`, NULL or one of the eleven
kinds a member may pick.

### From a name to its rows

A name's key is made in four steps: it is lowercased; `&` is read as "and"; it is put in Unicode's form NFD, which
splits an accented letter into the letter and its mark; and only letters and digits of any script are kept, which
drops the marks with the spaces and punctuation. A name whose key is empty is refused.

| Name | Key |
| --- | --- |
| `Hip-Hop`, `hip hop` | `hiphop` |
| `R&B`, `r&b` | `randb` |
| `Rock & Roll`, `rock and roll` | `rockandroll` |
| `danzón`, `Danzon` | `danzon` |
| `Children’s` | `childrens` |
| `Folk, World, & Country` | `folkworldandcountry` |
| `!!!` | empty |

A name leads to every row `genre_names` holds for its key. On the seed, `rock` leads to Rock; `Trip-Hop` to Trip
Hop; `chicago house` to House; `2 tone` to Ska; `punk rock` to Punk; `northern soul` to Soul; and `quiet storm`,
`Other`, and `Blues/Jazz` lead nowhere.

### Picking

| Source | Names | Used when |
| --- | --- | --- |
| Album | `mb_genres.album`, each with its count | Always first |
| Artist | `mb_genres.artist`, each with its count | No album name leads anywhere |
| File | The commonest `tracks.genre` that leads anywhere, whole and unsplit; a tie goes to the earlier track by disc and number. It votes as one name | Neither of the first two leads anywhere |

The first source with a name that leads anywhere decides alone, and the others aren't added to it. Within it, a
name gives its count once to each genre it leads to, where a style's genre counts as led to, and once to each
style it leads to. `heavy metal` at 23 gives Rock 23, not 46, and gives Heavy Metal and Metal 23 each.

Genres are ordered by votes, then by `name_key`. A genre with under half the top genre's votes is dropped, and the
first three are kept. Styles are taken only from the kept genres and ordered the same way. A style with under a
third of the top such style's votes is dropped, and the first six are kept, unticked ones among them, so ticking a
style never pushes another out. Both bars are whole-number tests: a genre stays when twice its votes reach the top
genre's, and a style when three times its votes reach the top style's. An album no source gives a genre has none.

Three recorded replies, worked from `responses/001.json` of the folder named, with the seed file. The fill's test
holds each result as a literal.

| Folder under `corpus/cases` | Album names and counts | Votes | Result |
| --- | --- | --- | --- |
| `real-genre-black-sabbath-paranoid` | heavy metal 23, hard rock 11, blues rock 7, rock 6, doom metal 4, metal 4, heavy psych 3, traditional doom metal 3, occult rock 2, classic rock 1, progressive rock 1 | Rock 65. Metal 34, Heavy Metal 23, Hard Rock 11, Blues Rock 7, Doom Metal 7, Psychedelic Rock 3, Classic Rock 1, Prog Rock 1 | Rock, with Metal and Heavy Metal. Three times Hard Rock's 11 is 33, under 34 |
| `real-reissue-nevermind-2011-stock` | grunge 46, alternative rock 20, rock 5, punk rock 4, punk 1 | Rock 76. Grunge 46, Alternative Rock 20, Punk 5 | Rock, with Grunge and Alternative Rock |
| `real-genre-joao-gilberto-chega-de-saudade` | bossa nova 1, jazz 1, latin 1, pop 1 | Jazz 2, Latin 1, Pop 1. Bossa Nova 1 | Jazz, Latin, Pop, with Bossa Nova. Latin and Pop are at half of Jazz, so they stay |

Invented votes that `TestGenrePick` holds as literals:

| Names and counts | Result | What it shows |
| --- | --- | --- |
| rock 10, pop 6, jazz 4 | Rock, Pop | Jazz is under half of Rock |
| rock, pop, jazz, blues at 5 each | Blues, Jazz, Pop | A tie is ordered by key, and three are kept |
| heavy metal 9, metal 3, hard rock 3 | Rock, with Metal and Heavy Metal | Metal has 12, and Hard Rock's 3 is under a third of it. At hard rock 4, Hard Rock is third |
| heavy metal 9, pop 5 | Rock, Pop, with Heavy Metal and Metal | Rock has 9, not 18; the two styles tie and go by key |
| rock 10, trip hop 2 | Rock, and no style | Electronic is dropped, and Trip Hop goes with it |
| house, techno, ambient, trance, electro, idm, downtempo at 5 each | Electronic, with Ambient, Downtempo, Electro, House, IDM, Techno | Six styles are kept, and Trance is the seventh by key |
| quiet storm 3 | none | The name leads nowhere |

### What each operation does

Each operation is an admin's and one transaction. None writes to a music file. A count is always of albums the
caller can see.

| Operation | Rule |
| --- | --- |
| `list_genres` | Every row: id, name, its genre's id when it is a style, whether it is ticked, and how many albums the caller can see have it, ticked or not |
| `add_genre` | A name, and a genre's id or none. With an id the new row is a style under that genre, ticked. With none it is a genre. A name whose key is a row's own is refused. A name that only leads somewhere goes on leading there, and leads to the new row too, so an add takes no album from a genre or a style by itself; the pick's limits can still drop one. A style's id given as the genre is refused |
| `set_style_ticked` | A style's id and 0 or 1. It writes that one column. A genre's id is refused |
| `rename_genre` | An id and a name. A name with the row's own key changes how it is shown. A name whose key no row has changes `name` and `name_key`, joins `genre_names`, and leaves the old names leading to the row. A name whose key is another row's merges the row into that one |
| A merge | The merged row's names lead to the row that stays, a name both had kept once. A merged genre's styles go under the genre that stays. The merged row and its album rows are deleted, and the pick that follows writes the albums again. The row that stays is ticked if either was. A style into a style, a style into a genre, and a genre into a genre are allowed. A genre into a style is refused |
| `remove_genre` | A genre's id and a target genre's id, both required and different. It is a merge into the target. The last genre has no target, so it can't be removed. A style is never removed, only unticked |
| `move_style` | A style's id, and a genre's id or none. With an id the style goes under that genre. With none it becomes a genre, ticked, and keeps its names. A genre's id as the style, or a style's as the genre, is refused |
| Picking again | After an add, a rename, a merge, a removal, and a move, one function runs the pick for every album, seen by the caller or not, from its kept names and its tracks' tags, and writes only the albums whose rows change. A tick runs no pick |

Since a removal always names a target, no message has to say whether albums the caller can't see have the genre.
A change holds for an album admitted later, because the names go on leading to the row that stays.

A name is refused as `invalid_request` with the detail `invalid_genre_name` when it is empty after trimming, holds
a control or direction character, is over 64 bytes, has an empty key, or has a row's own key on an add. A genre
renamed to a style's name is refused the same way. The 1,001st row and the 5,001st name are refused with the
detail `genre_list_full`. The limits are 1,000 genres and styles together, 5,000 rows in `genre_names`, and three
genres and six styles an album.

### Kinds

| MusicBrainz type, lowercased | Kind |
| --- | --- |
| `album`, `ep`, `single` | the same |
| `other`, `broadcast`, none | `album` |
| `compilation`, `soundtrack`, `live`, `demo` | the same |
| `spokenword` | `spoken_word` |
| `remix` | `remixes` |
| `dj-mix` | `dj_mix` |
| `mixtape/street` | `mixtape` |
| `interview`, `audiobook`, `audio drama`, `field recording` | none |

The main kind is the first of soundtrack, DJ mix, mixtape, live, demo, spoken word, remixes, and compilation that the
release has, and otherwise its primary kind. The others are the rest, in that order, with the primary last. To music
apps each kind goes as MusicBrainz's own name in lowercase: `album`, `ep`, `single`, `live`, `compilation`,
`soundtrack`, `demo`, `remix`, `dj-mix`, `mixtape/street`, and `spokenword`. A `song` goes as `single`.

## Forward hooks and callers

Record 0047 has every spec weigh its tasks against the streamer spec's forward-hooks list
(`docs/specs/2026-09-07-streamer-2-0-design.md:946` onward, hooks 1 to 26). None names a genre, a kind, a disc title,
or an original date, so every task here is neutral.

Record 0049: "Nothing is exported ahead of a caller, and a caller is production code."

| New export | Production caller | Task |
| --- | --- | --- |
| `AppliedRelease.Genres` | The client's apply step fills it, and the probe stores it in `match_candidate` | `mb-genres`; its first reader is `genre-fill` |
| `AlbumView.Month`, `Day` | `wireAlbum` | `app-dates` |
| `web/src/lib/components/Tabs.svelte` | The albums page | `shared-tabs` |
| The catalog's kinds function and the new album fields | `matchAlbum` and `AddAlbum` | `album-kinds` |
| `AlbumView`'s kinds, flag, and disc titles | `wireAlbum` | `apps-kinds` |
| `catalog.GenreKey` | `tools/genre-seed`'s `main`, which prints the seed's lines | `genre-seed`; `genre-fill`'s lookup is its next caller |
| The album's MusicBrainz genres on `catalog.Album` | `matchAlbum` | `genre-fill` |
| The lookup and the pick | `AddAlbum`, and `RenameAlbum` from `genre-refill` on; neither needs an export | `genre-fill` |
| `AlbumView.Genres` | `wireAlbum` | `apps-genres` |
| `EnteredKind` on three request types | The three handlers | `entered-kind` |
| The catalog's list, add, tick, and pick-again functions | `internal/catalog/genreops` | `genre-list-ops` |
| The catalog's rename, merge, remove, and move functions | `internal/catalog/genreops` | `genre-change-ops` |
| `genreops.New` | `servewire.go` | `genre-list-ops` |

## Record texts

### `docs/decisions/0104-genres-live-in-the-library.md`

```markdown
# 104. Genres live in the library

## Status

Accepted

## Context

An album takes genres and styles from a list an admin keeps, and the list changes: names are
added, renamed, and merged, a style is moved, and a genre is removed. The options are to write each
album's genres into its files' tags, to keep them in both tags and a table, and to keep them in
the library's tables alone. The plainest option is the first: `tracks.genre` already reads a tag.

## Decision

An album's genres and styles are rows in `album_genres`, which the catalog owns, and music apps are
answered from those rows. The genre tag inside a file stays as the uploader left it: admission reads
it into `tracks.genre`, and it is only a source for the fill. No change to the list writes to a
music file. The automatic fill never changes genres a member set by hand. An admin's rename, merge,
move, or removal still does.

## Consequences

Holding it costs a second place a genre is read from: a file opened outside dubplate shows its old
tag. Undoing it means rewriting every file's tags. `TestGenreChangesWriteNoFile` holds the rule.
```

The file is 196 words by `wc -w`. In a scratch copy of `docs/decisions` with this file added,
`bash scripts/check-records.sh <copy>` printed `check-records.sh: 101 records checked, 0 problems.`

## Today's outputs

`T` is `go test -count=1 -v`. Each line was run as its own command on `4934ea73`.

| Command | Output |
| --- | --- |
| `T ./internal/engine/musicbrainz/ -run '^TestAppliedReleaseGenres$'` | `[no tests to run]` |
| `T ./internal/intake/ -run '^TestProbeStoresGenres$'` | `[no tests to run]` |
| `T ./internal/harness/corpus/conform/ -run '^TestAppliedFieldsAgreeWithCorpus$'` | `--- PASS: TestAppliedFieldsAgreeWithCorpus`, `ok` |
| `T ./internal/subsonic/ -run '^TestAlbumDates$'` | `[no tests to run]` |
| `T ./internal/subsonic/ -run '^(TestBrowse\|TestAlbumLists\|TestSearch)$'` | three `--- PASS`, `ok` |
| `T ./internal/catalog/ -run '^TestArtistAlbumsNoYearLast$'` | `[no tests to run]` |
| `T ./internal/store/ -run '^TestAlbumKindsSchema$'`; the same for `TestGenresSchema` and `TestEnteredKindSchema` | `[no tests to run]` each |
| `T ./internal/catalog/ -run '^TestKindsFromReleaseTypes$'`; the same for `TestGenreSeed`, `TestGenreKey`, `TestGenreLookup`, `TestGenrePick`, `TestFileGenreStep`, `TestPickAgainForEveryAlbum` | `[no tests to run]` each |
| `T ./internal/intake/ -run '^TestAdmissionKeepsKindsAndDiscTitles$'`; the same for `TestRepairCarriesKinds`, `TestOneTrackAlbumIsASong`, `TestRecordedRepliesPick`, `TestAdmissionFillsGenres`, `TestUnlistedAlbumTakesFileGenre`, `TestRepairRefillsGenres`, `TestEnteredKind` | `[no tests to run]` each |
| `go test -count=1 -v ./tools/genre-seed/` | `stat …/tools/genre-seed: directory not found`, `FAIL ./tools/genre-seed [setup failed]` |
| `grep -n 'golang.org/x/text' go.mod` | `38:	golang.org/x/text v0.45.0 // indirect` |
| `T ./internal/catalog/ -run '^TestAdmissionFacts$'` | `--- PASS`, `ok` |
| `T ./internal/intake/ -run '^TestRepairKeepsMemberState$'`; `'^TestSubmissionNames$'` | `--- PASS`, `ok` each |
| `T ./internal/subsonic/ -run '^TestAlbumKindsReachApps$'`; the same for `TestGenresReachApps`, `TestGenreAnswersKeepVisibility` | `[no tests to run]` each |
| `T ./cmd/harness/ -run '^TestRestContractLists$'` | `--- PASS`, `ok` |
| `T ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'` | `--- PASS`, `ok` |
| `T ./internal/archtest/ -run '^TestLayering$'` | `--- PASS`, `ok` |
| `T ./internal/ops/ -run '^TestGenreOperationNames$'` | `[no tests to run]` |
| `T ./internal/ops/ -run '^TestPrivilegeOf$'` | `--- PASS`, `ok` |
| `T ./internal/ops/opshttp/ -run '^(TestDocument_SchemasMatchTheGoTypes\|TestDocument_EnumerationsMatchTheCode)$'` | two `--- PASS`, `ok` |
| `T ./internal/ops/opshttp/ -run '^(TestRoutesCoverThePrivilegeTable\|TestDocument_PathsMatchTheCatalogBothWays)$'` | two `--- PASS`, `ok` |
| `T ./internal/catalog/genreops/ -run '^(TestListGenres\|TestAddGenre\|TestSetStyleTicked)$'`; the same for `TestGenreChangesWriteNoFile`, `'^(TestRenameGenre\|TestRemoveGenre\|TestMoveStyle)$'`, and `TestStylesStayUnderGenres` | `stat …/internal/catalog/genreops: directory not found`, `FAIL ./internal/catalog/genreops [setup failed]` |
| `T ./cmd/dubplate-server -run '^TestUploadFixturesMatchTheServer$'` | `--- FAIL`: `newServeShell: webapp: document "report.html": open report.html: file does not exist`. This checkout's web build is older than the report page. The gate builds the web first |
| `git grep -c 'ORDER BY coalesce(a.year, 0)' -- internal/catalog` | `internal/catalog/browse.go:1` |
| `git grep -l 'role="tablist"' -- web/src` | `web/src/routes/albums/ViewTabs.svelte` |
| `git ls-files web/src/routes/albums/ViewTabs.svelte web/src/lib/components/Tabs.svelte` | `web/src/routes/albums/ViewTabs.svelte` |
| `ls internal/store/migrations \| wc -l` | `24` |
| `git grep -l 'isCompilation' -- internal/subsonic ':!*_test.go' \| wc -l` | `0` |
| `git grep -c -E 't\.genre\|genre IS NOT NULL' -- internal/catalog/browse.go internal/catalog/lists.go` | `internal/catalog/browse.go:3`, `internal/catalog/lists.go:2` |
| `git grep -l 'entered_kind' -- internal cmd web \| wc -l` | `0` |
| `git ls-files internal/catalog/genreops \| wc -l`; `git ls-files web/src/routes/genres \| wc -l` | `0`; `0` |
| `git grep -c -E 'invalid_genre_name\|genre_list_full' -- internal/ops/details.go web/src/lib/copy/deck.ts` | nothing, exit 1 |
| `sha256sum docs/research/2026-12-31-genre-seed.tsv` | a line that begins `99308863` |
| `git grep -c -i 'genre' -- internal/ops/opshttp/openapi.yaml`; `git grep -c 'genres' -- web/scripts/rendered/run.ts` | nothing, exit 1, each |
| `git grep -l 'text-muted' -- web/src \| wc -l` | `0` |
| `bash scripts/check-records.sh docs/decisions` | `check-records.sh: 100 records checked, 0 problems.` |
| `git ls-tree -r --name-only origin/master internal/backup \| wc -l` | `32` |
| `git show origin/master:docs/specs/2026-12-31-operator-backups.md \| grep -m1 '^Status:'` | a line that begins `Status: approved.` |
| Each `git diff --name-only "$B" -- …` command of the spec's "Every task" table and of its tasks (`web/scripts`, `web/scripts/rendered/run.ts`, `internal/harness/corpus`), and `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing each |
| `T ./cmd/dubplate-server -run '^TestGenreFixturesMatchTheServer$'`; the same for `TestGenresRouteIsAnAdmins` | `[no tests to run]` each |
| `check-backlog --due` | `BACKLOG.md:1460: #221 carries no date` |
| `git grep -n -i 'genre' -- README.md docs/server-runbook.md` | nothing, exit 1 |

Not run: `bash scripts/gate.sh --merge`; every rendered test (`TestRendered`, `TestRenderedAlbumsAdmin`,
`TestRenderedHeader`, `TestRenderedWaiting`, and the new `TestRenderedGenres`), since each starts the server and a
browser; `TestQueueFixturesMatchTheServer`, which is built only under the `rendered` tag; and `go tool deadcode
./...`.

The repo's `.vale.ini` lints Go comments only, so `vale` read neither file. `tellgrader --register docs` reported no
finding on either. `claude-chain-stops` printed no line for the spec, which means no task stops for Geoff.

A new page needs no edit to `docs/specs/2026-09-24-visual-identity-design.md`: it names the admin's pages as a group,
"an admin's pages under "Run the server"", and `d24aa728` edited it only for a link every member sees.

## Minutes

`task-report --repo dubplate`, 2026-12-02 to 2027-01-01: planned minutes have a median of 85 and a 90th percentile of
90. Actual minutes have a median of 86 and a 90th percentile of 164. Actual over planned is 1.1 at the median and 2.0
at the 90th percentile. Local gates take a median of 31.2 minutes a task and the wait on CI 68.7, and the median task
has one fix round. Of 228 planning misses in 114 of 181 merged pull requests, 82 were the file list, 43 a gap in the
design, 31 a mechanism, 29 a stale fact, and 25 a conflict.

The tool lists no task by name, so the like tasks are read from two earlier specs' plans. Their actual minutes are
not in the tool's output.

| Like task | Spec | Planned |
| --- | --- | --- |
| `report-page`, a new page with its route, menu entry, and rendered rows | `2026-12-28-queue-pages.md` | 90 |
| `waiting-count`, one value from the server to the header | the same | 45 |
| `upload-decide`, a form that gains fields | the same | 90 |
| `sign-out-record`, one new store-backed rule and its wiring | `2026-12-31-operator-backups.md` | 90 |
| `typed-names-cap`, one limit on typed input | the same | 40 |

| Task | Minutes | Why |
| --- | --- | --- |
| `mb-genres` | 60 | One decode, one field, two tests |
| `app-dates` | 50 | One type, one sort, three literal tests |
| `shared-tabs` | 30 | One component moved, one caller |
| `album-kinds` | 90 | A migration's eleven-file footprint, one function, three writers |
| `apps-kinds` | 60 | One read, one wire type |
| `genre-seed` | 90 | A migration's footprint, a seed of 767 rows and 1,600 names, the fold, a generator |
| `genre-fill` | 90 | The lookup, the two-level pick, one writer, a test over recorded replies |
| `genre-refill` | 70 | The file step and the repair path |
| `apps-genres` | 75 | Five reads and their answers, and the spelling apps get |
| `entered-kind` | 80 | A migration, three channels, the document |
| `kind-field` | 60 | One field in two forms, rendered rows |
| `genre-list-ops` | 90 | A new package, its wiring, three operations, the pick for every album, two details, the record |
| `genres-page` | 90 | A new page, as `report-page` was, that lists and ticks and does nothing else |
| `genre-change-ops` | 90 | Three operations, with the merge that two of them share |
| `genres-page-add` | 60 | One panel and its refusals |
| `genres-page-changes` | 80 | Two menus and three panels on a page that exists |

The sixteen plan 1,165 minutes and none passes 90. One `admit-fill` task would have held two migrations. It became
`album-kinds`, `genre-seed`, `genre-fill`, and `genre-refill`. The grouping, the folds, and the move put the page
past 90 minutes as two tasks, and the add became a third, `genres-page-add`.

The commonest miss is the file list. So each task's `Files:` names catalog and store test files with care: a
migration's task takes `internal/store/*_test.go` whole, and no task takes `internal/catalog/*_test.go`, because
the other chain edits two files that glob would cover.

## Spend

No usage reading was taken for this spec. The operator-backups spec scaled nine tasks to 10 to 20 points of the week.
Sixteen tasks, one of them on Sonnet, scale to 18 to 36 points, none of it Fable's. That is an estimate, not a
measurement.

## The denials log

`~/.local/state/claude-denials.jsonl` holds 51 refusals since 2026-12-01, seven of them in dubplate: a Python script
that spliced a file under a worktree's `web`, a heredoc that rewrote `.gitleaksignore`, a `sed -i` mutation chained
with `go test`, a `gh pr merge` chained with other commands, a long `grep` pipeline, a Python edit of a spec's
`Status:` line, and a Python edit of `internal/store/owners_test.go`. Every command in the spec's task tables is a
single `go test`, `git`, `ls`, or `bash scripts/…` call, or the build-then-test pair "Run X" names. None is of those
seven kinds. The tasks that edit `owners_test.go`, `layering_test.go`, and `privilege_test.go` edit them with the
Edit tool.

## Two chains in one checkout

`docs/specs/2026-12-31-operator-backups.md` runs from this checkout in the tab `operator-backups-chain`. Its tasks
still to merge are `snapshot-verb` (#228), `test-footing`, `restore-out`, `doctor-rows-out`, `backup-out`,
`backup-docs`, and `sign-out-record`. Under `Merge rule: deviation` a `Files:` glob bounds the builder and the
reviewer; `claude-show-merge` sends a task back when master changed a file in its pull request since the merge base,
whichever chain merged first, and the second send-back is the last.

| That chain's task | Files it shares with this work |
| --- | --- |
| `restore-out`, `doctor-rows-out`, `backup-out` | `internal/store/*_test.go`, `cmd/dubplate-server/olderstore_test.go` beside other `cmd` tests, `internal/ops/**`, `internal/archtest/layering_test.go`. Their globs name `internal/catalog/**`; that spec's research names `tracks.go`, `tracks_test.go`, `repairs_closed.go`, `repairs_closed_test.go`, and a comment in `collection.go` |
| `backup-docs` | A comment in `internal/intake/config.go` and in `cmd/dubplate-server/folderadmit.go`; two `internal/settings` tests |
| `sign-out-record` | `cmd/dubplate-server/servewire.go`, `servewire_test.go`, `web/scripts/rendered/run.ts`, and record 0103, with the pin `103 records checked` |

So three things are free today: the MusicBrainz engine, the subsonic answers other than `art.go`, and
`internal/catalog/browse.go`. A migration waits for `backup-out`, whose merge shows as `internal/backup` leaving
`origin/master`. A new operations package, a new page, and the record wait for that spec to read `Status: done`.
`entered-kind` adds fields to operations that exist, edits no wiring, and so needs only the first wait.
