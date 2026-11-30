# Spec: dubplate's built choices as decision records

Status: approved. Geoff approved it on 2026-11-30 ("approved").

## Intent

dubplate's records in `docs/decisions/` hold its rules about code shape: words, verbs, ids, clocks,
and configuration homes. The choices that would cost most to undo, such as SQLite, the magic link,
and the embedded web app, sit in specs, package docs, and the build skill, where an agent may never
look. This spec brings those choices into records, and brings every record into the form of
building-from-specs `references/repo-files.md` "Decision records": the options, the plainest of
them, the pick, the cost to hold and to undo it, and the check that shows it, in at most 200 words.
It carries BACKLOG #194 and #195.

The evidence, at `f8d6e189`, is in `docs/research/2026-11-29-records-plan.md`: the screen, the text
of eleven records, the replacement map, and a loop that compares records with that text.

### Goals

- Every accepted record is in the form, and the gate fails a record that isn't.
- The nine built choices the screen kept, and Geoff's dependency ruling, are accepted records.
- The configuration-homes test finds its packages from the tree, and record 0010's successor says
  so.

### Non-goals

- No code changes outside `internal/archtest`, the new `scripts/check-records.sh`, and comments
  that cite a record number.
- No new decision but Geoff's dependency ruling and the rule change in "Calls Claude made".

### Failure, even if it works

The work fails if a replacement drops or adds a binding sentence, or if an agent reading a record
finds a test or filename that no longer exists.

## The records

| Number | Record |
| --- | --- |
| 0020 | Configuration has fixed homes in every package (supersedes 0010) |
| 0021 to 0037 | The replacements of 0001, 0002, 0004 to 0009, and 0011 to 0019 |
| 0038 | The store is one SQLite file with one writer |
| 0039 | One static binary serves everything |
| 0040 | The admin API is one POST per operation |
| 0041 | Sign-in is a magic link and a signed session cookie |
| 0042 | Settings live in the store, seeded from the environment |
| 0043 | Import layers are gate checks |
| 0044 | Every request passes one shell, and the origin check guards writes |
| 0045 | Tag I/O is pure Go |
| 0046 | Migrations run on an in-house runner |
| 0047 | dubplate stays lean on outside dependencies |

A replacement that splits moves the numbers after it, by the research file's "Record numbers".

## Approaches

1. Supersede each accepted record with one in the form that carries its decision, changing only the
   old record's status line, as record 0001 requires and as 0019 did for 0003. This is the pick.
2. Supersede 0001 with a record that allows edits for form, then edit in place. `repo-files.md`
   says a record is never edited.
3. Apply the form to new records only. It is the plainest, and it leaves the existing records
   without options or costs.

## What happens when it goes wrong

A replacement that loses a binding sentence stays wrong until someone compares the two records. The
`records-form` pull request maps each binding sentence to its new place, and its reviewer checks the
map. A form check that accepts a bad record fails silently. The task proves it on bad records in a
temp folder. Text that drifts from the research file would bind words Geoff didn't approve, and the
comparison loop catches it in every record written in full here.

## Mechanisms and their sources

- Record form: Nygard (<https://www.cognitect.com/blog/2011/11/15/documenting-architecture-decisions>),
  with what `repo-files.md` adds. Screen: Zimmermann's seven tests, by `planning-a-system.md`.
- Superseding: record 0001. A replacement too long for 200 words splits, and the old record reads
  `Superseded by A and B`, or `Superseded by A, B, and C`.
- Record check: a new `scripts/check-records.sh [dir]` (default `docs/decisions`) replaces the
  status leg at `check.sh:970`, keeps its checks, and accepts several successor numbers. For an
  Accepted or Proposed record it joins each section's lines and checks the four headings in order,
  `wc -w` at most 200, `The plainest option` in `## Context`, and `Holding it costs` and
  `Undoing it` in `## Consequences`, and that each record it cites is Accepted. Its last line is
  `check-records.sh: <n> records checked, <k> problems.`
- Configuration homes: `internal/archtest/confighomes_test.go` walks every package under
  `internal/` except `config`, `settings`, and `ops/admin`, with one subtest for each package that
  imports configuration. There, a non-test file other than
  `config.go` and `doctor.go` doesn't import `internal/config`, and imports `internal/settings`
  only to name `Reader` or `ReadError`.

## Assumptions

- No other session edits `docs/decisions/` while the chain runs.
- `internal/store/migrations/0007_snake_case.sql` keeps its `record 0017` comment, since every
  store's ledger holds that file's SHA-256 (`internal/store/migrate.go:178`).

## Files

The citation search,
`git grep -nE "(decisions/|record |Record |records? )00(0[1-9]|1[0-9])" -- . ':!docs' ':!BACKLOG.md' ':!IDEAS.md'`,
prints 17 lines today, in the files `records-form` lists, the migration comment, and a false match
at `internal/store/restore_test.go:830`.

## Commands against the denials log

Read through 2026-11-29: tasks run `go test`, `bash scripts/gate.sh`, `shellcheck`, `git`, and
`gh`. Past refusals hit a failure planted in a worktree file and a `git reset --hard`, so every
failing fixture lives in `mktemp -d` or `t.TempDir()`, and no task resets.

## Done items every task carries

`B` is `$(git merge-base origin/master HEAD)`. `L` is the comparison loop, saved by
``awk '/^## Checking the text/{f=1} f&&/^```bash$/{g=1;next} g&&/^```$/{exit} g' docs/research/2026-11-29-records-plan.md > "$(mktemp -d)/loop.sh"``,
and run as `bash <that path> <block numbers>`.

1. `git diff "$B" --name-only -- docs/STATUS.md BACKLOG.md` prints nothing.
2. `bash scripts/gate.sh` passes from the worktree root, and the pull request quotes its
   `gate exit: 0` line.
3. `gh pr checks <n>` lists every check as `pass`.
4. The pull request's `## Backlog` lists each item this spec folds into the task, with the short hash
   of the commit that fixed it.

## Tasks

Stops: `records-form` and `new-records` are Ask tasks, and each child waits on its parent's merge.

### Task 1: `config-holders`

Name: config-holders
Tier: show
Files: `internal/archtest/**`, `docs/decisions/**`
Parent: none

The test walks the tree in place of its hand-kept list, which misses `internal/ops/admin` (#195).
That package is the settings write path and names 20 configuration identifiers. It becomes exempt,
with the reason in a comment. The walk drops the clause that fails a listed package with no
`config.go`, and `internal/member` passes on its `doctor.go`. The task writes record 0020 and sets 0010's status to
`Superseded by 0020`.

Done when the common items hold, and:

1. `grep -c '^var configHolders' internal/archtest/confighomes_test.go` prints `1` today and `0`
   after.
2. `grep -c '"ops/admin"' internal/archtest/confighomes_test.go` prints `0` today and `1` after, in
   the exempt list beside its reason.
3. `go test ./internal/archtest -run 'TestConfigHomeCheckFiresOnFixture$' -v` prints
   `testing: warning: no tests to run` today, and `--- PASS: TestConfigHomeCheckFiresOnFixture`
   after. The test writes a tree into `t.TempDir()` with a package whose `service.go` imports
   `internal/config` and a package with no `config.go` whose `jobs.go` imports `internal/settings`
   for `settings.Accessor`, and asserts that the check names both files.
4. `go test ./internal/archtest -run 'TestConfigurationStaysInConfigFiles$' -v` prints eight
   `--- PASS: TestConfigurationStaysInConfigFiles/` lines today and nine after: auth, backup,
   intake, member, notify, ops/jobs, serve, store, and webapp.
5. `L` with block 2 prints `missing: # N. Configuration has fixed homes in every package` today and
   nothing after.

Risk: `ordinary`. Reviewers: `standards:diff-reviewer`, with the go-conventions bar. Minutes: 35,
from PR #22's measured 32 and one record. Time clause: 70 minutes. Model: Sonnet at high.

### Task 2: `records-form`

Name: records-form
Tier: ask
Files: `docs/decisions/**`, `scripts/check.sh`, `scripts/check-records.sh`, `CLAUDE.md`,
`.claude/skills/dubplate-build/SKILL.md`, `.golangci.yml`, `internal/archtest/*.go`,
`internal/doctor/doctor.go`
Parent: config-holders

Records from 0021 supersede the rest by the research file's map, each binding sentence carried word
for word. 0001's replacement adds the form, the split rule, and the record check, and 0016's cites
`internal/archtest/source_test.go` (#194). The new script joins `CLAUDE.md`'s shell list and the
case at `check.sh:386`. Each citation the search finds, except the migration comment, moves to the
replacement's number.

Done when the common items hold, and:

1. `bash scripts/check-records.sh; echo "exit $?"` prints `No such file or directory` and
   `exit 127` today, and after prints `check-records.sh: <n> records checked, 0 problems.` and
   `exit 0`.
2. `d=$(mktemp -d) && printf '# 99. Bad\n\n## Status\n\nAccepted\n\n## Context\n\nx\n\n## Decision\n\nx\n\n## Consequences\n\nx\n' > "$d/0099-bad.md" && bash scripts/check-records.sh "$d"; echo "exit $?"`
   prints `exit 127` today, and after prints a line naming `0099-bad.md`, the count line with
   `1 problems`, and `exit 1`. The pull request also shows, in temp folders, a 201-word record that
   fails and a record that passes with `The plainest` and `option` on two lines.
3. `awk 'FNR==1{s=0} /^## Status/{s=1;next} s&&NF{print; s=0; nextfile}' docs/decisions/00[01][0-9]-*.md | grep -cx Accepted`
   prints `17` at `B` and `0` after.
4. `git diff "$B" -U0 -- 'docs/decisions/00[01][0-9]-*.md' | grep -vE '^(\+\+\+ b/|--- a/)' | grep -E '^[+-]' | grep -cvE '^[+-](Accepted|Superseded by [0-9]{4}((,| and|, and) [0-9]{4})*)$'`
   prints `0` at `B` and after, and the same diff holds 17 `-Accepted` lines after.
5. The citation search under "Files" prints 17 lines today and 2 after: the migration comment and
   the false match.
6. `grep -c check-records.sh CLAUDE.md` prints `0` today and `1` after.
7. The pull request holds the final number map, and, for each old record, each binding sentence
   with the replacement and section that carries it.

Risk: `runner`. Reviewers: `standards:diff-reviewer`, briefed to check the binding-sentence map.
Minutes: 90, twice PR #26's measured 43 for 15 records. Time clause: 180 minutes. Model: Opus at
high.

### Task 3: `new-records`

Name: new-records
Tier: ask
Files: `docs/decisions/**`, `internal/archtest/**`, `.claude/rules/web.md`, `.claude/skills/dubplate-build/SKILL.md`
Parent: records-form

The task writes the ten records from the research file, and the `os/exec` test record 0047 names. Record 0001 has the build files point at a
rule by number, never restate it, so the stack sentences of `.claude/rules/web.md` (`SvelteKit in
static mode` to `none exists.`, keeping `Svelte 5 runes, DaisyUI 5`) point at the static-binary record. The skill's "Gate" paragraph on
import rules points at the import-layers record, keeping its last sentence.

Done when the common items hold, and:

1. `L` with blocks 3 to 12 prints ten `missing:` lines today and nothing after.
2. `bash scripts/check-records.sh` prints a count ten higher than at `B`, with `0 problems.`
3. `grep -c adapter-static .claude/rules/web.md` and `grep -c kin-openapi .claude/skills/dubplate-build/SKILL.md`
   each print `1` today and `0` after, and each file cites its record by number.
4. `go test ./internal/archtest -run OutsideProgram -v` prints `--- PASS: TestOutsideProgramsStayInTheirPackages`
   and `--- PASS: TestOutsideProgramCheckFiresOnFixture`, the second failing a fixture package outside the list
   that imports `os/exec`. The list holds `internal/backup`, by the rung 6 spec.

Risk: `runner`. Reviewers: `standards:diff-reviewer`. Minutes: 65, from PR #26's 43 and 20 for the test. Time clause:
130 minutes. Model: Sonnet at high.

## Launching the chain

By `building-from-specs` "Chains": Geoff's session, on Sonnet at medium from `~/Projects/dubplate`,
runs the launch checks while he is present, then arms
`/loop 15m Run one chain tick for docs/specs/2026-11-29-records-plan.md, by building-from-specs "Chains".`
After the last merge, Geoff's session updates the record count in STATUS.

## Backlog sweep

Scoped to items naming a record, `internal/archtest`, `CLAUDE.md`, or the build skill. Approval
lands these edits, with the research file's "Backlog rewords".

| Item | Verdict | Reason |
| --- | --- | --- |
| #194 | fold into `config-holders` and `records-form` | Records 0020 and 0016's replacement cite the moved tests |
| #195 | fold into `config-holders` | The test walks the tree |
| #185 | done | Commit `360712b4` |
| #88 | reword | Only the `sweepNonces` goroutine that nothing joins remains |
| #156 | reword | The skip at `check.sh:825` can go |
| #168 | keep | The leg still skips test files |
| #176 | keep | Still open in STATUS |

Three new items: `internal/auth/doc.go` names the wrong home for the import test. Geoff's backup
ruling needs a spec that retires `internal/backup`, rclone, and the box's `flac` tools, and trims
rung 16's backup scope. His transcoding rulings (Opus first, MP3 as the fallback, ffmpeg allowed,
the latest iOS only) need a spec that amends the streamer's from
`docs/research/2026-11-29-ios-streaming.md`. A scheduled database backup like Navidrome's goes to
`IDEAS.md` as a post-0.8 feature (Geoff, 2026-11-29). The full sweep is due (120 open items, 15
swept in 90 days) and runs on Geoff's word.

## Calls Claude made

- `ops/admin` is exempt as a package, not by its 20 named identifiers. Record 0020 states this change
  to 0010's rule, with the `Reader` and `ReadError` allowance the test already holds.
- The screen kept nine of thirteen choices. Geoff's ruling of 2026-11-29 leaves backups to the
  operator at 0.8. `tusd`, the `Unidecode` build, and FLAC-only rank lower.
- Each new record names the options its source weighed, and marks any other as hindsight.
