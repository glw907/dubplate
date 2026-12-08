# Plan-ready: evidence

Evidence for `docs/specs/2026-12-07-plan-ready.md`, gathered on 2026-12-07 at master `8284de47` on pavilion.
Every command here is read-only. No command reached orpheus, and none used ssh.

## The settled facts, checked

**The old box is gone, and orpheus is the host.**

```console
$ grep -o '^export HCLOUD[A-Z_]*' ~/.local/secrets
export HCLOUD_TOKEN_SERVERS
$ (source ~/.local/secrets && HCLOUD_TOKEN="$HCLOUD_TOKEN_SERVERS" hcloud server list -o columns=name,ipv4,status)
NAME      IPV4             STATUS
orpheus   2.31.61.237      running
ward      <address omitted>   running
$ (source ~/.local/secrets && HCLOUD_TOKEN="$HCLOUD_TOKEN_SERVERS" hcloud server describe orpheus -o format='{{.Image.Name}} {{.ServerType.Name}}')
debian-13 cx33
$ timeout 6 bash -c '</dev/tcp/5.78.148.42/22'; echo "tcp exit $?"
tcp exit 124
```

`scripts/deploy.sh:92-96` still reads `HCLOUD_TOKEN`, which the store no longer holds, and looks up
`hcloud server ip musicbox`. It connects as `root@$HOST` (`:102`). Orpheus refuses that:
household-it `base/sshd_config.d/10-hardening.conf` reads `PermitRootLogin no`, and household-it's
`scripts/apply.sh` works "over ssh as `geoff`" with `sudo` (`docs/systems/servers.md:40`).

Orpheus runs Debian 13. The `vps-conventions` skill, which `CLAUDE.md:55` names before any `systemd/`
or deploy work, describes "a RHEL-family VPS". The retired box ran AlmaLinux (`cloud-init/user-data.yaml:126-127`
names "AlmaLinux's BaseOS/AppStream repos", and `:2` says "first-boot config for AlmaLinux 10").

**No accepted record names a host.**

```console
$ grep -rlniE 'musicbox|5\.78\.148|hetzner|orpheus|cpx|the box' docs/decisions/
docs/decisions/0005-versions.md
docs/decisions/0052-one-static-binary-serves-everything.md
docs/decisions/0028-versions.md
```

0005 is `Superseded by 0028`. 0028:10 says "when the box swap and the earlier pre-release were
dropped", which is history. 0052:26 says "a second runtime on the box", which names no host. 0051:18
names `/var/lib/dubplate/store/`, which orpheus's contract creates. 0057 has no hit. No superseding
record is needed.

## household-it's host contract

household-it `roles/dubplate-host/` at `1466787`:

- `contract.txt:1` cites "install order steps 2, 4, 5, 6, and 8" of dubplate's runbook, and its rows
  are `user music`, `dir /srv/music/library`, `dir /srv/music/staging`, `dir /var/lib/dubplate/auth`,
  `dir /var/lib/dubplate/store`, `file /etc/caddy/sites-available/music.907.life.caddy`,
  `file /etc/dubplate/trusted-proxy.env`, and three `row` lines for the trusted-proxy keys.
- `install.sh:2-3` cites "install order steps 2, 5, 6, and the trusted-proxy rows of step 8". The two
  lists disagree on step 4.
- `install.sh:5` says "The binary, its unit, and server.env arrive with dubplate's own deploy."
- `install.sh:8-9` says "dubplate's backup wants rclone v1.74.3 or later". BACKLOG #198 retires
  rclone from dubplate.
- `music.907.life.caddy` proxies `127.0.0.1:8080`, and nothing imports it until DNS exists.
- `install.sh:14` creates `music` with `--no-create-home`, so the user has no home directory.

dubplate's side of the same host:

- The unit reads one file: `EnvironmentFile=/etc/dubplate/server.env`
  (`systemd/dubplate-server-serve.service:21`). Nothing reads `/etc/dubplate/trusted-proxy.env`.
- The template sets `DUBPLATE_TRUSTED_PROXY_ENABLED=false` (`env/dubplate-server.env.template:106`).
  Behind Caddy that keys every member on one address (runbook `:177-180`).
- The runbook's step 8 puts the three rows in `server.env` (`docs/server-runbook.md:164-175`).
- Runbook step 7 creates `/var/lib/dubplate/unidecode`, which the contract leaves to dubplate's deploy;
  `deploy.sh:29-30` creates it.
- Runbook `:832` says the deploy script's "HOST defaults to the maintainers' server".

Backup and restore on orpheus: household-it `roles/backup/servers-backup:304-326` stops the unit,
copies `/var/lib/dubplate` to `/var/lib/servers/dubplate-staging`, restarts it, and backs up
`/srv/music` and that copy with restic. `server-restore:66-67` restores `/srv/music` and
`/var/lib/dubplate`. household-it BACKLOG #31:200-201: "The backup stores
`/var/lib/servers/dubplate-staging`, and `server-restore` requires `/var/lib/dubplate` ... It stays
latent until dubplate has a unit on orpheus." household-it `docs/systems/servers.md:124`: "dubplate
(`orpheus`) has no unit on the media server yet".

### Mismatches for Geoff to file in household-it

1. The trusted-proxy rows land in a file the unit never reads. Either dubplate's unit gains a second
   `EnvironmentFile=` and the template drops its `false` row, or the role drops `trusted-proxy.env`
   and dubplate's template carries the rows. The dubplate half is BACKLOG item N1 below.
2. `contract.txt:1` and `install.sh:2-3` cite different runbook steps.
3. `install.sh:8-9`'s rclone note goes stale when #198 retires rclone.

## The library and the pavilion Navidrome

Geoff ruled both cutover questions on 2026-12-07, in conversation:

- "The music comes from this workstation." The 0.8 library on orpheus comes from pavilion's `~/Music`,
  the folder the stopgap Navidrome serves. `catalog`'s outcome line names "the folder-admit command
  that brings in music already on disk" (`BACKLOG.md:37-39`), which does the import.
- "Retire the pavilion Navidrome once dubplate launches." The ruling covers the Navidrome service
  only. The service lives in the workstation dotfiles, so Geoff's session files its retirement there
  at launch, and no dubplate task edits it.

The 2026-12-07 library ruling replaces an earlier one. household-it `docs/reference/decisions.md:79`:
"Geoff ruled on 2026-10-20, in chat, that music is deferred to dubplate: 'Pass 3 does the photos
cutover only. Music moves when dubplate goes live on orpheus, from music-library, in that project's
pass. ...'" Since then pavilion's `~/Music` became "a copy of the `library/` folder in the
`music-library` R2 bucket, made on 2026-11-24" (household-it `docs/systems/workstations.md:13`), and
the workstation's `music-backup` (`~/.dotfiles/bin/.local/bin/music-backup:1-8`) copies it back to
the bucket each night with `rclone copy`, which "never deletes at the destination".

The Navidrome import moved after 0.8 (Geoff, 2026-11-20, recorded in BACKLOG #98 by commit
`5799b8a5`). That ruling postdates IDEAS.md:140 (2026-09-24), streamer slice 8
(`docs/specs/2026-09-07-streamer-2-0-design.md:924`), and the replan's rung 16
(`docs/specs/2026-10-05-rungs-12-16-replan-design.md:158`), so it governs.

The retirement archive: `docs/HISTORY.md:660-666` records the only off-box copy of the old stack's tar
at `~/.local/share/dubplate/archive/musicbox-retired-2026-10-05.tar.gz.age`. That path is absent on
pavilion (`ls: cannot access`). thinkpad-x1 was not checked. R2 also holds `state/navidrome.db` and 35
snapshots under `_archive/state/` (HISTORY:664-665).

## Live files that name the old box

```console
$ grep -rn '5\.78\.148\.42\|musicbox' CLAUDE.md .claude docs/STATUS.md docs/server-runbook.md README.md BACKLOG.md scripts cloud-init systemd env | wc -l
20
```

| Hit | Verdict |
| --- | --- |
| `CLAUDE.md:78`, the safety rail | Fix in `orpheus-facts` |
| `.claude/skills/dubplate-build/SKILL.md:112-113`, the Risk map's box line | Fix in `orpheus-facts` |
| `.claude/instructions/api-access.md:9-15` (Hetzner via `provision.sh`, `root@5.78.148.42`) and `:21` ("the box's env file") | Fix in `orpheus-facts`, with the text under "Fix text" |
| `README.md:5-7` (one CPX21 "provisioned from this repo") and `:16-23` ("Kept identifiers") | Fix in `orpheus-facts`, with the text under "Fix text"; `scripts/provision.sh:12-13` points at the section, so it stays |
| `scripts/deploy.sh:13`, `:96`, `:98` | BACKLOG item N1 |
| `scripts/provision.sh:4-194` (8 hits) | BACKLOG item N2 |
| `BACKLOG.md:339` (#2), `:392` (#89) | Sweep, below |

Lines that name `provision.sh` or cloud-init as live, found by
`git grep -n -i -e provision -e cloud-init -- CLAUDE.md .claude README.md docs/server-runbook.md` (7 lines):

| Hit | Verdict |
| --- | --- |
| `CLAUDE.md:3`, "its VPS provisioning (cloud-init and systemd)" | Fix: household-it lays down the host |
| `CLAUDE.md:60`, "cloud-init runs at first boot only; converging a live box is deploy.sh's job" | Fix: name household-it's role in place of cloud-init |
| `CLAUDE.md:51`, `:55`, `:56` (the shell list and the systemd rule name `provision.sh` and `cloud-init/`) | Keep until N2 deletes the files; N2 edits them |
| `README.md:7` | Fix, as above |
| `.claude/instructions/api-access.md:10` | Fix, with the text under "Fix text" |

Generic "the box" wording outside that pattern stays: `.claude/rules/web.md:11`,
`.claude/rules/python.md:19` ("ships to the box"), and `docs/server-runbook.md` (`:313` to `:957`).
Runbook `:832` ("HOST defaults to the maintainers' server") goes with N1.

### Fix text

`N1` and `N2` stand for the ids the task files.

`.claude/instructions/api-access.md`, replacing the Hetzner and box bullets:

```markdown
- **Hetzner**: `HCLOUD_TOKEN_SERVERS`, household-it's token for orpheus and ward, sourced the same
  way. dubplate's `scripts/deploy.sh` and `scripts/provision.sh` still read the retired
  `HCLOUD_TOKEN` until #N1 and #N2 replace them.
- **orpheus**: dubplate's 0.8 host, the Hetzner server `orpheus` (`orpheus.907.life` in DNS, AAAA
  only), which household-it manages and shares with other household services. Reach it by ssh as
  `geoff` with sudo, never as root: household-it sets `PermitRootLogin no`. Prefer `deploy.sh` over
  ad-hoc edits; read-only ssh is fine for reviews. How `deploy.sh` resolves the address is #N1's.
```

and, at `:21`, "renders the box's env file" becomes "renders `/etc/dubplate/server.env` on orpheus".

`README.md`, replacing "Kept identifiers" (`:16-23`) with one or two sentences in this sense, with the
phrase "the retired `musicbox` server" kept on one line:

```markdown
## Kept identifiers

`scripts/deploy.sh` and `scripts/provision.sh` still name the retired `musicbox` server until #N1 and
#N2 replace them.
```

The phrase "the retired `musicbox` server" is the one mention of the old name the live docs allow.

Frozen documents keep their hits: `docs/specs/`, `docs/plans/`, `docs/archive/`, `docs/HISTORY.md`,
and `docs/research/` are history (dubplate-build "Errata"). `docs/STATUS.md` is Geoff's session's
file; today it says "The box is unchanged" and "A full backlog sweep is due", and both are wrong.

## The launch sweep

Scoped to `### launch`, #200, #201, #203, and every On touch item naming the box, `provision.sh`, or
cloud-init. Verdicts follow `standards:backlog-sweep`.

| Item | Verdict | Reason |
| --- | --- | --- |
| #2 | drop | The failed units went with the retired box |
| #10 | duplicate of N2 | `provision.sh` retires |
| #68 | duplicate of N2 | Same |
| #106 | reword | Keep `deploy.sh`'s uid and rsync findings; the `provision.sh` image fallback goes |
| #89 | reword | Orpheus's `/srv/music/staging` is the role's fresh directory (`install.sh:16`), not the old estate's 2000:2000 one; check it is empty before the first deploy. The "music user's home" clause goes (`--no-create-home`). The rest stands |
| #148 | reword | The role creates orpheus's store leaf fresh (`install.sh:18`), so no old store should carry a restore-intent record there; the pre-deploy check becomes a read-only look at deploy time that the leaf is empty, and the hardening stays. Inferred from the role, not checked on the host |
| #37 | reword | The role lays down no roster file and household-it says dubplate has no unit on orpheus (`servers.md:124`), so the runbook's 6d upgrade should not apply and the first deploy follows "Install order"; the deploy confirms it read-only. Inferred, not checked on the host. Enabling `serve`, criterion 14, the `check` halt, secrets in each `music`-uid verb, and SMTP stay |
| #38 | reword | "the box" and "the live box" become orpheus |
| #198 | reword | The `cloud-init/user-data.yaml:127` package clause goes to N2; note household-it `install.sh:8-9`'s rclone line |
| #200 | reword | Orpheus's template sets `DUBPLATE_STATE_DIR=/var/lib/dubplate` and the role creates the store leaf, so "holds only on the box" reads "holds only where the state directory is `/var/lib/dubplate`, as on orpheus" |
| #39 | reword | The tar on the retired host is gone. Name the copies left (the `.age` file HISTORY:660-666 records, and R2 `state/navidrome.db` with `_archive/state/`), and say the second copy is the operator's to make, since 0.8 leaves backups to the operator (#198) |
| #9 | keep, for Geoff | The two albums sat on the retired box; whether a copy exists is unknown |
| #13 | keep | Caddy on orpheus writes no access log (household-it `roles/caddy/Caddyfile` has no `log` directive), and the token is still in the query |
| #41 | keep | Orpheus's restic restores `auth` and `store` together (`server-restore:66-67`); #198's spec decides the restore verb's fate |
| #103 | keep | Orpheus's backup still stops the unit to copy (`servers-backup:304-319`) |
| #40, #107, #120, #201 | keep | No host premise |
| #203 | keep, placed in `launch` | It changes the template `deploy.sh` renders; `deploy.sh:85-88` sources the store itself, so nothing is broken now |
| #98 | keep, On touch, `trigger 0.8.0 launch` | Post-0.8 packaging for strangers, with no host premise. Its line `BACKLOG.md:714-715` records the TLS listener moving into 0.8 (2026-09-24), which `plan-ready`'s TLS ruling item cites |

New items, numbered by `check-backlog --next-id` (204 today):

- **N1** Point `deploy.sh` at orpheus: resolve the host with `HCLOUD_TOKEN_SERVERS` or a fixed name,
  ssh as `geoff` with `sudo`, skip what the contract lays down, render the trusted-proxy rows for the
  Caddy front (mismatch 1), and read the steps against Debian 13. Runbook `:832` follows.
- **N2** Delete `scripts/provision.sh`, `scripts/firewall-rules.json`, and `cloud-init/`, with the
  `check.sh` lines that name them (`:18`, `:110`, `:410-411`) and the `CLAUDE.md:51` and `:55-56`
  mentions. No allow rule in `.claude/settings.json` names them; the workstation's
  `infra/provision.sh` rules are household-it's.
- **N3** Match `docs/server-runbook.md`'s install order to `contract.txt`, so a renumbered step fails
  a check, and settle the trusted-proxy file.
- **N4** Bring pavilion's `~/Music` into dubplate on orpheus with `catalog`'s folder-admit command,
  quoting "The music comes from this workstation." (Geoff, 2026-12-07). Placement: milestone launch.
  The task adds the item's id to `catalog`'s outcome line, so each names the other. How the files
  reach orpheus is the launch spec's call.
- **N5** "Retire the pavilion Navidrome once dubplate launches." (Geoff, 2026-12-07), in `## On touch`
  with `Placement: trigger 0.8.0 launch.` The item says Geoff's session files the retirement in the
  workstation dotfiles at launch. It names only the Navidrome service.
- **N6** Launch waits on household-it #31.

Placements: N1, N2, N3, N4, and N6 are `milestone launch` under `### launch`. N5 is
`trigger 0.8.0 launch` under `## On touch`. Each new item keeps its check string from block 8 on one
line.

## Milestone entries

`check-backlog` source (`~/.claude/plugins/cache/glw907-standards/standards/715a8f2a06f4/bin/check-backlog`):
a line that starts `- ` opens an item, and any other line after an item joins it; a heading resets
the current item. So an entry is a plain paragraph between the `###` heading and the first item.
Probe, on a copy in the scratchpad (on-touch path faults filtered, since the copy has no tree):

```console
$ check-backlog | grep -v "on touch"            # a "Builds from:" paragraph under ### catalog and ### library
$ check-backlog | grep -v "on touch"            # plus "- Builds from: x" under ### playback
BACKLOG.md:254: open item does not end with a 'Placement:' line
```

cairn-cms's `## Milestones` has no entry lines; each milestone is one ordered-list line. Ruling
names inside an entry stay in the paragraph, and each ruling that needs an answer is an item.

| Milestone | Builds from | Frozen or living | Amended by | Needs | Waits on |
| --- | --- | --- | --- | --- | --- |
| `intake` | `docs/specs/2026-10-10-rung-7-intake-design.md`; `docs/research/passb-copy-final.md` | frozen; living | #57, #83, #84, #85, #159 | nothing | #92 |
| `catalog` | `docs/specs/2026-09-02-greenfield-server-build.md` rungs 9, 10 (`:887-932`); `docs/specs/2026-10-10-rung-14a-admin-api-design.md` "Deferred to 14b" (`:627`); streamer hooks 2, 3, 11, 13 (replan `:110-111`) | frozen; frozen; living | #86, #91, #74; N4 (the folder-admit command's first input is pavilion's `~/Music`, and rung 10's no-move diff reads that library, not the retired host's) | `intake` | none |
| `playback` | `docs/specs/2026-09-07-streamer-2-0-design.md` slices 3 to 6 (`:903-920`); `docs/roster-walk.md` | ratified, hooks living; living | #199, #44 | `catalog` | none open; #199 carries Geoff's transcoding rulings |
| `queue` | streamer slices 7 and 8 (`:921-944`); build spec rungs 11, 13 (`:933-938`, `:976-982`) | as above; frozen | #188, #50 | `catalog`, before slice 7 | Whether slice 8's TLS listener and `CAP_NET_BIND_SERVICE` still ship in 0.8 with Caddy in front on orpheus; the import already moved after 0.8 |
| `library` | `docs/specs/2026-09-24-visual-identity-design.md` "Open for rung 7" (`:370`); `docs/specs/2026-09-12-web-surface-standard.md`; `docs/archive/plans/2026-10-11-dubplate-alignment.md:83` | living; living; frozen | #60, #85 (its VI:370-391 half says "move to the web pass after rung 9") | `catalog` | none |
| `launch` | `docs/specs/2026-10-05-rungs-12-16-replan-design.md` rungs 15 to 17 (`:150-179`); build spec rungs 15 to 17; `docs/server-runbook.md`; household-it `roles/dubplate-host/contract.txt` | frozen; frozen; kept current; household-it's | #198, #203, N1, N3, N4 | every milestone (launch bar part 1) | N6 and #39; no open cutover ruling |

`docs/server-runbook.md` is not on the "Errata" list, and tasks edit it in place as an operator doc.

## Done-item outputs today

The single-line checks. "Check blocks" holds the longer ones and the row 1 form.

```console
$ git grep -c -e 'VPS provisioning (cloud-init' -e 'cloud-init runs at first boot only' -- CLAUDE.md
CLAUDE.md:2
$ awk '/^## Won.t do/{exit} {l=tolower($0)} l~/the box/{n++;next} l~/live box/{n++} END{print n+0}' BACKLOG.md
8
$ grep -c '^6\. \*\*`launch`\*\*.*orpheus' BACKLOG.md
0
$ grep -c '^- \*\*#2\*\* ' BACKLOG.md; for i in 10 68; do grep -c "^- \[x\] \*\*#$i\*\*" BACKLOG-ARCHIVE.md; done
0
0
0
$ awk '/\*\*#106\*\*/{f=1} f&&/provision/{n++} f&&/Placement:/{f=0} END{print n+0}' BACKLOG.md
1
$ awk '/^### launch/{f=1;next} /^## /{f=0} f&&/\*\*#203\*\*/{n++} END{print n+0}' BACKLOG.md
0
$ awk '/^## Unplaced/{f=1;next} /^## /{f=0} f&&/^- \[ \]/{n++} END{print n+0}' BACKLOG.md
1
$ check-backlog; check-backlog --next-id; check-backlog --due
ok
204
```

`.claude/worktrees/` is git-ignored (`git check-ignore` exits 0), so `git grep` skips the task's own
worktree when run from the main checkout.

## Check blocks

The spec's done items cite these by number. Run each from the worktree root with `bash`. Outputs
are from master `8284de47`; a scratch copy of `BACKLOG.md` with one sample entry, item, and outcome
line per check printed `catalog ok`, `queue ok`, `The music comes from this workstation: 1`,
`linked #204`, `named #210`, and `agree 1`, so each check can pass.

**Block 3**, `orpheus-facts` row 3. Today it prints only `.claude/instructions/api-access.md:1` (the
last line). When it holds, the first command prints four lines, the second and third each print
`CLAUDE.md:` with a count, and the last prints nothing.

```bash
git grep -c orpheus -- CLAUDE.md .claude/skills/dubplate-build/SKILL.md .claude/instructions/api-access.md README.md
git grep -c -e '`geoff`' -- CLAUDE.md
git grep -c household-it -- CLAUDE.md
git grep -c 'root@' -- .claude/instructions/api-access.md CLAUDE.md
```

**Block 8**, `orpheus-facts` row 8. It counts each string only on the lines of an item whose id is
204 or more. Today every count is `0`; when it holds, each is at least `1`.

```bash
for s in 'HCLOUD_TOKEN_SERVERS' 'scripts/firewall-rules.json' 'contract.txt' \
  'The music comes from this workstation' 'Retire the pavilion Navidrome once dubplate launches' \
  'household-it #31'; do
  printf '%s: ' "$s"
  awk -v s="$s" '/^#/{id=0} /^- /{id=0; if (match($0, /\*\*#[0-9]+\*\*/)) id=substr($0, RSTART+3, RLENGTH-5)+0}
    id>=204 && index($0, s){n++} END{print n+0}' BACKLOG.md
done
```

**Block 10**, `orpheus-facts` row 10. It finds N4's id and checks that `catalog`'s outcome line
(the `2.` entry up to `3.`) holds both `~/Music` and that id. Today it prints `unlinked #none`; when
it holds, `linked #<N4>`. Suggested wording: "the folder-admit command that brings in music already
on disk, including pavilion's `~/Music` (#N4)".

```bash
n4=$(awk '/^#/{id=0} /^- /{id=0; if (match($0, /\*\*#[0-9]+\*\*/)) id=substr($0, RSTART+3, RLENGTH-5)+0}
  id>=204 && index($0, "The music comes from this workstation"){print id; exit}' BACKLOG.md)
awk -v id="#${n4:-none}" '/^2\. \*\*`catalog`\*\*/{f=1} /^3\. /{f=0} f{t=t $0 " "}
  END{print ((index(t, "~/Music") && index(t, id " ") + index(t, id ")") + index(t, id ",")) ? "linked " id : "unlinked " id)}' BACKLOG.md
```

**Block 11**, `plan-ready` row 1. Each entry holds the four labels, and every backticked repo or
household-it path in it exists. Today it prints six `<milestone> no path` lines; when it holds, six
`<milestone> ok`.

```bash
for m in intake catalog playback queue library launch; do
  l=$(awk -v h="### $m" '$0==h{f=1; next} f && (/^- / || /^#/){exit} f{printf "%s ", $0}' BACKLOG.md)
  ok=ok
  for lab in 'Builds from:' 'Amended by:' 'Needs:' 'Waits on:'; do
    case "$l" in *"$lab"*) ;; *) ok="no '$lab'" ;; esac
  done
  paths=$(printf '%s' "$l" | grep -oE '`(docs|internal|cmd|web|scripts|systemd|env|~/Projects/household-it)/[^`]*`' | tr -d '`' | sed 's/:.*//')
  [ -n "$paths" ] || ok="no path"
  for p in $paths; do q="${p/#\~/$HOME}"; [ -e "$q" ] || ok="missing $p"; done
  echo "$m $ok"
done
```

**Block 12**, `plan-ready` row 2. Today it prints the 18 ids as missing (`1,18d0`) and exits 1; when
it holds, nothing.

```bash
diff <(printf '%s\n' 8 57 58 83 84 85 87 88 92 126 130 132 159 189 190 191 192 193 | sort) \
  <(grep -oE '^[|] #[0-9]+ [|]' docs/research/2026-12-07-intake-readiness.md | grep -oE '[0-9]+' | sort)
```

**Block 13**, `plan-ready` row 3. Today it prints `disagree S= stale= none-line=` after three
`No such file` lines; when it holds, `agree <n>`.

```bash
f=docs/research/2026-12-07-intake-readiness.md
s=$(grep -cE '^[|] S[0-9]+ [|]' "$f"); k=$(grep -cE '^[|] #[0-9]+ [|] stale [|]' "$f"); z=$(grep -cx 'No stale claims.' "$f")
if [ "$s" -eq "$k" ] && { [ "$k" -eq 0 ] && [ "$z" -eq 1 ] || [ "$k" -gt 0 ] && [ "$z" -eq 0 ]; }; then echo "agree $k"; else echo "disagree S=$s stale=$k none-line=$z"; fi
```

**Block 14**, `plan-ready` row 4. Today two `No such file` lines and exit 2; when it holds, `1` and
`1`.

```bash
f=docs/research/2026-12-07-intake-readiness.md
grep -cx '### `internal/intake`' "$f"; grep -cx '### `internal/engine/matcher`' "$f"
```

**Block 15**, `plan-ready` row 5. Today `unnamed none`; when it holds, `named #<id>`.

```bash
id=$(awk '/^### queue/{f=1; next} /^## /{f=0} f && /^- \[ \] \*\*#[0-9]+\*\*/ && /TLS listener/{match($0, /#[0-9]+/); print substr($0, RSTART, RLENGTH); exit}' BACKLOG.md)
awk -v id="${id:-none}" '/^### queue/{f=1; next} f && /^- /{exit} f{t=t $0 " "} END{print (index(t, "Waits on:") && index(t, id) ? "named " id : "unnamed " id)}' BACKLOG.md
```

**The Files check**, every task. Today it prints nothing, since master has no change; it prints any
file the task changed outside its Files list.

```console
$ git diff --name-only "$(git merge-base origin/master HEAD)" -- . ':!CLAUDE.md' ':!.claude/skills/dubplate-build/SKILL.md' ':!.claude/instructions/api-access.md' ':!README.md' ':!BACKLOG.md' ':!BACKLOG-ARCHIVE.md'
$ git grep -l \( -e '5\.78\.148\.42' -e musicbox \) --and --not -e 'retired `musicbox` server' -- CLAUDE.md .claude README.md docs/server-runbook.md
.claude/instructions/api-access.md
.claude/skills/dubplate-build/SKILL.md
CLAUDE.md
README.md
```

## Intake inputs

`docs/specs/2026-10-10-rung-7-intake-design.md` is 1,275 lines, revision 2, and says at `:8` that
"when `intake`'s turn comes, a one-page design goes to Geoff". `intake` holds 18 items: #130, #132,
#192, #193, #189, #190, #191, #8, #57, #58, #83, #84, #85, #87, #88, #92, #159, #126.
`scripts/deadcode-exclusions.txt` has 171 lines, 83 naming `matcher`. `standards:go-architecture-reader`
reads one package per run, so the task dispatches it twice.

## Minutes, spend, and refusals

`task-report --repo dubplate --since 2026-11-01`: actual path median 135 minutes over 24 tasks, local
gate median 34.0, CI wait median 53.1. The doc-only tasks nearest this work: PR #40, planned 90 and
measured 35; PR #41, planned 65 and measured 8; PR #42, planned 35, not measured. The last 12 `check`
runs on pull requests took 16 to 25 minutes. A measured path runs from the first commit to ready, so it
includes the task's gate and CI waits. The spec's minutes take PR #40's measured 35 as the base for
backlog and doc edits and add the new work on top.

No task here has a measured spend share. Fable's share is 0, since no task runs on Fable.

`~/.local/state/claude-denials.jsonl`, dubplate rows since 2026-11-07, excluding "Classifier
unavailable": scripted rewrites of code files (`sed -i`, Python heredocs, `gofmt -r`) refused as
"Undermining Oversight" or "Destructive", one `git reset --hard`, one `curl` download, and reads of
another session's tool results. These tasks edit Markdown through the Edit tool, download nothing,
read household-it only through this file, and never reset.

## Sources

The GAO schedule guide's rolling-wave page and PMI's rolling-wave article returned HTTP 403 to
WebFetch and to `curl` on 2026-12-07, so neither is quoted here. The method rests on Geoff's choice of
it in conversation.
