# Research for the intake web and pictures spec, 2026-12-09

Evidence for `docs/specs/2026-12-09-intake-web-and-pictures.md`. Code is read at master `8bafbe7d`. The design
sources are the hand-off `docs/research/2026-12-09-uploader-brainstorm.md`, its mockup folder, and
`docs/research/2026-12-09-picture-sources.md`; this file doesn't repeat them.

## Where the brief and the code disagree

| Brief or source | Code as shipped | What the spec does |
| --- | --- | --- |
| Artist lookups run in a MusicBrainz class below the user-present one | No class exists. `internal/engine/musicbrainz/client.go:93-106` holds one `rate.Limiter`; the server-half spec declined the deleted class limiter (`docs/specs/2026-12-08-intake-server.md:94`) | Adds one background lane to the client, with one turn in five under load (record 0067) |
| An accepted match carries each artist's MusicBrainz ID | `matcher.AlbumInfo` and `match_candidate` carry no artist ID (`internal/engine/matcher/info.go`, `internal/intake/probe.go:41-55`); the client's `Release` type does (`release.go:29`, `:107`, `:118`) | The probe's own release request already asks for `artist-credits`, `recordings`, and `url-rels` (`client.go:38-43`), so `intake-names` returns the credits from that answer and stores them in `match_candidate`; no second read |
| Source tokens live in the settings store, withheld | A `KindString` setting panics without a closed `Values` set (`internal/config/settings.go:141`). `list_settings` answers every stored value (`internal/ops/admin/settings.go`), `settings_audit` keeps old and new values (`0004_settings.sql`), and the sensitive-change mail prints both (`internal/ops/admin/notice.go:60-72`) | Adds a list kind; a token stays an environment variable, by Geoff's ruling (record 0061) |
| `SubmissionSummary` gains names | No column holds a name before the unlisted route writes `entered_*` (`0006_intake.sql`) | Names ride `entered_*` and `match_candidate`, with no migration (record 0065) |
| Web tasks marked Show where files allow | Every rendered row is listed in `cmd/dubplate-server/rendered_test.go:96-301`, an Ask-only path, and a new page needs `internal/webapp` and `routes.go` | Only the docs task is Show |
| `copy.js` `t_deezer`: "It needs no account" | The terms table in the picture-sources note says approved developers register; today's probe answered with no key | Kept as the deck says; flagged for Geoff |
| `copy.js` `intro`: "If your files don't include a cover, the library looks for one" | The default order puts the Cover Art Archive ahead of the files | Flagged for Geoff |
| The intake design cites `internal/auth/admin.go` for `RequireMember` | The gate is `internal/auth/gate.go:38` | Tasks cite `gate.go` |

## Probes run on 2026-12-09

Each ran once in Claude Code with `curl -s -A 'spec-probe/1.0'`. No test calls a live service: adapter tests serve
these bodies from `httptest` and generate their own image bytes.

| Probe | Result |
| --- | --- |
| `GET https://musicbrainz.org/ws/2/artist/8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11?inc=url-rels&fmt=json` | 200, 14,708 bytes; relations `discogs`, `wikidata`, `free streaming` (Deezer, Spotify), `streaming` (TIDAL), `purchase for download` (Apple), and one `image` relation |
| `GET https://musicbrainz.org/ws/2/release/76df3287-6cda-33eb-8e9a-044b5e15ffdd?inc=artist-credits+recordings+url-rels&fmt=json` | 200, 10,789 bytes; `barcode`, release and track `artist-credit` with artist ids, two `discogs` release relations |
| `GET https://coverartarchive.org/release/<id>/front-1200` | 307 to `https://archive.org/download/mbid-<id>/mbid-<id>-829521842_thumb1200.jpg`, then `https://ia801604.us.archive.org/28/items/...`, 200 `image/jpeg`, 40,684 bytes, 538 px wide: the thumbnail isn't scaled up |
| `GET https://coverartarchive.org/release/<id>` | 200 by redirect to `https://dn711103.ca.archive.org/0/items/mbid-<id>/index.json`; `images[0].thumbnails` has `250`, `500`, `1200`, `small`, `large` |
| `GET https://www.wikidata.org/w/api.php?action=wbgetclaims&entity=Q191352&property=P18&format=json` | the file name `Portishead Wolverhampton 20080413-1.jpg` |
| `GET https://commons.wikimedia.org/w/api.php?action=query&titles=File:<name>&prop=imageinfo&iiprop=extmetadata%7Csize%7Curl%7Cmime&iiurlwidth=1200&format=json` | 600 x 450 `image/jpeg`; `thumburl` on `upload.wikimedia.org`; `LicenseShortName` `CC BY-SA 3.0`; `AttributionRequired` `true`; `Artist` is HTML |
| `GET https://commons.wikimedia.org/wiki/Special:FilePath/<name>?width=1200` | two redirects to `upload.wikimedia.org`, 200 `image/jpeg`, 128,368 bytes |
| `GET https://api.deezer.com/artist/1069` and `/album/upc:042282855329` | 200 with no key; `picture_xl` and `cover_xl` on `cdn-images.dzcdn.net`, 1000 x 1000, 181,904 bytes |
| `GET https://api.deezer.com/search/artist?q=Portishead&limit=2` | two artists; the second is Massive Attack, so a name search can't feed the walk |
| `GET https://api.discogs.com/artists/2774` with `Authorization: Discogs token=$DISCOGS_TOKEN` | 200; ten images, the first `primary` 600 x 337 on `i.discogs.com`; `x-discogs-ratelimit: 60` |
| `go tool deadcode` over a copy of the tree with an unwired `internal/pictures.Leaf` | prints `github.com/glw907/dubplate/internal/pictures Leaf`: a package no `main` reaches fails the gate |
| `node docs/research/2026-12-09-uploader-mockup/measure.mjs <dir>` | `scenes captured: 108; real defects: 0` |

## Fixture bodies

Trimmed from the probes above. An adapter's `testdata/` starts from these.

```json
{"id":"76df3287-6cda-33eb-8e9a-044b5e15ffdd","title":"Dummy","barcode":"042282855329","artist-credit":[{"name":"Portishead","joinphrase":"","artist":{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead"}}],"media":[{"position":1,"tracks":[{"position":1,"title":"Mysterons","artist-credit":[{"name":"Portishead","artist":{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead"}}]}]}],"relations":[{"type":"discogs","url":{"resource":"https://www.discogs.com/release/581216"}},{"type":"discogs","url":{"resource":"https://www.discogs.com/release/6654135"}}]}
{"id":"8f6bd1e4-fbe1-4f50-aa9b-94c450ec0f11","name":"Portishead","relations":[{"type":"discogs","url":{"resource":"https://www.discogs.com/artist/2774"}},{"type":"free streaming","url":{"resource":"https://www.deezer.com/artist/1069"}},{"type":"wikidata","url":{"resource":"https://www.wikidata.org/wiki/Q191352"}}]}
{"claims":{"P18":[{"mainsnak":{"datavalue":{"value":"Portishead Wolverhampton 20080413-1.jpg","type":"string"}}}]}}
{"query":{"pages":{"1":{"imageinfo":[{"size":128368,"width":600,"height":450,"mime":"image/jpeg","thumburl":"https://upload.wikimedia.org/wikipedia/commons/b/bd/Portishead_Wolverhampton_20080413-1.jpg","thumbwidth":1200,"extmetadata":{"LicenseShortName":{"value":"CC BY-SA 3.0"},"Artist":{"value":"<a href=\"https://en.wikipedia.org/wiki/User:Black_Kite\">Black Kite</a>"},"AttributionRequired":{"value":"true"}}}]}}}}
{"id":1069,"name":"Portishead","picture_xl":"https://cdn-images.dzcdn.net/images/artist/a78ec8e6fa844b473c4cea87b8ebfcf5/1000x1000-000000-80-0-0.jpg"}
{"title":"Dummy","upc":"042282855329","cover_xl":"https://cdn-images.dzcdn.net/images/cover/5942b88996f33c82790023d5d99395d3/1000x1000-000000-80-0-0.jpg"}
{"data":[{"id":1069,"name":"Portishead","picture_xl":"https://cdn-images.dzcdn.net/images/artist/a78ec8e6fa844b473c4cea87b8ebfcf5/1000x1000-000000-80-0-0.jpg"},{"id":612,"name":"Massive Attack","picture_xl":"https://cdn-images.dzcdn.net/images/artist/3bfbf74ea27b926ba5376ea381f51d0b/1000x1000-000000-80-0-0.jpg"}],"total":8}
{"id":2774,"name":"Portishead","uri":"https://www.discogs.com/artist/2774-Portishead","images":[{"type":"primary","width":600,"height":337,"uri":"https://i.discogs.com/<path>"},{"type":"secondary","width":500,"height":501,"uri":"https://i.discogs.com/<path>"}]}
{"results":[{"id":2774,"type":"artist","title":"Portishead","cover_image":"https://i.discogs.com/<path>"},{"id":46183,"type":"artist","title":"Jim Barr","cover_image":"https://i.discogs.com/<path>"}]}
```

The Commons `Artist` value above is shortened; the live one links `User:Black_Kite` with `class` and `title`
attributes, and an adapter strips every tag before it stores the credit.

## Spotify probe commands

Run once in Claude Code on 2026-12-10, from the two names in `~/.local/secrets`, with no secret printed. The
`spotify` task runs them as written as its first step and saves each answer as a fixture.

```bash
( source ~/.local/secrets && T=$(curl -s -u "$SPOTIFY_CLIENT_ID:$SPOTIFY_CLIENT_SECRET" \
    -d grant_type=client_credentials https://accounts.spotify.com/api/token | jq -r .access_token) &&
  curl -s -H "Authorization: Bearer $T" https://api.spotify.com/v1/artists/4Z8W4fKeB5YxbusRsdQVPb &&
  curl -s -H "Authorization: Bearer $T" "https://api.spotify.com/v1/search?q=upc:042282855329&type=album&limit=1" )
```

| Request | Answer on 2026-12-10 |
| --- | --- |
| the token | 200; the access token is 140 characters; the client ID and the secret are each 32 hexadecimal characters |
| `GET /v1/artists/4Z8W4fKeB5YxbusRsdQVPb` | 200; `external_urls.spotify`; `images` at 640, 320, and 160 px on `i.scdn.co` |
| `GET /v1/search?q=upc:042282855329&type=album&limit=1` | 200 with `albums.items` empty: that barcode isn't on Spotify, which is the adapter's clean nothing. The brainstorm's probe (`picture-sources.md`, "Spotify probe, 2026-12-10") found an album by a barcode Spotify holds; the task saves one of each |
| the token with a wrong secret | 400 |
| `GET https://api.discogs.com/oauth/identity` with the stored token; with a wrong one | 200; 401. The token is 40 letters and digits |

```json
{"id":"4Z8W4fKeB5YxbusRsdQVPb","name":"Radiohead","external_urls":{"spotify":"https://open.spotify.com/artist/4Z8W4fKeB5YxbusRsdQVPb"},"images":[{"width":640,"height":640,"url":"https://i.scdn.co/image/<id>"},{"width":320,"height":320,"url":"https://i.scdn.co/image/<id>"},{"width":160,"height":160,"url":"https://i.scdn.co/image/<id>"}]}
{"albums":{"items":[]}}
```

## Library and stdlib behavior the tasks rely on

- `go doc image.DecodeConfig`: "DecodeConfig reads only format headers and does not allocate a full-size pixel
  buffer, so it can be used to check dimensions before calling Decode."
- `go doc net/http.MaxBytesReader`: "returns a non-nil error of type *MaxBytesError for a Read beyond the limit".
- `go doc image/jpeg.Encode`: "Encode writes the Image m to w in JPEG 4:2:0 baseline format with the given options."
- `go doc net/http.DetectContentType`: "It considers at most the first 512 bytes of data."
- `go doc golang.org/x/image/webp` (v0.49.0, the newest of `go list -m -versions`): "Package webp implements a
  decoder for WEBP images." It exports `Decode` and `DecodeConfig` and no encoder.
- `go doc golang.org/x/image/draw.Scaler`: "A Scaler is safe to use concurrently." `draw.CatmullRom` is one.
- `internal/engine/musicbrainz/client.go:38-43`: `releaseIncludes` holds `artists`, `recordings`,
  `artist-credits`, `artist-rels`, and `url-rels`, so the probe's release answer already carries every artist id
  and the release's links; `relation` (`release.go:151-156`) decodes no `url` today.
- `docs/specs/2026-09-07-streamer-2-0-design.md:461`: "An album is a release MBID within a collection." The same
  release in two collections is two albums, and both take the one cover keyed by that release id.
- `go doc golang.org/x/time/rate`, as the server-half spec quoted it: `ReserveN(now, 1)` then `DelayFrom(now)` reads
  no clock, and `CancelAt(now)` returns the slot.

## Searches

| Search | Hits and verdicts |
| --- | --- |
| The old source answers (`name-your-price`, `ripped from`, `bought as a download`, `gifted download`, `my own recording`), `git grep -n -i` outside the mockup and the hand-off | No hit in `internal/`, `cmd/`, `web/src`, `web/scripts`, `openapi.yaml`, `docs/decisions/`, `BACKLOG.md`, or `IDEAS.md`. The living group-scale spec lists all seven (`:514-520`), and the frozen intake design quotes two (`:867-868`). Tests assert stored values only (`gate/manifest_test.go:79`, `service_test.go:116`, `apisubmissions_test.go:319`). `spec-amendments` edits the group-scale spec; nothing else binds the wording |
| `grep -rn 'AddSetting(' internal cmd` | Seven packages register store settings; none is free-form or secret |
| `grep -rn -i picture internal/intake internal/engine/tagio` | The gate records `HasPicture` (`gate/file.go:100`) and warns when an album has no image (`gate/album.go:50`); `tagio.ParseBounded` returns `Pictures`. `kept` (`cleanup.go:137`) keeps an accepted album's audio files and extras staged |
| A copy of the tree with an empty migration `0008_pictures.sql`, then `go test` over the store, command, backup, intake, settings, and ops packages | The store package fails 48 tests: `schema_test.go` and `intake_schema_test.go` want `testdata/fixtures/0008_pictures.sql` and a hash pin, and `open_test.go`, `restore_test.go`, `swap_test.go`, `snapshot_test.go`, `respell_test.go`, `inspect_test.go`, and `owners_test.go` pin version 7 or the table list. In the command, `olderstore_test.go` and `serve_store_test.go` fail. Every other package passes. Two side-by-side tasks can't each add a migration |
| `cmd/dubplate-server/settings.go:58-62` | `printResetResult` prints a setting's value and the one it replaced with `%q`, so `settings reset` would print a token; `picture-settings` withholds it there |
| `cmd/dubplate-server/backup_test.go:92-123` | `guardNetwork` replaces `http.DefaultTransport` for the whole command test binary, the `rendered` tag included, and fails the run on any refused dial. A rendered row that uploads a main-route album would send the probe to MusicBrainz and fail the leg, so such rows use the unlisted route |
| `cmd/dubplate-server/rendered_test.go:265` | the capture widths are 320, 390, 768, 1440, and 2560; the mockup's own are 390 and 1280. The verifier compares at 390 and 1440 |
| `internal/engine/musicbrainz/release.go:21-35`, `:151-156` | `Release` decodes no `barcode`, and `relation` no `url`; `intake-names` adds both, decode only |
| `internal/ops/opshttp/document_test.go:477`, `:518-530` | the document has no `additionalProperties`; `TestDocument_ClosedCopyClosesEveryResponseObject` builds a closed copy, and the parity map lists each schema's Go types by hand |
| Record 0050 against each task, by reading each task's new functions for a caller a `main` reaches at its own merge | Two traps besides the adapters: `canChange` (moved to `picture-ops`) and the fetcher, which no stub adapter calls (the Cover Art Archive's adapter moved into `source-walk`). The decode gate takes the caller's context, so the fill reaches its one path |
| `internal/ops/admin/admin.go:37-46`, `:87-101`; `internal/config/builtin.go:6` | the admin service holds the serving `Environ`, which names the state directory (`StateDirKey`), and `requireFresh` is its re-authentication gate. So token operations on `ops.Admin` need no change to `servewire.go`, which `page-shells` edits beside `source-tokens` |
| The same copy with an integration class (a flag and a required token) and one plain setting registered from `internal/pictures`, 2026-12-10 (the class was dropped by Geoff's later ruling; the plain setting broke nothing) | `marks_test.go` fails (`TestProductionRegistry_EnvironmentOnlyKeysCarryTheirMarks`: each new environment key needs its pinned mark) and `apimount_test.go` fails (`TestAPI_NoNonStoreValueReachesTheWire`: its sentinel table must set each). Every other package passes |
| `internal/config/registry.go:183-191`, `:241-256`; `internal/backup/config.go:16-27` | a wall row is required at load, so an optional token is the required key of an integration class behind its flag, as backup's remote is |
| `internal/ops/admin/settings.go:76-81` | `list_settings` answers a key only the environment sets with no value and nothing that says whether it is set; `picture-ops` adds `set` |
| The same copy with one sensitive setting registered from `internal/pictures` in `newProductionRegistry` (superseded by the row above) | Only `TestProductionRegistry_StoreHomedSensitiveSet` (`marks_test.go`) fails; `settingOf` (`web/src/lib/api/v1.ts`) admits a store key with no value. The rendered leg wasn't run in the copy |
| `claude-show-merge --ask-only glw907/dubplate` | 28 globs; `internal/pictures/**`, `internal/reject/**`, `web/src/lib/**` (but `api/auth.ts`), and `docs/**` are outside it |
| `grep -n 'LibraryRoot' cmd/dubplate-server/servewire.go` | `:49`, `:241`: the wiring already holds the library root |
| `internal/backup/libraryroot.go:46`, `reconcile.go:198` | `countFiles` and the reconciler's walk read every regular file under the library root, which is one reason pictures sit under the state directory |

## Backlog items read against the code

| Item | Finding |
| --- | --- |
| #57 | Open: the placeholder opacity (no `::placeholder` rule exists), the ghost and outline text fix (`components.css:385-389` covers the header only), the outline hover border, a wrapped `label.input` in an alert, `root-absolute.ts:35`'s `data:` case, the styled 404 (`internal/serve/shell.go:170-181`, `gate.go:46`), the Continue link and the wordmark's target (`login/link/+page.svelte:15-17`, `SiteHeader.svelte:59` points a member at an admin page), the phone gutter (`components.css:112`), the masked sign-in line, the interstitial lockup, W4.10's 44 px tier (`run.ts:5598`), and eleven W12.4 rules. Landed: the error page's onward link (`+error.svelte:25`) and the scheme toggle. Ruling 5's large sleeve and Permanent Marker belong to the album page |
| #58 | Open: the input shadow and the night keyline (`components.css:335`, `surface.css:43`), the mono utilities (`components.css:519-522`), and a loader for picked photos (`photos/` holds 233 files and no Go or web code reads them). Landed: the header link hover |
| #83 | Every redraft is open. PCF's retry line (`:124-126`) is about a refused album, not a dropped connection, and its Navidrome card (`:105`) belongs to the catalog, so no string of the deck replaces either one for one; the spec leaves PCF to #83. PCF still says "Private Recordings" (`:12`, `:143`, `:148`, `:156-163`) and "Navidrome" (`:105`, `:143-145`, `:160-161`). `TestAdoptedReasonsEqualPCF` (`internal/reject/reject_test.go:29`) pins nine reasons to literals, not to the PCF file |
| #84 | The server halves landed (PR #49). Open: AC 11's two client halves, `RequireMember`, and the tracks' entered names |
| #85 | The phone header, the alerts, and motion are ruled (hand-off ruling 8). The catalog line, the list view, filtering, the album page, and the phone grid need the catalog |
| #220 | Open: `enteredName` (`internal/intake/service.go:205`) checks blank and 512 bytes only |
| #8, #130, #132 | Open. The server-half spec left record 0027's sweep to this spec |

## Proposed decision records

Approval accepts each. The task named writes it to `docs/decisions/` as `Accepted` before the code that builds on it. Each
is given here in one paragraph; the task sets it under the four headings `scripts/check-records.sh` checks, with
its status, and keeps it within 200 words.

### 61. A list setting holds an ordered closed set, and a source's token is a file the server owns (`picture-settings`)

Context: an admin orders the picture sources and saves a source's token from the web (record 0070). A `KindString`
setting takes only a closed set, and every stored setting is listed, audited by value, mailed, and copied into each
store snapshot. Options for the token: a secret kind in the settings family, which rides every snapshot to the
backup remote; an environment variable, the plainest, as the session and mail secrets are, which only someone at
the server's shell can change; a file the server owns. Decision: the settings family gains `KindList`, an ordered
list drawn from a closed set, for the two orders and the two switch lists. A token is the file
`/var/lib/dubplate/tokens/<source>`, mode 0600, written through `internal/atomicfile` by three admin operations
behind a fresh sign-in. The save tries the credential with its service first and writes only on a yes. It is in no
settings row, snapshot, or backup, and no answer, log, doctor row, or command prints it. Consequences: holding it costs an admin entering tokens again after a disaster restore, which doctor's
row and the page both report. Undoing it means moving each file's value. `TestTokenIsNeverShown` holds it.

Geoff ruled the token's home in three steps on 2026-12-10. He first took the environment over the first draft's
secret setting, then said "We don't want to have external dependencies like age.", then ruled the environment out:
"We'll need a web-based way for the admin to manage the tokens", because "As a general rule, we want to minimize
an admin's interaction with the command line." Both design readers had named the environment as the plainer
option, and that view stands here as the one declined. Prior art, as the ruling names it: Sonarr and Radarr keep
their API key in a file in their app-data folder. The Servarr FAQ, read on 2026-12-10, says of authentication "you
will need need to edit `config.xml` which will be inside the" AppData directory, and its environment-variable page
says variables "override entries in config.xml", naming `SONARR__AUTH__APIKEY` as the example
(<https://wiki.servarr.com/sonarr/environment-variables>), so the API key is an entry in that file. Checked
2026-12-10.

### 62. Pictures are content-addressed files under the state directory (`picture-store`)

Context: covers and photos need bytes on disk, a backup, and a restore. Record 0032 puts the server's state under
`/var/lib/dubplate`. Options: blobs in the store, the plainest, which the backup already carries; files under the
library root, which the library sync would carry; a leaf of the state directory. A store holding about 350 KB a
picture sends every picture to the remote on every run, and a folder under the library root breaks record 0032
and needs a skip in every walker of that root. Decision: a picture is `/var/lib/dubplate/pictures/<2 hex>/<sha256>.jpg`,
written through `internal/atomicfile`, with a row in `pictures`. `internal/pictures` owns `pictures`, `covers`,
`artist_photos`, and `artist_carriers` (record 0033). The backup gains a third step for the leaf and the restore
copies it back, because a picture a member uploaded can't be fetched again. Consequences: holding it costs the
leaf in `deploy.sh` and the serve unit, and a backup and restore step. Undoing it means moving each file and
rewriting no row, since rows name hashes. `scripts/check-state-dir.sh` holds the leaf, and
`TestBackupCarriesThePictures` the backup.

Geoff ruled this on 2026-12-10 ("all as recommended"), over the first draft's folder under the library root, which
both readers had questioned against record 0032. The draft's walker skips (`countFiles` and the reconciler's walk in
`internal/backup`) are no longer needed, and no record supersedes 0032.

### 63. Every stored picture is re-encoded by the server (`picture-store`)

Context: pictures arrive from members and from other hosts. Options: store the bytes as received, the plainest;
check magic bytes and store; decode and re-encode. Decision: every picture is decoded under byte and pixel limits
and stored as a JPEG the server's own encoder wrote, so the serving route has one content type and no stored byte
came from outside. `golang.org/x/image` v0.49.0 decodes WebP and scales (`webp`, `draw.CatmullRom`); the standard
library has neither. Weighed and declined: `disintegration/imaging` and `nfnt/resize` (unmaintained), and an
outside program (record 0060). Consequences: holding it costs one generation of JPEG loss and one dependency.
Undoing it means a content type per row. `TestNormalizeRefuses` holds the limits.

### 64. Pictures are served outside the API and uploaded through it (`picture-store`)

Context: record 0053 makes every operation one JSON POST, and an image is neither JSON nor a write. Options: a REST
resource for both; multipart upload on its own route, the plainest; a GET subtree with a JSON upload operation.
Decision: `GET <prefix>/pictures/<sha256>.jpg` is its own subtree beside `tus`, gated to members, and answers only
stored bytes. A member's upload is the operation `upload_picture`, whose JSON carries the image as base64 under a
14 MiB body cap, so authorization still runs once before the body is read. Consequences: holding it costs a third
more bytes on an upload. Undoing it means a second authorization path. `TestPictureRouteAnswers` and
`TestServeHTTPRefusesBeforeAuthorizing` hold it.

### 65. Entered names are what a client supplied (`intake-names`)

Context: every row needs a title, and no column holds one before the unlisted route. Options: new display columns
with a migration, the plainest; names read from staged files on each request; the existing `entered_*` columns.
Decision: `create_submission` takes `entered_artist`, `entered_album`, and `entered_year` on every route, required
on the unlisted one. The probe fills an empty one from the files' tags and stores the release's names in
`match_candidate`. A reader shows the release's names when `mb_release_id` is set and the entered ones otherwise.
The catalog reads entered names only for a submission with no release. Consequences: holding it costs that rule in
the catalog's spec. Undoing it means a migration that copies two columns. `TestSubmissionNames` holds the
precedence.

### 66. The first accepted upload to carry an artist or a release may change its picture (`artist-rows`)

Context: Geoff ruled that the member who brought an artist in may change its photo, and admins any. Options: any
member; admins only, the plainest; the first carrier. Decision: `artist_photos` and `covers` record the submission
and member that first carried each MusicBrainz artist id and release id, in the order submissions reached
`accepted`. That member and every admin may change the picture. An unlisted album's cover and artists are keyed by
their submission, so its uploader holds the right and no row is shared by name: two members who enter one artist
name get two rows. A row with no member, such as one the catalog's folder-admit writes, is changed by admins only.
The actor comes from the session alone. Consequences: holding it costs the fill running in accepted order, and an
unlisted artist with one photo an upload. Undoing it is a change to one check. `TestFirstCarrierIsRecorded` holds
the rows in `artist-rows`, and `TestUploadPictureRefusesWithoutTheRight` holds the check in `picture-ops`, where a
`main` first reaches it.

A reader found the first draft's unlisted key, the case-folded name, merged two members' artists and lent one
member's right to the other. The key is now the submission.

### 67. The MusicBrainz client has a background lane (`artist-rows`)

Context: MusicBrainz allows one request a second, and a member's match must not wait behind photo lookups. The
class limiter was deleted as more than one server needs. Options: one shared lane, the plainest; a second client,
which would double the rate; a background lane. Decision: a background lookup goes ahead when no foreground caller
waits, or when four foreground turns have passed since the last background one. Under steady intake the lane keeps
one turn in five: eight workers' 104 seconds of probe requests stretch to 130, which with a 31-second backoff run
stays under the 180-second deadline, and one in four would leave 10 seconds of margin. The lane serves only each
artist's `url-rels` lookup, whose ids are stored on the first read, so the picker spends no allowance.
Consequences: holding it costs two counters in the client. Undoing it is cheap. `TestBackgroundYields` holds the
share on a fake clock.

A reader found the first draft's lane, which waited for an idle moment, could starve under steady intake. The
share above is the bound. The plain shared lane stays the reader's lighter option; it would let a compilation's
lookups sit ahead of a member's match.

### 68. A picture source is a fixed-host adapter (`source-walk`)

Context: the server fetches bytes from other hosts on a member's request. Options: fetch any URL a database names,
as MusicBrainz's `image` relation would have it, the plainest; a proxy; one adapter per source with fixed hosts.
Decision: each source declares its hosts, and the fetcher refuses every other host on each redirect hop, so no
client or database supplies a URL. Following a source's terms is the operator's call: a source whose terms bar
keeping a copy starts off, beside its note. Navidrome's external-agent order is adopted; its lack of a picker is
declined. Consequences: holding it costs an adapter per source. Undoing it means auditing every stored URL.
`TestFetchRefusesAnUnlistedHost` holds it.

### 69. The library keeps the first picture found, one for everyone, and tries a failed source again (`source-walk`)

Context: Geoff picked Jellyfin's model. Options: fetch every source's picture and choose later; Navidrome's fixed
order with no picker, the plainest; Jellyfin's ordered fetchers with a live picker. Decision: when an album reaches
`accepted`, the walk tries the enabled sources in the admin's order and keeps the first picture, through ids
MusicBrainz links and never a name search. One photo per artist and one cover per release serve every member: a
matched cover is keyed by its release id, as the catalog's album is a release id within a collection. A source
that failed is not a source with no image: a walk that kept nothing and met a failure runs again at 1, 5, and 30
minutes, 2 and 12 hours, then daily, eight tries, and a `none` or `fallback` row runs again when the admin's order
or switches change; `walk-retry` builds the schedule. The picker searches live and keeps only the picture picked. Consequences: holding it costs a
wrong first hit until someone changes it. Undoing it means a per-member table (forward hook 26).
`TestWalkKeepsTheFirst` and `TestWalkRetriesAFailure` hold it.

A reader found the first draft's single walk fixed a bad result for good after one outage. The schedule above
answers it.

### 70. The admin works from the web app (`spec-amendments`)

Context: dubplate is run by a small group, and its admin is often not the person who installed it. Geoff ruled on
2026-12-10: "We don't want to have external dependencies like age.", and "As a general rule, we want to minimize an
admin's interaction with the command line." Options: settings wherever each is cheapest to build, the plainest,
which leaves some in the environment file; every setting on the command line; every admin setting on the web.
Decision: dubplate's admin works from the web app. Any setting an admin needs to set or change gets a web control
and a home that needs no shell step, and names no outside secret manager. The command line is kept for the
operator's install, deploy, and disaster restore. Consequences: holding it costs a page control and an operation
for each such setting, as the source tokens show. Undoing it is cheap for one setting and means retraining admins
for all. Review holds it: a spec that adds an admin's setting names its web control.

Read against this record, the spec gives an admin no shell step: the source order, the switches, and the tokens
are all on "Covers and photos". Deploy, disaster restore, `doctor`, and `catalog`'s folder-admit stay the
operator's.

## Choices screened out

- The control system: it lives in the identity spec, a living reference, which `spec-amendments` edits.
- One rendered-row file and one copy module per page: a test layout.
- Web tasks built against intercepted operations: a build order.
- Polling for accepted submissions every five seconds: one constant.
- The candidate cache's size and lifetime: two constants.
- The fixture check against `openapi.yaml`: a test, chosen over generated TypeScript types because the package
  already loads the document with `kin-openapi` and checks it against the Go types.

## Geoff's rulings, 2026-12-10

Geoff answered the batch "all as recommended", then ruled on tokens as record 61 quotes, and gave the general
rule that record 70 holds. The spec's
"Geoff's rulings" table lists each. TIDAL is deferred to a backlog item whose text is in the spec's sweep table, and Spotify is back as a source since
Geoff made its app and the probe above answered; Apple Music is dropped, since its terms allow artwork only with Apple Music playback. "FLAC" stays
in the page intro as a W8.2 exception. Geoff reviews the deck and the eight drafted refusal strings at the
uploader sitting. His last two rulings: "Make sure our UI design has a thoughtful and consistant way to provide
directions", which the setup pages answer by `COMPOSITION.md` "Setup pages" (mockup at `9e1762f5`), and "You can
update the spec, and then we're gtg."

## The readers' note on weight

Both design readers found five sources, a live picker, per-artist rights, and 20 tasks heavier than a small
group's upload page needs. Geoff ruled each of those features (hand-off rulings 1 and 3 to 6), so the spec keeps
them and no task is cut.

## Minutes

From merged pull requests: #46 78 minutes for 610 changed lines, #47 53 for 760, #48 73 for 2,335, #36 (web) 220
for 6,199, #41 (documents) 8 for 431. Each task adds 10 for the shared heavy lane.

## Checks run before approval

| Check | Output |
| --- | --- |
| `claude-worktree-busy .` | exit 0 |
| `go test ./internal/intake/ -run 'TestProbeStoresTheCredits' -v`; `go test ./internal/ops/opshttp/ -run 'TestRenderedFixturesValidate' -v` (the amended done items) | `[no tests to run]` for each |
| Block O's helpers, sourced from the spec on 2026-12-10: `outside spec-amendments`; `git diff --numstat` on the exclusions; `nonet ./internal/config/` | nothing; nothing; `ok` |
| Block O's pairwise loop, and a stricter read of the same seven sets that also compares each pair's globs by prefix and by tracked file | nothing; 54 pairs, none sharing a path |
| The last update's done items, run as written on 2026-12-10 | `spec-amendments` 1: `3`, fifteen texts. `page-shells` 3: eight ids. `setup-pages` and `covers-admin` 1: no such file. `spotify` 3: no such directory. `TestTokensSpotify`, `TestSpotifyStartsOff`: `directory not found`. `TestAPI_SourceTokens`: `[no tests to run]`. Block O: nothing; the stricter read, 7 sets and 79 pairs over 24 tasks, none sharing a path |
| The token rulings' done items, run as written on 2026-12-10 | `TestTokens`, `TestListSettingsRoundTrip`: `directory not found`. `TestAPI_SourceTokens`, `TestPictureSettingsAreRegistered`: `[no tests to run]`. `TestProductionRegistry`, `TestDocument`: `ok`. `go doc ./internal/ops OpSetSourceToken`: no symbol. Record 0070: no such file, both quotes missing. `check-state-dir.sh`: `(auth store)`. Block O: nothing; the stricter read, 7 sets and 59 pairs, none sharing a path |
| The rulings' new done items, run as written on 2026-12-10 (the environment-key items among them were later dropped) | `bash scripts/check-state-dir.sh`: `DUBPLATE_SERVER_LEAVES=(auth store)`, `state-dir agreement holds.`, exit 0. `TestProductionRegistry`, `TestAPI_NoNonStoreValueReachesTheWire`: `ok`. `TestServeRefusesAMissingPicturesLeaf`, `TestBackupCarriesThePictures`, `TestPicturesGuard`, `TestRestoreBringsThePicturesBack`, `TestAPI_EnvironmentKeysSayWhetherTheyAreSet`: `[no tests to run]`. `TestDiscogsClass`: `directory not found`. `go doc ./internal/ops SettingEntry`: no `Set` field. `missing` on the web surface standard: one text. Block O: nothing; the stricter read, 8 sets and 65 pairs, none sharing a path |
| Each done item rewritten on 2026-12-10, run as written | `spec-amendments` 1: `3`, twelve texts; 2: seven texts, `0`, three texts, `1`. `control-system` 1: nine ids. `page-shells` 3: six ids. `picture-ops` 1: four texts, `--- PASS`. `go test ./internal/intake/ -run 'TestCreate'`: `ok`. `go doc ./internal/ops SubmissionSummary`: five fields, no name. `TestSecret`, `TestNotFoundIsOneDocument`: `[no tests to run]` |
| `check-backlog --due` | `BACKLOG.md:832: #219 carries no date`, `BACKLOG.md:840: #220 carries no date`, exit 0 |
| `claude-sessions` | only the brainstorm session works in this repo |
| The denials log, 2026-11-09 to 2026-12-09 | 167 rows; in this repo, scripted Go rewrites (`sed -i`, `gofmt -r`, Python), `git reset --hard`, a source tarball download, and `go run <pkg>@<version>` |
| `grep -c DISCOGS_TOKEN ~/.local/secrets`; the registry; `claude-pass item list` over Infrastructure and Projects | `1`; `DISCOGS_TOKEN` is registered; no item or name for TIDAL, Spotify, or Apple |
