#!/bin/bash

setUp() {
  rm -f test*.yml test*.xml test*.md 2>/dev/null || true
}

testSortKeysAtEveryDepth() {
  printf '# top\n\nb:\n  - z: 1\n    # about y\n    y: [3, 1] # numbers\na: 2\n' >test.yml
  read -r -d '' expected <<EOM
# top

a: 2
b:
  - # about y
    y: [3, 1] # numbers
    z: 1
EOM
  assertEquals "$expected" "$(./yq --sort-keys test.yml)"
  assertEquals "$expected" "$(./yq -S '.' test.yml)"
  assertEquals "$expected" "$(./yq ea -S '.' test.yml)"
  assertEquals "$(cat test.yml)" "$(./yq '.' test.yml)"
}

testSortKeysWithAnyExpression() {
  printf 'b: {d: 1, c: 2}\na: 3\n' >test.yml
  assertEquals '{"c":2,"d":1}
{"a":3,"b":{"c":2,"d":1}}
{"a":3,"b":{"c":2,"d":1}}
3' "$(./yq -S -o=json -I=0 '.b, ., ., .a' test.yml)"
  assertEquals '{"a":1,"b":2}' "$(./yq -n -S -o=json -I=0 '{"b": 2, "a": 1}')"
  echo '.b | .a = 5' >test-expression.yml
  assertEquals '{a: 5, c: 2, d: 1}' "$(./yq -S --from-file test-expression.yml test.yml)"
  assertEquals 'a: 5
c: 2
d: 1' "$(./yq -S -P --from-file test-expression.yml test.yml)"
}

testSortKeysNulOutput() {
  assertEquals '{a: 1, b: 2}|{c: 1, d: 2}|' "$(./yq -n -S -0 '({"b": 2, "a": 1}, {"d": 2, "c": 1}) | . style="flow"' | tr '\0' '|')"
}

testSortKeysInPlace() {
  printf 'b: 1\na: 2\n---\nd: 1\nc: 2\n' >test.yml
  ./yq -i -S '.' test.yml
  assertEquals 'a: 2
b: 1
---
c: 2
d: 1' "$(cat test.yml)"
}

testSortKeysFrontMatter() {
  printf -- '---\nb: 1\na: 2\n---\nzebra\napple\n' >test.md
  ./yq -i -S --front-matter=process '.' test.md
  assertEquals '---
a: 2
b: 1
---
zebra
apple' "$(cat test.md)"
}

testSortKeysSplit() {
  printf 'b: 1\na: x\n---\nd: 1\na: y\n' >test.yml
  ./yq -S -s '"test_" + $index + "_" + (keys | .[0]) + "_" + .a' test.yml
  assertEquals 'a: x
b: 1' "$(cat test_0_b_x.yml)"
  assertEquals '---
a: y
d: 1' "$(cat test_1_d_y.yml)"
}

testSortKeysSplitNamesOfNestedResults() {
  printf 'b: {z: 1, y: 2}\na: 3\n' >test.yml
  ./yq -S -s '"test_" + $index + "_" + (keys | .[0])' '., .b' test.yml
  assertEquals 'a: 3
b: {y: 2, z: 1}' "$(cat test_0_b.yml)"
  assertEquals '{y: 2, z: 1}' "$(cat test_1_z.yml)"
}

testSortKeysKeepsMergedValues() {
  printf 'x: &x {k: 1, j: 2}\na:\n  k: 3\n  <<: *x\n' >test.yml
  assertEquals '{"a":{"j":2,"k":1},"x":{"j":2,"k":1}}' "$(./yq -S -o=json -I=0 --yaml-fix-merge-anchor-to-spec=false '.' test.yml 2>/dev/null)"
  assertEquals '{"a":{"j":2,"k":3},"x":{"j":2,"k":1}}' "$(./yq -S -o=json -I=0 --yaml-fix-merge-anchor-to-spec '.' test.yml)"
}

testSortKeysAliasBeforeAnchor() {
  printf 'c: &c 0\na: *c\n' >test.yml
  X=$(./yq -i -S '.' test.yml 2>&1)
  assertEquals 1 "$?"
  assertEquals 'Error: cannot sort keys, as alias *c would refer to a different anchor or come before its own; expand the aliases first with explode(.)' "$X"
  assertEquals 'c: &c 0
a: *c' "$(cat test.yml)"
  assertEquals 'a: 0
c: 0' "$(./yq -S 'explode(.)' test.yml)"
}

testSortKeysXml() {
  printf '<?xml version="1.0"?>\n<!DOCTYPE z>\n<z><b id="1" aa="2">t</b><a>1</a></z>\n' >test.xml
  assertEquals '<?xml version="1.0"?>
<!DOCTYPE z>
<z>
  <a>1</a>
  <b aa="2" id="1">t</b>
</z>' "$(./yq -S '.' test.xml)"
}

assertSorted() {
  assertEquals "$1" "$3" "$(printf '%b' "$2" | ./yq -S -p "$1" -o "$1" '.')"
}

testSortKeysToml() {
  # values that belong to the root have to stay above the tables
  assertSorted toml 'z = 1\n[b]\nq = 1\n[b.a]\nx = 1\n[a]\ny = 2\n# about c\nc = {f = 1, e = 2}\n[[c]]\ng = 1\nd = 2\n' 'z = 1

[a]
# about c
c = { e = 2, f = 1 }
y = 2

[b]
q = 1

[b.a]
x = 1

[[c]]
d = 2
g = 1'
}

testSortKeysTomlInlineTablesStayInTheRoot() {
  assertSorted toml 'z = { x = 1 }\n[a]\nk = 1\n' 'z = { x = 1 }

[a]
k = 1'
  assertSorted toml 'z = 1\nb = [{x = 1}]\ny = {x = 1}\n[a]\nk = 1\n' 'z = 1
y = { x = 1 }

[[b]]
x = 1

[a]
k = 1'
}

testSortKeysHcl() {
  assertSorted hcl 'z = 1\nresource "b" "a" {\n  y = 1\n  # about x\n  x = 2\n}\nresource "a" "a" {\n  y = 1\n}\na = 2\n' 'a = 2
resource "a" "a" {
  y = 1
}
resource "b" "a" {
  # about x
  x = 2
  y = 1
}
z = 1'
}

testSortKeysCsv() {
  assertSorted csv 'b,a\n1,2\n3,4\n' 'a,b
2,1
4,3'
  assertEquals 'a,b
2,1
4,3' "$(./yq -n -S -o=csv '[{"b": 1, "a": 2}, {"a": 4, "b": 3}]')"
}

testSortKeysIni() {
  # keys outside of a section have to stay above the sections
  assertSorted ini 'z=1\n[b]\ny=1\nx=2\n[a]\nq=1\n' 'z = 1

[a]
q = 1

[b]
x = 2
y = 1'
}

source ./scripts/shunit2
