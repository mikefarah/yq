package cmd

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
	"github.com/spf13/cobra"
)

type runeValue rune

func newRuneVar(p *rune) *runeValue {
	return (*runeValue)(p)
}

func (r *runeValue) String() string {
	return string(*r)
}

func (r *runeValue) Set(rawVal string) error {
	val := strings.ReplaceAll(rawVal, "\\n", "\n")
	val = strings.ReplaceAll(val, "\\t", "\t")
	val = strings.ReplaceAll(val, "\\r", "\r")
	val = strings.ReplaceAll(val, "\\f", "\f")
	val = strings.ReplaceAll(val, "\\v", "\v")
	if len(val) != 1 {
		return fmt.Errorf("[%v] is not a valid character. Must be length 1 was %v", val, len(val))
	}
	*r = runeValue(rune(val[0]))
	return nil
}

func (r *runeValue) Type() string {
	return "char"
}

func New() *cobra.Command {
	var rootCmd = &cobra.Command{
		Use:   "yq",
		Short: "yq is a lightweight and portable command-line data file processor.",
		Long: `yq is a portable command-line data file processor (https://github.com/mikefarah/yq/) 
See https://mikefarah.gitbook.io/yq/ for detailed documentation and examples.`,
		Example: `
# yq tries to auto-detect the file format based off the extension, and defaults to YAML if it's unknown (or piping through STDIN)
# Use the '-p/--input-format' flag to specify a format type.
cat file.xml | yq -p xml

# read the "stuff" node from "myfile.yml"
yq '.stuff' < myfile.yml

# update myfile.yml in place
yq -i '.stuff = "foo"' myfile.yml

# print contents of sample.json as idiomatic YAML
yq -P -oy sample.json
`,

		RunE: func(cmd *cobra.Command, args []string) error {
			if version {
				cmd.Print(GetVersionDisplay())
				return nil
			}
			return evaluateSequence(cmd, args)

		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("security-max-alias-expansion-nodes") {
				yqlib.ConfiguredSecurityPreferences.MaxAliasExpansionNodesSet = true
			}
			if cmd.Flags().Changed("security-max-alias-expansion-bytes") {
				yqlib.ConfiguredSecurityPreferences.MaxAliasExpansionBytesSet = true
			}
			if cmd.Flags().Changed("security-max-array-padding-nodes") {
				yqlib.ConfiguredSecurityPreferences.MaxArrayPaddingNodesSet = true
			}
			if yqlib.ConfiguredSecurityPreferences.EffectiveMaxAliasExpansionNodes() < -1 {
				return fmt.Errorf("--security-max-alias-expansion-nodes must be -1 or greater")
			}
			if yqlib.ConfiguredSecurityPreferences.EffectiveMaxAliasExpansionBytes() < -1 {
				return fmt.Errorf("--security-max-alias-expansion-bytes must be -1 or greater")
			}
			if yqlib.ConfiguredSecurityPreferences.EffectiveMaxArrayPaddingNodes() < -1 {
				return fmt.Errorf("--security-max-array-padding-nodes must be -1 or greater")
			}
			if maxDepth := yqlib.ConfiguredJSONPreferences.MaxDepth; maxDepth < -1 || (maxDepth == 0 && cmd.Flags().Changed("json-max-depth")) {
				return fmt.Errorf("--json-max-depth must be positive, or -1 to disable the limit")
			}
			if maxDepth := yqlib.ConfiguredXMLPreferences.MaxDepth; maxDepth < -1 || (maxDepth == 0 && cmd.Flags().Changed("xml-max-depth")) {
				return fmt.Errorf("--xml-max-depth must be positive, or -1 to disable the limit")
			}
			if maxSize := yqlib.ConfiguredHclPreferences.MaxEvaluationSize; maxSize < -1 || (maxSize == 0 && cmd.Flags().Changed("hcl-max-evaluation-size")) {
				return fmt.Errorf("--hcl-max-evaluation-size must be positive, or -1 to disable the limit")
			}
			if maxDepth := yqlib.ConfiguredHclPreferences.MaxDepth; maxDepth < -1 || (maxDepth == 0 && cmd.Flags().Changed("hcl-max-depth")) {
				return fmt.Errorf("--hcl-max-depth must be positive, or -1 to disable the limit")
			}
			cmd.SetOut(cmd.OutOrStdout())

			// when NO_COLOR environment variable presents and not an empty string the coloured output should be disabled;
			// refer to no-color.org
			forceNoColor = forceNoColor || os.Getenv("NO_COLOR") != ""

			level := slog.LevelWarn
			if verbose {
				level = slog.LevelDebug
			}

			yqlib.GetLogger().SetLevel(level)
			opts := &slog.HandlerOptions{Level: level, AddSource: verbose}
			handler := slog.NewTextHandler(os.Stderr, opts)
			yqlib.GetLogger().SetSlogger(slog.New(handler))

			yqlib.InitExpressionParser()

			return nil
		},
	}

	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose mode")
	rootCmd.PersistentFlags().BoolVarP(&printNodeInfo, "debug-node-info", "", false, "debug node info")

	rootCmd.PersistentFlags().BoolVarP(&outputToJSON, "tojson", "j", false, "(deprecated) output as json. Set indent to 0 to print json in one line.")
	err := rootCmd.PersistentFlags().MarkDeprecated("tojson", "please use -o=json instead")
	if err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().StringVarP(&outputFormat, "output-format", "o", "auto", fmt.Sprintf("[auto|a|%v] output format type.", yqlib.GetAvailableOutputFormatString()))
	var outputCompletions = []string{"auto"}
	for _, formats := range yqlib.GetAvailableOutputFormats() {
		outputCompletions = append(outputCompletions, formats.FormalName)
	}

	if err = rootCmd.RegisterFlagCompletionFunc("output-format", cobra.FixedCompletions(outputCompletions, cobra.ShellCompDirectiveNoFileComp)); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().StringVarP(&inputFormat, "input-format", "p", "auto", fmt.Sprintf("[auto|a|%v] parse format for input.", yqlib.GetAvailableInputFormatString()))

	var inputCompletions = []string{"auto"}
	for _, formats := range yqlib.GetAvailableInputFormats() {
		inputCompletions = append(inputCompletions, formats.FormalName)
	}

	if err = rootCmd.RegisterFlagCompletionFunc("input-format", cobra.FixedCompletions(inputCompletions, cobra.ShellCompDirectiveNoFileComp)); err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredXMLPreferences.AttributePrefix, "xml-attribute-prefix", yqlib.ConfiguredXMLPreferences.AttributePrefix, "prefix for xml attributes")
	if err = rootCmd.RegisterFlagCompletionFunc("xml-attribute-prefix", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredXMLPreferences.ContentName, "xml-content-name", yqlib.ConfiguredXMLPreferences.ContentName, "name for xml content (if no attribute name is present).")
	if err = rootCmd.RegisterFlagCompletionFunc("xml-content-name", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredXMLPreferences.StrictMode, "xml-strict-mode", yqlib.ConfiguredXMLPreferences.StrictMode, "enables strict parsing of XML. See https://pkg.go.dev/encoding/xml for more details.")
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredXMLPreferences.KeepNamespace, "xml-keep-namespace", yqlib.ConfiguredXMLPreferences.KeepNamespace, "enables keeping namespace after parsing attributes")
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredXMLPreferences.UseRawToken, "xml-raw-token", yqlib.ConfiguredXMLPreferences.UseRawToken, "enables using RawToken method instead Token. Commonly disables namespace translations. See https://pkg.go.dev/encoding/xml#Decoder.RawToken for details.")
	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredXMLPreferences.ProcInstPrefix, "xml-proc-inst-prefix", yqlib.ConfiguredXMLPreferences.ProcInstPrefix, "prefix for xml processing instructions (e.g. <?xml version=\"1\"?>)")
	if err = rootCmd.RegisterFlagCompletionFunc("xml-proc-inst-prefix", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredXMLPreferences.DirectiveName, "xml-directive-name", yqlib.ConfiguredXMLPreferences.DirectiveName, "name for xml directives (e.g. <!DOCTYPE thing cat>)")
	if err = rootCmd.RegisterFlagCompletionFunc("xml-directive-name", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredXMLPreferences.SkipProcInst, "xml-skip-proc-inst", yqlib.ConfiguredXMLPreferences.SkipProcInst, "skip over process instructions (e.g. <?xml version=\"1\"?>)")
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredXMLPreferences.SkipDirectives, "xml-skip-directives", yqlib.ConfiguredXMLPreferences.SkipDirectives, "skip over directives (e.g. <!DOCTYPE thing cat>)")
	rootCmd.PersistentFlags().IntVar(&yqlib.ConfiguredXMLPreferences.MaxDepth, "xml-max-depth", yqlib.ConfiguredXMLPreferences.MaxDepth, "maximum nesting depth of elements when decoding XML; -1 disables the limit (unsafe for untrusted input)")
	if err = rootCmd.RegisterFlagCompletionFunc("xml-max-depth", cobra.NoFileCompletions); err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().IntVar(&yqlib.ConfiguredJSONPreferences.MaxDepth, "json-max-depth", yqlib.ConfiguredJSONPreferences.MaxDepth, "maximum nesting depth of maps and arrays when decoding or encoding JSON; -1 disables the limit (unsafe for untrusted input)")
	if err = rootCmd.RegisterFlagCompletionFunc("json-max-depth", cobra.NoFileCompletions); err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredCsvPreferences.AutoParse, "csv-auto-parse", yqlib.ConfiguredCsvPreferences.AutoParse, "parse CSV YAML/JSON values")
	rootCmd.PersistentFlags().Var(newRuneVar(&yqlib.ConfiguredCsvPreferences.Separator), "csv-separator", "CSV Separator character")

	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredTsvPreferences.AutoParse, "tsv-auto-parse", yqlib.ConfiguredTsvPreferences.AutoParse, "parse TSV YAML/JSON values")

	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredLuaPreferences.DocPrefix, "lua-prefix", yqlib.ConfiguredLuaPreferences.DocPrefix, "prefix")
	if err = rootCmd.RegisterFlagCompletionFunc("lua-prefix", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredLuaPreferences.DocSuffix, "lua-suffix", yqlib.ConfiguredLuaPreferences.DocSuffix, "suffix")
	if err = rootCmd.RegisterFlagCompletionFunc("lua-suffix", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredLuaPreferences.UnquotedKeys, "lua-unquoted", yqlib.ConfiguredLuaPreferences.UnquotedKeys, "output unquoted string keys (e.g. {foo=\"bar\"})")
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredLuaPreferences.Globals, "lua-globals", yqlib.ConfiguredLuaPreferences.Globals, "output keys as top-level global variables")
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredLuaPreferences.SecurityAllowUnsafeScalars, "security-allow-unsafe-lua-scalars", yqlib.ConfiguredLuaPreferences.SecurityAllowUnsafeScalars, "UNSAFE: allow raw Lua boolean and numeric scalars, which may execute code when loaded")
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredHclPreferences.SecurityAllowUnquotedExpressions, "security-allow-unquoted-hcl-expressions", yqlib.ConfiguredHclPreferences.SecurityAllowUnquotedExpressions, "UNSAFE: in HCL output, write plain strings that are valid HCL expressions unquoted, and double-quoted strings containing ${...} as templates, which tools such as Terraform will evaluate")
	rootCmd.PersistentFlags().IntVar(&yqlib.ConfiguredHclPreferences.MaxEvaluationSize, "hcl-max-evaluation-size", yqlib.ConfiguredHclPreferences.MaxEvaluationSize, "maximum work to evaluate constant HCL expressions, in roughly the number of values created; going over it is an error; -1 disables the limit (unsafe for untrusted input)")
	if err = rootCmd.RegisterFlagCompletionFunc("hcl-max-evaluation-size", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().IntVar(&yqlib.ConfiguredHclPreferences.MaxDepth, "hcl-max-depth", yqlib.ConfiguredHclPreferences.MaxDepth, "maximum nesting depth of blocks and expressions when parsing HCL; -1 disables the limit (unsafe for untrusted input)")
	if err = rootCmd.RegisterFlagCompletionFunc("hcl-max-depth", cobra.NoFileCompletions); err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredINIPreferences.PreserveSurroundedQuote, "ini-preserve-quotes", yqlib.ConfiguredINIPreferences.PreserveSurroundedQuote, "preserve surrounding quotes on INI values during round-trip")
	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredINIPreferences.KeyValueDelimiters, "ini-key-value-delimiters", yqlib.ConfiguredINIPreferences.KeyValueDelimiters, "sequence of delimiters used to separate keys and values when parsing INI")

	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredPropertiesPreferences.KeyValueSeparator, "properties-separator", yqlib.ConfiguredPropertiesPreferences.KeyValueSeparator, "separator to use between keys and values")
	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredPropertiesPreferences.UseArrayBrackets, "properties-array-brackets", yqlib.ConfiguredPropertiesPreferences.UseArrayBrackets, "use [x] in array paths (e.g. for SpringBoot)")

	rootCmd.PersistentFlags().StringVar(&yqlib.ConfiguredShellVariablesPreferences.KeySeparator, "shell-key-separator", yqlib.ConfiguredShellVariablesPreferences.KeySeparator, "separator for shell variable key paths")
	if err = rootCmd.RegisterFlagCompletionFunc("shell-key-separator", cobra.NoFileCompletions); err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().BoolVar(&yqlib.ConfiguredShellVariablesPreferences.SecurityForceNeverEscape, "security-force-never-escape-shell-output", yqlib.ConfiguredShellVariablesPreferences.SecurityForceNeverEscape, "UNSAFE: with -o=shell -r, never quote or escape values (may allow command injection when eval'd)")

	rootCmd.PersistentFlags().BoolVar(&yqlib.StringInterpolationEnabled, "string-interpolation", yqlib.StringInterpolationEnabled, "Toggles strings interpolation of \\(exp)")

	rootCmd.PersistentFlags().BoolVarP(&nullInput, "null-input", "n", false, "Don't read input, simply evaluate the expression given. Useful for creating docs from scratch.")
	rootCmd.PersistentFlags().BoolVarP(&noDocSeparators, "no-doc", "N", false, "Don't print document separators (---)")

	rootCmd.PersistentFlags().IntVarP(&indent, "indent", "I", 2, "sets indent level for output")
	if err = rootCmd.RegisterFlagCompletionFunc("indent", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.Flags().BoolVarP(&version, "version", "V", false, "Print version information and quit")
	rootCmd.PersistentFlags().BoolVarP(&writeInplace, "inplace", "i", false, "update the file in place of first file given.")
	rootCmd.PersistentFlags().VarP(unwrapScalarFlag, "unwrapScalar", "r", "unwrap scalar, print the value with no quotes, colours or comments. Defaults to true for yaml")
	rootCmd.PersistentFlags().Lookup("unwrapScalar").NoOptDefVal = "true"
	rootCmd.PersistentFlags().BoolVarP(&nulSepOutput, "nul-output", "0", false, "Use NUL char to separate values. If unwrap scalar is also set, fail if unwrapped scalar contains NUL char.")

	rootCmd.PersistentFlags().BoolVarP(&prettyPrint, "prettyPrint", "P", false, "pretty print, shorthand for '... style = \"\"'")
	rootCmd.PersistentFlags().BoolVarP(&exitStatus, "exit-status", "e", false, "set exit status if there are no matches or null or false is returned")

	rootCmd.PersistentFlags().BoolVarP(&forceColor, "colors", "C", false, "force print with colors")
	rootCmd.PersistentFlags().BoolVarP(&forceNoColor, "no-colors", "M", forceNoColor, "force print with no colors")
	rootCmd.PersistentFlags().StringVarP(&frontMatter, "front-matter", "f", "", "(extract|process) first input as yaml front-matter. Extract will pull out the yaml content, process will run the expression against the yaml content, leaving the remaining data intact")
	if err = rootCmd.RegisterFlagCompletionFunc("front-matter", cobra.FixedCompletions([]string{"extract", "process"}, cobra.ShellCompDirectiveNoFileComp)); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().StringVarP(&forceExpression, "expression", "", "", "forcibly set the expression argument. Useful when yq argument detection thinks your expression is a file.")
	if err = rootCmd.RegisterFlagCompletionFunc("expression", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredYamlPreferences.LeadingContentPreProcessing, "header-preprocess", "", true, "Slurp any header comments and separators before processing expression.")
	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredYamlPreferences.FixMergeAnchorToSpec, "yaml-fix-merge-anchor-to-spec", "", false, "Fix merge anchor to match YAML spec. Will default to true in late 2025")
	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredYamlPreferences.CompactSequenceIndent, "yaml-compact-seq-indent", "c", false, "Use compact sequence indentation where '- ' is considered part of the indentation.")

	rootCmd.PersistentFlags().StringVarP(&splitFileExp, "split-exp", "s", "", "print each result (or doc) into a file named (exp). [exp] argument must return a string. You can use $index in the expression as the result counter. The necessary directories will be created. Paths must stay within the current directory unless --security-allow-write-any-path is set.")
	if err = rootCmd.RegisterFlagCompletionFunc("split-exp", cobra.NoFileCompletions); err != nil {
		panic(err)
	}
	rootCmd.PersistentFlags().StringVarP(&splitFileExpFile, "split-exp-file", "", "", "Use a file to specify the split-exp expression.")
	if err = rootCmd.MarkPersistentFlagFilename("split-exp-file"); err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().StringVarP(&expressionFile, "from-file", "", "", "Load expression from specified file.")
	if err = rootCmd.MarkPersistentFlagFilename("from-file"); err != nil {
		panic(err)
	}

	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredSecurityPreferences.DisableEnvOps, "security-disable-env-ops", "", false, "Disable env related operations.")
	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredSecurityPreferences.DisableFileOps, "security-disable-file-ops", "", false, "Disable file related operations (e.g. load)")
	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredSecurityPreferences.EnableSystemOps, "security-enable-system-operator", "", false, "Enable system operator to allow execution of external commands.")
	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredSecurityPreferences.AllowLoadAnyPath, "security-allow-load-any-path", "", false, "Allow load operators to access paths outside the current directory.")
	rootCmd.PersistentFlags().BoolVarP(&yqlib.ConfiguredSecurityPreferences.AllowWriteAnyPath, "security-allow-write-any-path", "", false, "Allow split-exp to write to paths outside the current directory.")
	rootCmd.PersistentFlags().IntVar(&yqlib.ConfiguredSecurityPreferences.MaxAliasExpansionNodes, "security-max-alias-expansion-nodes", yqlib.DefaultMaxAliasExpansionNodes, "Maximum estimated alias expansion nodes; -1 disables the limit (unsafe for untrusted input). Cycles are always rejected.")
	rootCmd.PersistentFlags().IntVar(&yqlib.ConfiguredSecurityPreferences.MaxAliasExpansionBytes, "security-max-alias-expansion-bytes", yqlib.DefaultMaxAliasExpansionBytes, "Maximum estimated alias-expanded scalar data in bytes; -1 disables the byte limit (unsafe for untrusted input).")
	rootCmd.PersistentFlags().IntVar(&yqlib.ConfiguredSecurityPreferences.MaxArrayPaddingNodes, "security-max-array-padding-nodes", yqlib.DefaultMaxArrayPaddingNodes, "Maximum null elements added to pad an array up to a requested index (also the total per file when decoding properties and TOML; expressions can add 10 times this in total); -1 disables the limit (unsafe for untrusted input).")

	rootCmd.AddCommand(
		createEvaluateSequenceCommand(),
		createEvaluateAllCommand(),
		completionCmd,
	)
	return rootCmd
}
