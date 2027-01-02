# Spec: kinds and genres

Initiative: dubplate-server
Status: approved. Geoff approved the spec and its merges on 2027-01-01, by answering "approved".
Amended: 2027-01-01, on Geoff's "recomendations accepted". `app-dates`, `apps-kinds`, and `apps-genres` may
update the pinned difference counts in `cmd/harness/grade_dubplate_test.go`.
Amended: 2027-01-01, on Geoff's "Yes." `genre-list-ops` may change `cmd/dubplate-server/servewire_test.go`, and
`genres-page-changes` may change `README.md` and `docs/server-runbook.md`. The records pass with whatever count
master holds, since backlog #529 may add a record.
Merge rule: deviation

## Intent

Geoff, in the brainstorm behind this spec: "I'd like to brainstrom the next round of work progressing dubplate
towards its release. It needs to be something that can run alongside the operator-backups chain." He chose
"Let's work on 1.", which gave each album its kind, original year, disc titles, and genres, and ended: "Music apps
receive all of it, and admins get the Genres page." On the list: "The list should represent music in general
rather than just my list. Perhaps we should give admins a more complete list to chose from?", then "With defaults
selected.", and admins can "add new genres as well if they like." Also: "being able to organize and categorize in
a way that works with subsonic clients is imporant."

He read the finished spec and reopened the genre design: "Should there be a list of "primary" genres that is
smaller and (somewhat) universally accepted, as well as a broader list?" Then: "We could even borrow from Discogs
is that's well-established.", "Is there any reason not to borrow the genre/style naming convention for Discogs?",
and "When we talk to music apps, they can all be genres."

After the first design was played back he said "That looks correct.", which still covers the kinds, dates, and
disc titles. The list now has two levels, with Discogs' two words for them. A genre is one of the broad ones, such as
Electronic. A style belongs to exactly one genre, as Trip Hop belongs to Electronic. A genre always shows. A style
shows when an admin has ticked it. An album shows its genres and its ticked styles, and music apps receive both
as genres.

The first reader this serves is a record collector, who files music by kind and genre and browses by both in a
music app. dubplate suggests no music, so a genre here is a shelf label. The work belongs to milestone `library`
and closes none.

| # | Goal | Tasks |
| --- | --- | --- |
| 1 | Music apps receive the original release date, and an album with no year sorts last | `app-dates` |
| 2 | A matched album keeps its kinds, one main and any others, its compilation flag, and its disc titles. A song on its own is a one-song album of kind `song` | `album-kinds` |
| 3 | Music apps receive kinds, the flag, and disc titles. A song goes out as a single | `apps-kinds` |
| 4 | Each album gets up to three genres, main first, and up to six styles, from MusicBrainz's genre names for the album, then the artist's, then the file's tag. The names are kept, so a change to the list picks again with no fetch | `mb-genres`, `genre-seed`, `genre-fill`, `genre-refill` |
| 5 | Music apps receive an album's genres and ticked styles as one list of genres, main genre first and with no comma in a name, and never see a count of music a member can't see | `apps-genres` |
| 6 | The unlisted-music form asks for the kind | `entered-kind`, `kind-field` |
| 7 | An admin keeps the list on a Genres page. It starts as Discogs' 15 genres and 752 styles, 18 of them ticked. The admin ticks and unticks a style, adds, renames, and merges either, moves a style to another genre, and removes a genre into another | `shared-tabs`, `genre-list-ops`, `genres-page`, `genre-change-ops`, `genres-page-add`, `genres-page-changes` |
| 8 | Genre tags inside files stay as they are, and no change to the list writes to a music file | `genre-list-ops`, `genre-change-ops`, record 0104 |

Not in this spec: editing one album's kind, genres, or styles; any lookup against Discogs, whose names alone are
borrowed; formats such as 7-inch and cassette; record sides; the `opacity-80` sweep (#414) and every shared style
this page doesn't use; the album a song came from (#467); the per-library model (#334); a deploy.

**Held for Geoff.** These points differ from what he confirmed, or were never put to him.

| Point | What the spec does |
| --- | --- |
| Moving a style | New since he last read. `move_style` puts a style under another genre, or makes it a genre of its own. Discogs files Country under Folk, World, & Country, and Metal and Punk under Rock, and an admin may disagree |
| The page's layout | No mockup draws styles under genres. The mockup's row, menu, and panel forms are kept. The grouping, and the closed fold that holds each genre's styles on `All`, are this spec's (`genres-page`) |
| "The automatic fill never changes genres set by hand" | Nothing sets a genre by hand until the library pages, so no column marks one, and the mockup's line `Music whose genres a member set stays where it is.` waits. Record 0104 states the rule |
| "One to three" genres | An album whose names lead nowhere has no genre |
| Which kind is main | Soundtrack, DJ mix, mixtape, live, demo, spoken word, remixes, compilation, then the primary type. `RULINGS.md` gives no order, and the mockup's code tests mixtape and DJ mix first and soundtrack last |
| The name apps get | New since he last read. Symfonium, an Android app, splits a genre's name at a comma. So apps get `Folk World & Country`, and the web keeps `Folk, World, & Country` (`apps-genres`) |
| Words no mockup gives | Tabs `Shown, N` and `All, N`. Search `Find or add a genre or style` and `No genre or style is called “X”.`. The fold's `N styles` and `1 style`. Adding: `Under`, `Choose one`, `A genre of its own`, `Add “X”`, `Added <name>.`. Menus: `Move to another genre`, `Remove`. Moving: `Move`, `Moved <n> to <to>.`, `<n> is now a genre.`. Removing a genre with no album: `Merge it into:`, `Remove`. Refusals: `That name can’t be used.`, `The list is full.`. The rename line without "and smart playlists". The removal line counting albums, where the mockup tallies each kind. The field label `Kind` and its eleven names. The mockup's line `Members and music apps see only the genres that have music.` is dropped, since it leaves out styles |

The list starts as the 15 genres below and 752 styles, each under one genre. `genre-seed` has the source.

| Genre | Styles | Ticked at the start |
| --- | --- | --- |
| Blues | 16 | none |
| Brass & Military | 6 | none |
| Children's | 4 | none |
| Classical | 77 | none |
| Electronic | 144 | Ambient, House, Techno |
| Folk, World, & Country | 143 | African, Country, Folk, Singer-Songwriter |
| Funk / Soul | 16 | Contemporary R&B, Funk, Gospel, Soul |
| Hip Hop | 37 | none |
| Jazz | 28 | none |
| Latin | 68 | none |
| Non-Music | 27 | Comedy |
| Pop | 41 | none |
| Reggae | 19 | Ska |
| Rock | 117 | Alternative Rock, Indie Rock, Metal, Punk |
| Stage & Screen | 9 | Soundtrack |

The work fails if a genre answer counts music a member can't see, if a change to the list writes to a music file,
if a style can end up under a style, or if a check ends weaker than it began.

## Approaches

| Approach | Verdict |
| --- | --- |
| The plainest: write each album's genres into its files' tags and go on answering from `tracks.genre` | Every rename, merge, and removal rewrites music files. Geoff's design keeps the files as they are |
| Send MusicBrainz's genre names to apps as they come | 267 distinct names over 162 recorded releases (`research`, "The recorded replies"), and no list an admin keeps |
| One short list, where a genre off the list sent its music to a broad one until ticked: this spec's first design | An album showed at one level only. Tick Trip Hop, and those albums left Electronic. Every removal also had to ask where its albums go |
| Chosen: Discogs' genres and styles | The 15 genres are the small, widely known list Geoff asked about, and the styles are the broad one. Collectors know both from Discogs, and AllMusic uses the same two words. An album shows at both levels. Discogs' data is CC0 |
| Keep only the raw names and look them up on every read | Each genre answer would look up every name of every album |
| Chosen: rows in `album_genres`, picked when written, with MusicBrainz's names kept on the album | A list change picks again from kept names, with no fetch and no file write |
| Copy beets' genre tree | Its MIT notice would come along. Its genre list was scraped from Wikipedia, and Geoff named Discogs |

## When it goes wrong

| Limit | Value | Why |
| --- | --- | --- |
| Genres an album | 0 to 3 | Goal 4; none when no name leads anywhere |
| Styles an album | 0 to 6, ticked or not | On the recorded replies one album in 162 reaches six |
| A name | 1 to 64 bytes, no control or direction character, and a fold that isn't empty | The longest seeded name is 27 bytes |
| Genres and styles together | 1,000 | 767 at the start; bounds the page's list |
| Rows in `genre_names` | 5,000 | 1,600 at the start |
| Kept MusicBrainz names | 50 for the album and 50 for the artist, counts of 1 or more | Bounds the stored column; a vote count can be zero or below |
| A genre kept by the pick | At least half the top genre's votes | Drops a genre only a few people voted for |
| A style kept by the pick | At least a third of the top kept style's votes | On the recorded Paranoid it keeps Metal and Heavy Metal and drops Hard Rock |
| Spend | 18 to 36 points of the weekly limit, none of it Fable's | An estimate scaled from the other chain's (`research`, "Spend") |

| What fails | What happens |
| --- | --- |
| No name leads anywhere | The album has no genre. Apps get no `genre` and an empty `genres` |
| A stored match older than `mb-genres` | It holds no names, so the file's tag decides |
| A change to the list fails partway | It is one transaction, and nothing changes |
| A rename to another row's name | A merge |
| A genre renamed to a style's name | `invalid_request`, with the detail `invalid_genre_name`; nothing is written |
| A removal with no target, or with the genre itself as the target | `invalid_request`. So the last genre can't be removed |
| A style moved under a style, or a style named as `add_genre`'s genre | `invalid_request` |
| A refused name | `invalid_request`, with the detail `invalid_genre_name`; nothing is written |
| A 1,001st row, or a 5,001st name | `invalid_request`, with the detail `genre_list_full`; nothing is written |
| An entered kind outside the eleven | `invalid_request`; nothing is stored |
| A kind entered for separate tracks | Ignored; the album is a `song` |

## Run rules

| Cause | Rule |
| --- | --- |
| The first wait | `album-kinds` adds a migration, whose tests `backup-out` also edits. A tick launches it only when `git fetch` and then `git ls-tree -r --name-only origin/master internal/backup \| wc -l` print `0`. Today that prints `32` |
| The second wait | `genre-list-ops` edits `cmd/dubplate-server/servewire.go` and adds a record, and `genres-page` edits `web/scripts/rendered/run.ts`. A tick launches `genre-list-ops` only when `git fetch` and then `git show origin/master:docs/specs/2026-12-31-operator-backups.md \| grep -m1 '^Status:'` print a line that begins `Status: done`. Today it begins `Status: approved` |
| A task launched early | It builds anyway, and `claude-show-merge` sends back whichever task merges second. The second send-back is the last, so a tick never launches ahead of a wait |
| The other chain's catalog globs | Its `Files:` lines name `internal/catalog/**`; its research names five files there, none of them this spec's. If its pull request changes `internal/catalog/browse.go` first, `app-dates` rebases once |
| A migration's number | Each takes the next free number, and no shipped migration is edited (record 0059) |
| The seed file | `docs/research/2026-12-31-genre-seed.tsv` is the list's source, and no task edits it. A change to the start data is an amendment to this spec |
| Fixtures | Every new fixture is invented. None is copied from a recorded reply, and the seed holds names only, never which album has which genre. `genre-fill`'s one test of recorded replies reads three of them where they lie |
| A check this spec edits | Only the ones "Checks this spec edits" names. Any other failing test means the code is wrong |
| Dead code | `go tool deadcode ./...` stays quiet, and nothing joins `scripts/deadcode-exclusions.txt` (record 0050) |
| Hooks and callers | Every task is neutral against the forward-hooks list (record 0047). Each new export has its production caller in the task that adds it (record 0049; `research`, "Forward hooks and callers") |
| A word a person reads | The mockup's, where it has one. Otherwise the table in the task. A word neither gives is the shortest plain line, named in `## Calls to check` |
| A product call with no precedent | Take the option cheapest to undo, and name the one passed over in `## Calls to check` |
| A clause expires with CI pending | A goal's time clause is twice the task's minutes |
| A mutation proof | Edit with the Edit tool, run the test as its own call, revert as its own call |
| Two chains in one checkout | This chain runs in its own tab, beside `operator-backups-chain`. Each tick reads only its own spec. A pull or a push that meets the other chain's waits for the next tick |
| `.claude/`, `BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md` | No task edits them |

## Checks this spec edits

No check is weakened. Each edit below adds a subject or moves an assertion to the value the design gives.

| Check | Task | Change |
| --- | --- | --- |
| `TestBrowse`, `TestAlbumLists`, `TestSearch` (`internal/subsonic`) | `app-dates`, `apps-kinds`, `apps-genres` | The literal answers move the year from `releaseDate` to `originalReleaseDate`; then gain `"releaseTypes":["album"]` and `"isCompilation":false`; then read the genre from the album's rows. No other field changes |
| `TestGradeDubplateUnledgered` (`cmd/harness`) | `app-dates`, `apps-kinds`, `apps-genres` | The three pinned counts of differences from Navidrome, and the test's comment, move to what the task's new answer fields produce. The pull request shows that those fields account for every count that moves |
| `TestAdmissionFacts` and `admissionFacts` | `album-kinds`, `genre-fill`, `genre-refill` | Rows are added for `albums.kind`, `other_kinds`, `compilation`, `disc_titles`, `mb_genres`, and `album_genres`. None leaves |
| `internal/store/*_test.go`, `cmd/dubplate-server/olderstore_test.go` | `album-kinds`, `genre-seed`, `entered-kind` | Each migration's number, fixture, and column lists, as `6c20c412` did for 0024 |
| `internal/store/owners_test.go` | `genre-seed`, `genre-fill`, `genre-list-ops` | `genres`, `genre_names`, and `album_genres` join `tableOwners` as `{round: "library"}` with the migration. `album_genres` moves under the catalog with its first writer, and the other two with theirs |
| `internal/archtest/layering_test.go` | `genre-list-ops` | A row for `catalog/genreops`, as `queue/queueops` has |
| `internal/ops/privilege_test.go`, `internal/ops/opshttp/document_test.go` | `genre-list-ops`, `genre-change-ops` | Six admin operations join the pinned lists |
| `web/scripts/rendered/header.ts`, `web/scripts/gates/deck-coverage.ts` | `genres-page` | `Genres` joins the admin's entries after `Members`, and the page's copy module joins the gate |
| `internal/ops/details.go`, `web/src/lib/copy/deck.ts` | `genre-list-ops` | Two details, `invalid_genre_name` and `genre_list_full`, each with its deck line |
| The record count | `genre-list-ops` | One more than master holds |

## Sources

| Mechanism | Kind | Source |
| --- | --- | --- |
| The two words and the 15 genres | Documented | Discogs, Database Guidelines 9, lists the 15 genres and says a style is "basically the same as a sub-genre": `https://support.discogs.com/hc/articles/360005055213-Database-Guidelines-9-Genres-Styles`. AllMusic uses the same two words: `https://www.allmusic.com/faq/topic/styles` |
| Discogs' names may be checked in | Documented | `https://data.discogs.com/`: the dumps are "made available under the CC0 No Rights Reserved license". The names come from `https://github.com/hastefuI/discogs-dataset-genres-styles`, 15 genres and 757 styles of the December 2026 data, which gives no style its genre |
| Each style's genre | Counted; `research`, "How the seed was made" | The December 2026 masters dump, 2,619,228 masters: for each style, the commonest genre on the masters that carry exactly one genre. An older public mapping, `https://gist.github.com/quantixed/d33a2ab9bcc3c4d10e97475a6b12ac6f`, agrees on 568 of the 581 styles it can be checked against |
| Genres arrive with the release lookup | Documented, shipped here | MusicBrainz: "you can use inc=genres to get all the genres everyone has proposed for the entity"; `client.go:38-43` asks for them; 162 of 174 recorded replies carry one |
| A count can be zero or below | Documented | MusicBrainz: "Downvoting is the inverse operation, and will subtract 1 from the tag's vote count." |
| MusicBrainz's names may be checked in, its assignments may not | Documented | MusicBrainz: core data is CC0 and lists genres by "Name, aliases, disambiguation comment, MBID."; "tags (including genre associations)" are CC BY-NC-SA 3.0 |
| The fold | Documented pieces, assembled here | `go doc strings.ToLower`: "ToLower returns s with all Unicode letters mapped to their lower case." `go doc golang.org/x/text/unicode/norm Form.String`: "String returns f(s).", with `NFD` "Unicode Normalization Form D". `go doc unicode.IsLetter`: "IsLetter reports whether the rune is a letter (category L)." `go doc unicode.IsDigit`: "IsDigit reports whether the rune is a decimal digit." A combining mark is neither, so it drops with the punctuation. `TestGenreKey` proves the whole |
| The two dates | Documented | OpenSubsonic: `originalReleaseDate` is "Date the album was originally released."; `releaseDate` is "Date the specific edition of the album was released." |
| `releaseTypes` as MusicBrainz's names in lowercase | Assembled from documented pieces; the code of nine apps read | `research`, "How music apps read genres and kinds": no app fails on a kind it doesn't know. Supersonic shows `dj-mix` and `mixtape/street` as an album. OpenSubsonic: "The types of this album release. (Album, Compilation, EP, Remix, …)." It fixes no list. Navidrome sends `album.Tags.Values(model.TagReleaseType)`, read from `musicbrainz_albumtype` |
| No comma in a genre's name sent to an app | Documented by the app's developer | Symfonium, on a Navidrome server: "Yes the interface always split by ,." (<https://support.symfonium.app/t/14399>). The nine apps whose code was read take a name whole, commas and slashes included |
| `isCompilation` from the Various Artists flag | Documented | OpenSubsonic: "True if the album is a compilation."; Navidrome: `dir.IsCompilation = album.Compilation`, read from the `tcmp` and `compilation` tags, the value `Comp` carries |
| A JSON column on the album | Shipped here | `release_links` in `0013_matched.sql:16` |
| A new field reaches the stored match with no probe change | Shipped here | `internal/intake/probe.go:54` stores the whole `AppliedRelease` |
| A test that reads recorded replies where they lie | Shipped here | `internal/intake/probe_incomplete_test.go:27`, `const corpusCases = "../../corpus/cases"` |
| A program under `tools/` with its own `main` | Shipped here | `tools/close-evidence` |
| Operations beside the package that owns the tables | Shipped here | `internal/queue/queueops` and its row in `layering_test.go:125` |
| Tabs that open on Enter, not on an arrow key | Shipped here | `web/src/routes/albums/ViewTabs.svelte`; rendered row `albums-admin/tabs` |
| A fold that starts closed | Shipped here | The native `<details>` in `web/src/lib/upload/rows/Earlier.svelte` |
| The pick and its two bars | Invented | `TestGenrePick` and `TestRecordedRepliesPick` prove it. Run over the recorded replies, every release with a genre name gets a genre (`research`, "The recorded replies") |

## Assumptions

| Assumption | Proof today | Who rests on it |
| --- | --- | --- |
| The least proven: closed iPhone apps such as Arpeggi, Narjo, and play:Sub read a slash in a genre's name, and the less common kinds, as the apps in `research` do | None. Two searches found nothing published either way | `apps-kinds`, `apps-genres` |
| The other chain changes no catalog file but the five its research names | Its `Files:` lines and research read on `4934ea73` | `app-dates`, and every task after the first wait |
| A matched album's `year` is its original year | `applied.go` copies the release group's date over the release's whenever the group has one; MusicBrainz's rule for that date was not found in its documentation | `app-dates` |
| MusicBrainz's names go on leading to the list | 1,590 of the 1,613 recorded name-on-release pairs lead to a row, and 255 of the 267 names | `genre-fill` |
| A test fixture tagged `Jazz` still answers `Jazz` | The name leads to the seeded genre Jazz | `apps-genres`, through `TestRestContractLists` |
| The seed file is the one approved | `sha256sum docs/research/2026-12-31-genre-seed.tsv` begins `99308863` | `genre-seed` |
| There is no production data | Geoff | The three migrations, which fill nothing in but the seed |
| `TestUploadFixturesMatchTheServer` fails here only for a stale web build | Its message names a missing `report.html` | `entered-kind` |

## Files

`research`, "Searches behind the file list", gives each search and its count, and "The design in full" gives the
tables, the fold, the pick, each operation's rule, and the kinds. `research` is
`docs/research/2026-12-31-kinds-and-genres.md`.

## Commands against the denials log

The last 30 days' refusals in this repo include a Python edit of `internal/store/owners_test.go`, a `sed -i`
mutation chained with `go test`, and a `gh pr merge`. A task edits with the Edit tool, runs each test as its own
call, and never merges.

## Calls Claude made

Geoff's words settle the eight goals and the two levels. These are Claude's.

1. Counts decide each style's genre: the commonest genre on Discogs masters that carry one genre. So Ska and Dub
   sit under Reggae; Ska had Reggae on 3,355 such masters and Rock on 3,000.
2. Seven of Discogs' 757 styles are left out: Classical, Hip Hop, Latin, and Reggae, which are genres' names;
   `Crossover thrash` and `Bossanova`, which double another spelling; and `Bultrón`, which is on no master.
3. Metal, under Rock, and Singer-Songwriter, under Folk, World, & Country, are added. Both are MusicBrainz genre
   names, and both start ticked.
4. The 18 ticked styles are the ones in the Intent table.
5. `move_style` exists, for the admin who would file Country, Metal, or Punk elsewhere.
6. The fold drops spaces and punctuation, so `Hip-Hop` and `Hip Hop` are one name, and reads `&` as "and".
7. One name may lead to several rows: `heavy metal` leads to Heavy Metal and to Metal, so a broad ticked style
   gathers its kin.
8. A genre stays at half the top genre's votes, and a style at a third of the top style's. An album keeps three
   genres and six styles, unticked styles among them, so ticking one style never pushes out another.
9. The list holds 1,000 genres and styles and 5,000 names, and a name is 64 bytes at most.
10. Every change to the list but a tick picks again for every album and writes only the albums that change.
    Adding asks nothing, and matching albums get the new name at once.
11. A style is never removed, only unticked. Removing a genre always names a target, so no message has to say
    whether hidden albums have it. A merged row is deleted, and its names lead to the row that stays.
12. Both levels share the table `genres`, and the column is `style_of_genre_id`, by record 0041.
13. A program, `tools/genre-seed`, writes the migration's seed from the file, so the fold has a caller when it
    lands. The name lookup lands in `genre-fill`, with its first caller.
14. The three tables arrive in one migration, listed for the round `library` until each has a writer.
15. The file's genre stays in `tracks.genre` alone; the JSON column holds only MusicBrainz's names.
16. The album's names add the release group's and the release's counts.
17. `song` is stored in `kind`, beside `unit = 'track'`. An entered kind is ignored for separate tracks, since
    the unit isn't known at every channel.
18. An entered year goes out as `originalReleaseDate`, and unlisted music is never a compilation.
19. `albums.original_year` stays a column, and the sort reads it first.
20. `mb-genres` stores a field whose first reader arrives in `genre-fill`; its caller is the probe.
21. Record 0104 is written by `genre-list-ops`, the first task after records 0101 to 0103 exist, though
    `genre-fill` builds on the decision.
22. The tabs move to a shared component in their own task. `text-muted` lands with the page, and `list-dense`
    and `page-tabs` aren't built.
23. On the page, styles sit under their genre. On `All`, each genre's styles are in a fold that starts closed,
    which keeps 752 checkboxes out of the tab order. A search looks through every row, whichever tab is open.
24. The page's counts are of albums the admin can see, as the mockup's are.
25. The add form's select is required by the browser's own check, so no new error line is written.
26. The page arrives in three tasks: ticking, then adding, then the menus.
27. No task carries a `Wait:` line; `standards:visual-verifier` reads each scene against the mockup.
28. Apps get each name with its commas left out, whoever wrote it. A slash and an ampersand stay. An app's name is
    matched by its fold, so either spelling finds the albums.

## Backlog sweep

Run by hand by `standards:backlog-sweep`'s scoped method. A full sweep is due: `check-backlog --due` printed
`BACKLOG.md:1460: #221 carries no date`. Approving this spec approves these verdicts.

| Item | Verdict |
| --- | --- |
| #467 | keep: the album a song came from, for the library pages |
| #414 | keep: the page adds `text-muted`, and the `opacity-80` sweep over 20 files stays |
| #334 | keep: the per-library model is its own spec |
| #60, #57, #83, #85, #90, #190, #329, #332, #469 | keep: `#milestone:library`, and no task changes what each asks |
| #393 | keep, reworded: after `app-dates` an empty `releaseDate` is one more difference from Navidrome's sessions |
| The corpus note at line 1010 | keep: a public corpus has `tags` and `genres` stripped first, which the fixtures rule here agrees with |

## Proposed records

The text is in `research`, "Record texts", under 200 words. `genre-list-ops` writes it as Accepted.

| Record | Title | Task |
| --- | --- | --- |
| 0104 | Genres live in the library | `genre-list-ops` |

## Tasks

| Task | Parent | Hold | Waits on the other chain | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
| `mb-genres` | none | | | 60 | security | Opus, medium |
| `app-dates` | none | | | 50 | security | Opus, medium |
| `shared-tabs` | none | | | 30 | svelte, a11y | Sonnet, medium |
| `album-kinds` | none | | the first wait | 90 | security | Opus, medium |
| `apps-kinds` | `album-kinds` | `app-dates` | | 60 | security | Opus, medium |
| `genre-seed` | `album-kinds` | `apps-kinds` | | 90 | security | Opus, medium |
| `genre-fill` | `genre-seed` | `mb-genres` | | 90 | security | Opus, medium |
| `genre-refill` | `genre-fill` | | | 70 | security | Opus, medium |
| `apps-genres` | `genre-refill` | | | 75 | security | Opus, medium |
| `entered-kind` | `album-kinds` | `apps-genres` | | 80 | security | Opus, medium |
| `kind-field` | `entered-kind` | | | 60 | svelte, a11y, visual | Opus, medium |
| `genre-list-ops` | `genre-refill` | `kind-field` | the second wait | 90 | security, svelte, a11y | Opus, medium |
| `genres-page` | `genre-list-ops` | `shared-tabs` | | 90 | security, svelte, a11y, visual | Opus, medium |
| `genre-change-ops` | `genre-list-ops` | | | 90 | security | Opus, medium |
| `genres-page-add` | `genres-page` | | | 60 | security, svelte, a11y, visual | Opus, medium |
| `genres-page-changes` | `genres-page-add` | `genre-change-ops` | | 80 | security, svelte, a11y, visual | Opus, medium |

The sixteen tasks plan 1,165 minutes. The first three share no file and start together, as `genres-page` and
`genre-change-ops` do later; the rest run one at a time. `research`, "Minutes", has the like tasks.

`standards:diff-reviewer` reads every task. Security is `standards:web-auth-security-reviewer`, svelte is
`standards:svelte-reviewer`, a11y is `standards:daisyui-a11y-reviewer`, and visual is `standards:visual-verifier`.
Every Go task touches an `auth-data` path, loads `go-conventions`, and writes its tests first. Every web task
loads `frontend-design`, `daisyui`, `design-refinement`, and `writing-voice`, follows
`docs/specs/2026-09-24-visual-identity-design.md`, takes its icons from the set in use, and never uses Survey.

Outside input is every genre name and count MusicBrainz sends, every genre tag in an uploaded file, every kind a
member's request carries, and every name an admin types. Nothing trusts it: a MusicBrainz name is cleaned, capped,
and counted before it is kept; a file's tag only ever selects rows already on the list; a kind is one of eleven
or refused; and an admin's name is folded and checked before a row is written.

`B` is `$(git merge-base origin/master HEAD)`. `T` stands for `go test -count=1 -v`. "none" under Today means the
test doesn't exist, and the command prints `[no tests to run]`. "Run X" means `npm run build --prefix web`, then
`go test -tags rendered -count=1 -timeout 30m -run '^X$' -v ./cmd/dubplate-server` with its output sent to a file
and read there, as the queue-pages chain ran it; a row holds when that file has `--- PASS: X/<row>`. A scene is a
row that writes a screenshot to `rendered-captures/` at 390 and 1280, and the task reads each one against the
mockup. Today's outputs were read on `4934ea73`. Each "tests can fail" row names a change and the test it must
fail; `## Proofs` holds both and the `--- FAIL` output.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The full gate passes on the head | `bash scripts/gate.sh --merge` | not run | `gate exit: 0` |
| The other chain's last files are untouched | `git diff --name-only "$B" -- internal/backup internal/auth internal/settings internal/config internal/intake/config.go cmd/dubplate-server/servewire.go cmd/dubplate-server/servewire_test.go cmd/dubplate-server/folderadmit.go web/scripts/rendered/run.ts docs/decisions docs/server-runbook.md README.md` | nothing | nothing; for `genre-list-ops`, `servewire.go`, `servewire_test.go`, and the record; for `genres-page`, `run.ts`; for `genres-page-changes`, `README.md` and `docs/server-runbook.md` |
| Tasks 1 to 3 stay out of the files that wait | `git diff --name-only "$B" -- internal/store internal/ops cmd internal/catalog/tracks.go internal/catalog/tracks_test.go internal/catalog/repairs_closed.go internal/catalog/repairs_closed_test.go internal/catalog/collection.go ':!cmd/harness/grade_dubplate_test.go'` | nothing | nothing |
| The ledgers and the seed file are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude docs/research` | nothing | nothing |
| No shipped migration changes | `git diff --name-only --diff-filter=MD "$B" -- internal/store/migrations` | nothing | nothing |
| The dead-code list doesn't grow | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing |
| No recorded reply and no tag writer changes | `git diff --name-only "$B" -- corpus internal/harness/corpus internal/engine/tagio` | nothing | nothing |
| The records pass | `bash scripts/check-records.sh docs/decisions` | `100 records checked, 0 problems` | `0 problems`, with whatever count the head holds; record 0104 is there from `genre-list-ops` on |
| Owners and layers hold | `T ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `T ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |

### Task 1: `mb-genres`

Name: mb-genres
Files: `internal/engine/musicbrainz/*.go`, `internal/engine/musicbrainz/testdata/**`, `internal/intake/probe_genres_test.go`
Parent: none

The release lookup already asks for genres, and `release.go` decodes none. The task decodes the `genres` list on
the release, on its release group, and on each credited artist, and puts the result on `AppliedRelease` as
`Genres`, a field that is no tag, as `Links` is. It has two lists of name and count. `Album` adds the release
group's and the release's counts by name. `Artist` adds the credited artists', and is empty when `Comp` is set.
Each list keeps counts of 1 or more and names of 64 bytes or fewer, sorts by count and then name, and stops at 50.

The probe stores the whole applied release, so the field reaches `match_candidate` with no change to the probe.
Its fixtures are invented replies. The harness's 53 tag keys and its recorded replies stay as they are.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Genres are decoded, summed, and bounded | `T ./internal/engine/musicbrainz/ -run '^TestAppliedReleaseGenres$'` | none | `--- PASS`, on literal lists: a name on the group and the release has both counts added; counts of 0 and -1 are left out; a 65-byte name is left out; a 51st name is left out; a `Comp` release has no artist names |
| 2 | The probe stores them and admission can read them | `T ./internal/intake/ -run '^TestProbeStoresGenres$'` | none | `--- PASS`: the stored JSON holds the literal lists under `release.genres`, and `readStoredMatch` returns them |
| 3 | The 53 tag keys are unchanged | `T ./internal/harness/corpus/conform/ -run '^TestAppliedFieldsAgreeWithCorpus$'` | `--- PASS` | `--- PASS`, with that folder untouched |
| 4 | The tests can fail | `## Proofs` | no pull request | `group-only` (the release's counts dropped), `keep-zero` (the count test removed), `artist-on-comp` (the `Comp` test removed), each failing claim 1 |

### Task 2: `app-dates`

Name: app-dates
Files: `internal/catalog/browse.go`, `internal/catalog/browse_test.go`, `internal/subsonic/browse.go`, `internal/subsonic/dates_test.go`, `internal/subsonic/browse_test.go`, `internal/subsonic/lists_test.go`, `internal/subsonic/search_test.go`, `cmd/harness/grade_dubplate_test.go`
Parent: none

`albums.year`, `month`, and `day` already hold the original date, and `wireAlbum` sends the year as `releaseDate`.
`AlbumView` gains `Month` and `Day` through `albumColumns` and `scanAlbum`, which every album read shares.
`itemDate` gains `month` and `day`, left out when zero, in JSON and XML. `wireAlbum` fills `originalReleaseDate`
from the three and sends `releaseDate` empty, since no pressing's date is stored. `year` stays.

`ArtistAlbums` orders by `coalesce(a.original_year, a.year)`, with an album that has neither last, then by title
and id as now. `TestGradeDubplateUnledgered` grades dubplate's answers against Navidrome's, so these dates
raise its three pinned counts. #393's hand run will show the empty `releaseDate`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The original date reaches apps | `T ./internal/subsonic/ -run '^TestAlbumDates$'` | none | `--- PASS`, in JSON and XML: 1973-03-01 answers `"originalReleaseDate":{"year":1973,"month":3,"day":1}`, `"releaseDate":{}`, and `"year":1973`; a year alone answers `{"year":1973}`; no year answers `{}` and no `year` |
| 2 | No year sorts last | `T ./internal/catalog/ -run '^TestArtistAlbumsNoYearLast$'`; `git grep -c 'ORDER BY coalesce(a.year, 0)' -- internal/catalog` | none; `internal/catalog/browse.go:1` | `--- PASS`: albums of 1970, no year, and 1965 come back 1965, 1970, none, and an album with `original_year` 1960 and `year` 1990 comes first; nothing |
| 3 | The pinned answers move one field | `T ./internal/subsonic/ -run '^(TestBrowse\|TestAlbumLists\|TestSearch)$'` | three `--- PASS` | three `--- PASS`, each year now under `originalReleaseDate` |
| 4 | The tests can fail | `## Proofs` | no pull request | `still-release-date` (claim 1), `zero-first` (the old order; claim 2) |

### Task 3: `shared-tabs`

Name: shared-tabs
Files: `web/src/lib/components/Tabs.svelte`, `web/src/routes/albums/ViewTabs.svelte`, `web/src/routes/albums/+page.svelte`
Parent: none

`ViewTabs.svelte` is the app's one tab list, drawn with daisyUI's `tabs tabs-border`, and its two tabs are written
into it. The task moves it to `web/src/lib/components/Tabs.svelte` and deletes the old file. The new component
takes `tabs` (a list of `key` and `label`), `selected`, `open`, `label` for the list's name, `id`, and `panelId`.
Its markup, its `move` function, and its `@component` comment's rule stay: the arrow keys, Home, and End move
focus, Enter, Space, or a click opens a tab, and only the chosen tab is in the tab order. The albums page passes
its two tabs and `MEMBER_STATE.al_tabs_label`. No rendered row changes.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | One tab component, in the shared folder | `git ls-files web/src/routes/albums/ViewTabs.svelte web/src/lib/components/Tabs.svelte`; `git grep -l 'role="tablist"' -- web/src` | `web/src/routes/albums/ViewTabs.svelte`; the same path | `web/src/lib/components/Tabs.svelte`; the same path |
| 2 | The albums page's tabs behave as before | Run `TestRenderedAlbumsAdmin` | not run | `--- PASS` on `albums-admin/tabs` and `albums-admin/member` |
| 3 | No row was edited to pass | `git diff --name-only "$B" -- web/scripts` | nothing | nothing |
| 4 | The tests can fail | `## Proofs` | no pull request | `every-tab-stop` (each tab given `tabindex` 0), failing `albums-admin/tabs` |

### Task 4: `album-kinds`

Name: album-kinds
Files: `internal/store/migrations/0025_*.sql`, `internal/store/testdata/fixtures/0025_*.sql`, `internal/store/*_test.go`, `cmd/dubplate-server/olderstore_test.go`, `internal/catalog/kinds.go`, `internal/catalog/kinds_test.go`, `internal/catalog/admit.go`, `internal/catalog/retag.go`, `internal/catalog/facts.go`, `internal/catalog/facts_test.go`, `internal/intake/admit.go`, `internal/intake/admit_matched.go`, `internal/intake/repair_release.go`, `internal/intake/*_test.go`
Parent: none

It launches by the run rule "The first wait". `matchAlbum` drops `AlbumType`, `AlbumTypes`, `Comp`, and every
`DiscTitle` today.

| Part | Rule |
| --- | --- |
| Migration | `albums` gains `kind` (`album`, `ep`, `single`, `live`, `compilation`, `mixtape`, `dj_mix`, `soundtrack`, `remixes`, `demo`, `spoken_word`, `song`; default `album`), `other_kinds` (a JSON list, default `[]`), `compilation` (0 or 1, default 0), and `disc_titles` (a JSON list of `{"disc":N,"title":"…"}`, default `[]`). A row whose `unit` is `track` becomes `song` |
| Kinds | One function in `kinds.go` turns `AlbumTypes` into a main kind and the others, by `research`, "Kinds": the main is the first of soundtrack, DJ mix, mixtape, live, demo, spoken word, remixes, and compilation the release has, else its primary kind, else `album`. The others follow in that order, the primary last. Interview, audiobook, audio drama, and field recording give no kind |
| Writers | `catalog.AddAlbum` and `RenameAlbum` write the four columns. An empty kind is written as `album`. A one-track album is written as `song` with no others, whatever it was given |
| Callers | `matchAlbum` calls the function, passes `Comp`, and gathers one title a titled disc from the tracks' `DiscTitle` |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The columns exist with their checks | `T ./internal/store/ -run '^TestAlbumKindsSchema$'`; `ls internal/store/migrations \| wc -l` | none; `24` | `--- PASS`: a kind outside the twelve is refused, as are text that isn't JSON and a flag of 2, and a `track` row reads `song`; `25` |
| 2 | Types become kinds | `T ./internal/catalog/ -run '^TestKindsFromReleaseTypes$'` | none | `--- PASS` on every row of the research table, each result a literal: `album, compilation, live` gives `live` with `compilation, album`; `other` gives `album`; `album, audiobook` gives `album` alone; `album, dj-mix, mixtape/street` gives `dj_mix` with `mixtape, album` |
| 3 | Admission keeps them | `T ./internal/intake/ -run '^TestAdmissionKeepsKindsAndDiscTitles$'` | none | `--- PASS`: a stored match with two titled discs and a live compilation is read back from `albums` as literals |
| 4 | A repair carries them | `T ./internal/intake/ -run '^TestRepairCarriesKinds$'`; `T ./internal/intake/ -run '^TestRepairKeepsMemberState$'` | none; `--- PASS` | both `--- PASS`, the second with no assertion changed |
| 5 | A song is a `song` | `T ./internal/intake/ -run '^TestOneTrackAlbumIsASong$'` | none | `--- PASS`: a one-track album is `song` with no others; no album of more tracks is |
| 6 | Each fact is listed | `T ./internal/catalog/ -run '^TestAdmissionFacts$'` | `--- PASS` | `--- PASS`, with four rows added |
| 7 | The tests can fail | `## Proofs` | no pull request | `primary-first` (the primary type as the main kind; claim 2), `drop-disc-titles` (claim 3), `song-as-single` (claim 5) |

### Task 5: `apps-kinds`

Name: apps-kinds
Files: `internal/catalog/browse.go`, `internal/subsonic/browse.go`, `internal/subsonic/kinds_test.go`, `internal/subsonic/browse_test.go`, `internal/subsonic/lists_test.go`, `internal/subsonic/search_test.go`, `cmd/harness/grade_dubplate_test.go`
Parent: album-kinds
Hold: app-dates

`AlbumView` reads the four columns, and `wireAlbum` sends them. `releaseTypes` is the main kind and then the
others, each as MusicBrainz's own name in lowercase: `album`, `ep`, `single`, `live`, `compilation`, `soundtrack`,
`demo`, `remix` for `remixes`, `dj-mix` for `dj_mix`, `mixtape/street` for `mixtape`, and `spokenword` for
`spoken_word`. A `song` is sent as `single`, so a one-song album is marked a single. `isCompilation` is new on
the album and is the stored flag, sent true or false. `discTitles` is the stored list. The XML answers carry
the same.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Kinds, the flag, and disc titles reach apps | `T ./internal/subsonic/ -run '^TestAlbumKindsReachApps$'`; `git grep -l 'isCompilation' -- internal/subsonic ':!*_test.go' \| wc -l` | none; `0` | `--- PASS`, in JSON and XML, each answer a literal: `["live","compilation","album"]`; `["dj-mix"]`; `["mixtape/street"]`; `["remix"]`; `["spokenword"]`; a song's `["single"]`; `"isCompilation":true` only with the flag; `"discTitles":[{"disc":2,"title":"Live"}]`; `1` |
| 2 | The pinned answers gain two fields | `T ./internal/subsonic/ -run '^(TestBrowse\|TestAlbumLists\|TestSearch)$'` | three `--- PASS` | three `--- PASS`, each album with `"releaseTypes":["album"]` and `"isCompilation":false` |
| 3 | The tests can fail | `## Proofs` | no pull request | `stored-spelling` (`dj_mix` sent as stored), `song-as-song`, `main-last`, each failing claim 1 |

### Task 6: `genre-seed`

Name: genre-seed
Files: `internal/store/migrations/0026_*.sql`, `internal/store/testdata/fixtures/0026_*.sql`, `internal/store/*_test.go`, `cmd/dubplate-server/olderstore_test.go`, `internal/catalog/genrekey.go`, `internal/catalog/genrekey_test.go`, `internal/catalog/genreseed_test.go`, `tools/genre-seed/**`, `go.mod`, `go.sum`
Parent: album-kinds
Hold: apps-kinds

The list and its names arrive whole, before anything reads them. The source is
`docs/research/2026-12-31-genre-seed.tsv`, whose first two lines explain its three kinds of line, and `research`,
"How the seed was made", says where each came from. `go.mod` changes, so the scoped gate runs in full.

| Part | Rule |
| --- | --- |
| Migration | `genres`: `id`, `name` of 1 to 64 bytes, `name_key` unique, `style_of_genre_id` (NULL for a genre, a `genres` id for a style), `ticked` 0 or 1, and a check that a genre is ticked. `genre_names`: `name_key` and `genre_id`, the pair its key. `album_genres`: `album_id`, `genre_id`, `position` 1 to 9, one row a genre and one a position, gone with its album. `albums.mb_genres`, a JSON column |
| Seed | Every `genre` and `style` line, in file order: genres at ids 1 to 15, styles at 16 to 767, each with its genre and its tick. `genre_names` gets each row's own key and every `name` line's: 1,600 pairs over 1,520 keys |
| Fold | `GenreKey` in `genrekey.go`: lowercase, `&` read as "and", NFD, then only letters and digits of any script. `golang.org/x/text` becomes a direct requirement at the version it has |
| Generator | `tools/genre-seed`, a program that reads the file and prints the migration's seed lines with keys from `GenreKey`. Its test holds that the migration carries exactly those lines. It stays under `tools/`: the owners test scans `internal` and `cmd`, and would read its `INSERT` lines as a write |
| Owners | The three tables join `tableOwners` as `{round: "library"}`, as `member_overrides` is |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The tables exist with their checks | `T ./internal/store/ -run '^TestGenresSchema$'`; `ls internal/store/migrations \| wc -l` | none; `24` | `--- PASS`: a second row with one `name_key`, a genre with `ticked` 0, an empty name, a 65-byte name, a style of a row that doesn't exist, a position of 10, and a second row at one position are each refused; `26` |
| 2 | The seed is the file | `T ./internal/catalog/ -run '^TestGenreSeed$'` | none | `--- PASS`, as literals: 767 rows; ids 1 to 15 are the genres, Blues first and Stage & Screen last; id 16 is Boogie Woogie under Blues and id 767 is Video Game Music under Stage & Screen; every style's genre is one of the 15; the ticked styles are the 18 the Intent table names; 1,600 name pairs over 1,520 keys; `heavy metal` leads to ids 690 and 704. Each row also equals its line of the file, read where it lies |
| 3 | Names fold as ruled | `T ./internal/catalog/ -run '^TestGenreKey$'` | none | `--- PASS`, as literals: `Hip-Hop` and `hip hop` are `hiphop`; `R&B` is `randb`; `Rock & Roll` and `rock and roll` are `rockandroll`; `danzón` is `danzon`; `Children’s` is `childrens`; `Folk, World, & Country` is `folkworldandcountry`; `!!!` is empty |
| 4 | The migration is what the program prints | `go test -count=1 -v ./tools/genre-seed/` | `directory not found`, `[setup failed]` | `--- PASS` |
| 5 | The fold's library is required directly | `grep -n 'golang.org/x/text' go.mod` | `38:	golang.org/x/text v0.45.0 // indirect` | one line, `v0.45.0`, without `// indirect` |
| 6 | The owners are listed | The "Owners and layers" row | `ok`; `ok` | `ok`; `ok`, with the three tables under the round `library` |
| 7 | The tests can fail | `## Proofs` | no pull request | `amp-dropped` (`&` dropped; claim 3), `marks-kept` (claim 3), `unticked-genre-allowed` (the check removed; claim 1), `one-row-a-name` (a key kept to its first row; claim 2) |

### Task 7: `genre-fill`

Name: genre-fill
Files: `internal/catalog/genres.go`, `internal/catalog/genres_test.go`, `internal/catalog/admit.go`, `internal/catalog/facts.go`, `internal/catalog/facts_test.go`, `internal/intake/admit_matched.go`, `internal/intake/*_test.go`, `internal/store/owners_test.go`
Parent: genre-seed
Hold: mb-genres

`research`, "The design in full", has the rules this task builds, with worked examples.

| Part | Rule |
| --- | --- |
| Lookup | A name leads to every row `genre_names` holds for its key, and to none when the key is empty |
| Votes | Within one source, a name gives its count once to each genre it leads to, a style's genre among them, and once to each style it leads to |
| Genres | Order by votes, then `name_key`. Drop any with under half the top genre's votes. Keep three |
| Styles | Only the styles of a kept genre. Order the same way. Drop any with under a third of the top such style's votes. Keep six, ticked or not |
| Rows | The genres from position 1, then the styles |
| Fill | In `catalog.AddAlbum`, in the album's own transaction: `mb_genres` is stored as given, the album's names decide, and the artist's decide only when no album name leads anywhere. `matchAlbum` passes the stored match's genres |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A name leads to its rows | `T ./internal/catalog/ -run '^TestGenreLookup$'` | none | `--- PASS`, as literal names: `rock` leads to Rock; `Trip-Hop` to Trip Hop; `heavy metal` to Heavy Metal and Metal; `deep house` to Deep House and House; `chicago house` to House; `2 tone` to Ska; `quiet storm` and `!!!` to nothing |
| 2 | The pick follows the votes | `T ./internal/catalog/ -run '^TestGenrePick$'` | none | `--- PASS`, as literals: `rock` 10, `pop` 6, `jazz` 4 give Rock, Pop. `rock`, `pop`, `jazz`, `blues` at 5 each give Blues, Jazz, Pop. `heavy metal` 9, `metal` 3, `hard rock` 3 give Rock with Metal, Heavy Metal; at `hard rock` 4, Hard Rock is third. `heavy metal` 9, `pop` 5 give Rock, Pop with Heavy Metal, Metal. `rock` 10, `trip hop` 2 give Rock and no style. `house`, `techno`, `ambient`, `trance`, `electro`, `idm`, `downtempo` at 5 each give Electronic with six styles, Trance left out. `quiet storm` 3 gives none |
| 3 | Recorded replies pick as simulated | `T ./internal/intake/ -run '^TestRecordedRepliesPick$'` | none | `--- PASS`, as literals, from `responses/001.json` of three folders under `corpus/cases`: `real-genre-black-sabbath-paranoid` gives Rock with Metal, Heavy Metal; `real-reissue-nevermind-2011-stock` gives Rock with Grunge, Alternative Rock; `real-genre-joao-gilberto-chega-de-saudade` gives Jazz, Latin, Pop with Bossa Nova |
| 4 | Admission fills genres | `T ./internal/intake/ -run '^TestAdmissionFillsGenres$'` | none | `--- PASS`: a matched album has its rows in order, genres before styles, and its `mb_genres` as literal JSON; with no album name that leads anywhere, the artist's decide; with neither, no row |
| 5 | Owners and facts follow | `T ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `T ./internal/catalog/ -run '^TestAdmissionFacts$'` | `--- PASS`; `--- PASS` | both `--- PASS`, with `album_genres` under the catalog and rows for it and `mb_genres` |
| 6 | The tests can fail | `## Proofs` | no pull request | `no-half-rule` (claim 2), `genre-counted-twice` (a name that leads to two styles of one genre votes twice for the genre; claim 2's `heavy metal` 9, `pop` 5), `style-without-genre` (claim 2), `artist-always` (the artist's names added to the album's; claim 4) |

### Task 8: `genre-refill`

Name: genre-refill
Files: `internal/catalog/genres.go`, `internal/catalog/genres_test.go`, `internal/catalog/admit.go`, `internal/catalog/retag.go`, `internal/catalog/facts.go`, `internal/catalog/facts_test.go`, `internal/intake/repair.go`, `internal/intake/*_test.go`
Parent: genre-fill

The fill gains its third source and a second caller. When neither the album's names nor the artist's lead
anywhere, the file's tag decides: the commonest `tracks.genre` among the album's tracks that leads anywhere, read
whole and never split on a comma or a slash. A tie goes to the earlier track by disc and number. It votes as one
name, so it gives what that name leads to. `tracks.genre` itself is never changed.

`RenameAlbum` stores the new release's `mb_genres` and picks again, replacing the album's rows, since nothing is
set by hand this round. The pick is one function over an album id, which `AddAlbum`, `RenameAlbum`, and later the
operations call.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The file's tag decides last | `T ./internal/catalog/ -run '^TestFileGenreStep$'` | none | `--- PASS`: tracks tagged `Dub`, `Dub`, and `Rock` give Reggae with Dub; `Other`, `Other`, and `Jazz` give Jazz; `Blues/Jazz` gives none; a tie goes to the earlier track; an album name that leads somewhere keeps the file's tag out |
| 2 | Unlisted music takes its file's genre | `T ./internal/intake/ -run '^TestUnlistedAlbumTakesFileGenre$'` | none | `--- PASS`: an unlisted album tagged `Trip Hop` has the rows Electronic and Trip Hop, and its `tracks.genre` still reads `Trip Hop` |
| 3 | A repair picks again | `T ./internal/intake/ -run '^TestRepairRefillsGenres$'` | none | `--- PASS`: after a repair to another release the album's `mb_genres` and rows are the new release's, as literals |
| 4 | The fact is listed | `T ./internal/catalog/ -run '^TestAdmissionFacts$'` | `--- PASS` | `--- PASS`, its `Trip Hop` album holding the rows Electronic and Trip Hop |
| 5 | The tests can fail | `## Proofs` | no pull request | `split-on-slash` (claim 1), `file-always` (claim 1), `keep-old-rows` (claim 3) |

### Task 9: `apps-genres`

Name: apps-genres
Files: `internal/catalog/browse.go`, `internal/catalog/lists.go`, `internal/subsonic/browse.go`, `internal/subsonic/lists.go`, `internal/subsonic/genres_test.go`, `internal/subsonic/browse_test.go`, `internal/subsonic/lists_test.go`, `internal/subsonic/search_test.go`, `cmd/harness/grade_dubplate_test.go`
Parent: genre-refill

Five reads in `browse.go` and `lists.go` take a genre from `tracks.genre` today. Each moves to `album_genres`
joined to `genres`, and reads only the rows that show: a genre, or a ticked style. Apps receive both as genres.
An album's `genres` is those rows in stored order, so its genres come first and its ticked styles after, and
`genre` is the first of them. A song carries its album's. `getGenres` counts the albums and songs of each name
that shows and has any. `byGenre`, `getSongsByGenre`, and random songs by genre match the name at any position.
Every name goes out with each comma read as a space and each run of spaces as one, so `Folk, World, & Country` is
sent as `Folk World & Country`. The name an app asks for is folded and matched to `genres.name_key` alone, never
through `genre_names`.
An unticked style is never sent and never matches. Every one of these keeps the `visible` filter it has today.
After this task no answer to a music app reads `tracks.genre`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Apps are answered from album genres | `T ./internal/subsonic/ -run '^TestGenresReachApps$'` | none | `--- PASS`, as literals: an album of Rock and Pop with the styles Grunge and Alternative Rock sends `"genre":"Rock","genres":[{"name":"Rock"},{"name":"Pop"},{"name":"Alternative Rock"}]`, and so does each song; `byGenre` finds it for Pop and for Alternative Rock and not for Grunge; `getGenres` counts it under the three; once the test sets Grunge's `ticked`, Grunge is sent third and no album row changed; an album with none sends no `genre` and `"genres":[]`; an album of `Folk, World, & Country` sends `"genre":"Folk World & Country"`, `getGenres` lists that spelling, and both spellings find the album; `Funk / Soul` is sent as it is and found; with an album of Punk in the library, `punk rock`, a name that only leads to Punk, finds nothing |
| 2 | No answer shows what a member can't see | `T ./internal/subsonic/ -run '^TestGenreAnswersKeepVisibility$'` | none | `--- PASS`: a genre whose one album the member can't see is absent from `getGenres`, and `byGenre`, `getSongsByGenre`, and random songs return nothing for it; a genre with one seen and one unseen album counts 1 |
| 3 | No wire read uses the file's tag | `git grep -c -E 't\.genre\|genre IS NOT NULL' -- internal/catalog/browse.go internal/catalog/lists.go` | `browse.go:3`, `lists.go:2` | nothing |
| 4 | The contract's genre calls still answer | `T ./cmd/harness/ -run '^TestRestContractLists$'` | `--- PASS` | `--- PASS`, with no assertion changed |
| 5 | The pinned answers read the rows | `T ./internal/subsonic/ -run '^(TestBrowse\|TestAlbumLists\|TestSearch)$'` | three `--- PASS` | three `--- PASS` |
| 6 | The tests can fail | `## Proofs` | no pull request | `first-track-genre` (claim 1), `main-only` (`byGenre` matching position 1 alone; claim 1), `unticked-sent` (claim 1), `comma-sent` (claim 1), `exact-name` (the asked name matched unfolded; claim 1), `count-unseen` (the filter dropped from `getGenres`; claim 2) |

### Task 10: `entered-kind`

Name: entered-kind
Files: `internal/store/migrations/0027_*.sql`, `internal/store/testdata/fixtures/0027_*.sql`, `internal/store/*_test.go`, `cmd/dubplate-server/olderstore_test.go`, `internal/intake/*.go`, `internal/ops/submissions.go`, `internal/ops/queue.go`, `internal/ops/details.go`, `internal/ops/*_test.go`, `internal/ops/opshttp/openapi.yaml`, `internal/ops/opshttp/*_test.go`, `internal/queue/queueops/waiting.go`, `internal/queue/queueops/waiting_test.go`, `web/scripts/rendered/fixtures/**`
Parent: album-kinds
Hold: apps-genres

Nothing supplies a kind for unlisted music, so the member gives it. `submissions` gains `entered_kind`, NULL or
one of the eleven kinds other than `song`. It travels with the entered names of record 0065, through the same
three channels and no other: `create_submission`, `route_unlisted`, and the admin's unlisted move in `decide_ask`.
Each takes `entered_kind` on its request, checks it where `checkEntered` and `acceptUnlisted` check the names, and
refuses any other value as `invalid_request` with no detail. Left out, it is stored NULL. The probe and
`move_album` never set it.

Admission reads it only for a submission with no release, as the catalog reads the entered names: NULL is
`album`, and a one-track album is `song` whatever was entered. A matched album takes its release's kinds.
`get_submission`, `list_submissions`, and `list_waiting` answer `entered_kind` beside `entered_year`, left out
when NULL. `openapi.yaml` gains the field and its eleven values.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The column exists | `T ./internal/store/ -run '^TestEnteredKindSchema$'`; `ls internal/store/migrations \| wc -l` | none; `24` | `--- PASS`: `song` and `polka` are refused by the check; `27` |
| 2 | Each channel sets it, and nothing else does | `T ./internal/intake/ -run '^TestEnteredKind$'` | none | `--- PASS`: each of the three channels stores `live`; none given stores NULL and admits as `album`; `song` and `polka` are refused and nothing is stored; a matched album keeps its release's kinds; separate tracks admit as `song`; a probe and a `move_album` leave the column as it was |
| 3 | The entered names are unchanged | `T ./internal/intake/ -run '^TestSubmissionNames$'` | `--- PASS` | `--- PASS`, with no assertion changed |
| 4 | The document matches the code | `T ./internal/ops/opshttp/ -run '^(TestDocument_SchemasMatchTheGoTypes\|TestDocument_EnumerationsMatchTheCode)$'`; `git grep -l 'entered_kind' -- internal cmd web \| wc -l` | two `--- PASS`; `0` | two `--- PASS`; above `0`, `openapi.yaml` among them |
| 5 | The pages' fixtures still match | `T ./cmd/dubplate-server -run '^TestUploadFixturesMatchTheServer$'` | `--- FAIL`: `open report.html: file does not exist`, a stale web build | `--- PASS` after `npm run build --prefix web` |
| 6 | The tests can fail | `## Proofs` | no pull request | `entered-wins` (an entered kind over a release's; claim 2), `song-allowed` (claim 2), `tracks-take-kind` (claim 2) |

### Task 11: `kind-field`

Name: kind-field
Files: `web/src/routes/upload/**`, `web/src/lib/upload/**`, `web/src/lib/api/submissions.ts`, `web/src/lib/api/queue.ts`, `web/src/lib/copy/*.ts`, `web/src/routes/waiting/**`, `web/scripts/rendered/upload.ts`, `web/scripts/rendered/waiting.ts`, `web/scripts/rendered/fixtures/**`
Parent: entered-kind

The unlisted names are typed in two places: `web/src/routes/upload/AlbumNames.svelte`, and the unlisted choice of
`web/src/lib/upload/DecideForm.svelte`, which the upload row and the Waiting page both draw. Each gains one
daisyUI `select` after the year, labelled `Kind`, starting on `Album`. It is not drawn for separate tracks. The
value goes out as `entered_kind` from `manifest.ts`, from `routeUnlisted`, and from the admin's move.

In web code the upload page's "Add as" answer is already the type `Kind`, with the copy `KINDS`, so the new type
and copy take other names. The label and the eleven names are new words, listed under "Held for Geoff".

| Value | Words |
| --- | --- |
| `album`, `ep`, `single`, `live`, `compilation`, `mixtape` | Album, EP, Single, Live, Compilation, Mixtape |
| `dj_mix`, `soundtrack`, `remixes`, `demo`, `spoken_word` | DJ mix, Soundtrack, Remixes, Demo, Spoken word |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The upload form sends the kind | Run `TestRendered` | not run | `--- PASS` on `upload/create-unlisted`, which now picks Live and reads `entered_kind` `live` from the stored submission, and on a new row `upload/kind-default`, where nothing picked stores none |
| 2 | Separate tracks aren't asked | The same run, new row `upload/kind-not-for-tracks` | not run | `--- PASS`: no `Kind` field is drawn, and the request carries none |
| 3 | The later choice sends it too | Run `TestRenderedWaiting`, new row `waiting/unlisted-kind`; in the `TestRendered` run, new row `upload/route-unlisted-kind` | not run | both `--- PASS`: the admin's move and the member's own carry the kind picked |
| 4 | The field looks right | The scene `upload-unlisted`, and a new scene of the unlisted choice | not run | The task reads each at 390 and 1280: the field follows the year, is labelled `Kind`, and the page doesn't scroll sideways; `standards:visual-verifier` passes them |
| 5 | `run.ts` is untouched | `git diff --name-only "$B" -- web/scripts/rendered/run.ts` | nothing | nothing |
| 6 | The tests can fail | `## Proofs` | no pull request | `kind-not-sent` (`manifest.ts` leaves it out; claim 1), `kind-for-tracks` (claim 2) |

### Task 12: `genre-list-ops`

Name: genre-list-ops
Files: `internal/catalog/genreops/**`, `internal/catalog/genres.go`, `internal/catalog/genres_test.go`, `internal/catalog/genrelist.go`, `internal/catalog/genrelist_test.go`, `internal/ops/genres.go`, `internal/ops/details.go`, `internal/ops/privilege.go`, `internal/ops/privilege_test.go`, `internal/ops/opshttp/**`, `web/src/lib/copy/deck.ts`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/servewire_test.go`, `internal/archtest/layering_test.go`, `internal/store/owners_test.go`, `docs/decisions/0104-genres-live-in-the-library.md`
Parent: genre-refill
Hold: kind-field

It launches by the run rule "The second wait". The catalog can't import `internal/ops`, so the operations live
in a new package, `internal/catalog/genreops`, with its own row in the layering test, built in `servewire.go`
beside `queueops`. The SQL stays in `internal/catalog`. All three operations are an admin's, and each is one
transaction.

| Operation | Rule |
| --- | --- |
| `list_genres` | Every row: id, name, its genre's id when it is a style, whether it is ticked, and the number of albums the caller can see that have it, ticked or not |
| `add_genre` | A name, and either the id of the genre it goes under or none, which makes a genre of its own. A new style is ticked. A name whose key is a row's own is refused. A name that only leads somewhere goes on leading there and leads to the new row too. Then every album is picked again. The answer is the new row with its count |
| `set_style_ticked` | A style's id and 0 or 1. It writes that one column and no album row. A genre's id is refused |
| Picking again | One function in the catalog runs the pick for every album, seen by the caller or not, from its kept names and its tracks' tags, and writes only the albums whose rows change |

A name is refused as `invalid_request` with the detail `invalid_genre_name` when it is empty after trimming,
holds a control or direction character, is over 64 bytes, folds to nothing, or is a row's own. The 1,001st row
and the 5,001st name are refused with the detail `genre_list_full`. The deck gains a line for each, since its
gate fails on a detail without one: `That name can’t be used.` and `The list is full.`. The task writes record
0104 before this code, and the record's test with it.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The three operations do as ruled | `T ./internal/catalog/genreops/ -run '^(TestListGenres\|TestAddGenre\|TestSetStyleTicked)$'` | `directory not found`, `[setup failed]` | three `--- PASS`: the list holds 767 rows with literal counts, each style with its genre's id; a count leaves out an album the caller can't see and includes an unticked style's albums. Adding `Zamrock` under Rock makes row 768, ticked. Adding `Northern Soul` under Funk / Soul leaves `northern soul` leading to Soul as well, and an album with that name has Funk / Soul, then Northern Soul and Soul. Adding `Sea Shanty` with no genre makes a genre. `rock`, `Trip-Hop`, and a style's id as the genre are refused, and nothing is written. Ticking Trip Hop changes one column and no album row; ticking Rock is refused |
| 2 | Every album is picked again, and only changed ones are written | `T ./internal/catalog/ -run '^TestPickAgainForEveryAlbum$'` | none | `--- PASS`: it returns the literal ids of the albums that changed, one the caller can't see among them, and an album whose pick is the same isn't among them |
| 3 | No list change writes a music file | `T ./internal/catalog/genreops/ -run '^TestGenreChangesWriteNoFile$'` | as claim 1 | `--- PASS`: after an add and a tick, every file under the library has the bytes and the modification time it had, and `tracks.genre` is unchanged |
| 4 | Only an admin may call them | `T ./internal/ops/ -run '^TestGenreOperationNames$'`; `T ./internal/ops/ -run '^TestPrivilegeOf$'` | none; `--- PASS` | both `--- PASS`, the three names pinned as admin's |
| 5 | They are mounted and documented, with their refusals | `T ./internal/ops/opshttp/ -run '^(TestRoutesCoverThePrivilegeTable\|TestDocument_PathsMatchTheCatalogBothWays)$'`; `git grep -c -i 'genre' -- internal/ops/opshttp/openapi.yaml`; `git grep -c -E 'invalid_genre_name\|genre_list_full' -- internal/ops/details.go web/src/lib/copy/deck.ts` | two `--- PASS`; nothing; nothing | two `--- PASS`; a count; `details.go:2` and `deck.ts:2` |
| 6 | The layer and the owner hold | The "Owners and layers" row | `ok`; `ok` | `ok`; `ok`, with the `catalog/genreops` row, and `genres` and `genre_names` under the catalog |
| 7 | The record is in | `bash scripts/check-records.sh docs/decisions` | `100 records checked` | `0 problems`, with `docs/decisions/0104-genres-live-in-the-library.md` among the records |
| 8 | The tests can fail | `## Proofs` | no pull request | `count-unseen` (claim 1), `add-takes-the-name` (an added name stops leading where it led; claim 1), `tick-writes-albums` (claim 1), `write-every-album` (claim 2), `member-allowed` (claim 4), `retag-on-add` (an add that writes a file's tag; claim 3) |

### Task 13: `genres-page`

Name: genres-page
Files: `web/src/routes/genres/**`, `web/src/lib/genres/**`, `web/src/lib/api/genres.ts`, `web/src/lib/copy/*.ts`, `web/src/lib/components/SiteHeader.svelte`, `web/src/lib/styles/words.css`, `web/src/lib/themes/surface.css`, `web/scripts/rendered/genres.ts`, `web/scripts/rendered/header.ts`, `web/scripts/rendered/run.ts`, `web/scripts/rendered/fixtures/**`, `web/scripts/gates/deck-coverage.ts`, `cmd/dubplate-server/routes.go`, `cmd/dubplate-server/routes_test.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/rendered_genres_test.go`, `internal/webapp/*.go`
Parent: genre-list-ops
Hold: shared-tabs

The mockup is `docs/research/2026-12-24-library-mockup/`, served by its `serve.py` at `pages.html#genres`
(`pages.js:311-323`), and `research`, "The mockup's Genres page", has its words. It draws one flat list. The
grouping below is this spec's, for 767 rows, and the mockup's row is kept: a checkbox, the name, the count. The
page is an admin's, at `/genres`, titled `Genres`, registered as `members` is in `routes.go`, `internal/webapp`,
and the header's admin list, where it follows Members.

| Part | Rule |
| --- | --- |
| List | One `list_genres` read. Each genre is a second-level heading with its count, and its styles are a list under it that the heading names, in name order. A style's row is a checkbox labelled with its name, then its count. A count is left out at zero and reads `N in the library` to a screen reader, as the mockup's does. A genre has no checkbox |
| Tabs | The shared `Tabs`, named `Genres to show`: `Shown, N`, the genres and ticked styles, and `All, N`. They start at 33 and 767 |
| Shown | Under each genre, its ticked styles |
| All | Under each genre, a native `<details>` that starts closed, with the summary `N styles` or `1 style`, holding all of them. Closed, its checkboxes are out of the tab order |
| Search | `Find or add a genre or style`, above the tabs, narrows both by the fold, written again in TypeScript under `web/src/lib/genres`. A style shows when its key holds the typed key, and a genre when its own does or a style of its shows. On `All` a fold with a match opens. With nothing to show the page says `No genre or style is called “X”.` |
| Ticking | A checkbox calls `set_style_ticked` at once, and both tab counts follow. On `Shown` an unticked row stays, unchecked, until the tab or the page changes, so focus isn't lost |
| Failures | A write that fails puts the box back and shows the deck's line in a `WriteNotice` |
| Not yet | Nothing adds, and no row has a menu, until the next two page tasks |
| Style | `text-muted` is new: the token `--ink-muted` in `themes/surface.css`, 80 percent of the base content color as the mockup's `system.css:14` has it, and an `@utility` in `styles/words.css`. daisyUI has no muted text class, which is the reason for one. The count and the helper lines use it. Rows are `--size-field` tall at least |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The page lists, finds, and ticks | Run `TestRenderedGenres` | not run; without the tag, `[no tests to run]` | `--- PASS` on `genres/list`, `genres/tabs`, `genres/fold`, `genres/find`, where `hip-hop` finds Hip Hop, `r&b` finds Contemporary R&B, and `danzón` finds Danzon, `genres/find-none`, `genres/tick`, `genres/untick`, `genres/tick-failed`, and `genres/real-server`, which ticks Trip Hop against the real operation and reads `Shown, 34` |
| 2 | The keyboard reaches what it should | The same run, row `genres/keys` | not run | `--- PASS`: a tab opens on Enter; with every fold closed, Tab from the tabs on `All` reaches no checkbox; Space on a checkbox ticks it and focus stays on it |
| 3 | A member can't open it | The same run, row `genres/member`; `T ./cmd/dubplate-server -run '^TestGenresRouteIsAnAdmins$'` | not run; none | both `--- PASS` |
| 4 | The menu has the entry | Run `TestRenderedHeader` | not run | `--- PASS`, with `Genres` after `Members` for an admin and absent for a member |
| 5 | The fixtures match the server | `T ./cmd/dubplate-server -run '^TestGenreFixturesMatchTheServer$'` | none | `--- PASS` |
| 6 | It looks right | Scenes `genres-shown`, `genres-all`, `genres-all-open`, and `genres-find` | not run | The task reads each at 390 and 1280, the rows beside the mockup's: no sideways scroll, and `standards:visual-verifier` passes them |
| 7 | The style exists once | `git grep -l 'text-muted' -- web/src \| wc -l`; `git ls-files web/src/routes/genres \| wc -l` | `0`; `0` | above `0`, `words.css` among them; above `0` |
| 8 | The tests can fail | `## Proofs` | no pull request | `folds-start-open` (`genres/keys`), `untick-drops-the-row` (`genres/untick`), `hyphen-kept` (the TypeScript fold keeps a hyphen; `genres/find`), `route-for-members` (claim 3) |

### Task 14: `genre-change-ops`

Name: genre-change-ops
Files: `internal/catalog/genreops/**`, `internal/catalog/genrelist.go`, `internal/catalog/genrelist_test.go`, `internal/ops/genres.go`, `internal/ops/privilege.go`, `internal/ops/privilege_test.go`, `internal/ops/opshttp/**`
Parent: genre-list-ops

Three more admin operations, each one transaction that ends by picking again for every album. A change holds
for albums admitted later because the names go on leading to the row that stays.

| Operation | Rule |
| --- | --- |
| `rename_genre` | An id and a name. A name with the row's own key changes only how it is shown. A name whose key no row has changes `name` and `name_key` and joins `genre_names`, and the old names go on leading to the row. A name whose key is another row's is a merge into that row |
| A merge | The merged row's names lead to the row that stays, a name both had being kept once. A merged genre's styles go under the genre that stays. The merged row and its album rows are deleted. The row that stays is ticked if either was. Style into style, style into genre, and genre into genre are allowed. A genre into a style is refused as `invalid_genre_name` |
| `remove_genre` | A genre's id and a target genre's id, both required and different. It is a merge into the target. A style is never removed |
| `move_style` | A style's id, and a genre's id or none. With an id the style goes under that genre. With none it becomes a genre, ticked. A genre's id as the style, or a style's as the genre, is refused |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Rename and merge do as ruled | `T ./internal/catalog/genreops/ -run '^(TestRenameGenre\|TestRemoveGenre\|TestMoveStyle)$'` | `directory not found`, `[setup failed]` | `TestRenameGenre` `--- PASS`: `Hip Hop` to `Hip-Hop` changes only the shown name; `Trip Hop` to `Bristol Sound` keeps its albums, and `trip hop` still leads to it; `Dub` to `Roots Reggae` merges, so row Dub is gone, `dub` leads to Roots Reggae, and an album that had both has it once; `Ska` into `Rocksteady` leaves Rocksteady ticked; `Punk` to `Rock` leaves `punk` leading to Rock; `Latin` to `Pop` puts Latin's 68 styles under Pop; `Rock` to `Punk` is refused and nothing is written |
| 2 | Removal does as ruled | The same command | as claim 1 | `TestRemoveGenre` `--- PASS`: Brass & Military into Classical puts its 6 styles under Classical, and `brass & military` leads to Classical; no target, the genre itself, a style as the target, and a style's id are each refused; after fourteen removals the last genre's is refused |
| 3 | A move does as ruled | The same command | as claim 1 | `TestMoveStyle` `--- PASS`: Ska under Rock gives an album whose one name is `ska` the rows Rock and Ska, where it had Reggae and Ska; Country made a genre is ticked, and an album whose one name is `country` has the row Country alone; a style under a style is refused |
| 4 | A change holds for the next album | Rows `later album` of the three tests | as claim 1 | `--- PASS`: an album admitted after each change, carrying the old name, gets what the row that stays gives |
| 5 | A style is always under a genre | `T ./internal/catalog/genreops/ -run '^TestStylesStayUnderGenres$'` | as claim 1 | `--- PASS`: after every operation of a literal sequence of adds, merges, removals, and moves, each row's `style_of_genre_id` is NULL or a genre's id |
| 6 | Still no file is written | `T ./internal/catalog/genreops/ -run '^TestGenreChangesWriteNoFile$'` | as claim 1 | `--- PASS`, with rows for a rename, a merge, a removal, and a move |
| 7 | Admin's, mounted, documented | Claims 4 and 5 of `genre-list-ops` | as there | `--- PASS`, the six names pinned |
| 8 | The tests can fail | `## Proofs` | no pull request | `names-lost-on-merge` (claim 4), `styles-deleted-with-genre` (claim 2), `genre-into-style` (claim 5), `no-pick-after-move` (claim 3) |

### Task 15: `genres-page-add`

Name: genres-page-add
Files: `web/src/routes/genres/**`, `web/src/lib/api/genres.ts`, `web/src/lib/copy/*.ts`, `web/scripts/rendered/genres.ts`, `web/scripts/rendered/fixtures/**`, `cmd/dubplate-server/rendered_genres_test.go`
Parent: genres-page

The search field gains the add. The mockup's add is one button, `Add “X” as a genre`; here it also asks where
the name goes.

| Part | Rule |
| --- | --- |
| Offer | When no row has the typed name's key, and the key isn't empty, a panel under the field: a required daisyUI `select` labelled `Under`, starting on `Choose one`, then the genres by name, then `A genre of its own`; and the button `Add “X”` with the `plus` icon |
| Adding | `add_genre`. The list is read again, the field empties, and the page says `Added <name>.` in a live region. Focus goes to the new style's checkbox, its fold open on `All`, or to a new genre's heading |
| Refusals | `invalid_genre_name` shows its deck line by the field, and `genre_list_full` shows its line in the panel. Any other failure shows the deck's line in a `WriteNotice` |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A style and a genre are added from the page | Run `TestRenderedGenres` | not run | `--- PASS` on `genres/add-style`, where Zamrock under Rock is listed, ticked, with `Shown, 34`; `genres/add-genre`; `genres/add-not-offered`, where `trip-hop` draws no panel; and `genres/add-real-server`, which adds Zamrock against the real operation |
| 2 | Nothing is sent without a choice | The same run, row `genres/add-needs-under` | not run | `--- PASS`: with `Choose one` showing, the button sends no request |
| 3 | Refusals show their lines | The same run, rows `genres/add-refused` and `genres/add-full` | not run | both `--- PASS`, each line a literal |
| 4 | Focus and the notice follow | The same run, row `genres/add-focus` | not run | `--- PASS`: the new checkbox has focus, and `Added Zamrock.` is announced once |
| 5 | It looks right | Scene `genres-add` | not run | The task reads it at 390 and 1280; `standards:visual-verifier` passes it |
| 6 | The fixtures match the server | `T ./cmd/dubplate-server -run '^TestGenreFixturesMatchTheServer$'` | none | `--- PASS`, with `add_genre` |
| 7 | The tests can fail | `## Proofs` | no pull request | `under-optional` (`genres/add-needs-under`), `offer-on-a-match` (`genres/add-not-offered`) |

### Task 16: `genres-page-changes`

Name: genres-page-changes
Files: `web/src/routes/genres/**`, `web/src/lib/api/genres.ts`, `web/src/lib/copy/*.ts`, `web/scripts/rendered/genres.ts`, `web/scripts/rendered/fixtures/**`, `cmd/dubplate-server/rendered_genres_test.go`
Parent: genres-page-add
Hold: genre-change-ops

Each row gains its menu, and the page the three changes, in the mockup's panels (`pages.js:311-445`). This is the
chain's last task. dubplate's build skill has no close checklist, so claim 7 stands in for one.

| Part | Rule |
| --- | --- |
| Menus | The shared `Menu`, named `Actions for <name>`. A style's holds `Rename or merge` and `Move to another genre`. A genre's holds `Rename or merge` and, while there is another genre, `Remove` |
| Renaming | `New name`, then `Its music moves with it. Use a name that’s already on the list to merge the two.`, `Save`, `Cancel`. It calls `rename_genre`. A refused name shows its deck line by the field |
| Moving | A select labelled `Under`, holding the other genres and `A genre of its own`, with `Move` and `Cancel`. It calls `move_style` |
| Removing | When the admin can see albums that have the genre: `N albums have this genre. Move them to:`, or `1 album has this genre. Move it to:`, then `Move and remove`. When none: `Merge it into:`, then `Remove`. Both have a required select named `Move to`, holding the other genres, and `Cancel`. It calls `remove_genre` |
| Notices | `Renamed <n> to <v>.`, `Merged <n> into <v>.`, `Moved <n> to <to>.`, `<n> is now a genre.`, `Moved everything in <n> to <to>.`, each in a live region |
| Focus | Escape closes an open panel, as the mockup's does. Focus goes back to the row's menu button when a panel closes. After a change, to the row where it now is, or to the page's heading when the row is gone |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Rename and merge work from the page | Run `TestRenderedGenres` | not run | `--- PASS` on `genres/rename`, `genres/merge`, and `genres/rename-refused` |
| 2 | A style moves from the page | The same run | not run | `--- PASS` on `genres/move-style`, where Ska is then listed under Rock, and `genres/style-to-genre`, where Country is then a heading |
| 3 | A genre is removed from the page | The same run | not run | `--- PASS` on `genres/remove-with-albums`, `genres/remove-empty`, `genres/remove-needs-target`, where nothing is sent with no genre chosen, and `genres/remove-only-genre`, where the one genre's menu has no `Remove` |
| 4 | Focus and notices follow | The same run, row `genres/focus` | not run | `--- PASS`: the menu button has focus after Cancel and after Escape, the moved row after a move, the heading after a removal, and each notice is announced once |
| 5 | It looks as the mockup does | Scenes `genres-menu`, `genres-rename`, `genres-move`, and `genres-remove` | not run | The task reads each at 390 and 1280 beside the mockup; `standards:visual-verifier` passes them |
| 6 | The fixtures match the server | `T ./cmd/dubplate-server -run '^TestGenreFixturesMatchTheServer$'` | none | `--- PASS`, with the three new operations |
| 7 | The close | Each of `TestAlbumDates`, `TestAlbumKindsReachApps`, `TestGenresReachApps`, and `TestGenreAnswersKeepVisibility`, as its own task runs it, on this head; `git grep -n -i 'genre' -- README.md docs/server-runbook.md` | none, four times; nothing | four `--- PASS`; nothing, or the lines the task added because a changed answer is described there |
| 8 | The tests can fail | `## Proofs` | no pull request | `target-optional` (`genres/remove-needs-target`), `remove-on-the-last` (`genres/remove-only-genre`), `focus-lost` (`genres/focus`) |

## Launching the chain

The chain runs in its own tab, `kinds-and-genres-chain`, beside `operator-backups-chain`. Start conditions:

1. This spec is approved and on master, and the main checkout is on master, clean, and level with `origin/master`.
2. The newest completed run of each workflow on master is green. One still running from the other chain's merge
   doesn't count.
3. `claude-worktree-busy` on the main checkout names no session but `operator-backups-chain`, this chain's own
   tab, and the tab that approved this spec.
4. The usage reading is under 85 percent.

`album-kinds` and `genre-list-ops` wait for the other chain, by the two run rules. The start line, for a restart:

```text
Start the chain for docs/specs/2026-12-31-kinds-and-genres.md by building-from-specs "Chains": run the launch checks and the usage read, under 85 percent of the weekly usage, then arm `/loop 15m Run one chain tick for docs/specs/2026-12-31-kinds-and-genres.md, by building-from-specs "Chains".`
```

If this tab closes, only this loop ends.
