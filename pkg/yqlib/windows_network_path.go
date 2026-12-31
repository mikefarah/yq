package yqlib

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

var (
	errOtherNetworkPath = errors.New("network path outside the allowed directories")
	errAmbiguousName    = errors.New("name ends in a space or dot, or contains a colon")
)

// isWindowsNetworkPath returns whether Windows treats name as a network or device path, such as
// `\\server\share`, `\\?\UNC\server\share` or `\\.\pipe\name`.
func isWindowsNetworkPath(name string) bool {
	name = strings.ReplaceAll(name, "/", `\`)
	return strings.HasPrefix(name, `\\`) || strings.HasPrefix(name, `\??`)
}

// isWindowsNetworkPathAllowed returns whether the network path name is inside one of dirs, or is a
// parent of one. It only compares the text, so name must be clean.
func isWindowsNetworkPathAllowed(name string, dirs []string) bool {
	withSeparator := func(path string) string {
		return strings.TrimRight(strings.ReplaceAll(path, "/", `\`), `\`) + `\`
	}
	name = withSeparator(name)
	for _, dir := range dirs {
		dir = withSeparator(dir)
		length := min(len(name), len(dir))
		if isWindowsNetworkPath(dir) && strings.EqualFold(name[:length], dir[:length]) {
			return true
		}
	}
	return false
}

// isAmbiguousWindowsName returns whether Windows may look up a path element under another name,
// depending on whether it is the last one. That includes "." and "..".
func isAmbiguousWindowsName(element string) bool {
	return strings.HasSuffix(element, " ") || strings.HasSuffix(element, ".") || strings.Contains(element, ":")
}

// followLinksToAllowedPaths returns name with all symbolic links followed and ".." applied, or an error
// if that leads to a network path outside dirs. Unlike filepath.EvalSymlinks, it checks each path before
// looking it up. A relative path is not checked, as it is on the same drive or share as the working
// directory. With allowMissing, the last elements of name don't need to exist, but the target of a link
// does.
func followLinksToAllowedPaths(name string, dirs []string, allowMissing bool) (string, error) {
	allowedDirs := sync.OnceValue(func() []string {
		var allowed []string
		for _, dir := range dirs {
			allowed = append(allowed, networkPathsOfDir(dir)...)
		}
		return allowed
	})
	return followLinks(name, allowMissing, func(current string, _ []string) error {
		if isWindowsNetworkPath(current) && !isWindowsNetworkPathAllowed(current, allowedDirs()) {
			return errOtherNetworkPath
		}
		return nil
	})
}

// networkPathsOfDir returns the network paths that lead to dir: dir itself, and what it becomes after
// following each link in it. dir must be trusted, as they are all looked up.
func networkPathsOfDir(dir string) []string {
	var paths []string
	if absoluteDir, err := filepath.Abs(dir); err == nil {
		// if this fails, the paths up to there are still the ones that a name inside dir goes through
		_, _ = followLinks(absoluteDir, false, func(current string, remaining []string) error {
			path := filepath.Join(append([]string{current}, remaining...)...)
			if isWindowsNetworkPath(path) && !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
			return nil
		})
	}
	if realDir, err := resolvePath(dir); err == nil {
		paths = append(paths, realDir)
	}
	return paths
}

// followLinks follows the links in name for followLinksToAllowedPaths. It calls check with each path
// before looking it up, and with the elements that come after it.
func followLinks(name string, allowMissing bool, check func(current string, remaining []string) error) (string, error) {
	links := 0
	current, remaining := splitPathRoot(name)
	nameRemaining := len(remaining) // without the elements of link targets
	for len(remaining) > 0 {
		parent, part := current, remaining[0]
		remaining = remaining[1:]
		inLinkTarget := len(remaining) >= nameRemaining
		nameRemaining = min(nameRemaining, len(remaining))
		current = filepath.Join(parent, part)
		if err := check(current, remaining); err != nil {
			return "", err
		}
		if part == "" || part == "." || part == ".." {
			continue
		}
		if isAmbiguousWindowsName(part) {
			return "", errAmbiguousName
		}
		info, err := os.Lstat(current)
		if allowMissing && !inLinkTarget && errors.Is(err, os.ErrNotExist) && !slices.ContainsFunc(remaining, isAmbiguousWindowsName) {
			return filepath.Join(append([]string{current}, remaining...)...), nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if !info.IsDir() && len(remaining) > 0 {
				return "", syscall.ENOTDIR
			}
			continue
		}
		links++
		if links > 255 {
			return "", errors.New("too many links")
		}
		target, err := os.Readlink(current)
		if err != nil {
			return "", err
		}
		root, targetParts := splitPathRoot(target)
		current = parent
		if root != "" {
			current = root
		}
		remaining = append(targetParts, remaining...)
	}
	return current, nil
}

// splitPathRoot splits path into its volume name and leading separator, if any, and the elements after it.
func splitPathRoot(path string) (string, []string) {
	length := len(filepath.VolumeName(path))
	if length < len(path) && os.IsPathSeparator(path[length]) {
		length++
	}
	return path[:length], strings.Split(filepath.ToSlash(path[length:]), "/")
}
