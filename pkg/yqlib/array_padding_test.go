package yqlib

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

func withArrayPaddingLimit(t *testing.T, limit int) {
	previous := ConfiguredSecurityPreferences
	ConfiguredSecurityPreferences.MaxArrayPaddingNodes = limit
	ConfiguredSecurityPreferences.MaxArrayPaddingNodesSet = true
	t.Cleanup(func() { ConfiguredSecurityPreferences = previous })
}

func arrayPaddingError(index int, padding int, scope string, limit int) string {
	limitName := "limit"
	if scope != "" {
		limitName = "total limit"
	}
	return fmt.Sprintf("cannot create array index %d: it requires %d padding elements%s, exceeding the %s of %d; use --max-array-padding-nodes=-1 to disable the limit (unsafe for untrusted input)", index, padding, scope, limitName, limit)
}

func assertErrorMessage(t *testing.T, expected string, err error, context string) {
	t.Helper()
	actual := ""
	if err != nil {
		actual = err.Error()
	}
	test.AssertResultWithContext(t, expected, actual, context)
}

func TestArrayPaddingDefaultLimit(t *testing.T) {
	atLimit := &CandidateNode{Kind: SequenceNode}
	indices := []*CandidateNode{createScalarNode(100000, "100000")}
	_, err := traverseArrayWithIndices(Context{}, atLimit, indices, traversePreferences{})
	assertErrorMessage(t, "", err, "at limit")
	test.AssertResult(t, 100001, len(atLimit.Content))

	overLimit := &CandidateNode{Kind: SequenceNode}
	indices = []*CandidateNode{createScalarNode(100001, "100001")}
	_, err = traverseArrayWithIndices(Context{}, overLimit, indices, traversePreferences{})
	assertErrorMessage(t, arrayPaddingError(100001, 100001, "", 100000), err, "over limit")
	test.AssertResult(t, 0, len(overLimit.Content))
}

func TestArrayPaddingLimitExpressions(t *testing.T) {
	withArrayPaddingLimit(t, 3)
	for _, scenario := range []struct {
		document   string
		expression string
		err        string
	}{
		{"a: []", ".a[3]", ""},
		{"a: []", ".a[4]", ""},
		{"a: []", ".a.4", ""},
		{"a: []", ".a[4]?", ""},
		{"a: []", ".a[4], .a", arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".a[4]? | parent", arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".a.4 = 1", arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".a[4] |= 1", arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".a[4] += 1", arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".a[4] style = \"double\"", arrayPaddingError(4, 4, "", 3)},
		{"a: []", "with(.a[4]; . = 1)", arrayPaddingError(4, 4, "", 3)},
		{"a: []", "del(.a[4])", arrayPaddingError(4, 4, "", 3)},
		{"a: []", "[.a[4] = 1] | length", arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".a[4] | . = 1", arrayPaddingError(4, 4, "", 3)},
		{"a: []", "select(.a[4] == null)", arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".a[4] = 1", arrayPaddingError(4, 4, "", 3)},
		{"a: []", `setpath(["a", 4]; 1)`, arrayPaddingError(4, 4, "", 3)},
		{"a: []", ".b = .a[4]", arrayPaddingError(4, 4, "", 3)},
		{"{a: [], i: 4}", ".i as $i | .a[$i]", ""},
		{"{a: [], i: 4}", ".i as $i | .a[$i] = 1", arrayPaddingError(4, 4, "", 3)},
		{"a: [1, 2, 3, 4, 5, 6]", ".a[6] = 7", ""},
		{"a: [1, 2, 3, 4, 5, 6]", ".a[-1]", ""},
		{"{a: [], b: []}", ".a[3] = 1 | .b[3] = 1", ""},
		{"a: []", fmt.Sprintf(".a[%d]", math.MaxInt), ""},
		{"a: []", fmt.Sprintf(".a[%d] = 1", math.MaxInt), arrayPaddingError(math.MaxInt, math.MaxInt, "", 3)},
	} {
		t.Run(scenario.expression, func(t *testing.T) {
			_, err := NewStringEvaluator().Evaluate(scenario.expression, scenario.document, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
			assertErrorMessage(t, scenario.err, err, scenario.expression)
		})
	}
}

func TestArrayPaddingLimitSettings(t *testing.T) {
	withArrayPaddingLimit(t, 0)
	assertErrorMessage(t, "", checkArrayPadding(Context{}, 5, 5), "append with zero limit")
	assertErrorMessage(t, arrayPaddingError(1, 1, "", 0), checkArrayPadding(Context{}, 1, 0), "padding with zero limit")

	ConfiguredSecurityPreferences.MaxArrayPaddingNodes = -1
	assertErrorMessage(t, "", checkArrayPadding(Context{arrayPadding: newDecodingArrayPaddingBudget()}, math.MaxInt, 0), "disabled")

	ConfiguredSecurityPreferences.MaxArrayPaddingNodes = -2
	assertErrorMessage(t, "array padding limit must be -1 or greater", checkArrayPadding(Context{}, 1, 0), "invalid")

	// library users may replace the preferences without knowing about this limit
	ConfiguredSecurityPreferences = SecurityPreferences{}
	test.AssertResult(t, DefaultMaxArrayPaddingNodes, ConfiguredSecurityPreferences.EffectiveMaxArrayPaddingNodes())
}

type arrayPaddingDecodeScenario struct {
	description string
	input       string
	expected    string
	err         string
}

func testArrayPaddingDecodeScenarios(t *testing.T, decoder Decoder, scenarios []arrayPaddingDecodeScenario) {
	t.Helper()
	// the decoder is shared to check that each file gets its own allowance
	for _, s := range scenarios {
		t.Run(s.description, func(t *testing.T) {
			if err := decoder.Init(strings.NewReader(s.input)); err != nil {
				t.Fatal(err)
			}
			node, err := decoder.Decode()
			assertErrorMessage(t, s.err, err, s.description)
			if err != nil {
				return
			}
			var output strings.Builder
			if err := NewYamlEncoder(ConfiguredYamlPreferences).Encode(&output, node); err != nil {
				t.Fatal(err)
			}
			test.AssertResultWithContext(t, s.expected, output.String(), s.description)
		})
	}
}

func TestArrayPaddingLimitProperties(t *testing.T) {
	previousPreferences := ConfiguredPropertiesPreferences
	defer func() { ConfiguredPropertiesPreferences = previousPreferences }()
	ConfiguredPropertiesPreferences.UseArrayBrackets = true
	decoder := NewPropertiesDecoder()
	if decoder == nil {
		t.Skip("no support for properties input")
	}
	withArrayPaddingLimit(t, 3)

	testArrayPaddingDecodeScenarios(t, decoder, []arrayPaddingDecodeScenario{
		{"at limit", "a.3=x\n", "a:\n  - null\n  - null\n  - null\n  - x\n", ""},
		{"over limit", "a.4=x\n", "", arrayPaddingError(4, 4, "", 3)},
		{"brackets", "a[4]=x\n", "", arrayPaddingError(4, 4, "", 3)},
		{"with comment", "# hi\na.4=x\n", "", arrayPaddingError(4, 4, "", 3)},
		{"comment does not count twice", "# hi\na.2=x\n", "a:\n  - null\n  - null\n  # hi\n  - x\n", ""},
		{"many keys at total limit", "a.3=x\nb.3=x\n", "a:\n  - null\n  - null\n  - null\n  - x\nb:\n  - null\n  - null\n  - null\n  - x\n", ""},
		{"many keys", "a.2=x\nb.2=x\nc.3=x\n", "", arrayPaddingError(3, 3, " on top of the 4 already added", 6)},
		{"nested", "a.2.2.3=x\n", "", arrayPaddingError(3, 3, " on top of the 4 already added", 6)},
		{"dense", "a.0=1\na.1=1\na.2=1\na.3=1\na.4=1\na.5=1\n", "a:\n  - \"1\"\n  - \"1\"\n  - \"1\"\n  - \"1\"\n  - \"1\"\n  - \"1\"\n", ""},
	})
}

func TestPropertiesSkipsInvalidIndexWithComment(t *testing.T) {
	decoder := NewPropertiesDecoder()
	if decoder == nil {
		t.Skip("no support for properties input")
	}
	testArrayPaddingDecodeScenarios(t, decoder, []arrayPaddingDecodeScenario{
		{"negative index", "a.-5=x\nb=1\n", "", "index [-5] out of range, array size is 0"},
		{"negative index with comment", "# hi\na.-5=x\nb=1\n", "a: []\nb: \"1\"\n", ""},
		{"map key on array with comment", "a.0=x\n# hi\na.foo=y\nb=1\n", "a:\n  - x\nb: \"1\"\n", ""},
	})
}

func TestArrayPaddingLimitToml(t *testing.T) {
	decoder := NewTomlDecoder()
	if decoder == nil {
		t.Skip("no support for TOML input")
	}
	withArrayPaddingLimit(t, 3)

	testArrayPaddingDecodeScenarios(t, decoder, []arrayPaddingDecodeScenario{
		{"at limit", "a = [1]\na.4 = 2\n", "a:\n  - 1\n  - null\n  - null\n  - null\n  - 2\n", ""},
		{"over limit", "a = [1]\na.5 = 2\n", "", arrayPaddingError(5, 4, "", 3)},
		{"many arrays", "a = [1]\na.3 = 2\nb = [1]\nb.3 = 2\n", "", arrayPaddingError(3, 2, " on top of the 2 already added", 3)},
		{"across tables", "[x]\na = [1]\na.3 = 2\n[y]\na = [1]\na.3 = 2\n", "", arrayPaddingError(3, 2, " on top of the 2 already added", 3)},
		{"numeric map key", "a.1000000 = 1\n", "a:\n  \"1000000\": 1\n", ""},
		{"array tables", strings.Repeat("[[a]]\nx = 1\n", 6), "a:\n" + strings.Repeat("  - x: 1\n", 6), ""},
	})
}

func TestArrayPaddingLimitAcrossEvaluation(t *testing.T) {
	withArrayPaddingLimit(t, 3)
	arrays := func(count int) string {
		return "[" + strings.TrimSuffix(strings.Repeat("[], ", count), ", ") + "]"
	}
	for _, scenario := range []struct {
		description string
		document    string
		expression  string
		err         string
	}{
		{"many arrays at total limit", arrays(10), "(.[] | .[3]) = 1", ""},
		{"many arrays over total limit", arrays(11), "(.[] | .[3]) = 1", arrayPaddingError(3, 3, " on top of the 30 already added", 30)},
		{"many small gaps over total limit", arrays(31), "(.[] | .[1]) = 1", arrayPaddingError(1, 1, " on top of the 30 already added", 30)},
		{"growing one array", "{a: [], i: [3, 7, 11, 15, 19, 23, 27, 31, 35, 39, 43]}", ".i[] as $i | .a[$i] = 1", arrayPaddingError(43, 3, " on top of the 30 already added", 30)},
		{"total is per document", arrays(10) + "\n---\n" + arrays(10) + "\n", "(.[] | .[3]) = 1", ""},
		{"visible reads at total limit", arrays(10), ".[] | select(.[3] == null)", ""},
		{"visible reads over total limit", arrays(11), ".[] | select(.[3] == null)", arrayPaddingError(3, 3, " on top of the 30 already added", 30)},
		{"visible reads growing one array", "{a: [], i: [3, 7, 11]}", "(.i[] as $i | .a[$i]), .a", ""},
		{"reading many arrays", arrays(100), ".[] | .[3]", ""},
		{"reading ever further", "{a: [], i: [3, 7, 11, 15, 19, 23, 27, 31, 35, 39, 43, 1000]}", ".i[] as $i | .a[$i]", ""},
	} {
		t.Run(scenario.description, func(t *testing.T) {
			_, err := NewStringEvaluator().Evaluate(scenario.expression, scenario.document, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
			assertErrorMessage(t, scenario.err, err, scenario.description)
		})
	}
}

func TestArrayPaddingLimitSplitExpression(t *testing.T) {
	withArrayPaddingLimit(t, 1)
	InitExpressionParser()
	expression, err := ExpressionParser.ParseExpression(".[] | .[1]")
	if err != nil {
		t.Fatal(err)
	}
	array := &CandidateNode{Kind: SequenceNode, Tag: "!!seq"}
	for i := 0; i < 11; i++ {
		array.AddChild(&CandidateNode{Kind: SequenceNode, Tag: "!!seq"})
	}
	_, err = NewMultiPrinterWriter(expression, YamlFormat).GetWriter(array)
	assertErrorMessage(t, arrayPaddingError(1, 1, " on top of the 10 already added", 10), err, "split expression")
}

func TestArrayPaddingTotalLimitOverflow(t *testing.T) {
	test.AssertResult(t, math.MaxInt, newEvaluationArrayPaddingBudget().totalLimit(math.MaxInt))
}

func TestArrayPaddingLimitAcrossEmbeddedDecoding(t *testing.T) {
	withArrayPaddingLimit(t, 3)
	t.Chdir(t.TempDir()) // files can only be loaded from within the working directory
	propsFile := "sample.properties"
	if err := os.WriteFile(propsFile, []byte("a.2=x\n"), 0600); err != nil {
		t.Fatal(err)
	}
	hasProperties := NewPropertiesDecoder() != nil
	expectedError := arrayPaddingError(2, 2, " on top of the 6 already added", 6)
	for _, scenario := range []struct {
		description string
		supported   bool
		document    string
		expression  string
		err         string
	}{
		{"one from_props", hasProperties, "[a.2=x]", ".[] |= from_props", ""},
		{"from_props at total limit", hasProperties, "[a.2=x, a.2=x, a.2=x]", ".[] |= from_props", ""},
		{"many from_props", hasProperties, "[a.2=x, a.2=x, a.2=x, a.2=x]", ".[] |= from_props", expectedError},
		{"one load_props", hasProperties, "[1]", fmt.Sprintf(".[] |= load_props(%q)", propsFile), ""},
		{"many load_props", hasProperties, "[1, 2, 3, 4]", fmt.Sprintf(".[] |= load_props(%q)", propsFile), "failed to load " + propsFile + ": bad file '" + propsFile + "': " + expectedError},
		{"load_props per document", hasProperties, "1\n---\n2\n", fmt.Sprintf("load_props(%q)", propsFile), ""},
	} {
		t.Run(scenario.description, func(t *testing.T) {
			if !scenario.supported {
				t.Skip("format not supported")
			}
			_, err := NewStringEvaluator().Evaluate(scenario.expression, scenario.document, NewYamlEncoder(ConfiguredYamlPreferences), NewYamlDecoder(ConfiguredYamlPreferences))
			assertErrorMessage(t, scenario.err, err, scenario.description)
		})
	}
}
