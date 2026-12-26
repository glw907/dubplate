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

## Next action
1. Spec `docs/specs/2026-12-25-shared-look.md` is approved (2026-12-25): the mockup's shared styles, the one-row
   header, and the theme menu, in nine web tasks that run beside the queue. Its chain has not started. Geoff merges
   `rendered-split`, `theme-menu`, `name-menu`, and `one-row-header`. `css-files`, `interaction-tokens`, and
   `browser-engines` merge by its terms once the workstation's `claude-show-merge` accepts gate files a spec names
   exactly; until then those three stop for Geoff too. Launch prompt:
   `Start the chain for docs/specs/2026-12-25-shared-look.md by building-from-specs "Chains" with a usage ceiling of 85 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-25-shared-look.md, by building-from-specs "Chains".`
2. Spec `docs/specs/2026-12-21-decision-queue.md` is approved (2026-12-25) and its chain runs in its own tab: 15
   server tasks, the first merged in #183. Its merge terms cover every task. `rendered-split` merges ahead of its
   `ask-mail`. The ten web tasks wait in `docs/research/2026-12-25-decision-queue-web-tasks.md` for a spec after the
   shared look, and slice 8 of `queue` has no spec. Launch prompt:
   `Start the chain for docs/specs/2026-12-21-decision-queue.md by building-from-specs "Chains" with a usage ceiling of 85 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-21-decision-queue.md, by building-from-specs "Chains".`
3. Milestone `library` comes next as three specs: groundwork, library pages, then playlists. The mockup is in
   `docs/research/2026-12-24-library-mockup/`, and no decision on it is open. `README.md` says how a spec uses it,
   `PAGES.md` lists every page and state, and `SPEC-NOTES.md` holds Geoff's rulings and the specs and record they
   change. The album page lists the artist's website first, then stores by what they pay the artist, with buyers
   beside each. Pickup prompt: `Start the library groundwork brainstorm from docs/research/2026-12-24-library-mockup/README.md.`
4. The workstation's Claude sign-in ends at 05:41 UTC on 2026-12-31; `claude auth login` renews it, and a chain that
   runs past it stops.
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
