//go:build !yq_noini

package yqlib

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/go-ini/ini"
)

type iniEncoder struct {
	indentString        string
	allowUnsafeEncoding bool
}

// NewINIEncoder creates a new INI encoder, using ConfiguredINIPreferences.
func NewINIEncoder() Encoder {
	// Hardcoded indent value of 0, meaning no additional spacing.
	return &iniEncoder{"", ConfiguredINIPreferences.SecurityAllowUnsafeEncoding}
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
		// a root mapping called DEFAULT is the same section as the root scalars, so names are tracked by section name
		sectionNames := map[string]map[string]string{ini.DefaultSection: {}}
		for i := 0; i < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valueNode := node.Content[i+1]
			key := keyNode.Value

			switch valueNode.Kind {
			case ScalarNode:
				// Add key-value pair to the default section.
				if err := ie.addKey(defaultSection, sectionNames[ini.DefaultSection], key, valueNode.Value); err != nil {
					return err
				}
			case MappingNode:
				// Create a new section for nested MappingNode.
				section, err := cfg.NewSection(key)
				if err != nil {
					return err
				}
				if !ie.allowUnsafeEncoding && (strings.ContainsAny(key, "\r\n") || !isReadBackCorrectly(key, "", "")) {
					return unsafeINIError("cannot use %q as an INI section name", key)
				}
				// Process nested key-value pairs.
				names, exists := sectionNames[key]
				if !exists {
					names = make(map[string]string)
					sectionNames[key] = names
				}
				for j := 0; j < len(valueNode.Content); j += 2 {
					nestedKeyNode := valueNode.Content[j]
					nestedValueNode := valueNode.Content[j+1]
					if nestedValueNode.Kind == ScalarNode {
						if err := ie.addKey(section, names, nestedKeyNode.Value, nestedValueNode.Value); err != nil {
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

	if !ie.allowUnsafeEncoding {
		if err := checkINIKeysTogether(cfg); err != nil {
			return err
		}
	}

	// Use a buffer to store the INI output as the library doesn't support direct io.Writer with indent.
	var buffer bytes.Buffer
	_, err := cfg.WriteToIndent(&buffer, ie.indentString)
	if err != nil {
		return err
	}

	// Write the buffer content to the provided writer.
	_, err = writer.Write(buffer.Bytes())
	return err
}

func (ie *iniEncoder) addKey(section *ini.Section, names map[string]string, name string, value string) error {
	if _, err := section.NewKey(name, value); err != nil || ie.allowUnsafeEncoding {
		return err
	}
	return checkINIKey(section.Name(), names, name, value)
}

// unsafeINIError is used for everything that SecurityAllowUnsafeEncoding allows.
func unsafeINIError(format string, args ...interface{}) error {
	return fmt.Errorf("%w; use --security-allow-unsafe-ini-encoding to write it anyway (unsafe for untrusted input)", fmt.Errorf(format, args...))
}

func checkINIKey(sectionName string, names map[string]string, name string, value string) error {
	if strings.ContainsAny(name, "\r\n") {
		return unsafeINIError("cannot use %q as an INI key", name)
	}
	trimmedName := strings.TrimSpace(name)
	// comments are not read back as keys, and the library numbers "-" keys
	if existing, exists := names[trimmedName]; exists && existing != name && trimmedName != "-" && !isINIComment(name) {
		return unsafeINIError("cannot encode keys %q and %q as INI, as they would be read back as the same key", existing, name)
	}
	isFirstKey := len(names) == 0
	names[trimmedName] = name

	// some parsers treat a carriage return as a line break, but the library does not quote it like one
	if strings.Contains(strings.TrimSuffix(strings.ReplaceAll(value, "\r\n", "\n"), "\r"), "\r") {
		return unsafeINIError("cannot encode the value of key %q as INI: it contains a carriage return without a line feed", name)
	}
	valueToCheck := value
	if lastLine := strings.LastIndex(value, "\n"); lastLine >= 0 {
		// multiline values are written between triple quotes, and end at the first line that contains them
		if strings.Contains(value[:lastLine], `"""`) {
			return unsafeINIError("cannot encode the value of key %q as INI: multiline values cannot contain triple quotes before the last line", name)
		}
		if isINIComment(name) {
			return unsafeINIError("cannot encode the value of key %q as INI: the key is read as a comment, so the value cannot have multiple lines", name)
		}
		// the library takes quadratic time to read multiline values, and only the last line still needs checking
		valueToCheck = "x" + value[lastLine:]
	}
	// Section names have already been checked, and long ones would be slow to check again for every key. The default
	// section has no header, so its first key is at the start of the file, where a byte order mark would be removed.
	sectionToCheck := "s"
	if sectionName == ini.DefaultSection && isFirstKey {
		sectionToCheck = ini.DefaultSection
	}
	if !isReadBackCorrectly(sectionToCheck, name, valueToCheck) {
		return unsafeINIError("cannot encode key %q in section %q as INI, as it would not be read back correctly", name, sectionName)
	}
	return nil
}

// checkINIKeysTogether finds keys that can be read back on their own, but not together with the keys and sections around
// them.
func checkINIKeysTogether(cfg *ini.File) error {
	for _, section := range cfg.Sections() {
		// sections are separated by an empty line, which ends any continuation
		continued := false
		numberedKeys := 0
		for _, key := range section.Keys() {
			name, value := key.Name(), key.Value()

			// The library joins the line after a trailing backslash, even if it is a comment. For a multiline value, that
			// takes away its opening quotes, and the rest of its lines are read as keys and sections.
			if continued && strings.Contains(value, "\n") {
				return unsafeINIError("cannot encode the value of key %q in section %q as INI: it has multiple lines, and the value before it ends in a backslash, which continues onto the next line", name, section.Name())
			}
			continued = (continued || !isINIComment(name)) && endsWithINIContinuation(value)

			if section.Name() != ini.DefaultSection || isINIComment(name) {
				continue
			}
			nameReadBack := strings.TrimSpace(name)
			if nameReadBack == "-" {
				numberedKeys++
				nameReadBack = fmt.Sprintf("#%d", numberedKeys)
			}
			// INI allows a key and a section with the same name, so only names that change are a problem
			if nameReadBack != name && nameReadBack != ini.DefaultSection && cfg.HasSection(nameReadBack) {
				return unsafeINIError("cannot encode key %q as INI, as it would be read back with the same name as section %q", name, nameReadBack)
			}
		}
	}
	return nil
}

// endsWithINIContinuation is true for values with a trailing backslash that the library writes without quotes.
func endsWithINIContinuation(value string) bool {
	return strings.HasSuffix(value, `\`) && !strings.ContainsAny(value, "\n`#;") && strings.TrimSpace(value) == value
}

// isINIComment is true for keys that are read back as comments, as the library only quotes keys with certain characters.
func isINIComment(name string) bool {
	name = strings.TrimSpace(name)
	return (strings.HasPrefix(name, "#") || strings.HasPrefix(name, ";")) && !strings.ContainsAny(name, "\"=:`")
}

var plainININame = regexp.MustCompile(`^\w[\w .-]*$`)

// isReadBackCorrectly writes a section or key on its own, followed by another key and section, and checks that all of
// them can be read back. The INI library does not escape everything it writes, so some names and values would otherwise
// add, change or hide other keys and sections. An empty name only checks the section.
func isReadBackCorrectly(sectionName string, name string, value string) bool {
	if plainININame.MatchString(sectionName) && (name == "" || plainININame.MatchString(name)) && !strings.ContainsAny(value, "\"`\n") {
		return true
	}
	trimmedName := strings.TrimSpace(name)
	nextName := "next"
	for nextName == sectionName || nextName == trimmedName {
		nextName += "x"
	}
	file := ini.Empty()
	for _, key := range []struct{ section, name, value string }{
		{sectionName, name, value},
		{sectionName, nextName, "1"},
		{nextName, nextName, "2"},
	} {
		section, err := file.NewSection(key.section)
		if err == nil && key.name != "" {
			_, err = section.NewKey(key.name, key.value)
		}
		if err != nil {
			return false
		}
	}
	var buffer bytes.Buffer
	if _, err := file.WriteTo(&buffer); err != nil {
		return false
	}
	// a trailing backslash only continues onto the next line in some parsers, and is common in Windows paths
	actual, err := ini.LoadSources(ini.LoadOptions{IgnoreContinuation: true}, buffer.Bytes())
	if err != nil || len(actual.Sections()) != len(file.Sections()) || !actual.HasSection(sectionName) || !actual.HasSection(nextName) {
		return false
	}

	expectedKeys := map[string]string{nextName: "1"}
	switch {
	case trimmedName == "-":
		// the library numbers these keys
		expectedKeys["#1"] = trimINIValue(value)
	case name != "" && !isINIComment(name):
		expectedKeys[trimmedName] = trimINIValue(value)
	}
	return hasINIKeys(actual.Section(sectionName), expectedKeys) &&
		hasINIKeys(actual.Section(nextName), map[string]string{nextName: "2"})
}

func hasINIKeys(section *ini.Section, expected map[string]string) bool {
	keys := section.Keys()
	if len(keys) != len(expected) {
		return false
	}
	for _, key := range keys {
		value, exists := expected[strings.TrimSpace(key.Name())]
		if !exists || value != trimINIValue(key.Value()) {
			return false
		}
	}
	return true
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
