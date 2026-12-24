package yqlib

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

// b and c expand to 3 nodes and 2 bytes each
const aliasTotalDocument = "a: &a [x, y]\nb: *a\nc: *a\n"

const aliasTotalMergeDocument = "a: &a {x: y}\nb:\n  !!merge <<: *a\nc:\n  !!merge <<: *a\n"

func withAliasExpansionLimits(t *testing.T, nodes int, scalarBytes int) {
	previous := ConfiguredSecurityPreferences
	ConfiguredSecurityPreferences.MaxAliasExpansionNodes = nodes
	ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
	ConfiguredSecurityPreferences.MaxExpansionBytes = scalarBytes
	ConfiguredSecurityPreferences.MaxExpansionBytesSet = true
	t.Cleanup(func() { ConfiguredSecurityPreferences = previous })
}

func aliasNodesError(limit int) string {
	return fmt.Sprintf("YAML alias expansion exceeds limit of %d nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)", limit)
}

func aliasBytesError(limit int) string {
	return fmt.Sprintf("YAML alias expansion exceeds estimated scalar data limit of %d bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)", limit)
}

func evaluateYamlString(expression string, document string, encoder Encoder) (string, error) {
	return NewStringEvaluator().Evaluate(expression, document, encoder, NewYamlDecoder(ConfiguredYamlPreferences))
}

func TestAliasExpansionTotalAcrossRoutes(t *testing.T) {
	hasJSON := NewJSONEncoder(ConfiguredJSONPreferences) != nil
	hasProperties := NewPropertiesEncoder(ConfiguredPropertiesPreferences) != nil
	for _, scenario := range []struct {
		expression string
		supported  bool
	}{
		{"explode(.[])", true},
		{"explode(.b, .c)", true},
		{".[] | explode(.)", true},
		{".[] |= explode(.)", true},
		{"explode(.b) | explode(.c)", true},
		{"(.b | explode(.)), (.c | explode(.))", true},
		{"with(.[]; explode(.))", true},
		{"map_values(explode(.))", true},
		{"[.[]] | map(explode(.))", true},
		{"with_entries(explode(.value))", true},
		{".[] as $item | $item | explode(.)", true},
		{".[] as $item ireduce ([]; . + [$item | explode(.)])", true},
		{"[.[] | select(explode(.))]", true},
		{`eval("explode(.[])")`, true},
		{".[] | to_json", hasJSON},
		{"[.[] | @json]", hasJSON},
		{"explode(.b) | .c | to_json", hasJSON},
		{".[] | to_props", hasProperties},
	} {
		t.Run(scenario.expression, func(t *testing.T) {
			if !scenario.supported {
				t.Skip("format not supported")
			}
			for _, limit := range []struct {
				nodes int
				err   string
			}{{6, ""}, {5, aliasNodesError(5)}} {
				withAliasExpansionLimits(t, limit.nodes, -1)
				_, err := evaluateYamlString(scenario.expression, aliasTotalDocument, NewYamlEncoder(ConfiguredYamlPreferences))
				assertErrorMessage(t, limit.err, err, fmt.Sprintf("limit of %d", limit.nodes))
			}
		})
	}
}

func TestAliasExpansionTotalScalarBytes(t *testing.T) {
	withAliasExpansionLimits(t, DefaultMaxAliasExpansionNodes, 4)
	result, err := evaluateYamlString("explode(.[])", aliasTotalDocument, NewYamlEncoder(ConfiguredYamlPreferences))
	assertErrorMessage(t, "", err, "at limit")
	test.AssertResult(t, "a: [x, y]\nb: [x, y]\nc: [x, y]\n", result)

	withAliasExpansionLimits(t, DefaultMaxAliasExpansionNodes, 3)
	_, err = evaluateYamlString("explode(.[])", aliasTotalDocument, NewYamlEncoder(ConfiguredYamlPreferences))
	assertErrorMessage(t, aliasBytesError(3), err, "over limit")
}

func TestAliasExpansionLimitsAreIndependent(t *testing.T) {
	const cycle = "a: &a [*a]\n"
	for _, scenario := range []struct {
		description string
		nodes       int
		scalarBytes int
		err         string
	}{
		{"only node limit disabled, over byte limit", -1, 3, aliasBytesError(3)},
		{"only node limit disabled, at byte limit", -1, 4, ""},
		{"only byte limit disabled, over node limit", 5, -1, aliasNodesError(5)},
		{"only byte limit disabled, at node limit", 6, -1, ""},
		{"both limits disabled", -1, -1, ""},
	} {
		t.Run(scenario.description, func(t *testing.T) {
			withAliasExpansionLimits(t, scenario.nodes, scenario.scalarBytes)
			for _, expression := range []string{"explode(.[])", ".[] | explode(.)", "with(.[]; explode(.))"} {
				_, err := evaluateYamlString(expression, aliasTotalDocument, NewYamlEncoder(ConfiguredYamlPreferences))
				assertErrorMessage(t, scenario.err, err, expression)
			}
			_, err := evaluateYamlString("explode(.)", cycle, NewYamlEncoder(ConfiguredYamlPreferences))
			assertErrorMessage(t, "cannot expand cyclic YAML alias", err, "cycle")
		})
	}
}

func TestAliasExpansionTotalScalarBytesOnlyCountsAliases(t *testing.T) {
	withAliasExpansionLimits(t, DefaultMaxAliasExpansionNodes, 20)
	document := "- &a x\n" + strings.Repeat("- [0123456789, *a]\n", 20)
	_, err := evaluateYamlString("explode(.[])", document, NewYamlEncoder(ConfiguredYamlPreferences))
	assertErrorMessage(t, "", err, "scalars outside of aliases")
}

func TestAliasExpansionTotalOverflow(t *testing.T) {
	bomb := &CandidateNode{Kind: ScalarNode, Value: "x"}
	for i := 0; i < 70; i++ {
		bomb = &CandidateNode{Kind: SequenceNode, Content: []*CandidateNode{
			{Kind: AliasNode, Alias: bomb},
			{Kind: AliasNode, Alias: bomb},
		}}
	}
	small := &CandidateNode{Kind: AliasNode, Alias: &CandidateNode{Kind: ScalarNode, Value: "x"}}
	for _, scenario := range []struct {
		nodes       int
		scalarBytes int
		err         string
	}{
		{DefaultMaxAliasExpansionNodes, -1, aliasNodesError(DefaultMaxAliasExpansionNodes)},
		{math.MaxInt, -1, aliasNodesError(math.MaxInt)},
		{math.MaxInt, DefaultMaxExpansionBytes, aliasNodesError(math.MaxInt)},
		{-1, DefaultMaxExpansionBytes, aliasBytesError(DefaultMaxExpansionBytes)},
		{-1, math.MaxInt, aliasBytesError(math.MaxInt)},
		{-1, -1, ""},
	} {
		withAliasExpansionLimits(t, scenario.nodes, scenario.scalarBytes)
		budget := &aliasExpansionBudget{}
		assertErrorMessage(t, "", budget.spend(small, map[*CandidateNode]bool{}), "small alias")
		assertErrorMessage(t, scenario.err, budget.spend(&CandidateNode{Kind: AliasNode, Alias: bomb}, map[*CandidateNode]bool{}), "alias bomb after a small alias")
		assertErrorMessage(t, "", budget.spend(small, map[*CandidateNode]bool{}), "rejected nodes are not counted")
	}
}

func TestAliasExpansionLimitsIgnoreOrdinaryData(t *testing.T) {
	document := "small: &small {key: x}\n" +
		"alias: *small\n" +
		"plain: [" + strings.TrimSuffix(strings.Repeat("abcdefghij, ", 1000), ", ") + "]\n"
	jsonPrefs := ConfiguredJSONPreferences.Copy()
	jsonPrefs.Indent = 0
	for _, format := range []struct {
		name       string
		encoder    Encoder
		expression string
	}{
		{"explode", NewYamlEncoder(ConfiguredYamlPreferences), "explode(.)"},
		{"json", NewJSONEncoder(jsonPrefs), "."},
	} {
		t.Run(format.name, func(t *testing.T) {
			if format.encoder == nil {
				t.Skip("format not supported")
			}
			// the alias creates a map, a key and a value, with 4 bytes of data
			for _, limits := range []struct {
				nodes       int
				scalarBytes int
				err         string
			}{
				{3, 4, ""},
				{2, 4, aliasNodesError(2)},
				{3, 3, aliasBytesError(3)},
			} {
				withAliasExpansionLimits(t, limits.nodes, limits.scalarBytes)
				result, err := evaluateYamlString(format.expression, document, format.encoder)
				assertErrorMessage(t, limits.err, err, fmt.Sprintf("%d nodes, %d bytes", limits.nodes, limits.scalarBytes))
				if limits.err == "" {
					test.AssertResult(t, 1000, strings.Count(result, "abcdefghij"))
				}
			}
		})
	}
}

func TestAliasExpansionTotalMergeKeys(t *testing.T) {
	previous := ConfiguredYamlPreferences.FixMergeAnchorToSpec
	defer func() { ConfiguredYamlPreferences.FixMergeAnchorToSpec = previous }()
	for _, fixMergeAnchorToSpec := range []bool{false, true} {
		ConfiguredYamlPreferences.FixMergeAnchorToSpec = fixMergeAnchorToSpec
		context := fmt.Sprintf("fixed: %v", fixMergeAnchorToSpec)

		withAliasExpansionLimits(t, 6, -1)
		result, err := evaluateYamlString("explode(.[])", aliasTotalMergeDocument, NewYamlEncoder(ConfiguredYamlPreferences))
		assertErrorMessage(t, "", err, context)
		test.AssertResultWithContext(t, "a: {x: y}\nb:\n  x: y\nc:\n  x: y\n", result, context)

		withAliasExpansionLimits(t, 5, -1)
		_, err = evaluateYamlString("explode(.[])", aliasTotalMergeDocument, NewYamlEncoder(ConfiguredYamlPreferences))
		assertErrorMessage(t, aliasNodesError(5), err, context)
	}
}

func TestAliasExpansionTotalWhenPrinting(t *testing.T) {
	for _, format := range []struct {
		name    string
		encoder Encoder
	}{
		{"json", NewJSONEncoder(ConfiguredJSONPreferences)},
		{"properties", NewPropertiesEncoder(ConfiguredPropertiesPreferences)},
		{"shell variables", NewShellVariablesEncoder()},
		{"kyaml", NewKYamlEncoder(ConfiguredKYamlPreferences)},
	} {
		t.Run(format.name, func(t *testing.T) {
			if format.encoder == nil {
				t.Skip("format not supported")
			}
			withAliasExpansionLimits(t, 6, -1)
			_, err := evaluateYamlString(".[]", aliasTotalDocument, format.encoder)
			assertErrorMessage(t, "", err, "at limit")
			withAliasExpansionLimits(t, 5, -1)
			result, err := evaluateYamlString(".[]", aliasTotalDocument, format.encoder)
			assertErrorMessage(t, aliasNodesError(5), err, "over limit")
			test.AssertResult(t, "", result)
		})
	}
}

func TestAliasExpansionTotalSplitExpression(t *testing.T) {
	InitExpressionParser()
	nameExpression, err := ExpressionParser.ParseExpression(`explode(.) | "file" + $index`)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for name, newPrinter := range map[string]func(PrinterWriter) Printer{
		"results": func(writer PrinterWriter) Printer {
			return NewPrinter(NewYamlEncoder(ConfiguredYamlPreferences), writer)
		},
		"node info": NewNodeInfoPrinter,
	} {
		t.Run(name, func(t *testing.T) {
			evaluate := func(documents int) error {
				input := strings.Repeat("---\n"+aliasTotalDocument, documents)
				node, err := ExpressionParser.ParseExpression(".[]")
				if err != nil {
					t.Fatal(err)
				}
				_, err = NewStreamEvaluator().Evaluate("", strings.NewReader(input), node, newPrinter(NewMultiPrinterWriter(nameExpression, YamlFormat)), NewYamlDecoder(ConfiguredYamlPreferences))
				return err
			}
			withAliasExpansionLimits(t, 6, -1)
			assertErrorMessage(t, "", evaluate(5), "at limit for each document")
			withAliasExpansionLimits(t, 5, -1)
			assertErrorMessage(t, aliasNodesError(5), evaluate(1), "over limit")
		})
	}
}

func TestAliasExpansionExpandedFlatAliasesAreNotCountedAgain(t *testing.T) {
	withAliasExpansionLimits(t, 6, 4)
	expression := "explode(.[]) | explode(.) | explode(..) | .[] |= explode(.) | with(.[]; explode(.))"
	result, err := evaluateYamlString(expression, "a: &a [x, y]\nb: *a\nc: *a\n", NewYamlEncoder(ConfiguredYamlPreferences))
	assertErrorMessage(t, "", err, expression)
	test.AssertResult(t, "a: [x, y]\nb: [x, y]\nc: [x, y]\n", result)
}

func TestAliasExpansionOverlappingMatchesCountOnce(t *testing.T) {
	const nested = "a: &a [x, y]\nb: &b [*a, *a]\nc: &c [*b, *b]\nd: *c\n"
	const merges = "a: &a {x: 1, y: 2}\nb: {!!merge <<: *a}\nc: {!!merge <<: [*a, *a], z: *a}\n"
	for _, scenario := range []struct {
		document   string
		expression string
		nodes      int
	}{
		{nested, "explode(.)", 35},
		{nested, "explode(..)", 35},
		{nested, "explode(., .)", 35},
		{nested, "explode(..) | explode(.[]) | explode(.)", 35},
		{merges, "explode(.)", 20},
		{merges, "explode(..)", 20},
	} {
		t.Run(scenario.expression, func(t *testing.T) {
			withAliasExpansionLimits(t, scenario.nodes, -1)
			_, err := evaluateYamlString(scenario.expression, scenario.document, NewYamlEncoder(ConfiguredYamlPreferences))
			assertErrorMessage(t, "", err, "at limit")
			withAliasExpansionLimits(t, scenario.nodes-1, -1)
			_, err = evaluateYamlString(scenario.expression, scenario.document, NewYamlEncoder(ConfiguredYamlPreferences))
			assertErrorMessage(t, aliasNodesError(scenario.nodes-1), err, "over limit")
		})
	}
}

func TestAliasExpansionCountsAliasesChangedByExpressions(t *testing.T) {
	const document = "s: &s [x]\nz: &z [1, 2, 3, 4, 5, 6, 7, 8, 9]\nq: &q [*s]\nd: *q\nlist: [*s, *z]\nsame: [*z, *z, *z]\n"
	hasJSON := NewJSONEncoder(ConfiguredJSONPreferences) != nil
	for _, scenario := range []struct {
		expression string
		supported  bool
		limit      int
	}{
		{`.list[] as $i ireduce ({"t": null, "o": ""}; .t = $i | .o = (.t | to_json(0)))`, hasJSON, 9},
		{".t = .list[0] | explode(.t) | .t = .list[1] | explode(.t)", true, 9},
		{"explode(.d) | .s = .z | explode(.d)", true, 9},
		{`.same[] as $i ireduce ({"t": null, "o": ""}; .t = $i | .o += (.t | to_json(0)))`, hasJSON, 20},
	} {
		t.Run(scenario.expression, func(t *testing.T) {
			if !scenario.supported {
				t.Skip("format not supported")
			}
			withAliasExpansionLimits(t, scenario.limit, -1)
			_, err := evaluateYamlString(scenario.expression, document, NewYamlEncoder(ConfiguredYamlPreferences))
			assertErrorMessage(t, aliasNodesError(scenario.limit), err, scenario.expression)
		})
	}
}

func TestAliasExpansionTotalIsPerDocument(t *testing.T) {
	withAliasExpansionLimits(t, 6, 4)
	const count = 500
	documents := strings.TrimSuffix(strings.Repeat(aliasTotalDocument+"---\n", count), "---\n")
	expected := strings.TrimSuffix(strings.Repeat("a: [x, y]\nb: [x, y]\nc: [x, y]\n---\n", count), "---\n")
	result, err := evaluateYamlString("explode(.[])", documents, NewYamlEncoder(ConfiguredYamlPreferences))
	assertErrorMessage(t, "", err, "evaluated separately")
	test.AssertResult(t, expected, result)

	withAliasExpansionLimits(t, 6, -1)
	// everything is in memory at the same time, so it all counts towards one total
	twoDocuments := aliasTotalDocument + "---\n" + aliasTotalDocument
	for _, expression := range []string{"explode(.)", "explode(.[])", ".[] | explode(.)"} {
		_, err = NewStringEvaluator().EvaluateAll(expression, twoDocuments, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
		assertErrorMessage(t, aliasNodesError(6), err, "evaluated together: "+expression)
	}
}

func TestAliasExpansionTotalWithReusedEvaluators(t *testing.T) {
	withAliasExpansionLimits(t, 6, 100)
	InitExpressionParser()
	node, err := ExpressionParser.ParseExpression("explode(.[])")
	if err != nil {
		t.Fatal(err)
	}
	encoder := NewJSONEncoder(ConfiguredJSONPreferences)
	if encoder == nil {
		encoder = NewYamlEncoder(ConfiguredYamlPreferences)
	}
	streamEvaluator := NewStreamEvaluator()
	allAtOnceEvaluator := NewAllAtOnceEvaluator()
	navigator := NewDataTreeNavigator()
	navigatorContext := Context{}
	var output bytes.Buffer
	printer := NewPrinter(encoder, NewSinglePrinterWriter(&output))
	read := func() *CandidateNode {
		documents, err := ReadDocuments(strings.NewReader(aliasTotalDocument), NewYamlDecoder(ConfiguredYamlPreferences))
		if err != nil {
			t.Fatal(err)
		}
		return documents.Front().Value.(*CandidateNode)
	}

	for i := 0; i < 20; i++ {
		_, err = streamEvaluator.Evaluate("", strings.NewReader(aliasTotalDocument), node, printer, NewYamlDecoder(ConfiguredYamlPreferences))
		assertErrorMessage(t, "", err, "stream evaluator")

		_, err = allAtOnceEvaluator.EvaluateNodes("explode(.[])", read())
		assertErrorMessage(t, "", err, "all at once evaluator")

		navigatorContext.MatchingNodes = read().AsList()
		navigatorContext, err = navigator.GetMatchingNodes(navigatorContext, node)
		assertErrorMessage(t, "", err, "navigator")

		assertErrorMessage(t, "", printer.PrintResults(read().AsList()), "printer")
	}
}
