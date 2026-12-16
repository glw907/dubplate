#!/usr/bin/env bash
set -euo pipefail

# Deploys dubplate-server to orpheus: renders /etc/dubplate/server.env from
# env/dubplate-server.env.template plus the workstation age-store values,
# cross-compiles and ships the dubplate-server binary, and installs its
# systemd units. Idempotent: re-running against an unchanged box is a no-op
# diff (rsync's own reporting, plus the env-render and directory steps
# being naturally idempotent).
#
# Usage:
#   deploy.sh [--check | --apply] [HOST]
# HOST is a full ssh target, user and host, and defaults to orpheus as
# household-it reaches it: the geoff account, which runs sudo -n without a
# prompt. Every remote write runs as root through sudo -n, so a host that
# would prompt fails the step instead of hanging. With no flag, or with
# --check, the script diffs and reports every step without applying any
# of them, and without ever writing decrypted secret values to a log or a
# local file. Only --apply writes the box, so a dropped flag is safe.
# --apply and --check together are refused.
#
# The local half runs in every mode, before the first remote write: the
# script refuses a working tree with a modified tracked file, or with an
# untracked or ignored file under any build input (BUILD_INPUTS below),
# reads the host contract (HOST_CONTRACT_DIRS below) over ssh, then runs
# npm ci and the Vite build under web/ and cross-compiles the stamped
# binary, each under an environment holding only PATH and HOME. A dirty
# tree, a host that misses its contract, or a failed build aborts before
# anything reaches the box.
#
# --apply writes exactly these, in order:
#   - rsyncs every unit in UNIT_FILES to /etc/systemd/system;
#   - creates /var/lib/dubplate owned by music, and the pictures, tokens,
#     and unidecode leaves under it;
#   - stages the dubplate-server binary and smoke-tests it;
#   - installs /etc/dubplate/server.env;
#   - keeps the live binary as /usr/local/bin/dubplate-server.kept, swaps
#     the staged one onto /usr/local/bin/dubplate-server, and runs
#     systemctl daemon-reload;
#   - starts dubplate-server-unidecode.service, which installs the new
#     binary's transliteration table (a PyPI download). A failed start puts
#     the kept binary back and stops the deploy; a good one removes it.
# It never enables a unit, and never starts or restarts the serve unit.

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVER_ENV_TEMPLATE="$REPO_ROOT/env/dubplate-server.env.template"
REMOTE_SERVER_ENV="/etc/dubplate/server.env"

UNIT_FILES=(
  dubplate-server-serve.service
  dubplate-server-unidecode.service
)

# The directories household-it's roles/dubplate-host lays down for
# dubplate, as its contract.txt lists them. This script reads them and
# never creates them: it would otherwise re-own a directory household-it
# manages. Each must exist and be owned by music, and the auth and store
# leaves must be mode 0700, the mode auth.Open and the store require.
# scripts/check.sh holds the array in agreement with the template's rows
# and the serve unit's grants.
HOST_CONTRACT_DIRS=(
  /srv/music/library
  /srv/music/staging
  /var/lib/dubplate/auth
  /var/lib/dubplate/store
)

# ControlMaster/ControlPersist share one TCP+SSH handshake across this run's
# many ssh/rsync calls instead of paying full connection setup for each; the
# socket is cleaned up automatically 60s after the last call finishes.
SSH_OPTS=(-o StrictHostKeyChecking=accept-new -o ConnectTimeout=10 \
  -o ControlMaster=auto -o ControlPersist=60s -o "ControlPath=$HOME/.ssh/dubplate-deploy-%r@%h:%p")

check_only=true
check_flag=false
apply_flag=false
HOST="geoff@orpheus.907.life"
for arg in "$@"; do
  case "$arg" in
  --check)
    check_flag=true
    ;;
  --apply)
    apply_flag=true
    ;;
  -*)
    echo "Unknown argument: $arg" >&2
    exit 1
    ;;
  *)
    HOST="$arg"
    ;;
  esac
done

if $check_flag && $apply_flag; then
  echo "deploy.sh: --check and --apply are mutually exclusive; pass one, or neither to check." >&2
  exit 1
fi
if $apply_flag; then
  check_only=false
fi

# --- workstation secrets ---------------------------------------------
# Every value the server env template's bare rows name originates here
# (via secret-set.sh), never in this repo.
if [ -f "$HOME/.local/secrets" ]; then
  # shellcheck disable=SC1091
  source "$HOME/.local/secrets"
fi

RSYNC_SSH="ssh ${SSH_OPTS[*]}"

# True when the box answers an ssh that will never prompt: BatchMode turns a
# missing key or an unknown host into an immediate failure instead of a
# password prompt that would hang an unattended --check run. Every --check
# path that wants to diff against live remote content probes with this
# first, so an unreachable box reports "can't reach" rather than an empty
# remote file that looks like a pending change.
remote_reachable() {
  ssh -o BatchMode=yes "${SSH_OPTS[@]}" "$HOST" true 2>/dev/null
}

# run_remote COMMAND
# Runs COMMAND on the box as root, as sudo -n sh -c 'COMMAND', and under
# --check prints that same line instead, so a step's --check line can never
# drift from what apply actually runs. Each single quote inside COMMAND is
# written as '\'' so the remote login shell hands sh -c the command
# unchanged. SC2029 is disabled once here rather than at each step: every
# command passed in is assembled from this script's own constants, so
# client-side expansion is exactly what is wanted.
run_remote() {
  local command="$1" quoted remote
  quoted="$(printf '%s' "$command" | sed "s/'/'\\\\''/g")"
  remote="sudo -n sh -c '$quoted'"
  if $check_only; then
    echo "  would run: $remote"
  else
    # shellcheck disable=SC2029
    ssh "${SSH_OPTS[@]}" "$HOST" "$remote"
  fi
}

# --- render the env template, in memory only ---------------------------
# render_missing accumulates every unresolvable row so one run reports
# them together, never one at a time.
render_missing=()

# render_template TEMPLATE OUT_ARRAY_NAME
# Resolves one line-oriented template into the array named by
# OUT_ARRAY_NAME (bash nameref), entirely in memory. Three row states
# (the template's own header names all three):
#   - blank or '#'-comment: skipped.
#   - NAME=value (non-empty right-hand side): a literal, used verbatim
#     and never looked up in the environment, even when a variable of
#     that name happens to be exported.
#   - bare NAME= (empty right-hand side): resolved from this shell's own
#     environment (already exported, or sourced from ~/.local/secrets
#     above); unresolved names are appended to render_missing together
#     with the template they came from, never reported one at a time.
# A literal value may itself contain '=': the name is everything before
# the first '=' (`${line%%=*}`), and the literal is everything after the
# first '=' (`${line#*=}`, which strips only the shortest -- i.e. first --
# match), so a literal like `FOO=a=b` renders as `a=b`. A line with none
# of the three shapes above -- no '=' at all -- is refused as malformed
# and reported in render_missing rather than accepted as a
# self-referential literal.
render_template() {
  local template="$1" out_name="$2"
  local -n out_ref="$out_name"
  local line name rhs value
  while IFS= read -r line; do
    case "$line" in
    '' | '#'*) continue ;;
    *=*) ;;
    *)
      render_missing+=("$template: malformed line (no '='): $line")
      continue
      ;;
    esac
    name="${line%%=*}"
    rhs="${line#*=}"
    if [ -n "$rhs" ]; then
      out_ref+=("$name=$rhs")
    else
      value="${!name:-}"
      if [ -z "$value" ]; then
        render_missing+=("$template: $name")
      else
        out_ref+=("$name=$value")
      fi
    fi
  done <"$template"
}

# SC2034: the array is only ever written and read through render_template's
# and install_env_step's own `local -n` namerefs, passed by name; shellcheck
# does not follow that indirection.
# shellcheck disable=SC2034
server_env_lines=()
render_template "$SERVER_ENV_TEMPLATE" server_env_lines

if [ "${#render_missing[@]}" -gt 0 ]; then
  echo "deploy.sh: missing a value for the following variables (mint them via secret-set.sh, then re-source ~/.local/secrets):" >&2
  printf '  %s\n' "${render_missing[@]}" >&2
  exit 1
fi

if $check_only; then
  echo "dubplate deploy -> $HOST (check: nothing will be applied; pass --apply to write the box)"
else
  echo "dubplate deploy -> $HOST (APPLY: writing the box)"
fi

# --- local builds: committed source only, built before any remote write --
# `git describe` below would stamp a reviewed commit's id on
# unreviewed code, so a modified tracked file anywhere refuses the run
# before the first remote write. BUILD_INPUTS names every path the binary
# is built from: an untracked .go or migration file under cmd/ or
# internal/ is compiled in, and a file under web/ is embedded by
# go:embed. So an untracked or an ignored file under any of them refuses
# the run too. `--ignored` with no mode is git-status(1)'s "traditional"
# mode, which reports an ignored directory as one line, and the three
# excluded paths are the build's own output: npm ci's node_modules, kit's
# generated .svelte-kit, and adapter-static's build directory.
BUILD_INPUTS=(cmd internal web go.mod go.sum)
BUILD_OUTPUTS=(':(exclude)web/node_modules' ':(exclude)web/.svelte-kit' ':(exclude)web/build')
dirty_tracked="$(git -C "$REPO_ROOT" status --porcelain --untracked-files=no)"
dirty_inputs="$(git -C "$REPO_ROOT" status --porcelain --ignored -- "${BUILD_INPUTS[@]}" "${BUILD_OUTPUTS[@]}")"
if [ -n "$dirty_tracked" ] || [ -n "$dirty_inputs" ]; then
  echo "deploy.sh: refusing to deploy a tree that differs from its commit:" >&2
  printf '%s\n%s\n' "$dirty_tracked" "$dirty_inputs" | sed '/^$/d' | sort -u | sed 's/^/  /' >&2
  exit 1
fi

# --- the host contract, read in every mode -------------------------------
# A directory absent, owned by another user, or with a wider mode means
# household-it's role has not converged this host, and every later step
# would either fail or paper over that. So a miss stops the run here,
# --check included, before the build and before the first remote write.
# stat runs under sudo -n because a 0700 leaf's parent may not be
# searchable by the ssh user. A host the ssh cannot reach stops the run
# too: the contract cannot be read.
echo "== host contract (household-it roles/dubplate-host) =="
if ! remote_reachable; then
  echo "deploy.sh: can't reach $HOST over ssh to read the host contract; nothing was written." >&2
  exit 1
fi
contract_misses=()
for dir in "${HOST_CONTRACT_DIRS[@]}"; do
  case "$dir" in
  */auth | */store) want_mode=700 ;;
  *) want_mode="" ;;
  esac
  # shellcheck disable=SC2029
  got="$(ssh -o BatchMode=yes "${SSH_OPTS[@]}" "$HOST" "sudo -n stat -c '%U %a' $dir" 2>/dev/null || true)"
  read -r got_owner got_mode <<<"$got"
  if [ -z "$got" ]; then
    contract_misses+=("$dir: absent, or unreadable through sudo -n")
  elif [ "$got_owner" != music ]; then
    contract_misses+=("$dir: owned by $got_owner, want music")
  elif [ -n "$want_mode" ] && [ "$got_mode" != "$want_mode" ]; then
    contract_misses+=("$dir: mode $got_mode, want $want_mode")
  else
    echo "  $dir: $got"
  fi
done
if [ "${#contract_misses[@]}" -gt 0 ]; then
  echo "deploy.sh: $HOST does not hold the directories household-it's roles/dubplate-host lays down; converge that role, then rerun. Nothing was written:" >&2
  printf '  %s\n' "${contract_misses[@]}" >&2
  exit 1
fi

# The stamp pairs the human-facing version (`git describe`) with the exact
# commit the box's Go matcher runs (`git rev-parse HEAD`, independent of
# tags). main.go's matcherCommit stays "dev" on any build that skips these
# -X flags, so a bare `go build` or `make build-linux` outside this script
# never reaches the box stamped.
DUBPLATE_STAMP_VERSION="$(git -C "$REPO_ROOT" describe --tags --always)"
DUBPLATE_STAMP_MATCHER_COMMIT="$(git -C "$REPO_ROOT" rev-parse HEAD)"

# `vite build` alone: `make web` would run the gates a second time. Nothing
# Node ships to the box.
#
# This shell has sourced ~/.local/secrets above, and Vite, its plugins,
# and npm all run third-party code that can read the environment it
# inherits. So every local build runs under BUILD_ENV, which hands the
# child PATH and HOME and nothing else: npm and Go find their caches
# under HOME, and no workstation token or rendered secret reaches them.
# --ignore-scripts keeps npm from running any package's install script
# (npm's config docs: "npm does not run scripts specified in package.json
# files"); the lockfile's only one belongs to fsevents, which is
# macOS-only. `npm run build` still runs the build script it names.
BUILD_ENV=(env -i "PATH=$PATH" "HOME=$HOME")
echo "== local build: npm ci --ignore-scripts --prefix web =="
"${BUILD_ENV[@]}" npm ci --ignore-scripts --prefix "$REPO_ROOT/web"
echo "== local build: npm run build --prefix web =="
"${BUILD_ENV[@]}" npm run build --prefix "$REPO_ROOT/web"
echo "== local build: make build-linux =="
"${BUILD_ENV[@]}" make -C "$REPO_ROOT" build-linux LDFLAGS="-X main.version=$DUBPLATE_STAMP_VERSION -X main.matcherCommit=$DUBPLATE_STAMP_MATCHER_COMMIT"
DUBPLATE_SERVER_BINARY="$REPO_ROOT/dubplate-server-linux-amd64"

# Every rsync below writes as root on the box through --rsync-path, sets
# root:root on what it writes whatever the workstation's owner, and
# compares content by checksum, since a fresh build's size and mtime say
# nothing about whether the box's copy differs.

# --- units -> /etc/systemd/system ---------------------------------------
echo "== units (${UNIT_FILES[*]}) -> $HOST:/etc/systemd/system =="
if $check_only; then
  rsync -avzn --checksum --chown=root:root --rsync-path='sudo -n rsync' -e "$RSYNC_SSH" "${UNIT_FILES[@]/#/$REPO_ROOT/systemd/}" "$HOST:/etc/systemd/system/" || true
else
  rsync -avz --checksum --chown=root:root --rsync-path='sudo -n rsync' -e "$RSYNC_SSH" "${UNIT_FILES[@]/#/$REPO_ROOT/systemd/}" "$HOST:/etc/systemd/system/"
fi

# --- /var/lib/dubplate (DUBPLATE_STATE_DIR) -------------------------------
# The state directory every leaf below sits in. household-it's role creates
# it with this shape, so on orpheus this line changes nothing; it stays so
# the leaves below always have their parent.
DUBPLATE_LIB_DIR="/var/lib/dubplate"
echo "== $DUBPLATE_LIB_DIR =="
run_remote "install -d -o music -g music -m 0755 $DUBPLATE_LIB_DIR"

# --- the leaves deploy.sh creates ----------------------------------------
# DUBPLATE_SERVER_LEAVES names every leaf under $DUBPLATE_LIB_DIR that the
# serve unit is granted in ReadWritePaths= and this script creates; the
# auth and store leaves are granted too, but they are the host contract's
# and are only read above. scripts/check.sh holds the array, the contract,
# the units, and the env template in agreement. Each leaf must exist before
# its unit starts, or the unit fails outright with "Failed to set up mount
# namespacing" under ProtectSystem=strict; nothing inside the process gets
# a chance to mkdir it:
#   pictures  the stored covers; serve can't create it inside the sandbox
#             and refuses to start without it
#   tokens    the picture sources' tokens, one 0600 file a source, written
#             from the admin page; never backed up
# 0700 keeps both private to music.
DUBPLATE_SERVER_LEAVES=(pictures tokens)
for leaf in "${DUBPLATE_SERVER_LEAVES[@]}"; do
  echo "== $DUBPLATE_LIB_DIR/$leaf =="
  run_remote "install -d -o music -g music -m 0700 $DUBPLATE_LIB_DIR/$leaf"
done

# --- /var/lib/dubplate/unidecode (the table install's one grant) --------
# dubplate-server-unidecode.service is granted this leaf alone, so the verb
# can write its table and nothing else under $DUBPLATE_LIB_DIR: the auth
# dir and the member store sit beside it. A granted path must exist before
# the unit starts (the same namespace failure as the leaves above), so it is
# created here. 0755 and music's ownership are what the verb's leaf check
# requires of an existing leaf (leafPerm and checkOwner in
# internal/unidecode/install.go), and on a box whose leaf already has that
# shape this line changes nothing.
DUBPLATE_UNIDECODE_DIR="$DUBPLATE_LIB_DIR/unidecode"
echo "== $DUBPLATE_UNIDECODE_DIR =="
run_remote "install -d -o music -g music -m 0755 $DUBPLATE_UNIDECODE_DIR"

# --- dubplate-server binary -> /usr/local/bin/dubplate-server.new -------
# The cross-compiled, stamped binary is built above, before the first
# remote write, in both modes: it only writes the gitignored local file, and
# having it is what lets --check's rsync -n report a real diff instead of
# guessing from a stale local copy.
DUBPLATE_SERVER_STAGED="/usr/local/bin/dubplate-server.new"
echo "== dubplate-server binary -> $HOST:$DUBPLATE_SERVER_STAGED =="
if $check_only; then
  # Named against the LIVE path, not the staged one: rsync -n against a
  # path that never exists on the box (.new is removed by the mv below on
  # every completed deploy) always reports a full transfer, which would
  # make --check claim a change on every run regardless of whether the
  # binary actually differs. Diffing the live path is the meaningful
  # comparison.
  rsync -avzn --checksum --chown=root:root --rsync-path='sudo -n rsync' -e "$RSYNC_SSH" "$DUBPLATE_SERVER_BINARY" "$HOST:/usr/local/bin/dubplate-server" || true
else
  rsync -avz --checksum --chown=root:root --rsync-path='sudo -n rsync' -e "$RSYNC_SSH" "$DUBPLATE_SERVER_BINARY" "$HOST:$DUBPLATE_SERVER_STAGED"
  run_remote "chmod 0755 $DUBPLATE_SERVER_STAGED"
fi

# Smoke test: a binary that rsynced and chmodded fine can still fail to
# execute (wrong GOARCH, a missing dynamic dependency the box lacks). The
# remote command string runs under sh with no `set -e`, so
# `output="$(...)"` alone would swallow a non-zero exit from the binary
# and fall through to the empty-commit branch below with the wrong
# diagnosis; the exec is therefore tested explicitly first, aborting the
# whole deploy with its own message rather than leaving a broken binary
# in place. Once the exec is known good, the assertion extends that abort
# to a binary that executes fine but never got stamped: it prints both
# "version" rows for the operator, then exits nonzero when matcher-commit
# is empty or "dev" (main.go's own workstation default).
echo "== smoke test: dubplate-server version =="
# Runs against the staged binary, not the live one, so a bad artifact is
# caught before it is ever swapped in.
# shellcheck disable=SC2016
smoke_cmd='if ! output="$(/usr/local/bin/dubplate-server version)"; then echo "dubplate-server version failed to execute" >&2; exit 1; fi; printf "%s\n" "$output"; commit=$(printf "%s\n" "$output" | awk "/^matcher-commit/{print \$2}"); if [ -z "$commit" ] || [ "$commit" = "dev" ]; then echo "matcher-commit is dev or empty; aborting deploy" >&2; exit 1; fi'
run_remote "${smoke_cmd/\/usr\/local\/bin\/dubplate-server/$DUBPLATE_SERVER_STAGED}"

# --- /etc/dubplate/server.env --------------------------------------------
# Not a file copy: this content is assembled in memory from secrets and
# literals and must never touch local disk (see the usage note at the top
# of this file).

# install_env_step REMOTE_PATH LINES_ARRAY_NAME
# Shared check/report/install shape for one rendered env array. --check
# probes reachability, then diffs the rendered lines against REMOTE_PATH's
# live content, read as root, without ever printing content itself (it's
# secrets). Apply mode pipes the rendered lines straight into install(1)
# over stdin, as root -- no staged copy on the box at all, and -D creates
# the parent directory (/etc/dubplate) on the box's first deploy; install
# itself no-ops that part on every later run.
install_env_step() {
  local remote_path="$1" lines_name="$2"
  local -n lines_ref="$lines_name"
  echo "== $remote_path (${#lines_ref[@]} variables) =="
  if $check_only; then
    if remote_reachable; then
      # shellcheck disable=SC2029
      if diff -q <(printf '%s\n' "${lines_ref[@]}") \
        <(ssh "${SSH_OPTS[@]}" "$HOST" "sudo -n cat $remote_path 2>/dev/null") >/dev/null 2>&1; then
        echo "  no changes (contents match; diff not shown, it's secrets)"
      else
        echo "  would change (contents differ; diff not shown, it's secrets)"
      fi
    else
      echo "  can't reach $HOST to diff; would write ${#lines_ref[@]} variables"
    fi
  else
    # shellcheck disable=SC2029
    printf '%s\n' "${lines_ref[@]}" | ssh "${SSH_OPTS[@]}" "$HOST" \
      "sudo -n install -D -m 600 -o root -g root /dev/stdin $remote_path"
  fi
}

# 0600 root:root: systemd reads EnvironmentFile= as PID 1 before dropping
# privileges, so this mode and ownership are not a default to widen once
# dubplate-server itself runs as a lower-privilege user.
install_env_step "$REMOTE_SERVER_ENV" server_env_lines

# --- keep the live binary, then swap -------------------------------------
# The live binary is copied aside before the swap, so a new binary whose
# table install fails below can be put back. .kept is this script's own
# name: the runbook's .prev copies are the operator's, and a completed
# deploy must never delete them. A box with no live binary yet (the first
# deploy) has nothing to keep.
DUBPLATE_SERVER_KEPT="/usr/local/bin/dubplate-server.kept"
echo "== keep /usr/local/bin/dubplate-server as $DUBPLATE_SERVER_KEPT =="
run_remote "test ! -e /usr/local/bin/dubplate-server || cp -p /usr/local/bin/dubplate-server $DUBPLATE_SERVER_KEPT"

# A rename on one filesystem: a process starting mid-mv sees either the old
# binary or the new one, never a partial file.
echo "== swap $DUBPLATE_SERVER_STAGED -> /usr/local/bin/dubplate-server =="
run_remote "mv -f $DUBPLATE_SERVER_STAGED /usr/local/bin/dubplate-server"

# --- systemd reload --------------------------------------------------
# Picks up the unit files rsynced above, the table install's unit among
# them, before that unit starts below.
echo "== systemd daemon-reload =="
run_remote "systemctl daemon-reload"

# --- the new binary installs its transliteration table -------------------
# The oneshot unit runs the live binary, now the new one, under the serve
# unit's hardening with a grant of the unidecode leaf alone. systemctl
# start waits for a oneshot unit and fails when its ExecStart fails (PyPI
# unreachable, a checksum refusal, a sandbox error). Then the kept binary
# is copied back over the live path and the deploy stops: the serve unit
# keeps the binary that already has its table. cp -p rewrites the live
# file in place, which is safe because nothing runs the new binary once
# the oneshot unit has exited. No reload follows, since no unit file
# changed. On a first deploy there is no kept copy, and the new binary
# stays with no table until a rerun installs one.
echo "== systemctl start dubplate-server-unidecode.service =="
if ! run_remote "systemctl start dubplate-server-unidecode.service"; then
  run_remote "test ! -e /usr/local/bin/dubplate-server.kept || cp -p /usr/local/bin/dubplate-server.kept /usr/local/bin/dubplate-server"
  echo "deploy.sh: the table install failed, so the previous binary is live again; read journalctl -u dubplate-server-unidecode.service on the box." >&2
  exit 1
fi
run_remote "rm -f $DUBPLATE_SERVER_KEPT"

echo "dubplate deploy: done."
