#!/bin/bash
# Checks that a published yq image is the latest release, before the GitHub Action uses it.
# Prints version=... and digest=... for $GITHUB_OUTPUT
# Usage: ./scripts/check-release-image.sh [digest]   (default: the latest release's image)
# Needs GH_TOKEN
set -euo pipefail

image=mikefarah/yq

fail() {
  echo "::error::$1" >&2
  exit 1
}

digest_of() {
  docker buildx imagetools inspect "$1" --format '{{printf "%s" .Manifest.Digest}}'
}

latest=$(gh release view --json tagName --jq .tagName)
version=${latest#v}
[[ $version =~ ^4\.[0-9]+\.[0-9]+$ ]] || fail "Unexpected latest release '$latest'"

# Use the release's own tag, as yq:4 can also be a build of a branch
dockerHub=$(digest_of "docker.io/$image:$version")
digest=${1:-$dockerHub}
[ "$digest" == "$dockerHub" ] || fail "$digest is not the image of the latest release, $latest"

# Both registries get the same image, so a difference means that one was changed
[ "$digest" == "$(digest_of "ghcr.io/$image:$version")" ] ||
  fail "$image:$version is different on Docker Hub and ghcr.io"

actual=$(docker run --rm "$image@$digest" --version)
[ "$actual" == "yq (https://github.com/mikefarah/yq/) version $latest" ] ||
  fail "$image@$digest reports '$actual' instead of $latest"

echo "version=$version"
echo "digest=$digest"
