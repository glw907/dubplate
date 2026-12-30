#!/usr/bin/env bash
set -euo pipefail
# A workstation exports its own DUBPLATE_* settings, real credentials among
# them, and tests hand os.Environ() to the processes they start.
unset "${!DUBPLATE_@}"
# check.sh: the repo gate. `make check` covers the Go module (vet,
# golangci-lint, test, tidy-check; it does not build the binary, that
# is `make build`'s own job) and, first, the `web` target: Node and npm
# required, a stale or drifted `npm ci --prefix web` refused, the
# SvelteKit static bundle built, then svelte-check and the static web
# gates (no server-only file, no hardcoded color, no external origin,
# theme variable completeness, theme contrast, and the built bundle's
# stamped theme values), after building the bundle twice and refusing
# two builds that differ. `make check` then runs the rendered leg
# (`make web-rendered`): the real serve shell on loopback, driven by
# Playwright's own Chromium, so every full gate launches a browser.
# Shellcheck still covers the scripts that remain (deploy.sh, check.sh
# itself, vale-comments.sh), ruff covers the oracle shim's
# Python, the photo pool leg checks the committed photo records, and gitleaks scans the whole tree in the full form (the corpus
# under corpus/cases/ is the repo's first large data directory, and a
# check either gates or does not exist). Exits nonzero on any failure so
# it can be wired into CI or a pre-push hook unmodified.
#
# Two habits keep a run honest. Never edit a script under scripts/ while
# a gate runs it: bash reads a script incrementally, so an edit made
# mid-run corrupts the run in flight. And stage go.mod and go.sum before
# a dependency sweep's gate, because tidy-check diffs both against the
# index and reports a bumped but unstaged module as drift.
#
# Four forms, one script, so no caller has to duplicate the gate's
# internals in a hand-composed command line:
#
#   check.sh                  the full gate over the whole tree. The form
#                             every merge gate and every task end runs.
#                             Nothing is scoped away.
#   check.sh --scope-changed  the full leg list, with two legs narrowed to
#                             what the tree actually changed: gitleaks
#                             scans the derived change set, and the
#                             rendered leg runs only when a file under
#                             web/ changed or a changed file lies in a
#                             package the rendered test binary links
#                             (selected by reverse dependency from
#                             `go list -deps -test -tags rendered`, so
#                             a new dependency joins the set with no
#                             edit here). The go test leg always runs
#                             whole and Go's own test cache decides
#                             what reruns: a package whose inputs,
#                             opened files and environment are
#                             unchanged replays its result. The two
#                             tests that read source through a go list
#                             subprocess, which the cache cannot see,
#                             run uncached inside `make test`. The
#                             bundle is built once, with no svelte-check
#                             or static web gate, unless the rendered
#                             leg is selected; then `make web` runs as
#                             in the full form. `make check` is not
#                             called. Every other leg runs exactly as in
#                             the full form.
#   check.sh --reduced        the comment-only and docs-only form: vale
#                             over Go comments, shellcheck, gitleaks over
#                             the change set, and gofmt, go vet and go
#                             test over the changed packages only, plus
#                             svelte-check when a web/ path changed; the
#                             rendered leg does not run. Never the
#                             final gate on master: a change that
#                             reaches master has had the full form run
#                             over it.
#   check.sh --merge          the close run's in-tree gate: the full
#                             gate plus one gitleaks pass over the
#                             branch's own commit range, master..HEAD,
#                             with git history rather than --no-git. A
#                             secret committed by one task and rewritten
#                             by a later one is invisible to every
#                             worktree scan while it stays in the branch
#                             permanently, and this is the only leg that
#                             can see it. It runs before the work leaves
#                             the branch.
#
# Two flags modify the scoped forms. --base <sha> names the commit the
# change set is measured from; the full and merge forms refuse it.
# --dry-run works with any form: it derives the scope, prints the scope
# line, runs no leg, takes no lock and exits 0.
#
# The scope is always derived here, from git. A caller never names
# files, because its idea of which files a task touched is a prediction
# made before the work was written and the working tree is the fact; it
# may name only the base commit (--base), validated below, which is a
# fact the runner recorded. Without --base the base is the merge base
# with master on a branch and HEAD~1 on master. Git still derives every
# file: the tracked diff against the base plus the untracked files.
# The validation catches a malformed or unrelated base; a later commit
# passed by mistake would narrow the scope, but every merge,
# and close runs the full form.
#
# Each changed path takes one class, rows matched in this order:
#
#   gate machinery  this script, the other gate scripts, the Makefile,
#                   linter and secret-scanner configs, go.mod, go.sum,
#                   web/package*.json, web/scripts/gates and
#                   web/scripts/rendered, tools/photos: full form
#   web             web/**: selects the rendered leg; under --reduced,
#                   runs svelte-check
#   Go package      the nearest enclosing package `go list ./...` names:
#                   selects the rendered leg when the package is in the
#                   rendered test binary's set; under --reduced, a Go
#                   source file only, anything else is the full form
#   corpus          full form under --reduced; otherwise its leg runs
#                   whole
#   photos          the integrity leg already runs whole
#   ops             systemd, env and the deploy script: their legs (unit
#                   verification, unit exposure, and the state-dir
#                   agreement) already run whole; the full form under
#                   --reduced
#   Python tooling  tools/unidecode-table: ruff already runs whole; the
#                   full form under --reduced
#   no effect       docs, .claude, tools/venv, the top-level
#                   markdown files and LICENSE: gitleaks only
#   unmatched       anything else: full form
#
# A gate-machinery or unmatched path, an invalid base, an empty change
# set, an unknown object format, and any git, sort or go list failure
# each promote the run to the full form, so an unclassifiable case runs more, never less. Each form
# prints one line naming the scope in force, the base and where it came
# from, any fallback reason, and the files or packages it covers, so a
# transcript shows what was skipped.
#
# The process-citation leg gates: a narrow pattern (rung, task,
# resolution, and plan-line citations) fails the run for any shipped Go
# comment under cmd/ and internal/, and a wider pattern (contract,
# ruling, fold, pass, and conductor tags, and a name) fails it outside
# cmd/dubplate-server, internal/serve, internal/auth, and
# internal/intake. Test files are not scanned. Every hit is named.
#
# Four legs hold the lean-project and tracker rules and run in every form,
# --reduced included:
#
#   deadcode -test   `go tool deadcode -test ./...` prints nothing: no
#                    function is unreachable from a main or a test
#                    (docs/decisions/0049-nothing-is-exported-ahead-of-a-caller.md).
#   CLAUDE.md length CLAUDE.md is 200 lines or fewer.
#   decision records scripts/check-records.sh passes: every
#                    docs/decisions/*.md has a valid status, and each
#                    accepted or proposed record takes the form
#                    docs/decisions/0024-records-take-one-form.md sets.
#   backlog          `check-backlog` prints ok for BACKLOG.md and
#                    BACKLOG-ARCHIVE.md; skipped with a message where the
#                    standards plugin is not on PATH (CI).
#
# The deadcode leg runs in every form but --reduced. It fails on each
# function `go tool deadcode` finds unreachable from any main that
# scripts/deadcode-exclusions.txt does not list, and on each listed key
# that matches no finding, so the file only shrinks. A key is a package
# path and a function name, one per line, sorted
# (docs/decisions/0050-deadcode-exclusions-only-shrink.md).

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

usage() {
  cat >&2 <<'EOF'
usage: check.sh [--scope-changed | --reduced | --merge] [--base <sha>] [--dry-run]

  (no flag)       full gate over the whole tree
  --scope-changed full leg list, gitleaks and the rendered leg scoped to
                  the change set git derives
  --reduced       comment-only and docs-only gate over the change set
  --merge         full gate plus a gitleaks scan of master..HEAD
  --base <sha>    with --scope-changed or --reduced: the full commit id the
                  change set is measured from; any other value runs the full
                  form
  --dry-run       derive the scope, print the scope line, run no leg
EOF
}

mode=full
base_set=0
base_arg=""
dry_run=0
while [ "$#" -gt 0 ]; do
  case "$1" in
  --scope-changed) mode=scope-changed ;;
  --reduced) mode=reduced ;;
  --merge) mode=merge ;;
  --base)
    if [ "$#" -lt 2 ]; then
      echo "check.sh: --base needs a commit id." >&2
      usage
      exit 2
    fi
    base_set=1
    base_arg="$2"
    shift
    ;;
  --dry-run) dry_run=1 ;;
  -h | --help)
    usage
    exit 0
    ;;
  *)
    echo "check.sh: unknown argument: $1" >&2
    usage
    exit 2
    ;;
  esac
  shift
done

if [ "$base_set" -eq 1 ] && [ "$mode" != "scope-changed" ] && [ "$mode" != "reduced" ]; then
  echo "check.sh: --base applies to --scope-changed and --reduced only." >&2
  usage
  exit 2
fi

# A gate lock: only one check.sh runs per tree at a time. `make
# tidy-check` runs `go mod tidy` before `git diff --exit-code`, and
# that first half mutates go.mod and go.sum, so two concurrent gate
# runs in one tree race on those files. The lock lives under the tree's
# own git-dir, which is .git for the main tree and .git/worktrees/<name>
# for a worktree, so a tree serializes against itself and against no
# other tree. The non-blocking attempt comes first only so the waiting
# line prints once, under contention; the second flock then blocks
# until the holder finishes.
# A dry run runs no leg and mutates nothing, so it takes no lock.
if [ "$dry_run" -eq 0 ]; then
  lock_file="$(git rev-parse --git-dir)/check.sh.lock"
  exec 9>"$lock_file"
  if ! flock -n 9; then
    echo "check.sh: another check.sh run holds this tree's gate lock; waiting..." >&2
    flock 9
  fi
fi

work_dir="$(mktemp -d)"
trap 'rm -rf "$work_dir"' EXIT

status=0

# Per-leg timing. The clock starts here, after the tree lock, so the total
# counts no lock wait. `leg` prints a leg's header and closes the previous
# leg with its elapsed line; `leg_end` closes the last one.
SECONDS=0
leg_name=""
leg_start=0
leg_end() {
  if [ -n "$leg_name" ]; then
    echo "== $leg_name elapsed $((SECONDS - leg_start))s =="
    leg_name=""
  fi
}
leg() {
  leg_end
  leg_name="$1"
  leg_start="$SECONDS"
  echo "== $1 =="
}

missing_tools=0
for tool in go golangci-lint shellcheck ruff gitleaks systemd-analyze ffmpeg; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "check.sh: $tool not found; install it." >&2
    missing_tools=1
  fi
done
if [ "$missing_tools" -eq 1 ]; then
  exit 1
fi

# The lossy copies encode through ffmpeg, and the encoder names below are the
# two formats they write. Their lines print so a run's log shows the build.
ffmpeg_encoders=$(ffmpeg -hide_banner -encoders 2>/dev/null) || ffmpeg_encoders=""
for encoder in libopus libmp3lame; do
  if ! grep -E -m1 "[[:space:]]${encoder}[[:space:]]" <<<"$ffmpeg_encoders"; then
    echo "check.sh: ffmpeg lists no $encoder encoder; install an ffmpeg built with it." >&2
    missing_tools=1
  fi
done
if [ "$missing_tools" -eq 1 ]; then
  exit 1
fi

# ---------------------------------------------------------------- scope

# The change set the scoped forms work from. Git derives every file;
# the caller may supply only the base commit, which is a fact the runner
# records before the first edit, unlike a file list, which is a
# prediction. A supplied base is used only when it is a full commit id
# in the repo's object format, rev-parse resolves it to that same
# string, and it is an ancestor of HEAD. Anything else (an abbreviation,
# a ref name, a missing object, a non-ancestor, shell metacharacters)
# promotes the run to the full form. A later commit passed by mistake
# would narrow the scope, but every merge and close runs the
# full form. Without --base the base is the merge base with master on a
# branch, and HEAD~1 on master itself, so a run on master still has a
# change set rather than an empty one. `git diff --name-only <base>`
# compares the base against the working tree, which covers staged and
# unstaged edits alike; untracked-but-not-ignored files come from `git
# ls-files --others --exclude-standard`, because a brand-new file is
# invisible to git diff until it is staged and is exactly the file a
# gate must not miss. It lists every file inside an untracked directory
# individually, so none goes unscanned. An empty change set also promotes the
# run to the full form, since it proves nothing was checked.
changed_files=()
change_base=""
change_source=""
fallback_reason=""
resolve_supplied_base() {
  local fmt len resolved re
  fmt="$(git rev-parse --show-object-format 2>/dev/null || true)"
  case "$fmt" in
  sha1) len=40 ;;
  sha256) len=64 ;;
  *)
    fallback_reason="unknown object format '$fmt'"
    return 1
    ;;
  esac
  re="^[0-9a-f]{${len}}\$"
  if ! [[ $base_arg =~ $re ]]; then
    fallback_reason="--base '$base_arg' is not a full $len-hex commit id"
    return 1
  fi
  resolved="$(git rev-parse --verify --quiet "${base_arg}^{commit}" 2>/dev/null || true)"
  if [ "$resolved" != "$base_arg" ]; then
    fallback_reason="--base $base_arg does not resolve to that commit"
    return 1
  fi
  if ! git merge-base --is-ancestor "$base_arg" HEAD 2>/dev/null; then
    fallback_reason="--base $base_arg is not an ancestor of HEAD"
    return 1
  fi
  change_base="$base_arg"
  change_source=caller
}

derive_change_set() {
  local branch
  if [ "$base_set" -eq 1 ]; then
    resolve_supplied_base || return 1
  else
    branch="$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo HEAD)"
    if [ "$branch" = "master" ]; then
      change_base="$(git rev-parse --verify --quiet HEAD~1 || true)"
      change_source=HEAD~1
    else
      change_base="$(git merge-base master HEAD 2>/dev/null || true)"
      change_source=merge-base
    fi
    if [ -z "$change_base" ]; then
      fallback_reason="no merge base with master and no HEAD~1"
      return 1
    fi
  fi
  # Separate commands, each checked, so one failing git call cannot
  # narrow the set to what the other listed. --no-renames lists a
  # rename's source path as well as its destination, so the source is
  # classified too; -z keeps odd file names intact.
  if ! git diff --name-only --no-renames -z "$change_base" >"$work_dir/tracked.z"; then
    fallback_reason="git diff could not list the tracked changes"
    return 1
  fi
  if ! git ls-files --others --exclude-standard -z >"$work_dir/untracked.z"; then
    fallback_reason="git ls-files could not list the untracked files"
    return 1
  fi
  if ! sort -zu "$work_dir/tracked.z" "$work_dir/untracked.z" >"$work_dir/changed.z"; then
    fallback_reason="sort could not merge the change set"
    return 1
  fi
  mapfile -d '' -t changed_files <"$work_dir/changed.z"
  if [ "${#changed_files[@]}" -eq 0 ]; then
    fallback_reason="the change set is empty"
    return 1
  fi
}

# The class table. Every changed path gets one class, rows matched in
# order; a path the table cannot place is unmatched. Gate machinery and
# unmatched promote the run to the full form in both scoped forms, so an
# unclassifiable case runs more, never less. The Go package class is the
# nearest enclosing directory that `go list ./...` names, for any file
# (testdata, embeds and .py included); a path whose own directory is gone
# maps to its nearest existing ancestor package.
declare -A go_pkg_dirs=()
load_go_pkg_dirs() {
  local root dir
  root="$(go list -m -f '{{.Dir}}')" || return 1
  # Captured to a file so go list's own exit status is checked; a
  # process substitution would lose it.
  go list -f '{{.Dir}}' ./... >"$work_dir/pkg-dirs.txt" || return 1
  while IFS= read -r dir; do
    if [ "$dir" = "$root" ]; then
      go_pkg_dirs["."]=1
    else
      go_pkg_dirs["${dir#"$root"/}"]=1
    fi
  done <"$work_dir/pkg-dirs.txt"
  [ "${#go_pkg_dirs[@]}" -gt 0 ]
}

classify_path() {
  local p="$1" dir
  case "$p" in
  scripts/check.sh | scripts/check-state-dir.sh | scripts/check-records.sh | \
    scripts/vale-comments.sh | Makefile | .golangci.yml | .gitleaks.toml | \
    .gitleaksignore | .gitignore | .vale.ini | .vale/* | ruff.toml | \
    go.mod | go.sum | web/package.json | web/package-lock.json | \
    web/scripts/gates/* | web/scripts/rendered/* | tools/photos/*)
    echo machinery
    return
    ;;
  web/*)
    echo web
    return
    ;;
  esac
  dir="$(nearest_go_pkg_dir "$p")"
  if [ -n "$dir" ]; then
    echo gopkg
    return
  fi
  case "$p" in
  corpus/*) echo corpus ;;
  photos/*) echo photos ;;
  systemd/* | env/* | scripts/deploy.sh)
    echo ops
    ;;
  tools/unidecode-table/*) echo pytool ;;
  docs/* | .claude/* | tools/venv/* | README.md | \
    IDEAS.md | BACKLOG.md | BACKLOG-ARCHIVE.md | CLAUDE.md | LICENSE)
    echo noeffect
    ;;
  *) echo unmatched ;;
  esac
}

# The packages the rendered test binary links, by directory relative to
# the module root. A change inside one can change what the browser sees;
# a change outside all of them cannot. Captured to a file so go list's
# own exit status is checked.
declare -A rendered_pkg_dirs=()
load_rendered_pkg_dirs() {
  local root dir
  root="$(go list -m -f '{{.Dir}}')" || return 1
  go list -deps -test -tags rendered -f '{{.Dir}}' ./cmd/dubplate-server >"$work_dir/rendered-dirs.txt" || return 1
  while IFS= read -r dir; do
    case "$dir" in
    "$root") rendered_pkg_dirs["."]=1 ;;
    "$root"/*) rendered_pkg_dirs["${dir#"$root"/}"]=1 ;;
    esac
  done <"$work_dir/rendered-dirs.txt"
  [ "${#rendered_pkg_dirs[@]}" -gt 0 ]
}

# The nearest enclosing directory of a path that go list names.
nearest_go_pkg_dir() {
  local dir
  dir="$(dirname "$1")"
  while :; do
    if [ -n "${go_pkg_dirs[$dir]+x}" ]; then
      echo "$dir"
      return
    fi
    [ "$dir" = "." ] && return
    dir="$(dirname "$dir")"
  done
}

# Promotes the run to the full form when any changed path lands in a
# class that forces it: gate machinery and unmatched in both scoped
# forms, and in the reduced form also everything but a Go source file,
# Web, Photos and No effect.
rendered_selectors=()
web_changed=0
classify_change_set() {
  local f class pkg
  if ! load_go_pkg_dirs; then
    fallback_reason="go list could not name the module's packages"
    return 1
  fi
  if [ "$mode" = "scope-changed" ] && ! load_rendered_pkg_dirs; then
    fallback_reason="go list could not name the rendered test binary's packages"
    return 1
  fi
  for f in "${changed_files[@]}"; do
    class="$(classify_path "$f")"
    case "$class" in
    web)
      web_changed=1
      rendered_selectors+=("$f")
      ;;
    machinery | unmatched)
      fallback_reason="$f is $class"
      return 1
      ;;
    gopkg)
      pkg="$(nearest_go_pkg_dir "$f")"
      if [ -n "${rendered_pkg_dirs[$pkg]+x}" ]; then
        rendered_selectors+=("$f")
      fi
      if [ "$mode" = "reduced" ] && [ "${f%.go}" = "$f" ]; then
        fallback_reason="$f is a non-Go file in a Go package, outside the reduced form"
        return 1
      fi
      ;;
    corpus | ops | pytool)
      if [ "$mode" = "reduced" ]; then
        fallback_reason="$f is $class, outside the reduced form"
        return 1
      fi
      ;;
    esac
  done
}

# The Go packages the change set touches: the directory of every changed
# *.go path that still exists and still holds Go source. A deleted file's
# directory drops out, and so does a directory the go tool cannot see
# (anything under a leading underscore or dot).
changed_packages=()
derive_changed_packages() {
  local f dir
  : >"$work_dir/pkgs.txt"
  for f in "${changed_files[@]}"; do
    case "$f" in
    *.go) ;;
    *) continue ;;
    esac
    dir="$(dirname "$f")"
    case "$dir" in
    _* | .* | */_* | */.*) continue ;;
    esac
    [ -d "$dir" ] || continue
    compgen -G "$dir/*.go" >/dev/null || continue
    echo "./$dir" >>"$work_dir/pkgs.txt"
  done
  mapfile -t changed_packages < <(sort -u "$work_dir/pkgs.txt")
}

scope_gitleaks=full
scope_rendered=full
if [ "$mode" = "reduced" ]; then
  scope_rendered=skipped
fi
if [ "$mode" = "scope-changed" ] || [ "$mode" = "reduced" ]; then
  if derive_change_set && classify_change_set; then
    derive_changed_packages
    scope_gitleaks=changed
    if [ "$mode" = "scope-changed" ]; then
      if [ "${#rendered_selectors[@]}" -eq 0 ]; then
        scope_rendered=skipped
      else
        scope_rendered=run
      fi
    fi
  else
    mode=full
    scope_rendered=full
  fi
fi

case "$mode" in
full)
  if [ -n "$fallback_reason" ]; then
    echo "check.sh: scope=full fallback=\"$fallback_reason\" base=${change_base:-none} source=${change_source:-none}; every leg over the whole tree."
  else
    echo "check.sh: scope=full; every leg over the whole tree."
  fi
  ;;
merge)
  echo "check.sh: scope=full+history; every leg over the whole tree, plus gitleaks over master..HEAD."
  ;;
scope-changed)
  echo "check.sh: scope=changed base=$change_base source=$change_source rendered=$scope_rendered rendered_by=${rendered_selectors[*]:-none} gitleaks=$scope_gitleaks files=${#changed_files[@]}: ${changed_files[*]}"
  ;;
reduced)
  echo "check.sh: scope=reduced base=$change_base source=$change_source rendered=skipped web_check=$web_changed packages=${#changed_packages[@]}: ${changed_packages[*]} files=${#changed_files[@]}: ${changed_files[*]}"
  ;;
esac

if [ "$dry_run" -eq 1 ]; then
  exit 0
fi

# ------------------------------------------------------------------ legs

# gitleaks resolves its config relative to the scanned source path, so a
# scan aimed anywhere but the repo root silently falls back to the
# built-in defaults and drops .gitleaks.toml's useDefault line and its
# .claude/worktrees/ allowlist. -c with an absolute path is what keeps
# every form under the same rules.
#
# The scoped form scans one path per changed file rather than the change
# set's common directories: gitleaks takes a single -s per process, and
# reducing to directories turns any edit to a root-level file, the
# Makefile among them, into a whole-tree scan, which is the one outcome
# the scoping exists to avoid. Above the file cap the whole-tree scan is
# the cheaper of the two anyway, and the form says so rather than
# quietly scanning less.
gitleaks_file_cap=100
run_gitleaks_scoped() {
  local f rc=0 scanned=0
  for f in "${changed_files[@]}"; do
    [ -f "$f" ] || continue
    scanned=$((scanned + 1))
    if ! gitleaks detect --no-git -s "$f" -c "$REPO_ROOT/.gitleaks.toml" --redact >/dev/null 2>"$work_dir/gitleaks.err"; then
      cat "$work_dir/gitleaks.err" >&2
      rc=1
    fi
  done
  echo "check.sh: gitleaks scanned $scanned changed file(s) under $REPO_ROOT/.gitleaks.toml."
  return "$rc"
}

if [ "$mode" = "scope-changed" ]; then
  # The Go tests read the embedded bundle, so one build runs ahead of
  # every narrowed Go target. The whole `web` target, with its second
  # build, svelte-check and the static gates, runs only when the change
  # set selected the rendered leg: a web path changed, or a package the
  # gates read (internal/auth, internal/ops) is in the rendered set.
  web_target=web-build
  if [ "$scope_rendered" = "run" ]; then
    web_target=web
  fi
  leg "make $web_target"
  if ! make "$web_target"; then
    status=1
  fi
fi

if [ "$mode" = "scope-changed" ]; then
  leg "make vet lint test tidy-check (Go)"
  # The scoped form is `make check` minus the rendered leg's
  # unconditional run: vet, lint, the whole test leg (Go's test cache
  # sizes it) and tidy-check, then the rendered leg only when selected.
  # It never calls `make check`, so the bundle is built once, above.
  if ! make vet lint test tidy-check; then
    status=1
  fi
  # `make check` carries the rendered leg in every other form; this
  # branch runs the leg itself when the change set can reach it.
  if [ "$scope_rendered" = "skipped" ]; then
    echo "check.sh: the change set touches no web/ path and no package the rendered test binary links; skipping the rendered leg."
  else
    echo "check.sh: the change set touches the rendered leg's inputs (${rendered_selectors[*]}); running make web-rendered."
    if ! make web-rendered; then
      status=1
    fi
  fi
elif [ "$mode" != "reduced" ]; then
  # The six targets of `make check`, in its order, each timed as its own
  # leg. The first red stops the run of targets, as make would, so no
  # later target reads a stale bundle.
  for target in web vet lint test web-rendered tidy-check; do
    leg "make $target"
    if ! make "$target"; then
      status=1
      break
    fi
  done
fi

if [ "$mode" = "reduced" ]; then
  # The comment-only form skips the static web gates and the rendered
  # leg (never a full gate), and runs svelte-check only when a web/
  # path changed. It still rebuilds the bundle, since a stale build is
  # the one state every form refuses to read from.
  echo "check.sh: the reduced form skips the rendered leg."
  leg "npm run build --prefix web"
  if ! npm run build --prefix web; then
    status=1
  fi
  if [ "$web_changed" -eq 1 ]; then
    leg "npm run check --prefix web (svelte-check)"
    if ! npm run check --prefix web; then
      status=1
    fi
  fi

  leg "gofmt, go vet, go test (changed packages)"
  if [ "${#changed_packages[@]}" -eq 0 ]; then
    echo "check.sh: the change set holds no Go package; the Go legs have nothing to run."
  else
    if ! unformatted="$(gofmt -l "${changed_packages[@]}")"; then
      status=1
    fi
    if [ -n "$unformatted" ]; then
      echo "check.sh: gofmt would rewrite:" >&2
      echo "$unformatted" >&2
      status=1
    fi
    if ! go vet "${changed_packages[@]}"; then
      status=1
    fi
    # -count=1 turns caching off. A cacheable run logs every file a test
    # opens, which for internal/intake fills about 4 GB of temp space.
    if ! go test -count=1 "${changed_packages[@]}"; then
      status=1
    fi
  fi
fi

leg "shellcheck"
# -P scripts resolves any script's relative `source=` directive against the
# scripts/ directory regardless of the caller's own working directory (no
# remaining script sources another one, now that lib.sh is gone, but the
# flag costs nothing to keep).
bash_scripts=()
for f in scripts/*; do
  [ -f "$f" ] || continue
  first_line="$(head -n1 "$f" 2>/dev/null)"
  case "$first_line" in
  # A bash shebang, or a shebang-less file whose own shellcheck directive
  # declares it a bash library meant to be sourced.
  '#!'*bash* | '# shellcheck shell=bash'*)
    bash_scripts+=("$f")
    ;;
  # Some other interpreter's script; not ours to shellcheck.
  '#!'*) ;;
  # No shebang and no directive, so the name is the last thing left to go on.
  *)
    case "$f" in
    *.sh) bash_scripts+=("$f") ;;
    esac
    ;;
  esac
done
if [ "${#bash_scripts[@]}" -gt 0 ]; then
  if ! shellcheck -x -P scripts "${bash_scripts[@]}"; then
    status=1
  fi
else
  echo "check.sh: no bash scripts found under scripts/." >&2
  status=1
fi

if [ "$mode" != "reduced" ]; then
  leg "ruff (Python)"
  # The repo's only Python is the beets oracle shim
  # (internal/harness/corpus/oracle/derive_oracle.py), which the gate lints but
  # never runs: running it would need the venv, and the gate never
  # requires uv or beets. Tracked files only, so an unstaged experiment
  # does not gate; ruff.toml carries the rule set.
  mapfile -t py_files < <(git ls-files '*.py')
  if [ "${#py_files[@]}" -gt 0 ]; then
    if ! ruff check "${py_files[@]}"; then
      status=1
    fi
    if ! ruff format --check "${py_files[@]}"; then
      status=1
    fi
  else
    echo "check.sh: no tracked Python files found; the oracle shim should be one." >&2
    status=1
  fi
fi

leg "gitleaks (secret scan)"
# --no-git scans the tracked worktree as it sits, not the full git
# history (the --merge form's own leg covers the branch's history): the
# corpus under corpus/cases/ is the repo's first large data directory,
# and every response body in it is verbatim wire data from a live
# service, so this is the rail that makes CLAUDE.md's "eyeball the diff
# for stray personal values" instruction a backstop rather than the only
# net. The generic-api-key rule fires only when a key-like field name
# sits on the same line as a value whose entropy clears its threshold;
# exactly one of the tree's DUBPLATE_* names used to pair that way in a
# test fixture, and it is renamed rather than suppressed, so no
# .gitleaksignore entry remains.
# The repo's .gitleaks.toml keeps the built-in rules and allowlists
# one path, .claude/worktrees/; its own comments carry the reasoning.
if [ "$scope_gitleaks" = "changed" ] && [ "${#changed_files[@]}" -le "$gitleaks_file_cap" ]; then
  if ! run_gitleaks_scoped; then
    status=1
  fi
else
  if [ "$scope_gitleaks" = "changed" ]; then
    echo "check.sh: ${#changed_files[@]} changed files is over the $gitleaks_file_cap-file cap; scanning the whole tree instead."
  fi
  if ! gitleaks detect --no-git -s . -c "$REPO_ROOT/.gitleaks.toml" --redact; then
    status=1
  fi
fi

if [ "$mode" = "merge" ]; then
  leg "gitleaks (branch history, master..HEAD)"
  # Without --no-git gitleaks reads commits rather than the worktree, so
  # this is the leg that sees a secret a later commit on the same branch
  # removed. The worktree is clean of it by then and every --no-git scan,
  # full-form scans included, reports no leaks while the blob stays in the
  # branch forever.
  if ! git rev-parse --verify --quiet master >/dev/null; then
    echo "check.sh: no master ref in this tree, so the branch-history scan cannot run." >&2
    status=1
  elif [ -z "$(git rev-list master..HEAD)" ]; then
    echo "check.sh: master..HEAD is empty, so the branch history holds no commits to scan."
  elif ! gitleaks detect -s . -c "$REPO_ROOT/.gitleaks.toml" --redact --log-opts "master..HEAD"; then
    status=1
  fi
fi

leg "photo pool integrity"
# tools/photos/check.mjs integrity verifies the committed pool under
# photos/ (records, files, vocabulary, dedupe keys). Node is already
# required by the web leg, so a missing node fails here rather than
# skipping. Silent on success.
if ! command -v node >/dev/null 2>&1; then
  echo "check.sh: node not found; install it (the web leg needs it too)." >&2
  status=1
elif ! node tools/photos/check.mjs integrity; then
  status=1
fi

leg "vale (Go comment prose)"
# The Go grammar lets Vale read comments by syntax; without it Vale falls back
# to delimiters and prints W101. The file is committed so no gate run needs the
# network, and this hash holds it to the build Vale 3.32.0 syncs (the
# grammar-go.zip asset of vale-cli/vale v3.32.0, MIT).
vale_grammar=.vale/styles/config/grammars/go.wasm
vale_grammar_sha256=b199be9187502705b3537cc63012d6f61360d906b947889522768fd563e5ec4a
if [ "$(sha256sum "$vale_grammar" 2>/dev/null | cut -d' ' -f1)" != "$vale_grammar_sha256" ]; then
  echo "check.sh: $vale_grammar is missing or is not the pinned go.wasm (sha256 $vale_grammar_sha256)." >&2
  status=1
fi
vale_args=()
if [ "$mode" = "scope-changed" ]; then
  vale_args=(--only)
  for f in "${changed_files[@]}"; do
    case "$f" in *.go) vale_args+=("$f") ;; esac
  done
fi
if ! scripts/vale-comments.sh "${vale_args[@]}"; then
  status=1
fi

if [ "$mode" != "reduced" ]; then
  leg "process citations in Go comments"
  # A comment that cites the process which produced the code (a rung, a
  # task, a ruling id, a plan path, a salvage line number) is addressed
  # to the session that wrote it and is noise to every later reader. The em
  # dash ban is the proof that a mechanical rule holds here where an
  # instruction does not.
  #
  # Two patterns apply. The narrow one runs over every shipped Go file.
  # The wide one adds the tags a ruling, fold, or contract leaves behind,
  # and runs everywhere except the four packages whose comments still
  # carry them (BACKLOG holds the clearing of each).
  citation_narrow='ruled, conductor|Resolution R|rung [0-9]|Task [0-9]|\(C[0-9]|plans/.*\.md:[0-9]|_salvage/.*:[0-9]|Ruled, |\bR-[0-9]+[a-z]+[0-9]*'
  citation_wide='ruled, conductor|Resolution R|rung [0-9]|Task [0-9]|\(C[0-9]|plans/.*\.md:[0-9]|_salvage/.*:[0-9]|Ruled, |\bR-[0-9]+[a-z]+[0-9]*|\b[Cc]ontract [A-Z]{0,2}-?[0-9]|\b[Rr]ungs?[ -][0-9]|\b[0-9]{1,2}[a-d]\b|\b[Pp]ass [0-9]|\b[Tt]his (pass|task)\b|\b[Ll]ater pass\b|\b[Rr]ulings?[ -]([0-9]+|[A-Z])\b|\bfold [A-Z]|\bR-?[0-9]{1,2}[a-z]?\b|\bR-[A-Z]\b|\b[A-Z][0-9]{1,2}[a-z]?.s\b|\bof C[0-9]{1,2}\b|\([Mm][0-9]+\)|\(review [a-z0-9]+\)|spec:[0-9]|spec, :[0-9]|\bconductor\b|\bHISTORY\b|\bResolution\b|mechanics study|\b[Rr]uling,? (of )?20[0-9]{2}-|\([A-Z][0-9]{1,2}\b|\b(fold|spec|lane),? [A-Z][0-9]{1,2}\b|\b(the|this) plan.s\b|\bGeoff\b'
  {
    git ls-files -- cmd internal
    git ls-files --others --exclude-standard -- cmd internal
  } | grep -E '\.go$' | grep -v '_test\.go$' | sort -u >"$work_dir/citation-src.txt"
  grep -vE '^(cmd/dubplate-server|internal/(serve|auth|intake))/' "$work_dir/citation-src.txt" >"$work_dir/citation-wide-src.txt" || true
  # Only the text from each line's first // marker onward is searched, so
  # a pattern sitting in a string literal or an identifier is not a hit.
  citation_scan() {
    local pattern="$1" list="$2"
    [ -s "$list" ] || return 0
    xargs -r -a "$list" grep -Hn '//' |
      awk 'match($0, /^[^:]+:[0-9]+:/) {
             head = substr($0, RSTART, RLENGTH)
             rest = substr($0, RLENGTH + 1)
             i = index(rest, "//")
             if (i) print head substr(rest, i)
           }' |
      grep -E "$pattern" || true
  }
  {
    citation_scan "$citation_narrow" "$work_dir/citation-src.txt"
    citation_scan "$citation_wide" "$work_dir/citation-wide-src.txt"
  } | sort -u >"$work_dir/citations.txt"
  citation_count="$(wc -l <"$work_dir/citations.txt")"
  if [ "$citation_count" -eq 0 ]; then
    echo "check.sh: no process citations in Go comments."
  else
    echo "check.sh: $citation_count process citation(s) in Go comments:" >&2
    cat "$work_dir/citations.txt" >&2
    status=1
  fi

  leg "functions no main reaches (deadcode)"
  # deadcode, pinned by the tool line in go.mod, reports each function
  # the program can never reach from a main. It exits 1 on a load error
  # and 0 with findings. The template prints each finding as its package
  # path and function name, the key scripts/deadcode-exclusions.txt
  # uses, so a line move changes no key. A finding the file does not
  # list fails the leg, and so does a listed key that matches no
  # finding: the file only shrinks.
  deadcode_rc=0
  go tool deadcode -f '{{range .Funcs}}{{$.Path}} {{.Name}}{{"\n"}}{{end}}' ./... \
    >"$work_dir/deadcode.txt" 2>"$work_dir/deadcode.err" || deadcode_rc=$?
  deadcode_excl="scripts/deadcode-exclusions.txt"
  if [ "$deadcode_rc" -ne 0 ]; then
    cat "$work_dir/deadcode.err" >&2
    echo "check.sh: go tool deadcode failed with exit $deadcode_rc." >&2
    status=1
  elif ! LC_ALL=C sort -c -u "$deadcode_excl"; then
    echo "check.sh: $deadcode_excl must be sorted (LC_ALL=C) with no repeated line." >&2
    status=1
  else
    LC_ALL=C sort -u "$work_dir/deadcode.txt" >"$work_dir/deadcode.sorted"
    LC_ALL=C comm -23 "$work_dir/deadcode.sorted" "$deadcode_excl" >"$work_dir/deadcode.new"
    LC_ALL=C comm -13 "$work_dir/deadcode.sorted" "$deadcode_excl" >"$work_dir/deadcode.stale"
    deadcode_bad=0
    if [ -s "$work_dir/deadcode.new" ]; then
      echo "check.sh: deadcode found $(wc -l <"$work_dir/deadcode.new") function(s) no main reaches and $deadcode_excl does not list:" >&2
      cat "$work_dir/deadcode.new" >&2
      deadcode_bad=1
    fi
    if [ -s "$work_dir/deadcode.stale" ]; then
      echo "check.sh: $deadcode_excl lists $(wc -l <"$work_dir/deadcode.stale") key(s) deadcode no longer finds; delete them:" >&2
      cat "$work_dir/deadcode.stale" >&2
      deadcode_bad=1
    fi
    if [ "$deadcode_bad" -eq 1 ]; then
      status=1
    else
      echo "check.sh: deadcode findings match the $(wc -l <"$deadcode_excl") line(s) of $deadcode_excl."
    fi
  fi

  leg "govulncheck (known vulnerabilities)"
  # govulncheck, pinned by the tool line in go.mod, reports each known
  # vulnerability whose symbol the module's code can reach. It reads the
  # Go vulnerability database over the network, so the leg fails when
  # the network is down: a check either gates or does not exist. It exits
  # nonzero on a finding or a load error, and both fail the leg.
  if ! go tool govulncheck ./...; then
    echo "check.sh: go tool govulncheck failed." >&2
    status=1
  fi
fi

if [ "$mode" != "reduced" ]; then
  leg "systemd unit verification"
  # systemd-analyze verify insists every ExecStart= binary already exists on
  # THIS machine, which is never true here: the paths are box-only
  # (/usr/local/bin/dubplate-server, installed by deploy.sh, never present
  # on the workstation). That specific complaint is expected and filtered out
  # by pattern; any other verify output (bad section, missing directive, bad
  # OnCalendar syntax, and so on) still fails the gate. This is the
  # pattern-filtered `systemd-analyze verify` approach, not a grep-based
  # fallback: `--recursive-errors=no` alone does not suppress the
  # missing-executable complaint, so the filter is the actual mechanism doing
  # the work.
  # Every unit kind the directory can hold, with nullglob so a kind the
  # tree does not ship drops out instead of reaching systemd-analyze as a
  # literal pattern. An empty list is a failure, never a pass.
  shopt -s nullglob
  unit_files=(systemd/*.service systemd/*.timer systemd/*.path)
  shopt -u nullglob
  if [ "${#unit_files[@]}" -eq 0 ]; then
    echo "check.sh: no unit files under systemd/ to verify." >&2
    status=1
  fi
  verify_output="$(systemd-analyze verify --recursive-errors=no "${unit_files[@]}" 2>&1 || true)"
  unexpected="$(grep -v -E ': Command /usr/local/bin/[A-Za-z0-9_.-]+ is not executable: No such file or directory$' <<<"$verify_output" || true)"
  if [ -n "$unexpected" ]; then
    echo "$unexpected" >&2
    status=1
  else
    echo "check.sh: systemd-analyze verify clean, modulo the expected box-only ExecStart paths."
  fi

  leg "systemd unit exposure (systemd-analyze security)"
  # Every service unit scores at or below the threshold, in tenths of a
  # point: 12 is an exposure of 1.2. systemd-analyze exits nonzero when any
  # unit scores above it. --offline=yes reads the unit files alone, so no
  # unit need be loaded on this machine. Each unit's score prints, and a
  # unit that prints no score fails the leg.
  exposure_threshold=12
  service_files=()
  for unit_file in "${unit_files[@]}"; do
    if [[ $unit_file == *.service ]]; then
      service_files+=("$unit_file")
    fi
  done
  if [ "${#service_files[@]}" -eq 0 ]; then
    echo "check.sh: no service units under systemd/ to score." >&2
    status=1
  else
    exposure_status=0
    exposure_output="$(systemd-analyze security --offline=yes --threshold="$exposure_threshold" "${service_files[@]}" 2>&1)" || exposure_status=$?
    overall="$(grep 'Overall exposure level' <<<"$exposure_output" || true)"
    if [ -n "$overall" ]; then
      echo "$overall"
    fi
    if [ "$exposure_status" -ne 0 ]; then
      echo "$exposure_output" >&2
      echo "check.sh: a unit scores above ${exposure_threshold} tenths, or systemd-analyze security failed (exit ${exposure_status})." >&2
      status=1
    elif [ "$(grep -c . <<<"$overall")" -ne "${#service_files[@]}" ]; then
      echo "check.sh: ${#service_files[@]} service units, but systemd-analyze printed a score for a different number." >&2
      status=1
    fi
  fi

  leg "state-dir agreement (env template, every dubplate-server unit, deploy.sh)"
  if ! bash scripts/check-state-dir.sh; then
    status=1
  fi
fi

leg "unreachable code, tests counted (deadcode -test)"
# With -test, a function a test reaches counts as live, so any line
# printed here is code that nothing at all calls.
deadcode_test_rc=0
go tool deadcode -test ./... >"$work_dir/deadcode-test.txt" 2>"$work_dir/deadcode-test.err" || deadcode_test_rc=$?
if [ "$deadcode_test_rc" -ne 0 ]; then
  cat "$work_dir/deadcode-test.err" >&2
  echo "check.sh: go tool deadcode -test failed with exit $deadcode_test_rc." >&2
  status=1
elif [ -s "$work_dir/deadcode-test.txt" ]; then
  cat "$work_dir/deadcode-test.txt" >&2
  echo "check.sh: deadcode -test found code that no code or test reaches." >&2
  status=1
else
  echo "check.sh: deadcode -test found no unreachable function."
fi

leg "CLAUDE.md length"
claude_md_max=200
claude_md_lines="$(wc -l <CLAUDE.md)"
if [ "$claude_md_lines" -gt "$claude_md_max" ]; then
  echo "check.sh: CLAUDE.md is $claude_md_lines lines, over the $claude_md_max-line limit." >&2
  status=1
else
  echo "check.sh: CLAUDE.md is $claude_md_lines lines (limit $claude_md_max)."
fi

leg "decision records"
if ! bash scripts/check-records.sh; then
  status=1
fi

leg "backlog"
if command -v check-backlog >/dev/null; then
  if ! check-backlog; then
    status=1
  fi
else
  echo 'check-backlog: not on PATH, skipped'
fi

leg_end
echo "== total elapsed ${SECONDS}s =="
if [ "$status" -eq 0 ]; then
  echo "check.sh: all checks passed."
else
  echo "check.sh: one or more checks failed." >&2
fi
exit "$status"
