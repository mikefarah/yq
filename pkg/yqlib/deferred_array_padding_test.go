package yqlib

import (
	"container/list"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

func evaluateToString(t *testing.T, expression string, documents []string, evaluate func(*list.List, *ExpressionNode) (Context, error)) string {
	t.Helper()
	node, err := getExpressionParser().ParseExpression(expression)
	if err != nil {
		t.Fatal(err)
	}
	inputs := list.New()
	for i, document := range documents {
		nodes, err := readDocuments(strings.NewReader(document), "sample.yml", i, NewYamlDecoder(ConfiguredYamlPreferences))
		if err != nil {
			t.Fatal(err)
		}
		inputs.PushBackList(nodes)
	}
	result, err := evaluate(inputs, node)
	if err != nil {
		return "Error: " + err.Error()
	}
	var output strings.Builder
	for el := result.MatchingNodes.Front(); el != nil; el = el.Next() {
		match := el.Value.(*CandidateNode)
		fmt.Fprintf(&output, "%v (%v, style %v): ", match.GetNicePath(), match.Tag, match.Style)
		if err := NewYamlEncoder(ConfiguredYamlPreferences).Encode(&output, match); err != nil {
			t.Fatal(err)
		}
	}
	return output.String()
}

func evaluateWithoutDeferring(inputs *list.List, node *ExpressionNode) (Context, error) {
	return NewDataTreeNavigator().GetMatchingNodes(Context{MatchingNodes: inputs}, node)
}

func evaluateDeferring(inputs *list.List, node *ExpressionNode) (Context, error) {
	return evaluateDeferringPadding(NewDataTreeNavigator(), inputs, node)
}

// Deferring the padding must not be noticeable, other than by the limit.
func TestDeferredArrayPaddingMatchesPadding(t *testing.T) {
	document := `
a: [1]
b: []
n: null
m: [{t: [x]}, {t: []}, {t: [y, {k: v}]}, {}]
i: [5, 1, 3]
anchored: &anchored [{p: 1}]
alias: *anchored
merged: {<<: *anchored}
nested: {inner: &inner {list: [1]}}
innerAlias: *inner
? [1]
: v
? [2]
: []
`
	for _, expression := range []string{
		".a[4]", ".a.4", ".a[4]?", ".a[-1]", ".a[-2]", ".a[4] | path", ".a[4] | tag", ".a[4] | kind", ".a[4] | key",
		".a[4], .a", ".a[4], .", ".a[4], (.a | ... style=\"\")", ".a[4] | . style=\"double\", .a", ".a[4] as $x | .b[2] | ($x | tostring), .b", ". as $x | .a[4] | ($x | tostring)", ". ref $x | .a[4] | ($x.a | to_json(0))",
		".a[4] | (parent | to_json(0)) | upcase", ".alias[3], (.anchored | tostring)", ".anchored[3], ({\"z\": .alias} | to_json(0))", ".a[3], {\"x\": .a, \"y\": .b[2]}, .b",
		".[] | ((key | .[3]), (. as $x | $x | key))", ".[] | ((key | .[3]), ((. | tag) as $x | $x | key))", ".[] | ((key | .[3]), ([.] | key))", "(.[] | (key | .[3])), .",
		".[] | select(tag == \"!!str\") | ((key | .[3]), ((. + \"w\") | key), ((. < \"w\") | key))", ".[] | select(tag == \"!!seq\") | ((key | .[3]), (map(1) | key))", ".a[4], .a[]", ".a[4], .a[-1]", ".a[4], .a[-5]", ".a[4], .a[-6]", ".a[4], (.a | length)",
		".a[4, -1, 2, 6, -1]", ".a[4], .a[2], .a[6], .a", ".a[4], .a[0:3]", ".a[4], (.[] | .[0:3])", ".a[4], .a[.a[0]:3]",
		".b[4]", ".b[4], .b", ".b[0], .b", ".n[4]", ".n[4], .n", ".missing[4], .", ".missing[2].x[2].y, .", ".b[2].x[3]", ".b[2].x[3], .b",
		".a[4] | parent", ".a[4] | parent | length", ".a[4] | (., parent)", ".a[4].x, .a[4]", ".a[4].x = 1", ".a[4], .a[4].x, .a",
		"[.a[4]]", "[.a[4], .a]", "[.a[4]], .a", "[.a[4], .] | .[1].a | length", "[.a[4], .nested] | .[1].inner.list[3]",
		"{\"x\": .a[4]}", "{\"x\": .a[4]}, .a", "{\"x\": .a[4], \"y\": .a}", ".a[4] // \"none\"", ".a[4] // .a", ".a // .b[3], .b",
		"select(.a[4] == null)", "select(.a[4] != null)", "select(.a[4] == null) | .a", "select(.a[4] | not)", ".a[4] == .a[0]", ".a == .a[4]",
		".a[4] and true, .", ".a[4] or true, .", ".a | has(4)", ".a[4], (.a | has(4))", ".a | contains([null])", ".a[4], (.a | contains([null]))",
		".a[4] as $x | $x", ".a[4] as $x | .", ".a[4] ref $x | $x = 3", ".a[4] ref $x | ($x = 3) | .a", ". as $x | .a[4], $x.a", ".a[4] | . as $x | .a",
		"(.a[4], .) as $x | $x", "(.nested.inner.list[2], .nested) as $x | $x.inner.list[4]", ".i[] as $i | .a[$i]", "(.i[] as $i | .a[$i]), .a",
		".a[4] = 1", ".a[4] |= 1", ".a[4] += 1", ".a[4] -= 1", ".a[4] *= 2", ".a[4] style = \"double\"", ".a[4] tag = \"!!str\"",
		".a[4] line_comment = \"hi\"", ".a[4] anchor = \"x\"", ".a[4] | . = 1", ".a[4] | (. = 1) | parent", "(.a[4] | .) = 1", "(.a[4] // .b) = 1",
		"(.a[4] | select(. == null)) = 1", "(.m[] | .t[3]) = 1", "(.a[4] = 1) * {\"q\": 1}", "(.b[2] = 1) + {\"q\": 1}", "(.a[4] = 1) | .a[7]", ".a[4] = .a[6]",
		".b = .a[4]", ".b[2] = .a[4]", ".b = .a", ".a[4], (.b = .a)", "(.a[4], .b[2]) |= \"q\"", ".a[4], (.a += 2)", ".a[4], (.a[5] = 2)", ".a[4] , (.a[2] = 2) | .",
		"with(.a[4]; . = 1)", "with(.a; .[4] = 1)", "with(select(.a[4] == null); .q = 1)", "del(.a[4])", "del(.a[0]), .a[3]", ".a[4], del(.a[0])", "del(.a[4], .a[2])",
		"delpaths([[\"a\", 4]])", ".a[4], delpaths([[\"a\", 2]])", "setpath([\"a\", 4]; 1)", ".a[4], setpath([\"a\", 2]; 1)", ".a[4] | [path]", "pick([\"a\"]), .a[2]",
		"[.m[].t[3]] | length", "[.m[] | .t[3] | select(. != null)]", ".m[] | select(.t[3] == null)", ".m[] | select(.t[1].k == \"v\")", ".m | map(.t[3])", ".m | map(.t[3]), .", ".m[].t[3], .m",
		"[.m[] | .t[3], .]", ".m[] | [.t[3], .t]", ".m[] | .t[3] // .t", ".m | map(select(.t[3] == null))", ".m[].t[1], .m[].t[1].k", ".m | map(.t[3]) | .[7]", ".m[4].t, .m",
		".m[] |= (.t[3], .)", ".m[] |= .t", ".m | any_c(.t[3] == null)", ".m | sort_by(.t[3])", ".m | first(.t[3] == null)", ".m | filter(.t[3] == null)", ".m | to_entries", ".m[].t[3], (.m | flatten)",
		".a[3], (.a | reverse)", ".a[3], (.a | unique)", ".a[3], (.a | to_json(0))", ".a[3], (.a | to_yaml)", ".a[3], (.a | join(\",\"))", ".a[3], ..", ".. | select(tag == \"!!seq\") | .[3]", "[..] | .[100]", "[.[]] | .[20], .",
		"if .a[4] then .b else .a end", "if .a[4] then .b end", ".a[4] | if . then 1 else parent end", ".a[4] + 1, .", ".a[4] < 3, .a", ".a[4], (.a + [9])", ".a[4], ([9] + .a)", ".a[4], (.a - [1])", ".a[4], ({\"a\": [0]} * .)", ".a[4], (. *+ {\"a\": [0]})", ".a[4], ({\"k\": .a, \"j\": .a[6]})", ".a[1] | not, .a", ".a[4] | length, .a", "\"x\\(.a[4])\", .a", ".a[4], \"x\\(.a)\"", ".a[4], (.a | \"x\\(.)\")", ".a[4] | \"x\\(.)\"",
		".alias[4]", ".alias[4], .anchored", ".anchored[4], .alias", ".anchored[4], (.alias | explode(.))", ".anchored[3], .merged.p", ".anchored[1].p, .merged.p", ".anchored[1].z, .merged.z", ".anchored[1].z, .anchored[3], .merged.z", ".nested.inner.list[3], .innerAlias", ".nested.inner.list[3], explode(.)",
		".a[4] as $i ireduce (0; . + 1)", ".i[] as $i ireduce ({}; .x[$i] = $i)", ".i[] as $i ireduce ({}; .x[$i])", "eval(\".a[4]\"), .a", ".a[4], (.a | tojson | fromjson)", ".a[\"x\"]", ".a.x", ".a[4], .a.x", ".[\"a\"][4]", "(.a[4], .b[3]) | parent",
		".a[4] | (.x[3] | .y), root", ".a[4] | [.x[3]], .a", ".a[1][2][3], .a", ".a[1][2][3] = 1", ".a[2:4], .a[6], .a[2:4]", ".a[3] | parent | .[5], .a", ".a[4] alias = \"anchored\"", "sort_keys(.), .a[2]", ".a[4] | [parents]", ".n[1], (.n | tag)", ".a[9223372036854775807]",
	} {
		t.Run(expression, func(t *testing.T) {
			withArrayPaddingLimit(t, 1000)
			for _, documents := range [][]string{{document}, {document, "{a: [2, 3], m: [{t: [1]}], i: [2]}"}} {
				if strings.Contains(expression, "9223372036854775807") {
					continue // can only be evaluated when deferring
				}
				expected := evaluateToString(t, expression, documents, evaluateWithoutDeferring)
				actual := evaluateToString(t, expression, documents, evaluateDeferring)
				test.AssertResultWithContext(t, expected, actual, expression)
			}
		})
	}
}

func TestDeferredArrayPaddingWithSpecMergeAnchors(t *testing.T) {
	previous := ConfiguredYamlPreferences.FixMergeAnchorToSpec
	ConfiguredYamlPreferences.FixMergeAnchorToSpec = true
	defer func() { ConfiguredYamlPreferences.FixMergeAnchorToSpec = previous }()

	documents := []string{"a: &a [{p: 1}]\nm: {<<: *a}\n"}
	for _, expression := range []string{".m.p", ".a[3], .m.p", ".a[1].p, .m.p", ".a[1].z, .m.z", ".a[1].z, .a[3], .m.z"} {
		expected := evaluateToString(t, expression, documents, evaluateWithoutDeferring)
		actual := evaluateToString(t, expression, documents, evaluateDeferring)
		test.AssertResultWithContext(t, expected, actual, expression)
	}
}

func TestArrayPaddingIsVisibleToSplitExpressions(t *testing.T) {
	t.Chdir(t.TempDir())
	InitExpressionParser()
	nameExpression, err := ExpressionParser.ParseExpression("\"f\" + (parent | length | tostring)")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("in.yml", []byte("a: [1]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, evaluator := range []interface {
		EvaluateFiles(expression string, filenames []string, printer Printer, decoder Decoder) error
	}{NewStreamEvaluator(), NewAllAtOnceEvaluator()} {
		printer := NewPrinter(NewYamlEncoder(ConfiguredYamlPreferences), NewMultiPrinterWriter(nameExpression, YamlFormat))
		if err := evaluator.EvaluateFiles(".a[4]", []string{"in.yml"}, printer, NewYamlDecoder(ConfiguredYamlPreferences)); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove("f5.yml"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEvaluateNodesReturnsElementsOfTheDocument(t *testing.T) {
	documents, err := readDocument("a: [1]", "sample.yml", 0)
	if err != nil {
		t.Fatal(err)
	}
	document := documents.Front().Value.(*CandidateNode)
	results, err := NewAllAtOnceEvaluator().EvaluateNodes(".a[2]", document)
	if err != nil {
		t.Fatal(err)
	}
	result := results.Front().Value.(*CandidateNode)
	result.Tag = "!!int"
	result.Value = "7"

	var output strings.Builder
	if err := NewYamlEncoder(ConfiguredYamlPreferences).Encode(&output, document); err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, "a: [1, null, 7]\n", output.String())
}

func TestReadingPastTheEndOfAnArrayIsNotLimited(t *testing.T) {
	manyItems := "items:\n" + strings.Repeat("- {t: []}\n", 220000)
	manyDocuments := make([]string, 1500)
	for i := range manyDocuments {
		manyDocuments[i] = "a: [1]"
	}
	null := func(path string) string { return path + " (!!null, style 0): null\n" }

	for _, scenario := range []struct {
		description string
		documents   []string
		expression  string
		expected    string
	}{
		{"past the limit", []string{"a: [1]"}, ".a[150000]", null("a[150000]")},
		{"huge index", []string{"a: [1]"}, ".a[2000000000]", null("a[2000000000]")},
		{"largest index", []string{"a: [1]"}, fmt.Sprintf(".a[%d]", math.MaxInt), null(fmt.Sprintf("a[%d]", math.MaxInt))},
		{"largest index twice", []string{"a: [1]"}, fmt.Sprintf(".a[%d, %d]", math.MaxInt, math.MaxInt), strings.Repeat(null(fmt.Sprintf("a[%d]", math.MaxInt)), 2)},
		{"nested", []string{"a: [1]"}, ".a[2000000000].b[2000000000]", null("a[2000000000].b[2000000000]")},
		{"length", []string{"a: [1]"}, "[.a[2000000000]] | length", " (!!int, style 0): 1\n"},
		{"alternative", []string{"a: [1]"}, ".a[2000000000] // \"none\"", " (!!str, style 0): none\n"},
		{"interpolation", []string{"a: [1]"}, "\"x \\(.a[2000000000])\"", " (!!str, style 0): x null\n"},
		{"condition", []string{"a: [1]"}, ".a[2000000000] == null", "a[2000000000] (!!bool, style 0): true\n"},
		{"string operator", []string{"a: [1]"}, ".a[2000000000] // \"x\" | upcase", " (!!str, style 0): X\n"},
		{"scalar operator", []string{"a: [1]"}, "(.a[2000000000] // 1) | tostring", " (!!str, style 2): 1\n"},
		{"pretty print", []string{"a: [1]"}, ".a[2000000000] | " + PrettyPrintExp, null("a[2000000000]")},
		{"object", []string{"a: [1]"}, "{\"x\": .a[2000000000], \"y\": 1} | .y", "y (!!int, style 0): 1\n"},
		{"calculation", []string{"a: [1]"}, "(.a[2000000000] // 3) + 1", " (!!int, style 0): 4\n"},
		{"variable", []string{"a: [1]"}, ".a[2000000000] as $x | $x", null("a[2000000000]")},
		{"many arrays", []string{manyItems}, "[.items[].t[5]] | length", " (!!int, style 0): 220000\n"},
		{"many arrays with condition", []string{manyItems}, "[.items[] | .t[5] | select(. == null)] | length", " (!!int, style 0): 220000\n"},
		{"many arrays with map", []string{manyItems}, ".items | map(.t[5]) | length", " (!!int, style 0): 220000\n"},
		{"many arrays with objects", []string{manyItems}, "[.items[] | {\"x\": 1, \"t\": .t[5]}] | length", " (!!int, style 0): 220000\n"},
		{"many documents", manyDocuments, "[.a[900]] | length", " (!!int, style 0): 1500\n"},
	} {
		t.Run(scenario.description, func(t *testing.T) {
			actual := evaluateToString(t, scenario.expression, scenario.documents, evaluateDeferring)
			test.AssertResultWithContext(t, scenario.expected, actual, scenario.expression)
		})
	}
}
