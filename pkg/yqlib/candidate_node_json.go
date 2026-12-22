//go:build !yq_nojson

package yqlib

import (
	"bytes"
	"errors"
	"fmt"
	"io"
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

func (o *CandidateNode) UnmarshalJSON(data []byte) error {
	log.Debug("UnmarshalJSON")
	switch data[0] {
	case '{':
		log.Debug("UnmarshalJSON -  its a map!")
		// its a map
		o.Kind = MappingNode
		o.Tag = "!!map"

		dec := json.NewDecoder(bytes.NewReader(data))
		_, err := dec.Token() // open object
		if err != nil {
			return err
		}

		// cycle through k/v
		var tok json.Token
		for tok, err = dec.Token(); err == nil; tok, err = dec.Token() {
			// we can expect two types: string or Delim. Delim automatically means
			// that it is the closing bracket of the object, whereas string means
			// that there is another key.
			if _, ok := tok.(json.Delim); ok {
				break
			}

			childKey := o.CreateChild()
			childKey.IsMapKey = true
			childKey.Value = tok.(string)
			childKey.Kind = ScalarNode
			childKey.Tag = "!!str"

			childValue := o.CreateChild()
			childValue.Key = childKey

			if err := dec.Decode(childValue); err != nil {
				return err
			}
			o.Content = append(o.Content, childKey, childValue)
		}
		// unexpected error
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		return nil
	case '[':
		o.Kind = SequenceNode
		o.Tag = "!!seq"
		log.Debug("UnmarshalJSON -  its an array!")
		var children []*CandidateNode
		if err := json.Unmarshal(data, &children); err != nil {
			return err
		}
		// now we put the children into the content, and set a key value for them
		for i, child := range children {

			if child == nil {
				// need to represent it as a null scalar
				child = createScalarNode(nil, "null")
			}
			childKey := o.CreateChild()
			childKey.Kind = ScalarNode
			childKey.Tag = "!!int"
			childKey.Value = fmt.Sprintf("%v", i)
			childKey.IsMapKey = true

			child.Parent = o
			child.Key = childKey
			o.Content = append(o.Content, child)
		}
		return nil
	}
	log.Debug("UnmarshalJSON -  its a scalar!")
	// otherwise, must be a scalar
	var scalar interface{}
	err := json.Unmarshal(data, &scalar)

	if err != nil {
		return err
	}
	log.Debugf("UnmarshalJSON -  scalar is %v", scalar)

	return o.setScalarFromJson(scalar)

}

// maxJSONDepth is the nesting beyond which the JSON library rejects the output of a MarshalJSON method.
const maxJSONDepth = 10000

// MarshalJSON is for callers handing nodes to a JSON library. The yq encoder uses appendNodeAsJSON
// directly, so that the whole document is indented once rather than once per level.
func (o *CandidateNode) MarshalJSON() ([]byte, error) {
	// The line breaks and one space indent are what this method has always returned.
	const indent = " "
	buf := new(bytes.Buffer)

	switch o.Kind {
	case AliasNode:
		if err := appendNodeAsJSON(buf, o.Alias, "", indent); err != nil {
			return nil, err
		}
		buf.WriteByte('\n')
		return buf.Bytes(), nil
	case MappingNode:
		keys := newJSONNodeWriter(buf).scalars
		buf.WriteByte('{')
		for i := 0; i < len(o.Content); i += 2 {
			if err := keys.Encode(o.Content[i].Value); err != nil {
				return nil, err
			}
			buf.WriteByte(':')
			if err := appendNodeAsJSON(buf, o.Content[i+1], "", indent); err != nil {
				return nil, err
			}
			buf.WriteByte('\n')
			if i != len(o.Content)-2 {
				buf.WriteByte(',')
			}
		}
		buf.WriteByte('}')
		return buf.Bytes(), nil
	case SequenceNode:
		if len(o.Content) == 0 {
			return []byte("[]"), nil
		}
		buf.WriteByte('[')
		for i, child := range o.Content {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.WriteString("\n" + indent)
			if err := appendNodeAsJSON(buf, child, indent, indent); err != nil {
				return nil, err
			}
		}
		buf.WriteString("\n]\n")
		return buf.Bytes(), nil
	default:
		err := newJSONNodeWriter(buf).writeScalar(o)
		return buf.Bytes(), err
	}
}

// appendNodeAsJSON appends the node to buf as JSON, taking time proportional to the size of the output. It is
// on a single line when indent is empty; otherwise each line after the first starts with prefix and one indent
// per level.
func appendNodeAsJSON(buf *bytes.Buffer, node *CandidateNode, prefix string, indent string) error {
	if indent == "" {
		_, err := newJSONNodeWriter(buf).writeChild(node)
		return err
	}
	compact := new(bytes.Buffer)
	if _, err := newJSONNodeWriter(compact).writeChild(node); err != nil {
		return err
	}
	return json.Indent(buf, compact.Bytes(), prefix, indent)
}

// jsonNodeWriter writes a tree of nodes as compact JSON into one shared buffer.
type jsonNodeWriter struct {
	buf              *bytes.Buffer
	scalars          *json.Encoder
	expandingAliases map[*CandidateNode]bool
}

func newJSONNodeWriter(buf *bytes.Buffer) *jsonNodeWriter {
	scalars := json.NewEncoder(buf)
	scalars.SetEscapeHTML(false) // do not escape html chars e.g. &, <, >
	return &jsonNodeWriter{buf: buf, scalars: scalars}
}

// writeChild writes the node, returning how deeply its containers are nested. Errors are wrapped once per
// level, as the JSON library does when it calls MarshalJSON on each nested node.
func (w *jsonNodeWriter) writeChild(node *CandidateNode) (int, error) {
	if node == nil {
		w.buf.WriteString("null")
		return 0, nil
	}
	start := w.buf.Len()
	depth, err := w.writeNode(node)
	if err == nil && depth > maxJSONDepth {
		// let the JSON library report the error
		err = json.Compact(new(bytes.Buffer), w.buf.Bytes()[start:])
	}
	if err != nil {
		return depth, &json.MarshalerError{Type: reflect.TypeOf(node), Err: err}
	}
	return depth, nil
}

func (w *jsonNodeWriter) writeNode(node *CandidateNode) (int, error) {
	log.Debugf("MarshalJSON %v", NodeToString(node))
	switch node.Kind {
	case AliasNode:
		log.Debugf("MarshalJSON AliasNode")
		if w.expandingAliases[node.Alias] {
			return 0, errors.New("cannot expand cyclic YAML alias")
		}
		if w.expandingAliases == nil {
			w.expandingAliases = make(map[*CandidateNode]bool)
		}
		w.expandingAliases[node.Alias] = true
		depth, err := w.writeChild(node.Alias)
		delete(w.expandingAliases, node.Alias)
		return depth, err
	case MappingNode:
		log.Debugf("MarshalJSON MappingNode")
		maxChildDepth := 0
		w.buf.WriteByte('{')
		for i := 0; i < len(node.Content); i += 2 {
			if i > 0 {
				w.buf.WriteByte(',')
			}
			if err := w.scalars.Encode(node.Content[i].Value); err != nil {
				return 0, err
			}
			w.removeNewline()
			w.buf.WriteByte(':')
			childDepth, err := w.writeChild(node.Content[i+1])
			if err != nil {
				return 0, err
			}
			maxChildDepth = max(maxChildDepth, childDepth)
		}
		w.buf.WriteByte('}')
		return maxChildDepth + 1, nil
	case SequenceNode:
		log.Debugf("MarshalJSON SequenceNode, %v, len: %v", node.Content, len(node.Content))
		maxChildDepth := 0
		w.buf.WriteByte('[')
		for i, child := range node.Content {
			if i > 0 {
				w.buf.WriteByte(',')
			}
			childDepth, err := w.writeChild(child)
			if err != nil {
				return 0, err
			}
			maxChildDepth = max(maxChildDepth, childDepth)
		}
		w.buf.WriteByte(']')
		return maxChildDepth + 1, nil
	default:
		err := w.writeScalar(node)
		w.removeNewline()
		return 0, err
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
