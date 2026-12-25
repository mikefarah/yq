#!/bin/bash
# Pins the images used by the yq GitHub Action.
# Usage: ./scripts/pin-action-digests.sh <mikefarah/yq:4 digest> [<mikefarah/yq:4-githubaction digest>]
set -euo pipefail

cd "$(dirname "$0")/.."

# pin <file> <image> <digest>
pin() {
  if [[ ! $3 =~ ^sha256:[a-f0-9]{64}$ ]]; then
    echo "'$3' is not a valid digest for $2" >&2
    exit 1
  fi
  sed -E "s|$2@sha256:[a-f0-9]{64}|$2@$3|" "$1" > "$1.tmp" && cat "$1.tmp" > "$1" && rm "$1.tmp"
  if ! grep -qF "$2@$3" "$1"; then
    echo "Could not find a pinned $2 image in $1" >&2
    exit 1
  fi
}

pin github-action/Dockerfile mikefarah/yq:4 "${1:-}"
if [ $# -gt 1 ]; then
  pin action.yml mikefarah/yq:4-githubaction "$2"
fi
