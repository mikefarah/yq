package yqlib

import (
	"bufio"
	"container/list"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var LoadYamlPreferences = YamlPreferences{
	LeadingContentPreProcessing: false,
	PrintDocSeparators:          true,
	UnwrapScalar:                true,
	EvaluateTogether:            false,
}

type loadPrefs struct {
	decoder Decoder
}

// errPathEscapesMessage matches the unexported error os.Root returns when a
// path resolves outside the root, e.g. through a symbolic link.
const errPathEscapesMessage = "path escapes from parent"

// openLoadFile opens a file for the load operators, if its real path is within the working
// directory or one of the AllowLoadDirs.
//
// This controls what can be read. It does not hide what exists elsewhere: a name that goes through
// an outside link or directory and leads back into an allowed directory only loads if that exists.
// On Windows, it doesn't load if that is on a network path, as those are not looked up.
func openLoadFile(filename string) (*os.File, error) {
	if ConfiguredSecurityPreferences.AllowLoadAnyPath {
		return os.Open(filename) // #nosec G304 -- explicitly allowed by --security-allow-load-any-path
	}

	realName, err := resolveLoadName(filename)
	if err != nil {
		realName = ""
	}
	var insideErr error
	var unusable []string
	for i, dir := range loadDirs() {
		if dir == "" {
			continue
		}
		isWorkingDirectory := i == 0
		realDir, err := resolvePath(dir)
		if err != nil {
			realDir = ""
		}
		localName := localLoadName(dir, realDir, filename, isWorkingDirectory)

		root, err := os.OpenRoot(dir)
		if err != nil && !isWorkingDirectory {
			unusable = append(unusable, fmt.Sprintf("%q: %v", dir, underlyingPathError(err)))
			continue
		}
		if err == nil {
			var file *os.File
			file, err = openLocalOrResolved(root, localName, realDir, realName)
			_ = root.Close()
			if err == nil {
				return file, nil
			}
		}
		if insideErr == nil && localName != "" && !hasParentElement(filename) && !isPathEscapesError(err) {
			insideErr = &os.PathError{Op: "open", Path: filename, Err: underlyingPathError(err)}
		}
	}
	if insideErr != nil {
		return nil, insideErr
	}
	return nil, loadRejectedError(unusable)
}

// loadDirs returns the working directory followed by the AllowLoadDirs.
func loadDirs() []string {
	return append([]string{"."}, ConfiguredSecurityPreferences.AllowLoadDirs...)
}

// loadRejectedError deliberately doesn't say why a file could not be loaded, as that could tell
// an untrusted document what exists outside the allowed directories.
func loadRejectedError(unusableDirs []string) error {
	details := ""
	if len(unusableDirs) > 0 {
		details = fmt.Sprintf(" (could not use allowed directory %v)", strings.Join(unusableDirs, ", "))
	}
	return fmt.Errorf("file not found, or outside the current directory and any allowed directories%v; use --security-allow-load-dir to allow another directory, or --security-allow-load-any-path to allow any path", details)
}

// openLocalOrResolved opens localName, if there is one. os.Root refuses some symbolic links that lead
// to a file inside it: absolute ones, ones that pass outside it, long chains, and ones in directories
// that can't be listed. So it then tries realName, which has no links left; os.Root still enforces
// containment.
func openLocalOrResolved(root *os.Root, localName string, realDir string, realName string) (*os.File, error) {
	var err error = &os.PathError{Op: "open", Path: realName, Err: errors.New(errPathEscapesMessage)}
	if localName != "" {
		var file *os.File
		file, err = root.Open(localName)
		if err == nil {
			return file, nil
		}
	}
	if realDir != "" && realName != "" {
		relative, relErr := filepath.Rel(realDir, realName)
		if relErr == nil && filepath.IsLocal(relative) {
			if file, openErr := root.Open(relative); openErr == nil {
				return file, nil
			}
		}
	}
	return nil, err
}

// localLoadName returns filename relative to dir if it is inside it as written, without following
// any links, or "" otherwise.
func localLoadName(dir string, realDir string, filename string, isWorkingDirectory bool) string {
	if !filepath.IsAbs(filename) {
		if isWorkingDirectory && filepath.IsLocal(filename) {
			return filename
		}
		return ""
	}
	// filepath.Rel and filepath.Abs remove "..", which gives the wrong path if it follows a link
	if hasParentElement(filename) {
		return ""
	}
	absoluteDir, err := filepath.Abs(dir)
	if err != nil || hasParentElement(dir) {
		absoluteDir = ""
	}
	for _, base := range []string{absoluteDir, realDir} {
		if base == "" {
			continue
		}
		if relative, err := filepath.Rel(base, filename); err == nil && filepath.IsLocal(relative) {
			return relative
		}
	}
	return ""
}

func hasParentElement(path string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(path), "/"), "..")
}

func underlyingPathError(err error) error {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

func isPathEscapesError(err error) bool {
	var pathErr *os.PathError
	return errors.As(err, &pathErr) && pathErr.Err.Error() == errPathEscapesMessage
}

// resolveLoadName is resolvePath for the name of a file to load. On Windows it doesn't look up network
// paths outside the loadDirs.
func resolveLoadName(filename string) (string, error) {
	if runtime.GOOS == "windows" {
		var err error
		filename, err = followLinksToAllowedPaths(filename, loadDirs(), false)
		if err != nil {
			return "", err
		}
	}
	return resolvePath(filename)
}

// resolvePath returns the absolute path of name with all symbolic links resolved. ".." is
// applied after resolving what precedes it, as when opening the path.
func resolvePath(name string) (string, error) {
	if name == "" {
		return "", os.ErrNotExist
	}
	realName, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(realName) {
		return realName, nil
	}
	if filepath.VolumeName(realName) != "" || os.IsPathSeparator(realName[0]) {
		// on Windows, relative to the current drive or to the working directory of another one
		return filepath.Abs(realName)
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return "", err
	}
	realWorkingDirectory, err := filepath.EvalSymlinks(workingDirectory)
	if err != nil {
		return "", err
	}
	return filepath.Join(realWorkingDirectory, realName), nil
}

func loadString(filename string) (*CandidateNode, error) {
	file, err := openLoadFile(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	filebytes, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	return &CandidateNode{Kind: ScalarNode, Tag: "!!str", Value: string(filebytes)}, nil
}

func loadWithDecoder(filename string, decoder Decoder) (*CandidateNode, error) {
	if decoder == nil {
		return nil, fmt.Errorf("could not load %s", filename)
	}

	file, err := openLoadFile(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := bufio.NewReader(file)

	documents, err := readDocuments(reader, filename, 0, decoder)
	if err != nil {
		return nil, err
	}

	if documents.Len() == 0 {
		// return null candidate
		return &CandidateNode{Kind: ScalarNode, Tag: "!!null"}, nil
	} else if documents.Len() == 1 {
		candidate := documents.Front().Value.(*CandidateNode)
		return candidate, nil

	}
	sequenceNode := &CandidateNode{Kind: SequenceNode}
	for doc := documents.Front(); doc != nil; doc = doc.Next() {
		sequenceNode.AddChild(doc.Value.(*CandidateNode))
	}
	return sequenceNode, nil
}

func loadStringOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("loadString")
	if ConfiguredSecurityPreferences.DisableFileOps {
		return Context{}, fmt.Errorf("file operations have been disabled")
	}

	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		rhs, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}
		if rhs.MatchingNodes.Front() == nil {
			return Context{}, fmt.Errorf("filename expression returned nil")
		}
		nameCandidateNode := rhs.MatchingNodes.Front().Value.(*CandidateNode)

		filename := nameCandidateNode.Value

		contentsCandidate, err := loadString(filename)
		if err != nil {
			return Context{}, fmt.Errorf("failed to load %v: %w", filename, err)
		}

		results.PushBack(contentsCandidate)

	}

	return context.ChildContext(results), nil
}

func loadOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("loadOperator")
	if ConfiguredSecurityPreferences.DisableFileOps {
		return Context{}, fmt.Errorf("file operations have been disabled")
	}

	loadPrefs := expressionNode.Operation.Preferences.(loadPrefs)

	// need to evaluate the 1st parameter against the context
	// and return the data accordingly.

	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		rhs, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}
		if rhs.MatchingNodes.Front() == nil {
			return Context{}, fmt.Errorf("filename expression returned nil")
		}
		nameCandidateNode := rhs.MatchingNodes.Front().Value.(*CandidateNode)

		filename := nameCandidateNode.Value

		shareArrayPaddingWithDecoder(context, loadPrefs.decoder)
		contentsCandidate, err := loadWithDecoder(filename, loadPrefs.decoder)
		if err != nil {
			return Context{}, fmt.Errorf("failed to load %v: %w", filename, err)
		}

		results.PushBack(contentsCandidate)

	}

	return context.ChildContext(results), nil
}
