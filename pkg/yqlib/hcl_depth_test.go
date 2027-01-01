//go:build !yq_nohcl

package yqlib

import (
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

func setHclMaxDepthForTest(t *testing.T, maxDepth int) {
	previous := ConfiguredSecurityPreferences
	t.Cleanup(func() { ConfiguredSecurityPreferences = previous })
	ConfiguredSecurityPreferences.MaxNestingDepth = maxDepth
}

func TestHclDepth(t *testing.T) {
	const limit = 20
	setHclMaxDepthForTest(t, limit)
	nested := func(prefix string, open string, middle string, end string) func(int) string {
		return func(depth int) string {
			return prefix + strings.Repeat(open, depth) + middle + strings.Repeat(end, depth) + "\n"
		}
	}
	for name, source := range map[string]func(int) string{
		"tuples":             nested("a = ", "[", "", "]"),
		"objects":            nested("a = ", "{b = ", "1", "}"),
		"blocks":             nested("", "a {\n", "", "}\n"),
		"parentheses":        nested("a = ", "(", "1", ")"),
		"calls":              nested("a = ", "f(", "", ")"),
		"interpolations":     nested("a = ", "\"${", "1", "}\""),
		"not":                nested("a = ", "!", "true", ""),
		"not over lines":     nested("a = [", "!\n", "true]", ""),
		"minus":              nested("a = ", "-", "1", ""),
		"conditionals":       nested("a = ", "b ? c : ", "1", ""),
		"sums":               nested("a = ", "b + ", "1", ""),
		"indexes":            nested("a = b", "[c]", "", ""),
		"splats":             nested("a = b", "[*]", "", ""),
		"indexes over lines": nested("a = (b", "\n[c]", ")", ""),
		"splats over lines":  nested("a = (b", "\n[*]", ")", ""),
		"commented indexes":  nested("a = b", "/**/[c]", "", ""),
		"labels":             nested("a ", "\"b\" ", "{}", ""),
		"unquoted labels":    nested("a ", "b ", "{}", ""),
		"unmatched brackets": nested("", "a {\nx = ]\n", "", "}\n"),
		"unmatched parens":   nested("", "a {\nx )\n", "", "}\n"),
		"template if":        nested("a = \"", "%{if b}", "x%{endif}\"", ""),
		"object for clause":  nested("a = {for k, v in b : k => ", "!\n", "v}", ""),
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkHclDepth([]byte(source(limit+1)), false); err == nil {
				t.Errorf("expected an error for %v levels", limit+1)
			}
			// some of these are inside another level
			if err := checkHclDepth([]byte(source(limit-3)), false); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestHclDepthIgnoresWidth(t *testing.T) {
	setHclMaxDepthForTest(t, 6)
	for name, source := range map[string]string{
		"attributes":              strings.Repeat("a = -1 + 2\n", 50),
		"commented lines":         strings.Repeat("a = -1 # - [ (\n", 50),
		"blocks":                  strings.Repeat("a \"b\" {\n  c = !d[0]\n}\n", 50),
		"tuple items":             "a = [" + strings.Repeat("-1, b[0] ? 1 : 2,\n", 50) + "]\n",
		"object items":            "a = {\n" + strings.Repeat("b = -c[0]\n", 50) + "}\n",
		"interpolations":          "a = \"" + strings.Repeat("${-b} - [", 50) + "\"\n",
		"heredoc text":            "a = <<EOT\n" + strings.Repeat("- ! [ ( {\n", 50) + "EOT\n",
		"template directives":     "a = <<EOT\n" + strings.Repeat("%{ if b ~}\nx\n%{ endif ~}\n", 50) + "EOT\n",
		"block starting with for": "a {\nfor = 1\n" + strings.Repeat("b = -c[0]\n", 50) + "}\n",
		"empty blocks":            strings.Repeat("a \"b\" \"c\" {}\n", 50),
		"attribute access":        "a = b" + strings.Repeat(".c", 50) + "\n",
		"unmatched brackets":      strings.Repeat("]", 50) + "\n",
	} {
		if err := checkHclDepth([]byte(source), false); err != nil {
			t.Errorf("%v: unexpected error: %v", name, err)
		}
	}
}

func TestHclDepthLimitWhenEncodingExpressions(t *testing.T) {
	setHclMaxDepthForTest(t, 3)
	prefs := NewDefaultHclPreferences()
	prefs.SecurityAllowUnquotedExpressions = true
	result, err := processFormatScenario(formatScenario{input: "a: \"f([1])\"\nb: 'g([[[1]]])'\nc: 'g([[1]])'\n"}, NewYamlDecoder(ConfiguredYamlPreferences), NewHclEncoder(prefs))
	test.AssertResult(t, nil, err)
	test.AssertResult(t, true, strings.Contains(result, "\"g([[[1]]])\""))
	_, err = hclExpressionTokens("g([[[1]]])", false, false)
	if err == nil || !strings.HasPrefix(err.Error(), "HCL nesting exceeds the limit of 3 levels") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestHclDecodingIsNotQuadraticInDepth(t *testing.T) {
	allocations := func(depth int) float64 {
		input := "a = " + strings.Repeat("[", depth) + strings.Repeat("]", depth) + "\n"
		return testing.AllocsPerRun(1, func() {
			decoder := NewHclDecoder()
			if err := decoder.Init(strings.NewReader(input)); err != nil {
				t.Fatal(err)
			}
			if _, err := decoder.Decode(); err != nil {
				t.Fatal(err)
			}
		})
	}
	if small, large := allocations(100), allocations(1000); large > small*20 {
		t.Errorf("10 times the depth took %v times the allocations", large/small)
	}
}

func TestHclEditingQuotesDeeplyNestedStrings(t *testing.T) {
	prefs := NewDefaultHclPreferences()
	prefs.EditingHcl = true
	value := strings.Repeat("(", 100000) + "var.a" + strings.Repeat(")", 100000)
	var output strings.Builder
	node := &CandidateNode{Kind: MappingNode}
	node.AddKeyValueChild(createStringScalarNode("a"), createStringScalarNode(value))
	test.AssertResult(t, nil, NewHclEncoder(prefs).Encode(&output, node))
	test.AssertResult(t, "a = \""+value+"\"\n", output.String())
}
