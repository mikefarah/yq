//go:build !yq_noini

package yqlib

import (
	"fmt"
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
	multiplying := "a0 = 0123456789\n"
	for i := 1; i < 30; i++ {
		multiplying += fmt.Sprintf("a%d = %v\n", i, strings.Repeat(fmt.Sprintf("%%(a%d)s", i-1), 10))
	}
	shrinking := "empty =\nbig = " + strings.Repeat("%(empty)s", 100_000) + "\n"
	manyReferences := "big = " + strings.Repeat("x", 1_000_000) + "\n"
	for i := 0; i < 100; i++ {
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
			if err == nil || !strings.Contains(err.Error(), "add more than 10485760 bytes") {
				t.Fatalf("expected an error about the size, got %v", err)
			}
		})
	}
}
