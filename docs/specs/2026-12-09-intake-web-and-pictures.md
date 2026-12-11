# Spec: intake's web half and pictures

Status: approved. Geoff approved it on 2026-12-10 ("You can update the spec, and then we're gtg.").

## Intent

Geoff, on 2026-12-09: "I'd like to finish the intake work, this time focusing on the web interface, which will need
effective design and prototyping." "This is a key part of the interface, so it should look great and be highly
usable." On artist photos beside the upload page: "I think we need an integrated spec with an interface that fully
considers this issue." On the controls: "Artistic coherence and good designs should rule the day," because "we're
setting interface rules that will be used throughout." Code is read at master `8bafbe7d`, and the mockup at `9e1762f5`. Evidence, probes, fixture
bodies, and the nine proposed records are in `docs/research/2026-12-09-intake-web-and-pictures-research.md`
(`research`).

Goals: a member uploads music on one page and sees each upload's state; each album gets a cover and each artist a
photo from the sources an admin orders; the member who brought an artist in, or an admin, changes a picture in the
row; an admin orders the sources on "Covers and photos". The spec closes milestone `intake` (BACKLOG, "Milestones",
item 1) and takes #187.

Non-goals: serving pictures to Subsonic player apps (`playback`); the "not this person" report (`queue`'s report a
problem); folder-admit and the catalog writing covers into files (`catalog`); personal libraries; any page scrape;
Amazon; the collection picker (14b); TIDAL, deferred to the backlog item under "Backlog sweep"; Apple
Music, dropped, since its terms allow artwork only with Apple Music playback (Geoff: "yes on dropping apple").

The work fails, even green, if a page differs from its mockup scene in structure, the server fetches a URL that a
client or a database supplied, a picture's bytes reach a member as received, a member changes a picture they have no
right to, or two side-by-side tasks edit one file. Must-nevers: no test calls a live service, and no session does but `spotify`'s one recorded probe; no task
edits `BACKLOG.md`, `BACKLOG-ARCHIVE.md`, `docs/STATUS.md`, `.claude/**`, or the frozen October design
(`docs/specs/2026-10-10-rung-7-intake-design.md`, `design`); member strings come word for word from the mockup's
`copy.js` (`deck`), and a string this spec adds is listed under "Calls Claude made".

`mockup` is `docs/research/2026-12-09-uploader-mockup/`: `COMPOSITION.md` rules composition and the control system,
`controls.html` is the control specimen, and `app.html?scene=<name>` renders each scene. Its README says how to serve
it on port 8742.

## Approaches

1. Roots side by side, with the web built against the wire tables below and intercepted operations: the pick, since
   Geoff runs the chain overnight and every code task is an Ask merge.
2. One serial chain, server then web: declined, since one task would build a night.
3. Covers from the uploaded files only and photos by hand, the plainest (Navidrome's `embedded` default): declined
   by hand-off rulings 3 to 6.

## When it goes wrong

While matches keep the MusicBrainz client busy, the background lane takes one turn in five (record 0067): a probe's
104 seconds of requests stretch to 130, which with one 31-second backoff run stays under its 180-second deadline,
and a 14-artist compilation still gets its lookups in about 70 seconds. An outage holds the picture fill and never
the upload.

A source that fails (a timeout, a transport error, a 5xx, or a 429) is not a source with no image. A walk that kept
no picture and met a failure tries again after 1 minute, 5 minutes, 30 minutes, 2 hours, 12 hours, and then every 24
hours, eight tries in all; the row shows the no-cover sleeve or the album-cover fallback meanwhile, and after the
eighth it rests until a re-walk. Only a walk in which every enabled source answered cleanly is final. A row at
`none` or `fallback` is walked again when an admin reorders the sources or turns one on. The fetcher sends each
host at most one request a second, which throttles a backfill after a deploy. The picker is the member's retry.
An image is refused past 10 MB,
10,000 px a side, or 40 megapixels, and one image is decoded at a time across the whole process, which bounds the transient memory near 160 MB. The picker's candidates live in memory, at most 64 MB for 15 minutes. Nothing new runs outside `dubplate-server`
on orpheus. Pictures sit under the state directory, and `picture-backup` carries them to the backup remote
(record 0062). It never carries a token: after a disaster restore an admin enters each token again on the page,
and until then its source is passed over and doctor names it.

Spend: no measured share per task exists, and no task runs on Fable. Geoff's session reads `claude -p "/usage"`
before the first launch, and the chain stops at 95 percent (Geoff, 2026-12-09: "we're almost at the end of the week, so you can push past 85%").

## Sources

| Claim | Label and source |
| --- | --- |
| Each source's terms, and TIDAL's API facts | documented, quoted with URLs in `docs/research/2026-12-09-picture-sources.md` |
| The Cover Art Archive, Wikidata and Commons, Deezer, and Discogs answer as the adapters expect | probe: `research`, "Probes run on 2026-12-09" |
| A package no `main` reaches fails the gate | probe: `research`, the deadcode row; record 0050 |
| `DecodeConfig` reads headers only; `MaxBytesReader`; `webp` has no encoder; a `Scaler` is safe for concurrent use | documented: `go doc`, quoted in `research` |
| Jellyfin walks an ordered fetcher list and offers a live picker; Navidrome orders sources and has none | documented: `docs/research/2026-12-09-picture-sources.md`, "Prior art" |
| The one-frame choice group, the field fill, and each state recipe | source: `mockup/COMPOSITION.md`, "The control system"; hand-off rulings 8 to 12 |
| tus resume through `uploadUrl`, a HEAD before a create | source: `design:421-434`, read from tus-js-client 4.3.1 |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| Geoff merges each stop in the order `Stops:` gives | `building-from-specs` "Chains"; the server-half spec ran the same way |
| A page task can prove each state by intercepting an operation in the rendered harness | `dubplate-build` "Fixture states"; `web/scripts/rendered/run.ts:1-23` |
| A background lane fits the client's one limiter, the least proven | `research`, the `rate` quote; `client.go:93-106`; `artist-rows` goes first among its peers |
| The four overnight roots share no file | block O |
| An accepted album's audio and extras stay staged | `internal/intake/cleanup.go:137-145` |

## Files

| Search | Hits and verdicts |
| --- | --- |
| The old source wording, outside the mockup and hand-off | no code, test, or record binds it; the group-scale spec `:514-520` is `spec-amendments`' |
| A scratch copy with an empty migration 0008, then the store, command, backup, intake, settings, and ops tests | 48 store tests fail across `schema_test.go`, `intake_schema_test.go`, `open_test.go`, `restore_test.go`, `swap_test.go`, `snapshot_test.go`, `respell_test.go`, `inspect_test.go`, and `owners_test.go`, with a missing `testdata/fixtures/0008_pictures.sql`; `olderstore_test.go` and `serve_store_test.go` fail in the command. So only `picture-store` adds a migration overnight |
| Scratch copies with settings registered from `internal/pictures` | a sensitive setting fails `marks_test.go`; a plain one fails nothing, and the four picture settings are plain |
| `claude-show-merge --ask-only glw907/dubplate` | 28 globs; every rendered row sits in `cmd/dubplate-server/rendered_test.go`, so only `spec-amendments` is Show |
| `grep -rn 'AddSetting(' internal cmd` | no list or free-form setting exists; `picture-settings` adds the list kind |
| `bash scripts/check-state-dir.sh` | holds `deploy.sh`, the serve unit, and the template to one list of state leaves, so `picture-store` adds `pictures` to all of them at once |

## Commands against the denials log

Refusals, 2026-11-09 to 2026-12-09, hit scripted Go rewrites, `git reset --hard`, a tarball download, and
`go run <pkg>@<version>`. Tasks use the Edit tool, never reset, and download nothing but `go get
golang.org/x/image@v0.49.0` in `picture-store` and what `dependency-sweep`'s skill runs. No task needs `curl`: the
fixture bodies are in `research`.

## Prior art and hooks

| Entry | Verdict |
| --- | --- |
| Jellyfin's image fetchers | adopt: an ordered walk that keeps the first hit, and a live picker (record 0069) |
| Navidrome's `CoverArtPriority` | adopt its file order, `cover.*`, `folder.*`, `front.*`, then embedded, for the `files` source; decline having no picker |
| Picard's cover providers | adopt: the Cover Art Archive first |
| pavilion's artist fill | adopt its magic-byte and 10 MB rules and the album-cover fallback; decline its page scrapes and its name matching |
| `golang.org/x/image` v0.49.0 | adopt for WebP decode and scaling, as the streamer spec's "Art" names it (record 0063) |
| tus-js-client 4.3.1 | keep; `dependency-sweep` records the 5.0 verdict (#8) |
| GOV.UK's error summary; Uppy's row | adopt, as the hand-off's prior-art table records |
| OpenSubsonic `getCoverArt`, gonic, taglib, goose, chromaprint | not consulted: no streaming, tag-write, or schema-runner change |

`picture-store` builds forward hook 3's content-addressed store, and the catalog still owes the hash on the album
row. `spec-amendments` adds hook 25, the chosen cover written into the files members download (`catalog`), and hook
26, a member's own picture in a personal library (no 0.8 milestone). Every other task is neutral, hooks 23 and 24
included: all Go is portable, and no task adds a platform-specific file.

The pages are static routes with no server file (record 0052). Both picture routes answer GET and change nothing,
and the four operations are POSTs behind the origin check (record 0057). A source's
token is a file the server owns under its state directory, saved from the admin page, and it is never in the store
or a backup (records 0061 and 0070).

## The wire

Every name is snake_case (record 0040), and every operation is one POST (record 0053).

| Piece | Rule |
| --- | --- |
| `create_submission` gains | `route` (`""` or `"unlisted"`, albums only; tracks always take the unlisted route); `entered_artist`, `entered_album`, `entered_year`, required on the unlisted route under `route_unlisted`'s rules (`internal/intake/service.go:188-215`) and optional otherwise; `files[].entered_artist` and `files[].entered_title`, required on every file of a `track` submission |
| An entered name | non-empty where required, at most 512 bytes, and no control character (Unicode `Cc`) or bidi control (U+061C, U+200E, U+200F, U+202A to U+202E, U+2066 to U+2069), which closes #220 for `route_unlisted` too |
| `SubmissionSummary`, `GetSubmissionResponse` gain | `artist`, `album`, `route`; `SubmissionFile` gains `entered_artist`, `entered_title` |
| `artist` and `album` | the release's names, which the probe stores in `match_candidate` as `artist` and `album`, when `mb_release_id` is set; otherwise `entered_artist` and `entered_album`, which the probe fills from the files' tags only when empty (record 0065) |
| `get_submission_pictures` | member; takes `submission_id`; answers `cover` and `artists[]`, each with `state` (`looking`, `found`, `fallback`, `none`), `hash`, `source`, `credit`, `license`, `source_url`, and `can_change`; an artist adds `artist_id`, `name`, and `new` (this submission first carried it) |
| `upload_picture` | member; `kind` (`cover` or `photo`), `submission_id` or `artist_id`, `image` (base64); body cap 14 MiB; at least 500 x 500 px |
| `search_pictures` | member; `kind`, the target, and one `source`; answers `candidates[]` with `candidate_id`, `width`, `height`, `credit`, `license`, `in_use`. The page posts once a source, so results show as each answers |
| `set_picture` | member; the target and a `candidate_id` from that member's own search |
| `GET <prefix>/pictures/<sha256>.jpg` | members; `image/jpeg`, `Cache-Control: private, max-age=31536000, immutable`, an `ETag`, `Content-Security-Policy: default-src 'none'; sandbox`, `Cross-Origin-Resource-Policy: same-origin`; a signed-out or unknown request is the shell's 404; any method but GET or HEAD is 405 |
| `GET <prefix>/pictures/candidates/<candidate_id>.jpg` | the member who searched; `Cache-Control: no-store`; otherwise as above |
| Who may change | an admin, any picture; a member, the cover or photo whose row names them (record 0066). Another member's submission answers `not_found`; an artist they may not change answers `forbidden` |

| Privileged field | Channels that may set it |
| --- | --- |
| `entered_*` | `create_submission` and `route_unlisted`, by the uploader; the probe, when empty |
| `covers.user_id` and `artist_photos.user_id`, with each row's `submission_id` | the fill, from the submission's own row, in accepted order |
| a cover's or photo's picture | the walk; `upload_picture` and `set_picture`, by a holder of the right |
| a picture setting | `set_setting`, by an admin; the environment's seed |
| a source's token | `set_source_token` and `clear_source_token`, by an admin with a fresh sign-in |

| Row | Key |
| --- | --- |
| A matched album's cover | the MusicBrainz release id, so two uploads of one release, or one release in two collections, show one cover. The catalog's album is a release id within a collection (streamer spec `:461`), and each such album takes this row's hash (hook 3) |
| An unlisted album's cover | its submission, which the catalog's album with no release id follows |
| A matched artist's photo | the MusicBrainz artist id |
| An unlisted artist's photo | its submission and entered name; no row is shared across uploads, and its uploader holds the right |

| Deck string | The spec's text |
| --- | --- |
| `as_remove_token`, new | "Remove token", on a setup page whose source has one saved |
| A value of the wrong shape that isn't the dots | the field's own hint, shown as its error |
| `su_connected` for another service | the same sentence with that service's name |
| `su_*`, `as_set_up_link`, `as_change_link`, `as_connected`, `t_deezer`, `t_spotify` | word for word from the `deck`, which Geoff saw rendered |
| `as_set_up`, `as_change_token`, `as_token_saved`, `as_app_saved`, `as_change_app`, `t_tidal`, `t_apple` | dropped: the setup pages replace the first three |
| `intro` | "The library keeps <b>lossless FLAC</b>, CD quality or better. Upload whole albums as a folder, a .zip, or the files themselves, up to <b>4 GB</b> each. The library finds a cover for each album." |

| Source | Kinds | Hosts the fetcher allows | Needs | Starts |
| --- | --- | --- | --- | --- |
| `files` | cover | none | nothing | on |
| `cover_art_archive` | cover | `coverartarchive.org`, `archive.org` and its subdomains | nothing | on |
| `wikimedia_commons` | photo | `www.wikidata.org`, `commons.wikimedia.org`, `upload.wikimedia.org` | nothing | on |
| `discogs` | cover, photo | `api.discogs.com`, `i.discogs.com` | a token saved on the page | off |
| `deezer` | cover, photo | `api.deezer.com`, `cdn-images.dzcdn.net` | nothing | off |
| `spotify` | cover, photo | `accounts.spotify.com`, `api.spotify.com`, `i.scdn.co` | a client ID and a client secret saved on its setup page | off |

| Setting (`internal/pictures/config.go`) | Kind and default |
| --- | --- |
| `DUBPLATE_PICTURES_COVER_ORDER` | list; `cover_art_archive,files,discogs,deezer`, and `spotify` after `deezer` once its task merges; a name the value omits ranks after it, in this order. Every picture setting applies at the next operation |
| `DUBPLATE_PICTURES_PHOTO_ORDER` | list; `wikimedia_commons,discogs,deezer`, then `spotify` likewise |
| `DUBPLATE_PICTURES_COVER_SOURCES` | list; the sources turned on; `cover_art_archive,files` |
| `DUBPLATE_PICTURES_PHOTO_SOURCES` | list; `wikimedia_commons` |
| A source's token | not a setting: the file `/var/lib/dubplate/tokens/<source>`, mode 0600 in a 0700 leaf, written through `internal/atomicfile` by `internal/tokens`. It holds the source's named values: `token` for Discogs (40 letters and digits), `client_id` and `client_secret` for Spotify (32 hexadecimal characters each). It is in no settings row, store snapshot, or backup |
| `list_source_tokens` | admin; answers `fresh`, whether the caller's sign-in passes the re-authentication gate now, and `tokens[]`, each `source` and `set`, for every source that takes a token |
| `set_source_token` | admin, behind the re-authentication gate (`internal/ops/admin/admin.go:87-101`); `source` and `values`. It is the one way to save, and it checks first: the server tries the values with the service (Discogs, `GET https://api.discogs.com/oauth/identity`; Spotify, a client-credentials token from `https://accounts.spotify.com/api/token`) and writes the file only on the service's yes. A wrong shape or a refusal answers `invalid_request`; a service that doesn't answer, `unavailable`; neither writes. It answers `source` and `set`. No separate check operation exists, so nothing is saved unchecked |
| `clear_source_token` | admin, behind the same gate; `source`; answers `source` and `set` |
| Every answer, error, log record, doctor row, and command's output | never carries a token's value |

| Image rule | Value |
| --- | --- |
| Accepted | JPEG, PNG, or WebP by magic bytes; at most 10 MB; each side at most 10,000 px; at most 40 megapixels, or too large to process within the 256 MiB decode budget (Geoff, 2026-12-11) |
| Stored | re-encoded JPEG, quality 90, the longer side at most 1,500 px, alpha flattened onto white |
| The decode gate | `picture-store`'s `normalize` holds the process's one decode slot, and the fill, `upload_picture`, and `search_pictures` all pass through it. A caller waits for the slot under its own context: the fill under the server's, and an operation under a 10-second deadline that `picture-ops` sets, past which it answers `unavailable` with the existing detail `busy` |
| A walked cover | the first with a shorter side of 1,000 px or more; failing that, the largest with 500 px or more |
| A walked photo | the first with a shorter side of 300 px or more |
| A member's upload | at least 500 x 500 px |

## Coverage

| Hand-off item | Where |
| --- | --- |
| Names on every upload; the unlisted route at create; each track's names | `intake-names` |
| The picture store and its route | `picture-store` |
| A member image upload; pictures on a row | `picture-ops` |
| The picker search | `picture-search` |
| The admin source settings and tokens | `picture-settings`, `source-tokens`, `covers-admin` |
| The setup pages | `spec-amendments` (the rule), `setup-pages` |
| Spotify | `spotify` |
| Pictures in the backup and the restore | `picture-backup` |
| Which submission first carried each artist; stored linked ids; the background lane | `artist-rows` |
| The walk in the admin's order; fixed hosts | `source-walk` |
| The Cover Art Archive | `source-walk`, so the fetcher has a caller a `main` reaches (record 0050) |
| Commons, Deezer, Discogs | one task each |
| Retries and the walk on a new plan | `walk-retry` |
| The identity spec's ruled changes; the short source labels | `spec-amendments`, then `control-system` |
| `RequireMember`, the landing, the styled 404 | `page-shells` |
| The page: before upload, sending, verdicts, pictures | `uploader-ready`, `uploader-sending`, `uploader-verdicts`, `uploader-pictures` |
| "Add to" (W7.19) | hidden; 14b adds it beside the source question |

## Backlog sweep

Scoped to `### intake`, #187, and the On touch items the files match. `check-backlog --due` prints that #219 and
#220 carry no date; nothing else is due.

| Item | Verdict |
| --- | --- |
| #187 | fold: the picture tasks |
| #84 | fold: `intake-names` (track names), `page-shells` (`RequireMember`), `uploader-sending` (AC 11's client halves) |
| #220 | fold, `intake-names` |
| #57 | fold: placeholders, the ghost, outline, and dash text, the outline hover, `label.input` in an alert, `root-absolute`'s `data:` case, and the phone gutter in `control-system`; the styled 404, the Continue link, the wordmark's target, and W12.4's `guarded-reachable` in `page-shells`; `file-input-present` in `uploader-ready`. Keep, reword: the masked sign-in line and the interstitial lockup (`launch`); Ruling 5's large sleeve and face (`library`); W4.10's 44 px tier and the other nine W12.4 rules |
| #58 | fold: the input shadow, the night keyline, and the mono utilities in `control-system`; picked photos at `web/src/lib/photos/` in `uploader-ready` |
| #85 | fold the phone header, alerts, and motion; keep, reword: the catalog line, list view, filtering, album page, and phone grid (`library`) |
| #83 | keep, reword: every PCF redraft stays, and its list gains the two contract reasons Geoff sent there: "This FLAC is…", which reads oddly under a count such as "2 of 8 tracks", and "Download this album as FLAC", which is wrong for a member who ripped a CD or a record. The page ships the `deck`'s strings, and where the `deck` and PCF differ, the `deck` wins |
| new, filed at approval, placement unplaced | "Picture source TIDAL is deferred (Geoff, 2026-12-10). It is one adapter file in `internal/pictures`, one name and its fields in `internal/tokens`' closed set, one name in the two source lists, and one setup page from the template, by `docs/specs/2026-12-09-intake-web-and-pictures.md`. Its task starts with a recorded live probe and needs the operator's developer app: get a client-credentials token from `https://auth.tidal.com/v1/oauth2/token`, then read `GET /albums?filter[barcodeId]=<barcode>` and `GET /artists/<id>/relationships/profileArt`. Open: whether registering an app is free. Apple Music is dropped: its terms allow artwork only with Apple Music playback. Evidence: `docs/research/2026-12-09-picture-sources.md`. #feature #pictures" |
| #152, #73 | fold: `page-shells`, `spec-amendments` |
| #8, #130, #132 | fold, `dependency-sweep`, which is record 0027's sweep for this milestone |
| #159's `Tunables` split, #219 | keep: neither is in a task's files |
| #150, #151, #153, #155, #18, #20, #79, #80, #82, #137, #211 to #215 | keep: refactors or rows of pages no task changes |

## Proposed records

| Record | Choice | Written by |
| --- | --- | --- |
| 0061 | A list setting holds an ordered closed set, and a source's token is a file the server owns, set from the web | `picture-settings` |
| 0062 | Pictures are content-addressed files under the state directory, in tables `internal/pictures` owns | `picture-store` |
| 0063 | Every stored picture is re-encoded by the server, with `golang.org/x/image` | `picture-store` |
| 0064 | Pictures are served outside the API and uploaded through it | `picture-store` |
| 0065 | Entered names are what a client supplied | `intake-names` |
| 0066 | The first accepted upload to carry an artist or a release may change its picture | `artist-rows` |
| 0067 | The MusicBrainz client has a background lane | `artist-rows` |
| 0068 | A picture source is a fixed-host adapter, and its terms are the operator's call | `source-walk` |
| 0069 | The library keeps the first picture found, one for everyone, and tries a failed source again | `source-walk` |
| 0070 | The admin works from the web app; the command line is the operator's, for install, deploy, and disaster restore | `spec-amendments` |

## Geoff's rulings, 2026-12-10

Geoff answered the batch "all as recommended", then ruled twice more on tokens: "We don't want to have external
dependencies like age.", and "We'll need a web-based way for the admin to manage the tokens", because "As a
general rule, we want to minimize an admin's interaction with the command line." Record 0070 holds that rule. On
the last update he said "You can update the spec, and then we're gtg."

| Question | Ruling |
| --- | --- |
| Tokens | a file under the state directory, saved and cleared on the admin page behind a fresh sign-in; never in the store or a backup |
| Picture bytes | `/var/lib/dubplate/pictures`, by record 0032, with a backup and restore leg |
| Source switches | ordinary settings: no fresh sign-in, no mail |
| TIDAL, Spotify, Apple Music | TIDAL deferred to the backlog; Apple Music dropped; Spotify back as a source, off until an admin turns it on, since Geoff made a Personal-tier app on 2026-12-10 and its probe answered |
| Directions | "Make sure our UI design has a thoughtful and consistant way to provide directions": every source that needs an account gets a page, "Set up <service>", by `COMPOSITION.md` "Setup pages" |
| Setup copy | the `su_*` strings and the new source notes come from the `deck` word for word; Geoff has seen them rendered |
| "FLAC" in the page intro | stays, as a recorded W8.2 exception; the two reject strings join #83 |
| The polished deck and the eight drafted refusal strings | Geoff reviews them at the uploader sitting, against the built pages; no task waits |
| Photo floors | 300 px on the shorter side for a walked photo; 500 x 500 for an upload |
| The source tasks' tier; the Cover Art Archive inside `source-walk` | Ask; accepted |
| W4.10's 44 px error tier | stays in #57 |

## Geoff's rulings, 2026-12-11

Geoff asked to "organize the remaining items in the chain so that it complete overnight", and answered two
questions. Asked whether the chain session may merge a task's pull request itself tonight when the review verdict is
accept, it has zero open findings and zero unmet items, CI is green, and the body has no `## For Geoff` section, he
chose "Yes, clean PRs merge". He kept the usage ceiling at 95 percent.

- The ruling covers the night of 2026-12-11 and the chain session launched for it. Each task stays `Tier: ask`.
- At a tick, a ready task (`references/chains.md` "A tick" step 3) whose body holds no `## For Geoff` and no
  `## Before merge` merges by `building-from-specs` "Merging" steps 2 to 5, with this ruling standing for
  Geoff's "Merge". Any other pull request waits for him, and its children wait with it.
- A conflicting pull request merges master into its branch only when `git merge-tree --write-tree` exits 0, and it
  merges after its gate and CI pass on the new head. Otherwise it waits for Geoff.
- `page-shells`, `artist-rows`, and `picture-backup` were stopped mid-task on 2026-12-11 with WIP commits pushed
  to `worktree-<name>`. Each relaunches under its own name, by `references/launching.md` "A send-back launch"
  step 4. Its goal tells it to fetch, run `git checkout -B worktree-<name> origin/worktree-<name>`, merge
  `origin/master`, finish the WIP commit's work, and push only to that branch. `page-shells` and `picture-backup`
  keep their draft pull requests, #57 and #58, and `artist-rows` opens one.

Asked how to get clean pull requests from the most tasks, Geoff chose three changes for tonight. He also ruled on
two questions the merged tasks left open. Each task session follows these rules, and its goal names this section.

- A product or taste call with no precedent goes under `## Decisions`, with the option taken, the option passed
  over, and what reversing it would undo. It no longer goes under `## For Geoff`, and Geoff reads these calls in
  the morning. A sign-in or data call is still flagged for him, as `building-from-specs` "In place of a question"
  says.
- A finding still open after the second read gets another fix and another read, for as many rounds as the time
  clause allows. It goes under `## For Geoff` only when the clause is reached.
- A finding that is already a `BACKLOG.md` item outside the task's goal goes under `## Findings outside the task`,
  with its number. Examples are #224 (invisible characters in a name) and #229 (credits from a pseudo-release).
- Large images (#226): the decode budget stays at 256 MiB, and the image rule adds "or too large to process".
  `picture-ops` gives the budget refusal a sentinel of its own, apart from `errTooManyPixels`, and words the
  refusal a member sees. `uploader-pictures` shows that wording. Geoff reviews the string with the drafted
  refusals at the uploader sitting.
- Library twins (#228): an album sent straight to "Unlisted music" is refused when the Library already holds it.
  `uploader-ready` adds that clause to `accept`, which uses the existing `reject.AlreadyInLibrary`, and proves it
  with a rendered row.
- `ChoiceGroup` (#232), a call Claude made: `uploader-ready` gives it an optional error prop and an optional hint
  prop, wired to `aria-describedby` and `aria-invalid`, for the required source question.

## Tasks

Stops: the first five tasks merged on 2026-12-10, and the rest build overnight from 2026-12-11 under the ruling above. At each tick a free slot goes to the first launchable task in this order, which puts the longest path first: `page-shells`, `artist-rows`, `picture-backup`, `source-tokens`; `uploader-ready`, `source-walk`, `setup-pages`, `covers-admin`, `picture-ops`; `uploader-sending`, `picture-search`, `walk-retry`, `spotify`, `discogs`, `deezer`, `wikimedia-commons`; `uploader-verdicts`, `uploader-pictures`; then `dependency-sweep`. Ready pull requests merge in the same order. A pull request held for Geoff holds its children, the rest of the chain goes on, and Geoff's uploader sitting follows `dependency-sweep`.

Where a child needs more of a stop than its parent, its parent is the last of those merges: `page-shells` and
`artist-rows` branch from a master that holds all of stop 1, `picture-search` from one that holds `picture-ops`, and
`uploader-pictures` from one that holds every picture operation. `covers-admin` branches from a master that holds `source-tokens`.

| Task | Tier | Parent | Minutes | Extra reviewers | Mockup scenes |
| --- | --- | --- | --- | --- | --- |
| `spec-amendments` | show | none | 40 | none | none |
| `control-system` | ask | `spec-amendments` | 80 | web-auth-security, svelte, daisyui-a11y, visual-verifier | `controls.html` |
| `intake-names` | ask | none | 90 | web-auth-security | none |
| `picture-settings` | ask | none | 50 | web-auth-security | none |
| `picture-store` | ask | none | 90 | web-auth-security | none |
| `page-shells` | ask | `picture-store` | 90 | web-auth-security, svelte, daisyui-a11y | `first-visit` (the title only) |
| `artist-rows` | ask | `picture-store` | 80 | web-auth-security | none |
| `picture-backup` | ask | `picture-store` | 80 | web-auth-security | none |
| `source-tokens` | ask | `picture-store` | 90 | web-auth-security | none |
| `uploader-ready` | ask | `page-shells` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | `first-visit`, `drag-over`, `wrong-files`, `before-upload`, `unlisted-at-selection`, `separate-tracks` |
| `covers-admin` | ask | `page-shells` | 70 | web-auth-security, svelte, daisyui-a11y, visual-verifier | `art-sources`, `art-sources-connected` |
| `setup-pages` | ask | `page-shells` | 85 | web-auth-security, svelte, daisyui-a11y, visual-verifier | `setup-spotify`, `setup-spotify-stale`, `setup-spotify-dots`, `setup-spotify-refused`, `setup-discogs` |
| `picture-ops` | ask | `artist-rows` | 85 | web-auth-security | none |
| `source-walk` | ask | `artist-rows` | 90 | web-auth-security | none |
| `uploader-sending` | ask | `uploader-ready` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | `batch-sending`, `trouble`, `resume`, `signed-out` |
| `picture-search` | ask | `source-walk` | 80 | web-auth-security | none |
| `walk-retry` | ask | `source-walk` | 70 | web-auth-security | none |
| `wikimedia-commons` | ask | `source-walk` | 55 | web-auth-security | none |
| `deezer` | ask | `source-walk` | 50 | web-auth-security | none |
| `discogs` | ask | `source-walk` | 55 | web-auth-security | none |
| `spotify` | ask | `source-walk` | 70 | web-auth-security | none |
| `uploader-verdicts` | ask | `uploader-sending` | 90 | web-auth-security, svelte, daisyui-a11y, visual-verifier | `checking-matching`, `matched`, `push-back`, `push-back-published`, `push-back-unlisted`, `rejected`, `history`, `every-state` |
| `uploader-pictures` | ask | `picture-search` | 85 | web-auth-security, svelte, daisyui-a11y, visual-verifier | `pic-finding`, `pic-found`, `pic-compilation`, `pic-unlisted`, `pick-photo`, `pick-cover`, `pick-none` |
| `dependency-sweep` | ask | `uploader-verdicts` | 60 | none | none |

`standards:diff-reviewer` reads every task, and a task with Go runs under `go-conventions`. Every Ask task builds on
Opus: test-first on its Go, with mutation proofs (`dubplate-build` "Conventions"); `spec-amendments` builds on
Sonnet at medium. Member uploads, every byte a picture source answers, and MusicBrainz's text are outside input, and
nothing trusts them. A web task reads the amended identity spec, and its `web/` reviewers' briefs carry that spec's
path. A scene task serves the mockup itself, stops that server before it ends, and gives the visual verifier
`app.html?scene=<scene>&theme=<day or night>&ios=<1 or 0>` at 390 and 1440 px as its reference: the two capture
widths (`rendered_test.go:265`) nearest the mockup's own 390 and 1280, and the page's column is one fixed measure, so
1280 and 1440 differ only in margin. Each scene is a capture state
in the task's own rendered file, so the capture matrix renders it at every width in both palettes, and each row
says which operations it intercepts and which it reaches for real. An intercepted answer is a JSON file under
`web/scripts/rendered/fixtures/<operation>/`, which `picture-ops`' test checks against `openapi.yaml`, so a fixture
can't drift from the server. A row that reaches the real server uploads on the unlisted route only: the command's
`TestMain` fails the run on any dial but loopback (`guardNetwork`, `cmd/dubplate-server/backup_test.go:92-123`),
and a main-route album would send the probe to MusicBrainz. The time clause is twice the minutes. `T` is the
task's name; `B` is `$(git merge-base origin/master HEAD)`.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passes | `bash scripts/gate.sh --merge`, by `dubplate-build` "Full-suite home" | not run | `gate exit: 0` |
| CI passes | `gh pr checks <n>` | no pull request | exit 0 |
| Changes stay in Files | `outside "$T"` | nothing | nothing |
| The ledgers are untouched | `git diff --name-only "$B" -- BACKLOG.md BACKLOG-ARCHIVE.md docs/STATUS.md .claude` | nothing | nothing |
| The exclusions only shrink | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| No Go test reaches the network | `nonet $PKGS ./cmd/dubplate-server/`, with `PKGS` the task's Go packages | every line `ok` for today's packages | every line `ok`, exit 0. Each package that sends HTTP guards `http.DefaultTransport` in its `TestMain` as `guardNetwork` does, failing the run on a refused dial. The picture fetcher sends through `http.DefaultTransport`, so the guard covers it, and the gate's `rendered` leg compiles the same `TestMain`, so a rendered row that made the server dial out fails that leg |
| Each record the task owns exists and is accepted, from its first commit | `grep -A2 '^## Status' docs/decisions/<number>-*.md`, once a record; then `bash scripts/check-records.sh` | no such file; exit 0 | `Accepted` under each heading; exit 0 |
| `## Backlog` and `## Proofs` each hold lines (Ask tasks) | `lines <n> Backlog; lines <n> Proofs` | no pull request | each at least `1`, and `## Proofs` names every mutation its task's table lists with the test or row that failed |
| A scene task lists what it compared | `rows <n> Scenes` | no pull request | at least two plus four a scene: under `## Scenes`, one table row for each scene at 390 and 1440 px in each palette, with the capture's path, the mockup's URL, and the visual verifier's verdict for that device |
| Planning check, run before launch: no two tasks that can run side by side share a path | block O's last loop | nothing | nothing |

Block O:

```bash
spec=docs/specs/2026-12-09-intake-web-and-pictures.md
files() { sed -n "/^Name: $1\$/,/^Parent:/p" "$spec" | grep '^Files:' | grep -o '`[^`]*`' | tr -d '`'; }
outside() { mapfile -t x < <(files "$1" | sed 's/^/:(exclude,glob)/'); git diff --name-only "$B" -- . "${x[@]}"; }
missing() { f=$1; shift; for t in "$@"; do grep -qF -- "$t" $f || echo "$t"; done; }
body() { gh pr view "$1" --json body --jq .body; }
lines() { body "$1" | awk -v h="## $2" '/^## /{on=($0==h); next} on&&NF{n++} END{print n+0}'; }
rows() { body "$1" | awk -v h="## $2" '/^## /{on=($0==h)} on&&/^\|/{n++} END{print n+0}'; }
nonet() { u=$(id -u); unshare -rn sh -c "ip link set lo up && exec unshare --map-user=$u --map-group=$u -U \
  env GOTOOLCHAIN=local GOPROXY=off go test -count=1 $*"; }
paths() { files "$1" | while read -r g; do echo "$g"; git ls-files -- ":(glob)$g"; done | sort -u; }
for set in "spec-amendments control-system intake-names picture-settings picture-store" \
  "page-shells artist-rows picture-backup source-tokens" "uploader-ready covers-admin setup-pages picture-ops source-walk" \
  "uploader-sending covers-admin setup-pages picture-ops source-walk" \
  "uploader-sending picture-search walk-retry wikimedia-commons deezer discogs spotify" \
  "uploader-verdicts picture-search walk-retry wikimedia-commons deezer discogs spotify" \
  "uploader-verdicts uploader-pictures"; do
  for a in $set; do for b in $set; do if [[ $a < $b ]]; then comm -12 <(paths "$a") <(paths "$b"); fi; done; done
done
```

`missing <file> <text>...` prints each text the file lacks, so it prints nothing when every one is there. A
rendered row's id is passed with its quotes.

Minutes come from PRs #46 to #48 (78, 53, and 73 minutes for 610, 760, and 2,335 changed lines), #36 (web, 220 for
6,199), and #41 (documents, 8 for 431), plus 10 a task for the shared heavy lane.

### Task 1: `spec-amendments`

Name: spec-amendments
Tier: show
Files: `docs/specs/2026-09-24-visual-identity-design.md`, `docs/specs/2026-09-25-group-scale-principles-design.md`, `docs/specs/2026-09-07-streamer-2-0-design.md`, `docs/specs/2026-09-12-web-surface-standard.md`, `docs/decisions/0070-*.md`
Parent: none

Its first commit writes record 0070 as `Accepted`, from `research`, quoting both of Geoff's lines. Each other file
is a living reference, edited in place (`dubplate-build` "Errata"), in Google's developer style. The
identity spec's status line becomes revision 1.4, 2026-12-09, and its "Refinement" table takes `COMPOSITION.md`'s
"The control system" bullet for bullet: the three tiers, one frame for one choice control, the state recipes, the
surface ladder and field fill (1.11:1 by day, 1.23:1 at night), placeholders at 66 percent in both palettes in place
of the 62 percent row, tinted alerts, and motion (the 300 ms slide, the theme cross-fade, the indeterminate bar, all
stopped under reduced motion). It also takes `COMPOSITION.md`'s "Setup pages" as a rule for every surface: a
service that needs an account gets its own page, "Set up <service>", with that section's seven-part anatomy. "Open for rung 7" loses its three ruled items and says the phone header keeps the
mark and the wordmark until navigation arrives. The "Copy" section drops its stale note on W's section 19 (#73).

The group-scale spec's "The source question" lists the short labels (Paid download, Free download, My CD, My vinyl
or tape, My recording, A gift, Other), says the stored values are unchanged, and says `free_download` means free: a
name-your-price album the member paid for is `bought`. The streamer spec's hook list gains 25 and 26 as "Prior art
and hooks" words them, hook 3 notes that `internal/pictures` builds the store, and "The 2.1 list" drops artist
images. The web surface standard's W8.2 gains a fourth context where "FLAC" is no leak, in these words: "the
upload page's intro, because a member must act on the word before uploading (Geoff, 2026-12-10)".

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The identity spec carries the control system and drops what was ruled | `f=docs/specs/2026-09-24-visual-identity-design.md; grep -c -e '62%' -e 'mark alone on phones' -e 'Error alerts as a tinted panel' $f; missing $f 'revision 1.4' 'Raised, to press' 'Level, to choose' 'Recessed, to type or open' 'one frame' '10 percent primary tint' '6 percent ink tint' '1.11:1' '1.23:1' '66 percent' '300 ms' 'keeps the mark and the wordmark' 'Set up <service>' 'Save and check' 'one action a step'` | `3`, then all fifteen texts | `0`, then nothing |
| 2 | The labels, the `free_download` rule, and the hooks follow | `g=docs/specs/2026-09-25-group-scale-principles-design.md; h=docs/specs/2026-09-07-streamer-2-0-design.md; missing $g 'Paid download' 'Free download' 'My CD' 'My vinyl or tape' 'My recording' 'A gift' 'paid for is `bought`'; grep -c -e '^25\. ' -e '^26\. ' $h; missing $h 'written into the files members download' 'personal library' 'internal/pictures'; grep -c 'ratings; artist images' $h; missing docs/specs/2026-09-12-web-surface-standard.md "the upload page's intro"` | seven texts; `0`; three texts; `1`; one text | nothing; `2`; nothing; `0`; nothing |
| 4 | Record 0070 is accepted and quotes Geoff | `grep -A2 '^## Status' docs/decisions/0070-*.md; missing docs/decisions/0070-*.md "external dependencies like age" "minimize an admin's interaction with the command line"` | no such file; both texts | `Accepted`; nothing |
| 3 | The change fits a Show merge | `git diff --shortstat "$B"` | nothing | at most 400 lines, added plus deleted |

Minutes: 40, by #41's rate plus the gate. Time clause: 80 minutes.

### Task 2: `control-system`

Name: control-system
Tier: ask
Files: `web/src/lib/themes/**`, `web/src/lib/styles/**`, `web/src/lib/components/**`, `web/src/app.css`, `web/src/lib/icons.ts`, `web/src/lib/PHOSPHOR.md`, `web/scripts/gates/root-absolute.ts`, `web/scripts/rendered/run.ts`, `cmd/dubplate-server/rendered_test.go`
Parent: spec-amendments

It builds the amended identity spec's controls for every page, with `controls.html` the specimen. Each palette
declares the field fill as one theme token. Text inputs, selects, and file inputs take the recessed recipe (the 2px
rule, the inset shadow, the fill), which settles #58's shadow and night keyline, and placeholders are base-content at
66 percent. A new `ChoiceGroup.svelte` is the one-frame group: a `fieldset` with a `fieldset-legend`, native radio
inputs, hairlines between the answers, a Phosphor bold icon at 18 px beside each label, and the chosen, focus,
hover, and disabled recipes. The seven source icons enter the one registry, `web/src/lib/icons.ts`, with
`PHOSPHOR.md`'s list, from the paths in `mockup/src-icons.js`. `Alert.svelte` becomes a tinted panel with a border in the tone's ink. The header keeps
the mark and the wordmark at phone widths. One class carries the 300 ms slide, and every animation stops under
`prefers-reduced-motion`. It also lands #57's ghost, outline, and dash text fix with a `.btn-dash` contrast row,
the outline hover border, the `label.input` halo inside an alert, `root-absolute.ts:35`'s skip of `data:`
candidates, the phone gutter as a `clamp()`, and #58's mono utilities.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Each rule has a row | `missing cmd/dubplate-server/rendered_test.go '"component/choice-group/chosen"' '"component/choice-group/keys"' '"component/field-fill/light"' '"component/field-fill/dark"' '"component/placeholder-contrast/light"' '"component/placeholder-contrast/dark"' '"component/alert-tint"' '"component/btn-dash-contrast"' '"header/wordmark-phone"'` | all nine ids | nothing, and the gate passes. No page renders `ChoiceGroup.svelte` yet, so the two `choice-group` rows inject its markup through the harness's `component/*` mechanism: `chosen` asserts the check, the primary rule, and the 10 percent tint, and `keys` that arrow keys move the choice. `field-fill` measures the fill against the page at 1.11:1 by day and 1.23:1 at night, within 0.02. `placeholder-contrast` computes 4.5:1 or more on the field. `uploader-ready` asserts the real component |
| 2 | The rows can fail | `grep -c '::placeholder' web/src/lib/styles/components.css; lines <n> Proofs` | `0`; no pull request | at least `1`; `## Proofs` records three mutations run: placeholders at 62 percent fail `component/placeholder-contrast/light`, the fill set to the page color fails both `field-fill` rows, and the tint removed fails `choice-group/chosen` |
| 3 | The controls were read beside the specimen | `rows <n> Scenes` | no pull request | at least `16`: one row in each palette for each section of `controls.html` the task builds (Surfaces, Field step, Raised, Recessed, Level: one choice, one frame, Switches and marks, Messages), with the capture's path and the verifier's verdict |

Minutes: 80, by #36's rate for about 900 lines. Time clause: 160 minutes.

### Task 3: `intake-names`

Name: intake-names
Tier: ask
Files: `internal/intake/service*.go`, `internal/intake/submission*.go`, `internal/intake/probe*.go`, `internal/intake/verdict*.go`, `internal/intake/worker*.go`, `internal/intake/names*.go`, `internal/engine/musicbrainz/**`, `internal/engine/autotag/**`, `internal/harness/corpus/conform/case_test.go`, `internal/harness/corpus/conform/sweep_test.go`, `internal/ops/submissions.go`, `internal/ops/details.go`, `internal/ops/opshttp/openapi.yaml`, `internal/ops/opshttp/submissions_test.go`, `cmd/dubplate-server/apisubmissions_test.go`, `web/src/lib/copy/deck.ts`, `docs/decisions/0065-*.md`
Parent: none

It builds the first four rows of "The wire" with no migration: every column exists (`0006_intake.sql`). An album
created with `route` `unlisted` takes that collection at create (`submission.go:178-181` already routes tracks
there) and goes from a passing check straight to `accepted`, never to `matching`: the verdict's move
(`internal/intake/verdict.go:78`) reads the route. The probe writes the release's
names into `match_candidate` beside the candidate, and fills an empty entered name from the items' tags when it
commits `pushed_back`. New `ops.Detail` values name each bad field: `invalid_entered_artist`,
`invalid_entered_album`, `blank_entered_title`, `long_entered_title`, and `invalid_entered_title`, each with its
`API_DETAILS` line from "Calls Claude made". `openapi.yaml` names every new field.

The probe also keeps what the picture fill needs, with no second request: the release lookup already asks for
`artist-credits`, `recordings`, and `url-rels` (`internal/engine/musicbrainz/client.go:38-43`), and the decoded
`Release` holds each artist's id (`release.go:54-58`). `AlbumForID` returns the looked-up release's credits beside
its `AlbumInfo`, which stays as beets shapes it: the barcode, the release's and each track's artists (id and name, in
order, each once), and the ids of the release's Discogs links. `Release` decodes neither today (`release.go:21-35`,
`:151-156`), so it gains `barcode`, which Deezer's cover lookup keys on, and a relation's `url`, both decode only.
`autotag.Proposal` carries them by release id, and the probe stores the accepted candidate's under `credits` in
`match_candidate`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Create takes the route and the names | `go test ./internal/intake/ -run 'TestCreate' -v` | passes without them | `--- PASS` for `TestCreateUnlisted` (an unlisted album passes its check and reaches `accepted` with no request at the fake transport), `TestCreateTracksNames` (a track submission missing one title is refused), and `TestCreateRefusesEnteredNames`, a table run at create and at `route_unlisted`: a tab, a line feed, U+007F, U+0085, U+061C, U+200E, U+200F, U+202E, U+2066, U+2069, and 513 bytes are each refused with the field's detail, and a 512-byte name and one holding U+00E9 are taken |
| 2 | Every reader names the upload | `go test ./internal/intake/ -run 'TestSubmissionNames' -v` | `[no tests to run]` | `--- PASS`, with literal expected names for an uploading album with hints, a pushed-back album with hints (the hints, untouched), a ZIP with none that the probe pushed back (the tags' names), a matched album whose hints differ from the release (the release's), and an unlisted album |
| 3 | The types and the contract carry the fields | `go doc ./internal/ops SubmissionSummary; go test ./internal/ops/opshttp/ -run 'TestDocument_SchemasMatchTheGoTypes' -v` | five fields, none of them a name; `--- PASS` | the struct lists `Artist`, `Album`, and `Route`; `--- PASS`, which fails while `openapi.yaml` lacks any field a Go type gained |
| 4 | A match stores its credits | `go test ./internal/intake/ -run 'TestProbeStoresTheCredits' -v` | `[no tests to run]` | `--- PASS`, with literal artist ids, barcode, and Discogs ids for a strong match of `research`'s release fixture and of a 14-artist compilation, one request a release at the fake transport, and the conformance sweep still passing |

Minutes: 90, by #48's rate for about 1,100 lines. Time clause: 180 minutes.

### Task 4: `picture-settings`

Name: picture-settings
Tier: ask
Files: `internal/config/**`, `internal/pictures/config.go`, `internal/pictures/config_test.go`, `cmd/dubplate-server/main.go`, `cmd/dubplate-server/marks_test.go`, `docs/decisions/0061-*.md`
Parent: none

`config.Setting` gains one kind (record 0061): `KindList`, a comma-joined list whose `Values` is its closed set. A
name outside the set or a name twice is refused, and the empty list is valid. `internal/pictures/config.go`
declares the four list settings of "The wire", none sensitive, and its `Register`, which `newProductionRegistry`
calls. An admin changes each on the server settings page today and on "Covers and photos" once `covers-admin`
merges. The file carries no package comment, since `picture-store` owns `doc.go`, and the package holds only this
file until that task merges. No wire field is added, so `openapi.yaml` is untouched.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A list holds its closed set | `go test ./internal/config/ -run 'TestListSetting' -v` | `[no tests to run]` | `--- PASS`, over an unknown name, a repeat, an empty list, and a reordering |
| 2 | The four keys are registered, with their defaults | `go test ./cmd/dubplate-server/ -run 'TestPictureSettingsAreRegistered' -v; go test ./cmd/dubplate-server/ -run 'TestProductionRegistry' -v` | `[no tests to run]`; `ok` | `--- PASS` for the first, with each key's literal default and none sensitive; `--- PASS` for the second, with `storeHomedSensitive` unchanged |
| 3 | An admin's value is written and read back | `go test ./internal/pictures/ -run 'TestListSettingsRoundTrip' -v` | `directory not found` | `--- PASS`: `settings.Set` takes a reordered list and refuses one with an unknown source, with no fresh sign-in asked of the write |

Minutes: 50, by #47's rate for about 400 lines. Time clause: 100 minutes.

### Task 5: `picture-store`

Name: picture-store
Tier: ask
Files: `internal/pictures/doc.go`, `internal/pictures/pictures*.go`, `internal/pictures/store*.go`, `internal/pictures/normalize*.go`, `internal/pictures/serve*.go`, `internal/pictures/fill*.go`, `internal/pictures/testmain_test.go`, `internal/pictures/testdata/**`, `internal/store/migrations/0008_pictures.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `cmd/dubplate-server/serve_store_test.go`, `cmd/dubplate-server/archive_restore_test.go`, `internal/intake/accepted.go`, `internal/intake/accepted_test.go`, `internal/archtest/layering_test.go`, `scripts/deploy.sh`, `systemd/dubplate-server-serve.service`, `cmd/dubplate-server/pictureswire.go`, `cmd/dubplate-server/pictureswire_test.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/routes.go`, `cmd/dubplate-server/routes_test.go`, `go.mod`, `go.sum`, `docs/decisions/0062-*.md`, `docs/decisions/0063-*.md`, `docs/decisions/0064-*.md`
Parent: none

The walking skeleton: an accepted album's own cover goes from staging to a member's browser. Its first commit takes
`golang.org/x/image` v0.49.0, and later fast lanes pass that commit as `--base` (`dubplate-build` "Fast lane").

- Migration 0008 creates `pictures` (`id`, `hash` unique and 32 bytes, `width`, `height`, `bytes`, `created_at`) and
  `covers` (`id`; `mb_release_id` or the unlisted `submission_id` as its key, exactly one, each unique; the first
  carrier's `submission_id` and `user_id`; `picture_id`, `state`, `source`, `credit`, `license`, `source_url`,
  `updated_at`), owned by `internal/pictures`. A second accepted upload of a release finds its row and writes none.
- `normalize` applies "Image rule" to bytes from any origin: the type from `http.DetectContentType`, the limits
  from `image.DecodeConfig` before any decode, `draw.CatmullRom` to scale, and `jpeg.Encode`. It holds "The decode
  gate": one slot for the process, taken under the caller's context, which the fill's own call reaches.
- The store writes `<state directory>/pictures/<2 hex>/<hash>.jpg` through `internal/atomicfile`, then the row. The
  `pictures` leaf follows record 0032: under `vps-conventions`, it joins `DUBPLATE_SERVER_LEAVES` in
  `scripts/deploy.sh` and the serve unit's `ReadWritePaths`, and `serve` refuses to start without it, as it does
  without staging. Nothing backs the leaf up until `picture-backup` merges, and `source-tokens` adds the `tokens` leaf beside it.
- The route is "The wire"'s `pictures` row, mounted in `routes.go` behind `auth.VerifyRequest`.
- The fill wakes every five seconds and at start, reads accepted album submissions with no `covers` row
  through a new `intake.AcceptedAlbums` (record 0044), and tries the `files` source in Navidrome's order: an extra
  named `cover`, `folder`, or `front`, then the first audio file's front-cover picture block, read with
  `tagio.ParseBounded`. It writes `found` or `none`.
- A `layers` row: `internal/pictures` imports none of `auth`, `serve`, `webapp`, `backup`, or `ops/opshttp`, and
  neither `intake` nor `engine/...` imports it.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The limits refuse, and what passes is re-encoded | `go test ./internal/pictures/ -run 'TestNormalize' -v` | `directory not found` | `--- PASS` for `TestNormalizeRefuses` (11 MB, an HTML file, a GIF, a 10,001 px side, 41 megapixels declared in a small file, a truncated PNG) and `TestNormalizeScalesAndReencodes`: a generated 3,000 x 2,000 PNG and JPEG and a committed WebP made once with ImageMagick each come out a 1,500 x 1,000 JPEG; a 2,000 x 3,000 portrait comes out 1,000 x 1,500; a PNG's transparent corner decodes back within 2 of white; and the output equals the standard encoder's bytes at quality 90 for the scaled image, which a recorded mutation to 80 fails |
| 2 | The route answers members only, with its headers | `go test ./internal/pictures/ ./cmd/dubplate-server/ -run 'TestPictureRoute' -v` | `directory not found` | `--- PASS: TestPictureRouteAnswers`, over a member (200 and each header of "The wire"), a signed-out request and an unknown hash (the same 404), a POST (405), and a path holding `..` (404) |
| 3 | An accepted album's cover is filled, once a release | `go test ./internal/pictures/ -run 'TestFill' -v; go test ./internal/pictures/ -run 'TestDecodeGate' -v` | `directory not found` | `--- PASS` for `TestFillTakesTheUploadedCover`, over accepted albums with a `cover.jpg` extra, with only an embedded front cover, and with neither (`none`), a pushed-back album (no row), and two accepted uploads of one release whose later upload has the smaller id and is listed first (one row, naming the earlier accepted event's member); and for `TestDecodeGateIsOne`, where two callers overlap and the second decodes only after the first ends, and a caller whose context ends while the slot is held gets that context's error and decodes nothing |
| 4 | The leaf is declared everywhere, and `serve` needs it | `bash scripts/check-state-dir.sh; go test ./cmd/dubplate-server/ -run 'TestServeRefusesAMissingPicturesLeaf' -v` | `DUBPLATE_SERVER_LEAVES=(auth store)`, `state-dir agreement holds.`; `[no tests to run]` | `DUBPLATE_SERVER_LEAVES=(auth store pictures)` and the agreement line; `--- PASS`, over a state directory with no `pictures` leaf |

Minutes: 90, by #48's rate for about 1,300 lines. Time clause: 180 minutes.

### Task 6: `page-shells`

Name: page-shells
Tier: ask
Files: `internal/auth/gate*.go`, `internal/serve/shell*.go`, `internal/serve/prefix*.go`, `internal/webapp/**`, `cmd/dubplate-server/routes.go`, `cmd/dubplate-server/routes_test.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/rendered*_test.go`, `web/src/routes/upload/**`, `web/src/routes/covers-and-photos/**`, `web/src/routes/set-up/**`, `web/src/routes/login/link/+page.svelte`, `web/src/lib/components/SiteHeader.svelte`, `web/src/lib/copy/**`, `web/scripts/rendered/**`, `web/scripts/gates/deck-coverage.ts`, `web/vite.config.ts`
Parent: picture-store

It gives both pages a gated, titled shell, so later page tasks share no file.

- `RequireMember` joins `internal/auth/gate.go`: it verifies as `RequireAdmin` does, refreshes the cookie after the
  check, and answers a request with no valid session `303 See Other` to the sign-in page (`design:839-843`).
- `internal/webapp` serves `upload.html` behind it, and `covers-and-photos.html` and `set-up.html` behind
  `RequireAdmin`; the setup page is one static route that reads its service from `?service=`. The prefix
  root answers 303 to `upload`. The signed-in interstitial gains a Continue link to it, and the wordmark targets it.
- An unclaimed path and the admin gate's refusal answer one styled 404 document, byte for byte (`design:850-853`;
  the saved patch `docs/research/patches/2026-09-26-styled-404-fallback.patch` is a starting point, not a copy).
- Each page renders its title, `deck` `title` and `as_title`, from its own copy module, `web/src/lib/copy/upload.ts`
  or `covers.ts`; `pictures.ts` and `setup.ts` start empty. `deck-coverage.ts` reads every module in that folder.
- The rendered harness catches a throw per row and reports it (#152), and takes one row file and one module per
  page: `rendered_upload_test.go`, `rendered_covers_test.go`, `rendered_pictures_test.go`, and
  `rendered_setup_test.go` beside `web/scripts/rendered/{upload,covers,pictures,setup}.ts`, each joined into the manifest once here.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The member gate admits and redirects | `go test ./internal/auth/ -run 'TestRequireMember' -v` | `[no tests to run]` | `--- PASS`, over no session and a removed member's session (303 to the sign-in page, no `Set-Cookie`), and a member (the next handler, a refreshed cookie only on a same-origin fetch) |
| 2 | One styled 404, and the root lands | `go test ./cmd/dubplate-server/ -run 'TestNotFoundIsOneDocument' -v; go test ./cmd/dubplate-server/ -run 'TestRootRedirectsToUpload' -v` | `[no tests to run]`, twice | `--- PASS` for both. The first compares an unclaimed path and a member's request for `members`: status 404, `text/html`, equal bodies and headers, a body that is the web error document with its `<!doctype html>` and its title, and never the 19 bytes `http.NotFound` writes |
| 3 | Both shells boot behind their gates | `missing cmd/dubplate-server/rendered*_test.go '"upload/boots"' '"upload/signed-out"' '"covers/boots"' '"covers/non-admin"' '"setup/boots"' '"setup/non-admin"' '"auth/interstitial/continue"' '"header/wordmark-target"'` | all eight ids | nothing, and the gate passes |

Minutes: 90, by #47's and #36's rates for about 1,000 lines. Time clause: 180 minutes. If it runs long, the pull
request lists the styled 404 as unmet, and #57 keeps it.

### Task 7: `artist-rows`

Name: artist-rows
Tier: ask
Files: `internal/engine/musicbrainz/**`, `internal/pictures/artists*.go`, `internal/pictures/fill*.go`, `internal/store/migrations/0009_artist_photos.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `cmd/dubplate-server/serve_store_test.go`, `cmd/dubplate-server/archive_restore_test.go`, `internal/intake/accepted*.go`, `cmd/dubplate-server/pictureswire*.go`, `docs/decisions/0066-*.md`, `docs/decisions/0067-*.md`
Parent: picture-store

- The lane (record 0067): under its `clock` mutex the client counts the foreground callers waiting in `awaitTurn`
  (`client.go:161`) and the foreground turns taken since the last background one. A background lookup waits before
  it starts its request, outside the client's 30-second timeout (`client.go:47`, which bounds a turn's wait and the
  request together), bounded only by its context. It goes ahead when no foreground caller waits, or when four
  foreground turns have passed since the last background turn, and then sends as any request does. So steady
  intake leaves the lane one turn in five.
- One background lookup, `ArtistLinks`, `GET /ws/2/artist/<id>?inc=url-rels`, answers every URL relation's type and address but an `image` one, which is never read. The row stores them all, and
  each adapter parses its own host's id from the stored list, so a later source needs no second lookup. Its fixture is `research`'s artist body. The release's
  artists come from `match_candidate`'s `credits`, which `intake.AcceptedAlbums` now answers.
- Migration 0009 creates `artist_photos` (`id`; `mb_artist_id`, unique, or NULL for an unlisted artist, whose key
  is its `submission_id` and `name`; `submission_id` and `user_id` of the first carrier, the second nullable;
  `links`, `links_at`; the picture columns of `covers`) and `artist_carriers` (`submission_id`, `artist_photo_id`).
- The fill takes accepted submissions oldest `accepted` event first. For a matched album it writes a row for each
  credited artist id it hasn't seen, skipping Various Artists (`89ad4ac3-39f7-470e-963a-56509c546377`), then stores
  each new artist's links. An outage holds the queue. An unlisted album or track writes one row for each entered
  artist of that submission, its uploader holding the right, with no lookup and no match against another upload's
  names. A submission that never reached `accepted` writes nothing.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Background yields, keeps its share, and waits outside the timeout | `go test ./internal/engine/musicbrainz/ -run 'TestBackground' -v` | `[no tests to run]` | `--- PASS: TestBackgroundYields`, over a fake `Now`, an `httptest` server, and the client's real 30-second timeout: with a foreground caller waiting and fewer than four foreground turns since the last background one, no background request arrives; alone, background requests arrive an interval apart; under foreground callers that never stop for 100 intervals, exactly one request in five is a background one and none waits more than five intervals; and a background lookup held 90 seconds of the fake clock has built no request in that time, then succeeds, never `ErrUnavailable` |
| 2 | Links parse | `go test ./internal/engine/musicbrainz/ -run 'TestArtistLinks' -v` | `[no tests to run]` | `--- PASS`, with the fixture's Wikidata, Discogs, Deezer, and Spotify addresses as literals, and its `image` relation absent |
| 3 | Each row names its first carrier | `go test ./internal/pictures/ -run 'TestFirstCarrier' -v; go test ./internal/pictures/ -run 'TestFillHoldsOnAnOutage' -v` | `directory not found` | `--- PASS` for `TestFirstCarrierIsRecorded`, reading each row's `submission_id` and `user_id` as literals, over two members' albums that share an artist, accepted in order and queued with the later one first; a cancelled and a rejected upload (no row); a compilation with 14 track artists; and two members' unlisted albums that enter the same artist name (two rows, each its own uploader's); and for the outage test, where a 503 leaves the queue unmoved |

Minutes: 80, by #48's rate for about 900 lines. Time clause: 160 minutes.

### Task 21: `picture-backup`

Name: picture-backup
Tier: ask
Files: `internal/backup/**`, `internal/ops/jobs/**`, `internal/pictures/count*.go`, `cmd/dubplate-server/restore.go`, `cmd/dubplate-server/restore_test.go`, `docs/server-runbook.md`
Parent: picture-store

A picture a member uploaded can't be fetched again, so the backup carries every stored picture, and nothing else
of the state directory: the `tokens` leaf is never read, listed, or sent. A run gains a third
step after the library sync: it syncs `<state directory>/pictures` to `pictures/` under the remote's path, moving
what the sync would replace or delete into the run's `archive/<stamp>/`, as the library step does
(`internal/backup/doc.go`). Its guard mirrors the library's: with rows in `pictures`, read through a new
`pictures.Stored` (record 0044), a folder holding fewer files than the guard fraction of them is refused before
rclone starts, so a lost leaf never archives the remote's copy. A restore's library step copies `pictures/` back
after the library, into the leaf, and a resume runs that copy again; the restore-intent record gains no state. The
runbook's backup and restore sections say so, and that an admin enters each token again on the page after a
restore. The pictures directory reaches the job from
`internal/ops/jobs/config.go:43` and the restore from `cmd/dubplate-server/restore.go:175`, beside the library root.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A run carries the pictures | `go test ./internal/backup/ -run 'TestBackupCarriesThePictures' -v` | `[no tests to run]` | `--- PASS`, over the rclone stand-in and a leaf holding a walked cover and an uploaded photo: both reach `pictures/`, a replaced file reaches the run's archive, and the step runs after the library's. The state directory also holds `tokens/discogs` with a marker: no call the stand-in records names that leaf, and no file the remote holds carries the marker |
| 2 | A lost leaf archives nothing | `go test ./internal/backup/ -run 'TestPicturesGuard' -v` | `[no tests to run]` | `--- PASS`, over ten rows with an empty leaf (refused, and the stand-in sees no call for the step), ten rows with ten files (run), and no rows with no files (run) |
| 3 | A restore brings them back | `go test ./internal/backup/ ./cmd/dubplate-server/ -run 'TestRestoreBringsThePicturesBack' -v` | `[no tests to run]` | `--- PASS`, over a fresh state directory: after the restore the leaf holds each file the store's rows name, and a resume after a crash between the two copies ends the same |

Minutes: 80, by #47's rate for about 900 lines. Time clause: 160 minutes.

### Task 22: `source-tokens`

Name: source-tokens
Tier: ask
Files: `internal/tokens/**`, `internal/ops/admin.go`, `internal/ops/admin/**`, `internal/ops/privilege.go`, `internal/ops/opshttp/**`, `internal/pictures/doctor*.go`, `internal/archtest/layering_test.go`, `cmd/dubplate-server/doctor.go`, `cmd/dubplate-server/doctorrows_test.go`, `cmd/dubplate-server/apitokens_test.go`, `scripts/deploy.sh`, `systemd/dubplate-server-serve.service`
Parent: picture-store

An admin saves and clears a source's token on the web (records 0061 and 0070). `internal/tokens` is a leaf package:
it writes `<state directory>/tokens/<source>` at mode 0600 through `internal/atomicfile`, for a source in its closed
set (`discogs`, with one value, `token`), reports whether one is set, and checks a source's values with its service
at the fixed address "The wire" gives, through `http.DefaultTransport`, following no redirect. `source-walk` adds
the read of a value, with its first caller. `ops.Admin` gains the three operations of "The wire". The admin service
finds the leaf from the state directory its `Environ` already names (`config.StateDirKey`), so no wiring file
changes, and `set_source_token` and `clear_source_token` pass `requireFresh` first. A write is logged with its
actor and source and never a value. The `tokens` leaf joins `DUBPLATE_SERVER_LEAVES` and the serve unit's
`ReadWritePaths`, under `vps-conventions`. A doctor row in `internal/pictures` fails for each source an admin turned
on whose token is missing, or whose file is wider than 0600. Its fixtures are `research`'s check answers.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The file is the server's alone | `go test ./internal/tokens/ -run 'TestTokens' -v` | `directory not found` | `--- PASS`, over a set, a replace, and a clear: the file's mode is 0600 and the leaf's 0700 as literals; a source outside the closed set, a value its source doesn't name, an empty token, and one that isn't 40 letters and digits are each refused; a crash between the write and the rename, forced by a failing rename, leaves the old token whole |
| 2 | Only an admin with a fresh sign-in changes a token | `go doc ./internal/ops OpSetSourceToken; go test ./cmd/dubplate-server/ -run 'TestAPI_SourceTokens' -v; go test ./internal/ops/opshttp/ -run 'TestDocument' -v` | `doc: no symbol OpSetSourceToken`; `[no tests to run]`; `--- PASS` | the constant's line; `--- PASS`, over a member (`forbidden`), an admin whose sign-in is older than the window (`reauthentication_required`, and no file written), a fresh admin whose token the fake service takes (written; `list_source_tokens` answers `fresh` and `set` true; then cleared), one whose token the fake answers 401 (`invalid_request`, nothing written), one whose fake answers 503 or nothing (`unavailable`, nothing written), a check that meets a redirect (refused), and a command-line actor (refused); `--- PASS`, the parity map naming each new type |
| 3 | A token is never shown | `go test ./internal/tokens/ ./internal/ops/admin/ ./internal/pictures/ ./cmd/dubplate-server/ -run 'TestTokenIsNeverShown' -v` | `directory not found` | `--- PASS: TestTokenIsNeverShown`: after a marker token is saved through the operation, the marker is in no operation's answer, no refusal's text for a bad token, no log record, no doctor row, no output of `doctor` or `settings reset`, no row of `settings` or `settings_audit`, and no byte of a store snapshot the test takes, while the file holds it |
| 4 | Doctor names a missing token, and the leaf is declared | `go test ./internal/pictures/ ./cmd/dubplate-server/ -run 'TestDoctorTokenRow' -v; bash scripts/check-state-dir.sh` | `directory not found`; `DUBPLATE_SERVER_LEAVES=(auth store)` | `--- PASS`, over Discogs on with no token (fail, naming the source), on with one (ok), off with none (ok), and a file at 0644 (fail); `(auth store pictures tokens)` and `state-dir agreement holds.` |

Minutes: 90, by #47's rate for about 1,100 lines. Time clause: 180 minutes. If it runs long, the doctor row is listed
unmet.

### Task 8: `uploader-ready`

Name: uploader-ready
Tier: ask
Files: `web/src/routes/upload/**`, `web/src/lib/upload/**`, `web/src/lib/api/submissions.ts`, `web/src/lib/copy/upload.ts`, `web/src/lib/photos/**`, `web/scripts/rendered/upload.ts`, `cmd/dubplate-server/rendered_upload_test.go`
Parent: page-shells

It builds the page down to the Upload button, by `COMPOSITION.md` "Before upload" and the `deck`'s "Page" and
"Before upload" groups, with `intro` as "The wire" words it. The drop target takes its five states (W7.19) with the buttons as the single-pointer path;
the picker's accept list is `.flac,.zip`; an iPhone or iPad gets "Choose from Files" and no folder button. Each
folder or .zip is one album, and loose files are one. "Ready to upload" is a `list` whose rows hold the name and
size, the "Add as" `select` (An album, Unlisted music, Separate tracks), and a `dropdown` with "Choose a different
source" and "Remove". The source question is the `ChoiceGroup`, required, with the store field after Paid download
and the note after Other; the label-to-value map is in `upload.ts`. The unlisted form and "Name each track" fill
from the first file's Vorbis comments, read in the browser from a slice of the file, then from file names. "Add to"
is not rendered. Upload posts one `create_submission` an album and hands each answer to a store that
`uploader-sending` drives; a manifest refusal renders `wrong_head`, `wrong_body`, and the reasons' own strings.
With no uploads, the page shows `empty` beside `notting-hill-carnival-sound-system-float.webp`, copied with its
credit from `photos/` to `web/src/lib/photos/` and captioned as the identity spec's film edge.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The six scenes are capture states | `missing cmd/dubplate-server/rendered_upload_test.go '"upload-first-visit"' '"upload-drag-over"' '"upload-wrong-files"' '"upload-before-upload"' '"upload-unlisted"' '"upload-tracks"'` | no such file, so all six | nothing, and the gate passes |
| 2 | The behavior rows pass | `missing cmd/dubplate-server/rendered_upload_test.go '"upload/source-required"' '"upload/create"' '"upload/create-unlisted"' '"upload/create-tracks"' '"upload/choice-group"' '"upload/prefill-from-tags"' '"upload/ios-choose-from-files"' '"upload/accept-list"' '"upload/file-input-present"' '"upload/no-collection-picker"' '"upload/drop-states"'` | all eleven | nothing. `create*` reach the real operation on the unlisted route, and the request log shows `source`, `route`, and each entered name as literals. `choice-group` asserts the check, the tint, and arrow-key movement on the real `ChoiceGroup`. `prefill-from-tags` drops a generated FLAC whose comments name an artist, an album, and a title and reads those literals in the form, then one with no comments and reads its file name. `ios-choose-from-files` runs under an iPhone user agent and finds "Choose from Files", the hint, and no folder button. `accept-list` reads `.flac,.zip` from the input |
| 3 | The scenes were read beside the mockup | `rows <n> Scenes` | no pull request | at least `26` |

Minutes: 90, by #36's rate for about 1,500 lines. Time clause: 180 minutes. If it runs long, "Name each track" is
listed unmet.

### Task 9: `covers-admin`

Name: covers-admin
Tier: ask
Files: `web/src/routes/covers-and-photos/**`, `web/src/lib/api/tokens.ts`, `web/src/lib/copy/covers.ts`, `web/scripts/rendered/covers.ts`, `web/scripts/rendered/fixtures/list_source_tokens/covers-*.json`, `cmd/dubplate-server/rendered_covers_test.go`
Parent: page-shells

It builds scenes `art-sources` and `art-sources-connected` in the admin page shell, by `COMPOSITION.md` "The admin
page" and the `deck`'s "Covers and photos (admin)" group. Two order lists, each a `list` of rows with a number, the
name, Move up and Move down (each button's accessible name adds the source's), and a `toggle` in a 44 px label, then
`as_last`, then "Sources and their terms": each source once, with its `t_*` note, its token state where it takes
one, and "Read the full terms" opening the URL in `picture-sources.md`. The page reads `list_settings` and writes
the four list settings with `set_setting`; a switch or a move saves at once, with no fresh sign-in. It holds no
token field. A source that takes a token reads "Not set up" with the link "Set up" until `list_source_tokens`
answers `set`, then "Connected" with the link "Change"; each link opens `set-up?service=<source>`, and a source
with no token keeps its switches disabled. Arriving with `?connected=<source>` shows `su_connected` as a success
alert, and the source stays off. The page lists a source only when the server's lists name it, so Spotify's row
appears once `spotify` merges; the scene's TIDAL and Apple Music rows are absent, and the verifier's brief says so.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The scenes and their rows exist | `missing cmd/dubplate-server/rendered_covers_test.go '"covers-art-sources"' '"covers-art-sources-connected"' '"covers/reorder"' '"covers/toggle"' '"covers/token-state"' '"covers/connected-alert"' '"covers/no-token-field"'` | no such file, so all seven | nothing, and the gate passes. `reorder` moves `files` up once and finds `set_setting`'s body in the request log holding `files,cover_art_archive,discogs,deezer`, then the same order from `list_settings` after a reload. `toggle` turns `files` off and finds `cover_art_archive` alone written, with no sign-in asked. `token-state` reads "Not set up" and "Set up" from the real server, then, over a fixture whose `set` is true, "Connected" and "Change", each link's address a literal. `connected-alert` arrives with `?connected=spotify` over a fixture that lists Spotify and finds the alert's text as a literal and Spotify's switches off. `no-token-field` finds no input for a token |
| 2 | The scenes were read beside the mockup | `rows <n> Scenes` | no pull request | at least `10`, for the two scenes less the absent rows |

Minutes: 70, by #36's rate for about 800 lines. Time clause: 140 minutes.

### Task 23: `setup-pages`

Name: setup-pages
Tier: ask
Files: `web/src/routes/set-up/**`, `web/src/lib/setup/**`, `web/src/lib/api/token-setup.ts`, `web/src/lib/copy/setup.ts`, `web/scripts/rendered/setup.ts`, `web/scripts/rendered/fixtures/list_source_tokens/setup-*.json`, `web/scripts/rendered/fixtures/set_source_token/**`, `web/scripts/rendered/fixtures/clear_source_token/**`, `cmd/dubplate-server/rendered_setup_test.go`
Parent: page-shells

It builds "Set up Discogs" and "Set up Spotify" from one template, by the amended identity spec's setup-page rule,
`COMPOSITION.md` "Setup pages", and the `deck`'s "Setup pages (admin)" group word for word. The template takes a
service's data: its purpose line, its note, its steps, and its fields with each one's hint and shape. In the
section's order it renders the back link, the title and purpose, the sign-in check, the note in a row panel, the
numbered steps (leaving links with the icon and `su_new_tab`, opened in a new tab; the redirect address
`http://127.0.0.1:3000/callback` as a read-only field joined to Copy; each warning tinted at its step), then
"Connect it". On arrival the page reads `list_source_tokens`: when `fresh` is false it shows `su_fresh_head` and
`su_fresh_body` with the sign-in link before the steps. "Save and check" posts `set_source_token` only after the
browser has checked each value's shape: the masked dots get `su_dots_error` at the field, and any other mismatch
the field's hint as its error, with nothing sent. A refusal shows `su_refused_head` and `su_refused_body` as an
error alert above the fields; `reauthentication_required` shows the sign-in alert and keeps what was typed.
Success goes to `covers-and-photos?connected=<source>`. With a token saved, the fields stay empty and "Remove
token" posts `clear_source_token`. The Spotify page is reachable once `spotify` merges and the server lists it.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The five scenes are capture states | `missing cmd/dubplate-server/rendered_setup_test.go '"setup-spotify"' '"setup-spotify-stale"' '"setup-spotify-dots"' '"setup-spotify-refused"' '"setup-discogs"'` | no such file, so all five | nothing, and the gate passes, each over fixture files |
| 2 | The page's rules hold | `missing cmd/dubplate-server/rendered_setup_test.go '"setup/stale-asks-first"' '"setup/dots-stay-in-the-browser"' '"setup/wrong-shape-stays-in-the-browser"' '"setup/refused"' '"setup/saved-returns"' '"setup/remove-token"' '"setup/never-filled"' '"setup/copy-button"' '"setup/leaving-links"' '"setup/one-template"'` | all ten | nothing. Every save row intercepts, since a real save would send the server to the service and fail the leg. `dots-stay-in-the-browser` and `wrong-shape-stays-in-the-browser` type the dots and a 31-character value and find the field's error and no `set_source_token` in the request log. `refused` finds the alert above the fields. `saved-returns` lands on `covers-and-photos?connected=spotify`. `stale-asks-first` finds the alert before the first step. `never-filled` finds each field empty over a fixture whose `set` is true. `copy-button` finds the address on the clipboard and "Copied". `leaving-links` finds `target="_blank"`, `rel="noopener"`, and the hidden text on each. `one-template` finds the same landmark order on both pages |
| 3 | The scenes were read beside the mockup | `rows <n> Scenes` | no pull request | at least `22` |

Minutes: 85, by #36's rate for about 1,200 lines. Time clause: 170 minutes.

### Task 10: `picture-ops`

Name: picture-ops
Tier: ask
Files: `internal/ops/pictures.go`, `internal/ops/privilege.go`, `internal/ops/details.go`, `internal/ops/opshttp/**`, `internal/pictures/ops*.go`, `internal/pictures/rights*.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/apipictures_test.go`, `web/src/lib/copy/deck.ts`, `web/scripts/rendered/fixtures/get_submission_pictures/**`
Parent: artist-rows

It adds `ops.Pictures` with `get_submission_pictures` and `upload_picture` as "The wire" gives them, a `NewMount`
parameter, the privileges, and `openapi.yaml`. An artist with no photo answers `fallback` with the hash of its
first carrier's cover, or `none`. `upload_picture` normalizes, stores, and sets the picture in one write, with
`source` `upload`, waiting at most 10 seconds for the decode gate. `canChange` is record 0066's one check, and both
operations call it. Three details carry "Calls Claude made"'s lines: `picture_format`, `picture_too_large`, and
`picture_too_small`.

It also ties the web's intercepted answers to the contract. The repo checks `openapi.yaml` against the Go types
(`TestDocument_SchemasMatchTheGoTypes`, `document_test.go:518`) and has no check of the TypeScript side, so a new
`TestRenderedFixturesValidate` validates every `web/scripts/rendered/fixtures/<operation>/*.json` against that
operation's response schema, in the closed copy `TestDocument_ClosedCopyClosesEveryResponseObject` builds, so a field
the contract doesn't name is refused. That is cheaper than
generating types and holds for a state no rendered server can reach, such as `pushed_back`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The operations are in the vocabulary, the contract, and the parity map | `go doc ./internal/ops OpUploadPicture; missing internal/ops/opshttp/document_test.go 'ops.GetSubmissionPicturesRequest{}' 'ops.GetSubmissionPicturesResponse{}' 'ops.UploadPictureRequest{}' 'ops.UploadPictureResponse{}'; go test ./internal/ops/opshttp/ -run 'TestDocument' -v` | `doc: no symbol OpUploadPicture`; four texts; `--- PASS` | the constant's line; nothing; `--- PASS` for every `TestDocument` test, the parity map (`document_test.go:520`) naming each new type |
| 2 | A row reads its pictures | `go test ./internal/pictures/ -run 'TestGetSubmissionPictures' -v` | `directory not found` | `--- PASS`, with literal answers for a matched album whose artist is new, one whose artist another member brought, a compilation, an unlisted album, and an artist on the fallback |
| 3 | Only a holder of the right changes a picture | `go test ./internal/pictures/ ./cmd/dubplate-server/ -run 'TestUploadPicture' -v` | `directory not found` | `--- PASS` for `TestUploadPictureSetsIt`, `TestUploadPictureRefusesWithoutTheRight` (another member's submission is `not_found`; an artist another member brought is `forbidden`; another member's unlisted artist of the same name is `forbidden`; an admin succeeds; a body naming a `user_id` changes nothing), `TestUploadPictureRefusesABadImage` (each detail), and `TestUploadPictureGivesUpOnAHeldGate` (a held slot and a deadline the test sets short answer `unavailable` with `busy`) |
| 4 | A fixture can't drift from the contract | `go test ./internal/ops/opshttp/ -run 'TestRenderedFixturesValidate' -v` | `[no tests to run]` | `--- PASS`, over one committed `get_submission_pictures` fixture that validates, and subtests that feed it copies with a renamed field, an extra field, and an unknown operation folder and see each refused |

Minutes: 85, by #47's rate for about 1,000 lines. Time clause: 170 minutes.

### Task 11: `source-walk`

Name: source-walk
Tier: ask
Files: `internal/pictures/fetch*.go`, `internal/pictures/source*.go`, `internal/pictures/walk*.go`, `internal/pictures/plan*.go`, `internal/tokens/**`, `internal/pictures/fill*.go`, `internal/pictures/files*.go`, `internal/pictures/caa*.go`, `internal/pictures/testdata/caa/**`, `internal/pictures/commons.go`, `internal/pictures/deezer.go`, `internal/pictures/discogs.go`, `cmd/dubplate-server/pictureswire*.go`, `docs/decisions/0068-*.md`, `docs/decisions/0069-*.md`
Parent: artist-rows

- The fetcher (record 0068) sends through `http.DefaultTransport`, HTTPS only, with the host checked against the
  source's row of "The wire" before the request and on every redirect through `http.Client.CheckRedirect`, at most
  five hops; no cookie jar; a 15-second deadline; the body read through a limit of 10 MB plus one byte; at most one
  request a second to a host.
- A source is one interface with one method, `find(ctx, target, mode)`, where the target holds the release id, the
  barcode, the release's Discogs ids, or an artist's stored links and name, and `mode` is `walk` or `picker`. In
  `walk` mode an adapter uses linked ids only. It answers candidates, a clean nothing, or a failure, and a timeout,
  a transport error, a 5xx, and a 429 are failures from every source.
- The plan reads the four list settings on each walk: the enabled sources of a kind, in order, less any whose
  token is unset. `internal/tokens` gains the read of a value, called here, and `pictureswire.go` hands in the leaf.
- The walk (record 0069) replaces `picture-store`'s fill step for covers and adds photos, by "Image rule". It
  records `source`, `credit`, `license`, and `source_url` with the picture. A walk that keeps none leaves `none` or
  `fallback`; `walk-retry` adds the schedule.
- The Cover Art Archive's adapter is built here, so a `main` reaches the fetcher (record 0050):
  `GET /release/<release id>/front-1200`, following the redirects to `archive.org`; a 404 is a clean nothing; no
  credit. `commons.go`, `deezer.go`, and `discogs.go` each hold an adapter that answers a clean nothing, so each
  source task changes one file and its test.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The fetcher keeps to its hosts and limits | `go test ./internal/pictures/ -run 'TestFetch' -v` | `directory not found` | `--- PASS` for `TestFetchRefusesAnUnlistedHost` (a redirect to another host, an `http` URL, a sixth hop, an 11 MB body, and a slow body past the deadline, each refused with no byte stored) and `TestFetchPacesAHost` (two requests to one host arrive a second apart on a fake `Now`) |
| 2 | The walk keeps the first in the admin's order | `go test ./internal/pictures/ -run 'TestWalk' -v; go test ./internal/pictures/ -run 'TestPlan' -v` | `directory not found` | `--- PASS` for `TestWalkKeepsTheFirst` (fake sources: a source that is off is never called; a 1,200 px cover is kept and a later 1,500 px source is never called; a 600 px cover is passed over for a later 1,200 px one and kept when nothing larger exists; a 299 px photo is passed over and a 300 px one kept; a failing source is skipped and the walk reports the failure), `TestWalkFollowsLinkedIdsOnly` (an artist with no stored link reaches no source in `walk` mode), and `TestPlanReadsTheSettings` (a reordered list, a source off, Discogs switched on with no token saved) |
| 3 | The Cover Art Archive answers its fixtures | `go test ./internal/pictures/ -run 'TestCAA' -v` | `directory not found` | `--- PASS` for a found cover, a 404 (a clean nothing), a 503 (a failure), and an HTML body (a failure); the request path asserted at the fake server; the adapter's host list equal to the literal `coverartarchive.org`, `archive.org`, `.archive.org`; and a redirect outside it refused |

Minutes: 90, by #48's rate for about 1,200 lines. Time clause: 180 minutes.

### Task 12: `uploader-sending`

Name: uploader-sending
Tier: ask
Files: `web/src/routes/upload/**`, `web/src/lib/upload/**`, `web/src/lib/api/submissions.ts`, `web/src/lib/copy/upload.ts`, `web/scripts/rendered/upload.ts`, `web/scripts/rendered/fixtures/list_submissions/**`, `web/scripts/rendered/fixtures/get_submission/**`, `web/scripts/rendered/fixtures/cancel_submission/**`, `cmd/dubplate-server/rendered_upload_test.go`
Parent: uploader-ready

It builds "Your uploads" for bytes in flight, by `COMPOSITION.md` "The upload row" and the `deck`'s "The list" and
"Uploading" groups. A row is the 56 px sleeve with its record (the no-cover sleeve is the stone square with the
cream label), the names, one status line, and a `progress`; its layout follows its own width by container query.
The record sits out while bytes upload. Before the server has a cover, the sleeve shows the album's own when the page
holds it: a loose `cover`, `folder`, or `front` image, or the first FLAC's front picture block, drawn through
`createImageBitmap` onto a 112 px canvas and shown as a `data:` URL, since the page's policy admits `data:` and never
`blob:`. A ZIP, and any row after a reload, keeps the no-cover sleeve until then. tus-js-client 4.3.1 uploads each file to `uploadUrl`, the tus base plus the
file id (`design:421-434`), three submissions at a time, with the rest "Waiting its turn". The list comes from
`list_submissions`, so it survives a reload: a row whose files the page no longer holds reads "Paused when the page
closed" and binds re-picked files by path and size, naming one that doesn't belong (`mismatch`). A dropped
connection reads "Stopped, nothing lost" with Resume. A 401 shows the signed-out row. Cancel posts
`cancel_submission`; on a narrow row it is a × named "Cancel this upload". The overall line, the "need you" summary
that links to each row, and the Wake Lock switch, where the API exists, complete it. An accepted row renders
`RowPictures.svelte`, created empty here.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The four scenes are capture states | `missing cmd/dubplate-server/rendered_upload_test.go '"upload-batch-sending"' '"upload-trouble"' '"upload-resume"' '"upload-signed-out"'` | no such file, so all four | nothing, and the gate passes |
| 2 | Bytes arrive, and AC 11's client halves hold | `missing cmd/dubplate-server/rendered_upload_test.go '"upload/sends-an-album"' '"upload/session-cap"' '"upload/dropped-response"' '"upload/lost-201"' '"upload/resume-after-reload"' '"upload/mismatch"' '"upload/cancel"' '"upload/reduced-motion"'` | all eight | nothing. `sends-an-album` uploads a generated FLAC as an unlisted album through the real tus mount until `get_submission` answers `accepted`. `dropped-response` aborts one PATCH response and ends in the client's success. `lost-201` aborts the create's response and uploads through `uploadUrl`. `session-cap` finds three uploading and the fourth "Waiting its turn". `reduced-motion` finds no transition on the record, and `## Proofs` records it failing with the rule removed |
| 3 | The scenes were read beside the mockup | `rows <n> Scenes` | no pull request | at least `18` |

Minutes: 90, by #36's rate for about 1,500 lines. Time clause: 180 minutes. If it runs long, the Wake Lock switch
is listed unmet.

### Task 13: `picture-search`

Name: picture-search
Tier: ask
Files: `internal/pictures/search*.go`, `internal/pictures/candidates*.go`, `internal/pictures/serve*.go`, `internal/pictures/ops*.go`, `internal/ops/pictures.go`, `internal/ops/privilege.go`, `internal/ops/opshttp/**`, `cmd/dubplate-server/apipictures_test.go`
Parent: source-walk

It adds `search_pictures`, `set_picture`, and the candidates route of "The wire". A search calls one enabled
source's `find` in `picker` mode, where an adapter may also search by name, normalizes each candidate (at most four
a source), and holds it in a cache keyed by a random id and the member, 64 MB in all and 15 minutes each, oldest
out first. The `files` source answers the album's own cover, and a photo search adds the fallback cover as a
candidate. `set_picture` stores the candidate and sets it; a candidate that is gone, or another member's, is
`not_found`. Both operations and the route apply `canChange` first, so a member with no right starts no fetch.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The operations are in the contract and the parity map | `missing internal/ops/opshttp/document_test.go 'ops.SearchPicturesRequest{}' 'ops.SearchPicturesResponse{}' 'ops.SetPictureRequest{}' 'ops.SetPictureResponse{}'; go test ./internal/ops/opshttp/ -run 'TestDocument' -v` | four texts; `--- PASS` | nothing; `--- PASS` |
| 2 | Search keeps nothing but the picture picked | `go test ./internal/pictures/ ./cmd/dubplate-server/ -run 'TestSearchPictures' -v; go test ./internal/pictures/ ./cmd/dubplate-server/ -run 'TestSetPicture' -v; go test ./internal/pictures/ -run 'TestCandidate' -v` | `directory not found` | `--- PASS` for `TestSearchPicturesStoresNothing` (after a search, `pictures` and the picture folder are unchanged), `TestSearchPicturesRefusesWithoutTheRight` (the fake source sees no call), `TestSetPictureKeepsThePick`, `TestCandidateRouteIsTheSearchersOwn`, and `TestCandidateCacheEvicts` (past 64 MB and past 15 minutes on a fake `Now`) |

Minutes: 80, by #47's rate for about 900 lines. Time clause: 160 minutes.

### Task 14: `walk-retry`

Name: walk-retry
Tier: ask
Files: `internal/pictures/retry*.go`, `internal/pictures/walk*.go`, `internal/pictures/fill*.go`, `internal/store/migrations/0010_picture_walks.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `cmd/dubplate-server/serve_store_test.go`, `cmd/dubplate-server/archive_restore_test.go`
Parent: source-walk

Migration 0010 adds `tries`, `next_try_at`, and `walked_plan` to `covers` and `artist_photos`. A walk that keeps a
picture ends the matter, even when a higher source failed. One that keeps none and met no failure is final. One
that keeps none and met a failure sets the next try by "When it goes wrong"'s schedule. `walked_plan` is a digest
of the four list settings and of which tokens are set; the fill walks again each `none` or `fallback` row whose
digest differs from today's.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A failure is tried again, and a clean nothing is final | `go test ./internal/pictures/ -run 'TestWalkRetries' -v` | `directory not found` | `--- PASS: TestWalkRetriesAFailure`, on a fake `Now`: a 503, a 429, and a timeout each schedule the tries at 1, 5, and 30 minutes, 2 and 12 hours, then 24 hours, and rest after the eighth; a clean nothing schedules none; a later source's picture is kept with no retry |
| 2 | A new plan walks the empty rows again | `go test ./internal/pictures/ -run 'TestWalkAgain' -v` | `directory not found` | `--- PASS: TestWalkAgainOnANewPlan`: a `none` row and a `fallback` row walk again after a reorder and after a source is turned on; a `found` row and an unchanged plan walk nothing |

Minutes: 70, by #47's rate for about 800 lines. Time clause: 140 minutes.

### The source tasks

Tasks 15 to 17 each replace one file's empty adapter, and task 24 adds Spotify's. A task's fixtures are `research`'s bodies for its source,
saved under `testdata`, and its tests serve them from `httptest` with image bytes the test generates. Each task's
goal is its row of the first table and both rows of the second, with its own test prefix.

| Source | `find` |
| --- | --- |
| `wikimedia_commons` | the artist's Wikidata id, then `wbgetclaims` for `P18`, then `imageinfo` with `iiurlwidth=1200` for the scaled URL, `LicenseShortName`, and `Artist` with its tags stripped. The credit is "Photo: <artist>, <license>", and `source_url` is the file's Commons page |
| `deezer` | a photo: `GET /artist/<linked id>`, `picture_xl`; a cover: `GET /album/upc:<barcode>`, `cover_xl`. In `picker` mode with no linked id, `GET /search/artist?q=<name>`, at most four |
| `discogs` | with `Authorization: Discogs token=<the saved token>`: a photo from `GET /artists/<linked id>`, the `primary` image first; a cover from `GET /releases/<linked id>` likewise. The credit is "Data provided by Discogs", and `source_url` is the entity's `uri`. In `picker` mode with no linked id, `GET /database/search?type=artist&q=<name>` |
| `spotify` | a client-credentials token from `accounts.spotify.com`, kept until it expires; a photo from `GET /v1/artists/<linked id>`, the first image; a cover from `GET /v1/search?q=upc:<barcode>&type=album&limit=1`, the first album's first image, and no album is a clean nothing. The credit is "Spotify", and `source_url` is the entity's `external_urls.spotify`, the link back its terms ask for. A 401 on the token is a failure |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The adapter answers its fixtures | `go test ./internal/pictures/ -run '<prefix>' -v`, with the prefix `TestCommons`, `TestDeezer`, `TestDiscogs`, or `TestSpotify` | `directory not found` | `--- PASS` for its found and absent cases with literal expected URLs, credits, and licenses; for a 503, a 429, and a malformed body, each a failure and never a clean nothing; for the request path and headers asserted at the fake server; and, for Deezer and Discogs, for `walk` mode sending no search request |
| 2 | Its hosts are exactly the table's | the same command | `directory not found` | `--- PASS` for a case that compares the adapter's host list with its row of "The wire" as a literal, and one whose fake server redirects outside it and is refused |

### Task 15: `wikimedia-commons`

Name: wikimedia-commons
Tier: ask
Files: `internal/pictures/commons.go`, `internal/pictures/commons_test.go`, `internal/pictures/testdata/commons/**`
Parent: source-walk

Its goal is "The source tasks", for `wikimedia_commons` and `TestCommons`. Minutes: 55, by #47's rate for
about 400 lines. Time clause: 110 minutes.

### Task 16: `deezer`

Name: deezer
Tier: ask
Files: `internal/pictures/deezer.go`, `internal/pictures/deezer_test.go`, `internal/pictures/testdata/deezer/**`
Parent: source-walk

Its goal is "The source tasks", for `deezer` and `TestDeezer`. Minutes: 50. Time clause: 100 minutes.

### Task 17: `discogs`

Name: discogs
Tier: ask
Files: `internal/pictures/discogs.go`, `internal/pictures/discogs_test.go`, `internal/pictures/testdata/discogs/**`
Parent: source-walk

Its goal is "The source tasks", for `discogs` and `TestDiscogs`. No test or session reads the real token.
Minutes: 55. Time clause: 110 minutes.

### Task 24: `spotify`

Name: spotify
Tier: ask
Files: `internal/pictures/spotify*.go`, `internal/pictures/testdata/spotify/**`, `internal/pictures/source*.go`, `internal/pictures/config*.go`, `internal/tokens/**`
Parent: source-walk

Its goal is "The source tasks", for `spotify` and `TestSpotify`, and the two rows below. Its first step is the
session's one live call: it runs `research`'s "Spotify probe commands" as written, which source `~/.local/secrets`
in the same command and read `SPOTIFY_CLIENT_ID` and `SPOTIFY_CLIENT_SECRET` by name, and saves the four answers
under `testdata/spotify` with the token's value replaced by `fixture-token` and each image address shortened. Every
test after that serves the fixtures. `internal/tokens` gains `spotify`, its two values with their 32-hexadecimal
shape, and its check; the source table and the two lists' closed sets gain the name, with the default orders of
"The wire" and Spotify off. If the probe is refused or fails, the task ends with it listed and builds nothing.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 3 | The probe is recorded, with no secret | `ls internal/pictures/testdata/spotify; grep -rh 'access_token' internal/pictures/testdata/spotify; grep -rlE '[0-9a-f]{32}' internal/pictures/testdata/spotify` | no such directory | four JSON files; one line, `"access_token": "fixture-token"`; nothing |
| 4 | Spotify's credentials save, check, and stay off | `go test ./internal/tokens/ -run 'TestTokensSpotify' -v; go test ./internal/pictures/ -run 'TestSpotifyStartsOff' -v` | `directory not found` | `--- PASS`: both values are needed, each 32 hexadecimal characters; the fake token endpoint's 400 refuses and writes nothing; and with a credential saved, both switch lists still leave `spotify` out by default while both orders hold it after `deezer` |

Minutes: 70, by #47's rate for about 700 lines. Time clause: 140 minutes.

### Task 18: `uploader-verdicts`

Name: uploader-verdicts
Tier: ask
Files: `web/src/routes/upload/**`, `web/src/lib/upload/rows/**`, `web/src/lib/upload/store*.ts`, `web/src/lib/api/submissions.ts`, `web/src/lib/copy/upload.ts`, `web/scripts/rendered/upload.ts`, `web/scripts/rendered/fixtures/list_submissions/**`, `web/scripts/rendered/fixtures/get_submission/**`, `web/scripts/rendered/fixtures/retry_submission/**`, `web/scripts/rendered/fixtures/route_unlisted/**`, `cmd/dubplate-server/rendered_upload_test.go`
Parent: uploader-sending

It builds every state after the bytes, by the hand-off's state table, which binds, and the `deck`'s "Checking and
matching", "Matched", "No match", and "Didn't go in" groups. The page polls `get_submission` for each open row. The
record sits a third in at `checking`, two thirds in at `matching`, and home at `accepted`, and moves only when the
state does. `check_unfinished` and `match_unavailable` open with one primary action (`retry_submission`) and Cancel
the upload. A `stalled` event adds `slow_more`. `pushed_back` opens the tinted panel with "Add as unlisted music",
whose form posts `route_unlisted` and shows each field's `API_DETAILS` line, and "It's a published album", which
opens the other fixes. `rejected` shows the counted line, the reasons' own strings from the answer (record 0037),
"Show the 8 tracks", and Dismiss, which the browser keeps; a refused upload stays on top until dismissed.
Finished uploads fold into "Earlier", and `all_done` shows once nothing is open.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The eight scenes are capture states | `missing cmd/dubplate-server/rendered_upload_test.go '"upload-checking-matching"' '"upload-matched"' '"upload-push-back"' '"upload-push-back-published"' '"upload-push-back-unlisted"' '"upload-rejected"' '"upload-history"' '"upload-every-state"'` | all eight | nothing, and the gate passes, each intercepting `list_submissions` and `get_submission` with fixture files |
| 2 | Every server state has its row and its actions | `missing cmd/dubplate-server/rendered_upload_test.go '"upload/state/uploading"' '"upload/state/checking"' '"upload/state/check_unfinished"' '"upload/state/matching"' '"upload/state/pushed_back"' '"upload/state/match_unavailable"' '"upload/state/accepted"' '"upload/state/rejected"' '"upload/state/cancelled"' '"upload/state/expired"' '"upload/retry"' '"upload/route-unlisted"' '"upload/route-unlisted-refused"' '"upload/dismiss-persists"' '"upload/summary-links"'` | all fifteen | nothing. Each `state` row asserts its status line as a literal for one state of `states` (`internal/intake/submission.go:41`). No rendered server reaches `pushed_back`, since that takes a MusicBrainz answer, so `route-unlisted` intercepts `get_submission` and `route_unlisted` with validated fixtures and asserts the posted body's entered names as literals; the operation itself is held by PR #49's tests. `dismiss-persists` reloads and finds the row still in "Earlier" |
| 3 | The scenes were read beside the mockup | `rows <n> Scenes` | no pull request | at least `34` |

Minutes: 90, by #36's rate for about 1,500 lines. Time clause: 180 minutes. If it runs long, the "Earlier" fold is
listed unmet.

### Task 19: `uploader-pictures`

Name: uploader-pictures
Tier: ask
Files: `web/src/lib/upload/RowPictures.svelte`, `web/src/lib/upload/pictures/**`, `web/src/lib/api/pictures.ts`, `web/src/lib/copy/pictures.ts`, `web/scripts/rendered/pictures.ts`, `web/scripts/rendered/fixtures/get_submission_pictures/**`, `web/scripts/rendered/fixtures/upload_picture/**`, `web/scripts/rendered/fixtures/search_pictures/**`, `web/scripts/rendered/fixtures/set_picture/**`, `cmd/dubplate-server/rendered_pictures_test.go`
Parent: picture-search

It fills `RowPictures.svelte` for accepted rows, by `COMPOSITION.md` "The picker" and the `deck`'s "Pictures on a
matched row" and "The picture picker" groups. The row polls `get_submission_pictures` while any state is `looking`.
The sleeve shows the cover from the `pictures` route. A new artist gets `pic_new` and the photo; a compilation gets
the count, the found photos, and "No photo yet:" with each name a link to that artist's picker; a fallback and an
unlisted artist get their lines with "Add photo". "Change photo" and "Change cover" show only where `can_change` is
true. The picker opens in the row's panel: the shared-picture line, a grid of radio-labelled candidates with source,
size, credit, and "In use now", one `search_pictures` post a source with "Still looking on <source>" until each
answers, the `file-input` with its hint posting `upload_picture`, the "Use this" button posting `set_picture`, and
the keep button. A credit with a `source_url` is a link.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The seven scenes are capture states | `missing cmd/dubplate-server/rendered_pictures_test.go '"pictures-pic-finding"' '"pictures-pic-found"' '"pictures-pic-compilation"' '"pictures-pic-unlisted"' '"pictures-pick-photo"' '"pictures-pick-cover"' '"pictures-pick-none"'` | no such file, so all seven | nothing, and the gate passes, each intercepting the four picture operations with fixture files and serving generated images |
| 2 | The picker's rules hold | `missing cmd/dubplate-server/rendered_pictures_test.go '"pictures/no-right-no-button"' '"pictures/results-arrive-per-source"' '"pictures/use-this"' '"pictures/upload-own"' '"pictures/upload-refused"' '"pictures/keep"' '"pictures/credit-link"' '"pictures/radio-keys"' '"pictures/real-server"'` | all nine | nothing. `results-arrive-per-source` delays one source's answer and finds the others' candidates already shown. `no-right-no-button` finds neither change button where `can_change` is false. `real-server` intercepts nothing: it uploads an unlisted album with a cover, waits for `accepted`, reads the cover through the real `get_submission_pictures` and `pictures` route, and changes it through the real `upload_picture` |
| 3 | The scenes were read beside the mockup | `rows <n> Scenes` | no pull request | at least `30` |

Minutes: 85, by #36's rate for about 1,300 lines. Time clause: 170 minutes.

### Task 20: `dependency-sweep`

Name: dependency-sweep
Tier: ask
Files: `go.mod`, `go.sum`, `web/package.json`, `web/package-lock.json`, `tools/venv/requirements.txt`, `.github/workflows/check.yml`, `docs/research/2026-12-*-dependency-sweep.md`
Parent: uploader-verdicts

Record 0027's sweep for this milestone, which the server-half spec left here: a `standards:dependency-upgrade` run
by `dubplate-build` "Dependency sweep". It records tus-js-client 5.0's verdict (#8) and takes no major: TypeScript 7
(#130) lands only if `svelte-check` and `@sveltejs/kit` admit it that day. It recompiles
`tools/venv/requirements.txt` and runs `make derive` (#132).

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The sweep's report gives a verdict a pin | `missing docs/research/2026-12-*-dependency-sweep.md '#8' '#130' '#132' 'tus-js-client' 'typescript' 'jellyfish'; grep -c -e 'taken' -e 'held' docs/research/2026-12-*-dependency-sweep.md` | no such file | nothing; at least `3`: a table with a row for each pin moved or held, its old and new version, and `taken` or `held` with the reason |
| 2 | The fuzz targets ran | `rows <n> Fuzz` | no pull request | at least two plus one a target: under `## Fuzz`, a table row for each target of `make fuzz FUZZTIME=10m` with its run time and `PASS` |

Minutes: 60, by the 2026-11-22 sweep. Time clause: 120 minutes.

## Launching the chain

By `building-from-specs` "Chains", Geoff's session arms
`/loop 15m Run one chain tick for docs/specs/2026-12-09-intake-web-and-pictures.md, by building-from-specs "Chains", with a usage ceiling of 95 percent.`

## Steps for Geoff's session

Each goes through `claude-infra`, since a task session never edits `.claude/`:

- `.claude/rules/web.md` gains Geoff's Survey ruling: "Survey is not a useful skill in this context," so the
  identity spec and prior art govern dubplate's UI.
- `dubplate-build`'s risk map and the Ask-only list gain `internal/pictures/**`, which takes outside bytes.

At `launch`, Geoff enters the Discogs token on "Covers and photos"; no template row or shell step carries it.

## Calls Claude made

- Default cover order: Cover Art Archive, uploaded files, Discogs, Deezer, Spotify. Default photo order: Wikimedia
  Commons, Discogs, Deezer, Spotify, then the album-cover fallback.
- On by default: uploaded files, the Cover Art Archive, Wikimedia Commons. Discogs, Deezer, and Spotify start off
  beside their notes, even with a token saved.
- The image limits of "Image rule", carried from pavilion; the 300 px floor for a walked photo, since today's
  Commons and Discogs probes returned 600 x 450 and 600 x 337; Commons through `imageinfo` at width 1,200.
- A token is one file a source in a `tokens` leaf, owned by a leaf package, `internal/tokens`; its three
  operations sit on `ops.Admin`, so the existing gate guards them, and the admin service finds the leaf from its
  own `Environ`.
- `set_source_token` checks with the service before it writes, so there is no separate check operation, and
  `list_source_tokens` answers `fresh` for the page's sign-in check.
- The setup page is one static route, `set-up?service=<source>`, and one template; a save's refusal carries no new
  detail, so the page words it by operation.
- Two strings the `deck` lacks: "Remove token", and a wrong-shaped value's error, which is the field's own hint.
- An artist's row stores every URL relation, so Spotify's adapter needs no second MusicBrainz lookup.
- The setup pages and the Covers page ship Spotify's copy before `spotify` merges and show it only when the server
  lists the source.
- A token change is logged with its actor and source, and no mail is sent.
- Read against record 0070, the spec leaves an admin no shell step. Three stay on the command line, all the
  operator's: deploy, which makes the two state leaves; disaster restore; and `doctor`, whose token row the admin
  page also shows as "Not set up". `catalog`'s folder-admit is the operator's too, and that spec weighs it.
- The restore copies pictures inside its library step, so the restore-intent record gains no state.
- Names need no migration (record 0065); the page sends what it read from the files as hints.
- MusicBrainz has no limiter classes today, so the client gains a background lane (record 0067) with one turn in
  five under load. The artist ids come from the release the probe already fetched.
- The walk follows only ids MusicBrainz links; a name search runs only in the picker. A failed source is tried
  again on the schedule of "When it goes wrong", eight tries, and a new plan walks `none` and `fallback` rows again.
- A matched cover is keyed by its release id, and a lower-ranked source's picture is kept without a retry.
- The picker's previews come through the server by a random id, since the page's policy is `img-src 'self' data:`.
- An unlisted artist is keyed by its submission, never shared by name.
- `intro` ends "The library finds a cover for each album.", since the default order tries the Cover Art Archive
  before the files.
- Intercepted fixtures are checked against `openapi.yaml` in `picture-ops`, and `uploader-pictures` waits on
  `picture-search` so its fixtures have their schemas.
- One decode slot serves the whole process; an operation waits 10 seconds for it.
- The pictures of a row are their own operation, so `intake` and `pictures` share no response type.
- Every code task is Ask: each rendered row is listed under `cmd/dubplate-server`, and `internal/pictures` takes
  outside bytes though no Ask-only glob names it yet.
- The source tasks' tier, the rendered file per page, and the copy module per page keep siblings off one file.
- `dependency-sweep` runs last, so no task rebases over a moved `go.mod`.
- The Cover Art Archive's adapter is built in `source-walk`, not its own task, and `canChange` in `picture-ops`:
  record 0050 fails a function no `main` reaches. `walk-retry` takes the schedule so `source-walk` stays in 90
  minutes.
- New member strings, in the `deck`'s register: `invalid_entered_artist`, "That artist name has characters it can't
  use, such as tabs or line breaks."; `invalid_entered_album` and `invalid_entered_title`, "That title has
  characters it can't use, such as tabs or line breaks."; `blank_entered_title`, "Enter the track's title.";
  `long_entered_title`, "That title is too long."; `picture_format`, "Use a JPEG, PNG, or WebP image.";
  `picture_too_large`, "That image is too big. Use one under 10 MB."; `picture_too_small`, "That image is too
  small. Use one at least 500 × 500 pixels." Each takes curly apostrophes in the deck.
- #83 keeps every PCF redraft; the `deck` outranks PCF on the page.
