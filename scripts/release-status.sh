#!/bin/bash
# Shows which yq version each release channel currently ships. Read-only.
# Usage: ./scripts/release-status.sh [version]   (default: the latest published release)
# Needs gh, docker, curl and a built ./yq
set -uo pipefail

cd "$(dirname "$0")/.."

repo=mikefarah/yq
version=${1:-$(gh release view --repo "$repo" --json tagName --jq .tagName)}
if [[ ! $version =~ ^v4\.[0-9]+\.[0-9]+$ ]]; then
  echo "Could not work out the version to check (got '$version')" >&2
  exit 1
fi
[ -x ./yq ] || { echo "Build yq first: go build -o yq ." >&2; exit 1; }

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

# row <name> <version found>
row() {
  local state=BEHIND
  if [ -z "$2" ] || [ "$2" == "null" ]; then
    printf '%-8s %-41s %s\n' UNKNOWN "$1" "lookup failed"
    return
  elif [ "${2#v}" == "${version#v}" ]; then
    state=ok
  fi
  printf '%-8s %-41s %s\n' "$state" "$1" "$2"
}

# the yq version inside an image, by tag or digest. Reads ghcr.io, which gets the same
# images as Docker Hub, as Docker Hub limits how many anonymous requests you can make
image_version() {
  docker buildx imagetools inspect "ghcr.io/$repo$1" --format '{{json .Image}}' 2> /dev/null |
    ./yq -p json '.["linux/amd64"].config.Labels["org.opencontainers.image.version"]' 2> /dev/null
}

docker_hub_row() {
  local digest
  if digest=$(docker buildx imagetools inspect "docker.io/$repo:$1" --format '{{printf "%s" .Manifest.Digest}}' 2>&1); then
    row "Docker Hub $repo:$1" "$(image_version "@$digest")"
  elif [[ $digest == *"429 Too Many Requests"* ]]; then
    printf '%-8s %-41s %s\n' UNKNOWN "Docker Hub $repo:$1" "rate limited, try again in an hour or use docker login"
  else
    row "Docker Hub $repo:$1" ""
  fi
}

# the yq version inside the image that action.yml pins at a git ref
action_version() {
  local digest
  digest=$(gh api -H 'Accept: application/vnd.github.raw' "repos/$repo/contents/action.yml?ref=$1" 2> /dev/null |
    grep -oE 'sha256:[a-f0-9]{64}' | head -n 1)
  [ -n "$digest" ] && image_version "@$digest"
}

github_release() {
  local state
  if state=$(gh release view "$version" --repo "$repo" --json isDraft,assets \
    --jq '(if .isDraft then "draft" else "published" end) + ", \(.assets | length) assets"' 2> /dev/null); then
    printf '%-8s %-41s %s\n' "$([[ $state == published* ]] && echo ok || echo WAITING)" "GitHub release" "$version $state"
  else
    printf '%-8s %-41s %s\n' WAITING "GitHub release" "$version not found"
  fi
}

snaps() {
  local json channel arch
  json=$(curl -sf --max-time 30 -H 'Snap-Device-Series: 16' \
    'https://api.snapcraft.io/v2/snaps/info/yq?fields=version')
  for channel in latest/edge latest/stable v4/stable; do
    for arch in amd64 arm64 armhf ppc64el s390x; do
      row "snap $channel $arch" "$(channel=$channel arch=$arch ./yq -p json '
        .["channel-map"][] | select(.channel.track + "/" + .channel.risk == strenv(channel)
          and .channel.architecture == strenv(arch)) | .version' <<< "$json" 2> /dev/null)"
    done
  done
}

github_release > "$out/1" &
docker_hub_row 4 > "$out/2" &
row "ghcr.io/$repo:4" "$(image_version ":4")" > "$out/3" &
docker_hub_row 4-githubaction > "$out/4" &
row "action.yml on master" "$(action_version master)" > "$out/5" &
row "action.yml at v4 ($repo@v4)" "$(action_version v4)" > "$out/6" &
row "Homebrew" "$(curl -sf --max-time 30 https://formulae.brew.sh/api/formula/yq.json |
  ./yq -p json '.versions.stable' 2> /dev/null)" > "$out/7" &
snaps > "$out/8" &
wait

echo "Checking against $version"
cat "$out"/*
echo "Docs: last gitbook commit is \"$(gh api "repos/$repo/commits/gitbook" --jq '.commit.message + "\" (" + .commit.author.date + ")"')"
