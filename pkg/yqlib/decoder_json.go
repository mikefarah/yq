//go:build !yq_nojson

package yqlib

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/goccy/go-json"
)

type jsonDecoder struct {
	decoder json.Decoder
	// tokenErr is returned from then on, as reading tokens can stop part way through a document
	tokenErr error
}

func NewJSONDecoder() Decoder {
	return &jsonDecoder{}
}

func (dec *jsonDecoder) Init(reader io.Reader) error {
	dec.decoder = *json.NewDecoder(reader)
	dec.tokenErr = nil
	return nil
}

func (dec *jsonDecoder) Decode() (*CandidateNode, error) {
	maxDepth, err := ConfiguredSecurityPreferences.effectiveMaxNestingDepth()
	if err != nil {
		return nil, err
	}
	if maxDepth == unlimitedNestingDepth || maxDepth > jsonLibraryMaxDepth {
		if dec.tokenErr != nil {
			return nil, dec.tokenErr
		}
		node, err := dec.decodeTokens(maxDepth)
		dec.tokenErr = err
		return node, err
	}

	dataBucket := depthLimitedJSONNode{maxDepth: maxDepth}
	err = dec.decoder.Decode(&dataBucket)
	var syntaxError *json.SyntaxError
	if errors.As(err, &syntaxError) && strings.HasSuffix(syntaxError.Error(), "exceeded max depth") {
		return nil, &nestingDepthError{"JSON", maxDepth}
	}
	if err != nil {
		return nil, err
	}
	return &dataBucket.node, nil
}

// jsonLibraryMaxDepth is the nesting the JSON library always refuses to decode beyond, except by token.
const jsonLibraryMaxDepth = 10000

// depthLimitedJSONNode checks the nesting of a whole document before decoding it.
type depthLimitedJSONNode struct {
	node     CandidateNode
	maxDepth int
}

func (n *depthLimitedJSONNode) UnmarshalJSON(data []byte) error {
	if n.maxDepth < jsonLibraryMaxDepth && jsonNestingExceeds(data, n.maxDepth) {
		return &nestingDepthError{"JSON", n.maxDepth}
	}
	return n.node.UnmarshalJSON(data)
}

func jsonNestingExceeds(data []byte, maxDepth int) bool {
	depth := 0
	inString := false
	for i := 0; i < len(data); i++ {
		switch c := data[i]; {
		case inString && c == '\\':
			i++
		case c == '"':
			inString = !inString
		case inString:
		case c == '{' || c == '[':
			depth++
			if depth > maxDepth {
				return true
			}
		case c == '}' || c == ']':
			depth--
		}
	}
	return false
}

// unmarshalJSONCollection builds a map or array from JSON that the library has already validated and
// checked the nesting of.
func (o *CandidateNode) unmarshalJSONCollection(data []byte) error {
	dec := &jsonDecoder{decoder: *json.NewDecoder(bytes.NewReader(data))}
	token, err := dec.decoder.Token()
	if err != nil {
		return err
	}
	err = dec.decodeToken(o, token, unlimitedNestingDepth, 0)
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

// decodeTokens reads the next document token by token, which is the only way to get past the fixed nesting
// limit of the JSON library. It is only used when a limit above that is configured.
func (dec *jsonDecoder) decodeTokens(maxDepth int) (*CandidateNode, error) {
	token, err := dec.decoder.Token()
	if err != nil {
		return nil, err
	}
	node := &CandidateNode{}
	if err := dec.decodeToken(node, token, maxDepth, 0); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return node, nil
}

func (dec *jsonDecoder) decodeToken(node *CandidateNode, token json.Token, maxDepth int, depth int) error {
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return node.setScalarFromJson(token)
	}
	if maxDepth != unlimitedNestingDepth && depth >= maxDepth {
		return &nestingDepthError{"JSON", maxDepth}
	}
	if delimiter == '{' {
		node.Kind = MappingNode
		node.Tag = "!!map"
	} else {
		node.Kind = SequenceNode
		node.Tag = "!!seq"
	}

	for {
		token, err := dec.decoder.Token()
		if err != nil {
			return err
		}
		if token == json.Delim('}') || token == json.Delim(']') {
			return nil
		}
		key := node.CreateChild()
		key.IsMapKey = true
		key.Kind = ScalarNode
		if node.Kind == MappingNode {
			key.Tag = "!!str"
			key.Value = token.(string)
			node.Content = append(node.Content, key)
			if token, err = dec.decoder.Token(); err != nil {
				return err
			}
		} else {
			key.Tag = "!!int"
			key.Value = fmt.Sprintf("%v", len(node.Content))
		}
		value := node.CreateChild()
		value.Key = key
		if err := dec.decodeToken(value, token, maxDepth, depth+1); err != nil {
			return err
		}
		node.Content = append(node.Content, value)
	}
}
