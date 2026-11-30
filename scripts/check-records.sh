#!/usr/bin/env bash
set -euo pipefail
# check-records.sh: the decision record leg of the repo gate, run by every
# form of check.sh and runnable alone. It reads each record in a folder,
# docs/decisions by default, prints one line for each record that fails,
# and exits 1 when any does, or when the folder holds no record.
#
# Every record needs a status: Proposed, Accepted, Deprecated, or
# "Superseded by" one or more numbers ("0035", "0035 and 0036", or
# "0035, 0036, and 0037"), each naming a record in the folder. An accepted
# or proposed record also takes the form record 0024 sets:
#
#   - the headings Status, Context, Decision, and Consequences, in that
#     order and no other;
#   - at most 200 words in the file, by wc -w;
#   - "The plainest option" under Context, and "Holding it costs" and
#     "Undoing it" under Consequences;
#   - every record it cites is accepted, or names it as a successor.
#
# A section is read with its lines joined, so a phrase may break across
# lines. A superseded or deprecated record is history and takes only the
# status checks.

if [ "$#" -gt 1 ]; then
  echo "usage: check-records.sh [dir]" >&2
  exit 2
fi
if [ "$#" -eq 1 ]; then
  dir="${1%/}"
else
  cd "$(dirname "${BASH_SOURCE[0]}")/.."
  dir=docs/decisions
fi

shopt -s nullglob
records=("$dir"/*.md)
shopt -u nullglob
if [ "${#records[@]}" -eq 0 ]; then
  echo "check-records.sh: $dir holds no record." >&2
  echo "check-records.sh: 0 records checked, 1 problems."
  exit 1
fi

# The status is the first non-blank line after the "## Status" heading.
declare -A status_of
for record in "${records[@]}"; do
  name="${record##*/}"
  status_of["${name:0:4}"]="$(awk '
    found && NF { print; exit }
    /^## Status[[:space:]]*$/ { found = 1 }
  ' "$record")"
done

superseded_re='^Superseded by [0-9]{4}((,| and|, and) [0-9]{4})*$'
cite_re='[Rr]ecords? [0-9]{4}((,| and|, and) [0-9]{4})*'
problems=0
for record in "${records[@]}"; do
  name="${record##*/}"
  number="${name:0:4}"
  status="${status_of[$number]}"
  errs=()
  [[ "$name" =~ ^[0-9]{4}-.+\.md$ ]] || errs+=("its name is not NNNN-<title>.md")
  same=("$dir/$number"-*.md)
  if [ "${#same[@]}" -gt 1 ]; then
    errs+=("another record shares the number $number")
  fi
  form=false
  case "$status" in
  Proposed | Accepted) form=true ;;
  Deprecated) ;;
  "") errs+=("no status under a \"## Status\" heading") ;;
  *)
    if [[ "$status" =~ $superseded_re ]]; then
      while read -r successor; do
        [ -n "${status_of[$successor]+set}" ] ||
          errs+=("superseded by $successor, which is not in $dir")
      done < <(grep -oE '[0-9]{4}' <<<"$status")
    else
      errs+=("status \"$status\" is not Proposed, Accepted, Deprecated, or Superseded by NNNN")
    fi
    ;;
  esac

  if [ "$form" = true ]; then
    # One line per field: the headings in order, then each section's
    # text with its lines joined and its spacing collapsed.
    fields="$(awk '
      /^## / { s = $0; sub(/^## /, "", s); sub(/[[:space:]]+$/, "", s); h = h "|" s; next }
      /^# / { next }
      { text[s] = text[s] " " $0 }
      END {
        print substr(h, 2)
        for (k in text) { t = text[k]; gsub(/[[:space:]]+/, " ", t); all = all t }
        t = text["Context"]; gsub(/[[:space:]]+/, " ", t); print t
        t = text["Consequences"]; gsub(/[[:space:]]+/, " ", t); print t
        print all
      }
    ' "$record")"
    headings="$(sed -n 1p <<<"$fields")"
    context="$(sed -n 2p <<<"$fields")"
    consequences="$(sed -n 3p <<<"$fields")"
    body="$(sed -n 4p <<<"$fields")"
    [ "$headings" = "Status|Context|Decision|Consequences" ] ||
      errs+=("its headings are \"$headings\", not Status, Context, Decision, Consequences")
    words="$(wc -w <"$record")"
    [ "$words" -le 200 ] || errs+=("$words words, over the 200-word limit")
    [[ "$context" == *"The plainest option"* ]] || errs+=("no \"The plainest option\" under Context")
    [[ "$consequences" == *"Holding it costs"* ]] || errs+=("no \"Holding it costs\" under Consequences")
    [[ "$consequences" == *"Undoing it"* ]] || errs+=("no \"Undoing it\" under Consequences")
    while read -r cited; do
      [ "$cited" = "$number" ] && continue
      cited_status="${status_of[$cited]-}"
      if [ -z "${status_of[$cited]+set}" ]; then
        errs+=("cites record $cited, which is not in $dir")
      elif [ "$cited_status" != Accepted ] &&
        ! { [[ "$cited_status" =~ $superseded_re ]] && grep -qw "$number" <<<"$cited_status"; }; then
        errs+=("cites record $cited, which is \"$cited_status\"")
      fi
    done < <(grep -oE "$cite_re" <<<"$body" | grep -oE '[0-9]{4}' | sort -u)
  fi

  if [ "${#errs[@]}" -gt 0 ]; then
    problems=$((problems + 1))
    joined="$(printf '%s; ' "${errs[@]}")"
    echo "check-records.sh: $record: ${joined%; }." >&2
  fi
done

echo "check-records.sh: ${#records[@]} records checked, $problems problems."
[ "$problems" -eq 0 ]
