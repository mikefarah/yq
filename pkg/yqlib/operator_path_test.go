package yqlib

import (
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

var documentToPrune = `
parentA: bob
parentB:
  child1: i am child1
  child2: i am child2
parentC:
  child1: me child1
  child2: me child2
`

var pathOperatorScenarios = []expressionScenario{
	{
		description: "Map path",
		document:    `{a: {b: cat}}`,
		expression:  `.a.b | path`,
		expected: []string{
			"D0, P[a b], (!!seq)::- a\n- b\n",
		},
	},
	{
		description: "Map path",
		document:    `{a: {b: cat}}`,
		skipDoc:     true,
		expression:  `.a.b | path[]`,
		expected: []string{
			"D0, P[a b 0], (!!str)::a\n",
			"D0, P[a b 1], (!!str)::b\n",
		},
	},
	{
		skipDoc: true,
		document: `a:
  b:
    c:
    - 0
    - 1
    - 2
    - 3`,
		expression: `.a.b.c.[]`,
		expected: []string{
			"D0, P[a b c 0], (!!int)::0\n",
			"D0, P[a b c 1], (!!int)::1\n",
			"D0, P[a b c 2], (!!int)::2\n",
			"D0, P[a b c 3], (!!int)::3\n",
		},
	},
	{
		description: "Get map key",
		document:    `{a: {b: cat}}`,
		expression:  `.a.b | path | .[-1]`,
		expected: []string{
			"D0, P[a b 1], (!!str)::b\n",
		},
	},
	{
		description: "Array path",
		document:    `{a: [cat, dog]}`,
		expression:  `.a.[] | select(. == "dog") | path`,
		expected: []string{
			"D0, P[a 1], (!!seq)::- a\n- 1\n",
		},
	},
	{
		description: "Get array index",
		document:    `{a: [cat, dog]}`,
		expression:  `.a.[] | select(. == "dog") | path | .[-1]`,
		expected: []string{
			"D0, P[a 1 1], (!!int)::1\n",
		},
	},
	{
		description: "Print path and value",
		document:    `{a: [cat, dog, frog]}`,
		expression:  `.a[] | select(. == "*og") | [{"path":path, "value":.}]`,
		expected: []string{
			"D0, P[a 1], (!!seq)::- path:\n    - a\n    - 1\n  value: dog\n",
			"D0, P[a 2], (!!seq)::- path:\n    - a\n    - 2\n  value: frog\n",
		},
	},
	{
		description: "Set path",
		document:    `{a: {b: cat}}`,
		expression:  `setpath(["a", "b"]; "things")`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: things}}\n",
		},
	},
	{
		description: "Set on empty document",
		expression:  `setpath(["a", "b"]; "things")`,
		expected: []string{
			"D0, P[], ()::a:\n    b: things\n",
		},
	},
	{
		description:    "Set path to prune deep paths",
		subdescription: "Like pick but recursive. This uses `ireduce` to deeply set the selected paths into an empty object.",
		document:       documentToPrune,
		expression:     "(.parentB.child2, .parentC.child1) as $i\n  ireduce({}; setpath($i | path; $i))",
		expected: []string{
			"D0, P[], (!!map)::parentB:\n    child2: i am child2\nparentC:\n    child1: me child1\n",
		},
	},
	{
		description: "Set array path",
		document:    `a: [cat, frog]`,
		expression:  `setpath(["a", 0]; "things")`,
		expected: []string{
			"D0, P[], (!!map)::a: [things, frog]\n",
		},
	},
	{
		description: "Set array path empty",
		expression:  `setpath(["a", 0]; "things")`,
		expected: []string{
			"D0, P[], ()::a:\n    - things\n",
		},
	},
	{
		description:    "Delete path",
		subdescription: "Notice delpaths takes an _array_ of paths.",
		document:       `{a: {b: cat, c: dog, d: frog}}`,
		expression:     `delpaths([["a", "c"], ["a", "d"]])`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: cat}}\n",
		},
	},
	{
		description: "Delete array path",
		document:    `a: [cat, frog]`,
		expression:  `delpaths([["a", 0]])`,
		expected: []string{
			"D0, P[], (!!map)::a: [frog]\n",
		},
	},
	{
		description: "Delete multiple array paths",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		expression:  `delpaths([[0], [2]])`,
		expected: []string{
			"D0, P[], (!!seq)::[b, d]\n",
		},
	},
	{
		description: "Delete multiple array paths from path operator",
		skipDoc:     true,
		document:    `[keep1, drop1, keep2, drop2, keep3]`,
		expression:  `delpaths([.[] | select(. == "drop*") | path])`,
		expected: []string{
			"D0, P[], (!!seq)::[keep1, keep2, keep3]\n",
		},
	},
	{
		description: "Delete multiple array paths in reverse order",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		expression:  `delpaths([[2], [0]])`,
		expected: []string{
			"D0, P[], (!!seq)::[b, d]\n",
		},
	},
	{
		description: "Delete paths, same path listed twice",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		expression:  `delpaths([[1], [1], [2]])`,
		expected: []string{
			"D0, P[], (!!seq)::[a, d]\n",
		},
	},
	{
		description: "Delete paths, negative and positive index of the same element",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		expression:  `delpaths([[-2], [2]])`,
		expected: []string{
			"D0, P[], (!!seq)::[a, b, d]\n",
		},
	},
	{
		description: "Delete paths, parent before child",
		skipDoc:     true,
		document:    `[[a, b], c, d]`,
		expression:  `delpaths([[0], [0, 1]])`,
		expected: []string{
			"D0, P[], (!!seq)::[c, d]\n",
		},
	},
	{
		description: "Delete paths, child before parent",
		skipDoc:     true,
		document:    `[[a, b], c, d]`,
		expression:  `delpaths([[0, 1], [0]])`,
		expected: []string{
			"D0, P[], (!!seq)::[c, d]\n",
		},
	},
	{
		description: "Delete paths, duplicates in nested arrays and maps",
		skipDoc:     true,
		document:    `{x: [[a, b, c], d, e], y: f, z: g}`,
		expression:  `delpaths([["y"], ["x", 0, 0], ["x", 1], ["y"], ["x", 0, 0], ["x", 1]])`,
		expected: []string{
			"D0, P[], (!!map)::{x: [[b, c], e], z: g}\n",
		},
	},
	{
		description: "Delete paths, same element through an alias",
		skipDoc:     true,
		document:    `{x: &x [a, b, c], y: *x}`,
		expression:  `delpaths([["x", 0], ["y", 0]])`,
		expected: []string{
			"D0, P[], (!!map)::{x: &x [b, c], y: *x}\n",
		},
	},
	{
		description: "Delete paths, same element through a merge anchor",
		skipDoc:     true,
		document:    `{x: &x {l: [a, b, c]}, y: {!!merge <<: *x}}`,
		expression:  `delpaths([["x", "l", 0], ["y", "l", 0]]) | .x.l`,
		expected: []string{
			"D0, P[x l], (!!seq)::[b, c]\n",
		},
	},
	{
		description: "Delete paths, missing paths",
		skipDoc:     true,
		document:    `{a: [b, c]}`,
		expression:  `delpaths([["x"], ["a", 0], ["x", 1], ["a", 0]])`,
		expected: []string{
			"D0, P[], (!!map)::{a: [c]}\n",
		},
	},
	{
		description: "Delete paths, empty path deletes the document",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		expression:  `delpaths([[0], [], [0]])`,
		expected:    []string{},
	},
	{
		description: "Delete paths, no paths",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		expression:  `delpaths([])`,
		expected: []string{
			"D0, P[], (!!seq)::[a, b, c, d]\n",
		},
	},
	{
		description: "Delete paths, several documents",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		document2:   `[e, f, g, h]`,
		expression:  `delpaths([[1], [2]])`,
		expected: []string{
			"D0, P[], (!!seq)::[a, d]\n",
			"D0, P[], (!!seq)::[e, h]\n",
		},
	},
	{
		description: "Delete paths, empty path with several documents",
		skipDoc:     true,
		document:    `[a, b, c, d]`,
		document2:   `[e, f]`,
		expression:  `delpaths([[]])`,
		expected:    []string{},
	},
	{
		description: "Delete paths, invalid path under a deleted parent",
		skipDoc:     true,
		document:    `{a: [1], b: 1}`,
		expression:  `delpaths([["a"], ["a", "x"]])`,
		expected: []string{
			"D0, P[], (!!map)::{b: 1}\n",
		},
	},
	{
		description: "Delete paths, out of range index under a deleted parent",
		skipDoc:     true,
		document:    `{a: [], b: 1}`,
		expression:  `delpaths([["a"], ["a", -1]])`,
		expected: []string{
			"D0, P[], (!!map)::{b: 1}\n",
		},
	},
	{
		description: "Delete paths, parent named with a different index to its child",
		skipDoc:     true,
		document:    `[a, [b]]`,
		expression:  `delpaths([[-1], [1, "x"]])`,
		expected: []string{
			"D0, P[], (!!seq)::[a]\n",
		},
	},
	{
		description: "Delete paths, alias before a path through it",
		skipDoc:     true,
		document:    `{x: &x [a, b, c], y: *x}`,
		expression:  `delpaths([["y"], ["y", 0]])`,
		expected: []string{
			"D0, P[], (!!map)::{x: &x [a, b, c]}\n",
		},
	},
	{
		description: "Delete paths, alias before a path through its merge anchor",
		skipDoc:     true,
		document:    `{x: &x {m: 1}, y: {!!merge <<: *x}}`,
		expression:  `delpaths([["y"], ["y", "m"]])`,
		expected: []string{
			"D0, P[], (!!map)::{x: &x {m: 1}}\n",
		},
	},
	{
		description: "Delete paths, starting from a nested node",
		skipDoc:     true,
		document:    `{a: [b, c]}`,
		expression:  `.a | delpaths([[], [0]])`,
		expected: []string{
			"D0, P[a], (!!seq)::[c]\n",
		},
	},
	{
		description: "Delete paths, index past the end before a negative index",
		skipDoc:     true,
		document:    `[a, b, c]`,
		expression:  `delpaths([[3], [-1]])`,
		expected: []string{
			"D0, P[], (!!seq)::[a, b]\n",
		},
	},
	{
		description: "Delete paths, nested index past the end before a negative index",
		skipDoc:     true,
		document:    `[a, [b, c]]`,
		expression:  `delpaths([[1, 2], [1, -1]])`,
		expected: []string{
			"D0, P[], (!!seq)::[a, [b]]\n",
		},
	},
	{
		description: "Delete paths, index past the end still adds nulls",
		skipDoc:     true,
		document:    `[a, b]`,
		expression:  `delpaths([[4]])`,
		expected: []string{
			"D0, P[], (!!seq)::[a, b, null, null]\n",
		},
	},
	{
		description: "Delete paths, index past the end of only some of the arrays",
		skipDoc:     true,
		document:    `{p: [[x]], q: [[x, y]]}`,
		expression:  `delpaths([["*", 1], ["*", -1, 1]])`,
		expected: []string{
			"D0, P[], (!!map)::{p: [[x]], q: [[x]]}\n",
		},
	},
	{
		description: "Delete splat",
		skipDoc:     true,
		document:    `a: [cat, frog]`,
		expression:  `delpaths([["a", 0]])[]`,
		expected: []string{
			"D0, P[a], (!!seq)::[frog]\n",
		},
	},
	{
		description:    "Delete - wrong parameter",
		subdescription: "delpaths does not work with a single path array",
		document:       `a: [cat, frog]`,
		expression:     `delpaths(["a", 0])`,
		expectedError:  "DELPATHS: expected entry [0] to be a sequence, but its a !!str. Note that delpaths takes an array of path arrays, e.g. [[\"a\", \"b\"]]",
	},
	{
		description: "Get the value at a path",
		document:    `{a: {b: [cat, frog]}}`,
		expression:  `getpath(["a", "b", 1])`,
		expected: []string{
			"D0, P[a b 1], (!!str)::frog\n",
		},
	},
	{
		description: "Get the value at a path that does not exist",
		document:    `{a: {b: cat}}`,
		expression:  `getpath(["a", "x", "y"])`,
		expected: []string{
			"D0, P[a x y], (!!null)::null\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: {b: cat}}`,
		expression: `(getpath(["a", "x"])) = "dog"`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: cat, x: dog}}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: 1}`,
		expression: `getpath([]) | .a`,
		expected: []string{
			"D0, P[a], (!!int)::1\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: 1, b: 2}`,
		expression: `getpath(["a"], ["b"])`,
		expected: []string{
			"D0, P[a], (!!int)::1\n",
			"D0, P[b], (!!int)::2\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{cat: 1, c*: 2}`,
		expression: `getpath(["c*"])`,
		expected: []string{
			"D0, P[c*], (!!int)::2\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: 1}`,
		expression: `getpath(["a", "b"])`,
		expected: []string{
			"D0, P[], (!!null)::null\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: {b: 1}}`,
		expression: `getpath(["a"]).b`,
		expected: []string{
			"D0, P[a b], (!!int)::1\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: {c: 1}}`,
		expression: `select(getpath(["a", "b"]) == null) | .a`,
		expected: []string{
			"D0, P[a], (!!map)::{c: 1}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `[{p: [x], x: 1}, {p: [y], y: 2}]`,
		expression: `.[] | getpath(.p)`,
		expected: []string{
			"D0, P[0 x], (!!int)::1\n",
			"D0, P[1 y], (!!int)::2\n",
		},
	},
	{
		skipDoc:       true,
		document:      `{a: 1}`,
		expression:    `getpath("a")`,
		expectedError: `GETPATH: expected path array, but got !!str instead`,
	},
	{
		skipDoc:    true,
		document:   `{a: {b: 1}, c: 2}`,
		expression: `del(.a | getpath(["missing"]))`,
		expected: []string{
			"D0, P[], (!!map)::{a: {b: 1}, c: 2}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: {b: 1}, c: 2}`,
		expression: `del(getpath(["a", "b"]))`,
		expected: []string{
			"D0, P[], (!!map)::{a: {}, c: 2}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [1]}`,
		expression: `select(getpath(["a", 3]) == null)`,
		expected: []string{
			"D0, P[], (!!map)::{a: [1]}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [1]}`,
		expression: `select(getpath(["a", 999999999]) == null)`,
		expected: []string{
			"D0, P[], (!!map)::{a: [1]}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [1, 2]}`,
		expression: `getpath(["a", -1])`,
		expected: []string{
			"D0, P[a 1], (!!int)::2\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: [1]}`,
		expression: `(getpath(["a", 1])) = 2`,
		expected: []string{
			"D0, P[], (!!map)::{a: [1, 2]}\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a {x: 1}, b: *a}`,
		expression: `getpath(["b", "x"])`,
		expected: []string{
			"D0, P[a x], (!!int)::1\n",
		},
	},
	{
		skipDoc:    true,
		document:   `{a: &a {x: 1}, b: {x: 1}}`,
		expression: `getpath(["b", "x"])`,
		expected: []string{
			"D0, P[b x], (!!int)::1\n",
		},
	},
	{
		skipDoc:       true,
		document:      `{a: [1]}`,
		expression:    `getpath(["a", "x"])`,
		expectedError: `GETPATH: cannot index array with 'x'`,
	},
	{
		skipDoc:       true,
		document:      "{a: [1]}",
		expression:    `(getpath(["a", -5])) = 9`,
		expectedError: `GETPATH: index [-5] out of range, array size is 1`,
	},
	{
		skipDoc:    true,
		document:   "{k: &k x, p: &p [*k], items: [{path: *p, x: 1}]}",
		expression: `.items[] | getpath(.path)`,
		expected: []string{
			"D0, P[items 0 x], (!!int)::1\n",
		},
	},
}

func TestPathOperatorsScenarios(t *testing.T) {
	for _, tt := range pathOperatorScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "path", pathOperatorScenarios)
}

// allocationGrowth returns how many times more allocations the expression makes
// when the size doubles.
func allocationGrowth(t *testing.T, size int, expression func(size int) string, document func(size int) string) float64 {
	t.Helper()
	measure := func(size int) float64 {
		node, err := getExpressionParser().ParseExpression(expression(size))
		test.AssertResult(t, nil, err)
		return testing.AllocsPerRun(1, func() {
			inputs, err := readDocument(document(size), "sample.yml", 0)
			test.AssertResult(t, nil, err)
			_, err = NewDataTreeNavigator().GetMatchingNodes(Context{MatchingNodes: inputs}, node)
			test.AssertResult(t, nil, err)
		})
	}
	return measure(size*2) / measure(size)
}

func TestDeleteAllocationGrowth(t *testing.T) {
	documents := func(size int) string { return strings.Repeat("a: 1\n---\n", size-1) + "a: 1\n" }
	repeatedPaths := func(size int) string { return "b: 1\npaths:\n" + strings.Repeat("- [b]\n", size) }
	constant := func(value string) func(int) string { return func(int) string { return value } }

	scenarios := []struct {
		description string
		size        int
		expression  func(int) string
		document    func(int) string
		maxGrowth   float64
	}{
		{"delete every document", 500, constant(`del(.)`), documents, 2.5},
		{"many paths", 500, constant(`delpaths(.paths)`), repeatedPaths, 2.5},
		{"paths in many documents", 100, constant(`delpaths([["a"]])`), documents, 2.5},
	}
	for _, s := range scenarios {
		if growth := allocationGrowth(t, s.size, s.expression, s.document); growth > s.maxGrowth {
			t.Errorf("%v: allocations grew %.1f times when the size doubled, expected at most %v", s.description, growth, s.maxGrowth)
		}
	}
}
