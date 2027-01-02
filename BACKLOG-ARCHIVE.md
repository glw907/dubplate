# Backlog archive

> Closed items from `BACKLOG.md`, newest first. A closed item moves here from the backlog.

- [x] **#507** A backup can report success without a repaired album's files `#bug` `#backup` *(2026-12-30 → 2027-01-01)*
  If the server stops while it puts an album back, that repair is queued again and never counts as ended. A
  backup spanning that moment can succeed without the album's files. The next run carries them. Found by PR #220.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#503** The runbook puts the sign-in token in the query string `#bug` `#infra` *(2026-12-30 → 2027-01-01)*
  `docs/server-runbook.md:768` says `?t=`. Record 0082 moved the token to the fragment. Found by PR #217.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-docs (2026-12-31).
  Done: PR #238 (`backup-docs`): the runbook paragraph on the sign-in link and the access log is corrected.

- [x] **#445** Give share links their own cover-sizing pool `#bug` `#infra` *(2026-12-23 → 2027-01-01)*
  One caller can hold all 64 sizing places, and every member's sized covers then answer error 0. A share link holder can do it with no sign-in (`internal/share/route.go:345`). The share route also answers a full queue as 500 `error` though it has a `busy` state, and each busy answer logs at Error (`internal/subsonic/art.go:95`). Rated Medium by PR #177, after #392.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task share-cover-slot (2026-12-31).
  Done: PR #226 (`share-cover-slot`).

- [x] **#349** Rewrite the runbook's "Keep the sign-in link out of the access log" (`docs/server-runbook.md:702`) after `link-fragment` merges. `#docs` *(2026-12-16 → 2027-01-01)*
  The section describes the query token; the fragment makes the access-log mitigation moot. `deploy-orpheus` held
  the runbook, so `link-fragment` left it.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-docs (2026-12-31).
  Done: PR #238 (`backup-docs`): the runbook paragraph on the sign-in link and the access log is corrected.

- [x] **#341** Rewrite the runbook's sign-in link paragraph once the token rides the fragment `#docs` `#auth` *(2026-12-16 → 2027-01-01)*
  `docs/server-runbook.md:702`, "Keep the sign-in link out of the access log", describes the `?t=` query form.
  `link-fragment` of `docs/specs/2026-12-15-launch-groundwork.md` moves the token to the fragment, but the runbook is `deploy-orpheus`' file
  tonight. Found by that spec.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-docs (2026-12-31).
  Done: PR #238 (`backup-docs`): the runbook paragraph on the sign-in link and the access log is corrected.

- [x] **#326** A remote with no server-side move or copy fails every backup that uses `--backup-dir`. `#docs` *(2027-01-01)*
  `#backup` *(2026-12-14)*
  rclone exits 7 with "can't use --backup-dir on a remote which doesn't support server-side move or copy" on such a
  remote, for the library sync as well as the pictures. The runbook should say so, since the exit code alone reads
  like a deletion refusal. Found by the second security review of the pictures sync change; it predates it.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#325** After a total state loss, old snapshots may roll off under keep-N pruning. `#bug` `#backup` *(2027-01-01)*
  *(2026-12-14)*
  A fresh store with no picture rows and no leaf files skips the pictures step. The library guard with no tracks
  allows the run, so the snapshot is sent and the prune removes the pre-loss snapshots after `SnapshotKeep` runs. The
  pictures survive on the remote, but the store data that maps them to albums may not. Not confirmed: whether a fresh
  state directory goes on running scheduled backups with the server.env settings intact. Triage before deciding. Found
  by the second security review of the pictures sync change; it predates it.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#324** A pictures exit 7 stops every store snapshot until someone acts. `#improvement` `#backup` *(2027-01-01)*
  *(2026-12-14)*
  The pictures sync runs before the snapshot is sent, so a refusal leaves the store with no fresh snapshot for as long
  as the failure lasts. Exit 7 is the intended loud failure, and the prune correctly doesn't run. Decide whether to
  accept that, with the failure ping as the alarm, or send the snapshot after a pictures refusal while still failing
  the job and skipping the prune. Found by the second security review of the pictures sync change.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#323** Nothing checks that the remote's pictures still match the leaf. `#improvement` `#backup` *(2026-12-14 → 2027-01-01)*
  With `--ignore-existing`, a truncated or bit-rotted remote file under a correct name is never replaced, and an
  interrupted upload on a backend that writes in place can leave one. The loss shows only when the leaf is lost too,
  since restore drops a file whose bytes don't match its name. A periodic one-way check of `pictures/` against the
  leaf, as a `doctor` leg or a separate job, would report mismatches and never delete: `rclone cryptcheck --one-way`
  for a crypt remote, `rclone check --one-way` otherwise. Found by the second security review of the pictures sync
  change.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#321** The leaf can be swapped for a symlink between `guardPictures`'s check and rclone's run. `#security` *(2027-01-01)*
  `#backup` *(2026-12-14)*
  `guardPictures` checks the leaf with `Lstat` and `refuseSymlinks`, and rclone opens the path later. Swapping the
  leaf in that window takes write access to the state directory. Found by the security review of the pictures sync
  change; the change did not introduce it.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#320** A `global.` or `override.` key in `rclone.conf` could undo the backup's bounds. `#security` `#backup` *(2027-01-01)*
  *(2026-12-14)*
  `scrubbedEnv` in `internal/backup/rclone.go` strips the environment form of these keys, but nothing checks the
  config file. A remote section, or the wrapped remote of a crypt remote, holding such a key for `max_delete`,
  `backup_dir`, or link handling would override the flags on the command line. `rclone.conf` is operator-owned, so
  this is a trust-boundary note. `doctor` could check for the keys. Found by the security review of the pictures sync
  change.
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#253** The pictures leaf's `lost+found` and the restore copy's size have no rule. #improvement #backup *(2027-01-01)*
  *(2026-12-13)*
  A `lost+found` in the pictures leaf fails closed today, and the restore copy has no `--max-size`. Decide both. Found
  by `picture-backup` (PR #58).
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#252** The backup does not compare the library root with the state directory. #improvement #backup *(2027-01-01)*
  *(2026-12-13)*
  Check the two paths against each other where the backup reads them, so one can't sit inside the other. Found by
  `picture-backup` (PR #58), "Findings outside the task".
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#198** Write the spec that retires `internal/backup`, the `dubplate-server backup` verb, and rclone, then *(2027-01-01)*
  trims rung 16's backup scope (`docs/specs/2026-10-05-rungs-12-16-replan-design.md`). Geoff ruled on 2026-11-29 that
  0.8 leaves backups to the operator. The retired host's `flac` package line goes with `cloud-init/` in #205.
  household-it's `roles/dubplate-host/install.sh:8-9` still says dubplate's backup wants rclone v1.74.3 or later, a
  note for household-it once this lands. Left alone, the binary ships a verb and two host tools that 0.8 no longer
  offers. Source: the records plan (`docs/specs/2026-11-29-records-plan.md`) #improvement #arch (2026-11-30) *(swept
  2026-12-07)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-out (2026-12-31).
  Done: PR #237 (`backup-out`): the in-server backup is gone, replaced by the `snapshot` verb.

- [x] **#196** `TestRestore` checks the closing line against the code's own constant: *(2027-01-01)*
  `cmd/dubplate-server/restore_test.go:318` and `:356` build the expected text with `restoreRotation`, the const
  `restore.go:24` prints, so a reworded or emptied instruction still passes. Compare against the literal text. Found
  by PR #25's `cmd` read #test (2026-11-29) *(swept 2026-11-30)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task restore-out (2026-12-31).
  Done: PR #231 (`restore-out`): the intent and restore code it names is deleted.

- [x] **#148** Restore-seal and intent hardening from `cleanup-store`'s reads (PR #14), none blocking. household-it's *(2027-01-01)*
  role creates orpheus's store leaf fresh (`roles/dubplate-host/install.sh:18`), so no old store should carry a
  restore-intent record there; inferred from the role, not checked on the host. At the first deploy, look read-only
  that the leaf is empty, because the flat wire shape refuses an old nested intent with `restore --resume` refusing it
  too (or bump `intentFormat` so the refusal names the cause).
  Pin `SealStage`'s call in `StageFile` with a test, since nothing fails if it is deleted. Make `Record` require a
  sealed stage, not only a verified one. `SealStage` chmods and opens the stage path before `verifyStage`'s `Lstat`,
  so lstat first or open with `O_NOFOLLOW`. Comment `RestoreIntent` as the on-disk wire. Refuse `into_nonempty`
  without `library_root`. #improvement #store *(swept 2026-12-07)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task restore-out (2026-12-31).
  Done: PR #231 (`restore-out`): the intent and restore code it names is deleted.

- [x] **#146** Two `StateRestoreInProgress` "unreadable" refusals still format their cause with `%v` *(2027-01-01)*
  (`internal/store/intent.go:174`, `restore.go:189`); `cleanup-store` covered `StateRefused` only. Move them to `%w`
  after reading the same three handlers. Found by `cleanup-store`'s T10 (PR #14) #improvement #store
  *(swept 2026-11-30)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task restore-out (2026-12-31).
  Done: PR #231 (`restore-out`): the intent and restore code it names is deleted.

- [x] **#141** Three restore-intent notes from `cleanup-store`'s T3 review: `into_nonempty` now validates without *(2027-01-01)*
  `library_root` (harmless today), no fixture refuses an old nested `source` record, and `swappedLeaf` copies only the
  library half. Add the fixture and decide the other two. Found by `cleanup-store` (PR #14) #test #store
  *(swept 2026-11-30)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task restore-out (2026-12-31).
  Done: PR #231 (`restore-out`): the intent and restore code it names is deleted.

- [x] **#103** Offer a local snapshot command for host backups (`dubplate-server snapshot --to DIR`) The media server *(2027-01-01)*
  backs up `/var/lib/dubplate` nightly with restic. Today it stops dubplate for a few seconds, copies `auth` and
  `store` with rsync, and restarts it, because the store cannot be copied while open. A command that writes a
  consistent copy of the state directory while the server runs, exiting non-zero on failure, lets the host drop the
  stop and restart. Source: glw907/servers#5 (pass 2, task M6) and the self-hosting design's "Media, at 03:00".
  2026-10-20 #infra #initiative:self-hosting *(swept 2026-11-30)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task snapshot-verb (2026-12-31).
  Done: PR #228 (`snapshot-verb`), without the `auth` leaf its text names.

- [x] **#76** After a restore, an epoch lost with the auth leaf revives a removed member. The runbook's "After a *(2027-01-01)*
  restore" step covers it by process until a code fix. From PR #4, 2026-10-12 #auth *(swept 2026-11-30)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-docs (2026-12-31).
  Done: PR #238 (`backup-docs`): the runbook's restore steps re-run each removal.

- [x] **#41** Add a restore check (C14 from the `admin-api` spec review): after a same-box restore, which replaces the *(2027-01-01)*
  store and keeps the auth leaf, list each live member whose epoch record is later than the restored snapshot's stamp.
  The runbook already carries the re-run-removals line. Carried from the `admin-api` spec fold, 2026-10-10 #infra
  #milestone:launch *(swept 2026-11-30)*
  Taken by spec docs/specs/2026-12-31-operator-backups.md, task backup-docs (2026-12-31).
  Done: PR #238 (`backup-docs`): the runbook's restore steps re-run each removal.

- [x] **#353** No rendered row holds the sign-in page's first answer back across a second link `#test` *(2026-12-16 → 2026-12-31)*
  The stale-answer guard (`attempt`) in the link page has no row that proves it. Found by `link-fragment`'s review
  (PR #105).
  Done: PR #217 (`sign-in-open`): a slow answer to one link no longer changes where Continue goes.

- [x] **#362** Show "All done" for an admitted upload `#bug` `#upload` *(2026-12-16 → 2026-12-31)*
  `web/src/routes/upload/YourUploads.svelte:33` tests `r.state === 'accepted'` for "All done. You can close this page.", so the line vanishes once an album the page watched is admitted. `isFound` from `store.svelte.ts` is the fix. Found by `uploader-states` (PR #107).
  Done: PR #218 (`upload-states`): `YourUploads.svelte` uses `isFound` for "All done"; PR #215 (`row-parts`) has the focus part.

- [x] **#437** Give `ConfirmDialog.svelte` an `aria-describedby` `#bug` `#web` `#a11y` *(2026-12-21 → 2026-12-31)*
  The dialog's body text is not tied to the dialog, so a screen reader announces only the title. Found by the decision-queue mockup (`docs/research/2026-12-21-decision-queue-mockup/`).
  Done: PR #222 (`upload-decide`): `ConfirmDialog.svelte` sets `aria-describedby`.

- [x] **#477** Find why the failed sign-in captures can all show no message `#bug` `#infra` *(2026-12-27 → 2026-12-31)*
  All ten `capture/login/failed` rows (`web/scripts/rendered/run.ts:6798`) read `failed text ""` in one
  `gate.sh --merge` run on PR #190, a branch with no app code. The same commit passed in CI and in two other gate
  runs that got to these rows. The cause isn't known. Left alone, it turns unrelated pull requests red.
  Done: PR #207 (`queue-small-bugs`): the likely cause is fixed, and a failed capture now names the request's state.

- [x] **#478** Stop `albums-admin/more` matching its count twice `#bug` `#infra` *(2026-12-28 → 2026-12-31)*
  The rendered row fails now and then because "Showing 100 of 120" sits both on the page and in the live region. PR
  #193 saw it fail the same way on master at `005ace6a`. Left alone, it turns unrelated pull requests red.
  Done: PR #207 (`queue-small-bugs`): the count is read inside `main`.

- [x] **#482** Fix the upload page's handling of an asked album `#bug` `#upload` *(2026-12-28 → 2026-12-31)*
  `CANCELLABLE` (`upload.ts`) and the list at `pictures.ts:640` lack `asked`, `merge()` in
  `web/src/lib/upload/store.svelte.ts` never updates a row's route, and a row refresh loses focus
  (`UploadRow.svelte`). PR #197.
  Done: PR #218 (`upload-states`) and PR #215 (`row-parts`): an asked row has Cancel, follows its route, and keeps focus.

- [x] **#485** Stop the search test's two albums drawing one key `#bug` `#infra` *(2026-12-28 → 2026-12-31)*
  `TestSearchIndexFollowsAdmission` in `internal/catalog/search_test.go:56` keys each album on one byte of a random id, so about one run in
  256 fails with "the collection already holds this album". `search_rename_test.go` failed CI twice that way.
  Done: PR #207 (`queue-small-bugs`): each album is keyed on its title.

- [x] **#479** Keep a repair folder when its album is missing from the library `#bug` `#pipeline` *(2026-12-28 → 2026-12-30)*
  Restore an older database and its library files, crash while a repair repeats, then restore the newer database.
  It records the repair as finished, so `cleanRepairs` (`internal/intake/`) removes the folder, then the server's
  only copy. PR #192 found it, and Geoff approved merging with it open, to fix before 0.8. Also say in
  `docs/server-runbook.md` "After a restore" what to do with a kept repair folder.
  Done: PR #213 (music safety).

- [x] **#480** Stop a copy-only backup from miscounting or half-copying a repair `#bug` `#pipeline` *(2026-12-28 → 2026-12-30)*
  `backup.go:141` copies the library before the store, and `guard.go:52` counts repairs toward `--max-delete` on a
  copy-only remote. Left alone, a repair during a backup can leave a mismatched copy or stop the run. PR #187.
  Done: PR #220 (music safety).

- [x] **#488** Sync and clean up a new artist directory `#bug` `#pipeline` *(2026-12-29 → 2026-12-30)*
  `makeParent` in `internal/intake/admit.go` does not sync the parent of a new artist directory, so a power loss just after a move or an admission can lose the album on some filesystems. A refused admission can also leave the directory empty. PRs #201 and #202.
  Done: PR #219 (music safety).

- [x] **#489** Look in the library before closing an ended upload's entry `#bug` `#pipeline` *(2026-12-29 → 2026-12-30)*
  `finish` in `internal/intake/admit.go` closes the entry of a submission that already ended without looking in the library, and the start commit does the same. After a lost commit and a restart that expires the submission, its files stay there with no rows. PR #201.
  Done: PR #221 (music safety).

- [x] **#490** Keep the lossy sweep from failing a song that moved `#bug` `#pipeline` *(2026-12-29 → 2026-12-30)*
  `sweepTracks` in `internal/copies/sweep.go` reads every path once, then encodes for as long as the backlog lasts. A song moved meanwhile is marked failed and gets no lossy copy until a restart. PR #202.
  Done: PR #212 (music safety).

- [x] **#491** Count an open repair's folder as taken `#bug` `#pipeline` *(2026-12-29 → 2026-12-30)*
  `PlaceAlbum` in `internal/catalog/layout.go` does not count an open repair's `final_dir`. While a cut-short move cannot settle, an upload of the same artist and title fails at each pass. PR #202.
  Done: PR #211 (music safety).

- [x] **#354** Check the 32-hex fallback in `PlaceTracks` `#bug` `#pipeline` *(2026-12-16 → 2026-12-30)*
  `internal/catalog/layout.go`'s `PlaceTracks` doesn't check its 32-hex fallback directory. When albums already lie at
  both `Tracks/<8 hex>` and `Tracks/<32 hex>`, that upload is refused at its rename on every sweep. It fails safe and
  alerts by stall mail, and only a member who crafts album names after their own submission id reaches it. Found by
  `admit-tracks`' security review (PR #108, Low).
  Done: PR #211 (music safety).

- [x] **#492** Fetch photos for the artists of a changed release `#bug` `#pictures` *(2026-12-29 → 2026-12-30)*
  `fillArtists` in `internal/pictures/artists.go` skips an upload that already has artist rows, so the artists of an album's new release get no photo until another upload credits them. PR #206.
  Done: PR #214 (music safety).

- [x] **#498** Stop the upload tests writing about 4 GB of test log `#bug` `#infra` *(2026-12-29 → 2026-12-29)*
  A cacheable `go test ./internal/intake`, the form `make test` and the gate's scoped leg run, writes about 4 GB of test
  log to `/tmp`. Overlapping or killed runs fill the workstation's 16 GB tmpfs. `-count=1` avoids it.
  Closed: `make test` and the gate's scoped leg run `internal/intake` with `-count=1`.

- [x] **#424** Delete a removed member's editor rows inside the roster's removal transaction `#bug` `#security` `#streamer` *(2026-12-20 → 2026-12-29)*
  Record 0091 deletes a removed member's `playlist_collaborators` rows at removal. If that delete runs outside the roster's removal transaction, as `Revoke` runs inside it, a crash between them revives the grant. Owners: `playlist-ops` and the roster code. Found by the `schema` security review (PR #141).
  Closed: `internal/member/roster.go` deletes the editor rows in the removal transaction.

- [x] **#395** Cap the share links each member can mint `#improvement` `#security` *(2026-12-19 → 2026-12-29)*
  A member can mint many share links to one album, and each link has its own listener pause, so together they pass the pause with no per-member bound (`internal/share`). Found by the `shares` review (PR #136).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task share-caps (2026-12-21).
  Closed: `internal/share/share.go` caps the links a member can mint.

- [x] **#396** Stop a re-added member's old shares serving again `#bug` `#security` *(2026-12-19 → 2026-12-29)*
  Removing a member never sets `deleted_at` on their shares (`internal/member/roster.go`), so adding the same member back makes their unexpired shares serve again with the old tokens. Found by the `share-route` review (PR #138).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task removal-cleanup (2026-12-21).
  Closed: record 0094's trigger ends a removed member's shares.

- [x] **#397** Count a cookieless listener once, not once per audio request `#bug` `#infra` *(2026-12-19 → 2026-12-29)*
  A visitor with no cookie is counted as a new listener on every audio request (`internal/share/route.go`), which spends the share's listener budget and can trip the pause for one real person. Related in the same reviews: an IPv6 client on a /48 or larger spreads load across limiter buckets, the limiter caps request rate and not open connections, and one listener counts twice across networks. Found by PRs #138 and #139.
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task share-caps (2026-12-21).
  Closed: `internal/share/route.go` counts a cookieless listener once.

- [x] **#398** Stop one wrong token or a stale app locking a member out of sign-in `#bug` `#security` *(2026-12-19 → 2026-12-29)*
  The member sign-in limit in `internal/apppass/limit.go` is keyed on the username alone, so one wrong token a minute, or a lost phone still polling with a removed password, keeps that member's token sign-in refused, and one stale app behind a home router can spend the address limit for everyone there. The review asked whether to key the limit on member plus address. Found by the `sign-in` review (PR #123).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task signin-key (2026-12-21).
  Closed: `internal/apppass/limit.go` keys the member limit on member and address, so one stale app no longer blocks a member elsewhere.

- [x] **#406** Open a served path without blocking on a FIFO `#bug` `#security` *(2026-12-19 → 2026-12-29)*
  `openRegular` in `internal/subsonic/media.go` calls `root.Open` before the regular-file check, so a FIFO planted in a served path blocks the request goroutine. The leaf is 0700 and service-owned. Found by the `stream-copies` review (PR #132).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md: tasks share-caps (the share route) and media-bound (`openRegular`) (2026-12-21).
  Closed: `internal/subsonic/media.go` opens a served path without blocking.

- [x] **#388** Stop logging a refused username as typed `#bug` `#security` *(2026-12-18 → 2026-12-29)*
  `internal/subsonic/server.go` logs a refused username as typed, so a member who pastes an app password into the username field puts it in the log. Low severity, and it predates the `sign-in` task. Found in `sign-in` (PR #123).
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task media-bound (2026-12-21).
  Closed: `internal/subsonic/server.go` no longer logs a refused username as typed.

- [x] **#391** Cap copy size and keep free space on the state volume `#improvement` `#infra` *(2026-12-18 → 2026-12-29)*
  Nothing caps the size of a lossy copy or keeps free space on the state volume, and quotas don't charge copies, so a large library can fill the volume. Found by the `copies-encode` review (PR #128, finding M1); its eight Low findings stay in that pull request's body.
  Taken by spec docs/specs/2026-12-21-launch-hardening.md, task copy-cap (2026-12-21).
  Closed: `internal/copies/space.go` keeps free space on the volume.

- [x] **#373** Settle how admission lays out and names a member's extra files `#improvement` `#pipeline` *(2026-12-16 → 2026-12-29)*
  Geoff, 2026-12-17: libraries lean opinionated and correct, and this wants examining before a ruling. Today the audio
  is fully the server's: record 0081's layout puts each track at `<album artist>/<album>/<track> <title>.flac`
  (`PlaceAlbum`, `internal/catalog/layout.go`). Extras are not. `ExtraPath` (`layout.go:134-147`) keeps a member's
  relative path and only makes each component portable, and the gate treats every file that is not audio as an extra
  (`IsAudio`, `internal/intake/gate/policy.go:68-72`). So `scans/`, `folder.jpg`, `front.jpg`, `cover.png`, `rip.log`,
  and `notes.txt` land exactly as sent, beside the one `cover.jpg` that `cover-in-files` writes (PR #110). Some players
  prefer `folder.jpg` over `cover.jpg`, and where the library kept no cover, a member's image becomes the art.
  Cases: (1) reserve the cover names, which fixes the clash and leaves the rest free; (2) put every non-cover image
  under one folder such as `Artwork/`, so nothing competes with `cover.jpg`, which is the lean; (3) allowlist the
  extras the library keeps (artwork, `.cue`, `.log`, booklet PDFs) and refuse the rest. The cost rises with each album
  admitted and no production album exists yet, so it is cheapest before the launch run over `~/Music` (#207). It is a
  change to record 0081 (a superseding record) and to `ExtraPath`, and moving an admitted album's extras later means
  renaming files. Found by `cover-in-files`' security review (PR #110).
  Geoff ruled on 2026-12-21: "Artwork folder plus the keep-list."
  Folded 2026-12-25 into spec `docs/specs/2026-12-21-decision-queue.md`: `extras-layout`
  closes this.
  Done: PR #184 (`extras-layout`) merged.

- [x] **#333** Rewrite an admitted album's files when its cover changes, so the files and the library agree again
  (hook 25; record 0080). `albums.cover_hash` names the picture in the files, and a `covers` row that differs marks
  the album. Shares the file rewrite with #188's retag. #feature #pictures #milestone:queue (2026-12-14)
  Folded 2026-12-25 into spec `docs/specs/2026-12-21-decision-queue.md`: `repair-recovery`
  closes this, after `repair-journal`.
  Done: PRs #187 (`repair-journal`) and #192 (`repair-recovery`) merged; #479 holds the open restore case.

- [x] **#476** Wait for the settings to load before the settings capture counts them `#bug` `#infra` *(2026-12-27 → 2026-12-28)*
  The `capture/settings/loaded` rows (`web/scripts/rendered/run.ts:7065`) count settings as soon as the heading
  shows, so a slow load reads 0 rows. Five failed this way in `suite-gate` on PR #188. Left alone, it turns unrelated
  pull requests red.
  Done: 2d3ae61e.
- [x] **#443** Keep the rendered leg inside its CI limits `#bug` `#infra` *(2026-12-23 → 2026-12-28)*
  On PR #181, `TestRendered` took 1,015 s of its 1,140 s limit, the run spent 283 of its 300 sign-ins, and `check.yml` took 66 of its 75 minutes. Split the leg before another page adds rows, or CI fails on time. `Makefile:154` still says "(16m)".
  Done: PR #185.
- [x] **#470** Wait for the covers in the Playlists rendered check `#bug` `#web` *(2026-12-24 → 2026-12-28)*
  `playlists/playlists-390` counts loaded covers without waiting for them (`web/scripts/rendered/playlists.ts:224`). A full gate failed on it on 2026-12-24 with 2, 0, 1, 1, and 2 covers loaded where it wants 4, 1, 4, 1, and 4. `pictures.ts` has `imagesLoaded` for this wait.
  Done: PR #185.
- [x] **#465** Give hover and press one rule across the web app `#bug` `#web` *(2026-12-24 → 2026-12-28)*
  The header's hover underline (`web/src/lib/styles/components.css:659`) is not under `(hover: hover)`, so it can stick after a tap. `:where(.btn:active)` (`:356`) shifts every button 2px, flat ones included, though only raised buttons have a shadow to press into. The library mockup's `states.css` holds the rules to copy. Found by the library brainstorm.
  Done: PR #188.
- [x] **#439** Give member-state's hover rules a `:focus-visible` twin `#bug` `#web` `#a11y` *(2026-12-21 → 2026-12-28)*
  A keyboard user does not see the change a pointer sees on the member-state rows and menus. Found by the decision-queue mockup.
  Done: PR #188.
- [x] **#306** Under reduced motion every element gets a 0.01 ms transition, so a resize starts one on every layout
  property. #bug #web *(2026-12-13)*
  The rule is in `web/src/lib/styles/daisyui-overrides.css`. The capture's 2560 px resize never settles, so the
  verdict scenes hold the bars still instead. Found by `uploader-verdicts` (PR #76).
  Done: PR #188.
- [x] **#438** Bring `Sleeve.svelte`'s 300 ms slide into W9.3's motion band `#improvement` `#web` *(2026-12-21 → 2026-12-28)*
  The sleeve's slide runs 300 ms, outside the web surface standard's W9.3 band. Found by the decision-queue mockup.
  Done: PR #188.
- [x] **#468** Let a member choose light, dark, or the device's theme `#feature` `#web` `#milestone:library` *(2026-12-24 → 2026-12-28)*
  The app follows the device until someone uses the header switch, and then nothing returns it to the device (`web/src/lib/theme.svelte.ts`). Geoff, 2026-12-24, wants all three choices. The library mockup draws them as a menu under the header icon. The spec decides whether the choice stays in a cookie or follows the account.
  Done: PR #194.
- [x] **#475** Give the clashing-extras admission test room on a CI runner `#bug` `#infra` *(2026-12-26 → 2026-12-28)*
  `TestDeepClashingExtrasAreAdmittedQuickly` (`internal/intake/extras_test.go:381`) fails past 20 s of wall clock. It
  took 21.25 s in `suite-gate` on PR #186, which changes no Go, and passed on a rerun. Left alone, it turns unrelated
  pull requests red.
  Done: the limit in `internal/intake/extras_test.go` is 45 s.

- [x] **#357** Rule on a track that stays marked held after the upload it was held against is rejected `#bug` `#upload` *(2026-12-16 → 2026-12-23)*
  A track the gate marks held against another member's accepted upload stays marked `already_in_library` if that upload
  is later rejected. `admit-tracks` (PR #108) extended the spec's "on its way from intake's accepted rows" rule to the
  Library, which widens the case. It needs Geoff's ruling on whether the mark clears.
  Geoff ruled on 2026-12-17 that the mark clears when the upload it was held against is finally rejected, and not on a pause.
  Done: PR #175, task `held-mark`; `TestHeldMarkClears` passes.

- [x] **#370** Drop a member's Vorbis-comment picture when admission replaces the cover `#bug` `#pipeline` *(2026-12-16 → 2026-12-23)*
  A picture a member embeds in a Vorbis comment (`METADATA_BLOCK_PICTURE`, `COVERART`, `COVERARTMIME`) survives admission, because `tagio.Write` keeps every comment no field owns (`internal/engine/tagio/write.go:110-120`). Admission kept these comments before `cover-in-files`, and the fix needs new `tagio` behavior: either `Write` drops those keys when it replaces pictures, or admission's tag set owns them. `APPLICATION` blocks and bytes after the last frame are worth the same check. Found by `cover-in-files`' security review (PR #110, High).
  Geoff ruled on 2026-12-17 that `tagio.Write` drops those three keys when it replaces pictures, so every caller is fixed at one point.
  Done: PR #179, task `vorbis-pictures`. The other containers are #455.

- [x] **#392** Bound the cover-sizing queue before `shares` serves art `#bug` `#security` *(2026-12-18 → 2026-12-23)*
  `internal/pictures/size.go` reads the whole file before it waits for the one sizing slot, so many concurrent requests at distinct sizes queue with no bound, each holding up to 10 MB, and starve every member's sized covers. It must be fixed before the `shares` task serves art to anyone holding a link. The fix takes the slot, or a waiter bound like `maxSearches` in `internal/pictures/search.go`, before the file read, and answers busy past it. Found by the `art` review (PR #131); its four Lows stay in that body.
  Done: PR #177, task `sizing-bound`; `TestSizingQueueBound` passes. The share pool is #445.

- [x] **#405** Give an admin on a phone a way to the admin pages `#bug` `#infra` *(2026-12-19 → 2026-12-23)*
  No answer tells the web client who is an admin, and below 640px no nav control reaches the admin pages (`SiteHeader`), so an admin on a phone cannot get to either page. #387 covers only the mark's 44px target. Found by the `admin-pages` review (PR #137).
  Done: PRs #172 and #176: `get_me` and the header's menus.

- [x] **#409** Prune `app_password_uses` and the `served` history `#improvement` `#infra` *(2026-12-19 → 2026-12-23)*
  `app_password_uses` rows are never pruned (`internal/apppass/verify.go`), and `served` keeps 8 days of per-track rows but is pruned only when audio is served (`internal/volume`), so both tables grow on a quiet box. Found by PRs #125 and #133.
  Done: PR #146, task `prune-history`; `cmd/dubplate-server/prunewire.go`.

- [x] **#280** `AdminPage` has no snippet before its `h1`, so the setup pages can't use the shared shell. #refactor
  #web *(2026-12-13 → 2026-12-23)*
  A snippet would also give them its focus rule and status states. Found by `setup-pages` (PR #65).
  Done: PR #144: `PageShell.svelte` renders a `before` snippet ahead of its `h1`.

- [x] **#274** `Alert.svelte` and `feedback.ts` have no success tone. #feature #web *(2026-12-13 → 2026-12-23)*
  The covers page's connected line should go through the component layer. Found by `covers-admin` (PR #63).
  Done: PR #155: `Alert.svelte` and `feedback.ts` carry a `success` tone.

- [x] **#260** `request.ts`'s `post()` drops `error.rejects`, so `submissions.ts` keeps its own fetch. #feature #web
  *(2026-12-13 → 2026-12-23)*
  A `refused` result that carries the error body would let it reuse `post()` and its hash-routing guard. Found by
  `uploader-ready` (PR #62).
  Done: PR #158: `createSubmission` reads `error.rejects` through `post()`.

- [x] **#314** `RowPictures` writes `row.art`, so the sleeve's cover has two owners. #refactor #web *(2026-12-13 → 2026-12-23)*
  Let `UploadRow` or the store derive it. Found by `uploader-pictures` (PR #79).
  Done: PR #154: `RowPictures.svelte` no longer assigns `row.art`.

- [x] **#281** The terms links on "Covers and photos" repeat `ExternalLink`'s markup. #refactor #web *(2026-12-13 → 2026-12-23)*
  Use the component. Found by `setup-pages` (PR #65).
  Done: PR #164: the terms links use `ExternalLink`.

- [x] **#276** `settingWrites`, `politeAnnouncement`, and `resettingAfter` sit in `web/scripts/rendered/covers.ts`.
  #tidy #rendered *(2026-12-13 → 2026-12-23)*
  Move them into `rows.ts`, beside `run.ts`'s unexported `apiWrites` and `announced`, so page modules share them.
  Found by `covers-admin` (PR #63).
  Done: PR #174: the three helpers are in `rows.ts`.

- [x] **#421** Fix record 0091's text in the member-state research file `#bug` `#streamer` *(2026-12-20 → 2026-12-21)*
  `docs/research/2026-12-19-member-state.md`, "Proposed records" item 0091, still holds the text before Geoff's 2026-12-20 ruling, so `recmatch 0091` prints `no match` against the accepted `docs/decisions/0091-*.md`. Any later task or check that runs `recmatch 0091` fails until the research text matches. Found by `schema` (PR #141).
  Done: research item 0091's Decision text now equals `docs/decisions/0091-*.md`; `recmatch 0091` prints `match`.

- [x] **#403** Return `coverArt` on browse answers `#bug` `#infra` *(2026-12-19)*
  Browse answers in `internal/subsonic` carry no `coverArt` field, so clients that ask for art only through it never call `getCoverArt` and show no covers. Found by the `art` review (PR #131).
  *(swept 2026-12-20)*
  Done: `coverArt` at `internal/subsonic/browse.go:139,323,437` and `lists.go:211`, pinned in `browse_test.go:61-76`, commit `ef8a1a6b`.

- [x] **#232** Decide whether `ChoiceGroup` takes an error or hint prop. `#feature` `#upload` *(2026-12-10)*
  It would wire `aria-describedby` and `aria-invalid`. The spec names no such prop, and `uploader-ready` is the first page
  that needs one. Found by `control-system` (PR #54).
  *(swept 2026-12-20)*
  Done: `web/src/lib/components/ChoiceGroup.svelte:45-47` (commit `1a0c4675`).

- [x] **#31** `stack.Start` should verify the oracle image digest and store the result on the `Oracle`: it never
  checks the pin today (`internal/harness/subsonic/stack/stack.go:171`). Found by slice 2b's architecture read of
  `stack`, 2026-10-10 #harness #arch *(swept 2026-11-30)*
  *(swept 2026-12-20)*
  Done: `internal/harness/subsonic/stack/digests.go:74-96` (commit `55b8dac4`).

- [x] **#199** Write the transcoding spec that amends the streamer spec's "Streaming and transcoding"
  (`docs/specs/2026-09-07-streamer-2-0-design.md:511`) from `docs/research/2026-11-29-ios-streaming.md`. Every lossy
  copy is made ahead of time, at intake and in one backfill, and served as a complete file with ranges: Ogg Opus at
  128, 96, and 64 kbps first, MP3 at 256, 192, and 128 kbps as the fallback, with ffmpeg as an outside program and the
  latest iOS as the floor. It removes the fill-while-read cache, `Accept-Ranges: none`, and offset seeking, names the
  approved client roster, and carries the research file's device checks. Left alone, the streamer slices build the
  live-encode design the research replaced. Source: Geoff's transcoding rulings, 2026-11-29 and 2026-11-30, and the
  records plan (`docs/specs/2026-11-29-records-plan.md`) #milestone:playback #feature (2026-11-30)
  *(swept 2026-11-30)*
  Done: record 0084 and the playback spec's Streams section; `internal/copies/path.go` rungs, `TestStreamRungs`, `TestStreamBeforeCopies`; `docs/roster-walk.md` holds the roster and device checks (playback, PRs #115 to #139).

- [x] **#44** Update `docs/roster-walk.md` in streamer slice 3 (`streamer-4`): pin Tempus at 4.29.0, not 4.28.0; F11
  expects `createPlaylist(name, songId)`; and the Android emulator needs `-gpu host`, not the doc's `--disable-gpu`
  (`roster-walk.md:35`). Found by the Tempus walk, 2026-10-10 #streamer #milestone:playback *(swept 2026-11-30)*
  Done: `docs/roster-walk.md` pins Tempus 4.29.0 and names every roster client, task `roster-walk-doc` (PR #118).

- [x] **#47** Streamer slice 6 (the revoke verb and app passwords): the store spec's criteria 7 and 8 (the dual-key
  epoch, R-6d20), the `auth` review's minor finding 14, and the store spec's erratum row 10. Revocation now runs
  through `Revoke` (`internal/auth/epoch.go:77`), which the roster calls through its `Revoker`
  (`internal/member/roster.go:488`); `EpochStore.Bump` is gone. Slice 6 weighs whether the revoke verb or app
  passwords need the address key at all; if a revoke notice is wanted it lands with its subscriber (architecture read,
  `serve` P-table). #auth #milestone:playback *(swept 2026-11-30)*
  Done: `internal/apppass/verify.go` `admit` reads the revocation epoch and refuses removed members; `TestRevokedMemberAppPassword` (`cmd/dubplate-server/signin_test.go`), task `sign-in` (PR #123).

- [x] **#54** The API mount needs its own non-cookie path. `a8c04206` removed the bearer bypass, so the first consumer
  (the OpenSubsonic API or a bearer admin mount) owes a path that never reads the session cookie
  (`internal/serve/origin.go`), with a shell-level test proving it. Carried from the Navidrome removal pass,
  2026-10-06 #auth #milestone:playback #milestone:catalog *(swept 2026-11-30)*
  Done: `TestRestIgnoresTheCookie` (`cmd/dubplate-server/rest_test.go`) and record 0085, task `rest-mount` (PR #117).

- [x] **#91** An album's extras are unchecked bytes of any extension, so the rung that first serves extras must set
  `Content-Type` and `nosniff` or allowlist them by extension. Found by the `intake-1` pass, 2026-10-12 #security
  #milestone:playback *(swept 2026-11-30)*
  The other half of PR #6's triage, that `already-in-library` can tell an uploader an album exists in a private
  collection, is taken by spec docs/specs/2026-12-14-catalog.md, task accept (2026-12-14): the duplicate check reads
  only the upload's collection, and the Library's for an Unlisted upload. The extras' `Content-Type` moved here from
  `catalog` because `playback` first serves an extra.
  Done: extras ship only inside the album zip with `application/zip` and `nosniff` (`internal/subsonic/media.go`, `server.go`); `TestDownload`, task `stream-original` (PR #126).

- [x] **#46** Streamer slice 5 takes the owed ledger row L-17. Carried from the alignment pass, 2026-10-11 #streamer
  #milestone:playback *(swept 2026-11-30)*
  Done: `stream-original` refuses the other id kinds: `TestDownload` and `TestRestContractMedia` (PR #126); ledger row L-17 is still owed and moves to #393.

- [x] **#42** Streamer slice 3 waits on `pipeline`'s catalog. Its inputs: the XML contract tier from slice 2b, the
  machine-form ledger (52 owed rows, none active), the per-endpoint assignment, the differ, the music-folders
  evidence, and the API base URL measurement the slice 1 study handed on. Carried from the alignment pass, 2026-10-11
  #streamer #milestone:playback *(swept 2026-11-30)*
  Done: `oracle-record` and `oracle-fix` built the record and the grade (PRs #130 and #134); the 397 and 1,228 findings still unledgered are #393.

- [x] **#48** Streamer slice 6, the member side: the streamer-admin mapping; the `duplicate_principal` code (no such
  code exists yet) for a username equal to another member's address, which `usernamePattern` admits because it allows
  `@`, so an audit row can read as that address (the roster refuses only a username another row holds,
  `internal/member/roster.go:454-461`); refuse the collision on write and at load; offboarding deprovision; and CSP
  scope and shared-origin M2. Absorbs #16. #streamer #security #milestone:playback *(swept 2026-11-30)*
  Done: `duplicate_principal` (`internal/ops/details.go`, `TestDuplicatePrincipal`), the admin mapping (`TestAdminAppPasswords`), and offboarding in `verify.go`, tasks `member-identity` and `credential-admin` (PRs #116 and #125); the CSP scope and shared-origin part is #394.

- [x] **#368** Confirm that `DUBPLATE_INTAKE_ACCEPT_INCOMPLETE` needs no fresh sign-in `#improvement` `#upload` *(2026-12-16 → 2026-12-17)*
  The setting is not sensitive, so it changes what the library admits without a fresh sign-in; record 0078 frames it that way, and `uploader-states`' security reviewer (PR #107) asks that Geoff confirm. Needs his ruling.
  Done: Geoff ruled on 2026-12-17 that the setting needs no fresh sign-in: it changes only which new uploads the library takes, is off by default, and is reversible by flipping it back (record 0078).

- [x] **#374** Give the rendered leg more headroom under its 13-minute timeout `#bug` `#infra` *(2026-12-17 → 2026-12-17)*
  CI's rendered leg runs from 667s to 769s against a 780s script timeout (`cmd/dubplate-server/rendered_test.go:44`, `Makefile:156`). It failed with `signal: killed` on `9714de5c` of PR #111 and again on the first head of PR #113 (run 50163458521), and each passed on a rerun, and admission now runs inside the rendered server. Left alone, a red gate that clears on rerun trains everyone to rerun it. Raise `renderedScriptTimeout` and `RENDERED_TIMEOUT` together, both below the 25-minute link expiry, or shorten the leg. Found by `folder-admit` (PR #111).
  Done: commit d8ea1f1e raises `renderedScriptTimeout` to 16m and `RENDERED_TIMEOUT` to 21m, both below the fixture's 25-minute link expiry (`TestRendered` checks the first); the merge gate passes.

- [x] **#222** `TestAPI_NoNonStoreValueReachesTheWire` fails now and then. `#bug` `#infra` *(2026-12-10 → 2026-12-17)*
  It scans every `/api/v1` answer for the serve port's digits (`DUBPLATE_SERVE_PORT`, "7391" in one run), and a random
  32-hex submission id can hold them (`cmd/dubplate-server/apimount_test.go:593`). One gate run failed and a fresh rerun
  passed on the same tree. Left alone, a red gate that clears on rerun trains everyone to rerun it. Pick a port the
  test's ids can't contain, or match the port as a whole token. Found by the Go 1.27.5 pin (PR #55).
  Done: PR #96: the wire scan matches the serve port as a whole token, so a submission id that holds its digits no longer fails it.

- [x] **#135** The Vale leg reads no Go comment. `.vale.ini` has no `Grammars = go` and nothing runs `vale sync`, so *(closed 2026-12-17)*
  `scripts/vale-comments.sh` prints `W101 grammar "go" is not installed` and then `vale-comments: clean` over an em
  dash in a Go comment (Vale 3.27.0, the CI pin too). With `Grammars = go` and a sync, a scratch config flags
  `Survey.EmDash` on `//` and `/* */` comments. Add the grammar to `.vale.ini`, sync it in `check.yml` and the gate,
  ignore `.vale/styles/config/`, and fail `vale-comments.sh` on W101; weigh pinning the downloaded wasm. Found by
  `cleanup-gate`'s T6 plant (PR #13) #bug #infra (2026-11-16) *(swept 2026-11-30)*
  Done: PR #97: `.vale.ini` has `Grammars = go`, the gate syncs it, and `scripts/vale-comments.sh` fails on W101.

- [x] **#159** The MusicBrainz client has no request pacing: `engine` deleted the limiter, and the public service *(closed 2026-12-17)*
  wants about one request a second; `internal/engine/musicbrainz/retry.go` holds only the retry policy. `intake`'s
  match probe is the first pass to call it, so decide the pacing there. The intake design's probe
  (`docs/specs/2026-10-10-rung-7-intake-design.md:714-718`, acceptance criterion `:1197`) still names
  `musicbrainz.ClassUserPresent` and `limiter.go`, both gone, so the pacing decision replaces that part of it. Two more parts wait on that pass's config work: production wiring of
  `Tunables.Transliterate` (`internal/engine/matcher/tunables.go:166`), and the `Tunables` split, since `musicbrainz`
  shares three of its fields with the matcher (accepted by Geoff, 2026-11-29). Found by `engine` (PR #17), 2026-11-17
  #arch #milestone:catalog *(swept 2026-11-30)*
  Reworded 2026-12-14: the pacing landed (`internal/engine/musicbrainz/client.go:93-106`) and `Transliterate` is wired
  (`cmd/dubplate-server/servewire.go:454`); only the `Tunables` split is left.
  Done: PR #114: the eight MusicBrainz-only settings live in `musicbrainz.Options`, `go doc` of `Tunables` names none of them, and the conform and engine tests pass unchanged. The pacing and `Transliterate` parts landed earlier (reworded 2026-12-14).

- [x] **#219** A commit that always outlasts its write wait retries without limit. The intake backstop (`internal/intake/worker.go`) *(closed 2026-12-17)*
  skips a busy store on purpose, `Store.Update` returns the context's error when its write wait runs out
  (`internal/store/write.go:40-44`), and so a store that stays busy leaves a submission in its state with no exit
  but the sweep's stall mail. Make a timed-out write wrap `store.ErrWriteBusy`, then give the backstop a limit for
  busy failures. Geoff accepted the unbounded retry on 2026-12-09 for now. Found by `probe-states` (PR #49)
  #bug #intake (2026-12-09)
  Done: PR #106: a write whose wait runs out wraps `store.ErrWriteBusy`, and the admitter's backstop gives up after 10 busy failures in a row.

- [x] **#237** Accepted order can differ from commit order, so a later upload can become first carrier. `#bug` `#intake` *(2026-12-11 → 2026-12-17)*
  `submissions.update` stamps the time before it waits up to 10 seconds for the write lock. Stamp it inside the write
  in `internal/intake/submission.go`. Found by `artist-rows` (PR #59).
  Done: PR #101: `submissions.update` stamps its time inside the write.

- [x] **#266** Separate tracks bound for Unlisted music are not checked against the Library's tracks. #feature #upload *(closed 2026-12-17)*
  *(2026-12-13)*
  #228 names albums only. Found by `uploader-ready` (PR #62).
  Done: PR #108: `TrackHeld` checks a separate track bound for Unlisted music against the Library's tracks.

- [x] **#267** `submissions.album_key` has no index, so the twin lookup scans the table under the write lock. *(closed 2026-12-17)*
  #improvement #store *(2026-12-13)*
  Found by `uploader-ready` (PR #62).
  Done: PR #101: migration 0012 indexes `submissions.album_key`.

- [x] **#328** Accept an incomplete album and show its missing tracks. `#feature` `#intake` *(2026-12-14 → 2026-12-17)*
  Geoff, at the uploader sitting: people may own only part of an album, and the library should take it and show the
  tracks that are missing. Today `CheckAlbum` (`internal/intake/gate/album.go`) refuses an album whose track numbers
  skip or don't match their count as `incomplete_album`, under record 0031, which never admits a partial album
  because "a library that admits half an album leaves members with gaps nothing reports". Showing the gaps answers
  that reason. An admin controls whether this library accepts incomplete albums (Geoff, same sitting), so it is a
  setting the web edits, and the refusal stays for a library that turns it off. Taking it means a record that
  supersedes 0031, and a spec for the setting, the gate, the stored album, and what a member and a player app see
  of the missing tracks. One bad track in an otherwise complete album is a separate
  question that the same record should settle.
  Done: PRs #100 and #107: with `DUBPLATE_INTAKE_ACCEPT_INCOMPLETE` on, an album with tracks missing is accepted and its missing tracks are named, and the upload page shows the count and the list. Record 0078 supersedes the refusal in 0031.
- [x] **#13** Move the magic-link token from the query (`?t=`) to the URL fragment (`#t=`), so a front's access log
  never records a redeemable token (`internal/auth/token.go:37` still builds the query form). The link page's client
  hook (`web/src/lib/auth/link-token.ts:24`) moves the token into memory and does not strip a fragment, so it changes
  with the link. Changes the link contract the mail, the page, and consumption share. The runbook mitigation (drop the
  query from the access log) landed in 5d-ii. From UNI-5d L1, 2026-10-05 #security *(swept 2026-11-30)*
  Done: `linkURL` carries the token as `#t=`, and the link page's hook reads the fragment alone and strips a `t` from the query and the fragment (PR #105, merged 2026-12-16, record 0082).

- [x] **#106** `deploy.sh` leaves the unit and the binary owned by the sender's uid, and its check-mode rsync compares
  size and mtime. Finding G9, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #bug #infra
  #milestone:launch *(swept 2026-12-07)*
  Done: each rsync line carries `--chown=root:root` and `--checksum` (PR #103, merged 2026-12-16).

- [x] **#107** Move `deploy.sh`'s hand-copied hardening to a unit the gate verifies, add a `systemd-analyze security`
  leg, and close the serve unit's hardening gaps. Finding G13, `docs/research/2026-11-10-whole-repo-review.md`,
  2026-11-10 #infra #milestone:launch *(swept 2026-11-30)*
  unit's gaps and the `systemd-analyze security` leg) (2026-12-16).
  Done: a oneshot unit installs the transliteration table, and the serve unit carries the seven hardening lines with a `check.sh` leg that scores every unit at 1.2 or below (PRs #103 and #104, merged 2026-12-16). `User=` and `ProtectProc=` stay unproven until #348.

- [x] **#204** Point `scripts/deploy.sh` at orpheus. It still reads `HCLOUD_TOKEN`, which the store no longer holds,
  looks up `hcloud server ip musicbox` (`:92-96`), and connects as `root@$HOST` (`:102`), which orpheus refuses
  (household-it sets `PermitRootLogin no`). Resolve the host with `HCLOUD_TOKEN_SERVERS` or a fixed name, ssh as
  `geoff` with `sudo`, and skip what household-it's `roles/dubplate-host/contract.txt` already lays down. Render the
  trusted-proxy rows for the Caddy front: the role writes them to `/etc/dubplate/trusted-proxy.env`, which the serve
  unit never reads, and the template sets `DUBPLATE_TRUSTED_PROXY_ENABLED=false`, which keys every member on Caddy's
  one address. Read the steps against Debian 13, which orpheus runs. Runbook `:832` ("HOST defaults to the
  maintainers' server") follows. Source: the plan-ready research (`docs/research/2026-12-07-plan-ready.md`) #infra
  #bug (2026-12-07)
  Done: `deploy.sh` targets `geoff@orpheus.907.life`, writes as root through `sudo -n`, reads the host contract before any write, and the template carries the proxy rows (PR #103, merged 2026-12-16). The host checks wait for `launch`.

- [x] **#337** Make the timed fuzz run start for a change to `internal/fsys/path.go` `#bug` `#infra` *(2026-12-15)*
  `.github/workflows/fuzz.yml` triggers on `internal/engine/tagio/**` and `internal/intake/gate/**` only. `ValidPath`
  moved to `internal/fsys/path.go`, which `FuzzValidPath` now calls, so a change to that file alone skips the 10-minute
  fuzz run. Found by `catalog-package` (PR #93).
  Done: `fuzz.yml` triggers on `internal/fsys/**`, and the glob read matches `internal/fsys/path.go` (PR #102, merged 2026-12-16). The live proof is #343.

- [x] **#228** An album sent straight to "Unlisted music" skips the Library's duplicate check. `#improvement` `#upload` *(2026-12-10)*
  `accept` allows duplicates across collections, so a Library album's copy is accepted on the unlisted route. Counting
  the Library's twins too is a one-clause change in `accept`. Found by `intake-names` (PR #52).
  Done: `accept` holds the Library clause (`internal/intake/accept.go:36-40`), proved by three Go tests (#244). Found
  by the 2026-12-14 catalog sweep.

- [x] **#233** An upload sync can move remote originals into the archive after a total state-directory loss. `#bug` `#backup` *(2026-12-11)*
  The pictures backup (`picture-backup`, PR #58) runs `sync` with `--max-delete` set to the row count. After the state
  directory is lost, a fresh store's rows match the empty leaf, so the guard protects nothing, and the sync moves the
  remote originals into `archive/<stamp>/pictures/` until retention deletes them. An upload cannot be fetched again.
  Use `--max-delete 0` for `pictures/`, or `copy --ignore-existing` in place of `sync`; either one undoes the spec's
  archive-on-replace step. The runbook says to stop and restore on an exit 7 for `pictures/`, which is the stopgap.
  Geoff merged #58 as built on 2026-12-11.
  Done: the pictures sync carries `--max-delete 0` and `--ignore-existing`, so it never deletes, moves, or replaces a
  remote file (Geoff chose `--max-delete 0` on 2026-12-14, and the security review added `--ignore-existing`: without
  it a changed file time made every run fail on a remote that holds no hashes, and an overwrite could still move the
  original into the archive). The pull request changes `internal/backup` and the runbook.

- [x] **#8** tus-js-client 5.0 watch item: `web/package.json` pins 4.3.1. Record the 5.0 upgrade verdict at the intake
  round's uploader pass, under the dependency-upgrade sweep. #upload #milestone:intake *(swept 2026-11-30)*
  Done: `dependency-sweep` (PR #77, merged 2026-12-12) records the verdict: tus-js-client stays at 4.3.1, because 5.0
  is a prerelease. The next sweep looks again.

- [x] **#152** A throw in one rendered row (a locator timeout) kills the whole script, because the rows use
  `try/finally` with no catch: a mutation then shows as an aborted run with no per-row failures, so "these capture
  rows must fail" proofs cannot name rows. Catch per row and report it. Found by `cleanup-web`'s T2 and T4 mutation
  runs (PR #15) #test #web #gate (2026-11-16) *(swept 2026-11-30)*
  Done: `page-shells` (PR #57, merged 2026-12-12) catches every row step's throw and reports it, with a mutation
  proof.

- [x] **#73** Doc correction: the visual identity spec's "Copy" section
  (`docs/specs/2026-09-24-visual-identity-design.md:338`) still carries the old note about W's section 19. The
  `internal/serve` typo is gone (`93c2fd7d`). Found by the alignment pass, PR #2 *(swept 2026-11-30)*
  Done: `spec-amendments` and `page-shells` (merged 2026-12-10 to 2026-12-12) removed the old note from the identity
  spec's "Copy" section.

- [x] **#187** Artist images, with a way to fill them `#feature` `#pipeline` *(2026-11-24)* The streamer spec leaves
  artist images out (`docs/specs/2026-09-07-streamer-2-0-design.md:1094`). The pavilion Navidrome showed the gap on
  2026-11-24: 165 track artists had no image, chiefly the track artists of compilations, who have no folder of their
  own and whom Deezer often misses. Every one carried a MusicBrainz ID, which is the key a fill needs (MusicBrainz URL
  links to Wikidata's image, Bandcamp, Discogs). To consider: where dubplate keeps an artist image apart from album
  folders, which sources it reads and in what order, and how an owner supplies one by hand when no source has it.
  dubplate will need a Discogs token or a Spotify app for artist info: the keyless sources (Deezer, Wikidata,
  Bandcamp) miss most underground compilation artists, and TheAudioDB's free key no longer looks artists up by
  MusicBrainz ID (Geoff, 2026-11-24). Consider only sources dubplate can reach through an API (Geoff, 2026-11-24):
  MusicBrainz, Wikidata and Commons, Discogs (token), Deezer, the Spotify Web API (free app), and the Apple Music API
  (paid developer account). Bandcamp, Apple's web pages, social avatars, and Beatport (partner-only API) are page
  scrapes. Raised by Geoff during the Fresh Tracks work. dubplate needs to solve this in its catalog, more formally
  than the pavilion fill, which only works around Navidrome (Geoff, 2026-11-25). The pavilion fill's probes, source
  counts, and design calls are in `docs/research/2026-11-25-artist-image-sources.md`, and its design is the
  workstation spec `docs/specs/2026-11-24-artist-photos-design.md`. *(swept 2026-11-30)*
  Done: the picture tasks of `docs/specs/2026-12-09-intake-web-and-pictures.md`: `picture-settings` (PR #51),
  `picture-store` (PR #53), `artist-rows` (PR #59), `picture-backup` (PR #58), `source-tokens` (PR #60), `picture-ops`
  (PR #67), `source-walk` (PR #64), `walk-retry` (PR #71), `picture-search` (PR #70), the four sources (PRs #72 to
  #75), `covers-admin` (PR #63), `setup-pages` (PR #65), and `uploader-pictures` (PR #79), merged 2026-12-10 to
  2026-12-13.

- [x] **#84** `intake-2`'s planner carries these `intake-1` left out by design: AC 11's two client halves (a dropped
  response ending in the client's success, a lost 201 ending in an upload through `uploadUrl`); AC 23's two race
  clauses through `matching` and `route_unlisted`; AC 26's `route_unlisted` column and its `pushed-back` and
  `match-unavailable` rows; AC 27's `matching` half; the `matching` stall rule and the startup re-queue of `matching`
  (a passing album waits in `matching` with no exit until the probe lands, so `intake-1` must not deploy before
  `intake-2`); `RequireMember`, the page gate, which is not yet written and lands with the uploader page; and the
  separate tracks' entered artist and title (`entered_artist`, `entered_title` are NULL), which land with the form.
  The album's route at create has landed (`internal/intake/submission.go:173-176`). Found by the `intake-1` pass, 2026-10-12 #milestone:intake *(swept 2026-11-30)*
  Done: `intake-names` (PR #52, the tracks' entered names), `page-shells` (PR #57, `RequireMember`), and `uploader-
  sending` (PR #69, AC 11's client halves), with the matching stall rule, the startup re-queue, and `route_unlisted`
  already in the server half (PRs #46 to #49). Merged 2026-12-10 to 2026-12-12.

- [x] **#58** The uploader takes the theme and component-layer pass's S13 and a11y S7: picked images live at stable
  paths. Carried from the alignment pass, 2026-10-11 #web #milestone:intake *(swept 2026-11-30)*
  Done: `control-system` (PR #54) took the input shadow, the night keyline, and the mono utilities, and `uploader-
  ready` (PR #62) put the picked photos at `web/src/lib/photos/`.

- [x] **#220** Entered names refuse no control or bidi characters. `route_unlisted` checks `entered_artist` and
  `entered_album` for blank and for 512 bytes, where `invalid_display_name` also refuses tabs and line breaks.
  Nothing reads the names yet; refuse them (and bidi overrides) before the first reader, the uploader page or an
  admin view, lands. Both reviewers of PR #49 suggested filing it. Found by `probe-states` (PR #49)
  #security #intake (2026-12-09)
  Done: `intake-names` (PR #52, merged 2026-12-10) refuses control and bidi characters in every entered name at create and at `route_unlisted`.

- [x] **#193** `required: [va]` in the matcher's tunables drops every non-VA release, where beets filters nothing.
  beets tests a required field against `None`, and `va` is a `bool` that defaults to `False`, never `None`. The Go
  check is `!i.VA` (`internal/engine/matcher/candidate.go:57`). The `year`, `original_year`, and `mediums` fields
  diverge the same way where beets holds 0 rather than `None`. Ruled by Geoff on 2026-11-29: make `va` match beets, so
  requiring it filters nothing, and settle the three integer fields the same way in the same change. It rides with
  `intake-2`'s match probe, the first caller that sets `required`. Found by PR #34's review (`engine`) #bug #pipeline
  #milestone:intake (2026-11-29) *(swept 2026-11-30)* Closed by PR #49 (2026-12-09).
- [x] **#92** `intake-2`'s first task, the three rulings from PR #6's triage (items 5 to 7), which Geoff ruled on
  2026-12-08 ("I accept all four"). Drop the minimum-block-size rule in `internal/intake/gate/decode.go:103`: it buys
  no security, since an attacker declares a minimum of 0 or 1, and it can refuse a stream-copied file with a short
  frame mid-stream. Then add the two missing tests, a clean file whose short final frame is below STREAMINFO's minimum
  and a long silent track under the PCM budget. `DUBPLATE_INTAKE_MAX_ALBUM_BYTES`, `..._MAX_PICTURE_BYTES`,
  `..._MAX_TAG_BYTES`, and `..._CHECK_WORKERS` stay `NotSensitive`: each has a ceiling in code, and none is a secret.
  `DUBPLATE_UNKNOWN_ADDRESS_ANSWER`'s default moves from `kind` to `generic`, so an outsider can't learn which
  addresses are members (OWASP's Authentication Cheat Sheet); the `generic` reply says a link is on its way if the
  address belongs to a member. Found by the `intake-1` pass, 2026-10-12 #milestone:intake #security *(swept
  2026-11-30)* Closed by PR #46 and #47 (2026-12-09).
- [x] **#88** `sweepNonces` (`cmd/dubplate-server/servewire.go:324`), started at `servewire.go:173`, is never joined
  at teardown. The boundary-probe hang is #144. #milestone:intake #test *(swept 2026-11-30)* Closed by PR #49 (2026-12-09).
- [x] **#87** `intake-2` hardening from `intake-1`'s PR #6 triage (items 1 to 4 and 12): a directory-bytes cap for the
  ZIP walk (`zip.NewReader` allocates each header's name, extra, and comment, up to 192 KB each, after the count
  passes); tusd's own 500 on a filestore fault carries the staging path to the member, which needs a
  datastore wrapper, since the wrapper deliberately wraps no `ResponseWriter` (`internal/intake/tuswrap.go:68-70`); a
  backstop that moves a submission to `check-unfinished` after N consecutive verdict-commit failures (the one reachable
  cause, a member named like its archive, is closed); whether a decoder panic should end in `corrupt`, where
  `judgeContained` (`internal/intake/worker.go:116-124`) now ends it in `check-unfinished`; and `store_url`'s
  case-insensitive `LIKE`, an unbounded `source_note`, manifest work under the store write lock before the `MaxFiles`
  check, create and cancel without a rate limit (the session cap counts only `uploading`), concurrent creates of one
  file truncating the member's own upload, and an authorize-versus-tusd-lock race that lets one PATCH write after a
  cancel (bounded, swept). Found by the `intake-1` pass, 2026-10-12 #milestone:intake #security *(swept 2026-11-30)* Closed by PR #46, #47, and #49 (2026-12-09).
- [x] **#216** The matcher checks one contract three ways. `Tunables.Validate` resolves `Required` and compiles the
  preferred patterns (`internal/engine/matcher/tunables.go:286-297`), `Candidates.Add` resolves `Required` again and
  returns an error (`candidate.go:97-105`), and `distanceForAlbum` recompiles both pattern sets for every candidate
  (`album.go:33-41`), while `ActionFor` assumes validation passed. The twenty penalty keys are bare strings repeated
  across `DefaultTunables`, every component, and `MaxRec`, and `Validate` (`tunables.go:275`) never checks that
  `DistanceWeights` covers them, so a missing or misspelled weight panics mid-score (`distance.go:365`) instead of
  being refused where an operator sees it. Validate and compile once in `NewCandidates(tun) (*Candidates, error)`,
  drop `Add`'s error, and check the weights against one key table. `intake-2`'s match probe is the first production
  caller. Found by `plan-ready`'s architecture read of `internal/engine/matcher` #bug #pipeline #milestone:intake
  (2026-12-07) Closed by PR #48 (2026-12-09).
- [x] **#192** A FLAC chain of more than 1024 metadata blocks is refused as `tags_too_large`, whose wording says a tag
  block is too large. `tagio` returns `ErrTagsTooLarge` for the block count (`internal/engine/tagio/container.go:150-151`)
  and for one oversized tag block alike, and the gate maps both to `tags_too_large`
  (`internal/intake/gate/file.go:189`). Ruled by Geoff on 2026-11-29 ("go with your recommendations"): refuse a chain
  over the block bound as `corrupt`, with no new reject code, since a real album never carries that many blocks. Split
  the block-count error from `ErrTagsTooLarge` and map it in `codeOf`. The gate's accept path is an `auth-data` path,
  so the work gets a failing-first test and a mutation proof. Found by PR #34's review (`engine`) #bug #upload
  #milestone:intake (2026-11-29) *(swept 2026-11-30)* Closed by PR #46 (2026-12-09).
- [x] **#191** A submission event's `bad_extension` reason can show the FLAC-only wording whatever the collection
  admits. `reject.Lookup` and `reject.Of` (`internal/reject/reject.go:160`) always return it, and only
  `BadExtensionFor` names the formats. Ruled by Geoff on 2026-11-28: every render path names the collection's formats,
  which closes the event-reason bypass of `reasonReader` (`internal/intake/service.go:298`). The difference shows once
  a collection admits a second format, so it ships with that work or with `intake-2`, whichever comes first. Found by
  PR #33's review (`server-data`, checklist line 21) #bug #upload #milestone:intake (2026-11-28) *(swept 2026-11-30)* Closed by PR #47 (2026-12-09).
- [x] **#189** A separate-tracks ZIP and a loose upload treat the same MP3 differently. `walkZIP`
  (`internal/intake/gate/zip.go:132`) drops a member outside the allowlist as an extra with an `extras_dropped`
  warning, so an MP3 in a ZIP passes with a warning. A loose MP3 is refused with `bad_extension` by `pathFault`
  (`internal/intake/gate/manifest.go:127-129`). A ZIP holding only MP3s is refused as `no_audio`, though it holds music.
  Ruled by Geoff on 2026-11-28 (his "go with your recommendations"): a recognised music file in a format the allowlist
  doesn't admit is a `bad_extension` refusal in a ZIP too, and `no_audio` means an archive with no music file of any
  known extension. The gate's accept path is an `auth-data` path, so the work gets a failing-first test and a mutation
  proof. Found by PR #33's review (`server-data`, checklist line 100) #bug #upload #milestone:intake (2026-11-28)
  *(swept 2026-11-30)* Closed by PR #46 (2026-12-09).
- [x] **#126** `intake-2` also takes prefix-duplicate names, which still pass the gate
  (`internal/intake/gate/zip.go:126-129`). Finding I2 of `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10;
  I1 and I3 landed (`3cd0a2e8`, `b187adbf`, `18b67e90`, `8adfb380`) #milestone:intake *(swept 2026-11-30)* Closed by PR #46 (2026-12-09).
- [x] **#210** Geoff: does streamer slice 8's TLS listener still ship in 0.8 now that Caddy fronts dubplate on
  orpheus? #98 records the move: "Five setup pieces moved into 0.8 (2026-09-24; re-keyed from "2.0", Geoff,
  2026-09-25): the TLS listener, the Navidrome import (moved after 0.8, Geoff 2026-11-20), arm64 builds, `dubplate
  init`, and `dubplate upgrade`". The streamer spec gives the unit `CAP_NET_BIND_SERVICE` in TLS mode only
  (`docs/specs/2026-09-07-streamer-2-0-design.md:934`), and household-it's Caddy site proxies `127.0.0.1:8080` on
  orpheus. Left open, slice 8 builds a listener the group's host never uses, or drops one a stranger's install needs.
  `queue`'s entry waits on this. Source: the plan-ready spec (`docs/specs/2026-12-07-plan-ready.md`) #question
  #streamer #milestone:queue (2026-12-07)
  *(closed 2026-12-08)*
  Done: Geoff ruled on 2026-12-08 ("I accept all four") that the TLS listener leaves 0.8: the group runs behind
  Caddy on orpheus, so its first user is a stranger's install, and it moves to #98 (packaging) with its
  `CAP_NET_BIND_SERVICE` and certificate leaf. `init` and `upgrade` stay in slice 8 until `queue`'s spec weighs them.
- [x] **#10** provision.sh refuses to run (even `--check`) when `FIREWALL_SSH_CIDRS` is unset, but the SSH allowlist
  was DECLINED 2026-08-31 (no stable workstation IP), so a fresh provision is impossible without setting a variable
  whose policy answer is "unrestricted". Reconcile with a stated decision; do not drive-by edit the guard #onboarding
  *(closed 2026-12-07)*
  Done: duplicate of #205, which deletes `scripts/provision.sh`.
- [x] **#68** provision.sh: compute the allowed CIDRs once at top level so errexit applies. Today an all-blank
  `FIREWALL_SSH_CIDRS` falls through to jq's failure (`ssh_cidrs_json`, `scripts/provision.sh:130`), and `hcloud
  firewall create` may get an empty rules file. A behavior change. Found by the alignment pass, PR #2 #onboarding
  *(closed 2026-12-07)*
  Done: duplicate of #205, which deletes `scripts/provision.sh`.

- [x] **#202** `CLAUDE.md:34-35` says the `dubplate-build` skill's "Gate" section holds the import-graph tests, and PR
  #41 (`new-records`) moved that paragraph's rule into record 0056, so the pointer now leads nowhere. Repoint it at
  the record, or at `.golangci.yml:38-39`, which still enforces the broader rule. Found by `new-records` (PR #41)
  #improvement #infra *(2026-11-30 → 2026-11-30)*
  Done: the skill's "Gate" section names record 0056 and `internal/archtest`, so the `CLAUDE.md` pointer resolves
  (`.claude/skills/dubplate-build/SKILL.md:25-27`, commit `777d861d`).
- [x] **#178** `member list` reads the roster on `cmd.Context()` with no deadline
  (`cmd/dubplate-server/member.go:210`) while it holds the store open in write mode, so a stalled read keeps the write
  handle and the operator's terminal until interrupted; only the open is bounded (`:202`). Bound the read as `add`,
  `remove` and `demote` are, or say why it is exempt. Found by `structure-doctor`'s readers (PR #25) #improvement
  #auth *(2026-11-23 → 2026-11-30)*
  Done: `member list` runs through `withStore`, which bounds the open and the read (`cmd/dubplate-server/member.go:64`,
  commit `516ad49a`).
- [x] **#179** `doctor` prints "disabled" for an integration class whose flag fails to parse
  (`cmd/dubplate-server/doctor.go:123`): `class.Enabled`'s error is dropped, so a malformed value reads as an
  intentional off. Print the refusal, as the other rows do. Found by `structure-doctor`'s readers (PR #25)
  #improvement *(2026-11-23 → 2026-11-30)*
  Done: `integrationStatus` prints "invalid:" with the refusal (`cmd/dubplate-server/doctor.go:219`, commit `a806cf75`).
- [x] **#180** The setting rows echo the raw environment value of any setting
  (`cmd/dubplate-server/doctorrows.go:110-112`, `env %q not checked against the store`), including one marked
  `Sensitive`, which `settingTraits` only labels (`:119`). No registry setting is `Sensitive` today, so nothing leaks
  yet; the first one that is would print its secret to doctor's output and any log of it. Redact the value for a
  `Sensitive` setting. Found by `structure-doctor`'s readers (PR #25) #security *(2026-11-23 → 2026-11-30)*
  Done: a `Sensitive` setting value prints as withheld (`internal/settings/doctor.go:96`, commit `5a406f71`).
- [x] **#182** The unidecode table checks follow symlinks and read without a size cap: `os.Stat` on the state
  directory and leaf (`internal/engine/matcher/unidecode/install.go:65`, `:74`) and `os.ReadFile` of the table
  (`doctor.go:17`, `install.go:90`, `:116`). A leaf that is a symlink passes the owner check against its target, and
  an oversized file is read whole into memory (the wheel download is capped at `fetch.go:39`, the file is not). Use
  `Lstat` and a limited read. Found by `structure-doctor`'s readers (PR #25) #security *(2026-11-23 → 2026-11-30)*
  Done: the table read uses `O_NOFOLLOW` and is capped at `maxTableSize` (`internal/unidecode/install.go:55,91`, commit
  `7fce4cbe`).
- [x] **#183** The backup remote row prints rclone's last stderr line as-is (`internal/backup/doctor.go:165`), and the
  unreachable-remote fallback prints the raw error (`:168`). An rclone error line can carry the remote's URL or an
  account name, and doctor's output is pasted into reports. Print a fixed phrase with the exit status, or scrub the
  line. Found by `structure-doctor`'s readers (PR #25) #security *(2026-11-23 → 2026-11-30)*
  Done: the features probe prints a fixed phrase and the exit code, never stderr (`internal/backup/doctor.go:237`,
  commit `dd44e31a`).
- [x] **#184** Two comments are stale after the health-check move: `openOperatorStore`'s doc says "both verbs"
  (`cmd/dubplate-server/member.go:51-57`) though `add`, `remove`, `demote`, `settings reset` and `list` now open the
  store through it or `withStore`, and `TestDoctorBoundaryProbe_EndToEnd` says "the shell newServeShell builds"
  (`cmd/dubplate-server/doctorrows_test.go:362`) though it calls `newServeShellVia` on a fixture tree. Found by
  `structure-doctor`'s readers (PR #25) #docs *(2026-11-23 → 2026-11-30)*
  Done: the doc says "every operator verb", and the test builds through `newServeShell`
  (`cmd/dubplate-server/member.go:38`).
- [x] **#24** `auth.RunSweep` (`internal/auth/nonce.go:132`) logs a failed sweep's `err.Error()`, which can wrap a
  setting read's text; give it the `SettingError` fixed-reason treatment 6d gave the gate and handlers. Found by the
  6d segment C fold, 2026-10-07 #auth *(closed 2026-11-30)*
  Done: `RunSweep` logs `settingFailureReason` instead of the error text (`internal/auth/nonce.go:84`, commit
  `607a0b58`).
- [x] **#32** `fixture`'s `checkPath` misses a file path that is a directory prefix of another (`a/x.flac` and
  `a/x.flac/y.flac`): `Load` accepts the manifest and `Build` then fails at `MkdirAll`. Refuse it at load. Found by
  slice 2b's architecture read of `fixture`, 2026-10-10 #harness *(closed 2026-11-30)*
  Done: `checkPaths` refuses nested declared paths (`internal/harness/subsonic/fixture/manifest.go:167`, commit
  `0f6a064a`).
- [x] **#161** The `internal/harness/oracle` scaffold (`album_info.go`, `component.go`, `defect_free.go` beside their
  `_derive_test.go` files and three `derive_*.py` shims) was left alone by `engine`. Read the review's finding on it
  before cutting. Found by `engine` (PR #17), 2026-11-17 #harness #arch *(closed 2026-11-30)*
  Done: the oracle scaffold was folded and the drivers share one session (commit `ec1cc288`).
- [x] **#162** `corpus/README.md:42-46` and `:2013` still describe `Case.Extra`, which `engine` removed. Rewrite both
  paragraphs. Found by `engine` (PR #17), 2026-11-17 #harness #docs *(closed 2026-11-30)*
  Done: both `Case.Extra` paragraphs were rewritten (`corpus/README.md:2018`, commit `c2bfccdb`).
- [x] **#16** A username may equal another member's address. The roster refuses a username another row holds
  (`internal/auth/roster.go:465-471`, `ErrDuplicateUsername`), and `usernamePattern` (`:38`) admits `@`, but nothing
  refuses a username equal to another member's address, so an audit row can read as that address. Refuse the collision
  on write and at load, with the `duplicate_principal` code (#48). #security #milestone:playback *(closed 2026-11-30)*
  Done: duplicate of #48.
- [x] **#174** A full backlog sweep is still due: 96 open items carry no sweep stamp. The 2026-11-22 sweep covered the
  20 items that bear on development friction. Run `standards:backlog-sweep` over the rest, oldest first, 40 per run,
  and apply its verdicts. Found by the reshape's scoped sweep #improvement #process *(2026-11-22 → 2026-11-30)*
  Done: this sweep: each of the 123 open items received a verdict, landed 2026-11-30.
- [x] **#195** `configHolders` in `internal/archtest/confighomes_test.go:18` is a hand-kept list of eight packages, so
  a package that declares settings and is missing from it (`internal/ops/admin` today) is never read against record
  0010. Build the list from the tree: every package under `internal/` whose `config.go` imports
  `internal/settings` or `internal/config`. The test then fails for a new package that breaks the rule, and a wrong
  path cannot pass. Found by `harness-shape` (PR #35) #arch #test (2026-11-29): done: the test walks the tree and `ops/admin` is exempt as a package (PR #39, commit `1f277aff`) *(2026-11-29 → 2026-11-30)*
- [x] **#194** Two accepted records cite test files that `harness-shape` (PR #35) moved to `internal/archtest`: record
  0010 at line 28 names `TestConfigurationStaysInConfigFiles` in `internal/settings/layering_test.go`, and record
  0016 at line 39 names `TestSentinelTextIsBare` in `internal/harness/conform/arch_test.go`. Record 0001 forbids
  editing an accepted record's text, so the fix is a superseding record, or the form change the records plan gives the
  15 records (STATUS "Next action" 2). Fold it into that plan's screen. Found by `harness-shape` (PR #35)
  #arch (2026-11-29): done: record 0020 cites the moved `TestConfigurationStaysInConfigFiles` (PR #39, commit `1f277aff`), and record 0039 cites `internal/archtest/source_test.go` for 0016's rule (PR #40, commit `faff7831`) *(2026-11-29 → 2026-11-30)*
- [x] **#185** Fail on a new test-only export: the `deadcode` leg fails on a finding outside its exclusion file.
  Source: Geoff, 2026-11-23 #improvement #gate: done: commit `360712b4` (the architecture cleanup, task 10)
  *(2026-11-23 → 2026-11-30)*
- [x] **#77** `api request admitted` is logged before the method and path checks, so an unknown operation logs as
  admitted. Take it in a log pass. From PR #4, 2026-10-12 #ops: done: `internal/ops/opshttp/opshttp.go:215-217` (`cleanup-ops`) *(2026-11-23)*
- [x] **#121** The ops seam, residue after `cleanup-ops`: the admit order, the four removed operations, and the audit
  actor landed. Still open: the merge of the mount and the handler beyond the order, `Code` as the `errors.Is`
  target, and O5's merge of the actor types. Findings O1, O4, and O5,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #ops #arch: duplicate of the 2026-11-23 architecture read's findings in `docs/specs/2026-11-23-architecture-cleanup/server-access.md` (`internal/ops/ops.go:1`, `internal/ops/opshttp/authorize.go:19`) and task 1's `Actor` merge *(2026-11-23)*
- [x] **#123** `auth` and `serve` trims, residue after `cleanup-ops` and the health-check move: `statusCapture` and the
  job runner's backup hook are gone. Still open: surface ahead of a caller, the doubled request check, hand-rolled
  stdlib, and the rest of the smaller items. Findings O3, O8, O9, and O14,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch: duplicate of the 2026-11-23 architecture read's `auth` and `serve` findings in `docs/specs/2026-11-23-architecture-cleanup/server-access.md` *(2026-11-23)*
- [x] **#140** Doctor still prints "disabled (arrives at rung %d)" for a reserved class (`cmd/dubplate-server/doctor.go:88`, asserted at `doctor_test.go:163`), the phrase `cleanup-store` took out of the config refusal text. Reword both. Found by `cleanup-store` (PR #14) #improvement: duplicate of the 2026-11-23 architecture read's "Rung" in operator output finding (`cmd/dubplate-server/doctor.go:71`), in `docs/specs/2026-11-23-architecture-cleanup/server-boundaries.md` *(2026-11-23)*
- [x] **#160** `internal/harness/conform/arch_test.go` holds the layering tests for the engine, the server, and the
  harness in one file. Split it by what each test guards. Left alone by `engine` (PR #17), 2026-11-17 #arch #test: duplicate of the 2026-11-23 architecture read's "Import rules enforced six ways" finding (`internal/harness/conform/arch_test.go:1`), in `docs/specs/2026-11-23-architecture-cleanup/harness-shape.md` *(2026-11-23)*
- [x] **#165** The `matcher` read's larger findings, left for a pass that touches the matcher's API: a typed `Consensus`
  struct in place of the likelies map, a typed option for the tunables that still take strings, deleting
  `QuietImportTunables` (test callers only), and unexporting `SDPatternsNoBracketDiscount`. Found by `engine`
  (PR #17), 2026-11-17 #arch: duplicate of the 2026-11-23 architecture read's `matcher` findings (`likelies.go:45`, `tunables.go:336`, `tunables.go:358`), in `docs/specs/2026-11-23-architecture-cleanup/engine.md` *(2026-11-23)*
- [x] **#167** The `musicbrainz` second read (`sound with nits`): thirteen wire types (`Alias`, `CreditPart`, `Artist`,
  `ReleaseEvent`, `Area`, `LabelInfo`, `Label`, `ReleaseGroup`, `Medium`, `Track`, `Recording`, `Relation`,
  `RelationTarget`) are exported though nothing outside the package names them, and `AlbumSearch.Query` and `.Limit`
  have no outside reader. `buildTrack` searches the aliases twice, `credit.go` inlines `keyWithPreferredAlias`, and
  the `credits` struct only carries an artist id. `AlbumForID` repeats its fetch-then-translate pair, and the
  `retryAfter == ""` branch is redundant. `doc.go`'s third paragraph and several rebuttal paragraphs describe test
  process, not behavior, and the comment density reads 0.68 against `net/http/cookiejar`'s 0.35. Found by `engine`
  (PR #17), 2026-11-17 #arch: duplicate of the 2026-11-23 architecture read's `musicbrainz` findings (`release.go:42`, `query.go:45`, `release.go:15`), in `docs/specs/2026-11-23-architecture-cleanup/engine.md` *(2026-11-23)*
- [x] **#181** A job handle's length and parse are restated: `handleLen` (`internal/ops/ops.go:94`) copies the length `internal/id` now owns, and `parseID` parses twice, through `ops.ParseHandle` and again with `id.Parse` (`internal/ops/local/jobs.go:373-376`). If `id`'s length changes, the refusal message names the old one. Have `ParseHandle` return the parsed id, or drop `handleLen`. Found by `structure-doctor`'s readers (PR #25) #improvement #arch (2026-11-23): duplicate of the wire-contract task's done item 5 (`parseID` and `handleOf` go), `docs/specs/2026-11-23-architecture-cleanup.md` *(2026-11-23)*
- [x] **#173** Restart the `structure` milestone's third piece, `structure-doctor`: write a spec under
  `building-from-specs`, scoped from `structure-doctor-planner-prompt.txt` in
  `~/Projects/initiatives/dubplate-server/plans/2026-11-17-structure/`. The spec carries #123, #124, #143,
  #144, #147, and #156, less any the reshape's task 3 closes first. Paused 2026-11-20 and resumed only under
  `building-from-specs`. #improvement #arch #milestone:structure (2026-11-22) *(swept 2026-11-22)* *(2026-11-22 → 2026-11-23)*
- [x] **#172** Three comments (one in a test) still name `cmd/dubplate-server/auth.go` as the home of the auth settings, which moved to `internal/auth/config.go` in `structure-keys` (PR #19): `internal/config/config.go:12`, `internal/config/keys.go:68`, and `internal/config/keys_test.go:41`. `internal/notify/notify.go:119`'s "(auth.go)" is go-mail's file and stays. #docs (2026-11-20) *(swept 2026-11-22)* *(2026-11-20 → 2026-11-23)*
- [x] **#147** One copy of a value parser is left from #118's normalizer copies: `adminAddress` (`cmd/dubplate-server/store.go:299`), `doctor`'s parse of `DUBPLATE_ADMIN_EMAIL`, repeats the `mail.ParseAddress` and lowercase step the config load runs. It reads the one parse instead. Found by `cleanup-store`'s whole-branch review (PR #14) #arch #config *(swept 2026-11-20)* *(2026-11-16 → 2026-11-23)*
- [x] **#144** Both serve-backed doctor probe tests (`cmd/dubplate-server/doctorprobe_test.go:398` and `:754`) drain `served` in the poll loop's early-exit case, so the cleanup's `<-served` blocks forever after that `Fatalf` (seen when the web build is missing). Record the received error and skip the cleanup read. Found by `cleanup-store`'s T7 (PR #14) #bug #test *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] **#143** `TestDoctorBoundaryProbe_TrustedLoopbackEndToEnd` failed once in CI and passed on rerun: `freePort` (`cmd/dubplate-server/doctorprobe_test.go:359`) reserves a port then releases it, so the route answered 200 before the store existed and `denyUnidecodeNetwork` fired. Hold the listener or retry on bind. Found by `cleanup-store` (PR #14) #bug #test *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] **#175** Take certifi 2026.10.23 in `tools/venv/requirements.txt` (pinned 2026.7.22). Dependabot alert #1 (critical, 2026-11-23): the pinned certifi bundles emSign root CAs whose intermediate keys are compromised, first patched in 2026.10.18. TLS roots only, so it needs no `make derive`. Split from #132 by the 2026-11-22 sweep #security #infra (2026-11-22) *(2026-11-22 → 2026-11-23)*
- [x] **#133** `TestBusyTimeout` (`internal/store/conn_test.go:364,385`) failed once on a GitHub runner (run 43815685425, head `dd52636`, whose tree equals the green run on `2b9672a`): both subtests got `database is locked (5) (SQLITE_BUSY)` at `BeginTx`. It is timing-dependent and now gates every PR, so it can turn the check red with no code change. Make it wait on a signal, not a clock. Found by `cleanup-ci` (PR #12) #bug #store (2026-11-16) *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] **#129** Take `modernc.org/sqlite` v1.62.0 (held at v1.60.1 with `modernc.org/libc` v1.77.1). `TestUpdateDeadline/shorter_than_the_busy_timeout_waits_the_busy_timeout` fails on every run at `internal/store/write_test.go:601,605` ("operation returned before the 400ms deadline"; "update: begin write: context deadline exceeded, want ErrBusy"): v1.61.0 stops a statement waiting under `busy_timeout` once its context is done and returns the context's error, which reverses the premise of the test's "Measured: SQLite's busy handler does not stop for the driver's interrupt" comment (v1.61.1 does the same for `Tx.Commit`). The bump rewrites that subtest for the new contract, checks what `Update` maps a deadline hit while waiting on a lock to, and takes v1.62.1 (2026-11-13) with the `modernc.org/libc` pin its `go.mod` names. Found by the `cleanup-ci` dependency sweep #bug #infra (2026-11-16) *(swept 2026-11-22)* *(2026-11-16 → 2026-11-23)*
- [x] **#105** Add `run: allow-serial-runners: true` to `.golangci.yml`: golangci-lint 2.15.0 exits with an error when another run holds its lock, so two worktrees' gates linting at once fail instead of waiting. The rest of the old item landed in PR #13. Finding G8, `docs/research/2026-11-10-whole-repo-review.md` #gate *(swept 2026-11-22)* *(2026-11-10 → 2026-11-23)*
- [x] **#154** `npm run check --prefix web` fails in a fresh worktree with `File '$app/tsconfig' not found` until `make web-build` generates `.svelte-kit`: have the worktree setup run `svelte-kit sync` or say so in the adapter. Found by `cleanup-web`'s T4 subagent (PR #15) #improvement #gate (2026-11-16) *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] **#136** Three gate texts outside `cleanup-gate`'s files still describe the old gate: `docs/standing-rules.md:55` and `:105` name `make check` (the gate now splits `make web-build` and `make web`), the adapter's fast-lane paragraph (`.claude/skills/dubplate-pass/SKILL.md:194`) sends a path under `scripts/checks/` to the full form though `check.sh` no longer has that row, and `web/scripts/gates/ai-tells.ts:3` cites cairn's `scripts/checks/` path without saying it is another repo's. Reword each. Found by `cleanup-gate` (PR #13) #improvement #gate (2026-11-16) *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] **#128** Trim `CLAUDE.md` (13,705 bytes): every session loads the whole file, and the workstation pilots set a size budget for it #improvement #infra #initiative:workstation-refinement (2026-11-11) *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] **#108** Adapter and process changes: G14, G15, and G19 were `cleanup-ci`'s. G18, the settings
  allow rules for mandated commands, rides the round's close packet. G16 and G17 stay with `workstation-refinement`
  (`#initiative:workstation-refinement`). Findings G14 to G19, `docs/research/2026-11-10-whole-repo-review.md`,
  2026-11-10 #process *(done: G14, G15, and G19 landed in `cleanup-ci`; closed by the reshape sweep, 2026-11-22)*
- [x] **#157** The `dubplate-pass` `auth-data` path map omits `internal/ops/**`, which holds the `/api/v1` authorization
  layer (`opshttp`) and the admin seam that writes roster audits, so a pass touching only that tree is not classed
  `auth-data`. Found by the `cleanup-ops` whole-branch review, 2026-11-16 #arch #process *(swept 2026-11-20)* *(closed by the dubplate reshape, task 2, 2026-11-22)*
- [x] **#138** `doctor.lookupEnviron` is a one-line delegate to `config.Lookup`: inline it at its callers. Found by `cleanup-store` (PR #14) #arch *(closed by pass structure-keys, PR #19, 2026-11-20)*
- [x] **#139** `Registry.Superseded` has no production caller, only three tests (`cmd/dubplate-server/intake_test.go:67`, `templatekeys_test.go:95`, `internal/config/registry_test.go:70`): remove it or name the caller that needs it. Found by `cleanup-store` (PR #14) #arch #config *(closed by pass structure-keys, PR #19, 2026-11-20)*
- [x] **#110** Delete the MusicBrainz limiter, which has no caller and a spacing bug, until a rung meters. Finding E2,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine, 2026-11-17, PR #17)*
- [x] **#111** tagio: state the 69 fields once, and drop the registry that dispatches over one format. Findings E1 and E5,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine, 2026-11-17, PR #17)*
- [x] **#112** matcher: straight-line distance functions in place of one component per file, typed tunables, the
  unexported surface, and strdist's regex cache. Findings E3, E4, E6, and E7,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine, 2026-11-17, PR #17; the
  typed `Consensus` and option types are filed as new items)*
- [x] **#113** musicbrainz and unidecode leftovers, with the retried cancelled context and the uncapped response body.
  Findings E8 and E9, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(closed by pass engine,
  2026-11-17, PR #17)*
- [x] **#114** Harness trims and the latent pattern-table grading bug; takes #30, #33, and #35 with it. Findings E10 and
  E11, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #harness #arch *(closed by pass engine,
  2026-11-17, PR #17)*
- [x] **#115** Engine and harness tests that restate or cannot fail, and comments that cite passes and rulings. Findings
  E12 and E13, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #test *(closed by pass engine,
  2026-11-17, PR #17: the citation leg gates)*
- [x] **#59** Run `make derive` once before the first pass that depends on the matcher or the beets oracle (expected:
  `pipeline`), and expect no diff. Carried from the alignment pass, 2026-10-11 #harness *(closed by pass engine,
  2026-11-17, PR #17: `make derive` passes with no diff)*
- [x] **#19** The add-member hint text uses `opacity-70` on `base-content`
  (`web/src/routes/members/+page.svelte:323`, and the roster line at `:252`), a contrast the theme gate does not
  measure. Measure it or use a token with a gated pair. Found by the navidrome-removal close, 2026-10-06
  #web *(closed by pass cleanup-web, 2026-11-16: the class is gone, the text takes `base-content`)* (commit 3915b94)
- [x] **#6** Verify the carried SELinux one-time check on the state dir at first deploy. done: `docs/HISTORY.md:8357-8360`
  records the check as Enforcing with the right labels *(2026-11-16)*
- [x] **#56** The `id3-tags` reject copy must name a working strip method: duplicate of #83 *(2026-11-16)*
- [x] **#36** `web/scripts/gates/root-absolute.ts` second `srcset` pattern flags a base64 data URI: duplicate of #57
  *(2026-11-16)*
- [x] **#5** provision.sh: `ssh_cidrs_json` exits only its substitution subshell on malformed input: duplicate of #68
  *(2026-11-16)*
- [x] **#61** Before the 0.8 release, recheck TypeScript 7: duplicate of #130 *(2026-11-16)*
- [x] **#122** `AddMember` re-reads the member after the commit, so a failed read answered 500 for a committed add. Finding
  O6, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #bug #auth *(2026-11-16, PR #16)*
- [x] **#119** Store and config tests that cannot fail, and `config`'s process comments. Findings S13 and S14,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #test *(2026-11-16, PR #14)*
- [x] **#118** config: one per-kind parser and one exported lookup, `Floor` and `Ceiling` on `Threshold`, and a typed
  `KeyError`. Takes #78's normalizer copies. Findings S8 to S10, `docs/research/2026-11-10-whole-repo-review.md`,
  2026-11-10 #config #arch *(2026-11-16, PR #14)*
- [x] **#117** Store, backup, and settings seams: one pruner, one restore intent, a narrower `Inspect`, two lock entry
  points, one atomic write, the unused exports, and `%w` in refusals. Findings S2, S4 to S7, S11, and S12,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #arch *(2026-11-16, PR #14)*
- [x] **#116** A `--from-file` restore never fsyncs `staging/`, so a power cut can leave a store that refuses every open;
  give the restore session one seal step. Findings S1 and S3, `docs/research/2026-11-10-whole-repo-review.md`,
  2026-11-10 #bug #store *(2026-11-16, PR #14)*
- [x] **#26** The 6d architecture reads' settings accessor held its mutex across a database read (`internal/settings/accessor.go`), and doctor's comment said every refusal `validateMagicLinkSource` returns is keyed while `validateSMTPPort` returned plain errors. The accessor reads the row outside the lock, and every refusal is a `config.KeyError` with the comment gone, so the rest of #26 is closed by #117 and #118. Source: `docs/research/2026-10-07-6d-architecture-reads.md`, "To file". 2026-10-07 #arch *(2026-11-16, PR #14)*
- [x] **#134** `scripts/check.sh` lines 113-122 still say `CHECK_CITATIONS` flips to fail "at the comment-cleanup task" and `CHECK_EXPORTED_UNUSED` flips once dead surfaces clear. `docs/standing-rules.md` now says the citation leg gates in round `engine` and the exported-unused leg stays a warning. Reword the header to match. Found by `cleanup-ci`'s review (PR #12) #improvement #gate (2026-11-16) *(2026-11-16, PR #13)*
- [x] **#34** A scoped run that skips the rendered leg launches no browser and could take the light lane, but the lane
  is chosen before `check.sh` classifies the change, so it queues on the heavy lane. Found by the gate scope pass,
  2026-10-10 #gate *(2026-11-16, PR #13)*
- [x] **#67** The gate's process-citation leg misses `R-6c` patterns (staged legs 317/127). Carried from the alignment
  pass, 2026-10-11 #gate *(2026-11-16, PR #13)*
- [x] **#69** `scripts/check.sh` still says "boundary gate", a retired term. Found by the alignment pass, PR #2 #gate *(2026-11-16, PR #13)*
- [x] **#104** Cut the gate's run time: per-leg timing first, then the rendered matrix, gitleaks over ignored trees, the
  web build on a scoped run, the lane choice (with #34), and Vale under scope. Findings G1 to G6,
  `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #gate *(2026-11-16, PR #13)*
- [x] **#97** PR test CI. A workflow runs `bash scripts/check.sh` on every `pull_request`
  (`.github/workflows/check.yml`) #gate #initiative:dubplate-server *(2026-11-15, PR #12)*
- [x] **#70** `docs/standing-rules.md` "Gate legs" named old rung ids and said two legs gate at a comment-cleanup task;
  it now names who holds each duty #gate *(2026-11-15, PR #12)*
- [x] **#127** The re-plan sitting, for Geoff's rulings before `pipeline` is planned: replace rung 10's beets migrator
  with a folder-admit verb, run streamer slices 3 and 5 first with a private deploy, and the three scope candidates
  for after 0.8. Findings P1 to P3, `docs/research/2026-11-10-whole-repo-review.md`, 2026-11-10 #plan: closed
  2026-11-15: answered by Geoff's rulings of 2026-11-15 (the folder-admit command replaces the migrator, no private
  deploy, the three candidates sit after 0.8)
- [x] **#7** Create the Navidrome group accounts (owed; per-contributor intake is the uploader's job, but listeners still
  need logins) #onboarding: closed 2026-11-10: Navidrome is retired, and members sign in through dubplate
- [x] **#3** Fix STATUS/runbook wording: musicbox-navidrome was called a "pull" check; KV shows all four checks are push
  (the box's navidrome-check timer drives it) #infra: closed 2026-11-10: the musicbox checks and Navidrome are retired
- [x] **#102** Fix the three errcheck findings golangci-lint 2.15.0 raises on a bare `<-exited` receive:
  `cmd/dubplate-server/backup_test.go:904`, `internal/ops/local/process_test.go:149`, and
  `internal/ops/opshttp/contract_test.go:949`. They fail `make lint` in `scripts/gate.sh` on a
  branch that touches no Go file (found 2026-10-17): each receive now logs the killed child's expected exit error instead of dropping it, 2026-10-17 #infra #initiative:approval-packets
- [x] **#55** The first migration after `0005` carried R-6d4's keep limit and joined the older-store table map: `0006`
  adds its tables to `olderstore_test.go`'s map and an undo list for the column and index; R-6d4's keep limit stands as
  6d recorded it, since no measured case asks to change `ServeOptions.Keep`, closed by `intake-1` (T4), 2026-10-12
  #store #rung:intake
- [x] **#71** The rung 7 spec's 7c cited HISTORY line 898 for the 5c-iv handoff: repointed to #57, closed by `intake-1`
  (T13), 2026-10-12 #rung:intake
- [x] **#12** `member add --help` now marks `--name` and `--username` "(required)": closed by the `admin-api-1` pass
  (T7), 2026-10-11 #security
- [x] **#17** The members page maps every add refusal detail, `invalid_address` included, to its field for the invalid
  state and the focus (`FIELD_FOR_DETAIL`): `admin-api-1` T9, 2026-10-11 #web
- [x] **#21** `deck-coverage.ts` reads its one Go outcome source and checks only that the parse is non-empty and names
  `signed_out`, with no exact count: `admin-api-1` T11, 2026-10-11 #web
- [x] **#23** The roster API is retired and the pages read `/api/v1`'s JSON refusals first, so a 403 no longer shows the
  cross-site copy: `admin-api-1` T9 and T11, 2026-10-11 #web
- [x] **#25** The seed rule wraps the parse error, never a nil `Validate`: `admin-api-1` T4, 2026-10-11 #config
- [x] **#51** The admin write path: the last-admin guard, removal with the epoch bump and demotion on the actor's
  `UserID`, and `settings reset` for an admin row that refuses `serve`'s start: `admin-api-1` T3 to T8, 2026-10-11
  #auth
- [x] **#53** The roster line's blank-username conditionals, the unreachable `duplicate_principal` mapping, and the
  fixture-roster comments are gone with the roster API: `admin-api-1` T9 and T11, 2026-10-11 #web
- [x] **#1** Write the Go-rewrite retrospective: closed under lean ruling 8: history is git and PR bodies, 2026-10-11
  #infra
- [x] **#11** Resolve the docker compose leg's `command -v docker` skip: retired with the leg
  itself (`d1e93e9` removed the compose leg from `scripts/check.sh`), 2026-10-05 #infra
- [x] **#29** The session credential scan treated every string leaf holding `?` as a URL query: it now splits the leaf
  on `?`, `&` and `;`, reads only `key=value` fields, and refuses nothing for prose (`be9abf5`), 2026-10-10 #harness
- [x] **#22** `harness capture` overwrote an existing case with no existence check: capture and synth now share one
  overwrite guard (`e561c32`, slice 2b Task 1), 2026-10-10 #harness
- [x] **#27** `check.sh --scope-changed` ran the rendered leg for a harness-only change: the conform and rendered scopes
  are derived apart (`e561c32`, slice 2b Task 1), 2026-10-10 #gate
- [x] **#131** Take `@types/node` 26.6.6: landed in the structure round's sweep, Geoff's ruling of 2026-11-20, 2026-11-16 #infra *(closed by pass structure-base, 2026-11-20)*
