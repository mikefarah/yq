package yqlib

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRelativeToWorkingDirectory(t *testing.T) {
	tempDirectory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	work := filepath.Join(tempDirectory, "work")
	elsewhere := filepath.Join(tempDirectory, "elsewhere")
	for _, directory := range []string{filepath.Join(work, "a"), elsewhere} {
		if err := os.MkdirAll(directory, 0750); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(tempDirectory, "link")
	if err := os.Symlink(work, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(work, "shared")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(elsewhere, "missing"), filepath.Join(work, "dangling")); err != nil {
		t.Fatal(err)
	}

	scenarios := []struct {
		description      string
		workingDirectory string
		name             string
		expected         string
	}{
		{"file within working directory", work, filepath.Join(work, "a", "b.yml"), filepath.Join("a", "b.yml")},
		{"working directory itself", work, work, "."},
		{"dot-dot is cleaned lexically", work, work + sep + "a" + sep + ".." + sep + "b.yml", "b.yml"},
		{"symlinks are not checked", work, filepath.Join(work, "shared", "c.yml"), filepath.Join("shared", "c.yml")},
		{"name reached through a symlink", work, filepath.Join(link, "a", "b.yml"), filepath.Join("a", "b.yml")},
		{"working directory reached through a symlink", link, filepath.Join(work, "a", "b.yml"), filepath.Join("a", "b.yml")},
		{"missing parent directory", work, filepath.Join(work, "missing", "b.yml"), filepath.Join("missing", "b.yml")},
		{"missing parent directory through a symlinked working directory", link, filepath.Join(work, "missing", "deeper", "b.yml"), filepath.Join("missing", "deeper", "b.yml")},
		{"missing parent directory reached through a symlink", work, filepath.Join(link, "missing", "b.yml"), filepath.Join("missing", "b.yml")},
		{"dangling symlink is not treated as a missing directory", link, filepath.Join(work, "dangling", "f.yml"), filepath.Join("..", "work", "dangling", "f.yml")},
		{"outside the working directory", work, filepath.Join(elsewhere, "d.yml"), filepath.Join("..", "elsewhere", "d.yml")},
		{"outside through a symlinked working directory", link, filepath.Join(elsewhere, "d.yml"), filepath.Join("..", "elsewhere", "d.yml")},
	}
	for _, s := range scenarios {
		t.Run(s.description, func(t *testing.T) {
			actual, err := relativeToWorkingDirectory(s.workingDirectory, s.name)
			if err != nil {
				t.Fatal(err)
			}
			if actual != s.expected {
				t.Errorf("relativeToWorkingDirectory(%q, %q) = %q, want %q", s.workingDirectory, s.name, actual, s.expected)
			}
		})
	}
}

func TestEvalSymlinksAllowingMissing(t *testing.T) {
	tempDirectory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(tempDirectory, "work")
	if err := os.Mkdir(work, 0750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tempDirectory, "link")
	if err := os.Symlink(work, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(tempDirectory, "missing"), filepath.Join(work, "dangling")); err != nil {
		t.Fatal(err)
	}

	for _, s := range []struct {
		description string
		path        string
		expected    string
	}{
		{"existing path", link, work},
		{"missing elements are re-appended", filepath.Join(link, "new", "dir"), filepath.Join(work, "new", "dir")},
	} {
		t.Run(s.description, func(t *testing.T) {
			actual, err := evalSymlinksAllowingMissing(s.path)
			if err != nil {
				t.Fatal(err)
			}
			if actual != s.expected {
				t.Errorf("evalSymlinksAllowingMissing(%q) = %q, want %q", s.path, actual, s.expected)
			}
		})
	}

	for _, path := range []string{filepath.Join(link, "dangling"), filepath.Join(link, "dangling", "new")} {
		t.Run("dangling symlink "+filepath.Base(path), func(t *testing.T) {
			if actual, err := evalSymlinksAllowingMissing(path); err == nil {
				t.Errorf("evalSymlinksAllowingMissing(%q) = %q, want an error", path, actual)
			}
		})
	}
}

func TestLinkTargetMayExist(t *testing.T) {
	workingDirectory := t.TempDir()
	t.Chdir(workingDirectory)
	if err := os.WriteFile("file", nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"file", "missing"} {
		link := "to-" + target
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		if actual := linkTargetMayExist(workingDirectory, link); actual != (target == "file") {
			t.Errorf("linkTargetMayExist(%q) = %v", link, actual)
		}
	}
}
