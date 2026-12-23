//go:build !yq_noini

package yqlib

import (
	"fmt"
	"io"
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

	references, err := newINIReferences(cfg)
	if err != nil {
		return nil, err
	}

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

// maxINIReferenceSteps matches the limit of the INI library.
const maxINIReferenceSteps = 99

// findINIReference returns the first match of the INI library's pattern, %\(([^)]+)\)s, or an empty string. Values are
// searched after every replacement, and a regular expression takes minutes for large ones.
func findINIReference(value string) string {
	for {
		start := strings.Index(value, "%(")
		if start < 0 {
			return ""
		}
		value = value[start:]
		end := strings.IndexByte(value, ')')
		if end < 0 {
			return ""
		}
		if end > len("%(") && strings.HasPrefix(value[end+1:], "s") {
			return value[:end+2]
		}
		value = value[end+1:]
	}
}

// iniReferences replaces references to other keys, such as %(name)s. It gives the same results as String() of the INI
// library, but limits how many bytes are written: each reference can multiply the length of a value, and each step
// rewrites all of it, so without a limit a few lines could use all of the available memory, or take minutes.
type iniReferences struct {
	file        *ini.File
	isUnlimited bool
	limit       int
	// remaining is shared by all values in the file. Each step uses the number of bytes by which the value is then
	// longer than in the file. Steps are free up to that length, as large files would otherwise reach the limit.
	remaining int64
	// keys is only built when a value has a reference
	keys *iniVisibleKeys
}

func newINIReferences(file *ini.File) (*iniReferences, error) {
	limit := ConfiguredSecurityPreferences.EffectiveMaxExpansionBytes()
	if limit < -1 {
		return nil, fmt.Errorf("expansion byte limit must be -1 or greater")
	}
	return &iniReferences{file: file, isUnlimited: limit == -1, limit: limit, remaining: int64(limit)}, nil
}

func (r *iniReferences) expand(section *ini.Section, key *ini.Key) (string, error) {
	value := key.Value()
	if !strings.Contains(value, "%") {
		return value, nil
	}
	for i := 0; i < maxINIReferenceSteps; i++ {
		reference := findINIReference(value)
		if reference == "" {
			break
		}
		name := reference[2 : len(reference)-2]
		if r.keys == nil {
			r.keys = newINIVisibleKeys(r.file)
		}
		target := r.keys.find(section, name)
		if target == nil || target == key {
			target = r.keys.find(r.keys.defaultSection, name)
			if target == nil {
				break
			}
		}
		// each occurrence takes up space in the value, so this can't overflow
		newLength := int64(len(value)) + int64(strings.Count(value, reference))*int64(len(target.Value())-len(reference))
		if growth := newLength - int64(len(key.Value())); !r.isUnlimited && growth > 0 {
			if growth > r.remaining {
				return "", fmt.Errorf("replacing INI references such as %%(name)s exceeds the limit of %d bytes, reached at key %q in section %q; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)", r.limit, key.Name(), section.Name())
			}
			r.remaining -= growth
		}
		value = strings.ReplaceAll(value, reference, target.Value())
	}
	return value, nil
}

// iniVisibleKeys finds the key that a name refers to in a section: the section's own key or, failing that, the key of
// its nearest existing parent (a.b, then a, for [a.b.c]). It gives the same results as GetKey() of the INI library,
// which tries every parent name on every call, and so is very slow for names with thousands of parts.
//
// Sorting the sections puts each one straight before all of its children, so a key is visible from its own section up
// to the end of the last child, except where a child has a key of the same name.
type iniVisibleKeys struct {
	// positions has the place of each section in the sorted order. The keys aren't names, as those can be very long.
	positions map[*ini.Section]int
	// changes has, for each key name, the positions from which it refers to another key
	changes map[string][]iniVisibleKeyChange
	// defaultSection has the keys at the top level
	defaultSection *ini.Section
}

type iniVisibleKeyChange struct {
	position int
	key      *ini.Key // nil when there is no such key
}

func newINIVisibleKeys(file *ini.File) *iniVisibleKeys {
	type scope struct {
		section *ini.Section
		// path ends with a dot, so it is a prefix of the paths of all children, and of nothing else
		path  string
		keys  []*ini.Key
		outer []*ini.Key // the keys that were visible before this section's keys
	}
	sections := file.Sections()
	scopes := make([]scope, 0, len(sections)+1)
	for _, section := range sections {
		scopes = append(scopes, scope{section: section, path: section.Name() + ".", keys: section.Keys()})
		if section.Name() == ini.DefaultSection {
			// an empty name also means the default section, which makes it the parent of sections such as [.a]
			scopes = append(scopes, scope{section: section, path: ".", keys: section.Keys()})
		}
	}
	sort.Slice(scopes, func(i, j int) bool { return scopes[i].path < scopes[j].path })

	visible := &iniVisibleKeys{positions: make(map[*ini.Section]int, len(sections)), changes: make(map[string][]iniVisibleKeyChange), defaultSection: file.Section("")}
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
		visible.positions[current.section] = position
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
func (v *iniVisibleKeys) find(section *ini.Section, name string) *ini.Key {
	changes := v.changes[name]
	position := v.positions[section]
	next := sort.Search(len(changes), func(i int) bool { return changes[i].position > position })
	if next == 0 {
		return nil
	}
	return changes[next-1].key
}
