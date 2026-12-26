#!/bin/bash
# Moves the yq GitHub Action to newly published images: pins them on master, then moves the
# v4 tag to that commit. Safe to run again.
# Run by the "Release Docker GitHub Action" workflow, on a full checkout of master.
# Needs VERSION, YQ_DIGEST, ACTION_DIGEST and GH_TOKEN
set -euo pipefail

cd "$(dirname "$0")/.."

files=(action.yml github-action/Dockerfile)

# don't take the action backwards, or to something that isn't released
latest=$(gh release view --json tagName --jq .tagName)
if [ "$latest" != "v$VERSION" ]; then
  echo "::error::The new image has yq $VERSION, but the latest release is $latest. Not updating the action"
  exit 1
fi

git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"

commit=""
for attempt in 1 2 3; do
  git fetch --quiet origin master
  git switch --quiet --detach --discard-changes FETCH_HEAD
  ./scripts/pin-action-digests.sh "$YQ_DIGEST" "$ACTION_DIGEST"

  if git diff --quiet -- "${files[@]}"; then
    echo "master already pins these images"
    commit=$(git log -1 --format=%H -- "${files[@]}")
    break
  fi

  git commit --quiet -m "Update the GitHub Action to yq $VERSION" -- "${files[@]}"
  if git push --quiet origin HEAD:refs/heads/master; then
    commit=$(git rev-parse HEAD)
    echo "Pinned the new images on master in $commit"
    break
  fi
  echo "Attempt $attempt to push to master failed, perhaps because it has just changed"
done
if [ -z "$commit" ]; then
  echo "::error::Could not push the new digests to master"
  exit 1
fi

git fetch --quiet --force origin refs/tags/v4:refs/tags/v4
if git diff --quiet v4 "$commit" -- action.yml; then
  echo "v4 already uses this image"
  exit 0
fi
git tag --force --annotate v4 -m "releasing v$VERSION" "$commit"
if ! git push --quiet --force origin refs/tags/v4; then
  echo "::error::Could not move v4. Run: git fetch origin master && git tag -f v4 -m 'releasing v$VERSION' $commit && git push -f origin v4"
  exit 1
fi
echo "Moved v4 to $commit"
