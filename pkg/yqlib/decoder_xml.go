//go:build !yq_noxml

package yqlib

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html/charset"
)

type xmlDecoder struct {
	reader       io.Reader
	readAnything bool
	finished     bool
	prefs        XmlPreferences
}

func NewXMLDecoder(prefs XmlPreferences) Decoder {
	return &xmlDecoder{
		finished: false,
		prefs:    prefs,
	}
}

func (dec *xmlDecoder) Init(reader io.Reader) error {
	dec.reader = reader
	dec.readAnything = false
	dec.finished = false
	return nil
}

// The CandidateNode AddChild and AddKeyValueChild functions deep copy what they are
// given. As the tree is built from the leaves up, that would copy each subtree once per
// ancestor, taking quadratic time for deeply nested documents. Nodes created by this
// decoder are not referenced anywhere else, so they can be attached directly.

func attachXMLKeyValue(parent *CandidateNode, key *CandidateNode, value *CandidateNode) {
	key.SetParent(parent)
	key.IsMapKey = true

	value.SetParent(parent)
	value.Key = key

	parent.Content = append(parent.Content, key, value)
}

func attachXMLSequenceItem(parent *CandidateNode, value *CandidateNode) {
	index := len(parent.Content)
	key := createScalarNode(index, strconv.Itoa(index))
	key.SetParent(parent)

	value.SetParent(parent)
	value.Key = key

	parent.Content = append(parent.Content, value)
}

func (dec *xmlDecoder) createSequence(nodes []*xmlNode) (*CandidateNode, error) {
	yamlNode := &CandidateNode{Kind: SequenceNode, Tag: "!!seq"}
	for _, child := range nodes {
		yamlChild, err := dec.convertToYamlNode(child)
		if err != nil {
			return nil, err
		}
		attachXMLSequenceItem(yamlNode, yamlChild)
	}

	return yamlNode, nil
}

var decoderCommentPrefix = regexp.MustCompile(`(^|\n)([[:alpha:]])`)

func (dec *xmlDecoder) processComment(c string) string {
	if c == "" {
		return ""
	}
	//need to replace "cat " with "# cat"
	// "\ncat\n" with "\n cat\n"
	// ensure non-empty comments starting with newline have a space in front

	replacement := decoderCommentPrefix.ReplaceAllString(c, "$1 $2")
	replacement = "#" + strings.ReplaceAll(strings.TrimRight(replacement, " "), "\n", "\n#")
	return replacement
}

func (dec *xmlDecoder) createMap(n *xmlNode) (*CandidateNode, error) {
	log.Debugf("createMap: headC: %v, lineC: %v, footC: %v", n.HeadComment, n.LineComment, n.FootComment)
	yamlNode := &CandidateNode{Kind: MappingNode, Tag: "!!map"}

	if len(n.Data) > 0 {
		log.Debugf("creating content node for map: %v", dec.prefs.ContentName)
		label := dec.prefs.ContentName
		labelNode := createScalarNode(label, label)
		labelNode.HeadComment = dec.processComment(n.HeadComment.String())
		labelNode.LineComment = dec.processComment(n.LineComment.String())
		labelNode.FootComment = dec.processComment(n.FootComment.String())
		attachXMLKeyValue(yamlNode, labelNode, dec.createValueNodeFromData(n.Data))
	}

	for i, keyValuePair := range n.Children {
		label := keyValuePair.K
		children := keyValuePair.V
		labelNode := createScalarNode(label, label)
		var valueNode *CandidateNode
		var err error

		if i == 0 {
			log.Debugf("head comment here")
			labelNode.HeadComment = dec.processComment(n.HeadComment.String())

		}
		log.Debugf("label=%v, i=%v, keyValuePair.FootComment: %v", label, i, keyValuePair.FootComment)
		labelNode.FootComment = dec.processComment(keyValuePair.FootComment)

		log.Debugf("len of children in %v is %v", label, len(children))
		if len(children) > 1 {
			valueNode, err = dec.createSequence(children)
			if err != nil {
				return nil, err
			}
		} else {
			// comment hack for maps of scalars
			// if the value is a scalar, the head comment of the scalar needs to go on the key?
			// add tests for <z/> as well as multiple <ds> of inputXmlWithComments > yaml
			if len(children[0].Children) == 0 && len(children[0].HeadComment) > 0 {
				if len(children[0].Data) > 0 {

					log.Debugf("scalar comment hack, currentlabel [%v]", labelNode.HeadComment)
					labelNode.HeadComment = joinComments([]string{labelNode.HeadComment, strings.TrimSpace(children[0].HeadComment.String())}, "\n")
					children[0].HeadComment = nil
				} else {
					// child is null, put the headComment as a linecomment for reasons
					children[0].LineComment = children[0].HeadComment
					children[0].HeadComment = nil
				}
			}
			valueNode, err = dec.convertToYamlNode(children[0])
			if err != nil {
				return nil, err
			}
		}
		attachXMLKeyValue(yamlNode, labelNode, valueNode)
	}

	return yamlNode, nil
}

func (dec *xmlDecoder) createValueNodeFromData(values []string) *CandidateNode {
	switch len(values) {
	case 0:
		return createScalarNode(nil, "")
	case 1:
		return createScalarNode(values[0], values[0])
	default:
		sequence := &CandidateNode{Kind: SequenceNode, Tag: "!!seq"}
		for _, value := range values {
			attachXMLSequenceItem(sequence, createScalarNode(value, value))
		}
		return sequence
	}
}

func (dec *xmlDecoder) convertToYamlNode(n *xmlNode) (*CandidateNode, error) {
	if len(n.Children) > 0 {
		return dec.createMap(n)
	}

	scalar := dec.createValueNodeFromData(n.Data)

	log.Debugf("scalar (%v), headC: %v, lineC: %v, footC: %v", scalar.Tag, n.HeadComment, n.LineComment, n.FootComment)
	scalar.HeadComment = dec.processComment(n.HeadComment.String())
	scalar.LineComment = dec.processComment(n.LineComment.String())
	if scalar.Tag == "!!seq" {
		scalar.Content[0].HeadComment = scalar.LineComment
		scalar.LineComment = ""
	}

	scalar.FootComment = dec.processComment(n.FootComment.String())

	return scalar, nil
}

func (dec *xmlDecoder) Decode() (*CandidateNode, error) {
	if dec.finished {
		return nil, io.EOF
	}
	root := &xmlNode{}
	// cant use xj - it doesn't keep map order.
	err := dec.decodeXML(root)

	if err != nil {
		return nil, err
	}
	firstNode, err := dec.convertToYamlNode(root)

	if err != nil {
		return nil, err
	} else if firstNode.Tag == "!!null" {
		dec.finished = true
		if dec.readAnything {
			return nil, io.EOF
		}
	}
	dec.readAnything = true
	dec.finished = true

	return firstNode, nil
}

// xmlComment accumulates comments in place, so that adding many of them to the same
// node does not rebuild the whole comment each time.
type xmlComment []byte

func (c *xmlComment) add(comment string) {
	if comment == "" {
		return
	}
	if len(*c) > 0 {
		*c = append(*c, ' ')
	}
	*c = append(*c, comment...)
}

func (c xmlComment) String() string {
	return string(c)
}

type xmlNode struct {
	Children    []*xmlChildrenKv
	HeadComment xmlComment
	FootComment xmlComment
	LineComment xmlComment
	Data        []string

	// indexes Children by key; Children remains the source of truth for ordering
	childrenByKey map[string]*xmlChildrenKv
}

type xmlChildrenKv struct {
	K           string
	V           []*xmlNode
	FootComment string
}

// AddChild appends a node to the list of children
func (n *xmlNode) AddChild(s string, c *xmlNode) {
	log.Debugf("looking for %s", s)
	// see if we can find an existing entry to add to
	if childEntry, exists := n.childrenByKey[s]; exists {
		log.Debugf("found it, appending an entry%s", s)
		childEntry.V = append(childEntry.V, c)
		log.Debugf("yay len of children in %v is %v", s, len(childEntry.V))
		return
	}
	log.Debugf("not there, making a new one %s", s)
	if n.childrenByKey == nil {
		n.childrenByKey = make(map[string]*xmlChildrenKv)
	}
	newEntry := &xmlChildrenKv{K: s, V: []*xmlNode{c}}
	n.childrenByKey[s] = newEntry
	n.Children = append(n.Children, newEntry)
}

// raw tokens are not checked for matching tags, so there can be more end elements than
// start elements. Trailing ones are tolerated, but nothing can be added after them.
var errXMLUnexpectedEndElement = errors.New("invalid XML: encountered content after an unexpected end element")

type element struct {
	parent *element
	n      *xmlNode
	label  string
	state  string
	depth  int
}

// this code is heavily based on https://github.com/basgys/goxml2json
// main changes are to decode into a structure that preserves the original order
// of the map keys.
func (dec *xmlDecoder) decodeXML(root *xmlNode) error {
	maxDepth := dec.prefs.MaxDepth
	if maxDepth == 0 {
		maxDepth = DefaultMaxXMLDepth
	}
	if maxDepth < -1 {
		return errors.New("maximum XML depth must be positive, or -1 to disable the limit")
	}

	xmlDec := xml.NewDecoder(dec.reader)
	xmlDec.Strict = dec.prefs.StrictMode
	// That will convert the charset if the provided XML is non-UTF-8
	xmlDec.CharsetReader = charset.NewReaderLabel

	started := false

	// Create first element from the root node
	elem := &element{
		parent: nil,
		n:      root,
	}

	getToken := func() (xml.Token, error) {
		if dec.prefs.UseRawToken {
			return xmlDec.RawToken()
		}
		return xmlDec.Token()
	}

	for {
		t, e := getToken()
		if e != nil && !errors.Is(e, io.EOF) {
			return e
		}
		if t == nil {
			break
		}

		switch se := t.(type) {
		case xml.StartElement:
			if elem == nil {
				return errXMLUnexpectedEndElement
			}
			if maxDepth != -1 && elem.depth >= maxDepth {
				return fmt.Errorf("XML nesting exceeds the limit of %d levels; use --xml-max-depth=-1 to disable the limit (unsafe for untrusted input)", maxDepth)
			}
			log.Debugf("start element %v", se.Name.Local)
			elem.state = "started"
			// Build new a new current element and link it to its parent
			var label = se.Name.Local
			if dec.prefs.KeepNamespace {
				if se.Name.Space != "" {
					label = se.Name.Space + ":" + se.Name.Local
				}
			}
			elem = &element{
				parent: elem,
				n:      &xmlNode{},
				label:  label,
				depth:  elem.depth + 1,
			}

			// Extract attributes as children
			for _, a := range se.Attr {
				if dec.prefs.KeepNamespace {
					if a.Name.Space != "" {
						a.Name.Local = a.Name.Space + ":" + a.Name.Local
					}
				}
				elem.n.AddChild(dec.prefs.AttributePrefix+a.Name.Local, &xmlNode{Data: []string{a.Value}})
			}
		case xml.CharData:

			// Extract XML data (if any)
			newBit := trimNonGraphic(string(se))
			if !started && len(newBit) > 0 {
				return fmt.Errorf("invalid XML: Encountered chardata [%v] outside of XML node", newBit)
			}

			if len(newBit) > 0 {
				if elem == nil {
					return errXMLUnexpectedEndElement
				}
				elem.n.Data = append(elem.n.Data, newBit)
				elem.state = "chardata"
				log.Debugf("chardata [%v] for %v", elem.n.Data, elem.label)
			}
		case xml.EndElement:
			if elem == nil {
				log.Debug("no element, probably bad xml")
				continue
			}
			log.Debugf("end element %v", elem.label)
			elem.state = "finished"
			// And add it to its parent list
			if elem.parent != nil {
				elem.parent.n.AddChild(elem.label, elem.n)
			}

			// Then change the current element to its parent
			elem = elem.parent
		case xml.Comment:
			if elem == nil {
				return errXMLUnexpectedEndElement
			}
			commentStr := string(xml.CharData(se))
			switch elem.state {
			case "started":
				applyFootComment(elem, commentStr)

			case "chardata":
				log.Debugf("got a line comment for (%v) %v: [%v]", elem.state, elem.label, commentStr)
				elem.n.LineComment.add(commentStr)
			default:
				log.Debugf("got a head comment for (%v) %v: [%v]", elem.state, elem.label, commentStr)
				elem.n.HeadComment.add(commentStr)
			}

		case xml.ProcInst:
			if !dec.prefs.SkipProcInst {
				if elem == nil {
					return errXMLUnexpectedEndElement
				}
				elem.n.AddChild(dec.prefs.ProcInstPrefix+se.Target, &xmlNode{Data: []string{string(se.Inst)}})
			}
		case xml.Directive:
			if !dec.prefs.SkipDirectives {
				if elem == nil {
					return errXMLUnexpectedEndElement
				}
				elem.n.AddChild(dec.prefs.DirectiveName, &xmlNode{Data: []string{string(se)}})
			}
		}
		started = true
	}

	return nil
}

func applyFootComment(elem *element, commentStr string) {

	// first lets try to put the comment on the last child
	if len(elem.n.Children) > 0 {
		lastChildIndex := len(elem.n.Children) - 1
		childKv := elem.n.Children[lastChildIndex]
		log.Debugf("got a foot comment, putting on last child for %v: [%v]", childKv.K, commentStr)
		// if it's an array of scalars, put the foot comment on the scalar itself
		if len(childKv.V) > 0 && len(childKv.V[0].Children) == 0 {
			nodeToUpdate := childKv.V[len(childKv.V)-1]
			nodeToUpdate.FootComment.add(commentStr)
		} else {
			childKv.FootComment = joinComments([]string{elem.n.FootComment.String(), commentStr}, " ")
		}
	} else {
		log.Debugf("got a foot comment for %v: [%v]", elem.label, commentStr)
		elem.n.FootComment.add(commentStr)
	}
}

func joinComments(rawStrings []string, joinStr string) string {
	stringsToJoin := make([]string, 0)
	for _, str := range rawStrings {
		if str != "" {
			stringsToJoin = append(stringsToJoin, str)
		}
	}
	return strings.Join(stringsToJoin, joinStr)
}

// trimNonGraphic returns a slice of the string s, with all leading and trailing
// non graphic characters and spaces removed.
//
// Graphic characters include letters, marks, numbers, punctuation, symbols,
// and spaces, from categories L, M, N, P, S, Zs.
// Spacing characters are set by category Z and property Pattern_White_Space.
func trimNonGraphic(s string) string {
	if s == "" {
		return s
	}

	var first *int
	var last int
	for i, r := range []rune(s) {
		if !unicode.IsGraphic(r) || unicode.IsSpace(r) {
			continue
		}

		if first == nil {
			f := i // copy i
			first = &f
			last = i
		} else {
			last = i
		}
	}

	// If first is nil, it means there are no graphic characters
	if first == nil {
		return ""
	}

	return string([]rune(s)[*first : last+1])
}
