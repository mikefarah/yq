package yqlib

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsWindowsNetworkPath(t *testing.T) {
	for name, expected := range map[string]bool{
		`\\server\share\x.yml`:          true,
		`//server/share/x.yml`:          true,
		`\/server\share/x.yml`:          true,
		`/\server/share\x.yml`:          true,
		`\\server`:                      true,
		`\\`:                            true,
		`\\\server\share`:               true,
		`\\?\UNC\server\share\x.yml`:    true,
		`//?/unc/server/share/x.yml`:    true,
		`\\.\UNC\server\share\x.yml`:    true,
		`\??\UNC\server\share\x.yml`:    true,
		`/??/UNC/server/share/x.yml`:    true,
		`\\.\pipe\name`:                 true,
		`\\?\C:\x.yml`:                  true,
		`\\?\GLOBALROOT\Device\Volume\`: true,

		``:                  false,
		`x.yml`:             false,
		`.\x.yml`:           false,
		`..\x.yml`:          false,
		`dir//server/x.yml`: false,
		`\x.yml`:            false,
		`/dir/x.yml`:        false,
		`C:\x.yml`:          false,
		`c:/dir/x.yml`:      false,
		`C:\\server\share`:  false,
		`C:x.yml`:           false,
		`?\x.yml`:           false,
	} {
		if actual := isWindowsNetworkPath(name); actual != expected {
			t.Errorf("isWindowsNetworkPath(%q) = %v", name, actual)
		}
	}
}

func TestIsWindowsNetworkPathAllowed(t *testing.T) {
	dirs := []string{"", `C:\work`, `\\server\share\dir`, `\\Second\root\`, `\\?\D:\data`, `\\.\UNC\device\share`}
	for name, expected := range map[string]bool{
		`\\server\share\dir\x.yml`:     true,
		`//SERVER/Share\dir/sub/x.yml`: true,
		`\\server\share\dir`:           true,
		`\\server\share`:               true,
		`\\second\root\x.yml`:          true,
		`\\?\D:\data\x.yml`:            true,
		`\\.\UNC\device\share\x.yml`:   true,

		`\\server\share\dir-other\x.yml`:     false,
		`\\server\share\x.yml`:               false,
		`\\server\share-other\dir\x.yml`:     false,
		`\\server-other\share\dir\x.yml`:     false,
		`\\server.other\share\dir\x.yml`:     false,
		`\\public\share\dir\x.yml`:           false,
		`\\public`:                           false,
		"\\\\\u017ferver\\share\\dir\\x.yml": false, // folds to the same letters as "server"
		`\\?\UNC\server\share\dir\x.yml`:     false,
		`\\.\UNC\device\public\x.yml`:        false,
		`\??\D:\data\x.yml`:                  false,
		`\\?\C:\work\x.yml`:                  false,
		`\\.\pipe\name`:                      false,
	} {
		if actual := isWindowsNetworkPathAllowed(name, dirs); actual != expected {
			t.Errorf("isWindowsNetworkPathAllowed(%q) = %v", name, actual)
		}
	}
}

// Only the network path checks are specific to Windows, so elsewhere this has to give the same
// results as the functions that it is used in front of.
func TestFollowLinksToAllowedPathsWithLocalPaths(t *testing.T) {
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(temp, "dir", "sub"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(temp, "dir", "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"absolute":     filepath.Join(temp, "dir"),
		"relative":     filepath.Join("absolute", "sub"),
		"dangling":     "missing",
		"dangling-end": filepath.Join("absolute", "missing"),
		"chain":        "dangling",
		"loop":         "loop",
	} {
		if err := os.Symlink(target, filepath.Join(temp, link)); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
	}

	const failure = "error"
	for _, s := range []struct {
		name         string
		expected     string
		allowMissing string
	}{
		{"dir/file", "dir/file", "dir/file"},
		{"absolute/file", "dir/file", "dir/file"},
		{"relative", "dir/sub", "dir/sub"},
		{"relative/../file", "dir/file", "dir/file"},
		{"relative/missing/new", failure, "dir/sub/missing/new"},
		{"missing/new", failure, "missing/new"},
		{"missing/../absolute/new", failure, failure},
		{"dangling", failure, failure},
		{"dangling/new", failure, failure},
		{"dangling-end/new", failure, failure},
		{"chain/new", failure, failure},
		{"loop/new", failure, failure},
		{"dir/file/new", failure, failure},
		{"dir /file", failure, failure},
		{"dir./file", failure, failure},
		{"dir.. /file", failure, failure},
		{"dir/file:stream", failure, failure},
		{"missing/.. /new", failure, failure},
	} {
		for _, allowMissing := range []bool{false, true} {
			expected := s.expected
			if allowMissing {
				expected = s.allowMissing
			}
			if expected != failure {
				expected = filepath.Join(temp, filepath.FromSlash(expected))
			}
			actual, err := followLinksToAllowedPaths(temp+string(filepath.Separator)+filepath.FromSlash(s.name), nil, allowMissing)
			if err != nil {
				actual = failure
			}
			if actual != expected {
				t.Errorf("followLinksToAllowedPaths(%q, allowMissing %v) = %q (%v), want %q", s.name, allowMissing, actual, err, expected)
			}
		}
	}
}
