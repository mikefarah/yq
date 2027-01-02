package yqlib

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

func tryRenameFile(from string, to string) error {
	if info, err := os.Lstat(to); err == nil && info.Mode()&os.ModeSymlink != 0 {
		log.Debug("Target file is symlink, replacing the symlink")
		return os.Rename(from, to)
	} else if renameError := os.Rename(from, to); renameError != nil {
		log.Debugf("Error renaming from %v to %v, attempting to copy contents", from, to)
		log.Debug(renameError.Error())
		log.Debug("going to try copying instead")
		// can't do this rename when running in docker to a file targeted in a mounted volume,
		// so gracefully degrade to copying the entire contents.
		if copyError := copyFileContents(from, to); copyError != nil {
			return fmt.Errorf("failed copying from %v to %v: %w", from, to, copyError)
		}
		tryRemoveTempFile(from)
	}
	return nil
}

func tryRemoveTempFile(filename string) {
	log.Debugf("Removing temp file: %v", filename)
	removeErr := os.Remove(filename)
	if removeErr != nil {
		log.Errorf("Failed to remove temp file: %v", filename)
	}
}

// thanks https://stackoverflow.com/questions/21060945/simple-way-to-copy-a-file-in-golang
func copyFileContents(src, dst string) (err error) {
	// ignore CWE-22 gosec issue - that's more targeted for http based apps that run in a public directory,
	// and ensuring that it's not possible to give a path to a file outside that directory.

	in, err := os.Open(src) // #nosec
	if err != nil {
		return err
	}
	defer safelyCloseFile(in)
	out, err := os.Create(dst) // #nosec
	if err != nil {
		return err
	}
	defer safelyCloseFile(out)
	if _, err = io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func SafelyCloseReader(reader io.Reader) {
	switch reader := reader.(type) {
	case *os.File:
		safelyCloseFile(reader)
	}
}

func safelyCloseFile(file *os.File) {
	err := file.Close()
	if err != nil {
		log.Errorf("Error closing file %v: %v", file.Name(), err)
	}
}

func createTempFile() (*os.File, error) {
	_, err := os.Stat(os.TempDir())
	if os.IsNotExist(err) {
		err = os.Mkdir(os.TempDir(), 0700)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}

	file, err := os.CreateTemp("", "temp")
	if err != nil {
		return nil, err
	}

	return file, err
}

// relativeToWorkingDirectory converts an absolute name into a path relative to
// workingDirectory, so that it can be opened through an os.Root of the working
// directory.
//
// It only converts the path; it is not the security check. The result may still
// contain symbolic links, including ones that point outside the working
// directory. Callers must:
//   - reject results that are not filepath.IsLocal, which means the name is
//     outside the working directory, and
//   - open the result through os.Root, which refuses symlinks that escape it.
//
// For example, with the working directory /work, where /link -> /work and
// /work/shared -> /elsewhere:
//
//	/work/a/b.yml      -> a/b.yml       lexical
//	/work/shared/c.yml -> shared/c.yml  lexical; os.Root rejects it when opened
//	/link/a/b.yml      -> a/b.yml       resolved, lexically "../link/a/b.yml"
//	/link/new/e.yml    -> new/e.yml     resolved, though /work/new does not exist yet
//	/other/d.yml       -> ../other/d.yml   not local: caller rejects it
func relativeToWorkingDirectory(workingDirectory string, name string) (string, error) {
	relative, err := filepath.Rel(workingDirectory, name)
	if err == nil && filepath.IsLocal(relative) {
		return relative, nil
	}
	realWorkingDirectory, wdErr := filepath.EvalSymlinks(workingDirectory)
	realParent, parentErr := resolveOutputDirectory(workingDirectory, filepath.Dir(name))
	if wdErr == nil && parentErr == nil {
		realRelative, realErr := filepath.Rel(realWorkingDirectory, filepath.Join(realParent, filepath.Base(name)))
		if realErr == nil && filepath.IsLocal(realRelative) {
			return realRelative, nil
		}
	}
	return relative, err
}

// resolveOutputDirectory is evalSymlinksAllowingMissing for the directory of an output file. On Windows
// it doesn't look up network paths outside workingDirectory.
func resolveOutputDirectory(workingDirectory string, path string) (string, error) {
	if runtime.GOOS == "windows" {
		var err error
		path, err = followLinksToAllowedPaths(path, []string{workingDirectory}, true)
		if err != nil {
			return "", err
		}
	}
	return evalSymlinksAllowingMissing(path)
}

// linkTargetMayExist returns whether the target of the symbolic link name exists. On Windows it doesn't
// look up network paths outside workingDirectory, and returns true for them.
func linkTargetMayExist(workingDirectory string, name string) bool {
	if runtime.GOOS == "windows" {
		_, err := followLinksToAllowedPaths(name, []string{workingDirectory}, false)
		return !errors.Is(err, fs.ErrNotExist)
	}
	_, err := os.Stat(name)
	return err == nil
}

// evalSymlinksAllowingMissing is filepath.EvalSymlinks for a path whose trailing
// elements may not exist yet (e.g. directories split-exp is about to create): the
// deepest existing ancestor is resolved and the missing elements are re-appended.
func evalSymlinksAllowingMissing(path string) (string, error) {
	var missing []string
	for {
		realPath, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(append([]string{realPath}, missing...)...), nil
		}
		parent := filepath.Dir(path)
		if !errors.Is(err, fs.ErrNotExist) || parent == path {
			return "", err
		}
		// A dangling symlink also reports not-exist; only treat elements that are truly absent as missing.
		if _, lstatErr := os.Lstat(path); !errors.Is(lstatErr, fs.ErrNotExist) {
			return "", err
		}
		missing = append([]string{filepath.Base(path)}, missing...)
		path = parent
	}
}
