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
