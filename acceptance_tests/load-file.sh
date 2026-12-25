#!/bin/bash

testLoadFileNotExist() {
  result=$(./yq e -n 'load("cat.yml")' 2>&1)
  assertEquals 1 $?
  assertEquals "Error: failed to load cat.yml: open cat.yml: no such file or directory" "$result"
}

testLoadFileExpNotExist() {
  result=$(./yq e -n 'load(.a)' 2>&1)
  assertEquals 1 $?
  assertEquals "Error: filename expression returned nil" "$result"
}

testStrLoadFileNotExist() {
  result=$(./yq e -n 'strload("cat.yml")' 2>&1)
  assertEquals 1 $?
  assertEquals "Error: failed to load cat.yml: open cat.yml: no such file or directory" "$result"
}

testStrLoadFileExpNotExist() {
  result=$(./yq e -n 'strload(.a)' 2>&1)
  assertEquals 1 $?
  assertEquals "Error: filename expression returned nil" "$result"
}

testLoadInsideWorkingDirectory() {
  result=$(./yq -n 'load("examples/thing.yml") | .a' 2>&1)
  assertEquals 0 $?
  assertEquals "apple is included" "$result"
}

testLoadOutsideWorkingDirectoryRejected() {
  result=$(./yq -n 'load("../outside.yml")' 2>&1)
  assertEquals 1 $?
  assertEquals "Error: failed to load ../outside.yml: path must stay within the current directory; use --security-allow-load-any-path to override
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"
}

testLoadAbsolutePathOutsideWorkingDirectory() {
  outsideDir=$(mktemp -d)
  echo "a: outside" > "$outsideDir/outside.yml"

  result=$(./yq -n "load(\"$outsideDir/outside.yml\")" 2>&1)
  assertEquals 1 $?
  assertEquals "Error: failed to load $outsideDir/outside.yml: path must stay within the current directory; use --security-allow-load-any-path to override
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"

  result=$(./yq --security-allow-load-any-path -n "load(\"$outsideDir/outside.yml\")" 2>&1)
  assertEquals 0 $?
  assertEquals "a: outside" "$result"

  rm -rf "$outsideDir"
}

testStrLoadOutsideWorkingDirectoryRejected() {
  result=$(./yq -n 'load_str("../outside.yml")' 2>&1)
  assertEquals 1 $?
  assertEquals "Error: failed to load ../outside.yml: path must stay within the current directory; use --security-allow-load-any-path to override
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"
}

source ./scripts/shunit2