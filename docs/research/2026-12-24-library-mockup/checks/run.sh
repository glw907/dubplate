#!/usr/bin/env bash
# Runs the mockup's checks in Chromium, Firefox, and WebKit against its own copy of the server.
# Usage: checks/run.sh [suite ...], e.g. checks/run.sh r2test s3test. With no name it runs them all, one at a time.
# Firefox and WebKit run in Playwright's container image, at the version web/ installs, so podman is needed.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
web=$(cd "$here/../../../../web" && pwd)
version=$(node -p "require('$web/node_modules/playwright/package.json').version")
image=mcr.microsoft.com/playwright:v$version-noble
port=${PORT:-8755}
work=$(mktemp -d)
mkdir "$work/chromium" "$work/firefox" "$work/webkit"
mkdir "$work"/{chromium,firefox,webkit}/captures
# Songs play in some checks, and the container has no sound device: without a silent one, WebKit hangs.
printf 'pcm.!default { type null }\nctl.!default { type null }\n' >"$work/asound.conf"
python3 -I "$here/../serve.py" "$port" &
server=$!
trap 'kill "$server"; rm -rf "$work"' EXIT
sleep 1

export BASE=http://127.0.0.1:$port/
bad=0

in_container() {
  podman run --rm --network=host --ipc=host --security-opt label=disable \
    -v "$here:/checks:ro" -v "$work/$2:/work" -v "$work/asound.conf:/etc/asound.conf:ro" \
    -v "$web/node_modules:/n/node_modules:ro" -v "$web/package.json:/n/package.json:ro" \
    -e PWDIR=/n/package.json -e BASE="$BASE" -w /work "$image" timeout 200 node "/checks/$1.mjs" "$2"
}

report() {
  echo "$1 in $2, exit $3:"
  grep -v '^ok' "$work/$2.log" | cut -c1-300 | tail -20
  if [ "$3" -ne 0 ]; then bad=1; fi
}

if [ $# -eq 0 ]; then set -- test ltest ntest ptest rtest r2test s3test flow flows2; fi
for suite in "$@"; do
  (cd "$work/chromium" && timeout 200 node "$here/$suite.mjs" chromium) >"$work/chromium.log" 2>&1 &
  pids=("$!")
  engines=(chromium)
  if [ "$suite" != flow ]; then
    for engine in firefox webkit; do
      in_container "$suite" "$engine" >"$work/$engine.log" 2>&1 &
      pids+=("$!")
      engines+=("$engine")
    done
  fi
  for i in "${!pids[@]}"; do
    wait "${pids[$i]}"
    report "$suite" "${engines[$i]}" "$?"
  done
done
exit "$bad"
