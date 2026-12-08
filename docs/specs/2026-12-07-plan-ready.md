# Spec: dubplate's plan ready for intake

Status: approved. Geoff approved it on 2026-12-07 ("approved").

## Intent

Geoff: "I want to make sure the dubplate's longer term development plan is ready and backlog is
organized before I dive back in." He chose rolling-wave planning: the next milestone, `intake`,
detailed, and each later milestone a placeholder whose entry can fail a check. Evidence, at
`8284de47`, is in `docs/research/2026-12-07-plan-ready.md` ("the research file"). The spec closes no
milestone; it readies `intake`.

Goals:

- No live file treats the retired box as production; `launch` targets orpheus with Geoff's
  2026-12-07 rulings filed.
- Each milestone carries an entry: its documents, their amendments, its needs, and its rulings.
- `intake`'s design and items are read against the code.

Non-goals: no code, script, unit, template, or record change (script changes become items), and no
edit to household-it, the dotfiles, STATUS, or a frozen document.

The work fails, even with every check green, if an entry names a document that doesn't govern its
milestone, if a reworded item hides a launch risk it used to state, or if a stale intake claim
survives because the read skipped an item.

## Approaches

1. Rolling wave: detail `intake`, define the rest. The pick, by Geoff.
2. Read every later milestone's design against the code now. Declined: it goes stale once `intake`
   changes code.
3. Housekeeping only, the plainest: fix the box facts and stop. Declined: it leaves five milestones
   undefined.

## When it goes wrong

A wrong entry misleads until the milestone's own spec reads its design. A bad backlog edit fails
`check-backlog`.

Spend: no measured share per task exists, so none is estimated; Fable's is 0. Geoff's session reads
`claude -p "/usage"` before the first launch and after the last merge, and the chain stops at 85
percent.

## Sources

Rolling wave is published practice (GAO's schedule guide, PMI). Both pages returned 403 on
2026-12-07, so the label rests on Geoff's choice, not a quote. The entry shape rests on the research
file's `check-backlog` probe.

## Assumptions both tasks rest on

- No accepted record names a host (research file, "The settled facts").
- No other session edits `BACKLOG.md` while the chain runs.

## Files

The search `grep -rn '5\.78\.148\.42\|musicbox' CLAUDE.md .claude docs/STATUS.md docs/server-runbook.md README.md BACKLOG.md scripts cloud-init systemd env`
prints 20 lines, each with a verdict in the research file.

## Commands against the denials log

Read through 2026-12-07: refusals hit scripted code rewrites, `git reset --hard`, and downloads.
Tasks edit with the Edit tool, never reset, read household-it only through the research file, and
never ssh.

## Hand-over

Geoff's session commits this spec and the research file with a STATUS update before the first
launch, since STATUS says the box is unchanged and a full sweep is due. `check-backlog --due` prints
nothing.

## Backlog sweep

Scoped to `### launch`, #98, #200, #201, #203, and On touch items naming the box, `provision.sh`, or
cloud-init. Approval lands these edits.

| Item | Verdict |
| --- | --- |
| #2 | drop to `## Won't do`: the units went with the retired host |
| #10, #68 | duplicate of N2 |
| #106, #89, #148, #37, #38, #198, #200, #39 | reword, by the research file's table |
| #9 | keep; Geoff's question |
| #13, #41, #103, #40, #107, #120, #201, #98 | keep |
| #203 | keep, placed in `launch` |

New items N1 to N6 follow the research file. N5, the pavilion Navidrome's retirement, is
`trigger 0.8.0 launch` under On touch; the rest are `milestone launch`.

## Tasks

Stops: `orpheus-facts`, Geoff's merge, which `plan-ready` waits on; then `plan-ready`, which nothing
waits on. "Block N" is a numbered check in the research file's "Check blocks".

| Every task | Command | Today | When it holds |
| --- | --- | --- | --- |
| The gate passes | `bash scripts/gate.sh`, quoted in the pull request | not run | `gate exit: 0` |
| CI passes | `gh pr checks <n>` | no pull request | exit 0 |
| The backlog parses | `check-backlog` | `ok` | `ok` |
| Changes stay in Files | the Files check, one `':!<file>'` per Files entry | nothing | nothing |

### Task 1: `orpheus-facts`

Name: orpheus-facts
Tier: ask
Files: `CLAUDE.md`, `.claude/skills/dubplate-build/SKILL.md`, `.claude/instructions/api-access.md`, `README.md`, `BACKLOG.md`, `BACKLOG-ARCHIVE.md`
Parent: none

The task fixes the research file's "Fix" rows, with its "Fix text". The new safety rail says orpheus is shared household production, managed by
household-it: dubplate writes there only through `scripts/deploy.sh`, after a quiet-box check, and
reviews use read-only ssh as `geoff`. It lands the sweep, rewrites the `launch` outcome line for
orpheus, and files N1 to N6 with ids from `check-backlog --next-id`. The only allowed mention of the
old name is "the retired `musicbox` server", on one line; nothing says "the box". N4 and N5 quote
Geoff's 2026-12-07 rulings word for word, and `catalog`'s outcome line gains pavilion's `~/Music`
with N4's id. `## For Geoff` lists #9, the three household-it mismatches, `vps-conventions`
describing RHEL where orpheus runs Debian 13, and the archive copy on thinkpad-x1.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | No live doc names the old box but the allowed phrase | ``git grep -l \( -e '5\.78\.148\.42' -e musicbox \) --and --not -e 'retired `musicbox` server' -- CLAUDE.md .claude README.md docs/server-runbook.md`` | 4 files | nothing |
| 2 | `CLAUDE.md` drops cloud-init as live | `git grep -c -e 'VPS provisioning (cloud-init' -e 'cloud-init runs at first boot only' -- CLAUDE.md` | `CLAUDE.md:2` | nothing |
| 3 | The docs name orpheus, the rail names `geoff` and household-it, and no `root@` remains | block 3 | `.claude/instructions/api-access.md:1` only | four lines, two `CLAUDE.md:` counts, no `root@` line |
| 4 | No open item treats the box as live | `awk '/^## Won.t do/{exit} {l=tolower($0)} l~/the box/{n++;next} l~/live box/{n++} END{print n+0}' BACKLOG.md` | `8` | `0` |
| 5 | `launch` targets orpheus | ``grep -c '^6\. \*\*`launch`\*\*.*orpheus' BACKLOG.md`` | `0` | `1` |
| 6 | #2 dropped, #10 and #68 closed | `grep -c '^- \*\*#2\*\* ' BACKLOG.md; for i in 10 68; do grep -c "^- \[x\] \*\*#$i\*\*" BACKLOG-ARCHIVE.md; done` | `0 0 0` | `1 1 1` |
| 7 | #106 loses its `provision.sh` half | `awk '/\*\*#106\*\*/{f=1} f&&/provision/{n++} f&&/Placement:/{f=0} END{print n+0}' BACKLOG.md` | `1` | `0` |
| 8 | N1 to N6 filed, each string on a new item | block 8 | six `0`s | each at least `1` |
| 9 | #203 is placed | `awk '/^### launch/{f=1;next} /^## /{f=0} f&&/\*\*#203\*\*/{n++} END{print n+0}' BACKLOG.md` | `0` | `1` |
| 10 | `catalog`'s outcome line names `~/Music` and N4 | block 10 | `unlinked #none` | `linked #<N4>` |

Risk: `runner`. Reviewers: `standards:diff-reviewer`, with the research file's verdict tables,
briefed to check that #10 and #68 archive as duplicates of N2's id, #2's Won't-do line carries its
reason, and #106 keeps its `deploy.sh` uid and rsync findings. Minutes: 50, from PR #40's measured
35-minute path, gate and CI included, plus 15 for six files. Time clause: 100 minutes. Model: Opus
at medium.

### Task 2: `plan-ready`

Name: plan-ready
Tier: ask
Files: `BACKLOG.md`, `BACKLOG-ARCHIVE.md`, `docs/research/2026-12-07-intake-readiness.md`
Parent: orpheus-facts

Ask, not Show, because its pull request carries `## For Geoff`.

Each `###` milestone gains one paragraph before its first item:
`` Builds from: `<path>` (frozen|living)[; ...]. Amended by: ... Needs: ... Waits on: ... ``, with no
line starting `- `. A household-it path takes the `~/Projects/household-it/` prefix. It checks each
row of the research file's milestone table against its documents first. The `queue` entry says
Geoff's 2026-11-20 ruling moved the Navidrome import after 0.8. A ruling item under `### queue`,
`Placement: milestone queue`, cites #98's line that moved the TLS listener into 0.8 and asks
whether it still ships with Caddy in front; the entry's "Waits on:" names its id.

The task dispatches `standards:go-architecture-reader` on Opus at medium, once on `internal/intake`
and once on `internal/engine/matcher`, giving each `scripts/deadcode-exclusions.txt` and record 0050.
Meanwhile it reads `docs/specs/2026-10-10-rung-7-intake-design.md`, what each `intake` item cites, and
the code. The readiness file holds one row per item, `| #n | holds, stale, or done | design file:line | code file:line or none |`,
a `## Stale claims` table of `| Sn |` rows or `No stale claims.`, and one `### \`internal/...\``
section per read. Each finding becomes an item under `intake` or On touch through
`standards:log-issue`; a done item moves to the archive. `## For Geoff` lists #92's three rulings and
the TLS question, and the body quotes each reader's verdict line.

| # | Claim | Command | Today | When it holds |
| --- | --- | --- | --- | --- |
| 1 | Six entries, each with four labels and only paths that exist | block 11 | six `no path` | six `ok` |
| 2 | The item table holds exactly the 18 `intake` ids | block 12 | 18 missing, exit 1 | nothing |
| 3 | Stale rows match `Sn` rows | block 13 | `disagree` | `agree <n>` |
| 4 | One section per read | block 14 | `No such file` | `1`, `1` |
| 5 | `queue` waits on the TLS item | block 15 | `unnamed none` | `named #<id>` |

Risk: `ordinary`. Reviewers: `standards:diff-reviewer`, checking each entry against its documents.
Minutes: 75, PR #40's measured 35 for the backlog edits plus 40 for the intake read with
the readers alongside. Time clause: 150 minutes. Model: Opus at medium.

Neither task touches an `auth-data` path or takes outside input.

## Launching the chain

By `building-from-specs` "Chains", Geoff's session arms
`/loop 15m Run one chain tick for docs/specs/2026-12-07-plan-ready.md, by building-from-specs "Chains".`

## Calls Claude made

- Two tasks, not one: one task would run past the 90-minute split.
- The entry is a paragraph, because `check-backlog` reads a `- ` line as an item.
- `intake` gets an entry too, so all six milestones pass one check.
- #2 is a drop to `## Won't do`, and #10 and #68 are duplicates, by `standards:backlog-sweep`.
- Doc facts are fixed now; script changes wait for `launch` as items, since `deploy.sh` can't reach
  orpheus before N1.
- The architecture reader reads `internal/intake` and `internal/engine/matcher`, where `intake-2`'s
  match probe wires the matcher functions record 0050's list excludes.
- Checks too long for a table cell live in the research file's numbered blocks.
- README keeps a two-sentence "Kept identifiers", since `provision.sh:13` points at it.
- #98 is kept: it is post-0.8 packaging with no host premise.
