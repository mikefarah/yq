#!/bin/bash
# Checks that the pushed master commit is ready to release, then tags it locally.
# Never pushes: pushing the tag is what starts the release, and is left to you.
set -euo pipefail

fail() {
  echo "Not tagging: $1" >&2
  exit 1
}

version=${1:-}
if [[ ! $version =~ ^v4\.[0-9][0-9]\.[0-9][0-9]?$ ]]; then
  echo "Please specify a valid version (e.g. v4.53.3)" >&2
  exit 1
fi

cd "$(dirname "$0")/.."

git diff --quiet HEAD -- || fail "there are uncommitted changes"

git fetch --quiet origin master
head=$(git rev-parse HEAD)
[ "$head" == "$(git rev-parse FETCH_HEAD)" ] || fail "HEAD is not the same commit as master on origin"

if git rev-parse --quiet --verify "refs/tags/$version" > /dev/null; then
  fail "tag $version already exists locally"
fi
remoteTag=$(git ls-remote --tags origin "refs/tags/$version")
[ -z "$remoteTag" ] || fail "tag $version already exists on origin"

grep -qF "Version = \"$version\"" cmd/version.go || fail "cmd/version.go is not at $version"
grep -qF "version: '$version'" snap/snapcraft.yaml || fail "version in snap/snapcraft.yaml is not $version"
grep -qE "^ *source-tag: ${version//./\\.}$" snap/snapcraft.yaml || fail "source-tag in snap/snapcraft.yaml is not $version"
[ "$(head -n 1 release_notes.txt)" == "${version#v}:" ] || fail "release_notes.txt does not start with ${version#v}:"

build=$(gh run list --workflow go.yml --branch master --commit "$head" --limit 1 \
  --json status,conclusion --jq '.[0] | "\(.status) \(.conclusion)"')
[ "$build" == "completed success" ] || fail "the Build workflow for $head has not passed (${build:-no run found})"

git tag "$version" -m "releasing"

echo "Tagged $head as $version locally. To start the release:"
echo
echo "  git push origin $version"
