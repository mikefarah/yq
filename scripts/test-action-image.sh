#!/bin/bash
# Runs a GitHub Action image the way GitHub does, and checks what it outputs.
# Usage: ./scripts/test-action-image.sh <image> <yq version, e.g. 4.53.3>
set -euo pipefail

image=$1
version=$2

dir=$(mktemp -d)
printf 'a:\n  b: cat\n' > "$dir/test.yml"

# expect <expected result> <cmd>
expect() {
  local actual
  : > "$dir/output"
  docker run --rm -v "$dir:/github/workspace" -w /github/workspace \
    -e GITHUB_OUTPUT=/github/workspace/output "$image" "$2" > /dev/null
  # result<<delimiter, the result, delimiter
  actual=$(sed '1d;$d' "$dir/output")
  if [ "$actual" != "$1" ]; then
    echo "::error::'$2' gave '$actual' instead of '$1'"
    exit 1
  fi
  echo "ok: $2"
}

expect "yq (https://github.com/mikefarah/yq/) version v$version" "yq --version"
expect cat "yq '.a.b' test.yml"
expect "" "yq -i '.a.b = \"dog\"' test.yml"
expect dog "yq '.a.b' test.yml"
