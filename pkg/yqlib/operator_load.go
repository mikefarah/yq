package yqlib

import (
	"bufio"
	"container/list"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

const loadPathOverrideHint = "; use --security-allow-load-any-path to override"

var errLoadPathOutsideWorkingDirectory = errors.New("path must stay within the current directory" + loadPathOverrideHint)

// errPathEscapesMessage matches the unexported error os.Root returns when a
// path resolves outside the root, e.g. through a symbolic link.
const errPathEscapesMessage = "path escapes from parent"

func openLoadFile(filename string) (*os.File, error) {
	if ConfiguredSecurityPreferences.AllowLoadAnyPath {
		return os.Open(filename) // #nosec G304 -- explicitly allowed by --security-allow-load-any-path
	}

	localName, err := localLoadPath(filename)
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(localName) {
		return nil, errLoadPathOutsideWorkingDirectory
	}

	root, err := os.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	defer root.Close()

	file, err := root.Open(localName)
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		if pathErr.Err.Error() == errPathEscapesMessage {
			return nil, errors.New("path resolves outside the current directory through a symbolic link" + loadPathOverrideHint)
		}
		return nil, &os.PathError{Op: "open", Path: filename, Err: pathErr.Err}
	}
	return file, err
}

func localLoadPath(filename string) (string, error) {
	if !filepath.IsAbs(filename) {
		return filename, nil
	}
	name := filename
	// Resolve the parent as opening the path would, so "symlink/.." is physical rather than lexical.
	// filepath.Split is used as filepath.Dir would clean ".." away first.
	parent, base := filepath.Split(filename)
	if realParent, err := filepath.EvalSymlinks(parent); err == nil {
		name = filepath.Join(realParent, base)
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return "", err
	}
	relative, err := relativeToWorkingDirectory(workingDirectory, name)
	if err != nil {
		return "", errLoadPathOutsideWorkingDirectory
	}
	return relative, nil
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

		contentsCandidate, err := loadWithDecoder(filename, loadPrefs.decoder)
		if err != nil {
			return Context{}, fmt.Errorf("failed to load %v: %w", filename, err)
		}

		results.PushBack(contentsCandidate)

	}

	return context.ChildContext(results), nil
}
