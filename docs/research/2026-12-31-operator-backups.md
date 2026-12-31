# Research: backups left to the operator, and three fixes

This file backs `docs/specs/2026-12-31-operator-backups.md`. Every reading is of master at `c02804de` ("Record the
screen height waiting-asks changed"), with a clean tree. Nothing under `.claude/worktrees/` was opened. No gate, CI
run, `scripts/check.sh` run, or `go tool deadcode` run was made, because the queue pages chain holds that lane.
household-it was read as files under `~/Projects/household-it`, never over ssh.

## Where the code differs from the design as briefed

| Brief | Code | Spec |
| --- | --- | --- |
| On a new box, existing share links stop working | Record 0093: "A replaced key ends the listing of every share, and each old link serves until it expires." `internal/share/route.go:164` reads no key | The held point says links keep playing until they expire and leave their owner's list |
| One removal task, `backup-out`, after one footing task | Whole-file deletions come to 17,545 lines, with edits in about 25 test files | Three cuts: `restore-out`, `doctor-rows-out`, `backup-out` |
| The removal reaches the commands, `internal/backup`, and the store | It also strands `member.Live`, `catalog.TrackPaths`, `catalog.ClosedRepairs`, `catalog.TrackCount`'s backup caller, `fsys.MountPoint`, `pictures.Stored`, `settings.Accessor.Float`, `settings.FloatReader`, `jobs.Facts`, and `ops.JobSuccess` | "The cuts" below names each, by task |
| The named test files carry the backup keys | So do `check_test.go` (6 hits), `marks_test.go` (5), `apimount_test.go` (3), `main_test.go`, `intake_test.go`, `serve_seed_test.go`, `servewire_test.go`, and `internal/config/{config_test,keys_test}.go` | Each is in a task's `Files:` |
| A comment to fix in `internal/auth/session.go` | The line is `internal/auth/config.go:29` | `backup-docs` names `config.go` |
| A new record supersedes or amends 0060, 0042, 0054 | `scripts/check-records.sh` fails a record that cites one not Accepted, and other records cite all three | The three new records amend. #201's ask, a record that supersedes 0060, can't be met as written |
| Share covers need a separate slot and queue | Neither route can tell a busy error today. `internal/subsonic/art.go` logs every sizing error at Error. Neither `internal/share` nor `internal/subsonic` may import `internal/pictures`, since `TestLayering` follows imports through it to `internal/ops` | Each route names its own sentinel and `playbackwire.go` translates |
| The sign-out change needs no `web/` edit | `SIGN_OUT_CASES` (`web/scripts/rendered/run.ts:6175`) signs out for real first, and four later rows reuse that cookie | One array element moves, in a file the other chain's `report-page` names. `sign-out-record` runs last |
| `serve_test.go` needs no edit if the records hang on `EpochStore` | `HandlersConfig.Epoch` exists already, and `serve_test.go` leaves it nil | Sign-out never touches `Epoch` when the cookie is missing or fails |
| `besideCopy`'s message changes in `backup-out` | Both branches name the `restore` command, which leaves one task earlier | `restore-out` rewords both messages; `backup-out` deletes the `.ref` branch |
| `prunewire.go` might hold backup code | It holds none | It stays, untouched |

## Code read

### The store's copy

`internal/store/snapshot.go` holds `stageCopy` (102), `copyInto` (140), `verifyCopy` (166), `requireFree` (234),
`syncDir` (246), `BackupCopy` and `backupCopy` (406 to 445), and `checkpointNoWait` (451). `backupCopy` checkpoints
without waiting, stages a `VACUUM INTO` copy, verifies it, and renames it. `requireFree` reads the free space of the
folder it is given. `SnapshotTo` is `backupCopy`'s body with the target in DIR. The connection sets
`_synchronous=FULL` (`internal/store/conn.go:145`), so SQLite syncs the copy.

Four tests hold the copy's properties today: `TestBackupCopy_LoopingWriter` (`snapshot_test.go:417`),
`_UncommittedWrite` (454), `_CheckpointDoesNotStallWriters` (500), and `_Refusals` (547). `snapshot-verb` puts the
same four in `TestSnapshotTo` before `backup-out` deletes them.

### What a snapshot leaves out, and why that is safe

| Left out | Where it lives | What a restore does without it |
| --- | --- | --- |
| The music | The library root | The host backs it up apart from the state |
| Lossy copies | Record 0084's cache | Made again on demand |
| The transliteration table | Installed by `unidecode install` | Installed again |
| Source tokens | `internal/tokens/tokens.go` | Fetched again |
| `auth/app-passwords.key` | `internal/apppass/key.go:24` | Serve mints a new key; app passwords are made again; shares leave their owner's list (record 0093) |
| Epochs, nonces, sign-out records | `auth/` | Both sign-in secrets are replaced, so every old session and link is refused anyway |

### The restore the code did, which the runbook now tells

`internal/store/restore.go` (770 lines) and `swap.go` (421) empty `store/db/` before the swap, keep the old leaf
aside, set modes, and write `store/restore-intent` (`intent.go`, 248 lines) so a half-done restore is refused.
`internal/backup/restore.go` prints rotation advice for the sign-in secrets. `backup-docs` writes each as a step.
`member_test.go:155-193`, `settings_test.go:298-336`, and `doctor_test.go:930-1008` plant `store/restore-intent` by
hand and expect a refusal that names it. They pass unchanged under the leftover-intent check.

### The jobs package

`cmd/dubplate-server/folderadmit.go` runs on `internal/ops/jobs` (`StartFolderAdmit`, `operations.go:227`), so the
package stays. Its backup surface is `StartBackup` (`operations.go:27`), `backupBinder`, `Config.Backup`,
`BackupConfig` (`runner.go:57`), `bindBackup`, and `BackupConfigFrom` (`config.go:43`). `StartBackup` appears 52 times
in five test files: `jobs_test.go` 18, `runner_test.go` 30, `recovery_test.go` 4, `process_test.go` 3,
`helpers_test.go` 1. The package's tests pass 36 strong today.

### The test footing

`cmd/dubplate-server/backup_test.go` holds `const testBackupBusy` (31), `TestMain` (80), the child branches (89 to
90), `guardNetwork` (104), and `seedBackupStore` (1012). `seedBackupStore` opens with `store.OpenServe` and no backup
setting, so its body moves unchanged. The other chain's files name only two things from the code that leaves:
`testBackupBusy` (`rendered_albums_test.go:98`, `rendered_playlists_test.go:53`, `serve_test.go:631,722,886`) and
`seedBackupStore` (`rendered_test.go:462`, `serve_test.go:667`). Both keep their names. `internal/webapp` names
nothing that leaves.

`requestCancel` sits at `backup.go:169` and is called from `folderadmit.go:410` and `413`.
`TestPrepareServe_RefusalReleasesTheStore` (`serve_seed_test.go:208-231`) takes its exclusive open through
`store.OpenRestore`. `TestMemberAddCmd_LockHeldPastDeadlineRefuses` (`member_test.go:379-392`) takes the same lock
with `syscall.LOCK_EX` on `store/store.lock`, and is the form the first test moves to.

### Typed names

`createNames` (`internal/intake/service.go:99-126`) checks each name against `maxEnteredName = 512`
(`names.go:13`). The path limit is `maxPathBytes = 512 << 10` (`internal/intake/gate/manifest.go:60`, checked at 81).
The arithmetic: 500 files of two 512-byte names plus the album's two are 513,024 bytes, under 524,288. At 2,000 files
the files' names alone are 2,048,000 bytes.

### Cover sizing

`internal/pictures/size.go`: `Sized` calls `acquireSizing` at line 52. `acquireSizing` (104 to 125) takes a place
among `maxSizeWaiters = 64`, then the one `sizeSlot`, waiting up to `sizeWait = 20s`, and answers
`busy("too many covers to size at once; try again")` when the waiters are full. The busy error is
`ops.NewError(ops.CodeUnavailable, reason).WithDetail(ops.DetailBusy)` (`internal/pictures/ops.go:369`).

`internal/share/route.go` takes `Picture func(ctx, hash []byte, side int) ([]byte, error)` (64), answers its rate
limit at 121 to 124, sizes a cover at 345 to 347, and sends every failure to `rt.failed` (519), a 500 with state
`error`. `internal/subsonic/art.go` holds the `Pictures` interface (24 to 34) and calls `Sized` at 90.
`busyPictures` in `art_test.go:322-345` returns a plain `errors.New`. The wiring is
`cmd/dubplate-server/playbackwire.go:67` (`Pictures: pics`) and `:82` (`Picture: pics.Sized`).

### Sign-out

`signOut` is a method on `*endpoints` (`internal/auth/handlers.go:454`), after `readForm` (468).
`authenticateSession(current, previous []byte, value string)` is at `session.go:160`. `AnchoredAt` is set at issue
(`session.go:77`), kept by a refresh, written as a Unix second (192), and read back (225). `VerifyIdentity`
(`verifier.go:75`) calls `m.epoch.checkSession(sess)` at 91. `gateRefusals` is at `gate.go:148`. `recordID(kind,
value string)` is at `dir.go:101`, and `SweepInterval = time.Hour` at `nonce.go:72`. Both lifetime settings carry
`Ceiling: "17520h"` (`config.go:127`, `138`).

`web/src/lib/api/auth.ts:72` counts a sign-out only when the answer is ok and reads `signed_out`.
`SiteHeader.svelte:97-110` announces a failure and stays on the page. So a 500 with the cookie kept shows the member
the truth with no change to `web/`.

### household-it

`roles/backup/servers-backup:49-54, 115-122, 251-289` stops the serve unit, copies `/var/lib/dubplate/` with rsync,
and starts it again. It calls no dubplate command, so it keeps working after this chain. Its move to the snapshot is
its own item #31. `roles/dubplate-host/install.sh:8-9` carries an rclone comment that goes stale, a note for that
repo. The serve unit runs as `User=music`.

## Documentation quoted

From SQLite's VACUUM page, <https://www.sqlite.org/lang_vacuum.html>:

- "The VACUUM INTO command is transactional in the sense that the generated output database is a consistent snapshot
  of the original database."
- "if the VACUUM INTO command is interrupted by an unplanned shutdown or power loss, then the generated output
  database might be incomplete and corrupt."
- "if the PRAGMA synchronous setting of the original database is NORMAL or FULL, then SQLite invokes fsync() or
  FileFlushBuffers() to sync the output database to disk"

## Searches behind the file list

Each ran as `git grep` on `c02804de`, with `docs`, `BACKLOG.md`, and `IDEAS.md` left out where noted.

| Search | Hits |
| --- | --- |
| Files importing `dubplate/internal/backup` | 17, of which 11 outside the package: `cmd/dubplate-server/{doctor,doctor_test,main,restore,servewire}.go`, `internal/ops/jobs/{config,config_test,helpers_test,jobs_test,operations,runner}.go` |
| Files naming rclone, docs and backlogs left out | 43, of which 20 outside `internal/backup` |
| `DUBPLATE_BACKUP\|PING_BACKUP\|DUBPLATE_R2_` outside the package | 18 files: `apimount_test` 3, `archive_restore_test` 1, `backup.go` 1, `backup_test` 21, `check_test` 6, `doctor_test` 13, `marks_test` 5, `restore_test` 6, `templatekeys_test` 1, two test archives 3 each, `builtin.go` 7, `config_test` 12, `keys_test` 7, jobs `config_test` 5, `helpers_test` 3, `jobs_test` 3, `internal/store/testdata/fixtures/0004_settings.sql` 2 |
| `StartBackup\|KindBackup\|start_backup` outside `jobs` and `backup` | `backup.go` 2, `backup_test.go` 1, `internal/ops/jobs.go` 2, `opshttp/authorize_test.go` 1, `opshttp/opshttp_test.go` 1, `privilege_test.go` 1 |
| Files naming `internal/backup\|StartBackup\|KindBackup\|BackupCopy` | 35 |
| Files naming `RestoreSession\|OpenRestore` | 12 |
| Files naming `backup last success\|backup remote` | 9 |
| `member.Live` callers | 1, `internal/backup/reconcile.go` |
| `TrackPaths` | `reconcile.go` 1, `catalog/tracks.go` 2, its test 3 |
| `MountPoint` | `internal/backup/fetch.go` 1, `internal/fsys` only otherwise |
| `ClosedRepairs` | `internal/backup/backup.go` 2, `catalog/repairs_closed.go` and its test only otherwise |
| `pictures.Stored` callers | 1, `internal/backup/guard.go` |
| `FloatReader\|) Float(` | `internal/backup/config.go` 1; `settings/accessor.go:49`, `reader.go:41`, and a test otherwise. `config.Threshold.Float` is another type and stays |
| `JobSuccess\|LastSuccess` | `doctor.go` 1, `doctor_test` 2, `rownames_test` 1, `internal/backup/doctor.go` 3, `rows_test` 6, `ops/jobs.go` 2, `jobs/facts.go` 6, `facts_test` 7 |
| `WALSize\|FreeKnown\|CopiesSize` | `doctor_test` 2, `rownames_test` 1, `internal/backup/doctor.go` 3, `rows_test` 3, `store/inspect.go` 9, `inspect_test` 9 |
| rclone or backup in `README.md`, the runbook, the repo skill, `.github` | `README.md` 1, `docs/server-runbook.md` 61, `.claude/skills/dubplate-build/SKILL.md` 1, `.github/workflows/check.yml` 6 |
| `env/`, `systemd/`, `scripts/` | 0 |

Hits that stay as they are, each a negative test or history:

- `internal/ops/privilege_test.go:53`, `opshttp/authorize_test.go:184`, and `opshttp/opshttp_test.go:36` hold
  `start_backup` as a removed operation that must answer not found.
- `internal/store/testdata/fixtures/0004_settings.sql` and the two test archives hold a stored
  `DUBPLATE_BACKUP_SNAPSHOT_KEEP` row. A stored row for a key no longer registered reads in doctor as
  "no longer registered; ignored" (`internal/settings/doctor.go:59`).
- `internal/store/migrations/0007_snake_case.sql` and `BACKLOG-ARCHIVE.md`.
- Intake comments about "a restored database" (`repair.go:87,194`, `repair_recovery.go:87`, `startup.go:91`), which
  hold for any host backup.

## The cuts

Sizes: `internal/backup` is 32 files and 10,401 lines. `cmd/dubplate-server/backup.go` is 214 lines, `restore.go`
213, `backup_test.go` 1,202, `restore_test.go` 969, `archive_restore_test.go` 170. `internal/store/restore.go` is
770, `swap.go` 421, `intent.go` 248, `stamp.go` 31, with tests of 1,310, 1,021, and 776 lines and 18 intent
fixtures.

### `restore-out`

| Where | What leaves |
| --- | --- |
| `cmd/dubplate-server` | `restore.go`, `restore_test.go`; `main.go:158` `newRestoreCmd`; `main_test.go:150-158` `TestNewRootCmd_RegistersRestore`; `intake_test.go:197-198`, the `restore` row; `auth_test.go:190-200` and `257-258`, the `restore` entries; `serve_store_test.go:331-413` `TestPrepareServe_ReconcilePending`; `servewire.go:307` `Reconcile:`; the restore child branch in `TestMain` |
| `internal/backup` | `restore.go`, `restorepictures.go`, `reconcile.go`, `fetch.go`, the restore half of `libraryroot.go`, and `restore_test.go`, `pictures_restore_test.go`, `reconcile_test.go`, `fetch_test.go` |
| `internal/store` | `restore.go`, `swap.go`, `intent.go`, their tests, `testdata/intent/`; `ServeOptions.Reconcile`; `newerRestored` and `versionAtMost` in `refuse.go`; the "# Restores" part of `doc.go` |
| Stranded elsewhere | `member.Live` (`internal/member/roster.go:224`), `catalog.TrackPaths`, `fsys.MountPoint` and `device`, each with its tests |
| What changes in place | `serve_seed_test.go:223`, the lock; `classify.go:128-145`, both of `besideCopy`'s messages; the new leftover-intent check |

### `doctor-rows-out`

| Where | What leaves |
| --- | --- |
| `cmd/dubplate-server` | `doctor.go:15` and `71`; the backup rows in `doctor_test.go` and `doctorrows_test.go:78,530`; `rownames_test.go:9-13`, five constants |
| `internal/backup` | `doctor.go`, `doctor_test.go`, `rows_test.go`, and the row names in `remote.go` |
| `internal/ops` | `ops.JobSuccess`; `jobs.Facts` and `LastSuccess` (`jobs/facts.go`, `facts_test.go`) |
| `internal/store` | `Facts{WALSize, FreeBytes, FreeKnown, Copies, CopiesSize}` (`inspect.go:147-165`) and their tests |

### `backup-out`

| Where | What leaves |
| --- | --- |
| `cmd/dubplate-server` | `backup.go`, `backup_test.go`; `main.go:30`, `109`, `157`; `servewire.go:20`, `279-307`, `326-328`; the `backup` entries in `auth_test.go` and `intake_test.go:194-196`; the key rows in `marks_test.go` (5), `apimount_test.go` (3), `templatekeys_test.go` (1); `serve_seed_test.go:235-300`; `serve_store_test.go:61` |
| `internal/backup` | Every file left |
| `internal/ops` | `KindBackup`; `StartBackup`, `backupBinder`, `Config.Backup`, `BackupConfig`, `bindBackup`, `BackupConfigFrom`; `jobs/backup_test.go` |
| `internal/store` | `BackupCopy`, `backupCopy`, `ReadBackupCopy`, `RemoveBackupStages`, `WriteBackupRef`, `parseBackupRefName`, `PrunePreMigrateCopies`, `stamp.go`, `migrateOptions.backup` (`migrate.go:66-68,143-147`), `ServeOptions.Backup`, `besideCopy`'s `.ref` branch, the four `TestBackupCopy_*`, the "# Backups" part of `doc.go` |
| `internal/config` | `DUBPLATE_PING_BACKUP_URL` in the reserved list (`builtin.go:61`); six new retired rows in `supersededKeys` (`builtin.go:78`) and six reworded ones (lines 93 to 103), with rows in `TestLoad_ContractTable` (`config_test.go:25`) and `keys_test.go:94` |
| Stranded elsewhere | `catalog.ClosedRepairs`, `catalog.TrackCount`'s backup caller, `pictures.Stored` (`internal/pictures/count.go`), `settings.Accessor.Float` (`accessor.go:49`), `settings.FloatReader` (`reader.go:41`) |
| Checks | `internal/archtest/exec_test.go` lines 20, 54, 77, 84, 85; `layering_test.go` lines 46, 84, 101; `.github/workflows/check.yml` lines 45, 46, 81, 102 to 104, 142 |

`config.IntegrationEnabled` and `IntegrationValue` stay live through `internal/serve/config.go:152-182`.
`logSettingsEvaluation` is also called from `serve_seed_test.go:277`; the dead-code run settles whether it stays.

## Comments

`backup-docs` rewords these, in files no removal task edits:

| File | Line | Says today |
| --- | --- | --- |
| `internal/apppass/key.go` | 23 | "which every backup leaves out" |
| `internal/auth/config.go` | 29 | "restore names the four secrets in its rotation advice" |
| `internal/copies/path.go` | 7 to 9 | "sit outside every backup", made again "after a restore" |
| `internal/intake/config.go` | 158, 439 | "the reasoning the backup floors"; "backup syncs and restore refuses to fill" |
| `internal/pictures/artists.go` | 296 | "A restore's VACUUM INTO may renumber"; now a snapshot's |
| `internal/tokens/tokens.go` | 4 | "lives in no settings row, store snapshot, or backup" |
| `internal/settings/accessor_test.go` | 182 | "shaped like the backup guard fraction" |
| `internal/settings/helpers_test.go` | 36 | "shaped like the backup snapshot" |
| `cmd/dubplate-server/folderadmit.go` | 88, 396 | "Like the backup verb" |

Reworded by the removal task that edits the file: `main.go:11-12` and `75-76`, `servewire.go:279-280`,
`internal/catalog/collection.go:2`, `internal/store/config.go:43` and `63-67`, the store's `doc.go`, a comment in
`respell_test.go`, and `layering_test.go:46`. `internal/pictures/count.go:12,18` goes with `Stored`.

One line is outside every task: `.claude/skills/dubplate-build/SKILL.md:174`, the layering bullet that names
`backup/...`. A task session doesn't edit `.claude/`, so the closeout session changes it.

## Record texts

Each passed `scripts/check-records.sh` in a scratch copy of `docs/decisions/`: `103 records checked, 0 problems`.
The word counts are 194, 196, and 199. Record 0102 cites record 0101, so `snapshot-verb` merges first.

### `docs/decisions/0101-a-snapshot-holds-the-database-and-the-pictures.md`

```markdown
# 101. A snapshot holds the database and the pictures

## Status

Accepted

## Context

Geoff ruled on 2026-11-29 that 0.8 leaves backups to the operator. A host that copies a live SQLite file can catch it
mid-write, so it stops the server first. The plainest option is that nightly stop. Record 0062
says an uploaded picture can't be fetched again. Records 0083 and 0093 say no backup holds `auth/app-passwords.key`.

## Decision

`dubplate-server snapshot --to DIR` writes `dubplate.db` and `pictures/` while the server runs. The database is a
verified `VACUUM INTO` copy under a temporary name, renamed after the pictures are copied, so a run that dies leaves
the earlier snapshot whole. The snapshot leaves out the music, the lossy copies (record 0084), the transliteration
table, the source tokens, and the whole `auth` folder. DIR may hold only an earlier snapshot, and never lies in the
state directory or the library.

## Consequences

Holding it costs one command. After a restore on a new box, app
passwords are made again and share links leave their owner's list. Undoing it means deleting the command; the
operator's stop-and-copy still works. `TestSnapshotTo`, `TestCopyTo`, and `TestSnapshotCmd` hold it.
```

### `docs/decisions/0102-backups-are-the-operators.md`

```markdown
# 102. Backups are the operator's

## Status

Accepted

## Context

Geoff ruled on 2026-11-29 that 0.8 leaves backups to the operator. dubplate still carried a `backup` command that ran
rclone, a `restore` command, and a restore-intent file. The plainest option is to delete them and let the host copy
the state directory and the music. Record 0101 adds a snapshot taken without a stop.

## Decision

dubplate has no backup or restore command, runs no outside program for one, and keeps no restore-intent or backup
reference. A restore is done by hand from the runbook, which also states the launch bar: the operator has restored
once. The copy the store takes before a migration stays. Record 0060 now reads with ffmpeg as the only outside program
(record 0084). Record 0062's backup step is the snapshot. Record 0042's `reconcile-pending` spelling has no reader
left, so `TestDecodeIntent_Fixtures` is gone; its `env-seed` reading stays. A leftover `store/restore-intent` is
refused by name.

## Consequences

Holding it costs the operator a restore done by hand. A leftover `DUBPLATE_BACKUP_*` line is refused by name. Undoing
it means a new record and new code; nothing stored changes. `TestLeftoverIntentIsRefused` and
`TestLoad_ContractTable` hold it.
```

### `docs/decisions/0103-a-signed-out-session-is-refused.md`

```markdown
# 103. A signed-out session is refused

## Status

Accepted

## Context

Record 0054 makes a session a signed cookie that the server never stores, so sign-out only cleared the browser's
copy. A request answered after sign-out could set a fresh cookie and sign the member back in. The plainest
option is to raise the member's epoch, which signs out every device.

## Decision

Sign-out verifies the cookie and writes a record named by the session's address and anchor, in `auth/signout/`,
before it answers. The verifier refuses a session with a record, straight after the epoch check, and an unreadable
record refuses too. A record lasts until the anchor plus the cap's ceiling, 17,520 hours, and is swept after. A failed
write answers 500 and keeps the cookie. Sign-out with no valid cookie writes nothing. This amends record 0054: the
server now remembers the sessions that signed out.

## Consequences

Holding it costs one file check a request and one small file a sign-out. A sign-in by the same member in
the anchor's own second is refused too. Other devices stay signed in. Undoing it means deleting the
check; the leftover records are inert. `TestSignedOutSessionIsRefused` and `TestSignOutRecords` hold it.
```

## Today's outputs

Each command ran alone on `c02804de`. `T` is `go test -count=1 -v`; a row without `-v` printed the package line.

| Command | Output |
| --- | --- |
| `go test -count=1 ./internal/intake -run '^(TestServiceCreateClientFaults\|TestAnswerSizeIsBounded\|TestEnteredNamesTotalIsBounded)$'` | `ok`; the third doesn't exist |
| `go test -count=1 ./internal/intake/gate -run '^TestManifestPathBytes$'` | `ok` |
| `go test -count=1 ./internal/pictures -run '^(TestSizingQueueBound\|TestShareSizingHasItsOwnQueue)$'` | `ok`; the second doesn't exist |
| `go test -count=1 ./internal/share -run '^TestShareCoverAnswersAFullQueue$'` | `[no tests to run]` |
| `go test -count=1 ./internal/subsonic -run '^TestCoverArtAnswersAFullQueue$'` | `ok` |
| `go test -count=1 ./internal/auth -run '^(TestSignOut_ClearsCookie\|TestSignOut_ReadsNoSetting)$'` | `ok` |
| `go test -count=1 ./internal/auth -run '^(TestSignedOutSessionIsRefused\|TestSignOutRecords)$'` | `[no tests to run]` |
| `T ./cmd/dubplate-server -run '^(TestSnapshotCmd\|TestRestoreCmd_BoxArchive\|TestRestoreCmd_ArchiveAtSix\|TestPlacedArchive\|TestRosterFileKey_Superseded\|TestNewRootCmd_RegistersRestore\|TestLeftoverKeysAreRefusedByName)'` | `--- PASS` for `TestRestoreCmd_BoxArchive`, `TestRestoreCmd_ArchiveAtSix`, `TestRosterFileKey_Superseded`, `TestNewRootCmd_RegistersRestore`; the others don't exist |
| `go test -count=1 ./internal/store -run '^(TestSnapshotTo\|TestLeftoverIntentIsRefused)'` | `[no tests to run]` |
| `T ./internal/store -run '^(TestDecodeIntent_Fixtures\|TestTakeSnapshot_VerifyRefuses\|TestMigrate_Retention\|TestBackupCopy_CheckpointDoesNotStallWriters)$'` | four `--- PASS` |
| `go test -count=1 ./internal/pictures -run '^TestCopyTo'` | `[no tests to run]` |
| `T ./internal/archtest -run '^(TestOutsideProgramCheckFiresOnFixture\|TestOutsideProgramsStayInTheirPackages\|TestLayering\|TestLayerCheckFiresOnItsOwnListing)$'` | four `--- PASS` |
| `T ./internal/ops/jobs \| grep -c '^--- PASS'` | `36` |
| `bash scripts/check-records.sh docs/decisions` | `100 records checked, 0 problems` |
| `grep -cE '^func (TestMain\|guardNetwork\|seedBackupStore)\|^const testBackupBusy' cmd/dubplate-server/backup_test.go` | `4` |
| `grep -c 'DUBPLATE_BACKUP' cmd/dubplate-server/check_test.go` | `6` |
| `git ls-files internal/backup \| wc -l` | `32` |
| `grep -c 'internal/backup' cmd/dubplate-server/doctor.go` | `1` |
| `grep -ci rclone .github/workflows/check.yml` | `6` |
| `grep -ciE 'rclone\|DUBPLATE_BACKUP\|dubplate-server (backup\|restore)' docs/server-runbook.md` | `36` |
| `grep -c 'snapshot --to' docs/server-runbook.md` | `0` |
| `grep -cE 'DUBPLATE_(MAGIC_LINK\|SESSION)_SECRET' docs/server-runbook.md` | `1` |
| `grep -c '?t=' docs/server-runbook.md` | `1` |
| `grep -ci rclone README.md` | `1` |
| `gh pr list --state open` | `[]` |
| `check-backlog --due` | `BACKLOG.md:1439: #221 carries no date` |
| `git grep -liE 'rclone\|DUBPLATE_BACKUP\|dubplate-server (backup\|restore)' -- . ':!docs' ':!BACKLOG*.md' ':!IDEAS.md' ':!.claude' \| wc -l` | `51` |
| `git status --short` | nothing |

Not run: the gate, CI, `scripts/check.sh`, and `go tool deadcode`, all held by the other chain.
`TestCreateRefusesEnteredNames`, `TestSettingsResetCmd_StoreStates`, `TestPrepareServe_RefusalReleasesTheStore`, and
`^TestDoctor` were found by name and not run alone. `backup-docs`'s comment-only pipeline has no diff to read yet.

## Minutes

`task-report --repo dubplate`, 30 days: planned minutes have a median of 85 and a 90th percentile of 90. Actual
minutes have a median of 85 and a 90th percentile of 156. Actual over planned is 1.1 at the median and 2.1 at the
90th percentile. Local gates take 30.4 minutes a task, the wait on CI 68.3, and the median task has one fix round. The
commonest planning miss is the file list.

| Like task | Planned | Actual |
| --- | --- | --- |
| First | 80 | 53 |
| Second | 90 | 101 |
| Third | 90 | 52 |
| Fourth | 85 | 88 |
| Fifth | 90 | 180 |

The five are the like tasks the brief measured; their names were not given. The 180 was a task planned at the limit
that held too much, which is the case for three cuts in place of one. The nine tasks here plan 40, 70, 90, 80, 90,
60, 90, 70, and 90 minutes, 680 in all, and none passes 90. Since the commonest miss is the file list, each removal
task's `Files:` names its folders whole and its command files one by one.

## Spend

No usage reading was taken for this spec. The last chain's reader estimated 9 to 18 points of the week for eight
tasks like these. Nine tasks, three of them large deletions, scale to 10 to 20 points, none of it Fable's, since every
task runs on Opus. That is an estimate, not a measurement.

## The denials log

The log holds 233 lines. Since 2026-11-29 it shows 64 refusals, 13 of them in dubplate. Three bear on these tasks: a
Python script that edited a check file, a `sed -i` mutation chained with `go test` in one call, and a `gh pr merge`
chained after another command. The spec's rules follow: a task edits with the Edit tool, runs each test as its own
call, reverts a mutation as its own call, and never merges.

## Two chains in one checkout

The queue pages chain (`docs/specs/2026-12-28-queue-pages.md`) has three tasks left on `c02804de`:
`waiting-reports`, `report-page`, and `album-fix`. Their `Files:` lines name `web/**` paths, `internal/webapp/**`,
and `cmd/dubplate-server/{routes,routes_test,serve_test,web_test,rendered_test,rendered_waiting_test,rendered_report_test,rendered_header_test}.go`.
No glob in this spec covers one of those, with one exception: `web/scripts/rendered/run.ts`, which `report-page`
names and `sign-out-record` edits by one array element.

`Hold:` names only tasks of the same spec, so nothing in the form can hold a task for another chain. The spec's run
rule has a tick launch `sign-out-record` only once the queue pages spec reads `Status: done` on master. No script
enforces that rule. If the task launches early anyway, both pull requests build, and `claude-show-merge` sends back
whichever becomes `CONFLICTING` (`check_pull_request`, capped at two send-backs). Under `Merge rule: deviation` the
script's `check_files` fails only on its `ALWAYS_WAIT` paths, so a `Files:` glob is the builder's bound and the
reviewer's, not the script's.

Why the one edit is needed: `SIGN_OUT_CASES` runs `header/sign-out/signed-out` first as a real sign-out on the shared
`headerSession`, and four later rows open pages with that cookie. Today the cookie still verifies. With a sign-out
record it is refused, and the four rows fail. Moving the real case to the end fixes it, and `rendered_test.go`'s
`judgeRows` (`rendered_test.go:976`) matches rows by id, and the six ids are listed at lines 295 to 300, so the
order is free. The two real sign-outs in `header.ts` are
each followed by a sign-in of the other role, a different address, so no record meets them.

The same-second case: a record is named by address and the anchor's Unix second. A member who signs in, signs out,
and signs in again inside that one second gets a session the record refuses, and signs in once more. No rendered row
does this.

If Geoff would sooner not have this chain touch `run.ts` at all, `sign-out-record` can be cut from the chain and run
when the queue pages chain closes. It is last and nothing here depends on it. `dubplate-build` has no close
checklist; the close claim it carries is `backup-docs`'s claim 7 run again, so `backup-docs` then closes the chain.
