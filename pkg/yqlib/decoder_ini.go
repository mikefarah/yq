//go:build !yq_noini

package yqlib

import (
	"fmt"
	"io"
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
// rewrites all of it, so without a limit a few lines could use all of the available memory, or take minutes. The time to
// look up names is not limited.
type iniReferences struct {
	file        *ini.File
	isUnlimited bool
	limit       int
	// remaining is shared by all values in the file. Each step uses the number of bytes by which the value is then
	// longer than in the file. Steps are free up to that length, as large files would otherwise reach the limit.
	remaining int64
}

func newINIReferences(file *ini.File) (*iniReferences, error) {
	limit := ConfiguredSecurityPreferences.EffectiveMaxExpansionBytes()
	if limit < -1 {
		return nil, fmt.Errorf("expansion byte limit must be -1 or greater")
	}
	return &iniReferences{file: file, isUnlimited: limit == -1, limit: limit, remaining: int64(limit)}, nil
}

func (r *iniReferences) expand(section *ini.Section, key *ini.Key) (string, error) {
	if r.isUnlimited {
		return key.String(), nil
	}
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
		target, err := section.GetKey(name)
		if err != nil || target == key {
			target, err = r.file.Section("").GetKey(name)
			if err != nil {
				break
			}
		}
		// each occurrence takes up space in the value, so this can't overflow
		newLength := int64(len(value)) + int64(strings.Count(value, reference))*int64(len(target.Value())-len(reference))
		if growth := newLength - int64(len(key.Value())); growth > 0 {
			if growth > r.remaining {
				return "", fmt.Errorf("replacing INI references such as %%(name)s exceeds the limit of %d bytes, reached at key %q in section %q; use --security-max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)", r.limit, key.Name(), section.Name())
			}
			r.remaining -= growth
		}
		value = strings.ReplaceAll(value, reference, target.Value())
	}
	return value, nil
}
