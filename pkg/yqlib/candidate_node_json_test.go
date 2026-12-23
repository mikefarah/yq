//go:build !yq_nojson

package yqlib

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

func jsonTestScalar(tag string, value string) *CandidateNode {
	return &CandidateNode{Kind: ScalarNode, Tag: tag, Value: value}
}

func jsonTestMap(content ...*CandidateNode) *CandidateNode {
	return &CandidateNode{Kind: MappingNode, Tag: "!!map", Content: content}
}

func jsonTestSequence(content ...*CandidateNode) *CandidateNode {
	return &CandidateNode{Kind: SequenceNode, Tag: "!!seq", Content: content}
}

func encodeJSONForTest(node *CandidateNode, indent int) (string, error) {
	var output bytes.Buffer
	err := NewJSONEncoder(JsonPreferences{Indent: indent}).Encode(&output, node)
	return output.String(), err
}

func TestJSONEncoderExactOutput(t *testing.T) {
	scenarios := []struct {
		description string
		input       string
		compact     string
		indented    string
	}{
		{
			description: "nested and empty collections",
			input:       "a: {b: [1, {c: []}], d: {}}",
			compact:     `{"a":{"b":[1,{"c":[]}],"d":{}}}`,
			indented:    "{\n  \"a\": {\n    \"b\": [\n      1,\n      {\n        \"c\": []\n      }\n    ],\n    \"d\": {}\n  }\n}",
		},
		{
			description: "numbers",
			input:       "[50.00, .5, 1e3, 0x1F, 9223372036854775807, -0.0]",
			compact:     `[50.00,0.5,1e3,31,9223372036854775807,-0.0]`,
			indented:    "[\n  50.00,\n  0.5,\n  1e3,\n  31,\n  9223372036854775807,\n  -0.0\n]",
		},
		{
			description: "strings are not HTML escaped",
			input:       `["<b>&\"\\", "\u2028\u2029", "\n\t\x01"]`,
			compact:     `["<b>&\"\\","\u2028\u2029","\n\t\u0001"]`,
			indented:    "[\n  \"<b>&\\\"\\\\\",\n  \"\\u2028\\u2029\",\n  \"\\n\\t\\u0001\"\n]",
		},
		{
			description: "duplicate, null and non-string keys",
			input:       "{a: 1, a: 2, 3: x, ~: y, true: z}",
			compact:     `{"a":1,"a":2,"3":"x","~":"y","true":"z"}`,
			indented:    "{\n  \"a\": 1,\n  \"a\": 2,\n  \"3\": \"x\",\n  \"~\": \"y\",\n  \"true\": \"z\"\n}",
		},
		{
			description: "custom tags",
			input:       "[!x 3, !x 3.50, !x cat, !x [~]]",
			compact:     `[3,3.50,"cat",[null]]`,
			indented:    "[\n  3,\n  3.50,\n  \"cat\",\n  [\n    null\n  ]\n]",
		},
		{
			description: "aliases and merge keys",
			input:       "{a: &a {b: [1]}, c: *a, d: {<<: *a}, e: [*a, *a]}",
			compact:     `{"a":{"b":[1]},"c":{"b":[1]},"d":{"<<":{"b":[1]}},"e":[{"b":[1]},{"b":[1]}]}`,
		},
		{description: "empty map", input: "{}", compact: "{}", indented: "{}"},
		{description: "empty sequence", input: "[]", compact: "[]", indented: "[]"},
		{description: "float", input: "1.0", compact: "1.0", indented: "1.0"},
		{description: "null", input: "~", compact: "null", indented: "null"},
	}
	for _, s := range scenarios {
		docs, err := readDocument(s.input, "sample.yml", 0)
		if err != nil {
			t.Fatal(err)
		}
		node := docs.Front().Value.(*CandidateNode)
		actual, err := encodeJSONForTest(node, 0)
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResultWithContext(t, s.compact+"\n", actual, s.description)
		if s.indented == "" {
			continue
		}
		actual, err = encodeJSONForTest(node, 2)
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResultWithContext(t, s.indented+"\n", actual, s.description+" (indented)")
	}
}

func TestJSONEncoderUnusualNodes(t *testing.T) {
	node := jsonTestSequence(nil, &CandidateNode{}, &CandidateNode{Kind: AliasNode}, jsonTestScalar("!!str", "a\xffb"))
	actual, err := encodeJSONForTest(node, 0)
	if err != nil {
		t.Fatal(err)
	}
	// how the library writes the replacement for invalid UTF-8 depends on the Go version
	actual = strings.ReplaceAll(actual, "\ufffd", `\ufffd`)
	test.AssertResult(t, "[null,null,null,\"a\\ufffdb\"]\n", actual)
}

func TestJSONEncoderErrors(t *testing.T) {
	const wrapper = "json: error calling MarshalJSON for type *yqlib.CandidateNode: "

	_, err := encodeJSONForTest(jsonTestSequence(jsonTestMap(jsonTestScalar("!!str", "a"), jsonTestScalar("!!float", ".nan"))), 2)
	if err == nil {
		t.Fatal("expected an error")
	}
	test.AssertResult(t, wrapper+`strconv.ParseFloat: parsing ".nan": invalid syntax`, err.Error())
	var numError *strconv.NumError
	if !errors.As(err, &numError) {
		t.Errorf("expected the cause to be a NumError: %v", err)
	}

	_, err = encodeJSONForTest(jsonTestSequence(jsonTestScalar("!!float", "NaN")), 0)
	if err == nil {
		t.Fatal("expected an error")
	}
	test.AssertResult(t, wrapper+"json: unsupported value: NaN", err.Error())
}

func TestJSONEncoderErrorIsWrappedOnce(t *testing.T) {
	bad := jsonTestScalar("!!float", "NaN")
	deep := bad
	for i := 0; i < 100; i++ {
		deep = jsonTestSequence(deep)
	}
	const expected = "json: error calling MarshalJSON for type *yqlib.CandidateNode: json: unsupported value: NaN"
	alias := &CandidateNode{Kind: AliasNode, Alias: deep}
	for _, node := range []*CandidateNode{deep, alias, jsonTestMap(jsonTestScalar("!!str", "a"), deep)} {
		_, err := encodeJSONForTest(node, 0)
		assertJSONTestError(t, expected, err)
		_, err = node.MarshalJSON()
		assertJSONTestError(t, expected, err)
	}
}

func TestJSONDecoderMemoryDoesNotGrowWithDepth(t *testing.T) {
	const depth = 1000
	input := strings.Repeat("[", depth) + `"` + strings.Repeat("a", 100_000) + `"` + strings.Repeat("]", depth)
	decoder := NewJSONDecoder()
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := decoder.Decode()
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	// copying the value once per level would allocate at least 100MB
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 20_000_000 {
		t.Errorf("allocated %d bytes to decode %d bytes", allocated, len(input))
	}
}

func nestedJSONTestSequence(depth int) *CandidateNode {
	node := jsonTestScalar("!!int", "1")
	for i := 0; i < depth; i++ {
		node = jsonTestSequence(node)
	}
	return node
}

func jsonDepthErrorForTest(limit int) string {
	return fmt.Sprintf("JSON nesting exceeds the limit of %d levels; use --json-max-depth=-1 to disable the limit (unsafe for untrusted input)", limit)
}

func assertJSONTestError(t *testing.T, expected string, err error) {
	t.Helper()
	actual := ""
	if err != nil {
		actual = err.Error()
	}
	test.AssertResult(t, expected, actual)
}

func setMaxJSONDepthForTest(t *testing.T, maxDepth int) {
	previous := ConfiguredJSONPreferences.MaxDepth
	t.Cleanup(func() { ConfiguredJSONPreferences.MaxDepth = previous })
	ConfiguredJSONPreferences.MaxDepth = maxDepth
}

const invalidJSONDepthErrorForTest = "maximum JSON depth must be positive, or -1 to disable the limit"

var jsonDepthTests = []struct {
	maxDepth int
	depth    int
	err      string
}{
	{0, DefaultMaxJSONDepth, ""},
	{0, DefaultMaxJSONDepth + 1, jsonDepthErrorForTest(DefaultMaxJSONDepth)},
	{DefaultMaxJSONDepth, DefaultMaxJSONDepth, ""},
	{DefaultMaxJSONDepth, DefaultMaxJSONDepth + 2, jsonDepthErrorForTest(DefaultMaxJSONDepth)},
	{1, 1, ""},
	{1, 2, jsonDepthErrorForTest(1)},
	{3, 3, ""},
	{3, 4, jsonDepthErrorForTest(3)},
	{DefaultMaxJSONDepth + 5, DefaultMaxJSONDepth + 5, ""},
	{DefaultMaxJSONDepth + 5, DefaultMaxJSONDepth + 6, jsonDepthErrorForTest(DefaultMaxJSONDepth + 5)},
	{-1, 2 * DefaultMaxJSONDepth, ""},
	{-2, 0, invalidJSONDepthErrorForTest},
}

func TestJSONEncoderDepthLimit(t *testing.T) {
	for _, s := range jsonDepthTests {
		var output bytes.Buffer
		err := NewJSONEncoder(JsonPreferences{MaxDepth: s.maxDepth}).Encode(&output, nestedJSONTestSequence(s.depth))
		assertJSONTestError(t, s.err, err)
		expected := ""
		if s.err == "" {
			expected = strings.Repeat("[", s.depth) + "1" + strings.Repeat("]", s.depth) + "\n"
		}
		if output.String() != expected {
			t.Errorf("unexpected output for depth %d with limit %d", s.depth, s.maxDepth)
		}
	}

	for _, indent := range []int{0, 2} {
		prefs := JsonPreferences{MaxDepth: 2, Indent: indent}
		empty := jsonTestMap(jsonTestScalar("!!str", "a"), &CandidateNode{Kind: AliasNode, Alias: jsonTestMap()})
		if err := NewJSONEncoder(prefs).Encode(io.Discard, empty); err != nil {
			t.Error(err)
		}
		err := NewJSONEncoder(prefs).Encode(io.Discard, jsonTestSequence(empty))
		assertJSONTestError(t, jsonDepthErrorForTest(2), err)
	}
}

func TestCandidateNodeMarshalJSONDepthLimit(t *testing.T) {
	setMaxJSONDepthForTest(t, 2)
	nestedMap := func(node *CandidateNode) *CandidateNode {
		return jsonTestMap(jsonTestScalar("!!str", "a"), node)
	}
	for _, node := range []*CandidateNode{jsonTestSequence(jsonTestSequence()), nestedMap(jsonTestMap())} {
		if _, err := node.MarshalJSON(); err != nil {
			t.Error(err)
		}
		_, err := nestedMap(node).MarshalJSON()
		assertJSONTestError(t, jsonDepthErrorForTest(2), err)
		_, err = jsonTestSequence(node).MarshalJSON()
		assertJSONTestError(t, jsonDepthErrorForTest(2), err)
	}
	ConfiguredJSONPreferences.MaxDepth = -2
	_, err := jsonTestSequence().MarshalJSON()
	assertJSONTestError(t, invalidJSONDepthErrorForTest, err)
}

func TestJsonPreferencesCopyKeepsMaxDepth(t *testing.T) {
	prefs := JsonPreferences{MaxDepth: 7}
	test.AssertResult(t, 7, prefs.Copy().MaxDepth)
	defaults := NewDefaultJsonPreferences()
	test.AssertResult(t, DefaultMaxJSONDepth, defaults.MaxDepth)
}

// decodeAllJSONForTest returns a description of every decoded node, followed by the error that ended decoding.
func decodeAllJSONForTest(t *testing.T, input string, maxDepth int) (string, string) {
	t.Helper()
	setMaxJSONDepthForTest(t, maxDepth)
	var result strings.Builder
	var describe func(node *CandidateNode, parent *CandidateNode)
	describe = func(node *CandidateNode, parent *CandidateNode) {
		key := "-"
		if node.Key != nil {
			key = fmt.Sprintf("%v %v %q %v", node.Key.Kind, node.Key.Tag, node.Key.Value, node.Key.Parent == parent)
		}
		fmt.Fprintf(&result, "(%v %v %q %v %v %v [%v]", node.Kind, node.Tag, node.Value, node.Style, node.IsMapKey, node.Parent == parent, key)
		for _, child := range node.Content {
			describe(child, node)
		}
		result.WriteString(")")
	}
	decoder := NewJSONDecoder()
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	for {
		node, err := decoder.Decode()
		if err != nil {
			return result.String(), err.Error()
		}
		describe(node, nil)
		result.WriteString("\n")
	}
}

func TestJSONDecoderDepthLimit(t *testing.T) {
	for _, s := range jsonDepthTests {
		setMaxJSONDepthForTest(t, s.maxDepth)
		for _, brackets := range [][2]string{{"[", "]"}, {`{"a":`, "}"}} {
			decoder := NewJSONDecoder()
			if err := decoder.Init(strings.NewReader(strings.Repeat(brackets[0], s.depth) + "1" + strings.Repeat(brackets[1], s.depth))); err != nil {
				t.Fatal(err)
			}
			node, err := decoder.Decode()
			assertJSONTestError(t, s.err, err)
			if err != nil {
				continue
			}
			depth := 0
			for ; len(node.Content) > 0; depth++ {
				node = node.Content[len(node.Content)-1]
			}
			test.AssertResult(t, s.depth, depth)
			test.AssertResult(t, "1", node.Value)
		}
	}
}

func TestJSONDecoderLoweredDepthLimitOnlyCountsNesting(t *testing.T) {
	const input = `{"[[[{{{": "]]\"[[[[{{{{\\", "a": [[], {}]} [[[]]] [1]`
	expected, expectedError := decodeAllJSONForTest(t, input, DefaultMaxJSONDepth)
	actual, actualError := decodeAllJSONForTest(t, input, 3)
	test.AssertResult(t, expected, actual)
	test.AssertResult(t, expectedError, actualError)

	// documents before the one that is too deep are still returned
	actual, actualError = decodeAllJSONForTest(t, `[[1]] {"a": [[1]]}`, 2)
	expected, _ = decodeAllJSONForTest(t, `[[1]]`, 2)
	test.AssertResult(t, expected, actual)
	test.AssertResult(t, jsonDepthErrorForTest(2), actualError)
}

func TestJSONTokenDecoderStopsAfterDepthError(t *testing.T) {
	const limit = DefaultMaxJSONDepth + 1
	setMaxJSONDepthForTest(t, limit)
	decoder := NewJSONDecoder()
	tooDeep := strings.Repeat("[", limit+2) + "1,2" + strings.Repeat("]", limit+2)
	if err := decoder.Init(strings.NewReader(tooDeep + ` "next"`)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_, err := decoder.Decode()
		assertJSONTestError(t, jsonDepthErrorForTest(limit), err)
	}

	if err := decoder.Init(strings.NewReader("1")); err != nil {
		t.Fatal(err)
	}
	node, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, "1", node.Value)
}

// The token decoder is only used for limits above that of the JSON library, but must behave like the default one.
func TestJSONTokenDecoderMatchesDefaultDecoder(t *testing.T) {
	for _, input := range []string{
		"", " \n", "null", "[null]", `{"a":null}`, "true", `"a"`, "{}", "[]", "[[],{},[{}]]",
		`{"b":1,"a":2,"b":{"c":3,"c":4}}`,
		`[0,-0,1,-1,1.0,1.5,-0.0,1e3,1E-7,9007199254740993,9223372036854775807,9223372036854775808,123456789012345678901234567890,1e300,5e-324]`,
		`["\u00e9\ud83d\ude00\n\t\"\\\/","\u2028","\u0000","\ud800","<&>",""]`,
		"[\"\xff\xfe\", \"é\"]", "{\"\xff\": 1}", `{"":{"":[]}}`,
		"{\"a\":1}\n{\"b\":[2]}\n3 \"x\"\nnull", "[1][2]{}{}", "[1] trailing", "[1]]", `{"a":1}}`, "1 ,2",
		"[1", `{"a"`, `{"a":`, `{"a":1`, `{`, `[`, `"abc`, "nul", "[nul]", "[1 2]", "[1,]", "[,1]", `{"a" 1}`, `{"a":1,}`, `{"a":}`, "{1:2}", `{,}`, "{]",
		"[1}", `{"a":1]`, "[1e999]", "[1.]", `["\x"]`, "]", "}", ":", ",",
	} {
		expected, expectedError := decodeAllJSONForTest(t, input, DefaultMaxJSONDepth)
		for _, maxDepth := range []int{DefaultMaxJSONDepth - 1, DefaultMaxJSONDepth + 1, -1} {
			actual, actualError := decodeAllJSONForTest(t, input, maxDepth)
			test.AssertResultWithContext(t, expected, actual, input)
			if maxDepth < DefaultMaxJSONDepth && maxDepth > 0 {
				test.AssertResultWithContext(t, expectedError, actualError, input)
			}
			// the library words some syntax errors differently when reading tokens, but EOF means valid input
			test.AssertResultWithContext(t, expectedError == "EOF", actualError == "EOF", input)
		}
	}
}

func TestCandidateNodeMarshalJSON(t *testing.T) {
	inner := jsonTestMap(jsonTestScalar("!!str", "b"), jsonTestSequence(jsonTestScalar("!!float", "1.0"), jsonTestMap()))
	scenarios := []struct {
		node     *CandidateNode
		expected string
	}{
		{jsonTestMap(jsonTestScalar("!!str", "a"), inner, jsonTestScalar("!!str", "c"), jsonTestSequence()),
			"{\"a\"\n:{\n \"b\": [\n  1.0,\n  {}\n ]\n}\n,\"c\"\n:[]\n}"},
		{jsonTestSequence(inner), "[\n {\n  \"b\": [\n   1.0,\n   {}\n  ]\n }\n]\n"},
		{&CandidateNode{Kind: AliasNode, Alias: jsonTestScalar("!!float", "1.0")}, "1.0\n"},
		{jsonTestMap(), "{}"},
		{jsonTestSequence(), "[]"},
		{jsonTestScalar("!!float", "1.0"), "1.0"},
		{jsonTestScalar("!!int", "1"), "1\n"},
		{jsonTestScalar("!!str", "<&>"), "\"<&>\"\n"},
		{&CandidateNode{}, "null\n"},
	}
	for _, s := range scenarios {
		actual, err := s.node.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResult(t, s.expected, string(actual))
	}

	actual, err := json.Marshal(map[string]*CandidateNode{"node": inner})
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, `{"node":{"b":[1.0,{}]}}`, string(actual))
}

func TestCandidateNodeMarshalJSONCyclicAlias(t *testing.T) {
	root := jsonTestSequence()
	root.Content = append(root.Content, &CandidateNode{Kind: AliasNode, Alias: root})
	_, err := root.MarshalJSON()
	if err == nil || !strings.HasSuffix(err.Error(), "cannot expand cyclic YAML alias") {
		t.Errorf("expected a cyclic alias error, got: %v", err)
	}
}

// nestedJSONTestNode nests maps, each of which has a scalar as well as the next map.
func nestedJSONTestNode(depth int) *CandidateNode {
	root := jsonTestMap()
	current := root
	for i := 0; i < depth; i++ {
		current.AddKeyValueChild(jsonTestScalar("!!str", "v"), jsonTestScalar("!!int", "1"))
		_, current = current.AddKeyValueChild(jsonTestScalar("!!str", "k"), jsonTestMap())
	}
	return root
}

func bytesAllocatedEncodingJSON(t *testing.T, node *CandidateNode, indent int) uint64 {
	t.Helper()
	encoder := NewJSONEncoder(JsonPreferences{Indent: indent})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := encoder.Encode(io.Discard, node); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestJSONEncoderScalesWithOutputSize(t *testing.T) {
	const depth = 250
	const growth = 4
	shallow, deep := nestedJSONTestNode(depth), nestedJSONTestNode(depth*growth)

	for _, indent := range []int{0, 2} {
		t.Run(fmt.Sprintf("indent %d", indent), func(t *testing.T) {
			// populate the JSON library's caches first
			bytesAllocatedEncodingJSON(t, shallow, indent)

			shallowOutput, err := encodeJSONForTest(shallow, indent)
			if err != nil {
				t.Fatal(err)
			}
			deepOutput, err := encodeJSONForTest(deep, indent)
			if err != nil {
				t.Fatal(err)
			}
			outputGrowth := float64(len(deepOutput)) / float64(len(shallowOutput))
			shallowBytes := bytesAllocatedEncodingJSON(t, shallow, indent)
			deepBytes := bytesAllocatedEncodingJSON(t, deep, indent)
			allocationGrowth := float64(deepBytes) / float64(shallowBytes)

			if allocationGrowth > 2*outputGrowth {
				t.Errorf("output grew %.1f times but allocations grew %.1f times (from %d to %d bytes)",
					outputGrowth, allocationGrowth, shallowBytes, deepBytes)
			}
		})
	}
}
