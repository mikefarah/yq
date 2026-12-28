#!/bin/bash

# Runs every command in the bash blocks of the skill and the "yq for jq users" page.
# When a line ends with "# => value", its output must be that value.

setUp() {
  repoDir=$(pwd)
  scratchDir=$(mktemp -d)
  mkdir "$scratchDir/bin"
  ln -s "$repoDir/yq" "$scratchDir/bin/yq"
}

tearDown() {
  if [ -n "$scratchDir" ]; then
    rm -rf "$scratchDir"
    scratchDir=""
  fi
}

writeSampleFiles() {
  cat >"$scratchDir/file.yaml" <<EOL
name: fred
count: 3
items:
  - id: 1
    tag: x
  - id: 2
    tag: y
EOL
  echo '{"name": "fred", "ids": [1, 2]}' >"$scratchDir/file.json"
  echo 'a: 1' >"$scratchDir/a.yaml"
  echo 'b: 2' >"$scratchDir/b.yaml"
  printf -- '---\ntitle: Old title\n---\n# Body\n' >"$scratchDir/page.md"
  printf 'kind: Deployment\n---\nkind: Service\nmetadata:\n  name: old\n' >"$scratchDir/manifests.yaml"
}

runExamples() {
  local count=0 line command actual status
  while IFS= read -r line; do
    writeSampleFiles
    command="${line%%  # => *}"
    actual=$(cd "$scratchDir" && PATH="$scratchDir/bin:$PATH" bash -c "$command" 2>&1)
    status=$?
    assertEquals "exit status of: $command ($actual)" 0 "$status"
    if [ "$command" != "$line" ]; then
      assertEquals "$command" "${line##*  # => }" "$actual"
    fi
    count=$((count + 1))
  done < <(awk '/^```bash$/ {inside = 1; next} /^```/ {inside = 0} inside && NF && !/^#/' "$1")
  assertTrue "no examples found in $1" "[ $count -gt 0 ]"
}

testSkillExamples() {
  runExamples skills/yq/SKILL.md
}

testJqUsersPageExamples() {
  runExamples pkg/yqlib/doc/usage/headers/yq-for-jq-users.md
}

testUpdateInPlaceKeepsTheWholeDocument() {
  writeSampleFiles
  ./yq -i '(.items[] | select(.id == 2) | .tag) = "z"' "$scratchDir/file.yaml"
  assertEquals "fred z" "$(./yq '.name + " " + .items[1].tag' "$scratchDir/file.yaml")"
}

source ./scripts/shunit2
