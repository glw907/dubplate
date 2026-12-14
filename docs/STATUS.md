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

`intake`'s server half (PRs #46 to #49) and its web half are on master. The web half, with artist photos and album
covers (#187), is the spec `docs/specs/2026-12-09-intake-web-and-pictures.md`: all 24 tasks merged between
2026-12-10 and 2026-12-13 (PRs #52 to #80). Master has the uploader pages ("Add music": sending, verdicts, album
pictures), "Covers and photos" with its source order, the setup pages for Discogs and Spotify, the picture store and
its backup, the four picture sources, the retry walk, and the 2026-12 dependency sweep. The design is in
`docs/research/2026-12-09-uploader-mockup/` (`COMPOSITION.md` and `controls.html` rule every surface). Every list
numeral takes the `list-number` utility, and `web/scripts/gates/list-numerals.ts` fails one that hand-rolls its own.

The retired `musicbox` server is gone: Hetzner lists only `orpheus` and `ward` (2026-12-07). dubplate 0.8 runs on
orpheus, the household's shared server, whose host contract household-it's `roles/dubplate-host/` lays down
(Geoff, 2026-12-07). dubplate has no unit there yet. The 0.8 library comes from pavilion's `~/Music` ("The music
comes from this workstation."), and the pavilion Navidrome, a stopgap, retires once dubplate launches.

## Next action
1. Geoff's uploader sitting, which no task waits on, runs in a fresh Opus session (`uploader-sitting`). It reads the
   refusal and failure screens and the deck against the pages rendered from master (`make web web-rendered` in a
   scratch worktree; the captures land in `web/rendered-captures/`). "The library finds a cover" is already "dubplate
   looks for" (PR #86). Open from the first pass: Geoff wants the library named in member-facing copy, or "this
   library", never "the library" as the actor (#327); the name's form is undecided, since the site name is "907".
2. The spec's "Steps for Geoff's session" go through `claude-infra`: the Survey line in `.claude/rules/web.md`, and
   `internal/pictures/**` in `dubplate-build`'s risk map and Ask-only list.
3. Geoff settled both data and sign-in calls on 2026-12-14: the pictures backup never deletes, moves, or replaces a
   remote file (#233, PR #87), and an admin's picture change needs no fresh sign-in (#239). #249 asks whether
   "Use this cover" should draw disabled when nothing changed, as the mockup does; the build keeps it live. #319 asks
   whether docs-only changes should skip the full CI suite.
4. At `launch`, Geoff enters the Discogs token on "Covers and photos"; no template row or shell step carries it.
5. #219 (bound the busy retry) and #159's `Tunables` split are open; #135 lands in the daytime, after a count of the
   Go comments the Vale grammar would flag. #233 to #318 hold the findings and proposals the chain's reviews and task pull requests raised;
   none is placed yet.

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
