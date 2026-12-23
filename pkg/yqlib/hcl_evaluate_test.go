//go:build !yq_nohcl

package yqlib

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/mikefarah/yq/v4/test"
)

func decodeHclToJSON(t *testing.T, input string) string {
	t.Helper()
	decoder := NewHclDecoder()
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	node, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	prefs := NewDefaultJsonPreferences()
	prefs.Indent = 0
	prefs.ColorsEnabled = false
	if err := NewJSONEncoder(prefs).Encode(&output, node); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(output.String())
}

func nestedHclFor(levels int) string {
	return strings.Repeat("[for a in [1, 2] : ", levels) + "1" + strings.Repeat("]", levels)
}

func TestHclDecoderEvaluatesConstantExpressions(t *testing.T) {
	for _, scenario := range []struct{ expression, expected string }{
		{`1 + 2 * 3`, `7`},
		{`-(4)`, `-4`},
		{`true ? "y" : "z"`, `"y"`},
		{`1 > 2 ? [1] : [2]`, `[2]`},
		{`[for a in [1, 2] : a * 2]`, `[2,4]`},
		{`[for i, a in ["x", "y"] : "${i}${a}" if a != "x"]`, `["1y"]`},
		{`{for k, v in {a = 1, b = 2} : k => v + 1}`, `{"a":2,"b":3}`},
		{`{for v in ["a", "a", "b"] : v => 1...}`, `{"a":[1,1],"b":[1]}`},
		{`[{a = 1}, {a = 2}][*].a`, `[1,2]`},
		{`[[7, 8, 9], {a = 1}][*][*]`, `[[7,8,9],[{"a":1}]]`},
		{`[[1, 2], [3]][0]`, `[1,2]`},
		{`{(1 + 1) = 3}`, `{"2":3}`},
		{`[for a in var.list : a]`, `"[for a in var.list : a]"`},
		{`true ? 1 : var.a`, `1`},
		{`true || var.a`, `true`},
		{`[for a in [] : var.a]`, `[]`},
		{`[for a in [1] : {a = a, (a) = 2, "k${a}" = 3}]`, `[{"1":2,"a":1,"k1":3}]`},
		{`"2" * 3 == 6`, `true`},
		{`{a = 1}["a"]`, `1`},
		{`"%{for a in [1, 2]}${a},%{endfor}" == "1,2,"`, `true`},
		{nestedHclFor(2), `[[1,1],[1,1]]`},
	} {
		test.AssertResult(t, `{"x":`+scenario.expected+`}`, decodeHclToJSON(t, "x = "+scenario.expression))
	}
}

func TestHclDecoderKeepsHugeExpressionsAsText(t *testing.T) {
	doubling := func(start string, step string, levels int) string {
		expression := start
		for i := 0; i < levels; i++ {
			expression = strings.ReplaceAll(step, "X", expression)
		}
		return expression
	}
	inLoops := func(expression string) string {
		loop := "[for a in [1, 2, 3, 4, 5, 6, 7, 8, 9, 0] : X]"
		return doubling(expression, loop, 4)
	}
	manyAttributes := ""
	for i := 0; i < 1000; i++ {
		manyAttributes += fmt.Sprintf("a%d = 1, ", i)
	}
	for _, expression := range []string{
		inLoops("{" + manyAttributes + `}["a1"]`),
		inLoops("{" + manyAttributes + `}.a1`),
		inLoops("{a = {" + manyAttributes + `}, a = 1}`),
		inLoops("{" + strings.Repeat("k", 10_000) + " = 1}"),
		nestedHclFor(60),
		doubling(`[1]`, `[for a in X : [a, a]]`, 60),
		doubling(`"x"`, `[for a in [X] : "${a}${a}"][0]`, 60),
		doubling(`{a = 1}`, `{for k, v in {a = X} : k => [v, v]}`, 60),
		doubling(`{a = 1}`, `{for k, v in {a = X} : k => [v, v]...}`, 60),
		doubling(`[1]`, `[for a in [X] : true ? [a, a] : null]`, 60),
		doubling(`2`, `[for a in [X] : a * a][0]`, 60),
		`1e500000000 % 7`,
		`-1e500000000 == "1"`,
		`"1e500000000" + 0`,
		`-"1e500000000"`,
		`"1e${500000000}" * 1`,
		`"1e-500000000" + 0`,
		`{("1e500000000" + 0) = 1}["a"]`,
		`{a = 1}[1e500000000]`,
		`[for a in [{a = 1}] : a[1e500000000]]`,
		`"${1e500000000}x" == "y"`,
		`true ? 1e500000000 : 1`,
	} {
		node, err := getHclExpressionNode(expression)
		if err != nil {
			t.Fatal(err)
		}
		if node.Kind != ScalarNode || node.Value != expression || node.RawExpression == nil {
			t.Errorf("expected %v to be kept as an expression", expression)
		}
	}
}

func getHclExpressionNode(expression string) (*CandidateNode, error) {
	decoder := NewHclDecoder()
	if err := decoder.Init(strings.NewReader("x = " + expression)); err != nil {
		return nil, err
	}
	node, err := decoder.Decode()
	if err != nil {
		return nil, err
	}
	return node.Content[1], nil
}

func TestHclDecoderSharesEvaluationLimitBetweenExpressions(t *testing.T) {
	const smallExpression = `[for k, v in {a = [1, 2, 3], b = [4, 5, 6]} : {name = k, values = [for x in v : "${x}-${k}"]}]`
	input := "small0 = " + smallExpression + "\nhuge = " + nestedHclFor(20) + "\n"
	for i := 0; i < 60; i++ {
		input += fmt.Sprintf("large%d = %v\n", i, nestedHclFor(12))
	}
	for i := 1; i < 1000; i++ {
		input += fmt.Sprintf("small%d = %v\n", i, smallExpression)
	}
	decoder := NewHclDecoder()
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	node, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	kinds := make(map[string]Kind)
	for i := 0; i < len(node.Content); i += 2 {
		kinds[node.Content[i].Value] = node.Content[i+1].Kind
	}
	test.AssertResult(t, SequenceNode, kinds["large0"])
	test.AssertResult(t, ScalarNode, kinds["huge"])
	test.AssertResult(t, ScalarNode, kinds["large59"])
	for i := 0; i < 1000; i++ {
		if kinds[fmt.Sprintf("small%d", i)] != SequenceNode {
			t.Fatalf("expected small%d to be evaluated", i)
		}
	}
}

func TestHclDecoderReferencesDoNotUseEvaluationLimit(t *testing.T) {
	input := ""
	for i := 0; i < 10; i++ {
		input += fmt.Sprintf("var%d = %v\n", i, strings.Replace(nestedHclFor(12), ": 1", ": var.x", 1))
	}
	decoder := NewHclDecoder()
	if err := decoder.Init(strings.NewReader(input + "x = " + nestedHclFor(12))); err != nil {
		t.Fatal(err)
	}
	node, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, ScalarNode, node.Content[1].Kind)
	test.AssertResult(t, SequenceNode, node.Content[len(node.Content)-1].Kind)
}

func TestHclDecoderEvaluatesLongExpressions(t *testing.T) {
	const terms = 20_000
	fields, copies := "", ""
	for i := 0; i < 60; i++ {
		fields += fmt.Sprintf(`f%d = "value", `, i)
		copies += fmt.Sprintf(`f%d = item.f%d, item = 1, `, i, i)
	}
	copies = strings.Replace(copies, "item = 1, ", "", 59)
	for _, scenario := range []struct {
		expression string
		kind       Kind
		value      string
		length     int
	}{
		{"[for item in [" + strings.Repeat("{"+fields+"}, ", 200) + "] : {" + copies + "}]", SequenceNode, "", 200},
		{"[for a in [" + strings.Repeat("1, ", 100) + "] : [for b in [" + strings.Repeat("1, ", 100) + `] : {name = "h-${a}-${b}", a = a, b = b, c = a + b, d = [a, b], e = "x"}]]`, SequenceNode, "", 100},
		{"1" + strings.Repeat(" + 1", terms), ScalarNode, "20001", 0},
		{"true ? [" + strings.Repeat("100, ", terms) + "] : null", SequenceNode, "", terms},
		{"[for a in [" + strings.Repeat("100, ", terms) + "] : a + 1]", SequenceNode, "", terms},
		{"[for a in [" + strings.Repeat(`{k = "v", n = [1, 2]}, `, terms) + "] : {k = a.k, n = a.n}]", SequenceNode, "", terms},
	} {
		node, err := getHclExpressionNode(scenario.expression)
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResult(t, scenario.kind, node.Kind)
		test.AssertResult(t, scenario.value, node.Value)
		test.AssertResult(t, scenario.length, len(node.Content))
	}
}

func TestHclDecoderNumberLength(t *testing.T) {
	previous := ConfiguredHclPreferences
	defer func() { ConfiguredHclPreferences = previous }()

	const expression = "1e10001"
	for _, scenario := range []struct {
		expression string
		limit      int
		expected   string
	}{
		{"12345678901234567890", 0, "12345678901234567890"},
		{"1e30", 0, "1" + strings.Repeat("0", 30)},
		{"1e500000000", 0, "1e500000000"},
		{"1e-500000000", 0, "1e-500000000"},
		{"-1e10001", 0, "-1e10001"},
		{"- 1e-10001", 0, "-1e-10001"},
		{"1e10001 + 1", 0, "1e10001 + 1"},
		{"1 + 2", math.MaxInt, "3"},
		{expression, 0, "1e10001"},
	} {
		ConfiguredHclPreferences.MaxEvaluationSize = scenario.limit
		node, err := getHclExpressionNode(scenario.expression)
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResult(t, scenario.expected, node.Value)
	}

	ConfiguredHclPreferences.MaxEvaluationSize = -1
	node, err := getHclExpressionNode(expression)
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, 10002, len(node.Value))
}

func TestHclEncoderNestedObjectsWithHeredoc(t *testing.T) {
	input := "x = {\n  a = [{\n    b = <<EOT\nhi\nEOT\n  }, 1]\n  c = 2\n}\n"
	decoder := NewHclDecoder()
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	node, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := NewHclEncoder(ConfiguredHclPreferences).Encode(&output, node); err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, strings.Replace(input, "EOT\n  }", "EOT\n\n  }", 1), output.String())
}

func TestHclEvaluatorWarning(t *testing.T) {
	large := nestedHclFor(18)
	for _, scenario := range []struct {
		expression string
		hasWarned  bool
	}{
		{large, true},
		{"true ? " + large + " : var.b", true},
		{strings.Replace(large, ": 1", ": var.b", 1), false},
		{"1 + 2", false},
	} {
		expression, diags := hclsyntax.ParseExpression([]byte(scenario.expression), "", hcl.InitialPos)
		if diags.HasErrors() {
			t.Fatal(diags)
		}
		evaluator := newHclEvaluator(0)
		evaluator.evaluate(expression)
		test.AssertResult(t, scenario.hasWarned, evaluator.hasWarned)
	}
}
