package yqlib

import (
	"bytes"
	"strings"
	"testing"
)

var specDocument = `- &CENTRE { x: 1, y: 2 }
- &LEFT { x: 0, y: 2 }
- &BIG { r: 10 }
- &SMALL { r: 1 }
`

var expectedSpecResult = "D0, P[4], (!!map)::x: 1\ny: 2\nr: 10\n"

var simpleArrayRef = `item_value: &item_value
  value: true

thingOne:
  name: item_1
  <<: *item_value

thingTwo:
  name: item_2
  <<: *item_value
`

var expectedUpdatedArrayRef = `D0, P[], (!!map)::item_value: &item_value
    value: true
thingOne:
    name: item_1
    value: false
thingTwo:
    name: item_2
    <<: *item_value
`

var explodeMergeAnchorsFixedExpected = `D0, P[], (!!map)::foo:
    a: foo_a
    thing: foo_thing
    c: foo_c
bar:
    b: bar_b
    thing: bar_thing
    c: bar_c
foobarList:
    b: foobarList_b
    a: foo_a
    thing: foo_thing
    c: foobarList_c
foobar:
    c: foobar_c
    a: foo_a
    thing: foobar_thing
`

var explodeMergeAnchorsExpected = `D0, P[], (!!map)::foo:
    a: foo_a
    thing: foo_thing
    c: foo_c
bar:
    b: bar_b
    thing: bar_thing
    c: bar_c
foobarList:
    b: bar_b
    thing: foo_thing
    c: foobarList_c
    a: foo_a
foobar:
    c: foo_c
    a: foo_a
    thing: foobar_thing
`

var explodeWhenKeysExistDocument = `objects:
  - &circle
    name: circle
    shape: round
  - name: ellipse
    !!merge <<: *circle
  - !!merge <<: *circle
    name: egg
`

var explodeWhenKeysExistLegacy = `D0, P[], (!!map)::objects:
    - name: circle
      shape: round
    - name: circle
      shape: round
    - shape: round
      name: egg
`

var explodeWhenKeysExistExpected = `D0, P[], (!!map)::objects:
    - name: circle
      shape: round
    - name: ellipse
      shape: round
    - shape: round
      name: egg
`

var fixedAnchorOperatorScenarios = []expressionScenario{
	{
		skipDoc:        true,
		description:    "merge anchor after existing keys",
		subdescription: "Does not override existing keys - note the name field in the second element is still ellipse.",
		document:       explodeWhenKeysExistDocument,
		expression:     "explode(.)",
		expected:       []string{explodeWhenKeysExistExpected},
	},
	{
		description:    "Explode with merge anchors",
		subdescription: "Merge anchors do not override the map's own keys: observe that foobarList.b property is still foobarList_b.",
		document:       mergeDocSample,
		expression:     `explode(.)`,
		expected:       []string{explodeMergeAnchorsFixedExpected},
	},
	{
		skipDoc:    true,
		document:   mergeDocSample,
		expression: `.foo* | explode(.) | (. style="flow")`,
		expected: []string{
			"D0, P[foo], (!!map)::{a: foo_a, thing: foo_thing, c: foo_c}\n",
			"D0, P[foobarList], (!!map)::{b: foobarList_b, a: foo_a, thing: foo_thing, c: foobarList_c}\n",
			"D0, P[foobar], (!!map)::{c: foobar_c, a: foo_a, thing: foobar_thing}\n",
		},
	},
	{
		skipDoc:    true,
		document:   mergeDocSample,
		expression: `.foo* | explode(explode(.)) | (. style="flow")`,
		expected: []string{
			"D0, P[foo], (!!map)::{a: foo_a, thing: foo_thing, c: foo_c}\n",
			"D0, P[foobarList], (!!map)::{b: foobarList_b, a: foo_a, thing: foo_thing, c: foobarList_c}\n",
			"D0, P[foobar], (!!map)::{c: foobar_c, a: foo_a, thing: foobar_thing}\n",
		},
	},
	{
		description:    "Merge multiple maps",
		subdescription: "Taken from https://yaml.org/type/merge.html. Same values as legacy, but with the correct key order.",
		document:       specDocument + "- << : [ *CENTRE, *BIG ]\n",
		expression:     ".[4] | explode(.)",
		expected:       []string{"D0, P[4], (!!map)::x: 1\ny: 2\nr: 10\n"},
	},
	{
		description:    "Override",
		subdescription: "Taken from https://yaml.org/type/merge.html. Same values as legacy, but with the correct key order.",
		document:       specDocument + "- << : [ *BIG, *LEFT, *SMALL ]\n  x: 1\n",
		expression:     ".[4] | explode(.)",
		expected:       []string{"D0, P[4], (!!map)::r: 10\ny: 2\nx: 1\n"},
	},
	{
		description: "Exploding inline merge anchor",
		// subdescription: "`<<` map must be exploded, otherwise `c: *b` will become invalid",
		document:   `{a: {b: &b 42}, <<: {c: *b}}`,
		expression: `explode(.) | sort_keys(.)`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: 42}, c: 42}\n",
		},
	},
	{
		skipDoc:        true,
		description:    "Exploding inline merge anchor in sequence",
		subdescription: "`<<` map must be exploded, otherwise `c: *b` will become invalid",
		document:       `{a: {b: &b 42}, <<: [{c: *b}]}`,
		expression:     `explode(.) | sort_keys(.)`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: 42}, c: 42}\n",
		},
	},
	{
		skipDoc:        true,
		description:    "Exploding merge anchor should not explode neighbours",
		subdescription: "b must not be exploded, as `r: *a` will become invalid",
		document:       `{b: &b {a: &a 42}, r: *a, c: {<<: *b}}`,
		expression:     `explode(.c)`,
		expected: []string{
			"D0, P[], (!!map)::{b: &b {a: &a 42}, r: *a, c: {a: 42}}\n",
		},
	},
	{
		skipDoc:        true,
		description:    "Exploding sequence merge anchor should not explode neighbours",
		subdescription: "b must not be exploded, as `r: *a` will become invalid",
		document:       `{b: &b {a: &a 42}, r: *a, c: {<<: [*b]}}`,
		expression:     `explode(.c)`,
		expected: []string{
			"D0, P[], (!!map)::{b: &b {a: &a 42}, r: *a, c: {a: 42}}\n",
		},
	},
	{
		skipDoc:     true,
		description: "Merge anchor with inline map",
		document:    `{<<: {a: 42}}`,
		expression:  `explode(.)`,
		expected: []string{
			"D0, P[], (!!map)::{a: 42}\n",
		},
	},
	{
		skipDoc:     true,
		description: "Nested merge anchor with inline map",
		document:    `{<<: {<<: {a: 42}}}`,
		expression:  `explode(.)`,
		expected: []string{
			"D0, P[], (!!map)::{a: 42}\n",
		},
	},
	{
		skipDoc:     true,
		description: "Merge anchor with sequence with inline map",
		document:    `{<<: [{a: 42}]}`,
		expression:  `explode(.)`,
		expected: []string{
			"D0, P[], (!!map)::{a: 42}\n",
		},
	},
	{
		skipDoc:     true,
		description: "Merge anchor with aliased sequence with inline map",
		document:    `{s: &s [{a: 42}], m: {<<: *s}}`,
		expression:  `.m | explode(.)`,
		expected: []string{
			"D0, P[m], (!!map)::{a: 42}\n",
		},
	},
	{
		skipDoc:     true,
		description: "deleting after explode",
		document:    "x: 37\na: &a\n  b: 42\n<<: *a",
		expression:  `explode(.) | del(.x)`,
		expected: []string{
			"D0, P[], (!!map)::a:\n    b: 42\nb: 42\n",
		},
	},
	{
		skipDoc:     true,
		description: "Merge after explode preserves correct parent references",
		document: `opensearch: &opensearch-cluster
  ip2geo:
    enabled: false

opensearch-client:
  <<: *opensearch-cluster
  nodeGroup: client
  opensearchJavaOpts: "-Xmx1024m -Xms1024m"`,
		document2: `opensearch: &opensearch-cluster
  ip2geo:
    enabled: true

opensearch-client:
  <<: *opensearch-cluster
  opensearchJavaOpts: "-Xmx1536m -Xms1536m"`,
		expression: `(select(fi == 0) | explode(.)) * (select(fi == 1) | explode(.))`,
		expected: []string{
			"D0, P[], (!!map)::opensearch:\n    ip2geo:\n        enabled: true\nopensearch-client:\n    ip2geo:\n        enabled: true\n    nodeGroup: client\n    opensearchJavaOpts: \"-Xmx1536m -Xms1536m\"\n",
		},
	},
	{
		skipDoc:       true,
		skipForGoccy:  true, // goccy rejects merging anything but maps
		description:   "empty merge value",
		document:      "a:\n    <<: \n    k: 1\n",
		expression:    `.a | explode(.)`,
		expectedError: "can only use merge anchors with maps (!!map) or sequences (!!seq) of maps, but got !!null; use --yaml-fix-merge-anchor-to-spec=false to ignore it",
	},
	{
		skipDoc:       true,
		skipForGoccy:  true, // goccy rejects merging anything but maps
		description:   "merge list with a null",
		document:      "a:\n    <<: [null]\n    k: 1\n",
		expression:    `.a | explode(.)`,
		expectedError: "can only use merge anchors with maps (!!map) or sequences (!!seq) of maps, but got !!null; use --yaml-fix-merge-anchor-to-spec=false to ignore it",
	},
	{
		skipDoc:     true,
		description: "Alias to an anchor inside an inline merge that has its own merge",
		document:    `{s: &s {y: 1}, a: {<<: {m: &m {<<: *s, z: 2}, n: *m}}}`,
		expression:  `explode(.) | .a`,
		expected: []string{
			"D0, P[a], (!!map)::{m: {y: 1, z: 2}, n: {y: 1, z: 2}}\n",
		},
	},
	{
		skipDoc:     true,
		description: "Exploding an inline merge does not share its values with aliases to it",
		document:    `{a: {<<: &x {y: 1, z: [2]}}, b: *x}`,
		expression:  `explode(.a) | .a.y = 5 | .a.z += 3 | [.a, .b] | explode(.)`,
		expected: []string{
			"D0, P[], (!!seq)::- {y: 5, z: [2, 3]}\n- {y: 1, z: [2]}\n",
		},
	},
	{
		skipDoc:     true,
		description: "Quoted << is an ordinary key",
		document:    `{b: &b {x: 1}, a: {"<<": *b, k: 1}}`,
		expression:  `explode(.) | .a`,
		expected:    []string{"D0, P[a], (!!map)::{\"<<\": {x: 1}, k: 1}\n"},
	},
}

var badAnchorOperatorScenarios = []expressionScenario{
	{
		skipDoc:     true, // incorrect overrides
		description: "LEGACY: merge anchor after existing keys",
		document:    explodeWhenKeysExistDocument,
		expression:  "explode(.)",
		expected:    []string{explodeWhenKeysExistLegacy},
	},
	{
		description:    "LEGACY: Explode with merge anchors", // incorrect overrides
		subdescription: "Caution: this is for when `--yaml-fix-merge-anchor-to-spec=false`; it's not to YAML spec because the merge anchors incorrectly override the object values (foobarList.b is set to bar_b when it should still be foobarList_b).",
		document:       mergeDocSample,
		expression:     `explode(.)`,
		expected:       []string{explodeMergeAnchorsExpected},
	},
	{
		skipDoc:    true,
		document:   mergeDocSample, // incorrect overrides
		expression: `.foo* | explode(.) | (. style="flow")`,
		expected: []string{
			"D0, P[foo], (!!map)::{a: foo_a, thing: foo_thing, c: foo_c}\n",
			"D0, P[foobarList], (!!map)::{b: bar_b, thing: foo_thing, c: foobarList_c, a: foo_a}\n",
			"D0, P[foobar], (!!map)::{c: foo_c, a: foo_a, thing: foobar_thing}\n",
		},
	},
	{
		skipDoc:    true,
		document:   mergeDocSample,
		expression: `.foo* | explode(explode(.)) | (. style="flow")`,
		expected: []string{
			"D0, P[foo], (!!map)::{a: foo_a, thing: foo_thing, c: foo_c}\n",
			"D0, P[foobarList], (!!map)::{b: bar_b, thing: foo_thing, c: foobarList_c, a: foo_a}\n",
			"D0, P[foobar], (!!map)::{c: foo_c, a: foo_a, thing: foobar_thing}\n",
		},
	},
	{
		description:    "LEGACY: Merge multiple maps",
		subdescription: "see https://yaml.org/type/merge.html. This has the correct data, but the wrong key order; this is for when `--yaml-fix-merge-anchor-to-spec=false`.",
		document:       specDocument + "- << : [ *CENTRE, *BIG ]\n",
		expression:     ".[4] | explode(.)",
		expected:       []string{"D0, P[4], (!!map)::r: 10\nx: 1\ny: 2\n"},
	},
	{
		description:    "LEGACY: Override",
		subdescription: "see https://yaml.org/type/merge.html. This has the correct data, but the wrong key order; this is for when `--yaml-fix-merge-anchor-to-spec=false`.",

		document:   specDocument + "- << : [ *BIG, *LEFT, *SMALL ]\n  x: 1\n",
		expression: ".[4] | explode(.)",
		expected:   []string{"D0, P[4], (!!map)::r: 10\nx: 1\ny: 2\n"},
	},
	{
		skipDoc:      true,
		skipForGoccy: true, // goccy rejects merging anything but maps
		description:  "LEGACY: empty merge value",
		document:     "a:\n    <<: \n    k: 1\n",
		expression:   `.a | explode(.)`,
		expected:     []string{"D0, P[a], (!!map)::k: 1\n"},
	},
	{
		skipDoc:      true,
		skipForGoccy: true, // goccy rejects merging anything but maps
		description:  "LEGACY: merge list with a null",
		document:     "a:\n    <<: [null]\n    k: 1\n",
		expression:   `.a | explode(.)`,
		expected:     []string{"D0, P[a], (!!map)::k: 1\n"},
	},
	{
		skipDoc:     true,
		description: "LEGACY: Quoted << is a merge anchor",
		document:    `{b: &b {x: 1}, a: {"<<": *b, k: 1}}`,
		expression:  `explode(.) | .a`,
		expected:    []string{"D0, P[a], (!!map)::{x: 1, k: 1}\n"},
	},
}

var mixedMergeTagStyleDocument = `
constants:
    errorResponse: &errorResponse
        status: 200
endpoints:
    - condition: true
      !!merge <<: *errorResponse
    - condition: false
      <<: *errorResponse
other:
    !!merge <<: *errorResponse
somethingElse:
    <<: *errorResponse
`

var mixedMergeTagStyleExplodedDocument = `
constants:
    errorResponse:
        status: 200
endpoints:
    - condition: true
      status: 200
    - condition: false
      status: 200
other:
    status: 200
somethingElse:
    status: 200
`

var anchorOperatorScenarios = []expressionScenario{
	{
		// mergeObjects previously skipped all !!merge-tagged nodes. Since !!merge only appears on
		// << map keys, this meant applyAssignment was never called for the << key. It was later
		// autocreated by createStringScalarNode("<<") with tag !!str, silently dropping !!merge.
		// DontFollowAlias:true already prevents aliases being followed, so the skip was redundant.
		// Old (buggy) output: "D0, P[], (!!map)::base: &base\n    x: 1\ndest:\n    <<: *base\n"
		skipDoc:     true,
		description: "direct *+ preserves explicit !!merge tag on << key (regression for issue 2677)",
		document:    "base: &base\n    x: 1\ndest:\n    !!merge <<: *base\n",
		expression:  `. as $d | {} *+ $d`,
		expected:    []string{"D0, P[], (!!map)::base: &base\n    x: 1\ndest:\n    !!merge <<: *base\n"},
	},
	{
		skipDoc:     true,
		description: "explicit !!merge tag on << key is preserved through ireduce merge",
		document:    mixedMergeTagStyleDocument,
		expression:  `. as $item ireduce ({}; . *+ $item)`,
		expected:    []string{"D0, P[], (!!map)::" + mixedMergeTagStyleDocument},
	},
	{
		skipDoc:     true,
		description: "explode expands << merge keys regardless of explicit tag style (!!merge or plain)",
		document:    mixedMergeTagStyleDocument,
		expression:  `explode(.)`,
		expected:    []string{"D0, P[], (!!map)::" + mixedMergeTagStyleExplodedDocument},
	},
	{
		skipDoc:     true,
		description: "merge anchor to alias alias",
		document:    "b: &b 10\na: &a { k:  *b }\nc:\n   <<: [*a]",
		expression:  "explode(.)",
		expected:    []string{"D0, P[], (!!map)::b: 10\na: {k: 10}\nc:\n    k: 10\n"},
	},
	{
		skipDoc:       true,
		description:   "merge anchor not map",
		document:      "a: &a\n  - 0\nc:\n  <<: [*a]\n",
		expectedError: "can only use merge anchors with maps (!!map) or sequences (!!seq) of maps, but got sequence containing !!seq",
		expression:    "explode(.)",
	},
	{
		description:    "Merge one map",
		subdescription: "see https://yaml.org/type/merge.html",
		document:       specDocument + "- << : *CENTRE\n  r: 10\n",
		expression:     ".[4] | explode(.)",
		expected:       []string{expectedSpecResult},
	},

	{
		description: "Get anchor",
		document:    `a: &billyBob cat`,
		expression:  `.a | anchor`,
		expected: []string{
			"D0, P[a], (!!str)::billyBob\n",
		},
	},
	{
		description: "Set anchor",
		document:    `a: cat`,
		expression:  `.a anchor = "foobar"`,
		expected: []string{
			"D0, P[], (!!map)::a: &foobar cat\n",
		},
	},
	{
		description: "Set anchor relatively using assign-update",
		document:    `a: {b: cat}`,
		expression:  `.a anchor |= .b`,
		expected: []string{
			"D0, P[], (!!map)::a: &cat {b: cat}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `a: {c: cat}`,
		expression: `.a anchor |= .b`,
		expected: []string{
			"D0, P[], (!!map)::a: {c: cat}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `a: {c: cat}`,
		expression: `.a anchor = .b`,
		expected: []string{
			"D0, P[], (!!map)::a: {c: cat}\n",
		},
	},
	{
		description: "Get alias",
		document:    `{b: &billyBob meow, a: *billyBob}`,
		expression:  `.a | alias`,
		expected: []string{
			"D0, P[a], (!!str)::billyBob\n",
		},
	},
	{
		description: "Set alias",
		document:    `{b: &meow purr, a: cat}`,
		expression:  `.a alias = "meow"`,
		expected: []string{
			"D0, P[], (!!map)::{b: &meow purr, a: *meow}\n",
		},
	},
	{
		description: "Set alias to blank does nothing",
		document:    `{b: &meow purr, a: cat}`,
		expression:  `.a alias = ""`,
		expected: []string{
			"D0, P[], (!!map)::{b: &meow purr, a: cat}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{b: &meow purr, a: cat}`,
		expression: `.a alias = .c`,
		expected: []string{
			"D0, P[], (!!map)::{b: &meow purr, a: cat}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{b: &meow purr, a: cat}`,
		expression: `.a alias |= .c`,
		expected: []string{
			"D0, P[], (!!map)::{b: &meow purr, a: cat}\n",
		},
	},
	{
		description: "Set alias relatively using assign-update",
		document:    `{b: &meow purr, a: {f: meow}}`,
		expression:  `.a alias |= .f`,
		expected: []string{
			"D0, P[], (!!map)::{b: &meow purr, a: *meow}\n",
		},
	},
	{
		description: "Dont explode alias and anchor - check alias parent",
		skipDoc:     true,
		document:    `{a: &a [1], b: *a}`,
		expression:  `.b[]`,
		expected: []string{
			"D0, P[a 0], (!!int)::1\n",
		},
	},
	{
		description: "Explode alias and anchor - check alias parent",
		skipDoc:     true,
		document:    `{a: &a cat, b: *a}`,
		expression:  `explode(.) | .b`,
		expected: []string{
			"D0, P[b], (!!str)::cat\n",
		},
	},
	{
		description: "Explode splat",
		skipDoc:     true,
		document:    `{a: &a cat, b: *a}`,
		expression:  `explode(.)[]`,
		expected: []string{
			"D0, P[a], (!!str)::cat\n",
			"D0, P[b], (!!str)::cat\n",
		},
	},
	{
		description: "Explode alias and anchor - check original parent",
		skipDoc:     true,
		document:    `{a: &a cat, b: *a}`,
		expression:  `explode(.) | .a`,
		expected: []string{
			"D0, P[a], (!!str)::cat\n",
		},
	},
	{
		description: "Explode alias and anchor",
		document:    `{f : {a: &a cat, b: *a}}`,
		expression:  `explode(.f)`,
		expected: []string{
			"D0, P[], (!!map)::{f: {a: cat, b: cat}}\n",
		},
	},
	{
		description: "Explode with no aliases or anchors",
		document:    `a: mike`,
		expression:  `explode(.a)`,
		expected: []string{
			"D0, P[], (!!map)::a: mike\n",
		},
	},
	{
		description:    "Explode with alias keys",
		subdescription: "No space between alias",
		skipDoc:        true,
		document:       `{f : {a: &a cat, *a: b}}`,
		expression:     `explode(.f)`,
		expected: []string{
			"D0, P[], (!!map)::{f: {a: cat, cat: b}}\n",
		},
		skipForGoccy: true, // can't handle no space between alias
	},
	{
		description: "Explode with alias keys",
		document:    `{f : {a: &a cat, *a : b}}`,
		expression:  `explode(.f)`,
		expected: []string{
			"D0, P[], (!!map)::{f: {a: cat, cat: b}}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{f : {a: &a cat, b: &b {foo: *a}, *a: *b}}`,
		expression: `explode(.f)`,
		expected: []string{
			"D0, P[], (!!map)::{f: {a: cat, b: {foo: cat}, cat: {foo: cat}}}\n",
		},
	},
	{
		description:    "Dereference and update a field",
		subdescription: "Use explode with multiply to dereference an object",
		document:       simpleArrayRef,
		expression:     `.thingOne |= (explode(.) | sort_keys(.)) * {"value": false}`,
		expected:       []string{expectedUpdatedArrayRef},
	},
	{
		skipDoc:        true,
		description:    "Duplicate keys",
		subdescription: "outside merge anchor",
		document:       `{a: 1, a: 2}`,
		expression:     `explode(.)`,
		expected: []string{
			// {a: 2} would also be fine
			"D0, P[], (!!map)::{a: 1, a: 2}\n",
		},
	},
	{
		skipDoc:     true,
		description: "!!str << should not be treated as merge anchor",
		document:    `{!!str <<: {a: 37}}`,
		expression:  `explode(.).a`,
		expected: []string{
			"D0, P[a], (!!null)::null\n",
		},
	},
	{
		description: "Create the path when assigning an anchor as an operand of a binary operator (read-only context)",
		skipDoc:     true,
		document:    `{}`,
		expression:  `({} | .a.b anchor="foo") * .`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: &foo null}}\n",
		},
	},
	{
		description: "Create the path when assigning an alias as an operand of a binary operator (read-only context)",
		skipDoc:     true,
		document:    `{}`,
		expression:  `({} | .a.b alias="foo") * .`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: *foo}}\n",
		},
	},
	{
		skipDoc:     true,
		description: "explode ignores a merge alias that was only assigned by name",
		document:    "b: &b {x: 1}\na: {k: 1}\n",
		expression:  `.a.<< alias="b" | explode(.)`,
		expected:    []string{"D0, P[], (!!map)::b: {x: 1}\na: {k: 1}\n"},
	},
	{
		skipDoc:     true,
		description: "explode ignores a merge list alias that was only assigned by name",
		document:    "b: &b {x: 1}\na: {k: 1}\n",
		expression:  `.a.<< = [1] | .a.<<[0] alias="b" | explode(.)`,
		expected:    []string{"D0, P[], (!!map)::b: {x: 1}\na: {k: 1}\n"},
	},
	{
		skipDoc:     true,
		description: "rename a merged key after explode",
		document:    "b: &b {x: 1}\na: {<<: *b, z: 3}\n",
		expression:  `explode(.a) | (.a.x | key) = "new"`,
		expected:    []string{"D0, P[], (!!map)::b: &b {x: 1}\na: {new: 1, z: 3}\n"},
	},
	{
		skipDoc:     true,
		description: "path of a merged key after explode",
		document:    "b: &b {x: 1}\na: {<<: *b, z: 3}\n",
		expression:  `explode(.a) | .a.x | key | path | join(".")`,
		expected:    []string{"D0, P[a x], (!!str)::a.x\n"},
	},
}

func TestAnchorAliasOperatorScenarios(t *testing.T) {
	for _, tt := range append(anchorOperatorScenarios, fixedAnchorOperatorScenarios...) {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "anchor-and-alias-operators", append(anchorOperatorScenarios, fixedAnchorOperatorScenarios...))
}

func TestExplodeRejectsAliasBomb(t *testing.T) {
	testScenario(t, &expressionScenario{
		description:   "reject excessive alias expansion",
		document:      aliasBomb,
		expression:    "explode(.)",
		expectedError: "YAML alias expansion exceeds limit of 1000000 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)",
	})
}

func TestExplodeRejectsMergeAliasBomb(t *testing.T) {
	document := `a: &a {value: x}
b: &b {a: *a, b: *a, c: *a, d: *a, e: *a, f: *a, g: *a, h: *a, i: *a}
c: &c {a: *b, b: *b, c: *b, d: *b, e: *b, f: *b, g: *b, h: *b, i: *b}
d: &d {a: *c, b: *c, c: *c, d: *c, e: *c, f: *c, g: *c, h: *c, i: *c}
e: &e {a: *d, b: *d, c: *d, d: *d, e: *d, f: *d, g: *d, h: *d, i: *d}
f: &f {a: *e, b: *e, c: *e, d: *e, e: *e, f: *e, g: *e, h: *e, i: *e}
g: &g {a: *f, b: *f, c: *f, d: *f, e: *f, f: *f, g: *f, h: *f, i: *f}
root: {<<: *g}
`
	previous := ConfiguredYamlPreferences.FixMergeAnchorToSpec
	defer func() { ConfiguredYamlPreferences.FixMergeAnchorToSpec = previous }()
	for _, fixed := range []bool{false, true} {
		ConfiguredYamlPreferences.FixMergeAnchorToSpec = fixed
		testScenario(t, &expressionScenario{
			description:   "reject excessive merge alias expansion",
			document:      document,
			expression:    "explode(.)",
			expectedError: "YAML alias expansion exceeds limit of 1000000 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)",
		})
	}
}

func TestEncodeRejectsAliasBomb(t *testing.T) {
	for _, format := range []struct {
		expression string
		encoder    func() Encoder
	}{
		{"to_json", func() Encoder { return NewJSONEncoder(ConfiguredJSONPreferences) }},
		{"to_props", func() Encoder { return NewPropertiesEncoder(ConfiguredPropertiesPreferences) }},
	} {
		if format.encoder() == nil {
			continue
		}
		testScenario(t, &expressionScenario{
			description:   "reject excessive alias expansion in " + format.expression,
			document:      aliasBomb,
			expression:    format.expression,
			expectedError: "YAML alias expansion exceeds limit of 1000000 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)",
		})
	}
}

func TestDirectEncodersRejectAliasBomb(t *testing.T) {
	encoders := []struct {
		name    string
		encoder func() Encoder
	}{
		{"kyaml", func() Encoder { return NewKYamlEncoder(ConfiguredKYamlPreferences) }},
		{"shell variables", func() Encoder { return NewShellVariablesEncoder() }},
	}
	for _, format := range encoders {
		t.Run(format.name, func(t *testing.T) {
			encoder := format.encoder()
			if encoder == nil {
				t.Skip("format is not enabled in this build")
			}
			documents, err := readDocuments(strings.NewReader(aliasBomb), "sample.yml", 0, NewYamlDecoder(ConfiguredYamlPreferences))
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err = encoder.Encode(&output, documents.Front().Value.(*CandidateNode))
			if err == nil || err.Error() != "YAML alias expansion exceeds limit of 1000000 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)" {
				t.Fatalf("expected alias expansion error, got %v", err)
			}
			if output.Len() != 0 {
				t.Fatalf("unexpected output: %q", output.String())
			}
		})
	}
}

func TestAliasExpansionScalarBytes(t *testing.T) {
	previous := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previous }()
	ConfiguredSecurityPreferences = SecurityPreferences{}

	largeScalar := &CandidateNode{Kind: ScalarNode, Value: strings.Repeat("x", 1024*1024)}
	if err := checkAliasExpansion(largeScalar); err != nil {
		t.Fatalf("direct scalar should not count as expanded scalar data: %v", err)
	}

	root := &CandidateNode{Kind: SequenceNode, Content: make([]*CandidateNode, 11000)}
	for index := range root.Content {
		root.Content[index] = &CandidateNode{Kind: AliasNode, Alias: largeScalar}
	}
	err := checkAliasExpansion(root)
	expected := "YAML alias expansion exceeds estimated scalar data limit of 134217728 bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)"
	if err == nil || err.Error() != expected {
		t.Fatalf("expected scalar byte limit error %q, got %v", expected, err)
	}

	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = -1
	ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
	ConfiguredSecurityPreferences.MaxExpansionBytes = -1
	ConfiguredSecurityPreferences.MaxExpansionBytesSet = true
	if err := checkAliasExpansion(root); err != nil {
		t.Fatalf("disabled alias expansion limits should allow large scalar aliases: %v", err)
	}
}

func TestConfigurableAliasExpansionByteLimit(t *testing.T) {
	previous := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previous }()
	ConfiguredSecurityPreferences = SecurityPreferences{
		MaxAliasExpansionNodes:    DefaultMaxAliasExpansionNodes,
		MaxAliasExpansionNodesSet: true,
		MaxExpansionBytes:         0,
		MaxExpansionBytesSet:      true,
	}
	scalar := &CandidateNode{Kind: ScalarNode, Value: "x"}
	root := &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{
		scalar,
		{Kind: AliasNode, Alias: scalar},
	}}
	expected := "YAML alias expansion exceeds estimated scalar data limit of 0 bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)"
	if err := checkAliasExpansion(root); err == nil || err.Error() != expected {
		t.Fatalf("expected byte limit error %q, got %v", expected, err)
	}

	ConfiguredSecurityPreferences.MaxExpansionBytes = 1
	if err := checkAliasExpansion(root); err != nil {
		t.Fatalf("raised byte limit: %v", err)
	}
	ConfiguredSecurityPreferences.MaxExpansionBytes = -1
	if err := checkAliasExpansion(root); err != nil {
		t.Fatalf("disabled byte limit: %v", err)
	}
}

func TestExistingSecurityPreferencesUseAliasDefaults(t *testing.T) {
	previous := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previous }()

	ConfiguredSecurityPreferences = SecurityPreferences{DisableFileOps: true}
	sequence := &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{{Kind: ScalarNode}, {Kind: ScalarNode}}}
	alias := &CandidateNode{Kind: AliasNode, Alias: sequence}
	if err := checkAliasExpansion(alias); err != nil {
		t.Fatalf("existing keyed security preferences should use the default alias limit: %v", err)
	}

	ConfiguredSecurityPreferences = SecurityPreferences{
		MaxAliasExpansionNodes:    0,
		MaxAliasExpansionNodesSet: true,
	}
	if err := checkAliasExpansion(alias); err == nil || err.Error() != "YAML alias expansion exceeds limit of 0 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)" {
		t.Fatalf("explicit zero alias limit should be preserved, got %v", err)
	}
}

func TestAliasExpansionCycle(t *testing.T) {
	sequence := &CandidateNode{Kind: SequenceNode}
	sequence.Content = []*CandidateNode{{Kind: AliasNode, Alias: sequence}}
	if err := checkAliasExpansion(sequence); err == nil || err.Error() != "cannot expand cyclic YAML alias" {
		t.Fatalf("expected cyclic alias error, got %v", err)
	}
}

func TestAliasExpansionLimit(t *testing.T) {
	leaf := &CandidateNode{Kind: ScalarNode}
	branch := &CandidateNode{Kind: SequenceNode, Content: make([]*CandidateNode, 999)}
	for index := range branch.Content {
		branch.Content[index] = leaf
	}
	root := &CandidateNode{Kind: SequenceNode, Content: make([]*CandidateNode, 1000)}
	for index := range root.Content {
		root.Content[index] = branch
	}
	if err := checkAliasExpansion(root); err != nil {
		t.Fatalf("large document without aliases: %v", err)
	}
	alias := &CandidateNode{Kind: AliasNode, Alias: root}
	root.Content = root.Content[:999]
	if err := checkAliasExpansion(alias); err != nil {
		t.Fatalf("alias below limit: %v", err)
	}
	root.Content = append(root.Content, branch)
	if err := checkAliasExpansion(alias); err == nil || err.Error() != "YAML alias expansion exceeds limit of 1000000 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)" {
		t.Fatalf("expected alias expansion error above limit, got %v", err)
	}
}

func TestConfigurableAliasExpansionLimit(t *testing.T) {
	previous := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previous }()
	sequence := &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{{Kind: ScalarNode}, {Kind: ScalarNode}}}
	alias := &CandidateNode{Kind: AliasNode, Alias: sequence}
	for _, scenario := range []struct {
		limit       int
		expectedErr string
	}{
		{0, "YAML alias expansion exceeds limit of 0 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{2, "YAML alias expansion exceeds limit of 2 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{3, ""},
		{4, ""},
		{-1, ""},
		{-2, "alias expansion limit must be -1 or greater"},
	} {
		ConfiguredSecurityPreferences.MaxAliasExpansionNodes = scenario.limit
		ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
		err := checkAliasExpansion(alias)
		if scenario.expectedErr == "" && err != nil {
			t.Errorf("limit %d: unexpected error: %v", scenario.limit, err)
		} else if scenario.expectedErr != "" && (err == nil || err.Error() != scenario.expectedErr) {
			t.Errorf("limit %d: expected %q, got %v", scenario.limit, scenario.expectedErr, err)
		}
	}
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = -1
	ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
	sequence.Content = append(sequence.Content, alias)
	if err := checkAliasExpansion(sequence); err == nil || err.Error() != "cannot expand cyclic YAML alias" {
		t.Fatalf("disabled limit must still reject cycles, got %v", err)
	}
}

func TestAliasExpansionLimitOverflow(t *testing.T) {
	previous := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previous }()
	root := &CandidateNode{Kind: ScalarNode}
	for index := 0; index < 70; index++ {
		root = &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{
			{Kind: AliasNode, Alias: root},
			{Kind: AliasNode, Alias: root},
		}}
	}
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = int(^uint(0) >> 1)
	ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
	if err := checkAliasExpansion(root); err == nil {
		t.Fatal("expected expansion above the largest limit to be rejected")
	}
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = -1
	if err := checkAliasExpansion(root); err != nil {
		t.Fatalf("disabled limit: %v", err)
	}
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = DefaultMaxAliasExpansionNodes
	ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
	ConfiguredSecurityPreferences.MaxExpansionBytes = -1
	ConfiguredSecurityPreferences.MaxExpansionBytesSet = true
	alias := &CandidateNode{Kind: AliasNode, Alias: root}
	expected := "YAML alias expansion exceeds limit of 1000000 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"
	if err := checkAliasExpansion(alias); err == nil || err.Error() != expected {
		t.Fatalf("expected aliased root expansion error %q, got %v", expected, err)
	}
}

func TestAliasExpansionNestedAliasChain(t *testing.T) {
	previous := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previous }()
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = 1000
	ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
	root := &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{{Kind: ScalarNode, Value: "x"}}}
	for index := 0; index < 200; index++ {
		root = &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{
			{Kind: AliasNode, Alias: root},
		}}
	}
	if err := checkAliasExpansion(&CandidateNode{Kind: AliasNode, Alias: root}); err != nil {
		t.Fatalf("nested alias chain should be estimated once per resolved node: %v", err)
	}
}

func TestAliasExpansionMemoisesNestedAliasSubtrees(t *testing.T) {
	root := &CandidateNode{Kind: ScalarNode}
	const depth = 400
	for index := 0; index < depth; index++ {
		root = &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{
			root,
			{Kind: AliasNode, Alias: root},
		}}
	}
	_, measurements, err := measureAliasExpansion(root, map[*CandidateNode]bool{}, ^uint64(0), ^uint64(0))
	if err != nil {
		t.Fatal(err)
	}
	if measurements > depth*4+10 {
		t.Fatalf("expected linear node measurements, got %d for depth %d", measurements, depth)
	}
}

func TestAliasExpansionRaisedLimit(t *testing.T) {
	previous := ConfiguredSecurityPreferences.MaxAliasExpansionNodes
	defer func() { ConfiguredSecurityPreferences.MaxAliasExpansionNodes = previous }()
	leaf := &CandidateNode{Kind: ScalarNode}
	branch := &CandidateNode{Kind: SequenceNode, Content: make([]*CandidateNode, 999)}
	for index := range branch.Content {
		branch.Content[index] = leaf
	}
	root := &CandidateNode{Kind: SequenceNode, Content: make([]*CandidateNode, 1000)}
	for index := range root.Content {
		root.Content[index] = branch
	}
	alias := &CandidateNode{Kind: AliasNode, Alias: root}
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = DefaultMaxAliasExpansionNodes
	if err := checkAliasExpansion(alias); err == nil {
		t.Fatal("expected expansion above the default limit to be rejected")
	}
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = DefaultMaxAliasExpansionNodes + 1
	if err := checkAliasExpansion(alias); err != nil {
		t.Fatalf("raised limit: %v", err)
	}
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = -1
	if err := checkAliasExpansion(alias); err != nil {
		t.Fatalf("disabled limit: %v", err)
	}
}

func TestAnchorAliasOperatorLegacyMergeScenarios(t *testing.T) {
	setFixMergeAnchorToSpec(t, false)
	for _, tt := range append(badAnchorOperatorScenarios, anchorOperatorScenarios...) {
		testScenario(t, &tt)
	}
	appendOperatorDocumentScenario(t, "anchor-and-alias-operators", badAnchorOperatorScenarios)
}

// Copying what is left at every level of nested inline merges takes quadratic time and memory.
func TestExplodeNestedInlineMergesDoesNotCopyEachLevel(t *testing.T) {
	setFixMergeAnchorToSpec(t, true)
	explodeAllocations := func(levels int) float64 {
		inputs, err := readDocument(strings.Repeat("{<<: ", levels)+"{x: 1}"+strings.Repeat("}", levels), "sample.yml", 0)
		if err != nil {
			t.Fatal(err)
		}
		node := inputs.Front().Value.(*CandidateNode)
		return testing.AllocsPerRun(1, func() {
			if err := explodeNode(node.Copy(), Context{}); err != nil {
				t.Error(err)
			}
		})
	}
	small, large := explodeAllocations(100), explodeAllocations(400)
	if large > small*6 {
		t.Errorf("4 times the levels made %v allocations instead of %v", large, small)
	}
}
