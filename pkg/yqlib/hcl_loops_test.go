//go:build !yq_nohcl

package yqlib

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

// nestedHclForTest replaces X in the step with the expression, 60 times.
func nestedHclForTest(step string, middle string) string {
	for i := 0; i < 60; i++ {
		middle = strings.ReplaceAll(step, "X", middle)
	}
	return middle
}

func setHclMaxLoopIterationsForTest(t *testing.T, maxIterations int) {
	previous := ConfiguredHclPreferences
	t.Cleanup(func() { ConfiguredHclPreferences = previous })
	ConfiguredHclPreferences.MaxLoopIterations = maxIterations
}

func hclLoopErrorForTest(line int, limit int) string {
	return fmt.Sprintf("bad file 'sample.yml': HCL loop on line %d exceeds the limit of %d loop iterations in a file; use --max-hcl-loop-iterations=-1 to disable the limit (unsafe for untrusted input)", line, limit)
}

func decodeHclForLoopTest(input string) (string, error) {
	prefs := NewDefaultJsonPreferences()
	prefs.Indent = 0
	prefs.ColorsEnabled = false
	return processFormatScenario(formatScenario{input: input}, NewHclDecoder(), NewJSONEncoder(prefs))
}

func TestHclLoopLimitStopsRunawayLoops(t *testing.T) {
	const limit = 10000
	setHclMaxLoopIterationsForTest(t, limit)
	for name, expression := range map[string]string{
		"values":              nestedHclForTest("[for a in [1, 2] : X]", "1"),
		"unknown variable":    nestedHclForTest("[for a in [1, 2] : X]", "b"),
		"object values":       nestedHclForTest("{for a in [1, 2] : a => X}", "1"),
		"object keys":         nestedHclForTest("{for a in [1, 2] : X => 1}", "b"),
		"conditions":          nestedHclForTest("[for a in [1] : 1 if X == 1]", "1"),
		"conditions, 2 items": nestedHclForTest("[for a in [1, 2] : 1 if X == 1]", "1"),
		"template directives": nestedHclForTest("\"%{for a in [1, 2]}${X}%{endfor}\"", "1") + " == 1",
		"calculated key":      "{(" + nestedHclForTest("[for a in [1, 2] : X]", "1") + ") = 1}",
		"splat index":         nestedHclForTest("([[0], [0]][*][X])[0]", "0"),
		"chained splats":      strings.Repeat("[", 60) + strings.Repeat("0, ", 500) + strings.Repeat("]", 60) + strings.Repeat("[*]", 60) + "[b]",
		"splat with errors":   nestedHclForTest("(1[*][X])[0]", "b"),
		"unused in condition": "true ? 1 : " + nestedHclForTest("[for a in [1, 2] : X]", "1"),
		"unused in and":       "false && " + nestedHclForTest("[for a in [1, 2] : X]", "1") + " == 1",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := decodeHclForLoopTest("a = 1\nb {\n  x = " + expression + "\n}\n")
			if err == nil {
				t.Fatal("expected an error")
			}
			test.AssertResult(t, hclLoopErrorForTest(3, limit), err.Error())
		})
	}
}

func TestHclLoopLimitCounts(t *testing.T) {
	for name, s := range map[string]struct {
		input      string
		iterations int
		line       int
		expected   string
	}{
		"single":          {"a = [for x in [1, 2, 3] : x]", 3, 1, `{"a":[1,2,3]}`},
		"nested":          {"a = [for x in [1, 2] : [for y in [1, 2] : y]]", 6, 1, `{"a":[[1,2],[1,2]]}`},
		"loop over loop":  {"a = [for x in [for y in [1, 2] : y] : x]", 4, 1, `{"a":[1,2]}`},
		"object":          {"a = {for k, v in {b = 1, c = 2} : k => v}", 2, 1, `{"a":{"b":1,"c":2}}`},
		"false condition": {"a = [for x in [1, 2, 3] : x if false]", 3, 1, `{"a":[]}`},
		"condition":       {"a = [for x in [1, 2, 3] : x if x > 1]", 3, 1, `{"a":[2,3]}`},
		"no elements":     {"a = [for x in [] : x]", 1, 1, `{"a":[]}`},
		"template":        {"a = \"%{for x in [1, 2]}${x}%{endfor}\" == \"12\"", 2, 1, `{"a":true}`},
		"object key":      {"a = {([for x in [1, 2] : x][1]) = 3}", 2, 1, `{"a":{"2":3}}`},
		"splat":           {"a = [{b = 1}, {b = 2}][*].b", 2, 1, `{"a":[1,2]}`},
		"unused branch":   {"a = true ? 1 : [for x in [1, 2] : x][0]", 2, 1, `{"a":1}`},
		"shared":          {"a = [for x in [1] : x]\nb {\n  c = [for x in [1, 2] : x]\n}\nd {\n  e = [for x in [1, 2] :\n    x]\n}\n", 5, 6, `{"a":[1],"b":{"c":[1,2]},"d":{"e":[1,2]}}`},
		"variables":       {"a = [for x in var.list : x]\nb = [for x in [1, 2] : \"${x}${var.c}\"]", 3, 2, `{"a":"[for x in var.list : x]","b":"[for x in [1, 2] : \"${x}${var.c}\"]"}`},
	} {
		t.Run(name, func(t *testing.T) {
			for _, limit := range []int{s.iterations, -1, 0} {
				setHclMaxLoopIterationsForTest(t, limit)
				actual, err := decodeHclForLoopTest(s.input)
				test.AssertResult(t, nil, err)
				test.AssertResult(t, s.expected, strings.TrimSpace(actual))
			}
			if s.iterations > 1 {
				setHclMaxLoopIterationsForTest(t, s.iterations-1)
				_, err := decodeHclForLoopTest(s.input)
				if err == nil {
					t.Fatal("expected an error")
				}
				test.AssertResult(t, hclLoopErrorForTest(s.line, s.iterations-1), err.Error())
			}
		})
	}
}

func TestHclLoopLimitDefaultAllowsSubnets(t *testing.T) {
	setHclMaxLoopIterationsForTest(t, 0)
	numbers := "[" + strings.Repeat("7, ", 256) + "]"
	actual, err := decodeHclForLoopTest("a = [for x in " + numbers + " : [for y in " + numbers + " : \"10.${x}.${y}.0/24\"]]")
	test.AssertResult(t, nil, err)
	test.AssertResult(t, 256*256, strings.Count(actual, "10.7.7.0/24"))
}

func TestHclLoopLimitIsPerFile(t *testing.T) {
	setHclMaxLoopIterationsForTest(t, 2)
	decoder := NewHclDecoder()
	for i := 0; i < 2; i++ {
		test.AssertResult(t, nil, decoder.Init(strings.NewReader("a = [for x in [1, 2] : x]")))
		_, err := decoder.Decode()
		test.AssertResult(t, nil, err)
	}
}

func TestHclLoopLimitInvalid(t *testing.T) {
	setHclMaxLoopIterationsForTest(t, -2)
	err := NewHclDecoder().Init(strings.NewReader("a = 1"))
	if err == nil {
		t.Fatal("expected an error")
	}
	test.AssertResult(t, "maximum HCL loop iterations must be positive, or -1 to disable the limit", err.Error())
}
