# BACKLOG

> Project issue tracker, grouped by when work happens. `/log-issue` files an item and
> `standards:backlog-sweep` checks it against the code. Closed items are in `BACKLOG-ARCHIVE.md`.
> Initiatives live in `~/Projects/initiatives`; an item that belongs to one carries that
> initiative's id as its tag.
>
> Every open item ends with one `Placement:` line that matches its section: `now`, `milestone
> <name>`, `on touch <path>`, `trigger <event>`, or `unplaced`. File a new item under `## Unplaced`
> unless its placement is plain, and number it past the highest id here and in the archive. Close
> an item by moving it to the top of `BACKLOG-ARCHIVE.md`.

## Now

Live defects, worked before the next milestone.

- [ ] **#485** Stop the search test's two albums drawing one key `#bug` `#infra` *(2026-12-28)*
  `TestSearchIndexFollowsAdmission` in `internal/catalog/search_test.go:56` keys each album on one byte of a random id, so about one run in
  256 fails with "the collection already holds this album". `search_rename_test.go` failed CI twice that way.
  Placement: now.

- [ ] **#478** Stop `albums-admin/more` matching its count twice `#bug` `#infra` *(2026-12-28)*
  The rendered row fails now and then because "Showing 100 of 120" sits both on the page and in the live region. PR
  #193 saw it fail the same way on master at `005ace6a`. Left alone, it turns unrelated pull requests red.
  Placement: now.

- [ ] **#477** Find why the failed sign-in captures can all show no message `#bug` `#infra` *(2026-12-27)*
  All ten `capture/login/failed` rows (`web/scripts/rendered/run.ts:6798`) read `failed text ""` in one
  `gate.sh --merge` run on PR #190, a branch with no app code. The same commit passed in CI and in two other gate
  runs that got to these rows. The cause isn't known. Left alone, it turns unrelated pull requests red.
  Placement: now.

- [ ] **#476** Wait for the settings to load before the settings capture counts them `#bug` `#infra` *(2026-12-27)*
  The `capture/settings/loaded` rows (`web/scripts/rendered/run.ts:7065`) count settings as soon as the heading
  shows, so a slow load reads 0 rows. Five failed this way in `suite-gate` on PR #188. Left alone, it turns unrelated
  pull requests red.
  Placement: now.

- [ ] **#472** Bound what an upload's answers can hold in memory `#bug` `#upload` *(2026-12-26)*
  `get_submission` answers every path in an upload, as do retry, route, and cancel (`internal/intake/service.go:391`). In a test, 24 at once on crafted uploads used 1.5 GB, about the server's limit, so a member can probably crash it. A refused `create_submission` also repeats every bad path (`service.go:181`, about 48 MB at worst). Found by the security review of PR #184.
  Placement: now.

- [ ] **#443** Keep the rendered leg inside its CI limits `#bug` `#infra` *(2026-12-23)*
  On PR #181, `TestRendered` took 1,015 s of its 1,140 s limit, the run spent 283 of its 300 sign-ins, and `check.yml` took 66 of its 75 minutes. Split the leg before another page adds rows, or CI fails on time. `Makefile:154` still says "(16m)".
  Placement: now.

## Milestones

Milestones run one at a time in this order, and a later spec may regroup its tasks.

Landed: `foundation`, `corpus`, `matcher`, `shadow` (its program was deleted on 2026-10-05), `auth`, `store`,
`tag-io`, `cleanup`, `engine`, `structure`, `streamer-1` to `streamer-3`, `admin-api-1` (the versioned API's cookie mount, member removal and
demotion, the settings write path with its re-authentication gate, the roster verbs, and the members and server
settings pages; the roster API is retired), and `intake-1` (the intake core: the tus upload, the gate, the verdicts,
and the `/api/v1` submission operations), and `intake` (the match probe, the uploader page, and resume, ending in
Geoff's uploader sitting of 2026-12-14), and `catalog` (an accepted album enters the library, and `dubplate-server
folder-admit` brings in music already on disk; spec `docs/specs/2026-12-14-catalog.md`, 17 tasks, PRs #93 to #114), and `playback` (a client signs in with an app password and plays a track, a copy or the original; spec `docs/specs/2026-12-16-playback.md`, 23 tasks, PRs #115 to #139).

1. **`queue`**. An admin settles a held album: the decision queue under `strict`, streamer slices 7 and 8 without
   smart playlists, and the built-ins without lifecycle hooks. Takes the old `queues`, `builtins`, and the rest of
   `streamer`.
2. **`library`**. A member browses the library on the web: the album page, the grid and list, filtering, and buy
   links. Takes the old `library-web-1`.
3. **`launch`**. 0.8.0 on orpheus, household-it's shared server: deploy and hardening fixes, the whole-system check,
   the first launch with Geoff's sitting, and the clean-up after it. Takes the old `integration`, `cutover`, and
   `closeout`; #106 and #107.

`queue` and `library` each need the catalog. Only streamer slice 7's report page reads the decision queue, so the rest of
slice 7 is built by spec docs/specs/2026-12-19-member-state.md before `queue` closes. Each milestone's carried work is the
items tagged `#milestone:<name>`.

**Old names**

Frozen documents keep the old rung numbers and old ids. This table maps each to its milestone.

| Old rung | Old name | Landed pieces (old ids) | Milestone now |
| --- | --- | --- | --- |
| 1 | `foundation` | 1, 1b | landed |
| 2 | `corpus` | 2a to 2d | landed |
| 3 | `matcher` | 3a to 3d | landed |
| 4 | `shadow` | 4a, 4b | landed |
| 5 | `auth` | 5a to 5d | landed |
| 6 | `store` | 6a to 6d | landed |
| 7 | `intake` | `intake-1` (7a) | `intake` |
| 8 | `tag-io` | 8a to 8c | landed |
| 9 | `pipeline` | none | landed |
| 10 | `migration` | none | landed |
| 11 | `builtins` | none | `queue` |
| 12 | `streamer` | `streamer-1` to `streamer-3` (slices 1, 2a, 2b) | landed for slices 3 to 6, `queue` for slices 7 and 8 |
| 13 | `queues` | none | `queue` |
| 14 | `admin-api` | `admin-api-1` (14a) | landed |
| 15 | `integration` | none | `launch` |
| 16 | `cutover` | none | `launch` |
| 17 | `closeout` | none | `launch` |
| none | `library-web-1` | none | `library` |

Renames: `gate-1` is now `cleanup-ci` and `cleanup-gate`. `web-shell-1` is now `cleanup-web`. `cleanup-engine` is
now milestone `engine`.

### queue

Builds from: `docs/specs/2026-09-07-streamer-2-0-design.md` slices 7 and 8, `:921-944` (frozen, its forward hooks
living); `docs/specs/2026-09-02-greenfield-server-build.md` rungs 11 and 13, `:933-938` and `:976-982` (frozen).
Amended by: #188 and #50, and Geoff's rulings recorded in #98: 2026-11-20 moved slice 8's Navidrome import after
0.8, and 2026-12-08 moved its TLS listener after 0.8 (archived #210). Needs: `catalog`. Only streamer slice 7's report page reads the decision queue, and the rest of slice 7 is built by spec docs/specs/2026-12-19-member-state.md before this milestone closes. Waits on: nothing.

- [ ] **#480** Stop a copy-only backup from miscounting or half-copying a repair `#bug` `#pipeline` *(2026-12-28)*
  `backup.go:141` copies the library before the store, and `guard.go:52` counts repairs toward `--max-delete` on a
  copy-only remote. Left alone, a repair during a backup can leave a mismatched copy or stop the run. PR #187.
  Placement: milestone queue.

- [ ] **#481** Limit how often a member can ask and report `#bug` `#upload` *(2026-12-28)*
  Ask, cancel, ask has no rate limit, and one member's reports across albums have no cap. The mail shares a server
  and a 10 s limit with sign-in links, so a member can delay sign-in mail. Note line breaks can also imitate mail
  text. PRs #197 and #199.
  Placement: milestone queue.

- [ ] **#482** Fix the upload page's handling of an asked album `#bug` `#upload` *(2026-12-28)*
  `CANCELLABLE` (`upload.ts`) and the list at `pictures.ts:640` lack `asked`, `merge()` in
  `web/src/lib/upload/store.svelte.ts` never updates a row's route, and a row refresh loses focus
  (`UploadRow.svelte`). PR #197.
  Placement: milestone queue.

- [ ] **#483** Tidy the decision queue's mail and release code `#improvement` `#pipeline` *(2026-12-28)*
  The mail client ignores the caller's deadline, and an encoded-word album name can reach the subject
  (`internal/notify`). `releasecheck.go` reads every tag to count tracks. `shownNames` duplicates `shownColumns`
  (`names.go`). A release named while the worker finishes waits for the next pass (`internal/intake/worker.go`). The
  report note check duplicates `checkAnswer` (`decideops.go`). PRs #197 to #199.
  Placement: milestone queue.

- [ ] **#484** Cap the release text and check the stored release id `#bug` `#pipeline` *(2026-12-28)*
  `find_albums` takes release text of any length and returns `release_id` as stored. Whatever repairs a release
  must check the id it stores. PR #200.
  Placement: milestone queue.

- [ ] **#45** The recorded seed lacks lyrics and radio requests, so the study's expected contract flags
  for them wait for a later recording. `state-record` (spec docs/specs/2026-12-19-member-state.md) records `nowPlaying`, so it leaves this item. Carried from slice 2a, 2026-10-07 #harness #milestone:queue
  *(swept 2026-11-30)*
  Placement: milestone queue.

- [ ] **#50** Streamer slice 8 takes group 2 in trailers and command naming. `CAP_NET_BIND_SERVICE` left with the TLS listener
  (#98, Geoff, 2026-12-08). Carried from the alignment pass, 2026-10-11 #streamer #milestone:queue *(swept 2026-11-30)*
  Placement: milestone queue.
- [ ] **#188** Let the uploader or an admin settle a held album by pasting its MusicBrainz release link or id. The
  matcher then scores only that release, and the album admits against it when the match holds. On 2026-11-26 beets'
  quiet import on pavilion skipped De La Soul "3 Feet High and Rising (35th Anniversary)" (29 tracks) for no confident
  match: the album tag carried "(35th Anniversary)", which MusicBrainz keeps as the edition note on release
  `1bec5780-3d98-435a-a209-38ca1941e18c`. `beet import -q --search-id <mbid>` then matched it, changing only title
  case and the suffix. Without this path an edition-titled upload stays held with no way to name the right release.
  `autotag.Album` (`internal/engine/autotag/autotag.go:51,102`) and `AlbumForID`
  (`internal/engine/musicbrainz/client.go:322`) already fetch by id. Also touches intake's verdict page #feature
  #pipeline #milestone:queue (2026-11-26) *(swept 2026-11-30)*
  Reworded 2026-12-14 to the web path: spec docs/specs/2026-12-14-catalog.md's `folder-admit` builds the server half
  (its `--release` names the release, and a submission that names its release is scored against that release alone),
  so what is left is the web path where the uploader or an admin pastes the link or id on a held album.
  Reworded 2026-12-20: the web paste path is still unbuilt, and the fetch-by-id references moved to the lines above.
  Folded 2026-12-25 into spec `docs/specs/2026-12-21-decision-queue.md`: `named-release`,
  `ask-decisions`, and `release-repair` build the server half. The page is the later web spec's, which closes this.
  Placement: milestone queue.
- [ ] **#331** Build the repair verbs the catalog spec left out: a query over the catalog's rows and a move of an
  admitted album, as web operations for an admin (record 0070). Retag against a named release is #188's path. Source:
  `docs/specs/2026-12-14-catalog.md`. #feature #pipeline #milestone:queue (2026-12-14)
  Folded 2026-12-25 into spec `docs/specs/2026-12-21-decision-queue.md`: `album-moves`,
  `release-repair`, and `reports` build the server half. The page is the later web spec's, which closes this.
  Placement: milestone queue.
- [ ] **#333** Rewrite an admitted album's files when its cover changes, so the files and the library agree again
  (hook 25; record 0080). `albums.cover_hash` names the picture in the files, and a `covers` row that differs marks
  the album. Shares the file rewrite with #188's retag. #feature #pictures #milestone:queue (2026-12-14)
  Folded 2026-12-25 into spec `docs/specs/2026-12-21-decision-queue.md`: `repair-recovery`
  closes this, after `repair-journal`.
  Placement: milestone queue.

### library

Builds from: `docs/specs/2026-09-24-visual-identity-design.md` "Open for rung 7", `:370` (living);
`docs/specs/2026-09-12-web-surface-standard.md` (living); `docs/archive/plans/2026-10-11-dubplate-alignment.md`,
`:83` (frozen). Amended by: #60, whose filter and facets land here (Geoff, 2026-11-20), and #85, whose VI:370-391 half
moves to "the web pass after rung 9". Needs: `catalog`. Waits on: none.

- [ ] **#60** The library's queries: filter, facets, and trigram search. Each is built by the round that first shows
  it: search landed in `playback` (migration 0018, `internal/subsonic/search.go`); the filter and facets are left for `library` (Geoff, 2026-11-20). Carried from the alignment pass,
  2026-10-11 #pipeline #milestone:library *(swept 2026-11-30)*
  Placement: milestone library.

- [ ] **#57** Web carries from the `auth` string-deck pass (the intake spec's 7c section pointed here): Ruling 5's large
  sleeve and face, W4.10's 44px tier, and the W12.4 rules no task took. Carried from the alignment pass, 2026-10-11
  #web #milestone:library *(swept 2026-11-30)*
  Taken in part by spec `docs/specs/2026-12-09-intake-web-and-pictures.md`: `control-system` (PR #54), `page-shells`
  (PR #57), and `uploader-ready` (PR #62) built the placeholders, the ghost, outline, and dash text, the outline hover,
  `label.input` in an alert, `root-absolute`'s `data:` case, the phone gutter, the styled 404, the Continue link, the
  wordmark's target, `guarded-reachable`, and `file-input-present` (2026-12-13). The masked sign-in line, the
  interstitial identity lockup, and the favicon and scheme-change items moved to #335 in `launch` (2026-12-14).
  Placement: milestone library.
- [ ] **#83** `intake-2`'s copy read owes the redrafts `intake-1` recorded and did not write. PCF
  (`passb-copy-final.md`): the retry line (`:124-126`) for owner ruling 7; the three Navidrome strings (`:105`,
  `:143-145`, `:160-161`); every "Private Recordings" string in sections 5 and 6, renamed "Unlisted music" with
  "music" or "recording" where "album" would be wrong; the section 1 hint "One album at a time. Albums go in whole."
  (`:45`); section 4's `id3-tags` and extras-warning entries, with the seventeen new reasons `internal/reject` drafted
  (PCF section 4 holds only the chip labels: the adopted friendly and next-step strings live in the salvage
  `reject.go`). Also `unsupported-flac`'s wording ("unsupported bit depth ... export it again as 16-bit, 20-bit, or
  24-bit"), which the gate now also answers for 176.4 kHz and for rates above 768 kHz, where a member told to
  re-export at a depth they already have gets no help, `could-not-check`'s "Try again" against the retry path, the
  "{n} tracks are {label}" alert template that reads badly with several labels, and the three `API_DETAILS` lines
  `intake-1` T10 drafted in `web/src/lib/copy/deck.ts` (`store_url`, `extra`, `manifest`). Two contract reasons
  join the list, which Geoff sent here: "This FLAC is...", which reads oddly under a count such as "2 of 8 tracks",
  and "Download this album as FLAC", which is wrong for a member who ripped a CD or a record. The page ships the
  `deck`'s strings, and where the `deck` and PCF differ, the `deck` wins. Found by the `intake-1`
  pass, 2026-10-12 #milestone:library #copy *(swept 2026-11-30)*
  Moved to `library` on 2026-12-14: `docs/research/passb-copy-final.md` still holds "Private Recordings" seven times
  and Navidrome three, and `internal/reject` still holds "Download this album as FLAC" (`reject.go:67`) and "This
  FLAC is" (`reject.go:75`). Also fix the store field's placeholder there (#329).
  Placement: milestone library.
- [ ] **#85** The visual identity spec's records the intake spec moved: the catalog line's format (VI:243-244), and
  the list view, filtering, album page, and phone grid in "Open for rung 7" (VI:370-391), which move to the web pass
  after rung 9. #milestone:library *(swept 2026-11-30)*
  Taken in part by spec `docs/specs/2026-12-09-intake-web-and-pictures.md`: the phone header, alerts, and motion are
  done in its merged tasks (2026-12-13). The catalog line, list view, filtering, album page, and phone grid stay open
  here.
  Placement: milestone library.
- [ ] **#190** A collection whose allowlist shares no format with the library's renders "This isn't one of the formats
  the library keeps ()." `narrow` (`internal/intake/limits.go:222`) leaves an empty list and `joinFormats`
  (`internal/reject/reject.go:193`) returns an empty string for it. Ruled by Geoff on 2026-11-28: refuse the
  collection where its allowlist is saved, so no collection holds a list the library can't admit, and invent no
  member-facing copy for the state. Found by PR #33's review (`server-data`, checklist line 114) #bug #upload
  #milestone:library (2026-11-28). Moved to `catalog` on 2026-12-08: nothing saves `admission_format_allowlist`
  today (`internal/intake/collection.go:72` inserts it NULL), so the refusal lands with the collection writes (spec
  `docs/specs/2026-12-08-intake-server.md`) *(swept 2026-11-30)*
  Moved to `library` on 2026-12-14 under #334: nothing in `docs/specs/2026-12-14-catalog.md` saves an allowlist, so
  the refusal lands with the collection endpoints.
  Placement: milestone library.
- [ ] **#90** The route collections' owner is the earliest live admin at creation and is never reassigned, so a
  demoted former admin keeps ownership of "Library" and "Unlisted music"; `admin-api-2` decides what ownership grants
  and whether it follows the roster. The choice lives in `member.EarliestAdmin` (`internal/member/roster.go:199`).
  Found by the `intake-1` pass, 2026-10-12 #milestone:library *(swept 2026-11-30)*
  Moved to `library` on 2026-12-14 under #334: nothing in `docs/specs/2026-12-14-catalog.md` reassigns a collection.
  Placement: milestone library.
- [ ] **#329** Find each album's buy links, show the artist's website, and check both for staleness. `#feature`
  `#intake` `#milestone:library` *(2026-12-14)*
  Geoff, at the uploader sitting: "A goal of dubplate is to encourage users to support artists by purchasing music
  directly", and any store dubplate links to must be one where it can find the artist algorithmically. Bandcamp has
  no public search (its API serves labels and fulfillment partners only), so its links, and Mirlo's and Subvert's,
  come through MusicBrainz and Wikidata. dubplate reads the matched release's and artist's MusicBrainz purchase
  links, then fills gaps from the artist's Wikidata item (Qobuz artist ID P7071, Bandcamp release ID P11354). Geoff
  approved this order: the artist's own store, Bandcamp, Mirlo, and Subvert; then Qobuz and HDtracks; then
  `purchase for mail-order` links; then the member's optional `store_url` from a "Paid download" answer, shown only
  when no source finds a link. 7digital stays out while its 2026 status is unclear, the iTunes Store because it
  sells no lossless download, and the Discogs marketplace because it is mostly second-hand. The artist's homepage
  (MusicBrainz `official homepage`, Wikidata P856) is its own field, shown apart from the buy links (Geoff). A link
  checker tests each stored link on a schedule, hides one that stops answering, and reads MusicBrainz again for a
  replacement; it settles the group-scale principles spec's open "Staleness" cadence, and that spec's "Money points
  toward buying" section takes the new order. Also fix the store field's placeholder, "A store name or link", which
  invites a store name the server refuses (`validStoreURL` takes only an `https` URL).
  Moved to `library` on 2026-12-14 under #332, which takes it; `admit-matched` of
  `docs/specs/2026-12-14-catalog.md` takes only the capture of the purchase relations.
  Placement: milestone library.
- [ ] **#332** Show who supports each album, its buy links, and the artist's site. Geoff, 2026-12-14: 'I'd also like to
  add a "supports" section for each album in shared libary letting everybody know who's purchased the album. In
  addition, the album should include one (or more) purchase links.' 'And albums should have a link to the artist page,
  if one exists.' 'Use the Bandcamp search as the fallback'. 'generated mark, with uploads later.' A supporter is a
  member who bought the album in any form (`bought`, `cd`, `vinyl`). The uploader's support is read from
  `albums.user_id` and `albums.source`. This item builds the supporter table, the 'I bought this' control with how they
  bought it and an optional `https` link, and each member's generated mark: initials on a small record label in a
  palette ink, worked out from the display name and id, nothing stored. A removed member's supporter rows go with
  them. Links: the release's (`albums.release_links`), a sibling release's, the artist's (`artist_photos.links`), and
  a supporter's, in #329's order, with its link checker and Wikidata fill. The artist page is the artist's website,
  from the stored `official homepage` relation. When no source finds a buy link, the page builds a Bandcamp search
  link from the artist and title as it renders, `https://bandcamp.com/search?q=`, and never stores it; a filter to
  albums only is unconfirmed. Takes #329. #feature #web #milestone:library (2026-12-14)
  Placement: milestone library.
- [ ] **#334** Build the collection endpoints and page the admin API design deferred to 14b
  (`docs/specs/2026-10-10-rung-14a-admin-api-design.md:627-634`): retire, purge, reassign, shape edits with
  `if_version`, per-member overrides, and the layout template's closed grammar (record 0081). Takes #190 and #90.
  Geoff, 2026-12-24, adds: a "Your music" library for every member, sending any music to another library with its
  owner's approval, a description on each library, and app passwords that open one library ('a subsonic app should
  connect to a collection rather than a server').
  #feature #web #milestone:library (2026-12-14)
  Placement: milestone library.
- [ ] **#467** Keep the album name of a song added by itself `#improvement` `#pipeline` `#milestone:library` *(2026-12-24)*
  "Separate songs" makes each file an album of one track named for the song, and the album in its tags is dropped (`internal/intake/admit.go:685-697`). Geoff, 2026-12-24, wants a loose song to say what album it is from. Store the tag's album name and show it with the song.
  Placement: milestone library.
- [ ] **#468** Let a member choose light, dark, or the device's theme `#feature` `#web` `#milestone:library` *(2026-12-24)*
  The app follows the device until someone uses the header switch, and then nothing returns it to the device (`web/src/lib/theme.svelte.ts`). Geoff, 2026-12-24, wants all three choices. The library mockup draws them as a menu under the header icon. The spec decides whether the choice stays in a cookie or follows the account.
  Placement: milestone library.
- [ ] **#469** Word the upload page's limits from the server's settings `#bug` `#upload` `#milestone:library` *(2026-12-24)*
  The page says "lossless FLAC", "CD quality or better", and "4 GB" whatever an admin has set
  (`INTRO` in `web/src/lib/copy/upload.ts`). The refusal for low quality does the same
  (`BelowCDQuality` in `internal/reject/reject.go`). Send the page the format list, sample rate,
  bit depth, album size, and file count in force, and write both from them. Consider making the
  format list a web setting when #95 adds a second format.
  Placement: milestone library.

### launch

Builds from: `docs/specs/2026-10-05-rungs-12-16-replan-design.md` rungs 15 to 17, `:150-179` (frozen);
`docs/specs/2026-09-02-greenfield-server-build.md` rungs 15 to 17 (frozen); `docs/server-runbook.md` (living, the
operator doc tasks edit in place); `~/Projects/household-it/roles/dubplate-host/contract.txt` (living, household-it's).
Amended by: #198, #203, #204, #206, and #207. Needs: every earlier milestone, by the launch bar's part 1. Waits on:
#209 and #39; no cutover ruling is open.

- [ ] **#479** Keep a repair folder when its album is missing from the library `#bug` `#pipeline` *(2026-12-28)*
  Restore an older database and its library files, crash while a repair repeats, then restore the newer database.
  It records the repair as finished, so `cleanRepairs` (`internal/intake/`) removes the folder, then the server's
  only copy. PR #192 found it, and Geoff approved merging with it open, to fix before 0.8. Also say in
  `docs/server-runbook.md` "After a restore" what to do with a kept repair folder.
  Placement: milestone launch.

- [ ] **#444** Stop a request answered after sign-out from restoring the session `#bug` `#infra` *(2026-12-23)*
  A request in flight at sign-out can set a fresh session cookie (`internal/auth/gate.go:140`), so the member is signed back in. `endSession` waits only for `get_me` (`web/src/lib/api/me.svelte.ts:55`), and the fix belongs on the server. Rated Medium by PRs #176, #178, #180, and #181.
  Placement: milestone launch.

- [ ] **#445** Give share links their own cover-sizing pool `#bug` `#infra` *(2026-12-23)*
  One caller can hold all 64 sizing places, and every member's sized covers then answer error 0. A share link holder can do it with no sign-in (`internal/share/route.go:345`). The share route also answers a full queue as 500 `error` though it has a `busy` state, and each busy answer logs at Error (`internal/subsonic/art.go:95`). Rated Medium by PR #177, after #392.
  Placement: milestone launch.

- [ ] **#435** Fit the library and its lossy copies on orpheus's disk `#bug` `#infra` *(2026-12-21)*
  A read-only look at orpheus on 2026-12-21 found the library at 43.5 GB and its lossy copies at about 30.5 GB, against 38.99 GB free, so the launch run over `~/Music` cannot fit as things stand. The fix is household-it's (more disk or a volume) or a copy policy that makes fewer copies. Found by the launch-hardening spec's research (`docs/research/2026-12-21-launch-hardening.md`).
  Placement: milestone launch.

- [ ] **#436** Enable `chrony-wait.service` on orpheus so `After=time-sync.target` orders the serve unit `#improvement` `#infra` *(2026-12-21)*
  `chrony-wait.service` is disabled on orpheus, so `time-sync.target` is reached before the clock is set and the serve unit's `After=time-sync.target` (task `serve-unit` of docs/specs/2026-12-21-launch-hardening.md) orders nothing. The change belongs to household-it's `dubplate-host` role. Found by the launch-hardening spec's research.
  Placement: milestone launch.

- [ ] **#395** Cap the share links each member can mint `#improvement` `#security` *(2026-12-19)*
  A member can mint many share links to one album, and each link has its own listener pause, so together they pass the pause with no per-member bound (`internal/share`). Found by the `shares` review (PR #136).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task share-caps (2026-12-21).
  Placement: milestone launch.

- [ ] **#396** Stop a re-added member's old shares serving again `#bug` `#security` *(2026-12-19)*
  Removing a member never sets `deleted_at` on their shares (`internal/member/roster.go`), so adding the same member back makes their unexpired shares serve again with the old tokens. Found by the `share-route` review (PR #138).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task removal-cleanup (2026-12-21).
  Placement: milestone launch.

- [ ] **#397** Count a cookieless listener once, not once per audio request `#bug` `#infra` *(2026-12-19)*
  A visitor with no cookie is counted as a new listener on every audio request (`internal/share/route.go`), which spends the share's listener budget and can trip the pause for one real person. Related in the same reviews: an IPv6 client on a /48 or larger spreads load across limiter buckets, the limiter caps request rate and not open connections, and one listener counts twice across networks. Found by PRs #138 and #139.
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task share-caps (2026-12-21).
  Placement: milestone launch.

- [ ] **#398** Stop one wrong token or a stale app locking a member out of sign-in `#bug` `#security` *(2026-12-19)*
  The member sign-in limit in `internal/apppass/limit.go` is keyed on the username alone, so one wrong token a minute, or a lost phone still polling with a removed password, keeps that member's token sign-in refused, and one stale app behind a home router can spend the address limit for everyone there. The review asked whether to key the limit on member plus address. Found by the `sign-in` review (PR #123).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task signin-key (2026-12-21).
  Placement: milestone launch.

- [ ] **#399** Bound successful media requests `#bug` `#security` *(2026-12-19)*
  Nothing limits successful media requests on the single writer. The range case is metered: a request that starts after byte 0 adds its bytes and no track (`internal/volume/meter.go:141-158`), so what is left is a rate bound on media requests. Found by the `meter` review (PR #133).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task media-bound (2026-12-21).
  Placement: milestone launch.

- [ ] **#400** Drop a removed member's app-password secrets, not just refuse them `#improvement` `#security` *(2026-12-19)*
  Removal leaves the member's app-password secrets stored (`internal/member/roster.go`), and only the tombstone and the revocation epoch refuse them, so a regression in either check makes the old credentials work again. Found by the `credential-admin` review (PR #125).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task removal-cleanup (2026-12-21).
  Placement: milestone launch.

- [ ] **#401** Store share tokens as the lookup hash only `#improvement` `#security` *(2026-12-19)*
  `0020_shares.sql` stores the 16-byte share token in plaintext beside its SHA-256 lookup, so a read of the state database or a restore copy yields every working share link. Found by the `share-route` review (PR #138).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task share-store (2026-12-21).
  Placement: milestone launch.

- [ ] **#402** Keep share tokens out of the shell's refusal log `#bug` `#security` *(2026-12-19)*
  `boundedPath` in `internal/serve/shell.go` writes the request path to the refusal log, and under record 0088 the path holds the share token, so anyone reading the journal can replay a live link. Found by PRs #136, #138, and #139; the Caddy side is household-it #101.
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task serve-headers (2026-12-21).
  Placement: milestone launch.

- [ ] **#404** Stop hourly deltas revealing an album zip's size `#bug` `#security` *(2026-12-19)*
  On a quiet server the hourly deltas of `week_streams` and its band crossings can recover an album zip's size, which undoes the rounding the track-count banding added. Found by the `volume-ops` review (PR #135).
  Left out of spec docs/specs/2026-12-21-launch-hardening.md (2026-12-21): `internal/ops/opshttp/volume_test.go:263` pins `WeekStreams: 4` in a path the member-state chain owns, and rounding to 25 still lets band crossings bound a zip's track count. It needs a remedy the crossings cannot bound.
  Placement: milestone launch.

- [ ] **#390** Contain ffmpeg's parse of uploaded audio `#improvement` `#security` *(2026-12-18)*
  ffmpeg parses uploaded audio with all of serve's access, so a crafted file that reaches a decoder bug runs with the server's reach. The fix is a separate unit or Landlock. It lands before launch. Found by the `copies-encode` review (PR #128, finding M2).
  Placement: milestone launch.

- [ ] **#391** Cap copy size and keep free space on the state volume `#improvement` `#infra` *(2026-12-18)*
  Nothing caps the size of a lossy copy or keeps free space on the state volume, and quotas don't charge copies, so a large library can fill the volume. Found by the `copies-encode` review (PR #128, finding M1); its eight Low findings stay in that pull request's body.
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task copy-cap (2026-12-21).
  Placement: milestone launch.

- [ ] **#383** Require a recent sign-in to mint an app password `#improvement` `#security` *(2026-12-18)*
  `create_app_password` needs no recent sign-in, so a stolen session cookie becomes a credential that never expires. Gating it on `DUBPLATE_REAUTH_WINDOW` belongs with the minting page. Found by the `app-passwords` review (PR #121, finding M1); `app-password-page` shipped without it (PR #122).
  Placement: milestone launch.

- [ ] **#384** Keep a restore from bringing back removed app passwords `#bug` `#security` *(2026-12-18)*
  A restore onto the same box brings back app passwords removed after its snapshot, so a removed credential signs in again. It needs an auth-leaf record or an epoch bump on restore. Found by the `app-passwords` review (PR #121, finding M3).
  Left out of spec docs/specs/2026-12-21-launch-hardening.md (2026-12-21), a judgment call Geoff may reverse: the operator's backup holds the auth leaf (#198, #103), so a restore brings the epochs back too.
  Placement: milestone launch.

- [ ] **#385** Name a lost app-password key file in a doctor row `#improvement` `#security` *(2026-12-18)*
  Serve mints a new key without a word when the key file is gone, and every stored app password then reads unreadable. `credential-admin`'s doctor row should name it. Found by the `app-passwords` review (PR #121, finding L3).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task key-doctor (2026-12-21).
  Placement: milestone launch.

- [ ] **#386** Fix the app-password page's cap and refusal lines `#bug` `#infra` *(2026-12-18)*
  At a cap of 1 the page reads "1 app passwords", and at a cap of 0 the cap line shows beside the empty state. A refused removal shows the members-page line "That member is no longer in the group. Reload the page.", because the server's `not_found` carries no detail. The spec's "Words" has no line for a refused name, a blank name, or the copy control's label. Found by `app-password-page` (PR #122).
  Placement: milestone launch.

- [ ] **#387** Restore the 44px target on the phone header's mark `#bug` `#infra` *(2026-12-18)*
  Below 640px the wordmark is screen-reader only and the mark is 24 by 44, under the visual identity spec's 44px rule. One class in `SiteHeader.svelte` reverses it, and no spec says what the phone header becomes. Found by `app-password-page` (PR #122).
  Placement: milestone launch.

- [ ] **#394** Scope the CSP and the shared origin for the app-password and share pages `#improvement` `#security` *(2026-12-19)*
  #48's CSP scope and shared-origin part moved to `launch` in the playback spec's sweep table, and no launch item held it. `/rest`, the web app, and the public `listen` page now share one origin, so the Content-Security-Policy and cookie scope need one reading before first launch. Found by the playback close-out.
  Placement: milestone launch.

- [ ] **#43** The `;`-segment and case-variant prefix gaps and the percent-encoding ban revisit are still open: UNI-H2, L-20, L-21, and L-51 landed in `playback` (PRs #130 and #134), and no playback change touches `internal/serve`'s prefix handling. Carried from the alignment pass, 2026-10-11 #streamer #milestone:launch *(swept 2026-11-30)*
  Reworded 2026-12-21: the `;`-segment and case-variant gaps are taken by spec docs/specs/2026-12-21-launch-hardening.md, task serve-headers; the percent-encoding ban revisit stays here.
  Placement: milestone launch.

- [ ] **#369** Look for an accepted Library album with no release before the first deploy `#bug` `#infra` *(2026-12-16)*
  An accepted Library album whose `match_candidate` holds no `release` would stall in `accepted`, since admission needs the stored release. No deploy has run, so none should exist; check the store before the first deploy. Found by `admit-matched` (PR #109).
  Placement: milestone launch.

- [ ] **#351** Documents send no `Cross-Origin-Opener-Policy` `#security` *(2026-12-16)*
  A page that opened the sign-in link's tab can swap its token before the member clicks. Set the header in
  `internal/serve/headers.go`. Found by `link-fragment`'s security review (PR #105), finding L4.
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task serve-headers (2026-12-21).
  Placement: milestone launch.
- [ ] **#349** Rewrite the runbook's "Keep the sign-in link out of the access log" (`docs/server-runbook.md:702`) after `link-fragment` merges. `#docs` *(2026-12-16)*
  The section describes the query token; the fragment makes the access-log mitigation moot. `deploy-orpheus` held
  the runbook, so `link-fragment` left it.
  Placement: milestone launch.
- [ ] **#348** Prove the serve unit's `User=` and `ProtectProc=` on orpheus at the first deploy. `#ops` *(2026-12-16)*
  The user manager the unit proof ran under skips `User=` and `ProtectProc=invisible`, so they are unproven. Read
  `systemctl show` on the live unit and its sign-in answer after the first deploy. From `unit-hardening` (PR
  #104).
  Placement: milestone launch.
- [ ] **#346** household-it's `roles/dubplate-host/trusted-proxy.env` is now unread. `#ops` *(2026-12-16)*
  The template carries the proxy rows, so the role's file has no reader. A note for household-it to drop it or
  keep it as the source. From the launch-groundwork spec's backlog sweep.
  Placement: milestone launch.
- [ ] **#345** A failure between `deploy.sh`'s binary swap and the unit start skips the rollback. `#bug` `#infra` *(2026-12-16)*
  A failed `daemon-reload` or a dropped ssh after the `mv` leaves the new binary live with no table. The next run
  keeps that binary as `.kept`, and a serve restart there makes the `cp -p` restore fail. An EXIT trap and an `mv
  -f` restore fix both; the spec named neither. Found by `deploy-orpheus` (PR #103), review finding M2.
  Left out of spec docs/specs/2026-12-21-launch-hardening.md (2026-12-21): `deploy.sh` writes only to orpheus and shell takes no behavior tests, so no workstation check can show the rollback runs.
  Placement: milestone launch.
- [ ] **#344** Loopback trust covers every local process on orpheus. `#security` `#ops` *(2026-12-16)*
  With the trusted-proxy rows rendered, a local process can set `X-Forwarded-For` to dodge the per-client sign-in
  limits; the per-address and mail limits hold. The fix belongs to household-it: an nftables rule on `lo` that
  admits port 8080 only from Caddy's uid. Found by `deploy-orpheus` (PR #103), review finding M1.
  Placement: milestone launch.
- [ ] **#74** The member cap on every add channel (PS:128-151, acceptance row A1; ruling 4's default of 20): one check
  in the roster's add path, `member add` and `add_member` both, the bootstrap never refused, an over-cap roster loaded
  with a `doctor` row. The pass that builds it edits PS:145-147 in place: no command-line set verb exists, and
  `admin-api-1`'s notice rule sends no notice for the seed rule or the command line. The `admin-api-1` plan moved it
  here (its P12), 2026-10-11 #auth #milestone:launch *(swept 2026-11-30)*
  Moved to `launch` on 2026-12-14: roster rules with no file in `docs/specs/2026-12-14-catalog.md`; it is the launch
  bar's acceptance row A1.
  Placement: milestone launch.
- [ ] **#75** Removing or demoting an admin sends no notice mail; the spec scopes the notice to sensitive settings,
  and the security read carried it over. From PR #4, 2026-10-12 #auth #milestone:launch *(swept 2026-11-30)*
  Moved to `launch` on 2026-12-14: a roster rule with no file in `docs/specs/2026-12-14-catalog.md`.
  Placement: milestone launch.
- [ ] **#81** The members list marks the signed-in admin's row "(you)" and refuses self-removal; another admin removes
  you (Geoff, 2026-10-11). Today removing yourself signs you out mid-page. From PR #4, 2026-10-12 #auth
  #milestone:launch *(swept 2026-11-30)*
  Moved to `launch` on 2026-12-14: a roster rule with no file in `docs/specs/2026-12-14-catalog.md`.
  Placement: milestone launch.
- [ ] **#335** Web carries from #57 that belong at launch: the masked "Sign in as a***@" line (security L4), the
  interstitial identity lockup, and the favicon lists and the scheme-change toggle, which merge into the architecture
  read's findings at the `webapp` icons table and the theme toggle (`SiteHeader.svelte:34`, `:67-69`). Split from #57
  by the 2026-12-14 catalog sweep. #web #milestone:launch (2026-12-14)
  Reworded 2026-12-16: the favicon table (`7cb67bcb`) and the scheme toggle (`08816fad`) landed. The masked line and
  the interstitial lockup stay.
  Placement: milestone launch.
- [ ] **#198** Write the spec that retires `internal/backup`, the `dubplate-server backup` verb, and rclone, then
  trims rung 16's backup scope (`docs/specs/2026-10-05-rungs-12-16-replan-design.md`). Geoff ruled on 2026-11-29 that
  0.8 leaves backups to the operator. The retired host's `flac` package line goes with `cloud-init/` in #205.
  household-it's `roles/dubplate-host/install.sh:8-9` still says dubplate's backup wants rclone v1.74.3 or later, a
  note for household-it once this lands. Left alone, the binary ships a verb and two host tools that 0.8 no longer
  offers. Source: the records plan (`docs/specs/2026-11-29-records-plan.md`) #improvement #arch (2026-11-30) *(swept
  2026-12-07)*
  Placement: milestone launch.
- [ ] **#148** Restore-seal and intent hardening from `cleanup-store`'s reads (PR #14), none blocking. household-it's
  role creates orpheus's store leaf fresh (`roles/dubplate-host/install.sh:18`), so no old store should carry a
  restore-intent record there; inferred from the role, not checked on the host. At the first deploy, look read-only
  that the leaf is empty, because the flat wire shape refuses an old nested intent with `restore --resume` refusing it
  too (or bump `intentFormat` so the refusal names the cause).
  Pin `SealStage`'s call in `StageFile` with a test, since nothing fails if it is deleted. Make `Record` require a
  sealed stage, not only a verified one. `SealStage` chmods and opens the stage path before `verifyStage`'s `Lstat`,
  so lstat first or open with `O_NOFOLLOW`. Comment `RestoreIntent` as the on-disk wire. Refuse `into_nonempty`
  without `library_root`. #improvement #store *(swept 2026-12-07)*
  Placement: milestone launch.
- [ ] **#9** Geoff: review the two seed albums parked in `/srv/music/review/2026-08-31/geoff/` (Aim "Hinterland
  (Remastered)", illuminati hotties "POWER", plus a TV Girl zine PDF) #pipeline *(swept 2026-11-30)*
  Placement: milestone launch.
- [ ] **#103** Offer a local snapshot command for host backups (`dubplate-server snapshot --to DIR`) The media server
  backs up `/var/lib/dubplate` nightly with restic. Today it stops dubplate for a few seconds, copies `auth` and
  `store` with rsync, and restarts it, because the store cannot be copied while open. A command that writes a
  consistent copy of the state directory while the server runs, exiting non-zero on failure, lets the host drop the
  stop and restart. Source: glw907/servers#5 (pass 2, task M6) and the self-hosting design's "Media, at 03:00".
  2026-10-20 #infra #initiative:self-hosting *(swept 2026-11-30)*
  Placement: milestone launch.
- [ ] **#37** The first deploy of the store-backed binary on orpheus follows the runbook's "Install order", not its
  6d upgrade: household-it's role lays down no roster file, and household-it says dubplate has no unit on orpheus yet
  (`docs/systems/servers.md:124`). Inferred, not checked on the host; the deploy confirms it read-only. The same
  launch work: enabling the serve unit; criterion 14's `runuser` and holder clauses from the store spec, with the
  settings-home pass's Ruling 2 (`deploy.sh` halts on `check`'s nonzero exit before it restarts `serve`); secrets in
  every `music`-uid verb's environment; and SMTP from orpheus. Carried from the alignment pass, 2026-10-11 #infra
  #milestone:launch *(swept 2026-12-07)*
  Placement: milestone launch.
- [ ] **#38** Drive the `systemd-run` sandboxed `member add` and `doctor` on orpheus, which the store identity pass's
  smoke never exercised, and walk the remaining runbook lines against orpheus. Carried from the alignment pass,
  2026-10-11 #infra #milestone:launch *(swept 2026-12-07)*
  Placement: milestone launch.
- [ ] **#39** Before launch, settle the archive's second copy, per-collection relocation, and store identity (R9's
  option b, whose text stays in the store spec). The tar on the retired host is gone. The copies left are the `.age`
  file `docs/HISTORY.md:660-666` records (`~/.local/share/dubplate/archive/musicbox-retired-2026-10-05.tar.gz.age`,
  absent on pavilion, thinkpad-x1 unchecked) and R2's `state/navidrome.db` with the snapshots under `_archive/state/`.
  The second copy is the operator's to make, since 0.8 leaves backups to the operator (#198). Carried from the
  alignment pass, 2026-10-11 #infra #milestone:launch *(swept 2026-12-07)*
  Placement: milestone launch.
- [ ] **#40** Amperfy's roster walk (`docs/roster-walk.md`) is the attended gate before launch. Tempus's walk ran on
  2026-10-10 (`1f4f232`, 11 of 11 flows). Carried from the alignment pass, 2026-10-11 #streamer #milestone:launch
  *(swept 2026-11-30)*
  Placement: milestone launch.
- [ ] **#41** Add a restore check (C14 from the `admin-api` spec review): after a same-box restore, which replaces the
  store and keeps the auth leaf, list each live member whose epoch record is later than the restored snapshot's stamp.
  The runbook already carries the re-run-removals line. Carried from the `admin-api` spec fold, 2026-10-10 #infra
  #milestone:launch *(swept 2026-11-30)*
  Placement: milestone launch.
- [ ] **#89** The deploy pass owes, from PR #6's triage (items 9 and 14): confirm orpheus's `/srv/music/staging`, the
  fresh directory household-it's role creates (`roles/dubplate-host/install.sh:16`), is empty before the first deploy,
  since the first sweep cleans anything in it as rowless; narrow `/srv/music` in the serve unit's `ReadWritePaths`
  with `ReadOnlyPaths` or `InaccessiblePaths` for any directory beside the library and staging; `install -d` re-applies owner and mode to an existing library
  root; the state-dir leg's `deploy.sh` check is a substring `grep` (a commented-out line passes); `backup`,
  `restore`, and `member` apply only the lexical staging-versus-library check, and staging is never checked against
  `DUBPLATE_STATE_DIR`. Found by the `intake-1` pass, 2026-10-12 #ops #milestone:launch *(swept 2026-12-07)*
  Partly taken by spec docs/specs/2026-12-15-launch-groundwork.md, task deploy-orpheus (2026-12-16): the state-dir leg's substring grep and the library
  root's re-own. Reworded 2026-12-16: what stays is the empty-staging check and the `/srv/music` listing at the first
  deploy (a host fact the narrowing waits on), and the lexical checks in `backup`, `restore`, and `member`.
  Placement: milestone launch.
- [ ] **#120** The residue of `cleanup-web` (PR #15): W4's page scaffolding in the login, interstitial, and error
  route files, and W5's unused component-layer rules in `components.css` (`web/scripts/gates/g1.ts` documents them as
  the one route to a status colour). The admin shell, the single `fetch` site, the button sizes, and the state and
  token nits landed. Findings W4 and W5, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #web
  #milestone:launch *(swept 2026-11-30)*
  Reworded 2026-12-16: W4 stays. W5 is a question for Geoff: whether a status family's component rules (dash, info,
  badge and link variants, `mono-label`, `slide-home`) stay before any page renders them, since `control-system`
  built the dash rules and their rendered contrast row.
  Placement: milestone launch.
- [ ] **#203** Make dubplate's non-secret server settings literals in the env template. Geoff's shell stopped loading
  `~/.local/secrets` (workstation PR #324, task `launch-env` of the 2026-12-06 secrets-env spec), so a value comes
  only from a caller that sources the file. `env/dubplate-server.env.template` takes each bare `NAME=` row from the
  workstation store, among them non-secret rows such as `DUBPLATE_SMTP_HOST`, `DUBPLATE_SMTP_PORT`,
  `DUBPLATE_R2_BUCKET`, and `DUBPLATE_ADMIN_EMAIL`. `deploy.sh:85-88` sources the store itself, so nothing is broken
  now. Left alone, those values stay in the secrets store, and `deploy.sh` aborts naming each one the store ever
  drops. Fix: write them into the template as literals. #improvement #infra (2026-12-06) *(swept 2026-12-07)*
  Reworded 2026-12-14: `DUBPLATE_ADMIN_EMAIL` and the SMTP host are personal or household details that a public repo
  must not carry, so the fix needs a home other than template literals.
  Placement: milestone launch.
- [ ] **#205** Delete `scripts/provision.sh`, `scripts/firewall-rules.json`, and `cloud-init/`: household-it lays
  down orpheus, so nothing here provisions a host. Take the `scripts/check.sh` lines that name them (`:18`, `:110`,
  `:410-411`) and the `CLAUDE.md` mentions in the shell list and the systemd rule with them, and the README's "Kept
  identifiers" line once #204 lands too. This moots #10, #68, and #106's image-fallback finding (G10). No allow rule
  in `.claude/settings.json` names them. Source: the plan-ready research (`docs/research/2026-12-07-plan-ready.md`)
  #infra #cleanup (2026-12-07)
  Taken by spec docs/specs/2026-12-14-catalog.md, task gate-housekeeping (2026-12-14); `.claude/instructions/api-access.md:10` is a step for Geoff's session.
  Reworded 2026-12-16: done by PR #97 but for `README.md:18`, taken by spec docs/specs/2026-12-15-launch-groundwork.md, task deploy-orpheus (2026-12-16).
  Placement: milestone launch.
- [ ] **#206** Match `docs/server-runbook.md`'s install order to household-it's `roles/dubplate-host/contract.txt`, so
  a renumbered step fails a check, and settle which file carries the trusted-proxy rows (the role's
  `/etc/dubplate/trusted-proxy.env` or the template's rows in `server.env`). The role's `contract.txt:1` and
  `install.sh:2-3` cite different steps today. Source: the plan-ready research
  (`docs/research/2026-12-07-plan-ready.md`) #infra #docs (2026-12-07)
  Reworded 2026-12-16: spec docs/specs/2026-12-15-launch-groundwork.md, task deploy-orpheus, settles the proxy rows: they go in the env template,
  as runbook step 8 has them. The install-order check stays.
  Placement: milestone launch.
- [ ] **#207** Bring pavilion's `~/Music` into dubplate on orpheus with `catalog`'s folder-admit command.
  Geoff, 2026-12-07: "The music comes from this workstation."
  The folder is a copy of the `music-library` R2 bucket's `library/` made on 2026-11-24, and the workstation's
  `music-backup` copies it back each night. The ruling replaces household-it's 2026-10-20 one that music moves from
  the bucket. How the files reach orpheus is the launch spec's call. Source: Geoff's ruling, filed by the plan-ready
  research (`docs/research/2026-12-07-plan-ready.md`) #infra #initiative:dubplate-server (2026-12-07)
  Placement: milestone launch.
- [ ] **#209** Launch waits on household-it #31: household-it's backup stores `/var/lib/servers/dubplate-staging` and
  its restore requires `/var/lib/dubplate`, a gap that stays latent until dubplate has a unit on orpheus. Check it is
  closed before the first deploy. Source: the plan-ready research (`docs/research/2026-12-07-plan-ready.md`) #infra
  (2026-12-07)
  Placement: milestone launch.
- [ ] **#341** Rewrite the runbook's sign-in link paragraph once the token rides the fragment `#docs` `#auth` *(2026-12-16)*
  `docs/server-runbook.md:702`, "Keep the sign-in link out of the access log", describes the `?t=` query form.
  `link-fragment` of `docs/specs/2026-12-15-launch-groundwork.md` moves the token to the fragment, but the runbook is `deploy-orpheus`' file
  tonight. Found by that spec.
  Placement: milestone launch.
- [ ] **#342** Tell household-it that `roles/dubplate-host/trusted-proxy.env` goes unread `#infra` *(2026-12-16)*
  `deploy-orpheus` of `docs/specs/2026-12-15-launch-groundwork.md` puts the trusted-proxy rows in dubplate's env template, so the role's file is
  never read once that task merges. A note for household-it's session. Found by that spec.
  Placement: milestone launch.
- [ ] **#343** Prove the fuzz run starts for a change to `internal/fsys/path.go` alone `#infra` *(2026-12-16)*
  `fuzz-trigger` of `docs/specs/2026-12-15-launch-groundwork.md` adds the path to `fuzz.yml`'s triggers, and its own pull request edits `fuzz.yml`, which
  starts the run regardless. The first pull request that touches only `internal/fsys/path.go` shows the trigger works.
  Found by that spec.
  Placement: milestone launch.

## On touch

Items that wait for work on a named path.

- [ ] **#446** Check private covers on the two routes that skip it `#bug` `#pipeline` *(2026-12-23)*
  `carrierCover` and the photo search's `fallback` (`internal/pictures/ops.go`, `search.go`) give out a private album's cover unchecked, and a cover replaced after admission passes the new check. Rated Medium by PR #170. Nothing makes a private collection yet.
  Placement: trigger the first private collection.

- [ ] **#86** Add rung 9's MusicBrainz buy-link capture at admission (PS:759-761) to the streamer spec's "Forward
  hooks the current build owes" (`:945`); hook 12 (a portable layout) already sits at rung 9. `pipeline` builds both.
  *(swept 2026-11-30)*
  Reworded 2026-12-17: `admit-matched` stores the release's purchase relations on the album row (PR #109); only the spec's
  hook line is left.
  Placement: on touch `docs/specs/2026-09-07-streamer-2-0-design.md`.

- [ ] **#382** Start a run probe's deadline after its first admitted background turn `#bug` `#pipeline` *(2026-12-17)*
  A run's probe waits in the background lane inside the probe's 180-second deadline. With `DUBPLATE_INTAKE_CHECK_WORKERS` above 1 and members uploading steadily, several run probes share one turn in five and can pass the deadline, so they end `match_unavailable` and are reported as "MusicBrainz did not answer". Production runs one worker, so it does not happen today. Fix it by starting the deadline after the first admitted turn, or leaving a timed-out background probe retryable, before the setting goes above 1. Found by `folder-admit-rank`'s security review (PR #113, Medium).
  Placement: trigger `DUBPLATE_INTAKE_CHECK_WORKERS` set above 1.

- [ ] **#375** Close the swap between `folderToRead`'s two path checks `#bug` `#pipeline` *(2026-12-17)*
  `folderToRead` resolves the folder by path twice (`cmd/dubplate-server/folderadmit.go:111,115`), so a writer to a parent directory can swap a component between the checks, and a bind mount inside the folder escapes the check, which compares paths only. A resolved served directory that is itself a link has no test (`folderadmit.go:204-206`). `copyIn` follows a link that stays inside the folder. Found by `folder-admit`'s security review (PR #111, Low).
  Placement: on touch `cmd/dubplate-server/folderadmit.go`.

- [ ] **#376** Tighten a run's reservation and limit rules `#bug` `#pipeline` *(2026-12-17)*
  Several Lows from `folder-admit`'s review (PR #111): `run_reservations.user_id` has no `ON DELETE`, so a dead run's row can block deleting the named member (`internal/store/migrations/0015_origin.sql:35`); `runLimits` skips the `may_upload` check (`internal/intake/folder.go:290-309`); `createRun` reuses the free-space reading taken before the copy (`folder.go:148,169`); at a 1-hour resume window the worker can expire a live run's reservation; the overlap list leaves out the state directory; polling has no bound; and a dead run's job record keeps serve polling every 2 seconds until a runner recovers it (`internal/ops/jobs/operations.go:240-249`). The runbook also overstates the staging space a run needs.
  Placement: on touch `internal/intake/folder.go`.

- [ ] **#377** Report a cancelled run's albums and sanitize its scan errors `#improvement` `#pipeline` *(2026-12-17)*
  After a cancel, the albums in flight go unreported and the held ones wait out the hold (`cmd/dubplate-server/folderadmit.go:269,298`). Scan errors and the overlap refusal print folder names without the report sanitizer (`internal/intake/folder.go:98`, `folderadmit.go:208`). The 30-second store deadline also covers the folder scan (`folderadmit.go:98`), and `serverRunning` takes the intake lease for a moment, which can race a starting serve. Found by `folder-admit`'s review (PR #111, Low).
  Placement: on touch `cmd/dubplate-server/folderadmit.go`.

- [ ] **#378** Hide a run's rows from the named member and filter them in `tus` authorize `#bug` `#upload` *(2026-12-17)*
  The named member's upload views list a run's rows (`internal/intake/service.go:211,336`), and `tus` authorize lacks the `job_id IS NULL` filter (`internal/intake/tuswrap.go:126`). Both are read-only today. Found by `folder-admit`'s security review (PR #111, Low).
  Placement: on touch `internal/intake/tuswrap.go`.

- [ ] **#379** Make the pictures ownership check fail when both user ids are zero `#bug` `#upload` *(2026-12-17)*
  The pictures check passes when the uploader and the actor are both zero (`internal/pictures/ops.go:123`); `canChange` still refuses. Found by `folder-admit`'s security review (PR #111).
  Placement: on touch `internal/pictures/ops.go`.

- [ ] **#380** Clean up the staged bytes of a run killed mid-copy `#improvement` `#pipeline` *(2026-12-17)*
  A run killed mid-copy leaves its staged bytes for the resume window (`internal/intake/cleanup.go:59-61`). Found by `folder-admit`'s security review (PR #111).
  Placement: on touch `internal/intake/cleanup.go`.

- [ ] **#381** Fix the folder-admit tests' wording and the FIFO test's failure mode `#improvement` `#pipeline` *(2026-12-17)*
  Removing `O_NONBLOCK` makes the FIFO test hang, not fail, and it relies on Linux FIFO behavior. "inside staging" names staging itself, the "outside both" row checks only the base name, and the scan test's comment claims link B without naming a mutation. Found by `folder-admit`'s review (PR #111).
  Placement: on touch `cmd/dubplate-server/folderadmit_test.go`.

- [ ] **#371** Account for `cover.jpg` in the stray-file sweep `#improvement` `#pipeline` *(2026-12-16)*
  `cover.jpg` is a library file with no `submission_files` row. A later stray-file sweep must read `albums.cover_hash` to account for it. Found by `cover-in-files`' security review (PR #110, Low).
  Reworded 2026-12-25: the retag half is `repair-journal` in spec `docs/specs/2026-12-21-decision-queue.md`.
  Placement: on touch `internal/catalog/`.

- [ ] **#372** Decide what an admitted album does when its kept picture's file is lost `#improvement` `#pipeline` *(2026-12-16)*
  A kept picture whose stored file is lost holds its album `accepted`, retried each sweep, until the stall mail reaches the admins. This follows the spec's retry rule, and no fallback to admitting without a cover is built. Found by `cover-in-files`' diff review (PR #110).
  Placement: on touch `internal/intake/admit_cover.go`.

- [ ] **#358** Surface an admission entry that recovery cannot finish `#bug` `#pipeline` *(2026-12-16)*
  An open journal entry that recovery cannot finish stops all admission until an admin acts: a changed moved file, a held album whose files already moved, or `built_path` stored as an absolute path after a library-root change. It shows only in the log and the stall mail, with no event or doctor row of its own. Found by `admit-recovery`'s security review (PR #106, M1).
  Folded 2026-12-25 into spec `docs/specs/2026-12-21-decision-queue.md`: `stopped-settle` and
  `stopped-list` build the server half. The page is the later web spec's, which closes this.
  Placement: on touch `internal/intake/admit.go`.

- [ ] **#359** Sync nested extras directories before the admission plan `#bug` `#pipeline` *(2026-12-16)*
  Nested extras directories are not synced before the plan, so a power loss can drop a nested extra, and recovery then stops for an admin. Found by `admit-recovery` (PR #106).
  Placement: on touch `internal/catalog/`.

- [ ] **#360** Re-check extras against the gate at admission `#bug` `#pipeline` *(2026-12-16)*
  No extra has a gate hash, so a staged extra that changed after the gate read it is admitted. It predates `admit-recovery`, which found it (PR #106). Record 0072 and the extras that no quota charges are the same question, and `admit-unlisted`'s review found that one (PR #101).
  Placement: on touch `internal/intake/gate/file.go`.

- [ ] **#361** Bound and deduplicate `recordFailure`'s reason `#improvement` `#pipeline` *(2026-12-16)*
  `recordFailure` deduplicates on the exact error text, and keeps that text unbounded in `submission_events.reason`, which members never see. Found by `admit-recovery` (PR #106).
  Placement: on touch `internal/intake/admit.go`.

- [ ] **#362** Show "All done" for an admitted upload `#bug` `#upload` *(2026-12-16)*
  `web/src/routes/upload/YourUploads.svelte:33` tests `r.state === 'accepted'` for "All done. You can close this page.", so the line vanishes once an album the page watched is admitted. `isFound` from `store.svelte.ts` is the fix. Found by `uploader-states` (PR #107).
  Placement: on touch `web/src/routes/upload/YourUploads.svelte`.

- [ ] **#363** Fade a switch while its write is out `#bug` `#upload` *(2026-12-16)*
  `web/src/lib/styles/components.css:404` fades an `aria-disabled` `.btn` but not a `.toggle`, so a switch looks live while a write is out; the covers page's switches share it. Found by `uploader-states` (PR #107).
  Placement: on touch `web/src/lib/styles/buttons.css`.

- [ ] **#364** Send `missing_tracks` for an admitted album `#bug` `#upload` *(2026-12-16)*
  `get_submission` reads `missing_tracks` and `missing_count` only while a submission is `accepted` (`countColumns`, `internal/intake/service.go`), so an admitted album with tracks missing answers none and the page's "In this library, with 20 of 24 tracks" line and list never reach a member, where the spec says "accepted or admitted". It is a one-line change plus `openapi.yaml`'s text. Found by `uploader-states` (PR #107) and `admit-matched` (PR #109).
  Placement: on touch `internal/intake/service.go`.

- [ ] **#365** Check `disc >= 1` when building `missing_tracks` `#bug` `#upload` *(2026-12-16)*
  `internal/intake/service.go:247` builds `missing_tracks` without checking `disc >= 1`, which `openapi.yaml` promises; a release track with no disc would make the page refuse the whole answer. Found by `uploader-states` (PR #107).
  Placement: on touch `internal/intake/service.go`.

- [ ] **#366** Check a release link's host as well as its scheme before it is rendered `#improvement` `#upload` *(2026-12-16)*
  `release_links` comes from crowd-edited MusicBrainz relations. The task that renders it (#332) should check the host as well as the scheme. Found by `admit-matched`'s security review (PR #109).
  Placement: trigger #332 renders `release_links`.

- [ ] **#367** Reuse an artist row for a credit with no MusicBrainz id `#bug` `#pipeline` *(2026-12-16)*
  An artist row keeps the names its first credit carried, and a credit with no MusicBrainz id adds a new row each time. Found by `admit-matched`'s review (PR #109).
  Placement: on touch `internal/catalog/`.

- [ ] **#354** Check the 32-hex fallback in `PlaceTracks` `#bug` `#pipeline` *(2026-12-16)*
  `internal/catalog/layout.go`'s `PlaceTracks` doesn't check its 32-hex fallback directory. When albums already lie at
  both `Tracks/<8 hex>` and `Tracks/<32 hex>`, that upload is refused at its rename on every sweep. It fails safe and
  alerts by stall mail, and only a member who crafts album names after their own submission id reaches it. Found by
  `admit-tracks`' security review (PR #108, Low).
  Placement: on touch `internal/catalog/layout.go`.

- [ ] **#355** Tie `oneTrackKey` to the gate's album key `#improvement` `#pipeline` *(2026-12-16)*
  `oneTrackKey` in `internal/intake/admit.go` copies the formula of `gate.albumKey`
  (`internal/intake/gate/album.go:153`), so a change to one can drift from the other. An exported gate function would
  tie them together. Found by `admit-tracks`' review (PR #108).
  Placement: on touch `internal/intake/gate/album.go`.

- [ ] **#356** Settle recovery for a one-track album whose audio became held after the rename `#bug` `#pipeline` *(2026-12-16)*
  In `internal/intake/admit.go`'s `addOneTrackAlbums`, recovery after the rename ran fails every pass for a track that
  became held, and holds the journal open for an admin, as the album path does. Nothing else writes Library track rows
  today, so it can't happen yet. Found by `admit-tracks`' security review (PR #108, Low).
  Placement: trigger a second writer of Library track rows.

- [ ] **#353** No rendered row holds the sign-in page's first answer back across a second link `#test` *(2026-12-16)*
  The stale-answer guard (`attempt`) in the link page has no row that proves it. Found by `link-fragment`'s review
  (PR #105).
  Placement: on touch `web/src/routes/login/link/+page.svelte`.
- [ ] **#352** After a second sign-in link, Back from a later page may leave that page on screen `#bug` `#web` *(2026-12-16)*
  The rewritten history entry carries no kit metadata (`web/src/lib/auth/link-token.ts`). Found by `link-
  fragment`'s security review (PR #105), finding L2.
  Placement: on touch `web/src/lib/auth/link-token.ts`.
- [ ] **#347** The `RemoveIPC=yes` comment in the serve unit overstates what the line does. `#cleanup` *(2026-12-16)*
  `RemoveIPC=` clears the `music` user's IPC objects when the last unit running as `music` stops; it has no effect
  today. Suggested text: `# serve uses no SysV or POSIX IPC. On stop, the music user's IPC objects are removed
  once no unit runs as music.` Found by `unit-hardening` (PR #104).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task serve-unit (2026-12-21).
  Placement: on touch `systemd/dubplate-server-serve.service`.
- [ ] **#336** Rule on the duplicate check an incomplete album gets past `#bug` `#upload` *(2026-12-15)*
  With `DUBPLATE_INTAKE_ACCEPT_INCOMPLETE` on, an album that lacks one track of a release the library already holds
  passes `internal/intake/accept.go`'s duplicate check, so the library can hold the release twice until `queue`'s
  replace decision. The setting defaults to off. Found by `incomplete-albums`' security review (PR #100, Medium); it
  needs Geoff's ruling before an admin turns the setting on.
  Placement: trigger an admin turning on `DUBPLATE_INTAKE_ACCEPT_INCOMPLETE`.

- [ ] **#338** Treat `submission_files.original_tags` as member text in every reader `#improvement` `#pipeline` *(2026-12-15)*
  The column holds up to 64 KiB of the tags a member's file arrived with. A reader must never inline it in HTML and
  never trust its `rg_*` or `mb_*` values. Found by `gate-loudness`' security review (PR #99).
  Placement: trigger the first reader of `submission_files.original_tags`.

- [ ] **#52** `serve`'s job runner, its instance lease, and job recovery go to the first pass whose page starts a job
  over HTTP (`admin-api` spec `:638`). `admin-api-1` is not that pass: its mount answers the three job operations
  `unavailable`, and `folder-admit` of `docs/specs/2026-12-14-catalog.md` is a command, not a page. Carried from the
  `admin-api` spec fold, 2026-10-10 #ops *(swept 2026-11-30)*
  Placement: trigger the first page that starts a job over HTTP.

- [ ] **#130** Take TypeScript 7.0.2 (held at 6.0.3). Geoff ruled it into the structure round's sweep, 2026-11-20, but
  both peer ranges exclude 7 that day: `svelte-check` 4.7.8 declares `typescript: ^5.0.0 || ^6.0.0`, and
  `@sveltejs/kit` 3.4.0 declares the optional peer `typescript: ^6.0.0`. Unblock: a `svelte-check` and a
  `@sveltejs/kit` release whose peer ranges admit 7 #improvement #infra (2026-11-16) *(swept 2026-11-30)*
  `dependency-sweep` (PR #77, 2026-12-12) records the verdict: TypeScript stays at 6.0.3. 7.0.2 is the newest stable,
  `typescript-eslint` 8.75.0 caps below 6.1, and `svelte-check` and `@sveltejs/kit` admit 7 only from 7.1.0. Unblock:
  TypeScript 7.1.0 stable and a `typescript-eslint` release that admits it.
  Taken by spec docs/specs/2026-12-14-catalog.md, task dependency-sweep (2026-12-14): the task records each verdict,
  and what stays held waits here.
  Placement: on touch `web/package.json`.

- [ ] **#132** Recompile `tools/venv/requirements.txt` for its other newer pins (confuse 2.3.1, jellyfish 1.3.0, lap
  0.5.14, numpy 2.5.5, platformdirs 4.14.5, pyrate-limiter 4.5.1). jellyfish is a minor that beets uses for matching,
  so the bump re-runs `make derive` and checks the oracle goldens. The certifi pin is #175. #improvement #infra
  (2026-11-16) *(swept 2026-11-30)*
  `dependency-sweep` (PR #77, 2026-12-12) took the pins that move alone. Still held: jellyfish 1.3.0, lap 0.5.14, and
  numpy 2.5.5 each need `corpus/manifest.json` (lines 5 to 7) moved with them. beets 2.15.0 needs a corpus
  revalidation, filed as its own item.
  Taken by spec docs/specs/2026-12-14-catalog.md, task dependency-sweep (2026-12-14): the task records each verdict,
  and what stays held waits here.
  Placement: on touch `tools/venv/requirements.txt`.

- [ ] **#230** The picture fill retries every five seconds until the walk has a backoff. `#improvement` `#pipeline` *(2026-12-10)*
  Per-album retry backoff belongs to `walk-retry`, so `picture-store` ships without it, and a source that keeps failing is
  asked again every five seconds. Geoff accepted that on 2026-12-10. Found by `picture-store` (PR #53).
  Placement: trigger `walk-retry` lands.

- [ ] **#231** Run `component/choice-group/keys` in both cookie palettes. `#improvement` `#infra` *(2026-12-10)*
  The row runs once, in the first palette, and checks `CHOSEN_TINT.label`, so a night-only tint regression goes unseen.
  The fix is in PR #54's comments, not on master. Found by `control-system` (PR #54).
  Placement: on touch `web/scripts/rendered/run.ts`.

- [ ] **#218** `internal/engine/matcher`'s comments run at 0.63 comment lines per code line against `regexp/syntax`'s
  0.19. Most component docs restate the guard the next lines show (`track.go:33-107`, `album.go:62-264`), several
  rebut alternatives nobody wrote (`info.go:3-9`, `tunables.go:10-19`, `:185-205`, `strdist.go:18-19`), and
  `strdist.go:196-215` is one 20-line chain that reads better as two paragraphs. Keep each beets citation and drop
  the restatement. `Likelies`, `Consensus`, and the `MostCommonTags` literal are three parallel thirteen-row lists
  (`likelies.go:3-75`), so a row left out of the literal stays zero silently; a generic `Likely[T]` removes two of
  them. Left alone, the docs drift from the guards they restate. Found by `plan-ready`'s architecture read
  #improvement #arch (2026-12-07)
  Placement: on touch `internal/engine/matcher/`.
- [ ] **#217** `internal/engine/matcher` exports a conformance surface nothing says is one. The `Distance`
  construction API, `StringDist`, `TrackDistance`, `CompilePatternOption`, and `DefaultTunables`
  (`distance.go:60-335`, `strdist.go:22`, `track.go:21`, `tunables.go:217`) are reached only from
  `internal/harness/corpus/conform` and engine tests. Say so in `doc.go`, or have the replay drive only the production
  entry points. Delete `CorrectedCompat` (`tunables.go:201-205`), which returns `Compat`'s zero value to tests only.
  Make `Distance.Tracks` (`distance.go:38-42`) unexported behind an accessor, since only tests write it outside
  `addAlbumTracks`. Move `absInt` (`album.go:174`) beside its other caller in `distance.go`. Left alone, each new
  replay hardens the surface. Found by `plan-ready`'s architecture read #improvement #arch (2026-12-07)
  Placement: on touch `internal/engine/matcher/`.
- [ ] **#215** `internal/intake` writes one "equals or sits beneath" predicate twice: `contains` (`config.go:465`),
  lexically over host paths, and `within` (`catalog/collection.go:105`), by byte prefix over stored roots. Give them one name
  and place, or have `within` say why a byte prefix is correct for roots `gate.ValidPath` approved. Left alone, a fix
  to one misses the other. Found by `plan-ready`'s architecture read #improvement #arch (2026-12-07)
  Placement: on touch `internal/intake/`.
- [ ] **#214** `internal/intake/tus.go` and `tuswrap.go` split one type, `tusMount`, by the order it was built in.
  Merge them, or split them into the mount with its tusd callbacks and a `tusauth.go` holding `Verifier`,
  `ServeHTTP`, `authorize`, and the refusals, so each file name says what it owns. Left alone, a reader looks in the
  wrong file for the authorization. Found by `plan-ready`'s architecture read #improvement #arch (2026-12-07)
  Placement: on touch `internal/intake/`.
- [ ] **#213** `internal/intake/config.go` lists its sixteen settings twice, as named vars (`:47-266`) and again in
  `Register` (`:296-311`), and `Register`'s doc (`:285`) states the count. Declare the list once and range over it,
  and drop the count. `windowsFrom` (`:372`) and `limitsFrom` (`:394`) repeat a keep-the-first-failed-read closure. Left alone, a setting added to one list and not the other
  never registers. Found by `plan-ready`'s architecture read #improvement #arch (2026-12-07)
  Placement: on touch `internal/intake/`.
- [ ] **#212** `internal/intake` builds staging paths by hand: a member's name joined onto its submission's
  directory at `startup.go:102`, `cleanup.go:206`, and `worker.go:281`, the submission directory at `cleanup.go:72`
  and `:184`, and the `.info` suffix at `receipt.go:37`, `startup.go:169`, and `cleanup.go:163`. The layout helpers
  live in `worker.go:137-148` and `syncPath` in `receipt.go:90`. Move them into a `staging.go` with one helper per name
  (`submissionDir`, `extractDir`, `memberName`, `uploadName`, `infoName`) and call it everywhere. Left alone, a layout
  change misses a copy and cleanup deletes the wrong path. Found by `plan-ready`'s architecture read #improvement
  #arch (2026-12-07)
  Placement: on touch `internal/intake/`.
- [ ] **#211** `internal/intake` keeps test-only seams in production types: `submissions.freeBytes` and `.sync`
  (`submission.go:96-110`), which the one constructor always fills with `fsys.FreeBytes` and `syncPath`, and the
  exported `Config.Now` (`intake.go:35`), which the wiring always sets to `time.Now`. Use package-level vars a test
  swaps and an unexported `now`, or state in one line why the tests need per-instance seams. Left alone, the binary's
  wiring carries a test concern. Found by `plan-ready`'s architecture read #improvement #arch (2026-12-07)
  Placement: on touch `internal/intake/`.
- [ ] **#208** Geoff, 2026-12-07: "Retire the pavilion Navidrome once dubplate launches." The ruling names only the
  Navidrome service on pavilion. The service lives in the workstation dotfiles, so Geoff's session files its
  retirement there at launch, and no dubplate task edits it. Source: Geoff's ruling, filed by the plan-ready research
  (`docs/research/2026-12-07-plan-ready.md`) #infra #initiative:dubplate-server (2026-12-07)
  Placement: trigger 0.8.0 launch.

- [ ] **#201** Record 0060 says only `internal/backup` runs an outside program today. That holds for the server, but
  the harness and `tools/close-evidence` also run one, and the record's Decision exempts both. Reword the sentence, as
  a new record that supersedes 0060 (record 0023). Found by `new-records` (PR #41) #improvement #infra (2026-11-30)
  *(swept 2026-11-30)*
  Placement: trigger the #198 retirement spec.
- [ ] **#200** Record 0051 says the store is in `/var/lib/dubplate/store/`. In code the root is
  `<DUBPLATE_STATE_DIR>/store` and the state directory has no default, so the path holds only where the state
  directory is `/var/lib/dubplate`, as on orpheus. State the rule in terms of the state directory, as a new record that
  supersedes 0051 (record 0023). Found by `new-records` (PR #41) #improvement #store (2026-11-30) *(swept 2026-12-07)*
  Placement: trigger next records pass.
- [ ] **#197** `internal/auth/doc.go:12` says "The import test in internal/settings holds that line", but the test is
  `TestConfigurationStaysInConfigFiles` in `internal/archtest/confighomes_test.go:47` since `harness-shape` (PR #35).
  Left alone, a reader looking for the rule's check opens the wrong package. Found by the records plan
  (`docs/specs/2026-11-29-records-plan.md`) #arch (2026-11-30) *(swept 2026-11-30)*
  Placement: on touch `internal/auth/doc.go`.
- [ ] **#196** `TestRestore` checks the closing line against the code's own constant:
  `cmd/dubplate-server/restore_test.go:318` and `:356` build the expected text with `restoreRotation`, the const
  `restore.go:24` prints, so a reworded or emptied instruction still passes. Compare against the literal text. Found
  by PR #25's `cmd` read #test (2026-11-29) *(swept 2026-11-30)*
  Placement: on touch `cmd/dubplate-server/restore_test.go`.
- [ ] **#177** The option structs the health-check move added take a zero value unguarded: a nil
  `InstallOptions.Client` reaches `Fetch` and panics (`internal/unidecode/fetch.go:32`). It has one production caller
  that fills every field; a constructor or default could refuse it. Found by `structure-doctor`'s readers (PR #25)
  #improvement #arch *(swept 2026-11-30)*
  Placement: on touch `internal/unidecode/install.go`.
- [ ] **#186** Pin the order of `doctor`'s fixed probe rows (members through music volume) with a test.
  `cmd/dubplate-server/doctor_test.go` pins the registry rows line by line, but nothing fails if a change reorders the
  fixed rows, which `runDoctor` now adds after the registry rows (`cmd/dubplate-server/doctor.go:61-72`). Found by the
  security review of PR #27, which checked the order by reading. #improvement #ops (2026-11-23) *(swept 2026-11-30)*
  Placement: on touch `cmd/dubplate-server/doctor.go`.
- [ ] **#149** Lock and bounds tidy-ups from `cleanup-store`'s reads (PR #14), none blocking: document on
  `ServeOptions.MigrationWait` that zero waits on the context alone (`waitLock` with a zero bound is unbounded;
  `OpenWrite` now reports a context deadline over the busy error); and make `doctor.rowStatuses` report a leaf that is
  not a `KeyError` instead of skipping it. The `checkBounds` half merges into the architecture read's finding at
  `internal/config/thresholds.go:102`. #improvement #config *(swept 2026-11-30)*
  Placement: on touch `cmd/dubplate-server/doctor.go`.
- [ ] **#150** No rendered row covers the server-settings page's refused, signed-out, or unreachable states: the
  members rows cover the shared `loadList` and `AdminPage` branches, and a non-admin settings row would pin the page's
  own `status` line. Found by `cleanup-web`'s T4 review (PR #15) #test #web (2026-11-16) *(swept 2026-11-30)*
  Placement: on touch `web/scripts/rendered/run.ts`.
- [ ] **#151** No rendered row asserts focus on `#member-outcome-text` after a refusal that names no field (members
  page, `web/src/routes/members/+page.svelte:81`), and no row aborts the interstitial's `consume-link` request, so its
  network-failure alert (now `alert-warning`) is unexercised. Found by `cleanup-web`'s planning and T1 review (PR #15)
  #test #web (2026-11-16) *(swept 2026-11-30)*
  Placement: on touch `web/scripts/rendered/run.ts`.
- [ ] **#153** `TestRoutes_EveryPageHasAUniqueTitle` matches `<AdminPage title={...}>` only when `title` is the first
  prop and nothing asserts `AdminPage.svelte` itself renders a `<title>`; add that assertion. Found by `cleanup-web`'s
  T4 review (PR #15) #test #web (2026-11-16) *(swept 2026-11-30)*
  Placement: on touch `cmd/dubplate-server/web_test.go`.
- [ ] **#155** Four parts of the admin page state remain from `cleanup-web`'s close reads (PR #15); `08816fad` fixed
  the rest. A refusal (`forbidden` or `unauthenticated`) on the post-write refresh leaves the roster or settings on
  screen in `ok` (the comment says so on purpose, so it needs a ruling); `load()` has no in-flight guard
  (`web/src/lib/admin/admin-list.svelte.ts:76`), so the unreachable retry can overlap itself; the row Demote and
  Remove buttons carry no `aria-disabled` while a write is in flight; and field `aria-describedby` points at the whole
  alert rather than its text. #improvement #web #a11y #auth *(swept 2026-11-30)*
  Placement: on touch `web/src/lib/admin/admin-list.svelte.ts`.
- [ ] **#141** Three restore-intent notes from `cleanup-store`'s T3 review: `into_nonempty` now validates without
  `library_root` (harmless today), no fixture refuses an old nested `source` record, and `swappedLeaf` copies only the
  library half. Add the fixture and decide the other two. Found by `cleanup-store` (PR #14) #test #store
  *(swept 2026-11-30)*
  Placement: on touch `internal/store/intent.go`.
- [ ] **#142** `internal/store` lock tests and constants still carry the old shape: the `TestAcquireShared_*`,
  `TestAcquireExclusive_*`, and `TestAcquireSharedNonblocking_*` names refer to removed functions, and
  `holdersLogInterval` and `holdersLogMsg` sit in `open.go` though only `lock.go` uses them. Rename and move. Found by
  `cleanup-store`'s T4 (PR #14) #improvement #store *(swept 2026-11-30)*
  Placement: on touch `internal/store/lock.go`.
- [ ] **#145** No test pins that `settings.parse` heals a stored non-finite float row
  (`internal/settings/evaluate.go:330` keeps `strconv.ParseFloat` on purpose): swapping it for `ThresholdKind.Parse`
  would refuse the row and nothing fails. Add a test that re-seeds a stored "Inf" row. Found by `cleanup-store`'s T7
  review (PR #14) #test #settings *(swept 2026-11-30)*
  Placement: on touch `internal/settings/evaluate.go`.
- [ ] **#146** Two `StateRestoreInProgress` "unreadable" refusals still format their cause with `%v`
  (`internal/store/intent.go:174`, `restore.go:189`); `cleanup-store` covered `StateRefused` only. Move them to `%w`
  after reading the same three handlers. Found by `cleanup-store`'s T10 (PR #14) #improvement #store
  *(swept 2026-11-30)*
  Placement: on touch `internal/store/intent.go`.
- [ ] **#137** The rendered fixture leaks credentials to local processes and test output (all pre-existing, loopback
  and run-length only). `cmd/dubplate-server/rendered_test.go:352-375` logs every request's query and headers, so
  `?t=<link token>` and the admin `Cookie` sit in a log that `logSrv` (`:881`) serves unauthenticated on 127.0.0.1;
  the mint and roster-reset servers (`:661-691`, `:915-918`) are unauthenticated too; a Playwright navigation error
  quotes the `?t=` URL into `t.Errorf` and the `go test` JSON events file (`:942`, `Makefile:150`); and
  `internal/auth/token.go:143-183` verifies a link by MAC and expiry only, so a server configured with the fixture
  secret literal (`check_test.go:174`) accepts fixture links. Redact `Cookie` and `t` from logged records, and have
  `check` or `serve` refuse the fixture secret. Found by `cleanup-gate`'s security read (PR #13) #improvement #infra
  (2026-11-16) *(swept 2026-11-30)*
  Swept 2026-12-16: the `?t=` log clause ends once `link-fragment` of `docs/specs/2026-12-15-launch-groundwork.md`
  merges, since no request carries the token; the `Cookie` log, the unauthenticated servers, and the fixture-secret
  check stay.
  Placement: on touch `cmd/dubplate-server/rendered_test.go`.
- [ ] **#14** Align `web/package.json`'s `engines` (`>=22.17`) with the Makefile's web target, which refuses a Node
  major below 24; the runbook follows the Makefile. From 5d-ii Task 9A, 2026-10-05 #infra *(swept 2026-11-30)*
  Placement: on touch `web/package.json`.
- [ ] **#15** `serve`'s direct-mode warning (`warnForwardedFromLocalPeer`, `internal/serve/shell.go:121`) fires on
  `doctor`'s own boundary probe, whose request (`internal/serve/probe.go:32-52`) carries every group 2 header, so a
  healthy doctor makes serve log a false alarm. Have the warning skip requests carrying `probeSentinel`, or skip the
  probe route. #bug *(swept 2026-11-30)*
  Placement: on touch `internal/serve/shell.go`.
- [ ] **#18** The rendered gate reaches the add-member username field only through `duplicate_username`
  (`web/scripts/rendered/run.ts`); the client-side pattern refusal is never exercised. Add a row. Found by the
  navidrome-removal close, 2026-10-06 #web *(swept 2026-11-30)*
  Placement: on touch `web/scripts/rendered/run.ts`.
- [ ] **#20** No rendered row asserts the autofill-ignore attributes (`autocomplete=off`, `data-1p-ignore`,
  `data-lpignore`) on the add-member Address and Username fields. Add one assertion. Found by the navidrome-removal
  close, 2026-10-06 #web *(swept 2026-11-30)*
  Placement: on touch `web/scripts/rendered/run.ts`.
- [ ] **#28** xmllint 21504 reports a validity error one line too high once the projected document passes line 65535
  (checked with 65536- and 65540-element stdin documents), so `internal/harness/subsonic/xmlrule/check.go`'s
  line-to-ordinal lookup can name the wrong element on a very large body. Guard the size or correct the offset before
  a large recorded session enters the corpus. Found by slice 2b Task 3's review, 2026-10-07 #harness
  *(swept 2026-11-30)*
  Placement: trigger a corpus body over 65535 lines.

- [ ] **#62** For the project site: settle the `init` and `upgrade` naming against `dubplate-server` (the site spec's
  upgrade naming question), and build the configuration-reference generator as a consumer of forward hook 18's key
  declarations. Carried from the alignment pass, 2026-10-11 #docs (see #100) #initiative:dubplate-server
  *(swept 2026-11-30)*
  Placement: trigger project-site (#100) Phase A.
- [ ] **#63** UNI-L2's failure-alert hook for the unidecode table install. Carried from the alignment pass, 2026-10-11
  #infra (see #98) #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger packaging (#98) opens.
- [ ] **#64** The photo checks: the `tools/photos/check.test.mjs` failures (2 of 121, both assume an empty `photos/`,
  so no gate runs it) and the photo integrity leg's read of `photos/` from disk, not `git ls-files`, stay open.
  Carried from the alignment pass, 2026-10-11 #photos (see #99) #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: on touch `tools/photos/check.mjs`.
- [ ] **#65** Photo licensing follow-ups: a source-URL recheck of the pool, and a blob-retention call for withdrawn
  images. Carried from the alignment pass, 2026-10-11 #photos (see #99) #initiative:dubplate-server
  *(swept 2026-11-30)*
  Placement: trigger next photo round (#99).
- [ ] **#76** After a restore, an epoch lost with the auth leaf revives a removed member. The runbook's "After a
  restore" step covers it by process until a code fix. From PR #4, 2026-10-12 #auth *(swept 2026-11-30)*
  Placement: on touch `internal/backup/restore.go`.
- [ ] **#79** On a long settings page a successful save shows its alert far from the field; a per-row outcome is a
  redesign. From PR #4, 2026-10-12 #web *(swept 2026-11-30)*
  Placement: on touch `web/src/routes/server-settings/+page.svelte`.
- [ ] **#80** The settings page's per-row Save buttons are outline until the row's field is dirty, and solid red only
  on a row with an unsaved change (Geoff, 2026-10-11; the visual identity spec reserves solid red for the primary
  action). From PR #4, 2026-10-12 #web *(swept 2026-11-30)*
  Reworded 2026-12-20: the Save button is at `web/src/routes/server-settings/+page.svelte:250`.
  Placement: on touch `web/src/routes/server-settings/+page.svelte`.
- [ ] **#82** Three accessibility suggestions the `admin-api-1` close did not take, after later fixes: a short heading
  naming the confirm modal (`web/src/lib/components/ConfirmDialog.svelte:41`), empty-list lines, and human labels
  beside the environment names. From PR #4, 2026-10-12 #web *(swept 2026-11-30)*
  Placement: on touch `web/src/routes/server-settings/+page.svelte`.
- [ ] **#124** Move library code out of `cmd/dubplate-server`, residue after the health-check move: one cobra wiring
  shape for the commands. The `store.BusyTimeout(environ)` rereads merge into the architecture read's finding at
  `cmd/dubplate-server/backup.go:63`. Takes #66's doctor items. Findings O11 and O13,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(swept 2026-11-30)*
  Placement: on touch `cmd/dubplate-server/doctor.go`.
- [ ] **#125** `cmd` and ops test bloat, the test cuts left after `cleanup-ops`: `TestRegisterAuthConfig_Settings`
  (`cmd/dubplate-server/auth_test.go`), `TestRegisterStoreConfig` (`internal/store/config_test.go`),
  `TestRegisterServeConfig_ClaimsThreeKeysAndRetiresReservedClass` (`serve_test.go`),
  `TestIntakeGroupQuotaDocSaysZeroMeansNoCap` and `TestIntakeFormatAllowlistThreshold` (`intake_test.go`), the
  finished-migration tests `TestRegisterAuthConfig_RetiresAuthAndIdentityReservedClass` (`auth_test.go`) and
  `TestRegisterIntakeConfig_RetiresTheIntakeClass` (`intake_test.go`), and `TestRenderTemplate`
  (`templatekeys_test.go`). `TestCodes` (`internal/ops/errors_test.go:21`) stays: since `aafc1d75` it is the only pin
  on the wire codes. Findings O15 and O16, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #test
  *(swept 2026-11-30)*
  Placement: on touch `cmd/dubplate-server/`.
- [ ] **#156** The wide process-citation pattern skips `cmd/dubplate-server`, `internal/serve`, `internal/auth`, and
  `internal/intake` (`scripts/check.sh:825`), but their non-test comments hold no match now, so the skip can go. The
  remaining tags sit in test files (`internal/auth/{dir,epoch,nonce}_test.go`,
  `internal/serve/{server,strip,prefix}_test.go`, `cmd/dubplate-server/web_test.go`), which the leg does not scan
  (#168). #arch #test *(swept 2026-11-30)*
  Placement: on touch `scripts/check.sh`.
- [ ] **#163** Two weak tests no acceptance item named remain: `internal/harness/corpus/conform/defaults_test.go:122`
  and `internal/engine/tagio/conform_test.go`. Tighten or delete. Found by `engine` (PR #17), 2026-11-17 #test
  *(swept 2026-11-30)*
  Placement: on touch `internal/engine/tagio/conform_test.go`.
- [ ] **#164** The claim "as beets anchors it" at `internal/harness/corpus/conform/replay_test.go:378` cites nothing.
  Cite a source for it or drop the phrase. The two `ungradedReason` citation strings are gone. Found by `engine` (PR
  #17), 2026-11-17 #harness *(swept 2026-11-30)*
  Placement: on touch `internal/harness/corpus/conform/replay_test.go`.
- [ ] **#166** The `tagio` second read, three parts remain (the test-constant part is fixed): `Write` reopens the file
  by name to copy the audio, so one handle should span the parse and the copy; `encodePicture` writes a negative
  `Type` unchecked; and `internal/engine/tagio/write.go:184` reports an oversized caller picture as
  `ErrMalformedContainer` inside the write callback after `Write`'s doc (`write.go:53`) promised refusals come first.
  Found by `engine` (PR #17), 2026-11-17 #arch *(swept 2026-11-30)*
  Placement: on touch `internal/engine/tagio/write.go`.
- [ ] **#168** Decide whether the process-citation leg should scan tests (`scripts/check.sh:826`). About 112 lines in
  test files match today, so the sites listed earlier are stale and the decision wants a fresh count. Found by
  `engine` (PR #17), 2026-11-17 #test #gate *(swept 2026-11-30)*
  Placement: on touch `scripts/check.sh`.
- [ ] **#171** `member.EarliestAdmin` (`internal/member/roster.go:199`) refuses an admin id that is not 16 bytes,
  where the base inserted whatever bytes it read. `users.id` has no length CHECK, so only a bad writer reaches it, and
  no test covers it. Kept, since the `id.ID` scan needs 16 bytes. Add a wrong-length test, or a CHECK in a later
  migration. Found by `structure-base` (PR #18), 2026-11-20 #improvement #auth *(swept 2026-11-30)*
  Placement: on touch `internal/store/migrations/`.
- [ ] **#176** A bare `go test` outside the gate passes the workstation's `DUBPLATE_*` exports (16 names on
  2026-11-22, among them `DUBPLATE_MAGIC_LINK_SECRET` and `DUBPLATE_SMTP_PASSWORD`) to tests that hand `os.Environ()`
  to child verbs: 14 sites today, now including `internal/store`, among them `cmd/dubplate-server/backup_test.go:81`,
  `internal/backup/job_test.go:907`, and `internal/ops/local/process_test.go:135`. `scripts/check.sh` unsets every
  such name since 2026-11-23, so the gate no longer passes them. Have each of those tests build its child's
  environment from the names it sets. Found by the 2026-11-22 sweep #test #security (2026-11-22) *(swept 2026-11-30)*
  Placement: on touch `internal/backup/job_test.go`.
- [ ] **#93** The built-in streamer (`streamer`): the `playback` and `queue` milestones carry the slice work, and only
  the play-queue UI requirement is unique to this item. The web player needs a strong play-queue interface
  (Geoff, 2026-09-24): now playing, up next, reorder, and add from album, track, or filter results, designed from a
  prior-art study in the visual identity spec's language, and building on 0.8's saved per-member play queue. The spec
  is `docs/specs/2026-09-07-streamer-2-0-design.md:1092`. #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger 0.8.0 launch.
- [ ] **#94** dubplate-server 0.9: the paired local client (`local-client-0-9`). The 0.9 feature (Geoff, 2026-09-25
  ruling on version numbering): a local client paired with dubplate-server. It ships the home install, in two modes
  (Geoff, 2026-10-10). Standalone: dubplate runs at home on the LAN with no VPS, which Geoff expects many home
  audiophiles to need alone. Home copy: described below. It runs on any likely home audiophile setup: native Linux on
  arm64 and amd64, a multi-arch container image (Synology, Unraid, TrueNAS, QNAP), macOS, and Windows. macOS and
  Windows verification is reasoned and disclosed, since the workstation cannot run them. 0.8 is built ready for it
  through the streamer spec's forward hooks 23 (no platform assumption in the core) and 24 (an install that needs no
  public host); 0.8 builds neither mode. The home copy server (Geoff, 2026-10-10): A dubplate install on a machine on
  a member's home network keeps a one-way synced copy of the whole library and serves it to that member's music apps
  over the same OpenSubsonic API. At home the apps stream lossless from the house; away from it they use the server.
  It must run on a current Raspberry Pi (Geoff, 2026-10-10): arm64, the library on an attached USB or NVMe drive, and
  a memory and CPU budget that 0.9's plan measures on the then-current model. It builds on 0.8's arm64 builds
  (Promoted in `IDEAS.md`), and it never transcodes, since it serves the stored FLAC untouched. This supersedes the
  organizer spec's out-of-scope line for "the server-to-local mirror" (`2026-09-01-dubplate-organizer-design.md:704`),
  which stays as written. It sits inside the group-scale principles: the copy serves the member's own devices, which
  those principles name as intended use, and it is not a link between two catalogs. The `pipeline` plan weighs whether
  a sync source (a change feed over the catalog, keyed on hook 1's audio keys) is a 0.8 forward hook, and routes it to
  the streamer spec's list if so. Everything else, including the pairing credential, the sync transport, and how an
  app picks the home copy or the server, is settled when 0.9 is planned. The Pi 5 stereo client research (2026-10-10)
  is the live input for that plan; its current decision is `docs/research/2026-10-10-pi5-client/proven-build.md`.
  #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger 0.8.0 launch.
- [ ] **#95** dubplate-server 1.0: the format ladder (`formats-1-0`). (Re-keyed from "1.1"/`formats-1-1`, Geoff,
  2026-09-25: the format ladder is 1.0's feature; 0.8 and 0.9 stay FLAC-only.) Ruled by Geoff, 2026-09-08 (the
  `tag-io` spec, owner ruling 5, closing fork B): 0.8 and 0.9 ship FLAC-only, and the other formats target the 1.0
  release, sequenced after the 0.8.0 launch, which the `streamer` rung carries. The ladder, each step its own pass in
  the shape of `tag-io` (a per-container writer behind the seam, a golden container, a corpus stratum derived through
  beets, and a conformance run against the ledger): MP3 (ID3v2.4, the recorded version) with Ogg Vorbis and Opus
  riding the same pass; then M4A (AAC and ALAC, one container and one iTunes-atom tag model); then WAV and AIFF by
  transcode to FLAC at intake, which waits on the ffmpeg seam and may therefore reorder against 0.8. Everything else
  stays a reject whose message names the supported set and suggests a lossless conversion to FLAC where one exists.
  The `intake` reject copy is written to that message shape now, whichever step has landed. Open input: whether anyone
  in the group has ever wanted to upload a non-FLAC file, which decides whether the MP3 pass moves ahead of the
  cutover. #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger 0.8.0 launch.
- [ ] **#96** Give back: permissive Go modules (`give-back`). Geoff, 2026-09-25: where dubplate fills a gap in the Go
  ecosystem, its reusable layer is authored so it can ship as its own permissively licensed module. Each candidate
  keeps a gate-enforced import boundary now (`go list -deps` shows no `github.com/glw907/dubplate/` path) and
  publishes only after a release has proven it. The evidence is in `docs/research/2026-09-25-give-back-survey.md` and
  `2026-09-25-streamer-prior-art-survey.md`. - **OpenSubsonic protocol layer** (decided): hand-written wire types,
  validated against the Apache-2.0 OpenAPI file (reading, 2026-09-25, reversible: the prior-art survey found
  `oapi-codegen` output unfit for production types and `ogen` failing on the full spec, and the streamer spec already
  hand-rolls the dual encoding), a request-parsing handler over a backend interface, a client, and a conformance
  checker. Built with 0.8 and published after 0.8 ships. Clean-room record: behavior cites the OpenSubsonic spec or
  observation, never GPL source. - **Matcher** (a beets autotag scoring port, MIT with beets' and `lap`'s notices),
  together with the beets translation half of `internal/engine/musicbrainz` and its conformance suite. Blocker: the
  embedded transliteration table derives from Python Unidecode (GPL-2.0-or-later), so the module ships a `func(rune)
  (string, bool)` seam and the generator, never the table. - **FLAC tag I/O** (`tagio`, MIT): a crash-safe Vorbis
  comment and PICTURE writer on mediafile's field table, which no permissive Go library offers. Boundary work: cut
  `internal/atomicfile`, vendor its test fixtures, rewrite process citations. - **Conformance corpus** (its own repo):
  strip MusicBrainz's `tags` and `genres` arrays (CC BY-NC-SA) first, and rewrite the README for strangers. -
  Declined: a standalone MusicBrainz client (`musicbrainzws2` covers it), `atomicfile`, the store's migrations, and
  the replay stub. - **dubplate stays MIT (Geoff, 2026-09-25; path 1):** the binary stops embedding the
  Unidecode-derived table. It carries a pinned checksum of the Unidecode 1.4.0 package instead; at setup it downloads
  that package, verifies it, and builds the table into the state directory with the generator's extraction logic
  ported to Go, with an offline path from a local file and a `doctor` row. The table stays byte-identical, so
  conformance is unchanged. The matcher reads it through the same `func(rune) (string, bool)` seam the published
  library needs. A small pass, due before the first release strangers can install (with `packaging`), plus a lawyer's
  confirmation of the distribution reading before that release. **Landed 2026-10-03** (HISTORY, the transliteration
  entry). Routed here for the module's publication: - The lawyer reads the four Unidecode-derived items the repo still
  carries, not an absolute claim: `internal/engine/matcher/testdata/case-mapping-sweep.tsv` (56 rows computed through
  Unidecode 1.4.0), the pinned lookup rows in `internal/engine/matcher/unidecode`'s tests,
  `tools/unidecode-table/generate.py` (imports the GPL library), and `Lookup`'s port of `_get_repl_str`'s rules. - Git
  history: the `.tbl` stays in every commit before the pass's Task 2. Whether history is rewritten before the repo
  goes public is the same lawyer's question (the fresh scrubbed repo planned at 0.8 may answer it). - The
  transliterator holder is process-wide, installed once by the main package. A published matcher library should weigh
  passing the seam explicitly instead. #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger 0.8.0 launch.
- [ ] **#98** Packaging (`packaging`). Make the estate easy for a stranger to set up from its ingredients (beets or
  its harvested successor, the binaries, their Cloudflare account, any VPS). Opens with a brainstorm; context staged
  in agent memory (distribution model: binary-as-installer vs clone floor; cloud-init generation; existing-box
  bootstrap; pre-setup-VPS option map). It packages the shape that ships: `cmd/` now holds only the server and the
  harness (`9d0dc5f9`), so the organizer ordering and the two-binary shape no longer apply. Five setup pieces moved
  into 0.8 (2026-09-24; re-keyed from "2.0", Geoff, 2026-09-25): the TLS listener (moved after 0.8 with its
  `CAP_NET_BIND_SERVICE` and certificate leaf, Geoff 2026-12-08; packaging builds it), the Navidrome import (moved after
  0.8, Geoff 2026-11-20), arm64 builds, `dubplate init`, and `dubplate upgrade`; packaging builds on them rather than
  owning them. The `oss-pair` write-up below doubles as its demand test. Carried option (Geoff, 2026-09-03): evaluate
  a Wails desktop app as a third head on the shared engine: the existing Svelte UI in each OS's own webview (native
  shell, single small binary per platform; macOS notarized DMG, Windows signed installer, Linux Flatpak pinning
  WebKitGTK), runnable embedded (engine in-process, no server) or as a client of a hosted estate over the versioned
  API. The Wails head waits beyond the server's launch. Configuration brief for the TUI (connection profiles, the
  machine settings and credential files, the attach overlap report and its four verbs) and for every settings surface:
  `docs/specs/2026-09-11-configuration-homes-design.md` (revision 3, 2026-09-12). #initiative:dubplate-server
  *(swept 2026-11-30)*
  Placement: trigger 0.8.0 launch.
- [ ] **#99** Photo curation for the web surface (`photo-curation`). Curate about 300 openly licensed photographs of
  music scenes, show flyers, and zine covers for the login rotation, the credits gallery, the empty library, and the
  error pages. The design is `docs/specs/2026-09-25-photo-curation-design.md` (revision 2.2, approved 2026-09-25),
  which supersedes the visual identity spec's curation rules where they differ; the active plan is
  `docs/plans/2026-09-25-photo-curation-round-one.md`. Inputs: `docs/research/2026-09-24-identity-photos/`. Owner
  touchpoints: the sorting sittings and sending the outreach letters. Separate from the ladder; `intake` consumes it.
  Round one closed on 2026-09-26 with 116 photos committed to `photos/`, and Geoff ruled the pool enough for 0.8.0, so
  later rounds are continuing work that never blocks a release. Each later round starts from the targets in
  `docs/research/photo-curation-rounds/round-1.md` (Round close) and the artist list beside it, ranks period photos
  first, and budgets the sorting page as its own task. The outreach letters (drafted under the identity-photos
  research) wait until dubplate has a public product to point to (Geoff, 2026-09-26); most of the outreach list's
  gaps, such as early Devo, go-go, and the 1980s dancehall archives, are reachable only that way.
  #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger project-site Phase B.
- [ ] **#100** The project site (`project-site`). dubplate's public project home for strangers: a standard cairn site
  in its own repo (`~/Projects/dubplate-site`) that vendors the theme tokens, the guides, and the generated references
  from a pinned dubplate release, checked against a lock file. Spec: `docs/specs/2026-09-25-project-site-design.md`
  (revision 2.5, approved 2026-09-25). **Trigger:** cairn's docs reset has closed and `create-cairn-site` is published
  on npm; the build doubles as a stranger's trial of cairn's docs. Phase A builds to a `noindex` preview and moves the
  principles spec's is/isn't lines and legal note into `docs/guide/` (its erratum then lands). Two generators are owed
  to dubplate: the reject-page generator when `intake` merges, and the configuration-reference generator when
  `admin-api` merges. Phase B publishes with 0.8, beside public signed binaries and a fresh public source repository
  from a scrubbed 0.8 snapshot. Open: the domain, `dubplate.dev` or `dubplate.studio`, due before Phase B.
  #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger cairn docs reset and `create-cairn-site` published.
- [ ] **#101** Open-source the pair (`oss-pair`). The standalone uploader is gone, so only the intake write-up remains
  in this repo: the validated-intake pattern write-up (what each layer catches that the others cannot; 907.life is a
  natural home), drawn from `internal/intake/intake.go`. It costs no maintainership and doubles as the packaging
  demand test. Publishing code waits on months of group use and a clear-eyed maintainership decision.
  #initiative:dubplate-server *(swept 2026-11-30)*
  Placement: trigger 0.8.0 launch.

## Unplaced

Swept first. Each sweep places these items or drops them.

- [ ] **#474** Keep a long track title from leaving its album stuck `#bug` `#pipeline` *(2026-12-26)*
  A title over about 233 bytes fails in `internal/atomicfile/atomicfile.go:31`, and the album stays stuck. Found by the reviews of PR #184.
  Placement: unplaced.

- [ ] **#473** Load file names in batches in the cover fill and startup check `#improvement` `#pipeline` *(2026-12-26)*
  `internal/pictures/fill.go:117` loads every due album's file names at once, and `internal/intake/startup.go` loads every open upload's, so memory grows with crafted names. Found by the reviews of PR #184.
  Placement: unplaced.

- [ ] **#471** Make the browser tests in the local full gate faster `#improvement` `#infra` *(2026-12-25)*
  In one full `scripts/check.sh` run sampled on 2026-12-25, the browser tests took 780 of 999 seconds. That time holds
  the workstation's heavy gate slot, so every other repo's gate waits on it. #443 splits the same leg for CI's limits,
  so take the two together. Found while designing the shared-workstation spec in `glw907/workstation`.
  Placement: unplaced.

- [ ] **#447** Refuse a playlist editors save made from a stale list `#bug` `#infra` *(2026-12-23)*
  `set_playlist_editors` takes no version, so an owner saving an old list restores an editor who just left. Found by PRs #170 and #180.
  Placement: unplaced.

- [ ] **#448** Cap playlists per member and songs per playlist `#improvement` `#infra` *(2026-12-23)*
  Neither has a limit, so one member can grow the store without bound. Found by PR #170.
  Placement: unplaced.

- [ ] **#449** Keep playlist names visible and tell duplicate names apart `#bug` `#infra` *(2026-12-23)*
  A playlist name may hold only zero-width characters (`internal/playlist/playlist.go:226`), and two members or playlists with one display name look alike on the Playlists page. Found by PR #180.
  Placement: unplaced.

- [ ] **#450** Index `albums.cover_hash` `#improvement` `#infra` *(2026-12-23)*
  The column has no index, so each picture request scans the albums. Found by PR #170.
  Placement: unplaced.

- [ ] **#451** Send `Cache-Control` on the signed-out 404 in `membersOnly` `#bug` `#infra` *(2026-12-23)*
  `membersOnly` (`routes.go`) sends none, so a cache may keep the refusal. Found by PR #170.
  Placement: unplaced.

- [ ] **#452** Keep Try again from acting as whoever signed in since `#bug` `#infra` *(2026-12-23)*
  After a session ends, a page's Try again runs as the member who has signed in since. The server still checks what they may do. Found by PRs #178, #180, and #181.
  Placement: unplaced.

- [ ] **#453** Serve a small cover rendition to lists `#improvement` `#pipeline` *(2026-12-23)*
  A 56-pixel square loads the full-size cover, up to 1,500 pixels. Found by PRs #178 and #180.
  Placement: unplaced.

- [ ] **#454** Drop stored tags when an upload ends without being admitted `#bug` `#upload` *(2026-12-23)*
  A cancelled or expired album keeps its files' tags in the store, up to 64 KB a file (`internal/intake/verdict.go`, `writeTags`). Found by PR #175.
  Placement: unplaced.

- [ ] **#455** Check `APPLICATION` blocks and trailing bytes for a member's picture `#bug` `#pipeline` *(2026-12-23)*
  #370 named both as worth the same check, and PR #179 dropped only the Vorbis comment keys, so a picture in either would survive admission.
  Placement: unplaced.

- [ ] **#456** Match album search words under three letters `#bug` `#infra` *(2026-12-23)*
  The search ignores them (`internal/catalog/search.go:36`), so "album 07" finds every "Album". Found by PR #181.
  Placement: unplaced.

- [ ] **#457** Reconcile the albums page wording with the design `#improvement` `#infra` *(2026-12-23)*
  `copy.js`'s `al_meta` lacks the "Added by you" line that an admin's own albums show and the approved capture draws. `COMPOSITION.md` says the admin's note hint tells them the member sees the change, and `copy.js` does not. Found by PR #181.
  Placement: unplaced.

- [ ] **#458** Wrap long upload names `#bug` `#upload` *(2026-12-23)*
  A long unbroken name does not wrap on the upload row. Found by PR #166.
  Placement: unplaced.

- [ ] **#459** Match the menu hover tint and fade to the identity spec `#bug` `#infra` *(2026-12-23)*
  daisyUI's menu hover tint and fade-in differ from the spec. Found by PR #166.
  Placement: unplaced.

- [ ] **#460** Tell `upload-rejected-at-admission` apart in the rendered captures `#bug` `#upload` *(2026-12-23)*
  It captures the same pixels as another state, so the row pins nothing of its own. Found by PR #166.
  Placement: unplaced.

- [ ] **#461** Fold member-state's repeated Go code `#improvement` `#infra` *(2026-12-23)*
  `catalog.Search` and `albumHits` build one album search twice; `notes.Read` and `notes.ForAlbums` each spell out record 0091's rule; five packages repeat the busy-store refusal; and `catalog.Viewer` could be a user id. Found by PRs #170 and #172.
  Placement: unplaced.

- [ ] **#462** Fold member-state's repeated web code `#improvement` `#infra` *(2026-12-23)*
  `noticeOf`, the row disclosure, and the failure notice are each copied between pages; the upload rows copy the panel `ListRow` draws; `me.svelte.ts` could share the member's name; `routes/members/+page.svelte:200` and `routes/login/+page.svelte:113` spell out the `link-target` classes; `single-home.ts`'s `forbidden` ceiling can drop from 2 to 0; and `icons.ts` should take the header's two icons. Found by PRs #174, #176, #178, #180, and #181.
  Placement: unplaced.

- [ ] **#463** Name the right page in the streaming notice `#bug` `#infra` *(2026-12-23)*
  `noticeText` (`internal/volume/notice.go:132`) tells an admin to remove another member's app passwords "on the App passwords page". That page lists the admin's passwords. The page that removes a member's is "Members’ app passwords" (`MEMBERS_APP_PASSWORDS_TITLE`, `web/src/lib/copy/playback.ts:70`). Found by the library brainstorm.
  Placement: unplaced.

- [ ] **#464** Let an admin make a current member an admin `#feature` `#web` *(2026-12-23)*
  The members page can add, remove, and demote a member (`web/src/routes/members/+page.svelte`), and nothing in the web app promotes one. Record 0070 says the admin works from the web app. Found by the library brainstorm.
  Placement: unplaced.

- [ ] **#465** Give hover and press one rule across the web app `#bug` `#web` *(2026-12-24)*
  The header's hover underline (`web/src/lib/styles/components.css:659`) is not under `(hover: hover)`, so it can stick after a tap. `:where(.btn:active)` (`:356`) shifts every button 2px, flat ones included, though only raised buttons have a shadow to press into. The library mockup's `states.css` holds the rules to copy. Found by the library brainstorm.
  Placement: unplaced.

- [ ] **#470** Wait for the covers in the Playlists rendered check `#bug` `#web` *(2026-12-24)*
  `playlists/playlists-390` counts loaded covers without waiting for them (`web/scripts/rendered/playlists.ts:224`). A full gate failed on it on 2026-12-24 with 2, 0, 1, 1, and 2 covers loaded where it wants 4, 1, 4, 1, and 4. `pictures.ts` has `imagesLoaded` for this wait.
  Placement: unplaced.

- [ ] **#466** Reword "Paid download" on the upload page `#improvement` `#upload` *(2026-12-24)*
  `SOURCE_LABELS.bought` (`web/src/lib/copy/upload.ts:113`) says "Paid download". Geoff, 2026-12-23, on the same idea in the library mockup: 'you don't buy a download'. Its wording should match the album page's "I bought this" choices. Found by the library brainstorm.
  Placement: unplaced.

- [ ] **#437** Give `ConfirmDialog.svelte` an `aria-describedby` `#bug` `#web` `#a11y` *(2026-12-21)*
  The dialog's body text is not tied to the dialog, so a screen reader announces only the title. Found by the decision-queue mockup (`docs/research/2026-12-21-decision-queue-mockup/`).
  Placement: unplaced.

- [ ] **#438** Bring `Sleeve.svelte`'s 300 ms slide into W9.3's motion band `#improvement` `#web` *(2026-12-21)*
  The sleeve's slide runs 300 ms, outside the web surface standard's W9.3 band. Found by the decision-queue mockup.
  Placement: unplaced.

- [ ] **#439** Give member-state's hover rules a `:focus-visible` twin `#bug` `#web` `#a11y` *(2026-12-21)*
  A keyboard user does not see the change a pointer sees on the member-state rows and menus. Found by the decision-queue mockup.
  Placement: unplaced.

- [ ] **#440** Build W7.8's guarded-button override so a busy label reads `#bug` `#web` `#a11y` *(2026-12-21)*
  daisyUI's disabled look on `aria-disabled` leaves a busy label such as "Checking…" at 1.47:1 by day and 1.74:1 at night. The decision-queue mockup proposes the rule in `proposed-components.css`.
  Placement: unplaced.

- [ ] **#441** Raise the night primary button's contrast on a row panel `#bug` `#web` `#a11y` *(2026-12-21)*
  At night a primary button stands 2.94:1 against the base-200 panel, under WCAG 1.4.11's 3:1, on the live upload row and member-state's panels alike. It is a theme value. Found by the decision-queue mockup's measure pass.
  Placement: unplaced.

- [ ] **#442** Put `albums-too-long`'s error under its field with the red border `#bug` `#web` *(2026-12-21)*
  Member-state's mockup puts the note's error above the field with a dark border, against `controls.html`'s Error field and the upload page. Found by the decision-queue mockup's coherence audit.
  Placement: unplaced.

- [ ] **#427** Cap `getStarred` and a star batch `#improvement` `#security` `#streamer` *(2026-12-21)*
  `stars.Starred` lists every starred item, and `writeStars` takes any number of ids, so one member can make a very large answer or a very large write under the store's one writer. A cap of `maxListSize` (500) on the answer and on ids a request needs a line in the spec's Limits. Found by the `stars` review (PR #150).
  Placement: unplaced.

- [ ] **#428** Let a member unstar an item they can no longer see `#bug` `#streamer` *(2026-12-21)*
  `unstar` and a clear run `visibleItems` first, so a star on an album that went private can't be removed and stays in the member's own rows. Delete the caller's own row without the visibility check. Found by the `stars` review (PR #150).
  Placement: unplaced.

- [ ] **#429** Cap a play queue's length `#improvement` `#security` `#streamer` *(2026-12-21)*
  `playqueue.Save` inserts each id inside the store's one write transaction, and about 29,000 ids fit in the 1 MiB header limit, so one request can hold the writer for up to the 10-second wait. A cap adds a refusal the spec doesn't name. Found by the `play-queue` security review (PR #152).
  Placement: unplaced.

- [ ] **#430** Cap a playlist's size and an edit's ids `#improvement` `#security` `#streamer` *(2026-12-21)*
  A member can grow a playlist with repeated `songIdToAdd` values (about 28,000 a request), and every later edit rewrites the whole list under the store's one writer. `Create` had no cap before `playlist-edits` either. Pick a cap on songs a playlist and ids a request. Found by the `playlist-edits` review (PR #147).
  Placement: unplaced.

- [ ] **#431** Decide what an editor's hidden songs become `#bug` `#streamer` *(2026-12-21)*
  An editor can add songs the owner can't see. The owner's view leaves them out, so the owner can't remove them, and they stay after the editor is un-named. Record 0092 keeps a hidden song in place, so a fix needs a record that amends 0092: purge them on the owner's edit, remove an editor's songs when they are un-named, or allow only additions the owner can see. Found by the `playlist-edits` review (PR #147).
  Placement: unplaced.

- [ ] **#432** Show an editor that a playlist is editable `#bug` `#streamer` *(2026-12-21)*
  `wirePlaylist` sets `readonly` for anyone but the owner, so a client may hide edit controls an editor may use. `Playlist` needs to carry the caller's role, which changes what a member sees. Found by the `playlist-edits` review (PR #147).
  Placement: unplaced.

- [ ] **#433** Start the serve unit after the clock is set `#improvement` `#infra` *(2026-12-21)*
  A host that boots with its clock far ahead would prune every `app_password_uses` and `served` row before NTP corrects it, and the hourly and per-answer prunes carry the same risk. Add `After=time-sync.target` to the serve unit, a host-side call for household-it. Found by the `prune-history` review (PR #146).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task serve-unit (2026-12-21).
  Placement: unplaced.

- [ ] **#434** Keep one `wantOK` for the `internal/subsonic` tests `#bug` `#infra` `#streamer` *(2026-12-21)*
  `plays` and `stars` each added a `wantOK` to `internal/subsonic`'s tests and merged within hours, which broke the package's build on master until #152 removed one, and a third task added its own. Put the shared test helpers in the stubs fixture, `memberstate_fixture_test.go`, so a handler task never defines one. Found by the `play-queue` review (PR #152).
  Placement: unplaced.

- [ ] **#426** Refuse a zero `User` in `authenticate` `#improvement` `#security` `#streamer` *(2026-12-20)*
  `authenticate` in `internal/subsonic` accepts a `Member` whose `User` is zero. Production never produces one, but three harness fakes in `cmd/harness` do, so a handler that keys a row on `Member.User` would write under the zero id. Refuse a zero id at dispatch and give the fakes real ids. Found by the `stubs` security review (PR #142).
  Placement: unplaced.

- [ ] **#420** Flaky `TestRendered/pictures/real-server` fails on a Markdown-only commit `#bug` `#infra` *(2026-12-20)*
  CI on commit `8ce62ee1` of PR #141 (`schema`, a records-only change) failed `TestRendered/pictures/real-server` with "accepted false"; a rerun passed. A rendered row that fails with no code change wastes a 40-minute CI run and can stall a chain's merge. Found by `schema` (PR #141).
  Placement: unplaced.

- [ ] **#422** Bound scrobble rows for each app password `#improvement` `#security` `#streamer` *(2026-12-20)*
  `scrobble` inserts a `plays` row for every call, so a looping client grows the table without bound (about 20 MB for each 100,000 rows). Cap submissions for each password in a window. Owner: the `plays` task. Found by the `schema` security review (PR #141).
  Placement: unplaced.

- [ ] **#423** Keep an album note's author when an admin edits it `#bug` `#streamer` *(2026-12-20)*
  The `album_notes` table keys on `album_id` with one `user_id`, so an admin's edit makes the admin the note's author. Hiding a removed member's note then follows the last writer, not the member who wrote it. Decide before `note-ops` and `albums-admin` build on it. Found by the `schema` security review (PR #141).
  Placement: unplaced.

- [ ] **#424** Delete a removed member's editor rows inside the roster's removal transaction `#bug` `#security` `#streamer` *(2026-12-20)*
  Record 0091 deletes a removed member's `playlist_collaborators` rows at removal. If that delete runs outside the roster's removal transaction, as `Revoke` runs inside it, a crash between them revives the grant. Owners: `playlist-ops` and the roster code. Found by the `schema` security review (PR #141).
  Placement: unplaced.

- [ ] **#425** Bound an id list and refuse a bad collaborator before the by-id reads `#improvement` `#security` `#streamer` *(2026-12-20)*
  `SongsByID`, `AlbumsByID`, and `ArtistsByID` bind at most 500 ids a statement, but a handler must cap an id list from outside input before calling them, and must refuse a collaborator who is the playlist's owner or a removed member. Owners: the `playlists`, `playlist-edits`, and `play-queue` tasks. Found by the `schema` security review (PR #141).
  Placement: unplaced.

- [ ] **#406** Open a served path without blocking on a FIFO `#bug` `#security` *(2026-12-19)*
  `openRegular` in `internal/subsonic/media.go` calls `root.Open` before the regular-file check, so a FIFO planted in a served path blocks the request goroutine. The leaf is 0700 and service-owned. Found by the `stream-copies` review (PR #132).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md: tasks share-caps (the share route) and media-bound (`openRegular`) (2026-12-21).
  Placement: unplaced.

- [ ] **#407** Make folder ids unguessable and guard `wire_id` updates `#improvement` `#security` *(2026-12-19)*
  Sequential folder ids leave a gap that could reveal a hidden collection, a restore rolls the id counter back, and nothing blocks an `UPDATE` of `wire_id`. No private collection exists yet. Found by the `browse` review (PR #124).
  Placement: unplaced.

- [ ] **#408** Check `artist_photos.state` when a photo is served by size `#bug` `#security` *(2026-12-19)*
  `internal/pictures/size.go` may serve a photo that is in a refused or pending state. Unconfirmed on master; read the lookup first. Found by the `oracle-fix` review (PR #134).
  Placement: unplaced.

- [ ] **#410** Work through the Low findings left in the playback pull requests `#improvement` `#infra` *(2026-12-19)*
  Left open in the bodies: the early 304 in `art.go` matches only one exact strong ETag and runs before the file opens (PR #131); `Locate` in `internal/copies` reads the audio key with no viewer scope and a copy that lands mid-play can change the bytes a range resume gets (PR #132); search edges, among them an empty query sorting every visible id and an accented query under three characters finding nothing (PR #129); and the sign-in's response time showing whether a username exists, a limiter that can overshoot by the requests in flight, and a salt with no length limit (PR #123). Read each body's open-findings list before taking one.
  Placement: unplaced.

- [ ] **#411** Add grain to the upload sleeve and settle one die-cut face `#improvement` `#web` *(2026-12-20)*
  The upload sleeve has no grain, and the two sleeves draw different die-cut faces: an inset ring at `Sleeve:77-89` and `Thumb:39-51`, a radial label at `Cover:94-105`. One `Sleeve` in `lib/components` with a `grain` prop and one face makes the change visible to a member. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#412** Move `font-mono text-xs` onto a mono size from the visual identity `#improvement` `#web` *(2026-12-20)*
  `font-mono text-xs` (12px, no caps) is a fourth mono recipe at `server-settings:200,266`, `app-passwords/admin:182-184`, `listening-volume:128-129`, and `members:213`. The visual identity allows three mono sizes, each with a utility; `mono-data` is 13px. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#413** Set row names in `font-semibold` `#improvement` `#web` *(2026-12-20)*
  Row names are `font-medium` on the admin pages (`members:210`, `app-passwords:167`) and `font-semibold` in intake and covers (`covers:147`, `ReadyList:125`). The composition sheet asks for semibold. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#414** Mute hints to `opacity-80` `#improvement` `#web` *(2026-12-20)*
  The admin pages set a hint at full ink (`div.fieldset > label.label + .input + p.text-sm`), where the intake field shape and the composition sheet set it at one muted ink, `text-sm opacity-80`. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#415** Move the admin pages onto the intake field shape `#improvement` `#web` *(2026-12-20)*
  The admin pages use `div.fieldset > label.label + .input + p.text-sm` in `members:249-310`, `app-passwords:190-210`, `app-passwords/admin:202-229`, `listening-volume:144-164`, and `login:128-151`. The intake shape (`div.flex.flex-col.gap-1 > label.font-semibold + .input + p`) is the bar and the composition sheet's shape. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#416** Give every field one autofill opt-out attribute set `#improvement` `#web` *(2026-12-20)*
  The opt-out attributes differ: two of them on four fields, five on the setup fields (`SetupPage.svelte:285-289`). One set changes what password managers do, so it needs a check against a manager. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#417** Space sections at the composition sheet's 2rem `#improvement` `#web` *(2026-12-20)*
  Sections set `mt-10` at `covers:139,193` and `SetupPage:235,261` (2.5rem) and `mt-8` at `YourUploads:121` (2rem), and `flow` gives 1.5rem elsewhere. The composition sheet asks for 2rem. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#418** Bring `display text-xl` and `text-3xl` onto the type scale `#improvement` `#web` *(2026-12-20)*
  `login:112,119` and `listen:148,167` set `display text-xl` and `text-3xl` off the visual identity's scale. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#419** Use `file-input` for the picker's file input `#improvement` `#web` *(2026-12-20)*
  The composition sheet asks for `file-input` on the picker's file input. From the member-state audit (`docs/research/2026-12-19-member-state-mockup/audit-web.md`, "Changes what a member sees").
  Placement: unplaced.

- [ ] **#393** Finish adjudicating dubplate's answers against Navidrome's `seed` and `music-folders` sessions `#improvement` `#pipeline` *(2026-12-19)*
  `oracle-fix` (PR #134) took unledgered findings from 999 to 397 on `seed` and from 4,846 to 1,228 on `music-folders`, and merged with claim 1 (zero) unmet. About 17 divergence classes remain against the 12 new ledger rows the spec allowed. Zero needs more fixes plus either ledger rows that span endpoints and sessions, or a larger bound. Geoff accepted the partial merge on 2026-12-19. It also carries ledger row L-17 (the `download` id kinds, owed since slice 2), whose behavior `stream-original` built and tested.
  Placement: unplaced.

- [ ] **#388** Stop logging a refused username as typed `#bug` `#security` *(2026-12-18)*
  `internal/subsonic/server.go` logs a refused username as typed, so a member who pastes an app password into the username field puts it in the log. Low severity, and it predates the `sign-in` task. Found in `sign-in` (PR #123).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task media-bound (2026-12-21).
  Placement: unplaced.

- [ ] **#389** Share the sign-in limiter with `internal/auth` `#improvement` `#infra` *(2026-12-18)*
  `internal/apppass/limit.go` copies the address keying and keyed buckets of `internal/auth/limit.go`, because `apppass` may not import `auth`. Sharing them needs a new leaf package. Found in `sign-in` (PR #123).
  Placement: unplaced.

- [ ] **#373** Settle how admission lays out and names a member's extra files `#improvement` `#pipeline` *(2026-12-16)*
  Geoff, 2026-12-17: libraries lean opinionated and correct, and this wants examining before a ruling. Today the audio
  is fully the server's: record 0081's layout puts each track at `<album artist>/<album>/<track> <title>.flac`
  (`PlaceAlbum`, `internal/catalog/layout.go`). Extras are not. `ExtraPath` (`layout.go:134-147`) keeps a member's
  relative path and only makes each component portable, and the gate treats every file that is not audio as an extra
  (`IsAudio`, `internal/intake/gate/policy.go:68-72`). So `scans/`, `folder.jpg`, `front.jpg`, `cover.png`, `rip.log`,
  and `notes.txt` land exactly as sent, beside the one `cover.jpg` that `cover-in-files` writes (PR #110). Some players
  prefer `folder.jpg` over `cover.jpg`, and where the library kept no cover, a member's image becomes the art.
  Cases: (1) reserve the cover names, which fixes the clash and leaves the rest free; (2) put every non-cover image
  under one folder such as `Artwork/`, so nothing competes with `cover.jpg`, which is the lean; (3) allowlist the
  extras the library keeps (artwork, `.cue`, `.log`, booklet PDFs) and refuse the rest. The cost rises with each album
  admitted and no production album exists yet, so it is cheapest before the launch run over `~/Music` (#207). It is a
  change to record 0081 (a superseding record) and to `ExtraPath`, and moving an admitted album's extras later means
  renaming files. Found by `cover-in-files`' security review (PR #110).
  Geoff ruled on 2026-12-21: "Artwork folder plus the keep-list."
  Folded 2026-12-25 into spec `docs/specs/2026-12-21-decision-queue.md`: `extras-layout`
  closes this.
  Placement: unplaced.

- [ ] **#339** Bound a check's decode time across an album `#improvement` `#upload` *(2026-12-15)*
  The gate's decode budget is per file and a check has no deadline, so an album of hostile files multiplies the budget.
  The loudness meter of `gate-loudness` roughly triples the cost of a decode (`internal/intake/gate/decode.go`'s
  comment prices one file). An album-wide budget or a deadline is a new refusal threshold, so it needs Geoff's ruling.
  Found by `gate-loudness`' security review (PR #99).
  Placement: unplaced.

- [ ] **#340** Delete a submission's stored tags when it is rejected or withdrawn `#improvement` `#upload` *(2026-12-15)*
  The gate keeps up to 64 KiB of tags in `submission_files.original_tags` for each file that passes. They stay if the
  submission is later rejected or withdrawn, since no row is deleted. Found by `gate-loudness`' security review
  (PR #99).
  Placement: unplaced.

- [ ] **#223** One control-and-bidi predicate for every display name. `#improvement` `#upload` *(2026-12-10)*
  `internal/config`'s site name, `internal/identity`, and intake each keep their own refusal list, and the site name's
  list lacks U+061C, U+200E, and U+200F. Left apart, a character added to one list stays legal in the others. Found by
  `intake-names` (PR #52).
  Placement: unplaced.

- [ ] **#224** A name of invisible characters, or with U+2028 or U+2029, passes the non-empty rule. `#bug` `#upload` `#security` *(2026-12-10)*
  U+200B, U+2060, and U+FEFF count as text, so an entered artist or title can look blank in the uploader and the
  admin. Refuse names with no visible character and the two separators. Found by `intake-names` (PR #52).
  Placement: unplaced.

- [ ] **#225** The web gate misses four ways to name an image. `#improvement` `#infra` *(2026-12-10)*
  `imagesrcset`, attribute names in another case, `poster=`, and a `srcset` split across lines pass the root-absolute
  check. No file in `web/src` uses `srcset` today; the first one that does would pass unchecked. Found by
  `control-system` (PR #54), which found the gaps predate it.
  Placement: unplaced.

- [ ] **#226** The decode budget refuses images the 40-megapixel rule accepts. `#bug` `#upload` *(2026-12-10)*
  `internal/pictures` fails closed on a 256 MiB decode estimate: a color JPEG over about 38 megapixels, a progressive
  one over about 14, and a 16-bit PNG or lossless WebP over about 33 are refused. Either amend the rule to name the
  budget, or keep 40 megapixels and raise the budget toward 1 GB a decode; a sentinel apart from `errTooManyPixels` lets
  `picture-ops` word the refusal. Geoff accepted the shipped budget on 2026-12-10. Found by `picture-store` (PR #53).
  Placement: unplaced.

- [ ] **#227** The serve unit has no `MemoryMax=` and its env template no `GOMEMLIMIT`. `#improvement` `#infra` *(2026-12-10)*
  A picture decode can peak near 450 MB on orpheus, which the household shares. Setting both needs orpheus's RAM and a
  row in `env/dubplate-server.env.template`. Found by `picture-store` (PR #53).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task serve-unit (2026-12-21).
  Placement: unplaced.

- [ ] **#229** A pseudo-release match stores credits that lack the barcode and Discogs links. `#improvement` `#pipeline` *(2026-12-10)*
  `AlbumForID` returns the looked-up release's credits, and a pseudo-release has neither, so the Deezer and Discogs
  picture lookups will miss on those albums. Prefer the real release's credits when a match is a pseudo-release. Found
  by `intake-names` (PR #52).
  Taken by spec docs/specs/2026-12-14-catalog.md, task applied-tags (2026-12-14).
  Placement: unplaced.

- [ ] **#221** Picture source TIDAL is deferred (Geoff, 2026-12-10). It is one adapter file in `internal/pictures`,
  one name and its fields in `internal/tokens`' closed set, one name in the two source lists, and one setup page from
  the template, by `docs/specs/2026-12-09-intake-web-and-pictures.md`. Its task starts with a recorded live probe and
  needs the operator's developer app: get a client-credentials token from `https://auth.tidal.com/v1/oauth2/token`,
  then read `GET /albums?filter[barcodeId]=<barcode>` and `GET /artists/<id>/relationships/profileArt`. Open: whether
  registering an app is free. Apple Music is dropped: its terms allow artwork only with Apple Music playback.
  Evidence: `docs/research/2026-12-09-picture-sources.md`. #feature #pictures (2026-12-10)
  Placement: unplaced.

- [ ] **#234** An accepted upload that expires keeps its first-carrier right. `#improvement` `#pictures` *(2026-12-11)*
  Startup expires an accepted upload whose staged files are gone. `picture-ops` builds the grant check, and it should
  require a carrier that is still accepted. Decide the rule when `picture-ops` starts. Found by `artist-rows`
  (PR #59).
  Placement: unplaced.

- [ ] **#235** A lookup probe that pauses longer than an interval loses its next turn. `#improvement` `#pictures` *(2026-12-11)*
  Record 0067 lets a lookup take any due turn that no member waits for. The security reviewer measured half the turns
  beside a probe that pauses 1.3 seconds. A new record would count a member request as waiting until its response
  lands. Found by `artist-rows` (PR #59).
  Placement: unplaced.

- [ ] **#236** One artist that MusicBrainz always fails holds the links queue. `#improvement` `#pictures` *(2026-12-11)*
  A 500 reads as an outage, which the spec says holds the queue. The alternative lets the row step aside after three
  rounds, which changes the spec's step 4 and claim 3 of `artist-rows`. Found by `artist-rows` (PR #59).
  Placement: unplaced.

- [ ] **#238** Replaced pictures are never removed, so a member can fill the disk and the backup. `#bug` `#pictures` *(2026-12-11)*
  `picture-ops` (PR #67) stores each uploaded picture and nothing deletes one a later upload replaces. A member can
  fill orpheus's disk and the pictures backup. Add a cleanup of replaced pictures or a per-member quota; the spec names
  neither. Found by `picture-ops` (security review, M2).
  A cleanup that removes pictures has to revisit the pictures sync's `--max-delete 0`, which refuses every deletion.
  Placement: unplaced.

- [ ] **#240** A store link given once for the whole batch is refused once per album, with no field marked. `#bug` `#upload` *(2026-12-11)*
  The page should check the link and the note before sending and map `store_url` to its field. Found by
  `uploader-ready` (PR #62; svelte warning, security low).
  Placement: unplaced.

- [ ] **#241** A folder walk that ends after a run has finished clears that run's alerts. `#bug` `#upload` *(2026-12-11)*
  A refused album can vanish without a trace. Whether a pick clears alerts should follow when the pick began. Found by
  `uploader-ready` (PR #62; security medium).
  Placement: unplaced.

- [ ] **#242** Albums held during a run rejoin the list with no announcement. `#bug` `#upload` `#a11y` *(2026-12-11)*
  Announce the rejoin in the upload page's live region. Found by `uploader-ready` (PR #62; a11y warning).
  Placement: unplaced.

- [ ] **#243** The prefill's 512-byte check measures after control characters are stripped, the server's tag reading before. `#bug` `#upload` *(2026-12-11)*
  The comment in the prefill claims parity. Measure before stripping, as the tag reading does. Found by
  `uploader-ready` (PR #62; security low).
  Placement: unplaced.

- [ ] **#244** The Library-twin refusal has no rendered row. `#improvement` `#upload` *(2026-12-11)*
  `uploader-ready` (PR #62) proves the #228 clause in `accept` with three Go tests. A rendered row needs a tus upload
  of a FLAC that passes the gate and a Library twin that no test may fetch from MusicBrainz, so `uploader-sending` or
  `uploader-verdicts` should seed a twin and add the row.
  Placement: unplaced.

- [ ] **#245** The `never-filled` setup row prints field values unredacted. `#improvement` `#pictures` *(2026-12-12)*
  The row's detail line in `web/scripts/rendered/setup.ts` prints the form's field values. Only fixture data is at
  stake today. Redact them before a row ever reads a real value. Found by `setup-pages` (PR #65, final reads).
  Placement: unplaced.

- [ ] **#246** Save may stay locked after a navigation that ends without throwing. `#bug` `#pictures` *(2026-12-12)*
  If a navigation ends while the page stays mounted, the setup page's Save stays locked until a reload
  (`SetupPage.svelte:156-163`). The reviewers could not confirm that the case can happen. Check it, then fix or close.
  Found by `setup-pages` (PR #65).
  Placement: unplaced.

- [ ] **#247** Focus may jump to the first field when the admin moves it during the setup recheck. `#improvement` `#pictures` `#a11y` *(2026-12-12)*
  The recheck's read can move focus (`SetupPage.svelte:102`). Keep focus where the admin put it. Found by
  `setup-pages` (PR #65).
  Placement: unplaced.

- [ ] **#248** A corrected source token does not wake rows that have stopped retrying. `#improvement` `#pictures` *(2026-12-12)*
  The digest records only whether a token is set. A wrong Discogs or Spotify token makes rows use their eight tries
  over about three days, and saving the right token later changes nothing until an admin reorders or toggles a source.
  Add a non-secret save marker, such as the token file's modification time, to the digest. Found by `walk-retry`
  (PR #71); the spec does not name the behavior.
  Placement: unplaced.

- [ ] **#250** An empty environment value reads as unset, so the environment can't turn every picture source off.
  #improvement #config *(2026-12-13)*
  The web can. Decide whether the environment needs a way to say "none". Found by `picture-settings` (PR #51).
  Placement: unplaced.

- [ ] **#251** A sensitive list setting would leak a name through a `doctor` refusal. #improvement #config
  *(2026-12-13)*
  No list setting is sensitive today. Settle the rule before one is. Found by `picture-settings` (PR #51).
  Placement: unplaced.

- [ ] **#252** The backup does not compare the library root with the state directory. #improvement #backup
  *(2026-12-13)*
  Check the two paths against each other where the backup reads them, so one can't sit inside the other. Found by
  `picture-backup` (PR #58), "Findings outside the task".
  Placement: unplaced.

- [ ] **#253** The pictures leaf's `lost+found` and the restore copy's size have no rule. #improvement #backup
  *(2026-12-13)*
  A `lost+found` in the pictures leaf fails closed today, and the restore copy has no `--max-size`. Decide both. Found
  by `picture-backup` (PR #58).
  Placement: unplaced.

- [ ] **#254** An accepted upload that carries no artist is read again every round, forever. #bug #pictures
  *(2026-12-13)*
  Examples are an upload credited only to Various Artists, a probe stored before credits existed, and an unlisted
  upload with no names. A "done" marker would stop it. Found by `artist-rows` (PR #59).
  Placement: unplaced.

- [ ] **#255** An outage retries the head row of the links queue every round, with no backoff between rounds.
  #improvement #pictures *(2026-12-13)*
  Found by `artist-rows` (PR #59).
  Placement: unplaced.

- [ ] **#256** A single 404 from MusicBrainz stores an empty links list for good. #bug #pictures *(2026-12-13)*
  Replication lag on a new artist is one cause. Tell a 404 that will stay from one that won't. Found by `artist-rows`
  (PR #59).
  Placement: unplaced.

- [ ] **#257** The token read must open the file without following a link. #security #pictures *(2026-12-13)*
  Use an `O_NOFOLLOW` open, or `Lstat` plus an `fstat` comparison. Without it, the link refusal covers `doctor` but
  not the reader. Check `source-walk`'s reader before closing. Found by `source-tokens` (PR #60).
  Placement: unplaced.

- [ ] **#258** `list_source_tokens` fails as a whole when a token path holds a link or a directory. #improvement #web
  *(2026-12-13)*
  `covers-admin` and `setup-pages` should still offer "Remove token" when the list errors, since `clear_source_token`
  repairs it. Found by `source-tokens` (PR #60).
  Placement: unplaced.

- [ ] **#259** `guardNetwork` is copied into eight `TestMain`s. #refactor #test *(2026-12-13)*
  One test-support package would leave one guard to change. Found by `source-tokens` (PR #60).
  Placement: unplaced.

- [ ] **#261** The rendered `Kit` cannot mark a visit as expecting a 4xx. #improvement #rendered *(2026-12-13)*
  `upload/refused-manifest`, `upload/limit-keeps-album`, the `wrong-files` scene, and the setup refusal rows open
  untracked pages. A `visit` option in `rows.ts` that forgives the expected console line would put them back under the
  shared sweep. Found by `uploader-ready` (PR #62) and `setup-pages` (PR #65).
  Placement: unplaced.

- [ ] **#262** The capture matrix measures an `sr-only` input as a 1 px target. #improvement #rendered *(2026-12-13)*
  Measuring a radio through its label would let `ChoiceGroup` go back to `sr-only`. Found by `uploader-ready` (PR
  #62).
  Placement: unplaced.

- [ ] **#263** `create_submission` has no idempotency key. #feature #upload *(2026-12-13)*
  A create whose answer is lost leaves an orphan, and a retry makes a second one. Check `uploader-sending` before
  closing. Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#264** The module-level upload list survives a client-side sign-out. #bug #upload *(2026-12-13)*
  Clear it on sign-out before the page renders it. Check `uploader-sending` before closing. Found by `uploader-ready`
  (PR #62).
  Placement: unplaced.

- [ ] **#265** `uploads.add` drops a server file id that has no picked match instead of failing the album.
  #improvement #upload *(2026-12-13)*
  Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#268** The sleeve and print tokens are missing: a vinyl-black token, the silver print's vignette and grain,
  and the film edge from the photo manifest. #feature #web *(2026-12-13)*
  Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#269** Two loose files of one name in one pick make a duplicate manifest path. #improvement #upload
  *(2026-12-13)*
  Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#270** On Android, "Choose a folder" opens the ordinary file picker. #improvement #upload *(2026-12-13)*
  Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#271** An album's files keep the order the browser lists them, so a compilation with no album-artist tag takes
  its artist from an arbitrary track. #bug #upload *(2026-12-13)*
  Sort by path. Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#272** A dropped folder is walked whole and every track's tags are read at once. #improvement #upload
  *(2026-12-13)*
  Stop past the server's file limit and read a few tracks at a time. Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#273** `create_submission` checks a source note's length but not the printable rule that names get.
  #improvement #upload *(2026-12-13)*
  Found by `uploader-ready` (PR #62).
  Placement: unplaced.

- [ ] **#275** `web/src/lib/icons.ts` lacks caret-up, caret-down, and arrow-square-out. #improvement #web
  *(2026-12-13)*
  Use them for the covers page's inline chevrons and external-link icon. Found by `covers-admin` (PR #63).
  Placement: unplaced.

- [ ] **#277** `list_settings` does not answer a list setting's closed set. #feature #pictures *(2026-12-13)*
  The covers page hard-codes its source catalog because of it. Found by `covers-admin` (PR #63).
  Placement: unplaced.

- [ ] **#278** `COMPOSITION.md` calls "Sources and their terms" a `list` of `list-row`s, but the mockup and the page
  use a divided `ul`. #docs #web *(2026-12-13)*
  Settle which one is right. Found by `covers-admin` (PR #63).
  Placement: unplaced.

- [ ] **#279** `set_source_token` gives no detail that tells the service's refusal from a wrong shape. #feature
  #pictures *(2026-12-13)*
  Add one, and word the page by it. Found by `setup-pages` (PR #65).
  Placement: unplaced.

- [ ] **#282** The store has no by-id reader of a submission's owner, state, unit, and release. #improvement #intake
  *(2026-12-13)*
  Found by `picture-ops` (PR #67), security review L7.
  Placement: unplaced.

- [ ] **#283** `source_url` should be `https:` only, where the walk stores it and where the page links it. #security
  #pictures *(2026-12-13)*
  Add a rendered row that shows a non-https `source_url` as plain text. The server should also keep a credit's page
  link only on the source's own page host (`uploader-pictures`). Found by `picture-ops` (PR #67), security review L6;
  `uploader-pictures` (PR #79).
  Placement: unplaced.

- [ ] **#284** `create_submission`'s 8 MiB bodies have no bound on how many are read at once. #improvement #intake
  *(2026-12-13)*
  Found by `picture-ops` (PR #67).
  Placement: unplaced.

- [ ] **#285** A slow link can't upload a 14 MiB body inside the 30-second read timeout. #improvement #pictures
  *(2026-12-13)*
  It needs about 3.7 Mbit/s. Found by `picture-ops` (PR #67), security review L2.
  Placement: unplaced.

- [ ] **#286** An image over about 11 MB passes the 14 MiB body cap's refusal as a plain `invalid_request`. #bug
  #pictures *(2026-12-13)*
  Check the size before sending, or map that refusal to `picture_too_large`. Found by `picture-ops` (PR #67).
  Placement: unplaced.

- [ ] **#287** The upload gate's release is not idempotent, and no test shows a place freed after a refusal. #bug
  #pictures *(2026-12-13)*
  Found by `picture-ops` (PR #67).
  Placement: unplaced.

- [ ] **#288** A permanent tus refusal reads as "Stopped, nothing lost", and Resume repeats it. #bug #upload
  *(2026-12-13)*
  The refusals are 403 `no-space`, 403 `conflict`, and 413. Each needs its own deck line. Found by `uploader-sending`
  (PR #69).
  Placement: unplaced.

- [ ] **#289** A loose re-pick of two files with one name and size in different folders reads as a mismatch.
  #improvement #upload *(2026-12-13)*
  No folder re-pick is offered. Found by `uploader-sending` (PR #69).
  Placement: unplaced.

- [ ] **#290** `list_submissions` answers every submission a member ever made, with no limit, and the page reads it
  every 3 s. #improvement #upload *(2026-12-13)*
  Found by `uploader-sending` (PR #69).
  Placement: unplaced.

- [ ] **#291** A 5xx on tus HEAD makes tus-js-client 4.3.1 create, which the server refuses. #bug #upload
  *(2026-12-13)*
  The row stops, and Resume recovers it. Found by `uploader-sending` (PR #69).
  Placement: unplaced.

- [ ] **#292** Svelte reviewer follow-ups on the sending page, read at `1c621e7f`. #bug #upload *(2026-12-13)*
  Returning to the page while its first list read fails shows the empty state over live sends. The screen lock is held
  while a row waits signed out. A `hold(false)` during a crossed wake-lock release can keep the newer lock. Found by
  `uploader-sending` (PR #69).
  Placement: unplaced.

- [ ] **#293** The sending page has no deck lines for a confirmed cancel, for signing in again, or for "waiting until
  you sign in". #feature #copy *(2026-12-13)*
  Found by `uploader-sending` (PR #69).
  Placement: unplaced.

- [ ] **#294** One member can hold all four places of picture search or flush others' candidates. #improvement
  #pictures *(2026-12-13)*
  Low severity. Add per-member fairness. Found by `picture-search` (PR #70).
  Placement: unplaced.

- [ ] **#295** Check that no response body or token reaches `search.go`'s source-error log. #security #pictures
  *(2026-12-13)*
  Proposed for the source tasks, which have now landed. Found by `picture-search` (PR #70).
  Placement: unplaced.

- [ ] **#296** The fetcher has no POST, so the next source with a grant would copy `askSpotifyGrant`. #refactor
  #pictures *(2026-12-13)*
  Found by `spotify` (PR #72).
  Placement: unplaced.

- [ ] **#297** A refused Spotify grant is not backed off. #improvement #pictures *(2026-12-13)*
  Revoked credentials send one POST per album in a backfill. Found by `spotify` (PR #72).
  Placement: unplaced.

- [ ] **#298** Spotify may serve images from hosts other than `i.scdn.co`. #improvement #pictures *(2026-12-13)*
  `mosaic.scdn.co` is one example. Today those images are refused as failures. Check, then widen the host list or
  leave it. Found by `spotify` (PR #72).
  Placement: unplaced.

- [ ] **#299** Picture candidates carry their bytes, so an adapter fetches every image before the walk keeps the first
  that passes. #improvement #pictures *(2026-12-13)*
  Discogs fetches up to four images, paced one a second on `i.discogs.com`, where the primary usually suffices. A lazy
  loader on `candidate`, called from `walk.go`, would fix it for every source. It changes `source.go` and `walk.go`.
  Found by `discogs` (PR #73).
  Placement: unplaced.

- [ ] **#300** `discogsArtist` repeats the host and path rule of `musicbrainz.discogsReleaseID`. #refactor #pictures
  *(2026-12-13)*
  One exported `musicbrainz` helper for Discogs page ids would keep the two from drifting. Found by `discogs` (PR
  #73).
  Placement: unplaced.

- [ ] **#301** The image fetch sequence is copied across the source adapters. #refactor #pictures *(2026-12-13)*
  `acceptImages`, 404 as nothing, other non-200 as failure, and the `codecs` sniff repeat in `caa.go`, `deezer.go`,
  `commons.go`, and the Discogs and Spotify branches. One `fetchImage` in `fetch.go` would hold it once. A link-id
  helper would also serve `deezerArtist` and `wikidataItem`. Found by `deezer` (PR #74) and `wikimedia-commons` (PR
  #75).
  Placement: unplaced.

- [ ] **#302** `fetch.go`'s per-host pacing wait counts against each request's 15-second deadline. #bug #pictures
  *(2026-12-13)*
  A long backfill queue on one host can turn throttling into failures. Found by `deezer` (PR #74), security review.
  Placement: unplaced.

- [ ] **#303** A refused redirect's error carries the `Location` host, which may hold non-ASCII bytes a JSON log
  handler won't escape. #security #pictures *(2026-12-13)*
  Found by `deezer` (PR #74), security review.
  Placement: unplaced.

- [ ] **#304** `fakeDeezer` is reused by `TestCommons`. #tidy #test *(2026-12-13)*
  Rename it to a shared fake in its own test file. Found by `wikimedia-commons` (PR #75).
  Placement: unplaced.

- [ ] **#305** `walk.go`'s `cleanText` empties a credit that is too long while keeping the license. #bug #pictures
  *(2026-12-13)*
  Any future source that requires attribution meets this. Found by `wikimedia-commons` (PR #75).
  Placement: unplaced.

- [ ] **#306** Under reduced motion every element gets a 0.01 ms transition, so a resize starts one on every layout
  property. #bug #web *(2026-12-13)*
  The rule is in `web/src/lib/styles/daisyui-overrides.css`. The capture's 2560 px resize never settles, so the
  verdict scenes hold the bars still instead. Found by `uploader-verdicts` (PR #76).
  Placement: unplaced.

- [ ] **#307** Main-route creates show no hint for entered names. #improvement #upload *(2026-12-13)*
  Found by `uploader-verdicts` (PR #76).
  Placement: unplaced.

- [ ] **#308** Dismissed upload ids that the list no longer returns are never pruned, and are not keyed by member.
  #bug #upload *(2026-12-13)*
  Found by `uploader-verdicts` (PR #76).
  Placement: unplaced.

- [ ] **#309** The page's 390 px gutter differs from the mockup's 32 px. #improvement #web *(2026-12-13)*
  Settle which is right. Found by `uploader-verdicts` (PR #76).
  Placement: unplaced.

- [ ] **#310** beets 2.15.0 needs a corpus revalidation. #improvement #infra *(2026-12-13)*
  The sweep holds beets at 2.14.1 until then. Found by `dependency-sweep` (PR #77).
  Placement: unplaced.

- [ ] **#311** Pin `.vale.ini`'s Survey package by digest. #improvement #infra *(2026-12-13)*
  Found by `dependency-sweep` (PR #77).
  Placement: unplaced.

- [ ] **#312** Add a gate leg that checks each `PIN_*` against the local tool. #improvement #infra *(2026-12-13)*
  Found by `dependency-sweep` (PR #77).
  Placement: unplaced.

- [ ] **#313** There is no member-readable list of the enabled picture sources. #feature #pictures *(2026-12-13)*
  Add one, or a field on `get_submission_pictures`, so the picker stops posting to sources turned off. Add
  `source_url` to `Candidate` too, so the Discogs attribution in the picker links as the mockup shows. Found by
  `uploader-pictures` (PR #79).
  Placement: unplaced.

- [ ] **#315** `listOf` is copied across four `web/src/lib/api` modules `#improvement` `#infra` *(2026-12-13)*
  `v1.ts:93`, `volume.ts:79`, `pictures.ts:123`, and `playlists.ts:46` each declare it. Export one from `request.ts`. PR #158 gave the base root one home. Found by `uploader-pictures` (PR #79).
  Placement: unplaced.

- [ ] **#316** `Sleeve`, `Thumb`, and the picker's tiles each draw a printed frame. #refactor #web *(2026-12-13)*
  A shared printed-frame class in the component layer, using `--keyline-base` at night, would hold it once. Found by
  `uploader-pictures` (PR #79).
  Taken by spec docs/specs/2026-12-19-member-state.md, task fe-printed (2026-12-20) for its first step, the shared printed frame; the covers' night keyline stays open here.
  Placement: unplaced.

- [ ] **#317** The rendered leg does not pin the picture sources. #improvement #rendered *(2026-12-13)*
  A changed default could send the real-server row to the internet. Pin the sources, or refuse non-loopback dials.
  Found by `uploader-pictures` (PR #79).
  Placement: unplaced.

- [ ] **#318** A successful picture change is not announced to screen readers. #improvement #a11y *(2026-12-13)*
  It needs a deck string. Found by `uploader-pictures` (PR #79).
  Placement: unplaced.

- [ ] **#320** A `global.` or `override.` key in `rclone.conf` could undo the backup's bounds. `#security` `#backup`
  *(2026-12-14)*
  `scrubbedEnv` in `internal/backup/rclone.go` strips the environment form of these keys, but nothing checks the
  config file. A remote section, or the wrapped remote of a crypt remote, holding such a key for `max_delete`,
  `backup_dir`, or link handling would override the flags on the command line. `rclone.conf` is operator-owned, so
  this is a trust-boundary note. `doctor` could check for the keys. Found by the security review of the pictures sync
  change.
  Placement: unplaced.

- [ ] **#321** The leaf can be swapped for a symlink between `guardPictures`'s check and rclone's run. `#security`
  `#backup` *(2026-12-14)*
  `guardPictures` checks the leaf with `Lstat` and `refuseSymlinks`, and rclone opens the path later. Swapping the
  leaf in that window takes write access to the state directory. Found by the security review of the pictures sync
  change; the change did not introduce it.
  Placement: unplaced.

- [ ] **#322** `TestAcquireSharedNonblocking_HeldExclusiveNamesOwnPid` fails now and then. `#bug` `#infra`
  *(2026-12-14)*
  One gate run failed with "lock busy ... does not name this process's pid" at `internal/store/lock_test.go:90`, and
  three reruns of the test passed on the same tree. Left alone, a red gate that clears on rerun trains everyone to
  rerun it. Found while running the gate for the pictures sync change.
  Placement: unplaced.

- [ ] **#323** Nothing checks that the remote's pictures still match the leaf. `#improvement` `#backup` *(2026-12-14)*
  With `--ignore-existing`, a truncated or bit-rotted remote file under a correct name is never replaced, and an
  interrupted upload on a backend that writes in place can leave one. The loss shows only when the leaf is lost too,
  since restore drops a file whose bytes don't match its name. A periodic one-way check of `pictures/` against the
  leaf, as a `doctor` leg or a separate job, would report mismatches and never delete: `rclone cryptcheck --one-way`
  for a crypt remote, `rclone check --one-way` otherwise. Found by the second security review of the pictures sync
  change.
  Placement: unplaced.

- [ ] **#324** A pictures exit 7 stops every store snapshot until someone acts. `#improvement` `#backup`
  *(2026-12-14)*
  The pictures sync runs before the snapshot is sent, so a refusal leaves the store with no fresh snapshot for as long
  as the failure lasts. Exit 7 is the intended loud failure, and the prune correctly doesn't run. Decide whether to
  accept that, with the failure ping as the alarm, or send the snapshot after a pictures refusal while still failing
  the job and skipping the prune. Found by the second security review of the pictures sync change.
  Placement: unplaced.

- [ ] **#325** After a total state loss, old snapshots may roll off under keep-N pruning. `#bug` `#backup`
  *(2026-12-14)*
  A fresh store with no picture rows and no leaf files skips the pictures step. The library guard with no tracks
  allows the run, so the snapshot is sent and the prune removes the pre-loss snapshots after `SnapshotKeep` runs. The
  pictures survive on the remote, but the store data that maps them to albums may not. Not confirmed: whether a fresh
  state directory goes on running scheduled backups with the server.env settings intact. Triage before deciding. Found
  by the second security review of the pictures sync change; it predates it.
  Placement: unplaced.

- [ ] **#326** A remote with no server-side move or copy fails every backup that uses `--backup-dir`. `#docs`
  `#backup` *(2026-12-14)*
  rclone exits 7 with "can't use --backup-dir on a remote which doesn't support server-side move or copy" on such a
  remote, for the library sync as well as the pictures. The runbook should say so, since the exit code alone reads
  like a deletion refusal. Found by the second security review of the pictures sync change; it predates it.
  Placement: unplaced.

- [ ] **#330** `TestDoctorCmd_MembersRow` failed once under the race detector. `#bug` `#test` *(2026-12-14)*
  On PR #89's first CI run (run 49378458866), two subtests ("store version 1, which carries no facts" and "store
  version 2, which carries facts without the users table") failed with "Execute() error = configuration is
  incomplete, want a failure = false". The re-run passed, and #90 passed the same step. The likely cause, not
  confirmed, is that `doctorEnviron`'s `reservedPort()` lost its port to a parallel test before doctor checked it.
  Placement: unplaced.

## Won't do

Standing rulings. A sweep skips this section, and only Geoff reopens an entry, by moving it back.

- **#249** Draw "Use this cover" disabled when nothing has changed, as the mockup does: the button stays live, and
  pressing it with nothing changed closes the picker unchanged, which a disabled button can't explain or take focus
  for (Geoff, at the uploader sitting, 2026-12-14)

- **#2** Clear the two stale `musicbox-ping-failure@` failed units: the units went with the retired `musicbox`
  host, so nothing is left to clear (the plan-ready sweep, approved with its spec, 2026-12-07)

- **#49** Streamer slice 7 covers the streamer database in a restore: record 0051 makes the store one file, which a
  restore swaps whole (`docs/decisions/0051-the-store-is-one-sqlite-file.md:18`) (Geoff, 2026-11-30)
- **#66** The architecture cleanup residue: the named parts have landed or split off (`08816fad`, `607a0b58`), and the
  rest names no location anyone could act on (Geoff, 2026-11-30)
- **#72** `label.css` and `label-night.css` set no `--size-field`: `web/src/lib/themes/dubplate.css` already sets it
  for every rendered theme (lines 43 and 59) (Geoff, 2026-11-30)
- **#158** Should `doctor` refuse an over-broad trusted-proxy range?: the grammar already refuses networks
  (`internal/serve/config.go:170`, `dcdb8bf1`), so only addresses listed one by one remain, a deliberate operator
  choice (Geoff, 2026-11-30)
- **#170** The "must not be nil" function fields are unenforced: every caller sets them, each field documents "must
  not be nil", and the first test that reaches one panics (`internal/backup/backup.go:50`) (Geoff, 2026-11-30)
- **#4** pings: `remove-check` has no `--force` escape for a check whose route record is permanently missing: the fix lives
  entirely in the pings repo and nothing in this repo references pings, so it belongs in that repo's backlog (Geoff,
  2026-11-16)
- **#109** Workstation process changes (the nested-gate guard, the estimate rule, fewer re-plan review rounds, a split `pass-core`, one copy of each rule, and tokens in the score; findings X1 to X6 of `docs/research/2026-11-10-whole-repo-review.md`): dropped, because `building-from-specs` replaced the process they changed (the reshape sweep, approved with its spec, 2026-11-22)
- **#169** The score dump diverged once during `engine`'s T3 lane and matched on ten reruns: the dump was a session-only harness nothing in the repo can rerun, and the conform corpus tests in every gate would show unstable scores (Geoff, 2026-11-22)
