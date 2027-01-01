# dubplate status

## Current state
Milestones `engine`, `intake`, `catalog`, and `playback` are on master: members upload albums, the server checks and
admits them, and a music app signs in and plays. Specs `docs/specs/2026-12-19-member-state.md`,
`docs/specs/2026-12-21-launch-hardening.md`, and `docs/specs/2026-12-15-launch-groundwork.md` are fully merged.

`docs/decisions/` holds the binding rules, each in the one form `scripts/check-records.sh` checks. A pull request that
changes only `docs/` (not `docs/decisions/`), `BACKLOG.md`, or `IDEAS.md` skips CI, and its body quotes the local gate.

dubplate 0.8 runs on orpheus, the household's shared server, whose host contract household-it's `roles/dubplate-host/`
lays down (Geoff, 2026-12-07). `scripts/deploy.sh` aims at orpheus and installs the units, but no deploy has run. The
0.8 library comes from pavilion's `~/Music` ("The music comes from this workstation."), and the pavilion Navidrome, a
stopgap, retires once dubplate launches.

- The chain of `docs/specs/2026-12-25-shared-look.md` is done: all 9 tasks merged by 2026-12-28.
- The chain of `docs/specs/2026-12-21-decision-queue.md` is done: all 15 tasks merged by 2026-12-29.
- The chain of `docs/specs/2026-12-29-music-safety.md` is done: all 7 tasks merged by 2026-12-30.
- The chain of `docs/specs/2026-12-28-queue-pages.md` is done: all 13 tasks merged by 2026-12-31.

## Next action
1. The chain of `docs/specs/2026-12-31-operator-backups.md`, 9 tasks, approved 2026-12-31, runs in the tab
   `operator-backups-chain`. Its last task, `sign-out-record`, waited on the queue pages spec, now done. Its launch
   prompt, for a restart:
   ``Start the chain for docs/specs/2026-12-31-operator-backups.md by building-from-specs "Chains": run the launch checks and the usage read, under 85 percent of the weekly usage, then arm `/loop 15m Run one chain tick for docs/specs/2026-12-31-operator-backups.md, by building-from-specs "Chains".` ``
   Slice 8 of `queue` (setup and upgrades) and smart playlists have no spec.
2. `docs/specs/2026-12-31-kinds-and-genres.md`, 16 tasks for album kinds, genres and styles, and dates, was approved
   2027-01-01, and its chain may run beside the first. Three tasks can start now. Eight wait until `internal/backup`
   is off master, and the five for the Genres page wait until the operator-backups chain is closed. Its start prompt:
   ``Start the chain for docs/specs/2026-12-31-kinds-and-genres.md by building-from-specs "Chains": run the launch checks and the usage read, under 85 percent of the weekly usage, then arm `/loop 15m Run one chain tick for docs/specs/2026-12-31-kinds-and-genres.md, by building-from-specs "Chains".` ``
3. The rest of milestone `library` is three specs, in order: the per-library model (#334), once the operator-backups
   chain is done, then library pages, then playlists. The mockup is in `docs/research/2026-12-24-library-mockup/`.
   `README.md` says how a spec uses it, `PAGES.md` lists every page and state, and `SPEC-NOTES.md` holds Geoff's
   rulings and the specs and record they change. The album page lists the artist's website first, then stores by what
   they pay the artist, with buyers beside each. Pickup prompt: `Start the per-library model brainstorm from BACKLOG #334 and docs/research/2026-12-24-library-mockup/README.md.`
4. The workstation's Claude sign-in lasts until 2027-01-25; `claude auth login` renews it, and a chain that runs past it
   stops.
5. Launch-hardening's findings are unfiled and its landed items unclosed. BACKLOG #390 lands before `launch`.
6. Supporters, buy links, the artist's website, and each member's mark belong to `library` (#332). A fuller copy of an
   incomplete album waits for `queue`'s replace decision.
7. At `launch`, Geoff enters the Discogs token on "Covers and photos"; no template row or shell step carries it.
8. A full backlog sweep is due (`check-backlog --due`); findings #223 to #327 stay unplaced until it runs.

## Open decisions
- The repo is public on GitHub and stays so (Geoff, 2026-11-10). Open under it: BACKLOG #96's question of whether
  the Unidecode-derived table in git history needs a lawyer's reading or a history rewrite.
- R-6d21 overrides the settings-home rule that the server never reads its environment. Geoff may reopen it;
  nothing waits on it.
- The 0.8 and 0.9 launches are FLAC-only. Whether the group needs a non-FLAC format sooner is still open.
- The shell exports one `DUBPLATE_*` name since 2026-12-06; the gate still unsets them all (BACKLOG #176).
- One Run-D.M.C. frame (`commons:139197098`) and five maybes wait in `photos/.candidates/` for Geoff's call.
- TypeScript 7.0.2 and `@types/node` 26.6.x are majors held for Geoff (BACKLOG #130).
- Geoff accepted on 2026-11-22 that a write under lock contention ends at its deadline on the new driver (#129).
