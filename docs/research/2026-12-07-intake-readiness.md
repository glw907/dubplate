# Intake readiness

Task `plan-ready` of `docs/specs/2026-12-07-plan-ready.md` read the `intake` milestone's design and its 18 open items
against the code at master `61aad012` on 2026-12-07. The design is `docs/specs/2026-10-10-rung-7-intake-design.md`
(revision 2, frozen), cited below as `design`.

An item holds when its claim and every file:line it cites still show what it says. It is stale when a cited line no
longer shows the thing named, or part of the claim has landed or changed; each stale item has a row under "Stale
claims", and the task rewords it in `BACKLOG.md`. It is done when nothing in it is left to build. The design column
names the line that governs the item; the code column names the line the item's work starts from.

## Items

| Item | Verdict | Design | Code |
| --- | --- | --- | --- |
| #130 | holds | `design:859` | `web/package.json:30` |
| #132 | holds | `design:708` | `tools/venv/requirements.txt:15` |
| #192 | stale | `design:765` | `internal/engine/tagio/container.go:150` |
| #193 | holds | `design:708` | `internal/engine/matcher/candidate.go:57` |
| #189 | stale | `design:521` | `internal/intake/gate/manifest.go:129` |
| #190 | holds | `design:572` | `internal/intake/limits.go:222` |
| #191 | holds | `design:750` | `internal/reject/reject.go:160` |
| #8 | holds | `design:420` | `web/package.json:29` |
| #57 | stale | `design:898` | `web/src/lib/components/SiteHeader.svelte:67` |
| #58 | holds | `design:855` | none |
| #83 | holds | `design:769` | `web/src/lib/copy/deck.ts:188` |
| #84 | stale | `design:839` | `internal/intake/submission.go:173` |
| #85 | holds | `design:889` | none |
| #87 | stale | `design:528` | `internal/intake/gate/zipcount.go:63` |
| #88 | holds | `design:804` | `cmd/dubplate-server/servewire.go:173` |
| #92 | holds | `design:592` | `internal/intake/gate/decode.go:103` |
| #159 | stale | `design:714` | `internal/engine/matcher/tunables.go:166` |
| #126 | holds | `design:1064` | `internal/intake/gate/zip.go:126` |

Notes on the rows that hold:

- #130: `svelte-check` 4.7.8 still declares `typescript: ^5.0.0 || ^6.0.0` and `@sveltejs/kit` 3.4.0 `^6.0.0`, read
  from `web/node_modules` after `npm ci`. Whether a newer release admits 7 was not checked, since the read stayed off
  the network.
- #132: every pin the item names is still the older one (confuse 2.3.0, jellyfish 1.2.1, lap 0.5.13, numpy 2.5.4,
  platformdirs 4.13.0, pyrate-limiter 4.5.0).
- #193: `candidate.go:49-53` now documents the divergence in a comment; the check itself is unchanged.
- #190: `joinFormats` is still at `internal/reject/reject.go:193`.
- #191: `reasonReader` is at `internal/intake/service.go:297-300`, within the cited comment.
- #88: `sweepNonces` (`servewire.go:324`) is started with a bare `go` and nothing waits for it. The design names no
  nonce sweep; its row is the nearest section, the background work.
- #92: the four intake keys are `config.NotSensitive` (`internal/intake/config.go:60`, `:101`, `:115`, `:252`), and
  `DUBPLATE_UNKNOWN_ADDRESS_ANSWER` defaults to `kind` (`internal/auth/config.go:233-235`). All three rulings are open.
- #126: the ZIP walk still refuses only an exact duplicate (`zip.go:126-129`); nothing compares one name as the prefix
  of another.
- #58, #85: the uploader page does not exist yet (`web/src/routes` holds `login`, `members`, and `server-settings`), so
  neither has code to cite.

## Stale claims

| Claim | Item | What the item says | What the code or design shows |
| --- | --- | --- | --- |
| S1 | #192 | `tagio` returns `ErrTagsTooLarge` for the block count at `internal/engine/tagio/container.go:147` | `:147` is a comment line; the block-count return is `:150-151`. The claim holds otherwise |
| S2 | #189 | A loose MP3 is refused with `bad_extension` at `internal/intake/gate/manifest.go:72` | `:72` refuses a non-audio file in a separate-tracks upload (`ErrExtraInTracks`). The loose `bad_extension` refusal is `pathFault`, `manifest.go:127-129` |
| S3 | #87 | Wants "a decode-level `recover` that returns `corrupt`", and names a wrapped `ResponseWriter` as one fix for tusd's 500 | A recover landed one level up: `judgeContained` (`internal/intake/worker.go:116-124`) turns a panic into `gate.ErrCouldNotRun`, which ends the submission in `check_unfinished`, not `corrupt`. `tuswrap.go:68-70` says the wrapper wraps no `ResponseWriter` because tusd extends deadlines through `http.ResponseController`, so only the datastore wrapper remains |
| S4 | #57 | The scheme-change toggle merges into the architecture read's findings "at ... `SiteHeader.svelte:46`" | `:46` is now the sign-out redirect; the theme toggle is `SiteHeader.svelte:34` and `:67-69` |
| S5 | #84 | `intake-2` carries "the album's route at create" | The route is set at create: `submissions.create` picks `routeDefault` or `routeUnlisted` by the verdict unit (`internal/intake/submission.go:173-176`). The rest of the item holds; `RequireMember` has no definition anywhere |
| S6 | #159 | The public service's one-request-a-second note is at `internal/engine/musicbrainz/retry.go:28` | `retry.go` no longer carries the note, and `:28` is the last line of the `sleep` variable's doc comment. The design's match probe (`design:714-718`, acceptance criterion at `design:1197`) rests on `musicbrainz.ClassUserPresent` and `limiter.go:16-21`, which the `engine` milestone deleted: `ClassUserPresent` has no hit under `internal/`. The pacing decision the item asks for must replace that part of the design |

## Architecture reads

Each read ran `standards:go-architecture-reader` on Opus at medium, with `scripts/deadcode-exclusions.txt` and record
0050 in its brief.

### `internal/intake`

Verdict: sound with nits.

The package takes an upload from tus receipt to a committed verdict. The reader found every export called from
`cmd/dubplate-server`, none on the deadcode exclusion list, and comment density at 0.234 against `database/sql`'s
0.424. Its best passages are the one-slot wake channel over the store as the work queue (`submission.go:101-103`,
`:126-131`), tusd's `MaxSize` set to the setting's ceiling, not its live value (`tus.go:78-83`), and the ordered
refusals in `ServeHTTP` (`tuswrap.go:71-108`).

| Finding | Where | Item |
| --- | --- | --- |
| Test-only seams: `freeBytes` and `sync` fields that production always fills with one function, and an exported `Config.Now` | `submission.go:96-110`, `intake.go:35` | #211 |
| Staging paths are built by hand, and the layout helpers live in `worker.go` | `worker.go:137-148`, `:281`, `startup.go:102`, `:169`, `cleanup.go:72`, `:163`, `:184`, `:206`, `receipt.go:37`, `:90` | #212 |
| `Register` repeats the fifteen settings as a second list, its doc counts them, the read closures repeat, and one comment cites a planning document | `config.go:47-295`, `:118`, `:359-408` | #213 |
| `tus.go` and `tuswrap.go` split one type by build order, not by concern | `tus.go`, `tuswrap.go` | #214 |
| `contains` and `within` are one predicate written twice | `config.go:447`, `collection.go:101` | #215 |

One more finding needs no item: `kept` and `stagedSet` state the retention rule twice, and `TestStagedSetIsKept`
already guards the direction that matters.

### `internal/engine/matcher`

Verdict: sound with nits.

The package ports beets 2.14.1's scoring core. The reader found all 83 matcher lines of
`scripts/deadcode-exclusions.txt` explained by one fact: no `main` imports `internal/engine/autotag` yet, which
`intake-2`'s match probe changes. Record 0050 holds that list to shrinking. Comment density is 0.63 against
`regexp/syntax`'s 0.19. Its best passages are `Distance.Add`'s refusal to clamp, written so NaN fails too
(`distance.go:191-199`), `Pair` holding indexes because `ItemFields` is a comparable value (`assign.go:8-16`), and the
two string-distance tables sharing their compiled rows (`strdist.go:186-194`, `tunables.go:207-212`).

| Finding | Where | Item |
| --- | --- | --- |
| One contract checked three ways, and `Validate` never checks `DistanceWeights` against the penalty keys, so a missing weight panics mid-score | `tunables.go:226-297`, `candidate.go:97-105`, `album.go:33-41`, `distance.go:365` | #216 |
| A conformance surface reached only from tests, `CorrectedCompat` returning the zero value, the exported `Distance.Tracks`, and `absInt` in the wrong file | `distance.go:38-335`, `strdist.go:22`, `track.go:21`, `tunables.go:201-205`, `:217`, `album.go:174` | #217 |
| Comments that restate guards or rebut alternatives, and the three parallel `Likelies` lists | `track.go:33-107`, `album.go:62-264`, `info.go:3-9`, `strdist.go:196-215`, `likelies.go:3-75` | #218 |

#216 goes under `intake`, since `intake-2`'s probe is the first production caller and a mistyped weight there panics
the worker. The rest wait on a change to the package.
