#!/bin/bash

# Checks that yq and its tests compile with each yq_no* build tag alone, with all
# of them together, with the tag lists in the build-*-yq.sh scripts, and with none.
# This only compiles: it does not run the tests, and it always uses go, not tinygo.

set -o errexit
set -o pipefail

cd "$(dirname "$0")/.."

script_tags() {
  local tags
  tags="$(sed -n 's/.*-tags "\([^"]*\)".*/\1/p' "$1")"
  if [ -z "$tags" ]; then
    echo "Error: no -tags list found in $1" >&2
    return 1
  fi
  echo "$tags"
}

failed=()

check() {
  local name="$1" tags="$2" output
  if output="$(go build -tags "$tags" -o /dev/null . 2>&1 && go vet -tags "$tags" ./... 2>&1)"; then
    echo "ok    $name"
  else
    echo "FAIL  $name"
    echo "$output"
    failed+=("$name")
  fi
}

all_tags="$(grep -rh --include='*.go' '^//go:build ' ./*.go cmd pkg | grep -oE 'yq_no[a-z0-9_]+' | sort -u | tr '\n' ' ')"
if [ -z "$all_tags" ]; then
  echo "Error: no yq_no* build tags found" >&2
  exit 1
fi
small_tags="$(script_tags scripts/build-small-yq.sh)"
tinygo_tags="$(script_tags scripts/build-tinygo-yq.sh)"

check "no tags" ""
for tag in $all_tags; do
  check "$tag" "$tag"
done
check "all tags" "$all_tags"
check "build-small-yq.sh tags" "$small_tags"
check "build-tinygo-yq.sh tags" "$tinygo_tags"

if [ ${#failed[@]} -gt 0 ]; then
  echo
  echo "${#failed[@]} build variation(s) failed:"
  printf '  %s\n' "${failed[@]}"
  exit 1
fi
echo "All build variations compile."
