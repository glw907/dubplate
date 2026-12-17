# dubplate status

## Current state
The reshape is done (PRs #20 to #22, spec
`~/Projects/initiatives/cairn-dubplate-reshape/specs/2026-11-22-dubplate-reshape.md`): `govulncheck`, fuzz targets,
the race detector in CI, Dependabot, secret scanning, and push protection. Milestone `engine` (PR #17) is done, and
the citation leg of `scripts/check.sh` gates. Nothing a member or an operator sees changed.

The structure and cleanup work merged as PRs #18, #19, and #24 to #27; git history and those PR bodies hold the
detail. Each setting lives in the package that reads it, the health checks sit in the packages that know each fact,
and 71 decision records in `docs/decisions/` (52 accepted) hold the binding rules, each in the one form `scripts/check-records.sh` checks. The gate runs dupl, gocognit, forbidigo,
`deadcode -test`, a 200-line limit on `CLAUDE.md`, and a status check on each record. Only `commitVerdict` and
`walkZIP` keep a gocognit exclusion.

`intake`'s server half (PRs #46 to #49) and its web half are on master. The web half, with artist photos and album
covers (#187), is the spec `docs/specs/2026-12-09-intake-web-and-pictures.md`: all 24 tasks merged between
2026-12-10 and 2026-12-13 (PRs #52 to #80). Master has the uploader pages ("Add music": sending, verdicts, album
pictures), "Covers and photos" with its source order, the setup pages for Discogs and Spotify, the picture store and
its backup, the four picture sources, the retry walk, and the 2026-12 dependency sweep. The design is in
`docs/research/2026-12-09-uploader-mockup/` (`COMPOSITION.md` and `controls.html` rule every surface). Every list
numeral takes the `list-number` utility, and `web/scripts/gates/list-numerals.ts` fails one that hand-rolls its own.
Geoff's uploader sitting closed `intake` (2026-12-14, PRs #89 to #92). Record 0071 sets who acts in member-facing
copy, and the production site name is "Wright Family". A pull request that changes only `docs/` (not
`docs/decisions/`), `BACKLOG.md`, or `IDEAS.md` skips CI, and its body quotes the local gate.

The retired `musicbox` server is gone: Hetzner lists only `orpheus` and `ward` (2026-12-07). dubplate 0.8 runs on
orpheus, the household's shared server, whose host contract household-it's `roles/dubplate-host/` lays down
(Geoff, 2026-12-07). `scripts/deploy.sh` aims at orpheus and installs the units, but no deploy has run. The 0.8 library comes from pavilion's `~/Music` ("The music
comes from this workstation."), and the pavilion Navidrome, a stopgap, retires once dubplate launches.

## Next action
1. Milestone `catalog` is the next chain: spec `docs/specs/2026-12-14-catalog.md`, approved by Geoff on 2026-12-14,
   with its evidence and proposed records 0072 to 0081 in `docs/research/2026-12-14-catalog.md`. Nine of its 17
   tasks are merged (PRs #93 to #101). The chain runs in the `catalog-chain` tab, started 2026-12-16, and every merge
   is Geoff's. The chain runs on pavilion,
   whose `~/Music` three tasks read. Launch prompt, in a chain session from this checkout:
   `Start the chain for docs/specs/2026-12-14-catalog.md by building-from-specs "Chains": run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-14-catalog.md, by building-from-specs "Chains".`
2. Milestone `playback` follows: spec `docs/specs/2026-12-16-playback.md`, approved by Geoff on 2026-12-16, with
   its evidence and proposed records 0083 to 0088 in `docs/research/2026-12-16-playback.md`. It runs overnight
   under Geoff's advance word, which its "Merge terms" define. Before launch: all 17 catalog tasks merge, the
   "Rerun after catalog" list is run and its changes made, and the three workstation changes under "Steps for
   Geoff's session" merge. The catalog chain session starts it when Geoff asks in that tab. Launch prompt, in a
   chain session from this checkout:
   `Start the chain for docs/specs/2026-12-16-playback.md by building-from-specs "Chains" with a usage ceiling of 95 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-16-playback.md, by building-from-specs "Chains".`
3. Spec `docs/specs/2026-12-15-launch-groundwork.md` is built: `unit-hardening`, `deploy-orpheus`,
   `link-fragment`, and `fuzz-trigger` merged as PRs #102 to #105 on 2026-12-16, and its chain is stopped. Nothing
   reached orpheus. Its findings are BACKLOG #344 to #353; it closed #13, #106, #107, #204, and #337.
4. Workstation PR #334 (`glw907/workstation`) adds `internal/catalog/**` to dubplate's Ask-only list in
   `claude-show-merge`. It waits for Geoff's merge; every catalog task is Ask by its other paths meanwhile.
5. The brainstorm moved supporters, buy links, the artist's website, and each member's generated mark to `library`
   (#332), and uploaded profile pictures to `IDEAS.md`. With incomplete albums on, any number of tracks is admitted,
   and a fuller copy waits for `queue`'s replace decision (Geoff, 2026-12-14).
6. At `launch`, Geoff enters the Discogs token on "Covers and photos"; no template row or shell step carries it.
7. A full backlog sweep is due (`check-backlog --due`). The findings #223 to #327 that no catalog file touches stay
   unplaced until it runs.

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
