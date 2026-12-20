# dubplate status

## Current state
The reshape is done (PRs #20 to #22, spec
`~/Projects/initiatives/cairn-dubplate-reshape/specs/2026-11-22-dubplate-reshape.md`): `govulncheck`, fuzz targets,
the race detector in CI, Dependabot, secret scanning, and push protection. Milestone `engine` (PR #17) is done, and
the citation leg of `scripts/check.sh` gates. Nothing a member or an operator sees changed.

82 decision records in `docs/decisions/` (61 accepted) hold the binding rules, each in the one form
`scripts/check-records.sh` checks. The gate runs dupl, gocognit, forbidigo, `deadcode -test`, and a 200-line
limit on `CLAUDE.md`. Only `commitVerdict` and `walkZIP` keep a gocognit exclusion.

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
1. Milestones `catalog` and `playback` are landed. `catalog` (17 tasks, PRs #93 to #114) admits an album into the
   library and brings in music already on disk. `playback` (spec `docs/specs/2026-12-16-playback.md`, 23 tasks,
   PRs #115 to #139, 2026-12-17 to 2026-12-19) lets a music app sign in with an app password and play a track from
   the original or a lossy copy, and it adds the admin's app-password and listening-volume pages, share links with
   the public `listen` page, and a harness that grades dubplate against Navidrome. Records 0072 to 0088 are in
   `docs/decisions/`. Findings are BACKLOG #354 to #382 and #383 to #394. Four of the catalog findings need Geoff's
   ruling: #357, #368, #370, and #373.
2. Next is milestone `queue` (the decision queue under `strict`, streamer slices 7 and 8). It has no spec yet.
   Two playback items must land before `launch`: #390 (ffmpeg parses uploaded audio with all of serve's access) and
   #392 (the cover-sizing queue has no bound). #393 holds the Navidrome findings that `oracle-fix` left unledgered.
3. Spec `docs/specs/2026-12-15-launch-groundwork.md` is built (PRs #102 to #105, 2026-12-16): nothing reached
   orpheus. Its findings are BACKLOG #344 to #353; it closed #13, #106, #107, #204, and #337.
4. Workstation PRs #334 (`internal/catalog/**` joins dubplate's Ask-only list in `claude-show-merge`) and #351 (a
   chain tick sends a stopped or conflicting task back once) wait for Geoff's merge.
5. Supporters, buy links, the artist's website, and each member's mark belong to `library` (#332); uploaded profile
   pictures are in `IDEAS.md`. A fuller copy of an incomplete album waits for `queue`'s replace decision.
6. At `launch`, Geoff enters the Discogs token on "Covers and photos"; no template row or shell step carries it.
7. A full backlog sweep is due (`check-backlog --due`); findings #223 to #327 stay unplaced until it runs.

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
