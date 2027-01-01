#!/bin/bash

setUp() {
  rm test*.yml || true
}

testOutputJsonDeprecated() {
  cat >test.yml <<EOL
a: {b: ["cat"]}
EOL

  read -r -d '' expected << EOM
{
  "a": {
    "b": [
      "cat"
    ]
  }
}
EOM

  X=$(./yq e -j test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -j test.yml)
  assertEquals "$expected" "$X"
}

testOutputJson() {
  cat >test.yml <<EOL
a: {b: ["cat"]}
EOL

  read -r -d '' expected << EOM
{
  "a": {
    "b": [
      "cat"
    ]
  }
}
EOM

  X=$(./yq e --output-format=json test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea --output-format=json test.yml)
  assertEquals "$expected" "$X"
}

testOutputYamlRawDefault() {
  cat >test.yml <<EOL
a: "cat"
EOL

  X=$(./yq e  '.a' test.yml)
  assertEquals "cat" "$X"

  X=$(./yq ea '.a' test.yml)
  assertEquals "cat" "$X"
}

testOutputYamlRawOff() {
  cat >test.yml <<EOL
a: "cat"
EOL

  X=$(./yq e -r=false '.a' test.yml)
  assertEquals "\"cat\"" "$X"

  X=$(./yq ea -r=false '.a' test.yml)
  assertEquals "\"cat\"" "$X"
}

testOutputYamlRawOnRoot() {
  cat >test.yml <<EOL
'a'
EOL

  X=$(./yq e -r '.' test.yml)
  assertEquals "a" "$X"
}

testOutputJsonRaw() {
  cat >test.yml <<EOL
a: cat
EOL

  X=$(./yq e -r --output-format=json '.a' test.yml)
  assertEquals "cat" "$X"

  X=$(./yq ea -r --output-format=json '.a' test.yml)
  assertEquals "cat" "$X"
}

testOutputJsonDefault() {
  cat >test.yml <<EOL
a: cat
EOL

  X=$(./yq e --output-format=json '.a' test.yml)
  assertEquals "\"cat\"" "$X"

  X=$(./yq ea --output-format=json '.a' test.yml)
  assertEquals "\"cat\"" "$X"
}


testOutputJsonShort() {
  cat >test.yml <<EOL
a: {b: ["cat"]}
EOL

  read -r -d '' expected << EOM
{
  "a": {
    "b": [
      "cat"
    ]
  }
}
EOM

  X=$(./yq e -o=j test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -o=j test.yml)
  assertEquals "$expected" "$X"
}

testOutputProperties() {
  cat >test.yml <<EOL
a: {b: {c: ["cat cat"]}}
EOL

  read -r -d '' expected << EOM
a.b.c.0 = cat cat
EOM

  X=$(./yq e --output-format=props test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea --output-format=props test.yml)
  assertEquals "$expected" "$X"
}

testOutputPropertiesDontUnwrap() {
  cat >test.yml <<EOL
a: {b: {c: ["cat cat"]}}
EOL

  read -r -d '' expected << EOM
a.b.c.0 = "cat cat"
EOM

  X=$(./yq e -r=false --output-format=props test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -r=false --output-format=props test.yml)
  assertEquals "$expected" "$X"
}


testOutputPropertiesShort() {
  cat >test.yml <<EOL
a: {b: {c: ["cat cat"]}}
EOL

  read -r -d '' expected << EOM
a.b.c.0 = cat cat
EOM

  X=$(./yq e -o=p test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -o=p test.yml)
  assertEquals "$expected" "$X"
}

testOutputCSV() {
  cat >test.yml <<EOL
- fruit: apple
  yumLevel: 5
- fruit: banana
  yumLevel: 4
EOL

  read -r -d '' expected << EOM
fruit,yumLevel
apple,5
banana,4
EOM

  X=$(./yq -o=c test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -o=csv test.yml)
  assertEquals "$expected" "$X"
}

testOutputCSVCustomSeparator() {
  cat >test.yml <<EOL
- fruit: apple
  yumLevel: 5
- fruit: banana
  yumLevel: 4
EOL

  read -r -d '' expected << EOM
fruit;yumLevel
apple;5
banana;4
EOM

  X=$(./yq -oc --csv-separator ";" test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -o=csv --csv-separator ";" test.yml)
  assertEquals "$expected" "$X"
}

testOutputTSV() {
  cat >test.yml <<EOL
- fruit: apple
  yumLevel: 5
- fruit: banana
  yumLevel: 4
EOL

  read -r -d '' expected << EOM
fruit	yumLevel
apple	5
banana	4
EOM

  X=$(./yq -o=t test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -o=tsv test.yml)
  assertEquals "$expected" "$X"
}

testOutputXml() {
  cat >test.yml <<EOL
a: {b: {c: ["cat"]}}
EOL

  read -r -d '' expected << EOM
<a>
  <b>
    <c>cat</c>
  </b>
</a>
EOM

  X=$(./yq e --output-format=xml test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea --output-format=xml test.yml)
  assertEquals "$expected" "$X"
}

testOutputXmlShort() {
  cat >test.yml <<EOL
a: {b: {c: ["cat"]}}
EOL

  read -r -d '' expected << EOM
<a>
  <b>
    <c>cat</c>
  </b>
</a>
EOM

  X=$(./yq e --output-format=x test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea --output-format=x test.yml)
  assertEquals "$expected" "$X"
}

testOutputKYaml() {
  cat >test.yml <<'EOL'
# leading
a: 1 # a line
# head b
b: 2
c:
  # head d
  - d # d line
EOL

  read -r -d '' expected <<'EOM'
# leading
{
  a: 1, # a line
  # head b
  b: 2,
  c: [
    # head d
    "d", # d line
  ],
}
EOM

  X=$(./yq e --output-format=kyaml test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea --output-format=kyaml test.yml)
  assertEquals "$expected" "$X"
}

testOutputKYamlShort() {
  cat >test.yml <<EOL
a: b
EOL

  read -r -d '' expected <<'EOM'
{
  a: "b",
}
EOM

  X=$(./yq e -o=ky test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea -o=ky test.yml)
  assertEquals "$expected" "$X"
}

testOutputXmComplex() {
  cat >test.yml <<EOL
a: {b: {c: ["cat", "dog"], +@f: meow}}
EOL

  read -r -d '' expected << EOM
<a>
  <b f="meow">
    <c>cat</c>
    <c>dog</c>
  </b>
</a>
EOM

  X=$(./yq e --output-format=x test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq ea --output-format=x test.yml)
  assertEquals "$expected" "$X"
}

testLuaOutputPretty() {
  cat >test.yml <<EOL
animals:
  cat: meow
EOL

  read -r -d '' expected << EOM
return {
	["animals"] = {
		["cat"] = "meow";
	};
};
EOM

  X=$(./yq e --output-format=lua test.yml)
  assertEquals "$expected" "$X"

  X=$(./yq e --output-format=lua --prettyPrint test.yml)
  assertEquals "$expected" "$X"

}

testLuaOutputSubset() {
  cat >test.yml <<EOL
animals:
  cat: meow
EOL

  read -r -d '' expected << EOM
return {
	["cat"] = "meow";
};
EOM

  X=$(./yq e --output-format=lua '.animals' test.yml)
  assertEquals "$expected" "$X"

}

testLuaUnsafeScalars() {
  cat >test.yml <<'EOL'
x: !!float 'print("INJECTED") or 1'
EOL

  for command in e ea; do
    result=$(./yq "$command" -o=lua '.' test.yml 2>&1)
    assertEquals 1 "$?"
    assertContains "$result" "--security-allow-unsafe-lua-scalars"

    result=$(./yq "$command" -o=lua --security-allow-unsafe-lua-scalars '.' test.yml)
    assertEquals 0 "$?"
    assertContains "$result" 'print("INJECTED") or 1'
  done
}

testIniUnsafeEncoding() {
  for command in e ea; do
    echo '{"s":{"[evil]":"v"}}' >test.yml
    result=$(./yq "$command" -o=ini '.' test.yml 2>&1)
    assertEquals 1 "$?"
    assertContains "$result" "use --security-allow-unsafe-ini-encoding"

    result=$(./yq "$command" -o=ini --security-allow-unsafe-ini-encoding '.' test.yml)
    assertEquals 0 "$?"
    assertEquals '[s]
[evil] = v' "$result"

    result=$(./yq "$command" -i -o=ini '.' test.yml 2>&1)
    assertEquals 1 "$?"
    assertContains "$result" "use --security-allow-unsafe-ini-encoding"
    assertEquals '{"s":{"[evil]":"v"}}' "$(cat test.yml)"

    ./yq "$command" -i -o=ini --security-allow-unsafe-ini-encoding '.' test.yml
    assertEquals 0 "$?"
    assertEquals '[s]
[evil] = v' "$(cat test.yml)"
  done
}

testHclUnquotedExpressions() {
  cat >test.yml <<'EOL'
shouty: upper(var.name)
greeting: "Hello, ${var.name}!"
EOL

  for command in e ea; do
    result=$(./yq "$command" -o=hcl '.' test.yml)
    assertEquals 0 "$?"
    assertEquals 'shouty = "upper(var.name)"
greeting = "Hello, $${var.name}!"' "$result"

    result=$(./yq "$command" -o=hcl --security-allow-unquoted-hcl-expressions '.' test.yml)
    assertEquals 0 "$?"
    assertEquals 'shouty = upper(var.name)
greeting = "Hello, ${var.name}!"' "$result"
  done
}

testHclPrettyPrintKeepsTemplates() {
  cat >test.yml <<'EOL'
name = "${var.env}-app"
size = var.size
text = "var.size"
list = ["${var.c}", "$${d}"]
EOL
  expected=$(cat test.yml)

  for command in e ea; do
    result=$(./yq "$command" -p=hcl -o=hcl -P '.' test.yml 2>&1)
    assertEquals 0 "$?"
    assertEquals "$expected" "$result"

    result=$(./yq "$command" -p=hcl -o=hcl '... style=""' test.yml 2>&1)
    assertEquals 0 "$?"
    assertEquals "$expected" "$result"
  done

  ./yq -i -p=hcl -o=hcl -P '.' test.yml
  assertEquals 0 "$?"
  assertEquals "$expected" "$(cat test.yml)"
}

testTomlRootValuesStayInRoot() {
  for command in e ea; do
    printf 'k = [{x = 1}, {x = 2}]\nz = 1\n' >test.yml
    ./yq "$command" -i -p=toml -o=toml '.' test.yml
    assertEquals 0 "$?"
    assertEquals '{"k":[{"x":1},{"x":2}],"z":1}' "$(./yq -p=toml -o=json -I=0 'sort_keys(.)' test.yml)"
  done
}

testHclUnchangedValuesKeepExpressions() {
  expected=$(printf 'size = var.small\nname = "${var.env}-app"\nlit = "$${x}"')
  for command in e ea; do
    echo "$expected" >test.yml
    ./yq "$command" -i -p=hcl -o=hcl '(.. | select(tag == "!!str")) |= sub("nginx:1.0", "nginx:2.0")' test.yml
    assertEquals 0 "$?"
    assertEquals "$expected" "$(cat test.yml)"

    result=$(LIT='${x}' ./yq "$command" -p=hcl -o=hcl '.lit = strenv(LIT) | .name |= sub("app", "app")' test.yml 2>&1)
    assertEquals "$(printf 'size = var.small\nname = "${var.env}-app"\nlit = "${x}"')" "$result"

    result=$(./yq "$command" -p=hcl -o=hcl '.lit += "-y" | .lit style="double"' test.yml 2>&1)
    assertEquals "$(printf 'size = var.small\nname = "${var.env}-app"\nlit = "$${x}-y"')" "$result"
  done
}

testHclStringsReplaceExpressions() {
  for command in e ea; do
    printf 'size = var.small\n' >test.yml
    ./yq "$command" -i -p=hcl -o=hcl '.size = "var.large"' test.yml
    assertEquals 0 "$?"
    assertEquals 'size = var.large' "$(cat test.yml)"

    echo '.size = "var.file"' >test-expression.yml
    result=$(./yq "$command" -p=hcl -o=hcl --from-file test-expression.yml test.yml 2>&1)
    assertEquals 'size = var.file' "$result"

    result=$(NEW='var.env' ./yq "$command" -p=hcl -o=hcl '.size = strenv(NEW)' test.yml 2>&1)
    assertEquals 'size = var.env' "$result"

    result=$(NEW='[0]' ./yq "$command" -p=hcl -o=hcl '.size += strenv(NEW) | .size |= sub("large", "huge")' test.yml 2>&1)
    assertEquals 'size = var.huge[0]' "$result"

    result=$(NEW='var.env' ./yq "$command" --security-disable-env-ops -p=hcl -o=hcl '.size = strenv(NEW)' test.yml 2>&1)
    assertEquals 1 "$?"
    assertContains "$result" "env operations have been disabled"
  done

  printf 'size = var.small\n' >test.yml
  assertEquals 'size = us-east-1' "$(./yq -p=hcl -o=hcl '.size = "us-east-1"' test.yml 2>&1)"
  assertEquals 'size = "us-east-1"' "$(./yq -p=hcl -o=hcl '.size = "us-east-1" | .size style="double"' test.yml 2>&1)"
  assertEquals 'size = 5' "$(./yq -p=hcl -o=hcl '.size = 5' test.yml 2>&1)"

  assertEquals 'size = "${var.a}-b"' "$(./yq -p=hcl -o=hcl '.size = "${var.a}-b" | .size style="double"' test.yml 2>&1)"

  echo 'size: var.yaml' >test-data.yml
  result=$(./yq -p=hcl -o=hcl '. *= load("test-data.yml")' test.yml 2>&1)
  assertEquals 0 "$?"
  assertEquals 'size = var.yaml' "$result"

  result=$(./yq -p=hcl -o=hcl --security-disable-file-ops '. *= load("test-data.yml")' test.yml 2>&1)
  assertEquals 1 "$?"
}

testHclEditingDependsOnTheFormats() {
  add='.size = "var.a" | .text = "web" | .set = "web" | .set style=""'
  code=$(printf 'size = var.a\ntext = "web"\nset = web')
  text=$(printf 'size = "var.a"\ntext = "web"\nset = "web"')
  for command in e ea; do
    assertEquals "$code" "$(./yq "$command" -n -o=hcl "$add" 2>&1)"

    printf 'size = "a"\n' >test-edit.hcl
    assertEquals "$code" "$(./yq "$command" "del(.size) | $add" test-edit.hcl 2>&1)"
    assertEquals "$code" "$(./yq "$command" -p=hcl -o=hcl "del(.size) | $add" - 2>&1 <test-edit.hcl)"
    ./yq "$command" -i "del(.size) | $add" test-edit.hcl
    assertEquals "$code" "$(cat test-edit.hcl)"

    echo '{}' >test-edit.json
    assertEquals "$text" "$(./yq "$command" -o=hcl "$add" test-edit.json 2>/dev/null)"
    assertEquals "$text" "$(./yq "$command" -p=yaml -o=hcl "$add" - 2>/dev/null <test-edit.json)"
  done

  # clearing other styles must not turn changed text into code
  printf 'size = "a"\ntags = { a = 1 }\n' >test-edit.hcl
  assertEquals "$(printf 'size = "b"\ntags {\n  a = 1\n}')" "$(./yq -P '.size = "b"' test-edit.hcl 2>&1)"
  rm -f test-edit.hcl test-edit.json
}

testHclExpressionsFromOtherHclFilesAreKept() {
  printf 'size = var.small\nname = "a"\n' >test.yml
  printf 'size = var.other\n' >test-other.yml
  result=$(./yq ea -p=hcl -o=hcl 'select(fi == 0) * select(fi == 1)' test.yml test-other.yml 2>&1)
  assertEquals "$(printf 'size = var.other\nname = "a"')" "$result"

  printf 'note = "$${file(1)} "\nsize = var.other\n' >test-other.yml
  result=$(./yq ea -p=hcl -o=hcl '(select(fi == 1) | (.note |= trim | .size += "[0]")) as $b | select(fi == 0) | .size = $b.note | .name = $b.size' test.yml test-other.yml 2>/dev/null)
  assertEquals "$(printf 'size = "$${file(1)}"\nname = var.other[0]')" "$result"
}

testHclFromOtherFormatsIsQuoted() {
  echo '{"size": "file(1)", "name": "a"}' >test.yml
  echo '{"size": "file(2)", "name": "${b}"}' >test-other.yml
  expected=$(printf 'size = "file(2)"\nname = "$${b}"')
  for flags in '' '-P'; do
    # shellcheck disable=SC2086
    result=$(./yq ea $flags -p=json -o=hcl '. as $item ireduce ({}; . * $item)' test.yml test-other.yml 2>/dev/null)
    assertEquals "$expected" "$result"
    # shellcheck disable=SC2086
    result=$(./yq $flags -p=json -o=hcl '. *= load("test-other.yml")' test.yml 2>/dev/null)
    assertEquals "$expected" "$result"
    # shellcheck disable=SC2086
    result=$(./yq $flags -p=json -o=hcl '.size = "var.x" | .size |= sub("x", "y")' test.yml 2>/dev/null)
    assertEquals "$(printf 'size = "var.y"\nname = "a"')" "$result"
  done
}

testHclRejectsInvalidIdentifiers() {
  result=$(echo '{"a = 1\nb": 1}' | ./yq -p=json -o=hcl '.' 2>&1)
  assertEquals 1 "$?"
  assertContains "$result" "is not a valid HCL identifier"
}

source ./scripts/shunit2
