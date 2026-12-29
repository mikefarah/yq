package cmd

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// runWithEnvFlags runs a command that does nothing, so that only the flag handling is tested
func runWithEnvFlags(t *testing.T, env map[string]string, args ...string) (*cobra.Command, error) {
	t.Helper()
	previousSecurity, previousHcl := yqlib.ConfiguredSecurityPreferences, yqlib.ConfiguredHclPreferences
	previousLua, previousINI := yqlib.ConfiguredLuaPreferences, yqlib.ConfiguredINIPreferences
	previousShell := yqlib.ConfiguredShellVariablesPreferences
	t.Cleanup(func() {
		yqlib.ConfiguredSecurityPreferences, yqlib.ConfiguredHclPreferences = previousSecurity, previousHcl
		yqlib.ConfiguredLuaPreferences, yqlib.ConfiguredINIPreferences = previousLua, previousINI
		yqlib.ConfiguredShellVariablesPreferences = previousShell
	})
	command := New()
	unwrapFlag := *unwrapScalarFlag.(*unwrapScalarFlagStrc)
	t.Cleanup(func() { *unwrapScalarFlag.(*unwrapScalarFlagStrc) = unwrapFlag })
	command.PersistentFlags().VisitAll(func(flag *pflag.Flag) {
		t.Setenv(flagEnvName(flag.Name), env[flagEnvName(flag.Name)])
		previous := flag.Value.String()
		t.Cleanup(func() {
			if err := flag.Value.Set(previous); err != nil {
				t.Errorf("could not restore %v: %v", flag.Name, err)
			}
		})
	})
	command.SilenceErrors = true
	command.SilenceUsage = true
	command.SetOut(&bytes.Buffer{})
	noop := &cobra.Command{Use: "noop", RunE: func(_ *cobra.Command, _ []string) error { return nil }}
	command.AddCommand(noop)
	command.SetArgs(append([]string{"noop"}, args...))
	return noop, command.Execute()
}

func TestEnvFlags(t *testing.T) {
	for flagName, envName := range map[string]string{
		"max-alias-expansion-nodes":                "YQ_MAX_ALIAS_EXPANSION_NODES",
		"max-expansion-bytes":                      "YQ_MAX_EXPANSION_BYTES",
		"max-array-padding-nodes":                  "YQ_MAX_ARRAY_PADDING_NODES",
		"max-nesting-depth":                        "YQ_MAX_NESTING_DEPTH",
		"max-hcl-loop-iterations":                  "YQ_MAX_HCL_LOOP_ITERATIONS",
		"security-allow-load-any-path":             "YQ_SECURITY_ALLOW_LOAD_ANY_PATH",
		"security-allow-write-any-path":            "YQ_SECURITY_ALLOW_WRITE_ANY_PATH",
		"security-allow-unsafe-lua-scalars":        "YQ_SECURITY_ALLOW_UNSAFE_LUA_SCALARS",
		"security-allow-unquoted-hcl-expressions":  "YQ_SECURITY_ALLOW_UNQUOTED_HCL_EXPRESSIONS",
		"security-allow-unsafe-ini-encoding":       "YQ_SECURITY_ALLOW_UNSAFE_INI_ENCODING",
		"security-force-never-escape-shell-output": "YQ_SECURITY_FORCE_NEVER_ESCAPE_SHELL_OUTPUT",
	} {
		envValue, flagValue, invalidValue := "true", "false", "maybe"
		if strings.HasPrefix(flagName, "max-") {
			envValue, flagValue, invalidValue = "7", "8", "lots"
		}
		check := func(name string, env string, expected string, args ...string) {
			t.Run(flagName+" "+name, func(t *testing.T) {
				command, err := runWithEnvFlags(t, map[string]string{envName: env}, args...)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				flag := command.Flag(flagName)
				if expected == "" {
					expected = flag.DefValue
				}
				if actual := flag.Value.String(); actual != expected {
					t.Fatalf("expected %v, got %v", expected, actual)
				}
			})
		}
		check("from env", envValue, envValue)
		check("empty env", "", "")
		check("flag wins over env", envValue, flagValue, "--"+flagName+"="+flagValue)
		check("flag wins over invalid env", invalidValue, flagValue, "--"+flagName+"="+flagValue)

		t.Run(flagName+" invalid env", func(t *testing.T) {
			_, err := runWithEnvFlags(t, map[string]string{envName: invalidValue})
			if err == nil || !strings.HasPrefix(err.Error(), "environment variable "+envName+": ") {
				t.Fatalf("expected an error naming %v, got %v", envName, err)
			}
		})
	}
}

func TestEnvFlagsOutOfRange(t *testing.T) {
	for envName, expected := range map[string]string{
		"YQ_MAX_ALIAS_EXPANSION_NODES": "YQ_MAX_ALIAS_EXPANSION_NODES must be -1 or greater",
		"YQ_MAX_EXPANSION_BYTES":       "YQ_MAX_EXPANSION_BYTES must be -1 or greater",
		"YQ_MAX_ARRAY_PADDING_NODES":   "YQ_MAX_ARRAY_PADDING_NODES must be -1 or greater",
		"YQ_MAX_NESTING_DEPTH":         "YQ_MAX_NESTING_DEPTH must be positive, or -1 to disable the limit",
		"YQ_MAX_HCL_LOOP_ITERATIONS":   "YQ_MAX_HCL_LOOP_ITERATIONS must be positive, or -1 to disable the limit",
	} {
		t.Run(envName, func(t *testing.T) {
			_, err := runWithEnvFlags(t, map[string]string{envName: "-2"})
			if err == nil || err.Error() != expected {
				t.Fatalf("expected error %q, got %v", expected, err)
			}
		})
	}
}

func TestCommandLineOnlyFlagsIgnoreEnv(t *testing.T) {
	for _, scenario := range []struct{ flag, envValue, unset, flagValue string }{
		{"inplace", "true", "false", "true"},
		{"inplace", "maybe", "false", "true"},
		{"expression", ".a", "", ".b"},
		{"from-file", "env.yq", "", "flag.yq"},
		{"front-matter", "extract", "", "process"},
		{"null-input", "true", "false", "true"},
		{"null-input", "maybe", "false", "true"},
		{"split-exp", ".a", "", ".b"},
		{"split-exp-file", "env.yq", "", "flag.yq"},
	} {
		t.Run(scenario.flag+" "+scenario.envValue, func(t *testing.T) {
			env := map[string]string{flagEnvName(scenario.flag): scenario.envValue}
			command, err := runWithEnvFlags(t, env)
			if err != nil {
				t.Fatal(err)
			}
			if flag := command.Flag(scenario.flag); flag.Changed || flag.Value.String() != scenario.unset {
				t.Fatalf("expected --%v to be left alone, got %q", scenario.flag, flag.Value)
			}

			command, err = runWithEnvFlags(t, env, "--"+scenario.flag+"="+scenario.flagValue)
			if err != nil {
				t.Fatal(err)
			}
			if actual := command.Flag(scenario.flag).Value.String(); actual != scenario.flagValue {
				t.Fatalf("expected --%v to be %q, got %q", scenario.flag, scenario.flagValue, actual)
			}
		})
	}
}

func TestEnvNotesLeaveOutCommandLineOnlyFlags(t *testing.T) {
	notes := envNotes(New(), "--"+strings.Join(commandLineOnlyFlags, ", --")+" and --no-doc")
	expected := []string{"--no-doc can also be set with YQ_NO_DOC"}
	if !slices.Equal(notes, expected) {
		t.Fatalf("expected %q, got %q", expected, notes)
	}
}

func TestHelpListsCommandLineOnlyFlags(t *testing.T) {
	_, list, _ := strings.Cut(envFlagsHelp, "can only be given on the command line:")
	listed := strings.Fields(strings.ReplaceAll(list, ",", " "))
	for _, flagName := range commandLineOnlyFlags {
		if !slices.Contains(listed, "--"+flagName) {
			t.Errorf("expected the help to list --%v, got %q", flagName, listed)
		}
	}
}

func TestEveryOtherFlagCanBeSetFromEnv(t *testing.T) {
	New().PersistentFlags().VisitAll(func(flag *pflag.Flag) {
		switch flag.Name {
		case "expression", "from-file", "front-matter", "inplace", "null-input", "split-exp", "split-exp-file":
			return
		}
		var value string
		switch flag.Value.Type() {
		case "bool":
			value = "true"
			if flag.DefValue == "true" {
				value = "false"
			}
		case "int":
			value = "7"
		case "char":
			value = ";"
		default:
			value = "xyz"
		}
		t.Run(flag.Name, func(t *testing.T) {
			command, err := runWithEnvFlags(t, map[string]string{flagEnvName(flag.Name): value})
			if err != nil {
				t.Fatal(err)
			}
			if actual := command.Flag(flag.Name).Value.String(); actual != value {
				t.Fatalf("expected %v, got %v", value, actual)
			}
		})
	})
}

func TestFlagEnvName(t *testing.T) {
	for flagName, expected := range map[string]string{
		"indent":                          "YQ_INDENT",
		"output-format":                   "YQ_OUTPUT_FORMAT",
		"prettyPrint":                     "YQ_PRETTY_PRINT",
		"unwrapScalar":                    "YQ_UNWRAP_SCALAR",
		"security-allow-load-dir":         "YQ_SECURITY_ALLOW_LOAD_DIR",
		"security-enable-system-operator": "YQ_SECURITY_ENABLE_SYSTEM_OPERATOR",
	} {
		if actual := flagEnvName(flagName); actual != expected {
			t.Errorf("expected %v, got %v", expected, actual)
		}
	}
}

func TestFlagsOverrideRelatedEnv(t *testing.T) {
	for _, scenario := range []struct{ flag, envFlag, envValue, unset string }{
		{"--no-colors", "colors", "true", "false"},
		{"--output-format=yaml", "tojson", "true", "false"},
		{"--split-exp=.a", "split-exp-file", "exp.yq", ""},
		{"--split-exp=.a", "inplace", "true", "false"},
		{"--split-exp-file=exp.yq", "inplace", "true", "false"},
		{"--split-exp=.a", "colors", "true", "false"},
		{"--split-exp=.a", "nul-output", "true", "false"},
		{"--split-exp=.a", "debug-node-info", "true", "false"},
		{"--split-exp=.a", "output-format", "json", "json"},
		{"--split-exp-file=exp.yq", "colors", "true", "false"},
		{"--split-exp-file=exp.yq", "nul-output", "true", "false"},
		{"--split-exp-file=exp.yq", "debug-node-info", "true", "false"},
		{"--inplace", "split-exp", ".a", ""},
		{"--inplace", "split-exp-file", "exp.yq", ""},
		{"--inplace", "null-input", "true", "false"},
		{"--inplace", "colors", "true", "false"},
		{"--inplace", "nul-output", "true", "false"},
		{"--inplace", "debug-node-info", "true", "false"},
		{"--inplace", "output-format", "json", "auto"},
		{"--inplace", "tojson", "true", "false"},
		{"--inplace=false", "output-format", "json", "json"},
		{"--null-input", "inplace", "true", "false"},
		{"--null-input", "front-matter", "extract", ""},
		{"--front-matter=extract", "null-input", "true", "false"},
		{"--output-format=yaml", "debug-node-info", "true", "false"},
		{"--tojson", "debug-node-info", "true", "false"},
		{"--lua-prefix=x", "lua-globals", "true", "false"},
		{"--lua-suffix=x", "lua-globals", "true", "false"},
		{"--xml-proc-inst-prefix=x", "xml-skip-proc-inst", "true", "false"},
		{"--xml-directive-name=x", "xml-skip-directives", "true", "false"},
		{"--expression=.a", "from-file", "exp.yq", ""},
		{"--security-allow-load-dir=/shared", "security-allow-load-any-path", "true", "false"},
		{"--security-allow-load-dir=", "security-allow-load-any-path", "true", "false"},
	} {
		t.Run(scenario.flag+" "+scenario.envFlag, func(t *testing.T) {
			command, err := runWithEnvFlags(t, map[string]string{flagEnvName(scenario.envFlag): scenario.envValue}, scenario.flag)
			if err != nil {
				t.Fatal(err)
			}
			if actual := command.Flag(scenario.envFlag).Value.String(); actual != scenario.unset {
				t.Fatalf("expected --%v to be %q, got %q", scenario.envFlag, scenario.unset, actual)
			}
		})
	}
}

func TestAllowLoadDirFlag(t *testing.T) {
	const flag = "--security-allow-load-dir="
	list := func(dirs ...string) string { return strings.Join(dirs, string(os.PathListSeparator)) }
	for _, scenario := range []struct {
		description string
		env         string
		args        []string
		expected    []string
	}{
		{"default", "", nil, nil},
		{"one", "", []string{flag + "/shared"}, []string{"/shared"}},
		{"repeated", "", []string{flag + "/shared", flag + ".."}, []string{"/shared", ".."}},
		{"separate value", "", []string{"--security-allow-load-dir", "/shared"}, []string{"/shared"}},
		{"list in flag", "", []string{flag + list("/shared", "/etc/config"), flag + "/more"}, []string{"/shared", "/etc/config", "/more"}},
		{"comma is part of the name", "", []string{flag + "/a,b"}, []string{"/a,b"}},
		{"one from env", "/shared", nil, []string{"/shared"}},
		{"several from env", list("/shared", "/etc/config"), nil, []string{"/shared", "/etc/config"}},
		{"comma from env", list("/a,b", "/c"), nil, []string{"/a,b", "/c"}},
		{"empty entries from env", list("", "/shared", "", "/etc/config", ""), nil, []string{"/shared", "/etc/config"}},
		{"only separators from env", list("", "", ""), nil, nil},
		{"flag replaces env", list("/shared", "/etc/config"), []string{flag + "/other", flag + "/more"}, []string{"/other", "/more"}},
		{"empty flag clears env", "/shared", []string{flag}, nil},
	} {
		t.Run(scenario.description, func(t *testing.T) {
			command, err := runWithEnvFlags(t, map[string]string{"YQ_SECURITY_ALLOW_LOAD_DIR": scenario.env}, scenario.args...)
			if err != nil {
				t.Fatal(err)
			}
			if actual := yqlib.ConfiguredSecurityPreferences.AllowLoadDirs; !slices.Equal(actual, scenario.expected) {
				t.Errorf("expected %q, got %q", scenario.expected, actual)
			}
			if actual := command.Flag("security-allow-load-dir").Value.String(); actual != list(scenario.expected...) {
				t.Errorf("expected the flag to print as %q, got %q", list(scenario.expected...), actual)
			}
		})
	}
}

func TestAllowLoadDirIsResetByNew(t *testing.T) {
	if _, err := runWithEnvFlags(t, nil, "--security-allow-load-dir=/shared"); err != nil {
		t.Fatal(err)
	}
	New()
	if actual := yqlib.ConfiguredSecurityPreferences.AllowLoadDirs; len(actual) != 0 {
		t.Errorf("expected no directories, got %q", actual)
	}
}
