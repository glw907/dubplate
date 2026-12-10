# Uploader brainstorm hand-off, 2026-12-09

This note carries the 2026-12-09 brainstorm on `intake`'s web half into a fresh brainstorm. It holds what Geoff
ruled, what the design is so far, the evidence behind it, and what is still open. The mockup it describes is
`docs/research/2026-12-09-uploader-mockup/`; its README says how to open it.

The next brainstorm starts here rather than from scratch. Geoff's goal for it is an integrated spec: the upload page
together with artist photos, with "an interface that fully considers this issue."

## The goal, in Geoff's words

- "I'd like to finish the intake work, this time focusing on the web interface, which will need effective design and
  prototyping."
- "This is a key part of the interface, so it should look great and be highly usable."
- "There are plenty of similar upload interfaces to study for this one."
- On artist photos: "Aren't the two designs related?" and then "I think we need an integrated spec with an interface
  that fully considers this issue."

## What Geoff ruled

1. **The page's contents stay as the October design lists them.** Asked whether that list was open, Geoff picked
   "keep the list; prototype the order, layout, and wording" ("That works. I'll need to see a full mockup."). The
   list is `docs/specs/2026-10-10-rung-7-intake-design.md`, "The uploader page" (`:855-887`).
2. **One page, with the uploads listed under the drop area.** Geoff picked this over a step-by-step flow per album
   and over two tabs. Each upload is a row that moves through its stages in place, and "Your uploads" is that same
   list.
3. **The album picture is a small square, and the record goes home.** On the round 1 options (`sleeves.html`):
   "The record goes home is definitely fun" and "The small square version is nicely balanced." The design combines
   them: a 56 px square sleeve whose record peeks out and slides home as the upload moves through its stages.
4. **Round 2 of the row stands.** On `card-v2.html`: "This looks great." Geoff then asked for the wording to be
   polished "so it matches the quality of the visual design", which `copy.js` and `copy.html` now hold. He hasn't
   reviewed the polished copy yet.
5. **Survey is out for dubplate.** "Survey is not a useful skill in this context," then "In fact, Survey is probably
   counter-productive." The visual identity spec (`docs/specs/2026-09-24-visual-identity-design.md`) and prior art
   govern dubplate's UI. This belongs as a line in `.claude/rules/web.md`, which the spec should carry.
6. **Artist photos join this work.** See "Artist photos" below.

## The design so far

### The page

The title is "Add music", then one line on what the library takes and a dashed drop target. On a computer the
target offers "Choose files" and "Choose a folder"; on an iPhone or iPad it offers "Choose from Files", the hint for
picking several files, and "What can I upload?". The picker is the operating system's own; the page sets only the
accept list, by extension (`.flac,.zip`), because `audio/*` greys FLAC out on iOS
(`docs/research/2026-08-31-ipados-picker-facts.md`).

After a drop or a pick, a "Ready to upload" panel lists each album (each folder or .zip is one album; loose files
are one album). Each row picks "An album" or "Separate tracks" and can take a different source. The source question
comes once for the batch, with the group-scale spec's seven answers verbatim
(`docs/specs/2026-09-25-group-scale-principles-design.md`, "The source question"). "Add as unlisted music
instead" opens the names form before upload.

"Your uploads" follows: one line for the whole batch ("Uploading 3 albums, 282 of 1,149 MB"), a summary box
linking to any upload that needs the member (the UK government's error-summary pattern), the list of rows, an
"Earlier" fold for finished uploads, and the "Keep my screen on while uploading" switch where Wake Lock exists.

### One row

A row is the small sleeve, the artist and album (wrapping to two lines, never cut off), one status line, and a thin
bar: real progress while uploading, a striped bar while the server checks or looks the album up. The record's
position carries the stage: well out while uploading, a third of the way in at each later stage, home once
matched. It moves only when the stage changes, and not at all under reduced motion.

A row that needs the member opens in place, with a colored edge (warning or error ink), one primary action, and a
second choice. Cancel sits at the row's right; on a narrow row it becomes a × named "Cancel this upload". The row
layout uses container queries, so it reflows by its own width.

| Server state | Status line | What opens | Record |
| --- | --- | --- | --- |
| `uploading` | Uploading, 212 of 380 MB | nothing; Cancel | out |
| held at the session cap (client) | Waiting its turn | nothing; Cancel | out |
| connection dropped (client) | Stopped, nothing lost | Resume | out |
| page closed mid-upload (client) | Paused when the page closed | Pick the files | out |
| `checking` | Checking the files | nothing | a third in |
| `check-unfinished` | The check didn't finish | Check again; Cancel the upload | a third in |
| `matching` | Looking up the album | nothing | two thirds in |
| `match-unavailable` | Can't look up albums right now | Look it up again; Cancel the upload | two thirds in |
| a `stalled` event | Taking longer than usual | a line saying nothing needs doing | as its state |
| `pushed-back` | Not found on MusicBrainz | Add as unlisted music; "It's a published album" opens the other fixes | two thirds in |
| `accepted` | Matched. It's on its way into the library. | nothing | home |
| `accepted`, unlisted | On its way into Unlisted music | nothing | home |
| `rejected` | 2 of 8 tracks are below CD quality | the reason; Show the 8 tracks; Dismiss | as its stage |
| `cancelled`, `expired` | (in Earlier) | nothing | not shown |

A refused upload stays at the top until the member dismisses it; Dismiss is kept in the browser, since it changes
nothing on the server.

### The no-cover sleeve

An album with no cover gets the identity spec's dense-list sleeve: a stone (`base-300`) square showing the record's
cream label through a centered hole. The handwritten title of the spec's large die-cut sleeve is illegible at 56 px,
so the small sleeve leaves it out.

## The copy

`copy.js` is the deck; `copy.html` lists every string with its source (contract, the 2026-09-01 copy contract,
a redraft of it, or new) and the reason it reads as it does. The register is the Microsoft style for end users,
which the identity spec names (W1.2), with no puns (identity ruling 4). The rules the rewrite followed:

- One verb carries from button to status: "Upload" and "Uploading", "Look it up again" and "Looking up the album".
- A button says what it does: "Resume" (the upload carries on), "Check again", "Pick the files", "Sign in again".
- Reassurance sits in the status line itself: "Stopped, nothing lost", "Your album arrived safely".
- "MusicBrainz" appears only on the not-found row, with one plain line on what it is (W8.2).
- Contract strings stay verbatim: the reject reasons (record 0037) and the seven source answers.

The rewrite also corrected three claims the older copy made:

- "the library finds a cover" is gone, because nothing in the design fetches a missing cover.
- "The admin gets notified" is gone from the slow-going line, because a stall mails only when the server can send
  mail.
- The duplicate reason's next step, "Search the library to find it.", names a search that isn't there at launch.
  It is a contract string, so its redraft joins #83's list.

## Server gaps

Checked against `internal/ops/submissions.go`. The page needs these, and none exists today:

1. **Names on every upload.** Neither `SubmissionSummary` nor `GetSubmissionResponse` carries an artist or album, so
   no row can title itself.
2. **The unlisted route at upload.** `CreateSubmissionRequest` takes no route and no names, so today only a
   pushed-back album can go unlisted.
3. **Each separate track's names.** Nothing carries a per-track artist and title (#84's `entered_artist`,
   `entered_title`), so separate tracks can't go in at all.
4. **Covers.** Nothing serves an album's picture. The recommendation below adds that route.

The probe stores the top candidate on a push-back, but the page no longer shows it, so it needs no field.

## Recommendations Geoff hasn't ruled on

1. **The identity spec's three open items** (`:370-391`): the mark and wordmark on phones, tinted alerts rather than
   solid red, and the record's slide as the page's one animation. The viewer's switches show the first two.
2. **Covers come from inside the files, with the server as the source.** Most rips and store downloads carry the
   cover inside the FLAC files or the zip, so loose images alone leave most sleeves stone-grey. The server already
   reads the picture during the check, so serving it gives every device the same cover, survives a reload, and is
   the route the catalog needs anyway. While an album uploads, the browser can show its cover early from a loose
   image or the first FLAC file's picture block; both are small reads, inside the iPhone memory limit. A zip's cover
   appears after the check.
3. **All three server additions go in this spec.**

## Artist photos

Backlog #187 holds artist photos, placed for the 0.8 launch. Geoff's rulings there: sources dubplate can reach
through an API only (MusicBrainz, Wikidata and Commons, Discogs with a token, Deezer, the Spotify Web API, the Apple
Music API), and an owner can supply a photo by hand when no source has one. The pavilion version is
`~/Projects/workstation/docs/specs/2026-11-24-artist-photos-design.md`: its source order and probe counts, its
fallback to one of the artist's album covers, and its checks on a fetched file are the starting data. The Discogs
token is in the age store and Proton Pass as "Discogs token (music library)".

How the two designs meet, as the brainstorm played it back:

- **The trigger is the match.** An `accepted` match carries the release, and with it each artist's MusicBrainz ID.
  "New" means dubplate holds no photo for that ID, so the fill needn't wait for the catalog.
- **One image store and one route** serve album covers and artist photos, under the same checks.
- **One MusicBrainz allowance.** The client is paced at one request a second (`internal/engine/musicbrainz`); a
  member's match lookup goes first and photo lookups yield.

The interface the brainstorm proposed, not yet shown or ruled:

- A matched row says when an artist is new to the library and shows the photo once found.
- A compilation's row counts its new artists and the photos found, and lists the rest (compilation track artists
  were the main gap on pavilion).
- With no photo anywhere, an artist falls back to one of their album covers, and someone can add a real photo.
- A name-matched photo can be wrong, so there is a way to say "not this person".
- Unlisted music has no MusicBrainz IDs, so its artists only get a cover or a photo added by hand.

The open question when the brainstorm paused: who may add or replace an artist's photo. The options were any
member; the uploading member for the artists their upload brought in, and admins for everyone (recommended); or
admins only.

## Prior art

Studied on 2026-12-09, by screenshots of the live demos and the design systems' own pages:

| Source | Finding |
| --- | --- |
| [Uppy](https://uppy.io/examples/) | A compact row: a 50 px thumbnail (the real image, else a typed icon), the name, the size, one remove action; a separate processing state after the bytes; one overall status bar |
| [Ant Design Upload](https://ant.design/components/upload) | A row with a thumbnail, the name, a thin bar under it, and one delete action; an error turns the row red |
| [MOJ multi-file upload](https://design-patterns.service.justice.gov.uk/components/multi-file-upload/) | Each file a row with its progress; success and error marked by icon and color; several errors gathered in an error summary that links to each |
| [GOV.UK file upload](https://design-system.service.gov.uk/components/file-upload/) | Research found a drop zone must be bigger, always visible, and responsive to a drag |
| [Carbon file uploader](https://carbondesignsystem.com/components/file-uploader/usage/) | Per-file errors that say how to fix them; no modal for several files |
| [YouTube upload](https://support.google.com/youtube/answer/57407) | Checks run in the background, so a person can leave and return |
| [Bandcamp](https://get.bandcamp.help/en/articles/15263145-why-won-t-my-tracks-upload) | Errors sit on the track they concern; lossless only, filtered in the picker |

The common complaint across music uploaders is a silent "Processing" with no next step. The earlier research still
holds: `docs/research/2026-08-31-uploader-ux-practices.md`, `2026-08-31-uploader-prior-art.md`, and
`2026-09-01-uncertain-match-ux.md`.

## For the next brainstorm

- Read `docs/STATUS.md`, this note, the mockup's README, and the October design's uploader sections before the
  first message.
- Open with the artist-photo question above, then show the artist-photo interface in the mockup before writing it
  up: Geoff reviews design by seeing it.
- Reserve the collection picker's place. At 0.8 a member never picks a collection: matched albums go into
  "Library", and "Unlisted music" is reached only through the unlisted route (the October design, `:671-706`). The
  picker stays hidden while one collection is pickable (W7.19). 14b, the first operation that can make a second
  pickable collection, brings a member's default collection and a per-upload override. Its natural place is the
  "Ready to upload" panel, as one answer for the batch with a per-album override, like the source question. Show
  where it goes in the mockup so 14b adds it without a redesign.
- Launch with `claude-as brainstorm`, which consults the advisor twice: before recommending an approach, and before
  briefing the spec writer.

## Rulings from the second session, 2026-12-09

The second brainstorm, launched with `claude-as brainstorm`, took the open questions above. Geoff's rulings, in the
order he gave them:

1. **Who changes an artist's photo:** option 2. The member whose accepted upload first carried an artist may change
   that artist's photo, and admins may change any. The same member may change their album's cover.
2. **One shared picture.** "yes, one shared photo per artist." Every member sees the same photo and the same cover. A
   member's own choice in a personal library is wanted later ("a user should be able to have their preferred art for
   their personal libary"); no 0.8 milestone makes a personal library, so it joins the streamer spec's forward-hook
   list (record 0047).
3. **Sources.** An admin adds Spotify or Apple with their own account; TIDAL was looked at and joins as optional;
   Amazon is out (closed beta). Geoff then picked "3": dubplate keeps pictures from every source, and following
   each source's terms is the operator's call, with "a license note to the admin interface for each art source"
   ("In general, dubplate's users will have purchased the music"). Evidence: `2026-12-09-picture-sources.md`.
4. **An admin-set order with fallbacks**, "for both album and artist art", one order per kind.
5. **Album covers work like artist photos** ("I think so"): every enabled source, the admin's order, and the uploader
   may pick another.
6. **The Jellyfin model** ("yes"): walk the order at match time and keep the first picture found; the picker searches
   every enabled source live, through the server, when a member opens it, and keeps only the picture picked.
7. **The source question** is picture tiles (after a select, a button group, and a sentence were shown), one column
   on a phone and two from tablet width, with short labels: Paid download, Free download, My CD, My vinyl or tape,
   My recording, A gift, Other. "This will probably mean massaging the text." The stored answers stay the seven of
   the group-scale spec; only the labels change.
8. **The identity spec's open items:** "yes, go with all three": the phone header keeps the mark and the wordmark
   (revisit when navigation arrives), alerts are tinted panels with an error border, and the record's slide stays,
   at 300 ms, beside the theme cross-fade and the moving bar while the server checks; every animation stops under
   reduced motion.
9. **Composition.** Geoff found the first pass too tall and scattered ("we're not making effective use of all the UI
   options of our local css libary"). `2026-12-09-uploader-mockup/COMPOSITION.md` rules the rework, and a felt-only
   polish round followed.
10. **Input fill.** Text fields, selects, and the file input take a fill one step lighter than the page. After 1.15:1
    looked too bright ("C seems aggressively bright"), Geoff picked B: 1.11:1 by day and 1.23:1 at night ("yes, lock
    in B"), an even step against the row panel's darker one. Choice answers stay on the page color.
11. **Coherence rules.** "Artistic coherence and good designs should rule the day," since "we're setting interface
    rules that will be used throughout." `COMPOSITION.md` "The control system" and `controls.html` hold the rules.
12. **The source answers sit in one frame** ("The one-frame group seems better"): one 2px keyline frame, hairlines
    between the answers, the chosen answer tinted with a check. It replaces the separate tiles of item 7.

The copy review's flags that need Geoff's ruling, held for the spec: "FLAC" in the page intro (W8.2 allows it only in
reject reasons), the contract reason "This FLAC is…" under a count, and "Download this album as FLAC" for a member
who ripped a CD or a record. The last two join #83's redraft list.
