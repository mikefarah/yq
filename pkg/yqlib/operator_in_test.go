package yqlib

import (
	"testing"
)

const inPets = "pets:\n  cat: Tom\n  dog: Rex\nfind:\n  - cat\n  - Tom\n"

const inItems = "- item: Pizza\n  type: Food\n- item: Rose\n  type: Flower\n- item: Hammer\n  type: Tool\n"

var inOperatorScenarios = []expressionScenario{
	{
		description:    "in_values checks the values",
		subdescription: "`Tom` is one of the values in `pets`.",
		document:       inPets,
		expression:     `. as $doc | .find[] | select(in_values($doc.pets[]))`,
		expected: []string{
			"D0, P[find 1], (!!str)::Tom\n",
		},
	},
	{
		description:    "in_keys checks the keys",
		subdescription: "With the same data, `cat` is one of the keys of `pets`. Note there's no `[]`, as `in_keys` takes the map itself.",
		document:       inPets,
		expression:     `. as $doc | .find[] | select(in_keys($doc.pets))`,
		expected: []string{
			"D0, P[find 0], (!!str)::cat\n",
		},
	},
	{
		description: "Select items with one of several values",
		document:    inItems,
		expression:  `map(select(.type | in_values("Tool", "Food")))`,
		expected: []string{
			"D0, P[], (!!seq)::- item: Pizza\n  type: Food\n- item: Hammer\n  type: Tool\n",
		},
	},
	{
		description:    "Check against an array",
		subdescription: "Use `[]` to check against each of the array's elements. Without it, the value is compared with the array as a whole.",
		document:       "Food\n",
		expression:     `in_values(["Tool", "Food"][])`,
		expected: []string{
			"D0, P[], (!!bool)::true\n",
		},
	},
	{
		description:    "Check against an array in the document",
		subdescription: "The expression in the brackets is run against the value being checked, so use a variable to refer to the rest of the document.",
		document:       "allowed: [cat, dog]\npets: [dog, fish]\n",
		expression:     `. as $doc | .pets[] | select(in_values($doc.allowed[]))`,
		expected: []string{
			"D0, P[pets 0], (!!str)::dog\n",
		},
	},
	{
		description: "Select items without any of the values",
		document:    inItems,
		expression:  `map(select(.type | in_values("Tool", "Food") | not))`,
		expected: []string{
			"D0, P[], (!!seq)::- item: Rose\n  type: Flower\n",
		},
	},
	{
		skipDoc:     true,
		description: "Check if a value is a key of a map",
		document:    "colours: {red: ff0000, blue: 0000ff}\nwanted: [red, green]\n",
		expression:  `. as $doc | .wanted[] | in($doc.colours)`,
		expected: []string{
			"D0, P[wanted 0], (!!bool)::true\n",
			"D0, P[wanted 1], (!!bool)::false\n",
		},
	},
	{
		description:    "Check if a value is an index of an array",
		subdescription: "Note that `in_keys` doesn't look at the values of an array, use `in_values` for that.",
		document:       "[0, 5]\n",
		expression:     `.[] | in_keys(["cat", "dog"])`,
		expected: []string{
			"D0, P[0], (!!bool)::true\n",
			"D0, P[1], (!!bool)::false\n",
		},
	},
	{
		skipDoc:     true,
		description: "IN does not modify the document",
		document:    "a: 1\nb: [1, 2]\n",
		expression:  `. as $d | (.a | IN($d.x.y[])) as $r | (.a | in($d.x.y)) as $s | .`,
		expected: []string{
			"D0, P[], (!!map)::a: 1\nb: [1, 2]\n",
		},
	},
	{
		skipDoc:     true,
		description: "IN when selecting what to update",
		document:    "a: [1, 2, 3]\n",
		expression:  `(.a[] | select(IN(1, 3))) |= . + 1`,
		expected: []string{
			"D0, P[], (!!map)::a: [2, 2, 4]\n",
		},
	},
	{
		skipDoc:     true,
		description: "in when updating a nested path that does not exist",
		document:    "a: x\n",
		expression:  `.b.c = (.a | in({"x": 1}))`,
		expected: []string{
			"D0, P[], (!!map)::a: x\nb:\n    c: true\n",
		},
	},
	{
		skipDoc:       true,
		description:   "IN with a source is not supported",
		expression:    `IN(1, 2; 2, 3)`,
		expectedError: "in_values (IN) takes a single expression, use ',' rather than ';' to separate values",
	},
	{
		skipDoc:       true,
		description:   "in only takes one expression",
		expression:    `in({"a": 1}; {"b": 1})`,
		expectedError: "in_keys (in) takes a single expression, but it was given several separated by ';'",
	},
	{
		skipDoc:     true,
		description: "in and IN do not affect paths and variables with those names",
		document:    "{in: 1, IN: 2, index: 3}\n",
		expression:  `.in as $in | .IN as $IN | [$in, $IN, .index, (["b", "a"] | sort | join("-"))]`,
		expected: []string{
			"D0, P[], (!!seq)::- 1\n- 2\n- 3\n- a-b\n",
		},
	},
}

// each document's value is piped to the expression
var inOperatorResults = []struct {
	document   string
	expression string
	expected   string
}{
	{"Fred", `IN("F*")`, "false"},
	{"Foo", `IN("Food")`, "false"},
	{"Food", `IN("Foo")`, "false"},
	{"a", `IN(["a"])`, "false"},
	{"a", `IN([][])`, "false"},
	{"2", `IN(. + 0, 3)`, "true"},
	{`"1"`, `IN(1)`, "false"},
	{"1", `IN("1")`, "false"},
	{"1", `IN(1.0)`, "true"},
	{"0x10", `IN(16)`, "true"},
	{"0o20", `IN(16.0)`, "true"},
	{"1_000", `IN(1000)`, "true"},
	{"[123456789012345678901, 123456789012345678902]", `. as $d | .[0] | IN($d[1])`, "false"},
	{"[123456789012345678901, 123456789012345678901]", `. as $d | .[0] | IN($d[1])`, "true"},
	{"[9007199254740993, 9007199254740992.0]", `. as $d | .[0] | IN($d[1])`, "false"},
	{"[18446744073709551615, 18446744073709551615.0]", `. as $d | .[0] | IN($d[1])`, "true"},
	{"[1e999999999, 1e999999999]", `. as $d | .[0] | IN($d[1])`, "true"},
	{"1e3", `IN(1000)`, "true"},
	{".inf", `IN(.)`, "true"},
	{".inf", `IN(1)`, "false"},
	{".nan", `IN(.)`, "false"},
	{"~", `IN(null)`, "true"},
	{"~", `IN("", false)`, "false"},
	{`""`, `IN(null)`, "false"},
	{"True", `IN(true)`, "true"},
	{"2020-01-01", `IN("2020-01-01")`, "true"},
	{"!custom a", `IN("a")`, "true"},
	{"!custom 'a: b'", `IN("a: b")`, "true"},
	{"!custom a:b, [", `IN("a:b, [")`, "true"},
	{"!custom '*.x'", `IN("*.x")`, "true"},
	{"!custom '123'", `IN("123")`, "true"},
	{"!custom 123", `IN(123)`, "true"},
	{"!custom ''", `IN("")`, "true"},
	{"{a: 1, b: 2}", `IN({"b": 2, "a": 1})`, "true"},
	{"{a: 1, b: 2}", `IN({"b": 2, "a": 1, "c": 3})`, "false"},
	{"{a: 1, a: 1}", `IN({"a": 1, "b": 2})`, "false"},
	{"{x: 99}", `IN({"a": 1})`, "false"},
	{"a: 1 # comment", `IN({"a": 1})`, "true"},
	{"[1, 2]", `IN([2, 1])`, "false"},
	{"[&a {x: 1}, {b: *a}]", `.[1] | IN({"b": {"x": 1}})`, "true"},
	{"[&a x, *a]", `.[1] | IN("x")`, "true"},
	{"a", `IN("a") | not`, "false"},
	{"a", `in_values("b", "a")`, "true"},
	{"a", `in_values("b")`, "false"},
	{"a", `in_keys({"a": 1})`, "true"},
	{"a", `in_keys({"b": "a"})`, "false"},
	{"{in_keys: 1, in_values: 2}", `.in_keys + .in_values`, "3"},
	{"a", `IN("b") or IN("a")`, "true"},
	{"a", `IN("a") and in({"a": 1})`, "true"},
	{"a", `IN("a") == true`, "true"},
	{"a", `in({"a": null})`, "true"},
	{"A", `in({"a": 1})`, "false"},
	{"a", `in(["a"])`, "false"},
	{"1", `in(["a"])`, "false"},
	{"-1", `in(["a"])`, "false"},
	{"{x: &a foo, m: {*a : 1}}", `. as $d | ("foo", "a") | in($d.m)`, "true\nfalse"},
	{"{\"null\": 1}", `. as $d | .nope | in($d)`, "false"},
	{"{~: 1}", `. as $d | null | in($d)`, "true"},
	{"{b: &b {x: 1}, m: {<<: *b}}", `.m | keys | .[0] | IN("<<")`, "true"},
	{"5", `in({"5": 1})`, "true"},
	{"18446744073709551615", `in(["a"])`, "false"},
	{"0x1", `in(["a", "b"])`, "true"},
	{"a", `in({"b": 1}, {"a": 1})`, "false\ntrue"},
	{"a", `in(null)`, "false"},
	{"a", `in(.x.y)`, "false"},
	{"{}", `in({"": 1})`, "false"},
	{"[&a {x: 1}, *a]", `. as $d | "x" | in($d[1])`, "true"},
	{"[&a x, *a]", `.[1] | in({"x": 1})`, "true"},
}

func TestInOperatorScenarios(t *testing.T) {
	for _, tt := range inOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "in", inOperatorScenarios)
}

func TestInOperatorResults(t *testing.T) {
	for _, tt := range inOperatorResults {
		t.Run(tt.document+" "+tt.expression, func(t *testing.T) {
			result, err := NewStringEvaluator().Evaluate(tt.expression, tt.document, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
			if err != nil {
				t.Fatal(err)
			}
			if result != tt.expected+"\n" && result != tt.expected {
				t.Errorf("expected %v but got %v", tt.expected, result)
			}
		})
	}
}
