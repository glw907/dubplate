# Spec: intake's server half

Status: proposed

## Intent

Geoff chose the server half of milestone `intake` for an overnight run: "The server half is perfect, since I'll want
careful UI/UX prototyping for the web half, which will require a lot of interaction." He picked "1, three tasks side
by side", then said "Write the spec." Code is read at master `57afaa36`.

Goals: a passing album leaves `matching` for `accepted`, `pushed_back`, or `match_unavailable` through one paced
MusicBrainz client; each new state gets its actions, sweep, and restart rules; Geoff's gate and hardening rulings land.

Non-goals: the web half (the uploader page, #57, #58, #83, #85, `RequireMember`, AC 11's client halves, the form's
entered fields); #135, which lands in daytime; #130, #132, and #8 (record 0027's sweep).

The work fails, even green, if an album reaches `accepted` without `ActionApply`, a new state has no exit after
task 4, or two of tasks 1 to 3 edit one file. Must-nevers: no test or session calls a live network service (tests use a
fake transport), and no task writes member-facing copy, edits `BACKLOG.md`, `BACKLOG-ARCHIVE.md`, or
`docs/STATUS.md`, or edits the frozen design, `docs/specs/2026-10-10-rung-7-intake-design.md` (`design`).

Item #92 as filed, word for word:

> `intake-2`'s first task, the three rulings from PR #6's triage (items 5 to 7), which Geoff ruled on 2026-12-08 ("I
> accept all four"). Drop the minimum-block-size rule in `internal/intake/gate/decode.go:103`: it buys no security,
> since an attacker declares a minimum of 0 or 1, and it can refuse a stream-copied file with a short frame
> mid-stream. Then add the two missing tests, a clean file whose short final frame is below STREAMINFO's minimum and
> a long silent track under the PCM budget. `DUBPLATE_INTAKE_MAX_ALBUM_BYTES`, `..._MAX_PICTURE_BYTES`,
> `..._MAX_TAG_BYTES`, and `..._CHECK_WORKERS` stay `NotSensitive`: each has a ceiling in code, and none is a secret.
> `DUBPLATE_UNKNOWN_ADDRESS_ANSWER`'s default moves from `kind` to `generic`, so an outsider can't learn which
> addresses are members (OWASP's Authentication Cheat Sheet); the `generic` reply says a link is on its way if the
> address belongs to a member.

The `NotSensitive` ruling builds nothing. The `generic` reply's copy exists (`web/src/lib/copy/deck.ts:61`), so
task 3 changes the default only.

## Approaches

1. Three disjoint tasks side by side, then the probe's second slice: Geoff's pick.
2. A serial chain of four: declined, since nothing waits on tasks 2 and 3.
3. One task per item, the plainest: declined, since a dozen pull requests queue in one gate lane.

## When it goes wrong

A probe has 180 seconds: at most 13 requests an album (an ID lookup, a search, five lookups, a pseudo-release
follow-up each) across eight workers is 104 seconds at one a second, plus one backoff run (31 seconds). A passed
deadline ends in `match_unavailable`, and the member retries.

Spend: no measured share per task exists; Fable's is 0. Geoff's session reads `claude -p "/usage"` before the first
launch, and the chain stops at 85 percent.

## Sources

| Claim | Label and source |
| --- | --- |
| MusicBrainz serves "(on average) 1 request per second" per IP and answers 503 past it | documented: <https://musicbrainz.org/doc/MusicBrainz_API/Rate_Limiting>, fetched 2026-12-08 |
| User-Agent form `Application name/<version> ( contact-url )` | documented: the same page |
| beets paces musicbrainz.org at 1.0 a second in one session | source: beets 2.14.1 `beetsplug/_utils/musicbrainz.py:606` |
| `ReserveN(now, 1)` then `DelayFrom(now)` reads no clock; `CancelAt(now)` returns the slot | documented: `go doc golang.org/x/time/rate`; probe: a pacer on `client.go` passed `go test ./internal/archtest/` and `golangci-lint run ./internal/engine/musicbrainz/` (`0 issues.`) |
| Only quiet mode yields `ActionApply` | source: `internal/engine/matcher/verdict.go:114-131` |
| `internal/intake` may import the engine | source: the `intake` row forbids only `auth` (`internal/archtest/layering_test.go:75`) |
| No migration: `state` carries no CHECK, and the match columns exist | source: `internal/store/migrations/0006_intake.sql:9-26` |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| Only Geoff's session works in this repo tonight | `claude-sessions`, 2026-12-08 |
| A fake transport serves each probe outcome | `internal/engine/autotag/autotag_test.go:37-90` does so from `httptest` |
| Task 1 fits 85 minutes, the least proven | the minutes below |

## Files

| Search | Hits and verdicts |
| --- | --- |
| `git grep -n 'NewCandidates\|cands.Add' -- '*.go'` | 14: `autotag.go`, matcher tests, `internal/harness/corpus/conform/sweep_test.go:418`, `:431`; all task 1's |
| `git grep -n UNKNOWN_ADDRESS_ANSWER -- ':!docs' ':!BACKLOG*'` | 13. A scratch flip of the default failed `auth_test.go:306`, and `serve_test.go:1032` and `:2155` assert it (task 3); the doctor and rendered hits set a value, and marks lists the key |
| `grep -rn admission_format_allowlist --include=*.go internal cmd` | reads only, so #190 has no save site |
| a scratch `main` reaching `autotag.Album`, then the deadcode leg | drops 119 of the 124 engine lines of `scripts/deadcode-exclusions.txt`; the five left are #217's |
| a scratch run adding the two states and queuing `matching` to a stub, over `internal/intake/...`, `internal/settings/...`, `cmd/dubplate-server` | six tests failed, in `submission_test.go`, `limits_test.go`, `service_test.go`, and `worker_test.go`. Task 1 extends `inState` (`submission_test.go:120`) and `journeyStates` (`stateevent_test.go:20`), which lets `service_test.go`'s pass unedited |

## Commands against the denials log

Refusals, 2026-11-08 to 2026-12-08, hit scripted Go rewrites, `git reset --hard`, and downloads. Tasks use the Edit
tool, never reset, and download nothing. The network check hung without `GOTOOLCHAIN=local GOPROXY=off`.

## Prior art and hooks

| Entry | Verdict |
| --- | --- |
| beets 2.14.1's MusicBrainz session | adopt: one session-wide pace at 1.0 a second |
| beets' User-Agent (`beetsplug/_utils/requests.py:76`, project URL as contact) | adopt in MusicBrainz's documented form |
| `golang.org/x/time/rate` | adopt: a direct dependency (`go.mod:15`) already in use (`internal/auth/limit.go:79`) |
| the class-based limiter deleted in `1ada13b4` (`limiter.go`, 390 lines) | decline: classes and budgets a group's one server does not need |
| mewkiz/flac | keep; task 2 drops one rule above it |
| Picard's tag tables | adopt through tagio's mediafile names for the projection |
| chromaprint | decline: beets' default loads only `musicbrainz` (`tunables.go:107-108`), and the probe matches on tags |
| taglib via wazero; modernc sqlite; goose | not used: tagio is pure Go (record 0058); no schema change (record 0059) |
| OpenSubsonic, Navidrome, gonic | not consulted: no streaming surface changes |

Every task is neutral on the forward hooks, 23 and 24 included: all are pure Go, and the User-Agent names no host.

## Coverage

| Clause | Where |
| --- | --- |
| design: a passing album moves to `matching` | landed, `internal/intake/verdict.go:78` |
| design: the probe runs `tag.Album`, with `TagSet` projected and the length from STREAMINFO | task 1, as `autotag.Album` (`internal/engine/autotag/autotag.go:38`); `internal/engine/tag` is gone |
| design: `ClassUserPresent`, one `Limiter`, a budget and `Client` per run, `DUBPLATE_INTAKE_MATCH_BUDGET` | amended: one paced client per process, no budget setting (task 1) |
| design: the User-Agent's contact | task 1 |
| design: `ActionApply` to `accepted` unless the duplicate refusal | task 1 |
| design: another action or `ErrNoCandidates` to `pushed-back` | task 1; no sentinel exists, so an empty proposal (`autotag.go:33-34`) is that case |
| design: `ErrUnavailable` to `match-unavailable`; another error the same, logged at error | task 1; `errUnavailable` is unexported (`client.go:70`) |
| design: the stored proposal and `evalDate` | task 1 |
| design: fix names from `pushed-back` | web half |
| design: retry, the unlisted route, and cancel from both states; the sweep's hold | task 4 |
| design: rung 9's import in another process | `catalog`'s spec; the pace is per process |
| AC 11: a fault before receipt commits, then a restart | landed, `TestStartupCleansUpAndReceives` (`startup_test.go:164`) |
| AC 11: a dropped response; a lost 201 | web half |
| AC 11: two files at once; a PATCH after a cancel | landed, `receipt_test.go:113`, `:148`, `sweep_test.go:225` |
| AC 23: an album twice; the unlisted route beside Library; a duplicate separate track | landed, `accept_test.go:73`, `:149` |
| AC 23: races through `matching` and `route_unlisted` | task 4 |
| AC 25: a proposal and the three moves | task 1 |
| AC 25: `ClassUserPresent`; "more probes than one budget's limit all reach the transport" | amended: probes in one process share one pace, so no two requests reach the fake transport less than the interval apart (task 1) |
| AC 26: retry and cancel over intake-1's states | landed, `service_test.go:656` |
| AC 26: the `route_unlisted` column; the `pushed_back` and `match_unavailable` rows | task 4 |
| AC 27: the lease; the `checking` restart; empty staging; orphans; the two ZIPs | landed, `startup_test.go:21`, `worker_test.go:278`, `startup_test.go:55`, `:164`, `:98` |
| AC 27: the `matching` restart | task 4 |

## #87, clause by clause

| Clause | Disposition |
| --- | --- |
| ZIP directory bytes | task 2: an 8 MiB cap, the create body cap (`internal/ops/opshttp/opshttp.go:23-25`), counted in `skipHeader`'s pass (`gate/zipcount.go:76-88`) before `zip.NewReader`; past it, `unpack_failed` |
| tusd's 500 carrying the staging path | task 3: tusd puts a plain error's text in the 500's body (`pkg/handler/unrouted_handler.go:1288-1290`, v2 in the module cache), so a datastore wrapper over the filestore logs a store error and returns a `handler.Error` with no path |
| concurrent creates of one file | task 3: the same wrapper serializes `NewUpload` per id and refuses one whose upload exists |
| the verdict-commit backstop | task 4: three consecutive failed commits of one submission move it to `check_unfinished` |
| a decoder panic | ruled, no code: it stays `check_unfinished` (`worker.go:116-124`, pinned by `worker_fault_test.go:55`). A panic is the server's defect, and `corrupt` would delete the bytes; task 4 lists the clause closed |
| `store_url`'s case-insensitive `LIKE` | task 3: refuse a URL whose text does not begin `https://` byte for byte, so Go agrees with the CHECK (`0006_intake.sql:21`) |
| an unbounded `source_note` | task 3: refuse past 2,048 bytes with `invalid_request`, as `maxStoreURL` (`service.go:21`) |
| manifest work under the write lock | task 3: `CreateSubmission` refuses a manifest past `MaxFiles` with `too_many_files` alone before `create` takes the write. This amends AC 29 for that case only; a manifest within `MaxFiles` still carries every failing path |
| create and cancel without a rate limit | stays: a refusal needs member wording the reject set lacks, and only a signed-in member reaches it, under the body and session caps |
| the authorize-versus-lock race after a cancel | stays: bounded by the file's declared size and removed by the next sweep (`sweep_test.go:225`) |

## Backlog sweep

Scoped to `### intake` and the On touch items the files match. `check-backlog --due` prints nothing.

| Item | Verdict |
| --- | --- |
| #216; #159's pacer and `Transliterate` | fold, task 1 |
| #159's `Tunables` split | keep: it overflows task 4's 90 minutes, and it is a refactor that changes no verdict |
| #92's block-size ruling, #126, #189, #192, #87's directory cap | fold, task 2 |
| #92's default, #191, #87's four task 3 clauses | fold, task 3 |
| #84's server halves, #88, #193, #87's backstop and panic | fold, task 4 |
| #190 | keep, reword: nothing writes `admission_format_allowlist` (`collection.go:72` inserts it NULL), so it lands with `catalog`'s collection writes |
| #57, #58, #83, #85, #8; #84's client halves, `RequireMember`, entered fields | keep: web half |
| #130, #132 | keep: the dependency sweep |
| #211 to #215, #217, #218, #177, #125, #156 | keep: refactors, or `scripts/check.sh`, in no task's files |

## Tasks

Stops: `probe-pace`, Geoff's merge, which `probe-states` waits on; `gate-fixes` and `intake-hardening`, Geoff's
merges, which nothing waits on; then `probe-states`, which nothing waits on.

Every task is `auth-data`: Opus, test-first, mutation proofs (`dubplate-build` "Conventions"), and the reviewers
`standards:diff-reviewer` and `standards:web-auth-security-reviewer`. Member uploads are the only outside input, and
the gate trusts none of their bytes. `T` is the task's name; `B` is `$(git merge-base origin/master HEAD)`.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passes | `bash scripts/gate.sh --merge`, by `dubplate-build` "Full-suite home" | not run | `gate exit: 0` |
| CI passes | `gh pr checks <n>` | no pull request | exit 0 |
| Changes stay in Files | `mapfile -t x < <(files "$T" \| sed 's/^/:(exclude,glob)/'); git diff --name-only "$B" -- . "${x[@]}"`, with `files` from block O | nothing | nothing |
| The ledgers are untouched | `git diff --name-only "$B" -- BACKLOG.md BACKLOG-ARCHIVE.md docs/STATUS.md` | nothing | nothing |
| The exclusions only shrink | `git diff "$B" -- scripts/deadcode-exclusions.txt \| grep -c '^+[^+]'` | `0` | `0` |
| No test reaches the network | `unshare -rn sh -c 'ip link set lo up && GOTOOLCHAIN=local GOPROXY=off go test -count=1 ./internal/intake/... ./internal/engine/...'` | seven `ok` lines, exit 0 | every line `ok`, exit 0 |
| Tasks 1 to 3 share no file | block O; with `probe-states` for `gate-fixes` it prints shared paths | nothing | nothing |
| The body carries the proofs and the items | `gh pr view <n> --json body --jq .body \| grep -cE '^## (Backlog\|Proofs)$'` | no pull request | `2` |

`## Backlog` lists the items and clauses closed, for the merging session to move. `## Proofs` lists each acceptance
test failing at the start commit and each mutation with the test it failed. Block O:

```bash
spec=docs/specs/2026-12-08-intake-server.md
files() { sed -n "/^Name: $1\$/,/^Parent:/p" "$spec" | grep '^Files:' | grep -o '`[^`]*`' | tr -d '`'; }
for n in probe-pace gate-fixes intake-hardening; do
  files "$n" | while read -r g; do echo "$g"; git ls-files -- ":(glob)$g"; done | sort -u
done | sort | uniq -d
```

Minutes come from PR #27 (86 measured, 1,242 changed lines), #26 (43, 902 lines), and #22 (32, 263 lines), with
PRs #33, #34, and intake-1's #6 (165, 189, and about 1,050 for 5,000 lines or more) above them. Each task adds 10
for the shared heavy lane, where a full gate took 3 to 5 minutes and waited up to 6.5 on 2026-12-08.

### Task 1: `probe-pace`

Name: probe-pace
Tier: ask
Files: `internal/engine/musicbrainz/**`, `internal/engine/matcher/**`, `internal/engine/autotag/**`, `internal/harness/corpus/conform/sweep_test.go`, `internal/unidecode/install.go`, `internal/unidecode/install_test.go`, `internal/intake/probe.go`, `internal/intake/probe_test.go`, `internal/intake/intake.go`, `internal/intake/intake_test.go`, `internal/intake/submission_test.go`, `internal/intake/stateevent_test.go`, `internal/intake/limits_test.go`, `internal/intake/worker.go`, `internal/intake/worker_test.go`, `internal/intake/submission.go`, `internal/intake/accept.go`, `internal/intake/cleanup.go`, `internal/intake/startup.go`, `internal/intake/startup_test.go`, `internal/intake/sweep_test.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/servewire_test.go`, `cmd/dubplate-server/intake_test.go`, `scripts/deadcode-exclusions.txt`
Parent: none

The first commit wires `serve` to `autotag.Album` and deletes the exclusion lines that stop matching: by record
0050, an engine function added before a `main` reaches it is a finding no line may excuse.

- The pace: `ClientConfig` gains `Now` and `Interval`, required as `UserAgent` is (`client.go:90`), and the client
  holds `rate.NewLimiter(rate.Every(Interval), 1)`. Each attempt in `doWithRetry` (`client.go:249`) reserves at
  `Now()` and waits `DelayFrom` through `sleep` (`retry.go:29`); a cancelled wait calls `CancelAt` and returns the
  context's error. `errUnavailable` becomes `ErrUnavailable`, called by the probe.
- #216: `NewCandidates(tun) (*Candidates, error)` validates and compiles once, `Add` drops its error, and `Validate`
  checks `DistanceWeights` against one penalty-key table.
- `serve` builds one client: `Interval` one second, `Now` `time.Now`, User-Agent
  `dubplate/<version> ( https://github.com/glw907/dubplate )`. Its tunables are `DefaultTunables` with `Quiet` set
  and `Transliterate` from a new `unidecode.Load`, built from `checkInstalled` (`install.go:77`). With no valid
  table, `serve` starts, and the probe answers `match_unavailable`, logged at error naming
  `dubplate-server unidecode install`.
- The worker's queue (`worker.go:70-73`) lists `checking` and `matching`. The probe reads the album's kept audio
  files with `tagio.ParseBounded` under the intake caps, projects them (table below), and runs `autotag.Album` under
  a 180-second deadline with `evalDate` from `Now`.
- `pushed_back` and `match_unavailable` join `states` (`submission.go:36`); `stagedSet` and `kept`
  (`startup.go:64-74`, `cleanup.go:141`) treat both as `matching`.

| Outcome | State, by compare-and-set from `matching` | Stored |
| --- | --- | --- |
| `ActionApply` | `accepted`, or `rejected` by `accept` (`already_in_library`) | `mb_release_id`, `match_candidate` (the candidate's `AlbumInfo` and distance as JSON), `match_evaluated_at` |
| another action, or no candidates | `pushed_back` | `match_candidate` for the top candidate when one exists, `match_evaluated_at` |
| `ErrUnavailable`, or the deadline passing | `match_unavailable`, logged at warn | nothing |
| another error, or no table | `match_unavailable`, logged at error | nothing |
| the worker's context ending | stays `matching` | nothing |

| `ItemFields` | Source |
| --- | --- |
| `Artist`, `Album`, `AlbumArtist`, `Year`, `DiscTotal`, `MBAlbumID`, `Label`, `Barcode`, `CatalogNum`, `Country`, `Media`, `AlbumDisambig`, `Title`, `Track`, `MBTrackID`, `Disc`, `Comp` | the `TagSet` member of that name (`tagio/tagset.go:11-81`, mediafile names `artist` to `comp`); absent is the zero value |
| `Length` | `samples` divided by `sample_rate`, from the gate's row |
| `DataSource` | empty: a file carries none (`matcher/info.go:114-115`) |

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Every attempt waits its turn, and a cancelled wait frees it | `go test ./internal/engine/musicbrainz/ -run 'TestClientPace' -v` | `[no tests to run]` | `--- PASS` for `TestClientPacesEveryAttempt`, `TestClientPacesRetries`, `TestClientPaceWaitCancels`, each over an `httptest` server and a fake `Now`, the retry case answering 503 then 200 |
| 2 | One weight table, checked once | `go test ./internal/engine/matcher/ -run 'TestNewCandidates' -v` | `[no tests to run]` | `--- PASS` for `TestNewCandidatesRefusesAMissingWeight`, `TestNewCandidatesRefusesAnUnknownRequired`, each over `DefaultTunables` with one key removed or added |
| 3 | Each outcome reaches its state, and probes share one pace | `go test ./internal/intake/ -run 'TestProbe' -v` | `[no tests to run]` | `--- PASS` for `TestProbeAcceptsAStrongMatch`, `TestProbePushesBackAWeakMatch`, `TestProbePushesBackNoCandidates`, `TestProbeOutageIsMatchUnavailable`, `TestProbeErrorIsMatchUnavailable`, `TestProbeDeadlineIsMatchUnavailable`, `TestProbeShutdownCommitsNothing`, `TestProbesShareOnePace`, over a fake transport answering a strong match, a weak match, no candidates, and 503s, with a loose album and a ZIP album in `matching` |
| 4 | `serve` wires one paced client, quiet tunables, and the table | `go test ./cmd/dubplate-server/ -run 'TestServeWiresTheProbe' -v` | `[no tests to run]` | `--- PASS: TestServeWiresTheProbe`, over a state directory with the table installed and one without |
| 5 | The engine's exclusions shrink | `grep -cE 'internal/engine/(matcher\|musicbrainz\|autotag) ' scripts/deadcode-exclusions.txt` | `124` | `5` or fewer |

Minutes: 85, by #27's rate for about 1,000 changed lines plus queueing. Time clause: 170 minutes.

### Task 2: `gate-fixes`

Name: gate-fixes
Tier: ask
Files: `internal/intake/gate/**`, `internal/engine/tagio/container.go`, `internal/engine/tagio/container_test.go`
Parent: none

It builds #92's block-size ruling as quoted above, and these rulings as filed. #126: a name that is a directory
prefix of another (`a.flac` beside `a.flac/b.flac`) is `unsafe_path` in the ZIP walk (`zip.go:126-129`) and the
manifest (`manifest.go:70-71`). #189, Geoff on 2026-11-28 ("go with your recommendations"): "a recognised music file
in a format the allowlist doesn't admit is a `bad_extension` refusal in a ZIP too, and `no_audio` means an archive
with no music file of any known extension", named through `BadExtensionFor`. #192, Geoff on 2026-11-29 ("go with
your recommendations"): "refuse a chain over the block bound as `corrupt`, with no new reject code"; `tagio` splits
the block-count error (`container.go:150-151`) from `ErrTagsTooLarge`, and `codeOf` (`gate/file.go:183`) maps it.
The directory cap of #87 is in its table, and CI fuzzes the gate (`.github/workflows/fuzz.yml`).

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The block-size rule is gone | `grep -c MinBlockSize internal/intake/gate/decode.go` | `2` | `0` |
| 2 | #92's three files pass | `go test ./internal/intake/gate/ -run 'TestDecodeAdmits' -v` | `[no tests to run]` | `--- PASS` for `TestDecodeAdmitsAShortFrameMidStream`, `TestDecodeAdmitsAShortFinalFrame`, `TestDecodeAdmitsALongSilentTrack`, over generated FLACs: a stream-copied short frame mid-stream, a short last frame, and a silent track of 20 minutes or more |
| 3 | #126, #189, #192, and the cap hold | `go test ./internal/intake/gate/ -run 'TestPrefixDuplicate\|TestUnadmittedMusic\|TestTooManyBlocks\|TestDirectoryBytes' -v` | `[no tests to run]` | `--- PASS` for each of the four, over a ZIP and a manifest holding `a.flac` and `a.flac/b.flac`, a separate-tracks ZIP of MP3s, a chain of 1,025 blocks, and a directory past 8 MiB |

Minutes: 60, by #26's rate for about 500 lines plus queueing. Time clause: 120 minutes.

### Task 3: `intake-hardening`

Name: intake-hardening
Tier: ask
Files: `internal/auth/config.go`, `internal/auth/config_test.go`, `cmd/dubplate-server/auth_test.go`, `cmd/dubplate-server/serve_test.go`, `docs/server-runbook.md`, `internal/intake/service.go`, `internal/intake/service_test.go`, `internal/intake/tus.go`, `internal/intake/tus_test.go`, `internal/intake/tusstore.go`, `internal/intake/tusstore_test.go`
Parent: none

`DUBPLATE_UNKNOWN_ADDRESS_ANSWER` defaults to `generic` (`internal/auth/config.go:235`), and the runbook's paragraph
(`docs/server-runbook.md:494-499`) says so. #191, Geoff on 2026-11-28: "every render path names the collection's
formats, which closes the event-reason bypass of `reasonReader`"; the event loop's bare `reject.Lookup`
(`service.go:226`) goes through `reasonReader`. The four #87 clauses are in its table, the wrapper in a new
`tusstore.go` that `newTusMount` (`tus.go:63-67`) composes.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The default is `generic` | `grep -c 'Default:     "generic"' internal/auth/config.go` | `0` | `1` |
| 2 | The runbook no longer names `kind` the default | ``grep -c 'is `kind` by default' docs/server-runbook.md`` | `1` | `0` |
| 3 | The default answers a stranger as a member | `go test ./internal/auth/ -run 'TestUnknownAddressDefaultsToGeneric' -v` | `[no tests to run]` | `--- PASS`, over an unset setting, a roster member, and a stranger |
| 4 | Event reasons name the formats, and create refuses early and exactly | `go test ./internal/intake/ -run 'TestServiceEventReason\|TestServiceCreateRefuses' -v` | `[no tests to run]` | `--- PASS` for `TestServiceEventReasonNamesTheFormats`, `TestServiceCreateRefusesAnUppercaseScheme`, `TestServiceCreateRefusesALongSourceNote`, `TestServiceCreateRefusesTooManyFilesUnlocked`, over a collection admitting FLAC and WAV with a `bad_extension` event, `HTTPS://` and `https://` URLs, a 2,049-byte note, and a manifest one past `MaxFiles` with the write lock held |
| 5 | A store fault names no path, and one file has one upload | `go test ./internal/intake/ -run 'TestTusStore' -v` | `[no tests to run]` | `--- PASS` for `TestTusStoreFaultNamesNoPath`, `TestTusStoreConcurrentCreates`, over a filestore whose directory is gone and two creates of one file at once |

Minutes: 60, by #26's rate for about 450 lines plus queueing. Time clause: 120 minutes.

### Task 4: `probe-states`

Name: probe-states
Tier: ask
Files: `internal/intake/service*.go`, `internal/intake/submission*.go`, `internal/intake/sweep*.go`, `internal/intake/startup*.go`, `internal/intake/worker*.go`, `internal/intake/accept*.go`, `internal/intake/probe*.go`, `internal/intake/intake*.go`, `internal/intake/stateevent_test.go`, `internal/ops/submissions.go`, `internal/ops/privilege.go`, `internal/ops/*_test.go`, `internal/ops/opshttp/**`, `internal/engine/matcher/candidate.go`, `internal/engine/matcher/candidate_test.go`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/servewire_test.go`, `cmd/dubplate-server/apisubmissions_test.go`
Parent: probe-pace

It adds `route_unlisted`, which takes the album form (artist, album, year) from `pushed_back` to `accepted` in
"Unlisted music", or `rejected` as a duplicate, with no second upload. Retry moves `pushed_back` and
`match_unavailable` to `matching`; cancel and the hold expiry take both. The stall rule (`sweep.go:127-166`) covers
`matching`, with the mail's wording unchanged. #88 joins `sweepNonces` (`servewire.go:173`, `:324`) at teardown. #193, Geoff
on 2026-11-29: "make `va` match beets, so requiring it filters nothing, and settle the three integer fields the same
way in the same change" (`candidate.go:54-68`). #87's backstop is in its table.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The operation is in the vocabulary and the contract | `grep -c route_unlisted internal/ops/submissions.go internal/ops/opshttp/openapi.yaml` | `:0` for each | at least `:1` for each |
| 2 | The action table covers the new states | `grep -cE 'statePushedBack\|stateMatchUnavailable' internal/intake/service_test.go` | `0` | at least `2`, and `TestServiceActionsFromEveryState` passes |
| 3 | Races, stall, restart, hold, and backstop hold | `go test ./internal/intake/ -run 'TestRace\|TestSweepStallsAMatchingAlbum\|TestRestartProbesAMatchingAlbum\|TestSweepExpiresHeldProbeStates\|TestCheckUnfinishesAfterThreeFailedCommits' -v` | `[no tests to run]` | `--- PASS` for each, over two identical albums racing through each of `matching` and `route_unlisted`, a stalled `matching` album with two live admins, a restart with one album in `matching`, both new states past the hold, and a commit failing three times |
| 4 | The nonce sweep is joined | `go test ./cmd/dubplate-server/ -run 'TestServeJoinsTheNonceSweep' -v` | `[no tests to run]` | `--- PASS`, over a started server closed with the sweep mid-tick |
| 5 | Required fields follow beets | `go test ./internal/engine/matcher/ -run 'TestRequiredFieldsFollowBeets' -v` | `[no tests to run]` | `--- PASS`, over non-VA releases with year, original year, and mediums at 0 |

Minutes: 90, by #27's rate for about 1,000 lines. Time clause: 180 minutes. If it runs long, the pull request lists
the #88 join and the backstop as unmet under `## For Geoff`, and both stay open in the backlog.

## Launching the chain

By `building-from-specs` "Chains", Geoff's session arms
`/loop 15m Run one chain tick for docs/specs/2026-12-08-intake-server.md, by building-from-specs "Chains".`

## Calls Claude made

- One shared `x/time/rate` pace, one request a second, gates every attempt; the deadline is 180 seconds.
- AC 25 becomes "probes in one process share one pace"; the design stays frozen.
- `Transliterate` stays in task 1: `Validate` refuses a nil one (`tunables.go:282-284`), and `Album` validates first
  (`autotag.go:40`).
- The cut keeps task 1 at 85 minutes and moves #193 to task 4. The `Tunables` split, next in the cut order, would
  push task 4 past 90 minutes, so it stays in the backlog for Geoff to place; nothing in this spec needs it.
- Production tunables set `Quiet`, since `ActionFor` yields `ActionApply` only there.
- The queue reads `matching` from the store, so task 4's restart item is a test.
- The User-Agent names the project, as beets does, so no setting is added.
- A missing table keeps `serve` running; the doctor row (`internal/unidecode/doctor.go:13`) fails.
- #191 joins task 3, which owns `service.go`; #88 joins task 4, since task 1 owns `servewire.go`.
- #190 is not built: no channel saves a collection allowlist.
- Tasks 3 and 4 both edit `service.go` and `service_test.go`, in different functions.
