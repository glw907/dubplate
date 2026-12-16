# Research: launch groundwork

Evidence for `docs/specs/2026-12-15-launch-groundwork.md`. Code is read at master `3a1e5d3e`, level with
`origin/master`, on 2026-12-16. household-it is read at `e211f8a`, read-only. No command here reached orpheus or
any live service.

## The live files against each kept item

Each candidate the brief named, checked against the code before scoping (Geoff, 2026-12-04).

| Item | What the live files say | Verdict for tonight |
| --- | --- | --- |
| #204 | `scripts/deploy.sh:92-96` reads `HCLOUD_TOKEN` and runs `hcloud server ip musicbox`; `:102` sets `SSH_TARGET="root@$HOST"`. `grep -c -e HCLOUD_TOKEN -e musicbox -e 'root@' scripts/deploy.sh` prints `7` | live: `deploy-orpheus` |
| #204's proxy rows | the template sets `DUBPLATE_TRUSTED_PROXY_ENABLED=false` alone (`env/dubplate-server.env.template:106`); household-it's role writes the three rows to `/etc/dubplate/trusted-proxy.env`, which no unit reads; runbook step 8 (`docs/server-runbook.md:163-174`) puts the rows in `/etc/dubplate/server.env` | live: `deploy-orpheus` carries them in the template |
| #106 | `deploy.sh` rsyncs with `-avz` (owner and group kept from the sender) and checks with `-avzn` (size and mtime) | live: `deploy-orpheus` |
| #107 | `deploy.sh` hand-copies 19 hardening properties into one `systemd-run` (`grep -c -- '-p NoNewPrivileges' scripts/deploy.sh` prints `1`); no gate leg scores a unit; the serve unit scores 2.3 (below) | live: `deploy-orpheus` |
| #89, the substring grep | a commented-out pre-create passes `check-state-dir.sh` (probe below) | live: `deploy-orpheus` |
| #89, `install -d` re-owns the library root | `deploy.sh` runs `install -d -o music -g music -m 0755` on staging and the library root | live: `deploy-orpheus` checks the contract's directories and creates none of them |
| #89, the `/srv/music` narrowing | the serve unit grants `/srv/music` as one entry because `rename(2)` fails with `EXDEV` across two bind mounts (the unit's comment, quoting `man 2 rename`), and admission renames from staging into the library (record 0073). household-it's `install.sh:16` creates only `library` and `staging` under it. Which siblings exist on orpheus is a host fact | trimmed: no offline proof; reword #89 to the host check at `launch` |
| #89, the lexical checks in `backup`, `restore`, `member` | `cmd/dubplate-server/backup.go` and siblings; their tests are `admit-unlisted`'s | cut tonight |
| #13 | `internal/auth/token.go:37` (`linkTokenParam = "t"`) and `:123` (`u.RawQuery = ...`); `web/src/lib/auth/link-token.ts:24` (`captureLinkToken`, reads `location.search`) | live: `link-fragment`. The brief called the backlog's `web/src/lib/auth/link-token.ts` path stale; it is live, at the line the item names |
| #335, the favicon lists | one table, `favicons()` at `internal/webapp/static.go:126`, read by `webapp.go:153` and `static.go:105`; landed in `7cb67bcb` (2026-11-27, "List the favicon forms in one table") | done |
| #335, the scheme-change toggle | `web/src/lib/theme.svelte.ts:49` reads `new MediaQuery('(prefers-color-scheme: dark)')`, which follows a later OS change; landed in `08816fad` (2026-11-29). #335's `SiteHeader.svelte:34` and `:67-69` no longer hold the toggle's state | done |
| #120, W5 | see "W5's rules" below | cut: needs a ruling, and its proofs sit in `web/scripts/rendered/run.ts`, which `link-fragment` holds |
| #337 | `.github/workflows/fuzz.yml:9-13` triggers on `internal/engine/tagio/**`, `internal/intake/gate/**`, the workflow, and `Makefile`; `FuzzValidPath` (`internal/intake/gate/fuzz_test.go:14`) calls `fsys.ValidPath` in `internal/fsys/path.go`. `grep -c 'internal/fsys' .github/workflows/fuzz.yml` prints `0` | live: `fuzz-trigger` |
| #205 | `scripts/provision.sh`, `scripts/firewall-rules.json`, and `cloud-init/` are gone; PR #97 merged 2026-12-15T22:54Z. `README.md:18` and `.claude/instructions/api-access.md:10-11` still name #204 | done, but for the README line `deploy-orpheus` takes |

With C's two header items landed and W5 cut, the brief's task C has no work left, and the spec carries no web
header task.

## W5's rules

The 2026-11-10 review's W5 (`docs/research/2026-11-10-whole-repo-review.md:200`) names component-layer rules no
page uses. Counted today in `web/src` markup, outside `src/lib/styles`:

```text
text-ink-accent 0   text-ink-info 0    text-ink-primary 0 (2 hits: g1.ts's comment, run.ts's fixture)
btn-secondary 0     btn-accent 0       btn-neutral 0      btn-info 0   btn-success 0   btn-warning 0
btn-dash 0          btn-link 0         badge-primary..badge-error 0    link-accent..link-hover 0
mono-label 0        mono-catalog 0     slide-home 0       textarea 0   input-success 0
```

The rendered gate exercises several of them on its own fixtures: `web/scripts/rendered/run.ts:2427` (`btn btn-dash`),
`:2631` and `:2707` (`component/btn-dash-contrast`), `:2998`, `:3017`, `:6249`, `:6259`. #57's built items, approved
in the 2026-12-09 spec and built by `control-system` (PR #54), added the dash, outline, and status-ghost text fix
with that contrast row. Deleting the families no page renders would undo approved work, and the file's own rule
(`components.css:691-695`, "not written yet: no page renders those surfaces") points the other way. Which rule
wins is not a call a task can settle. Removing the dash, `badge-info`, or `link-info` rules edits `run.ts`, which
`link-fragment` holds; `mono-label`, `mono-catalog`, `slide-home`, `text-ink-accent`, and `text-ink-info` are read
by no gate (`grep -rln` over `web/scripts`, 0 hits each), and they are the identity spec's recipes.

## Probes run on 2026-12-16

### The serve unit's exposure today

`systemd-analyze security --offline=yes systemd/dubplate-server-serve.service` (systemd 262, pavilion), exit 0.
The failing rows and the total:

```text
✗ SystemCallFilter=~@resources   ... 0.2      ✗ SystemCallFilter=~@privileged ... 0.2
✗ RemoveIPC=                     ... 0.1      ✗ RootDirectory=/RootImage=      ... 0.1
✗ PrivateDevices=                ... 0.2      ✗ ProtectClock=                  ... 0.2
✗ ProtectKernelLogs=             ... 0.2      ✗ ProtectHostname=               ... 0.1
✗ RestrictAddressFamilies=~AF_UNIX 0.1        ✗ RestrictAddressFamilies=~AF_(INET|INET6) 0.3
✗ DeviceAllow=                   ... 0.2      ✗ ProtectProc=                   ... 0.2
✗ ProcSubset=                    ... 0.1      ✗ PrivateNetwork=                ... 0.5
✗ PrivateUsers=                  ... 0.2      ✗ IPAddressDeny=                 ... 0.2
✗ UMask=                         ... 0.1
→ Overall exposure level for dubplate-server-serve.service: 2.3 OK 🙂
```

### The threshold's scale

`--threshold` counts tenths: on today's unit, `--threshold=23` exits 0 and `--threshold=22` and `--threshold=2`
exit 1. `--threshold=12` exits 1 today.

### The closed set, scored

These first probes carried `ProcSubset=pid` and a oneshot unit running `.new`; the revision at the end drops
both and re-measures.

A copy of the serve unit with eight lines added (`PrivateDevices=yes`, `ProtectClock=yes`,
`ProtectKernelLogs=yes`, `ProtectHostname=yes`, `ProtectProc=invisible`, `ProcSubset=pid`, `RemoveIPC=yes`,
`SystemCallFilter=~@privileged @resources`) scores 1.2. Its remaining rows are the root directory (0.1), the two
address-family rows (0.1, 0.3), `PrivateNetwork` (0.5), `PrivateUsers` (0.2), `DeviceAllow` with `char-rtc:r`
(0.1), `IPAddressDeny` (0.2), and `UMask` (0.1). Serve needs the network for MusicBrainz, the picture sources, and
SMTP, so `PrivateNetwork` and `IPAddressDeny` stay open. Adding `PrivateUsers=yes` scores 1.1; it is left out,
since it remaps every uid but the service's and root's, which the library's owner and group rely on.
`systemd-analyze verify` on the copy prints only the expected box-only `ExecStart` line.

A candidate oneshot unit for the table install (`Type=oneshot`, `User=music`,
`Environment=DUBPLATE_STATE_DIR=/var/lib/dubplate`, `ExecStart=/usr/local/bin/dubplate-server.new unidecode
install`, `ReadWritePaths=/var/lib/dubplate/unidecode`, the serve unit's hardening, the eight lines, and
`UMask=0027`) also scores 1.2, and `verify` prints only the expected `ExecStart` line.

No call in `internal` or `cmd` outside tests uses `Chown`, `Lchown`, `Setuid`, `Setgid`, `Setrlimit`,
`Setpriority`, `SchedSet`, `Prlimit`, `Chroot`, or `Mlock` (`grep -rn` over `--include=*.go`, 0 hits), the calls
`@privileged` and `@resources` hold (`systemd-analyze syscall-filter @privileged @resources`).

### The Go runtime under the set (a toy binary, user manager)

Labelled as what it is: a 25-line Go 1.27.5 program (reads `RLIMIT_NOFILE`, listens on `127.0.0.1:0`, creates and
removes a temp file), run with `systemd-run --user --wait --pipe`, not the system manager and not
`dubplate-server`. With the unit's properties the user manager applies, the eight new ones, and no
`SystemCallErrorNumber`, it printed `ok` and exited 0. Two plants show the user manager applied the filters:
`SystemCallFilter=~socket` exited 1, and `RestrictAddressFamilies=AF_UNIX` exited 1 with `socket: address family
not supported by protocol`. The real binary under the set is `deploy-orpheus`' claim 6, and the system manager on
Debian 13 waits for `launch`.

### Exit 203 under the user manager

The first toy runs, with `PrivateTmp`, `ProtectSystem=strict`, and `ProtectHome`, all exited 203. One property at a
time: a binary under `/tmp` exits 203 with `PrivateTmp=yes` alone; a binary under home exits 203 with
`ProtectHome=yes` alone and 0 with `ProtectHome=read-only`. Each hides the binary's own path. Run from home with
every serve-unit property but `User=`, `ProtectHome=read-only`, `ReadWritePaths=` a scratch directory, the eight
new lines, and `LimitNOFILE=1024:4096`, the toy printed `ok nofile 4095 4096`, wrote into the granted directory,
and got `Read-only file system` beside it; exit 0. That is `deploy-orpheus` claim 6's shape.

### The file-limit raise under the filter

Go raises the soft `RLIMIT_NOFILE` at start. Under `LimitNOFILE=1024:4096` the toy prints `ok nofile 4095 4096`
with no filter, with `SystemCallFilter=~@privileged @resources`, and with that plus `SystemCallErrorNumber=EPERM`:
the raise passes the filter (Go calls `prlimit64`, which `@resources` does not hold), so the set stands with no
error number.

### The leg's two-unit form

`systemd-analyze security --offline=yes --threshold=12` over the scratch serve copy and the candidate oneshot unit
prints `1.2` for each and exits 0; over today's `systemd/*.service` it exits 1.

### `nonet` today

`nonet ./internal/auth/` (the spec's helper) printed `ok  github.com/glw907/dubplate/internal/auth  3.671s`, exit 0.

### CI's runner

The newest `check.yml` run on 2026-12-16 (run `49733054221`) logs `Image: ubuntu-26.04`, image version
`20261129.15.1`. Its systemd version is not in the log, and its exposure scores are unmeasured: the leg's first CI
run measures them (`deploy-orpheus`, claim 5).

### The state-dir leg passes a commented-out line

On a scratch copy of `scripts/check-state-dir.sh`, `scripts/deploy.sh`, `systemd/`, and `env/`: unchanged, the leg
exits 0. With `run_remote "install -d -o music -g music -m 0755 $DUBPLATE_STAGING_DIR"` commented out (`# ` at the
line's start), it prints `state-dir agreement holds.` and exits 0. The `grep -qF` at `check-state-dir.sh:114-118`
matches the line inside the comment.

### Which tests move: two flips in a scratch tree

A scratch copy of `HEAD` (`git archive`), with the workstation's `web/build`, run with every `DUBPLATE_*` unset:

- The template's proxy rows set to `true`, `127.0.0.1,::1`, and `X-Forwarded-For`, then `go test
  ./cmd/dubplate-server/ ./internal/config/ ./internal/serve/`: one failure, `TestRenderedTemplateDoctor` in
  `cmd/dubplate-server/templatekeys_test.go`, two subtests (the `client ip` row, and the subtest that deletes the
  flag row and expects a pass). Doctor then prints `client ip  trusted proxy: X-Forwarded-For from 2 addresses` and
  `boundary probe  127.0.0.1 no listener (a trusted proxy, identity only); forwarded and Connection-listed removal
  unproven: every local address is a trusted proxy`. `internal/config` and `internal/serve` pass.
- `linkURL` changed to `u.Fragment = linkTokenParam + "=" + token`, then `go test ./internal/auth/...
  ./cmd/dubplate-server/ ./internal/webapp/... ./internal/serve/... ./internal/ops/...`: `TestLinkURL` (three
  subtests), `TestConsumeLink_SignsIn`, `TestLogsCarryNoCredential`, and
  `TestRequestLink_ReadsTheExpiryAtEachRequest` fail in `internal/auth/handlers_test.go` and `token_test.go` (all
  through the mailed-link reader at `handlers_test.go:426`), and `TestNewServeShell_AdminRowAppliesByMode` in
  `cmd/dubplate-server/serve_test.go:2030`. `internal/webapp`, `internal/serve`, and `internal/ops` pass.

No moved test is in `admit-unlisted`'s files, and neither flip moves a test in the other task's files.

### household-it, read-only

- `roles/dubplate-host/contract.txt` rows: `user music`; `dir` `/srv/music/library`, `/srv/music/staging`,
  `/var/lib/dubplate/auth`, `/var/lib/dubplate/store`; `file` the Caddy site and
  `/etc/dubplate/trusted-proxy.env`; three `row`s in that file (`ENABLED=true`, `ADDRS=127.0.0.1,::1`,
  `HEADER=X-Forwarded-For`).
- `roles/dubplate-host/install.sh:13-18` also creates `/srv/music` and `/var/lib/dubplate`, both `music:music
  0755`, which `contract.txt` does not list.
- `scripts/apply.sh:52` targets `geoff@$host.907.life` and `:63` proves `sudo -n true` first.
- `base/sudoers.d/geoff`: `geoff ALL=(ALL) NOPASSWD:ALL`, so `sudo -n rsync` and `sudo -n install` run unprompted.
- `base/packages.txt` installs `rsync` and `sudo` on both servers (Debian 13). `.claude/instructions/api-access.md`
  names orpheus `orpheus.907.life` in DNS, AAAA only, reached as `geoff` with sudo, never as root.

## Searches behind the file list

| Search | Count | Hits and verdicts |
| --- | --- | --- |
| `grep -rn -e '?t=' -e "searchParams.get('t')" -e TOKEN_PARAM -e linkTokenParam -e 'Query().Get("t")'` over the tree, less `docs/archive` and `BACKLOG` | 41 | code: `internal/auth/token.go:34,37,123`, `token_test.go:402,408,414`, `handlers_test.go:426`, `cmd/dubplate-server/rendered_test.go:682`, `serve_test.go:1642,2030`, `web/scripts/rendered/run.ts:3842,4042,4099,6494`, `web/src/lib/auth/link-token.ts:14,27,28`: all `link-fragment`'s. `internal/webapp/document_test.go:756` posts `?t=` to prove the log drops a query, still true: dismissed. `internal/harness/subsonic/session/credentials_test.go:88` is a Subsonic fixture: dismissed. `docs/server-runbook.md:704` is `deploy-orpheus`' file: new backlog item. The rest are frozen plans, research, and `docs/HISTORY.md`: dismissed |
| `grep -rn -i query internal/auth/*.go`, non-test | 7 | `handlers.go:18` and `:350`, `token.go:34-35`, `:74`, `:123`: `link-fragment`; `config.go:354-378` refuses a query and a fragment in `DUBPLATE_PUBLIC_URL`, so the minted link never meets a second fragment: kept |
| `grep -n 'systemd-run\|ProtectSystem\|NoNewPrivileges' docs/server-runbook.md` | 11 | the two hand-run property lists (`:137-148`, `:212-226`) and the staged swap (`:968`, `:981`): `deploy-orpheus` |
| `grep -rln 'env.template\|dubplate-server.env'` in `cmd`, `internal`, `web/scripts` | 1 | `cmd/dubplate-server/templatekeys_test.go`: `deploy-orpheus` |
| `grep -rln --include=*_test.go -e systemd/ -e deploy.sh -e ReadWritePaths -e server-runbook -e dubplate-server-serve`, and the same over `web/scripts`, `tools`, `Makefile`, `.github` | 4 | comments only, reading no file: `pictureswire_test.go:192`, `internal/auth/dir_test.go:170`, `templatekeys_test.go:17,159,295`, `Makefile:5`: dismissed |
| `grep -n 'HOST defaults\|musicbox\|root@\|hcloud' docs/server-runbook.md README.md` | 2 | `README.md:18` (`deploy-orpheus`); runbook `:928` says HOST defaults to the maintainers' server, still true |
| `claude-show-merge --ask-only glw907/dubplate` | 30 globs | every task touches one: `deploy-orpheus` (`scripts/**`, `systemd/**`, `env/**`, `cmd/dubplate-server/**`), `link-fragment` (`internal/auth/**`, `cmd/dubplate-server/**`), `fuzz-trigger` (`.github/**`). The list names `web/src/lib/api/link-token.ts`, which does not exist; the live file is `web/src/lib/auth/link-token.ts` |

## The file lists share no path side by side

This script, run from the repo root, turns globbing off and tests every pair of globs across two lists with
bash's `[[ x == y ]]` both ways, where `*` and `**` both cross `/`:

```bash
#!/usr/bin/env bash
# Prints every pair of globs, across two task file lists, that can name one path.
# Two globs overlap when either matches the other read as a path, with ** and * both
# crossing "/" (bash [[ == ]] matching), or when one is a literal prefix directory of the other.
set -uf
declare -A T
T[admit-unlisted]='internal/catalog/** internal/fsys/** internal/intake/** internal/ops/submissions.go internal/ops/opshttp/** internal/store/migrations/0012_catalog.sql internal/store/*_test.go internal/store/testdata/** internal/backup/*_test.go internal/member/roster*.go cmd/dubplate-server/olderstore_test.go cmd/dubplate-server/serve_store_test.go cmd/dubplate-server/backup_test.go cmd/dubplate-server/restore_test.go cmd/dubplate-server/member_test.go cmd/dubplate-server/apisubmissions_test.go docs/decisions/0073-*.md docs/decisions/0075-*.md docs/decisions/0081-*.md'
T[deploy-orpheus]='scripts/deploy.sh scripts/check-state-dir.sh systemd/dubplate-server-unidecode.service env/dubplate-server.env.template cmd/dubplate-server/templatekeys_test.go docs/server-runbook.md README.md CLAUDE.md'
T[unit-hardening]='scripts/check.sh systemd/dubplate-server-serve.service'
T[link-fragment]='internal/auth/token.go internal/auth/handlers.go internal/auth/token_test.go internal/auth/handlers_test.go web/src/lib/auth/link-token.ts web/src/hooks.client.ts web/src/routes/login/link/+page.svelte web/scripts/rendered/run.ts cmd/dubplate-server/rendered_test.go cmd/dubplate-server/serve_test.go docs/decisions/0082-*.md'
T[fuzz-trigger]='.github/workflows/fuzz.yml'
names=(admit-unlisted deploy-orpheus unit-hardening link-fragment fuzz-trigger)
hits=0
for ((i=0; i<${#names[@]}; i++)); do
  for ((j=i+1; j<${#names[@]}; j++)); do
    a=${names[i]}; b=${names[j]}
    for x in ${T[$a]}; do for y in ${T[$b]}; do
      # shellcheck disable=SC2053
      if [[ $x == $y ]] || [[ $y == $x ]]; then echo "OVERLAP $a:$x $b:$y"; hits=$((hits+1)); fi
    done; done
  done
done
echo "pairs checked: 10; overlaps: $hits"
```

Output, with the revised five lists: `pairs checked: 10; overlaps: 0`. A plant that gives `fuzz-trigger` two more
paths, `internal/store/new_test.go` and `systemd/dubplate-server-serve.service`, prints two `OVERLAP` lines, against
`internal/store/*_test.go` and `unit-hardening`'s unit. The test-run flips above show the same split by execution.

## The denials log

`~/.local/state/claude-denials.jsonl`, 2026-11-16 to 2026-12-16: 146 refusals, 33 in dubplate worktrees. Their kinds:
a scripted rewrite of a tracked file (`sed -i`, a Python rewrite, `gofmt -r -w`, `cat > file <<EOF`), `git reset
--hard`, a tarball `curl`, `go run <pkg>@<version>`, a `sed -i` used as a mutation proof, and `gh pr merge` in a
task session. None names `ssh`, `rsync`, `systemd-analyze`, `systemd-run`, `systemctl`, or `deploy.sh` in any repo.
The tasks edit with the Edit tool, mutation proofs included, never run `deploy.sh`, and download nothing.

## Minutes

`task-report --repo dubplate --since 2026-11-15`: 56 scored tasks, planned median 90.0, actual median 93.0, actual
over planned 0.8 at the median and 1.6 at the ninetieth percentile; local gates 25.2 minutes median, CI wait 53.5.

| Task | Minutes | Like tasks |
| --- | --- | --- |
| `unit-hardening` | 50 | PR #40 (a new gate leg and its checker script, 35 minutes) plus 15 for the unit proof's run |
| `deploy-orpheus` | 80 | PR #60 (`deploy.sh`, the serve unit, and Go, 2,178 lines, 55 minutes) plus 15 for the contract read and the runbook lists, and 10 for the heavy lane |
| `link-fragment` | 85 | PR #47 (auth and intake hardening, 762 lines, 53 minutes) plus 10 for the heavy lane and 20 for the five rendered rows and their proofs; PR #57 (page shells over auth and webapp with rendered rows, 125 minutes) is the upper bound |
| `fuzz-trigger` | 30 | PR #96 (`flaky-port-scan`, one file, planned 30); the full gate's median is 25.2 |

## Spend

`claude -p "/usage" --model haiku`: 41 percent for all models and 19 percent for Fable on 2026-12-15 (the brief) and
on 2026-12-16 (this read). Live on pavilion at writing: `admit-unlisted` (dubplate) and `made-site-hook`
(cairn-cms) are `working`; `catalog-chain` and two cairn-cms sessions are interactive. The launch check's
fewer-than-four rule therefore admits one of this spec's tasks until one of those ends.

## Sources

- RFC 3986, section 3.5: "the fragment identifier is separated from the rest of the URI prior to a dereference,
  and thus the identifying information within the fragment itself is dereferenced solely by the user agent".
- `go doc net/url URL`: `Fragment string // fragment for references (without '#')`; `go doc net/url
  URL.EscapedFragment`: "The URL.String method uses EscapedFragment to construct its result."
- Community: Auth0's passwordless flow returns its token in the fragment
  (<https://community.auth0.com/t/in-passwordless-is-it-possible-to-get-access-token-in-the-query-string-instead-of-the-fragment/7100/5>);
  Corbado names Microsoft Defender Safe Links as a scanner that opens links first, which the click-to-consume page
  already handles (<https://www.corbado.com/blog/magic-link-vs-email-otp>). No source found says whether Safe Links
  keeps a fragment; that is the spec's least-proven assumption for `link-fragment`, and its failure lands on the
  existing "Open the link from your email again." line (`web/src/lib/copy/deck.ts:118`).
- `rsync --help` (3.5.2): `--checksum, -c`, `--rsync-path=PROGRAM`, `--chown=USER:GROUP`.
- `systemd-analyze --help`: `--offline=BOOL Perform a security review on unit files`; `--threshold=N Exit with a
  non-zero status when overall exposure level is over threshold value`.

## Proposed records

Record 0054 says sign-in is a mailed signed link and a signed cookie, and is silent on where the token rides, so
`link-fragment` supersedes nothing. The choice meets the screen's first test (business risk: a redeemable token in
every front's log), so it is a proposed record, number 0082, the first after catalog's 0072 to 0081.

```markdown
# 82. A sign-in link carries its token in the fragment

## Status

Accepted

## Context

A mailed sign-in link carried its token in the query, `?t=`, so a front that logs the request line held a
redeemable token until the member clicked (BACKLOG #13). Options: the query, with a runbook rule to drop it
from access logs; the path; the fragment. The plainest option is the query, the usual form. A browser never
sends a fragment in a request (RFC 3986, section 3.5). Record 0054 sets the link and cookie this carries.

## Decision

The mailed link carries the token as `#t=<token>`. The link page's client hook reads the fragment alone,
holds the token in memory, and removes the fragment before the router reads the address. The token leaves
the browser only in the consume request's body, after the member's click. A token in the query is never read.

## Consequences

Holding it costs a link that a mail client which drops fragments cannot use; the member sees the missing-link
line. Undoing it means returning to the query and its log rule. `TestLinkURL` and the rendered row
`auth/interstitial/token-order` hold it.
```

## Candidates the screen left out

- The trusted-proxy rows in the template, not household-it's `trusted-proxy.env`: three lines, and runbook step 8
  already puts them in `server.env`.
- The table install as a oneshot unit: one file, and `vps-conventions` "Gate" asks for `verify` on every unit.
- The exposure leg's number: a constant in `check.sh`.
- `orpheus.907.life` as the default host, as `geoff` with `sudo -n`: one variable, household-it's precedent.
- The contract's directories checked, not created: CLAUDE.md already gives household-it that part of the host.
- `PrivateUsers=` left open: one line.

## Backlog sweep

Scoped to `### launch` and the On touch items whose path the three file lists match. `check-backlog --due` prints
`#219 carries no date` and `#221 carries no date`, so a full sweep is due and does not run here.
`check-backlog --next-id` prints `341` today.

| Item | Evidence |
| --- | --- |
| #204 | live, above; Debian 13 read: the script needs `rsync`, `sudo`, `install`, `systemctl`, all on orpheus by `base/packages.txt` and systemd |
| #106 | live, above. Its image-fallback half (G10) went with #205 |
| #107 | live, above |
| #89 | the grep and the re-own are live; the narrowing waits on a host listing; the lexical checks sit beside `admit-unlisted`'s tests |
| #13 | live; the item's path is right |
| #335 | favicon and toggle landed (`7cb67bcb`, `08816fad`); the masked line and lockup are in `web/src/routes/login/**`, which `link-fragment` edits |
| #120 | W4 is in the login, interstitial, and error routes; W5 needs a ruling (above) |
| #205 | done by PR #97 but for `README.md:18`, which `deploy-orpheus` removes |
| #206 | `deploy-orpheus` settles which file carries the proxy rows; the install-order check still shares `scripts/check.sh` and the runbook with it, and CI cannot read household-it's contract |
| #148, #198, #41 | their tests are in `internal/store/*_test.go` and `internal/backup/*_test.go`, `admit-unlisted`'s |
| #74, #75, #81 | `internal/member/roster*.go`, `admit-unlisted`'s |
| #203 | still needs a home a public repo can carry (2026-12-14 reword) |
| #9, #37, #38, #39, #40, #103, #207, #209 | host or sitting work for `launch` proper; nothing here changes them |
| #337 | live, above |
| #137 (on touch `rendered_test.go`) | its `?t=` log clause goes once `link-fragment` merges, since no request carries the token; the `Cookie` log, the unauthenticated servers, and the fixture-secret check stay |
| #125 (on touch `cmd/dubplate-server/`) | `TestRenderTemplate` is untouched; `deploy-orpheus` edits `TestRenderedTemplateDoctor` |
| #156, #168 (on touch `scripts/check.sh`) | the citation leg is untouched |
| #18, #20, #150, #151, #231 (on touch `run.ts`) | `link-fragment` edits only the interstitial rows |
| #227 (unplaced) | `MemoryMax=` and `GOMEMLIMIT` need orpheus's RAM, a host fact; not swept here |

## Revision of 2026-12-16: a fresh reader's findings

The coordinator settled nine calls from a fresh reader's read; the spec carries each under "Calls Claude made".
The probes behind them follow.

### `ProcSubset=pid` dropped, re-measured

`internal/store/lock.go:152` reads `/proc/locks` to name a lock's holders, which `ProcSubset=pid` hides. The scratch
units without it, the oneshot unit's `ExecStart` now `/usr/local/bin/dubplate-server unidecode install`:

```text
systemd-analyze security --offline=yes --threshold=12 <serve copy> <oneshot copy>
→ Overall exposure level for dubplate-server-serve.service: 1.2 OK 🙂
→ Overall exposure level for dubplate-server-unidecode.service: 1.2 OK 🙂
exit 0
```

The displayed score rounds, so dropping `ProcSubset` leaves 1.2. Each single removal from the serve copy, at
`--threshold=12`:

```text
-ProtectClock     1.3  exit 1      -PrivateDevices   1.5  exit 1
-ProtectKernelLogs 1.4 exit 1      -ProtectHostname  1.3  exit 1
-ProtectProc      1.4  exit 1      -RemoveIPC        1.3  exit 1
-SystemCallFilter=~@privileged @resources   1.5  exit 1
```

At `--threshold=13` the `ProtectClock` removal prints 1.3 and exits 0, so the leg holds 12, and a raised number
takes a removal that scores above it (`PrivateDevices` or the filter, 1.5).

### What the user manager does not apply

systemd.exec(5) on this host, for `ProtectProc=`, `ProtectControlGroups=`, and `RemoveIPC=`: "This option is only
available for system services and is not supported for services running in per-user instances of the service
manager." For `ProtectHome=`, `PrivateDevices=`, `ProtectHostname=`, `ProtectClock=`, `ProtectKernelTunables=`,
`ProtectKernelModules=`, and `ProtectKernelLogs=`: available "for services running in per-user instances of the
service manager in which case PrivateUsers= is implicitly enabled". `User=` switches users, which only the system
manager can. `grep -rln -E 'Shmget|Semget|Msgget|SysvShm|shmget'` over `internal` and `cmd`: 0 files, so
`RemoveIPC` has nothing to remove. `ProtectControlGroups=yes` is in today's unit.

### The real `serve` under the closed set, today

Master's binary, built with `go build -o ~/.cache/dubplate-unitproof/dubplate-server ./cmd/dubplate-server`, its
table installed from the cached wheel, and an env file of test values whose secrets came from `openssl rand -hex`
at run time (the secret guard refused literals). `doctor` under that env exited 0. Then, with every serve-unit
property but `User=`, `ProtectHome=read-only`, `ReadWritePaths=` the temp state leaves and music directory,
the seven new lines, and `LimitNOFILE=1024:4096`, as a transient user unit:

```text
systemd-run --user --unit=dubplate-unitproof --collect -q -p EnvironmentFile=<temp>/serve.env ... <temp>/dubplate-server serve
GET /dubplate/login 200
<temp>/state/store/db/dubplate.db 266240 bytes
INFO webapp: document request method=GET path=/dubplate/login status=200
```

The unit was stopped and the directory, env file included, removed.

### `nonet` today

`nonet ./cmd/dubplate-server/ ./internal/auth/`: `ok  .../cmd/dubplate-server  103.712s` and `ok
.../internal/auth  3.775s`, exit 0.

### `deploy.sh`'s lines today

Four `rsync` lines, none with `--checksum`, `--chown=root:root`, and `--rsync-path=`; no `sudo -n` anywhere;
`SSH_TARGET="root@$HOST"` at `:102`; `DUBPLATE_SERVER_LEAVES=(auth store pictures tokens)` at `:286`; the
`mv -f` at `:399` and `systemctl daemon-reload` at `:446`, with no unit start. `check-state-dir.sh:110` greps the
`$DUBPLATE_LIB_DIR` pre-create with `grep -qF`; commented out on a scratch copy, the leg prints `state-dir agreement
holds.` and exits 0. `check-state-dir.sh:54` admits a unit as a server unit by `^ExecStart=/usr/local/bin/dubplate-server( |$)`,
which the oneshot unit's `ExecStart` matches once it runs the live binary.

### The runbook and `CLAUDE.md` today

`docs/server-runbook.md` holds two `systemd-run --wait --pipe --collect` blocks (step 7, `:137-148`; step 10,
`:212-226`) and no `ProtectClock`; one `would run: systemd-run` line (`:981`). `CLAUDE.md:61` reads "(deploy.sh
pre-creates)", which stops being whole once the contract's directories are only checked.

### `fuzz.yml`, read as YAML

`yq` v4.55.1: `.on.pull_request.paths` is `internal/engine/tagio/**`, `internal/intake/gate/**`,
`.github/workflows/fuzz.yml`, `Makefile`; `.on.push` is `null`; `contains(["internal/fsys/**"])` is `false`. Python's
`fnmatch`, whose `*` crosses `/` as GitHub's `**` does, matches `internal/fsys/path.go` against the list: `False`;
`internal/intake/gate/zip.go`: `True`.

### The rollback check

`deploy-orpheus` claim 4a's `awk` on today's `scripts/deploy.sh` prints `no rollback`. On an eight-line stand-in
that keeps the binary as `.kept`, swaps, reloads, starts the unit, and on failure restores `.kept` and runs `exit 1`,
it prints `kept, started, restored, exited`; with the restore line removed it prints `no rollback`. The kept copy
is `.kept`, not `.prev`, because `docs/server-runbook.md` (2 hits) uses `.prev` for the operator's own rollback
copies, which a successful deploy must not delete.
