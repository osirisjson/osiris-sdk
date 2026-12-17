#!/usr/bin/env bash
# Compare @osirisjson/cli 0.1.0 and OSIRIS JSON SDK on the same files.
# Exit 0 means matching results, including matching validation failures.
# Exit 1 means different results.
# Exit 2 means the comparison was incomplete.
set -euo pipefail

if (( $# < 3 )); then
  echo "Usage: $0 <npm-cli> <sdk-cli> <file> [file ...]" >&2
  exit 2
fi
legacy=$1
sdk=$2
shift 2
if [[ ! -x "$legacy" || ! -x "$sdk" || "$legacy" -ef "$sdk" ]]; then
  echo "Supply paths to two different executable files." >&2
  exit 2
fi

# Keep one pair of reports per file, including files with identical
# basenames.
results=$(mktemp -d "${TMPDIR:-/tmp}/osiris-compare.XXXXXXXX") || exit 2
echo "Results in $results"
result=0

record_result() {
  local bin=$1 file=$2 prefix=$3 rc=0
  "$bin" validate --profile default --format json "$file" > "$prefix.json" || rc=$?
  printf '%s\n' "$rc" > "$prefix.exit" || exit 2

  # Treat a missing or inconsistent result as a tool failure.
  # The legacy CLI uses "/" for the root and names the pointer and level
  # differently.
  if ! jq -ecs --argjson rc "$rc" '
    if length != 1 then error("expected one result per input") else .[0] end
    | if ($rc == 0 and .status == "success" and .valid == true)
      or ($rc == 1 and .status == "validation_error" and .valid == false)
      or ($rc == 2 and (.status == "operational_error" or .status == "incomplete"))
      then . else error("unexpected result or exit status") end
    | if (.counts | type) != "object" or
         ($rc != 2 and (.diagnostics | type) != "array")
      then error("incomplete result envelope") else . end
    | {exit: $rc, status, valid, counts, kind: .operationalError.kind,
       diagnostics: ([.diagnostics[]? |
         [.code, .severity, (.level // .stage),
          (if has("pointer") then .pointer elif .path == "/" then "" else .path end)]
       ] | sort)}
  ' "$prefix.json" > "$prefix.normalized.json"; then
    echo "Could not read the result from $bin for $file" >&2
    exit 2
  fi
  if (( rc == 2 )); then
    echo "No verdict from $bin for $file" >&2
    result=2
  fi
}

n=0
for file in "$@"; do
  if [[ ! -f "$file" ]]; then
    echo "Expected a file at $file" >&2
    exit 2
  fi
  if [[ "$file" == -* ]]; then file="./$file"; fi
  n=$((n + 1))
  dir="$results/$n"
  mkdir "$dir" || exit 2
  printf '%s\n' "$file" > "$dir/input.txt" || exit 2
  record_result "$legacy" "$file" "$dir/legacy"
  record_result "$sdk" "$file" "$dir/sdk"
  rc=0
  cmp -s "$dir/legacy.normalized.json" "$dir/sdk.normalized.json" || rc=$?
  if (( rc == 0 )); then continue; fi
  if (( rc > 1 )); then exit 2; fi
  echo "Differs: $file (see $dir)"
  if (( result == 0 )); then result=1; fi
done
exit "$result"
