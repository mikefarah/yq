#!/bin/bash
# Decides which builds of a released snap can go from edge to stable. Architectures are
# independent, so one that failed to build doesn't hold back the others.
# Read-only: it only reads the public store API.
#
# Usage: ./scripts/snap-promotion.sh <version>
#
# Prints lines for $GITHUB_OUTPUT on stdout, and what it found on stderr:
#   state=ready      some architectures have the version on edge, but not yet on stable
#   state=waiting    there's nothing to promote, but some architectures don't have it on edge
#   state=done       it's already on stable everywhere
#   state=newer      stable already has a newer version somewhere, so promoting would go backwards
#   revisions=amd64:123 arm64:124 ...    what to promote
#   missing=s390x ...                    architectures that are on neither edge nor stable
#   tester=amd64:123                     the build to test, on an architecture GitHub has runners for
#
# Set STORE_JSON to a file to use that instead of the store's response.
set -euo pipefail

architectures="amd64 arm64 armhf ppc64el s390x"

version=${1:-}
if [[ ! $version =~ ^v4\.[0-9]+\.[0-9]+$ ]]; then
  echo "Please specify a released version (e.g. v4.53.3)" >&2
  exit 1
fi

if [ -n "${STORE_JSON:-}" ]; then
  store=$(cat "$STORE_JSON")
else
  store=$(curl -sSf --retry 3 --max-time 30 -H 'Snap-Device-Series: 16' \
    'https://api.snapcraft.io/v2/snaps/info/yq?fields=version,revision')
fi

# an error page or a changed format must not look like "nothing on edge yet"
jq -e '."channel-map" | length > 0' <<< "$store" > /dev/null ||
  { echo "Unexpected response from the snap store" >&2; exit 1; }

# lookup <track> <risk> <architecture> <field>
lookup() {
  jq -r --arg track "$1" --arg risk "$2" --arg arch "$3" --arg field "$4" \
    '[."channel-map"[] | select(.channel.track == $track and .channel.risk == $risk
      and .channel.architecture == $arch) | .[$field]] | first // "" | tostring' <<< "$store"
}

# is_newer <version a> <version b>: whether a is newer than b
is_newer() {
  [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -n 1)" == "$1" ]
}

newer=false
revisions=""
missing=""
tester=""
for arch in $architectures; do
  edge=$(lookup latest edge "$arch" version)
  revision=$(lookup latest edge "$arch" revision)
  latest=$(lookup latest stable "$arch" version)
  v4=$(lookup v4 stable "$arch" version)
  echo "$arch: edge ${edge:-none} (revision ${revision:-none}), latest/stable ${latest:-none}, v4/stable ${v4:-none}" >&2

  for stable in "$latest" "$v4"; do
    if [ -n "$stable" ] && is_newer "$stable" "$version"; then
      newer=true
    fi
  done

  onEdge=false
  if [ "$edge" == "$version" ] && [[ $revision =~ ^[0-9]+$ ]]; then
    onEdge=true
    if [ -z "$tester" ] && [[ $arch == amd64 || $arch == arm64 ]]; then
      tester="$arch:$revision"
    fi
  fi

  if [ "$latest" == "$version" ] && [ "$v4" == "$version" ]; then
    continue
  elif $onEdge; then
    revisions+="${revisions:+ }$arch:$revision"
  else
    missing+="${missing:+ }$arch"
  fi
done

if $newer; then
  echo "state=newer"
  exit 0
elif [ -n "$revisions" ]; then
  echo "state=ready"
elif [ -n "$missing" ]; then
  echo "state=waiting"
else
  echo "state=done"
fi
echo "revisions=$revisions"
echo "missing=$missing"
echo "tester=$tester"
