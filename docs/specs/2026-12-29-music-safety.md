# Spec: keeping people's music safe

Initiative: dubplate-server
Status: done 2026-12-30, approved. Geoff approved it on 2026-12-29 by answering "approved" to "Do you approve this spec, so that I can
mark it approved and push it to dubplate's master with the updated status page?"
Merge rule: deviation

## Intent

Eight known bugs can lose an album, strand its files, or leave its copies or pictures wrong. Geoff, on 2026-12-29:
"I'd like to run dubplate work in paralell with the queue-pages-chain if possible." Then: "The server fixes seem like
the logical choice." From three scopes he answered "1": "Fixes that protect people's music, about six tasks". He was
then shown these six fixes, and said: "You can write the spec."

1. **After a restore.** Before cleanup deletes the old copy a finished repair left behind, it checks that the album is
   in the library. If it isn't, the copy stays and the log names it. The runbook says how to put it back.
2. **A power cut or restart during an add.** New artist folders are saved to disk properly. At startup, the server
   finishes a half-done add before it expires uploads with missing files. If that upload has already ended, its files
   move out of the library to a kept folder, and aren't deleted. A refused add leaves no empty artist folder.
3. **An unfinished repair.** Its folder counts as taken, so a new upload of the same album goes in under a slightly
   different name. Songs uploaded separately get the same check.
4. **A backup during a repair.** The backup notices that a repair finished partway through, and syncs the library
   again before it saves the database. After three tries it fails and says why. The limit on deletions also counts all
   files.
5. **A moved song.** The server looks up the song's place again just before it makes the smaller copy. A move no
   longer marks the song as failed.
6. **A corrected release.** The new artists get photos, and the old ones drop off that upload's picture list. No photo
   is deleted.

The second fix takes two tasks, so there are seven. The evidence is in `docs/research/2026-12-29-music-safety.md`
(`research`), read at master `5a36c16f`. Where it and this text differ, this text wins.

Non-goals: any screen; limits on music apps; telling a member that a kept folder exists; emptying kept folders; the
restore command; any deploy.

The work fails, even green, if any path deletes the only copy of an album, a backup reports success with a finished
repair half in it, or a repair that is stuck stops every backup.

Must-nevers: no task edits `BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md`, `.claude/**`, `docs/research/**`, a shipped
migration, or `corpus/cases/**`; no task edits a file the queue pages chain owns, or adds a field to `Intake` or its
`Config`; no gated test calls a live service; no session touches orpheus.

## Approaches

1. The pick: fix each bug where it happens, with a check before each step that deletes, moves, or records.
2. The plainest: fix only #479 and #489, which can lose or strand music today, and write the rest in the runbook.
   Declined, since the other bugs would stay (McKinley, <https://mcfunley.com/choose-boring-technology>, asks what the
   plain choice fails at).
3. For backups, pause repairs until the backup ends. Declined because a long backup would hold them up.
4. Two wider scopes, of about ten and fourteen tasks. Geoff passed over both.

## When it goes wrong

A check that can't read the library keeps the files, logs the reason, and tries again on the next pass. The server
never deletes a kept folder. Staging isn't backed up, so the runbook calls it the only copy.

A backup repeats only for a repair that finished or was refused while it ran. A stuck repair never causes a repeat, or
it would fail every backup. An album added during a backup doesn't either: its rows arrive a run ahead of its files,
as they do today, and the next backup sends the files. Otherwise a long folder import would fail every backup.

One gap stays. When a failed repair is putting an album back at the moment the database is copied, that backup's
library lacks the album. The files sit in staging and in the backup's archive, and the next backup after the repair
settles carries them.

| Limit | Value |
| --- | --- |
| Library syncs in one backup | 3, then the run fails as `library_changing`, before any snapshot is sent |
| Files a backup may remove from the remote library | The larger of the track count and the library's file count; 0 with no tracks |
| A one-album library whose repair removes more files than it then holds | Still stops with exit 7; the runbook's Backup step 4 clears it |
| A song missing at the same place | Marked failed at the second sweep in a row; sweeps run every 5 minutes |
| Reads of corrected releases | Every 5 seconds, only uploads with a finished release change; a write only on a difference |

Spend: 9 to 18 points of the week's all-model limit, and none of Fable's. That is a reader's estimate for eight tasks
like these. Before the queue pages chain started, the reading was 33 and 10 percent. That chain's budget is 15 to 30.

## Run rules

| Cause | Rule |
| --- | --- |
| No bug here has been reproduced | A task's first step is a test that fails for its bug at the start commit, quoted in `## Proofs`. A task that can't make one fail says what it tried, builds nothing for that bug, and lists the item unmet |
| A done item no task can meet | Every claim is a literal here or in `research`, or a command run on `5a36c16f` |
| A product call with no precedent | Take the option cheapest to undo and go on, naming the one passed over in `## Calls to check` |
| An existing test fails | Fix the code. Only the two test changes named under `backup-recheck` and `moved-song` are allowed |
| A clause expires with CI pending | A goal's time clause is twice the task's minutes; no task plans over 90 |
| Tasks that share a file | `Parent:` and `Hold:` keep them apart, tests and the runbook included |
| Two chains in one tab | Each tick reads only its own spec. Each loop's `CronDelete` names its own job, noted when the loop is armed |
| Four tasks already running | The launch is refused, and the next tick tries again |
| The other chain merges first | It shares no file with these tasks, so it sends none of them back. A new overlap is settled by a `Hold:` line |
| Two sitting notes at once | Each note and `claude-notify` line opens with its chain's name, and lists only pull requests that name its spec |
| Two closeouts write STATUS | The second pulls first, and changes only its own chain's lines |

## Sources

| Mechanism | Kind | Source |
| --- | --- | --- |
| Saving a new folder's name to disk | Documented | fsync(2): "For that an explicit fsync() on a file descriptor for the directory is also needed." |
| Removing a folder only when empty | Documented, shipped here | `go doc os.Root.Remove`: "removes the named file or (empty) directory in the root"; `takeBack` in `internal/intake/stopped.go` |
| Comparing files with the recorded build | Shipped here | `checkFiles` in `internal/intake/admit.go` |
| Moving a folder between staging and the library | Shipped here | `moveDir`; record 0097 |
| Waiting for a repair with an empty write | Documented | SQLite: `BEGIN IMMEDIATE` "might fail with SQLITE_BUSY if another write transaction is already active"; `internal/store/conn.go` sets `_txlock=immediate` |
| Copying the database | Documented, tested here | SQLite on `VACUUM INTO`: "a consistent snapshot of the original database"; `TestBackupCopy_UncommittedWrite` |
| Reading repairs from the copied file, then syncing again | Assembled from documented pieces | The two rows above; `openInspectConn` in `internal/store/conn.go` |
| The deletion limit | Documented | rclone: "--max-delete int This tells rclone not to delete more than N files." |
| A numbered name | Shipped here | `NumberedName` in `internal/catalog/layout.go` |

## Assumptions

| Assumption | Proof today | Who rests on it |
| --- | --- | --- |
| The least proven: each bug happens as its backlog item says | The code was read; none was reproduced | Every task; its first step proves it |
| A repair moves library files only in its transaction, or in the undo that ends in a refusal | `swap`, `finishRepair`, and `undoRepair` read | `backup-recheck` |
| No sweep walks the top of staging | Every directory walk in `internal/intake` read | `ended-upload`, which adds a test |
| Release changes behave as in PR #206 | Merged 2026-12-29; `album-fix` in the other chain calls it and leaves this code alone | `release-artists` |

## Files

`research`, "Searches behind the file list", gives each search and its count. No path below is in the queue pages
spec's `Files:` lines.

## Commands against the denials log

The last 30 days' refusals include a `sed -i` mutation chained with `go test`, and a `gh pr merge`. A task makes each
mutation with the Edit tool, runs each test as its own call, and never merges.

## Calls Claude made

Only the last rests on Geoff's words.

1. **An uploaded artist photo can drop off a list.** When an admin gives an unlisted album a release, a photo a member
   uploaded for its typed-in artist leaves that upload's picture list. The photo is kept.
2. **Whoever comes next takes over a shared photo.** When the upload that first brought an artist no longer credits
   them, the photo row passes to the earliest upload that still does. That uploader may then change the photo.
3. "In the library" means that every song the database lists is at its place. An empty folder doesn't count.
4. The runbook puts back a repair's new copy when there is one. With only the old copy, the album comes from the
   backup first, since the database already describes the new files and a repair would refuse the old ones.
5. `folder-admit` refuses a folder inside staging, so the runbook has the operator copy a kept folder out first.
6. A taken fallback name gets a number: `Album [1a2b3c4d] (2)`.
7. Every folder from the library's root to the album's parent is saved to disk on each add, not only new ones. After a
   crash, a folder already there may not have been saved.
8. A repeated sync skips the pictures. The next backup sends any new one.
9. The three-sync failure has a new code, `library_changing`.
10. Geoff ordered: "Make no other reader call." So the guide's two reads didn't run.

## Backlog sweep

Run by hand by `standards:backlog-sweep`'s scoped method. A full sweep is due: `check-backlog --due` printed
`BACKLOG.md:1426: #221 carries no date`. Approving this spec approves these verdicts.

| Item | Verdict |
| --- | --- |
| #479 | done with `repair-leftovers` |
| #488 | done with `folder-sync` |
| #489 | done with `ended-upload` |
| #354, #491 | done with `taken-folders` |
| #480 | done with `backup-recheck` |
| #490 | done with `moved-song` |
| #492 | done with `release-artists` |
| #359 | reword its placement to on touch `internal/intake/admit.go`, where the code is. Keep: it syncs folders inside a build, outside the six fixes |
| #361, #367, #371 | keep, on touch: no task changes what they name |
| #211 to #215 | keep, on touch: tidying wider than these fixes |
| #176 | keep, on touch: `backup-recheck` adds tests beside the ones it names |
| #356, #410, #467, #473 | keep: each names a file a task edits, and no task changes what it asks for |
| #198, #206, #341, #349, #469 | keep: other sections of the runbook, or a later milestone |

## Proposed records

None. Record 0095 says two albums that collide get "a suffix from its id", and they still do. The number settles only
a case 0095 is silent on, a later commit undoes it, and no stored format changes. The kept folder and the backup's
repeat follow records 0073 and 0097. If a task finds it needs a record, the next free number is 0101.

## Tasks

| Task | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- |
| `repair-leftovers` | none | | 70 | security | Opus, medium |
| `folder-sync` | `repair-leftovers` | | 80 | security | Opus, medium |
| `backup-recheck` | none | `repair-leftovers` | 90 | security | Opus, medium |
| `ended-upload` | `folder-sync` | `backup-recheck` | 90 | security | Opus, medium |
| `taken-folders` | none | | 60 | security | Opus, medium |
| `moved-song` | none | | 60 | security | Opus, medium |
| `release-artists` | none | | 85 | security | Opus, medium |

The seven tasks plan 535 minutes. The longest path, `repair-leftovers`, `backup-recheck`, `ended-upload`, plans 250.
`research`, "Minutes", has the like tasks. Both holds are for the runbook, which three tasks edit.

`standards:diff-reviewer` reads every task, and security is `standards:web-auth-security-reviewer`. Every task touches
an `auth-data` path, loads `go-conventions`, and writes its tests first.

Outside input is every file name, tag, and release credit from a member, MusicBrainz, or a restore. Nothing trusts it:
a path is opened through `os.Root`, a folder's id is parsed first, and a log line carries a name as a field.

`B` is `$(git merge-base origin/master HEAD)`. `T` stands for `go test -count=1 -v`. "none" under Today means the test
doesn't exist, and the command prints `[no tests to run]`. Each "tests can fail" row names a change and the test it
must fail; `## Proofs` holds both and the `--- FAIL` output.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The full gate passes on the head | `bash scripts/gate.sh --merge` | not run | `gate exit: 0` |
| The bug showed first | `## Proofs` | no pull request | The task's first test, `--- FAIL` at the start commit for the reason the task names |
| The ledgers and the evidence are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude corpus/cases docs/research` | nothing | nothing |
| No migration changes | `git diff --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The dead-code list only shrinks | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| Owners and layers hold | `T ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `T ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |

### Task 1: `repair-leftovers`

Name: repair-leftovers
Files: `internal/intake/repair_recovery.go`, `internal/intake/repair_recovery_test.go`, `internal/catalog/repairs_place.go`, `internal/catalog/repairs_place_test.go`, `docs/server-runbook.md`
Parent: none

#479. `cleanRepairs` deletes a closed repair's folder without a look in the library. Before it deletes one, done or
refused, it reads the album's current collection, `rel_dir`, and song names, by a new query in `repairs_place.go`, and
checks that each song is a regular file there. If one isn't, or the library or database can't be read, it keeps the
folder and logs the folder and the album's place.

The runbook's "After a restore" gains the steps: stop the server; move `repair/<id>/new` to the place the log names
when `new` exists; otherwise copy the album from the backup's `library/`. Use `old` only when the backup lacks the
album. That keeps the music, but its names and tags may differ from the database, and a later repair may refuse it.
Then start the server, which removes the rest of the folder once the album is in place.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A missing album's copy is kept | `T ./internal/intake -run '^TestKeepRepairOfAMissingAlbum$'` | none | `--- PASS`, for done and refused: album folder gone, folder empty, one song gone, and library unreadable each keep the copy byte for byte, and the log names both places |
| 2 | An album that is there lets it go | The same test, row `put back` | none | `--- PASS`: `new` moved to its place, and the next pass removes the folder |
| 3 | Recovery is unchanged | `T ./internal/intake -run '^TestRepairRecovery$'` | `ok` | `ok`, with no assertion changed |
| 4 | The runbook has the steps | `grep -c 'repair/<id>/new' docs/server-runbook.md` | `0` | `1` or more, under "After a restore" |
| 5 | The tests can fail | `## Proofs` | no pull request | `no-look`, `folder-only` (`TestKeepRepairOfAMissingAlbum`) |

### Task 2: `folder-sync`

Name: folder-sync
Files: `internal/intake/admit.go`, `internal/intake/repair.go`, `internal/intake/repair_recovery.go`, `internal/intake/stopped.go`, `internal/intake/admit_recovery_test.go`, `internal/intake/repair_recovery_test.go`, `internal/intake/repair_test.go`
Parent: `repair-leftovers`

#488. `makeParent` makes an artist's folder and never syncs it, and `moveDir` syncs only a rename's two direct
parents. One helper now makes the folders and syncs each directory from the library's root down to the album's parent,
whether or not this call made it. It takes the sync as an argument, so a test can record the calls. `makeParent`'s
four callers and the separate `lib.MkdirAll` in `repair_recovery.go` use it. A failed sync fails the step before
anything moves.

An add or repair that made the artist folder and then moved nothing in removes it, only when empty, by `lib.Remove`,
as `takeBack` does. The places are `admit`'s refusal of an album already held, `abandon`, `repair` after a failed
`swap`, and `undoRepair`. The earlier refusal inside `plan` makes no folder and needs nothing.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Every level is synced, parent first | `T ./internal/intake -run '^TestArtistFolderIsSynced$'` | none | `--- PASS`: a new artist, one already there, and a collection with a folder of its own; a failed sync is returned |
| 2 | One place makes library folders | `grep -rn 'lib\.MkdirAll(' internal/intake --include='*.go'` | 2 lines | 1 line, in the helper, or none |
| 3 | A refusal leaves no empty folder | `T ./internal/intake -run '^TestRefusedAddLeavesNoArtistFolder$'` | none | `--- PASS`: the four places; an artist folder that holds another album stays, with its files |
| 4 | Recovery is unchanged | `T ./internal/intake -run '^(TestAdmissionInterrupted\|TestDropStoppedRecovery\|TestRepairRecovery\|TestRepairWaitsItsTurn)$'` | `ok` | `ok`, with no assertion changed |
| 5 | The tests can fail | `## Proofs` | no pull request | `direct-parent-only` (`TestArtistFolderIsSynced`), `no-remove` (`TestRefusedAddLeavesNoArtistFolder`) |

### Task 3: `backup-recheck`

Name: backup-recheck
Files: `internal/backup/backup.go`, `internal/backup/guard.go`, `internal/backup/failure.go`, `internal/backup/guard_test.go`, `internal/backup/job_test.go`, `internal/backup/recheck_test.go`, `internal/catalog/repairs_closed.go`, `internal/catalog/repairs_closed_test.go`, `internal/store/snapshot.go`, `internal/store/snapshot_test.go`, `docs/server-runbook.md`
Parent: none
Hold: `repair-leftovers`

#480. The run copies the library before the database, so a repair between the two leaves a mismatched pair. The new
order:

1. Read the ids of closed repairs, done and refused, then sync the library. Refused ones count because an undo moves
   files too. Sync the pictures, once a run.
2. Make an empty write transaction, which waits for a repair that has moved files and not committed. If the wait runs
   out, the run fails as `snapshot_failed`.
3. Copy the database, and read the same ids from the copied file. `internal/store` gains one small exported function
   that opens that file read-only, since its own opener is private.
4. If the two sets differ, remove the copy, run the library guard again, and go back to step 1. After three library
   syncs, fail as `library_changing` before any snapshot is sent.

Each repeated sync archives under a new `store.FormatStamp` value, at least a microsecond after the last, so it never
overwrites a file an earlier one archived. The snapshot keeps the run's first stamp.

The deletion limit becomes the larger of the track count and the library's file count, and stays 0 with no tracks. A
repair that moves an album removes its cover and other files from the old place too. In `TestGuard`, the row `above`
(10 files, 4 tracks) changes from 4 to 10, with the comment above the test. The comment in `job_test.go` on
`--max-delete` changes, and no assertion there does. The runbook's Backup steps say all this, the new code included.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A repair midway is caught | `T ./internal/backup -run '^TestBackup_RepairMidway$'` | none | `--- PASS`, for done and refused: closed during the first sync, two library syncs, two archive stamps, one snapshot under the first stamp, and the remote's files match the snapshot's rows |
| 2 | It gives up after three | `T ./internal/backup -run '^TestBackup_RepairEveryTime$'` | none | `--- PASS`: three syncs, code `library_changing`, no snapshot sent, no staged copy left; the next run succeeds |
| 3 | Nothing else repeats | `T ./internal/backup -run '^TestBackup_OpenRepairAndAddition$'` | none | `--- PASS`: an open repair, and an album added during the sync, each give one sync |
| 4 | It waits for a write | `T ./internal/backup -run '^TestBackup_WaitsForAWrite$'` | none | `--- PASS`: a repair's transaction open when the sync ends is closed in the copy's rows, and the library syncs again |
| 5 | The limit counts files | `T ./internal/backup -run '^TestGuard$'` | `ok`, with 4 | `ok`, with 10 in `above` and every other row unchanged |
| 6 | The rest is unchanged | `T ./internal/backup -run '^(TestBackup_Destinations\|TestBackup_TransferFailures\|TestPrune_ArchiveRetentionReader)$'` | `ok` | `ok`, with no assertion changed |
| 7 | The copied file is only read | `T ./internal/store -run '^TestReadBackupCopy$'` | none | `--- PASS`: rows are read, a write is refused, and the file's hash is the same after |
| 8 | The tests can fail | `## Proofs` | no pull request | `done-only`, `one-stamp` (`TestBackup_RepairMidway`), `no-limit` (`TestBackup_RepairEveryTime`), `count-open` (`TestBackup_OpenRepairAndAddition`), `no-wait` (`TestBackup_WaitsForAWrite`) |

### Task 4: `ended-upload`

Name: ended-upload
Files: `internal/intake/startup.go`, `internal/intake/admit.go`, `internal/intake/startup_test.go`, `internal/intake/admit_recovery_test.go`, `docs/server-runbook.md`
Parent: `folder-sync`
Hold: `backup-recheck`

#489. `startup` now runs `cleanBuilds` and `finishOpen` before `reconcile`, so an add whose album already reached the
library is finished first. `reconcile` passes over a submission whose journal entry is still open, because `startup`
only logs a `finishOpen` error. `startup`'s comment changes to match.

`finish` closes the entry of an upload that is no longer accepted without a look in the library. With the build still
in staging, nothing moved, and it discards the build as today. Otherwise it compares the entry's library folder with
the upload's `built_path`, `built_hash`, and `built_size` by `checkFiles`. On an exact match, with no album row at
that place by `DirHeld`, it moves the folder to `kept/<submission id>` in staging, closes the entry, and logs both
places. An unrecorded `cover.jpg` travels with it. On any mismatch, or when that kept folder exists, it leaves the
library as it is, closes the entry, and logs why, since the folder may be another album's. A read or disk error leaves
the entry open for the next pass.

The runbook says under "After a restore" that `kept/` is the only copy, that nothing deletes it, and how to use it:
copy the folder to one outside staging, such as `/srv/import`, run `folder-admit` on that, then delete both.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A half-done add finishes before anything expires | `T ./internal/intake -run '^TestStartupFinishesTheMoveBeforeItExpires$'` | none | `--- PASS`: the album in the library, its staged files gone, the entry open; startup admits it. With `finishOpen` failing, the upload stays accepted and its entry open |
| 2 | An ended upload's album is kept | `T ./internal/intake -run '^TestStartupKeepsAnEndedUploadsAlbum$'` | none | `--- PASS`: every file is in `kept/<submission id>` byte for byte, its cover included, the library folder is gone, and the entry is closed |
| 3 | Another album's folder is left alone | `T ./internal/intake -run '^TestStartupLeavesAnotherAlbumsFolder$'` | none | `--- PASS`: a changed file, an extra file, an album row at that place, and a taken kept folder each leave the library untouched and close the entry; a read error leaves it open |
| 4 | Nothing sweeps the kept folder | `T ./internal/intake -run '^TestKeptFolderIsNeverSwept$'` | none | `--- PASS`: files under `kept/` older than every window outlast a startup, a cleanup, and a repair pass |
| 5 | Startup and recovery are unchanged | `T ./internal/intake -run '^(TestStartupExpiresWhatARestoreLeftWithoutBytes\|TestStartupCleansUpAndReceives\|TestAdmissionInterrupted\|TestAdmissionRecoveryChecksTheBuild)$'` | `ok` | `ok`, with no assertion changed |
| 6 | The runbook has the steps | `grep -c 'kept/<submission id>' docs/server-runbook.md` | `0` | `1` or more, under "After a restore" |
| 7 | The tests can fail | `## Proofs` | no pull request | `expire-first` (`TestStartupFinishesTheMoveBeforeItExpires`), `no-compare`, `no-row-check` (`TestStartupLeavesAnotherAlbumsFolder`), `sweep-kept` (`TestKeptFolderIsNeverSwept`) |

### Task 5: `taken-folders`

Name: taken-folders
Files: `internal/catalog/layout.go`, `internal/catalog/layout_test.go`
Parent: none

#491 and #354. `PlaceAlbum` and `PlaceTracks` look only at `albums`, and return their fallback name unchecked. An open
repair's `final_dir` now counts as taken too, in collection `coalesce(r.to_collection_id, a.collection_id)`, except
for the repair's own album. The first choice and the fallback both get the check. When the fallback is taken, a number
follows it, from 2 up, by `NumberedName`, until a name is free. An open add needs no such check, because adds run one
at a time and repairs wait behind them. The query goes in `layout.go`, which no other task edits.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | An open repair's folder is taken | `T ./internal/catalog -run '^TestPlaceBesideAnOpenRepair$'` | none | `--- PASS`: albums and separate songs; a repair moving to another collection counts there and not in its old one; the repair's own album still gets the name; waiting, building, done, and refused repairs take nothing |
| 2 | A taken fallback is numbered | `T ./internal/catalog -run '^TestPlaceNumbersATakenFallback$'` | none | `--- PASS`: the literals `Album [1a2b3c4d] (2)` and `(3)`, and the 32-digit form for separate songs; a 255-byte name stays within 255 bytes |
| 3 | Other names are unchanged | `T ./internal/catalog -run '^(TestLayout\|TestPlaceTracks\|TestPlaceAlbumPassesOverTracks\|TestNumberedName)$'` | `ok` | `ok`, with no assertion changed |
| 4 | The tests can fail | `## Proofs` | no pull request | `old-collection`, `own-album` (`TestPlaceBesideAnOpenRepair`), `first-choice-only` (`TestPlaceNumbersATakenFallback`) |

### Task 6: `moved-song`

Name: moved-song
Files: `internal/copies/sweep.go`, `internal/copies/sweep_test.go`, `internal/copies/encode_test.go`, `internal/copies/space_test.go`
Parent: none

#490. A sweep reads every song's path once and may encode for hours. It now reads a song's path again just before its
encode, through a field on `Encoder` beside `readSpace`, since the tests build an encoder with no store. A song the
library no longer lists is passed over.

A repair renames files before it commits, so that read can still be stale. When an encode fails, the sweep reads the
path once more. If the path changed or the file is missing, it sets neither `failed` nor the marker on disk, and the
next sweep tries again. A song missing at the same path in two sweeps in a row is marked failed as today, so the
doctor row still counts one that is truly gone. A restart forgets the first miss.

`TestSweepPassesOverAFailedTrack` names files that don't exist. Its setup now makes them, and its assertions stay.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A move isn't a failure | `T ./internal/copies -run '^TestSweepFollowsAMovedTrack$'` | none | `--- PASS`: moved before the encode, it is encoded from the new path; moved during it, it is unmarked, and the next sweep copies it |
| 2 | A song that is gone is still counted | `T ./internal/copies -run '^TestSweepMarksAMissingTrackAtTheSecond$'` | none | `--- PASS`: unmarked after one sweep, marked after two; one that came back between is copied; one missing at two different paths is unmarked |
| 3 | A bad file still fails at once | `T ./internal/copies -run '^(TestSweepPassesOverAFailedTrack\|TestEncodeFails\|TestReadTracks)$'` | `ok` | `ok`, with only the setup named above changed |
| 4 | The tests can fail | `## Proofs` | no pull request | `stale-path`, `mark-on-move` (`TestSweepFollowsAMovedTrack`), `never-mark` (`TestSweepMarksAMissingTrackAtTheSecond`) |

### Task 7: `release-artists`

Name: release-artists
Files: `internal/pictures/artists.go`, `internal/pictures/artists_test.go`, `internal/intake/accepted_artists.go`, `internal/intake/accepted_artists_test.go`
Parent: none

#492. `fillArtists` passes over every upload that already has artists, so a corrected release changes nothing. A new
function in `accepted_artists.go` gives the uploads with a finished release change and the artists each new release
credits. `AcceptedSubmissions` keeps its signature. For each, `fillArtists` drops what `carry` skips (Various Artists,
an empty id or name), compares the rest with the upload's `artist_carriers` rows, and writes only on a difference.

In one transaction it adds the missing carriers and deletes those the release doesn't credit. An empty credited set
deletes nothing. When a deleted carrier's upload is the one on the photo row and others remain, the row's
`submission_id` and `user_id` move to the earliest accepted one left. They decide who may change the photo and which
cover stands in for it. An upload from `folder-admit` leaves `user_id` null. With no carrier left, the row and photo
stay.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The artists follow the release | `T ./internal/pictures -run '^TestChangedReleaseMovesCarriers$'` | none | `--- PASS`: one artist added, one kept, one dropped; an unlisted album given a release; Various Artists only, and an empty set, delete nothing; every photo row and file stays |
| 2 | A settled upload isn't written | `T ./internal/pictures -run '^TestChangedReleaseWritesOnce$'` | none | `--- PASS`: a second walk changes no row, by `total_changes()` or an equal count |
| 3 | A shared photo passes on | `T ./internal/pictures -run '^TestDroppedFirstCarrierHandsOn$'` | none | `--- PASS`: the earliest accepted upload left takes the row; a folder upload gives a null member; the dropped uploader can no longer change the photo |
| 4 | Only finished changes are read | `T ./internal/intake -run '^TestChangedReleases$'` | none | `--- PASS`: waiting, open, and refused changes are left out; two finished ones give the later release |
| 5 | The walk is otherwise unchanged | `T ./internal/pictures -run '^(TestFirstCarrierIsRecorded\|TestFillHoldsTheRoundOnAFailedWrite\|TestFolderAdmitRowsCarryNoMember)$'` | `ok` | `ok`, with no assertion changed |
| 6 | The tests can fail | `## Proofs` | no pull request | `empty-deletes`, `no-delete` (`TestChangedReleaseMovesCarriers`), `always-write` (`TestChangedReleaseWritesOnce`), `keep-owner` (`TestDroppedFirstCarrierHandsOn`) |

## Launching the chain

Start conditions, each readable from the queue pages tab:

1. This spec is approved and on master, and the main checkout is on master, clean, and level with `origin/master`.
2. The newest completed run of each workflow on master is green. One still running from the other chain's merge
   doesn't count.
3. `claude-worktree-busy` on the main checkout names no session but the queue pages tab.
4. The usage reading is under 85 percent.

This spec waives glw907/dubplate at launch check 3. Geoff, on 2026-12-29, answered "yes" to "Do you want me to add the
waiver for launch check 3 to the music safety spec, commit it to `master`, and start the chain now?" The check failed
on one cancelled `suite-race` run that reached its 75-minute limit (run 52678417839).

With four tasks already running, the loop is still armed, and each tick launches what fits. Geoff enters this line
there, and it leaves the queue pages loop as it is:

```text
Start the chain for docs/specs/2026-12-29-music-safety.md by building-from-specs "Chains": run the launch checks and the usage read, under 85 percent of the weekly usage, then arm `/loop 15m Run one chain tick for docs/specs/2026-12-29-music-safety.md, by building-from-specs "Chains".`
```

If the tab closes, both loops end. Enter each start line again.
