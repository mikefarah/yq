package cmd

import (
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Using one of these flags on the command line means ignoring the environment
// variables of the flags it conflicts with, or that would take effect over it.
var flagsOverridingEnv = map[string][]string{
	"no-colors":               {"colors"},
	"output-format":           {"tojson", "debug-node-info"},
	"tojson":                  {"debug-node-info"},
	"expression":              {"from-file"},
	"inplace":                 {"split-exp", "split-exp-file", "null-input"},
	"split-exp":               {"split-exp-file", "inplace"},
	"split-exp-file":          {"inplace"},
	"null-input":              {"inplace", "front-matter"},
	"front-matter":            {"null-input"},
	"colors":                  {"inplace", "split-exp", "split-exp-file"},
	"debug-node-info":         {"inplace", "split-exp", "split-exp-file"},
	"nul-output":              {"inplace", "split-exp", "split-exp-file"},
	"lua-prefix":              {"lua-globals"},
	"lua-suffix":              {"lua-globals"},
	"xml-proc-inst-prefix":    {"xml-skip-proc-inst"},
	"xml-directive-name":      {"xml-skip-directives"},
	"security-allow-load-dir": {"security-allow-load-any-path"},
}

// Variables meant for what yq prints must not damage the files it writes.
// Updating a file in place also ignores the ones that would change its format
// or lose some of its contents. Style preferences, such as indent, still apply.
var (
	envFlagsIgnoredInFiles = []string{"colors", "debug-node-info", "nul-output"}
	envFlagsIgnoredInPlace = []string{
		"input-format", "output-format", "tojson", "front-matter", "ini-key-value-delimiters",
		"no-doc", "header-preprocess", "unwrapScalar", "lua-globals",
		"xml-skip-proc-inst", "xml-skip-directives", "xml-keep-namespace", "xml-raw-token",
	}
)

// flags set from the environment, by applyEnvFlags
var flagsFromEnv = map[string]bool{}

// what applyEnvFlags did with each variable, for logEnvFlags
var envFlagsLog []string

var flagInMessage = regexp.MustCompile(`--[a-zA-Z][a-zA-Z-]*`)

var camelCaseBoundary = regexp.MustCompile("([a-z])([A-Z])")

// flagEnvName returns the environment variable for a flag,
// e.g. YQ_MAX_NESTING_DEPTH for max-nesting-depth and YQ_PRETTY_PRINT for prettyPrint
func flagEnvName(flagName string) string {
	name := camelCaseBoundary.ReplaceAllString(flagName, "${1}_${2}")
	return "YQ_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

// All persistent flags can be set from the environment. --help and --version
// are not persistent, as they are actions rather than settings; YQ_VERSION is
// also commonly used by scripts that install yq.
const envFlagsHelp = `
Flags other than --help and --version can also be set with environment variables, for example
YQ_OUTPUT_FORMAT=json for --output-format and YQ_PRETTY_PRINT=true for --prettyPrint.
The command line takes precedence over them.
`

// ignoresEnvFlags is true for commands that don't evaluate anything, so that a
// bad environment variable can't break them
func ignoresEnvFlags(cmd *cobra.Command) bool {
	switch cmd.Name() {
	case "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
		return true
	}
	return version
}

// applyEnvFlags sets flags that were not given on the command line from their
// environment variables. Empty variables are ignored.
func applyEnvFlags(cmd *cobra.Command) error {
	flagsFromEnv = map[string]bool{}
	envFlagsLog = nil
	if ignoresEnvFlags(cmd) {
		return nil
	}
	flags := cmd.Root().PersistentFlags()
	ignored := map[string]bool{}
	for flagName, envFlagNames := range flagsOverridingEnv {
		flag := flags.Lookup(flagName)
		turnedOff := flag.Value.Type() == "bool" && flag.Value.String() == "false"
		if flag.Changed && !turnedOff {
			ignore(ignored, envFlagNames)
		}
	}

	// anything but processing front matter leaves out the rest of the file
	if frontMatter != "" && frontMatter != "process" {
		ignored["inplace"] = true
	}

	// these decide which of the other variables apply
	modeFlags := []string{"inplace", "split-exp", "split-exp-file"}
	for _, flagName := range modeFlags {
		if err := applyEnvFlag(flags.Lookup(flagName), ignored); err != nil {
			return err
		}
	}
	if writeInplace || splitFileExp != "" || splitFileExpFile != "" {
		ignore(ignored, envFlagsIgnoredInFiles)
	}
	if writeInplace {
		ignore(ignored, envFlagsIgnoredInPlace)
	}

	var err error
	flags.VisitAll(func(flag *pflag.Flag) {
		if err == nil && !slices.Contains(modeFlags, flag.Name) {
			err = applyEnvFlag(flag, ignored)
		}
	})
	return err
}

func ignore(ignored map[string]bool, flagNames []string) {
	for _, flagName := range flagNames {
		ignored[flagName] = true
	}
}

func applyEnvFlag(flag *pflag.Flag, ignored map[string]bool) error {
	envName := flagEnvName(flag.Name)
	value := os.Getenv(envName)
	if value == "" {
		return nil
	}
	if flag.Changed {
		envFlagsLog = append(envFlagsLog, fmt.Sprintf("ignored %v=%q, as the flag was given on the command line", envName, value))
		return nil
	}
	if ignored[flag.Name] {
		envFlagsLog = append(envFlagsLog, fmt.Sprintf("ignored %v=%q, as it conflicts with another flag or does not apply when writing files", envName, value))
		return nil
	}
	if err := flag.Value.Set(value); err != nil {
		return fmt.Errorf("environment variable %v: invalid value %q: %w", envName, value, err)
	}
	flag.Changed = true
	flagsFromEnv[flag.Name] = true
	envFlagsLog = append(envFlagsLog, fmt.Sprintf("applied %v=%q", envName, value))
	return nil
}

// logEnvFlags is separate from applyEnvFlags as the environment can turn on
// verbose logging
func logEnvFlags() {
	for _, message := range envFlagsLog {
		yqlib.GetLogger().Debugf("environment variables: %v", message)
	}
}

// ignoreEnvExpression drops an expression set from the environment when there
// is one in the arguments
func ignoreEnvExpression(args []string) {
	if len(args) == 0 || args[0] == "-" || (maybeFile(args[0]) && !strings.HasSuffix(args[0], ".yq")) {
		return
	}
	if flagsFromEnv["expression"] {
		yqlib.GetLogger().Debugf("environment variables: ignored %v, as there is an expression in the arguments", flagEnvName("expression"))
		forceExpression = ""
	}
	if flagsFromEnv["from-file"] {
		yqlib.GetLogger().Debugf("environment variables: ignored %v, as there is an expression in the arguments", flagEnvName("from-file"))
		expressionFile = ""
	}
}

// settingName names a setting the way the user gave it, for error messages
func settingName(flagName string) string {
	if flagsFromEnv[flagName] {
		return flagEnvName(flagName)
	}
	return "--" + flagName
}

// nameEnvFlags adds which of the flags were set from the environment to an
// error about using them together, as they can't be seen in the command
func nameEnvFlags(err error, flagNames ...string) error {
	var envNames []string
	for _, flagName := range flagNames {
		if flagsFromEnv[flagName] {
			envNames = append(envNames, flagEnvName(flagName))
		}
	}
	if err == nil || len(envNames) == 0 {
		return err
	}
	return fmt.Errorf("%w (set in the environment: %v)", err, strings.Join(envNames, ", "))
}

// envNotes explains the environment variables of the flags that a message
// mentions. Flags given on the command line are left out, as the user knows how
// to set those.
func envNotes(rootCmd *cobra.Command, message string) []string {
	var notes []string
	seen := map[string]bool{}
	for _, match := range flagInMessage.FindAllString(message, -1) {
		flag := rootCmd.PersistentFlags().Lookup(strings.TrimPrefix(match, "--"))
		if flag == nil || seen[flag.Name] {
			continue
		}
		seen[flag.Name] = true
		envName := flagEnvName(flag.Name)
		if flagsFromEnv[flag.Name] {
			notes = append(notes, fmt.Sprintf("%v is currently set to %v by %v", match, flag.Value, envName))
		} else if !flag.Changed && !strings.Contains(message, envName) {
			notes = append(notes, fmt.Sprintf("%v can also be set with %v", match, envName))
		}
	}
	return notes
}

// PrintEnvNotes follows an error that mentions flags with their environment variables
func PrintEnvNotes(rootCmd *cobra.Command, err error) {
	for _, note := range envNotes(rootCmd, err.Error()) {
		rootCmd.PrintErrln("Note: " + note)
	}
}

// addEnvNotesToLog is a slog ReplaceAttr function that does the same for warnings
func addEnvNotesToLog(rootCmd *cobra.Command) func([]string, slog.Attr) slog.Attr {
	return func(_ []string, attr slog.Attr) slog.Attr {
		if attr.Key == slog.MessageKey {
			if notes := envNotes(rootCmd, attr.Value.String()); len(notes) > 0 {
				attr.Value = slog.StringValue(fmt.Sprintf("%v (%v)", attr.Value, strings.Join(notes, "; ")))
			}
		}
		return attr
	}
}
