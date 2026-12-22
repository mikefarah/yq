//go:build !yq_noxml

package yqlib

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mikefarah/yq/v4/test"
)

func decodeXMLForTest(t *testing.T, input string) *CandidateNode {
	t.Helper()
	decoder := NewXMLDecoder(NewDefaultXmlPreferences())
	if err := decoder.Init(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	node, err := decoder.Decode()
	if err != nil {
		t.Fatal(err)
	}
	return node
}

func assertLinkedToParent(t *testing.T, parent *CandidateNode) {
	t.Helper()
	for i, child := range parent.Content {
		if child.Parent != parent {
			t.Errorf("%v: child %v has the wrong parent", parent.GetNicePath(), i)
		}
		if parent.Kind == MappingNode && i%2 == 0 {
			test.AssertResult(t, true, child.IsMapKey)
			continue
		}
		test.AssertResult(t, false, child.IsMapKey)
		if parent.Kind == MappingNode {
			if child.Key != parent.Content[i-1] {
				t.Errorf("%v: value %v is not linked to its key", parent.GetNicePath(), i)
			}
		} else {
			test.AssertResult(t, fmt.Sprintf("%v", i), child.Key.Value)
			test.AssertResult(t, "!!int", child.Key.Tag)
			if child.Key.Parent != parent {
				t.Errorf("%v: index key %v has the wrong parent", parent.GetNicePath(), i)
			}
		}
		assertLinkedToParent(t, child)
	}
}

func TestXMLDecoderLinksNodes(t *testing.T) {
	root := decodeXMLForTest(t, `<r id="1">one<a>x</a>two<b/><a><c>y</c><c>z</c></a></r>`)
	assertLinkedToParent(t, root)

	r := root.Content[1]
	test.AssertResult(t, "r.+content[1]", r.Content[1].Content[1].GetNicePath())
	a := r.Content[5]
	test.AssertResult(t, "r.a[1].c[1]", a.Content[1].Content[1].Content[1].GetNicePath())
}

func TestXMLDecoderKeepsFirstSeenOrder(t *testing.T) {
	root := decodeXMLForTest(t, `<r><b>1</b><a>2</a><b>3</b><c>4</c><a>5</a></r>`)
	keys := []string{}
	r := root.Content[1]
	for i := 0; i < len(r.Content); i += 2 {
		keys = append(keys, r.Content[i].Value)
	}
	test.AssertResult(t, "b a c", strings.Join(keys, " "))
}

// Previously, each element was found by scanning all of its earlier siblings.
func TestXMLDecoderManyUniqueSiblings(t *testing.T) {
	const siblings = 120000
	var input strings.Builder
	input.WriteString("<r>")
	for i := range siblings {
		fmt.Fprintf(&input, "<e%d/>", i)
	}
	input.WriteString("</r>")

	// the previous linear lookup took over 15 seconds, this takes well under one
	start := time.Now()
	root := decodeXMLForTest(t, input.String())
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("decoding %v unique siblings took %v", siblings, elapsed)
	}
	test.AssertResult(t, siblings*2, len(root.Content[1].Content))
}

// Previously, each subtree was copied once per ancestor.
func TestXMLDecoderDeepNestingAllocatesLinearly(t *testing.T) {
	allocations := func(open string, end string, depth int) float64 {
		input := strings.Repeat(open, depth) + strings.Repeat(end, depth)
		return testing.AllocsPerRun(1, func() {
			decodeXMLForTest(t, input)
		})
	}
	for _, tt := range []struct{ open, end string }{
		{"<a>", "</a>"},         // nested maps
		{"<a><a/>", "</a>"},     // nested sequences
		{"<a>text<b/>", "</a>"}, // mixed content
	} {
		small := allocations(tt.open, tt.end, 200)
		large := allocations(tt.open, tt.end, 800)
		// four times the depth: linear is about 4x, quadratic is about 16x
		if large > small*6 {
			t.Errorf("%v: allocations grew from %v to %v for 4x the depth", tt.open, small, large)
		}
	}
}

func TestXMLDecoderManyCommentsAllocateLinearly(t *testing.T) {
	for _, tt := range []struct{ open, end string }{
		{"<r>", "</r>"},         // head comments
		{"<r>text", "</r>"},     // line comments
		{"<r><a/>", "</r>"},     // foot comments
		{"<r>text<a/>", "</r>"}, // foot comments with mixed content
	} {
		allocatedBytes := func(comments int) uint64 {
			input := tt.open + strings.Repeat("<!--cccccccccc-->", comments) + tt.end
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			decodeXMLForTest(t, input)
			runtime.ReadMemStats(&after)
			return after.TotalAlloc - before.TotalAlloc
		}
		small := allocatedBytes(1000)
		large := allocatedBytes(8000)
		// eight times the comments: linear is about 8x, quadratic is about 64x
		if large > small*20 {
			t.Errorf("%v: allocated bytes grew from %v to %v for 8x the comments", tt.open, small, large)
		}
	}
}

func TestXMLDecoderContentAfterUnexpectedEndElement(t *testing.T) {
	for _, suffix := range []string{"<c/>", "text", "<!-- c -->", "<?pi c?>", "<!DOCTYPE c>"} {
		decoder := NewXMLDecoder(NewDefaultXmlPreferences())
		if err := decoder.Init(strings.NewReader("<a></a></b>" + suffix)); err != nil {
			t.Fatal(err)
		}
		_, err := decoder.Decode()
		if err == nil {
			t.Errorf("%v: expected an error", suffix)
			continue
		}
		test.AssertResultComplexWithContext(t, "invalid XML: encountered content after an unexpected end element", err.Error(), suffix)
	}

	// trailing end elements with nothing after them have always been accepted
	root := decodeXMLForTest(t, "<a>x</a></b>\n</c>\n")
	test.AssertResult(t, "x", root.Content[1].Value)
}

func TestXMLDecoderDepthLimit(t *testing.T) {
	previous := ConfiguredSecurityPreferences
	defer func() { ConfiguredSecurityPreferences = previous }()

	decode := func(depth int) error {
		decoder := NewXMLDecoder(NewDefaultXmlPreferences())
		// siblings must not count towards the depth
		input := strings.Repeat("<a><b/><b/>", depth-1) + "<a/>" + strings.Repeat("</a>", depth-1)
		if err := decoder.Init(strings.NewReader(input)); err != nil {
			t.Fatal(err)
		}
		_, err := decoder.Decode()
		return err
	}
	limitError := func(limit int) string {
		return fmt.Sprintf("XML nesting exceeds the limit of %d levels; use --security-max-xml-depth=-1 to disable the limit (unsafe for untrusted input)", limit)
	}

	for _, prefs := range []SecurityPreferences{previous, {}} {
		ConfiguredSecurityPreferences = prefs
		test.AssertResult(t, nil, decode(10000))
		test.AssertResult(t, limitError(10000), fmt.Sprint(decode(10001)))
	}

	ConfiguredSecurityPreferences = SecurityPreferences{MaxXMLDepth: 3}
	test.AssertResult(t, nil, decode(3))
	test.AssertResult(t, limitError(3), fmt.Sprint(decode(4)))

	ConfiguredSecurityPreferences = SecurityPreferences{MaxXMLDepth: -1}
	test.AssertResult(t, nil, decode(10001))

	ConfiguredSecurityPreferences = SecurityPreferences{MaxXMLDepth: -2}
	test.AssertResult(t, "maximum XML depth must be -1 or greater", fmt.Sprint(decode(1)))
}
