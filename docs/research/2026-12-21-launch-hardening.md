# Research: launch hardening

Evidence for `docs/specs/2026-12-21-launch-hardening.md` (`spec`). Code is read at master `89eb0f83`. Every probe
ran on pavilion on 2026-12-21 unless it names orpheus.

## Code read for each item

| Item | What the code does today | Source |
| --- | --- | --- |
| #401 | `Create` stores the 16-byte secret in `shares.token` beside `lookup`; `List` rebuilds each link from `token`; the route reads `s.token` and compares it in constant time after the lookup | `internal/share/share.go:105-130`, `:273`; `internal/share/route.go:168-179` |
| #401 | `url` is required in the OpenAPI `Share` schema, and `getShares` fills it from `shareLink(sh.Token)` | `internal/harness/subsonic/data/openapi/openapi.json`, `Share.required`; `internal/subsonic/shares.go:186` |
| #401 | The auth leaf's key is 32 random bytes, mode 0600, in no backup, minted by serve | `internal/apppass/key.go:21-75`; record 0083 |
| #395 | `Create` checks one item and its visibility; nothing counts a member's live shares | `internal/share/share.go:93-131` |
| #397 | A request with no well-formed cookie gets a new random cookie, and `listenerKey` hashes the address key with it, so each cookieless request is a new listener | `internal/share/route.go:190-219`, `:534-542` |
| #406 | `openRegular` calls `root.Open` before its regular-file check, in two copies | `internal/subsonic/media.go:244-258`; `internal/share/route.go:480-497` |
| #406 | Precedent for `O_NONBLOCK` on such an open | `internal/intake/folder.go:366-368`; `internal/apppass/key.go:80-82` |
| #396, #400 | A removed member's API key answers error 40: `byKey` finds the live row (`verify.go:257-262`), `admit` refuses it as removed, and `subsonic/auth.go:56` maps `ErrRefused` to wrong credentials; an unknown key is error 44 (`auth.go:54`). A cleared `lookup` would turn it into 44 | the same lines |
| #396, #400 | `RemoveMember` tombstones the row, deletes `member_preferences`, and calls `Revoke` in one transaction; it touches no share or app password; the web channel builds its roster at `servewire.go:114` and the command line at `member.go:83` | `internal/member/roster.go:539-569` |
| #396, #400 | Only an owner writes its table; another package calls the owner's function with its transaction | record 0033; `TestTablesAreWrittenOnlyByTheirOwner`, `internal/store/owners_test.go:315` |
| #402 | `logRefusal` writes `boundedPath(r.URL.Path)`, the first 256 bytes of the path | `internal/serve/shell.go:259-285` |
| #351 | `securityHeaders` sets `X-Content-Type-Options`, `Referrer-Policy`, and HSTS when enabled, and no `Cross-Origin-Opener-Policy` | `internal/serve/headers.go:28-39` |
| #398 | The member bucket keys on the member's user id, `string(c.user[:])`, from every address: 10 failures a minute; the address bucket allows 30. `limit_test.go:97` and `:162` spread failures over many addresses and rely on that | `internal/apppass/limit.go:16-20`; `internal/apppass/verify.go:104-112`, `:159-160` |
| #398 | An app password's plaintext is 24 random bytes | `internal/store/migrations/0016_app_passwords.sql:4-6` |
| #388 | A refused credential logs `bounded(cred.Username)` as typed | `internal/subsonic/server.go:180-183` |
| #399 | `stream` and `download` meter each answer; nothing bounds their rate | `internal/subsonic/media.go:49-135`, `:233-240` |
| #399 | The only existing refusal text on a media path is error 0 `The server could not read the file.` | `internal/subsonic/media.go:184-187` |
| #404, dropped | `ReadTotals` bands each row's bytes and tracks, and returns `WeekStreams` exact over 7 days of whole hours; `internal/ops/opshttp/volume_test.go:263`, a barred path, pins `WeekStreams: 4` | `internal/volume/ops.go:16-24`, `:64-95` |
| #404 | `Totals` is read by `servewire.go:554`, `internal/ops/volume.go:45`, and `web/src/lib/api/volume.ts:114`, all barred, so its shape stays | the same lines |
| #391 | One ffmpeg run writes six rungs with no size limit; a failed encode is marked and passed over until restart | `internal/copies/encode.go:33-89`; `internal/copies/sweep.go:122-155` |
| #227, #433, #347 | The serve unit has no `MemoryMax=`, no `GOMEMLIMIT`, no time-sync ordering, and the `RemoveIPC=` comment the item quotes | `systemd/dubplate-server-serve.service` |
| #385 | Serve mints a key when the file is absent; doctor reads no key fact | `internal/apppass/key.go:55-60`; `cmd/dubplate-server/doctor.go:43-79` |
| #384 | 0.8 leaves backups to the operator (#198, Geoff, 2026-11-29), and the operator's copy holds the auth leaf (#103) | `BACKLOG.md` #198, #103 |

## Probes

### The shell's answers to `;` and case variants

A scratch test, deleted after the run, sent six paths through `newTestShell` with a subtree `echo` under the test
prefix `/anchor`:

```text
/anchor;x/echo/a -> 404 reached=false
/anchor/echo;x/a -> 404 reached=false
/anchor/echo/a;b -> 200 reached=true
/ANCHOR/echo/a -> 404 reached=false
/Anchor/echo/a -> 404 reached=false
/anchor/echo/a -> 200 reached=true
```

A `;` past the subtree name reaches the handler, and the other four ambiguous paths fall through to 404 with no
refusal record. That is
the gap #43 names (HISTORY.md:6759-6766). The recorded sessions are built by the recorder from `*.spec.json`, so
none shows what a real client sends, and the percent-encoding revisit has no evidence to rest on.

### Dropping the token column

```bash
sqlite3 :memory: "PRAGMA foreign_keys=ON; <users, tracks, albums stubs>; <0020_shares.sql>; <one share row>;
  ALTER TABLE shares DROP COLUMN token; UPDATE shares SET deleted_at = created_at WHERE deleted_at IS NULL;
  PRAGMA foreign_key_check; PRAGMA integrity_check; SELECT name FROM pragma_table_info('shares');"
```

Output: `ok id user_id lookup track_id album_id description created_at expires_at pause_at paused_at resumed_at
deleted_at`. The CLI is SQLite 3.55.0; `modernc.org/sqlite` v1.64.0 is built against SQLite 3.53.4 (`go doc`), and
`DROP COLUMN` exists since 3.35.

### ffmpeg's size limit

A 10-second sine FLAC, encoded with the encoder's argument shape to four outputs, each `-fs 65536`:

```text
exit 0
65663 m128.mp3
66081 m256.mp3
92092 o128.ogg
78455 o64.ogg
```

ffmpeg exits 0, and each output stops a little past the limit on its own; uncut, each would be 80,000 bytes or more.
The encoder must therefore read each output's size and fail one at or past the cap.

### Whether `internal/member` can call the owners

`go list -deps` of `internal/share` and `internal/apppass` holds no `internal/member`, but their in-package tests do:
`internal/share/route_test.go`, `internal/apppass/admin_test.go`, `members_test.go`, `seal_test.go`, and
`verify_test.go`, with `internal/catalog/collection_test.go` and `internal/volume/fixture_test.go`, all `package`
of their own directory, import `internal/member`. An import of `share` from `member` would make each a test import
cycle. Triggers already write in migrations (`0017_wire_ids.sql:31`, `0018_search.sql:20-30`), and
`TestTablesAreWrittenOnlyByTheirOwner` scans Go source only (`internal/store/owners_test.go:315`).

### orpheus, read-only as `geoff`

```text
$ free -b
Mem:      8134725632  1918468096   306008064   129134592  6342074368  6216257536
$ df -B1 /var/lib /srv
/dev/sda1      80321626112 38018387968 38988972032  50% /
$ systemctl is-enabled systemd-time-wait-sync.service systemd-timesyncd.service chrony.service chronyd.service
not-found / not-found / enabled / alias
$ systemctl is-enabled chrony-wait.service
disabled
```

`chrony-wait.service` orders itself `Before=time-sync.target` and is disabled, so nothing pulls the target in today.
systemd.special(7): "Services where accurate time is essential should be ordered after this unit, but not pull it
in." `After=time-sync.target` therefore orders nothing on orpheus until household-it enables `chrony-wait.service`.

### The library against orpheus's disk

`find ~/Music -name '*.flac'` finds 1,296 files, 43,463,020,779 bytes, 282,624 seconds (78.5 hours) by `ffprobe`. The
six rungs sum to 864 kbps, 108,000 bytes a second, so the copies come to about 30.5 GB. The library and its copies,
about 74 GB, are past orpheus's 38.99 GB free, and the library alone is past it. This is a launch finding for Geoff's
session to file; `copy-cap`'s floor is the normal state on that disk until it grows.

## Searches behind the file list

| Search | Hits | Use |
| --- | --- | --- |
| `grep -rln 'subsonic.Config{\|subsonic.New(' --include=*.go .` | 15 | `playbackwire.go` and `rest_contract_shares_test.go` matter: only a share answer reads the key, a nil key refuses `createShare`, and no other constructor's test or recorder makes a share (`grep -n -i share` on each), so the other 13 need no edit |
| `grep -rn 'INSERT INTO shares' --include=*.go internal cmd` | 2 | `internal/volume/share_test.go:30` and `internal/subsonic/shares_test.go:194` name `token`, so `share-store` edits both |
| `grep -rn '0021' internal/store/*_test.go cmd/dubplate-server/*_test.go` | 3 | `schema_test.go:328` pins each migration's hash, `inspect_test.go:89` lists pending names, and `open_test.go:28` names the migrations |
| `grep -rln 'shares' --include=*.go cmd/dubplate-server` | 7 | `olderstore_test.go:42` maps each version's tables; `rendered_test.go`, `serve_test.go`, and `routes.go` use the word in prose |
| `grep -rn 'func openRegular' --include=*.go internal` | 2 | both copies |
| `grep -rn 'Referrer-Policy' --include=*.go cmd internal` | 8 | `serve_test.go:1195-1199` checks each header by name, so a new header breaks nothing barred |
| `grep -ln 'internal/member"' internal/{share,apppass,catalog,volume}/*_test.go` | 7 | each an in-package test, so `member` cannot import `share` or `apppass` ("Whether `internal/member` can call the owners") |
| `grep -rn -i 'week_streams' web/scripts/rendered internal/ops/opshttp` | 6 | the rendered row reads `fixtures/served_volume/full.json`; `opshttp/volume_test.go:232` expects `0` for no rows, which banding keeps; `openapi.yaml:667-670` says both windows end at the hour |
| `gh pr diff 141 --name-only`; `gh pr diff 125 --name-only` | 21; 4 doctor files | a migration task adds `internal/store/testdata/fixtures/00NN_*.sql`; a doctor row touches `doctor_test.go` |
| `grep -rln 'window.opener\|window.open(' web/src` | 0 | no page opens a window or reads its opener; every `target="_blank"` link sets `rel="noopener"` |
| `grep -n 'apppass' cmd/dubplate-server/doctor.go` | 3 | `addressCountRows` is the apppass doctor seam |

## Minutes

`task-report --since 2026-12-16 --repo dubplate`: planned path median 85, actual median 86 and p90 150, CI wait
median 66.6, local gates median 36.0, and 1,521.5 minutes of lock wait behind other gates across 52 pull requests.
The lock wait is about 29 minutes a pull request, and the p90 of 150 is past a 65-minute task's 130-minute clause,
so the slot rule caps task sessions across both chains at three.

## Spend

`claude -p "/usage" --model haiku` on 2026-12-21: `Current week (all models): 40% used`, `Current week (Fable): 8%
used`, resetting Dec 25, 11 pm America/Anchorage. Nine Opus tasks at 1 to 2 points each need 9 to 18 points.

## The denials log

`~/.local/state/claude-denials.jsonl` holds 19 dubplate refusals since 2026-11-21, the same 19 member-state read:
scripted rewrites of tracked files, `sed -i`, `git reset --hard`, `gh pr merge` in a task session, a
`.gitleaksignore` rewrite, and cross-worktree edits. No task here needs any of them.

## Merge terms against merged pull requests

With member-state's spec as `spec`: `reviewed 153` and `reviewed 146` print `same`; `taskscore 153` prints
`{"verdict":"accept","openFindings":1,"unmet":0}`; `outpr 153 state-grade` and `outpr 146 prune-history` print
nothing; `gated 153` and `gated 146` print `ok`; `fails 146` prints `4`. With the hardening spec as `spec`, `barredpr 154` prints the nine `web/` paths `fe-static` changed,
and `barredpr 146` prints `cmd/dubplate-server/servewire.go`.

## Today's output of shared checks

`nonet ./internal/share/ ./internal/member/ ./internal/serve/ ./internal/apppass/ ./internal/subsonic/
./internal/volume/ ./internal/copies/` prints seven `ok` lines and no `--- SKIP`. The same helper over `./internal/store/ ./cmd/harness/
./cmd/dubplate-server/` prints three `ok` lines and no `--- SKIP`; no listed package prints `[no test files]`. `TestRestContractShares`,
`TestTablesAreWrittenOnlyByTheirOwner`, and `TestLayering` print `ok`. `bash scripts/check-records.sh` prints
`check-records.sh: 92 records checked, 0 problems.` A test name that does not exist in a touched package prints
`ok ... [no tests to run]` in all seven.

## Proposed records

### 93. A share's link is derived from its id under the server's key

`## Status` Proposed. Written by `share-store`.

`## Context` Record 0088 keeps a share as a row, and `0020_shares.sql` stores its token beside its lookup, so a read
of the store or a restore copy yields every working link (#401). `getShares` must still answer each link, since
OpenSubsonic requires `url`. The options are the token stored, the lookup alone with no link to list, a token sealed
under a key, and a token derived from the share's id under a key outside the store. Record 0083's key is the one
secret serve keeps outside the store and every backup.

`## Decision` A share's token is the first 16 bytes of HMAC-SHA256 over its id, under a subkey of record 0083's key
labeled `dubplate share link v1`. `shares` keeps the token's SHA-256 as `lookup` and no token. `getShares` derives
each link again, and leaves out a share whose derived token no longer matches its lookup.

`## Consequences` The store file alone, or a copy of it, yields no link; a copy of the whole state directory still
does, since it holds the key. A replaced key ends the listing of every share, and each old link serves until it
expires. Undoing it means a migration that stores tokens again, for new shares only. `TestShareToken` and
`TestShareLinkDerived` hold it.

### 94. A removal ends a member's shares and app passwords in the store

`## Status` Proposed. Written by `removal-cleanup`.

`## Context` Removal tombstones a member and bumps their epoch, but leaves their shares and app-password secrets
stored, so a re-add serves the old links and a regression in either check revives the old passwords (#396, #400).
Record 0033 has an owner write its table with the caller's transaction, but `internal/member` cannot import
`internal/share` or `internal/apppass` without a test import cycle, and a hook's wiring sits in a file another chain
holds. The options are a hook, an import, and a trigger. The plainest that every channel meets is a trigger.

`## Decision` A trigger on `users`, when `tombstoned_at` goes from NULL to a time, sets `deleted_at` to that time on
each of the member's shares not yet deleted, copies each live app password's `lookup` into `app_password_retired`,
and sets `revoked_at` to that time and clears `secret` and `lookup`. `byKey` answers a lookup found in
`app_password_retired` as refused. A re-add revives neither.

`## Consequences` Every removal channel ends both in its own transaction, and a removed member's old links and app
passwords never work again, and a removed member's key still answers error 40, as a removed member's does today.
The trigger writes tables their owners also write, the one place outside an owner's Go. Undoing it means a migration that drops the trigger. `TestRemovalEndsSharesAndAppPasswords` holds it.

## Backlog sweep

Scoped to the `### launch` items this spec takes or names, and the On touch items its Files lines match. `spec`,
"Backlog sweep", lists the verdicts.

| Item | Evidence |
| --- | --- |
| #401, #395, #397, #396, #400, #402, #351, #398, #399, #391, #385 | open on master, each at the line "Code read for each item" names |
| #404 | dropped: a barred test pins its number, and banding does not meet its goal |
| #43 | the `;` and case gaps are open by the probe; the percent-encoding revisit has no evidence |
| #406, #388, #227, #433 | unplaced; each is open at its line |
| #347 | On touch `systemd/dubplate-server-serve.service`; the comment is unchanged |
| #384 | waits on #198, since the operator's restore brings the auth leaf back too |
| #345 | no workstation check can show the rollback runs |
| #15 | On touch `internal/serve/shell.go`; a probe-warning fix outside this spec's items |
| #186, #149 | On touch `cmd/dubplate-server/doctor.go`; neither is a hardening item |
