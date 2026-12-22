package yqlib

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const allowLoadAnyPathFlag = "--security-allow-load-any-path"

func setAllowLoadAnyPath(t *testing.T, allow bool) {
	t.Helper()
	original := ConfiguredSecurityPreferences.AllowLoadAnyPath
	ConfiguredSecurityPreferences.AllowLoadAnyPath = allow
	t.Cleanup(func() {
		ConfiguredSecurityPreferences.AllowLoadAnyPath = original
	})
}

func assertLoadPathRejected(t *testing.T, filename string) {
	t.Helper()
	file, err := openLoadFile(filename)
	if err == nil {
		_ = file.Close()
		t.Errorf("expected %q to be rejected", filename)
		return
	}
	if !strings.Contains(err.Error(), allowLoadAnyPathFlag) {
		t.Errorf("rejection of %q does not explain the override flag: %v", filename, err)
	}
}

func TestOpenLoadFileMissingPathError(t *testing.T) {
	setAllowLoadAnyPath(t, false)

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
	setAllowLoadAnyPath(t, false)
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
	t.Chdir(workingDirectory)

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
		assertLoadPathRejected(t, filename)
	}

	symlinkName := filepath.Join(workingDirectory, "outside-link.txt")
	if err := os.Symlink(outsideFile, symlinkName); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	assertLoadPathRejected(t, "outside-link.txt")
	assertLoadPathRejected(t, symlinkName)

	nestedDirectoryParent := filepath.Join(workingDirectory, "nested")
	if err := os.WriteFile(filepath.Join(workingDirectory, "value.txt"), []byte("working"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedDirectoryParent, "value.txt"), []byte("nested"), 0600); err != nil {
		t.Fatal(err)
	}
	symlinkName = filepath.Join(workingDirectory, "directory-link")
	if err := os.Symlink(filepath.Join("nested", "directory"), symlinkName); err != nil {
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

	setAllowLoadAnyPath(t, true)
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
		expression:  `load("examples/empty.yaml")`,
		expected: []string{
			"D0, P[], (!!null)::# comment\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load and splat",
		expression:  `load("examples/small.yaml")[]`,
		expected: []string{
			"D0, P[a], (!!str)::cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load and traverse",
		expression:  `load("examples/small.yaml").a`,
		expected: []string{
			"D0, P[a], (!!str)::cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load file with a header comment into an array",
		document:    `- "examples/small.yaml"`,
		expression:  `.[] |= load(.)`,
		expected: []string{
			"D0, P[], (!!seq)::- # comment\n  # about things\n  a: cat\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load empty file with no comment",
		expression:  `load("examples/empty-no-comment.yaml")`,
		expected: []string{
			"D0, P[], (!!null)::\n",
		},
	},
	{
		skipDoc:     true,
		description: "Load multiple documents",
		expression:  `load("examples/multiple_docs_small.yaml")`,
		expected: []string{
			"D0, P[], ()::- a: Easy! as one two three\n- another:\n    document: here\n- - 1\n  - 2\n",
		},
	},
	{
		description: "Simple example",
		document:    `{myFile: "examples/thing.yml"}`,
		expression:  `load(.myFile)`,
		expected: []string{
			"D0, P[], (!!map)::a: apple is included\nb: cool.\n",
		},
	},
	{
		description:    "Replace node with referenced file",
		subdescription: "Note that you can modify the filename in the load operator if needed.",
		document:       `{something: {file: "thing.yml"}}`,
		expression:     `.something |= load("examples/" + .file)`,
		expected: []string{
			"D0, P[], (!!map)::{something: {a: apple is included, b: cool.}}\n",
		},
	},
	{
		description:    "Replace _all_ nodes with referenced file",
		subdescription: "Recursively match all the nodes (`..`) and then filter the ones that have a 'file' attribute. ",
		document:       `{something: {file: "thing.yml"}, over: {here: [{file: "thing.yml"}]}}`,
		expression:     `(.. | select(has("file"))) |= load("examples/" + .file)`,
		expected: []string{
			"D0, P[], (!!map)::{something: {a: apple is included, b: cool.}, over: {here: [{a: apple is included, b: cool.}]}}\n",
		},
	},
	{
		description:    "Replace node with referenced file as string",
		subdescription: "This will work for any text based file",
		document:       `{something: {file: "thing.yml"}}`,
		expression:     `.something |= load_str("examples/" + .file)`,
		expected: []string{
			"D0, P[], (!!map)::{something: \"a: apple is included\\nb: cool.\"}\n",
		},
	},
	{
		requiresFormat: "xml",
		description:    "Load from XML",
		document:       "cool: things",
		expression:     `.more_stuff = load_xml("examples/small.xml")`,
		expected: []string{
			"D0, P[], (!!map)::cool: things\nmore_stuff:\n    this: is some xml\n",
		},
	},
	{
		description: "Load from Properties",
		document:    "cool: things",
		expression:  `.more_stuff = load_props("examples/small.properties")`,
		expected: []string{
			"D0, P[], (!!map)::cool: things\nmore_stuff:\n    this:\n        is: a properties file\n",
		},
	},
	{
		description:    "Merge from properties",
		subdescription: "This can be used as a convenient way to update a yaml document",
		document:       "this:\n  is: from yaml\n  cool: ay\n",
		expression:     `. *= load_props("examples/small.properties")`,
		expected: []string{
			"D0, P[], (!!map)::this:\n    is: a properties file\n    cool: ay\n",
		},
	},
	{
		description: "Load from base64 encoded file",
		document:    "cool: things",
		expression:  `.more_stuff = load_base64("examples/base64.txt")`,
		expected: []string{
			"D0, P[], (!!map)::cool: things\nmore_stuff: my secret chilli recipe is....\n",
		},
	},
}

func TestLoadScenarios(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	// Paths in the documented examples are relative to where yq runs, within the current directory.
	t.Chdir(filepath.Join("..", ".."))
	for _, tt := range loadScenarios {
		testScenario(t, &tt)
	}
	documentOperatorScenarios(t, "load", loadScenarios)
}

var loadOutsideWorkingDirectoryRejectedScenarios = []expressionScenario{
	{
		description:    "Loading files outside the current directory is rejected by default",
		subdescription: "Load operators only read paths within the current working directory.",
		expression:     `load("../outside.yml")`,
		expectedError:  "failed to load ../outside.yml: path must stay within the current directory; use --security-allow-load-any-path to override",
	},
}

func TestLoadOutsideWorkingDirectoryRejectedScenarios(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	for _, tt := range loadOutsideWorkingDirectoryRejectedScenarios {
		testScenario(t, &tt)
	}
	appendOperatorDocumentScenario(t, "load", loadOutsideWorkingDirectoryRejectedScenarios)
}

var loadOutsideWorkingDirectoryAllowedScenarios = []expressionScenario{
	{
		description:    "Load files outside the current directory",
		subdescription: "Use `--security-allow-load-any-path` to allow load operators to read paths outside the current working directory.",
		yqFlags:        allowLoadAnyPathFlag,
		document:       `{myFile: "../../examples/thing.yml"}`,
		expression:     `load(.myFile)`,
		expected: []string{
			"D0, P[], (!!map)::a: apple is included\nb: cool.\n",
		},
	},
}

func TestLoadOutsideWorkingDirectoryAllowedScenarios(t *testing.T) {
	setAllowLoadAnyPath(t, true)
	for _, tt := range loadOutsideWorkingDirectoryAllowedScenarios {
		testScenario(t, &tt)
	}
	appendOperatorDocumentScenario(t, "load", loadOutsideWorkingDirectoryAllowedScenarios)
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

func TestOpenLoadFileAbsolutePathThroughSymlinkedWorkingDirectory(t *testing.T) {
	setAllowLoadAnyPath(t, false)

	tempDirectory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	realDirectory := filepath.Join(tempDirectory, "real")
	if err := os.Mkdir(realDirectory, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDirectory, "local.txt"), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(tempDirectory, "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	linkDirectory := filepath.Join(tempDirectory, "link")
	if err := os.Symlink(realDirectory, linkDirectory); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	sep := string(filepath.Separator)

	scenarios := []struct {
		description      string
		workingDirectory string
		filename         string
		allowed          bool
	}{
		{"real path from symlinked working directory", linkDirectory, filepath.Join(realDirectory, "local.txt"), true},
		{"symlinked path from real working directory", realDirectory, filepath.Join(linkDirectory, "local.txt"), true},
		{"dot-dot back into working directory", realDirectory, realDirectory + sep + ".." + sep + "real" + sep + "local.txt", true},
		{"outside path from symlinked working directory", linkDirectory, outsideFile, false},
		{"dot-dot out of symlinked path", realDirectory, linkDirectory + sep + ".." + sep + "outside.txt", false},
	}
	for _, s := range scenarios {
		t.Run(s.description, func(t *testing.T) {
			t.Chdir(s.workingDirectory)
			// os.Getwd reports $PWD when it refers to the working directory, as shells set it.
			t.Setenv("PWD", s.workingDirectory)

			if !s.allowed {
				assertLoadPathRejected(t, s.filename)
				return
			}
			file, err := openLoadFile(s.filename)
			if err != nil {
				t.Fatalf("expected %q to be allowed: %v", s.filename, err)
			}
			contents, err := io.ReadAll(file)
			_ = file.Close()
			if err != nil {
				t.Fatal(err)
			}
			if string(contents) != "local" {
				t.Errorf("read %q, want %q", contents, "local")
			}
		})
	}
}

func TestOpenLoadFileSymlinksResolvingWithinWorkingDirectory(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	tempDirectory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	workingDirectory := filepath.Join(tempDirectory, "app")
	realDirectory := filepath.Join(workingDirectory, "real")
	if err := os.MkdirAll(realDirectory, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDirectory, "values.yml"), []byte("inside"), 0600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(tempDirectory, "outside.yml")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"absolute.yml":         filepath.Join(realDirectory, "values.yml"),
		"out-and-back.yml":     filepath.Join("..", "app", "real", "values.yml"),
		"absolute-dir":         realDirectory,
		"absolute-outside.yml": outsideFile,
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(workingDirectory, name)); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
	}
	t.Chdir(workingDirectory)

	for _, filename := range []string{
		"absolute.yml",
		"out-and-back.yml",
		filepath.Join("absolute-dir", "values.yml"),
		filepath.Join(workingDirectory, "absolute.yml"),
	} {
		t.Run(filename, func(t *testing.T) {
			file, err := openLoadFile(filename)
			if err != nil {
				t.Fatalf("expected %q to be allowed: %v", filename, err)
			}
			contents, err := io.ReadAll(file)
			_ = file.Close()
			if err != nil {
				t.Fatal(err)
			}
			if string(contents) != "inside" {
				t.Errorf("read %q, want %q", contents, "inside")
			}
		})
	}

	assertLoadPathRejected(t, "absolute-outside.yml")
	assertLoadPathRejected(t, filepath.Join(workingDirectory, "absolute-outside.yml"))
}

func TestOpenLoadFileMissingFileThroughSymlinkedWorkingDirectory(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	tempDirectory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	realDirectory := filepath.Join(tempDirectory, "real")
	if err := os.Mkdir(realDirectory, 0750); err != nil {
		t.Fatal(err)
	}
	linkDirectory := filepath.Join(tempDirectory, "link")
	if err := os.Symlink(realDirectory, linkDirectory); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	t.Chdir(linkDirectory)
	t.Setenv("PWD", linkDirectory)

	filename := filepath.Join(realDirectory, "missing", "file.yml")
	file, err := openLoadFile(filename)
	if err == nil {
		_ = file.Close()
		t.Fatalf("expected an error opening %q", filename)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error %v does not wrap os.ErrNotExist", err)
	}
}
