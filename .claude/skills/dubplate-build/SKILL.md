---
name: dubplate-build
description: >
  The dubplate facts for building work from a spec: gate, fast lane, full-suite home, worktree setup,
  CI watch, risk map, reviewers by path, and the coding conventions. Use when building, resuming, or
  reviewing a task in dubplate. Use it with `building-from-specs`, which owns the lifecycle.
---

# Dubplate build

`building-from-specs` owns the lifecycle: launch, goal, review, pull request, merge. This skill holds
the facts that process leaves to the repo. Paths are relative to the repo root. The binding
decisions are records in `docs/decisions/`, the backlog is in `BACKLOG.md`, and specs are under
`docs/specs/`.

## Gate

Run `bash scripts/gate.sh` from the worktree root with the Bash tool's `timeout: 600000`, and
re-issue it on exit 75 until it prints `gate exit:`. The wrapper builds the gate string from a fixed
flag set and hands it to `cairn-run-gate`, which keeps the lane lock and the run records. The full
gate launches Playwright's Chromium for the rendered leg, so it takes the heavy lane. Never commit
red. Never accept a task on a bare `bash scripts/check.sh`: CI runs that form by design, and the
gate is the form a task's evidence quotes. `scripts/check.sh`'s header lists every leg.

The import rules are in record 0056, and the gate runs each as a depguard rule, a row of the `layers`
table, or a test in `internal/archtest`. The same package holds the clock, sentinel-text, and
configuration-homes checks.

The process-citation leg fails on a shipped Go comment under `cmd` or `internal` that cites a rung,
task, resolution, or plan line. A wider pattern (contract, ruling, fold, pass, and conductor tags,
and a name) applies everywhere except `cmd/dubplate-server`, `internal/serve`, `internal/auth`, and
`internal/intake`, whose comments BACKLOG #156 clears.

Three workstation prerequisites sit outside the gate, because no test opens a network connection:
`npm ci --prefix web`, `make unidecode-wheel` (the verified Unidecode 1.4.0 wheel in the user cache,
which the unidecode tests and the install verb's tests read), and `make subsonic-xsd` (the pinned
Subsonic 1.16.1 XSD in the user cache, read by the harness's XML tier and never committed). The XML
tier also needs `xmllint` at libxml 2.15.4 on `PATH`, held by `brew pin libxml2` because its
messages land in goldens. Eight installed formulae depend on it and are held with it: chafa, ffmpeg,
gdk-pixbuf, imagemagick, librsvg, libxkbcommon, shared-mime-info, and xdotool.

The lossy copies (spec `docs/specs/2026-12-16-playback.md`) need Homebrew's `ffmpeg` on `PATH`, built with
`libopus` and `libmp3lame`: `ffmpeg -hide_banner -encoders` lists both. It is ffmpeg 9.1 on pavilion today.

A libxml2 bump (record 0027) is `brew unpin libxml2 && brew upgrade libxml2`, then regenerate the XML
goldens, `brew pin libxml2`, and upgrade the eight held dependents.

## Fast lane

Use `bash scripts/gate.sh --scope-changed` between steps. On a branch it measures from the merge
base with master. `--dry-run` prints the scope and runs nothing.

- An empty change set falls back to the full form.
- `check.sh` classes `go.mod`, `go.sum`, `web/package*.json`, `scripts/check-state-dir.sh`, and
  `Makefile` as gate machinery, and a scoped run that touches one becomes full. A task whose first
  step moves one of them (a dependency sweep) commits that step, then passes `--base <sha>` on every
  later fast lane, where `<sha>` is the full 40-hex id of the commit that ends the sweep step. Later
  scoped runs then exclude the sweep. `check.sh` diffs the working tree against the base, so a base
  from before the sweep keeps `go.mod` in the change set and every fast lane runs full.
- `gate.sh` refuses a `--base` that is not exactly 40 lowercase hex characters, prints its usage, and
  exits 2. `check.sh` uses a 40-hex base only when it resolves to itself and is an ancestor of
  `HEAD`. Otherwise the run promotes to full and its `scope=` line names the reason. A later commit
  that is still an ancestor of `HEAD` passes validation and narrows the scope, so a wrong base can
  hide a change from a fast lane. `gate.sh --merge` before the pull request is ready runs the full
  form and restores the coverage.

## Full-suite home

CI. `.github/workflows/check.yml` runs `bash scripts/check.sh` on every push to a pull request, then
the race detector as its "Run the race detector" step (`make test-race`), which no local gate runs.
`.github/workflows/fuzz.yml` runs `make fuzz FUZZTIME=1m` on a pull request that touches
`internal/engine/tagio`, `internal/intake/gate`, `internal/fsys`, the workflow, or the `Makefile`. Before
a pull request is marked ready, run `bash scripts/gate.sh --merge` locally: it is the full gate plus
one gitleaks scan over `master..HEAD` with git history, the only leg CI cannot run. The scoped form
narrows gitleaks to the change set, so a secret one commit added and a later one removed is visible
only to `--merge`.

When the task touches `cmd/harness` or `internal/harness`, also run
`go vet -tags oracle ./cmd/harness/... ./internal/harness/...`. The gate never builds the
`//go:build oracle` files, so nothing else reads them.

`RUN_GATE_IF_BUSY=defer` is allowed except on an `auth-data` task.

## Worktree setup

Run `npm ci --prefix web`, then `(cd web && npx svelte-kit sync)`, in the new worktree before the
first gate. The gate refuses a worktree without `web/node_modules` (`make web: web/node_modules
absent`), and `npm run check --prefix web` fails with `File '$app/tsconfig' not found` until
`svelte-kit sync` has generated `.svelte-kit`.

The beets venv (`tools/venv/`) is gitignored and `make derive` sits outside the gate, so a worktree's
gate goes green without the one leg that exercises beets. A task that needs the venv builds it in the
worktree with the two commands in `tools/venv/README.md`
(`uv venv --python 3.13 tools/venv/.venv`, then
`uv pip install --python tools/venv/.venv/bin/python -r tools/venv/requirements.txt`) and runs
`make derive` there. `corpus/` is tracked, so the worktree has it. The OpenSubsonic harness
(`internal/harness/subsonic`, `internal/opensubsonic`, `cmd/harness`) needs no venv, no beets, and no
`corpus/`.

## CI watch

After each push, run `gh pr checks <n> --watch --fail-fast` as a background Bash task, bare. The
fallback is `gh run watch <run id> --exit-status`.

## Risk map

`auth-data`: `internal/auth/**`, `internal/serve/**`, `internal/webapp/**`, `internal/ops/**`,
`internal/store/migrations/**`, `cmd/dubplate-server/**`, `internal/intake/**`,
`internal/pictures/**`, `internal/catalog/**`, `internal/subsonic/**`, `internal/apppass/**`, `internal/member/**`,
`internal/copies/**`, `internal/volume/**`, `internal/share/**`, `internal/stars/**`, `internal/plays/**`,
`internal/playlist/**`, `internal/playqueue/**`, `internal/notes/**`, `web/src/routes/{login,members}/**`, and
`systemd/**`.
The five playback packages serve the music API, its credentials, the lossy copies, served volume, and the one
anonymous route that serves audio. The five member-state packages hold each member's stars and ratings, plays and
now-playing, playlists and their editors, saved play queue, and album notes.
`internal/catalog/**` writes the library's rows and admits albums into its folders. `internal/ops/**` holds the
`/api/v1` authorization layer (`opshttp`) and the admin seam that writes roster audits.
`internal/intake/**` is the tus wrapper, the gate over member-supplied bytes, and the worker: the upload
path's member gate. `internal/pictures/**` is the store, fetcher, and walk over outside bytes: a member's
uploaded picture and every picture a source answers.

`runner`: `scripts/`, `.claude/`, and `.github/`. `ordinary`: everything else.

orpheus is shared household production, managed by household-it: dubplate writes there only through
`scripts/deploy.sh`, after a quiet-box check, and reviews use read-only ssh as `geoff`.

## Reviewers by path

`standards:diff-reviewer` reads every task. Add these by path:

- `web/**`: `standards:svelte-reviewer` and `standards:daisyui-a11y-reviewer`. Their briefs carry
  `docs/specs/2026-09-24-visual-identity-design.md` and ask for conformance to it (tokens, inks, the
  component layer, the copy register), graded beside correctness.
- Every `auth-data` path above: `standards:web-auth-security-reviewer`.
- `*.go`: the `go-conventions` skill, with record 0025's bar an acceptance dimension.

Web UI work matches no streamer: dubplate replaces Navidrome at 0.8 and carries its own visual
identity (Geoff, 2026-09-24), so there are no reference screenshots and no visual-fidelity chain. A
task's review fans out by surface and passes the visual identity spec's path to the `web/`
reviewers. The `intake` uploader is Geoff's design review.

Every user-path page is rendered and read before any attended ask (Geoff, 2026-09-02). Never ask
Geoff to test a surface you have not seen, the auth pages in front of the app included, starting
from the URL the person will type. A status code is not evidence;
a screenshot read in the main loop is. A deploy once went to Geoff after only a 302 was checked, and
the login page behind it carried another organization's branding.

Ask every reviewer for correctness gaps ranked by consequence, never polish. A reviewer asked for gaps
reports some even when the work is sound, and chasing every one over-engineers. A fix may refuse a
finding whose cost exceeds the risk it removes, with a one-line reason in the pull request's
`## Decisions`.

## Conventions

- Test-first on `auth-data` work. Write the acceptance tests first and record each one failing at
  the task's start commit in the pull request.
- Mutation proofs are run. Apply each mutation one at a time, run the named test, and record that
  it failed, with the test's name. A mutation that does not fail is a finding, fixed in the same task.
  A mutation described in a comment proves nothing: two of six such mutations in one task never fired,
  and no reader could tell from the commentary.
- Fixture states. Every proof names the state it needs (populated, selected, renamed, removed), so
  it cannot pass vacuously. A `web/` proof is a named rendered row (`web/scripts/rendered/run.ts`,
  host `cmd/dubplate-server/rendered_test.go`) that says what it intercepts and what it reaches for
  real. `web/` has no component test runner.
- Layering. A spec names each import edge its packages must not gain, and a depguard rule or a
  row of the `layers` table in `internal/archtest/layering_test.go` (record 0056) holds each. Besides
  the server and opensubsonic rows, the table holds these:
  - `internal/webapp` imports none of `auth`, `ops`, `settings`, `store`, or `engine/...`.
  - `internal/fsys` is a leaf: it imports no module package.
  - `internal/doctor` is a leaf, so every package that reports a doctor row can import it.
  - `internal/auth` does not import `serve`.
  - `internal/member` imports neither `auth` nor `serve`: it reaches revocation through its `Revoker`.
  - `internal/settings` imports none of `auth`, `serve`, `member`, `notify`, `intake/...`,
    `backup/...`, or `ops/...`: those packages read their settings through it.
  - `internal/ops` and `internal/ops/opshttp` import neither `auth` nor `settings`, and
    `internal/intake` imports no `auth`.
- Exports follow record 0049.
- Config keys follow record 0020; `newProductionRegistry` is in `cmd/dubplate-server/main.go`.
- Skills. Go work runs under `go-conventions`. `web/` work runs under `svelte-conventions`,
  `ts-conventions`, `daisyui`, and the visual identity spec, which every `web/` task reads.
- Copy words follow record 0029.
- Errata. A frozen, ratified spec gets no errata, and a superseded one gets at most a one-line
  header pointer. A living reference is edited in place by the task that changes what it says. The
  living references are the streamer spec's forward hooks, the visual identity spec, the uploader
  copy contract (`docs/research/passb-copy-final.md`),
  `docs/specs/2026-09-11-configuration-homes-design.md`,
  `docs/specs/2026-09-25-group-scale-principles-design.md`,
  `docs/specs/2026-09-12-web-surface-standard.md`, and `docs/roster-walk.md`. No list of owed edits
  exists.
- A spec closes four gaps before approval. Each stdlib or library behavior a task relies on is
  quoted from `go doc` or the source, never recalled. Each state a check can meet (absent, empty,
  malformed, many-bad) names its report. Each privileged field names every channel that may set it.
  Each proof names the fixture state it needs. A stale spec is the dominant defect class, so a spec is
  read against the code as shipped before a task launches from it.
- Dependency sweep. Records 0026 and 0027 hold the policy, the sweep's scope, and when it runs. The sweep
  is a `dependency-upgrade` run. The binaries' pins live in the `env:` block of
  `.github/workflows/check.yml` and in `web/package.json` (Playwright). The libxml2 bump steps are
  under "Gate". The same task runs `make fuzz FUZZTIME=10m` and takes any open Dependabot pull
  request through `standards:dependency-upgrade`.
- Product sittings. Geoff takes three, and no others: corpus adjudication batches, the `intake`
  uploader sitting, and the first-launch sitting.
