package yqlib

import "testing"

var firstOperatorScenarios = []expressionScenario{
	{
		description: "First matching element from array",
		document:    "[{a: banana},{a: cat},{a: apple}]",
		expression:  `first(.a == "cat")`,
		expected: []string{
			"D0, P[1], (!!map)::{a: cat}\n",
		},
	},
	{
		description: "First matching element from array with multiple matches",
		document:    "[{a: banana},{a: cat, b: firstCat},{a: apple},{a: cat, b: secondCat}]",
		expression:  `first(.a == "cat")`,
		expected: []string{
			"D0, P[1], (!!map)::{a: cat, b: firstCat}\n",
		},
	},
	{
		description: "First matching element from array with numeric condition",
		document:    "[{a: 10},{a: 100},{a: 1},{a: 101}]",
		expression:  `first(.a > 50)`,
		expected: []string{
			"D0, P[1], (!!map)::{a: 100}\n",
		},
	},
	{
		description: "First matching element from array with boolean condition",
		document:    "[{a: false},{a: true, b: firstTrue},{a: false}, {a: true, b: secondTrue}]",
		expression:  `first(.a == true)`,
		expected: []string{
			"D0, P[1], (!!map)::{a: true, b: firstTrue}\n",
		},
	},
	{
		description: "First matching element from array with null values",
		document:    "[{a: null},{a: cat},{a: apple}]",
		expression:  `first(.a != null)`,
		expected: []string{
			"D0, P[1], (!!map)::{a: cat}\n",
		},
	},
	{
		description: "First matching element from array with complex condition",
		document:    "[{a: dog, b: 7},{a: cat, b: 3},{a: apple, b: 5}]",
		expression:  `first(.b > 4 and .b < 6)`,
		expected: []string{
			"D0, P[2], (!!map)::{a: apple, b: 5}\n",
		},
	},
	{
		description: "First matching element from map",
		document:    "x: {a: banana}\ny: {a: cat}\nz: {a: apple}",
		expression:  `first(.a == "cat")`,
		expected: []string{
			"D0, P[y], (!!map)::{a: cat}\n",
		},
	},
	{
		description: "First matching element from map with numeric condition",
		document:    "x: {a: 10}\ny: {a: 100}\nz: {a: 101}",
		expression:  `first(.a > 50)`,
		expected: []string{
			"D0, P[y], (!!map)::{a: 100}\n",
		},
	},
	{
		description: "First matching element from nested structure",
		document:    "items: [{a: banana},{a: cat},{a: apple}]",
		expression:  `.items | first(.a == "cat")`,
		expected: []string{
			"D0, P[items 1], (!!map)::{a: cat}\n",
		},
	},
	{
		description: "First matching element with no matches",
		document:    "[{a: banana},{a: cat},{a: apple}]",
		expression:  `first(.a == "dog")`,
		expected:    []string{
			// No output expected when no matches
		},
	},
	{
		description: "First matching element from empty array",
		document:    "[]",
		expression:  `first(.a == "cat")`,
		expected:    []string{
			// No output expected when array is empty
		},
	},
	{
		description: "First matching element from scalar node",
		document:    "hello",
		expression:  `first(. == "hello")`,
		expected:    []string{
			// No output expected when node is scalar (no content to splat)
		},
	},
	{
		description: "First matching element from null node",
		document:    "null",
		expression:  `first(. == "hello")`,
		expected:    []string{
			// No output expected when node is null (no content to splat)
		},
	},
	{
		description: "First matching element with string condition",
		document:    "[{a: banana},{a: cat},{a: apple}]",
		expression:  `first(.a | test("^c"))`,
		expected: []string{
			"D0, P[1], (!!map)::{a: cat}\n",
		},
	},
	{
		description: "First matching element with length condition",
		document:    "[{a: hi},{a: hello},{a: world}]",
		expression:  `first(.a | length > 4)`,
		expected: []string{
			"D0, P[1], (!!map)::{a: hello}\n",
		},
	},
	{
		description: "First matching element from array of strings",
		document:    "[banana, cat, apple]",
		expression:  `first(. == "cat")`,
		expected: []string{
			"D0, P[1], (!!str)::cat\n",
		},
	},
	{
		description: "First matching element from array of numbers",
		document:    "[10, 100, 1]",
		expression:  `first(. > 50)`,
		expected: []string{
			"D0, P[1], (!!int)::100\n",
		},
	},
	{
		description: "First element with no filter from array",
		document:    "[10, 100, 1]",
		expression:  `first`,
		expected: []string{
			"D0, P[0], (!!int)::10\n",
		},
	},
	{
		description: "First element with no filter from array of maps",
		document:    "[{a: 10},{a: 100}]",
		expression:  `first`,
		expected: []string{
			"D0, P[0], (!!map)::{a: 10}\n",
		},
	},
	{
		description: "No filter on empty array returns nothing",
		skipDoc:     true,
		document:    "[]",
		expression:  `first`,
		expected:    []string{},
	},
	{
		description: "No filter on scalar returns nothing",
		skipDoc:     true,
		document:    "hello",
		expression:  `first`,
		expected:    []string{},
	},
	{
		description: "No filter on null returns nothing",
		skipDoc:     true,
		document:    "null",
		expression:  `first`,
		expected:    []string{},
	},
	{
		description: "First element after a pipe",
		document:    `{a: [cat, dog]}`,
		expression:  `.a | first`,
		expected: []string{
			"D0, P[a 0], (!!str)::cat\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [cat, dog], b: 3}`,
		expression: `[.a | first, .b]`,
		expected: []string{
			"D0, P[], (!!seq)::- cat\n- 3\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [cat, dog], b: 3}`,
		expression: `[.b, (.a | first)]`,
		expected: []string{
			"D0, P[], (!!seq)::- 3\n- cat\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [{b: 1}, {b: 2}]}`,
		expression: `.a | first | .b`,
		expected: []string{
			"D0, P[a 0 b], (!!int)::1\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [{b: 1}, {b: 2}]}`,
		expression: `.a | first.b`,
		expected: []string{
			"D0, P[a 0 b], (!!int)::1\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [cat, dog]}`,
		expression: `.a | first()`,
		expected: []string{
			"D0, P[a 0], (!!str)::cat\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [3, 1]}`,
		expression: `.a | first + 1`,
		expected: []string{
			"D0, P[a 0], (!!int)::4\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [3, 1]}`,
		expression: `.a | first == 3`,
		expected: []string{
			"D0, P[a 0], (!!bool)::true\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [3, 1]}`,
		expression: `if .a | first == 3 then "yes" else "no" end`,
		expected: []string{
			"D0, P[], (!!str)::yes\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a [3, 1], b: *a}`,
		expression: `.b | first`,
		expected: []string{
			"D0, P[a 0], (!!int)::3\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[[1, 2], [3]]`,
		expression: `map(first)`,
		expected: []string{
			"D0, P[], (!!seq)::[1, 3]\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[10, 11]`,
		expression: `1 as $x | first $x`,
		expected: []string{
			"D0, P[0], (!!int)::10\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[false, true]`,
		expression: `first .`,
		expected: []string{
			"D0, P[1], (!!bool)::true\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{first: cat}`,
		expression: `.first`,
		expected: []string{
			"D0, P[first], (!!str)::cat\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{a: dog}, {a: cat}]`,
		expression: `first select(.a == "cat")`,
		expected: []string{
			"D0, P[1], (!!map)::{a: cat}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{x: [{a: dog}, {a: cat}]}`,
		expression: `.x | first select(.a == "cat")`,
		expected: []string{
			"D0, P[x 1], (!!map)::{a: cat}\n",
		},
	},
	{
		skipDoc:    true,
		document:   "[{b: 1}, {a: 2}]",
		expression: `first(.a == null)`,
		expected: []string{
			"D0, P[0], (!!map)::{b: 1}\n",
		},
	},
	{
		skipDoc:    true,
		document:   "{a: null, c: null}",
		expression: `.c = (.a | first(.b))`,
		expected: []string{
			"D0, P[], (!!map)::{a: null, c: null}\n",
		},
	},
}

func TestFirstOperatorScenarios(t *testing.T) {
	for _, tt := range firstOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "first", firstOperatorScenarios)
}
