# Spec: backups left to the operator, and three fixes

Initiative: dubplate-server
Status: done 2027-01-01, approved. Geoff settled the design on 2026-12-31 ("design is settled.") and approved the spec in advance, as long as
it matches that design, by answering "yes, commit and push it, then start the chain".
Merge rule: deviation

## Intent

Geoff, 2026-12-30: "I'd like to check if there's any dubplate work that could occur alongside the
queue-pages-chain, progressing dubplate towards its 0.8.0 release." Of three options he picked "1", which read: "Take
dubplate's own backups out, and fix three small bugs (recommended). You ruled on 2026-11-29 that 0.8 leaves backups to
the operator, but about 16,000 lines of backup code and tests are still there. A command that writes a safe copy while
the server runs would replace them. The fixes cap the memory that typed names can use in an upload, stop share links
from blocking members' covers, and stop a late answer from undoing a sign-out." On 2026-12-31, after the design was
played back: "design is settled."

| # | Goal | Tasks |
| --- | --- | --- |
| 1 | The `backup` and `restore` commands, their settings, their doctor rows, and rclone leave. The copy the store takes before a migration stays | `test-footing`, `restore-out`, `doctor-rows-out`, `backup-out` |
| 2 | `dubplate-server snapshot --to DIR` writes a copy while the server runs | `snapshot-verb` |
| 3 | A restore is done by hand from the runbook: stop the server, put the copy back, replace the two sign-in secrets | `backup-docs` |
| 4 | One upload's typed names total at most 524,288 bytes, as its paths do (#472) | `typed-names-cap` |
| 5 | Share links size covers in their own queue and slot (#445) | `share-cover-slot` |
| 6 | The server refuses a session that signed out. The member's other devices stay signed in (#444) | `sign-out-record` |

Not in this spec: any change to a page; any migration; household-it's nightly script; a deploy; the second half of
#444; the count of answers built at once in #472.

**Held for Geoff.** The design as played back had the snapshot copy "sign-in state". Records 0083 and 0093 say no
backup holds `auth/app-passwords.key`, so the snapshot copies the database and the pictures only. On a new box app
passwords stop working until members make new ones, and share links keep playing until they expire but leave their
owner's list. After any restore members sign in again by mail. A restore on the same box keeps the key.

The work fails if a snapshot can't be restored by the runbook's steps, if a check ends weaker than it began, or if a
signed-out session is admitted.

## Approaches

| Approach | Verdict |
| --- | --- |
| The plainest: delete the commands, and have the operator stop the server and copy the state directory | What household-it does today, and it keeps working. It costs a nightly stop, so the snapshot command is added |
| Keep the backup command and trim it | Against the 2026-11-29 ruling; rclone stays a second outside program |
| Snapshot through the `sqlite3` program's `.backup` | A new outside program, against record 0060 |
| Chosen: `VACUUM INTO` through the store's own verified copy, then the pictures, then one rename | Reuses `stageCopy`, `copyInto`, `verifyCopy`, and `requireFree`, which already hold four tested properties |
| Sign-out by raising the member's epoch | Signs out every device; Geoff's design keeps the others |

## When it goes wrong

| Limit | Value | Why |
| --- | --- | --- |
| Typed names in one upload | 524,288 bytes | The path limit, `maxPathBytes` |
| Share sizing slots | 1, apart from members' | Two decodes at once at most, under 32 MB |
| Share sizing waiters | 16 | Sixteen of the slowest 0.4 s sizings clear in 6.4 s, inside the 20 s wait; a share page asks for one cover |
| A sign-out record's life | The session's `AnchoredAt` plus 17,520 hours | The cap setting's ceiling, so no later setting outlives the record |
| Snapshots at once | 1, by the kind lease `snapshot` | A second run exits 75 |
| Free space for a snapshot's database | `requireFree` on DIR's filesystem | The pictures aren't pre-checked; a full disk fails the run and the earlier snapshot stands |
| Spend | 10 to 20 points of the weekly limit, none of it Fable's | An estimate scaled from the last chain (`research`, "Spend") |

| What fails | What happens |
| --- | --- |
| A snapshot run is killed | DIR keeps the earlier `dubplate.db` and gains pictures, still a whole snapshot. The next run removes the unfinished file |
| DIR holds anything else | Refused by name; nothing is written |
| A stored picture is damaged or missing | The snapshot finishes and the new database lands. Each such picture is named and the exit is 1. A damaged file never replaces a copy in DIR |
| A sign-out record can't be written | 500 `failed`, the cookie is kept, and the header says the sign-out failed |
| A sign-out record can't be read | The request is refused |
| The share queue is full | 429 `busy` with `Retry-After: 1`, logged at Warn |
| A leftover `DUBPLATE_BACKUP_*` line | A named refusal at start |
| A leftover `store/restore-intent` | Every command refuses the store and names the runbook |

## Run rules

| Cause | Rule |
| --- | --- |
| The other chain's files | Tasks 1 to 8 change none of `web/**`, `internal/webapp/**`, and `cmd/dubplate-server/{routes.go,routes_test.go,serve_test.go,web_test.go,rendered*_test.go}`. Those files name only `testBackupBusy` and `seedBackupStore` from the code that leaves, and both stay under those names |
| The one shared file | `sign-out-record` moves one array element in `web/scripts/rendered/run.ts`, which the other chain's `report-page` names. A tick launches it only when `git fetch` and then `git show origin/master:docs/specs/2026-12-28-queue-pages.md` read `Status: done`, since two tabs share this checkout and neither may have pulled. Launched earlier, it builds anyway, and `claude-show-merge` sends back whichever task merges second |
| A check this spec edits | Only the ones "Checks this spec edits" names. Any other failing test means the code is wrong |
| Dead code after a removal | Run `go tool deadcode ./...` and the lint until both are quiet. Delete each function they name with its tests. Add nothing to `scripts/deadcode-exclusions.txt` (record 0050) |
| A product call with no precedent | Take the option cheapest to undo, and name the one passed over in `## Calls to check` |
| A clause expires with CI pending | A goal's time clause is twice the task's minutes |
| A mutation proof | Edit with the Edit tool, run the test as its own call, revert as its own call |
| Two chains in one checkout | This chain runs in its own tab, beside `queue-pages-chain`. Each tick reads only its own spec. A pull or a push that meets the other chain's waits for the next tick |
| `.claude/`, `BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md` | No task edits them. The closeout session changes the layering bullet at `.claude/skills/dubplate-build/SKILL.md:174` |

## Checks this spec edits

No check is weakened. Each edit below removes a subject that no longer exists or moves an assertion to its new home.

| Check | Task | Change |
| --- | --- | --- |
| `.github/workflows/check.yml` | `backup-out` | Drop `PIN_RCLONE_VERSION` and `PIN_RCLONE_SHA256` (lines 45 and 46), the `*.zip` branch of `unpack` (81), the rclone fetch (102 to 104), and `rclone version` (142). No job, step, or other pin changes |
| `internal/archtest/exec_test.go` | `test-footing`, `backup-out` | `TestOutsideProgramCheckFiresOnFixture` reads `internal/copies/encode.go` in place of `internal/backup/rclone.go`; then the `internal/backup` row leaves `execPackages`, which by its own rule only shrinks |
| `internal/archtest/layering_test.go` | `backup-out` | `backup` leaves the two forbid-lists at lines 84 and 101, since no such package exists, and the comment at line 46 loses the word |
| `TestPrepareServe_RefusalReleasesTheStore` | `restore-out` | Its exclusive open becomes a `flock` on `store/store.lock`, since `store.OpenRestore` is gone. The assertion is the same |
| `TestCoverArtAnswersAFullQueue` | `share-cover-slot` | Its stand-in answers `subsonic.ErrPicturesBusy`; one assertion is added |
| `TestDecodeIntent_Fixtures` and `internal/store/testdata/intent/` | `restore-out` | Deleted with the decoder. Record 0042 named it; record 0102 says so. `TestLeftoverIntentIsRefused` replaces it |
| `TestBackupCopy_*` (four tests) | `backup-out` | Deleted with `BackupCopy`, after `snapshot-verb` has put the same four properties in `TestSnapshotTo` |
| `TestRestoreCmd_BoxArchive`, `TestRestoreCmd_ArchiveAtSix` | `test-footing` | Renamed `TestPlacedArchive_Box` and `TestPlacedArchive_AtSix`; the archive is placed in `store/db/` by hand, and every assertion after the start is unchanged |
| `internal/ops/jobs` tests | `test-footing`, `backup-out` | The tests of the runner are rebuilt on `StartFolderAdmit` with their assertions unchanged; the backup-only ones gather in one file that `backup-out` deletes |
| `TestRosterFileKey_Superseded` | `snapshot-verb`, `restore-out`, `backup-out` | Its command list and loader rows gain `snapshot`, then lose `restore`, then `backup` |
| `web/scripts/rendered/run.ts` | `sign-out-record` | The real sign-out moves to the end of `SIGN_OUT_CASES`. The four rows after it reuse its cookie, which the server now refuses |

## Sources

| Mechanism | Kind | Source |
| --- | --- | --- |
| A copy taken while writers run | Documented, tested here | SQLite: "The VACUUM INTO command is transactional in the sense that the generated output database is a consistent snapshot of the original database."; `TestBackupCopy_LoopingWriter` |
| An interrupted copy is not trusted | Documented | SQLite: "if the VACUUM INTO command is interrupted by an unplanned shutdown or power loss, then the generated output database might be incomplete and corrupt." Hence the temporary name, the check, and the rename |
| The copy reaches the disk | Documented, shipped here | SQLite: "if the PRAGMA synchronous setting of the original database is NORMAL or FULL, then SQLite invokes fsync() or FileFlushBuffers() to sync the output database to disk"; `_synchronous=FULL` at `internal/store/conn.go:145` |
| A rename that survives a crash | Shipped here | `atomicfile.SyncDir`; `syncDir` in `internal/store/snapshot.go` |
| A checkpoint that doesn't stall writers | Shipped here | `checkpointNoWait`; `TestBackupCopy_CheckpointDoesNotStallWriters` |
| A picture's name proves its bytes | Shipped here | Record 0062; the name is the SHA-256 of the stored file (`internal/pictures/normalize.go:124`) |
| One job at a time by a lease | Shipped here | `TakeKindLease` in `internal/store/lease.go`; record 0074 |
| A bounded queue in front of one decode | Shipped here | `acquireSizing` and `TestSizingQueueBound` in `internal/pictures` |
| A record file that refuses | Shipped here | `EpochStore.checkSession` and the nonce records in `internal/auth` |
| A refused leftover key | Shipped here | `supersededKeys` in `internal/config/builtin.go`; `TestLoad_ContractTable` |
| A refused session read as signed out by the pages | Assembled from shipped pieces | `gateRefusals` in `internal/auth/gate.go:148`; the first real request proves it in `TestSignedOutSessionIsRefused` |

## Assumptions

| Assumption | Proof today | Who rests on it |
| --- | --- | --- |
| The least proven: each removal leaves no unreachable function behind | Read by search only; `deadcode` was not run, because the other chain holds that lane | `restore-out`, `doctor-rows-out`, `backup-out`, each of which runs it first |
| The three cuts compile one after another | The imports were read (`research`, "The cuts") | The same three |
| No rendered row but the four in `SIGN_OUT_CASES` reuses a cookie after a real sign-out | `web/scripts/rendered/` read; the other two real sign-outs sign in fresh | `sign-out-record` |
| The other chain's remaining tasks name no file here but `run.ts` | Their `Files:` lines read on `c02804de`; no glob here covers a file of theirs | Every task |
| household-it's nightly copy calls no dubplate command | `roles/backup/servers-backup` read | `backup-out` |

## Files

`research`, "Searches behind the file list", gives each search and its count, and "The cuts" says what leaves in
which task. `research` is `docs/research/2026-12-31-operator-backups.md`.

## Commands against the denials log

The last 30 days' refusals in this repo include a Python edit of a check file, a `sed -i` mutation chained with
`go test`, and a `gh pr merge`. A task edits with the Edit tool, runs each test as its own call, and never merges.

## Calls Claude made

Geoff's words settle the six goals. These are Claude's.

1. Nine tasks, not seven. One removal task would hold 17,545 deleted lines and edits in about 25 test files, far past
   90 minutes. It is cut in three where the code compiles and stays free of dead code: restore, then the doctor rows,
   then the backup command. Between the last two, `backup` still runs and doctor shows no backup rows.
2. `sign-out-record` runs last, because it can't pass `TestRendered` without one edit in the other chain's file.
3. The snapshot leaves the whole `auth` leaf out, by the held point.
4. A picture already in DIR is kept when its size matches the source and rewritten when it doesn't. No run hashes
   every picture; the runbook gives the `sha256sum` check.
5. DIR must exist. The command doesn't create it, so a mistyped path fails.
6. A failed sign-out keeps the cookie. Clearing it with no record would leave the session valid for a late answer.
7. A leftover `store/restore-intent` is refused by name, since nothing can finish it.
8. Three records, each amending and none superseding: superseding 0042, 0054, or 0060 fails `check-records.sh`
   while other records cite them.
9. The launch bar in `docs/specs/2026-10-05-rungs-12-16-replan-design.md` is not edited, since a ratified spec gets
   no errata. Record 0102 and the runbook state the bar.
10. A share's busy answer logs at Warn.
11. Each cover route names its own busy sentinel and the wiring translates, since neither route may import the
    picture store.

## Backlog sweep

Run by hand by `standards:backlog-sweep`'s scoped method. A full sweep is due: `check-backlog --due` printed
`BACKLOG.md:1439: #221 carries no date`. Approving this spec approves these verdicts.

| Item | Verdict |
| --- | --- |
| #198 | done with `backup-out`: this is the spec it asks for |
| #141, #146, #148, #196 | done with `restore-out`: the intent and restore code they name is deleted |
| #252, #253, #320, #321, #323, #324, #325, #326, #507 | done with `backup-out`: the backup they name is deleted |
| #41, #76 | done with `backup-docs`: the check has no code home left, and the runbook's restore steps re-run each removal |
| #103 | done with `snapshot-verb`, without the `auth` leaf its text names (the held point) |
| #445 | done with `share-cover-slot` |
| #341, #349, #503 | done with `backup-docs`: one paragraph |
| #472 | keep, reworded to the number of answers built at once |
| #444 | keep, reworded to its second half, the late answer to a first sign-in link |
| #384 | keep, reworded: a hand restore on the same box still brings back removed app passwords, and the runbook step is the guard |
| #201 | keep, reworded: record 0102 says how 0060 now reads, and 0060 itself can't be superseded cleanly |
| #89 | keep, reworded without its backup half |
| #124, #176, #238 | keep, reworded without the backup they mention |
| #39, #142, #206, #209, #264, #322, #330, #407, #408, #500, #508 | keep: a task's files touch each, and no task changes what it asks |

## Proposed records

The texts are in `research`, "Record texts", each under 200 words. The task named writes its record as Accepted.

| Record | Title | Task |
| --- | --- | --- |
| 0101 | A snapshot holds the database and the pictures | `snapshot-verb` |
| 0102 | Backups are the operator's | `restore-out` |
| 0103 | A signed-out session is refused | `sign-out-record` |

## Tasks

| Task | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- |
| `typed-names-cap` | none | | 40 | security | Opus, medium |
| `share-cover-slot` | none | `typed-names-cap` | 70 | security | Opus, medium |
| `snapshot-verb` | none | `share-cover-slot` | 90 | security | Opus, medium |
| `test-footing` | none | `snapshot-verb` | 80 | security | Opus, medium |
| `restore-out` | `test-footing` | | 90 | security | Opus, medium |
| `doctor-rows-out` | `restore-out` | | 60 | security | Opus, medium |
| `backup-out` | `doctor-rows-out` | | 90 | security | Opus, medium |
| `backup-docs` | `backup-out` | | 70 | security | Opus, medium |
| `sign-out-record` | none | `backup-docs` | 90 | security | Opus, medium |

The nine tasks plan 680 minutes, one at a time. `research`, "Minutes", has the like tasks.

`standards:diff-reviewer` reads every task, and security is `standards:web-auth-security-reviewer`. Every task
touches an `auth-data` path, loads `go-conventions`, and writes its tests first.

Outside input is every name a member types, every request from a share link's holder, every cookie, every leftover
line in the environment, and everything already in DIR. Nothing trusts it: a name is counted before it is stored, a
cookie is verified before a record is written, and a file in DIR is matched by name before it is kept.

`B` is `$(git merge-base origin/master HEAD)`. `T` stands for `go test -count=1 -v`. "none" under Today means the test
doesn't exist, and the command prints `[no tests to run]`. Today's outputs were read on `c02804de`. Each "tests can
fail" row names a change and the test it must fail; `## Proofs` holds both and the `--- FAIL` output.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The full gate passes on the head | `bash scripts/gate.sh --merge` | not run | `gate exit: 0` |
| The other chain's files are untouched | `git diff --name-only "$B" -- web internal/webapp cmd/dubplate-server/routes.go cmd/dubplate-server/routes_test.go cmd/dubplate-server/serve_test.go cmd/dubplate-server/web_test.go 'cmd/dubplate-server/rendered*_test.go'` | nothing | nothing; for `sign-out-record`, the one line `web/scripts/rendered/run.ts` |
| The ledgers are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude docs/research` | nothing | nothing |
| No migration changes | `git diff --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The dead-code list only shrinks | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| The records pass | `bash scripts/check-records.sh docs/decisions` | `100 records checked, 0 problems` | `0 problems`, with the count each task names |
| Owners and layers hold | `T ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `T ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |

### Task 1: `typed-names-cap`

Name: typed-names-cap
Files: `internal/intake/names.go`, `internal/intake/service.go`, `internal/intake/*_test.go`
Parent: none

#472. `createNames` in `internal/intake/service.go` checks each typed name against `maxEnteredName`, 512 bytes, and
never their sum. A new constant `maxEnteredNamesBytes = 512 << 10` sits beside it in `names.go`. `createNames` adds
the bytes of every name it keeps, after trimming: the album's artist and album, and each file's artist and title.
Past the limit it answers `ops.NewError(ops.CodeInvalidRequest, ...)` with no detail, because a new detail would need
a page's copy. The comparison is `>`, so a total of exactly 524,288 passes.

The limit never binds at the default of 500 files: 500 files of two 512-byte names, with the album's two, are
513,024 bytes. At the ceiling of 2,000 files it cuts the names from 2,048,000 bytes to 524,288. It doesn't bound how
many answers are built at once, which stays #472.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Names past the limit are refused | `T ./internal/intake -run '^TestEnteredNamesTotalIsBounded$'` | none | `--- PASS`: 2,000 files of two 512-byte names answer `invalid_request` with an empty detail, and nothing is stored |
| 2 | The edge passes | The same test, rows `at the limit` and `one byte over` | none | `--- PASS`: 524,288 bytes is taken and 524,289 is refused, each total written as a literal |
| 3 | The default never binds | The same test, row `default file count` | none | `--- PASS`: 500 files of two 512-byte names are taken |
| 4 | Existing refusals are unchanged | `T ./internal/intake -run '^(TestServiceCreateClientFaults\|TestCreateRefusesEnteredNames\|TestAnswerSizeIsBounded)$'` | `ok` | `ok`, with no assertion changed |
| 5 | The tests can fail | `## Proofs` | no pull request | `no-sum` (the check removed), `off-by-one` (`>=` for `>`), each failing `TestEnteredNamesTotalIsBounded` |

### Task 2: `share-cover-slot`

Name: share-cover-slot
Files: `internal/pictures/size.go`, `internal/pictures/size_test.go`, `internal/share/route.go`, `internal/share/route_test.go`, `internal/subsonic/art.go`, `internal/subsonic/art_test.go`, `cmd/dubplate-server/playbackwire.go`, `cmd/dubplate-server/playbackwire_test.go`
Parent: none
Hold: typed-names-cap

#445. `Store.Sized` in `internal/pictures/size.go` is the one sizing queue: one slot, 64 waiters, a 20 s wait. The
share route calls it with no sign-in (`cmd/dubplate-server/playbackwire.go:82`), so a link's holder can fill all 64
places and every member's cover answers busy.

`pictures.Store` gains `SizedForShare`, the same work behind its own slot of 1 and its own bound of 16 waiters, with
the same wait. `acquireSizing` takes the slot and the waiters it uses, so both methods share one body.
`internal/subsonic/art.go:90` keeps `Sized`.

Neither route can import `internal/pictures`: the layering test follows imports through it to `internal/ops`,
which the music API may not reach. So each route names its own sentinel, `share.ErrCoverBusy` and
`subsonic.ErrPicturesBusy`, and the wiring translates. `pictures.SizingBusy(err)` reports
`errors.Is(err, ops.CodeUnavailable)`. In `playbackwire.go` the share's `Picture` becomes a function over
`pics.SizedForShare`, and the music API's `Pictures` a small type over `pics` whose `Sized` does the same; each
wraps its route's sentinel around a busy error and passes every other error through.

In `internal/share/route.go` a cover's `ErrCoverBusy` answers what the rate limit answers at lines 121 to 124:
`Retry-After: 1` and `answerState(w, http.StatusTooManyRequests, "busy")`, logged at Warn. Every other failure still
goes to `rt.failed`. `art.go` keeps its answer for `ErrPicturesBusy` and logs it at Warn, not Error.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A full share queue leaves members' sizing free | `T ./internal/pictures -run '^TestShareSizingHasItsOwnQueue$'` | none | `--- PASS`: with the share slot held and 16 share calls waiting, a 17th share call answers busy at once and a `Sized` call returns its picture |
| 2 | A full member queue leaves share sizing free | The same test, row `members full` | none | `--- PASS` |
| 3 | The member queue is unchanged | `T ./internal/pictures -run '^TestSizingQueueBound$'` | `ok` | `ok`, with no assertion changed |
| 4 | The share route answers busy | `T ./internal/share -run '^TestShareCoverAnswersAFullQueue$'` | none | `--- PASS`: 429, state `busy`, `Retry-After: 1`, no log line at Error; another failure still answers 500 `error` at Error |
| 5 | A music app's busy answer isn't an error line | `T ./internal/subsonic -run '^TestCoverArtAnswersAFullQueue$'` | `ok` | `ok`: its stand-in answers `ErrPicturesBusy`, every assertion stays, and one more reads no line at Error |
| 6 | The wiring translates busy | `T ./cmd/dubplate-server -run '^TestCoverBusyReachesTheRoutes$'`; `grep -c 'pics.SizedForShare' cmd/dubplate-server/playbackwire.go` | none; `0` | `--- PASS`: a busy sizing error comes out as each route's sentinel, and another error comes out unchanged; `1` |
| 7 | The tests can fail | `## Proofs` | no pull request | `one-slot` (`SizedForShare` takes `sizeSlot`; claim 1), `no-bound` (the share bound set to 64; claim 1), `busy-as-error` (the route sends busy to `rt.failed`; claim 4), `no-translate` (the wiring passes the error through; claim 6) |

### Task 3: `snapshot-verb`

Name: snapshot-verb
Files: `cmd/dubplate-server/snapshot.go`, `cmd/dubplate-server/snapshot_test.go`, `cmd/dubplate-server/main.go`, `cmd/dubplate-server/main_test.go`, `cmd/dubplate-server/auth_test.go`, `internal/store/snapshot.go`, `internal/store/snapshot_test.go`, `internal/pictures/copyto.go`, `internal/pictures/copyto_test.go`, `docs/decisions/0101-*.md`
Parent: none
Hold: share-cover-slot

#103. `dubplate-server snapshot --to DIR` runs as the service's user while the server runs. It opens the store with
`openOperatorStore` (`cmd/dubplate-server/member.go:41`), as `member list` does, and takes the kind lease `snapshot`.

| Step | What it does |
| --- | --- |
| 1 | Refuses unless DIR exists, is a directory, and after symlinks are resolved is neither inside nor around the state directory or the library (`within`, `folderadmit.go:214`) |
| 2 | Refuses, naming the entry, when DIR's top holds anything but `dubplate.db`, `dubplate.db.new`, a `dubplate.db.new-*` beside it, and `pictures`; or when `pictures` holds anything but two-hex folders of `<64 hex>.jpg` files and their unfinished `.tmp-*` files |
| 3 | Removes the unfinished files step 2 allows |
| 4 | Writes `DIR/dubplate.db.new` by a new `(*Handle).SnapshotTo(ctx, logger, staged)`: `backupCopy`'s body with the free-space check on DIR, so the copy is verified and the checkpoint never waits |
| 5 | Copies each picture not in DIR by a new `pictures.CopyTo`, through `atomicfile.WriteStream` at 0600 in 0700 folders it syncs. A picture there with the source's size is kept; another size is rewritten. A damaged source isn't copied, any copy in DIR stands, and the run goes on |
| 6 | Renames `dubplate.db.new` to `dubplate.db` and syncs DIR |
| 7 | Prints one line: the database's path, the pictures copied, and the pictures already there |
| 8 | Names every damaged picture step 5 met and every picture the copied database lists whose stored file is missing, then exits 1 |

Exit is 0, 75 when another snapshot holds the lease, and 1 otherwise, a damaged or missing picture included.
Neither stops the new database from landing (Geoff, 2026-12-31, accepting on #228: "The snapshot finishes and the
new database lands. It then names each damaged or missing picture and exits with a failure. A damaged file never
overwrites a good copy."). The help text says the snapshot leaves out
the music, the lossy copies, the transliteration table, the source tokens, and the `auth` folder, and names the
runbook for a restore. `backupCopy` and `BackupCopy` stay until `backup-out`. The task writes record 0101.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The copy is whole under writers | `T ./internal/store -run '^TestSnapshotTo$'` | none | `--- PASS`, with the four properties of `TestBackupCopy_LoopingWriter`, `_UncommittedWrite`, `_CheckpointDoesNotStallWriters`, and `_Refusals`, the free-space refusal read on the target's folder |
| 2 | Pictures copy once | `T ./internal/pictures -run '^TestCopyTo$'` | none | `--- PASS`: a second run copies none; a short file of the right name is rewritten; modes are 0600 and 0700; a name outside the stored form is not copied |
| 3 | The command works beside a running server | `T ./cmd/dubplate-server -run '^TestSnapshotCmd$'` | none | `--- PASS`: with a serve shell up, exit 0, `DIR/dubplate.db` opens at the store's version with an empty `pragma_integrity_check`, and each picture's SHA-256 is its name |
| 4 | It refuses bad targets | The same test, refusal rows | none | `--- PASS`: a missing DIR, a foreign file, DIR inside the state directory, DIR inside the library, and DIR around the state directory each exit 1 and write nothing; a held lease exits 75 |
| 5 | A killed run leaves a snapshot | The same test, row `interrupted` | none | `--- PASS`: with a leftover `dubplate.db.new` and the earlier `dubplate.db`, the earlier file is byte for byte until the rename, and the next run succeeds |
| 6 | The command is registered and classified | `T ./cmd/dubplate-server -run '^(TestRosterFileKey_Superseded\|TestNewRootCmd_RegistersSnapshot)$'` | first `--- PASS`, second none | both `--- PASS`, the list holding `snapshot` |
| 7 | The help says what is left out | `T ./cmd/dubplate-server -run '^TestSnapshotCmd$'`, row `help` | none | `--- PASS` on the five names |
| 8 | The record is in | `bash scripts/check-records.sh docs/decisions` | `100 records checked` | `101 records checked, 0 problems` |
| 9 | The tests can fail | `## Proofs` | no pull request | `rename-first` (step 6 before step 5; claim 5), `no-size-check` (claim 2), `inside-allowed` (step 1 dropped; claim 4), `free-on-leaf` (the check reads the store's folder; claim 1) |
| 10 | A damaged picture doesn't block the snapshot | The same test, row `damaged picture` | none | `--- PASS`: exit 1, the new `dubplate.db` is in place, every sound picture is copied, the output names the damaged one, and an earlier copy of it in DIR is byte for byte |
| 11 | A missing picture is reported | The same test, row `missing picture` | none | `--- PASS`: exit 1, the new `dubplate.db` is in place, and the output names the picture the database lists and the disk lacks |

### Task 4: `test-footing`

Name: test-footing
Files: `cmd/dubplate-server/main_test.go`, `cmd/dubplate-server/testmain_test.go`, `cmd/dubplate-server/backup_test.go`, `cmd/dubplate-server/backup.go`, `cmd/dubplate-server/folderadmit.go`, `cmd/dubplate-server/archive_restore_test.go`, `cmd/dubplate-server/placedarchive_test.go`, `cmd/dubplate-server/check_test.go`, `internal/ops/jobs/*_test.go`, `internal/archtest/exec_test.go`
Parent: none
Hold: snapshot-verb

This task changes no behavior. It moves what the removal would otherwise carry away.

| Move | Detail |
| --- | --- |
| The package's test footing | `TestMain`, `guardNetwork`, `testBackupBusy`, and `seedBackupStore` go from `backup_test.go` to a new `testmain_test.go`, names and bodies unchanged. `TestMain` still calls the three child branches, which stay where they are. `guardNetwork` keeps every test off the network |
| `requestCancel` | From `backup.go:169` to `folderadmit.go`, its other caller. The only change outside tests |
| The older-store proof | `archive_restore_test.go` becomes `placedarchive_test.go`. `seedBackupStore` makes the leaf, then the archive's bytes replace `store/db/dubplate.db` at 0600 with no `-wal` or `-shm` beside it (`storeDBPath`, `olderstore_test.go:160`). The start and what follows are unchanged |
| The jobs tests | Each test of the runner, recovery, and process is rebuilt on `StartFolderAdmit` with its assertions unchanged. The backup-only tests move to one file, `internal/ops/jobs/backup_test.go` |
| `check_test.go` | Its six `DUBPLATE_BACKUP_*` subjects become `DUBPLATE_STORE_LOCAL_SNAPSHOT_KEEP` and `DUBPLATE_JOB_RETENTION` |
| The exec fixture | `TestOutsideProgramCheckFiresOnFixture` reads `internal/copies/encode.go` |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The footing left `backup_test.go` | `grep -cE '^func (TestMain\|guardNetwork\|seedBackupStore)\|^const testBackupBusy' cmd/dubplate-server/backup_test.go` | `4` | `0`, and `4` in `testmain_test.go` |
| 2 | One production move | `git diff --name-only "$B" -- '*.go' ':!*_test.go'` | nothing | exactly `cmd/dubplate-server/backup.go` and `cmd/dubplate-server/folderadmit.go` |
| 3 | The older stores still start | `T ./cmd/dubplate-server -run '^TestPlacedArchive'` | none; `TestRestoreCmd_BoxArchive` and `_ArchiveAtSix` `--- PASS` | two `--- PASS`, with `store.StateCurrent` and an empty `pragma_foreign_key_check` as before |
| 4 | The jobs tests stand on folder-admit | `git grep -l 'StartBackup' -- 'internal/ops/jobs/*_test.go'` | five files | only `internal/ops/jobs/backup_test.go` |
| 5 | No jobs test was lost | `T ./internal/ops/jobs \| grep -c '^--- PASS'` | `36` | `36` or more |
| 6 | The check file reads no backup key | `grep -c 'DUBPLATE_BACKUP' cmd/dubplate-server/check_test.go` | `6` | `0`, with the same number of test rows |
| 7 | The exec check still fires | `T ./internal/archtest -run '^TestOutsideProgramCheckFiresOnFixture$'` | `--- PASS` | `--- PASS`, and `grep -c 'backup/rclone.go' internal/archtest/exec_test.go` prints `0` |
| 8 | The tests can fail | `## Proofs` | no pull request | `wal-left` (a stale `-wal` planted beside the placed archive fails `TestPlacedArchive_Box`), `no-guard` (`guardNetwork`'s call removed, and a test that dials a public address then passes where it failed) |

### Task 5: `restore-out`

Name: restore-out
Files: `cmd/dubplate-server/restore.go`, `cmd/dubplate-server/restore_test.go`, `cmd/dubplate-server/main.go`, `cmd/dubplate-server/main_test.go`, `cmd/dubplate-server/testmain_test.go`, `cmd/dubplate-server/auth_test.go`, `cmd/dubplate-server/intake_test.go`, `cmd/dubplate-server/serve_seed_test.go`, `cmd/dubplate-server/serve_store_test.go`, `cmd/dubplate-server/servewire.go`, `internal/backup/**`, `internal/store/**`, `internal/member/**`, `internal/catalog/**`, `internal/fsys/**`, `docs/decisions/0102-*.md`
Parent: test-footing

The `restore` command leaves, with everything only it reached. `research`, "The cuts", lists each file. In short:
`cmd/dubplate-server/restore.go` and `restore_test.go`; in `internal/backup`, `restore.go`, `restorepictures.go`,
`reconcile.go`, `fetch.go`, the restore half of `libraryroot.go`, and their tests; in `internal/store`, `restore.go`,
`swap.go`, `intent.go`, `testdata/intent/`, `ServeOptions.Reconcile`, `newerRestored`, and their tests. The backup
command and `BackupCopy` stay, and `TestMain` loses only its restore branch.
`TestPrepareServe_RefusalReleasesTheStore` took its exclusive open through `store.OpenRestore`; it now takes
`LOCK_EX|LOCK_NB` on `store/store.lock` itself, as `TestMemberAddCmd_LockHeldPastDeadlineRefuses` does.

A leaf that holds `store/restore-intent` is still refused, by a check that the file exists. The state stays
`StateRestoreInProgress`, and the message names the runbook's restore section. `besideCopy` in
`internal/store/classify.go` keeps both branches for now, but each message names the copy and the runbook's
"Backup" section in place of a `restore` command.

The task writes record 0102 first, since it departs from what records 0042, 0060, and 0062 say about a restore.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The command is gone | `T ./cmd/dubplate-server -run '^TestRosterFileKey_Superseded$'` | `--- PASS` with `restore` listed | `--- PASS` without it, and `TestNewRootCmd_RegistersRestore` deleted with the command |
| 2 | A leftover intent is refused by name | `T ./internal/store -run '^TestLeftoverIntentIsRefused$'` | none | `--- PASS`: serve, write, and inspect opens each answer `StateRestoreInProgress`, the message naming `restore-intent` and the runbook |
| 3 | The command-level refusals hold | `T ./cmd/dubplate-server -run '^(TestSettingsResetCmd_StoreStates\|TestPrepareServe_RefusalReleasesTheStore)$'` | `ok` | `ok`, the first's `restore-intent` row unchanged, and `member_test.go`, `settings_test.go`, and `doctor_test.go` not in the diff |
| 4 | A lost database names the runbook | `T ./internal/store -run '^TestLostDatabaseNamesTheRunbook$'` | none | `--- PASS`: no database beside `snapshots/pre-migrate-v1.db` is refused, the message naming the copy and the runbook and no `restore` command; an empty `snapshots/` is a new store |
| 5 | Nothing names the deleted code | `git grep -c 'RestoreSession\|OpenRestore' -- '*.go'` | 12 files | nothing |
| 6 | No dead code | `go tool deadcode ./...` | not run | no output |
| 7 | The record is in | `bash scripts/check-records.sh docs/decisions` | `101 records checked` after task 3 | `102 records checked, 0 problems` |
| 8 | The tests can fail | `## Proofs` | no pull request | `intent-ignored` (the existence check removed; claim 2), `inspect-only` (the check left out of the write open; claim 2), `copy-ignored` (`besideCopy` returns a new store beside a copy; claim 4) |

### Task 6: `doctor-rows-out`

Name: doctor-rows-out
Files: `cmd/dubplate-server/doctor.go`, `cmd/dubplate-server/doctor*_test.go`, `cmd/dubplate-server/rownames_test.go`, `internal/backup/doctor.go`, `internal/backup/doctor_test.go`, `internal/ops/jobs/**`, `internal/ops/*.go`, `internal/store/inspect.go`, `internal/store/*_test.go`
Parent: restore-out

Doctor's five backup rows leave: `backup last success`, `backup wal size`, `backup free space`,
`backup local copies`, and `backup remote`. With them go `backup.DoctorRows` (`cmd/dubplate-server/doctor.go:71`),
`jobs.Facts` and `LastSuccess`, `ops.JobSuccess`, and the `store.Facts` fields only those rows read (`WALSize`,
`FreeBytes`, `FreeKnown`, `Copies`, `CopiesSize`). Other doctors read whether `Facts` is nil, and that stays.

This cut comes before the command because the remote row is rclone's other caller. Until `backup-out` merges,
`backup` runs and doctor says nothing about it.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Doctor prints no backup row | `T ./cmd/dubplate-server -run '^TestDoctor'` | `ok`, no `TestDoctorPrintsNoBackupRow` | `ok`: the new `TestDoctorPrintsNoBackupRow` reads doctor's output over a current store and finds no line that starts `backup`; the five constants leave `rownames_test.go`; every other row's assertion is unchanged |
| 2 | The row names are gone from the code | `git grep -c 'backup last success\|backup remote' -- '*.go'` | 9 files; fewer after task 5 | nothing |
| 3 | Doctor no longer imports the package | `grep -c 'internal/backup' cmd/dubplate-server/doctor.go` | `1` | `0` |
| 4 | No dead code | `go tool deadcode ./...` | not run | no output |
| 5 | The tests can fail | `## Proofs` | no pull request | `row-kept` (one backup row left in; claim 1) |

### Task 7: `backup-out`

Name: backup-out
Files: `cmd/dubplate-server/backup.go`, `cmd/dubplate-server/backup_test.go`, `cmd/dubplate-server/testmain_test.go`, `cmd/dubplate-server/main.go`, `cmd/dubplate-server/main_test.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/servewire_test.go`, `cmd/dubplate-server/auth_test.go`, `cmd/dubplate-server/intake_test.go`, `cmd/dubplate-server/doctor_test.go`, `cmd/dubplate-server/marks_test.go`, `cmd/dubplate-server/apimount_test.go`, `cmd/dubplate-server/templatekeys_test.go`, `cmd/dubplate-server/placedarchive_test.go`, `cmd/dubplate-server/serve_seed_test.go`, `cmd/dubplate-server/serve_store_test.go`, `internal/backup/**`, `internal/ops/**`, `internal/store/**`, `internal/config/**`, `internal/settings/**`, `internal/catalog/**`, `internal/pictures/count.go`, `internal/pictures/*_test.go`, `internal/archtest/exec_test.go`, `internal/archtest/layering_test.go`, `.github/workflows/check.yml`
Parent: doctor-rows-out

The `backup` command leaves, with `internal/backup`, rclone, and the settings. `research`, "The cuts", lists each
file. In short: `cmd/dubplate-server/backup.go` and `backup_test.go`; the whole `internal/backup` folder; in
`internal/ops`, `KindBackup`, `StartBackup`, `BackupConfig`, and `internal/ops/jobs/backup_test.go`; in
`internal/store`, `BackupCopy`, the backup references, `PrunePreMigrateCopies`, `stamp.go`, `ServeOptions.Backup`,
and `besideCopy`'s `.ref` branch. `main.go` drops `backup.Register`, and `servewire.go` its two options.

`besideCopy` keeps the branch that tells a lost database from one never made, and its message names the runbook.
`TestMain` keeps `guardNetwork` and nothing else. A comment that names a backup in a file this task edits is
reworded here, `exitTempFail`'s in `main.go` and `layering_test.go:46` among them. The copy before a migration,
`takeSnapshot`, and `DUBPLATE_STORE_LOCAL_SNAPSHOT_KEEP` stay, and the store now always prunes to that count.

Each removed key gets a retired row in `supersededKeys` (`internal/config/builtin.go:78`), saying dubplate no
longer makes backups and naming the runbook: `DUBPLATE_BACKUP_ENABLED`, `_REMOTE`, `_GUARD_FRACTION`,
`_SNAPSHOT_KEEP`, `_ARCHIVE_RETENTION`, and `DUBPLATE_PING_BACKUP_URL`. The five `DUBPLATE_R2_*` rows and
`DUBPLATE_BACKUP_STAGING` get the same message.

No migration drops `jobs`. A past `backup` row stays, reads by id with kind `backup`, and is pruned by
`DUBPLATE_JOB_RETENTION`, except the newest that succeeded, which the per-kind rule keeps. Nothing reads it.

`check.yml` and the two archtest files change only as "Checks this spec edits" says.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The package is gone | `git ls-files internal/backup \| wc -l` | `32` | `0` |
| 2 | Nothing names it | `git grep -lE 'internal/backup\|StartBackup\|KindBackup\|BackupCopy' -- '*.go'` | 35 files | nothing |
| 3 | Leftover keys are refused by name | `T ./internal/config -run '^TestLoad_ContractTable$'` | `--- PASS` | `--- PASS`, with a row for each of the twelve keys whose expected message is a literal |
| 4 | The command list is right | `T ./cmd/dubplate-server -run '^TestRosterFileKey_Superseded$'` | `--- PASS` | `--- PASS`: `check`, `doctor`, `folder-admit`, the four `member` commands, `serve`, `settings reset`, `snapshot`, `unidecode install`, `version` |
| 5 | A lost database is still told apart | `T ./internal/store -run '^(TestLostDatabaseNamesTheRunbook\|TestMigrate_Snapshot\|TestMigrate_Retention\|TestTakeSnapshot_VerifyRefuses\|TestSnapshotTo)'` | `ok` after task 5 | `ok`, with no assertion changed |
| 6 | CI fetches no rclone | `grep -ci rclone .github/workflows/check.yml` | `6` | `0`, and `git diff --stat "$B" -- .github` shows deletions only |
| 7 | The exec list shrank | `T ./internal/archtest -run '^(TestOutsideProgramsStayInTheirPackages\|TestLayering\|TestLayerCheckFiresOnItsOwnListing)$'` | three `--- PASS` | three `--- PASS`, `execPackages` holding only `internal/copies` |
| 8 | The jobs runner still works | `T ./internal/ops/jobs` | `ok`, 36 passes | `ok`, every test not in `backup_test.go` passing |
| 9 | No dead code | `go tool deadcode ./...` | not run | no output |
| 10 | The tests can fail | `## Proofs` | no pull request | `key-accepted` (one retired row removed; claim 3), `ref-branch` (the copy branch deleted in place of the `.ref` branch; claim 5) |

### Task 8: `backup-docs`

Name: backup-docs
Files: `docs/server-runbook.md`, `README.md`, `internal/apppass/key.go`, `internal/auth/config.go`, `internal/copies/path.go`, `internal/intake/config.go`, `internal/pictures/artists.go`, `internal/tokens/tokens.go`, `internal/settings/accessor_test.go`, `internal/settings/helpers_test.go`, `cmd/dubplate-server/folderadmit.go`
Parent: backup-out

The runbook's "## Backup" (line 832) becomes the operator's section. It loads `writing-voice` and `vps-conventions`.

| Part | What it says |
| --- | --- |
| The bar for 0.8 | dubplate makes no backup. The operator copies the snapshot and the music off the box, and tries one restore before launch |
| What a snapshot holds | The database and the pictures. Not the music, the lossy copies, the transliteration table, the source tokens, or `auth` |
| Taking one | `sudo -u music dubplate-server snapshot --to DIR`, its exit codes, what to do when it names a damaged or missing picture, and `sha256sum` against a picture's name |
| Restoring | Stop the server. Move `store/db/` aside whole and make it again empty, so no `-wal` or `-shm` meets the new file. Copy `dubplate.db` in and the pictures back. Set the owner to the service's user, folders 0700, files 0600, since serve refuses anything else. Replace both sign-in secrets and leave the previous ones empty. Start the server. Run again every member removal, demotion, and settings reset made since the snapshot |
| A new box | The held point's effects, as fact |
| "After a restore" (line 976) | Kept and reworded for any backup the host makes |

The rollback section (line 365), the doctor rows (380 to 493), and the rollback copies (1232) lose what was removed.
"Keep the sign-in link out of the access log" (line 766) is corrected for #341, #349, and #503: the token rides the
fragment (record 0082), which no server sees.

In the nine Go files only comments change: the lines `research`, "Comments", lists. `README.md:5` loses rclone.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The runbook names no removed thing | `grep -ciE 'rclone\|DUBPLATE_BACKUP\|dubplate-server (backup\|restore)' docs/server-runbook.md` | `36` | `0` |
| 2 | It gives the snapshot and the restore | `grep -c 'snapshot --to' docs/server-runbook.md`; `grep -cE 'DUBPLATE_(MAGIC_LINK\|SESSION)_SECRET' docs/server-runbook.md` | `0`; `1` | `1` or more; `2` or more, the restore steps naming both secrets and both `_PREVIOUS` names |
| 3 | The sign-in paragraph is right | `grep -c '?t=' docs/server-runbook.md` | `1` | `0` |
| 4 | The README names no rclone | `grep -ci rclone README.md` | `1` | `0` |
| 5 | Go files change in comments only | `git diff "$B" -- '*.go' \| grep -E '^[+-]' \| grep -vE '^(\+\+\+\|---)' \| grep -vcE '^[+-][[:space:]]*(//.*)?$'` | `0` | `0` |
| 6 | The prose passes | `bash scripts/gate.sh --merge` | not run | `gate exit: 0`, its Vale leg included |
| 7 | The tree names nothing that left | `git grep -liE 'rclone\|DUBPLATE_BACKUP\|dubplate-server (backup\|restore)' -- . ':!docs' ':!BACKLOG*.md' ':!IDEAS.md' ':!.claude'` | 51 files | only the two archives in `cmd/dubplate-server/testdata/`, files in `internal/config/`, `internal/store/migrations/0007_snake_case.sql`, `internal/store/respell_test.go`, `internal/store/testdata/fixtures/0004_settings.sql`, and test data in `cmd/dubplate-server/placedarchive_test.go` and `internal/ops/jobs/runner_test.go` (added 2027-01-01, Geoff: "merge and continue") |

### Task 9: `sign-out-record`

Name: sign-out-record
Files: `internal/auth/*.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/servewire_test.go`, `web/scripts/rendered/run.ts`, `docs/server-runbook.md`, `docs/decisions/0103-*.md`
Parent: none
Hold: backup-docs

#444. Sign-out only clears the browser's cookie (`internal/auth/handlers.go`, `signOut`). A request answered after it
can set a refreshed cookie, and the member is signed in again. This task changes who a session admits.

| Part | Rule |
| --- | --- |
| What a record names | The session's address and its `AnchoredAt`, which a refresh keeps. One device's session, never the member's others |
| Where it lives | `auth/signout/`, a third folder `auth.Open` makes at 0700. The name is `recordID` over the address and the anchor's Unix second; the content is the expiry |
| Who writes it | `signOut`, after `readForm`. It reads the cookie and verifies it with `authenticateSession` under the current and the previous secret, then writes and syncs the record through `EpochStore` before it answers |
| No cookie, or one that fails | Signs out as today: the cookie is cleared, 200 `signed_out`, no record, and `Epoch` is never touched. `serve_test.go` builds the handlers with a nil `Epoch` |
| The write fails | 500 `failed`, logged at Error, the cookie kept. The header says the sign-out failed and stays |
| Who reads it | `VerifyIdentity` in `internal/auth/verifier.go`, straight after `m.epoch.checkSession` at line 91, so every path is covered. A record means the new error `errSessionSignedOut`, which joins `gateRefusals` (`gate.go:148`) |
| The read fails | Any error but "no such file" refuses the request, as the epoch read does |
| Expiry | `AnchoredAt` plus 17,520 hours. A sweep at start and every `auth.SweepInterval` removes expired records, from a second function beside `sweepNonces` in `servewire.go`, whose signature stays |
| Accepted | A new sign-in by the same member in the same second as the signed-out session's anchor is refused too, as the epoch check already accepts |

`SIGN_OUT_CASES` in `web/scripts/rendered/run.ts` (line 6175) does its real sign-out first, and four rows then reuse
that cookie. The real case moves last, with a comment that says why. Nothing else in `web/` changes. The task loads
`standards:ts-conventions` for it.

The task writes record 0103, which amends record 0054, and adds `auth/signout/` to the runbook's account of the
`auth` folder. The late answer to a first sign-in link stays in #444.

This is the chain's last task. `dubplate-build` has no close checklist, so claim 11 stands in for one.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A signed-out session is refused | `T ./internal/auth -run '^TestSignedOutSessionIsRefused$'` | none | `--- PASS`: after sign-out the same cookie, and a cookie refreshed from it, are refused through `VerifyIdentity`; the refusal is in `gateRefusals` and logs below Error |
| 2 | Other sessions stay | The same test, row `another device` | none | `--- PASS`: the same member's session with another anchor is admitted |
| 3 | A previous-secret cookie signs out | The same test, row `previous secret` | none | `--- PASS` |
| 4 | A failed write says so | `T ./internal/auth -run '^TestSignOutRecords$'`, row `unwritable` | none | `--- PASS`: 500 `failed`, no `Set-Cookie` |
| 5 | An unreadable record refuses | The same test, row `unreadable` | none | `--- PASS` |
| 6 | Records are swept | The same test, row `sweep` | none | `--- PASS`: a record past its expiry is removed, one a second short of it is kept, with literal times |
| 7 | No cookie still signs out | `T ./internal/auth -run '^(TestSignOut_ClearsCookie\|TestSignOut_ReadsNoSetting)$'` | `ok` | `ok`, with no assertion changed and a nil `Epoch` |
| 8 | The rendered rows pass | `bash scripts/gate.sh --merge` | not run | `gate exit: 0`, with all six `header/sign-out/*` rows |
| 9 | One line moved in `web/` | `git diff --numstat "$B" -- web` | nothing | one line, `web/scripts/rendered/run.ts`, each count under 10 |
| 10 | The record is in | `bash scripts/check-records.sh docs/decisions` | `102 records checked` after task 5 | `103 records checked, 0 problems` |
| 11 | The close | `backup-docs`'s claim 7, run again | 51 files | the same list as there |
| 12 | The tests can fail | `## Proofs` | no pull request | `no-check` (the verifier's read removed; claim 1), `address-only` (the record named by address alone; claim 2), `answer-first` (the answer written before the record; claim 4), `fail-open` (a read error admits; claim 5) |

## Launching the chain

The chain runs in its own tab, `operator-backups-chain`, beside `queue-pages-chain`. Start conditions:

1. This spec is approved and on master, and the main checkout is on master, clean, and level with `origin/master`.
2. The newest completed run of each workflow on master is green. One still running from the other chain's merge
   doesn't count.
3. `claude-worktree-busy` on the main checkout names no session but `queue-pages-chain`, this chain's
   own tab, and the tab that approved this spec.
4. The usage reading is under 85 percent.

The last task waits for the other chain, by the run rule "The one shared file". The start line, for a restart:

```text
Start the chain for docs/specs/2026-12-31-operator-backups.md by building-from-specs "Chains": run the launch checks and the usage read, under 85 percent of the weekly usage, then arm `/loop 15m Run one chain tick for docs/specs/2026-12-31-operator-backups.md, by building-from-specs "Chains".`
```

If this tab closes, only this loop ends.
