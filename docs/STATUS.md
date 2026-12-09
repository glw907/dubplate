# dubplate status

## Current state
The reshape is done (PRs #20 to #22, spec
`~/Projects/initiatives/cairn-dubplate-reshape/specs/2026-11-22-dubplate-reshape.md`): `govulncheck`, fuzz targets,
the race detector in CI, Dependabot, secret scanning, and push protection. Milestone `engine` (PR #17) is done, and
the citation leg of `scripts/check.sh` gates. Nothing a member or an operator sees changed.

The structure and cleanup work merged as PRs #18, #19, and #24 to #27; git history and those PR bodies hold the
detail. Each setting lives in the package that reads it, the health checks sit in the packages that know each fact,
and 60 decision records in `docs/decisions/` (41 accepted) hold the binding rules, each in the one form `scripts/check-records.sh` checks. The gate runs dupl, gocognit, forbidigo,
`deadcode -test`, a 200-line limit on `CLAUDE.md`, and a status check on each record. Only `commitVerdict` and
`walkZIP` keep a gocognit exclusion.

`intake-1` is the last product work on master. A passing album waits in `matching` with no exit until
`intake-2`'s match probe lands. The run order is in BACKLOG, "Milestones". The 2026-11-30 sweep (PR #43) placed every
open item, and `check-backlog` prints ok.

The retired `musicbox` server is gone: Hetzner lists only `orpheus` and `ward` (2026-12-07). dubplate 0.8 runs on
orpheus, the household's shared server, whose host contract household-it's `roles/dubplate-host/` lays down
(Geoff, 2026-12-07). dubplate has no unit there yet. The 0.8 library comes from pavilion's `~/Music` ("The music
comes from this workstation."), and the pavilion Navidrome, a stopgap, retires once dubplate launches.

## Next action
1. `intake`'s server half is approved (`docs/specs/2026-12-08-intake-server.md`, Geoff, 2026-12-08). Tasks
   `probe-pace`, `gate-fixes`, and `intake-hardening` launch together; `probe-states` launches once `probe-pace`
   merges. Geoff merges in the order `gate-fixes`, `intake-hardening`, `probe-pace`, since `probe-states` and
   `intake-hardening` both edit `internal/intake/service.go`.
2. Launch prompt: Geoff starts a session from the main checkout with `claude-as chain` and arms
   `/loop 15m Run one chain tick for docs/specs/2026-12-08-intake-server.md, by building-from-specs "Chains".`
3. `intake`'s web half (the uploader page, the copy, #57, #58, #83, #85) waits for a daytime brainstorm with UI
   prototyping. #135 lands in the daytime, after a count of the Go comments the Vale grammar would flag.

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
