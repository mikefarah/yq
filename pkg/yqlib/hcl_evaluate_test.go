//go:build !yq_nohcl

package yqlib

import (
	"bytes"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"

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
	return repeatHcl("1", "[for a in [1, 2] : X]", levels)
}

// repeatHcl replaces X in the step with the expression, a number of times.
func repeatHcl(expression string, step string, times int) string {
	for i := 0; i < times; i++ {
		expression = strings.ReplaceAll(step, "X", expression)
	}
	return expression
}

func hclNumbers(length int) string {
	numbers := make([]string, length)
	for i := range numbers {
		numbers[i] = strconv.Itoa(i)
	}
	return "[" + strings.Join(numbers, ", ") + "]"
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
		{`1e2000 / 1e1999`, `10`},
		{`1 + 1e-1005`, `1`},
		{`1e2000 > 5`, `true`},
		{`-1e500000000 == "1"`, `false`},
		{`"1e500000000" > 5`, `true`},
		{`{(1e2000 / 1e1999) = 1}`, `{"10":1}`},
		{`false || [1] == [1]`, `true`},
		{`(true ? 1e500000000 : 1) > 5`, `true`},
		{`{-1.5 = -70.51}`, `{"-1.5":-70.51}`},
		{`[for a in [-1, 250, 0.5, 9223372036854775808] : "${a}-${-a}"]`, `["-1-1","250--250","0.5--0.5","9223372036854775808--9223372036854775808"]`},
		{`"${0 * -1}x" == "-0x"`, `true`},
		{`{for i, a in ["x"] : i => {(i + 1) = a}[1]}`, `{"0":"x"}`},
		{`[{"1" = "x"}[1], {"1" = "y"}.1, [1, 2]["1"], [[3, 4]][0][1]]`, `["x","y",2,4]`},
		{`{é = 1, "ü" = 2}["é"]`, `1`},
		{`[for é in [{ü = 1}] : é.ü]`, `[1]`},
		{`true ? 1 : "a"`, `"1"`},
		{`false ? [1, 2] : ["a"]`, `["a"]`},
		{`false ? var.a : [1]`, `[1]`},
		{`[for a in [1] : false && a.b.c]`, `[false]`},
	} {
		test.AssertResult(t, `{"x":`+scenario.expected+`}`, decodeHclToJSON(t, "x = "+scenario.expression))
	}
}

const hclLimitError = "evaluating the HCL expression on line %d exceeds the limit of %d; use --max-hcl-evaluation-size=-1 to disable the limit (unsafe for untrusted input)"

func TestHclDecoderRefusesHugeExpressions(t *testing.T) {
	previous := ConfiguredHclPreferences
	defer func() { ConfiguredHclPreferences = previous }()
	const limit = 1_000_000
	ConfiguredHclPreferences.MaxEvaluationSize = limit

	inLoops := func(expression string) string {
		return repeatHcl(expression, "[for a in [1, 2, 3, 4, 5, 6, 7, 8, 9, 0] : X]", 5)
	}
	manyAttributes := ""
	for i := 0; i < 1000; i++ {
		manyAttributes += fmt.Sprintf("a%d = 1, ", i)
	}
	longName := strings.Repeat("é", 5_000)
	for _, expression := range []string{
		inLoops("{" + manyAttributes + `}["a1"]`),
		inLoops("{" + manyAttributes + `}.a1`),
		inLoops("{a = {" + manyAttributes + `}, a = 1}`),
		inLoops("{" + strings.Repeat("k", 10_000) + " = 1}"),
		nestedHclFor(60),
		repeatHcl(`[1]`, `[for a in X : [a, a]]`, 60),
		repeatHcl(`"x"`, `[for a in [X] : "${a}${a}"][0]`, 60),
		repeatHcl(`{a = 1}`, `{for k, v in {a = X} : k => [v, v]}`, 60),
		repeatHcl(`{a = 1}`, `{for k, v in {a = X} : k => [v, v]...}`, 60),
		repeatHcl(`[1]`, `[for a in [X] : true ? [a, a] : null]`, 60),
		`"1e500000000" + 0`,
		`-"1e500000000"`,
		`"1e${500000000}" * 1`,
		`"1e-500000000" + 0`,
		`{("1e500000000" + 0) = 1}["a"]`,
		`{a = 1}[1e500000000]`,
		`[for a in [{a = 1}] : a[1e500000000]]`,
		`"${1e500000000}x" == "y"`,
		`true ? 1e500000000 : 1`,
		`true ? 1e500000000 : "a"`,
		`true ? ` + hclNumbers(5000) + ` : []`,
		`true ? ` + repeatHcl("1", "[X]", 1000) + ` : ` + repeatHcl(`"a"`, "[X]", 1000),
		repeatHcl("1", "[X]", 1000) + ` == ` + repeatHcl(`"a"`, "[X]", 1000),
		`{(1e500000000) = 1}`,
		`-(1e500000000)`,
		`"%{for a in [1e500000000]}${a}%{endfor}" == ""`,
		`{for a in [1e500000000] : a => 1}`,
		`false ? var.a : ` + nestedHclFor(60),
		`true || ` + nestedHclFor(60) + ` == var.a`,
		inLoops("{" + strings.Repeat("k", 10_000) + ` = 1, a = 1}.a`),
		`[for o in [{` + longName + ` = 1}] : ` + inLoops("o."+longName) + `]`,
		`[for o in [{` + longName + ` = 1}] : ` + inLoops(`o["`+longName+`"]`) + `]`,
		`[for o in [{a = 1}] : ` + inLoops("false && o."+longName) + `]`,
		inLoops(`{for a in ["` + longName + `"] : a => 1}`),
		inLoops(`"` + longName + `"`),
		inLoops(`"` + longName + `" == "a" || false`),
		inLoops(`[for ` + strings.Repeat("k", 100_000) + ` in [1] : 1]`),
		// variables are searched for in every loop
		`[for z in [1] : ` + repeatHcl(repeatHcl("z", "[for a in "+hclNumbers(1000)+" : X]", 2), "[for a in [1] : X]", 4000) + `]`,
	} {
		_, err := getHclExpressionNode(expression)
		if err == nil {
			t.Errorf("expected %.200v to be refused", expression)
			continue
		}
		test.AssertResult(t, fmt.Sprintf(hclLimitError, 1, limit), err.Error())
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

func TestHclDecoderKeepsHugeExpressionsWithErrorsAsText(t *testing.T) {
	huge := nestedHclFor(60)
	for _, expression := range []string{
		strings.Replace(huge, ": 1", ": var.b", 1),
		strings.Replace(huge, ": 1", ": f(a)", 1),
		`[for a in var.list : ` + huge + `]`,
		`[for a in range(10) : ` + huge + ` if a > 1]`,
		`[for a in [1, 2] : ` + huge + ` if var.a]`,
		`{for k, v in {a = 1} : k => [` + huge + `, var.a]}`,
		`{for k, v in {a = 1} : var.a => ` + huge + `}`,
		`var.a ? ` + huge + ` : null`,
		`var.a ? ` + huge + ` : var.b`,
		`true ? var.a : ` + huge,
		`1 > 2 ? ` + huge + ` : var.a`,
		huge + ` == var.a`,
		`(` + huge + `)[var.a]`,
		`[var.a, ` + huge + `][*].b`,
		`[` + huge + `, {(var.a) = 1}][0]`,
		`!"${var.a}${` + huge + `}"`,
		`"%{for a in [1]}${var.a}%{endfor}" == ` + huge,
		`(var.a || f()) == ` + huge,
		`null + 1 == ` + huge,
	} {
		node, err := getHclExpressionNode(expression)
		if err != nil {
			t.Errorf("unexpected error for %.200v: %v", expression, err)
			continue
		}
		if node.Kind != ScalarNode || node.Value != expression || node.RawExpression == nil {
			t.Errorf("expected %.200v to be kept as an expression", expression)
		}
	}
}

func TestHclDecoderEvaluatesLargeExpressions(t *testing.T) {
	previous := ConfiguredHclPreferences
	defer func() { ConfiguredHclPreferences = previous }()
	ConfiguredHclPreferences.MaxEvaluationSize = 40_000_000

	list := hclNumbers(100)
	input := ""
	for i := 0; i < 100; i++ {
		input += fmt.Sprintf("a%d = [for a in %v : [for b in %v : a + b]]\n", i, list, list)
	}
	input += "lookups = [for i in " + hclNumbers(2000) + " : " + hclNumbers(2000) + "[i]]\n"
	input += "branches = false ? var.a : " + nestedHclFor(14) + "\n"
	input += "same = true ? " + hclNumbers(20_000) + " : " + hclNumbers(20_000) + "\n"
	input += "lists = " + repeatHcl("[1]", "[true ? X : []]", 300) + "\n"
	input += "conditionals = " + repeatHcl("[1]", "[true ? X : null]", 300) + "\n"
	decoder := NewHclDecoder()
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	node, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, 210, len(node.Content))
	for i := 1; i < len(node.Content); i += 2 {
		test.AssertResult(t, SequenceNode, node.Content[i].Kind)
	}
	test.AssertResult(t, 2000, len(node.Content[201].Content))
}

func TestHclDecoderEvaluatesLargeExpressionsWithinDefaultLimit(t *testing.T) {
	records := strings.Repeat(`{name = "svc", port = 8000, cidr = "10.0.0.0/24", tags = {env = "prod"}, weight = 0.5}, `, 2000)
	loops := func(expression string, length int) string {
		return "[for a in " + hclNumbers(length) + " : [for b in " + hclNumbers(length) + " : " + expression + "]]"
	}
	longName := strings.Repeat("k", 300)
	for _, scenario := range []struct {
		expression string
		length     int
	}{
		{"[" + strings.Repeat("-70.51, ", 60_000) + "]", 60_000},
		{"[" + strings.Repeat("{(-70.51) = -1, -2.5 = -3.5}, ", 25_000) + "]", 25_000},
		{loops(`"10.${a}.${b}.0/24"`, 256), 256},
		{loops(`"${a}-${b}"`, 400), 400},
		{"true ? [" + records + "] : []", 2000},
		// the library would compare the name of an unknown variable with every other variable
		{"[for " + longName + " in [1] : " + loops("false && "+strings.Repeat("j", 300), 300) + "]", 1},
		// and search every loop for functions
		{repeatHcl(loops("false && f()", 300)+"[0][0]", "[for a in [1] : X]", 1000), 1},
	} {
		node, err := getHclExpressionNode(scenario.expression)
		if err != nil {
			t.Errorf("unexpected error for %.100v: %v", scenario.expression, err)
			continue
		}
		test.AssertResult(t, SequenceNode, node.Kind)
		test.AssertResult(t, scenario.length, len(node.Content))
	}
}

func TestHclDecodersCanRunConcurrently(t *testing.T) {
	input := "x = " + nestedHclFor(8) + "\ny = [{a = 1}][*].a\nz = {for a in [-1.5, 2] : \"${a}\" => a}\n"
	errors := make(chan error)
	const decoders = 8
	for i := 0; i < decoders; i++ {
		go func() {
			decoder := NewHclDecoder()
			err := decoder.Init(strings.NewReader(input))
			if err == nil {
				_, err = decoder.Decode()
			}
			errors <- err
		}()
	}
	for i := 0; i < decoders; i++ {
		if err := <-errors; err != nil {
			t.Error(err)
		}
	}
}

func TestHclDecoderSharesEvaluationLimitBetweenExpressions(t *testing.T) {
	previous := ConfiguredHclPreferences
	defer func() { ConfiguredHclPreferences = previous }()
	ConfiguredHclPreferences.MaxEvaluationSize = 150_000

	large := nestedHclFor(11)
	for _, scenario := range []struct {
		input string
		line  int
	}{
		{"a = " + large, 0},
		{"a = " + large + "\nb {\n  c = {\n    d = " + large + "\n  }\n}\n", 4},
		{"a = 1\n\nb = {(" + nestedHclFor(20) + "[0]) = 1}\n", 3},
		// expressions with errors don't use up the limit
		{strings.Repeat("a {\n  b = "+strings.Replace(large, ": 1", ": var.x", 1)+"\n}\n", 100) + "c = " + large, 0},
		// neither do short ones
		{"a = " + large + strings.Repeat("\na {\n  b = 1 + 2\n}", 1000), 0},
	} {
		decoder := NewHclDecoder()
		if err := decoder.Init(strings.NewReader(scenario.input)); err != nil {
			t.Fatal(err)
		}
		_, err := decoder.Decode()
		if scenario.line == 0 {
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("expected an error on line %d", scenario.line)
		}
		test.AssertResult(t, fmt.Sprintf(hclLimitError, scenario.line, 150_000), err.Error())
	}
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
		{"1" + strings.Repeat(" + 1", 9000), ScalarNode, "9001", 0},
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

func TestHclDecoderKeepsTypesOfKeys(t *testing.T) {
	for _, scenario := range []struct{ key, value, tag string }{
		{`(1)`, "1", "!!int"},
		{`(1 + 1)`, "2", "!!int"},
		{`(-1.5)`, "-1.5", "!!float"},
		{`(1 > 2)`, "false", "!!bool"},
		{`"${1}"`, "1", "!!int"},
		{`"1"`, "1", "!!str"},
		{`a`, "a", "!!str"},
		{`(var.a)`, "(var.a)", "!!str"},
		{`var.a`, "var.a", "!!str"},
	} {
		node, err := getHclExpressionNode("{" + scenario.key + " = 1}")
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResult(t, scenario.value, node.Content[0].Value)
		test.AssertResult(t, scenario.tag, node.Content[0].Tag)
	}
}

func TestHclDecoderNumberLength(t *testing.T) {
	previous := ConfiguredHclPreferences
	defer func() { ConfiguredHclPreferences = previous }()

	const expression = "1e10001"
	digits := strings.Repeat("7", 1100)
	for _, scenario := range []struct {
		expression string
		limit      int
		expected   string
		tag        string
	}{
		{"12345678901234567890", 0, "12345678901234567890", "!!int"},
		{"1e30", 0, "1" + strings.Repeat("0", 30), "!!int"},
		{"1e500000000", 0, "1e500000000", "!!float"},
		{"1e-500000000", 0, "1e-500000000", "!!float"},
		{"-1e10001", 0, "-1e10001", "!!float"},
		{"- 1e-10001", 0, "-1e-10001", "!!float"},
		{digits, 0, digits, "!!int"},
		{"- " + digits, 0, "-" + digits, "!!int"},
		{digits + ".5", 0, digits + ".5", "!!float"},
		{"2" + strings.Repeat(" * 2", 9999), 0, new(big.Int).Lsh(big.NewInt(1), 10_000).String(), "!!int"},
		{"1 + 2", math.MaxInt, "3", "!!int"},
		{expression, 0, "1e10001", "!!float"},
	} {
		ConfiguredHclPreferences.MaxEvaluationSize = scenario.limit
		node, err := getHclExpressionNode(scenario.expression)
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResult(t, scenario.expected, node.Value)
		test.AssertResult(t, scenario.tag, node.Tag)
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
