//go:build !yq_noini

package yqlib

import (
	"bufio"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

const simpleINIInput = `[section]
key = value
`

const expectedSimpleINIOutput = `[section]
key = value
`

const expectedSimpleINIYaml = `section:
  key: value
`

const quotedINIInput = `[section]
color_theme = "Default"
theme_background = "False"
`

const expectedQuotedINIOutput = `[section]
color_theme      = "Default"
theme_background = "False"
`

const colonKeyINIInput = `[this:section]
this:line = should really work
`

// expectedColonKeyDefaultYaml demonstrates the default "=:" key/value delimiters
// splitting "this:line" into key "this" with value "line = should really work",
// since ":" is treated the same as "=" by default.
const expectedColonKeyDefaultYaml = `this:section:
  this: line = should really work
`

// expectedColonKeyEqualsOnlyYaml shows the fix: with --ini-key-value-delimiters
// set to "=" only, "this:line" is kept intact as the key.
const expectedColonKeyEqualsOnlyYaml = `this:section:
  this:line: should really work
`

var iniScenarios = []formatScenario{
	{
		description:  "Parse INI: simple",
		input:        simpleINIInput,
		scenarioType: "decode",
		expected:     expectedSimpleINIYaml,
	},
	{
		description:  "Encode INI: simple",
		input:        `section: {key: value}`,
		expected:     expectedSimpleINIOutput,
		scenarioType: "encode",
	},
	{
		description:  "Roundtrip INI: simple",
		input:        simpleINIInput,
		expected:     expectedSimpleINIOutput,
		scenarioType: "roundtrip",
	},
	{
		description:   "bad ini",
		input:         `[section\nkey = value`,
		expectedError: `bad file 'sample.yml': failed to parse INI content: unclosed section: [section\nkey = value`,
		scenarioType:  "decode-error",
	},
	{
		description:    "Parse INI: key with colon",
		subdescription: fmt.Sprintf("By default, the key/value delimiters are %q, so ':' is treated the same as '=' and the key is split at the first delimiter found. See the next example for how to avoid this using `--ini-key-value-delimiters`.", ConfiguredINIPreferences.KeyValueDelimiters),
		input:          colonKeyINIInput,
		expected:       expectedColonKeyDefaultYaml,
		scenarioType:   "decode",
	},
}

// iniPreserveQuotesPrefs returns INIPreferences with PreserveSurroundedQuote enabled.
func iniPreserveQuotesPrefs() INIPreferences {
	prefs := NewDefaultINIPreferences()
	prefs.PreserveSurroundedQuote = true
	return prefs
}

var iniPreserveQuotesScenarios = []formatScenario{
	{
		description:  "Roundtrip INI: preserve quotes",
		input:        quotedINIInput,
		expected:     expectedQuotedINIOutput,
		scenarioType: "roundtrip",
	},
}

// iniEqualsOnlyKeyValueDelimiterPrefs returns INIPreferences with KeyValueDelimiters
// set to "=" only, so that ":" is not treated as a key/value separator.
func iniEqualsOnlyKeyValueDelimiterPrefs() INIPreferences {
	prefs := NewDefaultINIPreferences()
	prefs.KeyValueDelimiters = "="
	return prefs
}

var iniKeyValueDelimitersScenarios = []formatScenario{
	{
		description:    "Parse INI: key with colon, using --ini-key-value-delimiters",
		subdescription: "Keys containing a colon (e.g. Mercurial config files) are parsed correctly when ':' is removed from the key/value delimiters.",
		input:          colonKeyINIInput,
		expected:       expectedColonKeyEqualsOnlyYaml,
		scenarioType:   "decode-key-value-delimiters",
	},
}

func documentRoundtripINIScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.ini file of:\n")
	writeOrPanic(w, fmt.Sprintf("```ini\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")

	expression := s.expression
	if expression != "" {
		writeOrPanic(w, fmt.Sprintf("```bash\nyq -p=ini -o=ini '%v' sample.ini\n```\n", expression))
	} else {
		writeOrPanic(w, "```bash\nyq -p=ini -o=ini sample.ini\n```\n")
	}

	writeOrPanic(w, "will output\n")
	writeOrPanic(w, fmt.Sprintf("```ini\n%v```\n\n", mustProcessFormatScenario(s, NewINIDecoder(NewDefaultINIPreferences()), NewINIEncoder())))
}

func documentDecodeINIScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.ini file of:\n")
	writeOrPanic(w, fmt.Sprintf("```ini\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")

	expression := s.expression
	if expression != "" {
		writeOrPanic(w, fmt.Sprintf("```bash\nyq -p=ini '%v' sample.ini\n```\n", expression))
	} else {
		writeOrPanic(w, "```bash\nyq -p=ini sample.ini\n```\n")
	}

	writeOrPanic(w, "will output\n")
	writeOrPanic(w, fmt.Sprintf("```yaml\n%v```\n\n", mustProcessFormatScenario(s, NewINIDecoder(NewDefaultINIPreferences()), NewYamlEncoder(ConfiguredYamlPreferences))))
}

func testINIScenario(t *testing.T, s formatScenario) {
	switch s.scenarioType {
	case "encode":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewYamlDecoder(ConfiguredYamlPreferences), NewINIEncoder()), s.description)
	case "decode":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewINIDecoder(NewDefaultINIPreferences()), NewYamlEncoder(ConfiguredYamlPreferences)), s.description)
	case "roundtrip":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewINIDecoder(NewDefaultINIPreferences()), NewINIEncoder()), s.description)
	case "decode-error":
		result, err := processFormatScenario(s, NewINIDecoder(NewDefaultINIPreferences()), NewINIEncoder())
		if err == nil {
			t.Errorf("Expected error '%v' but it worked: %v", s.expectedError, result)
		} else {
			test.AssertResultComplexWithContext(t, s.expectedError, err.Error(), s.description)
		}
	case "decode-key-value-delimiters":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewINIDecoder(iniEqualsOnlyKeyValueDelimiterPrefs()), NewYamlEncoder(ConfiguredYamlPreferences)), s.description)
	default:
		panic(fmt.Sprintf("unhandled scenario type %q", s.scenarioType))
	}
}

func documentINIScenario(_ *testing.T, w *bufio.Writer, i interface{}) {
	s := i.(formatScenario)
	if s.skipDoc {
		return
	}
	switch s.scenarioType {
	case "encode":
		documentINIEncodeScenario(w, s)
	case "decode":
		documentDecodeINIScenario(w, s)
	case "roundtrip":
		documentRoundtripINIScenario(w, s)
	case "decode-error":
		documentDecodeErrorINIScenario(w, s)
	case "decode-key-value-delimiters":
		documentDecodeKeyValueDelimitersINIScenario(w, s)
	default:
		panic(fmt.Sprintf("unhandled scenario type %q", s.scenarioType))
	}
}

func documentINIEncodeScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.yml file of:\n")
	writeOrPanic(w, fmt.Sprintf("```yaml\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")

	expression := s.expression
	if expression == "" {
		expression = "."
	}

	writeOrPanic(w, fmt.Sprintf("```bash\nyq -o=ini '%v' sample.yml\n```\n", expression))

	writeOrPanic(w, "will output\n")
	writeOrPanic(w, fmt.Sprintf("```ini\n%v```\n\n", mustProcessFormatScenario(s, NewYamlDecoder(ConfiguredYamlPreferences), NewINIEncoder())))
}

func documentDecodeErrorINIScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.ini file of:\n")
	writeOrPanic(w, fmt.Sprintf("```ini\n%v\n```\n", s.input))

	writeOrPanic(w, "then an error is expected:\n")
	writeOrPanic(w, fmt.Sprintf("```\n%v\n```\n\n", s.expectedError))
}

func documentDecodeKeyValueDelimitersINIScenario(w *bufio.Writer, s formatScenario) {
	writeOrPanic(w, fmt.Sprintf("## %v\n", s.description))

	if s.subdescription != "" {
		writeOrPanic(w, s.subdescription)
		writeOrPanic(w, "\n\n")
	}

	writeOrPanic(w, "Given a sample.ini file of:\n")
	writeOrPanic(w, fmt.Sprintf("```ini\n%v\n```\n", s.input))

	writeOrPanic(w, "then\n")
	writeOrPanic(w, "```bash\nyq -p=ini --ini-key-value-delimiters='=' sample.ini\n```\n")
	writeOrPanic(w, "will output\n")
	writeOrPanic(w, fmt.Sprintf("```yaml\n%v```\n\n", mustProcessFormatScenario(s, NewINIDecoder(iniEqualsOnlyKeyValueDelimiterPrefs()), NewYamlEncoder(ConfiguredYamlPreferences))))

	writeOrPanic(w, "instead of\n")
	writeOrPanic(w, fmt.Sprintf("```yaml\n%v```\n\n", mustProcessFormatScenario(s, NewINIDecoder(NewDefaultINIPreferences()), NewYamlEncoder(ConfiguredYamlPreferences))))
}

func TestINIDecoderInitResetsFinished(t *testing.T) {
	decoder := NewINIDecoder(NewDefaultINIPreferences())
	firstDocuments, err := readDocuments(strings.NewReader("[first]\nkey = value\n"), "first.ini", 0, decoder)
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, 1, firstDocuments.Len())

	secondDocuments, err := readDocuments(strings.NewReader("[second]\nkey = value\n"), "second.ini", 1, decoder)
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, 1, secondDocuments.Len())
}

func TestINIScenarios(t *testing.T) {
	for _, tt := range iniScenarios {
		testINIScenario(t, tt)
	}
	for _, tt := range iniKeyValueDelimitersScenarios {
		testINIScenario(t, tt)
	}
	genericScenarios := make([]interface{}, 0, len(iniScenarios)+len(iniKeyValueDelimitersScenarios))
	for _, s := range iniScenarios {
		genericScenarios = append(genericScenarios, s)
	}
	for _, s := range iniKeyValueDelimitersScenarios {
		genericScenarios = append(genericScenarios, s)
	}
	documentScenarios(t, "usage", "ini", genericScenarios, documentINIScenario)
}

func testINIPreserveQuotesScenario(t *testing.T, s formatScenario) {
	prefs := iniPreserveQuotesPrefs()
	switch s.scenarioType {
	case "roundtrip":
		test.AssertResultWithContext(t, s.expected, mustProcessFormatScenario(s, NewINIDecoder(prefs), NewINIEncoder()), s.description)
	default:
		panic(fmt.Sprintf("unhandled scenario type %q", s.scenarioType))
	}
}

func TestINIPreserveQuotesScenarios(t *testing.T) {
	for _, tt := range iniPreserveQuotesScenarios {
		testINIPreserveQuotesScenario(t, tt)
	}
}

func TestINIEncoderRejectsUnsafeInput(t *testing.T) {
	const commentError = `cannot encode the value of key "#k" as INI: the key is read as a comment`
	previousPrefs := ConfiguredINIPreferences
	defer func() { ConfiguredINIPreferences = previousPrefs }()
	for _, s := range []struct{ input, expectedError, unsafeOutput string }{
		{`"]\n[evil": {k: v}`, `cannot use "]\n[evil" as an INI section name`,
			"[]\n[evil]\nk = v\n"},
		{`"a\rb": {k: v}`, `cannot use "a\rb" as an INI section name`,
			"[a\rb]\nk = v\n"},
		{`s: {"a\nb": v}`, `cannot use "a\nb" as an INI key`,
			"[s]\na\nb = v\n"},
		{`"a\nb": v`, `cannot use "a\nb" as an INI key`,
			"a\nb = v\n"},
		{`s: {"[evil]": v}`, `cannot encode key "[evil]" in section "s"`,
			"[s]\n[evil] = v\n"},
		{`s: {" [evil]": v}`, `cannot encode key " [evil]" in section "s"`,
			"[s]\n [evil] = v\n"},
		{`"\uFEFF[evil]": v`, `cannot encode key "\ufeff[evil]" in section "DEFAULT"`,
			"\ufeff[evil] = v\n"},
		{`s: {"[evil": v}`, `cannot encode key "[evil" in section "s"`,
			"[s]\n[evil = v\n"},
		{"s: {'a`=b': v}", "cannot encode key \"a`=b\" in section \"s\"",
			"[s]\n`a`=b` = v\n"},
		{`s: {k: "x\"\"\"\n[evil]\nk=1"}`, `cannot encode the value of key "k" as INI: multiline values cannot contain triple quotes`,
			"[s]\nk = \"\"\"x\"\"\"\n[evil]\nk=1\"\"\"\n"},
		{`{s: {k: "x\n\"\"\"\n[t]\nz=1"}, t: {z: v}}`, `cannot encode the value of key "k" as INI: multiline values cannot contain triple quotes`,
			"[s]\nk = \"\"\"x\n\"\"\"\n[t]\nz=1\"\"\"\n\n[t]\nz = v\n"},
		{`s: {"#k": "x\nz=1\n#"}`, commentError,
			"[s]\n#k = \"\"\"x\nz=1\n#\"\"\"\n"},
		{`s: {k: "x\r[evil]\rz=1"}`, `cannot encode the value of key "k" as INI: it contains a carriage return`,
			"[s]\nk = x\r[evil]\rz=1\n"},
		{`s: {"#k": "x\r[evil]"}`, `cannot encode the value of key "#k" as INI: it contains a carriage return`,
			"[s]\n#k = x\r[evil]\n"},
		{`s: {k: '"""x'}`, `cannot encode key "k" in section "s"`,
			"[s]\nk = \"\"\"x\n"},
		{`s: {a: '""x ', b: 1, c: 'z"""'}`, `cannot encode key "a" in section "s"`,
			"[s]\na = \"\"\"x \"\nb = 1\nc = z\"\"\"\n"},
		{`s: {"#k": "x\n- = evil\n#"}`, commentError,
			"[s]\n#k = \"\"\"x\n- = evil\n#\"\"\"\n"},
		{"s: {'#k': \"x\\n`#z=q` = evil\\n#\"}", commentError,
			"[s]\n#k = \"\"\"x\n`#z=q` = evil\n#\"\"\"\n"},
		{`s: {"-": "a\"\"\"\n- = evil\n#"}`, `cannot encode the value of key "-" as INI: multiline values cannot contain triple quotes`,
			"[s]\n- = \"\"\"a\"\"\"\n- = evil\n#\"\"\"\n"},
		{`s: {"#k": "x\nb = 1\n#", b: 1}`, commentError,
			"[s]\n#k = \"\"\"x\nb = 1\n#\"\"\"\nb  = 1\n"},
		{`{" a ": good, DEFAULT: {a: evil}}`, `cannot encode keys " a " and "a" as INI`,
			" a  = good\na   = evil\n"},
		{`{DEFAULT: {a: good}, " a ": evil}`, `cannot encode keys "a" and " a " as INI`,
			"a   = good\n a  = evil\n"},
		{`s: {a: good, " a ": evil}`, `cannot encode keys "a" and " a " as INI, as they would be read back as the same key`,
			"[s]\na   = good\n a  = evil\n"},
		{`s: {"#k": "x\n[evil]\na=1\n#"}`, commentError,
			"[s]\n#k = \"\"\"x\n[evil]\na=1\n#\"\"\"\n"},
		{`s: {dir: 'C:\dir\', note: "x\n[evil]\nadmin = true\n#"}`, `cannot encode the value of key "note" in section "s" as INI: it has multiple lines, and the value before it ends in a backslash`,
			"[s]\ndir  = C:\\dir\\\nnote = \"\"\"x\n[evil]\nadmin = true\n#\"\"\"\n"},
		{`{dir: 'C:\dir\', note: "x\nadmin = true\n#", t: {z: 1}}`, `cannot encode the value of key "note" in section "DEFAULT" as INI: it has multiple lines`,
			"dir  = C:\\dir\\\nnote = \"\"\"x\nadmin = true\n#\"\"\"\n\n[t]\nz = 1\n"},
		{`s: {dir: 'C:\dir\', note: "line one\nline two"}`, `cannot encode the value of key "note" in section "s" as INI: it has multiple lines`,
			"[s]\ndir  = C:\\dir\\\nnote = \"\"\"line one\nline two\"\"\"\n"},
		{`s: {a: 'x\', b: 'y\', c: "x\ny"}`, `cannot encode the value of key "c" in section "s" as INI: it has multiple lines`,
			"[s]\na = x\\\nb = y\\\nc = \"\"\"x\ny\"\"\"\n"},
		{`s: {a: 'x\', "#b": 'y\', c: "x\ny"}`, `cannot encode the value of key "c" in section "s" as INI: it has multiple lines`,
			"[s]\na  = x\\\n#b = y\\\nc  = \"\"\"x\ny\"\"\"\n"},
		{`s: {"-": 'x\', " -": "x\ny"}`, `cannot encode the value of key " -" in section "s" as INI: it has multiple lines`,
			"[s]\n-  = x\\\n - = \"\"\"x\ny\"\"\"\n"},
		{`{" s": evil, s: {k: good}}`, `cannot encode key " s" as INI, as it would be read back with the same name as section "s"`,
			" s = evil\n\n[s]\nk = good\n"},
		{`{s: {k: good}, "s ": evil}`, `cannot encode key "s " as INI, as it would be read back with the same name as section "s"`,
			"s  = evil\n\n[s]\nk = good\n"},
		{`{"-": v, "#1": {k: 1}}`, `cannot encode key "-" as INI, as it would be read back with the same name as section "#1"`,
			"- = v\n\n[#1]\nk = 1\n"},
		{`{"-": v, " -": w, "#2": {k: 1}}`, `cannot encode key " -" as INI, as it would be read back with the same name as section "#2"`,
			"-  = v\n - = w\n\n[#2]\nk = 1\n"},
		{`{s: {k: v}, "\uFEFFb": 2}`, `cannot encode key "\ufeffb" in section "DEFAULT"`,
			"\ufeffb = 2\n\n[s]\nk = v\n"},
	} {
		ConfiguredINIPreferences.SecurityAllowUnsafeEncoding = false
		result, err := processFormatScenario(formatScenario{input: s.input}, NewYamlDecoder(ConfiguredYamlPreferences), NewINIEncoder())
		if err == nil {
			t.Errorf("%v: expected error %q, got %q", s.input, s.expectedError, result)
		} else if !strings.Contains(err.Error(), s.expectedError) {
			t.Errorf("%v: expected error %q, got %q", s.input, s.expectedError, err)
		} else if !strings.HasSuffix(err.Error(), "; use --security-allow-unsafe-ini-encoding to write it anyway (unsafe for untrusted input)") {
			t.Errorf("%v: error does not end with the opt-out flag: %q", s.input, err)
		}

		ConfiguredINIPreferences.SecurityAllowUnsafeEncoding = true
		result, err = processFormatScenario(formatScenario{input: s.input}, NewYamlDecoder(ConfiguredYamlPreferences), NewINIEncoder())
		if err != nil {
			t.Errorf("%v: unexpected error when unsafe encoding is allowed: %v", s.input, err)
			continue
		}
		test.AssertResultWithContext(t, s.unsafeOutput, result, s.input)
	}
}

func TestINIEncoderKeepsLibraryErrors(t *testing.T) {
	previousPrefs := ConfiguredINIPreferences
	defer func() { ConfiguredINIPreferences = previousPrefs }()
	for _, allowUnsafe := range []bool{false, true} {
		ConfiguredINIPreferences.SecurityAllowUnsafeEncoding = allowUnsafe
		for _, s := range []struct{ input, expectedError string }{
			{`"": {k: v}`, "empty section name"},
			{`s: {"": v}`, "error creating new key: empty key name"},
			{`"": v`, "error creating new key: empty key name"},
		} {
			_, err := processFormatScenario(formatScenario{input: s.input}, NewYamlDecoder(ConfiguredYamlPreferences), NewINIEncoder())
			if err == nil || err.Error() != s.expectedError {
				t.Errorf("%v: expected error %q, got %v", s.input, s.expectedError, err)
			}
		}
	}
}

func TestINIPreferencesCopy(t *testing.T) {
	prefs := NewDefaultINIPreferences()
	if prefs.SecurityAllowUnsafeEncoding {
		t.Error("unsafe encoding should not be allowed by default")
	}
	prefs.SecurityAllowUnsafeEncoding = true
	if prefs.Copy() != prefs {
		t.Errorf("expected %v, got %v", prefs, prefs.Copy())
	}
}

func TestINIEncoderKeepsOtherSpecialCharacters(t *testing.T) {
	for _, s := range []struct{ input, expected string }{
		{`"a]b": {"k]": v}`, "[a]b]\nk] = v\n"},
		{`s: {"[k=x": v}`, "[s]\n`[k=x` = v\n"},
		{"s: {'[a`b': v}", "[s]\n\"\"\"[a`b\"\"\" = v\n"},
		{`s: {"#k": v}`, "[s]\n#k = v\n"},
		{`s: {"#1": v, ";k": v}`, "[s]\n#1 = v\n;k = v\n"},
		{`s: {"#k=1": v}`, "[s]\n`#k=1` = v\n"},
		{`s: {"-": v, "#1": w}`, "[s]\n-  = v\n#1 = w\n"},
		{`s: {" k ": v}`, "[s]\n k  = v\n"},
		{`s: {k: "x\n[y]"}`, "[s]\nk = \"\"\"x\n[y]\"\"\"\n"},
		{`{s: {k: 'C:\dir\'}, t: {z: 1}}`, "[s]\nk = C:\\dir\\\n\n[t]\nz = 1\n"},
		{`s: {k: "a\r\nb", t: "c\r"}`, "[s]\nk = \"\"\"a\r\nb\"\"\"\nt = \"c\r\"\n"},
		{`s: {k: 'x"""y'}`, "[s]\nk = x\"\"\"y\n"},
		{`s: {k: '"""x"""'}`, "[s]\nk = \"\"\"x\"\"\"\n"},
		{`s: {k: '"""x # y'}`, "[s]\nk = `\"\"\"x # y`\n"},
		{`s: {k: "a\nb\"\"\"c"}`, "[s]\nk = \"\"\"a\nb\"\"\"c\"\"\"\n"},
		{`s: {k: '"x"', q: "'x'", e: '""', b: ''}`, "[s]\nk = \"x\"\nq = 'x'\ne = \"\"\nb = \n"},
		{`s: {k: '%(z)s', z: 1}`, "[s]\nk = %(z)s\nz = 1\n"},
		{`s: {next: 'say "hi"', nextx: 'x"'}`, "[s]\nnext  = say \"hi\"\nnextx = x\"\n"},
		{`next: {next: "a\nb"}`, "[next]\nnext = \"\"\"a\nb\"\"\"\n"},
		{`s: {"#k": 1, " #k": 2, "-": 1, " -": 2}`, "[s]\n#k  = 1\n #k = 2\n-   = 1\n -  = 2\n"},
		{`{a: 1, s: {}}`, "a = 1\n\n[s]\n"},
		{`s: {dir: 'C:\dir\', k: v, note: "a\nb"}`, "[s]\ndir  = C:\\dir\\\nk    = v\nnote = \"\"\"a\nb\"\"\"\n"},
		{`{s: {dir: 'C:\dir\'}, t: {note: "a\nb"}}`, "[s]\ndir = C:\\dir\\\n\n[t]\nnote = \"\"\"a\nb\"\"\"\n"},
		{`{dir: 'C:\dir\', t: {note: "a\nb"}}`, "dir = C:\\dir\\\n\n[t]\nnote = \"\"\"a\nb\"\"\"\n"},
		{`s: {"#dir": 'C:\dir\', note: "a\nb"}`, "[s]\n#dir = C:\\dir\\\nnote = \"\"\"a\nb\"\"\"\n"},
		{`s: {a: 'x\', "#b": y, note: "a\nb"}`, "[s]\na    = x\\\n#b   = y\nnote = \"\"\"a\nb\"\"\"\n"},
		{`s: {dir: 'C:\#1\', note: "a\nb"}`, "[s]\ndir  = `C:\\#1\\`\nnote = \"\"\"a\nb\"\"\"\n"},
		{`s: {dir: ' C:\dir\', note: "a\nb"}`, "[s]\ndir  = \" C:\\dir\\\"\nnote = \"\"\"a\nb\"\"\"\n"},
		{`{s: 1, " DEFAULT": 2, " t": 3, s: {k: v}}`, "s        = 1\n DEFAULT = 2\n t       = 3\n\n[s]\nk = v\n"},
		{`{"-": v, "#2": {k: 1}}`, "- = v\n\n[#2]\nk = 1\n"},
		{`{a: 1, "\uFEFFb": 2}`, "a    = 1\n\ufeffb = 2\n"},
	} {
		result, err := processFormatScenario(formatScenario{input: s.input}, NewYamlDecoder(ConfiguredYamlPreferences), NewINIEncoder())
		if err != nil {
			t.Errorf("%v: %v", s.input, err)
			continue
		}
		test.AssertResultWithContext(t, s.expected, result, s.input)
	}
}

func TestINIEncoderDoesNotReadLongValuesBack(t *testing.T) {
	allocated := func(lines int) uint64 {
		node := &CandidateNode{Kind: MappingNode}
		node.AddKeyValueChild(createStringScalarNode("k"), createStringScalarNode(strings.Repeat("some text\n", lines)))
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if err := NewINIEncoder().Encode(io.Discard, node); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	// reading the value back would copy it once per line, allocating over 300MB
	if bytes := allocated(10_000); bytes > 20_000_000 {
		t.Errorf("allocated %d bytes to encode 100KB", bytes)
	}
}
