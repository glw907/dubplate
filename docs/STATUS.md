# dubplate status

## Current state
The reshape is done (PRs #20 to #22, spec
`~/Projects/initiatives/cairn-dubplate-reshape/specs/2026-11-22-dubplate-reshape.md`): `govulncheck`, fuzz targets,
the race detector in CI, Dependabot, secret scanning, and push protection. Milestone `engine` (PR #17) is done, and
the citation leg of `scripts/check.sh` gates. Nothing a member or an operator sees changed.

The structure and cleanup work merged as PRs #18, #19, and #24 to #27; git history and those PR bodies hold the
detail. Each setting lives in the package that reads it, the health checks sit in the packages that know each fact,
and 15 decision records in `docs/decisions/` hold the binding rules. The gate runs dupl, gocognit, forbidigo,
`deadcode -test`, a 200-line limit on `CLAUDE.md`, and a status check on each record. Only `commitVerdict` and
`walkZIP` keep a gocognit exclusion.

`intake-1` is the last product work on master. A passing album waits in `matching` with no exit until
`intake-2`'s match probe lands. The run order is in BACKLOG, "Milestones to 0.8". Work still to do sits in BACKLOG
under its `#milestone:<name>` tag.

The box is unchanged: the dubplate-server binary `d1e93e9`, the serve unit installed and disabled, the `auth`,
`roster`, and `unidecode` leaves, one admin member, and `/srv/music/library` (6.6 GB).

## Next action
1. Restart the architecture cleanup chain (`docs/specs/2026-11-23-architecture-cleanup.md`, approved by Geoff on
   2026-11-23, serial amendment 2026-11-28). Four of ten tasks are merged: `vocabulary` (#28), `wire-contract`
   (#29), `server-boundaries` (#30), and `server-access` (#32; #31 is closed). Six remain, in merge order:
   `server-data`, `engine`, `harness-shape`, `harness-corpus`, `harness-subsonic`, and `web`. The process
   changes it waited on have merged, so `server-data` launches next. No agent worktree is left, and
   `claude-worktree-busy` exits 0 here. Check `df -h /tmp` before the start: the gate's `go test` leg once
   failed on a full tmpfs.
2. After `web` merges and before `intake-2` starts, write the records plan: a spec that brings dubplate's built
   choices into `docs/decisions/` by building-from-specs `references/planning-a-system.md`. It screens the
   choices the cleanup leaves, brings the 15 existing records into the form `references/repo-files.md`
   "Decision records" gives, and goes to Geoff for approval.
3. `intake-2` takes #159 after the records plan is approved. PR #25 lists findings its readers left unbuilt
   under `## For Geoff`, not yet filed in BACKLOG.

Before any deploy that carries `cleanup-store`, check read-only that the box store holds no restore-intent record (#148).

## Open decisions
- The repo is public on GitHub and stays so (Geoff, 2026-11-10). Open under it: BACKLOG #96's question of whether
  the Unidecode-derived table in git history needs a lawyer's reading or a history rewrite.
- `intake-2`'s first task is the three rulings of #92.
- R-6d21 overrides the settings-home rule that the server never reads its environment. Geoff may reopen it;
  nothing waits on it.
- The 0.8 and 0.9 launches are FLAC-only. Whether the group needs a non-FLAC format sooner is still open.
- The gate unsets the workstation's 16 `DUBPLATE_*` exports; a bare `go test` still passes them (BACKLOG #176).
- One Run-D.M.C. frame (`commons:139197098`) and five maybes wait in `photos/.candidates/` for Geoff's call.
- TypeScript 7.0.2 and `@types/node` 26.6.x are majors held for Geoff (BACKLOG #130).
- Geoff accepted on 2026-11-22 that a write under lock contention ends at its deadline on the new driver (#129).

## Launch prompt
In Geoff's session in `~/Projects/dubplate`, on Sonnet at medium in auto mode, run the launch checks and the usage
read by building-from-specs "Chains", then arm
`/loop 15m Run one chain tick for ~/Projects/dubplate/docs/specs/2026-11-23-architecture-cleanup.md, by building-from-specs "Chains".`
