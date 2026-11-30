# Research for the records plan

This file holds the evidence for `docs/specs/2026-11-29-records-plan.md`: the record form, the screen
of dubplate's built choices, the text of the eleven records the spec writes in full, and the map from
each existing record to its replacement. Every path is at `f8d6e189` on `master`.

## The record form

Every accepted or proposed record keeps the four sections of record 0001 and carries the content that
building-from-specs `references/repo-files.md` "Decision records" asks for, in at most 200 words for
the whole file.

```markdown
# NN. <Title: the decision in a few words>

## Status

Accepted

## Context

<The problem and the force behind it, with the source: a ruling, a spec line, or a commit. A
replacement names the record it supersedes.>

The options are <A>, <B>, and <C>. <Which of them the source weighed; an option no source weighed is
named as hindsight.> The plainest option is <A>, because <what common practice does by default>.

## Decision

<The pick, stated as the rule an agent follows, with the packages or paths it governs.>

## Consequences

Holding it costs <what the rule costs while the work goes on>. Undoing it means <what reversing it
would take after more is built on it>. <The check that holds it, by test or leg name and file, or
"Review holds it".>
```

The gate's record check reads each section as one text, its lines joined, and checks the parts a tool
can see: the four headings in order, the phrase `The plainest option` under `## Context`, the phrases
`Holding it costs` and `Undoing it` under `## Consequences`, and the 200-word limit by `wc -w`. A
superseded or deprecated record is history, is never edited, and takes none of the form checks.

## The screen

The candidates come from a read of the code, `CLAUDE.md`, the build skill, `.claude/rules/`, and the
ratified specs, on 2026-11-29. Each got Zimmermann's seven tests
(<https://ozimmer.ch/practices/2020/09/24/ASRTestECSADecisions.html>): (1) business value or risk,
(2) a key stakeholder's concern, (3) a runtime quality beyond the existing system, (4) an outside
dependency, (5) cuts across many parts, (6) first of its kind, (7) has caused trouble before. Thirteen
passed, and Geoff's ruling of 2026-11-29 took backups out of 0.8. The nine costliest of the rest to
undo became proposed records, under the cap of ten in `planning-a-system.md` "Two readers apart",
and the rest are listed as screened out.

| Rank | Choice | Tests | Where it is written today | Working number |
| --- | --- | --- | --- | --- |
| 1 | The store is one SQLite file, through modernc, with one writer | 1, 4, 5 | `go.mod` only | 0038 |
| 2 | One static binary serves everything, the web app embedded | 2, 5 | `.claude/rules/web.md` | 0039 |
| 3 | The admin API is one POST per operation | 5, 6 | `internal/ops/opshttp/doc.go` | 0040 |
| 4 | Sign-in is a magic link and a signed session cookie | 1, 2, 7 | `docs/specs/2026-09-02-magic-link-login-design.md` | 0041 |
| 5 | Settings live in the store, seeded from the environment | 2, 5 | the configuration-homes spec, and STATUS for R-6d21 | 0042 |
| 6 | Import layers are gate checks | 5, 7 | the build skill, "Gate" and "Conventions" | 0043 |
| 7 | Every request passes one shell, and the origin check stands in for CSRF tokens | 1, 5 | `docs/specs/2026-09-08-rung-5-identity-auth.md:496` | 0044 |
| 8 | Tag I/O is pure Go | 4, 6 | `docs/specs/2026-09-07-streamer-2-0-design.md:1107` | 0045 |
| 9 | Migrations run on an in-house runner | 4, 6 | `docs/specs/2026-09-23-rung-6-ops-seam-store.md:977` | 0046 |

### Screened out

- Backups go to an rclone remote. Geoff ruled on 2026-11-29 that 0.8 leaves backups to the
  operator: "A user can always find their own way to back up their library if they want that
  functionality." A BACKLOG item takes what happens to `internal/backup`.
- Geoff's dependency ruling of 2026-11-29 is no built choice, so the screen doesn't rank it. It
  binds every later choice, and record 0047 writes it down.
- Uploads use tus (tusd v2): passes tests 4 and 6, but ranks 10. The `intake` milestone's spec extends
  the upload path and records it there if it changes.
- The Unidecode table is built on the host and never committed: passes test 1, but ranks 11, and
  BACKLOG #96 holds the open licensing question.
- Intake takes FLAC only through 0.9: passes tests 1 and 2, but ranks 12, and STATUS holds it as an
  open product question.
- The env template rendered from the age store: a fact that `CLAUDE.md` "Facts" already holds.
- Systemd hardening and the one Hetzner box: the `vps-conventions` skill holds the hardening, and the
  box is an ops fact, not a code shape.
- `deploy.sh` checks by default and writes only with `--apply`: a safety rail in `CLAUDE.md`.
- `internal/atomicfile` for writes and `exec.CommandContext` for subprocesses: Go conventions in
  `CLAUDE.md`, and forbidigo holds the second.
- Cobra for the command line: `CLAUDE.md` "Stack rules" holds it, and it is cheap to change.
- DaisyUI 5 and the visual identity: the visual identity spec holds them, and record 0006 points there.
- The library's path scheme under `/srv/music/library`: not built yet. The `catalog` milestone
  records it.
- MusicBrainz and chromaprint for the matcher: the match probe isn't built. `intake-2` records it.
- Testing conventions (goldens, fuzz targets, test-first on `auth-data`): process, held by the build
  skill and `CLAUDE.md`.
- The owner rulings of 2026-10-05 and 2026-10-10 (no external streamer, the per-album lease, 0.8
  builds only what has a 0.8 caller): product scope, held by their specs and by record 0037.
- The repo stays public: an owner ruling that STATUS holds, not a code shape.

## The configuration-homes record

`config-holders` writes this record as 0020, in the same pull request as the test it describes. It
supersedes record 0010 and carries 0010's decision, with one change: the import rule covers every
package under `internal/` instead of a listed set, and it exempts `internal/ops/admin`. It also states
the `Reader` and `ReadError` allowance that the test already enforces and 0010's text left out.

```markdown
# 20. Configuration has fixed homes in every package

## Status

Accepted

## Context

Ease of setup by a stranger is a primary product goal (commit `006f2d4`), so no code may assume one
group's site. The homes are ratified in
`docs/specs/2026-09-11-configuration-homes-design.md`. This record supersedes record 0010, whose
package list missed `internal/ops/admin` (#195).

The options are a hand-kept list of packages, a walk of the tree, and review alone. The plainest
option is review alone.

## Decision

No site-specific value, path, or identity default exists outside `internal/config`.

A setting is declared in `config.go` of the package that reads it and added to that package's
`Register` function. `internal/config` takes no new key declaration. `cmd/dubplate-server` gains
a call in `newProductionRegistry` only when a new package registers for the first time.

In every package under `internal/` except `config`, `settings`, and `ops/admin` (the settings write
path), only `config.go` and `doctor.go` import `internal/config`. Another file imports
`internal/settings` only to name `Reader` or `ReadError`.

A collection is a store row whose root the server allocates from its id, and no two roots nest.

## Consequences

Holding it costs a `config.go` in each package that reads a setting. Undoing it is cheap.
`TestConfigurationStaysInConfigFiles` in `internal/archtest/confighomes_test.go` walks the tree.
```

## The proposed records

Each record below is the text the `new-records` task writes, numbered by "Record numbers".

### 0038

```markdown
# 38. The store is one SQLite file with one writer

## Status

Accepted

## Context

The server runs on one box for one group, and record 0039 builds it with no C toolchain. The store
landed with rung 6 (`docs/specs/2026-09-23-rung-6-ops-seam-store.md`).

The options are PostgreSQL beside the server, SQLite through `mattn/go-sqlite3`, and SQLite through
the pure-Go `modernc.org/sqlite`. The rung 6 spec declined `mattn/go-sqlite3` for its cgo and weighed
no other engine. The plainest option is `mattn/go-sqlite3`, the most-used Go driver.

## Decision

The store is one SQLite file in the `db/` directory of `/var/lib/dubplate/store/`, opened through
`modernc.org/sqlite`. Writes go through one connection in WAL mode with `_txlock=immediate`, and
reads use a separate `query_only` pool. An flock(2) on `store.lock` serializes access across
processes, and the leases in `leases/` tell a live job's owner from a dead one.

## Consequences

Holding it costs write throughput: every write waits on one connection. Undoing it means porting
every query and migration to a new engine and moving every store's data.
`TestOpenWrite_LockHeldExclusively` in `internal/store/open_test.go` and
`TestInstanceLeaseHeld_DeadOwner` in `internal/store/lease_test.go` hold the lock and the leases.
Review holds the driver.
```

### 0039

```markdown
# 39. One static binary serves everything

## Status

Accepted

## Context

A stranger must be able to set dubplate up (record 0020), and Geoff set the web stack on 2026-09-07.

The options are a SvelteKit server on Node beside the Go server, a web server in front that serves
the built files, and the built files embedded in the Go binary. No source weighed the first two. The
plainest option is SvelteKit's Node adapter, the usual way to run SvelteKit on a server.

## Decision

`dubplate-server` is one statically linked binary, built with `CGO_ENABLED=0`, with one cobra
subcommand per job. The web app is SvelteKit with `adapter-static` and client-side rendering only. It
is embedded by `web/embed.go` and served by the binary, the only server. No server-only SvelteKit file
exists (`+page.server.*`, `+server.*`, `hooks.server.*`, or a form action). Node runs only on the
workstation, at build time.

## Consequences

Holding it costs server rendering, and every dependency must build without C (records 0038 and 0045).
Undoing it means a second runtime on the box, with its own unit and patches.
`web/scripts/gates/server-files.ts`, run by `make web`, fails on a server-only file.
```

### 0040

```markdown
# 40. The admin API is one POST per operation

## Status

Accepted

## Context

Package `ops` is the one seam that the command line and HTTP both call (rung 6), and `opshttp`
projects it onto HTTP (`docs/specs/2026-10-10-rung-14a-admin-api-design.md`).

The options are REST resources with HTTP verbs, GraphQL, and one JSON POST per operation. The rung 14a
spec chose the last and weighed neither of the others. The plainest option is REST, the shape most
HTTP clients expect.

## Decision

Every operation is `POST <prefix>/api/v1/<name>` with one JSON object. It answers with its response
type, or with `{"error": {...}}` naming one of package `ops`'s wire codes. Authorization runs once,
before a route reads a body, and the actor comes only from the verified session. The HTTP layer never
reads a header, cookie, or query parameter for identity. Dispatch is by exact path, so a 404 or 405
answers in JSON. `internal/ops/opshttp/openapi.yaml` describes every operation.

## Consequences

Holding it costs HTTP caching and verb semantics. Undoing it means rewriting every handler and the
client in `web/src/lib/api`. `TestServeHTTPRefusesBeforeAuthorizing` in
`internal/ops/opshttp/opshttp_test.go` and `TestMount_OtherAPIPathsAnswerJSONNotFound` in
`mount_test.go` hold the shape.
```

### 0041

```markdown
# 41. Sign-in is a magic link and a signed session cookie

## Status

Accepted

## Context

Members are a small group, and the server should hold no passwords. Geoff ratified the design on
2026-09-02 (`docs/specs/2026-09-02-magic-link-login-design.md`).

The options are passwords, OIDC, a magic link with a session table, and a magic link with a signed
cookie. The design deferred passwords and OIDC and did not weigh a session table. The plainest option
is a magic link with a session table, the usual way to revoke one session.

## Decision

A member receives a signed link by mail at a roster address. Using it mints the
`__Host-dubplate_session` cookie (Secure, HttpOnly, SameSite=Lax, Path=/), a MAC over its fields with
no server-side session row. Every signed value carries a format version and a domain label. A session
holds until it expires or its member's revocation epoch moves forward. Two secrets overlap while one
rotates.

## Consequences

Holding it costs per-session revocation: a stolen cookie works until it expires or the epoch moves.
Undoing it means a session table read on every request.
`TestCheckSessionRefreshedAfterBumpStillRefused` in `internal/auth/epoch_test.go` and
`TestRosterRemoval_RevokesSessions` in `revoke_test.go` hold revocation.
```

### 0042

```markdown
# 42. Settings live in the store, seeded from the environment

## Status

Accepted

## Context

An admin changes a setting from the web without a redeploy, as the ratified
`docs/specs/2026-09-11-configuration-homes-design.md` homes settings. Ruling R-6d21 let the server
read its environment for seeds, overriding that spec's rule that it never does.

The options are the environment alone, a configuration file, and the store with the environment as a
seed. The spec followed the split of Lidarr and Sonarr and weighed no alternative. The plainest option
is the environment alone, the twelve-factor default.

## Decision

A setting's value lives in the store's settings table, declared as record 0020 says. The environment
supplies a seed: the seed rule writes it when no admin has set the key, and removes it when the
environment stops naming the key. A key with no row reads the registry's default. A row's source is
`env_seed` or `admin`. An admin's value that the environment contradicts is a refusal that `doctor`
reports.

## Consequences

Holding it costs a second place to look for a value. Undoing it means exporting every admin-set value.
Geoff may reopen R-6d21. `TestApply_SeedTable` in `internal/settings/apply_test.go` holds the seed
rule.
```

### 0043

```markdown
# 43. Import layers are gate checks

## Status

Accepted

## Context

Agents copy the imports they see, so a crossed layer spreads before review finds it. The rules lived
in the `dubplate-build` skill's "Gate" and "Conventions" sections.

The options are review alone, one Go module per layer, and gate checks over imports, and no source
weighed them. The plainest option is review alone.

## Decision

The server binary never links `internal/harness`, any `github.com/getkin` path, or tusd's file
locker. `internal/ops` imports only the standard library and three leaf packages. Nothing under
`internal/opensubsonic` imports a module package outside it, so that layer can be published as its
own module. A rule about one file's imports is a depguard rule in `.golangci.yml`. A rule over a
dependency closure is a row of the `layers` table, and one that reads the syntax tree is a test in
`internal/archtest`.

## Consequences

Holding it costs a table row for each new package with a forbidden edge. Undoing it is cheap, but
untangling imports after a layer is crossed is not. `TestLayering` and
`TestLayerCheckFiresOnItsOwnListing` in `internal/archtest/layering_test.go` hold it.
```

### 0044

```markdown
# 44. Every request passes one shell, and the origin check guards writes

## Status

Accepted

## Context

A layer that a route can skip protects nothing. The rung 5 spec declined `gorilla/csrf`, which
carries advisory GO-2025-3884 (`docs/specs/2026-09-08-rung-5-identity-auth.md`).

The options are CSRF tokens through `gorilla/csrf`, a double-submit cookie, and
`net/http.CrossOriginProtection`, and the rung 5 spec weighed all three. The plainest option is CSRF
tokens, the long-standing pattern.

## Decision

`internal/serve`'s shell composes, outermost first: the security headers, the refusal log, the
direct-mode warning, the ingress strip of identity and untrusted forwarded headers, path
normalization, the TRACE and TRACK refusal, the origin check through `http.CrossOriginProtection`,
and subtree dispatch under one prefix. No layer is a route, so every path passes all of them. The
server issues no CSRF token.

## Consequences

Holding it costs a rule: no GET, HEAD, or OPTIONS request changes state, because the origin check
always allows them. Undoing it means a token in every form and in the web client.
`TestOrderStripBeforeOwnedSubtree` in `internal/serve/shell_test.go` holds the order.
```

### 0045

```markdown
# 45. Tag I/O is pure Go

## Status

Accepted

## Context

Tag I/O needed a license path and a build without C. Geoff ruled option (b) of the rung 8 license
question (`docs/specs/2026-09-07-streamer-2-0-design.md:1107`).

The options are taglib through wazero, the `metaflac` command, and pure-Go readers and writers under
permissive licenses. The streamer spec weighed taglib and did not weigh `metaflac`. The plainest option
is taglib, the most-used tag library.

## Decision

`internal/engine/tagio` reads and writes FLAC tags in Go, and the upload gate decodes FLAC with
`mewkiz/flac`. A new format gets its own Go reader and writer under a permissive license. The
package doc lists each deliberate divergence from `mediafile`.

## Consequences

Holding it costs owning and fuzzing each format's code. Undoing it shifts every tag golden. The
fuzz workflow runs `FuzzParseBounded` on each change to `internal/engine/tagio`.
```

### 0046

```markdown
# 46. Migrations run on an in-house runner

## Status

Accepted

## Context

An older binary must refuse a store that a newer one migrated. goose's `Provider.Up` on a newer
database returns no error (`docs/specs/2026-09-23-rung-6-ops-seam-store.md:977`).

The options are goose, golang-migrate, and a runner of dubplate's own, and the rung 6 spec weighed
all three. The plainest option is goose, the most-imported Go migration tool.

## Decision

Migrations are numbered `.sql` files in `internal/store/migrations/`, embedded and run by
`internal/store/migrate.go`. Each runs in its own transaction. A ledger row holds each file's SHA-256,
and a store ahead of the binary is refused. `PRAGMA application_id` marks a dubplate store. A file
whose first line is `-- dubplate:foreign-keys-off` runs with foreign keys off. A shipped migration
file is never edited, because every store's ledger holds its checksum.

## Consequences

Holding it costs owning the runner and its tests. Undoing it means translating the ledger on every
store. `TestMigrate_LedgerRefusals` in `internal/store/migrate_test.go` holds the ledger.
```

### 0047

```markdown
# 47. dubplate stays lean on outside dependencies

## Status

Accepted

## Context

Geoff ruled on 2026-11-29: "In general, we want to keep dubplate lean and avoid external
dependencies where possible, especially where a good Go library exists." An outside program must be
installed and pinned wherever dubplate runs, and the 0.9 client runs on macOS and Windows
(BACKLOG #94). Today only `internal/backup` runs one, rclone.

The options are a Go library, an outside program, and code of dubplate's own, and Geoff weighed the
first two. The plainest option is an outside program, as Navidrome and Jellyfin call ffmpeg.

## Decision

A new dependency needs a job the standard library and a little of dubplate's own code can't do
well. A Go library is preferred, and an outside program is taken only where no good Go library does
the job. Non-test code imports `os/exec` only under `internal/harness/` and `tools/`, and in a
package a spec names with its program and the Go libraries it weighed.

## Consequences

Holding it costs code where a program would be quicker. Undoing it means a
pinned program on every platform for each job it takes. `TestOutsideProgramsStayInTheirPackages` in
`internal/archtest/exec_test.go` holds the list.
```

## Checking the text

This loop compares the records in `docs/decisions/` with the blocks above, with record numbers
masked. Its arguments are block numbers in this file: 2 is record 0020, and 3 to 12 are the ten
new records: the nine in screen order, then the dependency record. It prints one `missing:` or `differs:` line for each record that
doesn't match, and nothing when all match.

```bash
r=docs/research/2026-11-29-records-plan.md d=${D:-docs/decisions}
mask() { sed -E 's/\b00[0-9]{2}\b/NNNN/g; s/^# [0-9]+\./# N./'; }
for n in "$@"; do
  block=$(awk -v n="$n" '/^```markdown$/{c++; f=(c==n); next} /^```$/{f=0} f' "$r")
  title=$(printf '%s\n' "$block" | head -1 | mask)
  file=$(for f in "$d"/*.md; do [ "$(head -1 "$f" | mask)" = "$title" ] && echo "$f"; done)
  if [ -z "$file" ]; then echo "missing: $title"; continue; fi
  diff <(printf '%s\n' "$block" | mask) <(mask <"$file") >/dev/null || echo "differs: $file"
done
```

## The replacement map

`records-form` supersedes each remaining accepted record with one in the form above. Each binding
sentence of the old record appears word for word in the replacement, apart from record numbers and
paths that moved. Where a replacement can't hold its decision in 200 words, it splits into as many
records as it needs, each titled for its part, and the old record's status names them all:
`Superseded by 0035 and 0036`, or `Superseded by 0035, 0036, and 0037` for three.

| Old | Working new | Change beyond the form |
| --- | --- | --- |
| 0001 | 0021 | Adds the form, the 200-word limit, the split rule, and the record check |
| 0002 | 0022 | none |
| 0004 | 0023 | none |
| 0005 | 0024 | none |
| 0006 | 0025 | none |
| 0007 | 0026 | none |
| 0008 | 0027 | none |
| 0009 | 0028 | none |
| 0011 | 0029 | none |
| 0012 | 0030 | none |
| 0013 | 0031 | none |
| 0014 | 0032 | none |
| 0015 | 0033 | none |
| 0016 | 0034 | Cites `internal/archtest/source_test.go` (#194) |
| 0017 | 0035 | none |
| 0018 | 0036 | none |
| 0019 | 0037 | none |

Six records run over 200 words today by `wc -w`: 0001 (268), 0004 (252), 0016 (337), 0017 (313),
0018 (357), and 0019 (402). Their Decision sections alone run 164 words (0004), 175 (0016), 162
(0017), 253 (0018), and 181 (0019), so at least five replacements split, and 0018 may take three.
No record holds the phrase `The plainest option`.

## Record numbers

The working numbers assume no split. `records-form` numbers from 0021 in the map's order, each split
taking consecutive numbers, and its pull request prints the final map. `new-records` numbers its
records from the first free number in the screen's order, and rewrites each cross-reference to match:
record 0020 for configuration homes, the successor of 0004 that holds the pinned outside binaries (working 0023) for dependencies, and its
own records for each other.

## The ops/admin probe

Eleven packages under `internal/` import `internal/config` or `internal/settings` in a non-test file.
Nine have a `config.go` that does, and the list in `confighomes_test.go:18` names eight of them:
`internal/ops/admin` is missing. `internal/member` imports configuration only in `doctor.go`, which the
rule allows, and `internal/settings` is the configuration package itself.

Three of ops/admin's other files import configuration, and between them they name 20 distinct
identifiers: `admin.go` uses `config.Registry`, `config.Sensitivity`, `settings.Accessor`,
`settings.Reader`, and three sentinels; `settings.go` uses the apply modes, the sensitivities,
`settings.Evaluate`, `settings.Guard`, `settings.Set`, `settings.Reset`, `settings.Result`, and two
sources; `notice.go` uses `settings.Result` and `settings.SourceDefault`. Package `ops/admin` is the
settings write path, so configuration is its subject. A per-name exception list would be long and
would grow with every admin operation, so the spec exempts the package whole.

Today's test also fails a listed package that has no `config.go` but imports configuration, which
guards against a wrong path in the list (`confighomes_test.go:92`). A walk has no list to get wrong,
so the walk drops that clause, and `internal/member` passes on its `doctor.go`.

## Backlog rewords

#88's twin-struct claim no longer holds (`internal/auth/limit.go:29` and `internal/intake/limits.go:22`
are unrelated types), the flaky test no longer exists under its name, and the `TestLayering` sentence
cites two files that are gone. What remains is the unjoined goroutine. The new text:

> #88 `sweepNonces` (`cmd/dubplate-server/servewire.go:324`), started at `servewire.go:173`, is never
> joined at teardown. The boundary-probe hang is #144. #milestone:intake #test

#156's new text:

> #156 The wide process-citation pattern skips `cmd/dubplate-server`, `internal/serve`, `internal/auth`, and
> `internal/intake` (`scripts/check.sh:825`), but their non-test comments hold no match now, so the skip can
> go. The remaining tags sit in test files (`internal/auth/{dir,epoch,nonce}_test.go`,
> `internal/serve/{server,strip,prefix}_test.go`, `cmd/dubplate-server/web_test.go`), which the leg does not
> scan (#168). #arch #test
