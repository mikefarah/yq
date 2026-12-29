package yqlib

import (
	"bufio"
	"bytes"
	"container/list"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/mikefarah/yq/v4/test"
)

func setupSplitWriterTest(t *testing.T) string {
	t.Helper()

	tempDir := t.TempDir()
	workDir := filepath.Join(tempDir, "work")
	if err := os.Mkdir(workDir, 0750); err != nil {
		t.Fatal(err)
	}
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(originalDir); err != nil {
			t.Error(err)
		}
	})

	originalAllowWriteAnyPath := ConfiguredSecurityPreferences.AllowWriteAnyPath
	ConfiguredSecurityPreferences.AllowWriteAnyPath = false
	t.Cleanup(func() {
		ConfiguredSecurityPreferences.AllowWriteAnyPath = originalAllowWriteAnyPath
	})

	return tempDir
}

func getTestSplitWriter(t *testing.T, name string) (*bufio.Writer, error) {
	t.Helper()
	InitExpressionParser()
	expression, err := ExpressionParser.ParseExpression(".")
	if err != nil {
		t.Fatal(err)
	}
	printerWriter := NewMultiPrinterWriter(expression, &Format{})
	return printerWriter.GetWriter(&CandidateNode{Kind: ScalarNode, Tag: "!!str", Value: name})
}

func TestMultiPrinterWriterRejectsPathsOutsideWorkingDirectory(t *testing.T) {
	tempDir := setupSplitWriterTest(t)

	logger := GetLogger()
	originalLogger := logger.slogger
	var logged bytes.Buffer
	logger.SetSlogger(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() {
		logger.SetSlogger(originalLogger)
	})

	outsidePath := filepath.Join(tempDir, "absolute.txt")
	for _, path := range []string{"../parent.txt", outsidePath} {
		_, err := getTestSplitWriter(t, path)
		if err == nil {
			t.Fatalf("expected path %q to be rejected", path)
		}
		if !strings.Contains(err.Error(), "--security-allow-write-any-path") {
			t.Errorf("error does not explain the override flag: %v", err)
		}
	}

	if !strings.Contains(logged.String(), "--security-allow-write-any-path") {
		t.Errorf("warning does not explain the override flag: %q", logged.String())
	}
	if _, err := os.Stat(outsidePath); !os.IsNotExist(err) {
		t.Errorf("rejected destination was created: %v", err)
	}
}

func TestMultiPrinterWriterAllowsRelativePaths(t *testing.T) {
	setupSplitWriterTest(t)

	writer, err := getTestSplitWriter(t, filepath.Join("nested", "output.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("output")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(filepath.Join("nested", "output.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != "output" {
		t.Errorf("unexpected output: %q", output)
	}
}

func TestMultiPrinterWriterAllowsAbsolutePathsWithinWorkingDirectory(t *testing.T) {
	setupSplitWriterTest(t)
	workDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workDir, "absolute.txt")
	writer, err := getTestSplitWriter(t, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("output")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != "output" {
		t.Errorf("unexpected output: %q", output)
	}
}

func TestMultiPrinterWriterRejectsSymlinkDirectories(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	targetDir := filepath.Join(tempDir, "target")
	if err := os.Mkdir(targetDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetDir, "linked"); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	_, err := getTestSplitWriter(t, filepath.Join("linked", "output.txt"))
	if err == nil || !strings.Contains(err.Error(), "--security-allow-write-any-path") {
		t.Fatalf("expected symlink directory to be rejected with override guidance, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "output.txt")); !os.IsNotExist(err) {
		t.Errorf("rejected destination was created: %v", err)
	}
}

func TestMultiPrinterWriterReplacesFinalSymlink(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	targetPath := filepath.Join(tempDir, "target.txt")
	if err := os.WriteFile(targetPath, []byte("target"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetPath, "output.txt"); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	writer, err := getTestSplitWriter(t, "output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("output")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}

	info, err := os.Lstat("output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("output path is still a symlink")
	}
	target, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(target) != "target" {
		t.Errorf("symlink target was modified: %q", target)
	}
}

func TestMultiPrinterWriterDoesNotTruncateHardLinkTarget(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	targetPath := filepath.Join(tempDir, "target.txt")
	if err := os.WriteFile(targetPath, []byte("target"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(targetPath, "output.txt"); err != nil {
		t.Skipf("cannot create hard link: %v", err)
	}

	writer, err := getTestSplitWriter(t, "output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("output")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}

	target, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(target) != "target" {
		t.Errorf("hard-link target was modified: %q", target)
	}
	output, err := os.ReadFile("output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != "output" {
		t.Errorf("unexpected output: %q", output)
	}
}

func TestMultiPrinterWriterAllowsAnyPathWithOverride(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	ConfiguredSecurityPreferences.AllowWriteAnyPath = true
	path := filepath.Join(tempDir, "outside.txt")

	writer, err := getTestSplitWriter(t, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("output")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != "output" {
		t.Errorf("unexpected output: %q", output)
	}
}

func TestMultiPrinterWriterAllowsAbsolutePathsThroughSymlinkedWorkingDirectory(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	realWorkDir, err := filepath.EvalSymlinks(filepath.Join(tempDir, "work"))
	if err != nil {
		t.Fatal(err)
	}
	linkWorkDir := filepath.Join(tempDir, "work-link")
	if err := os.Symlink(realWorkDir, linkWorkDir); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}

	scenarios := []struct {
		description      string
		workingDirectory string
		path             string
	}{
		{"real path from symlinked working directory", linkWorkDir, filepath.Join(realWorkDir, "real.txt")},
		{"symlinked path from real working directory", realWorkDir, filepath.Join(linkWorkDir, "link.txt")},
		{"new directory from symlinked working directory", linkWorkDir, filepath.Join(realWorkDir, "new", "dir", "created.txt")},
	}
	for _, s := range scenarios {
		t.Run(s.description, func(t *testing.T) {
			t.Chdir(s.workingDirectory)
			// os.Getwd reports $PWD when it refers to the working directory, as shells set it.
			t.Setenv("PWD", s.workingDirectory)

			writer, err := getTestSplitWriter(t, s.path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := writer.Write([]byte("output")); err != nil {
				t.Fatal(err)
			}
			if err := writer.Flush(); err != nil {
				t.Fatal(err)
			}
			relative, err := filepath.Rel(realWorkDir, s.path)
			if err != nil || !filepath.IsLocal(relative) {
				relative = filepath.Base(s.path)
			}
			output, err := os.ReadFile(filepath.Join(realWorkDir, relative))
			if err != nil {
				t.Fatal(err)
			}
			if string(output) != "output" {
				t.Errorf("unexpected output: %q", output)
			}
		})
	}
}

func TestExplainReplaceError(t *testing.T) {
	renameError := func(err error) error {
		return &os.LinkError{Op: "renameat", Old: "temporary", New: "output.txt", Err: err}
	}
	scenarios := []struct {
		description        string
		couldWriteDirectly bool
		err                error
		expectHint         bool
	}{
		{"mount point", true, renameError(syscall.EBUSY), true},
		{"read-only filesystem", true, renameError(syscall.EROFS), true},
		{"permission denied", true, renameError(os.ErrPermission), true},
		{"new file", false, renameError(os.ErrPermission), false},
		{"unrelated error", true, renameError(os.ErrInvalid), false},
	}
	for _, tt := range scenarios {
		t.Run(tt.description, func(t *testing.T) {
			err := explainReplaceError("output.txt", tt.couldWriteDirectly, tt.err)
			if !errors.Is(err, tt.err) {
				t.Errorf("original error was lost: %v", err)
			}
			if hinted := strings.Contains(err.Error(), "--security-allow-write-any-path"); hinted != tt.expectHint {
				t.Errorf("expected override guidance: %v, got %v", tt.expectHint, err)
			}
		})
	}
}

// failingSplitEncoder writes part of a result before it fails on the value "bad".
type failingSplitEncoder struct {
	Encoder
}

func (e failingSplitEncoder) Encode(writer io.Writer, node *CandidateNode) error {
	if node.Value != "bad" {
		return e.Encoder.Encode(writer, node)
	}
	// Larger than a writer's buffer, so that it would reach the file.
	if _, err := io.WriteString(writer, strings.Repeat("partial", 10000)); err != nil {
		return err
	}
	return errors.New("encoding failed")
}

func printSplitScalars(t *testing.T, nameExpression string, values ...string) error {
	t.Helper()
	InitExpressionParser()
	expression, err := ExpressionParser.ParseExpression(nameExpression)
	if err != nil {
		t.Fatal(err)
	}
	results := list.New()
	for _, value := range values {
		results.PushBack(&CandidateNode{Kind: ScalarNode, Tag: "!!str", Value: value})
	}
	encoder := failingSplitEncoder{NewYamlEncoder(NewDefaultYamlPreferences())}
	return NewPrinter(encoder, NewMultiPrinterWriter(expression, YamlFormat)).PrintResults(results)
}

func assertSplitFiles(t *testing.T, expected map[string]string) {
	t.Helper()
	actual := map[string]string{}
	workDir := os.DirFS(".")
	err := fs.WalkDir(workDir, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == "." {
			return err
		}
		if entry.IsDir() {
			actual[path] = "directory"
			return nil
		}
		content, err := fs.ReadFile(workDir, path)
		actual[path] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(expected, actual) {
		t.Errorf("expected files %q, got %q", expected, actual)
	}
}

func TestPrinterSplitLeavesFileAloneWhenEncodingFails(t *testing.T) {
	for _, allowAnyPath := range []bool{false, true} {
		t.Run(fmt.Sprintf("allow any path %v", allowAnyPath), func(t *testing.T) {
			setupSplitWriterTest(t)
			ConfiguredSecurityPreferences.AllowWriteAnyPath = allowAnyPath
			for _, name := range []string{"good.yml", "bad.yml", "later.yml"} {
				if err := os.WriteFile(name, []byte("old "+name), 0600); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.Stat("bad.yml")
			if err != nil {
				t.Fatal(err)
			}

			err = printSplitScalars(t, ".", "good", "bad", "later")

			test.AssertResult(t, "encoding failed", fmt.Sprint(err))
			assertSplitFiles(t, map[string]string{
				"good.yml":  "good\n",
				"bad.yml":   "old bad.yml",
				"later.yml": "old later.yml",
			})
			after, err := os.Stat("bad.yml")
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(before, after) {
				t.Error("the existing file was replaced")
			}
		})
	}
}

func TestPrinterSplitCreatesNothingWhenEncodingFails(t *testing.T) {
	for _, allowAnyPath := range []bool{false, true} {
		t.Run(fmt.Sprintf("allow any path %v", allowAnyPath), func(t *testing.T) {
			setupSplitWriterTest(t)
			ConfiguredSecurityPreferences.AllowWriteAnyPath = allowAnyPath

			err := printSplitScalars(t, `"dir/" + .`, "bad")

			test.AssertResult(t, "encoding failed", fmt.Sprint(err))
			assertSplitFiles(t, map[string]string{})
		})
	}
}

func TestPrinterSplitSameFileKeepsLastCompleteResult(t *testing.T) {
	setupSplitWriterTest(t)

	err := printSplitScalars(t, `"same"`, "first", "second")
	test.AssertResult(t, "<nil>", fmt.Sprint(err))
	assertSplitFiles(t, map[string]string{"same.yml": "second\n"})

	err = printSplitScalars(t, `"same"`, "third", "bad")
	test.AssertResult(t, "encoding failed", fmt.Sprint(err))
	assertSplitFiles(t, map[string]string{"same.yml": "third\n"})
}

func TestPrinterSplitNameExpressionStillChangesResult(t *testing.T) {
	setupSplitWriterTest(t)

	err := printSplitScalars(t, `(. = "changed") | "name"`, "original")

	test.AssertResult(t, "<nil>", fmt.Sprint(err))
	assertSplitFiles(t, map[string]string{"name.yml": "changed\n"})
}

func TestPrinterSplitRejectedPathLeavesFileAlone(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	outside := filepath.Join(tempDir, "outside.yml")
	if err := os.WriteFile(outside, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}

	err := printSplitScalars(t, `"../outside"`, "good")

	if err == nil || !strings.Contains(err.Error(), "--security-allow-write-any-path") {
		t.Errorf("expected the path to be rejected, got %v", err)
	}
	content, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	test.AssertResult(t, "old", string(content))
	assertSplitFiles(t, map[string]string{})
}
