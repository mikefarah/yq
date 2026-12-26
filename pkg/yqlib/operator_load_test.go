package yqlib

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const allowLoadAnyPathFlag = "--security-allow-load-any-path"

const loadRejection = "file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path"

func setAllowLoadAnyPath(t *testing.T, allow bool) {
	t.Helper()
	original := ConfiguredSecurityPreferences.AllowLoadAnyPath
	ConfiguredSecurityPreferences.AllowLoadAnyPath = allow
	t.Cleanup(func() {
		ConfiguredSecurityPreferences.AllowLoadAnyPath = original
	})
}

func setAllowLoadDirs(t *testing.T, dirs ...string) {
	t.Helper()
	original := ConfiguredSecurityPreferences.AllowLoadDirs
	ConfiguredSecurityPreferences.AllowLoadDirs = dirs
	t.Cleanup(func() {
		ConfiguredSecurityPreferences.AllowLoadDirs = original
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
	if err.Error() != loadRejection {
		t.Errorf("error for %q = %q, want %q", filename, err, loadRejection)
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
		expectedError:  "failed to load ../outside.yml: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path",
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

var loadAllowedDirectoryScenarios = []expressionScenario{
	{
		description:    "Load files from another directory",
		subdescription: "Use `--security-allow-load-dir` to allow load operators to also read files in the given directory and its subdirectories. It can be repeated, or set with `YQ_SECURITY_ALLOW_LOAD_DIR`.",
		yqFlags:        "--security-allow-load-dir=../../examples",
		document:       `{myFile: "../../examples/thing.yml"}`,
		expression:     `load(.myFile)`,
		expected: []string{
			"D0, P[], (!!map)::a: apple is included\nb: cool.\n",
		},
	},
	{
		description:    "Loading files outside the allowed directories is rejected",
		subdescription: "The current directory is always allowed too.",
		yqFlags:        "--security-allow-load-dir=../../examples",
		expression:     `load("../../examples/../go.mod")`,
		expectedError:  "failed to load ../../examples/../go.mod: file not found, or outside the current directory and any allowed directories; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path",
	},
}

func TestLoadAllowedDirectoryScenarios(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	setAllowLoadDirs(t, "../../examples")
	for _, tt := range loadAllowedDirectoryScenarios {
		testScenario(t, &tt)
	}
	appendOperatorDocumentScenario(t, "load", loadAllowedDirectoryScenarios)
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

func TestOpenLoadFileAllowedDirectories(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"app/local.yml", "common.yml", "shared/x.yml", "shared/sub/y.yml", "shared/a,b/z.yml",
		"shared-other/x.yml", "config/c.yml", "secret/s.yml",
	} {
		path := filepath.Join(temp, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		"shared-link":              filepath.Join(temp, "shared"),
		"sub-link":                 filepath.Join(temp, "shared", "sub"),
		"shared/to-secret.yml":     filepath.Join(temp, "secret", "s.yml"),
		"shared/to-secret-rel.yml": filepath.Join("..", "secret", "s.yml"),
		"shared/to-secret-dir":     filepath.Join(temp, "secret"),
		"shared/to-config.yml":     filepath.Join(temp, "config", "c.yml"),
		"shared/to-app.yml":        filepath.Join(temp, "app", "local.yml"),
		"shared/to-self.yml":       filepath.Join(temp, "shared", "x.yml"),
		"shared/to-missing.yml":    filepath.Join(temp, "shared", "missing.yml"),
		"shared/to-outside-gap":    filepath.Join(temp, "secret", "missing.yml"),
		"shared/loop":              "loop",
		"shared/chain":             "chain-dir/../to-self.yml",
		"shared/chain-dir":         "sub",
		"app/to-shared":            filepath.Join("..", "shared"),
		"app/chain0":               ".",
		"app/chain1":               "chain0/chain0/chain0/chain0/chain0",
		"app/chain2":               "chain1/chain1/chain1",
		"app/to-secret.yml":        filepath.Join("..", "secret", "s.yml"),
	} {
		if err := os.Symlink(target, filepath.Join(temp, filepath.FromSlash(link))); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
	}
	t.Chdir(filepath.Join(temp, "app"))

	const rejected, missing, notDirectory = "rejected", "missing", "not a directory"
	in := func(name string) string { return temp + string(filepath.Separator) + filepath.FromSlash(name) }
	shared := []string{in("shared")}

	for _, s := range []struct {
		description string
		dirs        []string
		filename    string
		expected    string // contents, which are the name of the file, or how it fails
	}{
		{"working directory stays allowed", shared, "local.yml", "app/local.yml"},
		{"working directory by absolute path", shared, in("app/local.yml"), "app/local.yml"},
		{"missing from working directory", shared, "missing.yml", missing},
		{"absolute path", shared, in("shared/x.yml"), "shared/x.yml"},
		{"relative path", shared, "../shared/x.yml", "shared/x.yml"},
		{"subdirectory", shared, in("shared/sub/y.yml"), "shared/sub/y.yml"},
		{"name with a comma", []string{in("shared/a,b")}, in("shared/a,b/z.yml"), "shared/a,b/z.yml"},
		{"parent of the working directory", []string{".."}, "../common.yml", "common.yml"},
		{"parent, by absolute path", []string{".."}, in("common.yml"), "common.yml"},
		{"relative directory", []string{"../shared"}, in("shared/x.yml"), "shared/x.yml"},
		{"trailing separator", []string{in("shared/")}, in("shared/x.yml"), "shared/x.yml"},
		{"filesystem root", []string{filepath.VolumeName(temp) + string(filepath.Separator)}, in("secret/s.yml"), "secret/s.yml"},
		{"second directory", []string{in("shared"), in("config")}, in("config/c.yml"), "config/c.yml"},
		{"names are not relative to the allowed directory", shared, "x.yml", missing},

		{"outside", shared, in("secret/s.yml"), rejected},
		{"missing and outside", shared, in("secret/missing.yml"), rejected},
		{"parent of the allowed directory", shared, in("common.yml"), rejected},
		{"dot-dot out of the allowed directory", shared, in("shared/../secret/s.yml"), rejected},
		{"sibling with the same prefix", shared, in("shared-other/x.yml"), rejected},
		{"sibling with the same prefix, relative", shared, "../shared-other/x.yml", rejected},
		{"empty name", shared, "", rejected},
		{"back in through a directory outside", shared, in("secret/../shared/x.yml"), "shared/x.yml"},
		{"back in through a missing directory outside", shared, in("nodir/../shared/x.yml"), rejected},
		{"back in through a directory outside, relative", shared, "../secret/../shared/x.yml", "shared/x.yml"},
		{"back in through a directory outside, missing file", shared, in("secret/../shared/missing.yml"), rejected},
		{"back in through a link out", shared, in("shared/to-secret-dir/../shared/x.yml"), "shared/x.yml"},
		{"back in through a file outside", shared, in("secret/s.yml/../../shared/x.yml"), rejected},
		{"dot-dot within the allowed directory", shared, in("shared/sub/../x.yml"), "shared/x.yml"},
		{"dot-dot through a parent of the allowed directory", shared, in("shared/../shared/x.yml"), "shared/x.yml"},
		{"dot-dot through the working directory", shared, in("app/../shared/x.yml"), "shared/x.yml"},
		{"dot-dot after a file", shared, in("shared/x.yml/../x.yml"), rejected},
		{"below a file", shared, in("shared/x.yml/y"), notDirectory},
		{"many links in the working directory", nil, in("app/chain2/local.yml"), "app/local.yml"},
		{"many links in the working directory, relative", nil, "chain2/local.yml", "app/local.yml"},
		{"dot-dot after a missing directory, as when opening it", nil, in("app/nodir/../local.yml"), rejected},
		{"missing file with dot-dot in the working directory", shared, "sub/../missing.yml", rejected},
		{"single dots and repeated separators", shared, in("shared/.//sub/./y.yml"), "shared/sub/y.yml"},
		{"outside, below a file", shared, in("secret/s.yml/y"), rejected},
		{"outside, below a missing file", shared, in("secret/missing.yml/y"), rejected},
		{"outside, dot-dot after a file", shared, in("secret/s.yml") + string(filepath.Separator) + "..", rejected},
		{"outside, trailing separator after a file", shared, in("secret/s.yml/"), rejected},

		{"missing file", shared, in("shared/missing.yml"), missing},
		{"missing directory", shared, in("shared/missing/x.yml"), missing},
		{"missing directory followed by dot-dot", shared, in("shared/missing/../x.yml"), rejected},
		{"link to a missing file", shared, in("shared/to-missing.yml"), rejected},
		{"link to a missing file outside", shared, in("shared/to-outside-gap"), rejected},

		{"allowed directory is a link", []string{in("shared-link")}, in("shared-link/x.yml"), "shared/x.yml"},
		{"allowed directory is a link, real name", []string{in("shared-link")}, in("shared/x.yml"), "shared/x.yml"},
		{"allowed directory is a link, missing file", []string{in("shared-link")}, in("shared-link/missing.yml"), missing},
		{"allowed directory by its real name, linked file name", shared, in("shared-link/x.yml"), "shared/x.yml"},
		{"dot-dot applies to the target of a link", shared, in("sub-link/../x.yml"), "shared/x.yml"},
		{"dot-dot in the allowed directory applies to the target of a link", []string{in("sub-link/..")}, in("shared/x.yml"), "shared/x.yml"},
		{"allowed directory is a link to a subdirectory", []string{in("sub-link")}, in("shared/x.yml"), rejected},
		{"dot-dot out through a link", shared, in("sub-link/../../secret/s.yml"), rejected},

		{"link out", shared, in("shared/to-secret.yml"), rejected},
		{"relative link out", shared, in("shared/to-secret-rel.yml"), rejected},
		{"linked directory out", shared, in("shared/to-secret-dir/s.yml"), rejected},
		{"link to a directory that is not allowed", shared, in("shared/to-config.yml"), rejected},
		{"link to another allowed directory", []string{in("shared"), in("config")}, in("shared/to-config.yml"), "config/c.yml"},
		{"link to the working directory", shared, in("shared/to-app.yml"), "app/local.yml"},
		{"chain of links", shared, in("shared/chain"), "shared/x.yml"},
		{"below a link to a directory", shared, in("shared/chain-dir/y.yml"), "shared/sub/y.yml"},
		{"below a link to a file", shared, in("shared/to-self.yml/y"), rejected},
		{"absolute link within", shared, in("shared/to-self.yml"), "shared/x.yml"},
		{"link from the working directory to an allowed one", shared, "to-shared/x.yml", "shared/x.yml"},
		{"missing through a link from the working directory", shared, "to-shared/missing.yml", rejected},
		{"link from the working directory out", shared, "to-secret.yml", rejected},

		{"empty entry is not the filesystem root", []string{""}, in("secret/s.yml"), rejected},
		{"missing directory does not affect the working directory", []string{in("nope")}, "local.yml", "app/local.yml"},
		{"missing directory does not affect others", []string{in("nope"), in("shared")}, in("shared/x.yml"), "shared/x.yml"},
	} {
		t.Run(s.description, func(t *testing.T) {
			setAllowLoadDirs(t, s.dirs...)
			if s.expected == rejected {
				assertLoadPathRejected(t, s.filename)
				return
			}
			file, err := openLoadFile(s.filename)
			if s.expected == notDirectory {
				if err == nil {
					_ = file.Close()
				}
				if err == nil || strings.Contains(err.Error(), allowLoadAnyPathFlag) {
					t.Fatalf("expected an error other than a rejection, got %v", err)
				}
				return
			}
			if s.expected == missing {
				if err == nil {
					_ = file.Close()
				}
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("expected a not found error, got %v", err)
				}
				if !strings.HasPrefix(err.Error(), "open "+s.filename+": ") {
					t.Errorf("error does not name the file as given: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected %q to be allowed: %v", s.filename, err)
			}
			contents, err := io.ReadAll(file)
			_ = file.Close()
			if err != nil {
				t.Fatal(err)
			}
			if string(contents) != s.expected {
				t.Errorf("read %q, want %q", contents, s.expected)
			}
		})
	}

	t.Run("very long missing name", func(t *testing.T) {
		setAllowLoadDirs(t, shared...)
		name := in("shared") + string(filepath.Separator) + strings.Repeat("sub/../", 8000) + strings.Repeat("m/", 8000)
		start := time.Now()
		assertLoadPathRejected(t, name)
		// takes well under a second, but minutes if each prefix is resolved in turn
		if elapsed := time.Since(start); elapsed > 20*time.Second {
			t.Errorf("took %v", elapsed)
		}
	})

	t.Run("link loop", func(t *testing.T) {
		setAllowLoadDirs(t, shared...)
		file, err := openLoadFile(in("shared/loop"))
		if err == nil {
			_ = file.Close()
			t.Fatal("expected an error")
		}
		if strings.Contains(err.Error(), allowLoadAnyPathFlag) {
			t.Errorf("a link loop is not a rejected path: %v", err)
		}
	})

	t.Run("rejection names unusable directories, whatever the file", func(t *testing.T) {
		setAllowLoadDirs(t, "../nope", in("config/c.yml"), in("shared"))
		rejection := ""
		for _, filename := range []string{in("nope/x.yml"), in("config/c.yml"), in("secret/s.yml"), in("secret/missing.yml")} {
			file, err := openLoadFile(filename)
			if err == nil {
				_ = file.Close()
				t.Fatalf("expected %q to be rejected", filename)
			}
			for _, dir := range []string{"../nope", in("config/c.yml")} {
				if !strings.Contains(err.Error(), fmt.Sprintf("%q: ", dir)) {
					t.Errorf("error does not name %q: %v", dir, err)
				}
			}
			if rejection == "" {
				rejection = err.Error()
			}
			if err.Error() != rejection {
				t.Errorf("error for %q = %q, want %q", filename, err, rejection)
			}
		}
	})

	t.Run("errors do not tell what exists outside", func(t *testing.T) {
		if err := os.MkdirAll(in("secret/dir"), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(in("secret/closed"), 0); err != nil {
			t.Fatal(err)
		}
		filenames := []string{"../secret/s.yml", "../secret/missing.yml", "to-secret.yml", in("shared/to-secret-dir/missing.yml")}
		for _, name := range []string{
			"secret/s.yml", "secret/missing.yml", "secret/s.yml/", "secret/missing.yml/", "secret/s.yml/y", "secret/missing.yml/y",
			"secret/s.yml/..", "secret/dir", "secret/closed/x.yml", "secret/dir/../../app/missing.yml", "secret/nodir/../../app/missing.yml",
			"secret/dir/../../shared/missing.yml", "secret/nodir/../../shared/missing.yml",
		} {
			filenames = append(filenames, in(name))
		}
		if runtime.GOOS == "linux" {
			filenames = append(filenames, "/proc/self/root"+in("secret/dir/../../app/missing.yml"), "/proc/self/root"+in("secret/nodir/../../app/missing.yml"))
		}
		for _, dirs := range [][]string{nil, shared} {
			setAllowLoadDirs(t, dirs...)
			for _, filename := range filenames {
				assertLoadPathRejected(t, filename)
			}
		}
	})
}

func TestOpenLoadFileAllowedDirectoriesWithUnreadableParents(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs directory permissions to be enforced")
	}
	setAllowLoadAnyPath(t, false)
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	searchOnly := filepath.Join(temp, "home", "me")
	shared := filepath.Join(searchOnly, "shared")
	if err := os.MkdirAll(shared, 0750); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(shared, "x.yml")
	if err := os.WriteFile(filename, []byte("shared"), 0600); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(temp, "home")
	if err := os.Symlink(shared, filepath.Join(searchOnly, "link")); err != nil {
		t.Fatal(err)
	}
	readable := filepath.Join(home, "readable")
	if err := os.Mkdir(readable, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(readable, "y.yml"), []byte("readable"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(readable, filepath.Join(searchOnly, "to-readable")); err != nil {
		t.Fatal(err)
	}
	workingDirectory := t.TempDir()
	setSearchOnly := func(t *testing.T) {
		if err := os.Chmod(searchOnly, 0100); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(searchOnly, 0700) }) // #nosec G302 -- a directory
	}

	for _, s := range []struct {
		description      string
		workingDirectory string
		filename         string
		dirs             []string
	}{
		{"less specific directory first", workingDirectory, filename, []string{home, shared}},
		{"more specific directory first", workingDirectory, filename, []string{shared, home}},
		{"above the file in the working directory", home, filename, []string{shared}},
		{"link in an unreadable directory", home, filepath.Join(searchOnly, "to-readable", "y.yml"), nil},
		{"working directory is unreadable", searchOnly, filepath.Join("link", "x.yml"), []string{shared}},
	} {
		t.Run(s.description, func(t *testing.T) {
			t.Chdir(s.workingDirectory)
			setSearchOnly(t)
			setAllowLoadDirs(t, s.dirs...)
			file, err := openLoadFile(s.filename)
			if err != nil {
				t.Fatal(err)
			}
			_ = file.Close()
		})
	}

	t.Run("permission error is reported", func(t *testing.T) {
		t.Chdir(workingDirectory)
		setSearchOnly(t)
		setAllowLoadDirs(t, home)
		file, err := openLoadFile(filename)
		if err == nil {
			_ = file.Close()
		}
		if !errors.Is(err, os.ErrPermission) {
			t.Errorf("expected a permission error, got %v", err)
		}
	})
}

func TestLoadDisabledWithAllowedDirectory(t *testing.T) {
	setAllowLoadDirs(t, "../../examples")
	original := ConfiguredSecurityPreferences.DisableFileOps
	ConfiguredSecurityPreferences.DisableFileOps = true
	t.Cleanup(func() { ConfiguredSecurityPreferences.DisableFileOps = original })
	testScenario(t, &expressionScenario{
		description:   "file operations stay disabled",
		expression:    `load("../../examples/thing.yml")`,
		expectedError: "file operations have been disabled",
	})
}
