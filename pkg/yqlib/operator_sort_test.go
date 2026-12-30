package yqlib

import "testing"

var sortByOperatorScenarios = []expressionScenario{
	{
		description: "Sort by string field",
		document:    "[{a: banana},{a: cat},{a: apple}]",
		expression:  `sort_by(.a)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: apple}, {a: banana}, {a: cat}]\n",
		},
	},
	{
		description: "Sort by string field",
		skipDoc:     true,
		document:    "[{a: banana},{a: apple}]",
		expression:  `sort_by(.a)[]`,
		expected: []string{
			"D0, P[0], (!!map)::{a: apple}\n",
			"D0, P[1], (!!map)::{a: banana}\n",
		},
	},
	{
		description: "Sort by with null",
		skipDoc:     true,
		document:    "[{a: banana},null,{a: apple}]",
		expression:  `sort_by(.a)[]`,
		expected: []string{
			"D0, P[0], (!!null)::null\n",
			"D0, P[1], (!!map)::{a: apple}\n",
			"D0, P[2], (!!map)::{a: banana}\n",
		},
	},
	{
		description: "Sort by multiple fields",
		document:    "[{a: dog},{a: cat, b: banana},{a: cat, b: apple}]",
		expression:  `sort_by(.a, .b)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: cat, b: apple}, {a: cat, b: banana}, {a: dog}]\n",
		},
	},
	{
		description: "Sort by multiple fields",
		skipDoc:     true,
		document:    "[{a: dog, b: good},{a: cat, c: things},{a: cat, b: apple}]",
		expression:  `sort_by(.a, .b)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: cat, c: things}, {a: cat, b: apple}, {a: dog, b: good}]\n",
		},
	},
	{
		description: "Sort by multiple fields",
		skipDoc:     true,
		document:    "[{a: dog, b: 0.1},{a: cat, b: 0.01},{a: cat, b: 0.001}]",
		expression:  `sort_by(.a, .b)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: cat, b: 0.001}, {a: cat, b: 0.01}, {a: dog, b: 0.1}]\n",
		},
	},
	{
		description:    "Sort descending by string field",
		subdescription: "Use sort with reverse to sort in descending order.",
		document:       "[{a: banana},{a: cat},{a: apple}]",
		expression:     `sort_by(.a) | reverse`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: cat}, {a: banana}, {a: apple}]\n",
		},
	},
	{
		description: "Sort array in place",
		document:    "cool: [{a: banana},{a: cat},{a: apple}]",
		expression:  `.cool |= sort_by(.a)`,
		expected: []string{
			"D0, P[], (!!map)::cool: [{a: apple}, {a: banana}, {a: cat}]\n",
		},
	},
	{
		description:    "Sort array of objects by key",
		subdescription: "Note that you can give sort_by complex expressions, not just paths",
		document:       "cool: [{b: banana},{a: banana},{c: banana}]",
		expression:     `.cool |= sort_by(keys | .[0])`,
		expected: []string{
			"D0, P[], (!!map)::cool: [{a: banana}, {b: banana}, {c: banana}]\n",
		},
	},
	{
		description:    "Sort a map",
		subdescription: "Sorting a map, by default this will sort by the values",
		document:       "y: b\nz: a\nx: c\n",
		expression:     `sort`,
		expected: []string{
			"D0, P[], (!!map)::z: a\ny: b\nx: c\n",
		},
	},
	{
		description:    "Sort a map by keys",
		subdescription: "Use sort_by to sort a map using a custom function",
		document:       "Y: b\nz: a\nx: c\n",
		expression:     `sort_by(key | downcase)`,
		expected: []string{
			"D0, P[], (!!map)::x: c\nY: b\nz: a\n",
		},
	},
	{
		description:    "Sort is stable",
		subdescription: "Note the order of the elements in unchanged when equal in sorting.",
		document:       "[{a: banana, b: 1}, {a: banana, b: 2}, {a: banana, b: 3}, {a: banana, b: 4}]",
		expression:     `sort_by(.a)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: banana, b: 1}, {a: banana, b: 2}, {a: banana, b: 3}, {a: banana, b: 4}]\n",
		},
	},
	{
		description: "Sort by numeric field",
		document:    "[{a: 10},{a: 100},{a: 1}]",
		expression:  `sort_by(.a)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: 1}, {a: 10}, {a: 100}]\n",
		},
	},
	{
		description: "Sort by custom date field",
		document:    `[{a: "12-Jun-2011"},{a: "23-Dec-2010"},{a: "10-Aug-2011"}]`,
		expression:  `with_dtf("02-Jan-2006"; sort_by(.a))`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: \"23-Dec-2010\"}, {a: \"12-Jun-2011\"}, {a: \"10-Aug-2011\"}]\n",
		},
	},
	{
		skipDoc:    true,
		document:   "[{a: 1.1},{a: 1.001},{a: 1.01}]",
		expression: `sort_by(.a)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: 1.001}, {a: 1.01}, {a: 1.1}]\n",
		},
	},
	{
		description: "Sort, nulls come first",
		document:    "[8,3,null,6, true, false, cat]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[null, false, true, 3, 6, 8, cat]\n",
		},
	},
	{
		description: "Sort, nulls come first",
		skipDoc:     true,
		document:    "[8,null]",
		expression:  `sort[]`,
		expected: []string{
			"D0, P[0], (!!null)::null\n",
			"D0, P[1], (!!int)::8\n",
		},
	},
	{
		skipDoc:     true,
		description: "false before true",
		document:    "[{a: false, b: 1}, {a: true, b: 2}, {a: false, b: 3}]",
		expression:  `sort_by(.a)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: false, b: 1}, {a: false, b: 3}, {a: true, b: 2}]\n",
		},
	},
	{
		skipDoc:     true,
		description: "head comment",
		document:    "# abc\n- def\n# ghi",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::# abc\n- def\n# ghi\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort large integers (no int64 subtraction overflow)",
		document:    "[5000000000000000000, -5000000000000000000]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[-5000000000000000000, 5000000000000000000]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, invalid int on the left sorts after numbers",
		document:    "[!!int foo, !!int 3]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[!!int 3, !!int foo]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, invalid int on the right sorts after numbers",
		document:    "[!!int 3, !!int foo]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[!!int 3, !!int foo]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, invalid int against a float sorts after numbers",
		document:    "[!!int foo, 1.5]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[1.5, !!int foo]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, invalid float sorts after numbers",
		document:    "[1.5, !!float foo]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[1.5, !!float foo]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort by, invalid int sorts after numbers",
		document:    "[{a: !!int foo}, {a: !!int 3}]",
		expression:  `sort_by(.a)`,
		expected: []string{
			"D0, P[], (!!seq)::[{a: !!int 3}, {a: !!int foo}]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, infinity and nan",
		document:    "[.inf, 1.5, .nan, -3, -.inf]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[.nan, -.inf, -3, 1.5, .inf]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, hex and octal against floats",
		document:    "[0x10, 1.5, 0o17, -0x10]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[-0x10, 1.5, 0o17, 0x10]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, binary",
		document:    "[0b11, 2, -0b11, 2.5]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[-0b11, 2, 2.5, 0b11]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, integers above int64",
		document:    "[18446744073709551615, 9, 18446744073709551614]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[9, 18446744073709551614, 18446744073709551615]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, large hex",
		document:    "[0xFFFFFFFFFFFFFFFF, 9, 1.5]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[1.5, 9, 0xFFFFFFFFFFFFFFFF]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, invalid ints do not disturb valid numbers",
		document:    "[10, !!int 5x, 9, !!int 1x, 1.5]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[1.5, 9, 10, !!int 1x, !!int 5x]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, int tag with a decimal value",
		document:    "[!!int 3.5, 4, 3]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[3, !!int 3.5, 4]\n",
		},
	},
	{
		skipDoc:     true,
		description: "Sort, leading zero ints stay decimal",
		document:    "[010, 9.5, 11]",
		expression:  `sort`,
		expected: []string{
			"D0, P[], (!!seq)::[9.5, 010, 11]\n",
		},
	},
	{
		skipDoc:       true,
		description:   "Sort by, not an array or map",
		document:      "a: cat",
		expression:    `.a | sort_by(.b)`,
		expectedError: "node at path [a] is not an array or map (it's a !!str)",
	},
	{
		skipDoc:       true,
		description:   "Sort, not an array or map",
		document:      "a: cat",
		expression:    `.a | sort`,
		expectedError: "node at path [a] is not an array or map (it's a !!str)",
	},
}

func TestSortByOperatorScenarios(t *testing.T) {
	for _, tt := range sortByOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "sort", sortByOperatorScenarios)
}

// documented on the min page, see TestMinOperatorScenarios
var minByOperatorScenarios = []expressionScenario{
	{
		description: "Smallest by a field",
		document:    `[{a: 2, b: x}, {a: 1, b: y}, {a: 1, b: z}, {a: 2, b: w}]`,
		expression:  `min_by(.a)`,
		expected: []string{
			"D0, P[1], (!!map)::{a: 1, b: y}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[]`,
		expression: `min_by(.a)`,
		expected: []string{
			"D0, P[], (!!null)::null\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{a: 1}, {b: 1}]`,
		expression: `min_by(.a)`,
		expected: []string{
			"D0, P[1], (!!map)::{b: 1}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{a: 2, b: x}, {a: 1, b: y}, {a: 1, b: z}, {a: 2, b: w}]`,
		expression: `min_by(.a).b`,
		expected: []string{
			"D0, P[1 b], (!!str)::y\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{a: 1, b: y}, {a: 1, b: x}]`,
		expression: `min_by(.a, .b)`,
		expected: []string{
			"D0, P[1], (!!map)::{a: 1, b: x}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{x: horse, y: cat}`,
		expression: `minby(length)`,
		expected: []string{
			"D0, P[y], (!!str)::cat\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [{x: 3}, {x: 2}]}`,
		expression: `(.a | min_by(.x) | .x) = 5`,
		expected: []string{
			"D0, P[], (!!map)::{a: [{x: 3}, {x: 5}]}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a [3, 1], b: *a}`,
		expression: `.b | min_by(.)`,
		expected: []string{
			"D0, P[a 1], (!!int)::1\n",
		},
	},
	{
		skipDoc:       true,
		document:      `cat`,
		expression:    `min_by(.a)`,
		expectedError: "node at path [] is not an array or map (it's a !!str)",
	},
	{
		skipDoc:    true,
		document:   `{a: [], b: 1}`,
		expression: `del(.a | min_by(.x))`,
		expected: []string{
			"D0, P[], (!!map)::{a: [], b: 1}\n",
		},
	},
	{
		skipDoc:    true,
		document:   "{x: &big 1, l: [{p: *big}, {p: 2}]}",
		expression: `.l | min_by(.p)`,
		expected: []string{
			"D0, P[l 0], (!!map)::{p: *big}\n",
		},
	},
	{
		skipDoc:    true,
		document:   "{d: &d {x: {p: 1}}, m: {<<: *d, y: {p: 2}}}",
		expression: `.m | min_by(.p)`,
		expected: []string{
			"D0, P[d x], (!!map)::{p: 1}\n",
		},
	},
}

func TestMinByOperatorScenarios(t *testing.T) {
	for _, tt := range minByOperatorScenarios {
		testScenario(t, &tt)
	}
}

// documented on the max page, see TestMaxOperatorScenarios
var maxByOperatorScenarios = []expressionScenario{
	{
		description: "Largest by a field",
		document:    `[{a: 2, b: x}, {a: 1, b: y}, {a: 1, b: z}, {a: 2, b: w}]`,
		expression:  `max_by(.a)`,
		expected: []string{
			"D0, P[3], (!!map)::{a: 2, b: w}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[]`,
		expression: `max_by(.a)`,
		expected: []string{
			"D0, P[], (!!null)::null\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[9223372036854775806, 9223372036854775807, 1.5]`,
		expression: `max_by(.)`,
		expected: []string{
			"D0, P[1], (!!int)::9223372036854775807\n",
		},
	},
}

func TestMaxByOperatorScenarios(t *testing.T) {
	for _, tt := range maxByOperatorScenarios {
		testScenario(t, &tt)
	}
}
