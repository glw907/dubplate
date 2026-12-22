# Spec: launch hardening

Status: draft.

## Intent

Geoff, on 2026-12-21: "I have extra claude credits through Jan 3rd, so I'd like to accellerate development where
possible and consistant with continued high-quality output." Then: "Do the hardening chain and the decision-queue
design together." This chain runs unattended on this repo while the chain for
`docs/specs/2026-12-19-member-state.md` (`member-state`) still runs, on files that chain will not touch.

It takes part of milestone `launch` without closing it: #401, #395, #397, #396, #400, #402, #351, #43's `;` and case
gaps, #398, #399, #404, #391, and #385, with the unplaced #406, #388, #227, and #433, and the On touch #347. Code is
read at master `89eb0f83`. Evidence, probes, the proposed record, and the sweep are in
`docs/research/2026-12-21-launch-hardening.md` (`research`).

Goals: a store or restore copy yields no share link; shares and listeners are bounded; removal ends a member's shares
and app passwords; no log holds a share token or a pasted password; a stale app locks out only its own member at its
own address; media requests are rate-bound; served volume reveals no album's size; copies cannot fill the state volume;
the serve unit has a memory ceiling.

Non-goals: #390 (its callers are member-state's `held-mark`, and the unit-or-Landlock choice wants its own design; it
follows this spec and lands before launch); #383, #386, #387, #394 (web or API); #408 (`sizing-bound`'s file); #389 (a
new package needs a row in the barred `layering_test.go`); #407 (a second migration, and no private collection yet);
#384 and #345 ("Items left out"); #422 to #434 (member-state's findings); deploying, or writing to orpheus.

The work fails, even green, if a share token or a typed username reaches a log or a store column; a removed member's
share or app password works after a re-add; a refusal tells a hidden row from a missing one; or a task touches a path
"The partition" bars. Must-nevers: no task edits
`BACKLOG.md`, `IDEAS.md`, `docs/STATUS.md`, `.claude/**`, a shipped migration, `corpus/cases/**`, or a barred path; no
gated test calls a live service; no session writes to orpheus; no task adds a member-facing string or a setting. Every
new limit is a constant in code, since a setting would show on "Server settings".

## Approaches

1. One task per area on disjoint files, linked by `Parent:` or `Hold:` where two share a file: the pick.
2. One task per backlog item: declined. Eight meet in `internal/share/route.go`, `internal/subsonic/server.go`, or
   `internal/apppass`, and each pair would serialize.
3. Folding the fixes into member-state's open tasks: declined. A Files amendment to a product file stops that chain.

## When it goes wrong

Each removal write commits with the tombstone or not at all. Each refusal reuses an existing code and text.

Limits, each a constant: a member keeps 20 live shares; a cookieless listener counts once for each address key; a
member streams or downloads at 1 request a second with a burst of 60, and waits at most 10 seconds for a turn; a copy
holds at most 512 MiB; copies stop while the state volume has less than 10 percent free; the serve unit's memory is
held at 1,280 MiB and capped at 1,536 MiB, with Go's heap limit at 1 GiB.

Spend: `research`, "Spend": 40 percent for all models and 8 for Fable on 2026-12-21, resetting 2026-12-25 23:00
America/Anchorage. Ten Opus tasks need 10 to 20 points. No task builds or reviews on Fable.

## Run rules

| Cause | Rule |
| --- | --- |
| A done item no task can meet | Every claim is a literal command run on `89eb0f83` (`research`, "Today's output of shared checks") |
| A product call with no precedent | Term 4 |
| A draft left after a complete body | Each goal names the body's sections and the ready mark |
| An Ask pull request waits for Geoff's merge | "Merge terms" |
| A clause expires with CI pending | Minutes are a build plus one CI run plus the heavy lane; no task plans under 65 or over 90 |
| Shared files serialize the night | `Parent:` and `Hold:` keep tasks that share a file apart; "The partition" keeps this chain off member-state's files |
| Shared slots | This chain keeps at most two of its own tasks working, by the reason the playback spec gave for its two (`docs/specs/2026-12-16-playback.md:84`, Geoff, 2026-12-18): every full gate takes the one heavy lane, and 1,521.5 minutes of lock wait across 52 pull requests since 2026-12-16 (`research`, "Minutes") show more tasks only queue there. `launching.md` check 4 then lets the two chains take pavilion's four slots in turn |
| The usage ceiling | The start prompt names 90 percent all models, so member-state's 95 percent wins when they compete |

Start conditions, checked at launch: master is green; this spec is approved and committed; the member-state chain may
be running; "Steps for Geoff's session" are done; the usage reading is under 90 percent.

## Merge terms

Geoff gives his advance word in this chain's tab at launch: "Launch and merge each task as the launch-hardening spec's
Merge terms allow." A restarted chain session asks for it again. A tick reads these terms here. With the word given, a tick applies them in place of `chains.md` "A tick"
step 3's `"openFindings":0` and step 6's stop for a short `task-score`, at step 4, to each task that is `done` or
`blocked` with an open, non-draft pull request `<n>`. A task with a `Hold:` line launches only after its parent and
every task the line names have merged. A tick launches nothing while two of this spec's tasks read `working`.

1. `gh pr checks <n> --repo glw907/dubplate` exits 0 on the head commit, or, for a change to `docs/` alone, which CI
   skips, reports no checks and `gated <n>` prints `ok`.
2. `taskscore <n>` prints `"verdict":"accept"` and `"unmet":0`, and `reviewed <n>` prints `same`. Open findings may be
   any number; term 4 sorts them.
3. `outpr <n> <task>` prints nothing, and `barredpr <n>` prints nothing.
4. The body holds no major item under `## For Geoff`. A major item is a security finding rated High or above, an unmet
   goal item, a decision record other than 0093, a change to what a member or admin sees beyond the task's goal and
   "Calls Claude made" that the body does not name as a call the session took, or a step left undone. A product call
   with no precedent is minor when the session took the option a later commit undoes most cheaply and the body names
   the option passed over and what reversing it would undo. A Files amendment that edits only a test, fixture, or
   wiring file is minor when the session shows that no path inside the list avoids it, and the sitting note lists it,
   as Geoff ruled for member-state on 2026-12-18. An amendment that reaches a barred path, or any other product file,
   is major. Every other item is minor.

An Ask task merges with `gh pr merge <n> --repo glw907/dubplate --merge` after `building-from-specs` "Merging" step 1
and step 2's base and CI checks, then steps 4 and 5. A pull request GitHub calls conflicting is sent back once by
`chains.md` "A tick" step 6, so the chain never merges master into a branch itself. A failed term, or a helper that
prints `error:`, holds that pull request and its children only. With the word given, the tick cancels its loop only
when no task is working, none can launch, and every ready pull request fails a term.

The chain commits nothing to master. Each minor item goes into the sitting note, and Geoff's session files it with
`standards:log-issue` after the chain ends.

A task's review ties to its head this way: the reviewer's verdict quotes the commit it read, and the body quotes that
line as `Reviewed <sha>`. `reviewed` checks that line and the `task-score` against the head.

The helpers, run from the main checkout:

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

`research` gives each helper's output on merged pull requests. With this spec, `barredpr 154` prints the nine `web/`
paths `fe-static` changed.

## The partition

These globs are member-state's unmerged Files lines on 2026-12-21, `fe-alert` (#155) included. No task here changes a
path they match, and `barredpr` reads this line.

Barred: `web/**`, `internal/webapp/**`, `internal/harness/subsonic/data/openapi/**`, `cmd/dubplate-server/servewire.go`, `cmd/dubplate-server/routes*.go`, `cmd/dubplate-server/serve_test.go`, `cmd/dubplate-server/web_test.go`, `cmd/dubplate-server/rendered*_test.go`, `cmd/dubplate-server/collab*_test.go`, `cmd/dubplate-server/removed*_test.go`, `internal/ops/**`, `internal/archtest/layering_test.go`, `internal/intake/**`, `internal/pictures/**`, `internal/catalog/duplicate*`, `internal/catalog/cover*`, `internal/catalog/adder*`, `internal/engine/tagio/**`, `internal/member/display*`, `internal/subsonic/art*`

`playlist-ops` owes #424, the delete of a removed member's editor rows inside the roster's removal transaction, and
may amend `internal/member/roster.go`, which `removal-cleanup` changes. If both land, the second is sent back once as
a conflict by `chains.md` step 6.

## Sources

| Claim | Label and source |
| --- | --- |
| `url` is required in a share | documented: `openapi.json`, `Share.required` |
| `DROP COLUMN` keeps the other columns and the foreign keys | probe: `research`, "Dropping the token column"; documented: SQLite, "ALTER TABLE DROP COLUMN" |
| A shipped migration cannot change | source: `internal/store/schema_test.go:328` pins each file's hash; record 0059 |
| An owner writes its table, with the caller's transaction | documented: record 0033; source: `TestTablesAreWrittenOnlyByTheirOwner` |
| An open with `O_NONBLOCK` does not wait on a FIFO | source: `internal/intake/folder.go:366-368`; documented: open(2), "O_NONBLOCK" |
| `time-sync.target` is ordered after, never pulled in | documented: systemd.special(7), quoted in `research` |
| `MemoryHigh=` is the main control, `MemoryMax=` the last line | documented: systemd.resource-control(5), "MemoryMax=" |
| ffmpeg's `-fs` stops an output past a byte count | documented: ffmpeg(1), "-fs limit_size (output)" |
| orpheus's memory, disk, and time services | probe: read-only ssh as `geoff`, `research` |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| A share token derived under record 0083's key keeps `getShares` whole, the least proven | `share-store` launches at the first tick; its claim 2 pins a literal vector |
| No member holds a share today, so 0022 may end every existing one | no deploy has run (`docs/STATUS.md`, "Current state") |
| `internal/member` may import `internal/share` and `internal/apppass` | probe: `go list -deps` shows neither reaches `member` (`research`) |

## Files

Searches, counts, and hits are in `research`, "Searches behind the file list". `share-store` alone owns migration 0022
and `internal/apppass/key.go`; `media-bound` and `removal-cleanup` hold on it for `server.go` and `internal/share`.

## Commands against the denials log

`research` lists the 19 refusals since 2026-11-21. Tasks edit with the Edit tool, never reset, and stay in their own
worktree. Only the chain session merges.

## Calls Claude made

1. #401: a share's token is derived from its id under a subkey of record 0083's key, and only its lookup is stored
   (record 0093). Hash only was passed over, since `getShares` must answer `url`; a second key file was passed over,
   since it adds a second minting path in the same leaf with the same loss.
2. Migration 0022 drops `shares.token` and sets `deleted_at` to `created_at` on every share not yet deleted, since no
   old link can be derived. No deploy has run, so no member holds one.
3. #395: a member keeps at most 20 live shares, a share neither deleted nor expired. The 21st `createShare` answers
   error 0 `The server could not keep the share.`, logged at Info. Twenty bound a member's listeners at 2,000.
4. #397: a request with no well-formed cookie counts under its address key alone, an IPv4 address or an IPv6 /64, so
   it counts once for each network; a request with a cookie counts as today. The /48 spread and open connections stay
   in #397.
5. #406: both copies of `openRegular` open with `O_NONBLOCK`, as `intake/folder.go:368` does.
6. #396 and #400: `RemoveMember` calls an `internal/share` function that sets `deleted_at` on the member's live
   shares, and an `internal/apppass` function that revokes the member's live app passwords as `Remove` does, both on
   its transaction before `Revoke`. A hook through `NewRoster` was passed over: its wiring is in `servewire.go`.
7. #402: the shell's refusal log writes the owned prefix and the first segment after it, then `...[<n> bytes]` for the
   rest, on every path, since only the shell sees every route.
8. #351: every answer carries `Cross-Origin-Opener-Policy: same-origin`; no page opens or is opened by a window of
   another origin.
9. #43: the shell refuses with 400 and a refusal record a path with `;` in any segment and a path whose prefix matches
   only when case is ignored. The percent-encoding revisit stays in #43, since no recorded client traffic exists.
10. #398: the member limit keys on the username and the address key; both numbers stay. An app password is 24 random
    bytes, so no guessable secret loses its bound.
11. #399: a member's `stream` and `download` take a token from a bucket of 60 that refills 1 a second; a request
    waits up to 10 seconds for its token and past that answers error 0 `The server could not read the file.`, the one
    existing media refusal. No player needs more than one media request a second for long.
12. #388: a refused credential logs `username_sha256`, the first 12 hex characters of the username's SHA-256, never
    the typed text.
13. #404: `WeekStreams` rounds up to a multiple of 25 and its window ends at the start of the reading's UTC day, so it
    moves once a day. The rows stay hourly, and `Totals` keeps its shape, since barred files read it.
14. #391: each copy is capped at 512 MiB, 4.6 hours at 256 kbps, by ffmpeg's `-fs`; an output that reaches the cap
    fails the encode, which marks the track and serves its original. No encode starts while the copies leaf's
    filesystem has under 10 percent free, the margin household-it's 90 percent line keeps
    (`household-it/docs/systems/servers.md:168`), and the copies doctor row says so.
15. #227: `MemoryHigh=1280M`, `MemoryMax=1536M`, and `Environment=GOMEMLIMIT=1GiB` in the unit, beside each other.
    ffmpeg runs in serve's cgroup, so the unit limit sits 512 MiB above Go's, under a fifth of orpheus's 7.58 GiB. The
    env template was passed over: `GOMEMLIMIT` is no dubplate setting, and the values move together.
16. #433: `After=time-sync.target` with no `Wants=`, as systemd.special(7) says. It orders nothing on orpheus until
    household-it enables `chrony-wait.service`, disabled today.
17. #385: a doctor row named `app password key` reads the key file without minting it and counts the live app
    passwords sealed under another key id.
18. #388 joins `media-bound` and #43 joins `serve-headers`, for a shared file.

## Items left out

- #384: 0.8 leaves backups to the operator (#198), and the operator's copy of `/var/lib/dubplate` holds the auth leaf
  (#103), so a restore brings the epochs and the key back with the store. A fix waits on #198's spec saying what a
  restore is; `internal/backup` is slated to go.
- #345: every write `deploy.sh` makes goes to orpheus over ssh, and the repo bars behavior tests for shell, so no
  workstation check can show the rollback runs; a grep shows only that the text exists. It belongs to the launch spec's
  first deploy rehearsal.

## Backlog sweep

Scoped to `### launch` items this spec names and the On touch items its Files match. `check-backlog --due` printed
`BACKLOG.md:1236: #221 carries no date`, so a full sweep is due. Approval lands these verdicts; `research` gives the
evidence.

| Item | Verdict |
| --- | --- |
| #401, #395, #397, #406, #396, #400, #402, #351, #398, #399, #388, #404, #391, #385, #227, #433, #347 | fold: the task that names it |
| #43 | reword: the percent-encoding revisit stays; the `;` and case gaps fold into `serve-headers` |
| #384, #345 | keep, each with its reason under "Items left out" |
| #15, #186, #149, #171 | keep |

## Proposed records

`research`, "Proposed records", holds 0093 in full. Approval accepts it, and `share-store` writes it as `Accepted` in
its first commit. Numbers 0094 to 0099 are reserved for this spec; the decision-queue design starts at 0100.

| Record | Choice |
| --- | --- |
| 0093 | A share's token is HMAC-SHA256 over its id under a labeled subkey of record 0083's key, cut to 16 bytes; `shares` keeps only its lookup |

## Words

No member-facing string is added. Refusals reuse two existing error 0 texts; the doctor rows are operator text.

## Tasks

Stops: every merge is covered by Geoff's advance word, so the chain stops only where a merge term fails. `share-store`
is the one parent: `share-caps` builds on it, and `removal-cleanup` and `media-bound` hold on it. The rest launch as
slots free, in table order.

| Task | Tier | Parent | Hold | Minutes | Extra reviewers | Model |
| --- | --- | --- | --- | --- | --- | --- |
| `share-store` | ask | none | none | 90 | web-auth-security | Opus |
| `share-caps` | ask | `share-store` | none | 80 | web-auth-security | Opus |
| `removal-cleanup` | ask | none | `share-store` | 80 | web-auth-security | Opus |
| `media-bound` | ask | none | `share-store` | 85 | web-auth-security | Opus |
| `serve-headers` | ask | none | none | 80 | web-auth-security | Opus |
| `signin-key` | ask | none | none | 70 | web-auth-security | Opus |
| `key-doctor` | ask | none | none | 70 | web-auth-security | Opus |
| `copy-cap` | ask | none | none | 80 | web-auth-security | Opus |
| `volume-banding` | ask | none | none | 65 | web-auth-security | Opus |
| `serve-unit` | ask | none | none | 65 | web-auth-security | Opus |

The critical path, `share-store` then `share-caps`, plans 170 minutes; the ten plan 765. Each touches an Ask-only
glob (`claude-show-merge --ask-only glw907/dubplate`).

`standards:diff-reviewer` reads every task. Each task builds test-first with mutation proofs (`dubplate-build`
"Conventions") and loads `go-conventions`; `serve-unit` loads `vps-conventions`. Outside input is every request's
path, the query of every `/rest` request, and the share route's cookie; nothing trusts it.

A goal's `-run` pattern is anchored and names one test, whose subtests carry the cases. In a table cell, `\|` stands
for a shell pipe. `T` is the task's name and `B` is `$(git merge-base origin/master HEAD)`.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passed on the head | `bash scripts/gate.sh --merge`, by `dubplate-build` "Full-suite home"; then `gated <n>` | not run | `ok` |
| CI passes on the head | `gh pr checks <n>` | no pull request | exit 0 |
| The review read the head | `reviewed <n>` | no pull request | `same` |
| Changes stay in Files | `outside "$T"` | nothing | nothing |
| The partition holds | `inbarred` | nothing | nothing |
| The ledgers are untouched | `git diff --name-only "$B" -- BACKLOG.md IDEAS.md docs/STATUS.md .claude corpus/cases; git diff --diff-filter=DMR --name-only "$B" -- internal/store/migrations` | nothing | nothing |
| The exclusions only shrink | `git diff --numstat "$B" -- scripts/deadcode-exclusions.txt` | nothing | nothing, or one line whose first number is `0` |
| No Go test reaches the network | `nonet $PKGS`, with `PKGS` the task's Go packages | every line `ok` | every line `ok`, and no `--- SKIP` line |
| Owners and layers hold | `go test ./internal/store/ -run '^TestTablesAreWrittenOnlyByTheirOwner$'`; `go test ./internal/archtest/ -run '^TestLayering$'` | `ok`; `ok` | `ok`; `ok` |
| `## Proofs` holds the task's mutations | `fails <n>` | no pull request | at least the task's count |

The helpers, beside those under "Merge terms":

```bash
outside() { mapfile -t x < <(files "$1" | sed 's/^/:(exclude,glob)/'); git diff --name-only "$B" -- . "${x[@]}"; }
inbarred() { mapfile -t x < <(barred | sed 's/^/:(glob)/'); git diff --name-only "$B" -- "${x[@]}"; }
firstrec() { c=$(git log --reverse --format=%H "$B"..HEAD | head -1); git show "$c:$(git ls-files "docs/decisions/$1-*.md")" | grep -A2 '^## Status'; }
recmatch() { local f d r; f=$(git ls-files "docs/decisions/$1-*.md"); d=$(awk -v h="### $((10#$1))." 'index($0,h)==1{on=1;next} /^### /{on=0} on&&/^`## Decision`/{grab=1; sub(/^`## Decision` /,"")} grab&&/^$/{exit} grab{print}' "$research" | tr '\n' ' ' | tr -s ' ' | sed 's/ $//'); [ -n "$d" ] || { echo "error: no proposed record $1"; return 1; }; r=$(awk '/^## Decision$/{on=1;next} /^## /{on=0} on' "$f" | tr '\n' ' ' | tr -s ' ' | sed 's/^ //; s/ $//'); if [ "$r" = "$d" ]; then echo match; else echo "no match"; fi; }
fails() { section "$1" Proofs | awk '/^#* *Mutation: /{name=$0; sub(/^#* *Mutation: /,"",name); next} name!="" && /--- FAIL: Test/ {seen[name]=1} END {n=0; for (k in seen) n++; print n}'; }
gated() { h=$(headsha "$1"); s=$(section "$1" Gate); if [ -z "$h" ] || [ -z "$s" ]; then echo "error: empty read"; elif grep -qF "$h" <<< "$s" && grep -qE '^gate exit: 0 \(log: /tmp/cairn-gate-[0-9]+/[0-9a-f]+/gate\.log, [0-9]+ lines\)$' <<< "$s"; then echo ok; else echo "no gate run on $h"; fi; }
nonet() { u=$(id -u); unshare -rn sh -c "ip link set lo up && exec unshare --map-user=$u --map-group=$u -U \
  env GOTOOLCHAIN=local GOPROXY=off go test -count=1 -v $*" 2>&1 | grep -E '^(ok|FAIL)|--- SKIP'; }
```

Each goal also holds: the body carries the `From spec` line, `## Gate`, `## Proofs`, `## Review` with its
`Reviewed <sha>` line, and the `task-score` comment, and the pull request is marked ready. `## Proofs` opens each
mutation with a line `Mutation: <name>` followed by its quoted output, so `fails` counts each named mutation once.

### Task 1: `share-store`

Name: share-store
Tier: ask
Files: `docs/decisions/0093-*.md`, `internal/store/migrations/0022_share_lookup.sql`, `internal/store/*_test.go`, `cmd/dubplate-server/olderstore_test.go`, `internal/apppass/key.go`, `internal/apppass/sharekey_test.go`, `internal/share/share.go`, `internal/share/route.go`, `internal/share/*_test.go`, `internal/subsonic/server.go`, `internal/subsonic/shares*.go`, `internal/volume/share_test.go`, `cmd/dubplate-server/playbackwire.go`, `cmd/dubplate-server/playbackwire_test.go`, `cmd/dubplate-server/share_route_test.go`, `cmd/harness/rest_contract_shares_test.go`
Parent: none

Record 0093 first, then calls 1 and 2. `LoadKey` keeps a subkey, HMAC-SHA256 under the key's bytes of
`dubplate share link v1`, and `(*Key).ShareToken(id.ID)` returns the first 16 bytes of HMAC-SHA256 over the id under
it. `share.Config` and `subsonic.Config` take that function; with none, `createShare` answers error 0 `The server
could not keep the share.` and `getShares` lists nothing. `wirePlayback` loads the key once for sign-in and shares.
The route resolves a token by its lookup alone, which a preimage of SHA-256 matches; it drops the column compare.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The record is the one approved | `firstrec 0093`; `recmatch 0093`; `bash scripts/check-records.sh` | no such file; no such file; `check-records.sh: 92 records checked, 0 problems.` | `Accepted`; `match`; `check-records.sh: 93 records checked, 0 problems.` |
| 2 | The token is derived | `go test ./internal/apppass/ -run '^TestShareToken$' -v` | `[no tests to run]` | `--- PASS`: a key file of bytes `0x00` to `0x1f` and a share id of bytes `0x00` to `0x0f` give `317609c0672c7f8b886f9a4f1a5bdd30`, the link fragment `s=MXYJwGcsf4uIb5pPGlvdMA` |
| 3 | Only the lookup is stored | `go test ./internal/store/ -run '^TestShareLookupMigration$' -v` | `[no tests to run]` | `--- PASS`: a store migrated through 0021 with one live share, then through 0022, has no `token` column, and that share's `deleted_at` equals its `created_at` |
| 4 | The link survives a listing | `go test ./internal/share/ -run '^TestShareLinkDerived$' -v` | `[no tests to run]` | `--- PASS`: `Create`'s token resolves on the route; `List` returns the same token; `List` under a second key leaves the share out, and the route still resolves the first token |
| 5 | No code reads a token column | `grep -cE 's\.token\|, token, lookup' internal/share/share.go internal/share/route.go` | `2` and `1` | `0` and `0` |
| 6 | The answers meet the contract | `go test ./cmd/harness/ -run '^TestRestContractShares$' -v` | `--- PASS` | `--- PASS` |
| 7 | The tests can fail | `fails <n>` | no pull request | three: `List` without the lookup check, 0022 leaving old shares live, the subkey label changed |

### Task 2: `share-caps`

Name: share-caps
Tier: ask
Files: `internal/share/share.go`, `internal/share/route.go`, `internal/share/route_limit.go`, `internal/share/*_test.go`, `internal/subsonic/shares*.go`
Parent: share-store

Calls 3, 4, and 5's share half. `share.Create` returns a new `ErrCapped` past 20 live shares, counted in its write
transaction, and `shareFailed` answers it as error 0 with the existing text, logged at Info.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A member keeps 20 live shares | `go test ./internal/subsonic/ -run '^TestShareCap$' -v` | `[no tests to run]` | `--- PASS`: the 21st `createShare` answers error 0 `The server could not keep the share.` and logs no Error record; after one share expires and one is deleted, two more succeed; another member's first share succeeds |
| 2 | A cookieless listener counts once | `go test ./internal/share/ -run '^TestCookielessListenerCountsOnce$' -v` | `[no tests to run]` | `--- PASS`: three audio GETs with no cookie from `192.0.2.7` count `1` listener; one from `2001:db8::1` and one from `2001:db8::2` count `1` more; a GET with the cookie the metadata answer set counts as today |
| 3 | A FIFO does not hold the route | `go test ./internal/share/ -run '^TestShareRouteFIFO$' -v` | `[no tests to run]` | `--- PASS`: a FIFO at a copy's path answers within 2 seconds with the status a directory at that path answers |
| 4 | The tests can fail | `fails <n>` | no pull request | three: the cap check removed, a cookieless request keyed on its new cookie, `O_NONBLOCK` dropped |

### Task 3: `removal-cleanup`

Name: removal-cleanup
Tier: ask
Files: `internal/member/roster.go`, `internal/member/removal_test.go`, `internal/share/removal*.go`, `internal/apppass/removal*.go`
Parent: none
Hold: share-store

Call 6. Each owner's function takes the roster's `*store.Tx`, the member's id, and the removal time. The test makes
shares through `share.New` with a key from `apppass.LoadKey` over a temporary state directory.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Removal ends shares and app passwords | `go test ./internal/member/ -run '^TestRemovalEndsSharesAndAppPasswords$' -v` | `[no tests to run]` | `--- PASS`: after `RemoveMember`, each of the member's shares has `deleted_at` the removal time, and each app password has `revoked_at` set and `secret` and `lookup` NULL; another member's rows are unchanged; after a re-add none is live; with a `Revoke` that fails, every share and app password is live as before |
| 2 | The tests can fail | `fails <n>` | no pull request | two: the share end left out, the app-password revocation run on its own transaction |

### Task 4: `media-bound`

Name: media-bound
Tier: ask
Files: `internal/subsonic/media.go`, `internal/subsonic/media*_test.go`, `internal/subsonic/medialimit*.go`, `internal/subsonic/server.go`, `internal/subsonic/refused*_test.go`
Parent: none
Hold: share-store

Calls 11, 5's subsonic half, and 12. The bucket is keyed on `subsonic.Member`'s user id and read under `cfg.Now`, so a
fixed clock pins it; a request whose reservation would wait past 10 seconds cancels it and is refused at once.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Media requests are bound | `go test ./internal/subsonic/ -run '^TestMediaRateBound$' -v` | `[no tests to run]` | `--- PASS`: under a fixed clock, 60 `stream` requests answer audio, the 71st answers error 0 `The server could not read the file.` at once, and another member's `stream` answers audio |
| 2 | A FIFO does not hold a stream | `go test ./internal/subsonic/ -run '^TestServedFIFO$' -v` | `[no tests to run]` | `--- PASS`: a FIFO at a track's path answers error 0 `The server could not read the file.` within 2 seconds |
| 3 | A typed username stays out of the log | `go test ./internal/subsonic/ -run '^TestRefusedUsernameNotLogged$' -v` | `[no tests to run]` | `--- PASS`: a refused sign-in as `pasted-secret-value` logs no record holding that text, and its record's `username_sha256` is `547e4d5c6428` |
| 4 | The tests can fail | `fails <n>` | no pull request | three: the bucket check removed, `O_NONBLOCK` dropped, the username logged as typed |

### Task 5: `serve-headers`

Name: serve-headers
Tier: ask
Files: `internal/serve/shell.go`, `internal/serve/shell_test.go`, `internal/serve/headers.go`, `internal/serve/headers_test.go`, `internal/serve/normalize.go`, `internal/serve/normalize_test.go`, `internal/serve/doc.go`
Parent: none

Calls 7, 8, and 9. The refusals sit in the shell's normalize layer (record 0057), so each writes a refusal record.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | No token reaches the refusal log | `go test ./internal/serve/ -run '^TestRefusalLogKeepsNoSecret$' -v` | `[no tests to run]` | `--- PASS`: a refused request for `/anchor/share/MXYJwGcsf4uIb5pPGlvdMA/audio/00112233445566778899aabbccddeeff` logs `/anchor/share/...[` and neither token; `TestRefusalLogBoundsThePath` passes |
| 2 | Every answer carries COOP | `grep -c 'Cross-Origin-Opener-Policy' internal/serve/headers.go`; `go test ./internal/serve/ -run '^TestShellHandler_SecurityHeadersOnEveryResponse$' -v` | `0`; `--- PASS` | `1`; `--- PASS`, asserting `same-origin` on each answer class |
| 3 | Ambiguous paths are refused | `go test ./internal/serve/ -run '^TestRefusesAmbiguousPaths$' -v` | `[no tests to run]` | `--- PASS`: `/anchor;x/echo/a`, `/anchor/echo;x/a`, `/anchor/echo/a;b`, `/ANCHOR/echo/a`, and `/Anchor/echo/a` each answer 400 with one refusal record and never reach the subtree, and `/anchor/echo/a` reaches it (today 404, 404, 200, 404, 404 by `research`'s probe) |
| 4 | The tests can fail | `fails <n>` | no pull request | three: the path logged whole, the header removed, the `;` rule removed |

### Task 6: `signin-key`

Name: signin-key
Tier: ask
Files: `internal/apppass/limit.go`, `internal/apppass/limit_test.go`, `internal/apppass/verify.go`, `internal/apppass/verify_test.go`
Parent: none

Call 10. The member bucket's key is the username, a newline, and the address key `addressKey` already computes.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A stale app locks out only its address | `go test ./internal/apppass/ -run '^TestSignInLimitKeys$' -v` | `[no tests to run]` | `--- PASS`: after 10 failures for member A from `192.0.2.7`, A's right password from there is refused unchecked and from `198.51.100.9` signs in; `2001:db8::1` and `2001:db8::2` share one bucket; after 30 failures at one address, every member there is refused |
| 2 | The old limits still hold | `go test ./internal/apppass/ -run '^TestSignInLimits$' -v` | `--- PASS` | `--- PASS` |
| 3 | The tests can fail | `fails <n>` | no pull request | two: the member key without the address, the address bucket skipped for a known member |

### Task 7: `key-doctor`

Name: key-doctor
Tier: ask
Files: `internal/apppass/doctor.go`, `internal/apppass/doctor_test.go`, `internal/apppass/facts*.go`, `cmd/dubplate-server/doctor.go`, `cmd/dubplate-server/doctorrows_test.go`
Parent: none

Call 17. An `apppass.Facts` reader joins `store.Doctor`'s one inspection and counts live app passwords by key id;
the row reads `auth/app-passwords.key` through `readKey` and never mints.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The row names a lost key | `go test ./internal/apppass/ -run '^TestKeyRow$' -v` | `[no tests to run]` | `--- PASS`, literal rows: key present and every live password under it, `ok`; no key and no password, `ok`; no key and 2 passwords, failed, `auth/app-passwords.key is missing; serve will mint a new key, and 2 app passwords will stop working`; key present and 3 passwords under another id, failed, `3 app passwords are sealed under another key; auth/app-passwords.key was replaced` |
| 2 | Doctor prints it | `go test ./cmd/dubplate-server/ -run '^TestDoctorNamesTheAppPasswordKey$' -v` | `[no tests to run]` | `--- PASS`: doctor over a state directory with 2 live passwords and no key file prints the missing-key row and exits non-zero, and the key file is still absent after |
| 3 | The tests can fail | `fails <n>` | no pull request | two: the key minted by the row, passwords under another key counted as under this one |

### Task 8: `copy-cap`

Name: copy-cap
Tier: ask
Files: `internal/copies/encode.go`, `internal/copies/sweep.go`, `internal/copies/space*.go`, `internal/copies/doctor.go`, `internal/copies/*_test.go`
Parent: none

Call 14. The cap and the floor are constants that `NewEncoder` copies onto the encoder, with free space read by
`unix.Statfs` on the leaf, so a test in the package sets a small cap and a fake reading.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | A copy past the cap fails | `go test ./internal/copies/ -run '^TestCopySizeCap$' -v` | `[no tests to run]` | `--- PASS`: each output's arguments carry `-fs 536870912`; with the cap at 65,536 bytes, a 10-second track's encode fails, leaves no copy, and writes the failed mark; at the shipped cap it makes all six |
| 2 | The floor holds encodes | `go test ./internal/copies/ -run '^TestFreeSpaceFloor$' -v` | `[no tests to run]` | `--- PASS`: at 9 percent free a sweep runs no ffmpeg and logs one record; at 11 percent it encodes; the `lossy copies` row's status names the floor while under it |
| 3 | The tests can fail | `fails <n>` | no pull request | two: the size check removed, the floor read once at start |

### Task 9: `volume-banding`

Name: volume-banding
Tier: ask
Files: `internal/volume/ops.go`, `internal/volume/ops_test.go`
Parent: none

Call 13, in `ReadTotals` alone.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The week's count is coarse and daily | `go test ./internal/volume/ -run '^TestWeekStreamsBanded$' -v` | `[no tests to run]` | `--- PASS`: 3 streams on the day before reads `25`, 26 reads `50`, none reads `0`; a stream at 01:00 UTC today leaves readings at 02:00 and 23:00 equal; the next day's reading counts it; an album zip adds nothing |
| 2 | The tests can fail | `fails <n>` | no pull request | two: the rounding removed, the window ending at the hour |

### Task 10: `serve-unit`

Name: serve-unit
Tier: ask
Files: `systemd/dubplate-server-serve.service`
Parent: none

Calls 15 and 16, and #347's comment: `# serve uses no SysV or POSIX IPC. On stop, the music user's IPC objects are
removed once no unit runs as music.` The memory lines carry a comment naming the decode peak, ffmpeg's share of the
cgroup, and orpheus's 7.58 GiB; the ordering line names `chrony-wait.service`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The lines are in | `grep -cE '^(MemoryHigh=1280M\|MemoryMax=1536M\|Environment=GOMEMLIMIT=1GiB\|After=time-sync.target)$' systemd/dubplate-server-serve.service`; `grep -c 'once no unit runs as music' systemd/dubplate-server-serve.service` | `0`; `0` | `4`; `1` |
| 2 | The unit verifies | `systemd-analyze verify --recursive-errors=no systemd/dubplate-server-serve.service` | one line, `Command /usr/local/bin/dubplate-server is not executable` | the same one line |
| 3 | The check can fail | the same command on a copy with `MemoryMax=1536Q`, quoted under `## Proofs` | a second line, `Invalid memory limit '1536Q', ignoring` | the same |

## Launching the chain

By `building-from-specs` "Chains", with this spec's path and a usage ceiling of 90 percent, after the start conditions
under "Run rules" hold and Geoff gives the advance word under "Merge terms". The STATUS launch prompt:

`Start the chain for docs/specs/2026-12-21-launch-hardening.md by building-from-specs "Chains" with a usage ceiling of 90 percent: run the launch checks and the usage read, then arm /loop 15m Run one chain tick for docs/specs/2026-12-21-launch-hardening.md, by building-from-specs "Chains".`

## Steps for Geoff's session

- Through `claude-infra`, before `removal-cleanup` launches: `dubplate-build`'s risk map gains `internal/member/**`.
  The Ask-only list already carries every package here.
- On approval, the backlog edits under "Backlog sweep".
- File two findings `research` records: on orpheus, the library (43.5 GB) and its copies (about 30.5 GB) are past the
  38.99 GB free, a `launch` item; and `chrony-wait.service` is disabled, so `After=time-sync.target` orders nothing,
  an item for household-it's session.
