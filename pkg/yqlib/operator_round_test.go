package yqlib

import "testing"

var roundOperatorScenarios = []expressionScenario{
	{
		description: "Round to the nearest integer",
		document:    `[1.4, 2.5, -2.5, 4]`,
		expression:  `.[] |= round`,
		expected: []string{
			"D0, P[], (!!seq)::[1, 3, -3, 4]\n",
		},
	},
	{
		description: "Round down",
		document:    `[1.7, -1.2]`,
		expression:  `.[] |= floor`,
		expected: []string{
			"D0, P[], (!!seq)::[1, -2]\n",
		},
	},
	{
		description: "Round up",
		document:    `[1.2, -1.7]`,
		expression:  `.[] |= ceil`,
		expected: []string{
			"D0, P[], (!!seq)::[2, -1]\n",
		},
	},
	{
		description:    "Absolute value",
		subdescription: "Removes the sign.",
		document:       `[-1, -2.50, 3]`,
		expression:     `.[] |= abs`,
		expected: []string{
			"D0, P[], (!!seq)::[1, 2.50, 3]\n",
		},
	},
	{
		description: "Round to two decimal places",
		document:    `a: 3.14159`,
		expression:  `.a * 100 | round | . / 100`,
		expected: []string{
			"D0, P[a], (!!float)::3.14\n",
		},
	},
	{
		skipDoc:      true,
		skipForGoccy: true,
		document:     `[9223372036854775807, 12345678901234567890, 0x1F, -1_000, .inf, -.inf, .nan, 1e300, 1_000.5, -1.5e2]`,
		expression:   `.[] | floor`,
		expected: []string{
			"D0, P[0], (!!int)::9223372036854775807\n",
			"D0, P[1], (!!int)::12345678901234567890\n",
			"D0, P[2], (!!int)::0x1F\n",
			"D0, P[3], (!!int)::-1_000\n",
			"D0, P[4], (!!float)::.inf\n",
			"D0, P[5], (!!float)::-.inf\n",
			"D0, P[6], (!!float)::.nan\n",
			"D0, P[7], (!!float)::1e+300\n",
			"D0, P[8], (!!int)::1000\n",
			"D0, P[9], (!!int)::-150\n",
		},
	},
	{
		skipDoc:      true,
		skipForGoccy: true,
		document:     `[0.49999999999999994, 0.5, -0.3, 9007199254740993, 9e18]`,
		expression:   `.[] | round`,
		expected: []string{
			"D0, P[0], (!!int)::0\n",
			"D0, P[1], (!!int)::1\n",
			"D0, P[2], (!!int)::0\n",
			"D0, P[3], (!!int)::9007199254740993\n",
			"D0, P[4], (!!int)::9000000000000000000\n",
		},
	},
	{
		skipDoc:      true,
		skipForGoccy: true,
		document:     `[-9223372036854775808, -0x1F, -.inf, -0, 5]`,
		expression:   `.[] | abs`,
		expected: []string{
			"D0, P[0], (!!int)::9223372036854775808\n",
			"D0, P[1], (!!int)::0x1F\n",
			"D0, P[2], (!!float)::.inf\n",
			"D0, P[3], (!!float)::0\n",
			"D0, P[4], (!!int)::5\n",
		},
	},
	{
		skipDoc:    true,
		document:   "a: !cm 2.7 # keep\n",
		expression: `.a |= round`,
		expected: []string{
			"D0, P[], (!!map)::a: !cm 3 # keep\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a -3, b: *a}`,
		expression: `.b |= abs`,
		expected: []string{
			"D0, P[], (!!map)::{a: &a -3, b: 3}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{round: 1.5}`,
		expression: `.round`,
		expected: []string{
			"D0, P[round], (!!float)::1.5\n",
		},
	},
	{
		skipDoc:       true,
		document:      `["1.5"]`,
		expression:    `.[] | round`,
		expectedError: `cannot use round on !!str, can only operate on numbers`,
	},
	{
		skipDoc:       true,
		document:      `{a: null}`,
		expression:    `.a | floor`,
		expectedError: `cannot use floor on !!null, can only operate on numbers`,
	},
	{
		skipDoc:       true,
		document:      `{a: !!int foo}`,
		expression:    `.a | abs`,
		expectedError: `cannot use abs on [foo], it is not a valid number`,
	},
	{
		skipDoc:       true,
		document:      `{a: 1}`,
		expression:    `ceil`,
		expectedError: `cannot use ceil on !!map, can only operate on numbers`,
	},
	{
		skipDoc:      true,
		skipForGoccy: true,
		document:     "a: &a 3 # price\nb: *a # copy\n",
		expression:   `.b |= abs`,
		expected: []string{
			"D0, P[], (!!map)::a: &a 3 # price\nb: 3 # copy\n",
		},
	},
	{
		skipDoc:    true,
		document:   "-1.5\n---\n2.6\n",
		expression: `(round, abs)`,
		expected: []string{
			"D0, P[], (!!int)::-2\n",
			"D1, P[], (!!int)::3\n",
			"D0, P[], (!!float)::1.5\n",
			"D1, P[], (!!float)::2.6\n",
		},
	},
}

func TestRoundOperatorScenarios(t *testing.T) {
	for _, tt := range roundOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "round", roundOperatorScenarios)
}
