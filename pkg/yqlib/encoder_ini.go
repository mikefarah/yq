//go:build !yq_noini

package yqlib

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/go-ini/ini"
)

type iniEncoder struct {
	indentString string
}

// NewINIEncoder creates a new INI encoder
func NewINIEncoder() Encoder {
	// Hardcoded indent value of 0, meaning no additional spacing.
	return &iniEncoder{""}
}

// CanHandleAliases indicates whether the encoder supports aliases. INI does not support aliases.
func (ie *iniEncoder) CanHandleAliases() bool {
	return false
}

// PrintDocumentSeparator is a no-op since INI does not support multiple documents.
func (ie *iniEncoder) PrintDocumentSeparator(_ io.Writer) error {
	return nil
}

// PrintLeadingContent is a no-op since INI does not support leading content or comments at the encoder level.
func (ie *iniEncoder) PrintLeadingContent(_ io.Writer, _ string) error {
	return nil
}

// Encode converts a CandidateNode into INI format and writes it to the provided writer.
func (ie *iniEncoder) Encode(writer io.Writer, node *CandidateNode) error {
	log.Debugf("I need to encode %v", NodeToString(node))
	log.Debugf("kids %v", len(node.Content))

	if node.Kind == ScalarNode {
		return writeStringINI(writer, node.Value+"\n")
	}

	// Create a new INI configuration.
	cfg := ini.Empty()

	if node.Kind == MappingNode {
		// Default section for key-value pairs at the root level.
		defaultSection, err := cfg.NewSection(ini.DefaultSection)
		if err != nil {
			return err
		}

		// Process the node's content.
		for i := 0; i < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valueNode := node.Content[i+1]
			key := keyNode.Value

			switch valueNode.Kind {
			case ScalarNode:
				// Add key-value pair to the default section.
				if err := addINIKey(defaultSection, key, valueNode.Value); err != nil {
					return err
				}
			case MappingNode:
				// Create a new section for nested MappingNode.
				if strings.ContainsAny(key, "\r\n") {
					return fmt.Errorf("cannot use %q as an INI section name", key)
				}
				section, err := cfg.NewSection(key)
				if err != nil {
					return err
				}
				// Process nested key-value pairs.
				for j := 0; j < len(valueNode.Content); j += 2 {
					nestedKeyNode := valueNode.Content[j]
					nestedValueNode := valueNode.Content[j+1]
					if nestedValueNode.Kind == ScalarNode {
						if err := addINIKey(section, nestedKeyNode.Value, nestedValueNode.Value); err != nil {
							return err
						}
					} else {
						log.Debugf("Skipping nested non-scalar value for key %s: %v", nestedKeyNode.Value, nestedValueNode.Kind)
					}
				}
			default:
				log.Debugf("Skipping non-scalar value for key %s: %v", key, valueNode.Kind)
			}
		}
	} else {
		return fmt.Errorf("INI encoder supports only MappingNode at the root level, got %v", node.Kind)
	}

	// Use a buffer to store the INI output as the library doesn't support direct io.Writer with indent.
	var buffer bytes.Buffer
	_, err := cfg.WriteToIndent(&buffer, ie.indentString)
	if err != nil {
		return err
	}

	if err := verifyINI(cfg, buffer.Bytes()); err != nil {
		return err
	}

	// Write the buffer content to the provided writer.
	_, err = writer.Write(buffer.Bytes())
	return err
}

func addINIKey(section *ini.Section, name string, value string) error {
	if strings.ContainsAny(name, "\r\n") {
		return fmt.Errorf("cannot use %q as an INI key", name)
	}
	_, err := section.NewKey(name, value)
	return err
}

// verifyINI reads back what the INI library wrote. The library does not escape everything it writes, so some keys and
// values would otherwise add, change or hide other keys and sections.
func verifyINI(expected *ini.File, content []byte) error {
	// a trailing backslash only continues onto the next line in some parsers, and is common in Windows paths
	actual, err := ini.LoadSources(ini.LoadOptions{IgnoreContinuation: true}, content)
	if err != nil {
		return fmt.Errorf("cannot encode as INI, as the result would not be valid: %w", err)
	}

	actualSections := make(map[string]map[string]string)
	for _, section := range actual.Sections() {
		actualSections[section.Name()] = actualINIKeys(section)
	}
	for _, section := range expected.Sections() {
		actualKeys, exists := actualSections[section.Name()]
		if !exists {
			return fmt.Errorf("cannot encode section %q as INI, as it would not be read back correctly", section.Name())
		}
		expectedKeys := expectedINIKeys(section)
		for _, name := range slices.Sorted(maps.Keys(expectedKeys)) {
			actualValue, exists := actualKeys[name]
			if !exists || actualValue != expectedKeys[name] {
				return fmt.Errorf("cannot encode key %q in section %q as INI, as it would not be read back correctly", name, section.Name())
			}
		}
		if len(actualKeys) != len(expectedKeys) {
			return fmt.Errorf("cannot encode section %q as INI, as other keys would be added to it", section.Name())
		}
		delete(actualSections, section.Name())
	}
	if len(actualSections) > 0 {
		added := slices.Sorted(maps.Keys(actualSections))
		return fmt.Errorf("cannot encode as INI, as section %q would be added", added[0])
	}
	return nil
}

// expectedINIKeys returns the keys and values that a section should have when it is read back: keys starting with # or ;
// become comments unless the library quotes them, and "-" keys are numbered.
func expectedINIKeys(section *ini.Section) map[string]string {
	keys := make(map[string]string)
	numbered := 0
	for _, key := range section.Keys() {
		name := strings.TrimSpace(key.Name())
		isQuoted := strings.ContainsAny(name, "\"=:`")
		if name == "-" {
			numbered++
			name = fmt.Sprintf("#%d", numbered)
		} else if !isQuoted && (strings.HasPrefix(name, "#") || strings.HasPrefix(name, ";")) {
			continue
		}
		keys[name] = trimINIValue(key.Value())
	}
	return keys
}

func actualINIKeys(section *ini.Section) map[string]string {
	keys := make(map[string]string)
	for _, key := range section.Keys() {
		keys[strings.TrimSpace(key.Name())] = trimINIValue(key.Value())
	}
	return keys
}

// trimINIValue removes surrounding whitespace and quotes, which are not always kept when a value is read back.
func trimINIValue(value string) string {
	return strings.Trim(value, " \t\r\n\"'`")
}

// writeStringINI is a helper function to write a string to the provided writer for INI encoder.
func writeStringINI(writer io.Writer, content string) error {
	_, err := writer.Write([]byte(content))
	return err
}
