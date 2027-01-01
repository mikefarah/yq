//go:build !yq_notoml

package yqlib

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/fatih/color"
	"github.com/mikefarah/yq/v4/test"
)

var sampleTable = `
var = "x"

[owner.contact]
name = "Tom Preston-Werner"
age = 36
`

var tableArrayBeforeOwners = `
[[owner.addresses]]
street = "first street"

[owner]
name = "Tom Preston-Werner"
`

var expectedTableArrayBeforeOwners = `owner:
  addresses:
    - street: first street
  name: Tom Preston-Werner
`

var sampleTableExpected = `var: x
owner:
  contact:
    name: Tom Preston-Werner
    age: 36
`

var doubleArrayTable = `
[[fruits]]
name = "apple"
[[fruits.varieties]]  # nested array of tables
name = "red delicious"`

var doubleArrayTableExpected = `fruits:
  - name: apple
    varieties:
      - name: red delicious
`

var doubleArrayTableMultipleEntries = `
[[fruits]]
name = "banana"
[[fruits]]
name = "apple"
[[fruits.varieties]]  # nested array of tables
name = "red delicious"`

var doubleArrayTableMultipleEntriesExpected = `fruits:
  - name: banana
  - name: apple
    varieties:
      - name: red delicious
`

var doubleArrayTableNothingAbove = `
[[fruits.varieties]]  # nested array of tables
name = "red delicious"`

var doubleArrayTableNothingAboveExpected = `fruits:
  varieties:
    - name: red delicious
`

var doubleArrayTableEmptyAbove = `
[[fruits]]
[[fruits.varieties]]  # nested array of tables
name = "red delicious"`

var doubleArrayTableEmptyAboveExpected = `fruits:
  - varieties:
      - name: red delicious
`

var emptyArrayTableThenTable = `
[[fruits]]
[animals]
[[fruits.varieties]]  # nested array of tables
name = "red delicious"`

var emptyArrayTableThenTableExpected = `fruits:
  - varieties:
      - name: red delicious
animals: {}
`

var arrayTableThenArray = `
[[rootA.kidB]]
cat = "meow"

[rootA.kidB.kidC]
dog = "bark"`

var arrayTableThenArrayExpected = `rootA:
  kidB:
    - cat: meow
      kidC:
        dog: bark
`

var sampleArrayTable = `
[owner.contact]
name = "Tom Preston-Werner"
age = 36

[[owner.addresses]]
street = "first street"
suburb = "ok"

[[owner.addresses]]
street = "second street"
suburb = "nice"
`

var sampleArrayTableExpected = `owner:
  contact:
    name: Tom Preston-Werner
    age: 36
  addresses:
    - street: first street
      suburb: ok
    - street: second street
      suburb: nice
`

var emptyTable = `
[dependencies]
`

var emptyTableExpected = "dependencies: {}\n"

var multipleEmptyTables = `
[firstEmptyTable]
[firstTableWithContent]
key = "value"
[secondEmptyTable]
[thirdEmptyTable]
[secondTableWithContent]
key = "value"
[fourthEmptyTable]
[fifthEmptyTable]
`

var expectedMultipleEmptyTables = `firstEmptyTable: {}
firstTableWithContent:
  key: value
secondEmptyTable: {}
thirdEmptyTable: {}
secondTableWithContent:
  key: value
fourthEmptyTable: {}
fifthEmptyTable: {}
`

var sampleWithHeader = `
[servers]

[servers.alpha]
ip = "10.0.0.1"
`

var expectedSampleWithHeader = `servers:
  alpha:
    ip: 10.0.0.1
`

// Roundtrip fixtures
var rtInlineTableAttr = `name = { first = "Tom", last = "Preston-Werner" }
`

var rtDatesAndTimes = `odt = 1979-05-27T07:32:00-08:00
ldt = 1979-05-27T07:32:00
ld = 1979-05-27
lt = 07:32:00
`

var rtTableSection = `[owner.contact]
name = "Tom"
age = 36
`

var rtArrayOfTables = `[[fruits]]
name = "apple"
[[fruits.varieties]]
name = "red delicious"
`

var rtArraysAndScalars = `A = ["hello", ["world", "again"]]
B = 12
`

var rtSimple = `A = "hello"
B = 12
`

var rtDeepPaths = `[person]
name = "hello"
address = "12 cat st"
`

var rtEmptyArray = `A = []
`

var rtEmptyArrayInTable = `[features]
my-feature = []
`

var rtMixedEmptyArraysInTable = `[features]
my-other-feature = []
my-feature = ["my-other-feature"]
`

var yamlEmptyArrayInTable = `features:
  my-feature: []
`

var expectedTomlEmptyArrayInTable = `[features]
my-feature = []
`

var yamlMixedEmptyArraysInTable = `features:
  my-other-feature: []
  my-feature:
    - my-other-feature
`

var expectedTomlMixedEmptyArraysInTable = `[features]
my-other-feature = []
my-feature = ["my-other-feature"]
`

var issue2688SampleToml = `[project]
name = "some-project"
version = "0.5.1"
authors = [{name = "Author", email = "author@example.com"}]
license = { file = "LICENSE" }
readme = "README.md"
`

var issue2688SampleExpected = `[project]
name = "some-project"
version = "0.5.2"
authors = [{ name = "Author", email = "author@example.com" }]
license = { file = "LICENSE" }
readme = "README.md"
`

var rtSampleTable = `var = "x"

[owner.contact]
name = "Tom Preston-Werner"
age = 36
`

var rtEmptyTable = `[dependencies]
`

var rtComments = `# This is a comment
A = "hello"  # inline comment
B = 12

# Table comment
[person]
name = "Tom"  # name comment
`

// Reproduce bug for https://github.com/mikefarah/yq/issues/2588
// Bug: standalone comments inside a table cause subsequent key-values to be assigned at root.
var issue2588RustToolchainWithComments = `[owner]
# comment
name = "Tomer"
`

var tableWithComment = `[owner]
# comment
[things]
`

var sampleFromWeb = `# This is a TOML document
title = "TOML Example"

[owner]
name = "Tom Preston-Werner"
dob = 1979-05-27T07:32:00-08:00

[database]
enabled = true
ports = [8000, 8001, 8002]
data = [["delta", "phi"], [3.14]]
temp_targets = { cpu = 79.5, case = 72.0 }

# [servers] yq can't do this one yet
[servers.alpha]
ip = "10.0.0.1"
role = "frontend"

[servers.beta]
ip = "10.0.0.2"
role = "backend"
`

var subArrays = `
[[array]]

[[array.subarray]]

[[array.subarray.subsubarray]]
`

var tomlTableWithComments = `[section]
the_array = [
  # comment
  "value 1",

  # comment
  "value 2",
]
`

var expectedSubArrays = `array:
  - subarray:
      - subsubarray:
          - {}
`

// Keys with special characters that require quoting in TOML
var rtSpecialKeyInlineTable = `host = { "http://sealos.hub:5000" = { capabilities = ["pull", "resolve", "push"], skip_verify = true } }
`

var rtSpecialKeyTableSection = `["/tmp/blah"]
value = "hello"
`

var rtSpecialKeyDottedTableSection = `[servers."http://localhost:8080"]
ip = "127.0.0.1"
`

var rtCommentBeforeInlineTable = `[a]
x = 1

[t.d]
# c1
# c2
g = { v = "0.20", o = true }  # trailing

[t.e]
y = 1
`

var rtCommentBeforeRootInlineTable = `# top
k = { a = 1 }

[t]
n = {  }
`

var rtCommentBeforeArrayOfInlineTables = `[t]
# c1
arr = [{ x = 1 }, { x = "é" }]
`

var commentBeforeInlineTable = `[t]
# c1
g = { v = "a", o = true }
`

var expectedCommentBeforeInlineTable = `t:
  g:
    # c1
    v: a
    o: true
`

var tomlScenarios = []formatScenario{
	{
		skipDoc:     true,
		description: "appended table entries retain comments and nested arrays",
		input: `[[package]]
name = "first"
[[package.wheels]]
url = "first.whl" # first wheel
[[package.wheels]]
url = "second.whl" # second wheel
[[package]]
name = "second"
[[package.wheels]]
url = "third.whl" # third wheel
`,
		expected: `package:
  - name: first
    wheels:
      - url: first.whl # first wheel
      - url: second.whl # second wheel
  - name: second
    wheels:
      - url: third.whl # third wheel
`,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "blank",
		input:        "",
		expected:     "",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "table array before owners",
		input:        tableArrayBeforeOwners,
		expected:     expectedTableArrayBeforeOwners,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "datetime",
		input:        "A = 1979-05-27T07:32:00-08:00",
		expected:     "A: 1979-05-27T07:32:00-08:00\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "local date",
		input:        "A = 1979-05-27",
		expected:     "A: 1979-05-27\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "local time",
		input:        "A = 07:32:00",
		expected:     "A: !!timestamp 07:32:00\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "local datetime",
		input:        "A = 1979-05-27T07:32:00",
		expected:     "A: !!timestamp 1979-05-27T07:32:00\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "local datetime with fractional seconds",
		input:        "A = 1979-05-27T00:32:00.999999",
		expected:     "A: !!timestamp 1979-05-27T00:32:00.999999\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "local date and time values are tagged as timestamps",
		input:        "a = 1979-05-27\nb = 07:32:00\nc = 1979-05-27T07:32:00\n",
		expression:   "[.a, .b, .c] | map(tag) | join(\",\")",
		expected:     "!!timestamp,!!timestamp,!!timestamp\n",
		scenarioType: "decode",
	},
	{
		skipDoc:       true,
		description:   "blank",
		input:         `A = "hello`,
		expectedError: `bad file 'sample.yml': unterminated basic string`,
		scenarioType:  "decode-error",
	},
	{
		description:  "Parse: Simple",
		input:        "A = \"hello\"\nB = 12\n",
		expected:     "A: hello\nB: 12\n",
		scenarioType: "decode",
	},
	{
		description:  "Parse: Deep paths",
		input:        "person.name = \"hello\"\nperson.address = \"12 cat st\"\n",
		expected:     "person:\n  name: hello\n  address: 12 cat st\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Parse: include key information",
		input:        "person.name = \"hello\"\nperson.address = \"12 cat st\"\n",
		expression:   ".person.name | key",
		expected:     "name\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Parse: include parent information",
		input:        "person.name = \"hello\"\nperson.address = \"12 cat st\"\n",
		expression:   ".person.name | parent",
		expected:     "name: hello\naddress: 12 cat st\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Parse: include path information",
		input:        "person.name = \"hello\"\nperson.address = \"12 cat st\"\n",
		expression:   ".person.name | path",
		expected:     "- person\n- name\n",
		scenarioType: "decode",
	},
	{
		description:  "Encode: Scalar",
		input:        "person.name = \"hello\"\nperson.address = \"12 cat st\"\n",
		expression:   ".person.name",
		expected:     "hello\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		input:        `A.B = "hello"`,
		expected:     "A:\n  B: hello\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "bool",
		input:        `A = true`,
		expected:     "A: true\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "bool false",
		input:        `A = false `,
		expected:     "A: false\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "number",
		input:        `A = 3 `,
		expected:     "A: 3\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "number",
		input:        `A = 0xDEADBEEF`,
		expression:   " .A += 1",
		expected:     "A: 0xDEADBEF0\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "float",
		input:        `A = 6.626e-34`,
		expected:     "A: 6.626e-34\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "empty arraY",
		input:        `A = []`,
		expected:     "A: []\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "array",
		input:        `A = ["hello", ["world", "again"]]`,
		expected:     "A:\n  - hello\n  - - world\n    - again\n",
		scenarioType: "decode",
	},
	{
		description:  "Parse: inline table",
		input:        `name = { first = "Tom", last = "Preston-Werner" }`,
		expected:     "name:\n  first: Tom\n  last: Preston-Werner\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		input:        sampleTable,
		expected:     sampleTableExpected,
		scenarioType: "decode",
	},
	{
		description:  "Parse: Array Table",
		input:        sampleArrayTable,
		expected:     sampleArrayTableExpected,
		scenarioType: "decode",
	},
	{
		description:  "Parse: Array of Array Table",
		input:        doubleArrayTable,
		expected:     doubleArrayTableExpected,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Parse: Array of Array Table; nothing above",
		input:        doubleArrayTableNothingAbove,
		expected:     doubleArrayTableNothingAboveExpected,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Parse: Array of Array Table; empty above",
		input:        doubleArrayTableEmptyAbove,
		expected:     doubleArrayTableEmptyAboveExpected,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Parse: Array of Array Table; multiple entries",
		input:        doubleArrayTableMultipleEntries,
		expected:     doubleArrayTableMultipleEntriesExpected,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Parse: Array of Array Table; then table; then array table",
		input:        emptyArrayTableThenTable,
		expected:     emptyArrayTableThenTableExpected,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Parse: Array of Array Table; then table",
		input:        arrayTableThenArray,
		expected:     arrayTableThenArrayExpected,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: root values after an array of inline tables",
		input:        "k = [{ x = 1 }, { x = 2 }]\n# about z\nz = 1\ni = { q = 1 }\n\n[t]\ny = 2\n",
		expression:   ".",
		expected:     "# about z\nz = 1\ni = { q = 1 }\n\n[[k]]\nx = 1\n[[k]]\nx = 2\n\n[t]\ny = 2\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Parse: Empty Table",
		input:        emptyTable,
		expected:     emptyTableExpected,
		scenarioType: "decode",
	},
	{
		description:  "Parse: with header",
		skipDoc:      true,
		input:        sampleWithHeader,
		expected:     expectedSampleWithHeader,
		scenarioType: "decode",
	},
	{
		description:  "Parse: multiple empty tables",
		skipDoc:      true,
		input:        multipleEmptyTables,
		expected:     expectedMultipleEmptyTables,
		scenarioType: "decode",
	},
	{
		description:  "subArrays",
		skipDoc:      true,
		input:        subArrays,
		expected:     expectedSubArrays,
		scenarioType: "decode",
	},
	// Roundtrip scenarios
	{
		skipDoc:      true,
		description:  "Roundtrip: empty root key",
		input:        "\"\" = \"empty\"\nplain = \"value\"\n",
		expression:   ".",
		expected:     "\"\" = \"empty\"\nplain = \"value\"\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: empty nested table key",
		input:        "[outer.\"\"]\nvalue = 1\n",
		expression:   ".",
		expected:     "[outer.\"\"]\nvalue = 1\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: empty inline table key",
		input:        "entry = { \"\" = \"value\" }\n",
		expression:   ".",
		expected:     "entry = { \"\" = \"value\" }\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: empty array of tables key",
		input:        "[[\"\"]]\nname = \"value\"\n",
		expression:   ".",
		expected:     "[[\"\"]]\nname = \"value\"\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: offset datetime",
		input:        "A = 1979-05-27T07:32:00-08:00\n",
		expression:   ".",
		expected:     "A = 1979-05-27T07:32:00-08:00\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: local date",
		input:        "A = 1979-05-27\n",
		expression:   ".",
		expected:     "A = 1979-05-27\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: local time",
		input:        "A = 07:32:00\n",
		expression:   ".",
		expected:     "A = 07:32:00\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: local datetime",
		input:        "A = 1979-05-27T07:32:00\n",
		expression:   ".",
		expected:     "A = 1979-05-27T07:32:00\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: local dates and times in arrays and inline tables",
		input:        "dates = [1979-05-27, 07:32:00, 1979-05-27T07:32:00]\nwhen = { day = 1979-05-27, at = 07:32:00 }\n",
		expression:   ".",
		expected:     "dates = [1979-05-27, 07:32:00, 1979-05-27T07:32:00]\nwhen = { day = 1979-05-27, at = 07:32:00 }\n",
		scenarioType: "roundtrip",
	},
	{
		description:    "Roundtrip: dates and times",
		subdescription: "Local dates, times and date-times have no timezone. They are read as `!!timestamp` values that keep their original text, so they are written back out unchanged.",
		input:          rtDatesAndTimes,
		expression:     ".",
		expected:       rtDatesAndTimes,
		scenarioType:   "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: quoted date-like strings stay strings",
		input:        "A = \"1979-05-27\"\nB = \"07:32:00\"\n",
		expression:   ".",
		expected:     "A = \"1979-05-27\"\nB = \"07:32:00\"\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: inline table attribute",
		input:        rtInlineTableAttr,
		expression:   ".",
		expected:     rtInlineTableAttr,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: table section",
		input:        rtTableSection,
		expression:   ".",
		expected:     rtTableSection,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: array of tables",
		input:        rtArrayOfTables,
		expression:   ".",
		expected:     rtArrayOfTables,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: arrays and scalars",
		input:        rtArraysAndScalars,
		expression:   ".",
		expected:     rtArraysAndScalars,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: simple",
		input:        rtSimple,
		expression:   ".",
		expected:     rtSimple,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: deep paths",
		input:        rtDeepPaths,
		expression:   ".",
		expected:     rtDeepPaths,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: empty array",
		input:        rtEmptyArray,
		expression:   ".",
		expected:     rtEmptyArray,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Issue #2674: roundtrip empty array in table",
		input:        rtEmptyArrayInTable,
		expression:   ".",
		expected:     rtEmptyArrayInTable,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Issue #2674: roundtrip mixed empty and non-empty arrays in table",
		input:        rtMixedEmptyArraysInTable,
		expression:   ".",
		expected:     rtMixedEmptyArraysInTable,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Issue #2674: encode empty array in table",
		input:        yamlEmptyArrayInTable,
		expected:     expectedTomlEmptyArrayInTable,
		scenarioType: "encode",
	},
	{
		skipDoc:      true,
		description:  "Issue #2674: encode mixed empty and non-empty arrays in table",
		input:        yamlMixedEmptyArraysInTable,
		expected:     expectedTomlMixedEmptyArraysInTable,
		scenarioType: "encode",
	},
	{
		description:  "Roundtrip: sample table",
		input:        rtSampleTable,
		expression:   ".",
		expected:     rtSampleTable,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: empty table",
		input:        rtEmptyTable,
		expression:   ".",
		expected:     rtEmptyTable,
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: comments",
		input:        rtComments,
		expression:   ".",
		expected:     rtComments,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Issue #2588: comments inside table must not flatten (.owner.name)",
		input:        issue2588RustToolchainWithComments,
		expression:   ".owner.name",
		expected:     "Tomer\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Issue #2588: comments inside table must not flatten (.name)",
		input:        issue2588RustToolchainWithComments,
		expression:   ".name",
		expected:     "null\n",
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		input:        issue2588RustToolchainWithComments,
		expected:     issue2588RustToolchainWithComments,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		input:        tableWithComment,
		expression:   ".owner | headComment",
		expected:     "comment\n",
		scenarioType: "roundtrip",
	},
	{
		description:  "Roundtrip: sample from web",
		input:        sampleFromWeb,
		expression:   ".",
		expected:     sampleFromWeb,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		input:        tomlTableWithComments,
		expected:     tomlTableWithComments,
		scenarioType: "roundtrip",
	},
	// Encode (YAML → TOML) scenarios - verify readable table sections are produced
	{
		description:  "Encode: Simple mapping produces table section",
		input:        "arg:\n  hello: foo\n",
		expected:     "[arg]\nhello = \"foo\"\n",
		scenarioType: "encode",
	},
	{
		skipDoc:      true,
		description:  "Encode: Nested mappings produce nested table sections",
		input:        "a:\n  b:\n    c: val\n",
		expected:     "[a.b]\nc = \"val\"\n",
		scenarioType: "encode",
	},
	{
		skipDoc:      true,
		description:  "Encode: Mixed scalars and nested mapping",
		input:        "a:\n  hello: foo\n  nested:\n    key: val\n",
		expected:     "[a]\nhello = \"foo\"\n\n[a.nested]\nkey = \"val\"\n",
		scenarioType: "encode",
	},
	{
		skipDoc:      true,
		description:  "Encode: YAML flow mapping produces table section (same as block mapping)",
		input:        "arg: {hello: foo}\n",
		expected:     "[arg]\nhello = \"foo\"\n",
		scenarioType: "encode",
	},
	{
		skipDoc:      true,
		description:  "Issue: JSON auto-detected via YAML decoder produces table sections",
		input:        `{"arg":{"hello": "foo"}}`,
		expected:     "[arg]\nhello = \"foo\"\n",
		scenarioType: "encode",
	},
	{
		skipDoc:      true,
		description:  "Issue: JSON via JSON decoder produces table sections",
		input:        `{"arg":{"hello": "foo"}}`,
		expected:     "[arg]\nhello = \"foo\"\n",
		scenarioType: "encode-json",
	},
	{
		skipDoc:      true,
		description:  "Issue 2688: inline table arrays do not change following table scope",
		input:        issue2688SampleToml,
		expression:   `.project.version = "0.5.2"`,
		expected:     issue2688SampleExpected,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: key with special characters in inline table",
		input:        rtSpecialKeyInlineTable,
		expression:   ".",
		expected:     rtSpecialKeyInlineTable,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: key with special characters in table section",
		input:        rtSpecialKeyTableSection,
		expression:   ".",
		expected:     rtSpecialKeyTableSection,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Roundtrip: special character key in dotted table section header",
		input:        rtSpecialKeyDottedTableSection,
		expression:   ".",
		expected:     rtSpecialKeyDottedTableSection,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Issue #2853: comment before inline table is kept on the inline table",
		input:        commentBeforeInlineTable,
		expected:     expectedCommentBeforeInlineTable,
		scenarioType: "decode",
	},
	{
		skipDoc:      true,
		description:  "Issue #2853: roundtrip comments around inline table in table section",
		input:        rtCommentBeforeInlineTable,
		expression:   ".",
		expected:     rtCommentBeforeInlineTable,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Issue #2853: roundtrip comment before root inline table",
		input:        rtCommentBeforeRootInlineTable,
		expression:   ".",
		expected:     rtCommentBeforeRootInlineTable,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Issue #2853: roundtrip comment before array of inline tables",
		input:        rtCommentBeforeArrayOfInlineTables,
		expression:   ".",
		expected:     rtCommentBeforeArrayOfInlineTables,
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Root inline table stays in the root when it comes after a table",
		input:        "z = { x = 1 }\n[a]\nk = 1\n",
		expression:   "sort_keys(.)",
		expected:     "z = { x = 1 }\n\n[a]\nk = 1\n",
		scenarioType: "roundtrip",
	},
	{
		skipDoc:      true,
		description:  "Root values stay in the root when they come after an array of inline tables",
		input:        "z = 1\ny = { x = 1 }\na = [{ x = 1 }]\n",
		expression:   "sort_keys(.)",
		expected:     "z = 1\ny = { x = 1 }\n\n[[a]]\nx = 1\n",
		scenarioType: "roundtrip",
	},
}

func testTomlScenario(t *testing.T, s formatScenario) {
	switch s.scenarioType {
	case "", "decode":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewTomlDecoder(), NewYamlEncoder(ConfiguredYamlPreferences)), s.description)
	case "decode-error":
		result, err := processFormatScenario(s, NewTomlDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))
		if err == nil {
			t.Errorf("Expected error '%v' but it worked: %v", s.expectedError, result)
		} else {
			test.AssertResultComplexWithContext(t, s.expectedError, err.Error(), s.description)
		}
	case "roundtrip":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewTomlDecoder(), NewTomlEncoder()), s.description)
	case "encode":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewYamlDecoder(ConfiguredYamlPreferences), NewTomlEncoder()), s.description)
	case "encode-json":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewJSONDecoder(), NewTomlEncoder()), s.description)
	}
}

func documentTomlDecodeScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.toml file of:\n")
	writeOrPanic(w, fmt.Sprintf("```toml\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")
	expression := s.expression
	if expression == "" {
		expression = "."
	}
	writeOrPanic(w, fmt.Sprintf("```bash\nyq -oy '%v' sample.toml\n```\n", expression))
	writeOrPanic(w, "will output\n")

	writeOrPanic(w, fmt.Sprintf("```yaml\n%v```\n\n", mustProcessFormatScenario(s, NewTomlDecoder(), NewYamlEncoder(ConfiguredYamlPreferences))))
}

func documentTomlEncodeScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.yml file of:\n")
	writeOrPanic(w, fmt.Sprintf("```yaml\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")
	expression := s.expression
	if expression == "" {
		expression = "."
	}
	writeOrPanic(w, fmt.Sprintf("```bash\nyq -o toml '%v' sample.yml\n```\n", expression))
	writeOrPanic(w, "will output\n")

	writeOrPanic(w, fmt.Sprintf("```toml\n%v```\n\n", mustProcessFormatScenario(s, NewYamlDecoder(ConfiguredYamlPreferences), NewTomlEncoder())))
}

func documentTomlRoundtripScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.toml file of:\n")
	writeOrPanic(w, fmt.Sprintf("```toml\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")
	expression := s.expression
	if expression == "" {
		expression = "."
	}
	writeOrPanic(w, fmt.Sprintf("```bash\nyq '%v' sample.toml\n```\n", expression))
	writeOrPanic(w, "will output\n")

	writeOrPanic(w, fmt.Sprintf("```yaml\n%v```\n\n", mustProcessFormatScenario(s, NewTomlDecoder(), NewTomlEncoder())))
}

func documentTomlScenario(_ *testing.T, w *bufio.Writer, i interface{}) {
	s := i.(formatScenario)

	if s.skipDoc {
		return
	}
	switch s.scenarioType {
	case "", "decode":
		documentTomlDecodeScenario(w, s)
	case "roundtrip":
		documentTomlRoundtripScenario(w, s)
	case "encode", "encode-json":
		documentTomlEncodeScenario(w, s)

	default:
		panic(fmt.Sprintf("unhandled scenario type %q", s.scenarioType))
	}
}

func TestTomlScenarios(t *testing.T) {
	for _, tt := range tomlScenarios {
		testTomlScenario(t, tt)
	}
	genericScenarios := make([]interface{}, len(tomlScenarios))
	for i, s := range tomlScenarios {
		genericScenarios[i] = s
	}
	documentScenarios(t, "usage", "toml", genericScenarios, documentTomlScenario)
}

func TestTomlEncodeJsonKeepsRootArrayBeforeTables(t *testing.T) {
	scenario := formatScenario{
		description: "Encode: JSON root array stays outside later tables",
		input: `{
  "_source": {
    "cookie": [
      {
        "Domain": "",
        "Expires": "0001-01-01T00:00:00Z",
        "HttpOnly": false,
        "MaxAge": 0,
        "Name": "name",
        "Path": "",
        "Raw": "",
        "RawExpires": "",
        "SameSite": 0,
        "Secure": false,
        "Unparsed": null,
        "Value": "value"
      }
    ]
  },
  "highlight": {
    "did": [
      "did"
    ]
  },
  "sort": [
    1
  ]
}`,
		expected: `sort = [1]

[[_source.cookie]]
Domain = ""
Expires = "0001-01-01T00:00:00Z"
HttpOnly = false
MaxAge = 0
Name = "name"
Path = ""
Raw = ""
RawExpires = ""
SameSite = 0
Secure = false
Value = "value"

[highlight]
did = ["did"]
`,
	}

	test.AssertResultWithContext(t, scenario.expected, mustProcessFormatScenario(scenario, NewJSONDecoder(), NewTomlEncoder()), scenario.description)
}

// TestTomlColourization tests that colourization correctly distinguishes
// between table section headers and inline arrays
func TestTomlColourization(t *testing.T) {
	// Save and restore color state
	oldNoColor := color.NoColor
	color.NoColor = false
	defer func() { color.NoColor = oldNoColor }()

	// Test that inline arrays are not coloured as table sections
	encoder := &tomlEncoder{prefs: TomlPreferences{ColorsEnabled: true}}

	// Create TOML with both table sections and inline arrays
	input := []byte(`[database]
enabled = true
ports = [8000, 8001, 8002]

[servers]
alpha = "test"
`)

	result := encoder.colorizeToml(input)
	resultStr := string(result)

	// The bug would cause the inline array [8000, 8001, 8002] to be
	// coloured with the section colour (Yellow + Bold) instead of being
	// left uncoloured or coloured differently.
	//
	// To test this, we check that the section colour codes appear only
	// for actual table sections, not for inline arrays.

	// Get the ANSI codes for section colour (Yellow + Bold)
	sectionColourObj := color.New(color.FgYellow, color.Bold)
	sectionColourObj.EnableColor()
	sampleSection := sectionColourObj.Sprint("[database]")

	// Extract just the ANSI codes from the sample
	// ANSI codes start with \x1b[
	var ansiStart string
	for i := 0; i < len(sampleSection); i++ {
		if sampleSection[i] == '\x1b' {
			// Find the end of the ANSI sequence (ends with 'm')
			end := i
			for end < len(sampleSection) && sampleSection[end] != 'm' {
				end++
			}
			if end < len(sampleSection) {
				ansiStart = sampleSection[i : end+1]
				break
			}
		}
	}

	// Count how many times the section colour appears in the output
	// It should appear exactly twice: once for [database] and once for [servers]
	// If it appears more times (e.g., for [8000, 8001, 8002]), that's the bug
	sectionColourCount := strings.Count(resultStr, ansiStart)

	// We expect exactly 2 occurrences (for [database] and [servers])
	// The bug would cause more occurrences (e.g., also for [8000)
	if sectionColourCount != 2 {
		t.Errorf("Expected section colour to appear exactly 2 times (for [database] and [servers]), but it appeared %d times.\nOutput: %s", sectionColourCount, resultStr)
	}
}

func TestTomlColorisationNumberBug(t *testing.T) {
	// Save and restore color state
	oldNoColor := color.NoColor
	color.NoColor = false
	defer func() { color.NoColor = oldNoColor }()

	encoder := NewTomlEncoder()
	tomlEncoder := encoder.(*tomlEncoder)

	// Test case that exposes the bug: "123-+-45" should NOT be colourised as a single number
	input := "A = 123-+-45\n"
	result := string(tomlEncoder.colorizeToml([]byte(input)))

	// The bug causes "123-+-45" to be colourised as one token
	// It should stop at "123" because the next character '-' is not valid in this position
	if strings.Contains(result, "123-+-45") {
		// Check if it's colourised as a single token (no color codes in the middle)
		idx := strings.Index(result, "123-+-45")
		// Look backwards for color code
		beforeIdx := idx - 1
		for beforeIdx >= 0 && result[beforeIdx] != '\x1b' {
			beforeIdx--
		}
		// Look forward for reset code
		afterIdx := idx + 8 // length of "123-+-45"
		hasResetAfter := false
		for afterIdx < len(result) && afterIdx < idx+20 {
			if result[afterIdx] == '\x1b' {
				hasResetAfter = true
				break
			}
			afterIdx++
		}

		if beforeIdx >= 0 && hasResetAfter {
			// The entire "123-+-45" is wrapped in color codes - this is the bug!
			t.Errorf("BUG DETECTED: '123-+-45' is incorrectly colourised as a single number")
			t.Errorf("Expected only '123' to be colourised as a number, but got the entire '123-+-45'")
			t.Logf("Full output: %q", result)
			t.Fail()
		}
	}

	// Additional test cases for the bug
	bugTests := []struct {
		name            string
		input           string
		invalidSequence string
		description     string
	}{
		{
			name:            "consecutive minuses",
			input:           "A = 123--45\n",
			invalidSequence: "123--45",
			description:     "'123--45' should not be colourised as a single number",
		},
		{
			name:            "plus in middle",
			input:           "A = 123+45\n",
			invalidSequence: "123+45",
			description:     "'123+45' should not be colourised as a single number",
		},
	}

	for _, tt := range bugTests {
		t.Run(tt.name, func(t *testing.T) {
			result := string(tomlEncoder.colorizeToml([]byte(tt.input)))
			if strings.Contains(result, tt.invalidSequence) {
				idx := strings.Index(result, tt.invalidSequence)
				beforeIdx := idx - 1
				for beforeIdx >= 0 && result[beforeIdx] != '\x1b' {
					beforeIdx--
				}
				afterIdx := idx + len(tt.invalidSequence)
				hasResetAfter := false
				for afterIdx < len(result) && afterIdx < idx+20 {
					if result[afterIdx] == '\x1b' {
						hasResetAfter = true
						break
					}
					afterIdx++
				}

				if beforeIdx >= 0 && hasResetAfter {
					t.Errorf("BUG: %s", tt.description)
					t.Logf("Full output: %q", result)
				}
			}
		})
	}

	// Test that valid scientific notation still works
	validTests := []struct {
		name  string
		input string
	}{
		{"scientific positive", "A = 1.23e+45\n"},
		{"scientific negative", "A = 6.626e-34\n"},
		{"scientific uppercase", "A = 1.23E+10\n"},
	}

	for _, tt := range validTests {
		t.Run(tt.name, func(t *testing.T) {
			result := tomlEncoder.colorizeToml([]byte(tt.input))
			if len(result) == 0 {
				t.Error("Expected non-empty colourised output")
			}
		})
	}
}

// Tests that the encoder handles empty path slices gracefully
func TestTomlEmptyPathPanic(t *testing.T) {
	encoder := NewTomlEncoder()
	tomlEncoder := encoder.(*tomlEncoder)

	var buf bytes.Buffer

	// Create a simple scalar node
	scalarNode := &CandidateNode{
		Kind:  ScalarNode,
		Tag:   "!!str",
		Value: "test",
	}

	// Test with empty path - this should not panic
	err := tomlEncoder.encodeTopLevelEntry(&buf, []string{}, scalarNode)
	if err == nil {
		t.Error("Expected error when encoding with empty path, got nil")
	}

}

// TestTomlStringEscapeColourization tests that string colourization correctly
// handles escape sequences, particularly escaped quotes at the end of strings
func TestTomlStringEscapeColourization(t *testing.T) {
	// Save and restore color state
	oldNoColor := color.NoColor
	color.NoColor = false
	defer func() { color.NoColor = oldNoColor }()

	encoder := NewTomlEncoder()
	tomlEncoder := encoder.(*tomlEncoder)

	testCases := []struct {
		name        string
		input       string
		description string
	}{
		{
			name:        "escaped quote at end",
			input:       `A = "test\""` + "\n",
			description: "String ending with escaped quote should be colourised correctly",
		},
		{
			name:        "escaped backslash then quote",
			input:       `A = "test\\\""` + "\n",
			description: "String with escaped backslash followed by escaped quote",
		},
		{
			name:        "escaped quote in middle",
			input:       `A = "test\"middle"` + "\n",
			description: "String with escaped quote in the middle should be colourised correctly",
		},
		{
			name:        "multiple escaped quotes",
			input:       `A = "\"test\""` + "\n",
			description: "String with escaped quotes at start and end",
		},
		{
			name:        "escaped newline",
			input:       `A = "test\n"` + "\n",
			description: "String with escaped newline should be colourised correctly",
		},
		{
			name:        "single quote with escaped single quote",
			input:       `A = 'test\''` + "\n",
			description: "Single-quoted string with escaped single quote",
		},
	}

	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			// The test should not panic and should return some output
			result := tomlEncoder.colorizeToml([]byte(tt.input))
			if len(result) == 0 {
				t.Error("Expected non-empty colourised output")
			}

			// Check that the result contains the input string (with color codes)
			// At minimum, it should contain "A" and "="
			resultStr := string(result)
			if !strings.Contains(resultStr, "A") || !strings.Contains(resultStr, "=") {
				t.Errorf("Expected output to contain 'A' and '=', got: %q", resultStr)
			}
		})
	}
}

func TestTomlEncoderPrintDocumentSeparator(t *testing.T) {
	encoder := NewTomlEncoder()
	var buf bytes.Buffer
	writer := bufio.NewWriter(&buf)

	err := encoder.PrintDocumentSeparator(writer)
	writer.Flush()

	test.AssertResult(t, nil, err)
	test.AssertResult(t, "", buf.String())
}

func TestTomlEncoderPrintLeadingContent(t *testing.T) {
	encoder := NewTomlEncoder()
	var buf bytes.Buffer
	writer := bufio.NewWriter(&buf)

	err := encoder.PrintLeadingContent(writer, "some content")
	writer.Flush()

	test.AssertResult(t, nil, err)
	test.AssertResult(t, "", buf.String())
}

func TestTomlEncoderCanHandleAliases(t *testing.T) {
	encoder := NewTomlEncoder()
	test.AssertResult(t, false, encoder.CanHandleAliases())
}

func BenchmarkTomlArrayTables(b *testing.B) {
	for _, count := range []int{100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			var input strings.Builder
			for i := 0; i < count; i++ {
				fmt.Fprintf(&input, "[[package]]\nname = \"package-%d\"\nversion = \"1.0.0\"\nwheels = [{ url = \"https://example.com/package.whl\", size = 1234 }]\n", i)
			}
			document := input.String()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				decoder := NewTomlDecoder()
				if err := decoder.Init(strings.NewReader(document)); err != nil {
					b.Fatal(err)
				}
				if _, err := decoder.Decode(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
