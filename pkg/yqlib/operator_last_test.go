package yqlib

import "testing"

var lastOperatorScenarios = []expressionScenario{
	{
		description: "Last element of an array",
		document:    `[10, 100, 1]`,
		expression:  `last`,
		expected: []string{
			"D0, P[2], (!!int)::1\n",
		},
	},
	{
		description: "Last matching element of an array",
		document:    `[{a: banana}, {a: cat, b: firstCat}, {a: cat, b: secondCat}, {a: apple}]`,
		expression:  `last(.a == "cat")`,
		expected: []string{
			"D0, P[2], (!!map)::{a: cat, b: secondCat}\n",
		},
	},
	{
		description: "Last value of a map",
		document:    "x: {a: banana}\ny: {a: cat}\n",
		expression:  `last`,
		expected: []string{
			"D0, P[y], (!!map)::{a: cat}\n",
		},
	},
	{
		description: "Update the last element",
		document:    `{a: [1, 2, 3]}`,
		expression:  `(.a | last) = 9`,
		expected: []string{
			"D0, P[], (!!map)::{a: [1, 2, 9]}\n",
		},
	},
	{
		skipDoc:    true,
		document:   "x: {a: 2}\ny: {a: 3}\nz: {a: 1}\n",
		expression: `last(.a > 1)`,
		expected: []string{
			"D0, P[y], (!!map)::{a: 3}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [cat, dog], b: 3}`,
		expression: `[.a | last, .b]`,
		expected: []string{
			"D0, P[], (!!seq)::- dog\n- 3\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a [3, 1], b: *a}`,
		expression: `.b | last`,
		expected: []string{
			"D0, P[a 1], (!!int)::1\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[]`,
		expression: `last`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		document:   `cat`,
		expression: `last`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		document:   `[{a: false}]`,
		expression: `last(.a)`,
		expected:   []string{},
	},
	{
		skipDoc:    true,
		document:   `{last: cat}`,
		expression: `.last`,
		expected: []string{
			"D0, P[last], (!!str)::cat\n",
		},
	},
	{
		skipDoc:    true,
		document:   "{a: [{ok: true}, {id: 2}]}",
		expression: `(.a | last(.ok) | .x) = 1`,
		expected: []string{
			"D0, P[], (!!map)::{a: [{ok: true, x: 1}, {id: 2}]}\n",
		},
	},
	{
		skipDoc:    true,
		document:   "{d: &d {x: 1}, m: {y: 2, <<: *d}}",
		expression: `.m | last`,
		expected: []string{
			"D0, P[d x], (!!int)::1\n",
		},
	},
	{
		skipDoc:    true,
		document:   "{a: null, c: null}",
		expression: `.c = (.a | last(.b))`,
		expected: []string{
			"D0, P[], (!!map)::{a: null, c: null}\n",
		},
	},
}

func TestLastOperatorScenarios(t *testing.T) {
	for _, tt := range lastOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "last", lastOperatorScenarios)
}
