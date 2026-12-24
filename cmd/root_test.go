package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
)

func TestAliasExpansionLimitFlag(t *testing.T) {
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousOutputFormat, previousIndent := outputFormat, indent
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		outputFormat, indent = previousOutputFormat, previousIndent
	}()
	for _, scenario := range []struct {
		name     string
		args     []string
		document string
		expected string
		err      string
	}{
		{"default", []string{"-o=json", "-I=0"}, "a: &a [x, y]\nb: *a\n", "{\"a\":[\"x\",\"y\"],\"b\":[\"x\",\"y\"]}\n", ""},
		{"zero without aliases", []string{"-o=json", "-I=0", "--max-alias-expansion-nodes=0"}, "a: x\n", "{\"a\":\"x\"}\n", ""},
		{"zero", []string{"-o=json", "--max-alias-expansion-nodes=0"}, "a: &a [x]\nb: *a\n", "", "YAML alias expansion exceeds limit of 0 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{"zero byte limit", []string{"-o=json", "--max-expansion-bytes=0"}, "a: &a [x]\nb: *a\n", "", "YAML alias expansion exceeds estimated scalar data limit of 0 bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)"},
		{"lower byte limit", []string{"-o=json", "-I=0", "--max-expansion-bytes=1"}, "a: &a [x, y]\nb: *a\n", "", "YAML alias expansion exceeds estimated scalar data limit of 1 bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)"},
		{"exact byte limit", []string{"-o=json", "-I=0", "--max-expansion-bytes=2"}, "a: &a [x, y]\nb: *a\n", "{\"a\":[\"x\",\"y\"],\"b\":[\"x\",\"y\"]}\n", ""},
		{"lower limit", []string{"-o=json", "--max-alias-expansion-nodes=2"}, "a: &a [x, y]\nb: *a\n", "", "YAML alias expansion exceeds limit of 2 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{"lower properties limit", []string{"-o=props", "--max-alias-expansion-nodes=2"}, "a: &a [x, y]\nb: *a\n", "", "YAML alias expansion exceeds limit of 2 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{"lower explode limit", []string{"--max-alias-expansion-nodes=2", "explode(.)"}, "a: &a [x, y]\nb: *a\n", "", "YAML alias expansion exceeds limit of 2 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{"lower expression encoding limit", []string{"--max-alias-expansion-nodes=2", "to_json(0)"}, "a: &a [x, y]\nb: *a\n", "", "YAML alias expansion exceeds limit of 2 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{"lower total limit", []string{"--max-alias-expansion-nodes=5", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "", "YAML alias expansion exceeds limit of 5 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{"exact total limit", []string{"--max-alias-expansion-nodes=6", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "a: [x, y]\nb: [x, y]\nc: [x, y]\n", ""},
		{"lower total byte limit", []string{"--max-expansion-bytes=3", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "", "YAML alias expansion exceeds estimated scalar data limit of 3 bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)"},
		{"only node limit disabled", []string{"--max-alias-expansion-nodes=-1", "--max-expansion-bytes=3", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "", "YAML alias expansion exceeds estimated scalar data limit of 3 bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)"},
		{"only byte limit disabled", []string{"--max-alias-expansion-nodes=5", "--max-expansion-bytes=-1", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "", "YAML alias expansion exceeds limit of 5 nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)"},
		{"node limit disabled, within byte limit", []string{"--max-alias-expansion-nodes=-1", "--max-expansion-bytes=4", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "a: [x, y]\nb: [x, y]\nc: [x, y]\n", ""},
		{"byte limit disabled, within node limit", []string{"--max-alias-expansion-nodes=6", "--max-expansion-bytes=-1", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "a: [x, y]\nb: [x, y]\nc: [x, y]\n", ""},
		{"both limits disabled", []string{"--max-alias-expansion-nodes=-1", "--max-expansion-bytes=-1", "explode(.[])"}, "a: &a [x, y]\nb: *a\nc: *a\n", "a: [x, y]\nb: [x, y]\nc: [x, y]\n", ""},
		{"exact limit", []string{"-o=json", "-I=0", "--max-alias-expansion-nodes=3"}, "a: &a [x, y]\nb: *a\n", "{\"a\":[\"x\",\"y\"],\"b\":[\"x\",\"y\"]}\n", ""},
		{"disabled", []string{"-o=props", "--max-alias-expansion-nodes", "-1"}, "a: &a [x, y]\nb: *a\n", "a.0 = x\na.1 = y\nb.0 = x\nb.1 = y\n", ""},
		{"byte limit disabled", []string{"-o=json", "-I=0", "--max-expansion-bytes=-1"}, "a: &a [x, y]\nb: *a\n", "{\"a\":[\"x\",\"y\"],\"b\":[\"x\",\"y\"]}\n", ""},
		{"cycle with disabled limit", []string{"-o=json", "--max-alias-expansion-nodes=-1"}, "a: &a [*a]\n", "", "cannot expand cyclic YAML alias"},
		{"invalid limit", []string{"--max-alias-expansion-nodes=-2"}, "a: x\n", "", "--max-alias-expansion-nodes must be -1 or greater"},
		{"invalid byte limit", []string{"--max-expansion-bytes=-2"}, "a: x\n", "", "--max-expansion-bytes must be -1 or greater"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			for _, arg := range scenario.args {
				if (arg == "-o=json" || arg == "to_json(0)") && yqlib.NewJSONEncoder(yqlib.ConfiguredJSONPreferences) == nil {
					t.Skip("no support for JSON output")
				}
				if arg == "-o=props" && yqlib.NewPropertiesEncoder(yqlib.ConfiguredPropertiesPreferences) == nil {
					t.Skip("no support for properties output")
				}
			}
			file := filepath.Join(t.TempDir(), "input.yml")
			if err := os.WriteFile(file, []byte(scenario.document), 0600); err != nil {
				t.Fatal(err)
			}
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			command.SetArgs(append(append([]string{"eval"}, scenario.args...), file))
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || err.Error() != scenario.err) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatalf("expected output %q, got %q", scenario.expected, output.String())
			}
		})
	}
}

func TestZeroLimitsWithReplacedSecurityPreferences(t *testing.T) {
	previous := yqlib.ConfiguredSecurityPreferences
	defer func() { yqlib.ConfiguredSecurityPreferences = previous }()

	command := New()
	yqlib.ConfiguredSecurityPreferences = yqlib.SecurityPreferences{}
	if err := command.ParseFlags([]string{"--max-alias-expansion-nodes=0", "--max-expansion-bytes=0", "--max-array-padding-nodes=0"}); err != nil {
		t.Fatal(err)
	}
	if err := command.PersistentPreRunE(command, nil); err != nil {
		t.Fatal(err)
	}
	prefs := yqlib.ConfiguredSecurityPreferences
	if nodes, size, padding := prefs.EffectiveMaxAliasExpansionNodes(), prefs.EffectiveMaxExpansionBytes(), prefs.EffectiveMaxArrayPaddingNodes(); nodes != 0 || size != 0 || padding != 0 {
		t.Fatalf("expected limits of 0, got %v, %v and %v", nodes, size, padding)
	}
}

func TestNewRuneVar(t *testing.T) {
	var r rune
	runeVar := newRuneVar(&r)

	if runeVar == nil {
		t.Fatal("newRuneVar returned nil")
	}
}

func TestRuneValue_String(t *testing.T) {
	tests := []struct {
		name     string
		runeVal  rune
		expected string
	}{
		{
			name:     "simple character",
			runeVal:  'a',
			expected: "a",
		},
		{
			name:     "special character",
			runeVal:  '\n',
			expected: "\n",
		},
		{
			name:     "unicode character",
			runeVal:  'ñ',
			expected: "ñ",
		},
		{
			name:     "zero rune",
			runeVal:  0,
			expected: string(rune(0)),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runeVal := runeValue(tt.runeVal)
			result := runeVal.String()
			if result != tt.expected {
				t.Errorf("runeValue.String() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestRuneValue_Set(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expected    rune
		expectError bool
	}{
		{
			name:        "simple character",
			input:       "a",
			expected:    'a',
			expectError: false,
		},
		{
			name:        "newline escape",
			input:       "\\n",
			expected:    '\n',
			expectError: false,
		},
		{
			name:        "tab escape",
			input:       "\\t",
			expected:    '\t',
			expectError: false,
		},
		{
			name:        "carriage return escape",
			input:       "\\r",
			expected:    '\r',
			expectError: false,
		},
		{
			name:        "form feed escape",
			input:       "\\f",
			expected:    '\f',
			expectError: false,
		},
		{
			name:        "vertical tab escape",
			input:       "\\v",
			expected:    '\v',
			expectError: false,
		},
		{
			name:        "empty string",
			input:       "",
			expected:    0,
			expectError: true,
		},
		{
			name:        "multiple characters",
			input:       "ab",
			expected:    0,
			expectError: true,
		},
		{
			name:        "special character",
			input:       "ñ",
			expected:    'ñ',
			expectError: true, // This will fail because the Set function checks len(val) != 1
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r rune
			runeVal := newRuneVar(&r)

			err := runeVal.Set(tt.input)

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error for input %q, but got none", tt.input)
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error for input %q: %v", tt.input, err)
				}
				if r != tt.expected {
					t.Errorf("Expected rune %q (%d), got %q (%d)",
						string(tt.expected), tt.expected, string(r), r)
				}
			}
		})
	}
}

func TestRuneValue_Set_ErrorMessages(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expectedError string
	}{
		{
			name:          "empty string error",
			input:         "",
			expectedError: "[] is not a valid character. Must be length 1 was 0",
		},
		{
			name:          "multiple characters error",
			input:         "abc",
			expectedError: "[abc] is not a valid character. Must be length 1 was 3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r rune
			runeVal := newRuneVar(&r)

			err := runeVal.Set(tt.input)

			if err == nil {
				t.Errorf("Expected error for input %q, but got none", tt.input)
				return
			}

			if !strings.Contains(err.Error(), tt.expectedError) {
				t.Errorf("Expected error message to contain %q, got %q",
					tt.expectedError, err.Error())
			}
		})
	}
}

func TestRuneValue_Type(t *testing.T) {
	var r rune
	runeVal := newRuneVar(&r)

	result := runeVal.Type()
	expected := "char"

	if result != expected {
		t.Errorf("runeValue.Type() = %q, want %q", result, expected)
	}
}

func TestNew(t *testing.T) {
	rootCmd := New()

	if rootCmd == nil {
		t.Fatal("New() returned nil")
		return
	}

	// Test basic command properties
	if rootCmd.Use != "yq" {
		t.Errorf("Expected Use to be 'yq', got %q", rootCmd.Use)
	}

	if rootCmd.Short == "" {
		t.Error("Expected Short description to be non-empty")
	}

	if rootCmd.Long == "" {
		t.Error("Expected Long description to be non-empty")
	}

	// Test that the command has the expected subcommands
	expectedCommands := []string{"eval", "eval-all", "completion"}
	actualCommands := make([]string, 0, len(rootCmd.Commands()))

	for _, cmd := range rootCmd.Commands() {
		actualCommands = append(actualCommands, cmd.Name())
	}

	for _, expected := range expectedCommands {
		found := false
		for _, actual := range actualCommands {
			if actual == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected command %q not found in actual commands: %v",
				expected, actualCommands)
		}
	}
}

func TestNew_FlagCompletions(t *testing.T) {
	rootCmd := New()

	// Test that flag completion functions are registered
	// This is a basic smoke test - we can't easily test the actual completion logic
	// without more complex setup
	flags := []string{
		"output-format",
		"input-format",
		"xml-attribute-prefix",
		"xml-content-name",
		"xml-proc-inst-prefix",
		"xml-directive-name",
		"lua-prefix",
		"lua-suffix",
		"properties-separator",
		"indent",
		"front-matter",
		"expression",
		"split-exp",
		"security-allow-load-any-path",
		"security-allow-write-any-path",
		"security-allow-unsafe-lua-scalars",
		"security-allow-unsafe-ini-encoding",
		"security-allow-unquoted-hcl-expressions",
	}

	for _, flagName := range flags {
		flag := rootCmd.PersistentFlags().Lookup(flagName)
		if flag == nil {
			t.Errorf("Expected flag %q to exist", flagName)
		}
	}
}

func TestUnsafeINIEncodingFlag(t *testing.T) {
	previousINI := yqlib.ConfiguredINIPreferences
	previousInputFormat, previousOutputFormat, previousIndent := inputFormat, outputFormat, indent
	defer func() {
		yqlib.ConfiguredINIPreferences = previousINI
		inputFormat, outputFormat, indent = previousInputFormat, previousOutputFormat, previousIndent
	}()
	const flagError = `cannot encode key "[evil]" in section "s" as INI, as it would not be read back correctly; use --security-allow-unsafe-ini-encoding to write it anyway (unsafe for untrusted input)`
	for _, subcommand := range []string{"eval", "eval-all"} {
		for _, scenario := range []struct {
			name     string
			args     []string
			expected string
			err      string
		}{
			{"default", nil, "", flagError},
			{"disallowed", []string{"--security-allow-unsafe-ini-encoding=false"}, "", flagError},
			{"allowed", []string{"--security-allow-unsafe-ini-encoding"}, "[s]\n[evil] = v\n", ""},
		} {
			t.Run(subcommand+" "+scenario.name, func(t *testing.T) {
				yqlib.ConfiguredINIPreferences = previousINI
				file := filepath.Join(t.TempDir(), "input.yml")
				if err := os.WriteFile(file, []byte("s: {'[evil]': v}\n"), 0600); err != nil {
					t.Fatal(err)
				}
				command := New()
				command.SilenceErrors = true
				command.SilenceUsage = true
				var output bytes.Buffer
				command.SetOut(&output)
				command.SetArgs(append(append([]string{subcommand, "-p=yaml", "-o=ini"}, scenario.args...), ".", file))
				err := command.Execute()
				if scenario.err == "" && err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
					t.Fatalf("expected error %q, got %v", scenario.err, err)
				}
				if output.String() != scenario.expected {
					t.Fatalf("expected output %q, got %q", scenario.expected, output.String())
				}
			})
		}
	}
}

func TestArrayPaddingLimitFlag(t *testing.T) {
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousOutputFormat, previousIndent := outputFormat, indent
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		outputFormat, indent = previousOutputFormat, previousIndent
	}()
	limitError := func(limit string, index string) string {
		return "cannot create array index " + index + ": it requires " + index + " padding elements, exceeding the limit of " + limit + "; use --max-array-padding-nodes=-1 to disable the limit (unsafe for untrusted input)"
	}
	for _, scenario := range []struct {
		name     string
		args     []string
		expected string
		err      string
	}{
		{"default", []string{".[100001]"}, "", limitError("100000", "100001")},
		{"lower limit", []string{"--max-array-padding-nodes=2", ".[3]"}, "", limitError("2", "3")},
		{"exact limit", []string{"--max-array-padding-nodes=3", ".[3]"}, "null\n", ""},
		{"zero", []string{"--max-array-padding-nodes=0", ".[1]"}, "", limitError("0", "1")},
		{"disabled", []string{"--max-array-padding-nodes=-1", ".[100001]"}, "null\n", ""},
		{"invalid limit", []string{"--max-array-padding-nodes=-2", "."}, "", "--max-array-padding-nodes must be -1 or greater"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "input.yml")
			if err := os.WriteFile(file, []byte("[]\n"), 0600); err != nil {
				t.Fatal(err)
			}
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			command.SetArgs(append(append([]string{"eval"}, scenario.args...), file))
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatalf("expected output %q, got %q", scenario.expected, output.String())
			}
		})
	}
}

func TestXMLDepthLimitFlag(t *testing.T) {
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousInputFormat, previousOutputFormat, previousIndent := inputFormat, outputFormat, indent
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		inputFormat, outputFormat, indent = previousInputFormat, previousOutputFormat, previousIndent
	}()
	const limitError = "XML nesting exceeds the limit of 2 levels; use --max-nesting-depth=-1 to disable the limit (unsafe for untrusted input)"
	deepXML := strings.Repeat("<a>", 10001) + strings.Repeat("</a>", 10001)

	for _, scenario := range []struct {
		name       string
		args       []string
		expression string
		input      string
		expected   string
		err        string
	}{
		{"default", nil, "length", deepXML, "", strings.Replace(limitError, "2 levels", "10000 levels", 1)},
		{"disabled", []string{"--max-nesting-depth=-1"}, "length", deepXML, "1\n", ""},
		{"exact limit", []string{"--max-nesting-depth=2"}, ".a.b", "<a><b>x</b></a>", "x\n", ""},
		{"over limit", []string{"--max-nesting-depth=2"}, ".", "<a><b><c/></b></a>", "", limitError},
		{"from_xml", []string{"--max-nesting-depth=2"}, `"<a><b><c/></b></a>" | from_xml`, "<a/>", "", limitError},
		{"load_xml", []string{"--max-nesting-depth=2", "--security-allow-load-any-path"}, `load_xml("NESTED")`, "<a/>", "", limitError},
		{"invalid limit", []string{"--max-nesting-depth=-2"}, ".", "<a/>", "", "--max-nesting-depth must be positive, or -1 to disable the limit"},
		{"zero", []string{"--max-nesting-depth=0"}, ".", "<a/>", "", "--max-nesting-depth must be positive, or -1 to disable the limit"},
		{"load_xml disabled", []string{"--max-nesting-depth=-1", "--security-allow-load-any-path"}, `load_xml("NESTED") | .a.b | has("c")`, "<a/>", "true\n", ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			directory := t.TempDir()
			file := filepath.Join(directory, "input.xml")
			nested := filepath.Join(directory, "nested.xml")
			for path, content := range map[string]string{file: scenario.input, nested: "<a><b><c/></b></a>"} {
				if err := os.WriteFile(path, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			// flags write to the preferences, so each scenario needs to start from the defaults
			yqlib.ConfiguredSecurityPreferences = previousSecurity
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			expression := strings.ReplaceAll(scenario.expression, "NESTED", filepath.ToSlash(nested))
			command.SetArgs(append(append([]string{"eval", "-p=xml", "-o=yaml"}, scenario.args...), expression, file))
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatalf("expected output %q, got %q", scenario.expected, output.String())
			}
		})
	}
}

func TestJSONDepthLimitFlag(t *testing.T) {
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousInputFormat, previousOutputFormat, previousIndent := inputFormat, outputFormat, indent
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		inputFormat, outputFormat, indent = previousInputFormat, previousOutputFormat, previousIndent
	}()
	const limitError = "JSON nesting exceeds the limit of 2 levels; use --max-nesting-depth=-1 to disable the limit (unsafe for untrusted input)"
	const invalidError = "--max-nesting-depth must be positive, or -1 to disable the limit"
	defaultError := strings.Replace(limitError, "2 levels", "10000 levels", 1)
	nested := func(depth int) string { return strings.Repeat("[", depth) + strings.Repeat("]", depth) }

	for _, scenario := range []struct {
		name     string
		args     []string
		input    string
		expected string
		err      string
	}{
		{"decode default limit", []string{"-p=json", "-o=yaml", "length"}, nested(10000), "1\n", ""},
		{"decode over default limit", []string{"-p=json", "-o=yaml", "length"}, nested(10001), "", defaultError},
		{"decode raised limit", []string{"-p=json", "-o=yaml", "--max-nesting-depth=10001", "length"}, nested(10001), "1\n", ""},
		{"decode over raised limit", []string{"-p=json", "-o=yaml", "--max-nesting-depth=10001", "length"}, nested(10002), "", strings.Replace(limitError, "2 levels", "10001 levels", 1)},
		{"decode disabled", []string{"-p=json", "-o=yaml", "--max-nesting-depth=-1", "length"}, nested(12000), "1\n", ""},
		{"decode exact limit", []string{"-p=json", "-o=yaml", "--max-nesting-depth=2", "length"}, nested(2), "1\n", ""},
		{"decode over limit", []string{"-p=json", "-o=yaml", "--max-nesting-depth=2", "length"}, nested(3), "", limitError},
		{"encode default limit", []string{"-p=yaml", "-o=json", "-I0", "."}, nested(10000), nested(10000) + "\n", ""},
		{"encode over default limit", []string{"-p=yaml", "-o=json", "-I0", "[.]"}, nested(10000), "", defaultError},
		{"encode raised limit", []string{"-p=yaml", "-o=json", "-I0", "--max-nesting-depth=10001", "[.]"}, nested(10000), nested(10001) + "\n", ""},
		{"round trip disabled", []string{"-p=json", "-o=json", "-I0", "--max-nesting-depth=-1", "."}, nested(12000), nested(12000) + "\n", ""},
		{"encode exact limit", []string{"-p=yaml", "-o=json", "-I0", "--max-nesting-depth=2", "."}, nested(2), nested(2) + "\n", ""},
		{"encode over limit", []string{"-p=yaml", "-o=json", "-I0", "--max-nesting-depth=2", "."}, nested(3), "", limitError},
		{"to_json over limit", []string{"-p=yaml", "-o=yaml", "--max-nesting-depth=2", "to_json"}, nested(3), "", limitError},
		{"to_json(0) over limit", []string{"-p=yaml", "-o=yaml", "--max-nesting-depth=2", "to_json(0)"}, nested(3), "", limitError},
		{"@json over limit", []string{"-p=yaml", "-o=yaml", "--max-nesting-depth=2", "@json"}, nested(3), "", limitError},
		{"@json raised limit", []string{"-p=yaml", "-o=yaml", "--max-nesting-depth=10001", "[.] | @json | length"}, nested(10000), "20002\n", ""},
		{"other formats", []string{"-p=yaml", "-o=yaml", "--max-nesting-depth=2", "."}, nested(3), nested(3) + "\n", ""},
		{"zero", []string{"--max-nesting-depth=0", "."}, "", "", invalidError},
		{"below -1", []string{"--max-nesting-depth=-2", "."}, "", "", invalidError},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "input")
			if err := os.WriteFile(file, []byte(scenario.input), 0600); err != nil {
				t.Fatal(err)
			}
			yqlib.ConfiguredSecurityPreferences = previousSecurity
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			command.SetArgs(append(append([]string{"eval"}, scenario.args...), file))
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatal("unexpected output")
			}
		})
	}
}

func TestHclDepthLimitFlag(t *testing.T) {
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousInputFormat, previousOutputFormat := inputFormat, outputFormat
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		inputFormat, outputFormat = previousInputFormat, previousOutputFormat
	}()
	const limitError = "HCL nesting exceeds the limit of 2 levels; use --max-nesting-depth=-1 to disable the limit (unsafe for untrusted input)"
	const flagError = "--max-nesting-depth must be positive, or -1 to disable the limit"
	deepHcl := "a = " + strings.Repeat("[", 10001) + strings.Repeat("]", 10001) + "\n"

	for _, scenario := range []struct{ name, flag, input, expected, err string }{
		{"default", "", deepHcl, "", strings.Replace(limitError, "2 levels", "10000 levels", 1)},
		{"disabled", "--max-nesting-depth=-1", deepHcl, "1\n", ""},
		{"exact limit", "--max-nesting-depth=2", "a = [[1]]\n", "1\n", ""},
		{"over limit", "--max-nesting-depth=2", "a = [[[1]]]\n", "", limitError},
		{"negative", "--max-nesting-depth=-2", "a = 1\n", "", flagError},
		{"zero", "--max-nesting-depth=0", "a = 1\n", "", flagError},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "input.hcl")
			if err := os.WriteFile(file, []byte(scenario.input), 0600); err != nil {
				t.Fatal(err)
			}
			// flags write to the preferences, so each scenario needs to start from the defaults
			yqlib.ConfiguredSecurityPreferences = previousSecurity
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			args := []string{"eval", "-p=hcl", "-o=yaml", "length", file}
			if scenario.flag != "" {
				args = append(args, scenario.flag)
			}
			command.SetArgs(args)
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatalf("expected output %q, got %q", scenario.expected, output.String())
			}
		})
	}
}

func TestMaxNestingDepthFlagGovernsAllFormats(t *testing.T) {
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousInputFormat, previousOutputFormat, previousIndent := inputFormat, outputFormat, indent
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		inputFormat, outputFormat, indent = previousInputFormat, previousOutputFormat, previousIndent
	}()
	limitError := func(format string) string {
		return format + " nesting exceeds the limit of 2 levels; use --max-nesting-depth=-1 to disable the limit (unsafe for untrusted input)"
	}
	// more than the default limit, and than the fixed limit of the JSON library
	const deep = 10001
	deepXML := strings.Repeat("<a>", deep) + "x" + strings.Repeat("</a>", deep)
	deepJSON := strings.Repeat(`{"a":`, deep) + `"x"` + strings.Repeat("}", deep)

	for _, scenario := range []struct {
		name, limit, inputFormat, outputFormat, input, expected, err string
	}{
		{"json", "2", "json", "yaml", "[[[1]]]", "", limitError("JSON")},
		{"xml", "2", "xml", "yaml", "<a><b><c/></b></a>", "", limitError("XML")},
		{"hcl", "2", "hcl", "yaml", "a = [[[1]]]\n", "", limitError("HCL")},
		{"xml to json", "2", "xml", "json", "<a><b>x</b></a>", `{"a":{"b":"x"}}` + "\n", ""},
		// the attribute is another level in JSON, but not in XML
		{"xml to json over the limit in json", "2", "xml", "json", `<a><b c="x"/></a>`, "", limitError("JSON")},
		{"xml to json disabled", "-1", "xml", "json", deepXML, deepJSON + "\n", ""},
		{"hcl to json disabled", "-1", "hcl", "json", "a = " + strings.Repeat("[", deep) + strings.Repeat("]", deep) + "\n",
			`{"a":` + strings.Repeat("[", deep) + strings.Repeat("]", deep) + "}\n", ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "input")
			if err := os.WriteFile(file, []byte(scenario.input), 0600); err != nil {
				t.Fatal(err)
			}
			yqlib.ConfiguredSecurityPreferences = previousSecurity
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			command.SetArgs([]string{"eval", "-p", scenario.inputFormat, "-o", scenario.outputFormat, "-I0", "--max-nesting-depth=" + scenario.limit, ".", file})
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatal("unexpected output")
			}
		})
	}
}

func TestINIExpansionLimitFlag(t *testing.T) {
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousInputFormat, previousOutputFormat := inputFormat, outputFormat
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		inputFormat, outputFormat = previousInputFormat, previousOutputFormat
	}()
	const limitError = `replacing INI references such as %(name)s exceeds the limit of 5 bytes, reached at key "b" in section "s"; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)`
	const flagError = "--max-expansion-bytes must be -1 or greater"
	// "%(a)s" is 5 bytes, and "0123456789" is 10
	const input = "[s]\na = 0123456789\nb = %(a)s\n"
	const longInput = "[s]\na = 0123456789\nb = %(a)s!%(a)s\n"

	for _, scenario := range []struct{ name, flag, input, expected, err string }{
		{"default", "", longInput, "0123456789!0123456789\n", ""},
		{"exact limit", "--max-expansion-bytes=5", input, "0123456789\n", ""},
		{"over limit", "--max-expansion-bytes=5", longInput, "", limitError},
		{"disabled", "--max-expansion-bytes=-1", longInput, "0123456789!0123456789\n", ""},
		{"negative", "--max-expansion-bytes=-2", input, "", flagError},
		{"zero", "--max-expansion-bytes=0", input, "", strings.Replace(limitError, "5 bytes", "0 bytes", 1)},
		{"zero without growth", "--max-expansion-bytes=0", "[s]\na = 01234\nb = %(a)s\n", "01234\n", ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "input.ini")
			if err := os.WriteFile(file, []byte(scenario.input), 0600); err != nil {
				t.Fatal(err)
			}
			// flags write to the preferences, so each scenario needs to start from the defaults
			yqlib.ConfiguredSecurityPreferences = previousSecurity
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			args := []string{"eval", "-p=ini", "-o=yaml", ".s.b", file}
			if scenario.flag != "" {
				args = append(args, scenario.flag)
			}
			command.SetArgs(args)
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatalf("expected output %q, got %q", scenario.expected, output.String())
			}
		})
	}
}

func TestExpansionBytesFlagCoversAliasesAndINI(t *testing.T) {
	if yqlib.NewINIDecoder(yqlib.ConfiguredINIPreferences) == nil || yqlib.NewJSONEncoder(yqlib.ConfiguredJSONPreferences) == nil {
		t.Skip("no support for INI input or JSON output")
	}
	previousSecurity := yqlib.ConfiguredSecurityPreferences
	previousInputFormat, previousOutputFormat, previousIndent := inputFormat, outputFormat, indent
	defer func() {
		yqlib.ConfiguredSecurityPreferences = previousSecurity
		inputFormat, outputFormat, indent = previousInputFormat, previousOutputFormat, previousIndent
	}()
	for _, format := range []struct{ name, input, expected, err string }{
		{"yaml", "a: &a [0123456789x]\nb: *a\n", `{"a":["0123456789x"],"b":["0123456789x"]}`, "YAML alias expansion exceeds"},
		{"ini", "a = 0123456789x\nb = %(a)s\n", `{"a":"0123456789x","b":"0123456789x"}`, "replacing INI references such as %(name)s exceeds"},
	} {
		for _, scenario := range []struct {
			flag        string
			expectError bool
		}{
			{"--max-expansion-bytes=5", true},
			{"--max-expansion-bytes=1000", false},
			{"--max-expansion-bytes=-1", false},
		} {
			t.Run(format.name+scenario.flag, func(t *testing.T) {
				file := filepath.Join(t.TempDir(), "input")
				if err := os.WriteFile(file, []byte(format.input), 0600); err != nil {
					t.Fatal(err)
				}
				yqlib.ConfiguredSecurityPreferences = previousSecurity
				command := New()
				command.SilenceErrors = true
				command.SilenceUsage = true
				var output bytes.Buffer
				command.SetOut(&output)
				command.SetArgs([]string{"eval", "-p=" + format.name, "-o=json", "-I=0", scenario.flag, file})
				err := command.Execute()
				if scenario.expectError {
					if err == nil || !strings.Contains(err.Error(), format.err) || !strings.Contains(err.Error(), "--max-expansion-bytes=-1") {
						t.Fatalf("expected error %q naming the flag, got %v", format.err, err)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if output.String() != format.expected+"\n" {
					t.Fatalf("expected output %q, got %q", format.expected, output.String())
				}
			})
		}
	}
}

func TestHclLoopLimitFlag(t *testing.T) {
	if yqlib.NewHclDecoder() == nil {
		t.Skip("no support for HCL input")
	}
	previousHcl := yqlib.ConfiguredHclPreferences
	previousInputFormat, previousOutputFormat := inputFormat, outputFormat
	defer func() {
		yqlib.ConfiguredHclPreferences = previousHcl
		inputFormat, outputFormat = previousInputFormat, previousOutputFormat
	}()
	const flagError = "--max-hcl-loop-iterations must be positive, or -1 to disable the limit"
	const limitError = "HCL loop on line 1 exceeds the limit of %d loop iterations in a file; use --max-hcl-loop-iterations=-1 to disable the limit (unsafe for untrusted input)"
	nested := func(levels int) string {
		return "a = " + strings.Repeat("[for x in [1, 2] : ", levels) + "1" + strings.Repeat("]", levels) + "\n"
	}

	for _, scenario := range []struct {
		name     string
		args     []string
		input    string
		expected string
		err      string
	}{
		{"default", nil, nested(10), "2\n", ""},
		{"over default", nil, nested(60), "", fmt.Sprintf(limitError, yqlib.DefaultMaxHclLoopIterations)},
		{"exact limit", []string{"--max-hcl-loop-iterations=14"}, nested(3), "2\n", ""},
		{"over limit", []string{"--max-hcl-loop-iterations=13"}, nested(3), "", fmt.Sprintf(limitError, 13)},
		{"disabled", []string{"--max-hcl-loop-iterations=-1"}, nested(17), "2\n", ""},
		{"invalid limit", []string{"--max-hcl-loop-iterations=-2"}, "a = 1\n", "", flagError},
		{"zero", []string{"--max-hcl-loop-iterations=0"}, "a = 1\n", "", flagError},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "input.hcl")
			if err := os.WriteFile(file, []byte(scenario.input), 0600); err != nil {
				t.Fatal(err)
			}
			// flags write to the preferences, so each scenario needs to start from the defaults
			yqlib.ConfiguredHclPreferences = previousHcl
			command := New()
			command.SilenceErrors = true
			command.SilenceUsage = true
			var output bytes.Buffer
			command.SetOut(&output)
			command.SetArgs(append([]string{"eval", "-p=hcl", "-o=yaml", ".a | length", file}, scenario.args...))
			err := command.Execute()
			if scenario.err == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if scenario.err != "" && (err == nil || !strings.HasSuffix(err.Error(), scenario.err)) {
				t.Fatalf("expected error %q, got %v", scenario.err, err)
			}
			if output.String() != scenario.expected {
				t.Fatalf("expected output %q, got %q", scenario.expected, output.String())
			}
		})
	}
}
