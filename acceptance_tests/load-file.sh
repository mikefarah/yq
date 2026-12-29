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
  assertEquals "Error: failed to load ../outside.yml: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path
Note: --security-allow-load-dir can also be set with YQ_SECURITY_ALLOW_LOAD_DIR
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"
}

testLoadAbsolutePathOutsideWorkingDirectory() {
  outsideDir=$(mktemp -d)
  echo "a: outside" > "$outsideDir/outside.yml"

  result=$(./yq -n "load(\"$outsideDir/outside.yml\")" 2>&1)
  assertEquals 1 $?
  assertEquals "Error: failed to load $outsideDir/outside.yml: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path
Note: --security-allow-load-dir can also be set with YQ_SECURITY_ALLOW_LOAD_DIR
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"

  result=$(./yq --security-allow-load-any-path -n "load(\"$outsideDir/outside.yml\")" 2>&1)
  assertEquals 0 $?
  assertEquals "a: outside" "$result"

  rm -rf "$outsideDir"
}

testStrLoadOutsideWorkingDirectoryRejected() {
  result=$(./yq -n 'load_str("../outside.yml")' 2>&1)
  assertEquals 1 $?
  assertEquals "Error: failed to load ../outside.yml: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path
Note: --security-allow-load-dir can also be set with YQ_SECURITY_ALLOW_LOAD_DIR
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"
}

# makes $base with an app, shared, shared-other, config and secret folder
setUpFolders() {
  yq="$PWD/yq"
  base=$(cd "$(mktemp -d)" && pwd -P)
  mkdir "$base/app" "$base/shared" "$base/shared-other" "$base/config" "$base/secret"
  echo "a: common" > "$base/common.yml"
  for folder in app shared shared-other config secret; do
    echo "a: $folder" > "$base/$folder/x.yml"
  done
}

# runs yq from the app folder
yqInApp() {
  (cd "$base/app" && "$yq" "$@" 2>&1)
}

assertRejectedInApp() {
  local file="$1"
  shift
  result=$(yqInApp "$@" -n "load(\"$file\")")
  assertEquals "$file" 1 $?
  assertContains "$file" "$result" "Error: failed to load $file: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir"
}

testLoadFromParentAfterCd() {
  setUpFolders
  yqInApp -n 'load("../common.yml")' > /dev/null
  assertEquals "rejected by default" 1 $?
  result=$(yqInApp --security-allow-load-dir=.. -n 'load("../common.yml")')
  assertEquals 0 $?
  assertEquals "a: common" "$result"
  result=$(YQ_SECURITY_ALLOW_LOAD_DIR=.. yqInApp -n 'load("../common.yml")')
  assertEquals 0 $?
  assertEquals "a: common" "$result"
  rm -rf "$base"
}

testLoadFromSharedFolder() {
  setUpFolders
  result=$(yqInApp --security-allow-load-dir="$base/shared" -n "load(\"$base/shared/x.yml\").a + \" \" + load(\"x.yml\").a")
  assertEquals 0 $?
  assertEquals "shared app" "$result"
  result=$(yqInApp --security-allow-load-dir="$base/shared" -n "load_str(\"../shared/x.yml\")")
  assertEquals 0 $?
  assertEquals "a: shared" "$result"

  assertRejectedInApp "$base/secret/x.yml" --security-allow-load-dir="$base/shared"
  assertRejectedInApp "$base/shared/../secret/x.yml" --security-allow-load-dir="$base/shared"
  assertRejectedInApp "$base/shared-other/x.yml" --security-allow-load-dir="$base/shared"

  result=$(yqInApp --security-allow-load-dir="$base/shared" -n "load(\"$base/shared/missing.yml\")")
  assertEquals 1 $?
  assertEquals "Error: failed to load $base/shared/missing.yml: open $base/shared/missing.yml: no such file or directory" "$result"
  rm -rf "$base"
}

testLoadFromSeveralFolders() {
  setUpFolders
  expression="load(\"$base/shared/x.yml\").a + \" \" + load(\"$base/config/x.yml\").a"
  result=$(yqInApp --security-allow-load-dir="$base/shared" --security-allow-load-dir="$base/config" -n "$expression")
  assertEquals "shared config" "$result"
  result=$(yqInApp --security-allow-load-dir="$base/shared:$base/config" -n "$expression")
  assertEquals "shared config" "$result"
  result=$(YQ_SECURITY_ALLOW_LOAD_DIR="$base/shared:$base/config" yqInApp -n "$expression")
  assertEquals "shared config" "$result"
  rm -rf "$base"
}

testLoadDirFlagReplacesEnv() {
  setUpFolders
  export YQ_SECURITY_ALLOW_LOAD_DIR="$base/shared"
  result=$(yqInApp --security-allow-load-dir="$base/config" -n "load(\"$base/config/x.yml\")")
  assertEquals "a: config" "$result"
  assertRejectedInApp "$base/shared/x.yml" --security-allow-load-dir="$base/config"
  unset YQ_SECURITY_ALLOW_LOAD_DIR
  rm -rf "$base"
}

testLoadDirFlagWinsOverAnyPathEnv() {
  setUpFolders
  export YQ_SECURITY_ALLOW_LOAD_ANY_PATH=true
  result=$(yqInApp -n "load(\"$base/secret/x.yml\")")
  assertEquals "a: secret" "$result"
  assertRejectedInApp "$base/secret/x.yml" --security-allow-load-dir="$base/shared"
  unset YQ_SECURITY_ALLOW_LOAD_ANY_PATH
  rm -rf "$base"
}

testLoadDirEmptyEntriesAllowNothing() {
  setUpFolders
  for dirs in "" ":" "::"; do
    result=$(YQ_SECURITY_ALLOW_LOAD_DIR="$dirs" yqInApp -n "load(\"$base/shared/x.yml\")")
    assertEquals "'$dirs'" 1 $?
    assertContains "'$dirs'" "$result" "file not found, or outside the current directory and any allowed directories;"
  done
  rm -rf "$base"
}

testLoadDirSymlinks() {
  setUpFolders
  ln -s "$base/secret/x.yml" "$base/shared/secret.yml"
  ln -s ../secret "$base/shared/secret-folder"
  ln -s "$base/config/x.yml" "$base/shared/config.yml"
  assertRejectedInApp "$base/shared/secret.yml" --security-allow-load-dir="$base/shared"
  assertRejectedInApp "$base/shared/secret-folder/x.yml" --security-allow-load-dir="$base/shared"
  assertRejectedInApp "$base/shared/config.yml" --security-allow-load-dir="$base/shared"
  result=$(yqInApp --security-allow-load-dir="$base/shared" --security-allow-load-dir="$base/config" -n "load(\"$base/shared/config.yml\")")
  assertEquals "a: config" "$result"
  rm -rf "$base"
}

testLoadDirMissing() {
  setUpFolders
  result=$(yqInApp --security-allow-load-dir="$base/nope" -n 'load("x.yml")')
  assertEquals "a: app" "$result"
  result=$(YQ_SECURITY_ALLOW_LOAD_DIR="$base/nope" yqInApp -n "load(\"$base/shared/x.yml\")")
  assertEquals 1 $?
  assertEquals "Error: failed to load $base/shared/x.yml: file not found, or outside the current directory and any allowed directories (could not use allowed directory \"$base/nope\": no such file or directory); use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path
Note: --security-allow-load-dir is currently set to $base/nope by YQ_SECURITY_ALLOW_LOAD_DIR
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"
  rm -rf "$base"
}

testLoadErrorsDoNotTellWhatExistsOutside() {
  setUpFolders
  for flag in --security-allow-load-dir= --security-allow-load-dir="$base/shared"; do
    for file in "$base/secret/x.yml" "$base/secret/missing.yml" "$base/secret/x.yml/y" "$base/secret/missing.yml/y" \
      "$base/secret/../app/missing.yml" "$base/nodir/../app/missing.yml" ../secret/x.yml ../secret/missing.yml; do
      result=$(yqInApp "$flag" -n "load(\"$file\")" | grep -v "^Note: ")
      assertEquals "$flag" "Error: failed to load $file: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path" "$result"
    done
  done
  rm -rf "$base"
}

testLoadDirRejectionShowsDirectoriesFromEnv() {
  setUpFolders
  result=$(YQ_SECURITY_ALLOW_LOAD_DIR="$base/shared:$base/config" yqInApp -n "load(\"$base/secret/x.yml\")")
  assertEquals 1 $?
  assertEquals "Error: failed to load $base/secret/x.yml: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path
Note: --security-allow-load-dir is currently set to $base/shared:$base/config by YQ_SECURITY_ALLOW_LOAD_DIR
Note: --security-allow-load-any-path can also be set with YQ_SECURITY_ALLOW_LOAD_ANY_PATH" "$result"
  rm -rf "$base"
}

testLoadDirFromDeletedWorkingDirectory() {
  setUpFolders
  mkdir "$base/gone"
  # not every system can delete the current directory
  if result=$(cd "$base/gone" && rmdir "$base/gone" 2>/dev/null && "$yq" --security-allow-load-dir="$base/shared" -n "load(\"$base/shared/x.yml\")" 2>&1) || [ ! -d "$base/gone" ]; then
    assertEquals "a: shared" "$result"
  fi
  rm -rf "$base"
}

testLoadDirWithOtherSecurityFlags() {
  setUpFolders
  result=$(yqInApp --security-disable-file-ops --security-allow-load-dir="$base/shared" -n "load(\"$base/shared/x.yml\")")
  assertEquals 1 $?
  assertEquals "Error: file operations have been disabled" "$result"
  result=$(yqInApp --security-allow-load-any-path --security-allow-load-dir="$base/shared" -n "load(\"$base/secret/x.yml\")")
  assertEquals 0 $?
  assertEquals "a: secret" "$result"
  rm -rf "$base"
}

source ./scripts/shunit2
