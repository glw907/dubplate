BINARY := dubplate-server

# LDFLAGS defaults to empty so a bare `make build-linux` from a
# workstation still produces a "dev"-stamped binary (main.go's own
# version and matcherCommit defaults). deploy.sh is the only caller
# that sets it, passing the two -X main.version=/-X main.matcherCommit=
# flags a real release stamps.
LDFLAGS :=

build:
	go build -o $(BINARY) ./cmd/dubplate-server

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(BINARY)-linux-amd64 ./cmd/dubplate-server

# Two tests read the module's source through a `go list` or `go build`
# subprocess, which Go's test cache cannot see, so a cached pass can
# replay after the source it checks has changed. They also run with
# -count=1, the idiom `go help test` names for disabling caching. The
# run is verbose and the recipe fails unless both report a pass, so a
# rename cannot leave the guard vacuous.
UNCACHED_TESTS := TestLayering TestGateBuildsOnEveryPlatform
UNCACHED_RE := TestLayering|TestGateBuildsOnEveryPlatform

# A cacheable run logs every file a test opens. For internal/intake that
# fills about 4 GB of temp space, so that whole package runs uncached.
INTAKE_PKG := github.com/glw907/dubplate/internal/intake

test:
	go test $$(go list ./... | grep -vFx '$(INTAKE_PKG)')
	go test -count=1 $(INTAKE_PKG)
	@out="$$(go test -count=1 -v -run '^($(UNCACHED_RE))$$' ./internal/archtest ./internal/intake/gate 2>&1)" \
		|| { printf '%s\n' "$$out"; exit 1; }; \
	for t in $(UNCACHED_TESTS); do \
		printf '%s\n' "$$out" | grep -q -- "^--- PASS: $$t " \
			|| { printf '%s\n' "$$out"; echo "make test: $$t did not run and pass"; exit 1; }; \
	done

# test-race runs the whole module under the race detector. It sits
# outside check because it takes over ten minutes; CI runs it as its
# own job, beside the gate. The timeout is explicit because
# internal/harness/corpus/conform alone runs about nine minutes under -race,
# close to go test's ten-minute per-binary default.
test-race:
	go test -race -count=1 -timeout 45m ./...

# fuzz runs each fuzz target for FUZZTIME, one `go test -fuzz` call per
# target, since go test fuzzes one target at a time. A crashing input
# lands under the package's testdata/fuzz and fails the run; the seeds
# alone run in every `go test`.
FUZZTIME := 30s
FUZZ_TARGETS := \
	FuzzParseBounded:./internal/engine/tagio \
	FuzzValidPath:./internal/intake/gate \
	FuzzWalkZIP:./internal/intake/gate

fuzz:
	set -e; \
	for target in $(FUZZ_TARGETS); do \
		go test -run '^$$' -fuzz "^$${target%%:*}$$" -fuzztime $(FUZZTIME) "$${target#*:}"; \
	done

vet:
	go vet ./...

lint:
	golangci-lint run ./...

install:
	go install ./cmd/dubplate-server

tidy-check:
	go mod tidy
	git diff --exit-code -- go.mod go.sum

# The web legs run today: `web-build` requires Node and npm, refuses a
# stale or drifted `npm ci --prefix web`, and builds the SvelteKit static
# bundle once. A scoped run with no web change stops there, since the Go
# tests only need a current bundle. `web` runs `web-build`, then
# svelte-check and the static web gates (no server-only file,
# no hardcoded color, no external origin, font delivery, theme
# variable completeness, theme contrast, the built bundle's stamped
# theme values, no root-absolute URL, no AI-writing tell in a
# user-facing string, and the string deck's own coverage against
# internal/auth's outcome constants). It builds the bundle twice and fails unless
# the two build trees match file for file, so the build is
# reproducible. `check` runs it first because the Go tests that read
# the embedded bundle need it current before `go test` runs; the
# rendered (browser) gates are the separate web-rendered target.
web-build:
	set -e; \
	if ! command -v node >/dev/null 2>&1; then \
		echo "make web: node not found on PATH; install it via mise (mise use -g node@lts)." >&2; \
		exit 1; \
	fi; \
	if ! command -v npm >/dev/null 2>&1; then \
		echo "make web: npm not found on PATH; install it via mise (mise use -g node@lts)." >&2; \
		exit 1; \
	fi; \
	node_version="$$(node --version)"; \
	node_major="$${node_version#v}"; \
	node_major="$${node_major%%.*}"; \
	case "$$node_major" in \
		''|*[!0-9]*) \
			echo "make web: could not parse a node major version from '$$node_version'; 24 or later required." >&2; \
			exit 1; \
			;; \
	esac; \
	if [ "$$node_major" -lt 24 ]; then \
		echo "make web: node major $$node_major found, 24 or later required." >&2; \
		exit 1; \
	fi; \
	if [ ! -d web/node_modules ]; then \
		echo "make web: web/node_modules absent; run \`npm ci --prefix web\`." >&2; \
		exit 1; \
	fi; \
	npm_ls_log="$$(mktemp)"; \
	if ! npm ls --prefix web >"$$npm_ls_log" 2>&1; then \
		cat "$$npm_ls_log" >&2; \
		rm -f "$$npm_ls_log"; \
		echo "make web: npm ls --prefix web found a missing or out-of-range install; run \`npm ci --prefix web\`." >&2; \
		exit 1; \
	fi; \
	rm -f "$$npm_ls_log"; \
	(cd web && node scripts/gates/install-state.ts); \
	npm run build --prefix web

web: web-build
	set -e; \
	build_first="$$(mktemp)"; \
	build_second="$$(mktemp)"; \
	trap 'rm -f "$$build_first" "$$build_second"' EXIT; \
	(cd web/build && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum) >"$$build_first"; \
	npm run build --prefix web; \
	(cd web/build && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum) >"$$build_second"; \
	if ! diff "$$build_first" "$$build_second" >&2; then \
		echo "make web: two builds of the same source differ (the lines above); version.name in web/vite.config.ts must be deterministic." >&2; \
		exit 1; \
	fi; \
	echo "make web: two builds of the same source match ($$(sha256sum <"$$build_first" | cut -d' ' -f1))."; \
	npm run check --prefix web; \
	(cd web && node scripts/gates/server-files.ts); \
	(cd web && node scripts/gates/g1.ts); \
	(cd web && node scripts/gates/g3.ts); \
	(cd web && node scripts/gates/g4.ts); \
	(cd web && node scripts/gates/g2.ts); \
	(cd web && node scripts/gates/g9.ts); \
	(cd web && node scripts/gates/theme-bundle.ts); \
	(cd web && node scripts/gates/root-absolute.ts); \
	(cd web && node scripts/gates/list-numerals.ts); \
	(cd web && node scripts/gates/single-home.ts); \
	(cd web && node scripts/gates/ai-tells.ts); \
	(cd web && node scripts/gates/deck-coverage.ts); \
	(cd web && node scripts/gates/unlayered-count.ts)

# RENDERED_TIMEOUT bounds each run of the rendered test binary. It is
# explicit because go test's ten-minute default would bind long before a
# stuck browser is noticed. It stays above renderedScriptTimeout's own
# deadline plus the missing-browser run, and below the fixture's link
# expiry (renderedMagicLinkExpiry, 25m), so no minted link expires inside
# a run the binary still allows.
RENDERED_TIMEOUT := 21m

# run_rendered runs each rendered test named in $(1), for web-rendered and
# test-engines.
#
# `go test` exits 0 with "no tests to run" when -run selects nothing, so
# each -json stream goes to a file and test-events.ts fails unless it
# carries that test's own pass event; go test's exit status is kept
# either way.
define run_rendered
	set -e; \
	events="$$(mktemp)"; \
	trap 'rm -f "$$events"' EXIT; \
	status=0; \
	for name in $(1); do \
		go test -json -tags rendered -count=1 -timeout $(RENDERED_TIMEOUT) -run "^$${name}\$$" ./cmd/dubplate-server >"$$events" || status=$$?; \
		(cd web && node scripts/rendered/test-events.ts "$$events" "$$name") || status=1; \
	done; \
	exit "$$status"
endef

# web-rendered is the rendered leg: cmd/dubplate-server's
# rendered_test.go, under its build tag, serves the real shell on
# loopback and drives Playwright's own Chromium against it through
# web/scripts/rendered/run.ts. The leg is two tests, TestRendered and
# TestRenderedCaptures, run in turn so each has its own server, rate
# limits, and time limit; the second runs even when the first fails. The
# target vets and lints the tagged file, since the default vet and lint
# targets never compile it. It reads the bundle `web` built, so it runs
# after `web`.
web-rendered:
	go vet -tags rendered ./cmd/dubplate-server
	golangci-lint run --build-tags rendered ./cmd/dubplate-server/...
	$(call run_rendered,TestRendered TestRenderedCaptures)

# test-engines runs the control and theme menu rows in Firefox and WebKit,
# through TestRenderedEngines. It sits outside check because Playwright
# ships neither engine for Fedora: CI's engines leg installs both and gates
# the merge. It reads the bundle `make web-build` wrote. On Fedora,
# Playwright's own server in its container runs them:
#
#	podman run -d --rm --name dubplate-engines --network=host --ipc=host --security-opt label=disable mcr.microsoft.com/playwright:v1.66.1-noble npx -y playwright@1.66.1 run-server --port 39417 --host 127.0.0.1
#	DUBPLATE_RENDERED_WS=ws://127.0.0.1:39417/ make test-engines
#
# That server takes no password and drives a browser for anyone who
# reaches it, so it never binds past 127.0.0.1. Its version is the one
# web/package.json pins, and `podman stop dubplate-engines` ends it.
test-engines:
	$(call run_rendered,TestRenderedEngines)

check: web vet lint test web-rendered tidy-check

# derive runs the oracle-tagged tests, the only ones that launch the
# real Python shim and so the only ones needing the uv venv
# (tools/venv/README.md). Deliberately outside check: the gate protects
# the frozen corpus records and never touches Python. cmd/harness/...
# is named explicitly because its own oracle-tagged tests (harness
# freeze's real-venv coverage, and future case-authoring tools) sit
# outside package oracle. -timeout is explicit and generous (90m): the
# full oracle package run already takes ~585s and only grows as the
# corpus does, past go test's 10m per-binary default.
derive:
	go test -tags oracle -timeout 90m ./internal/harness/... ./cmd/harness/...

# unidecode-wheel fills the workstation's cached copy of Unidecode
# 1.4.0's pinned wheel: package unidecode's tests and
# dubplate-server's install verb both read it from the user cache
# rather than downloading it themselves. It is a no-op once the cache
# verifies. Deliberately outside check: no test ever opens a network
# connection, so the wheel is fetched here, once, out of
# band, the same way `npm ci --prefix web` is.
unidecode-wheel:
	go run ./cmd/harness fetch-unidecode

# subsonic-xsd fills the workstation's cached copy of the pinned
# Subsonic 1.16.1 XSD, which the harness's XML tier reads from the user
# cache because the schema carries no license text and is never
# committed. It is a no-op once the cache verifies. Deliberately
# outside check, for the reason unidecode-wheel is: no test ever
# opens a network connection.
subsonic-xsd:
	go run ./cmd/harness fetch-subsonic-xsd

clean:
	rm -f $(BINARY) $(BINARY)-linux-amd64

.PHONY: build build-linux test test-race fuzz vet lint install tidy-check check web web-build web-rendered test-engines derive unidecode-wheel subsonic-xsd clean
