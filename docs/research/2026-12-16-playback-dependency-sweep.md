# Dependency sweep, 2026-12-16 (playback spec)

Record 0027's sweep for the playback milestone, run as `standards:dependency-upgrade`
by task `dependency-sweep`. It extends `2026-10-04-dependency-sweep.md`, whose "after"
column was the starting point. No Dependabot pull request was open when the sweep ran
(`gh pr list --author app/dependabot` printed `[]`), so each verdict below is for a pin.
The scope is the Go module, `web/`, the oracle venv, and the pinned binaries in
`check.yml`. The `uses:` lines stay with `dependabot.yml`.

## Verdicts

| Pin | Before | After | Verdict |
|---|---|---|---|
| golang.org/x/exp | 20261214 | 20261217 | taken: a build-listed direct dependency |
| golang.org/x/telemetry | 20261214 | 20261217 | taken: built into govulncheck, found by review |
| golang.org/x/crypto | v0.61.0 | v0.62.0 | taken: indirect, in the build |
| modernc.org/libc | v1.80.1 | v1.83.2 | taken: indirect, in the build |
| modernc.org/memory | v1.12.1 | v1.13.2 | taken: indirect, in the build |
| Other Go modules with a newer version (75 listed by `go list -m -u all` on the final commit) | various | unchanged | held: each is in the module graph only, with no package in the build, so `go get -u ./...` leaves it. Condition: a build that imports it |
| eslint-plugin-jsdoc | 65.8.3 | 65.8.6 | taken |
| playwright | 1.66.0 | 1.66.1 | taken, with `playwright install` pinned by the lockfile |
| svelte | 5.61.0 | 5.61.1 | taken |
| svelte-check | 4.8.0 | 4.8.1 | taken |
| vite | 8.4.3 | 8.4.4 | taken |
| typescript | 6.0.3 | 7.1.2 | held: a major. Condition: Geoff rules on 7 |
| minimatch via eslint-plugin-tsdoc (4 moderate advisories) | 10.2.6 | unchanged | held: `npm audit fix --force` downgrades eslint-plugin-tsdoc to 0.4.0, which is a major by the skill's rule. The path is dev-only lint, never shipped. Condition: eslint-plugin-tsdoc releases a build on minimatch 11 |
| beets | 2.14.1 | 2.14.1 | held: 2.15.0 exists, and `corpus/manifest.json` pins 2.14.1 for every derived record, outside this task's Files. Condition: a task that owns the manifest bumps beets and re-derives |
| jellyfish | 1.2.1 | 1.2.1 | held: the oracle manifest pins 1.2.1, and `make derive` fails `TestReconcileAcceptsTheCheckedInManifest` on 1.3.0. The manifest sits outside this task's Files. Condition: a task that owns the manifest bumps it and re-derives |
| lap | 0.5.13 | 0.5.13 | held: the oracle manifest pins 0.5.13, and `make derive` fails `TestReconcileAcceptsTheCheckedInManifest` on 0.5.14. The manifest sits outside this task's Files. Condition: a task that owns the manifest bumps it and re-derives |
| mediafile | 0.17.0 | 0.17.0 | held: the oracle manifest pins 0.17.0, and `make derive` fails `TestReconcileAcceptsTheCheckedInManifest` on 0.18.0. The manifest sits outside this task's Files. Condition: a task that owns the manifest bumps it and re-derives |
| numpy | 2.5.4 | 2.5.4 | held: the oracle manifest pins 2.5.4, and `make derive` fails `TestReconcileAcceptsTheCheckedInManifest` on 2.5.5. The manifest sits outside this task's Files. Condition: a task that owns the manifest bumps it and re-derives |
| platformdirs | 4.15.1 | 4.16.0 | taken: absent from the oracle manifest; `go test -tags oracle ./internal/harness/corpus/oracle/` passes on the venv |
| ruff | 0.17.7 | 0.17.8 | taken, with the SHA-256 from the release's `.sha256` file |
| vale | 3.31.0 | 3.32.0 | taken, SHA-256 from the release's checksums file; `go.wasm` is byte-identical, so the grammar hash holds |
| rclone | 1.75.2 | 1.76.1 | taken, SHA-256 from the release's `SHA256SUMS` |
| node (CI) | 26.15.0 | 26.15.1 | taken |
| golangci-lint, shellcheck, gitleaks, libxml2, Go | 2.16.0, 0.12.0, 8.30.1, 2.15.4, 1.27.5 | unchanged | taken: already the newest; libxml2 2.15.4 stays pinned, so no golden moved |
| ffmpeg | none | the distribution's | added: `check.yml` installs it and `check.sh` requires `libopus` and `libmp3lame`; no test reads its bytes |

## Refactor decisions

The sweep found no new capability that replaces hand-rolled code in these ranges.
The point releases carry fixes only. Nothing is filed.

## Held items

TypeScript 7, the eslint-plugin-tsdoc advisory path, and five oracle pins (beets, jellyfish, lap, mediafile, numpy), each with its condition above.
