package yqlib

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

func TestSortKeysPrinter(t *testing.T) {
	for _, scenario := range []struct {
		description string
		expression  string
		input       string
		expected    string
		err         string
	}{
		{"nested maps", ".", "b: {d: 1, c: [{f: 1, e: 2}]}\na: 1\n", "a: 1\nb: {c: [{e: 2, f: 1}], d: 1}\n", ""},
		{"scalar", ".", "cat\n", "cat\n", ""},
		{"valid aliases", ".", "a: &a 1\nd: *a\nb: *a\n", "a: &a 1\nb: *a\nd: *a\n", ""},
		{"alias moves before its anchor", ".", "b: &b 1\na: *b\n", "", "alias *b would refer to a different anchor or come before its own"},
		{"anchor on a key", ".", "&k b: 1\na: *k\n", "", "alias *k would refer to a different anchor or come before its own"},
		{"alias moves to another anchor with the same name", ".", "a: &x 1\nc: &x 2\nb: *x\n", "", "alias *x would refer to a different anchor or come before its own"},
		{"results that share nodes", ".a, .", "a: {z: &x 1, b: &x 2}\nc: *x\n", "", "alias *x would refer to a different anchor or come before its own"},
		{"results that share nodes with valid aliases", ".b, .", "b: {c: &c 1, e: *c, d: *c}\na: 1\n", "{c: &c 1, d: *c, e: *c}\na: 1\nb: {c: &c 1, d: *c, e: *c}\n", ""},
		{"anchor outside of the result", ".r", "o: &x 1\nr:\n  b: *x\n  a: &x 2\n", "", "alias *x would refer to a different anchor or come before its own"},
		{"alias without an anchor in the result", ".r", "o: &x 1\nr:\n  b: *x\n  a: 2\n", "a: 2\nb: *x\n", ""},
	} {
		t.Run(scenario.description, func(t *testing.T) {
			var output bytes.Buffer
			printer := NewSortKeysPrinter(NewYamlEncoder(ConfiguredYamlPreferences), NewSinglePrinterWriter(&output))
			node, err := getExpressionParser().ParseExpression(scenario.expression)
			if err != nil {
				t.Fatal(err)
			}
			_, err = NewStreamEvaluator().Evaluate("", strings.NewReader(scenario.input), node, printer, NewYamlDecoder(ConfiguredYamlPreferences))
			if scenario.err != "" {
				if err == nil || !strings.Contains(err.Error(), scenario.err) {
					t.Fatalf("expected error containing %q, got %v", scenario.err, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			test.AssertResult(t, scenario.expected, output.String())
		})
	}
}
