//go:build !yq_noini

package yqlib

import (
	"fmt"
	"math/rand"
	"runtime"
	"strings"
	"testing"
	"time"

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

// assertINIReferencesMatchLibrary compares every value with String() of the INI library.
func assertINIReferencesMatchLibrary(t *testing.T, input string) {
	t.Helper()
	node, err := decodeINI(input, NewDefaultINIPreferences())
	if err != nil {
		t.Fatal(err)
	}
	file, err := ini.Load([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	entries := node.Content
	for _, section := range file.Sections() {
		values := entries
		if section.Name() != ini.DefaultSection {
			values = entries[1].Content
			entries = entries[2:]
		} else {
			entries = entries[2*len(section.Keys()):]
		}
		for i, key := range section.Keys() {
			if expected, actual := key.String(), values[2*i+1].Value; expected != actual {
				t.Fatalf("key %q in section %q: expected %q, got %q in\n%s", key.Name(), section.Name(), expected, actual, input)
			}
		}
	}
}

func TestINIDecoderReferenceLookup(t *testing.T) {
	for _, scenario := range []struct{ name, input, section, expected string }{
		{"own key before parents", "x = root\n[a]\nx = parent\n[a.b]\nx = own\nk = %(x)s\n", "a.b", "own"},
		{"parent before default section", "x = root\n[a]\nx = parent\n[a.b]\nk = %(x)s\n", "a.b", "parent"},
		{"nearest parent", "[a]\nx = far\n[a.b]\nx = near\n[a.b.c]\nk = %(x)s\n", "a.b.c", "near"},
		{"parent without the key", "[a]\nx = far\n[a.b]\ny = 1\n[a.b.c]\nk = %(x)s\n", "a.b.c", "far"},
		{"missing parents", "[a]\nx = far\n[a.b.c.d]\nk = %(x)s\n", "a.b.c.d", "far"},
		{"parent after child", "[a.b]\nk = %(x)s\n[a]\nx = parent\n", "a.b", "parent"},
		{"default section", "x = root\n[a]\ny = 1\n[a.b]\nk = %(x)s\n", "a.b", "root"},
		{"no such key", "[a]\ny = 1\n[a.b]\nk = %(x)s\n", "a.b", "%(x)s"},
		{"sibling with the key", "[a]\ny = 1\n[a.b]\nx = sibling\n[a.c]\nk = %(x)s\n", "a.c", "%(x)s"},
		{"child with the key", "[a.b]\nx = child\n[a]\nk = %(x)s\n", "a", "%(x)s"},
		{"after a child with the key", "[a]\nx = parent\n[a.b]\nx = child\n[a.c]\nk = %(x)s\n", "a.c", "parent"},
		{"name that starts the same", "[a]\nx = 1\n[ab]\ny = 1\n[ab.c]\nk = %(x)s\n", "ab.c", "%(x)s"},
		{"name sorted between parent and child", "[a]\nx = parent\n[a!]\nx = other\n[a.b]\nk = %(x)s\n", "a.b", "parent"},
		{"key itself skips parents", "k = root\n[a]\nk = parent\n[a.b]\nk = %(k)s\n", "a.b", "root"},
		{"parent key with a reference", "[a]\ny = parent\nx = %(y)s\n[a.b]\ny = own\nk = %(x)s\n", "a.b", "own"},
		{"empty part", "[a]\nx = far\n[a.]\nx = near\n[a..b]\nk = %(x)s\n", "a..b", "near"},
		{"empty first part", "x = root\n[.a]\nk = %(x)s\n", ".a", "root"},
		{"section called DEFAULT", "x = root\n[DEFAULT.a]\nk = %(x)s\n", "DEFAULT.a", "root"},
		{"case of names", "X = root\n[A]\nx = parent\n[a.b]\nk = %(x)s\n", "a.b", "%(x)s"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			assertINIReferencesMatchLibrary(t, scenario.input)
			node, err := decodeINI(scenario.input, NewDefaultINIPreferences())
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < len(node.Content); i += 2 {
				section := node.Content[i+1]
				for j := 0; node.Content[i].Value == scenario.section && j < len(section.Content); j += 2 {
					if section.Content[j].Value == "k" {
						test.AssertResult(t, scenario.expected, section.Content[j+1].Value)
						return
					}
				}
			}
			t.Fatalf("no key k in section %q", scenario.section)
		})
	}
}

func TestINIDecoderReferenceLookupMatchesLibrary(t *testing.T) {
	random := rand.New(rand.NewSource(1)) // #nosec G404 -- repeatable test input
	parts := []string{"a", "a", "b", "", "a!", "ab", "DEFAULT"}
	names := []string{"x", "y", "z", "X"}
	for i := 0; i < 2000; i++ {
		var input strings.Builder
		for section := random.Intn(9); section >= 0; section-- {
			name := parts[random.Intn(len(parts))]
			for depth := random.Intn(5); depth > 0; depth-- {
				name += "." + parts[random.Intn(len(parts))]
			}
			if name != "" && section != 0 {
				fmt.Fprintf(&input, "[%s]\n", name)
			}
			for key := random.Intn(4); key > 0; key-- {
				fmt.Fprintf(&input, "%s = %d", names[random.Intn(len(names))], random.Intn(100))
				if random.Intn(3) > 0 {
					fmt.Fprintf(&input, " %%(%s)s", names[random.Intn(len(names))])
				}
				input.WriteString("\n")
			}
		}
		assertINIReferencesMatchLibrary(t, input.String())
	}
}

// Trying every parent name for each reference makes these take minutes and allocate gigabytes, instead of milliseconds
// and a few megabytes.
func TestINIDecoderReferenceLookupCost(t *testing.T) {
	const maxAllocated = 200_000_000
	const maxDuration = 30 * time.Second

	cycle := "y = %(x)s\nx = %(y)s\n"
	manyKeys := ""
	for i := 0; i < 5000; i++ {
		manyKeys += fmt.Sprintf("k%d = %%(x)s\n", i)
	}
	existingParents := cycle
	for i := 1; i < 700; i++ {
		existingParents += "[a" + strings.Repeat(".a", i) + "]\nz = 1\n"
	}
	manySections := ""
	for i := 0; i < 500; i++ {
		manySections += fmt.Sprintf("[%v%d]\nk = %%(x)s\n", strings.Repeat("a.", 1000), i)
	}
	for _, scenario := range []struct{ name, input string }{
		{"long name", "[a" + strings.Repeat(".a", 100_000) + "]\nk = %(x)s\n"},
		{"many references", cycle + "[a" + strings.Repeat(".a", 5000) + "]\n" + manyKeys},
		{"many sections", manySections},
		{"many existing parents", existingParents + manyKeys},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			done := make(chan error, 1)
			go func() {
				_, err := decodeINI(scenario.input, NewDefaultINIPreferences())
				done <- err
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(maxDuration):
				t.Fatalf("still decoding %d bytes after %v", len(scenario.input), maxDuration)
			}
			runtime.ReadMemStats(&after)
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > maxAllocated {
				t.Fatalf("decoding %d bytes allocated %d bytes", len(scenario.input), allocated)
			}
		})
	}
}
