package yqlib

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The server names end in ".invalid", which never exists (RFC 2606). Loading a missing file fails too,
// so this also checks that followLinksToAllowedPaths gives the reason.
func assertNetworkPathRejected(t *testing.T, filename string) {
	t.Helper()
	if _, err := followLinksToAllowedPaths(filename, loadDirs(), false); !errors.Is(err, errOtherNetworkPath) {
		t.Errorf("expected %q to be rejected before looking it up, got %v", filename, err)
		return
	}
	file, err := openLoadFile(filename)
	if err == nil {
		_ = file.Close()
		t.Errorf("expected %q to be rejected", filename)
		return
	}
	// the rest depends on whether the allowed directories can be used
	if !strings.HasPrefix(err.Error(), "file not found, or outside the current directory and any allowed directories") {
		t.Errorf("unexpected error for %q: %v", filename, err)
	}
}

func TestOpenLoadFileRejectsNetworkPaths(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	t.Chdir(t.TempDir())

	filenames := []string{
		`\\yq.invalid\share\x.yml`,
		`//yq.invalid/share/x.yml`,
		`\/yq.invalid\share/x.yml`,
		`\\yq.invalid\share`,
		`\\yq.invalid`,
		`\\?\UNC\yq.invalid\share\x.yml`,
		`\\?\unc\yq.invalid\share\x.yml`,
		`\\.\UNC\yq.invalid\share\x.yml`,
		`\??\UNC\yq.invalid\share\x.yml`,
		`\\.\pipe\yq-test`,
		`\\yq-allowed.invalid\share-other\x.yml`,
		`\\yq-allowed.invalid\share\..\..\..\yq.invalid\share\x.yml`,
		`\\.\UNC\yq-allowed.invalid\share\..\..\yq.invalid\share\x.yml`,
	}
	for _, dirs := range [][]string{nil, {`\\yq-allowed.invalid\share\dir`, `\\.\UNC\yq-allowed.invalid\share\dir`}} {
		setAllowLoadDirs(t, dirs...)
		for _, filename := range filenames {
			assertNetworkPathRejected(t, filename)
		}
	}
}

func TestOpenLoadFileRejectsLinksToNetworkPaths(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	workingDirectory := t.TempDir()
	t.Chdir(workingDirectory)
	if err := os.Mkdir("sub", 0750); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"link":     `\\yq.invalid\share`,
		"file.yml": `\\yq.invalid\share\x.yml`,
		"chain":    `sub\..\link`,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
	}
	for _, filename := range []string{
		`link\x.yml`,
		`file.yml`,
		`chain\x.yml`,
		`sub\..\link\x.yml`,
		filepath.Join(workingDirectory, `link\x.yml`),
	} {
		assertNetworkPathRejected(t, filename)
	}
}

// Uses the administrative share of the local drive, so needs no other machine.
func TestOpenLoadFileOnAllowedShare(t *testing.T) {
	setAllowLoadAnyPath(t, false)
	local := t.TempDir()
	volume := filepath.VolumeName(local)
	if len(volume) != 2 {
		t.Skipf("%q is not on a local drive", local)
	}
	share := `\\localhost\` + volume[:1] + `$` + local[2:]
	filename := share + `\sub\x.yml`
	if err := os.Mkdir(filepath.Join(local, "sub"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "sub", "x.yml"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filename); err != nil {
		t.Skipf("administrative share unavailable: %v", err)
	}
	assertLoads := func(t *testing.T, filenames ...string) {
		t.Helper()
		for _, name := range filenames {
			file, err := openLoadFile(name)
			if err != nil {
				t.Errorf("expected %q to be allowed: %v", name, err)
				continue
			}
			_ = file.Close()
		}
	}

	t.Run("not allowed", func(t *testing.T) {
		t.Chdir(t.TempDir())
		assertNetworkPathRejected(t, filename)
	})
	t.Run("allowed directory", func(t *testing.T) {
		t.Chdir(t.TempDir())
		setAllowLoadDirs(t, share)
		assertLoads(t, filename, filepath.ToSlash(filename), share+`\sub\..\sub\x.yml`)
		if _, err := openLoadFile(share + `\missing.yml`); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected a not found error, got %v", err)
		}
		assertNetworkPathRejected(t, share+`-other\x.yml`)
		assertNetworkPathRejected(t, share+`\sub\..\..\other.yml`)
	})
	t.Run("allowed directory through several links", func(t *testing.T) {
		parent := t.TempDir()
		if err := os.Mkdir(filepath.Join(parent, "work"), 0750); err != nil {
			t.Fatal(err)
		}
		for link, target := range map[string]string{
			filepath.Join(local, "current"): "sub",
			filepath.Join(parent, "config"): share + `\current`,
		} {
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("symbolic links unavailable: %v", err)
			}
		}
		t.Chdir(filepath.Join(parent, "work"))
		setAllowLoadDirs(t, `..\config`)
		assertLoads(t, `..\config\x.yml`, filepath.Join(parent, "config", "x.yml"))
		assertNetworkPathRejected(t, share+`\other.yml`)
	})
	t.Run("working directory", func(t *testing.T) {
		t.Chdir(share)
		assertLoads(t, `sub\x.yml`, filename)
	})
}
