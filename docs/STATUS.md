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
1. Milestones `catalog` and `playback` are landed: `catalog` (17 tasks, PRs #93 to #114) admits albums and brings
   in music already on disk; `playback` (23 tasks, PRs #115 to #139) lets a music app sign in and play, with app
   passwords, listening volume, and share links. Records 0072 to 0088 are in `docs/decisions/`. Of the catalog
   findings, only #373 still waits on Geoff's ruling.
2. Spec `docs/specs/2026-12-19-member-state.md` (approved 2026-12-20, 30 tasks) has 21 tasks merged, the whole Go
   handler lane and the web lane through `fe-sleeve`. Two pull requests are ready and held for Geoff, each failing a
   merge term: #170 `playlist-ops` (`unmet: 1`; it adds one call to `internal/member/roster.go`, outside its Files,
   so a removed member who is added back cannot edit other members' playlists again) and #166 `fe-menu` (`unmet: 1`;
   it adds row names to `cmd/dubplate-server/rendered_test.go` and `rendered_upload_test.go`). Both have green CI
   and no open findings; the session recommends merging both. Their sessions are `blocked` with worktrees in
   `.claude/worktrees/`. Nine tasks remain: `note-ops` (after #170), `fe-scale` and the three held fixes
   `held-mark`, `sizing-bound`, `vorbis-pictures` (after #166), then `site-header`, `albums-page`,
   `playlists-page`, and `albums-admin` one at a time. The loop is cancelled, and the advance word is lost on a
   restart. After Geoff merges, restart in the chain tab with this prompt and give the word "Launch and merge each
   task as the member-state spec's Merge terms allow." again; the ceiling is 85 percent, and with
   launch-hardening running the shared cap is 3 dubplate task sessions working (mine at most 2). Launch prompt:
   `Start the chain for docs/specs/2026-12-19-member-state.md by building-from-specs "Chains": run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-19-member-state.md, by building-from-specs "Chains".`
   Findings from the merged tasks are in BACKLOG #420 to #434; still to file: `fe-alert`'s 6 and `state-record`'s 3.
   The rest of `queue` (slice 8) has no spec yet. #390 and #391 must land before `launch`.
3. Spec `docs/specs/2026-12-21-launch-hardening.md` is approved (Geoff, 2026-12-21): nine Go and systemd tasks
   from the `launch` security findings, on files member-state does not touch. Five are merged (#160, #162, #163,
   #167, #168). Three pull requests are ready and held for Geoff, each failing a merge term: #161 `serve-headers`
   and #165 `removal-cleanup` each change one test file outside the task's Files (say "Merge", or add
   `internal/serve/prefix_test.go` and `cmd/dubplate-server/signin_test.go` to the spec), and #169 `serve-unit`
   escalated on a runaway ffmpeg under `MemoryHigh=` (the session recommends option A: drop it, add
   `MemorySwapMax=0` and `OOMPolicy=continue`; that changes call 17). `signin-key` waits for #165. The loop is
   cancelled. Evidence: `docs/research/2026-12-21-launch-hardening.md`. Launch prompt, after Geoff merges:
   `Start the chain for docs/specs/2026-12-21-launch-hardening.md by building-from-specs "Chains" with a usage ceiling of 90 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-21-launch-hardening.md, by building-from-specs "Chains".`
   Merge terms need the advance word again in the new chain tab.
4. Draft spec `docs/specs/2026-12-21-decision-queue.md` waits for Geoff's approval. It is on branch
   `worktree-agent-ac9ef4aa781d93479` (pushed, no pull request), with its research file and the settled mockup
   `docs/research/2026-12-21-decision-queue-mockup/`. It takes the rest of `queue` but slice 8: an uploader asks
   an admin or names a release, the "Waiting on you" page, one email per ask and the header count, "Report a
   problem", repairs (#188, #331, #333), and #373's `Artwork/` folder and keep-list. Geoff's nine rulings of
   2026-12-21 and his "2" (an uploader's named release passes the matcher's normal confidence; an admin keeps the
   track-count rule) are in it, and a builder check's findings are folded in. It holds 21 tasks, starts only after
   member-state's last task and hardening's `share-store` and `removal-cleanup` merge, and numbers records from
   0100 and migrations from 0024. Open for Geoff at approval: members see which admin decided (mockup call 16).
   On approval: `Status: approved`, a docs-only pull request, and the STATUS launch prompt.
5. The 2026-12-22 reboot stops the member-state and cairn-cms site-cmds chains, with no task session working.
   Resume each by `chains.md` "A restart": `claude --resume f6fb1ab2-d53e-48f0-a0cd-011016d2c23f` (member-state)
   and, in cairn-cms, `claude --resume 7c8983a0-85ea-44e5-8135-122a69b151d7` (site-cmds); each needs Geoff's
   advance word typed again in its tab. The launch-hardening loop is already cancelled; it restarts by item 3's
   launch prompt after Geoff settles #161, #165, and #169. Overnight terms the chains agreed: at most four working
   task sessions on pavilion (three in dubplate), no launch under 6 GB free, and each chain stops at its own usage
   ceiling.
6. Spec `docs/specs/2026-12-15-launch-groundwork.md` is built (PRs #102 to #105, 2026-12-16): nothing reached
   orpheus. Its findings are BACKLOG #344 to #353; it closed #13, #106, #107, #204, and #337.
7. Workstation PR #334 (`internal/catalog/**` in dubplate's Ask-only list, a glob `main` already carries) waits for
   Geoff. The dotfiles gate is red on `main`: cairn-cms's Ask-only list lacks `cloudflare.config.ts` (PR #353's body).
8. Supporters, buy links, the artist's website, and each member's mark belong to `library` (#332); uploaded profile
   pictures are in `IDEAS.md`. A fuller copy of an incomplete album waits for `queue`'s replace decision.
9. At `launch`, Geoff enters the Discogs token on "Covers and photos"; no template row or shell step carries it.
10. A full backlog sweep is due (`check-backlog --due`); findings #223 to #327 stay unplaced until it runs.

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
