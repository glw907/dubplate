# Evidence for the music safety spec

This file holds what `docs/specs/2026-12-29-music-safety.md` rests on: the code it was read against, the documentation
it quotes, the searches behind the file list, and what today's tests print. Every line number and output is from
`5a36c16f` (origin/master on 2026-12-29). Line numbers move, so a task searches for the name first.

No bug here has been reproduced. Each is a reading of the code.

## Where the code differs from the design as briefed

The design was settled in conversation, and a reader then checked it against the code. Reading the code again found
these differences, and the spec follows the code.

| Brief | Code | Spec |
| --- | --- | --- |
| With no `new` in a kept repair folder, the operator restores `old` and asks for the repair again | After a cover or release repair, the database already holds the new files' names and hashes. A repeat reads `old` against them and stops: `copyChecked` gives `errSourceChanged`, or a renamed song is missing. `queueCovers` queues nothing, since the cover's hash already matches. Only a move works from `old` | Fetch the album from the backup's `library/` first; `old` is the last resort |
| The refusal in `admit.go` near 1083 leaves an empty artist folder | That refusal (`dropHeld`) runs inside `plan`, before `makeParent` | Nothing to remove there |
| Remove the artist folder after `refuseRepair` | `refuseRepair` holds only the repair and knows no final place | The removal sits in `repair`, after a failed `swap`, and in `undoRepair` |
| The deletion limit counts files because a repair replaces covers | A replaced file doesn't reach rclone's delete count. The runbook says so: "A modified file still archives, since only a removal reaches the delete count." A repair that moves an album removes its cover and extra files from the old place | The limit is the same, for the second reason |
| The sync arguments in `job_test.go` change | `TestBackup_Destinations` plants 2 songs and 2 files, so `--max-delete "2"` stays right | Only a comment changes there; in `TestGuard`, one row changes |
| Nobody has tested the database copy beside an open write | `TestBackupCopy_UncommittedWrite` (`internal/store/snapshot_test.go`, 453) does, and passes | Named under Sources |
| The empty write waits for any repair that has moved files | It waits for `swap` and for `finishRepair`, whose moves run inside a transaction. `undoRepair` moves the album back outside one, before its close commits | "When it goes wrong" states the gap |
| Sync each folder that was created | A process that stops between making a folder and syncing it leaves one that the retry finds already there | Each level is synced on every call |
| The kept upload folder is used through `folder-admit` | `folderToRead` (`cmd/dubplate-server/folderadmit.go`, 195) refuses a folder inside staging | The operator copies it out first |

## Code read

### After a restore (#479)

`cleanRepairs` (`internal/intake/repair_recovery.go`, 68) reads staging's `repair/` folder. For each entry whose
repair is closed by `catalog.RepairClosed`, it calls `in.root.RemoveAll(folder)`. It never looks in the library. Any
other entry is kept, and logged as "intake: kept the folder of a repair that never finished".

The path to a loss is in the backlog item. An older database and library are restored, a repair repeats and is cut
short, and then the newer database is restored. It records the repair as finished, so the folder goes, with the only
copy in it.

In `TestRepairRecovery`, the subtest "the folder of a closed repair" (367) admits a real album and plants folders for
a done and a refused repair. The album's songs are in the library, so the folders still go, and the subtest stays as
it is.

### Folders and power cuts (#488)

`makeParent` (`internal/intake/admit.go`, 1171) is one call, `lib.MkdirAll(path.Dir(b.home()), 0o750)`. `moveDir` and
`syncMoved` (1281 to 1335) sync the rename's two direct parents. A new artist folder's own entry, in the folder above
it, is never synced. A power cut can therefore lose the artist folder and the album inside it, after the database has
committed.

`repair_recovery.go` line 145 makes a folder the same way. `takeBack` in `internal/intake/stopped.go` has the removal
to copy: it checks that the artist's path is a directory, then calls `lib.Remove`, which fails on one that isn't
empty.

### An upload that has ended (#489)

`startup` (`internal/intake/startup.go`) runs in this order today: `reconcile`, `clean`, `cleanBuilds`, `finishOpen`,
`removeTorn`, `receiveComplete`, `queue`. `reconcile` never reads `admission_moves`, so it can expire an upload whose
album already reached the library. `finish` (`admit.go`, 197) then gets `errWrongState` from `replan`, logs that the
submission is no longer accepted, and calls `discard`. The album's files stay in the library with no row. No test pins
that path.

`submission_files` holds `built_path`, `built_hash`, and `built_size` (migration `0012_catalog.sql`, 124 to 129). No
row records the cover, and `checkFiles` hands an unrecorded `cover.jpg` back to its caller to judge.

### What sweeps staging

| Sweep | Folder |
| --- | --- |
| `clean`, `internal/intake/cleanup.go` 75 and 128 | `submissions/`, `tus/` |
| `cleanBuilds`, `cleanup.go` 99 | `admit/`, except a build that an open entry names |
| `cleanRepairs`, `repair_recovery.go` 68 | `repair/` |

Every `ReadDir` and `WalkDir` in `internal/intake` was read. None lists the top of staging. The walk in `folder.go` is
over the admin's own folder.

### Folder names (#491, #354)

`PlaceAlbum` (`internal/catalog/layout.go`) asks `albums` whether another album holds the name in that collection. If
one does, it returns the name with the first 8 hex digits of the album's id, unchecked. `PlaceTracks` returns
`Tracks/` and 8 hex digits, or all 32 when those are taken, unchecked. Neither reads `album_repairs`.
`NumberedName(stem, ext, n)` gives `stem (2)` and cuts it to 255 bytes. `findRepair` in `repairs.go` already joins the
collection as `coalesce(r.to_collection_id, a.collection_id)`. Only an open repair has a `final_dir`.

### The backup (#480)

`internal/backup/backup.go` runs in this order: `guardLibrary`, `guardPictures`, the library sync, the pictures sync,
`RemoveBackupStages`, `BackupCopy`, the snapshot's upload, the backup's reference, the prune. `guard` returns the
track count as `--max-delete`, or 0 with no tracks.

`BackupCopy` refuses a stage that already exists, so a repeat calls `RemoveBackupStages` first. `store.FormatStamp` is
UTC to the microsecond. The tests use a fixed clock, so a repeat's stamp is forced later than the last one. The only
opener that reads a database file without writing is private: `openInspectConn` (`internal/store/conn.go`, 132), with
`mode=ro` and `_query_only=1`. `store.Update` needs a deadline on its context and ends a long wait with
`ErrWriteBusy`.

Why the comparison is enough, case by case:

| When the repair moves files | What the run sees |
| --- | --- |
| Before the ids are read, committed before | The sync reads the new files, and the rows match them |
| During the sync, committed before the copy | The ids differ, and the run repeats |
| During the sync, not yet committed when it ends | The empty write waits, then the ids differ |
| After the empty write, committed before the copy | The ids differ, and the run repeats |
| After the empty write, not committed at the copy | The remote and the rows both hold the album as it was |

### Moved songs (#490)

`Encoder.sweepTracks` (`internal/copies/sweep.go`, 136) takes a list of keys and paths that `readTracks` read once at
the start. A song that moves during the sweep fails its encode at the old path and is marked failed, in memory and on
disk. Tests call `sweepTracks` on an encoder with no store handle: `encode_test.go` 241, and `space_test.go` 120, 139,
183, 199, 211, 214, and 259. The fresh read therefore needs a field like `readSpace`.
`TestSweepPassesOverAFailedTrack` names `/music/a.flac` and `/music/b.flac`, which don't exist, and expects each to be
marked after one sweep.

### Corrected releases (#492)

`fillArtists` (`internal/pictures/artists.go`, 33) passes over each upload that has any row in `artist_carriers`. The
walk runs every 5 seconds (`fillInterval` in `fill.go`). In `internal/intake/accepted_artists.go`, an upload has a
corrected release when its last finished release repair holds a `release_candidate`. `ops.go` line 192 lists an
upload's artists through `artist_carriers`, so a dropped carrier leaves the list while its photo row stays. An
unlisted artist's row is unique on `(submission_id, name)` and has one carrier, so a photo passes to another upload
only for an artist with a MusicBrainz id.

`AcceptedSubmissions` has other callers, in `internal/pictures/ops.go` and four test files, so its signature stays.

## Documentation quoted

- SQLite, <https://www.sqlite.org/lang_vacuum.html>: "The VACUUM INTO command is transactional in the sense that the
  generated output database is a consistent snapshot of the original database." Also: "if the VACUUM INTO command is
  interrupted by an unplanned shutdown or power loss, then the generated output database might be incomplete and
  corrupt."
- SQLite, <https://www.sqlite.org/lang_transaction.html>: "IMMEDIATE causes the database connection to start a new
  write immediately, without waiting for a write statement. The BEGIN IMMEDIATE might fail with SQLITE_BUSY if another
  write transaction is already active on another database connection."
- fsync(2), <https://man7.org/linux/man-pages/man2/fsync.2.html>: "Calling fsync() does not necessarily ensure that
  the entry in the directory containing the file has also reached disk. For that an explicit fsync() on a file
  descriptor for the directory is also needed."
- `go doc os.Root.MkdirAll`: "creates a new directory in the root, along with any necessary parents."
- `go doc os.Root.Remove`: "removes the named file or (empty) directory in the root."
- rclone, <https://rclone.org/docs/>: "--max-delete int This tells rclone not to delete more than N files. If that
  limit is exceeded then a fatal error will be generated and rclone will stop the operation in progress." The
  runbook's step 2 adds that from v1.74.3 "a move into `--backup-dir` counts against `--max-delete` as a delete".

## Searches behind the file list

Run with `grep -rnE` over `internal` and `cmd`, in Go files that aren't tests. A count includes the definition and any
comment.

| Search | Hits | Use |
| --- | --- | --- |
| `cleanRepairs\(` | 2 | One caller, the repair pass |
| `RepairClosed\(` | 2 | One caller, `cleanRepairs` |
| `makeParent\(` | 5 | Four callers: `admit.go` two, `repair.go` one, `repair_recovery.go` one |
| `lib\.MkdirAll\(` | 2 | `makeParent`, and `repair_recovery.go` 145 |
| `moveDir\(` | 8 | Its parents' syncs stay |
| `finishOpen\(` | 3 | `startup` and the admission pass |
| `in\.discard\(` | 3 | Two in `finish`; only the ended upload's changes |
| `PlaceAlbum\(` | 3 | Two callers; the signature stays |
| `PlaceTracks\(` | 2 | One caller; the signature stays |
| `guardLibrary\(` | 2 | One caller, the run |
| `BackupCopy\(` | 2 | One caller, the run |
| `sweepTracks\(` | 2 | One caller, and the tests above |
| `fillArtists\(` | 2 | One caller, the walk |
| `AcceptedSubmissions\(` | 3 | Two callers in `internal/pictures` |

A script compared each task's `Files:` line with those of the queue pages spec's 13 tasks, globs included, and found
no path in common. Within this spec, the shared paths are:

| Tasks | Shared | Kept apart by |
| --- | --- | --- |
| `repair-leftovers`, `folder-sync` | `repair_recovery.go` and its test | `Parent:` |
| `folder-sync`, `ended-upload` | `admit.go`, `admit_recovery_test.go` | `Parent:` |
| `repair-leftovers`, `backup-recheck`, `ended-upload` | `docs/server-runbook.md` | `Hold:` |

New queries go in new files, or in `layout.go`, so that no two tasks edit `internal/catalog/repairs.go`.

## Today's outputs

Each ran on 2026-12-29 with `GOFLAGS=-count=1` and the `-run` names the spec gives.

| Package | Tests | Output |
| --- | --- | --- |
| `internal/intake` | `TestRepairRecovery`, `TestAdmissionInterrupted`, `TestAdmissionRecoveryChecksTheBuild`, `TestStartupExpiresWhatARestoreLeftWithoutBytes`, `TestStartupCleansUpAndReceives`, `TestDropStoppedRecovery`, `TestRepairWaitsItsTurn`, `TestRepairKeepsMemberState` | `ok`, 4.4 s |
| `internal/catalog` | `TestLayout`, `TestPlaceTracks`, `TestPlaceAlbumPassesOverTracks`, `TestNumberedName` | `ok`, 0.1 s |
| `internal/backup` | `TestGuard`, `TestPrune_ArchiveRetentionReader`, `TestBackup_Destinations`, `TestBackup_TransferFailures` | `ok`, 0.7 s |
| `internal/copies` | `TestSweepPassesOverAFailedTrack`, `TestEncodeFails`, `TestReadTracks` | `ok`, 0.1 s |
| `internal/pictures` | `TestFirstCarrierIsRecorded`, `TestFillHoldsTheRoundOnAFailedWrite`, `TestFolderAdmitRowsCarryNoMember` | `ok`, 0.2 s |
| `internal/store` | `TestTablesAreWrittenOnlyByTheirOwner`, `TestBackupCopy_UncommittedWrite` | `ok`, 0.2 s |
| `internal/archtest` | `TestLayering` | `ok`, 0.3 s |
| The six packages the new tests go in | Every new test the spec names | `ok … [no tests to run]` |

| Command | Output |
| --- | --- |
| `grep -rn 'lib\.MkdirAll(' internal/intake --include='*.go'` | 2 lines: `admit.go:1173`, `repair_recovery.go:145` |
| `grep -c 'repair/<id>/new' docs/server-runbook.md` | `0` |
| `grep -c 'kept/<submission id>' docs/server-runbook.md` | `0` |
| `check-backlog --due` | `BACKLOG.md:1426: #221 carries no date` |

The backlog was read with eight done items and #498 already archived in an uncommitted edit.

Not run: the gate, any package's whole suite, and the race suite, because other sessions' gates were using the
machine.

## Minutes

Planned and actual minutes of like tasks, from each pull request's `task-score`:

| Task | Planned | Actual |
| --- | --- | --- |
| An album is rebuilt in place when its kept cover changes, #187 | 85 | 57 |
| An admin can retry or drop an album that stops admission, #201 | 80 | 48 |
| An admin can move an album between the Library and Unlisted music, #202 | 85 | 201 |
| An admin can give an album in the library another release, #206 | 85 | 74 |
| An admin can find any album and write its note, #181 | 80 | 87 |

Over 30 days the median is 85 planned and 85 actual, and the 90th percentile is 150 actual. Local gates take 28.5
minutes a task, and the wait on CI 67.2.

## Spend

The usage was read once, before the queue pages chain started: 33 percent of the week for all models and 10 percent of
Fable. A reader estimated 9 to 18 points for eight tasks like these. That is an estimate, not a measurement.

## The denials log

`~/.local/state/claude-denials.jsonl` holds 63 refusals since 2026-11-29, of which 13 are in dubplate: 6 "Undermining
Oversight", 4 "Classifier unavailable", and 3 "Destructive or Unwanted Actions". Two bear on this work, both from
2026-12-12: a `sed -i` mutation chained with `go test` in `internal/pictures`, and a `gh pr merge` in a chained
command.

## Two chains in one session

Read in `building-from-specs`, `references/chains.md` and `references/launching.md`:

- A tick reads only the spec its `/loop` line names, so two loops don't mix their tasks.
- At the end, a tick cancels "the loop through `CronDelete`". With two loops, that must name the right job.
- The launch script refuses a launch when four task sessions already run. The next tick tries again, and the refusal
  alone doesn't stop a loop from being armed.
- The check of the default branch reads the newest runs. A merge by the other chain can leave one still running.
- The closeout skips its STATUS steps when `claude-worktree-busy` names another session in the main checkout. Here
  both chains are the same session, so neither closeout is skipped.
- `claude-show-merge` sends a task back when the default branch changed one of its files. The two chains share none.
