#!/usr/bin/env bash
set -euo pipefail
# check-state-dir.sh: the state-dir agreement leg of the repo gate, run by
# check.sh's full form and runnable alone from any directory in a few
# seconds. Exits nonzero when any copy of the state tree disagrees.
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

# DUBPLATE_STATE_DIR (env/dubplate-server.env.template), each
# dubplate-server unit's ReadWritePaths= entries, and deploy.sh's
# DUBPLATE_LIB_DIR, DUBPLATE_SERVER_LEAVES, and HOST_CONTRACT_DIRS are
# copies of one tree with nothing but this leg holding them together: an
# edit to one alone gives a unit that fails at start with "Failed to set up
# mount namespacing" (a directory nobody creates or checks) or at first
# write with EROFS under ProtectSystem=strict (see the derivation comments
# above ReadWritePaths= in the units).
#
# Every read of deploy.sh goes through deploy_code, its lines with comment
# lines removed, so a commented-out step never counts as present.
deploy_code="$(grep -v '^[[:space:]]*#' scripts/deploy.sh)"
template_state_dir="$(sed -n 's/^DUBPLATE_STATE_DIR=//p' env/dubplate-server.env.template)"
deploy_lib_dir="$(sed -n 's/^DUBPLATE_LIB_DIR="\(.*\)"$/\1/p' <<<"$deploy_code")"
leaves_line="$(sed -n 's/^DUBPLATE_SERVER_LEAVES=(\(.*\))$/\1/p' <<<"$deploy_code")"
read -r -a server_leaves <<<"$leaves_line"
# HOST_CONTRACT_DIRS is a multi-line array, one directory a line.
mapfile -t contract_dirs < <(awk '/^HOST_CONTRACT_DIRS=\($/ {on=1; next} on && /^\)$/ {exit} on {print $1}' <<<"$deploy_code")
# The serve unit's one second grant class: the music volume's directory,
# admitted only when it is the common parent of the template's staging and
# library rows (one mount keeps rename(2) from failing with EXDEV between
# them). An empty music_parent matches no entry, so a template whose two
# rows do not share a parent admits no grant at all.
template_staging="$(sed -n 's/^DUBPLATE_STAGING_DIR=//p' env/dubplate-server.env.template)"
template_library="$(sed -n 's/^DUBPLATE_LIBRARY_ROOT=//p' env/dubplate-server.env.template)"
music_parent=""
if [ -n "$template_staging" ] && [ -n "$template_library" ] &&
  [ "$(dirname "$template_staging")" = "$(dirname "$template_library")" ] &&
  [ "$(dirname "$template_staging")" != "/" ]; then
  music_parent="$(dirname "$template_staging")"
fi
echo "check-state-dir.sh: DUBPLATE_STATE_DIR=$template_state_dir DUBPLATE_LIB_DIR=$deploy_lib_dir DUBPLATE_SERVER_LEAVES=(${server_leaves[*]}) HOST_CONTRACT_DIRS=(${contract_dirs[*]})"
state_ok=true
if [ -z "$music_parent" ]; then
  echo "check-state-dir.sh: state-dir: the template's DUBPLATE_STAGING_DIR ($template_staging) and DUBPLATE_LIBRARY_ROOT ($template_library) are not literals under one common parent directory" >&2
  state_ok=false
fi
if [ -z "$template_state_dir" ] || [ "$deploy_lib_dir" != "$template_state_dir" ]; then
  echo "check-state-dir.sh: state-dir: DUBPLATE_LIB_DIR ($deploy_lib_dir) does not equal the template's DUBPLATE_STATE_DIR ($template_state_dir)" >&2
  state_ok=false
fi
if [ "${#server_leaves[@]}" -eq 0 ]; then
  echo "check-state-dir.sh: state-dir: scripts/deploy.sh has no DUBPLATE_SERVER_LEAVES=(...) line" >&2
  state_ok=false
fi

# The host contract: household-it lays these directories down and deploy.sh
# only reads them, so each one the server needs must be listed, and the
# check that reads them must run.
contract_leaves=()
if [ "${#contract_dirs[@]}" -eq 0 ]; then
  echo "check-state-dir.sh: state-dir: scripts/deploy.sh has no HOST_CONTRACT_DIRS=( ... ) array" >&2
  state_ok=false
fi
for want in "$template_staging" "$template_library" "$template_state_dir/auth" "$template_state_dir/store"; do
  if [[ " ${contract_dirs[*]} " != *" $want "* ]]; then
    echo "check-state-dir.sh: state-dir: HOST_CONTRACT_DIRS in scripts/deploy.sh does not list $want, which household-it's roles/dubplate-host lays down" >&2
    state_ok=false
  fi
done
for dir in "${contract_dirs[@]}"; do
  case "$dir" in
  "$template_state_dir"/*) contract_leaves+=("${dir#"$template_state_dir"/}") ;;
  esac
done
contract_loop="$(awk '/^for [a-z_]+ in "\$\{HOST_CONTRACT_DIRS\[@\]\}"; do$/ {on=1; next} on && /^done$/ {exit} on {print}' <<<"$deploy_code")"
if [ -z "$contract_loop" ]; then
  echo "check-state-dir.sh: state-dir: scripts/deploy.sh has no loop reading \"\${HOST_CONTRACT_DIRS[@]}\" on the host" >&2
  state_ok=false
elif ! grep -qF "stat -c '%U %a'" <<<"$contract_loop"; then
  echo "check-state-dir.sh: state-dir: the HOST_CONTRACT_DIRS loop in scripts/deploy.sh never reads an owner and mode with stat" >&2
  state_ok=false
fi
for leaf in "${server_leaves[@]}"; do
  if [[ " ${contract_leaves[*]} " == *" $leaf "* ]]; then
    echo "check-state-dir.sh: state-dir: DUBPLATE_SERVER_LEAVES names $leaf, which HOST_CONTRACT_DIRS lists; deploy.sh must not create it" >&2
    state_ok=false
  fi
done
for dir in "${contract_dirs[@]}"; do
  if grep -qE "install -d .*$dir( |\"|$)" <<<"$deploy_code"; then
    echo "check-state-dir.sh: state-dir: scripts/deploy.sh creates $dir, which is household-it's to lay down" >&2
    state_ok=false
  fi
done

server_units=()
granted_leaves=()
serve_unit=systemd/dubplate-server-serve.service
unidecode_unit=systemd/dubplate-server-unidecode.service
unidecode_grant="$template_state_dir/unidecode"
serve_has_store=false
serve_has_music=false
for unit in systemd/*.service; do
  if grep -Eq '^ExecStart=/usr/local/bin/dubplate-server( |$)' "$unit"; then
    server_units+=("$unit")
  fi
done
if [ "${#server_units[@]}" -eq 0 ]; then
  echo "check-state-dir.sh: state-dir: no unit under systemd/ has an ExecStart= naming /usr/local/bin/dubplate-server" >&2
  state_ok=false
fi
for unit in "${server_units[@]}"; do
  while read -r -a entries; do
    for entry in "${entries[@]}"; do
      case "$entry" in
        -* | +*)
          echo "check-state-dir.sh: state-dir: $unit: ReadWritePaths= entry $entry carries a prefix (a missing leaf would start and fail at first write)" >&2
          state_ok=false
          continue
          ;;
      esac
      # The table install writes its table and nothing else, so its unit
      # is granted the unidecode leaf alone.
      if [ "$unit" = "$unidecode_unit" ]; then
        if [ "$entry" != "$unidecode_grant" ]; then
          echo "check-state-dir.sh: state-dir: $unit: ReadWritePaths= entry $entry is not $unidecode_grant, the one directory the table install may write" >&2
          state_ok=false
        fi
        continue
      fi
      if [ "$entry" = "$template_state_dir" ]; then
        continue
      fi
      if [ "$unit" = "$serve_unit" ] && [ "$entry" = "$music_parent" ]; then
        serve_has_music=true
        continue
      fi
      leaf="${entry#"$template_state_dir"/}"
      if [ "$leaf" = "$entry" ] || [[ "$leaf" == */* ]] || [ -z "$leaf" ]; then
        echo "check-state-dir.sh: state-dir: $unit: ReadWritePaths= entry $entry is not a leaf directly under $template_state_dir" >&2
        state_ok=false
        continue
      fi
      granted_leaves+=("$leaf")
      if [ "$unit" = "$serve_unit" ] && [ "$leaf" = store ]; then
        serve_has_store=true
      fi
      found=false
      for known in "${server_leaves[@]}" "${contract_leaves[@]}"; do
        if [ "$known" = "$leaf" ]; then
          found=true
        fi
      done
      if ! $found; then
        echo "check-state-dir.sh: state-dir: $unit: ReadWritePaths= leaf $leaf is in neither DUBPLATE_SERVER_LEAVES nor HOST_CONTRACT_DIRS (nobody would create it)" >&2
        state_ok=false
      fi
    done
  done < <(sed -n 's/^ReadWritePaths=//p' "$unit")
done
if [ ! -f "$unidecode_unit" ]; then
  echo "check-state-dir.sh: state-dir: $unidecode_unit is absent; deploy.sh starts it to install the table" >&2
  state_ok=false
elif ! grep -q '^ReadWritePaths=' "$unidecode_unit"; then
  echo "check-state-dir.sh: state-dir: $unidecode_unit is granted nothing in ReadWritePaths=; the table install could not write $unidecode_grant" >&2
  state_ok=false
fi
loop_body="$(awk '/^for [a-z_]+ in "\$\{DUBPLATE_SERVER_LEAVES\[@\]\}"; do$/ {on=1; next} on && /^done$/ {exit} on {print}' <<<"$deploy_code")"
if [ -z "$loop_body" ]; then
  echo "check-state-dir.sh: state-dir: scripts/deploy.sh has no loop iterating \"\${DUBPLATE_SERVER_LEAVES[@]}\"" >&2
  state_ok=false
elif ! grep -q 'install -d' <<<"$loop_body"; then
  echo "check-state-dir.sh: state-dir: the DUBPLATE_SERVER_LEAVES loop in scripts/deploy.sh never runs install -d" >&2
  state_ok=false
fi
if ! grep -qF "run_remote \"install -d -o music -g music -m 0755 \$DUBPLATE_LIB_DIR\"" <<<"$deploy_code"; then
  echo "check-state-dir.sh: state-dir: scripts/deploy.sh has no pre-create line for \$DUBPLATE_LIB_DIR" >&2
  state_ok=false
fi
if ! grep -qF "DUBPLATE_UNIDECODE_DIR=\"\$DUBPLATE_LIB_DIR/unidecode\"" <<<"$deploy_code" ||
  ! grep -qF "run_remote \"install -d -o music -g music -m 0755 \$DUBPLATE_UNIDECODE_DIR\"" <<<"$deploy_code"; then
  echo "check-state-dir.sh: state-dir: scripts/deploy.sh has no pre-create line for $unidecode_grant" >&2
  state_ok=false
fi
# The reverse of the unit-to-array check above: a leaf the array pre-creates
# that no dubplate-server unit is granted is a stale entry (a renamed or
# retired leaf deploy.sh would keep creating).
for known in "${server_leaves[@]}"; do
  granted=false
  for leaf in "${granted_leaves[@]}"; do
    if [ "$known" = "$leaf" ]; then
      granted=true
    fi
  done
  if ! $granted; then
    echo "check-state-dir.sh: state-dir: DUBPLATE_SERVER_LEAVES names $known, which no dubplate-server unit is granted in ReadWritePaths=" >&2
    state_ok=false
  fi
done
# The serve unit opens the member and settings store, so it must be granted
# that leaf; without it the first write fails with EROFS.
if ! $serve_has_store; then
  echo "check-state-dir.sh: state-dir: $serve_unit is granted no store leaf under $template_state_dir in ReadWritePaths=" >&2
  state_ok=false
fi
# The grant is what lets staging and the library root share one mount.
if [ -n "$music_parent" ] && ! $serve_has_music; then
  echo "check-state-dir.sh: state-dir: $serve_unit is not granted $music_parent (the common parent of staging and the library root) in ReadWritePaths=" >&2
  state_ok=false
fi
if ! $state_ok; then
  exit 1
fi
echo "check-state-dir.sh: state-dir agreement holds."
