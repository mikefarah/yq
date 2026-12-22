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
	test.AssertResult(t, "[null,null,null,\"a\\ufffdb\"]\n", actual)
}

func TestJSONEncoderErrors(t *testing.T) {
	const wrapper = "json: error calling MarshalJSON for type *yqlib.CandidateNode: "

	_, err := encodeJSONForTest(jsonTestSequence(jsonTestMap(jsonTestScalar("!!str", "a"), jsonTestScalar("!!float", ".nan"))), 2)
	if err == nil {
		t.Fatal("expected an error")
	}
	test.AssertResult(t, strings.Repeat(wrapper, 3)+`strconv.ParseFloat: parsing ".nan": invalid syntax`, err.Error())
	var numError *strconv.NumError
	if !errors.As(err, &numError) {
		t.Errorf("expected the cause to be a NumError: %v", err)
	}

	_, err = encodeJSONForTest(jsonTestSequence(jsonTestScalar("!!float", "NaN")), 0)
	if err == nil {
		t.Fatal("expected an error")
	}
	test.AssertResult(t, strings.Repeat(wrapper, 2)+"json: unsupported value: NaN", err.Error())
}

func TestJSONEncoderDepthLimit(t *testing.T) {
	nested := func(depth int) *CandidateNode {
		node := jsonTestScalar("!!int", "1")
		for i := 0; i < depth; i++ {
			node = jsonTestSequence(node)
		}
		return node
	}
	actual, err := encodeJSONForTest(nested(maxJSONDepth), 0)
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, strings.Repeat("[", maxJSONDepth)+"1"+strings.Repeat("]", maxJSONDepth)+"\n", actual)

	const wrapper = "json: error calling MarshalJSON for type *yqlib.CandidateNode: "
	for excess := 1; excess <= 2; excess++ {
		_, err = encodeJSONForTest(nested(maxJSONDepth+excess), 0)
		if err == nil {
			t.Fatal("expected an error")
		}
		test.AssertResult(t, strings.Repeat(wrapper, excess)+"exceeded max depth", err.Error())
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
