# Dependency sweep, 2026-12-12

Scope: record 0027's sweep for the intake milestone, task `dependency-sweep` of
`docs/specs/2026-12-09-intake-web-and-pictures.md`. It covers `go.mod`, `web/package.json`,
`tools/venv/requirements.txt`, and the tool pins in `.github/workflows/check.yml`. It starts from
`2026-11-22-dependency-sweep.md`. It closes backlog #8 and #130 with a verdict each, and takes #132 in part.

No Dependabot pull request was open. The three open Dependabot alerts are all `minimatch` in
`web/package-lock.json`. This sweep clears #3 and leaves #2 and #4 on one held path (see "Held").

## Pins

Each row is a pin this sweep moved or held. A `taken` row moved to the newest non-major. A `held`
row stays, with its reason.

### Go modules

| Module | Before | After | Verdict |
|---|---|---|---|
| github.com/getkin/kin-openapi | v0.153.0 | v0.154.0 | taken |
| github.com/tus/tusd/v2 | v2.10.2 | v2.10.4 | taken |
| modernc.org/sqlite | v1.63.0 | v1.64.0 | taken |
| golang.org/x/exp | v0.0.0-20261120182113-8801fbdfac81 | v0.0.0-20261211212107-2c960c75c82f | taken |
| modernc.org/libc (indirect) | v1.80.1 | v1.80.1 | held: v1.83.2 exists, but sqlite v1.64.0's `go.mod` names v1.80.1, and the driver requires a downstream `go.mod` to match it. Unblock: a sqlite release whose `go.mod` names a newer libc |
| modernc.org/memory (indirect) | v1.12.1 | v1.12.1 | held: the version libc v1.80.1's `go.mod` names, for the same reason |
| golang.org/x/crypto (indirect) | v0.58.0 | v0.61.0 | taken |
| golang.org/x/mod (indirect) | v0.43.0 | v0.44.0 | taken |
| golang.org/x/tools (indirect) | v0.53.0 | v0.54.0 | taken |
| golang.org/x/telemetry (indirect) | v0.0.0-20261116191925-e77a43154acb | v0.0.0-20261211134055-24ec0bb290ec | taken |
| golang.org/x/vuln (indirect; the `govulncheck` tool) | v1.10.0 | v1.11.0 | taken; `go tool govulncheck ./...` reports "No vulnerabilities found." |
| github.com/spf13/pflag (indirect) | v1.0.10 | v1.1.0 | taken |
| github.com/go-openapi/jsonpointer (indirect) | v1.0.2 | v1.0.4 | taken |
| github.com/ncruces/go-strftime (indirect) | v1.1.0 | v1.2.1 | taken |
| github.com/mewkiz/pkg (indirect) | v0.0.0-20250417130911-3f050ff8c56d | v0.0.0-20261125230257-7bcffafe131e | taken |

The update ran as `go get -u -t ./...` and `go get -u tool` (the first skips the `tool` block's
modules), then `go get modernc.org/libc@v1.80.1 modernc.org/memory@v1.12.1` and `go mod tidy`.
After it, `go list -m -u all` names no line of `go.mod` but the two holds.

### Web (`web/package.json`, exact pins)

| Package | Before | After | Verdict |
|---|---|---|---|
| @sveltejs/kit | 3.4.0 | 3.5.2 | taken |
| @sveltejs/vite-plugin-svelte | 7.3.1 | 7.3.3 | taken |
| svelte | 5.59.0 | 5.60.2 | taken |
| svelte-check | 4.7.8 | 4.8.0 | taken |
| svelte-eslint-parser | 1.10.1 | 1.13.0 | taken |
| daisyui | 5.8.1 | 5.8.3 | taken |
| eslint | 10.15.0 | 10.17.0 | taken |
| eslint-plugin-jsdoc | 65.4.6 | 65.8.0 | taken |
| typescript-eslint | 8.74.0 | 8.75.0 | taken |
| vite | 8.3.8 | 8.4.2 | taken |
| playwright | 1.65.1 | 1.66.0 | taken; bundles Chromium 160.0.8195.19, installed with `npx playwright install chromium` |
| @types/node | 26.6.6 | 26.6.12 | taken |
| typescript | 6.0.3 | 6.0.3 | held: 7.0.2 is a major (#130, below) |
| tus-js-client | 4.3.1 | 4.3.1 | held: 4.3.1 is the newest stable; 5.0 is a prerelease (#8, below) |
| eslint-plugin-tsdoc | 0.5.4 | 0.5.4 | held: newest; it carries the `minimatch` advisory under "Held" |

The exact pins were rewritten with `npm install --save-exact`, then `npm dedupe`. The lockfile
moved these transitive packages as well: `devalue` 5.9.4 to 6.0.4 (pulled by kit 3.5.0 and svelte
5.59.2), `rolldown` 1.2.19 to 1.4.0, `minimatch` 11.0.9 to 11.0.12, `obug` 2.2.1 to 3.0.0,
`postcss` 8.5.33 to 8.5.35, `magic-string` 1.4.3 to 1.4.5, and the `@typescript-eslint/*` family to
8.75.0. `deepmerge`, `tslib`, and the `@emnapi`/`@napi-rs` wasm runtime left the tree.

### Oracle venv (`tools/venv/requirements.txt`)

| Package | Before | After | Verdict |
|---|---|---|---|
| charset-normalizer | 3.5.2 | 3.5.3 | taken |
| confuse | 2.3.0 | 2.3.1 | taken |
| idna | 3.20 | 3.22 | taken |
| packaging | 26.3 | 26.4 | taken |
| platformdirs | 4.13.0 | 4.14.10 | taken |
| pyrate-limiter | 4.5.0 | 4.6.0 | taken |
| pyyaml | 6.0.3 | 6.0.4 | taken |
| jellyfish | 1.2.1 | 1.2.1 | held: 1.3.0 needs `corpus/manifest.json` moved with it (#132, below) |
| lap | 0.5.13 | 0.5.13 | held: 0.5.14 needs `corpus/manifest.json` moved with it (#132) |
| numpy | 2.5.4 | 2.5.4 | held: 2.5.5 needs `corpus/manifest.json` moved with it (#132) |
| beets | 2.14.1 | 2.14.1 | held: 2.15.0 needs a corpus revalidation (#132) |

The lock was recompiled with `uv pip compile --upgrade-package <name>` for each taken row, which
leaves every other line as it was.

### CI tool pins (`.github/workflows/check.yml`)

Each pin matches the version the local gate runs. The new SHA-256 values were computed from the
downloaded archives and agree with the upstream checksum files (`golangci-lint`, `vale`, `rclone`,
`ruff`) or GitHub's asset digest (`shellcheck`).

| Tool | Before | After | Verdict |
|---|---|---|---|
| golangci-lint | 2.15.0 | 2.16.0 | taken |
| shellcheck | 0.11.0 | 0.12.0 | taken |
| ruff | 0.17.6 | 0.17.7 | taken |
| vale | 3.28.1 | 3.31.0 | taken |
| Node (`setup-node`) | 26.13.1 | 26.15.0 | taken; a security release |
| gitleaks | 8.30.1 | 8.30.1 | held: newest |
| libxml2 | 2.15.4 | 2.15.4 | held: newest on download.gnome.org; `brew pin libxml2` stays |
| rclone | 1.75.2 | 1.75.2 | held: 1.76.1 exists, but the local gate runs Fedora's `rclone-1.75.2-2.fc45`, and the workflow's rule is that each pin matches the local gate. Unblock: the Bluefin image's `rclone` package reaches 1.76 |
| Go (`setup-go`) | 1.27.5 | 1.27.5 | held: newest |

## Verdicts on the backlog items

### #8: tus-js-client 5.0

Held at 4.3.1. On 2026-12-12 npm's `latest` tag is 4.3.1 and `next` is `5.0.0-pre3`, a release
GitHub marks as a prerelease. The app reaches tus-js-client only from
`web/src/lib/upload/store.svelte.ts`. Nothing in the 5.0 prereleases touches that use:

- `import * as tus` still reaches `tus.Upload` and `tus.DetailedError` after the move to named
  exports (#746, #749).
- The default option values change from `null` to `undefined` (#747). The store sets no option to
  `null`.
- "Emit errors when request is aborted" (#778) leaves the rule the store depends on in place:
  `_emitError` returns early once `abort()` has run ("Do not emit errors, e.g. from aborted HTTP
  requests, if the upload has been stopped."), so no handler fires after the store's
  `upload.abort(false)`.
- Dropping `combine-errors` (#811) changes only an error that wraps several. The store reads
  `originalResponse.getStatus()` alone.

Unblock: 5.0.0 ships on npm's `latest` tag. Recheck the abort rule then.

### #130: TypeScript 7

Held at 6.0.3. The peer ranges on 2026-12-12:

| Package | `typescript` peer range |
|---|---|
| svelte-check 4.8.0 | `^5.0.0 \|\| ^6.0.0 \|\| ^7.1.0` |
| @sveltejs/kit 3.5.2 | `^6.0.0 \|\| ^7.1.0` |
| typescript-eslint 8.75.0 | `>=4.8.4 <6.1.0` |

The backlog's unblock condition has half moved: `svelte-check` and `@sveltejs/kit` now admit
TypeScript 7, but only from 7.1.0, and 7.0.2 is the newest stable (7.1 is at `7.1.1-rc`).
`typescript-eslint` still caps below 6.1, and that cap binds even after 7.1 ships.

Unblock: TypeScript 7.1.0 is stable and a `typescript-eslint` release admits it.

### #132: the venv's newer pins

Taken in part. The lock was first recompiled with `--upgrade` over every package, and `make derive`
ran against that venv (jellyfish 1.3.0, lap 0.5.14, numpy 2.5.5). Every derivation test passed,
`TestCorpusReDerivesToItsCommittedRecords`, `TestDefectFreeReproducesCommittedDistanceBitIdentically`,
and `TestTieLedgerMatchesTheCorpus` among them. One test failed, by design:

```text
--- FAIL: TestReconcileAcceptsTheCheckedInManifest (0.09s)
    derive_test.go:166: reconcile: oracle: reconcile: jellyfish: manifest pins 1.2.1, venv has 1.3.0; lap: manifest pins 0.5.13, venv has 0.5.14; numpy: manifest pins 2.5.4, venv has 2.5.5
```

So the three bumps move no committed record. They still need lines 5 to 7 of
`corpus/manifest.json` changed with them, and that file is outside this task's files. The sweep
therefore holds the three and takes the seven packages the manifest doesn't record. `make derive`
on the final lock is under "Gate".

The release notes agree with the derivation. Beets calls only `levenshtein_distance` from
jellyfish, and jellyfish 1.3.0's one behavior change is to `metaphone`. lap 0.5.14 releases the GIL
in `lapjv` without changing the solver. numpy 2.5.5 is a bug-fix release.

Unblock: a change that edits `tools/venv/requirements.txt` and `corpus/manifest.json` lines 5 to 7
together, then runs `make derive`.

beets 2.15.0 is a separate event. Its autotagger now matches tracks by MusicBrainz release track
ID as well as recording ID, which can move a verdict for an album whose media share recordings.
It needs the full corpus revalidation that `tools/venv/README.md` describes, including an
adjudication sitting if a verdict moves.

## Survey

The release notes were read for exactly each range above, against this repo's call sites. No
package in range offers a feature that this repo hand-rolls, and none forces a practice change, so
the refactor decision is empty. The items below are the gate risks, each with the check that
covered it.

- kin-openapi v0.154.0 tightens document and format validation ("reject an unknown format on a
  schema without type", the `date-time` separators, CVE-2026-142245's encoded-path routing). It
  lands on the three `LoadFromData` sites and `ValidateRequest` in
  `internal/ops/opshttp/document_test.go`. Covered by the Go suite.
- tusd v2.10.3 rejects upload IDs that would place `.lock` or `.info` files outside the store
  directory. `internal/intake/tusstore.go` already 404s an ID it did not mint, so this adds a second
  wall. Covered by the intake suite.
- sqlite v1.64.0 prepares `Prepare` statements with `SQLITE_PREPARE_PERSISTENT` and finalizes
  statements on connection close. The store holds no prepared statement and goes through
  `database/sql`. Covered by the store suite.
- pflag v1.1.0 rewords help and parse errors. Covered by the `cmd/dubplate-server` suite.
- svelte 5.60.0 warns on `state_referenced_locally` inside `{@const}` (`WriteNotice.svelte`,
  `SetupPage.svelte`, `covers-and-photos/+page.svelte`). `npm run check` reported 0 errors and
  0 warnings over 394 files.
- svelte-eslint-parser 1.13.0 keeps comments inside template expressions, which the house em-dash
  rule now reads. Covered by `eslint src` in the same run.
- kit 3.5.0's preload lists, vite 8.4's CSS emission, and svelte 5.60's tree-shaking can move the
  built bytes and the CSP hash. Covered by the gate's build legs.
- Playwright 1.66.0 bundles Chromium 160, which the rendered leg measures. Covered by the rendered
  leg.
- devalue 6.0 changes `uneval` replacers. The app has `ssr = false`, no server load, and no
  transport hook, so it serializes no load data.
- shellcheck 0.12.0's SC2336 and SC2337 find no `cp -r` and no `grep -q` under pipefail in
  `scripts/`. ruff 0.17.7 adds one check to the selected rules (`F402`).
- rclone 1.76 (held) rejects `--max-delete` above 100, but only under `bisync`. The repo's
  `sync --max-delete` is unaffected, and `parseTreeSize` ignores the new `size --json` key. This
  matters when the hold lifts.

One leverage option was found outside the pins. vale 3.29 can pin a style package by digest, and
`.vale.ini` pulls the Survey package unpinned. It goes to the backlog through the pull request, not taken here.

## Held

The tables above give each held pin's reason, and the three verdicts give the unblock conditions
for #8, #130, and #132. One hold has no pin row:

- `minimatch` advisories GHSA-g3hv-75wg-m249 and GHSA-c859-jr93-m5j4 (Dependabot #2 and #4):
  `eslint-plugin-tsdoc` 0.5.4, the newest, pins `@typescript-eslint/utils ~8.56.0`, which carries
  `minimatch` 10.2.6. npm's only fix is `npm audit fix --force`, a downgrade to 0.4.0, which the
  sweep treats as a major. The path is dev-only: ESLint runs over the repo's own sources, and no
  glob comes from outside. Unblock: an `eslint-plugin-tsdoc` release whose `@typescript-eslint/utils`
  range reaches a `minimatch` of 11.0.10 or later.

## Gate

- `make derive` on the final lock, in a venv built from it with the two commands in
  `tools/venv/README.md`: `derive exit=0`, and `ok` for
  `github.com/glw907/dubplate/internal/harness/corpus/oracle` in 563.5s.
- `npm run check --prefix web` after the web bumps: `COMPLETED 394 FILES 0 ERRORS 0 WARNINGS`.
- `make fuzz FUZZTIME=10m`, `bash scripts/gate.sh --merge`, and CI on the pull request are quoted
  in the pull request's body, since they run on the branch's final commit.
