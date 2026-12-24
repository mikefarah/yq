#!/bin/bash

setUp() {
  rm test*.yml || true
  cat >test.yml <<EOL
base: &base
  x: base
  y: base
before:
  x: own
  <<: *base
EOL
}

testMergeAnchorsFollowSpecByDefault() {
  X=$(./yq '.before.x' test.yml 2>&1)
  assertEquals "own" "$X"

  X=$(./yq -o=json -I=0 '.before' test.yml 2>&1)
  assertEquals '{"x":"own","y":"base"}' "$X"

  X=$(./yq -n 'load("test.yml") | .before.x' 2>&1)
  assertEquals "own" "$X"
}

testMergeAnchorsLegacyBehaviour() {
  X=$(./yq --yaml-fix-merge-anchor-to-spec=false '.before.x' test.yml 2>&1)
  assertEquals "base" "$X"

  X=$(./yq --yaml-fix-merge-anchor-to-spec=false -o=json -I=0 '.before' test.yml 2>&1)
  assertEquals '{"x":"base","y":"base"}' "$X"

  X=$(./yq --yaml-fix-merge-anchor-to-spec=false -n 'load("test.yml") | .before.x' 2>&1)
  assertEquals "base" "$X"
}

source ./scripts/shunit2
