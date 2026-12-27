#!/bin/bash

setUp() {
  rm test*.yml || true
  rm -rf test_dir* || true
}

testBasicSplitWithName() {
  cat >test.yml <<EOL
a: test_doc1
--- 
a: test_doc2
EOL

  ./yq e test.yml -s ".a"

  doc1=$(cat test_doc1.yml)
  
  assertEquals "a: test_doc1" "$doc1"

  doc2=$(cat test_doc2.yml)
  read -r -d '' expectedDoc2 << EOM
---
a: test_doc2
EOM
  assertEquals "$expectedDoc2" "$doc2"
}

testBasicSplitWithNameCustomExtension() {
  rm test*.yaml || true
  cat >test.yml <<EOL
a: test_doc1
--- 
a: test_doc2
EOL

  ./yq e test.yml -s '.a + ".yaml"'

  doc1=$(cat test_doc1.yaml)
  
  assertEquals "a: test_doc1" "$doc1"

  doc2=$(cat test_doc2.yaml)
  read -r -d '' expectedDoc2 << EOM
---
a: test_doc2
EOM
  assertEquals "$expectedDoc2" "$doc2"
}




testSplitFromFile() {
  cat >test.yml <<EOL
a: test_doc1
--- 
a: test_doc2
EOL

cat >test_splitExp.yml <<EOL
.a
EOL

  ./yq test.yml --split-exp-file test_splitExp.yml

  doc1=$(cat test_doc1.yml)
  
  assertEquals "a: test_doc1" "$doc1"

  doc2=$(cat test_doc2.yml)
  read -r -d '' expectedDoc2 << EOM
---
a: test_doc2
EOM
  assertEquals "$expectedDoc2" "$doc2"
}

testBasicSplitWithNameEvalAll() {
  cat >test.yml <<EOL
a: test_doc1
--- 
a: test_doc2
EOL

  ./yq ea test.yml -s ".a"

  doc1=$(cat test_doc1.yml)
  
  assertEquals "a: test_doc1" "$doc1"

  doc2=$(cat test_doc2.yml)
  read -r -d '' expectedDoc2 << EOM
---
a: test_doc2
EOM
  assertEquals "$expectedDoc2" "$doc2"
}

testBasicSplitWithIndex() {
  cat >test.yml <<EOL
a: test_doc1
--- 
a: test_doc2
EOL

  ./yq e test.yml -s '"test_" + $index'

  doc1=$(cat test_0.yml)
  
  assertEquals "a: test_doc1" "$doc1"

  doc2=$(cat test_1.yml)
  read -r -d '' expectedDoc2 << EOM
---
a: test_doc2
EOM
  assertEquals "$expectedDoc2" "$doc2"
}

testBasicSplitWithIndexEvalAll() {
  cat >test.yml <<EOL
a: test_doc1
--- 
a: test_doc2
EOL

  ./yq ea test.yml -s '"test_" + $index'

  doc1=$(cat test_0.yml)
  
  assertEquals "a: test_doc1" "$doc1"

  doc2=$(cat test_1.yml)
  read -r -d '' expectedDoc2 << EOM
---
a: test_doc2
EOM
  assertEquals "$expectedDoc2" "$doc2"
}


testArraySplitWithNameNoSeparators() {
  cat >test.yml <<EOL
- name: test_fred
  age: 35
- name: test_catherine
  age: 37
EOL

  ./yq e --no-doc -s ".name"  ".[]" test.yml 

  doc1=$(cat test_fred.yml)
  read -r -d '' expectedDoc1 << EOM
name: test_fred
age: 35
EOM

  assertEquals "$expectedDoc1" "$doc1"

  doc2=$(cat test_catherine.yml)
  read -r -d '' expectedDoc2 << EOM
name: test_catherine
age: 37
EOM
  assertEquals "$expectedDoc2" "$doc2"
}

testArraySplitWithNameNoSeparatorsEvalAll() {
  cat >test.yml <<EOL
- name: test_fred
  age: 35
- name: test_catherine
  age: 37
EOL

cat >test2.yml <<EOL
- name: test_mike
  age: 564
EOL

  ./yq ea --no-doc -s ".name"  ".[]" test.yml test2.yml

  doc1=$(cat test_fred.yml)
  read -r -d '' expectedDoc1 << EOM
name: test_fred
age: 35
EOM

  assertEquals "$expectedDoc1" "$doc1"

  doc2=$(cat test_catherine.yml)
  read -r -d '' expectedDoc2 << EOM
name: test_catherine
age: 37
EOM
  assertEquals "$expectedDoc2" "$doc2"


  doc3=$(cat test_mike.yml)
  read -r -d '' expectedDoc3 << EOM
name: test_mike
age: 564
EOM
  assertEquals "$expectedDoc3" "$doc3"
}

testSplitWithDirectories() {
  cat >test.yml <<EOL
f: test_dir1/test_file1
---
f: test_dir2/dir22/test_file2
---
f: test_file3
EOL

  ./yq e --no-doc -s ".f" test.yml

  doc1=$(cat test_dir1/test_file1.yml)
  assertEquals "f: test_dir1/test_file1" "$doc1"
  doc2=$(cat test_dir2/dir22/test_file2.yml)
  assertEquals "f: test_dir2/dir22/test_file2" "$doc2"
  doc3=$(cat test_file3.yml)
  assertEquals "f: test_file3" "$doc3"
}

testSplitKeepsExistingFileWhenEncodingFails() {
  mkdir test_dir1
  echo "old a" > test_dir1/a.xml
  echo "old b" > test_dir1/b.xml
  cat >test.yml <<EOL
n: a
---
n: b
"x y": 1
---
n: c
EOL

  for flag in "" "--security-allow-write-any-path"; do
    # shellcheck disable=SC2086
    result=$(./yq $flag -o xml -s '"test_dir1/" + .n + ".xml"' test.yml 2>&1)
    assertEquals "exit code" 1 $?
    assertEquals 'Error: cannot use "x y" as an XML element name' "$result"
    assertEquals "earlier result" "<n>a</n>" "$(cat test_dir1/a.xml)"
    assertEquals "failed result" "old b" "$(cat test_dir1/b.xml)"
    assertEquals "no other files" "a.xml b.xml" "$(ls -A test_dir1 | xargs)"
  done
}

testSplitCreatesNoFileWhenEncodingFails() {
  mkdir test_dir1

  for flag in "" "--security-allow-write-any-path"; do
    # shellcheck disable=SC2086
    result=$(echo 'v: .nan' | ./yq $flag -o json -s '"test_dir1/sub/new"' 2>&1)
    assertEquals "exit code" 1 $?
    assertContains "$result" ".nan"
    assertEquals "no files" "" "$(ls -A test_dir1)"
  done
}

testSplitKeepsExistingFileWhenNulOutputFails() {
  mkdir test_dir1
  echo "old" > test_dir1/a.yml

  result=$(echo '"a\0b"' | ./yq -0 -s '"test_dir1/a"' 2>&1)
  assertEquals "exit code" 1 $?
  assertContains "$result" "contains NUL char"
  assertEquals "old" "$(cat test_dir1/a.yml)"
}

source ./scripts/shunit2
