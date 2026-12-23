//go:build !yq_noini

package yqlib

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/go-ini/ini"
	"github.com/mikefarah/yq/v4/test"
)

func decodeINI(input string, prefs INIPreferences) (*CandidateNode, error) {
	decoder := NewINIDecoder(prefs)
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		return nil, err
	}
	return decoder.Decode()
}

func TestINIDecoderExpandsReferences(t *testing.T) {
	const input = `
root = top
loop = %(loop)s
both = outer
[s]
plain = 100% (sure)s
a = 1
b = %(a)s-%(a)s-%(root)s
c = %(b)s!
both = %(both)s inner
missing = %(a)s %(nothing)s %(b)s
self = %(self)s
x = %(y)s
y = %(x)s
[s.child]
d = %(a)s
`
	node, err := decodeINI(input, NewDefaultINIPreferences())
	if err != nil {
		t.Fatal(err)
	}
	file, err := ini.Load([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	actual := make(map[string]string)
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if value.Kind == ScalarNode {
			actual["."+key.Value] = value.Value
		}
		for j := 0; j < len(value.Content); j += 2 {
			actual[key.Value+"."+value.Content[j].Value] = value.Content[j+1].Value
		}
	}
	count := 0
	for _, section := range file.Sections() {
		sectionName := section.Name()
		if sectionName == ini.DefaultSection {
			sectionName = ""
		}
		for _, key := range section.Keys() {
			count++
			test.AssertResultWithContext(t, key.String(), actual[sectionName+"."+key.Name()], sectionName+"."+key.Name())
		}
	}
	test.AssertResult(t, count, len(actual))
	test.AssertResult(t, "1-1-top!", actual["s.c"])
	test.AssertResult(t, "outer inner", actual["s.both"])
	test.AssertResult(t, "1", actual["s.child.d"])
	test.AssertResult(t, "100% (sure)s", actual["s.plain"])
}

func TestINIDecoderLimitsReferences(t *testing.T) {
	previousSecurity := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previousSecurity }()
	// library users who set their own preferences still get the default limit
	ConfiguredSecurityPreferences = SecurityPreferences{DisableEnvOps: true}
	multiplying := "a0 = 0123456789\n"
	for i := 1; i < 30; i++ {
		multiplying += fmt.Sprintf("a%d = %v\n", i, strings.Repeat(fmt.Sprintf("%%(a%d)s", i-1), 10))
	}
	shrinking := "empty =\nbig = " + strings.Repeat("%(empty)s", 100_000) + "\n"
	manyReferences := "big = " + strings.Repeat("x", 1_000_000) + "\n"
	for i := 0; i < 200; i++ {
		shrinking += fmt.Sprintf("k%d = %%(big)s\n", i)
		manyReferences += fmt.Sprintf("k%d = %%(big)s\n", i)
	}
	for _, scenario := range []struct{ name, input string }{
		{"itself", "[s]\nk = %(k)s:%(k)s\nz = %(k)s\n"},
		{"each other", "a = %(b)s%(b)s\nb = %(a)s%(a)s\n"},
		{"without a cycle", multiplying},
		{"many keys", manyReferences},
		{"values that shrink again", shrinking},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, err := decodeINI(scenario.input, INIPreferences{KeyValueDelimiters: "=:"})
			if err == nil || !strings.Contains(err.Error(), "exceeds the limit of 134217728 bytes") {
				t.Fatalf("expected an error about the size, got %v", err)
			}
		})
	}
}

func TestINIDecoderRejectsInvalidLimit(t *testing.T) {
	previousSecurity := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previousSecurity }()
	ConfiguredSecurityPreferences.MaxExpansionBytes = -2
	_, err := decodeINI("a = b\n", NewDefaultINIPreferences())
	if err == nil || err.Error() != "expansion byte limit must be -1 or greater" {
		t.Fatalf("expected an error about the limit, got %v", err)
	}
}

func TestFindINIReferenceMatchesLibraryPattern(t *testing.T) {
	pattern := regexp.MustCompile(`%\(([^)]+)\)s`)
	parts := []string{"%", "(", ")", "s", "a", "\n", "\xff"}
	values := []string{""}
	// every combination of up to 6 parts, in a value that also has a reference at the end
	for length := 0; length < 6; length++ {
		var longer []string
		for _, value := range values {
			for _, part := range parts {
				longer = append(longer, value+part)
			}
		}
		for _, value := range longer {
			for _, input := range []string{value, "%(" + value, value + "%(a)s"} {
				if expected, actual := pattern.FindString(input), findINIReference(input); expected != actual {
					t.Fatalf("expected %q in %q, got %q", expected, input, actual)
				}
			}
		}
		values = longer
	}
}

// swappingINI returns keys that grow to 1000 bytes doubled a number of times, and then swap two references of the same
// length until the maximum number of steps is reached.
func swappingINI(doublings int, keys int) string {
	input := "p = %(q)s\nq = %(p)s\na0 = " + strings.Repeat("x", 1000) + "\n[s]\n"
	for i := 0; i < keys; i++ {
		input += fmt.Sprintf("k%d = %%(a%d)s%%(p)s\n", i, doublings)
	}
	input += "[DEFAULT]\n"
	for i := 1; i <= doublings; i++ {
		input += fmt.Sprintf("a%d = %%(a%d)s%%(a%d)s\n", i, i-1, i-1)
	}
	return input
}

func TestINIDecoderLimitsRepeatedReplacements(t *testing.T) {
	for _, scenario := range []struct{ name, input, key string }{
		// 8MB, which is well below the limit, but is rewritten more than 80 times
		{"one long value", swappingINI(13, 1), "k0"},
		// each key rewrites 128KB more than 80 times, which is about a twelfth of the limit
		{"many keys", swappingINI(7, 30), "k11"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			_, err := decodeINI(scenario.input, NewDefaultINIPreferences())
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("exceeds the limit of 134217728 bytes, reached at key %q", scenario.key)) {
				t.Fatalf("expected an error at %v, got %v", scenario.key, err)
			}
		})
	}
}

func TestINIDecoderCountsEveryStep(t *testing.T) {
	previousSecurity := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previousSecurity }()
	const input = "[s]\nb = %(c)s\nc = %(d)s%(a)s\nd = 1234\na = 56\n"
	const inputSteps = "[s]\nb = %(c)s\nc = %(d)s.%(a)s\nd = 12345678\na = 56\n"
	for _, scenario := range []struct {
		input       string
		limit       int
		expected    string
		expectError bool
	}{
		// 10, 9 and 6 bytes, for a value of 5 bytes; and c needs none, as it gets shorter
		{input, 10, "123456", false},
		{input, 9, "", true},
		// b has 11, 14 and 11 bytes, and c has 14 and 11 for a value of 11
		{inputSteps, 24, "12345678.56", false},
		{inputSteps, 23, "", true},
	} {
		ConfiguredSecurityPreferences.MaxExpansionBytes = scenario.limit
		node, err := decodeINI(scenario.input, NewDefaultINIPreferences())
		if scenario.expectError {
			if err == nil {
				t.Fatalf("expected an error with a limit of %d", scenario.limit)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		test.AssertResult(t, scenario.expected, node.Content[1].Content[1].Value)
	}
}

func TestINIDecoderAllowsLargeFiles(t *testing.T) {
	manyNames, manyReferences := "", ""
	for i := 0; i < 90; i++ {
		manyNames += fmt.Sprintf("n%d = value%d\n", i, i)
		manyReferences += fmt.Sprintf("%%(n%d)s", i)
	}
	var ordinary strings.Builder
	ordinary.WriteString("home = /home/user\n")
	for i := 0; i < 5000; i++ {
		fmt.Fprintf(&ordinary, "[section%d]\ndir = %%(home)s/projects/%d\nlog = %%(dir)s/log\nurl = %v\n", i, i, strings.Repeat("x", 1000))
	}
	for _, scenario := range []struct {
		name, input, lastValue string
	}{
		// more than the limit of 128 MiB without any references
		{"large values", "[s]\nb = " + strings.Repeat("%", 1<<27) + "\nc = d\n", "d"},
		{"large value with many references", manyNames + "[s]\nk = " + strings.Repeat("x", 4<<20) + manyReferences + "\nlast = %(n1)s\n", "value1"},
		{"many sections with references", ordinary.String() + "last = %(log)s\n", "/home/user/projects/4999/log"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			node, err := decodeINI(scenario.input, NewDefaultINIPreferences())
			if err != nil {
				t.Fatal(err)
			}
			section := node.Content[len(node.Content)-1]
			test.AssertResult(t, scenario.lastValue, section.Content[len(section.Content)-1].Value)
		})
	}
}
