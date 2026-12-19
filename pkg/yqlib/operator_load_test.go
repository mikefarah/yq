package yqlib

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

const allowLoadAnyPathFlag = "--security-allow-load-any-path"

func TestOpenLoadFileMissingPathError(t *testing.T) {
	originalAllowLoadAnyPath := ConfiguredSecurityPreferences.AllowLoadAnyPath
	ConfiguredSecurityPreferences.AllowLoadAnyPath = false
	t.Cleanup(func() {
		ConfiguredSecurityPreferences.AllowLoadAnyPath = originalAllowLoadAnyPath
	})

	for _, filename := range []string{"nonexistent-yq-load-test", "./nonexistent-yq-load-test/file"} {
		t.Run(filename, func(t *testing.T) {
			original, originalErr := os.Open(filename)
			if originalErr == nil {
				_ = original.Close()
				t.Fatalf("expected %q to be missing", filename)
			}
			file, err := openLoadFile(filename)
			if err == nil {
				_ = file.Close()
				t.Fatalf("expected an error opening %q", filename)
			}
			if err.Error() != originalErr.Error() {
				t.Errorf("error = %q, want %q", err, originalErr)
			}
			if !errors.Is(err, os.ErrNotExist) {
				t.Errorf("error %v does not wrap os.ErrNotExist", err)
			}
		})
	}
}

func TestOpenLoadFileRestrictedToWorkingDirectory(t *testing.T) {
	originalAllowLoadAnyPath := ConfiguredSecurityPreferences.AllowLoadAnyPath
	originalWorkingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tempDirectory := t.TempDir()
	workingDirectory := filepath.Join(tempDirectory, "working")
	if err := os.Mkdir(workingDirectory, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workingDirectory, "local.txt"), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	nestedDirectory := filepath.Join(workingDirectory, "nested", "directory")
	if err := os.MkdirAll(nestedDirectory, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedDirectory, "nested.txt"), []byte("nested"), 0600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(tempDirectory, "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workingDirectory); err != nil {
		t.Fatal(err)
	}
	defer func() {
		ConfiguredSecurityPreferences.AllowLoadAnyPath = originalAllowLoadAnyPath
		if err := os.Chdir(originalWorkingDirectory); err != nil {
			t.Errorf("failed to restore working directory: %v", err)
		}
	}()
	ConfiguredSecurityPreferences.AllowLoadAnyPath = false

	for _, filename := range []string{"local.txt", "nested/directory/nested.txt"} {
		file, err := openLoadFile(filename)
		if err != nil {
			t.Fatalf("expected %q to be allowed: %v", filename, err)
		}
		_ = file.Close()
	}

	internalAbsoluteFile := filepath.Join(workingDirectory, "local.txt")
	file, err := openLoadFile(internalAbsoluteFile)
	if err != nil {
		t.Fatalf("expected internal absolute filename to be allowed: %v", err)
	}
	_ = file.Close()

	for _, filename := range []string{"../outside.txt", outsideFile} {
		if _, err := openLoadFile(filename); err == nil {
			t.Errorf("expected %q to be rejected", filename)
		}
	}

	symlinkName := filepath.Join(workingDirectory, "outside-link.txt")
	if err := os.Symlink(outsideFile, symlinkName); err != nil {
		t.Fatal(err)
	}
	if _, err := openLoadFile("outside-link.txt"); err == nil {
		t.Error("expected symbolic link escaping the working directory to be rejected")
	}

	nestedDirectoryParent := filepath.Join(workingDirectory, "nested")
	if err := os.WriteFile(filepath.Join(workingDirectory, "value.txt"), []byte("working"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedDirectoryParent, "value.txt"), []byte("nested"), 0600); err != nil {
		t.Fatal(err)
	}
	symlinkName = filepath.Join(workingDirectory, "directory-link")
	if err := os.Symlink("nested/directory", symlinkName); err != nil {
		t.Fatal(err)
	}
	file, err = openLoadFile("directory-link/../value.txt")
	if err != nil {
		t.Fatalf("expected symlink followed by dot-dot path to be allowed: %v", err)
	}
	contents, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "nested" {
		t.Errorf("symlink and dot-dot path resolved to %q, want %q", contents, "nested")
	}

	absoluteSymlinkPath := workingDirectory + string(filepath.Separator) +
		"directory-link" + string(filepath.Separator) + ".." +
		string(filepath.Separator) + "value.txt"
	file, err = openLoadFile(absoluteSymlinkPath)
	if err != nil {
		t.Fatalf("expected absolute symlink followed by dot-dot path to be allowed: %v", err)
	}
	contents, err = io.ReadAll(file)
	_ = file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "nested" {
		t.Errorf("absolute symlink and dot-dot path resolved to %q, want %q", contents, "nested")
	}

	ConfiguredSecurityPreferences.AllowLoadAnyPath = true
	file, err = openLoadFile(outsideFile)
	if err != nil {
		t.Fatalf("expected outside file to be allowed by security override: %v", err)
	}
	_ = file.Close()
}

var loadScenarios = []expressionScenario{
	{
		skipDoc:     true,
		description: "Load empty file with a comment",
		expression:  `load("../../examples/empty.yaml")`,
		expected: []string{
			"D0, P[], (!!null)::# comment\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load and splat",
		expression:  `load("../../examples/small.yaml")[]`,
		expected: []string{
			"D0, P[a], (!!str)::cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load and traverse",
		expression:  `load("../../examples/small.yaml").a`,
		expected: []string{
			"D0, P[a], (!!str)::cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load file with a header comment into an array",
		document:    `- "../../examples/small.yaml"`,
		expression:  `.[] |= load(.)`,
		expected: []string{
			"D0, P[], (!!seq)::- # comment\n  # about things\n  a: cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load empty file with no comment",
		expression:  `load("../../examples/empty-no-comment.yaml")`,
		expected: []string{
			"D0, P[], (!!null)::\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load multiple documents",
		expression:  `load("../../examples/multiple_docs_small.yaml")`,
		expected: []string{
			"D0, P[], ()::- a: Easy! as one two three\n- another:\n    document: here\n- - 1\n  - 2\n",
		},
	},
	{
		description: "Simple example",
		yqFlags:     allowLoadAnyPathFlag,
		document:    `{myFile: "../../examples/thing.yml"}`,
		expression:  `load(.myFile)`,
		expected: []string{
			"D0, P[], (!!map)::a: apple is included\nb: cool.\n",
		},
	},
	{
		description:    "Replace node with referenced file",
		subdescription: "Note that you can modify the filename in the load operator if needed.",
		yqFlags:        allowLoadAnyPathFlag,
		document:       `{something: {file: "thing.yml"}}`,
		expression:     `.something |= load("../../examples/" + .file)`,
		expected: []string{
			"D0, P[], (!!map)::{something: {a: apple is included, b: cool.}}\n",
		},
	},
	{
		description:    "Replace _all_ nodes with referenced file",
		subdescription: "Recursively match all the nodes (`..`) and then filter the ones that have a 'file' attribute. ",
		yqFlags:        allowLoadAnyPathFlag,
		document:       `{something: {file: "thing.yml"}, over: {here: [{file: "thing.yml"}]}}`,
		expression:     `(.. | select(has("file"))) |= load("../../examples/" + .file)`,
		expected: []string{
			"D0, P[], (!!map)::{something: {a: apple is included, b: cool.}, over: {here: [{a: apple is included, b: cool.}]}}\n",
		},
	},
	{
		description:    "Replace node with referenced file as string",
		subdescription: "This will work for any text based file",
		yqFlags:        allowLoadAnyPathFlag,
		document:       `{something: {file: "thing.yml"}}`,
		expression:     `.something |= load_str("../../examples/" + .file)`,
		expected: []string{
			"D0, P[], (!!map)::{something: \"a: apple is included\\nb: cool.\"}\n",
		},
	},
	{
		requiresFormat: "xml",
		description:    "Load from XML",
		yqFlags:        allowLoadAnyPathFlag,
		document:       "cool: things",
		expression:     `.more_stuff = load_xml("../../examples/small.xml")`,
		expected: []string{
			"D0, P[], (!!map)::cool: things\nmore_stuff:\n    this: is some xml\n",
		},
	},
	{
		description: "Load from Properties",
		yqFlags:     allowLoadAnyPathFlag,
		document:    "cool: things",
		expression:  `.more_stuff = load_props("../../examples/small.properties")`,
		expected: []string{
			"D0, P[], (!!map)::cool: things\nmore_stuff:\n    this:\n        is: a properties file\n",
		},
	},
	{
		description:    "Merge from properties",
		subdescription: "This can be used as a convenient way to update a yaml document",
		yqFlags:        allowLoadAnyPathFlag,
		document:       "this:\n  is: from yaml\n  cool: ay\n",
		expression:     `. *= load_props("../../examples/small.properties")`,
		expected: []string{
			"D0, P[], (!!map)::this:\n    is: a properties file\n    cool: ay\n",
		},
	},
	{
		description: "Load from base64 encoded file",
		yqFlags:     allowLoadAnyPathFlag,
		document:    "cool: things",
		expression:  `.more_stuff = load_base64("../../examples/base64.txt")`,
		expected: []string{
			"D0, P[], (!!map)::cool: things\nmore_stuff: my secret chilli recipe is....\n",
		},
	},
}

func TestLoadScenarios(t *testing.T) {
	originalAllowLoadAnyPath := ConfiguredSecurityPreferences.AllowLoadAnyPath
	ConfiguredSecurityPreferences.AllowLoadAnyPath = true
	defer func() {
		ConfiguredSecurityPreferences.AllowLoadAnyPath = originalAllowLoadAnyPath
	}()

	for _, tt := range loadScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "load", loadScenarios)
}

var loadOperatorSecurityDisabledScenarios = []expressionScenario{
	{
		description:    "load() operation fails when security is enabled",
		subdescription: "Use `--security-disable-file-ops` to disable file operations for security.",
		expression:     `load("../../examples/thing.yml")`,
		expectedError:  "file operations have been disabled",
	},
	{
		description:    "load_str() operation fails when security is enabled",
		subdescription: "Use `--security-disable-file-ops` to disable file operations for security.",
		expression:     `load_str("../../examples/thing.yml")`,
		expectedError:  "file operations have been disabled",
	},
	{
		description:    "load_xml() operation fails when security is enabled",
		subdescription: "Use `--security-disable-file-ops` to disable file operations for security.",
		expression:     `load_xml("../../examples/small.xml")`,
		expectedError:  "file operations have been disabled",
	},
	{
		description:    "load_props() operation fails when security is enabled",
		subdescription: "Use `--security-disable-file-ops` to disable file operations for security.",
		expression:     `load_props("../../examples/small.properties")`,
		expectedError:  "file operations have been disabled",
	},
	{
		description:    "load_base64() operation fails when security is enabled",
		subdescription: "Use `--security-disable-file-ops` to disable file operations for security.",
		expression:     `load_base64("../../examples/base64.txt")`,
		expectedError:  "file operations have been disabled",
	},
}

func TestLoadOperatorSecurityDisabledScenarios(t *testing.T) {
	// Save original security preferences
	originalDisableFileOps := ConfiguredSecurityPreferences.DisableFileOps
	defer func() {
		ConfiguredSecurityPreferences.DisableFileOps = originalDisableFileOps
	}()

	// Test that load operations fail when DisableFileOps is true
	ConfiguredSecurityPreferences.DisableFileOps = true

	for _, tt := range loadOperatorSecurityDisabledScenarios {
		testScenario(t, &tt)
	}
	appendOperatorDocumentScenario(t, "load", loadOperatorSecurityDisabledScenarios)
}
