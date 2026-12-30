package yqlib

import (
	"testing"
)

var addOperatorScenarios = []expressionScenario{
	{
		skipDoc:    true,
		expression: `"foo" + "bar"`,
		expected: []string{
			"D0, P[], (!!str)::foobar\n",
		},
	},
	{
		skipDoc:    true,
		expression: `[] | .[] | "foo" + .`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		expression: `[] | .[] | . + "foo"`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		expression: `select(.) | "foo" + "bar"`,
		expected: []string{
			"D0, P[], (!!str)::foobar\n", // jq does not do this :/ - but yq has for quite some time.
		},
	},
	{
		skipDoc:    true,
		document:   "apples: 3",
		expression: `.apples + 3`,
		expected: []string{
			"D0, P[apples], (!!int)::6\n",
		},
	},
	{
		skipDoc:    true,
		document:   "apples: 3",
		expression: `.bobo + 3`,
		expected: []string{
			"D0, P[], (!!int)::3\n",
		},
	},
	{
		skipDoc:    true,
		expression: `select(.) | "cat" + .`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		document:   `[]`,
		expression: `.[] | (.a + "|" + .b)`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		document:   `[]`,
		expression: `.[] | (.a + "|")`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		document:   `[]`,
		expression: `.[] | ("|" + .a)`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		document:   `resources: [foo, bar, baz]`,
		expression: `.missing + .resources | .[]`,
		expected: []string{
			"D0, P[resources 0], (!!str)::foo\n",
			"D0, P[resources 1], (!!str)::bar\n",
			"D0, P[resources 2], (!!str)::baz\n",
		},
	},
	{
		skipDoc:    true,
		document:   `resources: [foo, bar, baz]`,
		expression: `. | .missing + .resources | .[]`,
		expected: []string{
			"D0, P[resources 0], (!!str)::foo\n",
			"D0, P[resources 1], (!!str)::bar\n",
			"D0, P[resources 2], (!!str)::baz\n",
		},
	},
	{
		skipDoc:    true,
		document:   `resources: [foo, bar, baz]`,
		expression: `. | .missing + .resources`,
		expected: []string{
			"D0, P[resources], (!!seq)::[foo, bar, baz]\n",
		},
	},
	{
		skipDoc:    true,
		document:   `resources: [foo, bar, baz]`,
		expression: `. | .missing + .resources | .[]`,
		expected: []string{
			"D0, P[resources 0], (!!str)::foo\n",
			"D0, P[resources 1], (!!str)::bar\n",
			"D0, P[resources 2], (!!str)::baz\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{a: foo, b: bar}, {a: 1, b: 2}]`,
		expression: ".[] | .a + .b",
		expected: []string{
			"D0, P[0 a], (!!str)::foobar\n",
			"D0, P[1 a], (!!int)::3\n",
		},
	},
	{
		skipDoc:     true,
		description: "add sequence creates a new sequence",
		expression:  `["a"] as $f | {0:$f + ["b"], 1:$f}`,
		expected: []string{
			"D0, P[], (!!map)::0:\n    - a\n    - b\n1:\n    - a\n",
		},
	},
	{
		skipDoc:    true,
		document:   `a: key`,
		expression: `. += {"key": "b"}`,
		expected: []string{
			"D0, P[], (!!map)::a: key\nkey: b\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[[c], [b]]`,
		expression: `.[] | . += "a"`,
		expected: []string{
			"D0, P[0], (!!seq)::[c, a]\n",
			"D0, P[1], (!!seq)::[b, a]\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{}`,
		expression: "(.a + .b) as $x | .",
		expected: []string{
			"D0, P[], (!!map)::{}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `a: 0`,
		expression: ".a += .b.c",
		expected: []string{
			"D0, P[], (!!map)::a: 0\n",
		},
	},

	{
		description: "Concatenate arrays",
		document:    `{a: [1,2], b: [3,4]}`,
		expression:  `.a + .b`,
		expected: []string{
			"D0, P[a], (!!seq)::[1, 2, 3, 4]\n",
		},
	},
	{
		description:           "Concatenate to existing array",
		subdescription:        "Note that the styling of `a` is kept.",
		document:              "a: [1,2]\nb:\n  - 3\n  - 4",
		dontFormatInputForDoc: true,
		expression:            `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: [1, 2, 3, 4]\nb:\n    - 3\n    - 4\n",
		},
	},
	{
		skipDoc:    true,
		expression: `[1] + ([2], [3])`,
		expected: []string{
			"D0, P[], (!!seq)::- 1\n- 2\n",
			"D0, P[], (!!seq)::- 1\n- 3\n",
		},
	},
	{
		description: "Concatenate null to array",
		document:    `{a: [1,2]}`,
		expression:  `.a + null`,
		expected: []string{
			"D0, P[a], (!!seq)::[1, 2]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Concatenate to empty array",
		document:    `{a: []}`,
		expression:  `.a + "cat"`,
		expected: []string{
			"D0, P[a], (!!seq)::- cat\n",
		},
	},
	{
		description:           "Append to existing array",
		subdescription:        "Note that the styling is copied from existing array elements",
		dontFormatInputForDoc: true,
		document:              `a: ['dog']`,
		expression:            `.a += "cat"`,
		expected: []string{
			"D0, P[], (!!map)::a: ['dog', 'cat']\n",
		},
	},
	{
		description: "Prepend to existing array",
		document:    `a: [dog]`,
		expression:  `.a = ["cat"] + .a`,
		expected: []string{
			"D0, P[], (!!map)::a: [cat, dog]\n",
		},
	},
	{
		skipDoc:        true,
		description:    "Concatenate to existing array",
		subdescription: "does not modify original",
		document:       `{a: ['dog'], b: cat}`,
		expression:     `.a = .a + .b`,
		expected: []string{
			"D0, P[], (!!map)::{a: ['dog', 'cat'], b: cat}\n",
		},
	},
	{
		skipDoc:     true,
		description: "Concatenate to empty array",
		document:    `a: []`,
		expression:  `.a += "cat"`,
		expected: []string{
			"D0, P[], (!!map)::a:\n    - cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Concatenate to existing array",
		document:    `a: [dog]`,
		expression:  `.a += "cat"`,
		expected: []string{
			"D0, P[], (!!map)::a: [dog, cat]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Concatenate to empty object",
		document:    `{a: {}}`,
		expression:  `.a + {"b": "cat"}`,
		expected: []string{
			"D0, P[a], (!!map)::b: cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Concatenate to existing object",
		document:    `{a: {c: dog}}`,
		expression:  `.a + {"b": "cat"}`,
		expected: []string{
			"D0, P[a], (!!map)::{c: dog, b: cat}\n",
		},
	},
	{
		skipDoc:        true,
		description:    "Concatenate to existing object",
		subdescription: "matches stylig",
		document:       "a:\n  c: dog",
		expression:     `.a + {"b": "cat"}`,
		expected: []string{
			"D0, P[a], (!!map)::c: dog\nb: cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Concatenate to empty object in place",
		document:    `a: {}`,
		expression:  `.a += {"b": "cat"}`,
		expected: []string{
			"D0, P[], (!!map)::a:\n    b: cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Concatenate to existing object in place",
		document:    `a: {c: dog}`,
		expression:  `.a += {"b": "cat"}`,
		expected: []string{
			"D0, P[], (!!map)::a: {c: dog, b: cat}\n",
		},
	},
	{
		description: "Add new object to array",
		document:    `a: [{dog: woof}]`,
		expression:  `.a + {"cat": "meow"}`,
		expected: []string{
			"D0, P[a], (!!seq)::[{dog: woof}, {cat: meow}]\n",
		},
	},
	{
		description: "Relative append",
		document:    `a: { a1: {b: [cat]}, a2: {b: [dog]}, a3: {} }`,
		expression:  `.a[].b += ["mouse"]`,
		expected: []string{
			"D0, P[], (!!map)::a: {a1: {b: [cat, mouse]}, a2: {b: [dog, mouse]}, a3: {b: [mouse]}}\n",
		},
	},
	{
		description: "String concatenation",
		document:    `{a: cat, b: meow}`,
		expression:  `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::{a: catmeow, b: meow}\n",
		},
	},
	{
		description: "String concatenation - str + int",
		skipDoc:     true,
		document:    `{a: !cool cat, b: meow}`,
		expression:  `.a + 3`,
		expected: []string{
			"D0, P[a], (!cool)::cat3\n",
		},
	},
	{
		description: "String concatenation - int + str",
		skipDoc:     true,
		document:    `{a: !cool cat, b: meow}`,
		expression:  `3 + .a`,
		expected: []string{
			"D0, P[], (!cool)::3cat\n",
		},
	},
	{
		skipDoc:    true,
		expression: `null + "cat"`,
		expected: []string{
			"D0, P[], (!!str)::cat\n",
		},
	},
	{
		skipDoc:    true,
		expression: `"cat" + null`,
		expected: []string{
			"D0, P[], (!!str)::cat\n",
		},
	},
	{
		description:    "Number addition - float",
		subdescription: "If the lhs or rhs are floats then the expression will be calculated with floats.",
		document:       `{a: 3, b: 4.9}`,
		expression:     `.a = .a + .b`,
		expected: []string{
			"D0, P[], (!!map)::{a: 7.9, b: 4.9}\n",
		},
	},
	{
		description:    "Number addition - int",
		subdescription: "If both the lhs and rhs are ints then the expression will be calculated with ints.",
		document:       `{a: 3, b: 4}`,
		expression:     `.a = .a + .b`,
		expected: []string{
			"D0, P[], (!!map)::{a: 7, b: 4}\n",
		},
	},
	{
		description: "Increment numbers",
		document:    `{a: 3, b: 5}`,
		expression:  `.[] += 1`,
		expected: []string{
			"D0, P[], (!!map)::{a: 4, b: 6}\n",
		},
	},
	{
		description:    "Date addition",
		subdescription: "You can add durations to dates. Assumes RFC3339 date time format, see [date-time operators](https://mikefarah.gitbook.io/yq/operators/date-time-operators) for more information.",
		document:       `a: 2021-01-01T00:00:00Z`,
		expression:     `.a += "3h10m"`,
		expected: []string{
			"D0, P[], (!!map)::a: 2021-01-01T03:10:00Z\n",
		},
	},
	{
		description: "Date addition -date only",
		skipDoc:     true,
		document:    `a: 2021-01-01`,
		expression:  `.a += "24h"`,
		expected: []string{
			"D0, P[], (!!map)::a: 2021-01-02T00:00:00Z\n",
		},
	},
	{
		description:    "Date addition - custom format",
		subdescription: "You can add durations to dates. See [date-time operators](https://mikefarah.gitbook.io/yq/operators/date-time-operators) for more information.",
		document:       `a: Saturday, 15-Dec-01 at 2:59AM GMT`,
		expression:     `with_dtf("Monday, 02-Jan-06 at 3:04PM MST", .a += "3h1m")`,
		expected: []string{
			"D0, P[], (!!map)::a: Saturday, 15-Dec-01 at 6:00AM GMT\n",
		},
	},
	{
		skipDoc:        true,
		description:    "Date addition - custom format",
		subdescription: "You can add durations to dates. See [date-time operators](https://mikefarah.gitbook.io/yq/operators/date-time-operators) for more information.",
		document:       `a: !cat Saturday, 15-Dec-01 at 2:59AM GMT`,
		expression:     `with_dtf("Monday, 02-Jan-06 at 3:04PM MST", .a += "3h1m")`,
		expected: []string{
			"D0, P[], (!!map)::a: !cat Saturday, 15-Dec-01 at 6:00AM GMT\n",
		},
	},
	{
		skipDoc:     true,
		description: "empty add shouldn't add",
		document:    `[]`,
		expression:  `.[]  | (.a + "cat")`,
		expected:    []string{},
	},
	{
		skipDoc:     true,
		description: "empty add shouldn't add",
		document:    `[]`,
		expression:  `.[]  | (.a + "cat" + .b)`,
		expected:    []string{},
	},
	{
		skipDoc:        true,
		description:    "Add to empty",
		subdescription: "should behave like null",
		expression:     `.nada + "cat"`,
		expected: []string{
			"D0, P[], (!!str)::cat\n",
		},
	},
	{
		description:    "Add to null",
		subdescription: "Adding to null simply returns the rhs",
		expression:     `null + "cat"`,
		expected: []string{
			"D0, P[], (!!str)::cat\n",
		},
	},
	{
		description:    "Add maps to shallow merge",
		subdescription: "Adding objects together shallow merges them. Use `*` to deeply merge.",
		document:       "a: {thing: {name: Astuff, value: x}, a1: cool}\nb: {thing: {name: Bstuff, legs: 3}, b1: neat}",
		expression:     `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: {thing: {name: Bstuff, legs: 3}, a1: cool, b1: neat}\nb: {thing: {name: Bstuff, legs: 3}, b1: neat}\n",
		},
	},
	{
		description:    "Custom types: that are really strings",
		subdescription: "When custom tags are encountered, yq will try to decode the underlying type.",
		document:       "a: !horse cat\nb: !goat _meow",
		expression:     `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: !horse cat_meow\nb: !goat _meow\n",
		},
	},
	{
		description:    "Custom types: that are really numbers",
		subdescription: "When custom tags are encountered, yq will try to decode the underlying type.",
		document:       "a: !horse 1.2\nb: !goat 2.3",
		expression:     `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: !horse 3.5\nb: !goat 2.3\n",
		},
	},
	{
		skipDoc:    true,
		document:   "a: !horse 2\nb: !goat 2.3",
		expression: `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: !horse 4.3\nb: !goat 2.3\n",
		},
	},
	{
		skipDoc:    true,
		document:   "a: 2\nb: !goat 2.3",
		expression: `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: 4.3\nb: !goat 2.3\n",
		},
	},
	{
		skipDoc:     true,
		description: "Custom types: that are really ints",
		document:    "a: !horse 2\nb: !goat 3",
		expression:  `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: !horse 5\nb: !goat 3\n",
		},
	},
	{
		description:    "Custom types: that are really arrays",
		skipDoc:        true,
		subdescription: "when custom tags are encountered, yq will try to decode the underlying type.",
		document:       "a: !horse [a]\nb: !goat [b]",
		expression:     `.a += .b`,
		expected: []string{
			"D0, P[], (!!map)::a: !horse [a, b]\nb: !goat [b]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Keep anchors",
		document:    "a: &horse [1]",
		expression:  `.a += 2`,
		expected: []string{
			"D0, P[], (!!map)::a: &horse [1, 2]\n",
		},
	},
	{
		skipDoc:       true,
		description:   "Add sequence to map",
		document:      "a: {x: cool}",
		expression:    `.a += [2]`,
		expectedError: "!!seq () cannot be added to a !!map (a)",
	},
	{
		skipDoc:       true,
		description:   "Add sequence to scalar",
		document:      "a: cool",
		expression:    `.a += [2]`,
		expectedError: "!!seq () cannot be added to a !!str (a)",
	},
	{
		// Regression test for https://issues.oss-fuzz.com/issues/383860504
		// Adding a map to itself must not panic when sequence keys contain
		// single-entry mappings with a null key in one and a non-null key
		// in the other.
		skipDoc:    true,
		document:   "? [{~: ~}]\n: v1\n? [{2: ~}]\n: v2",
		expression: `. += .`,
		expected: []string{
			"D0, P[], (!!map)::? [{~: ~}]\n: v1\n? [{2: ~}]\n: v2\n",
		},
	},
	{
		// int64 + int64 that overflows int64. See issue #2820: previously
		// this silently wrapped (MaxInt64 + 1 -> MinInt64).
		description:   "Add integers that overflow int64",
		skipDoc:       true,
		document:      `a: 9223372036854775807`,
		expression:    `.a + 1`,
		expectedError: "9223372036854775807 + 1 overflows int64",
	},
	{
		description: "Add up all the elements of an array",
		document:    `[1, 2, 3]`,
		expression:  `add`,
		expected: []string{
			"D0, P[], (!!int)::6\n",
		},
	},
	{
		description:    "Add up strings, arrays and maps",
		subdescription: "Each type is added in the same way as it is with `+`. For a map, it is the values that are added.",
		document:       `{a: [cat, " ", dog], b: [[1], [2, 3]], c: [{x: 1, y: 2}, {y: 3}], d: {x: 1, y: 2}}`,
		expression:     `.[] |= add`,
		expected: []string{
			"D0, P[], (!!map)::{a: cat dog, b: [1, 2, 3], c: {x: 1, y: 3}, d: 3}\n",
		},
	},
	{
		description:    "Adding up nulls and empty arrays",
		subdescription: "Nulls are ignored, and there is nothing to add in an empty array.",
		document:       `[[1, null, 2], []]`,
		expression:     `map(add)`,
		expected: []string{
			"D0, P[], (!!seq)::[3, null]\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [[1], [2]]}`,
		expression: `(.a | add), .a`,
		expected: []string{
			"D0, P[a], (!!seq)::[1, 2]\n",
			"D0, P[a], (!!seq)::[[1], [2]]\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[a, 1, true]`,
		expression: `add`,
		expected: []string{
			"D0, P[], (!!str)::a1true\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[12, a]`,
		expression: `add`,
		expected: []string{
			"D0, P[], (!!str)::12a\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[1, 2.5]`,
		expression: `add`,
		expected: []string{
			"D0, P[], (!!float)::3.5\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[0x1, 2]`,
		expression: `add`,
		expected: []string{
			"D0, P[], (!!int)::0x3\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{a: 1}, {b: 2, a: 5, 1: w}, {1: x, "1": y}]`,
		expression: `add`,
		expected: []string{
			"D0, P[], (!!map)::{a: 5, b: 2, 1: x, \"1\": y}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{? {a: 1} : 1, ? [b] : 1}, {? {a: 1} : 2}]`,
		expression: `add`,
		expected: []string{
			"D0, P[], (!!map)::{? {a: 1} : 2, ? [b] : 1}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a [1], b: [*a, [2]]}`,
		expression: `.b | add`,
		expected: []string{
			"D0, P[b], (!!seq)::[1, 2]\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a [1, 2], b: *a}`,
		expression: `.b | add`,
		expected: []string{
			"D0, P[b], (!!int)::3\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [{x: 1}]}`,
		expression: `.a | add.x`,
		expected: []string{
			"D0, P[a x], (!!int)::1\n",
		},
	},
	{
		skipDoc:      true,
		skipForGoccy: true,
		document:     "a: [1, 2] # total\n",
		expression:   `.a |= add`,
		expected: []string{
			"D0, P[], (!!map)::a: 3 # total\n",
		},
	},
	{
		skipDoc:      true,
		skipForGoccy: true,
		document:     "- 1 # one\n- 2 # two\n",
		expression:   `add`,
		expected: []string{
			"D0, P[], (!!int)::3\n",
		},
	},
	{
		skipDoc:    true,
		document:   `["2024-01-01", 24h]`,
		expression: `with_dtf("2006-01-02"; add)`,
		expected: []string{
			"D0, P[], (!!str)::2024-01-02\n",
		},
	},
	{
		skipDoc:       true,
		document:      `[{a: 1}, 2]`,
		expression:    `add`,
		expectedError: `!!int ([1]) cannot be added to a !!map ([0])`,
	},
	{
		skipDoc:       true,
		document:      `[a, [b]]`,
		expression:    `add`,
		expectedError: `!!seq ([1]) cannot be added to a !!str ([0])`,
	},
	{
		skipDoc:       true,
		document:      `[9223372036854775807, 1]`,
		expression:    `add`,
		expectedError: `9223372036854775807 + 1 overflows int64`,
	},
	{
		skipDoc:       true,
		document:      `cat`,
		expression:    `add`,
		expectedError: `cannot add the elements of !!str, can only operate on arrays and maps`,
	},
	{
		skipDoc:       true,
		document:      `{a: null}`,
		expression:    `.a | add`,
		expectedError: `cannot add the elements of !!null, can only operate on arrays and maps`,
	},
	{
		skipDoc:    true,
		document:   `{x: &x {a: 1}, y: &y {b: 2}, l: [{<<: *x, <<: *y, c: 1}, {c: 2, d: 3}]}`,
		expression: `.l | add`,
		expected: []string{
			"D0, P[l], (!!map)::{<<: *x, <<: *y, c: 2, d: 3}\n",
		},
	},
	{
		skipDoc:    true,
		document:   "[1, 2]\n---\n[3, 4]\n---\n[]\n",
		expression: `add`,
		expected: []string{
			"D0, P[], (!!int)::3\n",
			"D1, P[], (!!int)::7\n",
			"D2, P[], (!!null)::null\n",
		},
	},
}

func TestAddOperatorScenarios(t *testing.T) {
	for _, tt := range addOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "add", addOperatorScenarios)
}
