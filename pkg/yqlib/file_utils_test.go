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
