# Library brainstorm hand-off, 2026-12-22

This note carries the brainstorm on milestone `library` into a fresh session. It holds what Geoff ruled, the design as
last played back to him, the evidence, and the work still owed. Geoff paused it to update the workstation's Claude
tooling. No mockup, spec, or code exists yet.

## The goal, in Geoff's words

- "I'd like to continue to progress dublate towards its 0.8 release."
- On the library pages: "It's just a place for them to see and organzie their music, and make playlists."
- "being able to organize and categorize in a way that works with subsonic clients is imporant."
- "creating playlists is an ideal function. These include both personal and shared playlists, since this is something
  that a web app can do in a more appealing way than a mobile player."

## What Geoff ruled

1. This conversation designs `library`, ahead of the remaining launch fixes and slice 8's setup work ("1").
2. Members organize with playlists and favorites, not personal shelves ("2 for now"). Any way of categorizing must
   reach music apps, so genre is the category.
3. Genres come from a short shared list, filled in automatically ("1 looks good").
4. The list describes music in general, not his collection: "The list should represent music in general rather than
   just my list. Perhaps we should give admins a more complete list to chose from?"
5. The admin gets the complete list "With defaults selected. And they can change the short list, and add new genres as
   well if they like."
6. "include smart playlists in this design."

## The design as played back

Geoff has not yet confirmed or corrected this playback. The question put to him was "Is anything here wrong or
missing?" Items marked (call) are Claude's proposals.

**Library** becomes the web app's front page (call). It shows covers in a grid or a compact list, with search and
filters for genre, decade, who added it, and favorites. It has no typed query language and no saved views, since smart
playlists do that job (call). Choosing an artist shows their photo and their albums.

**The album page** shows the large sleeve, the track list, the genres, who added it, and their note. It has stars, and
"Add to playlist" for the whole album or chosen songs. It carries the buy links, the artist's site, the supporters, and
"I bought this" that BACKLOG #329 and #332 already rule.

**Playlists** are built with the library beside them: search or browse, add songs or albums, and drag to reorder, with
a keyboard and phone path for each (call). A playlist is private, visible to every member, or open to named editors, as
record 0092 has it. The shipped Playlists page only sets editors, and its copy sends members to a music app to make
one, so that copy changes.

**Smart playlists** fill themselves from rules on genre, year, date added, who added it, favorites, and plays. A shared
one reads the favorites and plays of whoever opens it, as the streamer spec's "Smart playlists" has it. Music apps show
one as read-only.

**Genres**

- dubplate gives each album one to three broad genres, the main one first, from MusicBrainz and then the file's tag.
  The narrow genre stays on the album page.
- The member who added the album, or an admin, can change its genres. dubplate never changes them after that.
- An admin can set the genres of several albums at once.
- An admin sees the complete list with the defaults ticked, ticks or unticks to change the short list, and can type a
  new name. Adding offers to move the albums whose narrow genre matches, except any set by hand. Renaming and merging
  carry albums and smart playlists along. Removing asks where they go.
- Members see only genres that have music in them, on the web and in music apps.
- The proposed defaults: African, Alternative & Indie, Asian, Blues, Children's, Classical, Comedy & Spoken Word,
  Country, Easy Listening, Electronic, Experimental, Folk, Funk & Soul, Gospel & Christian, Hip-Hop, Jazz, Latin &
  Caribbean, Metal, Pop, Punk, R&B, Reggae & Ska, Rock, Singer-Songwriter, Soundtrack, World.

**Left out:** playing music on the web, and the collection pages of #334, #90, and #190, which get a separate design
(call).

**Specs:** one set of mockups and two specs (call). The first covers the library, albums, and genres, and the second
covers playlists.

## Evidence

- The web player is on the streamer spec's list for after launch (`docs/specs/2026-09-07-streamer-2-0-design.md:238-246`).
- The server already answers `getGenres`, `getSongsByGenre`, and `byGenre` from `tracks.genre`, which holds the file's
  first genre tag (`internal/catalog/admit.go:77`). `internal/engine/musicbrainz/client.go:39-43` already requests
  `genres` and `tags`.
- A count over `~/Music` on 2026-12-22: 99 album folders, 74 with a genre tag, in 30 spellings. All 99 carry a
  MusicBrainz release group id.
- A random 42 of those release groups, asked of MusicBrainz: 13 requests failed. Of the 29 answered, 19 had album
  genres (28 distinct among each album's top three), 3 had artist genres only, and 7 had none.
- beets' genre tree has 21 broad families over a file of 801 lines, under the MIT license
  (<https://github.com/beetbox/beets/blob/master/beetsplug/lastgenre/genres-tree.yaml>). "About 750 narrower genres" is
  an estimate from that length. beets' folding of narrow genres into broad ones is off by default.
- A Symfonium forum thread reports that it shows only an album's first genre, and another that it drops a genre whose
  name holds a comma. No default name holds a comma or a slash.
- `docs/research/2026-09-24-library-filtering-prior-art.md` drew the filters for a much larger library than this one.
- Smart playlists were ruled into 0.8 on 2026-09-24 (`IDEAS.md`, "Promoted"), and no spec has taken them.

Not checked: the license on MusicBrainz's genre data, and Discogs' list of broad genres, whose page refused the fetch.

## What comes next

1. Get Geoff's answer to the playback, then build the mockups he was told would come next: the library, an album,
   building a playlist, smart playlist rules, and the admin's genre list.
2. Settle the mockups with him, then run the second Fable read before the spec writer is briefed. His instruction was
   two reader calls in all, `general-purpose` on `fable` at high, told to edit, create, and commit nothing. The first is
   spent. Usage was read once, at 12 percent for Fable, so the model stays Fable. Make no other reader call.
3. Write the two specs.

## What the first read found

**The decision-queue draft** (`docs/specs/2026-12-21-decision-queue.md` on branch
`worktree-agent-ac9ef4aa781d93479`) needs a refresh before Geoff is asked to approve it. Claude told him it would make
the refresh and bring the approval as a separate question.

- PR #175 made `move` in `internal/intake/submission.go` drop held tags on a terminal state and release held marks, so
  the new `asked` state must be read against it.
- PR #174 set the `single-home.ts` ceilings for arbitrary flow classes to 0, so `COMPOSITION.md:31`'s
  `flow [--flow-space:.5rem]` must become the named space.
- Counts and line cites from `476198ea` are out of date, among them the record count (92, now 94).
- `internal/queue/**` must join the Ask-only list before `queue-schema` launches, a workstation change.
- Mockup call 16, that members see which admin decided, is still Geoff's to answer.
- Its start conditions 1 and 2 are now met: member-state and launch-hardening have both merged in full.

**Still open for Geoff**

- Whether slice 8's `init`, `upgrade`, and arm64 builds stay in 0.8. He put them there on 2026-09-24. The orpheus launch
  uses `deploy.sh` and does not need them.
- Orpheus's disk: 38.99 GB free against a 43.5 GB library, before lossy copies (#435). No copy policy closes that gap.
  He has been told it needs a household-it session.

**Findings to file in BACKLOG.** The merged pull requests' "Findings outside the task" and "For Geoff" sections hold
them: #160 to #163, #165, #167 to #169, and #172 to #181. The ones rated Medium are a request answered after sign-out
restoring the session (#176, #178), one caller holding all 64 cover-sizing places (#177), serve being the process
killed under memory pressure (#169), and stale apps spending the address limit plus a username check that tells members
apart (#173). Items whose fixes have merged can close: #351, #370, #385, #391, #392, #395 to #402, and #405.
