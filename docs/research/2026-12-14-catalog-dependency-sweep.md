# Dependency sweep, 2026-12-14

Scope: record 0027's sweep for the catalog milestone, task `dependency-sweep` of
`docs/specs/2026-12-14-catalog.md`. It covers `go.mod`, `web/package.json`,
`tools/venv/requirements.txt`, and the tool pins in `.github/workflows/check.yml`. It starts from
`2026-12-12-dependency-sweep.md`, two days earlier, so the bumped ranges are short. It records
where backlog #130 (TypeScript 7) and #132 (jellyfish, lap, numpy) stand.

No Dependabot pull request is open. The two open Dependabot alerts (#2 and #4) are the `minimatch`
path under `eslint-plugin-tsdoc` that the last sweep held, and they stay held for the same reason
(see "Held").

## Pins

A `taken` row moved to the newest non-major. A `held` row stays, with its reason. No major is
taken.

### Go modules

| Module | Before | After | Verdict |
|---|---|---|---|
| golang.org/x/exp | v0.0.0-20261211212107-2c960c75c82f | v0.0.0-20261214193729-c46b427933ef | taken |
| golang.org/x/telemetry (indirect) | v0.0.0-20261211134055-24ec0bb290ec | v0.0.0-20261214143820-2dbfcac1dc2e | taken |
| modernc.org/libc (indirect) | v1.80.1 | v1.80.1 | held: v1.83.2 exists, but sqlite v1.64.0's `go.mod` still names v1.80.1, and the driver requires a downstream `go.mod` to match it. Unblock: a sqlite release whose `go.mod` names a newer libc |
| modernc.org/memory (indirect) | v1.12.1 | v1.12.1 | held: the version libc v1.80.1's `go.mod` names, for the same reason |

The update ran as `go get golang.org/x/exp@latest golang.org/x/telemetry@latest` and
`go mod tidy`. After it, `go list -m -u all` names no line of `go.mod` but the two holds.

### Web (`web/package.json`, exact pins)

| Package | Before | After | Verdict |
|---|---|---|---|
| @sveltejs/kit | 3.5.2 | 3.5.3 | taken |
| svelte | 5.60.2 | 5.61.0 | taken |
| vite | 8.4.2 | 8.4.3 | taken |
| eslint-plugin-jsdoc | 65.8.0 | 65.8.3 | taken |
| typescript-eslint | 8.75.0 | 8.76.0 | taken |
| typescript | 6.0.3 | 6.0.3 | held: 7.0.2 is a major (#130, below) |
| eslint-plugin-tsdoc | 0.5.4 | 0.5.4 | held: newest; it carries the `minimatch` advisory under "Held" |

Every other pin is the newest, Playwright 1.66.0 among them. The pins were rewritten with
`npm install --save-exact`, then `npm dedupe`. The lockfile moved these transitive packages as well:
the `@typescript-eslint/*` family to 8.76.0, `@es-joy/jsdoccomment` 1.2.8 to 1.2.9, `magic-string`
1.4.5 to 1.5.0, and `minimatch` 11.0.12 to 11.0.13.

### Oracle venv (`tools/venv/requirements.txt`)

| Package | Before | After | Verdict |
|---|---|---|---|
| platformdirs | 4.14.10 | 4.15.1 | taken |
| pyyaml | 6.0.4 | 6.0.5 | taken; 6.0.5 fixes CVE-2026-142207 (base-60 int parsing) |
| urllib3 | 2.8.0 | 2.8.1 | taken; released later on the sweep day, with fixes for GHSA-rhw4-jf8v-p749, GHSA-8qhf-47q9-4g2j, GHSA-3964-798m-7ccq, and GHSA-c576-wqhc-7pm8 |
| jellyfish | 1.2.1 | 1.2.1 | held: 1.3.0 needs `corpus/manifest.json` moved with it (#132, below) |
| lap | 0.5.13 | 0.5.13 | held: 0.5.14, the same reason (#132) |
| numpy | 2.5.4 | 2.5.4 | held: 2.5.5, the same reason (#132) |
| mediafile | 0.17.0 | 0.17.0 | held: 0.18.0 is new since the last sweep, and `corpus/manifest.json` records mediafile too (#132) |
| beets | 2.14.1 | 2.14.1 | held: 2.15.0 needs a corpus revalidation (#132) |

The lock was recompiled with `uv pip compile --upgrade-package <name>` for each taken row, which
leaves every other line as it was.

### CI tool pins (`.github/workflows/check.yml`)

Nothing moved, so the workflow is unchanged.

| Tool | Pin | Verdict |
|---|---|---|
| golangci-lint | 2.16.0 | held: newest |
| shellcheck | 0.12.0 | held: newest |
| ruff | 0.17.7 | held: newest |
| gitleaks | 8.30.1 | held: newest |
| vale | 3.31.0 | held: newest |
| libxml2 | 2.15.4 | held: newest on download.gnome.org; `brew pin libxml2` stays |
| rclone | 1.75.2 | held: 1.76.1 exists, but the local gate runs Fedora's `rclone-1.75.2-2.fc45`, and each pin matches the local gate. Unblock: the Bluefin image's `rclone` package reaches 1.76 |
| Go (`setup-go`) | 1.27.5 | held: newest |
| Node (`setup-node`) | 26.15.0 | held: newest |

## Verdicts on the backlog items

### #130: TypeScript 7

Held at 6.0.3. Nothing changed since 2026-12-12. The peer ranges on 2026-12-14:

| Package | `typescript` peer range |
|---|---|
| svelte-check 4.8.0 | `^5.0.0 \|\| ^6.0.0 \|\| ^7.1.0` |
| @sveltejs/kit 3.5.3 | `^6.0.0 \|\| ^7.1.0` |
| typescript-eslint 8.76.0 | `>=4.8.4 <6.1.0` |

npm's `latest` tag for typescript is 7.0.2, and 7.1 is still at `7.1.1-rc`. `svelte-check` and
kit admit 7 only from 7.1.0, and `typescript-eslint` still caps below 6.1.

Unblock: TypeScript 7.1.0 is stable and a `typescript-eslint` release admits it. It stays on touch
of `web/package.json`.

### #132: the venv's newer pins

Held. jellyfish 1.3.0, lap 0.5.14, and numpy 2.5.5 are unchanged since the last sweep, and
mediafile 0.18.0 joins them. The derivation's `reconcile` step
(`internal/harness/corpus/oracle/reconcile_test.go`) compares each against `corpus/manifest.json`
(lines 5 to 8), so a bump fails `TestReconcileAcceptsTheCheckedInManifest` until the manifest moves
with it. That file is outside this task's files. The last sweep's derivation over the bumped venv
moved no committed record, so the manifest edit is the whole of the work.

Unblock: a change that edits `tools/venv/requirements.txt` and `corpus/manifest.json` lines 5 to 8
together, then runs `make derive`. beets 2.15.0 is a separate event: its autotagger now matches by
release track ID, so it needs the full corpus revalidation that `tools/venv/README.md` describes. It
stays on touch of `tools/venv/requirements.txt`.

## Survey

The release notes were read for exactly each range above, against this repo's call sites. No
package in range offers a feature this repo hand-rolls, and none forces a practice change, so the
refactor decision is empty. The items below are the gate risks, each with the check that covers it.

- x/exp's two commits touch only `apidiff`. The repo imports only `golang.org/x/exp/slog`
  (`internal/intake/tus.go`). x/telemetry regenerates its upload config.
- kit 3.5.3 stops waiting for `+error.svelte` before hydrating (#17416), which lands on
  `web/src/routes/+error.svelte`, and validates parameter matchers at build time (#17443). Covered
  by the build and rendered legs.
- svelte 5.61.0 adds `$state.eager` and warns on `flushSync` in positions Svelte 6 will ignore. The
  app uses neither, and `npm run check` reports 0 warnings. Its scheduler fixes are covered by the
  rendered leg.
- vite 8.4.3 escapes inline chunk import maps and drops CSS `?url` modules from sourcemaps. Either
  can move built bytes and the CSP hash, which the build legs check.
- eslint-plugin-jsdoc 65.8.1 widens `no-multi-asterisks` and `tag-lines`. typescript-eslint 8.76.0
  changes only rules the repo leaves off, plus parser fixes. Covered by `eslint src`.
- pyyaml 6.0.5 repairs merge keys and caps base-60 ints. platformdirs 4.15.0 rejects some names in
  its `place_*_file` methods. urllib3 2.8.1 is a security patch under `requests`. All three sit under beets, so `make derive` covers them.

## Held

The tables give each held pin's reason, and the two verdicts give the unblock conditions for #130
and #132. One hold has no pin row:

- `minimatch` advisories GHSA-g3hv-75wg-m249 and GHSA-c859-jr93-m5j4 (Dependabot #2 and #4):
  `eslint-plugin-tsdoc` 0.5.4, still the newest, pins `@typescript-eslint/utils ~8.56.0`, which
  carries a vulnerable `minimatch`. npm's only fix is `npm audit fix --force`, a downgrade to 0.4.0,
  which counts as a major. The path is dev-only. Unblock: an `eslint-plugin-tsdoc` release whose
  `@typescript-eslint/utils` range reaches a fixed `minimatch`.

## Gate

- `npm run check --prefix web` after the web bumps: `COMPLETED 398 FILES 0 ERRORS 0 WARNINGS`.
- `make derive` in a venv built with the two commands in `tools/venv/README.md`, before the
  urllib3 row: `derive exit=0`, and `ok` for
  `github.com/glw907/dubplate/internal/harness/corpus/oracle` in 414.5s. The run on the final lock
  is quoted in the pull request's body.
- `make fuzz FUZZTIME=10m`, `bash scripts/gate.sh --merge`, and CI on the pull
  request are quoted in the pull request's body, since they run on the branch's final commit.
