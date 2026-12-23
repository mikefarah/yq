//go:build !yq_noini

package yqlib

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/go-ini/ini"
)

type iniDecoder struct {
	reader   io.Reader
	finished bool // Flag to signal completion of processing
	prefs    INIPreferences
}

func NewINIDecoder(prefs INIPreferences) Decoder {
	return &iniDecoder{
		finished: false, // Initialise the flag as false
		prefs:    prefs,
	}
}

func (dec *iniDecoder) Init(reader io.Reader) error {
	// Store the reader for use in Decode
	dec.reader = reader
	dec.finished = false
	return nil
}

func (dec *iniDecoder) Decode() (*CandidateNode, error) {
	// If processing is already finished, return io.EOF
	if dec.finished {
		return nil, io.EOF
	}

	// Read all content from the stored reader
	content, err := io.ReadAll(dec.reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read INI content: %w", err)
	}

	// Parse the INI content
	loadOpts := ini.LoadOptions{
		PreserveSurroundedQuote: dec.prefs.PreserveSurroundedQuote,
		KeyValueDelimiters:      dec.prefs.KeyValueDelimiters,
	}
	cfg, err := ini.LoadSources(loadOpts, content)
	if err != nil {
		return nil, fmt.Errorf("failed to parse INI content: %w", err)
	}

	references := newINIReferences(cfg, dec.prefs.MaxExpansionSize)

	// Create a root CandidateNode as a MappingNode (since INI is key-value based)
	root := &CandidateNode{
		Kind:  MappingNode,
		Tag:   "!!map",
		Value: "",
	}

	// Process each section in the INI file
	for _, section := range cfg.Sections() {
		sectionName := section.Name()

		if sectionName == ini.DefaultSection {
			// For the default section, add key-value pairs directly to the root node
			for _, key := range section.Keys() {
				keyName := key.Name()
				keyValue, err := references.expand(section, key)
				if err != nil {
					return nil, err
				}

				// Create a key node (scalar for the key name)
				keyNode := createStringScalarNode(keyName)
				// Create a value node (scalar for the value)
				valueNode := createStringScalarNode(keyValue)

				// Add key-value pair to the root node
				root.AddKeyValueChild(keyNode, valueNode)
			}
		} else {
			// For named sections, create a nested map
			sectionNode := &CandidateNode{
				Kind:  MappingNode,
				Tag:   "!!map",
				Value: "",
			}

			// Add key-value pairs to the section node
			for _, key := range section.Keys() {
				keyName := key.Name()
				keyValue, err := references.expand(section, key)
				if err != nil {
					return nil, err
				}

				// Create a key node (scalar for the key name)
				keyNode := createStringScalarNode(keyName)
				// Create a value node (scalar for the value)
				valueNode := createStringScalarNode(keyValue)

				// Add key-value pair to the section node
				sectionNode.AddKeyValueChild(keyNode, valueNode)
			}

			// Create a key node for the section name
			sectionKeyNode := createStringScalarNode(sectionName)
			// Add the section as a nested map to the root node
			root.AddKeyValueChild(sectionKeyNode, sectionNode)
		}
	}

	// Set the finished flag to true to prevent further Decode calls
	dec.finished = true

	// Return the root node
	return root, nil
}

// iniReferencePattern and maxINIReferenceSteps match those of the INI library.
var iniReferencePattern = regexp.MustCompile(`%\(([^)]+)\)s`)

const maxINIReferenceSteps = 99

// iniReferences replaces references to other keys, such as %(name)s. It gives the same results as String() of the INI
// library, but limits their size: each reference can multiply the length of a value, so without a limit a few lines
// could use all of the available memory.
type iniReferences struct {
	file        *ini.File
	isUnlimited bool
	limit       int
	// remaining is how many more bytes the values in the file can grow by
	remaining int
	// keys is only built when a value has a reference
	keys *iniVisibleKeys
}

func newINIReferences(file *ini.File, maxExpansionSize int) *iniReferences {
	if maxExpansionSize == 0 {
		maxExpansionSize = DefaultMaxINIExpansionSize
	}
	return &iniReferences{file: file, isUnlimited: maxExpansionSize < 0, limit: maxExpansionSize, remaining: maxExpansionSize}
}

func (r *iniReferences) expand(section *ini.Section, key *ini.Key) (string, error) {
	value := key.Value()
	if !strings.Contains(value, "%") {
		return value, nil
	}
	growth := 0
	for i := 0; i < maxINIReferenceSteps; i++ {
		reference := iniReferencePattern.FindString(value)
		if reference == "" {
			break
		}
		name := reference[2 : len(reference)-2]
		if r.keys == nil {
			r.keys = newINIVisibleKeys(r.file)
		}
		target := r.keys.find(section.Name(), name)
		if target == nil || target == key {
			target = r.keys.find("", name)
			if target == nil {
				break
			}
		}
		// each occurrence takes up space in the value, so this can't overflow
		newLength := int64(len(value)) + int64(strings.Count(value, reference))*int64(len(target.Value())-len(reference))
		if newGrowth := newLength - int64(len(key.Value())); !r.isUnlimited && newGrowth > int64(growth) {
			if newGrowth > int64(r.remaining) {
				return "", fmt.Errorf("INI references such as %%(name)s add more than %d bytes, reached at key %q in section %q; use --ini-max-expansion-size=-1 to disable the limit (unsafe for untrusted input)", r.limit, key.Name(), section.Name())
			}
			growth = int(newGrowth)
		}
		value = strings.ReplaceAll(value, reference, target.Value())
	}
	// this uses the largest size, as values can shrink again
	r.remaining -= growth
	return value, nil
}

// iniVisibleKeys finds the key that a name refers to in a section: the section's own key or, failing that, the key of
// its nearest existing parent (a.b, then a, for [a.b.c]). It gives the same results as GetKey() of the INI library,
// which tries every parent name on every call, and so is very slow for names with thousands of parts.
//
// Sorting the sections puts each one straight before all of its children, so a key is visible from its own section up
// to the end of the last child, except where a child has a key of the same name.
type iniVisibleKeys struct {
	// positions has the place of each section in the sorted order
	positions map[string]int
	// changes has, for each key name, the positions from which it refers to another key
	changes map[string][]iniVisibleKeyChange
}

type iniVisibleKeyChange struct {
	position int
	key      *ini.Key // nil when there is no such key
}

func newINIVisibleKeys(file *ini.File) *iniVisibleKeys {
	type scope struct {
		name string
		// path ends with a dot, so it is a prefix of the paths of all children, and of nothing else
		path  string
		keys  []*ini.Key
		outer []*ini.Key // the keys that were visible before this section's keys
	}
	sections := file.Sections()
	scopes := make([]scope, 0, len(sections)+1)
	for _, section := range sections {
		scopes = append(scopes, scope{name: section.Name(), path: section.Name() + ".", keys: section.Keys()})
		if section.Name() == ini.DefaultSection {
			// an empty name also means the default section, which makes it the parent of sections such as [.a]
			scopes = append(scopes, scope{name: "", path: ".", keys: section.Keys()})
		}
	}
	sort.Slice(scopes, func(i, j int) bool { return scopes[i].path < scopes[j].path })

	visible := &iniVisibleKeys{positions: make(map[string]int, len(scopes)), changes: make(map[string][]iniVisibleKeyChange)}
	var open []*scope
	for position := range scopes {
		current := &scopes[position]
		for len(open) > 0 && !strings.HasPrefix(current.path, open[len(open)-1].path) {
			closed := open[len(open)-1]
			open = open[:len(open)-1]
			for i, key := range closed.keys {
				visible.change(key.Name(), position, closed.outer[i])
			}
		}
		visible.positions[current.name] = position
		current.outer = make([]*ini.Key, len(current.keys))
		for i, key := range current.keys {
			current.outer[i] = visible.latest(key.Name())
			visible.change(key.Name(), position, key)
		}
		open = append(open, current)
	}
	return visible
}

func (v *iniVisibleKeys) change(name string, position int, key *ini.Key) {
	v.changes[name] = append(v.changes[name], iniVisibleKeyChange{position: position, key: key})
}

func (v *iniVisibleKeys) latest(name string) *ini.Key {
	changes := v.changes[name]
	if len(changes) == 0 {
		return nil
	}
	return changes[len(changes)-1].key
}

// find returns nil when neither the section nor its parents have the key.
func (v *iniVisibleKeys) find(sectionName string, name string) *ini.Key {
	changes := v.changes[name]
	position := v.positions[sectionName]
	next := sort.Search(len(changes), func(i int) bool { return changes[i].position > position })
	if next == 0 {
		return nil
	}
	return changes[next-1].key
}
