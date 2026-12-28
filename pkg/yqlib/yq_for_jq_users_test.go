package yqlib

import (
	"testing"
)

var jqUsersItems = "name: fred\nitems:\n  - id: 1\n    tag: x\n  - id: 2\n    tag: y\n"

var yqForJqUsersScenarios = []expressionScenario{
	{
		description:    "Update matching items",
		subdescription: "The brackets around the path make the expression return the whole document.",
		document:       jqUsersItems,
		expression:     `(.items[] | select(.id == 2) | .tag) = "z"`,
		expected: []string{
			"D0, P[], (!!map)::name: fred\nitems:\n    - id: 1\n      tag: x\n    - id: 2\n      tag: z\n",
		},
	},
	{
		description:    "Update matching items, without the brackets",
		subdescription: "Only the matching item is returned. Don't use this with `-i`, as the rest of the file would be lost.",
		document:       jqUsersItems,
		expression:     `.items[] | select(.id == 2) | .tag = "z"`,
		expected: []string{
			"D0, P[items 1], (!!map)::id: 2\ntag: z\n",
		},
	},
	{
		description:          "Use a variable from the shell",
		subdescription:       "Instead of `--arg`.",
		environmentVariables: map[string]string{"new_name": "bob"},
		document:             "name: fred\n",
		expression:           `.name = strenv(new_name)`,
		expected: []string{
			"D0, P[], (!!map)::name: bob\n",
		},
	},
	{
		description:    "Undefined variables are empty",
		subdescription: "`jq` fails when a variable isn't defined. `yq` treats it as having no value, so this leaves the document as it was.",
		document:       "name: fred\n",
		expression:     `.name = $oops`,
		expected: []string{
			"D0, P[], (!!map)::name: fred\n",
		},
	},
	{
		description:    "Reduce",
		subdescription: "The collection goes first, and the operator is called `ireduce`. See [reduce](https://mikefarah.gitbook.io/yq/operators/reduce).",
		document:       jqUsersItems,
		expression:     `.items[].id as $i ireduce (0; . + $i)`,
		expected: []string{
			"D0, P[], (!!int)::3\n",
		},
	},
	{
		description:    "Create a map",
		subdescription: "Keys need quotes.",
		document:       jqUsersItems,
		expression:     `.items[] | {"id": .id}`,
		expected: []string{
			"D0, P[], (!!map)::id: 1\n",
			"D0, P[], (!!map)::id: 2\n",
		},
	},
	{
		description:    "Pick some of the keys",
		subdescription: "Instead of `{id}`.",
		document:       jqUsersItems,
		expression:     `.items[0] | pick(["id"])`,
		expected: []string{
			"D0, P[items 0], (!!map)::id: 1\n",
		},
	},
	{
		description:    "Equals matches wildcards",
		subdescription: "`*` and `?` on the right hand side are wildcards. See [equals](https://mikefarah.gitbook.io/yq/operators/equals).",
		document:       "name: fred\n",
		expression:     `.name == "f*"`,
		expected: []string{
			"D0, P[name], (!!bool)::true\n",
		},
	},
	{
		description:    "Sub replaces every match",
		subdescription: "This is the same as `gsub` in `jq`. The arguments can be separated by `,` or `;`.",
		document:       "a-b-c\n",
		expression:     `sub("-", "_")`,
		expected: []string{
			"D0, P[], (!!str)::a_b_c\n",
		},
	},
	{
		description:    "Union needs brackets before a pipe",
		subdescription: "In `yq`, `|` binds more tightly than `,`. Without the brackets, only the second value is piped.",
		document:       "{a: 1, b: 2}\n",
		expression:     `(.a, .b) | . + 1`,
		expected: []string{
			"D0, P[a], (!!int)::2\n",
			"D0, P[b], (!!int)::3\n",
		},
	},
	{
		skipDoc:    true,
		document:   "{a: 1, b: 2}\n",
		expression: `.a, .b | . + 1`,
		expected: []string{
			"D0, P[a], (!!int)::1\n",
			"D0, P[b], (!!int)::3\n",
		},
	},
}

func TestYqForJqUsersScenarios(t *testing.T) {
	for _, tt := range yqForJqUsersScenarios {
		testScenario(t, &tt)
	}
	genericScenarios := make([]interface{}, len(yqForJqUsersScenarios))
	for i, s := range yqForJqUsersScenarios {
		genericScenarios[i] = s
	}
	documentScenarios(t, "usage", "yq-for-jq-users", genericScenarios, documentOperatorScenario)
}
