//go:build !yq_nojson

package yqlib

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/goccy/go-json"
)

func (o *CandidateNode) setScalarFromJson(value interface{}) error {
	o.Kind = ScalarNode
	switch rawData := value.(type) {
	case nil:
		o.Tag = "!!null"
		o.Value = "null"
	case float64, float32:
		o.Value = fmt.Sprintf("%v", value)
		o.Tag = "!!float"
		// json decoder returns ints as float.
		if value == float64(int64(rawData.(float64))) {
			// aha it's an int disguised as a float
			o.Tag = "!!int"
			o.Value = fmt.Sprintf("%v", int64(value.(float64)))
		}
	case int, int64, int32:
		o.Value = fmt.Sprintf("%v", value)
		o.Tag = "!!int"
	case bool:
		o.Value = fmt.Sprintf("%v", value)
		o.Tag = "!!bool"
	case string:
		o.Value = rawData
		o.Tag = "!!str"
	default:
		return fmt.Errorf("unrecognised type :( %v", rawData)
	}
	return nil
}

// UnmarshalJSON reads maps and arrays token by token, in a single pass over data. Unmarshalling each child
// separately would copy it once per level of nesting.
func (o *CandidateNode) UnmarshalJSON(data []byte) error {
	log.Debug("UnmarshalJSON")
	if data[0] == '{' || data[0] == '[' {
		return o.unmarshalJSONCollection(data)
	}
	log.Debug("UnmarshalJSON -  its a scalar!")
	// otherwise, must be a scalar
	if isJSONIntegerLiteral(data) {
		// Decoding through float64 rounds integers wider than 2^53
		// (1234567890123456789 became 1234567890123456768), so keep the
		// literal as written. See #2795.
		o.Kind = ScalarNode
		o.Tag = "!!int"
		o.Value = string(data)
		return nil
	}
	var scalar interface{}
	err := json.Unmarshal(data, &scalar)

	if err != nil {
		return err
	}
	log.Debugf("UnmarshalJSON -  scalar is %v", scalar)

	return o.setScalarFromJson(scalar)

}

// MarshalJSON is for callers handing nodes to a JSON library, the yq encoder uses jsonNodeWriter directly.
func (o *CandidateNode) MarshalJSON() ([]byte, error) {
	maxDepth, err := ConfiguredSecurityPreferences.effectiveMaxNestingDepth()
	if err != nil {
		return nil, err
	}
	buf := new(bytes.Buffer)
	// The line breaks and one space indent are what this method has always returned.
	writer := newJSONNodeWriter(buf, " ", maxDepth)

	switch o.Kind {
	case MappingNode:
		// each value is laid out as a document of its own
		writer.outerDepth = 1
		buf.WriteByte('{')
		for i := 0; i < len(o.Content); i += 2 {
			if err := writer.scalars.Encode(o.Content[i].Value); err != nil {
				return nil, err
			}
			buf.WriteByte(':')
			if err := writer.writeChild(o.Content[i+1], 0); err != nil {
				return nil, wrapJSONError(o.Content[i+1], err)
			}
			buf.WriteByte('\n')
			if i != len(o.Content)-2 {
				buf.WriteByte(',')
			}
		}
		buf.WriteByte('}')
		return buf.Bytes(), nil
	case SequenceNode, AliasNode:
		if err := writer.writeNode(o, 0); err != nil {
			return nil, wrapJSONError(o, err)
		}
		if o.Kind == AliasNode || len(o.Content) > 0 {
			buf.WriteByte('\n')
		}
		return buf.Bytes(), nil
	default:
		err := writer.writeScalar(o)
		return buf.Bytes(), err
	}
}

// jsonNodeWriter writes a tree of nodes as JSON into one shared buffer, taking time proportional to the size
// of the output. The output is on a single line when indent is empty.
type jsonNodeWriter struct {
	buf              *bytes.Buffer
	scalars          *json.Encoder
	indent           string
	maxDepth         int
	outerDepth       int
	expandingAliases map[*CandidateNode]bool
}

func newJSONNodeWriter(buf *bytes.Buffer, indent string, maxDepth int) *jsonNodeWriter {
	scalars := json.NewEncoder(buf)
	scalars.SetEscapeHTML(false) // do not escape html chars e.g. &, <, >
	return &jsonNodeWriter{buf: buf, scalars: scalars, indent: indent, maxDepth: maxDepth}
}

// wrapJSONError adds the context the JSON library gives errors from MarshalJSON. It is added once, not once
// per level of nesting, so that messages stay readable. Nesting errors already name the format and flag.
func wrapJSONError(node *CandidateNode, err error) error {
	var depthError *nestingDepthError
	if errors.As(err, &depthError) {
		return depthError
	}
	return &json.MarshalerError{Type: reflect.TypeOf(node), Err: err}
}

// writeChild writes a node nested in depth collections.
func (w *jsonNodeWriter) writeChild(node *CandidateNode, depth int) error {
	if node == nil {
		w.buf.WriteString("null")
		return nil
	}
	return w.writeNode(node, depth)
}

func (w *jsonNodeWriter) writeNode(node *CandidateNode, depth int) error {
	log.Debugf("MarshalJSON %v", NodeToString(node))
	switch node.Kind {
	case AliasNode:
		log.Debugf("MarshalJSON AliasNode")
		if w.expandingAliases[node.Alias] {
			return errors.New("cannot expand cyclic YAML alias")
		}
		if w.expandingAliases == nil {
			w.expandingAliases = make(map[*CandidateNode]bool)
		}
		w.expandingAliases[node.Alias] = true
		err := w.writeChild(node.Alias, depth)
		delete(w.expandingAliases, node.Alias)
		return err
	case MappingNode:
		log.Debugf("MarshalJSON MappingNode")
		return w.writeCollection('{', '}', len(node.Content), 2, depth, func(i int) error {
			if err := w.scalars.Encode(node.Content[i].Value); err != nil {
				return err
			}
			w.removeNewline()
			w.buf.WriteByte(':')
			if w.indent != "" {
				w.buf.WriteByte(' ')
			}
			return w.writeChild(node.Content[i+1], depth+1)
		})
	case SequenceNode:
		log.Debugf("MarshalJSON SequenceNode, %v, len: %v", node.Content, len(node.Content))
		return w.writeCollection('[', ']', len(node.Content), 1, depth, func(i int) error {
			return w.writeChild(node.Content[i], depth+1)
		})
	default:
		err := w.writeScalar(node)
		w.removeNewline()
		return err
	}
}

func (w *jsonNodeWriter) writeCollection(open, closing byte, length, step, depth int, writeEntry func(i int) error) error {
	if w.maxDepth != unlimitedNestingDepth && w.outerDepth+depth >= w.maxDepth {
		return &nestingDepthError{"JSON", w.maxDepth}
	}
	w.buf.WriteByte(open)
	for i := 0; i < length; i += step {
		if i > 0 {
			w.buf.WriteByte(',')
		}
		w.startLine(depth + 1)
		if err := writeEntry(i); err != nil {
			return err
		}
	}
	if length > 0 {
		w.startLine(depth)
	}
	w.buf.WriteByte(closing)
	return nil
}

func (w *jsonNodeWriter) startLine(depth int) {
	if w.indent == "" {
		return
	}
	w.buf.WriteByte('\n')
	for i := 0; i < depth; i++ {
		w.buf.WriteString(w.indent)
	}
}

// writeScalar writes a node without children, followed by a newline unless it is a float literal.
func (w *jsonNodeWriter) writeScalar(node *CandidateNode) error {
	if node.Kind != ScalarNode {
		return w.scalars.Encode(nil)
	}
	log.Debugf("MarshalJSON ScalarNode")
	if node.guessTagFromCustomType() == "!!float" {
		if raw, ok := jsonFloatLiteral(node.Value); ok {
			w.buf.WriteString(raw)
			return nil
		}
	}
	value, err := node.GetValueRep()
	if err != nil {
		return err
	}
	return w.scalars.Encode(value)
}

func (w *jsonNodeWriter) removeNewline() {
	if written := w.buf.Bytes(); len(written) > 0 && written[len(written)-1] == '\n' {
		w.buf.Truncate(len(written) - 1)
	}
}

// jsonFloatLiteral returns a JSON-shaped representation of a YAML !!float scalar
// value, preserving the original textual form (e.g. "50.0" stays "50.0") whenever
// possible. The second return value is false when the value cannot be safely
// rendered as a JSON number (e.g. ".inf", ".nan", or anything that parses to a
// non-finite float); callers should fall back to the normal encoding path in
// that case, which preserves the existing behaviour for those inputs.
func jsonFloatLiteral(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return "", false
	}
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return "", false
	}
	if isJSONNumberLiteral(raw) {
		return raw, true
	}
	formatted := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(formatted, ".eE") {
		formatted += ".0"
	}
	return formatted, true
}

// isJSONNumberLiteral reports whether s is already a valid JSON number literal
// representing a fractional value (i.e. contains a "." or an exponent), so it
// can be emitted verbatim without round-tripping through a float64.
func isJSONNumberLiteral(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[i] == '-' {
		i++
		if i == len(s) {
			return false
		}
	}
	// integer part: 0 or [1-9][0-9]*
	if s[i] == '0' {
		i++
	} else if s[i] >= '1' && s[i] <= '9' {
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	} else {
		return false
	}
	hasFraction := false
	if i < len(s) && s[i] == '.' {
		hasFraction = true
		i++
		if i == len(s) || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	hasExponent := false
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		hasExponent = true
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if i == len(s) || s[i] < '0' || s[i] > '9' {
			return false
		}
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i != len(s) {
		return false
	}
	return hasFraction || hasExponent
}

// isJSONIntegerLiteral reports whether data is a plain JSON integer literal
// (an optional minus followed by digits), i.e. a number whose digits must not
// be rounded through a float64.
func isJSONIntegerLiteral(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	i := 0
	if data[0] == '-' {
		i = 1
		if len(data) == 1 {
			return false
		}
	}
	for ; i < len(data); i++ {
		if data[i] < '0' || data[i] > '9' {
			return false
		}
	}
	return true
}
