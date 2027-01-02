package yqlib

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func assertSplitNetworkPathRejected(t *testing.T, name string) {
	t.Helper()
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resolveOutputDirectory(workingDirectory, filepath.Dir(name)); !errors.Is(err, errOtherNetworkPath) {
		t.Errorf("expected %q to be rejected before looking it up, got %v", name, err)
		return
	}
	if _, err := getTestSplitWriter(t, name); err == nil || !strings.Contains(err.Error(), "--security-allow-write-any-path") {
		t.Errorf("expected %q to be rejected with override guidance, got %v", name, err)
	}
}

func TestMultiPrinterWriterRejectsNetworkPaths(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	// only applies to load
	setAllowLoadDirs(t, `\\yq.invalid\share`)

	for _, name := range []string{
		`\\yq.invalid\share\x.yml`,
		`\\yq.invalid\share\dir\x.yml`,
		`//yq.invalid/share/dir/x.yml`,
		`\\?\UNC\yq.invalid\share\dir\x.yml`,
		`\\.\UNC\yq.invalid\share\dir\x.yml`,
		`\??\UNC\yq.invalid\share\dir\x.yml`,
		`\\.\pipe\yq-test\x.yml`,
	} {
		assertSplitNetworkPathRejected(t, name)
	}

	if err := os.Symlink(`\\yq.invalid\share\x.yml`, "output.yml"); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	workingDirectory := filepath.Join(tempDir, "work")
	if _, err := followLinksToAllowedPaths("output.yml", []string{workingDirectory}, false); !errors.Is(err, errOtherNetworkPath) {
		t.Errorf("expected the target of an existing output link not to be looked up, got %v", err)
	}
	if !linkTargetMayExist(workingDirectory, "output.yml") {
		t.Error("expected a link to a network path not to be treated as missing")
	}

	link := filepath.Join(tempDir, "link")
	if err := os.Symlink(`\\yq.invalid\share`, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	assertSplitNetworkPathRejected(t, link+`\x.yml`)
	assertSplitNetworkPathRejected(t, link+`\new\x.yml`)

	// filepath.Dir doesn't remove this ".."
	name := tempDir[:2] + `\` + strings.TrimPrefix(tempDir[2:], `\`) + `\missing\..\link\x.yml`
	if _, err := getTestSplitWriter(t, name); err == nil {
		t.Errorf("expected %q to be rejected", name)
	}
}

// Uses the administrative share of the local drive, so needs no other machine.
func TestMultiPrinterWriterInWorkingDirectoryOnShare(t *testing.T) {
	tempDir := setupSplitWriterTest(t)
	volume := filepath.VolumeName(tempDir)
	if len(volume) != 2 {
		t.Skipf("%q is not on a local drive", tempDir)
	}
	share := `\\localhost\` + volume[:1] + `$` + tempDir[2:]
	if _, err := os.Stat(share + `\work`); err != nil {
		t.Skipf("administrative share unavailable: %v", err)
	}
	assertSplitNetworkPathRejected(t, share+`\work\x.yml`)

	link := filepath.Join(tempDir, "link")
	linkErr := os.Symlink(share+`\work`, link)
	t.Chdir(share + `\work`)
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{
		share + `\work\x.yml`:                           `x.yml`,
		filepath.ToSlash(share) + `/work/new/dir/x.yml`: `new\dir\x.yml`,
	}
	if linkErr == nil {
		expected[link+`\new\dir\x.yml`] = `new\dir\x.yml`
	}
	for name, relative := range expected {
		if actual, err := relativeToWorkingDirectory(workingDirectory, name); err != nil || actual != relative {
			t.Errorf("relativeToWorkingDirectory(%q) = %q, %v, want %q", name, actual, err, relative)
		}
	}
	assertSplitNetworkPathRejected(t, share+`\outside\x.yml`)
}
