package yqlib

import (
	"fmt"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

var quoteOperatorScenarios = []expressionScenario{
	{
		description: "Quote new values",
		document:    "tags: [a]",
		expression:  `.tags += [dq("b"), sq("c")] | .name = dq("test")`,
		expected:    []string{"D0, P[], (!!map)::tags: [a, \"b\", 'c']\nname: \"test\"\n"},
	},
	{
		description: "Quote existing values",
		document:    "a: cat\nb: [x, y]",
		expression:  `.a |= double_quote | .b[] |= single_quote`,
		expected:    []string{"D0, P[], (!!map)::a: \"cat\"\nb: ['x', 'y']\n"},
	},
	{
		description:           "Remove quotes",
		subdescription:        "Quotes that YAML needs are kept.",
		dontFormatInputForDoc: true,
		document:              "a: \"cat\"\nb: \"true\"\nc: 'x: y'",
		expression:            `.[] |= unquote`,
		expected:              []string{"D0, P[], (!!map)::a: cat\nb: \"true\"\nc: 'x: y'\n"},
	},
	{
		description:    "Quote every value",
		subdescription: "Select the scalars, as maps and arrays cannot be quoted.",
		document:       "a: cat\nb: [x, 5]",
		expression:     `(.. | select(kind == "scalar")) |= dq`,
		expected:       []string{"D0, P[], (!!map)::a: \"cat\"\nb: [\"x\", \"5\"]\n"},
	},
	{
		description:           "The original is not changed",
		dontFormatInputForDoc: true,
		document:              "c: \"x\"",
		expression:            `.new = unquote(.c)`,
		expected:              []string{"D0, P[], (!!map)::c: \"x\"\nnew: x\n"},
	},
	{
		skipDoc:       true,
		description:   "Maps cannot be quoted",
		document:      "a: {b: c}",
		expression:    `.a |= dq`,
		expectedError: "cannot dq !!map, can only operate on scalars",
	},
	{
		skipDoc:       true,
		description:   "Arrays cannot be quoted",
		document:      "a: [b]",
		expression:    `unquote(.a)`,
		expectedError: "cannot unquote !!seq, can only operate on scalars",
	},
	{
		skipDoc:     true,
		description: "Assigning replaces the quotes of the target",
		document:    "a: 'x'\nb: \"y\"\nc: 'z'\nd: {e: 'f'}",
		expression:  `.a |= dq | .b = unquote("n") | . *= {"c": dq("m")} | .d |= map_values(dq)`,
		expected:    []string{"D0, P[], (!!map)::a: \"x\"\nb: n\nc: \"m\"\nd: {e: \"f\"}\n"},
	},
	{
		skipDoc:     true,
		description: "Other assignments still keep the quotes of the target",
		document:    "a: 'x'\nb: \"y\"\nc: ['z']",
		expression:  `.a = ("n" | . style="double") | .b = .a | .c += "w"`,
		expected:    []string{"D0, P[], (!!map)::a: 'n'\nb: \"n\"\nc: ['z', 'w']\n"},
	},
	{
		skipDoc:     true,
		description: "Once their array is assigned, quoted values are assigned like any other",
		document:    "a: 'x'\nb: 'y'\nc: ['z']\nd: [w]",
		expression:  `.c += [dq("n")] | .a = .c[1] | .d |= map(dq) | .b = .d[0] | .c += .d[0] | .e = {"f": [dq("g")]} | .a = .e.f[0]`,
		expected:    []string{"D0, P[], (!!map)::a: 'g'\nb: 'w'\nc: ['z', \"n\", 'w']\nd: [\"w\"]\ne:\n    f:\n        - \"g\"\n"},
	},
	{
		skipDoc:     true,
		description: "Merging replaces the quotes of nested values",
		document:    "a: {b: 'x', c: 'y'}",
		expression:  `. * {"a": {"b": dq("n")}} | .a.c = .a.b`,
		expected:    []string{"D0, P[], (!!map)::a: {b: \"n\", c: 'n'}\n"},
	},
	{
		skipDoc:     true,
		description: "Adding a scalar to an array keeps its quotes",
		document:    "a: ['x']",
		expression:  `.a += dq("y") | .a += uq("z")`,
		expected:    []string{"D0, P[], (!!map)::a: ['x', \"y\", z]\n"},
	},
	{
		skipDoc:     true,
		description: "Anchors, aliases and comments of the original are kept",
		document:    "a: &x 'cat' # line\nb: *x\n",
		expression:  `.c = dq(.a) | .d = [.a | uq] | .e = dq(.b)`,
		expected:    []string{"D0, P[], (!!map)::a: &x 'cat' # line\nb: *x\nc: \"cat\" # line\nd:\n    - &x cat # line\ne: *x\n"},
	},
	{
		skipDoc:     true,
		description: "Updating keeps anchors, comments and custom tags",
		document:    "a: &x 'cat' # line\nb: *x\nc: !foo bar\n",
		expression:  `.a |= dq | .b |= dq | .c |= dq`,
		expected:    []string{"D0, P[], (!!map)::a: &x \"cat\" # line\nb: *x\nc: !foo \"bar\"\n"},
	},
	{
		skipDoc:     true,
		description: "Values that need quotes in YAML",
		expression:  `[uq("true"), uq("a: b"), uq(""), uq("5"), uq("a\nb"), dq("a\nb"), sq("it's"), dq("")]`,
		expected:    []string{"D0, P[], (!!seq)::- \"true\"\n- 'a: b'\n- \"\"\n- \"5\"\n- |-\n  a\n  b\n- \"a\\nb\"\n- 'it''s'\n- \"\"\n"},
	},
	{
		skipDoc:     true,
		description: "Numbers, booleans and nulls",
		expression:  `[dq(5), sq(true), dq(null), uq(5), uq(null)]`,
		expected:    []string{"D0, P[], (!!seq)::- \"5\"\n- 'true'\n- \"null\"\n- 5\n- null\n"},
	},
	{
		skipDoc:     true,
		description: "JSON output is unaffected",
		expression:  `[dq(5), sq("a"), uq("b"), dq(null)] | to_json(0)`,
		expected:    []string{"D0, P[], (!!str)::[5,\"a\",\"b\",null]\n"},
	},
	{
		skipDoc:     true,
		description: "No results",
		document:    "a: []",
		expression:  `(.a[] | dq), dq(.a[]), (.a | map(dq)), (.b[] | uq)`,
		expected:    []string{"D0, P[a], (!!seq)::[]\n"},
	},
	{
		skipDoc:    true,
		expression: `. | dq`,
		expected:   []string{"D0, P[], (!!null)::\n"},
	},
	{
		skipDoc:     true,
		description: "Several results",
		document:    "a: [x, y]\nb: z",
		expression:  `[dq(.a[], .b), (.a[], .b | sq)]`,
		expected:    []string{"D0, P[], (!!seq)::- \"x\"\n- \"y\"\n- \"z\"\n- x\n- y\n- 'z'\n"},
	},
	{
		skipDoc:     true,
		description: "Precedence",
		document:    "a: x\nb: {c: y}",
		expression:  `[dq("a") + "b", .a + dq("b"), .n // dq("b"), dq(.n // "x"), dq(.a) == "x", dq(sq(.b.c)), (.a | dq | sq), (dq(.a) | style)]`,
		expected:    []string{"D0, P[], (!!seq)::- \"ab\"\n- xb\n- \"b\"\n- \"x\"\n- true\n- \"y\"\n- 'x'\n- double\n"},
	},
	{
		skipDoc:     true,
		description: "Path of the original",
		document:    "a: {b: x}",
		expression:  `dq(.a.b) | path | join(".")`,
		expected:    []string{"D0, P[a b], (!!str)::a.b\n"},
	},
	{
		skipDoc:     true,
		description: "Operator names as keys and variables",
		document:    "{dq: 1, sq: 2, uq: 3, unquote: 4, double_quote: 5, single_quote: 6, dqx: 7}",
		expression:  `[.dq, .sq, .uq, .unquote, .double_quote, .single_quote, .dqx] + [{"dq": .dq} | .dq] + [.sq as $dq | $dq]`,
		expected:    []string{"D0, P[], (!!seq)::- 1\n- 2\n- 3\n- 4\n- 5\n- 6\n- 7\n- 1\n- 2\n"},
	},
	{
		skipDoc:     true,
		description: "Operator names in with_entries, and quoted keys",
		document:    "dq: 1\nsq: 2",
		expression:  `with_entries(select(.key == "dq") | .key |= dq)`,
		expected:    []string{"D0, P[], (!!map)::\"dq\": 1\n"},
	},
	{
		skipDoc:     true,
		description: "Several files",
		document:    "a: 'x'",
		document2:   "a: 'y'",
		expression:  `select(fi == 0).a = dq(select(fi == 1).a) | .a`,
		expected:    []string{"D0, P[a], (!!str)::y\n", "D0, P[a], (!!str)::y\n"},
	},
}

func TestQuoteOperatorScenarios(t *testing.T) {
	for _, tt := range quoteOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "quote-operators", quoteOperatorScenarios)
}

func TestQuoteOperatorNames(t *testing.T) {
	for style, names := range map[string][]string{
		"double": {"double_quote", "doublequote", "dq"},
		"single": {"single_quote", "singlequote", "sq"},
		"":       {"unquote", "uq"},
	} {
		for _, name := range names {
			for _, expression := range []string{"[%v(.a)]", "[%v (.a)]", "[.a | %v]", "[.a] | map(%v)", "[.a] | .[] |= %v"} {
				testScenario(t, &expressionScenario{
					document:   "a: >-\n  cat\n",
					expression: fmt.Sprintf(expression, name) + " | map(style) | .[0] == " + fmt.Sprintf("%q", style),
					expected:   []string{"D0, P[0], (!!bool)::true\n"},
				})
			}
		}
	}
}

func TestQuoteOperatorInvalidExpressions(t *testing.T) {
	for _, s := range []struct{ expression, expected string }{
		{"dqx", `1:1: lexer: invalid input text "dqx"`},
		{"unquoted", `1:1: lexer: invalid input text "unquoted"`},
		{"dq()", "'dq' expects 1 arg but received none"},
		{"dq .a", "bad expression, please check expression syntax"},
	} {
		_, err := getExpressionParser().ParseExpression(s.expression)
		if err == nil {
			t.Errorf("expected %q to fail", s.expression)
			continue
		}
		test.AssertResult(t, s.expected, err.Error())
	}
}
