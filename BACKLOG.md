# BACKLOG

> Individual work items. Managed by `/log-issue`. Initiatives live in `~/Projects/initiatives`; an item that
> belongs to one carries that initiative's id as its tag. The milestone order is "Milestones to 0.8" below.

## Milestones to 0.8

Milestones run one at a time in this order, and a later spec may regroup its tasks.

Landed: `foundation`, `corpus`, `matcher`, `shadow` (its program was deleted on 2026-10-05), `auth`, `store`,
`tag-io`, `streamer-1` to `streamer-3`, `admin-api-1` (the versioned API's cookie mount, member removal and
demotion, the settings write path with its re-authentication gate, the roster verbs, and the members and server
settings pages; the roster API is retired), and `intake-1` (the intake core: the tus upload, the gate, the verdicts,
and the `/api/v1` submission operations).

1. **`cleanup`**. PR checks, a faster gate, and the review's store, web, and ops findings. Takes the cleanup milestone's
   spec.
2. **`engine`**. The review's matcher, MusicBrainz, tag I/O, and harness findings, after which the process-citation
   leg gates. One spec, built in a worktree. Takes #110 to #115 and the citation part of #125.
3. **`structure`**. Moves the Go code into the shape the later milestones build on, changing nothing a person sees, and
   takes TypeScript 7 and the Node 26 types in its sweep (Geoff, 2026-11-20). Takes the structure milestone's spec.
4. **`intake`**. A member uploads an album and sees its verdict: the match probe, the uploader page, and resume. Ends
   in Geoff's uploader sitting. Takes `intake-2` and `intake-3`; #92's three rulings open the spec; #126.
5. **`catalog`**. An accepted album enters the library: collection writes, the admission pipeline, the catalog, and
   the folder-admit command that brings in music already on disk. Takes the old `admin-api-2`, `pipeline`, and
   `migration`.
6. **`playback`**. A client signs in and plays a track: streamer slices 3 to 6. Takes the first part of the old
   `streamer`.
7. **`queue`**. An admin settles a held album: the decision queue under `strict`, streamer slices 7 and 8 without
   smart playlists, and the built-ins without lifecycle hooks. Takes the old `queues`, `builtins`, and the rest of
   `streamer`.
8. **`library`**. A member browses the library on the web: the album page, the grid and list, filtering, and buy
   links. Takes the old `library-web-1`.
9. **`launch`**. 0.8.0 on the box: deploy and hardening fixes, the whole-system check, the first launch with Geoff's
   sitting, and the clean-up after it. Takes the old `integration`, `cutover`, and `closeout`; #106 and #107.

`catalog` needs `intake`'s accepted state. `playback`, `queue`, and `library` each need the catalog, and `queue` comes
before streamer slice 7, which reads it. `engine` depends on nothing after `cleanup`, and `structure` follows `engine`. Each milestone's carried work is the
items tagged `#milestone:<name>`.

### Old names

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
| 9 | `pipeline` | none | `catalog` |
| 10 | `migration` | none | `catalog` |
| 11 | `builtins` | none | `queue` |
| 12 | `streamer` | `streamer-1` to `streamer-3` (slices 1, 2a, 2b) | `playback` for slices 3 to 6, `queue` for slices 7 and 8 |
| 13 | `queues` | none | `queue` |
| 14 | `admin-api` | `admin-api-1` (14a) | `catalog` |
| 15 | `integration` | none | `launch` |
| 16 | `cutover` | none | `launch` |
| 17 | `closeout` | none | `launch` |
| none | `library-web-1` | none | `library` |

Renames: `gate-1` is now `cleanup-ci` and `cleanup-gate`. `web-shell-1` is now `cleanup-web`. `cleanup-engine` is
now milestone `engine`.

## Open

- [ ] #202 `CLAUDE.md:34-35` says the `dubplate-build` skill's "Gate" section holds the import-graph tests, and PR #41 (`new-records`) moved that paragraph's rule into record 0056, so the pointer now leads nowhere. Repoint it at the record, or at `.golangci.yml:38-39`, which still enforces the broader rule. Found by `new-records` (PR #41) #improvement #infra (2026-11-30)
- [ ] #201 Record 0060 says only `internal/backup` runs an outside program today. That holds for the server, but the harness and `tools/close-evidence` also run one, and the record's Decision exempts both. Reword the sentence, as a new record that supersedes 0060 (record 0023). Found by `new-records` (PR #41) #improvement #infra (2026-11-30)
- [ ] #200 Record 0051 says the store is in `/var/lib/dubplate/store/`. In code the root is `<DUBPLATE_STATE_DIR>/store` and the state directory has no default, so the path holds only on the box. State the rule in terms of the state directory, as a new record that supersedes 0051 (record 0023). Found by `new-records` (PR #41) #improvement #store (2026-11-30)
- [ ] #199 Write the transcoding spec that amends the streamer spec's "Streaming and transcoding"
  (`docs/specs/2026-09-07-streamer-2-0-design.md:511`) from `docs/research/2026-11-29-ios-streaming.md`. Every
  lossy copy is made ahead of time, at intake and in one backfill, and served as a complete file with ranges:
  Ogg Opus at 128, 96, and 64 kbps first, MP3 at 256, 192, and 128 kbps as the fallback, with ffmpeg as an
  outside program and the latest iOS as the floor. It removes the fill-while-read cache, `Accept-Ranges: none`,
  and offset seeking, names the approved client roster, and carries the research file's device checks. Left
  alone, the streamer slices build the live-encode design the research replaced. Source: Geoff's transcoding
  rulings, 2026-11-29 and 2026-11-30, and the records plan (`docs/specs/2026-11-29-records-plan.md`)
  #milestone:playback #feature (2026-11-30)
- [ ] #198 Write the spec that retires `internal/backup`, the `dubplate-server backup` verb, and rclone, and drops
  `flac` from the box's packages (`cloud-init/user-data.yaml:127`), then trims rung 16's backup scope
  (`docs/specs/2026-10-05-rungs-12-16-replan-design.md`). Geoff ruled on 2026-11-29 that 0.8 leaves backups to
  the operator. Left alone, the binary ships a verb, a package, and two host tools that 0.8 no longer offers.
  Source: the records plan (`docs/specs/2026-11-29-records-plan.md`) #improvement #arch (2026-11-30)
- [ ] #197 `internal/auth/doc.go:12` says "The import test in internal/settings holds that line", but the test
  is `TestConfigurationStaysInConfigFiles` in `internal/archtest/confighomes_test.go:47` since `harness-shape`
  (PR #35). Left alone, a reader looking for the rule's check opens the wrong package. Found by the records plan
  (`docs/specs/2026-11-29-records-plan.md`) #arch (2026-11-30)
- [ ] #196 `TestRestore` checks the closing line against the code's own constant: `cmd/dubplate-server/restore_test.go:318`
  and `:356` build the expected text with `restoreRotation`, the const `restore.go:24` prints, so a reworded or
  emptied instruction still passes. Compare against the literal text. Found by PR #25's `cmd` read
  #test (2026-11-29)
- [ ] #192 A FLAC chain of more than 1024 metadata blocks is refused as `tags_too_large`, whose wording says a tag
  block is too large. `tagio` returns `ErrTagsTooLarge` for the block count
  (`internal/engine/tagio/container.go:147`) and for one oversized tag block alike, and the gate maps both to
  `tags_too_large` (`internal/intake/gate/file.go:189`). Ruled by Geoff on 2026-11-29 ("go with your
  recommendations"): refuse a chain over the block bound as `corrupt`, with no new reject code, since a real album
  never carries that many blocks. Split the block-count error from `ErrTagsTooLarge` and map it in `codeOf`. The
  gate's accept path is an `auth-data` path, so the work gets a failing-first test and a mutation proof. Found by
  PR #34's review (`engine`) #bug #upload #milestone:intake (2026-11-29)
- [ ] #193 `required: [va]` in the matcher's tunables drops every non-VA release, where beets filters nothing.
  beets tests a required field against `None`, and `va` is a `bool` that defaults to `False`, never `None`. The Go
  check is `!i.VA` (`internal/engine/matcher/candidate.go:57`). The `year`, `original_year`, and `mediums` fields
  diverge the same way where beets holds 0 rather than `None`. Ruled by Geoff on 2026-11-29: make `va` match beets,
  so requiring it filters nothing, and settle the three integer fields the same way in the same change. It rides
  with `intake-2`'s match probe, the first caller that sets `required`. Found by PR #34's review (`engine`)
  #bug #pipeline #milestone:intake (2026-11-29)
- [ ] #189 A separate-tracks ZIP and a loose upload treat the same MP3 differently. `walkZIP`
  (`internal/intake/gate/zip.go:132`) drops a member outside the allowlist as an extra with an `extras_dropped`
  warning, so an MP3 in a ZIP passes with a warning. A loose MP3 is refused with `bad_extension`
  (`internal/intake/gate/manifest.go:72`). A ZIP holding only MP3s is refused as `no_audio`, though it holds music.
  Ruled by Geoff on 2026-11-28 (his "go with your recommendations"): a recognised music file in a format the
  allowlist doesn't admit is a `bad_extension` refusal in a ZIP too, and `no_audio` means an archive with no music
  file of any known extension. The gate's accept path is an `auth-data` path, so the work gets a failing-first test
  and a mutation proof. Found by PR #33's review (`server-data`, checklist line 100) #bug #upload #milestone:intake (2026-11-28)
- [ ] #190 A collection whose allowlist shares no format with the library's renders "This isn't one of the formats
  the library keeps ()." `narrow` (`internal/intake/limits.go:222`) leaves an empty list and `joinFormats`
  (`internal/reject/reject.go:193`) returns an empty string for it. Ruled by Geoff on 2026-11-28: refuse the
  collection where its allowlist is saved, so no collection holds a list the library can't admit, and invent no
  member-facing copy for the state. Found by PR #33's review (`server-data`, checklist line 114) #bug #upload #milestone:intake (2026-11-28)
- [ ] #191 A submission event's `bad_extension` reason can show the FLAC-only wording whatever the collection admits.
  `reject.Lookup` and `reject.Of` (`internal/reject/reject.go:160`) always return it, and only
  `BadExtensionFor` names the formats. Ruled by Geoff on 2026-11-28: every render path names the collection's
  formats, which closes the event-reason bypass of `reasonReader` (`internal/intake/service.go:298`).
  The difference shows once a collection admits a second format, so it ships with that work or with `intake-2`,
  whichever comes first. Found by PR #33's review (`server-data`, checklist line 21) #bug #upload #milestone:intake (2026-11-28)
- [ ] #177 The option structs and probe the health-check move added take a zero value unguarded: a nil
  `Client` reaches `Fetch` (`internal/engine/matcher/unidecode/install.go:143`), a zero `FeaturesTimeout` is
  passed straight to `featuresStatus` (`internal/backup/doctor.go:69`), and `probeExchange` sets a connection
  deadline only when its context carries one (`internal/serve/doctor.go:317`), so a silent server hangs the
  probe otherwise. The nil `Geteuid` panics in `StoreRowStatus` and `Install` merge into the architecture read's
  findings at `internal/auth/doctor.go` and `unidecode/install.go`. Each has one production caller that fills
  every field; decide with #170 whether a constructor or default refuses them. Found by `structure-doctor`'s
  readers (PR #25) #improvement #arch *(swept 2026-11-23)*
- [ ] #178 `member list` reads the roster on `cmd.Context()` with no deadline (`cmd/dubplate-server/member.go:210`) while it holds the store open in write mode, so a stalled read keeps the write handle and the operator's terminal until interrupted; only the open is bounded (`:202`). Bound the read as `add`, `remove` and `demote` are, or say why it is exempt. Found by `structure-doctor`'s readers (PR #25) #improvement #auth (2026-11-23) *(swept 2026-11-23)*
- [ ] #186 Pin the order of `doctor`'s fixed probe rows (members through music volume) with a test.
  `cmd/dubplate-server/doctor_test.go` pins the registry rows line by line, but nothing fails if a change
  reorders the fixed rows that `runDoctor` adds first. Found by the security review of PR #27, which checked
  the order by reading. #improvement #ops *(2026-11-23)*
- [ ] #179 `doctor` prints "disabled" for an integration class whose flag fails to parse (`cmd/dubplate-server/doctor.go:123`): `class.Enabled`'s error is dropped, so a malformed value reads as an intentional off. Print the refusal, as the other rows do. Found by `structure-doctor`'s readers (PR #25) #improvement (2026-11-23)
- [ ] #180 The setting rows echo the raw environment value of any setting (`cmd/dubplate-server/doctorrows.go:110-112`, `env %q not checked against the store`), including one marked `Sensitive`, which `settingTraits` only labels (`:119`). No registry setting is `Sensitive` today, so nothing leaks yet; the first one that is would print its secret to doctor's output and any log of it. Redact the value for a `Sensitive` setting. Found by `structure-doctor`'s readers (PR #25) #security (2026-11-23)
- [ ] #182 The unidecode table checks follow symlinks and read without a size cap: `os.Stat` on the state directory and leaf (`internal/engine/matcher/unidecode/install.go:65`, `:74`) and `os.ReadFile` of the table (`doctor.go:17`, `install.go:90`, `:116`). A leaf that is a symlink passes the owner check against its target, and an oversized file is read whole into memory (the wheel download is capped at `fetch.go:39`, the file is not). Use `Lstat` and a limited read. Found by `structure-doctor`'s readers (PR #25) #security (2026-11-23)
- [ ] #183 The backup remote row prints rclone's last stderr line as-is (`internal/backup/doctor.go:165`), and the unreachable-remote fallback prints the raw error (`:168`). An rclone error line can carry the remote's URL or an account name, and doctor's output is pasted into reports. Print a fixed phrase with the exit status, or scrub the line. Found by `structure-doctor`'s readers (PR #25) #security (2026-11-23)
- [ ] #184 Two comments are stale after the health-check move: `openOperatorStore`'s doc says "both verbs" (`cmd/dubplate-server/member.go:51-57`) though `add`, `remove`, `demote`, `settings reset` and `list` now open the store through it or `withStore`, and `TestDoctorBoundaryProbe_EndToEnd` says "the shell newServeShell builds" (`cmd/dubplate-server/doctorrows_test.go:362`) though it calls `newServeShellVia` on a fixture tree. Found by `structure-doctor`'s readers (PR #25) #docs (2026-11-23)
- [ ] #148 Restore-seal and intent hardening from `cleanup-store`'s reads (PR #14), none blocking. Before any deploy of this branch, check the box's store leaf for a restore-intent record, because the flat wire shape refuses an old nested one with `restore --resume` refusing it too (or bump `intentFormat` so the refusal names the cause). Pin `SealStage`'s call in `StageFile` with a test, since nothing fails if it is deleted. Make `Record` require a sealed stage, not only a verified one. `SealStage` chmods and opens the stage path before `verifyStage`'s `Lstat`, so lstat first or open with `O_NOFOLLOW`. Comment `RestoreIntent` as the on-disk wire. Refuse `into_nonempty` without `library_root`. #improvement #store *(swept 2026-11-23)*
- [ ] #149 Lock and bounds tidy-ups from `cleanup-store`'s reads (PR #14), none blocking: document on
  `ServeOptions.MigrationWait` that zero waits on the context alone (`waitLock` with a zero bound is unbounded;
  `OpenWrite` now reports a context deadline over the busy error); and make `doctor.rowStatuses` report a leaf
  that is not a `KeyError` instead of skipping it. The `checkBounds` half merges into the architecture read's
  finding at `internal/config/thresholds.go:102`. #improvement #config *(swept 2026-11-23)*
- [ ] #150 No rendered row covers the server-settings page's refused, signed-out, or unreachable states: the members rows cover the shared `loadList` and `AdminPage` branches, and a non-admin settings row would pin the page's own `status` line. Found by `cleanup-web`'s T4 review (PR #15) #test #web (2026-11-16) *(swept 2026-11-23)*
- [ ] #151 No rendered row asserts focus on `#roster-outcome-text` after a refusal that names no field (members page), and no row aborts the interstitial's consume request, so its network-failure alert (now `alert-warning`) is unexercised. Found by `cleanup-web`'s planning and T1 review (PR #15) #test #web (2026-11-16) *(swept 2026-11-23)*
- [ ] #152 A throw in one rendered row (a locator timeout) kills the whole script, because the rows use `try/finally` with no catch: a mutation then shows as an aborted run with no per-row failures, so "these capture rows must fail" proofs cannot name rows. Catch per row and report it. Found by `cleanup-web`'s T2 and T4 mutation runs (PR #15) #test #web #gate (2026-11-16) *(swept 2026-11-23)*
- [ ] #153 `TestRoutes_EveryPageHasAUniqueTitle` matches `<AdminPage title={...}>` only when `title` is the first prop and nothing asserts `AdminPage.svelte` itself renders a `<title>`; add that assertion. Found by `cleanup-web`'s T4 review (PR #15) #test #web (2026-11-16) *(swept 2026-11-23)*
- [ ] #155 Admin page state after a write or a failed retry, from `cleanup-web`'s close reads (PR #15), none new in the pass: a refusal (`forbidden` or `unauthenticated`) on the post-write refresh leaves the roster or settings on screen in `ok` (the comment says so on purpose, so it needs a ruling); a write answering `signedOut` unmounts the focused control and announces nothing; the unreachable retry loses focus on success, can overlap with itself, and repeats an identical assertive text; the row Demote and Remove buttons carry no `aria-disabled` while a write is in flight; the loading state has no `h1`; field `aria-describedby` points at the whole alert rather than its text; and the sign-in link opens a new tab without saying so. All now have one place to fix: `AdminPage.svelte` and `WriteNotice.svelte`. #improvement #web #a11y #auth
- [ ] #141 Three restore-intent notes from `cleanup-store`'s T3 review: `into_nonempty` now validates without `library_root` (harmless today), no fixture refuses an old nested `source` record, and `swappedLeaf` copies only the library half. Add the fixture and decide the other two. Found by `cleanup-store` (PR #14) #test #store *(swept 2026-11-23)*
- [ ] #142 `internal/store` lock tests and constants still carry the old shape: the `TestAcquireShared_*`, `TestAcquireExclusive_*`, and `TestAcquireSharedNonblocking_*` names refer to removed functions, and `holdersLogInterval` and `holdersLogMsg` sit in `open.go` though only `lock.go` uses them. Rename and move. Found by `cleanup-store`'s T4 (PR #14) #improvement #store *(swept 2026-11-23)*
- [ ] #145 No test pins that `settings.parse` heals a stored non-finite float row (`internal/settings/evaluate.go:330` keeps `strconv.ParseFloat` on purpose): swapping it for `ThresholdKind.Parse` would refuse the row and nothing fails. Add a test that re-seeds a stored "Inf" row. Found by `cleanup-store`'s T7 review (PR #14) #test #settings *(swept 2026-11-23)*
- [ ] #146 Two `StateRestoreInProgress` "unreadable" refusals still format their cause with `%v` (`internal/store/intent.go:174`, `restore.go:189`); `cleanup-store` covered `StateRefused` only. Move them to `%w` after reading the same three handlers. Found by `cleanup-store`'s T10 (PR #14) #improvement #store *(swept 2026-11-20)*
- [ ] #137 The rendered fixture leaks credentials to local processes and test output (all pre-existing, loopback and run-length only). `cmd/dubplate-server/rendered_test.go:352-375` logs every request's query and headers, so `?t=<link token>` and the admin `Cookie` sit in a log that `logSrv` (`:881`) serves unauthenticated on 127.0.0.1; the mint and roster-reset servers (`:661-691`, `:915-918`) are unauthenticated too; a Playwright navigation error quotes the `?t=` URL into `t.Errorf` and the `go test` JSON events file (`:942`, `Makefile:150`); and `internal/auth/token.go:143-183` verifies a link by MAC and expiry only, so a server configured with the fixture secret literal (`check_test.go:174`) accepts fixture links. Redact `Cookie` and `t` from logged records, and have `check` or `serve` refuse the fixture secret. Found by `cleanup-gate`'s security read (PR #13) #improvement #infra (2026-11-16) *(swept 2026-11-23)*
- [ ] #135 The Vale leg reads no Go comment. `.vale.ini` has no `Grammars = go` and nothing runs `vale sync`, so `scripts/vale-comments.sh` prints `W101 grammar "go" is not installed` and then `vale-comments: clean` over an em dash in a Go comment (Vale 3.27.0, the CI pin too). With `Grammars = go` and a sync, a scratch config flags `Survey.EmDash` on `//` and `/* */` comments. Add the grammar to `.vale.ini`, sync it in `check.yml` and the gate, ignore `.vale/styles/config/`, and fail `vale-comments.sh` on W101; weigh pinning the downloaded wasm. Found by `cleanup-gate`'s T6 plant (PR #13) #bug #infra (2026-11-16) *(swept 2026-11-22)*
- [ ] #130 Take TypeScript 7.0.2 (held at 6.0.3). Geoff ruled it into the structure round's sweep, 2026-11-20, but both peer ranges exclude 7 that day: `svelte-check` 4.7.8 declares `typescript: ^5.0.0 || ^6.0.0`, and `@sveltejs/kit` 3.4.0 declares the optional peer `typescript: ^6.0.0`. Unblock: a `svelte-check` and a `@sveltejs/kit` release whose peer ranges admit 7 #improvement #infra #milestone:structure (2026-11-16) *(swept 2026-11-22)*
- [ ] #132 Recompile `tools/venv/requirements.txt` for its other newer pins (confuse 2.3.1, jellyfish 1.3.0, lap 0.5.14, numpy 2.5.5, platformdirs 4.14.5, pyrate-limiter 4.5.1). jellyfish is a minor that beets uses for matching, so the bump re-runs `make derive` and checks the oracle goldens. The certifi pin is #175. #improvement #infra (2026-11-16) *(swept 2026-11-23)*

- [ ] #2 Clear the two stale `musicbox-ping-failure@` failed units on the box
  (`systemctl reset-failed`; cosmetic, pre-fix 404 era; box write needs
  sanction) #infra *(swept 2026-11-22)*
- [ ] #8 tus-js-client 5.0 watch item: `web/package.json` pins 4.3.1. Record the 5.0 upgrade verdict at the intake
  round's uploader pass, under the dependency-upgrade sweep. #upload #milestone:intake *(swept 2026-11-23)*
- [ ] #10 provision.sh refuses to run (even `--check`) when
  `FIREWALL_SSH_CIDRS` is unset, but the SSH allowlist was DECLINED
  2026-08-31 (no stable workstation IP), so a fresh provision is impossible
  without setting a variable whose policy answer is "unrestricted".
  Reconcile with a stated decision; do not drive-by edit the guard
  #onboarding *(swept 2026-11-22)*
- [ ] #9 Geoff: review the two seed albums parked in
  `/srv/music/review/2026-08-31/geoff/` (Aim "Hinterland (Remastered)",
  illuminati hotties "POWER", plus a TV Girl zine PDF) #pipeline *(swept 2026-11-16)*
- [ ] #13 Move the magic-link token from the query (`?t=`) to the URL fragment
  (`#t=`), so a front's access log never records a redeemable token
  (`internal/auth/token.go:181`; the link page's client hook already strips the
  fragment). Changes the link contract the mail, the page, and consumption share.
  The runbook mitigation (drop the query from the access log) landed in 5d-ii.
  From UNI-5d L1, 2026-10-05 #security *(swept 2026-11-23)*
- [ ] #14 Align `web/package.json`'s `engines` (`>=22.17`) with the Makefile's web
  target, which refuses a Node major below 24; the runbook follows the Makefile.
  From 5d-ii Task 9A, 2026-10-05 #infra *(swept 2026-11-23)*
- [ ] #15 `serve`'s direct-mode warning (`warnForwardedFromLocalPeer`, `internal/serve/serve.go:174`, comment at
  `:156`) fires on `doctor`'s own boundary probe, whose request (`internal/serve/probe.go:32-52`) carries every group 2
  header, so a healthy doctor makes serve log a false alarm. Have the warning skip requests carrying `probeSentinel`,
  or skip the probe route. #bug *(swept 2026-11-23)*
- [ ] #16 A username may equal another member's address. The roster refuses a username another row holds
  (`internal/auth/roster.go:465-471`, `ErrDuplicateUsername`), and `usernamePattern` (`:38`) admits `@`, but nothing
  refuses a username equal to another member's address, so an audit row can read as that address. Refuse the collision
  on write and at load, with the `duplicate_principal` code (#48). #security #milestone:playback *(swept 2026-11-23)*
- [ ] #18 The rendered gate reaches the add-member username field only through `duplicate_username`
  (`web/scripts/rendered/run.ts`); the client-side pattern refusal is never exercised. Add a row. Found by the
  navidrome-removal close, 2026-10-06 #web *(swept 2026-11-23)*
- [ ] #20 No rendered row asserts the autofill-ignore attributes (`autocomplete=off`, `data-1p-ignore`,
  `data-lpignore`) on the add-member Address and Username fields. Add one assertion. Found by the
  navidrome-removal close, 2026-10-06 #web *(swept 2026-11-23)*
- [ ] #24 `auth.RunSweep` (`internal/auth/nonce.go:132`) logs a failed sweep's `err.Error()`, which can wrap a
  setting read's text; give it the `SettingError` fixed-reason treatment 6d gave the gate and handlers. Found by the
  6d segment C fold, 2026-10-07 #auth *(swept 2026-11-20)*
- [ ] #28 xmllint 21504 reports a validity error one line too high once the projected document passes line 65535
  (checked with 65536- and 65540-element stdin documents), so `internal/harness/subsonic/xmlrule/check.go`'s
  line-to-ordinal lookup can name the wrong element on a very large body. Guard the size or correct the offset before
  a large recorded session enters the corpus. Found by slice 2b Task 3's review, 2026-10-07 #harness *(swept 2026-11-23)*
- [ ] #31 `stack.Start` should verify the oracle image pin and store the result on the `Oracle`: `harness oracle-up`
  never checks the pin today, and `record-oracle` repeats `Start`'s close-on-failure by hand. Found by slice 2b's
  architecture read of `stack`, 2026-10-10 #harness #arch *(swept 2026-11-23)*
- [ ] #32 `fixture`'s `checkPath` misses a file path that is a directory prefix of another (`a/x.flac` and
  `a/x.flac/y.flac`): `Load` accepts the manifest and `Build` then fails at `MkdirAll`. Refuse it at load. Found by
  slice 2b's architecture read of `fixture`, 2026-10-10 #harness *(swept 2026-11-16)*
- [ ] #37 The first deploy of the store-backed binary takes the runbook's 6d upgrade ("Upgrade a box that holds a
  roster file"). The same launch work: enabling the serve unit; criterion 14's `runuser` and holder clauses from the
  store spec, with the settings-home pass's Ruling 2 (`deploy.sh` halts on `check`'s nonzero exit before it restarts
  `serve`); secrets in every `music`-uid verb's environment; and SMTP from the box. Carried from the alignment pass,
  2026-10-11 #infra #milestone:launch *(swept 2026-11-20)*
- [ ] #38 Drive the `systemd-run` sandboxed `member add` and `doctor` on the box, which the store identity pass's smoke never
  exercised, and walk the remaining runbook lines against the live box. Carried from the alignment pass, 2026-10-11
  #infra #milestone:launch *(swept 2026-11-16)*
- [ ] #39 Before launch, settle the archive's second copy, per-collection relocation, and store identity (R9's option
  b, whose text stays in the store spec). Carried from the alignment pass, 2026-10-11 #infra #milestone:launch *(swept 2026-11-16)*
- [ ] #40 Amperfy's roster walk (`docs/roster-walk.md`) is the attended gate before launch. Tempus's walk ran on
  2026-10-10 (`1f4f232`, 11 of 11 flows). Carried from the alignment pass, 2026-10-11 #streamer #milestone:launch *(swept 2026-11-16)*
- [ ] #41 Add a restore check (C14 from the `admin-api` spec review): after a same-box restore, which replaces the
  store and keeps the auth leaf, list each live member whose epoch record is later than the restored snapshot's
  stamp. The runbook already carries the re-run-removals line. Carried from the `admin-api` spec fold, 2026-10-10
  #infra #milestone:launch *(swept 2026-11-16)*
- [ ] #42 Streamer slice 3 waits on `pipeline`'s catalog. Its inputs: the XML contract tier from slice 2b, the
  machine-form ledger (52 owed rows, none active), the per-endpoint assignment, the differ, the music-folders
  evidence, and the API base URL measurement the slice 1 study handed on. Carried from the alignment pass,
  2026-10-11 #streamer #milestone:playback *(swept 2026-11-16)*
- [ ] #43 Streamer slice 3 also takes UNI-H2, the prefix-gap and percent-encoding items, and the owed ledger rows
  L-20, L-21, and L-51. Carried from the alignment pass, 2026-10-11 #streamer #milestone:playback *(swept 2026-11-16)*
- [ ] #44 Update `docs/roster-walk.md` in streamer slice 3 (`streamer-4`): pin Tempus at 4.29.0, not 4.28.0; F11
  expects `createPlaylist(name, songId)`; and the Android emulator needs `-gpu host`, not the doc's `--disable-gpu`
  (`roster-walk.md:35`). Found by the Tempus walk, 2026-10-10 #streamer #milestone:playback *(swept 2026-11-16)*
- [ ] #45 The recorded seed lacks lyrics, `nowPlaying`, and radio requests, so the study's expected contract flags
  for them wait for a later recording. Carried from slice 2a, 2026-10-07 #harness #milestone:playback *(swept 2026-11-16)*
- [ ] #46 Streamer slice 5 takes the owed ledger row L-17. Carried from the alignment pass, 2026-10-11 #streamer
  #milestone:playback *(swept 2026-11-16)*
- [ ] #47 Streamer slice 6 (the revoke verb and app passwords): the store spec's criteria 7 and 8 (the
  dual-key epoch, R-6d20), the `auth` review's minor finding 14, and the store spec's erratum row 10.
  `EpochStore.Bump` is called today only by `Roster.revoke` (`internal/auth/roster.go:637`, on remove and
  demote). Slice 6 weighs whether the revoke verb or app passwords need the address key at all; if a revoke
  notice is wanted it lands with its subscriber (architecture read, `serve` P-table). #auth #milestone:playback
  *(swept 2026-11-23)*
- [ ] #48 Streamer slice 6, the member side: the streamer-admin mapping; the `duplicate_principal` code for a username
  equal to another member's address (#16; username-to-username uniqueness already holds at
  `internal/auth/roster.go:465-471`); offboarding deprovision; and CSP scope and shared-origin M2. #streamer
  #milestone:playback *(swept 2026-11-23)*
- [ ] #49 Streamer slice 7 covers the streamer database in a restore. Carried from the alignment pass, 2026-10-11
  #streamer #milestone:queue *(swept 2026-11-16)*
- [ ] #50 Streamer slice 8 takes group 2 in trailers, `CAP_NET_BIND_SERVICE`, and command naming. Carried from the
  alignment pass, 2026-10-11 #streamer #milestone:queue *(swept 2026-11-16)*
- [ ] #52 `serve`'s job runner, its instance lease, and job recovery go to the first pass whose page starts a job
  over HTTP (`admin-api` spec `:638`). `admin-api-1` is not that pass: its mount answers the three job operations
  `unavailable`. Carried from the `admin-api` spec fold, 2026-10-10 #ops #milestone:catalog *(swept 2026-11-23)*
- [ ] #54 The bearer bypass stays on purpose, and no route registers one yet. Its first consumer (the OpenSubsonic
  API or the bearer admin mount) owes a shell-level cookie test proving a bypassed route never reads the session
  cookie. Carried from the Navidrome removal pass, 2026-10-06 #auth #milestone:playback #milestone:catalog *(swept 2026-11-20)*
- [ ] #57 Web carries for `intake-3`, from the `auth` string-deck pass (the intake spec's 7c section points
  here): Ruling 5's four items; W12.4's remaining rules; W4.10's 44px promotion; both palettes' placeholder
  opacity; the outline, dash, and status-ghost text fix (DaisyUI's `--btn-rest-fg` and `--btn-color`), with a
  text-contrast row covering `.btn-dash`; the three latent items from the theme and component-layer pass (the
  ink border over the outline hover fill, a wrapped `<label class="input">` in a status alert, and
  root-absolute's second `srcset` pattern (`web/scripts/gates/root-absolute.ts:35`), which flags a base64 data
  URI (`,/9j/`) as root-absolute: skip `data:` candidates, which absorbs #36); the styled 404 with the admin
  gate's refusal through the same handler, under a `web-auth-security-reviewer` read, and the error page's
  onward link (a11y S9); a Continue link on the signed-in interstitial and the header wordmark's target (N1);
  the masked "Sign in as a***@" line (security L4); and the phone gutter `clamp()` with the interstitials'
  identity lockup. The favicon lists and the scheme-change toggle merge into the architecture read's findings at
  the `webapp` icons table and `SiteHeader.svelte:46`. Carried from the alignment pass, 2026-10-11 #web
  #milestone:intake *(swept 2026-11-23)*
- [ ] #58 The uploader takes the theme and component-layer pass's S13 and a11y S7: picked images live at stable paths. Carried from
  the alignment pass, 2026-10-11 #web #milestone:intake *(swept 2026-11-16)*
- [ ] #60 The library's queries: filter, facets, and trigram search. Each is built by the round that first shows it:
  search in `playback`, the filter and facets in `library` (Geoff, 2026-11-20). Carried from the alignment pass,
  2026-10-11 #pipeline #milestone:playback #milestone:library *(swept 2026-11-16)*
- [ ] #62 For the project site: settle the `init` and `upgrade` naming against `dubplate-server` (the site spec's
  upgrade naming question), and build the configuration-reference generator as a consumer of forward hook 18's key
  declarations. Carried from the alignment pass, 2026-10-11 #docs (see #100) #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #63 UNI-L2's failure-alert hook for the unidecode table install. Carried from the alignment pass,
  2026-10-11 #infra (see #98) #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #64 The photo checks: the `tools/photos/check.test.mjs` failures (2 of 121, both assume an empty `photos/`, so no gate runs it) and the
  photo integrity leg's read of `photos/` from disk, not `git ls-files`, stay open. Carried from the alignment pass, 2026-10-11 #photos (see #99) #initiative:dubplate-server *(swept 2026-11-23)*
- [ ] #65 Photo licensing follow-ups: a source-URL recheck of the pool, and a blob-retention call for withdrawn
  images. Carried from the alignment pass, 2026-10-11 #photos (see #99) #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #66 The architecture cleanup residue: the string-deck pass's five stale-comment nits; the roster outcome
  classes, which no independent oracle cross-checks; and the login title argument and W6's h1 fallback, which
  have no rendered proof. The coverage read's 103 coverage gaps ride along, none blocking. The shim copies
  (`LoadCachedTable`) and the owner and leaf copies merge into the 2026-11-23 architecture read's findings at
  `unidecodetest.go:15` and `unidecode/install.go:204`; #24 and #124 are their own items. Carried from the
  alignment pass, 2026-10-11 #arch *(swept 2026-11-23)*
- [ ] #68 provision.sh: compute the allowed CIDRs once at top level so errexit applies. Today an all-blank `FIREWALL_SSH_CIDRS` falls through to jq's failure (`ssh_cidrs_json`, `scripts/provision.sh:130`), and `hcloud firewall create` may get an empty rules file. A behavior change. Found by the alignment pass, PR #2 #onboarding *(swept 2026-11-22)*
- [ ] #83 `intake-2`'s copy read owes the redrafts `intake-1` recorded and did not write. PCF (`passb-copy-final.md`):
  the retry line (`:124-126`) for owner ruling 7; the three Navidrome strings (`:105`, `:143-145`, `:160-161`);
  every "Private Recordings" string in sections 5 and 6, renamed "Unlisted music" with "music" or "recording" where
  "album" would be wrong; the section 1 hint "One album at a time. Albums go in whole." (`:45`); section 4's
  `id3-tags` and extras-warning entries, with the seventeen new reasons `internal/reject` drafted (PCF section 4
  holds only the chip labels: the adopted friendly and next-step strings live in the salvage `reject.go`). Also
  `unsupported-flac`'s wording ("unsupported bit depth ... export it again as 16-bit, 20-bit, or 24-bit"), which
  the gate now also answers for 176.4 kHz and for rates above 768 kHz, where a member told to re-export at a depth
  they already have gets no help,
  `could-not-check`'s "Try again" against the retry path, the "{n} tracks are {label}" alert template that reads
  badly with several labels, and the three `API_DETAILS` lines `intake-1` T10 drafted in `web/src/lib/copy/deck.ts`
  (`store_url`, `extra`, `manifest`). Found by the `intake-1` pass, 2026-10-12 #milestone:intake #copy *(swept 2026-11-23)*
- [ ] #84 `intake-2`'s planner carries these `intake-1` left out by design: AC 11's two client halves (a dropped
  response ending in the client's success, a lost 201 ending in an upload through `uploadUrl`); AC 23's two race
  clauses through `matching` and `route_unlisted`; AC 26's `route_unlisted` column and its `pushed-back` and
  `match-unavailable` rows; AC 27's `matching` half; the `matching` stall rule and the startup re-queue of `matching`
  (a passing album waits in `matching` with no exit until the probe lands, so `intake-1` must not deploy before
  `intake-2`); `RequireMember`, the page gate, which is not yet written and lands with the uploader page; the album's
  route at create, and the separate tracks' entered artist and title (`entered_artist`, `entered_title` are NULL),
  which land with the form. Found by the `intake-1` pass, 2026-10-12 #milestone:intake *(swept 2026-11-23)*
- [ ] #85 `intake-3` carries the visual identity spec's records the intake spec moved: the catalog line's format
  (VI:243-244), and the list view, filtering, album page, and phone layouts in "Open for rung 7" (VI:370-391), which
  move to the web pass after rung 9; and the sitting rules' two items. #milestone:intake *(swept 2026-11-16)*
- [ ] #86 Add rung 9's MusicBrainz buy-link capture at admission (PS:759-761) to the streamer spec's "Forward hooks the
  current build owes" (`:945`); hook 12 (a portable layout) already sits at rung 9. `pipeline` builds both.
  #milestone:catalog *(swept 2026-11-16)*
- [ ] #87 `intake-2` hardening from `intake-1`'s PR #6 triage (items 1 to 4 and 12): a directory-bytes cap for the ZIP
  walk (`zip.NewReader` allocates each header's name, extra, and comment, up to 192 KB each, after the count passes);
  tusd's own 500 on a filestore fault carries the staging path to the member, which needs a wrapped `ResponseWriter` or
  a datastore wrapper; a backstop that moves a submission to `check-unfinished` after N consecutive verdict-commit
  failures (the one reachable cause, a member named like its archive, is closed); a decode-level `recover` that
  returns `corrupt`, since no panic is known in mewkiz/flac v1.0.14; and `store_url`'s case-insensitive `LIKE`, an
  unbounded `source_note`, manifest work under the store write lock before the `MaxFiles` check, create and cancel
  without a rate limit (the session cap counts only `uploading`), concurrent creates of one file truncating the
  member's own upload, and an authorize-versus-tusd-lock race that lets one PATCH write after a cancel (bounded,
  swept). Found by the `intake-1` pass, 2026-10-12 #milestone:intake #security *(swept 2026-11-23)*
- [ ] #88 `sweepNonces` (`cmd/dubplate-server/servewire.go:324`), started at `servewire.go:173`, is never
  joined at teardown. The boundary-probe hang is #144. #milestone:intake #test *(swept 2026-11-30)*
- [ ] #89 The deploy pass owes, from PR #6's triage (items 9 and 14): confirm the legacy `/srv/music/staging` (the
  musicbox estate's, 2000:2000) is empty or absent before the first deploy, since the first sweep cleans anything in
  it as rowless; narrow `/srv/music` in the serve unit's `ReadWritePaths` with `ReadOnlyPaths` or `InaccessiblePaths`
  for the `music` user's home and legacy directories; `install -d` re-applies owner and mode to an existing library
  root; the state-dir leg's `deploy.sh` check is a substring `grep` (a commented-out line passes); `backup`,
  `restore`, and `member` apply only the lexical staging-versus-library check, and staging is never checked against
  `DUBPLATE_STATE_DIR`. Found by the `intake-1` pass, 2026-10-12 #ops #milestone:launch *(swept 2026-11-23)*
- [ ] #90 The route collections' owner is the earliest live admin at creation and is never reassigned, so a demoted
  former admin keeps ownership of "Library" and "Unlisted music"; `admin-api-2` decides what ownership grants and
  whether it follows the roster. The choice lives in `auth.EarliestAdmin` (`internal/auth/reads.go`). Found by the `intake-1` pass, 2026-10-12 #milestone:catalog *(swept 2026-11-23)*
- [ ] #91 `pipeline` carries two from PR #6's triage: `already-in-library` can tell an uploader that an album exists in
  a private collection (dedup scope, or a neutral wording); and an album's extras are unchecked bytes of any extension,
  so the rung that first serves extras must set `Content-Type` and `nosniff` or allowlist them by extension. Found by
  the `intake-1` pass, 2026-10-12 #milestone:catalog #security
- [ ] #92 `intake-2`'s first task, three rulings Geoff left open in PR #6's triage (items 5 to 7, disposition "now"):
  keep or drop the minimum-block-size rule in `internal/intake/gate/file.go` (it buys no security, since an attacker
  declares a minimum of 0 or 1, and it can refuse a rare stream-copied file), then add the two missing tests, a clean
  file whose short final frame is below STREAMINFO's minimum and a long silent track under the PCM budget; whether
  `DUBPLATE_INTAKE_MAX_ALBUM_BYTES`, `..._MAX_PICTURE_BYTES`, `..._MAX_TAG_BYTES`, and `..._CHECK_WORKERS` become
  Sensitive (a mark joins only by a ruling); and whether the sign-in endpoint's `DUBPLATE_UNKNOWN_ADDRESS_ANSWER`
  default moves from `kind` to `generic`, since `kind` tells an outsider which addresses are members. Found by the
  `intake-1` pass, 2026-10-12 #milestone:intake #security *(swept 2026-11-23)*
- [ ] #72 `label.css` and `label-night.css` set no `--size-field`, though the visual identity spec's "Component
  layer" says every theme block sets it. Found by the alignment pass, PR #2 #web *(swept 2026-11-23)*
- [ ] #73 Doc corrections: the `internal/serve/serve.go:64-68` typo ("is answers 404"), and the visual
  identity spec's "Copy" section, which still carries the old note about W's section 19. Found by the alignment
  pass, PR #2 *(swept 2026-11-23)*
- [ ] #74 The member cap on every add channel (PS:128-151, acceptance row A1; ruling 4's default of 20): one check in
  the roster's add path, `member add` and `add_member` both, the bootstrap never refused, an over-cap roster loaded
  with a `doctor` row. The pass that builds it edits PS:145-147 in place: no command-line set verb exists, and
  `admin-api-1`'s notice rule sends no notice for the seed rule or the command line. The `admin-api-1` plan moved it
  here (its P12), 2026-10-11 #auth #milestone:catalog *(swept 2026-11-23)*
- [ ] #75 Removing or demoting an admin sends no notice mail; the spec scopes the notice to sensitive settings, and
  the security read carried it over. From PR #4, 2026-10-12 #auth #milestone:catalog *(swept 2026-11-15)*
- [ ] #76 After a restore, an epoch lost with the auth leaf revives a removed member. The runbook's "After a restore"
  step covers it by process until a code fix. From PR #4, 2026-10-12 #auth *(swept 2026-11-15)*
- [ ] #79 On a long settings page a successful save shows its alert far from the field; a per-row outcome is a
  redesign. From PR #4, 2026-10-12 #web *(swept 2026-11-23)*
- [ ] #80 The settings page's per-row Save buttons are outline until the row's field is dirty, and solid red only on a
  row with an unsaved change (Geoff, 2026-10-11; the visual identity spec reserves solid red for the primary action).
  From PR #4, 2026-10-12 #web *(swept 2026-11-23)*
- [ ] #81 The members list marks the signed-in admin's row "(you)" and refuses self-removal; another admin removes
  you (Geoff, 2026-10-11). Today removing yourself signs you out mid-page. From PR #4, 2026-10-12 #auth
  #milestone:catalog *(swept 2026-11-23)*
- [ ] #82 Accessibility suggestions the `admin-api-1` close did not take: description ids on the setting
  inputs, a short heading naming the confirm modal, a loading indicator, empty-list lines, and human labels
  beside the environment names. The new-tab warning on "Sign in again" merges into the architecture read's
  finding at `WriteNotice.svelte:35`. From PR #4, 2026-10-12 #web *(swept 2026-11-23)*
- [ ] #103 Offer a local snapshot command for host backups (`dubplate-server snapshot --to DIR`)
  The media server backs up `/var/lib/dubplate` nightly with restic. Today it stops dubplate for a few
  seconds, copies `auth` and `store` with rsync, and restarts it, because the store cannot be copied while
  open. A command that writes a consistent copy of the state directory while the server runs, exiting
  non-zero on failure, lets the host drop the stop and restart. Source: glw907/servers#5 (pass 2, task M6)
  and the self-hosting design's "Media, at 03:00". 2026-10-20 #infra #initiative:self-hosting *(swept 2026-11-20)*
- [ ] #106 `deploy.sh` leaves the unit and the binary owned by the sender's uid, and its check-mode rsync compares
  size and mtime; `provision.sh` falls back to an image the cloud-init cannot boot. Findings G9 and G10,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #bug #infra #milestone:launch *(swept 2026-11-20)*
- [ ] #107 Move `deploy.sh`'s hand-copied hardening to a unit the gate verifies, add a `systemd-analyze security` leg,
  and close the serve unit's hardening gaps. Finding G13, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10
  #infra #milestone:launch *(swept 2026-11-20)*
- [ ] #120 The residue of `cleanup-web` (PR #15): W4's page scaffolding in the login, interstitial, and error route
  files, and W5's unused component-layer rules in `components.css` (`web/scripts/gates/g1.ts` documents them as the
  one route to a status colour). The admin shell, the single `fetch` site, the button sizes, and the state and token
  nits landed. Findings W4 and W5, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #web #milestone:launch *(swept 2026-11-23)*
- [ ] #124 Move library code out of `cmd/dubplate-server`, residue after the health-check move: one cobra
  wiring shape for the commands. The `store.BusyTimeout(environ)` rereads merge into the architecture read's
  finding at `cmd/dubplate-server/backup.go:63`. Takes #66's doctor items. Findings O11 and O13,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(swept 2026-11-23)*
- [ ] #125 `cmd` and ops test bloat, the test cuts left after `cleanup-ops`: `TestRegisterAuthConfig_Settings`
  (`cmd/dubplate-server/auth_test.go:279`), `TestRegisterStoreConfig` (`internal/store/config_test.go:74`),
  `TestRegisterServeConfig_ClaimsThreeKeysAndRetiresReservedClass` (`serve_test.go:127`),
  `TestIntakeGroupQuotaDocSaysZeroMeansNoCap` and `TestIntakeFormatAllowlistThreshold` (`intake_test.go:351`,
  `:363`), the finished-migration tests `TestRegisterAuthConfig_RetiresAuthAndIdentityReservedClass`
  (`auth_test.go:85`) and `TestRegisterIntakeConfig_RetiresTheIntakeClass` (`intake_test.go:50`),
  `TestRenderTemplate` (`templatekeys_test.go:191`), and `TestCodes` (`internal/ops/errors_test.go:142`), a
  literal pin that `opshttp/document_test.go:389-396` already covers through `ops.Codes()`. Findings O15 and
  O16, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #test *(swept 2026-11-23)*
- [ ] #156 The wide process-citation pattern skips `cmd/dubplate-server`, `internal/serve`, `internal/auth`, and
  `internal/intake` (`scripts/check.sh:825`), but their non-test comments hold no match now, so the skip can
  go. The remaining tags sit in test files (`internal/auth/{dir,epoch,nonce}_test.go`,
  `internal/serve/{server,strip,prefix}_test.go`, `cmd/dubplate-server/web_test.go`), which the leg does not
  scan (#168). #arch #test *(swept 2026-11-30)*
- [ ] #158 Should `doctor` refuse an over-broad trusted-proxy range? The roster audit's `client_ip` follows the
  trusted-proxy policy, so a range that trusts too many hosts lets an admin write the wrong address into the audit
  log. Raised by the `cleanup-ops` security read, filed on Geoff's pick in the round's close packet, 2026-11-17
  #auth #ops *(swept 2026-11-23)*
- [ ] #159 Metering was cut from the engine until a caller needs it. The MusicBrainz client has no request
  pacing since `engine` deleted the limiter (the public service wants about one request a second). `intake`'s
  match probe is the first pass to call it: decide the pacing there. Wiring the Unidecode table merges into the
  architecture read's finding at `internal/engine/matcher/translit.go:13`. It also takes the `Tunables` split
  (`internal/engine/matcher/tunables.go:57`): `musicbrainz` shares three of its fields with the matcher, so the
  split waits for this pass's config work, as Geoff accepted on 2026-11-29. Found by `engine` (PR #17),
  2026-11-17 #arch #milestone:intake *(swept 2026-11-23)*
- [ ] #161 The `internal/harness/oracle` scaffold (`album_info.go`, `component.go`, `defect_free.go` beside their
  `_derive_test.go` files and three `derive_*.py` shims) was left alone by `engine`. Read the review's finding on it
  before cutting. Found by `engine` (PR #17), 2026-11-17 #harness #arch *(swept 2026-11-23)*
- [ ] #162 `corpus/README.md:42-46` and `:2013` still describe `Case.Extra`, which `engine` removed. Rewrite both
  paragraphs. Found by `engine` (PR #17), 2026-11-17 #harness #docs
- [ ] #163 Two weak tests no acceptance item named: `internal/harness/conform/defaults_test.go:156` and
  `internal/engine/tagio/conform_test.go:347-490`. Tighten or delete. Found by `engine` (PR #17), 2026-11-17 #test *(swept 2026-11-23)*
- [ ] #164 Reword the two `ungradedReason` strings in `gradeCaseDefault` (`internal/harness/conform/case.go`)
  to drop "Resolution R1" and "rung-3", and cite `matcher/penalty.go:338` for `conform/component.go:380`'s
  anchoring claim or drop "as beets anchors it". Found by `engine` (PR #17), 2026-11-17
  #harness *(swept 2026-11-23)*
- [ ] #166 The `tagio` second read, residue: `Write` reopens the file by name to copy the audio, so one handle
  should span the parse and the copy; `encodePicture` writes a negative `Type` unchecked, and `write.go:203`
  reports an oversized caller picture as `ErrMalformedContainer` inside the write callback after `Write`'s doc
  promised refusals come first; `write_test.go` takes its padding and vendor expectations from the package's own
  constants. The rest merges into the architecture read's findings at `internal/engine/tagio/read.go:15`,
  `container.go:147`, `container.go:193`, `container.go:59`, `picture.go:111`, and
  `internal/harness/subsonic/fixture/manifest.go:25`. Found by `engine` (PR #17), 2026-11-17 #arch *(swept
  2026-11-23)*
- [ ] #168 Decide whether the process-citation leg should scan tests. Remaining unnamed sites:
  `internal/engine/tagio/conform_test.go:355` and `:358`, `internal/engine/tag/tag_test.go:88`,
  `internal/harness/analysis/adjudication_test.go:356` and `:360`. The `config` and `conform` test tags merge
  into the architecture read's findings at `internal/config/thresholds_test.go:145` and
  `internal/harness/conform/component.go:19`. Found by `engine` (PR #17), 2026-11-17 #test #gate *(swept 2026-11-30)*
- [ ] #170 The "must not be nil" function fields are unenforced: `intake.New` (`EarliestAdmin`), `local.New` and
  `backup.Job.validate` (`Now`) panic on first use when a caller leaves one nil. Every caller sets them and the
  convention matches the existing `Now` fields. Decide whether a constructor refuses a nil. `structure-base` (PR #18) kept them as is. Found by `structure-base` (PR #18), 2026-11-20 #improvement *(swept 2026-11-23)*
- [ ] #171 `auth.EarliestAdmin` refuses an admin id that is not 16 bytes, where the base inserted whatever bytes it
  read. `users.id` has no length CHECK, so only a bad writer reaches it, and no test covers it. Kept, since the
  `id.ID` scan needs 16 bytes. Add a test, or a CHECK in a later migration. Found by `structure-base` (PR #18),
  2026-11-20 #improvement #auth *(swept 2026-11-23)*
- [ ] #126 `intake-2` also takes prefix-duplicate names and three intake collapses. The gate's double parse
  merges into the architecture read's finding at `internal/engine/tagio/read.go:15`. Findings I1 to I3,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #milestone:intake *(swept 2026-11-23)*
- [ ] #174 A full backlog sweep is still due: 96 open items carry no sweep stamp. The 2026-11-22 sweep covered
  the 20 items that bear on development friction. Run `standards:backlog-sweep` over the rest, oldest first, 40 per
  run, and apply its verdicts. Found by the reshape's scoped sweep #improvement #process (2026-11-22) *(swept 2026-11-22)*
- [ ] #176 A bare `go test` outside the gate passes the workstation's `DUBPLATE_*` exports (16 names on
  2026-11-22, among them `DUBPLATE_MAGIC_LINK_SECRET` and `DUBPLATE_SMTP_PASSWORD`) to tests that hand
  `os.Environ()` to child verbs (`cmd/dubplate-server/backup_test.go:81`, `restore_test.go:38`,
  `internal/backup/job_test.go:907`, `internal/ops/local/process_test.go:135`). `scripts/check.sh` unsets every
  such name since 2026-11-23, so the gate no longer passes them. Have each of those tests build its child's
  environment from the names it sets. Found by the 2026-11-22 sweep #test #security (2026-11-22) *(swept 2026-11-30)*
- [ ] #188 Let the uploader or an admin settle a held album by pasting its MusicBrainz release link or id. The
  matcher then scores only that release, and the album admits against it when the match holds. On 2026-11-26 beets'
  quiet import on pavilion skipped De La Soul "3 Feet High and Rising (35th Anniversary)" (29 tracks) for no
  confident match: the album tag carried "(35th Anniversary)", which MusicBrainz keeps as the edition note on release
  `1bec5780-3d98-435a-a209-38ca1941e18c`. `beet import -q --search-id <mbid>` then matched it, changing only title
  case and the suffix. Without this path an edition-titled upload stays held with no way to name the right release.
  `tag.lookupAndAdd` (`internal/engine/tag/tag.go:134`) and `AlbumForID` (`internal/engine/musicbrainz/client.go:276`)
  already fetch by id. Also touches intake's verdict page #feature #pipeline #milestone:queue (2026-11-26)

## Later

Initiatives that were ROADMAP entries, deferred by Geoff's triage of 2026-10-14. Each takes its pass when the one
before it lands. The entry text below is carried over verbatim from ROADMAP.md as of that triage.

- [ ] #187 Artist images, with a way to fill them `#feature` `#pipeline` *(2026-11-24)*
  The streamer spec leaves artist images out (`docs/specs/2026-09-07-streamer-2-0-design.md:1094`). The
  pavilion Navidrome showed the gap on 2026-11-24: 165 track artists had no image, chiefly the track artists of
  compilations, who have no folder of their own and whom Deezer often misses. Every one carried a MusicBrainz ID,
  which is the key a fill needs (MusicBrainz URL links to Wikidata's image, Bandcamp, Discogs). To consider: where
  dubplate keeps an artist image apart from album folders, which sources it reads and in what order, and how an
  owner supplies one by hand when no source has it. dubplate will need a Discogs token or a Spotify app for
  artist info: the keyless sources (Deezer, Wikidata, Bandcamp) miss most underground compilation artists, and
  TheAudioDB's free key no longer looks artists up by MusicBrainz ID (Geoff, 2026-11-24). Consider only sources
  dubplate can reach through an API (Geoff, 2026-11-24): MusicBrainz, Wikidata and Commons, Discogs (token),
  Deezer, the Spotify Web API (free app), and the Apple Music API (paid developer account). Bandcamp, Apple's
  web pages, social avatars, and Beatport (partner-only API) are page scrapes. Raised by Geoff during the Fresh
  Tracks work. dubplate needs to solve this in its catalog, more formally than the pavilion fill, which only works
  around Navidrome (Geoff, 2026-11-25). The pavilion fill's probes, source counts, and design calls are in
  `docs/research/2026-11-25-artist-image-sources.md`, and its design is the workstation spec
  `docs/specs/2026-11-24-artist-photos-design.md`.

- [ ] #93 The built-in streamer (`streamer`). Subsume Navidrome so the estate is one clean integrated system (Geoff, 2026-09-07): one binary a stranger can set up.
  The spec is `docs/specs/2026-09-07-streamer-2-0-design.md` (revision 3.1, 2026-10-07; the file still says
  2.0), and it carries the forward hooks and the prior-art list that every rung plan weighs its surface against.
  Navidrome is GPLv3: study it for behavior, never copy. Slices 1 to 2b have landed; next: slice 3, which waits on
  `pipeline`'s catalog. The web player needs a strong play-queue interface (Geoff, 2026-09-24): now playing, up next,
  reorder, and add from album, track, or filter results, designed from a prior-art study in the visual identity spec's
  language, and building on 0.8's saved per-member play queue. The order of the work is "Milestones to 0.8". #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #94 dubplate-server 0.9: the paired local client (`local-client-0-9`). The 0.9 feature (Geoff, 2026-09-25 ruling on version numbering): a local client
  paired with dubplate-server. It ships the home install, in two modes (Geoff,
  2026-10-10). Standalone: dubplate runs at home on the LAN with no VPS, which Geoff
  expects many home audiophiles to need alone. Home copy: described below. It runs on
  any likely home audiophile setup: native Linux on arm64 and amd64, a multi-arch
  container image (Synology, Unraid, TrueNAS, QNAP), macOS, and Windows. macOS and
  Windows verification is reasoned and disclosed, since the workstation cannot run them.
  0.8 is built ready for it through the streamer spec's forward hooks 23 (no platform
  assumption in the core) and 24 (an install that needs no public host); 0.8 builds
  neither mode. The home copy server (Geoff, 2026-10-10):
  A dubplate install on a machine on a member's home network keeps a one-way synced
  copy of the whole library and serves it to that member's music apps over the same
  OpenSubsonic API. At home the apps stream lossless from the house; away from it they
  use the server. It must run on a current Raspberry Pi (Geoff, 2026-10-10): arm64,
  the library on an attached USB or NVMe drive, and a memory and CPU budget that 0.9's
  plan measures on the then-current model. It builds on 0.8's arm64 builds (Promoted in
  `IDEAS.md`), and it never transcodes, since it serves the stored FLAC untouched. This supersedes the organizer spec's out-of-scope line for "the
  server-to-local mirror" (`2026-09-01-dubplate-organizer-design.md:704`), which stays as
  written. It sits inside the group-scale principles: the copy serves the member's own
  devices, which those principles name as intended use, and it is not a link between two
  catalogs. The `pipeline` plan weighs whether a sync source (a change feed over the catalog,
  keyed on hook 1's audio keys) is a 0.8 forward hook, and routes it to the streamer
  spec's list if so. Everything else, including the pairing credential, the sync
  transport, and how an app picks the home copy or the server, is settled when 0.9 is
  planned.
  The Pi 5 stereo client research (2026-10-10) is the live input for that plan; its current decision is
  `docs/research/2026-10-10-pi5-client/proven-build.md`. #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #95 dubplate-server 1.0: the format ladder (`formats-1-0`). (Re-keyed from "1.1"/`formats-1-1`, Geoff, 2026-09-25: the format ladder is 1.0's
  feature; 0.8 and 0.9 stay FLAC-only.)
  Ruled by Geoff, 2026-09-08 (the `tag-io` spec, owner ruling 5, closing fork
  B): 0.8 and 0.9 ship FLAC-only, and the other formats target the 1.0
  release, sequenced after the 0.8.0 launch, which the `streamer` rung carries. The ladder, each
  step its own pass in the shape of `tag-io` (a per-container writer behind
  the seam, a golden container, a corpus stratum derived through beets,
  and a conformance run against the ledger): MP3 (ID3v2.4, the recorded
  version) with Ogg Vorbis and Opus riding the same pass; then M4A (AAC
  and ALAC, one container and one iTunes-atom tag model); then WAV and
  AIFF by transcode to FLAC at intake, which waits on the ffmpeg seam
  and may therefore reorder against 0.8. Everything else stays a reject
  whose message names the supported set and suggests a lossless
  conversion to FLAC where one exists. The `intake` reject copy is written to
  that message shape now, whichever step has landed. Open input: whether
  anyone in the group has ever wanted to upload a non-FLAC file, which decides
  whether the MP3 pass moves ahead of the cutover. #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #96 Give back: permissive Go modules (`give-back`). Geoff, 2026-09-25: where dubplate fills a gap in the Go ecosystem, its reusable layer is
  authored so it can ship as its own permissively licensed module. Each candidate keeps a
  gate-enforced import boundary now (`go list -deps` shows no `github.com/glw907/dubplate/` path)
  and publishes only after a release has proven it. The evidence is in
  `docs/research/2026-09-25-give-back-survey.md` and
  `2026-09-25-streamer-prior-art-survey.md`.
  - **OpenSubsonic protocol layer** (decided): hand-written wire types, validated against the
    Apache-2.0 OpenAPI file (reading, 2026-09-25, reversible: the prior-art survey found
    `oapi-codegen` output unfit for production types and `ogen` failing on the full spec, and the
    streamer spec already hand-rolls the dual encoding), a request-parsing handler over a backend interface, a client, and a conformance checker.
    Built with 0.8 and published after 0.8 ships. Clean-room record: behavior cites the OpenSubsonic
    spec or observation, never GPL source.
  - **Matcher** (a beets autotag scoring port, MIT with beets' and `lap`'s notices), together with
    the beets translation half of `internal/engine/musicbrainz` and its conformance suite. Blocker:
    the embedded transliteration table derives from Python Unidecode (GPL-2.0-or-later), so the
    module ships a `func(rune) (string, bool)` seam and the generator, never the table.
  - **FLAC tag I/O** (`tagio`, MIT): a crash-safe Vorbis comment and PICTURE writer on mediafile's
    field table, which no permissive Go library offers. Boundary work: cut `internal/atomicfile`,
    vendor its test fixtures, rewrite process citations.
  - **Conformance corpus** (its own repo): strip MusicBrainz's `tags` and `genres` arrays
    (CC BY-NC-SA) first, and rewrite the README for strangers.
  - Declined: a standalone MusicBrainz client (`musicbrainzws2` covers it), `atomicfile`, the
    store's migrations, and the replay stub.
  - **dubplate stays MIT (Geoff, 2026-09-25; path 1):** the binary stops embedding the
    Unidecode-derived table. It carries a pinned checksum of the Unidecode 1.4.0 package instead;
    at setup it downloads that package, verifies it, and builds the table into the state directory
    with the generator's extraction logic ported to Go, with an offline path from a local file and
    a `doctor` row. The table stays byte-identical, so conformance is unchanged. The matcher reads
    it through the same `func(rune) (string, bool)` seam the published library needs. A small pass,
    due before the first release strangers can install (with `packaging`), plus a lawyer's
    confirmation of the distribution reading before that release. **Landed 2026-10-03**
    (HISTORY, the transliteration entry). Routed here for the module's publication:
    - The lawyer reads the four Unidecode-derived items the repo still carries, not an absolute
      claim: `internal/engine/matcher/testdata/case-mapping-sweep.tsv` (56 rows computed through
      Unidecode 1.4.0), the pinned lookup rows in `internal/engine/matcher/unidecode`'s tests,
      `tools/unidecode-table/generate.py` (imports the GPL library), and `Lookup`'s port of
      `_get_repl_str`'s rules.
    - Git history: the `.tbl` stays in every commit before the pass's Task 2. Whether history is
      rewritten before the repo goes public is the same lawyer's question (the fresh scrubbed
      repo planned at 0.8 may answer it).
    - The transliterator holder is process-wide, installed once by the main package. A published
      matcher library should weigh passing the seam explicitly instead. #initiative:dubplate-server *(swept 2026-11-23)*
- [ ] #98 Packaging (`packaging`). Make the estate easy for a stranger to set up from its ingredients (beets
  or its harvested successor, the binaries, their Cloudflare account, any
  VPS). Opens with a brainstorm; context staged in agent memory (distribution
  model: binary-as-installer vs clone floor; cloud-init generation; existing-box
  bootstrap; pre-setup-VPS option map). **Runs after `dubplate-organizer`**
  (resequenced 2026-09-01, was after `uploader`) so it packages the final
  two-binary shape rather than an intermediate. Five setup pieces moved into 0.8
  (2026-09-24; re-keyed from "2.0", Geoff, 2026-09-25): the TLS listener, the Navidrome import (moved after 0.8, Geoff 2026-11-20), arm64 builds, `dubplate
  init`, and `dubplate upgrade`; packaging builds on them rather than owning them. The `oss-pair` write-up below
  doubles as its demand test.
  Carried option (Geoff, 2026-09-03): evaluate a Wails desktop app as a
  third head on the shared engine: the existing Svelte UI in each OS's
  own webview (native shell, single small binary per platform; macOS
  notarized DMG, Windows signed installer, Linux Flatpak pinning
  WebKitGTK), runnable embedded (engine in-process, no server) or as a
  client of a hosted estate over the versioned API. Sequencing is firm:
  the bubbletea TUI local organizer builds first after the server; the
  Wails head waits beyond that.
  Configuration brief for the TUI (connection profiles, the machine
  settings and credential files, the attach overlap report and its four
  verbs) and for every settings surface:
  `docs/specs/2026-09-11-configuration-homes-design.md`
  (revision 3, 2026-09-12). #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #99 Photo curation for the web surface (`photo-curation`). Curate about 300 openly licensed photographs of music scenes, show flyers, and zine covers for
  the login rotation, the credits gallery, the empty library, and the error pages. The design is
  `docs/specs/2026-09-25-photo-curation-design.md` (revision 2.2, approved 2026-09-25),
  which supersedes the visual identity spec's curation rules where they differ; the active plan is
  `docs/plans/2026-09-25-photo-curation-round-one.md`. Inputs:
  `docs/research/2026-09-24-identity-photos/`. Owner touchpoints: the sorting sittings
  and sending the outreach letters. Separate from the ladder; `intake` consumes it.
  Round one closed on 2026-09-26 with 116 photos committed to `photos/`, and Geoff ruled the pool
  enough for 0.8.0, so later rounds are continuing work that never blocks a release. Each later
  round starts from the targets in `docs/research/photo-curation-rounds/round-1.md`
  (Round close) and the artist list beside it, ranks period photos first, and budgets the sorting
  page as its own task. The outreach letters (drafted under the identity-photos research) wait
  until dubplate has a public product to point to (Geoff, 2026-09-26); most of the outreach list's
  gaps, such as early Devo, go-go, and the 1980s dancehall archives, are reachable only that way. #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #100 The project site (`project-site`). dubplate's public project home for strangers: a standard cairn site in its own repo
  (`~/Projects/dubplate-site`) that vendors the theme tokens, the guides, and the generated
  references from a pinned dubplate release, checked against a lock file. Spec:
  `docs/specs/2026-09-25-project-site-design.md` (revision 2.5, approved 2026-09-25).
  **Trigger:** cairn's docs reset has closed and `create-cairn-site` is published on npm; the
  build doubles as a stranger's trial of cairn's docs. Phase A builds to a `noindex` preview and
  moves the principles spec's is/isn't lines and legal note into `docs/guide/` (its erratum then
  lands). Two generators are owed to dubplate: the reject-page generator when `intake` merges, and the
  configuration-reference generator when `admin-api` merges. Phase B publishes with 0.8, beside public
  signed binaries and a fresh public source repository from a scrubbed 0.8 snapshot. Open: the
  domain, `dubplate.dev` or `dubplate.studio`, due before Phase B. #initiative:dubplate-server *(swept 2026-11-20)*
- [ ] #101 Open-source the pair (`oss-pair`). Publish the uploader and the pings Worker as documentation-linked siblings:
  a validated-intake drop target and a dead-man's-switch monitor, proven here
  first. Preconditions: months of group use, the uploader's auth/validator
  seams, and a clear-eyed maintainership decision. First deliverable,
  independent of any code release: the validated-intake pattern write-up (what
  each layer catches that the others cannot; 907.life is a natural home),
  which costs no maintainership and doubles as the packaging demand test. #initiative:dubplate-server *(swept 2026-11-20)*

## Won't do

Standing rulings. A sweep skips this section, and only Geoff reopens an entry, by moving it back.

- #4 pings: `remove-check` has no `--force` escape for a check whose route record is permanently missing: the fix lives
  entirely in the pings repo and nothing in this repo references pings, so it belongs in that repo's backlog (Geoff,
  2026-11-16)
- #109 Workstation process changes (the nested-gate guard, the estimate rule, fewer re-plan review rounds, a split `pass-core`, one copy of each rule, and tokens in the score; findings X1 to X6 of `docs/research/2026-11-10-whole-repo-review.md`): dropped, because `building-from-specs` replaced the process they changed (the reshape sweep, approved with its spec, 2026-11-22)
- #169 The score dump diverged once during `engine`'s T3 lane and matched on ten reruns: the dump was a session-only harness nothing in the repo can rerun, and the conform corpus tests in every gate would show unstable scores (Geoff, 2026-11-22)

## Done

- [x] #195 `configHolders` in `internal/archtest/confighomes_test.go:18` is a hand-kept list of eight packages, so
  a package that declares settings and is missing from it (`internal/ops/admin` today) is never read against record
  0010. Build the list from the tree: every package under `internal/` whose `config.go` imports
  `internal/settings` or `internal/config`. The test then fails for a new package that breaks the rule, and a wrong
  path cannot pass. Found by `harness-shape` (PR #35) #arch #test (2026-11-29): done: the test walks the tree and `ops/admin` is exempt as a package (PR #39, commit `1f277aff`) *(2026-11-29 → 2026-11-30)*
- [x] #194 Two accepted records cite test files that `harness-shape` (PR #35) moved to `internal/archtest`: record
  0010 at line 28 names `TestConfigurationStaysInConfigFiles` in `internal/settings/layering_test.go`, and record
  0016 at line 39 names `TestSentinelTextIsBare` in `internal/harness/conform/arch_test.go`. Record 0001 forbids
  editing an accepted record's text, so the fix is a superseding record, or the form change the records plan gives the
  15 records (STATUS "Next action" 2). Fold it into that plan's screen. Found by `harness-shape` (PR #35)
  #arch (2026-11-29): done: record 0020 cites the moved `TestConfigurationStaysInConfigFiles` (PR #39, commit `1f277aff`), and record 0039 cites `internal/archtest/source_test.go` for 0016's rule (PR #40, commit `faff7831`) *(2026-11-29 → 2026-11-30)*
- [x] #185 Fail on a new test-only export: the `deadcode` leg fails on a finding outside its exclusion file.
  Source: Geoff, 2026-11-23 #improvement #gate: done: commit `360712b4` (the architecture cleanup, task 10)
  *(2026-11-23 → 2026-11-30)*
- [x] #77 `api request admitted` is logged before the method and path checks, so an unknown operation logs as
  admitted. Take it in a log pass. From PR #4, 2026-10-12 #ops: done: `internal/ops/opshttp/opshttp.go:215-217` (`cleanup-ops`) *(2026-11-23)*
- [x] #121 The ops seam, residue after `cleanup-ops`: the admit order, the four removed operations, and the audit
  actor landed. Still open: the merge of the mount and the handler beyond the order, `Code` as the `errors.Is`
  target, and O5's merge of the actor types. Findings O1, O4, and O5,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #ops #arch: duplicate of the 2026-11-23 architecture read's findings in `docs/specs/2026-11-23-architecture-cleanup/server-access.md` (`internal/ops/ops.go:1`, `internal/ops/opshttp/authorize.go:19`) and task 1's `Actor` merge *(2026-11-23)*
- [x] #123 `auth` and `serve` trims, residue after `cleanup-ops` and the health-check move: `statusCapture` and the
  job runner's backup hook are gone. Still open: surface ahead of a caller, the doubled request check, hand-rolled
  stdlib, and the rest of the smaller items. Findings O3, O8, O9, and O14,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch: duplicate of the 2026-11-23 architecture read's `auth` and `serve` findings in `docs/specs/2026-11-23-architecture-cleanup/server-access.md` *(2026-11-23)*
- [x] #140 Doctor still prints "disabled (arrives at rung %d)" for a reserved class (`cmd/dubplate-server/doctor.go:88`, asserted at `doctor_test.go:163`), the phrase `cleanup-store` took out of the config refusal text. Reword both. Found by `cleanup-store` (PR #14) #improvement: duplicate of the 2026-11-23 architecture read's "Rung" in operator output finding (`cmd/dubplate-server/doctor.go:71`), in `docs/specs/2026-11-23-architecture-cleanup/server-boundaries.md` *(2026-11-23)*
- [x] #160 `internal/harness/conform/arch_test.go` holds the layering tests for the engine, the server, and the
  harness in one file. Split it by what each test guards. Left alone by `engine` (PR #17), 2026-11-17 #arch #test: duplicate of the 2026-11-23 architecture read's "Import rules enforced six ways" finding (`internal/harness/conform/arch_test.go:1`), in `docs/specs/2026-11-23-architecture-cleanup/harness-shape.md` *(2026-11-23)*
- [x] #165 The `matcher` read's larger findings, left for a pass that touches the matcher's API: a typed `Consensus`
  struct in place of the likelies map, a typed option for the tunables that still take strings, deleting
  `QuietImportTunables` (test callers only), and unexporting `SDPatternsNoBracketDiscount`. Found by `engine`
  (PR #17), 2026-11-17 #arch: duplicate of the 2026-11-23 architecture read's `matcher` findings (`likelies.go:45`, `tunables.go:336`, `tunables.go:358`), in `docs/specs/2026-11-23-architecture-cleanup/engine.md` *(2026-11-23)*
- [x] #167 The `musicbrainz` second read (`sound with nits`): thirteen wire types (`Alias`, `CreditPart`, `Artist`,
  `ReleaseEvent`, `Area`, `LabelInfo`, `Label`, `ReleaseGroup`, `Medium`, `Track`, `Recording`, `Relation`,
  `RelationTarget`) are exported though nothing outside the package names them, and `AlbumSearch.Query` and `.Limit`
  have no outside reader. `buildTrack` searches the aliases twice, `credit.go` inlines `keyWithPreferredAlias`, and
  the `credits` struct only carries an artist id. `AlbumForID` repeats its fetch-then-translate pair, and the
  `retryAfter == ""` branch is redundant. `doc.go`'s third paragraph and several rebuttal paragraphs describe test
  process, not behavior, and the comment density reads 0.68 against `net/http/cookiejar`'s 0.35. Found by `engine`
  (PR #17), 2026-11-17 #arch: duplicate of the 2026-11-23 architecture read's `musicbrainz` findings (`release.go:42`, `query.go:45`, `release.go:15`), in `docs/specs/2026-11-23-architecture-cleanup/engine.md` *(2026-11-23)*
- [x] #181 A job handle's length and parse are restated: `handleLen` (`internal/ops/ops.go:94`) copies the length `internal/id` now owns, and `parseID` parses twice, through `ops.ParseHandle` and again with `id.Parse` (`internal/ops/local/jobs.go:373-376`). If `id`'s length changes, the refusal message names the old one. Have `ParseHandle` return the parsed id, or drop `handleLen`. Found by `structure-doctor`'s readers (PR #25) #improvement #arch (2026-11-23): duplicate of the wire-contract task's done item 5 (`parseID` and `handleOf` go), `docs/specs/2026-11-23-architecture-cleanup.md` *(2026-11-23)*
- [x] #173 Restart the `structure` milestone's third piece, `structure-doctor`: write a spec under
  `building-from-specs`, scoped from `structure-doctor-planner-prompt.txt` in
  `~/Projects/initiatives/dubplate-server/plans/2026-11-17-structure/`. The spec carries #123, #124, #143,
  #144, #147, and #156, less any the reshape's task 3 closes first. Paused 2026-11-20 and resumed only under
  `building-from-specs`. #improvement #arch #milestone:structure (2026-11-22) *(swept 2026-11-22)* *(2026-11-22 → 2026-11-23)*
- [x] #172 Three comments (one in a test) still name `cmd/dubplate-server/auth.go` as the home of the auth settings, which moved to `internal/auth/config.go` in `structure-keys` (PR #19): `internal/config/config.go:12`, `internal/config/keys.go:68`, and `internal/config/keys_test.go:41`. `internal/notify/notify.go:119`'s "(auth.go)" is go-mail's file and stays. #docs (2026-11-20) *(swept 2026-11-22)* *(2026-11-20 → 2026-11-23)*
- [x] #147 One copy of a value parser is left from #118's normalizer copies: `adminAddress` (`cmd/dubplate-server/store.go:299`), `doctor`'s parse of `DUBPLATE_ADMIN_EMAIL`, repeats the `mail.ParseAddress` and lowercase step the config load runs. It reads the one parse instead. Found by `cleanup-store`'s whole-branch review (PR #14) #arch #config *(swept 2026-11-20)* *(2026-11-16 → 2026-11-23)*
- [x] #144 Both serve-backed doctor probe tests (`cmd/dubplate-server/doctorprobe_test.go:398` and `:754`) drain `served` in the poll loop's early-exit case, so the cleanup's `<-served` blocks forever after that `Fatalf` (seen when the web build is missing). Record the received error and skip the cleanup read. Found by `cleanup-store`'s T7 (PR #14) #bug #test *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] #143 `TestDoctorBoundaryProbe_TrustedLoopbackEndToEnd` failed once in CI and passed on rerun: `freePort` (`cmd/dubplate-server/doctorprobe_test.go:359`) reserves a port then releases it, so the route answered 200 before the store existed and `denyUnidecodeNetwork` fired. Hold the listener or retry on bind. Found by `cleanup-store` (PR #14) #bug #test *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] #175 Take certifi 2026.10.23 in `tools/venv/requirements.txt` (pinned 2026.7.22). Dependabot alert #1 (critical, 2026-11-23): the pinned certifi bundles emSign root CAs whose intermediate keys are compromised, first patched in 2026.10.18. TLS roots only, so it needs no `make derive`. Split from #132 by the 2026-11-22 sweep #security #infra (2026-11-22) *(2026-11-22 → 2026-11-23)*
- [x] #133 `TestBusyTimeout` (`internal/store/conn_test.go:364,385`) failed once on a GitHub runner (run 43815685425, head `dd52636`, whose tree equals the green run on `2b9672a`): both subtests got `database is locked (5) (SQLITE_BUSY)` at `BeginTx`. It is timing-dependent and now gates every PR, so it can turn the check red with no code change. Make it wait on a signal, not a clock. Found by `cleanup-ci` (PR #12) #bug #store (2026-11-16) *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] #129 Take `modernc.org/sqlite` v1.62.0 (held at v1.60.1 with `modernc.org/libc` v1.77.1). `TestUpdateDeadline/shorter_than_the_busy_timeout_waits_the_busy_timeout` fails on every run at `internal/store/write_test.go:601,605` ("operation returned before the 400ms deadline"; "update: begin write: context deadline exceeded, want ErrBusy"): v1.61.0 stops a statement waiting under `busy_timeout` once its context is done and returns the context's error, which reverses the premise of the test's "Measured: SQLite's busy handler does not stop for the driver's interrupt" comment (v1.61.1 does the same for `Tx.Commit`). The bump rewrites that subtest for the new contract, checks what `Update` maps a deadline hit while waiting on a lock to, and takes v1.62.1 (2026-11-13) with the `modernc.org/libc` pin its `go.mod` names. Found by the `cleanup-ci` dependency sweep #bug #infra (2026-11-16) *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] #105 Add `run: allow-serial-runners: true` to `.golangci.yml`: golangci-lint 2.15.0 exits with an error when another run holds its lock, so two worktrees' gates linting at once fail instead of waiting. The rest of the old item landed in PR #13. Finding G8, `docs/research/2026-11-10-whole-repo-review.md` #gate *(swept 2026-11-22)* *(2026-11-10 → 2026-11-23)*
- [x] #154 `npm run check --prefix web` fails in a fresh worktree with `File '$app/tsconfig' not found` until `make web-build` generates `.svelte-kit`: have the worktree setup run `svelte-kit sync` or say so in the adapter. Found by `cleanup-web`'s T4 subagent (PR #15) #improvement #gate (2026-11-16) *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] #136 Three gate texts outside `cleanup-gate`'s files still describe the old gate: `docs/standing-rules.md:55` and `:105` name `make check` (the gate now splits `make web-build` and `make web`), the adapter's fast-lane paragraph (`.claude/skills/dubplate-pass/SKILL.md:194`) sends a path under `scripts/checks/` to the full form though `check.sh` no longer has that row, and `web/scripts/gates/ai-tells.ts:3` cites cairn's `scripts/checks/` path without saying it is another repo's. Reword each. Found by `cleanup-gate` (PR #13) #improvement #gate (2026-11-16) *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] #128 Trim `CLAUDE.md` (13,705 bytes): every session loads the whole file, and the workstation pilots set a size budget for it #improvement #infra #initiative:workstation-refinement (2026-11-11) *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] #108 Adapter and process changes: G14, G15, and G19 were `cleanup-ci`'s. G18, the settings
  allow rules for mandated commands, rides the round's close packet. G16 and G17 stay with `workstation-refinement`
  (`#initiative:workstation-refinement`). Findings G14 to G19, `docs/research/2026-11-10-whole-repo-review.md`,
  2026-11-10 #process *(done: G14, G15, and G19 landed in `cleanup-ci`; closed by the reshape sweep, 2026-11-22)*
- [x] #157 The `dubplate-pass` `auth-data` path map omits `internal/ops/**`, which holds the `/api/v1` authorization
  layer (`opshttp`) and the admin seam that writes roster audits, so a pass touching only that tree is not classed
  `auth-data`. Found by the `cleanup-ops` whole-branch review, 2026-11-16 #arch #process *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] #138 `doctor.lookupEnviron` is a one-line delegate to `config.Lookup`: inline it at its callers. Found by `cleanup-store` (PR #14) #arch *(closed by pass structure-keys, PR #19, 2026-11-20)*
- [x] #139 `Registry.Superseded` has no production caller, only three tests (`cmd/dubplate-server/intake_test.go:67`, `templatekeys_test.go:95`, `internal/config/registry_test.go:70`): remove it or name the caller that needs it. Found by `cleanup-store` (PR #14) #arch #config *(closed by pass structure-keys, PR #19, 2026-11-20)*
- [x] #110 Delete the MusicBrainz limiter, which has no caller and a spacing bug, until a rung meters. Finding E2,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine, 2026-11-17, PR #17)*
- [x] #111 tagio: state the 69 fields once, and drop the registry that dispatches over one format. Findings E1 and E5,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine, 2026-11-17, PR #17)*
- [x] #112 matcher: straight-line distance functions in place of one component per file, typed tunables, the
  unexported surface, and strdist's regex cache. Findings E3, E4, E6, and E7,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine, 2026-11-17, PR #17; the
  typed `Consensus` and option types are filed as new items)*
- [x] #113 musicbrainz and unidecode leftovers, with the retried cancelled context and the uncapped response body.
  Findings E8 and E9, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine,
  2026-11-17, PR #17)*
- [x] #114 Harness trims and the latent pattern-table grading bug; takes #30, #33, and #35 with it. Findings E10 and
  E11, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #harness #arch *(closed by pass engine,
  2026-11-17, PR #17)*
- [x] #115 Engine and harness tests that restate or cannot fail, and comments that cite passes and rulings. Findings
  E12 and E13, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #test *(closed by pass engine,
  2026-11-17, PR #17: the citation leg gates)*
- [x] #59 Run `make derive` once before the first pass that depends on the matcher or the beets oracle (expected:
  `pipeline`), and expect no diff. Carried from the alignment pass, 2026-10-11 #harness *(closed by pass engine,
  2026-11-17, PR #17: `make derive` passes with no diff)*
- [x] #19 The add-member hint text uses `opacity-70` on `base-content`
  (`web/src/routes/members/+page.svelte:323`, and the roster line at `:252`), a contrast the theme gate does not
  measure. Measure it or use a token with a gated pair. Found by the navidrome-removal close, 2026-10-06
  #web *(closed by pass cleanup-web, 2026-11-16: the class is gone, the text takes `base-content`)* (commit 3915b94)
- [x] #6 Verify the carried SELinux one-time check on the state dir at first deploy. done: `docs/HISTORY.md:8357-8360`
  records the check as Enforcing with the right labels *(2026-11-16)*
- [x] #56 The `id3-tags` reject copy must name a working strip method: duplicate of #83 *(2026-11-16)*
- [x] #36 `web/scripts/gates/root-absolute.ts` second `srcset` pattern flags a base64 data URI: duplicate of #57
  *(2026-11-16)*
- [x] #5 provision.sh: `ssh_cidrs_json` exits only its substitution subshell on malformed input: duplicate of #68
  *(2026-11-16)*
- [x] #61 Before the 0.8 release, recheck TypeScript 7: duplicate of #130 *(2026-11-16)*
- [x] #122 `AddMember` re-reads the member after the commit, so a failed read answered 500 for a committed add. Finding
  O6, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #bug #auth *(2026-11-16, PR #16)*
- [x] #119 Store and config tests that cannot fail, and `config`'s process comments. Findings S13 and S14,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #test *(2026-11-16, PR #14)*
- [x] #118 config: one per-kind parser and one exported lookup, `Floor` and `Ceiling` on `Threshold`, and a typed
  `KeyError`. Takes #78's normalizer copies. Findings S8 to S10, `docs/research/2026-11-10-whole-repo-review.md`,
  2026-11-10 #config #arch *(2026-11-16, PR #14)*
- [x] #117 Store, backup, and settings seams: one pruner, one restore intent, a narrower `Inspect`, two lock entry
  points, one atomic write, the unused exports, and `%w` in refusals. Findings S2, S4 to S7, S11, and S12,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(2026-11-16, PR #14)*
- [x] #116 A `--from-file` restore never fsyncs `staging/`, so a power cut can leave a store that refuses every open;
  give the restore session one seal step. Findings S1 and S3, `docs/research/2026-11-10-whole-repo-review.md`,
  2026-11-10 #bug #store *(2026-11-16, PR #14)*
- [x] #26 The 6d architecture reads' settings accessor held its mutex across a database read (`internal/settings/accessor.go`), and doctor's comment said every refusal `validateMagicLinkSource` returns is keyed while `validateSMTPPort` returned plain errors. The accessor reads the row outside the lock, and every refusal is a `config.KeyError` with the comment gone, so the rest of #26 is closed by #117 and #118. Source: `docs/research/2026-10-07-6d-architecture-reads.md`, "To file". 2026-10-07 #arch *(2026-11-16, PR #14)*
- [x] #134 `scripts/check.sh` lines 113-122 still say `CHECK_CITATIONS` flips to fail "at the comment-cleanup task" and `CHECK_EXPORTED_UNUSED` flips once dead surfaces clear. `docs/standing-rules.md` now says the citation leg gates in round `engine` and the exported-unused leg stays a warning. Reword the header to match. Found by `cleanup-ci`'s review (PR #12) #improvement #gate (2026-11-16) *(2026-11-16, PR #13)*
- [x] #34 A scoped run that skips the rendered leg launches no browser and could take the light lane, but the lane
  is chosen before `check.sh` classifies the change, so it queues on the heavy lane. Found by the gate scope pass,
  2026-10-10 #gate *(2026-11-16, PR #13)*
- [x] #67 The gate's process-citation leg misses `R-6c` patterns (staged legs 317/127). Carried from the alignment
  pass, 2026-10-11 #gate *(2026-11-16, PR #13)*
- [x] #69 `scripts/check.sh` still says "boundary gate", a retired term. Found by the alignment pass, PR #2 #gate *(2026-11-16, PR #13)*
- [x] #104 Cut the gate's run time: per-leg timing first, then the rendered matrix, gitleaks over ignored trees, the
  web build on a scoped run, the lane choice (with #34), and Vale under scope. Findings G1 to G6,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #gate *(2026-11-16, PR #13)*
- [x] #97 PR test CI. A workflow runs `bash scripts/check.sh` on every `pull_request`
  (`.github/workflows/check.yml`) #gate #initiative:dubplate-server *(2026-11-15, PR #12)*
- [x] #70 `docs/standing-rules.md` "Gate legs" named old rung ids and said two legs gate at a comment-cleanup task;
  it now names who holds each duty #gate *(2026-11-15, PR #12)*
- [x] #127 The re-plan sitting, for Geoff's rulings before `pipeline` is planned: replace rung 10's beets migrator
  with a folder-admit verb, run streamer slices 3 and 5 first with a private deploy, and the three scope candidates
  for after 0.8. Findings P1 to P3, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #plan: closed
  2026-11-15: answered by Geoff's rulings of 2026-11-15 (the folder-admit command replaces the migrator, no private
  deploy, the three candidates sit after 0.8)

- [x] #7 Create the Navidrome group accounts (owed; per-contributor intake is the uploader's job, but listeners still
  need logins) #onboarding: closed 2026-11-10: Navidrome is retired, and members sign in through dubplate

- [x] #3 Fix STATUS/runbook wording: musicbox-navidrome was called a "pull" check; KV shows all four checks are push
  (the box's navidrome-check timer drives it) #infra: closed 2026-11-10: the musicbox checks and Navidrome are retired

- [x] #102 Fix the three errcheck findings golangci-lint 2.15.0 raises on a bare `<-exited` receive:
  `cmd/dubplate-server/backup_test.go:904`, `internal/ops/local/process_test.go:149`, and
  `internal/ops/opshttp/contract_test.go:949`. They fail `make lint` in `scripts/gate.sh` on a
  branch that touches no Go file (found 2026-10-17): each receive now logs the killed child's expected exit error instead of dropping it, 2026-10-17 #infra #initiative:approval-packets
- [x] #55 The first migration after `0005` carried R-6d4's keep limit and joined the older-store table map: `0006`
  adds its tables to `olderstore_test.go`'s map and an undo list for the column and index; R-6d4's keep limit stands as
  6d recorded it, since no measured case asks to change `ServeOptions.Keep`, closed by `intake-1` (T4), 2026-10-12
  #store #rung:intake
- [x] #71 The rung 7 spec's 7c cited HISTORY line 898 for the 5c-iv handoff: repointed to #57, closed by `intake-1`
  (T13), 2026-10-12 #rung:intake
- [x] #12 `member add --help` now marks `--name` and `--username` "(required)": closed by the `admin-api-1` pass
  (T7), 2026-10-11 #security
- [x] #17 The members page maps every add refusal detail, `invalid_address` included, to its field for the invalid
  state and the focus (`FIELD_FOR_DETAIL`): `admin-api-1` T9, 2026-10-11 #web
- [x] #21 `deck-coverage.ts` reads its one Go outcome source and checks only that the parse is non-empty and names
  `signed_out`, with no exact count: `admin-api-1` T11, 2026-10-11 #web
- [x] #23 The roster API is retired and the pages read `/api/v1`'s JSON refusals first, so a 403 no longer shows the
  cross-site copy: `admin-api-1` T9 and T11, 2026-10-11 #web
- [x] #25 The seed rule wraps the parse error, never a nil `Validate`: `admin-api-1` T4, 2026-10-11 #config
- [x] #51 The admin write path: the last-admin guard, removal with the epoch bump and demotion on the actor's
  `UserID`, and `settings reset` for an admin row that refuses `serve`'s start: `admin-api-1` T3 to T8, 2026-10-11
  #auth
- [x] #53 The roster line's blank-username conditionals, the unreachable `duplicate_principal` mapping, and the
  fixture-roster comments are gone with the roster API: `admin-api-1` T9 and T11, 2026-10-11 #web
- [x] #1 Write the Go-rewrite retrospective: closed under lean ruling 8: history is git and PR bodies, 2026-10-11
  #infra

- [x] #11 Resolve the docker compose leg's `command -v docker` skip: retired with the leg
  itself (`d1e93e9` removed the compose leg from `scripts/check.sh`), 2026-10-05 #infra
- [x] #29 The session credential scan treated every string leaf holding `?` as a URL query: it now splits the leaf
  on `?`, `&` and `;`, reads only `key=value` fields, and refuses nothing for prose (`be9abf5`), 2026-10-10 #harness
- [x] #22 `harness capture` overwrote an existing case with no existence check: capture and synth now share one
  overwrite guard (`e561c32`, slice 2b Task 1), 2026-10-10 #harness
- [x] #27 `check.sh --scope-changed` ran the rendered leg for a harness-only change: the conform and rendered scopes
  are derived apart (`e561c32`, slice 2b Task 1), 2026-10-10 #gate
- [x] #131 Take `@types/node` 26.6.6: landed in the structure round's sweep, Geoff's ruling of 2026-11-20, 2026-11-16 #infra *(closed by pass structure-base, 2026-11-20)*
