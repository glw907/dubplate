# Spec: launch groundwork

Status: approved. Geoff approved it on 2026-12-16 ("approved").

## Intent

Geoff, on 2026-12-15: "I'd like to continue the progress towards a dubplate release with an 8 hour run." Then:
"Note that this run will be unattended." He picked option "2": the catalog chain restarts on `admit-unlisted`,
and this spec's independent `launch` tasks run beside it, each ending in a pull request he reviews at his next
sitting. On the design played back: "No, continue." Code is read at master `3a1e5d3e`; evidence is in
`docs/research/2026-12-15-launch-groundwork.md` (`research`).

Goals: `deploy.sh` aims at orpheus as household-it lays it down; the units carry hardening a gate leg scores; a
sign-in link's token never reaches a server; the timed fuzz run starts for `internal/fsys/path.go`. The spec takes
part of milestone `launch` (BACKLOG, "Milestones", item 5): #204, #106, #107, #89's leg fix, #13, and #337.

Non-goals: anything on orpheus or a live service; the deploy itself; #206's install-order check; the web header
items, which are landed or cut ("Backlog sweep").

The work fails, even green, if a task touches a path `admit-unlisted` holds, needs another task's merge, runs
`deploy.sh`, or reaches orpheus. No task edits `BACKLOG.md`, `BACKLOG-ARCHIVE.md`, `IDEAS.md`, `docs/STATUS.md`,
`.claude/**`, a shipped migration, or `corpus/cases/**`, and none adds a migration or member copy.

## Approaches

1. Four independent Ask tasks with disjoint files: the pick, since nothing can merge tonight.
2. One task for all of it, the plainest: declined, past 90 minutes and mixing a sign-in path with ops.
3. Deploy and units as one task: declined at 90 minutes. The serve unit's hardening and its leg split off cleanly,
   since `check-state-dir.sh` reads only the serve unit's grants, which neither task changes.

## When it goes wrong

A unit scored above 1.2 fails the gate. A contract directory absent, or with the wrong owner or mode, stops
`deploy.sh` before its first write, `--check` included, naming household-it's `roles/dubplate-host`. A mail client
that drops a fragment lands the member on today's "Open the link from your email again." line. Spend:
`claude -p "/usage"` reads 41 percent for all models and 19 percent for Fable on 2026-12-15 and 2026-12-16; no
task builds or reviews on Fable, and the chain stops at 85 percent.

## Sources

| Claim | Label and source |
| --- | --- |
| A browser never sends a fragment | documented: RFC 3986, section 3.5, "dereferenced solely by the user agent" |
| `url.URL.String` writes `Fragment` | documented: `go doc net/url URL.EscapedFragment` |
| A passwordless token in the fragment | community: Auth0's passwordless flow (`research`, "Sources") |
| `--offline` and `--threshold` | documented: `systemd-analyze --help`; tenths, by probe (`research`) |
| What the user manager does not apply | documented: systemd.exec(5) on `ProtectProc=`, `ProtectControlGroups=`, `RemoveIPC=`; `User=` needs the system manager |
| Today's serve unit 2.3; the closed set 1.2; each removal 1.3 to 1.5 | probe: `research` |
| `geoff` runs `sudo -n` unprompted; `rsync` is installed | source: household-it `base/sudoers.d/geoff`, `base/packages.txt` |
| A commented-out pre-create passes the state-dir leg | probe: `research` |

## Assumptions

| Assumption | Probe or source |
| --- | --- |
| A mail scanner keeps the fragment | none found, and no task can prove it before `launch`; the failure lands on an existing line |
| The real `serve` runs under the closed set, the least proven a task can prove | master's binary under the user manager answered 200 and wrote its store (`research`); `unit-hardening` repeats it on its branch |
| CI's systemd scores the units as pavilion's does | unmeasured: CI runs `ubuntu-latest` (`check.yml:22`); `unit-hardening` claim 2 records it |

## Files

| Search | Verdict |
| --- | --- |
| Readers and writers of `?t=` | 41 hits; 17 in code, all `link-fragment`'s; `runbook:704` is `deploy-orpheus`' file and becomes a new item; the rest dismissed |
| Readers of `systemd/`, `deploy.sh`, `ReadWritePaths`, the runbook in tests and scripts | 4 hits, comments only: dismissed |
| Two scratch flips, the proxy rows and a fragment link | the moved tests are `templatekeys_test.go`, and `token_test.go`, `handlers_test.go`, `serve_test.go`: one task's each |
| Pairwise overlap of the five file lists, `admit-unlisted`'s included | `research`'s script: `overlaps: 0`; a plant prints two |
| `claude-show-merge --ask-only glw907/dubplate` | 30 globs; every task touches one, so every task is Ask. The list names `web/src/lib/api/link-token.ts`, which does not exist |

## Commands against the denials log

The 33 dubplate refusals since 2026-11-16 were scripted rewrites, `git reset --hard`, downloads, and `gh pr
merge`; none names `ssh`, `rsync`, or `systemd-analyze`. Tasks edit with the Edit tool, mutation proofs included,
never run `deploy.sh`, and download nothing. A test env file's secrets come from `openssl rand` at run time, since
the secret guard refuses a literal.

## Backlog sweep

Scoped to `### launch` and the On touch items the file lists match. `check-backlog --due` prints that #219 and
#221 carry no date, so a full sweep is due. Approval lands these verdicts; `research` gives the evidence.

| Item | Verdict |
| --- | --- |
| #204, #106 | fold: `deploy-orpheus` |
| #107 | fold: `deploy-orpheus` (the unit and the lists) and `unit-hardening` (the gaps and the leg) |
| #13, #337 | fold: `link-fragment`, `fuzz-trigger`. #13's `web/src/lib/auth/link-token.ts:24` is live |
| #89 | fold the substring grep and the library root's re-own into `deploy-orpheus`; keep, reworded: the staging check and the `/srv/music` listing at the first deploy, and the lexical checks in `backup`, `restore`, and `member` |
| #335 | reword: the favicon table (`7cb67bcb`) and the toggle (`08816fad`) landed; the masked line and the lockup stay |
| #120 | reword: W4 stays; W5 asks whether a status family's rules stay before a page renders them, since `control-system` built the dash rules and their rendered row |
| #205 | done (PR #97); `deploy-orpheus` removes `README.md:18` |
| #206 | reword: `deploy-orpheus` settles the proxy rows; the install-order check stays |
| #137 | keep; its `?t=` log clause ends when `link-fragment` merges |
| #9, #37 to #41, #74, #75, #81, #103, #148, #198, #203, #207, #209, #125, #156, #168, #18, #20, #150, #151, #231 | keep: no task changes what each names |
| new, `launch` | after `link-fragment` merges, rewrite the runbook's "Keep the sign-in link out of the access log" (`docs/server-runbook.md:702`) |
| new, `launch` | household-it's `roles/dubplate-host/trusted-proxy.env` goes unread once `deploy-orpheus` merges; a note for household-it |
| new, `launch` | a pull request touching only `internal/fsys/path.go` starts the fuzz run: the live proof `fuzz-trigger` owes |

## Proposed records

| Record | Choice | Written by |
| --- | --- | --- |
| 0082 | A sign-in link carries its token in the fragment; record 0054 is silent on it, so nothing is superseded | `link-fragment` |

Screened out, each one file or already ruled: the proxy rows in the template; the oneshot unit; the exposure
number; the default host; the contract's directories checked; `PrivateUsers` and `ProcSubset` left open.

## Tasks

Stops: four Ask merges, in any order: `unit-hardening`, `deploy-orpheus`, `link-fragment`, and `fuzz-trigger`.
Nothing waits on any of them.

Spec order is launch order as slots free: pavilion runs fewer than four working sessions, and `admit-unlisted`
and cairn-cms's `made-site-hook` were working at writing.

| Task | Tier | Parent | Minutes | Builds on | Extra reviewers |
| --- | --- | --- | --- | --- | --- |
| `unit-hardening` | ask | none | 50 | Opus | web-auth-security |
| `deploy-orpheus` | ask | none | 80 | Opus | web-auth-security |
| `link-fragment` | ask | none | 85 | Opus | web-auth-security, svelte, daisyui-a11y |
| `fuzz-trigger` | ask | none | 30 | Sonnet | none |

`standards:diff-reviewer` reads every task; Go runs under `go-conventions`, and units and `deploy.sh` under
`vps-conventions`. Minutes are like tasks' (`research`, "Minutes"), and the time clause is twice them. `T` is the
task's name and `B` is `$(git merge-base origin/master HEAD)`. No task takes outside input. A mutation proof
quotes the failing check's own output: a `--- FAIL` line, the leg's error line, or a nonzero exit.

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passes | `bash scripts/gate.sh --merge`, by `dubplate-build` "Full-suite home" | not run | `gate exit: 0` |
| CI passes | `gh pr checks <n>` | no pull request | exit 0 |
| Changes stay in Files | `outside "$T"` | the spec is not on `origin/master` yet | nothing |
| The ledgers are untouched | `git diff --name-only "$B" -- BACKLOG.md BACKLOG-ARCHIVE.md IDEAS.md docs/STATUS.md .claude corpus/cases internal/store/migrations` | nothing | nothing |
| No Go test reaches the network (`deploy-orpheus`, `link-fragment`) | `nonet ./cmd/dubplate-server/ ./internal/auth/` | `ok` for both, exit 0 | the same |

```bash
spec=docs/specs/2026-12-15-launch-groundwork.md
files() { git show "origin/master:$spec" | sed -n "/^Name: $1\$/,/^Parent:/p" | grep '^Files:' | grep -o '`[^`]*`' | tr -d '`'; }
outside() { mapfile -t x < <(files "$1" | sed 's/^/:(exclude,glob)/'); git diff --name-only "$B" -- . "${x[@]}"; }
missing() { f=$1; shift; for t in "$@"; do grep -qF -- "$t" $f || echo "$t"; done; }
code() { grep -v '^[[:space:]]*#' "$1"; }
firstrec() { c=$(git log --reverse --format=%H "$B"..HEAD | head -1); git show "$c:$(git ls-files "docs/decisions/$1-*.md")" | grep -A2 '^## Status'; }
section() { gh pr view "$1" --json body --jq .body | awk -v h="## $2" '/^## /{on=($0==h); next} on'; }
nonet() { u=$(id -u); unshare -rn sh -c "ip link set lo up && exec unshare --map-user=$u --map-group=$u -U \
  env GOTOOLCHAIN=local GOPROXY=off go test -count=1 $*"; }
```

### Task 1: `unit-hardening`

Name: unit-hardening
Tier: ask
Files: `scripts/check.sh`, `systemd/dubplate-server-serve.service`
Parent: none

#107's gaps. The serve unit gains `PrivateDevices=yes`, `ProtectClock=yes`, `ProtectKernelLogs=yes`,
`ProtectHostname=yes`, `ProtectProc=invisible`, `RemoveIPC=yes`, and `SystemCallFilter=~@privileged @resources`. A
`check.sh` leg runs `systemd-analyze security --offline=yes --threshold=12` over every unit under `systemd/` and
prints each score. Where CI scores a unit higher, the number rises to CI's, never past 1.5 (`--threshold=15`); above that the claim is
unmet with both scores. The unit proof runs `serve` from the branch under `systemd-run --user` with every serve-unit
property but `User=`, `ProtectHome=read-only` for the binary's home path, its grants on a temp state directory, and
`LimitNOFILE=1024:4096`, with an env file of test values. The user manager skips `User=`, `ProtectProc=`,
`ProtectControlGroups=`, and `RemoveIPC=`; the pull request names them, argues `ProtectControlGroups` (already in
the unit) and `RemoveIPC` (no SysV IPC in the code) statically, and lists `User=` and `ProtectProc=` unproven until
`launch`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The unit scores at most 1.2 on pavilion | `systemd-analyze security --offline=yes --threshold=12 systemd/*.service 2>&1 \| grep Overall; echo ${PIPESTATUS[0]}` | `...serve.service: 2.3 OK`; `1` | one line for each unit, each at most `1.2`; `0` |
| 2 | CI's score is known | `section <n> 'Unit scores'` | no pull request | the leg's `Overall` line for each unit, quoted from `gh run view <id> --log` of a named run, each at most the leg's number |
| 3 | The real binary runs under the set | `section <n> 'Unit proof'` | master's binary: `GET /dubplate/login 200`; `store/db/dubplate.db 266240 bytes` (`research`) | the `systemd-run` command with the env file's path and no value, `curl`'s `200` for `/dubplate/login`, and `stat`'s nonzero size of `store/db/dubplate.db`, from the branch's binary |
| 4 | The leg can fail | `section <n> Proofs` | the leg does not exist | `ProtectClock=yes` removed: the leg prints `1.3` and exits nonzero at 12; if the number rose, a removal scoring above it (`PrivateDevices`, 1.5) instead |

### Task 2: `deploy-orpheus`

Name: deploy-orpheus
Tier: ask
Files: `scripts/deploy.sh`, `scripts/check-state-dir.sh`, `systemd/dubplate-server-unidecode.service`, `env/dubplate-server.env.template`, `cmd/dubplate-server/templatekeys_test.go`, `docs/server-runbook.md`, `README.md`, `CLAUDE.md`
Parent: none

#204, #106, #107's install, and #89's leg. `HOST` is a full ssh target, `geoff@orpheus.907.life` by default.
`run_remote` sends each command as `sudo -n sh -c '<command>'`, and `--check` prints that form; the env diff's
`cat` and the `install -D` pipe use `sudo -n`; each rsync line carries `--rsync-path='sudo -n rsync'`,
`--chown=root:root`, and `--checksum`. Before the units rsync, in every mode, `deploy.sh` reads the host over ssh
for `HOST_CONTRACT_DIRS`, the four directories `contract.txt` lists: each exists and is owned by `music`, and
`auth` and `store` are mode 0700. It creates none of them, so `DUBPLATE_SERVER_LEAVES` drops `auth` and `store`. A
miss names `roles/dubplate-host` and stops the run.

`systemd/dubplate-server-unidecode.service` is a oneshot unit with no `[Install]`, running
`/usr/local/bin/dubplate-server unidecode install` with `Environment=DUBPLATE_STATE_DIR=/var/lib/dubplate`, as runbook step 7 sets it, the serve unit's hardening, the seven lines of
`unit-hardening`, and one grant, `/var/lib/dubplate/unidecode`; it scores 1.2. `deploy.sh` lists it in
`UNIT_FILES`, keeps the live binary as `/usr/local/bin/dubplate-server.kept` (the runbook's `.prev` is the
operator's), and starts the unit after the `mv` and `daemon-reload`, before any serve restart. A failed start
restores the kept binary with `cp -p` (never `mv -f`, which claim 4 reads as the swap), with no reload, since no unit file changed, and `exit 1` on its own line after it; success removes the copy. `check-state-dir.sh` reads
code lines only, scans the oneshot unit by its `ExecStart` (`:54`), holds its grant to that one directory, and
knows the contract array. The template gains runbook step 8's three proxy rows. Runbook step 7 and the staged swap
become `systemctl start dubplate-server-unidecode.service`; the member-command list keeps `systemd-run` with the
full closed set. `README.md:18` and `CLAUDE.md:61` follow.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | It aims at orpheus | `grep -c -e HCLOUD_TOKEN -e musicbox -e 'root@' scripts/deploy.sh; code scripts/deploy.sh \| grep -cE 'HOST=.*geoff@orpheus\.907\.life'; code scripts/deploy.sh \| grep -cE '^SSH_TARGET='` | `7`; `0`; `1` | `0`; `1`; `0` |
| 2 | Each remote write is root's, by content | `f=scripts/deploy.sh; awk '/^[[:space:]]*rsync /{if ($0 !~ /--checksum/ \|\| $0 !~ /--chown=root:root/ \|\| $0 !~ /--rsync-path=/) n++} END{print n+0}' $f; code $f \| grep -c -e 'sudo -n sh -c' -e 'sudo -n cat \$remote_path' -e 'sudo -n install -D -m 600 -o root -g root /dev/stdin'` | `4`; `0` | `0`; at least `3`, one of each |
| 3 | The contract is read, never created | `f=scripts/deploy.sh; sed -n 's/^DUBPLATE_SERVER_LEAVES=(\(.*\))$/\1/p' $f; code $f \| grep -cE 'install -d .*\$DUBPLATE_(STAGING_DIR\|LIBRARY_ROOT)'; code $f \| grep -c -e roles/dubplate-host -e "stat -c '%U %a'"; awk '/^[^#]*HOST_CONTRACT_DIRS\[@\]/{c=c?c:NR} /^[[:space:]]*rsync /{r=r?r:NR} END{print (c && c<r) ? "before" : "not before"}' $f` | `auth store pictures tokens`; `2`; `0`; `not before` | `pictures tokens`; `0`; at least `2`; `before` |
| 4 | The install is a unit, started in order | `f=scripts/deploy.sh; grep -c -- '-p NoNewPrivileges' $f; sed -n '/^UNIT_FILES=(/,/^)/p' $f \| grep -c dubplate-server-unidecode.service; awk '/^[^#]*mv -f .*\/usr\/local\/bin\/dubplate-server"/{m=NR} /^[^#]*systemctl daemon-reload/{d=NR} /^[^#]*systemctl start dubplate-server-unidecode\.service/{s=NR} END{print (m && d && s && m<d && d<s) ? "in order" : "not in order"}' $f` | `1`; `0`; `not in order` | `0`; `1`; `in order` |
| 4a | A bad table leaves the old binary live | `awk '/^[[:space:]]*#/{next} /dubplate-server\.kept/{if(!s) k=k?k:NR; else r=r?r:NR} /systemctl start dubplate-server-unidecode\.service/{s=s?s:NR} /^[^#]*exit [1-9]/{if(r && !e) e=NR} END{print (k && s && r && e && k<s && s<r && r<e) ? "kept, started, restored, exited" : "no rollback"}' scripts/deploy.sh` | `no rollback` | `kept, started, restored, exited`; under `## Proofs`, the restore line removed prints `no rollback` |
| 5 | The oneshot unit scores at most 1.2 | `systemd-analyze security --offline=yes --threshold=12 systemd/dubplate-server-unidecode.service 2>&1 \| grep Overall; echo ${PIPESTATUS[0]}` | nothing; `1` (`Unit dubplate-server-unidecode.service not found.`) | `...unidecode.service: 1.2 OK`; `0` |
| 6 | The state-dir leg can fail | `section <n> Proofs` | a commented-out `$DUBPLATE_LIB_DIR` pre-create passes (`research`) | the leg's error line and exit `1` for each: the contract check commented out, and the oneshot unit granted `/var/lib/dubplate/store` |
| 7 | The proxy rows render | `go test ./cmd/dubplate-server/ -run 'TestRenderedTemplateDoctor' -v` | `--- PASS`, `client ip` direct | `--- PASS`, asserting `client ip` reads exactly `trusted proxy: X-Forwarded-For from 2 addresses`; the flag-row subtest now proves that deleting the flag row, with the two rows left, fails the load |
| 8 | The docs follow | `grep -c musicbox README.md; grep -c '(deploy.sh pre-creates)' CLAUDE.md; f=docs/server-runbook.md; grep -c 'systemctl start dubplate-server-unidecode.service' $f; grep -c 'systemd-run --wait --pipe --collect' $f; grep -c -- '-p ProtectClock=yes' $f` | `1`; `1`; `0`; `2`; `0` | `0`; `0`; at least `2`; `1`; `1` |

### Task 3: `link-fragment`

Name: link-fragment
Tier: ask
Files: `internal/auth/token.go`, `internal/auth/handlers.go`, `internal/auth/token_test.go`, `internal/auth/handlers_test.go`, `web/src/lib/auth/link-token.ts`, `web/src/hooks.client.ts`, `web/src/routes/login/link/+page.svelte`, `web/scripts/rendered/run.ts`, `cmd/dubplate-server/rendered_test.go`, `cmd/dubplate-server/serve_test.go`, `docs/decisions/0082-*.md`
Parent: none

#13, under record 0082, written first as `Accepted` from `research`'s text. `linkURL` sets the fragment `t=<token>`
in place of the query; `DUBPLATE_PUBLIC_URL` already refuses a fragment (`internal/auth/config.go:378`). The hook
reads the token from the fragment alone, removes a `t` fragment and a `t` query by `history.replaceState`, and runs
again on a `hashchange` at `/login/link`, so a second link opened in the same tab acts as a first load. The mailed
link readers in the Go tests fail on a link with a query `t`. Test-first, with mutation proofs.

Each state's rendered row: `query-token-ignored` (`?t=` shows the missing line, gone from the address bar and every
history write, `history.length` 1); `empty-fragment-token` (`#t=` shows it, fragment removed);
`both-tokens` (`?t=a#t=b` consumes `b`); `second-link` (a `#t=` hashchange in an open tab consumes the new token).
`refused-reload/fragment` holds unchanged; `token-order/fragment` retires. Rows sit under `auth/interstitial/`.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The record leads | `firstrec 0082` | no such file | `Accepted` |
| 2 | The link carries a fragment | `go test ./internal/auth/ -run 'TestLinkURL' -v; grep -c 'login/link#t=' internal/auth/token_test.go` | `--- PASS`; `0` | `--- PASS`; `3` |
| 3 | The mailed link verifies from its fragment only | `go test ./internal/auth/ ./cmd/dubplate-server/` | `ok`; the readers take the query | `ok`, and the mutation `linkURL` back to the query fails both readers, quoted |
| 4 | Each link state has its report | the gate's rendered leg | `token-order/fragment` exists; the four rows do not | the four rows and `refused-reload/fragment` pass, and `token-order/fragment` is gone |
| 5 | No request or history entry carries the token | `auth/interstitial/token-order`, in the gate | passes, excusing the document GET | passes with no logged request carrying the token, the document GET included, `location.hash` empty after load, skip, and click, and today's history-write and `history.state` checks; its fixture state is a non-empty token and a document GET carrying none |
| 6 | It can fail | `section <n> Proofs` | no pull request | each quoted failing: the hook not removing the fragment fails `token-order`; reading the query fails `query-token-ignored`; clearing by `location.hash = ''` fails its `history.length`; no `hashchange` listener fails `second-link` |
| 7 | The page was seen | `section <n> Screens` | no pull request | the interstitial from a `#t=` link at 390 and 1440 px, each capture's path, read in the main loop |

### Task 4: `fuzz-trigger`

Name: fuzz-trigger
Tier: ask
Files: `.github/workflows/fuzz.yml`
Parent: none

#337. `on.pull_request.paths` gains `internal/fsys/**`, since `FuzzValidPath` calls `fsys.ValidPath`. The workflow
has no `push` trigger. The live proof, a later pull request touching only `internal/fsys/path.go`, is owed and
filed ("Backlog sweep").

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | The list holds the path | `yq '.on.pull_request.paths \| contains(["internal/fsys/**"])' .github/workflows/fuzz.yml; yq '.on.push' .github/workflows/fuzz.yml` | `false`; `null` | `true`; `null` |
| 2 | The filter matches `path.go` and still matches the gate | `for p in internal/fsys/path.go internal/intake/gate/zip.go; do yq -o=json '.on.pull_request.paths' .github/workflows/fuzz.yml \| python3 -I -c 'import json,sys,fnmatch; print(any(fnmatch.fnmatch(sys.argv[1],g) for g in json.load(sys.stdin)))' "$p"; done` | `False`; `True` | `True`; `True` |

## Launching the chain

By `building-from-specs` "Chains", with the start prompt it gives and this spec's path, in a chain session of its
own beside `catalog-chain`. The spec reaches `origin/master` before the first tick, since `files()` reads it there.

## Steps for Geoff's session

Each goes through `claude-infra`:

- `claude-show-merge`'s dubplate Ask-only list replaces `web/src/lib/api/link-token.ts` with
  `web/src/lib/auth/link-token.ts`.
- After `fuzz-trigger` merges, `dubplate-build` "Full-suite home" names `internal/fsys` among the triggers.
- After `deploy-orpheus` merges, `.claude/instructions/api-access.md:10-11` drops #204's sentence.

## Calls Claude made

Two change the brief, so they lead.

- The brief's task C has no work: the favicon table and the toggle landed in November, and W5 needs a ruling.
- `deploy-orpheus` holds `docs/server-runbook.md`, so `link-fragment`'s runbook paragraph is a new backlog item.

The rest:

- The serve unit's hardening and its leg are their own task, so `deploy-orpheus` stays under 90 minutes.
- The oneshot unit runs the live binary after the `mv` and `daemon-reload`, before any serve restart.
- Runbook step 7 becomes the unit's start, and the list that stays carries the full closed set.
- A failed table install restores the kept binary and stops the deploy, so a bad table never leaves a broken binary live.
- The contract check reads the host in every mode before the first write, owner and mode included.
- `ProcSubset=pid` stays off, since the store's lock diagnostics read `/proc/locks` (`internal/store/lock.go:152`).
- The leg holds 1.2, the closed set's measured score; CI's higher number wins only up to 1.5.
- The unit proof runs `serve` on a temp state directory with test values and lists what the user manager skips.
- `HOST` is a full ssh target, `geoff@orpheus.907.life` by default, with `sudo -n`, household-it's form.
- The template carries the proxy rows, as runbook step 8 does; household-it's file goes unread.
- `PrivateUsers` stays open, since it remaps the library's other owners.
- The `/srv/music` narrowing waits for a host listing at `launch`.
- `link-fragment` supersedes no record; a query token is stripped unread, and a `hashchange` acts as a first load.
- `fuzz-trigger`'s filter is proved by a glob read, and its live proof is a backlog item.
- `files()` reads the spec from `origin/master`.
- Every task is Ask, since each touches an Ask-only glob.
