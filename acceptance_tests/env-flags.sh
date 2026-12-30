#!/bin/bash

# Flags can also be set with an environment variable, e.g. YQ_INDENT for --indent.
# Some can only be given on the command line, see the end of yq --help.

# the variables checked so far, see testEverySettingIsCovered
covered=""

setUp() {
  # yq only writes files within the current directory by default
  dir=$(mktemp -d ./test_env_flags.XXXXXX)
}

tearDown() {
  # shunit2 also calls this on exit, when the directory is already gone
  if [ -n "$dir" ]; then
    rm -rf "$dir"
  fi
  dir=""
}

envName() {
  echo "YQ_$1" | sed -E 's/([a-z])([A-Z])/\1_\2/g' | tr 'a-z-' 'A-Z_'
}

# runs a command with $input as stdin, printing its output and exit code. Log timestamps
# and the notes about variables are left out, as those differ between the runs.
capture() {
  { printf '%b' "$input" | "$@" 2>&1; echo "exit ${PIPESTATUS[1]}"; } | sed -E -e 's/^time=[^ ]+ //' -e '/^Note: /d'
}

# assertEnvMatchesFlag <flag> <value> <yq args...>
# The variable must do what the flag does, and that must differ from the default.
assertEnvMatchesFlag() {
  local flag="$1" value="$2" name default viaFlag viaEnv
  shift 2
  name=$(envName "$flag")
  covered="$covered $name "
  default=$(capture ./yq "$@")
  viaFlag=$(capture ./yq "--$flag=$value" "$@")
  viaEnv=$(capture env "$name=$value" ./yq "$@")
  assertEquals "$name should match --$flag" "$viaFlag" "$viaEnv"
  assertNotEquals "--$flag=$value should change the result" "$default" "$viaFlag"
}

testGeneralSettings() {
  input='a: {b: [1, "x y"]}\n'
  assertEnvMatchesFlag output-format json .
  assertEnvMatchesFlag input-format json .
  assertEnvMatchesFlag indent 6 -o=json .
  assertEnvMatchesFlag prettyPrint true .
  assertEnvMatchesFlag colors true .
  assertEnvMatchesFlag exit-status true .missing
  assertEnvMatchesFlag unwrapScalar false '.a.b[1]'
  assertEnvMatchesFlag string-interpolation false '"\(1 + 1)"'
  assertEnvMatchesFlag debug-node-info true .
  input='a: 1\n---\na: 2\n'
  assertEnvMatchesFlag no-doc true .
  input='b: 1\na: 2\n'
  assertEnvMatchesFlag sort-keys true .
}

testNulOutput() {
  covered="$covered YQ_NUL_OUTPUT "
  X=$(YQ_NUL_OUTPUT=true ./yq -n '"a", "b"' | tr '\0' '|')
  assertEquals "a|b|" "$X"
}

testVerbose() {
  covered="$covered YQ_VERBOSE "
  assertContains "$(YQ_VERBOSE=true ./yq -n 1 2>&1)" "level=DEBUG"
}

testYamlSettings() {
  input='a:\n    - 1\n'
  assertEnvMatchesFlag yaml-compact-seq-indent true .
  input='a: &a {x: 1}\nb: {x: 2, <<: *a}\n'
  assertEnvMatchesFlag yaml-fix-merge-anchor-to-spec true 'explode(.)'
  assertEnvMatchesFlag max-alias-expansion-nodes 0 'explode(.)'
  assertEnvMatchesFlag max-expansion-bytes 0 'explode(.)'
  input='# c\n---\na: 1\n'
  assertEnvMatchesFlag header-preprocess false .
}

testXmlSettings() {
  input='<?xml version="1.0"?>\n<!DOCTYPE t SYSTEM "x">\n<x:a xmlns:x="u" k="v">t<b/></x:a>\n'
  assertEnvMatchesFlag xml-attribute-prefix @ -p=xml -oy .
  assertEnvMatchesFlag xml-content-name T -p=xml -oy .
  assertEnvMatchesFlag xml-proc-inst-prefix P -p=xml -oy .
  assertEnvMatchesFlag xml-directive-name D -p=xml -oy .
  assertEnvMatchesFlag xml-skip-proc-inst true -p=xml -oy .
  assertEnvMatchesFlag xml-skip-directives true -p=xml -oy .
  assertEnvMatchesFlag xml-keep-namespace false -p=xml -oy .
  assertEnvMatchesFlag xml-raw-token false -p=xml -oy .
  input='<a>&unknown;</a>\n'
  assertEnvMatchesFlag xml-strict-mode true -p=xml -oy .
}

testCsvAndTsvSettings() {
  input='a;b,c\n{x: 1},2\n'
  assertEnvMatchesFlag csv-auto-parse false -p=csv -oy .
  assertEnvMatchesFlag csv-separator ';' -p=csv -oy .
  input='a\tb\n[1]\t2\n'
  assertEnvMatchesFlag tsv-auto-parse false -p=tsv -oy .
}

testOtherFormatSettings() {
  input='a: {b: [1, "x y"]}\n'
  assertEnvMatchesFlag properties-separator : -o=props .
  assertEnvMatchesFlag properties-array-brackets true -o=props .
  assertEnvMatchesFlag shell-key-separator __ -o=shell .
  assertEnvMatchesFlag security-force-never-escape-shell-output true -o=shell -r .
  assertEnvMatchesFlag lua-prefix 'x = ' -o=lua .
  assertEnvMatchesFlag lua-suffix ' --end' -o=lua .
  assertEnvMatchesFlag lua-unquoted true -o=lua .
  assertEnvMatchesFlag lua-globals true -o=lua .
  assertEnvMatchesFlag max-nesting-depth 1 -o=json .
  assertEnvMatchesFlag max-array-padding-nodes 2 '.a.b[9] = 1'
  input='a: !!int "os.exit()"\n'
  assertEnvMatchesFlag security-allow-unsafe-lua-scalars true -o=lua .
  input='a: foo.bar\n'
  assertEnvMatchesFlag security-allow-unquoted-hcl-expressions true -o=hcl .
  input='s: {"[evil]": v}\n'
  assertEnvMatchesFlag security-allow-unsafe-ini-encoding true -o=ini .
  input='a = "b"\n'
  assertEnvMatchesFlag ini-preserve-quotes true -p=ini -o=ini .
  input='a: b\n'
  assertEnvMatchesFlag ini-key-value-delimiters = -p=ini -oy .
  input='a = [for x in [1, 2] : x]\n'
  assertEnvMatchesFlag max-hcl-loop-iterations 1 -p=hcl -oy .
}

testOperatorSettings() {
  input=''
  echo 'a: loaded' > "$dir/in.yml"
  outsideDir=$(mktemp -d)
  echo 'a: outside' > "$outsideDir/in.yml"
  assertEnvMatchesFlag security-disable-env-ops true -n 'env(HOME)'
  assertEnvMatchesFlag security-disable-file-ops true -n "load(\"$dir/in.yml\")"
  assertEnvMatchesFlag security-enable-system-operator true -n 'system("echo"; "hi")'
  assertEnvMatchesFlag security-allow-load-any-path true -n "load(\"$outsideDir/in.yml\")"
  assertEnvMatchesFlag security-allow-load-dir "$outsideDir" -n "load(\"$outsideDir/in.yml\")"
  assertEnvMatchesFlag security-allow-load-dir "/missing:$outsideDir:" -n "load(\"$outsideDir/in.yml\")"
  rm -rf "$outsideDir"
}

testWriteAnyPath() {
  covered="$covered YQ_SECURITY_ALLOW_WRITE_ANY_PATH "
  outsideDir=$(mktemp -d)
  ./yq -s "\"$outsideDir/out.yml\"" -n '.a = 3' 2>/dev/null
  assertEquals 1 $?
  YQ_SECURITY_ALLOW_WRITE_ANY_PATH=true ./yq -s "\"$outsideDir/out.yml\"" -n '.a = 3'
  assertEquals 0 $?
  assertEquals "a: 3" "$(cat "$outsideDir/out.yml")"
  rm -rf "$outsideDir"
}

testDeprecatedToJson() {
  X=$(YQ_TOJSON=true ./yq -I=0 -n '.a = 1' 2>/dev/null)
  assertEquals '{"a":1}' "$X"
}

testLimitFromEnv() {
    X=$(YQ_MAX_ARRAY_PADDING_NODES=2 ./yq -n '.[5] = 1' 2>&1)
    assertEquals 1 $?
    assertContains "$X" "--max-array-padding-nodes"
}

testFlagWinsOverEnv() {
    X=$(YQ_MAX_ARRAY_PADDING_NODES=2 ./yq --max-array-padding-nodes=10 -n '.[5] = 1 | length' 2>&1)
    assertEquals 0 $?
    assertEquals "6" "$X"
}

testInvalidEnv() {
    X=$(YQ_MAX_NESTING_DEPTH=0 ./yq -n '1' 2>/dev/null)
    assertEquals 1 $?
    assertEquals "" "$X"
}

testInvalidEnvOnlyAffectsEvaluation() {
    for args in "--version" "--help" "completion bash" "__complete --max-n"; do
        # shellcheck disable=SC2086
        X=$(YQ_MAX_NESTING_DEPTH=lots ./yq $args 2>&1)
        assertEquals "$args" 0 $?
        assertNotContains "$args" "$X" "Error:"
    done
}

testFormatFromEnv() {
    X=$(YQ_OUTPUT_FORMAT=json YQ_INDENT=0 ./yq -n '.a = 1' 2>&1)
    assertEquals '{"a":1}' "$X"
    X=$(YQ_OUTPUT_FORMAT=json ./yq -oy -n '.a = 1' 2>&1)
    assertEquals 'a: 1' "$X"
}

testNoColorsFlagWinsOverColorsEnv() {
    X=$(YQ_COLORS=true ./yq -M -n '.a = 1' 2>&1)
    assertEquals 'a: 1' "$X"
}

testVersionEnvIsIgnored() {
    X=$(YQ_VERSION=v4.55.1 ./yq -n '.a = 1' 2>&1)
    assertEquals 'a: 1' "$X"
}

newFile() {
  printf 'a: 1\n' > "$dir/in.yml"
}

testInPlaceEnvIsIgnored() {
  covered="$covered YQ_INPLACE "
  for value in true maybe; do
    newFile
    X=$(YQ_INPLACE=$value ./yq '.a = 2' "$dir/in.yml" 2>&1)
    assertEquals "$value: exit code" 0 $?
    assertEquals "$value: should print" "a: 2" "$X"
    assertEquals "$value: file" "a: 1" "$(cat "$dir/in.yml")"
  done
  YQ_INPLACE=false ./yq -i '.a = 2' "$dir/in.yml"
  assertEquals "the flag still applies" "a: 2" "$(cat "$dir/in.yml")"
}

testExpressionEnvIsIgnored() {
  covered="$covered YQ_EXPRESSION "
  newFile
  echo '.a' > "$dir/script.yq"
  assertEquals "a: 1" "$(YQ_EXPRESSION=.b ./yq "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(YQ_EXPRESSION=.b ./yq .a "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(YQ_EXPRESSION=.b ./yq ea .a "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(YQ_EXPRESSION=.b ./yq .a < "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(YQ_EXPRESSION=.b ./yq "$dir/script.yq" "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(YQ_EXPRESSION=.b ./yq --expression=.a "$dir/in.yml" 2>&1)"
  YQ_EXPRESSION='.a = 7' ./yq -i . "$dir/in.yml"
  assertEquals "a: 1" "$(cat "$dir/in.yml")"
}

testFromFileEnvIsIgnored() {
  covered="$covered YQ_FROM_FILE "
  newFile
  echo '.b' > "$dir/other"
  echo '.a = 7' > "$dir/update"
  echo '.a' > "$dir/script.yq"
  export YQ_FROM_FILE="$dir/other"
  assertEquals "1" "$(./yq .a "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(./yq ea .a "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(./yq .a < "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(./yq "$dir/script.yq" "$dir/in.yml" 2>&1)"
  assertEquals "1" "$(./yq --expression=.a "$dir/in.yml" 2>&1)"
  assertEquals "without an argument" "a: 1" "$(./yq "$dir/in.yml" 2>&1)"
  assertEquals "the flag still applies" "a: 7" "$(./yq --from-file="$dir/update" "$dir/in.yml" 2>&1)"
  export YQ_FROM_FILE="$dir/update"
  ./yq -i -P "$dir/in.yml"
  assertEquals "in place" "a: 1" "$(cat "$dir/in.yml")"
  export YQ_FROM_FILE=missing
  assertEquals "missing file" "a: 1" "$(./yq "$dir/in.yml" 2>&1)"
  unset YQ_FROM_FILE
}

testNullInputEnvIsIgnored() {
  covered="$covered YQ_NULL_INPUT "
  newFile
  for value in true maybe; do
    assertEquals "$value: stdin" "1" "$(echo 'a: 1' | YQ_NULL_INPUT=$value ./yq .a 2>&1)"
    assertEquals "$value: stdin with ea" "1" "$(echo 'a: 1' | YQ_NULL_INPUT=$value ./yq ea .a 2>&1)"
    X=$(YQ_NULL_INPUT=$value ./yq .a "$dir/in.yml" 2>&1)
    assertEquals "$value: exit code with a file" 0 $?
    assertEquals "$value: file" "1" "$X"
  done
  assertEquals "the flag still applies" "null" "$(echo 'a: 1' | YQ_NULL_INPUT=false ./yq -n .a 2>&1)"
}

testFrontMatterEnvIsIgnored() {
  covered="$covered YQ_FRONT_MATTER "
  printf 'a: 1\n---\na: 2\n' > "$dir/two.yml"
  for value in extract process other; do
    for command in eval eval-all; do
      X=$(YQ_FRONT_MATTER=$value ./yq "$command" '.a += 5' "$dir/two.yml" 2>&1)
      assertEquals "$value: $command" "$(printf 'a: 6\n---\na: 7')" "$X"
    done
  done
  X=$(YQ_FRONT_MATTER=process ./yq --front-matter=extract '.a += 5' "$dir/two.yml" 2>&1)
  assertEquals "the flag still applies" "a: 6" "$X"
}

testSplitEnvIsIgnored() {
  covered="$covered YQ_SPLIT_EXP YQ_SPLIT_EXP_FILE "
  echo '.name' > "$dir/split"
  for setting in YQ_SPLIT_EXP=.name "YQ_SPLIT_EXP_FILE=$dir/split" YQ_SPLIT_EXP_FILE=missing; do
    printf 'name: %s\na: 1\n' "$dir/in.yml" > "$dir/in.yml"
    X=$(env "$setting" ./yq '.a = 7' "$dir/in.yml" 2>&1)
    assertEquals "$setting: exit code" 0 $?
    assertEquals "$setting: should print" "$(printf 'name: %s\na: 7' "$dir/in.yml")" "$X"
    assertEquals "$setting: file" "$(printf 'name: %s\na: 1' "$dir/in.yml")" "$(cat "$dir/in.yml")"
  done
  echo "\"$dir/two.yml\"" > "$dir/split"
  YQ_SPLIT_EXP=.name ./yq -s "\"$dir/one.yml\"" -n '.a = 1'
  assertEquals "the flag still applies" "a: 1" "$(cat "$dir/one.yml")"
  YQ_SPLIT_EXP=.name ./yq --split-exp-file="$dir/split" -n '.a = 2'
  assertEquals "the file flag still applies" "a: 2" "$(cat "$dir/two.yml")"
}

testPrintingSettingsDoNotReachFilesUpdatedInPlace() {
  for setting in YQ_COLORS=true YQ_DEBUG_NODE_INFO=true YQ_NUL_OUTPUT=true YQ_OUTPUT_FORMAT=json YQ_TOJSON=true; do
    newFile
    env "$setting" ./yq -i '.a = 2' "$dir/in.yml"
    assertEquals "$setting" "a: 2" "$(cat "$dir/in.yml")"
    newFile
    env "$setting" YQ_INPLACE=true ./yq '.a = 2' "$dir/in.yml" > /dev/null 2>&1
    assertEquals "$setting with YQ_INPLACE" "a: 1" "$(cat "$dir/in.yml")"
  done
  newFile
  ./yq -i -o=json -I=0 '.a = 2' "$dir/in.yml"
  assertEquals "the flag still applies" '{"a":2}' "$(cat "$dir/in.yml")"
}

# assertInPlaceIgnores <file name> <contents> <settings...>
# Updating the file in place must give the same result with and without the settings.
assertInPlaceIgnores() {
  local file="$dir/$1" contents="$2" expected
  shift 2
  printf '%b' "$contents" > "$file"
  ./yq -i . "$file"
  expected=$(cat "$file")
  for setting in "$@"; do
    printf '%b' "$contents" > "$file"
    env "$setting" ./yq -i . "$file"
    assertEquals "$setting" "$expected" "$(cat "$file")"
    # prove that the setting would have made a difference
    printf '%b' "$contents" > "$file"
    ./yq -i "$(flagFor "$setting")" . "$file" 2>/dev/null
    assertNotEquals "$setting as a flag" "$expected" "$(cat "$file")"
  done
}

# turns YQ_NO_DOC=true into --no-doc=true
flagFor() {
  local name="${1%%=*}" value="${1#*=}"
  if [ "$name" = "YQ_UNWRAP_SCALAR" ]; then
    echo "--unwrapScalar=$value"
  else
    echo "--$(echo "${name#YQ_}" | tr 'A-Z_' 'a-z-')=$value"
  fi
}

testInPlaceKeepsFileContents() {
  assertInPlaceIgnores multi.yml '# c\n---\na: 1\n---\nb: 2\n' \
    YQ_NO_DOC=true YQ_FRONT_MATTER=extract YQ_FRONT_MATTER=other YQ_HEADER_PREPROCESS=false
  assertInPlaceIgnores order.yml 'b: 1\na: 2\n' YQ_SORT_KEYS=true
  assertInPlaceIgnores in.json '{"a":1}\n' YQ_INPUT_FORMAT=json
  assertInPlaceIgnores in.properties 'k = v w\n' YQ_UNWRAP_SCALAR=false
  assertInPlaceIgnores in.ini 'a = b:c\n' YQ_INI_KEY_VALUE_DELIMITERS=:
  assertInPlaceIgnores in.lua 'return {a = 1};\n' YQ_LUA_GLOBALS=true
  assertInPlaceIgnores in.xml '<?xml version="1.0"?>\n<!DOCTYPE a>\n<x:a xmlns:x="u" x:k="v"></x:a>\n' \
    YQ_XML_SKIP_PROC_INST=true YQ_XML_SKIP_DIRECTIVES=true YQ_XML_KEEP_NAMESPACE=false YQ_XML_RAW_TOKEN=false
}

testInPlaceKeepsStylePreferences() {
  printf 'a:\n  b: 1\n' > "$dir/in.yml"
  YQ_INDENT=4 ./yq -i . "$dir/in.yml"
  assertEquals "$(printf 'a:\n    b: 1')" "$(cat "$dir/in.yml")"
}

testPrintingFlagsWinOverInPlaceEnv() {
  for flag in --debug-node-info --colors --nul-output --front-matter=extract --front-matter=other; do
    printf 'a: 1\n---\ntext\n' > "$dir/in.yml"
    X=$(YQ_INPLACE=true ./yq "$flag" . "$dir/in.yml" | tr '\0' '|')
    assertNotEquals "$flag should print" "" "$X"
    assertEquals "$flag" "$(printf 'a: 1\n---\ntext')" "$(cat "$dir/in.yml")"
  done
}

testInPlaceIgnoresProcessingFrontMatterFromEnv() {
  printf '# config\n---\na: 1\nb: 2\n' > "$dir/in.yml"
  YQ_FRONT_MATTER=process ./yq -i '.a = 5' "$dir/in.yml"
  assertEquals "$(printf '# config\n---\na: 5\nb: 2')" "$(cat "$dir/in.yml")"
}

testPrintingFlagsWinOverSplitEnv() {
  echo "\"$dir/out.yml\"" > "$dir/split"
  for flag in --debug-node-info --colors --nul-output; do
    for setting in "YQ_SPLIT_EXP=\"$dir/out.yml\"" "YQ_SPLIT_EXP_FILE=$dir/split"; do
      X=$(env "$setting" ./yq "$flag" -n '.a = 1' | tr '\0' '|')
      assertNotEquals "$flag should print" "" "$X"
      assertFalse "$flag with $setting" "[ -e '$dir/out.yml' ]"
    done
  done
}

testPrintingSettingsDoNotReachSplitFiles() {
  echo "\"$dir/out.yml\"" > "$dir/split"
  for setting in YQ_COLORS=true YQ_DEBUG_NODE_INFO=true YQ_NUL_OUTPUT=true; do
    env "$setting" ./yq -s "\"$dir/out.yml\"" -n '.a = 2'
    assertEquals "$setting" "a: 2" "$(cat "$dir/out.yml")"
    env "$setting" ./yq --split-exp-file="$dir/split" -n '.a = 3'
    assertEquals "$setting with --split-exp-file" "a: 3" "$(cat "$dir/out.yml")"
  done
}

testModeFlagsWinOverConflictingEnv() {
  for setting in 'YQ_SPLIT_EXP="x"' YQ_SPLIT_EXP_FILE=missing YQ_NULL_INPUT=true; do
    newFile
    env "$setting" ./yq -i '.a = 2' "$dir/in.yml"
    assertEquals "$setting" "a: 2" "$(cat "$dir/in.yml")"
  done
  for setting in YQ_INPLACE=true YQ_FRONT_MATTER=extract; do
    assertEquals "$setting" "a: 2" "$(env "$setting" ./yq -n '.a = 2' 2>&1)"
  done
  YQ_INPLACE=true ./yq -s "\"$dir/out.yml\"" -n '.a = 3'
  assertEquals "a: 3" "$(cat "$dir/out.yml")"
}

testOutputFlagsWinOverConflictingEnv() {
  newFile
  assertEquals '{"a":1}' "$(YQ_DEBUG_NODE_INFO=true ./yq -o=json -I=0 . "$dir/in.yml")"
  assertContains "$(YQ_LUA_GLOBALS=true ./yq -o=lua --lua-prefix='X = ' . "$dir/in.yml")" "X = {"
}

testNegativeIndentNamesTheVariable() {
  X=$(YQ_INDENT=-1 ./yq -n 1 2>&1)
  assertEquals 1 $?
  assertEquals "Error: indent must not be negative (set in the environment: YQ_INDENT)" "$X"
  X=$(YQ_INDENT=4 ./yq -I=-1 -n 1 2>&1)
  assertEquals "Error: indent must not be negative" "$X"
  newFile
  X=$(YQ_INDENT=4 ./yq -n . "$dir/in.yml" 2>&1)
  assertEquals "other errors" "Error: cannot pass files in when using null-input flag" "$X"
}

testErrorsMentionTheVariable() {
  X=$(./yq -n '.[300000] = 1' 2>&1)
  assertEquals 1 $?
  assertContains "$X" "Note: --max-array-padding-nodes can also be set with YQ_MAX_ARRAY_PADDING_NODES"
  X=$(YQ_MAX_ARRAY_PADDING_NODES=2 ./yq -n '.[5] = 1' 2>&1)
  assertContains "$X" "Note: --max-array-padding-nodes is currently set to 2 by YQ_MAX_ARRAY_PADDING_NODES"
  X=$(./yq --max-array-padding-nodes=2 -n '.[5] = 1' 2>&1)
  assertNotContains "$X" "Note:"
}

testWarningsMentionTheVariable() {
  X=$(echo 'a: "x y"' | ./yq -o=shell -r . 2>&1 >/dev/null)
  assertContains "$X" "--security-force-never-escape-shell-output can also be set with YQ_SECURITY_FORCE_NEVER_ESCAPE_SHELL_OUTPUT"
}

testVerboseShowsVariables() {
  newFile
  X=$(YQ_INDENT=4 ./yq -v . "$dir/in.yml" 2>&1)
  assertContains "$X" 'applied YQ_INDENT=\"4\"'
  X=$(YQ_VERBOSE=true ./yq . "$dir/in.yml" 2>&1)
  assertContains "$X" 'applied YQ_VERBOSE=\"true\"'
  X=$(YQ_INDENT=4 ./yq -v -I=2 . "$dir/in.yml" 2>&1)
  assertContains "$X" 'ignored YQ_INDENT=\"4\", as the flag was given on the command line'
  X=$(YQ_COLORS=true ./yq -v -i . "$dir/in.yml" 2>&1)
  assertContains "$X" 'ignored YQ_COLORS=\"true\", as it conflicts with another flag or does not apply when writing files'
  assertEquals "logged once" 1 "$(echo "$X" | grep -c YQ_COLORS)"
  X=$(YQ_INPLACE=true YQ_EXPRESSION=.b YQ_FROM_FILE=x YQ_SPLIT_EXP=.a YQ_SPLIT_EXP_FILE=x \
    YQ_NULL_INPUT=true YQ_FRONT_MATTER=extract ./yq -v . "$dir/in.yml" 2>&1)
  assertNotContains "$X" "environment variables:"
  assertNotContains "$(./yq -v . "$dir/in.yml" 2>&1)" "environment variables:"
  assertEquals "a: 1" "$(YQ_INDENT=4 ./yq . "$dir/in.yml" 2>&1)"
}

testHelpMentionsVariables() {
  for args in "" eval eval-all; do
    # shellcheck disable=SC2086
    assertContains "$(./yq $args --help)" "YQ_OUTPUT_FORMAT=json for --output-format"
  done
}

# must stay the last test, as it checks what the others covered
testEverySettingIsCovered() {
  # only has an effect in a terminal, so it is covered by the unit tests
  covered="$covered YQ_NO_COLORS "
  flags=$(./yq eval --help | sed -n '/^Global Flags:/,$p' | sed -nE 's/^ +(-., )?--([a-zA-Z-]+).*/\2/p')
  assertContains "$flags" "indent"
  for flag in $flags; do
    name=$(envName "$flag")
    assertContains "add a test for $name" "$covered" " $name "
  done
}

source ./scripts/shunit2
