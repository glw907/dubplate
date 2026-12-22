# Spec: launch hardening

Status: draft.

## Intent

Geoff, on 2026-12-21: "I have extra claude credits through Jan 3rd, so I'd like to accellerate development where
possible and consistant with continued high-quality output." Then: "Do the hardening chain and the decision-queue
design together." This chain runs beside the chain for `docs/specs/2026-12-19-member-state.md` (`member-state`), on
files that chain will not touch.

It takes part of milestone `launch`: #401, #395, #397, #396, #400, #402, #351, #43's `;` and case gaps, #398, #399,
#391, #385, #406, #388, #227, #433, and #347, read at master `89eb0f83`. Evidence is in
`docs/research/2026-12-21-launch-hardening.md` (`research`).

Goals: the store file alone yields no share link; shares and listeners are bounded; removal ends a member's shares and
app passwords; no log holds a share token or a pasted password; a stale app locks out only its own member at its own
address; media requests are rate-bound; copies cannot fill the state volume; the serve unit has a memory ceiling.

Non-goals: #390 (its callers are member-state's `held-mark`, and its unit-or-Landlock choice needs a design; it lands
before launch); #383, #386, #387, #394 (web or API); #408 (`sizing-bound`'s file); #389 (a new package needs a barred
`layers` row); #407 (a second migration, no private collection yet); #422 to #434 (member-state's); deploying.

Dropped, each for Geoff to reopen:

- #404: a barred test pins `WeekStreams: 4` (`internal/ops/opshttp/volume_test.go:263`), and rounding to 25 still
  lets a row's band crossings against `WeekStreams` bound a zip's track count.
- #384, a judgment call: the operator's backup holds the auth leaf (#198, #103), so a restore brings the epochs back too.
- #345: `deploy.sh` writes only to orpheus, and shell takes no behavior tests, so no workstation check can show it.

The work fails, even green, if a share token or a typed username reaches a log or a store column; a removed member's
share or app password works after a re-add; a refusal tells a hidden row from a missing one, or a removed member from a
wrong credential; or a task touches a barred path. Must-nevers: no task edits `BACKLOG.md`, `IDEAS.md`,
`docs/STATUS.md`, `.claude/**`, a shipped migration, or `corpus/cases/**`; no gated test calls a live service; no
session writes to orpheus; no task adds a member-facing string or a setting.

## Approaches

1. One task per area on disjoint files, linked by `Parent:` or `Hold:` where two share a file: the pick.
2. One task per item: declined; eight meet in three files and would serialize.
3. Folding into member-state's tasks: declined; a product-file amendment stops that chain.

## When it goes wrong

A removal's ends commit with its tombstone, by a trigger, or not at all. Each refusal reuses an existing code and text.

Limits, each a constant: 20 live shares a member; a cookieless listener counts once for each address key; a member's
`stream` and `download` share a bucket of 60 that refills 1 a second; a copy holds at most 512 MiB; copies stop under
10 percent free; the serve unit is held at 1,280 MiB and capped at 1,536 MiB, with `GOMEMLIMIT` at 1 GiB.

Spend: 40 percent all models and 8 Fable on 2026-12-21 (`research`); nine Opus tasks need 9 to 18 points, none on
Fable.

## Run rules

| Cause | Rule |
| --- | --- |
| A done item no task can meet | Every claim is a literal command run on `89eb0f83` (`research`, "Today's output of shared checks") |
| A product call with no precedent | Term 4 |
| A draft left after a complete body | Each goal names the body's sections and the ready mark |
| An Ask pull request waits for Geoff's merge | "Merge terms" |
| A clause expires with CI pending | Minutes are a build plus one CI run plus the heavy lane; no task plans under 65 or over 90 |
| Shared files serialize the night | `Parent:` and `Hold:` keep tasks that share a file apart; "The partition" keeps this chain off member-state's files |
| Shared slots | By the playback spec's reason for its two (`docs/specs/2026-12-16-playback.md:84`, Geoff, 2026-12-18), every full gate takes the one heavy lane: 1,521.5 minutes of lock wait across 52 pull requests since 2026-12-16, about 29 each, with actual minutes at p90 150 against a 130-minute clause for a 65-minute task (`research`, "Minutes"). So this chain keeps at most two of its own tasks working, and launches nothing while three task sessions in the repo's worktrees read `working`, member-state's included |
| The usage ceiling | The start prompt names 90 percent all models, so member-state's 95 percent wins when they compete |

Start conditions, checked at launch: master is green; this spec is approved and committed; the member-state chain may
be running; "Steps for Geoff's session" are done; the usage reading is under 90 percent.

## Merge terms

Geoff's advance word in this chain's tab: "Launch and merge each task as the launch-hardening spec's Merge terms
allow." A restarted chain session asks again. With the word, a tick applies these terms in place of `chains.md` "A tick" step 3's `"openFindings":0` and step 6's stop for a short
`task-score`, at step 4, to each task that is `done` or `blocked` with an open, non-draft pull request `<n>`. A child
launches only after its parent and every task its `Hold:` line names have merged, and it branches from master then, so
`outside` and `outpr` diff it against a master that holds its parent. A tick launches nothing while two of this spec's
tasks, or three `claude-sessions` rows whose `cwd` is under the repo's `.claude/worktrees/`, read `working`.

1. `gh pr checks <n> --repo glw907/dubplate` exits 0 on the head commit, or, for a change to `docs/` alone, which CI
   skips, reports no checks and `gated <n>` prints `ok`.
2. `taskscore <n>` prints `"verdict":"accept"` and `"unmet":0`, and `reviewed <n>` prints `same`. Open findings may be
   any number; term 4 sorts them.
3. `outpr <n> <task>` prints nothing, and `barredpr <n>` prints nothing.
4. `## For Geoff` holds no major item: a security finding rated High or above, an unmet goal item, a record other than
   0093 and 0094, an unnamed change to what a member or admin sees beyond the goal and the calls, a step left undone,
   or a Files amendment to a barred path or a product file. A product call is minor when the session took the option
   cheapest to undo and names the one passed over; a Files amendment to a test, fixture, or wiring file is minor when
   no path inside the list avoids it, as Geoff ruled for member-state on 2026-12-18.

An Ask task merges with `gh pr merge <n> --repo glw907/dubplate --merge` after `building-from-specs` "Merging" step 1
and step 2's checks, then steps 4 and 5. A conflicting pull request is sent back once by `chains.md` step 6. A failed
term, or a helper that prints `error:`, holds that pull request and its children only; the loop ends only when no
task works, none can launch, and every ready pull request fails a term. The chain commits nothing to master; minor
items go into the sitting note for Geoff's session to file.

The reviewer's verdict quotes the commit it read, and the body quotes it as `Reviewed <sha>`; `reviewed` checks that
line and the `task-score` against the head. The helpers, run from the main checkout:

```bash
spec=docs/specs/2026-12-21-launch-hardening.md; research=docs/research/2026-12-21-launch-hardening.md; R=glw907/dubplate
files() { sed -n "/^Name: $1\$/,/^Parent:/p" "$spec" | grep -E '^(Files|Exempt):' | grep -o '`[^`]*`' | tr -d '`'; }
barred() { sed -n '/^Barred:/p' "$spec" | grep -o '`[^`]*`' | tr -d '`'; }
body() { gh pr view "$1" --repo "$R" --json body --jq .body; }
headsha() { gh pr view "$1" --repo "$R" --json headRefOid --jq .headRefOid; }
section() { body "$1" | awk -v h="## $2" '/^## /{on=($0==h); next} on'; }
taskscore() { body "$1" | sed -n 's/.*<!-- task-score \(.*\) -->.*/\1/p' | jq -ce '{verdict,openFindings,unmet}' 2>/dev/null || echo "error: no task-score"; }
reviewed() { local b h; b=$(body "$1" | grep -o '"reviewedSha": *"[0-9a-f]\{40\}"' | grep -o '[0-9a-f]\{40\}'); h=$(headsha "$1"); if [ -z "$b" ] || [ -z "$h" ]; then echo "error: empty read"; elif [ "$b" != "$h" ]; then echo "differs: $b $h"; elif body "$1" | grep -qF "Reviewed $h"; then echo same; else echo "error: no Reviewed $h line"; fi; }
outpr() { local g d p x ok; mapfile -t g < <(files "$2"); [ "${#g[@]}" -gt 0 ] || { echo "error: no Files for $2"; return 1; }; d=$(gh pr diff "$1" --repo "$R" --name-only) && [ -n "$d" ] || { echo "error: no diff for $1"; return 1; }; while read -r p; do ok=; for x in "${g[@]}"; do [[ $p == $x ]] && { ok=1; break; }; done; [ -n "$ok" ] || echo "$p"; done <<< "$d"; }
barredpr() { local g d p x; mapfile -t g < <(barred); [ "${#g[@]}" -gt 0 ] || { echo "error: no Barred line"; return 1; }; d=$(gh pr diff "$1" --repo "$R" --name-only) && [ -n "$d" ] || { echo "error: no diff for $1"; return 1; }; while read -r p; do for x in "${g[@]}"; do [[ $p == $x ]] && { echo "$p"; break; }; done; done <<< "$d"; }
```

`research` gives each helper's output on merged pull requests.

## The partition

These globs are member-state's unmerged Files lines on 2026-12-21, `fe-alert` (#155) included. No task here changes a
path they match, and `barredpr` reads this line.

Barred: `web/**`, `internal/webapp/**`, `internal/harness/subsonic/data/openapi/**`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/routes*.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`, `cmd/dubplate-server/rendered*_test.go`, `cmd/dubplate-server/collab*_test.go`, `cmd/dubplate-server/removed*_test.go`, `internal/ops/**`, `internal/archtest/layering_test.go`, `internal/intake/**`, `internal/pictures/**`, `internal/catalog/duplicate*`, `internal/catalog/cover*`, `internal/catalog/adder*`, `internal/engine/tagio/**`, `internal/member/display*`, `internal/subsonic/art*`, `internal/playlist/ops*.go`, `internal/playlist/playlistops/**`, `internal/notes/ops*.go`, `internal/notes/notesops/**`

Record 0094's trigger could also carry #424, which `playlist-ops` owes; this spec leaves `playlist_collaborators` alone.

## Sources

| Claim | Label and source |
| --- | --- |
| `url` is required in a share | documented: `openapi.json`, `Share.required` |
| `DROP COLUMN` keeps the other columns and the foreign keys | probe: `research`, "Dropping the token column"; documented: SQLite, "ALTER TABLE DROP COLUMN" |
| A shipped migration cannot change | source: `internal/store/schema_test.go:328` pins each file's hash; record 0059 |
| An owner writes its table; triggers already write in migrations | documented: record 0033; source: `TestTablesAreWrittenOnlyByTheirOwner` scans Go only; `0017_wire_ids.sql:31`, `0018_search.sql:20-30` |
| A removed member's API key answers error 40 today | source: `byKey` finds the live row (`internal/apppass/verify.go:257-262`), `admit` refuses it as removed (`:180`), and `internal/subsonic/auth.go:56` maps `ErrRefused` to wrong credentials; an unknown key is `ErrUnknownKey`, error 44 (`auth.go:54`) |
| An open with `O_NONBLOCK` does not wait on a FIFO | source: `internal/intake/folder.go:366-368`; documented: open(2), "O_NONBLOCK" |
| `time-sync.target` is ordered after, never pulled in | documented: systemd.special(7), quoted in `research` |
| `MemoryHigh=` is the main control, `MemoryMax=` the last line | documented: systemd.resource-control(5), "MemoryMax=" |
| ffmpeg's `-fs` cuts each output just past a byte count and exits 0 | probe: `research`, "ffmpeg's size limit" |
| orpheus's memory, disk, and time services | probe: read-only ssh as `geoff`, `research` |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| A share token derived under record 0083's key keeps `getShares` whole, the least proven | `share-store` launches at the first tick; its claim 2 pins a literal vector |
| No member holds a share today, so 0022 may end every existing one | no deploy has run (`docs/STATUS.md`, "Current state") |
| `internal/member` cannot import `internal/share` or `internal/apppass` | probe: their in-package tests, and `catalog`'s and `volume`'s, import `member`, so each would form a test import cycle (`research`) |

## Files

Searches, counts, and hits are in `research`, "Searches behind the file list". Each task's `Packages:` line is the
list `nonet` runs.

## Commands against the denials log

`research` lists the 19 refusals since 2026-11-21. Tasks edit with the Edit tool, never reset, and keep to their own
worktree.

## Calls Claude made

1. #401: a share's token derives from its id under a subkey of record 0083's key, and only its lookup is stored
   (record 0093), since `getShares` must answer `url`.
2. Migration 0022 drops `shares.token` and marks each live share deleted at its creation, since none can be derived.
3. After a key is replaced, a share stays live and unlisted until it expires, at most 30 days.
4. #395: 20 live shares a member, counted and inserted in one write transaction; the 21st answers error 0 `The server
   could not keep the share.`, logged at `INFO`.
5. #397: a request with no well-formed cookie counts under its address key alone.
6. #406: both copies of `openRegular` open with `O_NONBLOCK`, as `intake/folder.go:368` does.
7. #396 and #400: migration 0023's trigger on `users` ends the member's live shares and app passwords at the
   tombstone's time, inside the removal's transaction (record 0094).
8. The trigger keeps each revoked lookup in a new `app_password_retired`, which `byKey` answers as `ErrRefused`, so a
   removed member's key keeps error 40.
9. #402: a refused path under the exact prefix and a registered subtree logs those two segments and `...[<n> bytes]`;
   any other logs its first segment, cut to 64 bytes.
10. #351: every answer carries `Cross-Origin-Opener-Policy: same-origin`; `web/src` uses no cross-origin opener.
11. #43: a path with `;` in any segment, or a prefix matching only without case, is refused with 400.
12. #398: the member limit keys on the user id, as `verify.go:160` does, plus the address key.
13. #399: `stream` and `download` share one bucket a member; an empty bucket answers error 0 `The server could not read
    the file.` at once.
14. #388: a refused credential logs `username_sha256`, 12 hex characters, at `INFO`.
15. #391: ffmpeg's `-fs` caps each copy at 512 MiB, and the encoder fails an output at the cap, since ffmpeg exits 0.
16. No encode starts under 10 percent free, household-it's 90 percent line (`servers.md:168`), read before each encode.
17. #227 and #433: `MemoryHigh=1280M`, `MemoryMax=1536M`, `Environment=GOMEMLIMIT=1GiB`, and `After=time-sync.target`
    sit in the unit, since ffmpeg shares serve's cgroup and `GOMEMLIMIT` is no dubplate setting.
18. #385: a doctor row, `app password key`, reads the key file without minting.
19. Each new package-level test identifier takes its task's name as a prefix (#434).
20. Screened out as records: the share cap, the `;` and case refusals, and every number.

## Backlog sweep

Scoped to `### launch` items this spec names and the On touch items its Files match. `check-backlog --due` printed
`BACKLOG.md:1236: #221 carries no date`, so a full sweep is due. Approval lands these verdicts.

| Item | Verdict |
| --- | --- |
| #401, #395, #397, #406, #396, #400, #402, #351, #398, #399, #388, #391, #385, #227, #433, #347 | fold: the task that names it |
| #43 | reword: the percent-encoding revisit stays; the `;` and case gaps fold into `serve-headers` |
| #404, #384, #345 | keep, each with its reason under "Dropped" |
| #15, #186, #149, #171 | keep |

## Backlog filings at approval

Geoff's session files these from `research`:

- `launch` capacity: orpheus's library is 43.5 GB and its copies about 30.5 GB, against 38.99 GB free.
- household-it's backlog: `chrony-wait.service` is disabled on orpheus, so `After=time-sync.target` orders nothing
  until household-it enables it.
- #404 reopened: its remedy needs a design that a row's band crossings cannot bound, and a test in `internal/ops`.

## Proposed records

`research`, "Proposed records", holds each in full. Approval accepts them, and the task named writes each as
`Accepted` in its first commit. Numbers 0095 to 0099 stay reserved; the decision-queue design starts at 0100.

| Record | Choice |
| --- | --- |
| 0093, `share-store` | A share's token is HMAC-SHA256 over its id under a labeled subkey of record 0083's key, cut to 16 bytes; `shares` keeps only its lookup |
| 0094, `removal-cleanup` | A trigger on `users` ends a removed member's shares and app passwords in the removal's transaction, and keeps each retired lookup so its key still answers as refused |

## Words

No member-facing string is added. Refusals reuse two existing error 0 texts; the doctor rows are operator text.

## Tasks

Stops: every merge is covered by Geoff's advance word, so the chain stops only where a merge term fails.
`share-caps` and `removal-cleanup` build on `share-store`; `media-bound` holds on `share-store`, and `signin-key` on
`removal-cleanup`. The rest launch as slots free, in table order.

| Task | Tier | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
| `share-store` | ask | none | none | 90 | web-auth-security | Opus |
| `share-caps` | ask | `share-store` | none | 85 | web-auth-security | Opus |
| `removal-cleanup` | ask | `share-store` | none | 85 | web-auth-security | Opus |
| `media-bound` | ask | none | `share-store` | 85 | web-auth-security | Opus |
| `serve-headers` | ask | none | none | 80 | web-auth-security | Opus |
| `signin-key` | ask | none | `removal-cleanup` | 75 | web-auth-security | Opus |
| `key-doctor` | ask | none | none | 75 | web-auth-security | Opus |
| `copy-cap` | ask | none | none | 85 | web-auth-security | Opus |
| `serve-unit` | ask | none | none | 65 | web-auth-security | Opus |

The critical path, `share-store`, `removal-cleanup`, then `signin-key`, plans 250 minutes; the nine plan 725. Each
touches an Ask-only glob (`claude-show-merge --ask-only glw907/dubplate`).

`standards:diff-reviewer` reads every task. Go tasks build test-first with mutation proofs and load `go-conventions`;
`serve-unit` loads `vps-conventions`. Outside input is every request's path and query and the share cookie; nothing
trusts it.

A `-run` pattern names one test, whose subtests carry the cases; `\|` is a shell pipe; `T` is the task's name and `B`
is `$(git merge-base origin/master HEAD)`. A new test prints `[no tests to run]` today. Each "tests can fail" row names
each mutation with the test that must fail.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passed on the head | `bash scripts/gate.sh --merge`, by `dubplate-build` "Full-suite home"; then `gated <n>` | not run | `ok` |
| CI passes on the head | `gh pr checks <n>` | no pull request | exit 0 |
| The review read the head | `reviewed <n>` | no pull request | `same` |
| Changes stay in Files | `outside "$T"` | nothing | nothing |
| The partition holds | `inbarred` | nothing | nothing |
| The ledgers are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude corpus/cases; git diff --diff-filter=DMR --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The exclusions only shrink | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| No Go test reaches the network | `nonet $(pkgs "$T")`, for a task whose `Packages:` line names any | one `ok` line per package, no `[no test files]` | one `ok` line per listed package, none holding `[no test files]`, and no `--- SKIP` line |
| Owners and layers hold | `go test ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `go test ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |
| Each listed mutation fails its test | `fails <n> "$T"` | no pull request | `<k> of <k>`, with `k` the row's count, and no `unproven:` line |

The helpers, beside those under "Merge terms":

```bash
outside() { mapfile -t x < <(files "$1" | sed 's/^/:(exclude,glob)/'); git diff --name-only "$B" -- . "${x[@]}"; }
inbarred() { mapfile -t x < <(barred | sed 's/^/:(glob)/'); git diff --name-only "$B" -- "${x[@]}"; }
pkgs() { sed -n "/^Name: $1\$/,/^### /p" "$spec" | sed -n 's/^Packages: //p' | grep -o '`[^`]*`' | tr -d '`'; }
listed() { sed -n "/^Name: $1\$/,/^### /p" "$spec" | grep 'The tests can fail' | grep -oE '`[a-z0-9-]+` \(`Test[A-Za-z0-9_]+`\)' | tr -d '`()'; }
fails() { local ok=0 all=0 name test; while read -r name test; do all=$((all+1)); if section "$1" Proofs | awk -v m="$name" -v t="$test" '/^#* *Mutation: /{s=$0; sub(/^#* *Mutation: /,"",s); on=(s==m); next} on && $0 ~ ("--- FAIL: " t "([/ ]|$)") {hit=1} END{exit !hit}'; then ok=$((ok+1)); else echo "unproven: $name"; fi; done < <(listed "$2"); echo "$ok of $all"; }
firstrec() { c=$(git log --reverse --format=%H "$B"..HEAD | head -1); git show "$c:$(git ls-files "docs/decisions/$1-*.md")" | grep -A2 '^## Status'; }
recmatch() { local f d r; f=$(git ls-files "docs/decisions/$1-*.md"); d=$(awk -v h="### $((10#$1))." 'index($0,h)==1{on=1;next} /^### /{on=0} on&&/^`## Decision`/{grab=1; sub(/^`## Decision` /,"")} grab&&/^$/{exit} grab{print}' "$research" | tr '\n' ' ' | tr -s ' ' | sed 's/ $//'); [ -n "$d" ] || { echo "error: no proposed record $1"; return 1; }; r=$(awk '/^## Decision$/{on=1;next} /^## /{on=0} on' "$f" | tr '\n' ' ' | tr -s ' ' | sed 's/^ //; s/ $//'); if [ "$r" = "$d" ]; then echo match; else echo "no match"; fi; }
gated() { h=$(headsha "$1"); s=$(section "$1" Gate); if [ -z "$h" ] || [ -z "$s" ]; then echo "error: empty read"; elif grep -qF "$h" <<< "$s" && grep -qE '^gate exit: 0 \(log: /tmp/cairn-gate-[0-9]+/[0-9a-f]+/gate\.log, [0-9]+ lines\)$' <<< "$s"; then echo ok; else echo "no gate run on $h"; fi; }
nonet() { u=$(id -u); unshare -rn sh -c "ip link set lo up && exec unshare --map-user=$u --map-group=$u -U \
  env GOTOOLCHAIN=local GOPROXY=off go test -count=1 -v $*" 2>&1 | grep -E '^(ok|FAIL)|--- SKIP'; }
```

Each goal also holds: the body carries the `From spec` line, `## Gate`, `## Proofs`, `## Review` with `Reviewed
<sha>`, and the `task-score` comment, and the pull request is ready. `## Proofs` opens each mutation with `Mutation:
<name>` and the named test's output.

### Task 1: `share-store`

Name: share-store
Tier: ask
Files: `docs/decisions/0093-*.md`, `internal/store/migrations/0022_share_lookup.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `internal/apppass/key.go`, `internal/apppass/sharekey_test.go`, `internal/share/share.go`, `internal/share/route.go`, `internal/share/*_test.go`, `internal/subsonic/server.go`, `internal/subsonic/shares*.go`, `internal/volume/share_test.go`, `cmd/dubplate-server/playbackwire.go`, `cmd/dubplate-server/playbackwire_test.go`, `cmd/dubplate-server/share_route_test.go`, `cmd/harness/rest_contract_shares_test.go`
Parent: none
Packages: `./internal/apppass/`, `./internal/share/`, `./internal/store/`, `./internal/subsonic/`, `./internal/volume/`, `./cmd/dubplate-server/`, `./cmd/harness/`

Record 0093 first, then calls 1 to 3. `LoadKey` keeps a subkey, HMAC-SHA256 under the key's bytes of
`dubplate share link v1`, and `(*Key).ShareToken(id.ID)` returns the first 16 bytes of HMAC-SHA256 over the id under
it. `share.Config` and `subsonic.Config` take that function; with none, `createShare` answers error 0 `The server
could not keep the share.` and `getShares` lists nothing. `wirePlayback` loads the key once for sign-in and shares.
The route finds a share by its lookup alone.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The record is the one approved | `firstrec 0093`; `recmatch 0093`; `bash scripts/check-records.sh` | no such file; no such file; `check-records.sh: 92 records checked, 0 problems.` | `Accepted`; `match`; `check-records.sh: 93 records checked, 0 problems.` |
| 2 | The token is derived | `go test ./internal/apppass/ -run '^TestShareToken$' -v` | `[no tests to run]` | `--- PASS`: a key file of bytes `0x00` to `0x1f` and a share id of bytes `0x00` to `0x0f` give `317609c0672c7f8b886f9a4f1a5bdd30`, the link fragment `s=MXYJwGcsf4uIb5pPGlvdMA` |
| 3 | Only the lookup is stored | `go test ./internal/store/ -run '^TestShareLookupMigration$' -v` | `[no tests to run]` | `--- PASS`: a store migrated through 0021 holds one live share created at `500` and one deleted at `1000`; after 0022 it has no `token` column, the live share's `deleted_at` is `500`, and the other's is still `1000` |
| 4 | The link survives a listing | `go test ./internal/share/ -run '^TestShareLinkDerived$' -v` | `[no tests to run]` | `--- PASS`: `Create`'s token resolves on the route; `List` returns the same token; `List` under a second key leaves the share out, and the route still resolves the first token |
| 5 | No code reads a token column | `grep -cE 's\.token\|, token, lookup' internal/share/share.go internal/share/route.go` | `2` and `1` | `0` and `0` |
| 6 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractShares$' -v` | `--- PASS` | `--- PASS` |
| 7 | The tests can fail | `fails <n> share-store` | no pull request | `3 of 3`: `list-no-check` (`TestShareLinkDerived`), `old-shares-live` (`TestShareLookupMigration`), `label-changed` (`TestShareToken`) |

### Task 2: `share-caps`

Name: share-caps
Tier: ask
Files: `internal/share/share.go`, `internal/share/route.go`, `internal/share/route_limit.go`, `internal/share/*_test.go`, `internal/subsonic/shares*.go`
Parent: share-store
Packages: `./internal/share/`, `./internal/subsonic/`

Calls 4, 5, and the share half of 6. `share.Create` counts live shares and inserts in one write transaction and returns a
new `ErrCapped`, which `shareFailed` answers by call 4.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A member keeps 20 live shares | `go test ./internal/subsonic/ -run '^TestShareCap$' -v` | `[no tests to run]` | `--- PASS`: the 21st `createShare` answers error 0 `The server could not keep the share.`, and its one log record's level is `INFO`; at 19 live shares, two concurrent `createShare` calls leave `20` live and one refused; after one share expires and one is deleted, two more succeed; another member's first share succeeds |
| 2 | A cookieless listener counts once an address | `go test ./internal/share/ -run '^TestCookielessListenerCountsOnce$' -v` | `[no tests to run]` | `--- PASS`: three cookieless audio GETs from `192.0.2.7` leave the share's listener count at `1`; one more from `198.51.100.9` makes it `2`; one each from `2001:db8::1` and `2001:db8::2` makes it `3`; a GET carrying the cookie the metadata answer set makes it `4` |
| 3 | A FIFO does not hold the route | `go test ./internal/share/ -run '^TestShareRouteFIFO$' -v` | `[no tests to run]` | `--- PASS`: a FIFO at a copy's path answers within 2 seconds with the status a directory at that path answers |
| 4 | The tests can fail | `fails <n> share-caps` | no pull request | `4 of 4`: `cap-removed` (`TestShareCap`), `count-outside-tx` (`TestShareCap`), `cookie-key` (`TestCookielessListenerCountsOnce`), `no-nonblock` (`TestShareRouteFIFO`) |

### Task 3: `removal-cleanup`

Name: removal-cleanup
Tier: ask
Files: `docs/decisions/0094-*.md`, `internal/store/migrations/0023_removal_ends_access.sql`, `internal/store/*_test.go`, `internal/store/testdata/**`, `cmd/dubplate-server/olderstore_test.go`, `internal/member/removal_test.go`, `internal/apppass/apppass.go`, `internal/apppass/verify.go`, `internal/apppass/verify_test.go`
Parent: share-store
Packages: `./internal/store/`, `./internal/member/`, `./internal/apppass/`, `./cmd/dubplate-server/`

Record 0094 first, then calls 7 and 8. The trigger fires `AFTER UPDATE OF tombstoned_at ON users` when the old value is
NULL and the new one is not. `app_password_retired` (`lookup` BLOB primary key, 32 bytes) joins `tableOwners` under
`internal/apppass`. When `byKey`'s live-row query (`verify.go:257-262`) finds no row, it looks for the lookup there and
returns `ErrRefused` on a hit, `ErrUnknownKey` otherwise. `TestVerify`'s "a removed member is refused"
(`verify_test.go:114`) keeps its `ErrRefused`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The record is the one approved | `firstrec 0094`; `recmatch 0094` | no such file; no such file | `Accepted`; `match` |
| 2 | Removal ends shares and app passwords | `go test ./internal/member/ -run '^TestRemovalEndsSharesAndAppPasswords$' -v` | `[no tests to run]` | `--- PASS`: after `RemoveMember`, each of the member's live shares has `deleted_at` the removal time, and each live app password has `revoked_at` the removal time and `secret` and `lookup` NULL; a share deleted at `1000` keeps `1000`; a password revoked at `2000` keeps `2000`; another member's rows are unchanged; after a re-add none is live; with a `Revoke` that fails, every row is as before |
| 3 | A removed member's key answers as refused | `go test ./internal/apppass/ -run '^TestRemovedKeyRefused$' -v`; `go test ./internal/apppass/ -run '^TestVerify$' -v` | `[no tests to run]`; `--- PASS` | `--- PASS`: after removal the member's API key returns `ErrRefused` and not `ErrUnknownKey`, a never-issued key returns `ErrUnknownKey`, and after a re-add the old key still returns `ErrRefused`; `--- PASS` |
| 4 | The tests can fail | `fails <n> removal-cleanup` | no pull request | `3 of 3`: `no-share-update` (`TestRemovalEndsSharesAndAppPasswords`), `fires-on-any-update` (`TestRemovalEndsSharesAndAppPasswords`), `no-retired-lookup` (`TestRemovedKeyRefused`) |

### Task 4: `media-bound`

Name: media-bound
Tier: ask
Files: `internal/subsonic/media.go`, `internal/subsonic/media*_test.go`, `internal/subsonic/medialimit*.go`, `internal/subsonic/server.go`, `internal/subsonic/system_test.go`, `internal/subsonic/refused*_test.go`
Parent: none
Hold: share-store
Packages: `./internal/subsonic/`

Calls 13, the subsonic half of 6, and 14. The bucket keys on the member's user id under `cfg.Now`, so a fixed clock
pins it. `TestRefusalLogIsBounded` (`system_test.go:272`) asserts the username's 64-rune cut; this task makes it assert
the hash.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Media requests share one bucket a member | `go test ./internal/subsonic/ -run '^TestMediaRateBound$' -v` | `[no tests to run]` | `--- PASS`, under a fixed clock: member A's 30 `stream` requests through app password P1 and 30 `download` requests through P2 answer audio; A's 61st, a `stream` through P2, answers error 0 `The server could not read the file.`; member B's `stream` answers audio; after the clock moves 5 seconds, A's next 5 requests answer audio and the 6th is refused |
| 2 | A FIFO does not hold a stream | `go test ./internal/subsonic/ -run '^TestServedFIFO$' -v` | `[no tests to run]` | `--- PASS`: a FIFO at a track's path answers error 0 `The server could not read the file.` within 2 seconds |
| 3 | A typed username stays out of the log | `go test ./internal/subsonic/ -run '^TestRefusedUsernameNotLogged$' -v` | `[no tests to run]` | `--- PASS`: a refused sign-in as `pasted-secret-value` logs one record, level `INFO`, holding no such text and `username_sha256` `547e4d5c6428` |
| 4 | The tests can fail | `fails <n> media-bound` | no pull request | `4 of 4`: `no-bucket` (`TestMediaRateBound`), `bucket-per-password` (`TestMediaRateBound`), `no-nonblock` (`TestServedFIFO`), `username-typed` (`TestRefusedUsernameNotLogged`) |

### Task 5: `serve-headers`

Name: serve-headers
Tier: ask
Files: `internal/serve/shell.go`, `internal/serve/shell_test.go`, `internal/serve/headers.go`, `internal/serve/headers_test.go`, `internal/serve/normalize.go`, `internal/serve/normalize_test.go`, `internal/serve/doc.go`
Parent: none
Packages: `./internal/serve/`

Calls 9 to 11. The refusals sit in the shell's normalize layer (record 0057), so each writes a refusal record.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | No token reaches the refusal log | `go test ./internal/serve/ -run '^TestRefusalLogKeepsNoSecret$' -v` | `[no tests to run]` | `--- PASS`, with a subtree `share` under `/anchor` and token `MXYJwGcsf4uIb5pPGlvdMA`: a refused `/anchor/share/<token>/audio/00112233445566778899aabbccddeeff` logs `/anchor/share/...[`; a refused `/ANCHOR/share/<token>` logs `/ANCHOR...[`; a refused `/anchor;x/share/<token>` logs `/anchor;x...[`; a refused `/anchor/share;<token>` logs `/anchor...[`; no record holds the token; `TestRefusalLogBoundsThePath` passes |
| 2 | Every answer carries COOP | `go test ./internal/serve/ -run '^TestCrossOriginOpenerPolicy$' -v` | `[no tests to run]` | `--- PASS`: the `Cross-Origin-Opener-Policy` header of a 200 from a subtree, a 404 for an unclaimed path, and a 400 refusal, each read from the shell's recorded response, is `same-origin` |
| 3 | Ambiguous paths are refused | `go test ./internal/serve/ -run '^TestRefusesAmbiguousPaths$' -v` | `[no tests to run]` | `--- PASS`: `/anchor;x/echo/a`, `/anchor/echo;x/a`, `/anchor/echo/a;b`, `/ANCHOR/echo/a`, and `/Anchor/echo/a` each answer 400 with one refusal record and never reach the subtree, and `/anchor/echo/a` reaches it (today 404, 404, 200, 404, 404, 200 by `research`'s probe) |
| 4 | The tests can fail | `fails <n> serve-headers` | no pull request | `4 of 4`: `path-whole` (`TestRefusalLogKeepsNoSecret`), `variant-path-whole` (`TestRefusalLogKeepsNoSecret`), `no-coop` (`TestCrossOriginOpenerPolicy`), `no-semicolon-rule` (`TestRefusesAmbiguousPaths`) |

### Task 6: `signin-key`

Name: signin-key
Tier: ask
Files: `internal/apppass/limit.go`, `internal/apppass/limit_test.go`, `internal/apppass/verify.go`, `internal/apppass/verify_test.go`
Parent: none
Hold: removal-cleanup
Packages: `./internal/apppass/`

Call 12: the member bucket's key is `string(c.user[:])`, a newline, and the address key `addressKey` already computes,
never the typed username. `TestSignInLimits`' subtests "10 failures for one member" (`limit_test.go:97`) and "an
unchecked refusal spends nothing" (`:162`) spread failures over many addresses and depend on the old lockout, so both
change to one address.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A stale app locks out only its address | `go test ./internal/apppass/ -run '^TestSignInLimitKeys$' -v` | `[no tests to run]` | `--- PASS`: after 10 failures for amy from `192.0.2.7`, amy's right password from there is refused unchecked and from `198.51.100.9` signs in; failures sent as `AMY` spend the same bucket as `amy`; `2001:db8::1` and `2001:db8::2` share one bucket |
| 2 | The other limits stand | `go test ./internal/apppass/ -run '^TestSignInLimits$' -v` | `--- PASS`, six subtests | `--- PASS`, six subtests, whose literal outcomes are these: after 10 failures from `192.0.2.1`, amy's right password there is refused, her right key from `198.51.100.2` signs in, and the password signs in after 61 seconds; after 30 failures for unknown names at `192.0.2.9`, amy's password and an unknown key there are refused, her password from `192.0.2.10` signs in, and her password there signs in after 61 seconds; 30 unknown keys over one IPv6 /64 refuse the right key there and not from another /64; after 10 failures from `192.0.2.7`, 40 unchecked tries there and then the right key there signs in; 40 concurrent right passwords and 40 after all sign in; a full map of two keeps `b` spent and evicts refilled `a` |
| 3 | The tests can fail | `fails <n> signin-key` | no pull request | `2 of 2`: `no-address` (`TestSignInLimitKeys`), `typed-name` (`TestSignInLimitKeys`) |

### Task 7: `key-doctor`

Name: key-doctor
Tier: ask
Files: `internal/apppass/doctor.go`, `internal/apppass/doctor_test.go`, `internal/apppass/facts*.go`, `cmd/dubplate-server/doctor.go`, `cmd/dubplate-server/doctor_test.go`, `cmd/dubplate-server/doctorrows_test.go`
Parent: none
Packages: `./internal/apppass/`, `./cmd/dubplate-server/`

Call 18. An `apppass.Facts` reader joins `store.Doctor`'s one inspection and counts live app passwords by key id; the
row reads `auth/app-passwords.key` through `readKey` and never mints.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The row names each key state | `go test ./internal/apppass/ -run '^TestKeyRow$' -v` | `[no tests to run]` | `--- PASS`, literal rows: key present and every live password under it, `ok`; no key and no password, `ok`; no key and 2 passwords, failed, `auth/app-passwords.key is missing; serve will mint a new key, and 2 app passwords will stop working`; 3 passwords under another id, failed, `3 app passwords are sealed under another key; auth/app-passwords.key was replaced`; mode 0644, failed, `auth/app-passwords.key: mode 644, want 600`; 31 bytes, failed, `auth/app-passwords.key: 31 bytes, want 32` |
| 2 | Doctor prints it | `go test ./cmd/dubplate-server/ -run '^TestDoctorNamesTheAppPasswordKey$' -v` | `[no tests to run]` | `--- PASS`: two doctor runs over one environment with 2 live passwords, the first with no key file and the second with it, print outputs that differ only in the `app password key` line, `ok` in the second and the missing-key text in the first; the first exits non-zero, and no key file exists after it |
| 3 | The tests can fail | `fails <n> key-doctor` | no pull request | `2 of 2`: `row-mints` (`TestDoctorNamesTheAppPasswordKey`), `any-key-id` (`TestKeyRow`) |

### Task 8: `copy-cap`

Name: copy-cap
Tier: ask
Files: `internal/copies/encode.go`, `internal/copies/sweep.go`, `internal/copies/space*.go`, `internal/copies/doctor.go`, `internal/copies/*_test.go`
Parent: none
Packages: `./internal/copies/`

Calls 15 and 16. The cap and the floor are constants that `NewEncoder` copies onto the encoder, with free space read by
`unix.Statfs` on the leaf before each encode, so a test in the package sets a small cap and a fake reader.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Only a rung past the cap fails | `go test ./internal/copies/ -run '^TestCopySizeCap$' -v` | `[no tests to run]` | `--- PASS`: each output's arguments carry `-fs 536870912`; with the cap at 300,000 bytes, a 10-second track's encode fails with an error that names `256.mp3` and no other rung, and leaves no copy and the failed mark; at the shipped cap it makes all six |
| 2 | The floor holds encodes | `go test ./internal/copies/ -run '^TestFreeSpaceFloor$' -v` | `[no tests to run]` | `--- PASS`: the real reader on a temporary directory gives a size above 0 and free space at most the size; a reading of exactly 10 percent free encodes, and 1 byte less runs no ffmpeg; a reader that answers 50 percent and then 9 percent stops a sweep of three tracks after the first, with one log record; the `lossy copies` row names the floor while under it |
| 3 | The tests can fail | `fails <n> copy-cap` | no pull request | `3 of 3`: `no-size-check` (`TestCopySizeCap`), `floor-once` (`TestFreeSpaceFloor`), `floor-off-by-one` (`TestFreeSpaceFloor`) |

### Task 9: `serve-unit`

Name: serve-unit
Tier: ask
Files: `systemd/dubplate-server-serve.service`
Parent: none
Packages: none

Call 17, and #347's comment: `# serve uses no SysV or POSIX IPC. On stop, the music user's IPC objects are
removed once no unit runs as music.` The memory lines name the decode peak, ffmpeg's share of the cgroup, and
orpheus's 7.58 GiB; the ordering line names `chrony-wait.service`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The lines are in | `grep -cE '^(MemoryHigh=1280M\|MemoryMax=1536M\|Environment=GOMEMLIMIT=1GiB\|After=time-sync.target)$' systemd/dubplate-server-serve.service`; `grep -c 'once no unit runs as music' systemd/dubplate-server-serve.service` | `0`; `0` | `4`; `1` |
| 2 | The unit verifies | `systemd-analyze verify --recursive-errors=no systemd/dubplate-server-serve.service` | one line, `Command /usr/local/bin/dubplate-server is not executable` | the same one line |
| 3 | The check can fail | the same command on a copy with `MemoryMax=1536Q`, quoted under `## Proofs` | a second line, `Invalid memory limit '1536Q', ignoring` | the same |

## Launching the chain

Once the start conditions hold and Geoff gives the advance word, the STATUS launch prompt:

`Start the chain for docs/specs/2026-12-21-launch-hardening.md by building-from-specs "Chains" with a usage ceiling of 90 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-21-launch-hardening.md, by building-from-specs "Chains".`

## Steps for Geoff's session

- Through `claude-infra`, before `removal-cleanup` launches: `dubplate-build`'s risk map gains `internal/member/**`.
  The Ask-only list already carries every package here.
- On approval, the backlog edits under "Backlog sweep" and the filings under "Backlog filings at approval".
