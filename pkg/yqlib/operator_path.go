package yqlib

import (
	"container/list"
	"fmt"
)

func createPathNodeFor(pathElement interface{}) *CandidateNode {
	switch pathElement := pathElement.(type) {
	case string:
		return &CandidateNode{Kind: ScalarNode, Value: pathElement, Tag: "!!str"}
	default:
		return &CandidateNode{Kind: ScalarNode, Value: fmt.Sprintf("%v", pathElement), Tag: "!!int"}
	}
}

func getPathArrayFromNode(funcName string, node *CandidateNode) ([]interface{}, error) {
	node, err := resolveAliasChain(node)
	if err != nil {
		return nil, err
	}
	if node.Kind != SequenceNode {
		return nil, fmt.Errorf("%v: expected path array, but got %v instead", funcName, node.Tag)
	}

	path := make([]interface{}, len(node.Content))

	for i, childNode := range node.Content {
		childNode, err := resolveAliasChain(childNode)
		if err != nil {
			return nil, err
		}
		switch childNode.Tag {
		case "!!str":
			path[i] = childNode.Value
		case "!!int":
			number, err := parseInt(childNode.Value)
			if err != nil {
				return nil, fmt.Errorf("%v: could not parse %v as an int: %w", funcName, childNode.Value, err)
			}
			path[i] = number
		default:
			return nil, fmt.Errorf("%v: expected either a !!str or !!int in the path, found %v instead", funcName, childNode.Tag)
		}

	}
	return path, nil
}

// SETPATH(pathArray; value)
func setPathOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("SetPath")

	if expressionNode.RHS.Operation.OperationType != blockOpType {
		return Context{}, fmt.Errorf("SETPATH must be given a block (;), got %v instead", expressionNode.RHS.Operation.OperationType.Type)
	}

	lhsPathContext, err := d.GetMatchingNodes(context.ReadOnlyClone(), expressionNode.RHS.LHS)

	if err != nil {
		return Context{}, err
	}

	if lhsPathContext.MatchingNodes.Len() != 1 {
		return Context{}, fmt.Errorf("SETPATH: expected single path but found %v results instead", lhsPathContext.MatchingNodes.Len())
	}
	lhsValue := lhsPathContext.MatchingNodes.Front().Value.(*CandidateNode)

	lhsPath, err := getPathArrayFromNode("SETPATH", lhsValue)

	if err != nil {
		return Context{}, err
	}

	lhsTraversalTree := createTraversalTree(lhsPath, traversePreferences{}, false)

	assignmentOp := &Operation{OperationType: assignOpType}

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		targetContextValue, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS.RHS)
		if err != nil {
			return Context{}, err
		}

		if targetContextValue.MatchingNodes.Len() != 1 {
			return Context{}, fmt.Errorf("SETPATH: expected single value on RHS but found %v", targetContextValue.MatchingNodes.Len())
		}

		rhsOp := &Operation{OperationType: referenceOpType, CandidateNode: targetContextValue.MatchingNodes.Front().Value.(*CandidateNode)}

		assignmentOpNode := &ExpressionNode{
			Operation: assignmentOp,
			LHS:       lhsTraversalTree,
			RHS:       &ExpressionNode{Operation: rhsOp},
		}

		_, err = d.GetMatchingNodes(context.SingleChildContext(candidate), assignmentOpNode)

		if err != nil {
			return Context{}, err
		}

	}
	return context, nil
}

// GETPATH(pathArray)
func pathValueOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("GetPathValue")
	results := list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		paths, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}

		for pathEl := paths.MatchingNodes.Front(); pathEl != nil; pathEl = pathEl.Next() {
			path, err := getPathArrayFromNode("GETPATH", pathEl.Value.(*CandidateNode))
			if err != nil {
				return Context{}, err
			}

			// Traversing pads arrays with nulls, even when the context is read only, so look for the node first.
			match, err := findNodeAtPath(context, candidate, path)
			if err != nil {
				return Context{}, err
			}
			if match != nil {
				results.PushBack(match)
				continue
			}
			if context.DontAutoCreate {
				results.PushBack(createUnattachedNull(candidate))
				continue
			}

			// create it, so that it can be assigned to
			traversal := createTraversalTree(path, traversePreferences{ExactKeyMatch: true}, false)
			created, err := d.GetMatchingNodes(context.SingleChildContext(candidate), traversal)
			if err != nil {
				return Context{}, err
			}
			if created.MatchingNodes.Len() == 0 {
				results.PushBack(createUnattachedNull(candidate))
			}
			results.PushBackList(created.MatchingNodes)
		}
	}
	return context.ChildContext(results), nil
}

// findNodeAtPath returns nil when there is nothing at the path
func findNodeAtPath(context Context, node *CandidateNode, path []interface{}) (*CandidateNode, error) {
	var err error
	for _, pathElement := range path {
		node, err = resolveAliasChain(node)
		if err != nil {
			return nil, err
		}

		switch node.Kind {
		case MappingNode:
			key := createStringScalarNode(fmt.Sprintf("%v", pathElement))
			matches, err := traverseMap(context, node, key, traversePreferences{ExactKeyMatch: true, DontAutoCreate: true}, false)
			if err != nil {
				return nil, err
			}
			if matches.Len() == 0 {
				return nil, nil
			}
			node = matches.Front().Value.(*CandidateNode)
		case SequenceNode:
			index, err := parseInt(fmt.Sprintf("%v", pathElement))
			if err != nil {
				return nil, fmt.Errorf("GETPATH: cannot index array with '%v'", pathElement)
			}
			if index < -len(node.Content) {
				// as with .[index], so that assigning to it is not silently ignored
				return nil, fmt.Errorf("GETPATH: index [%v] out of range, array size is %v", index, len(node.Content))
			}
			if index < 0 {
				index += len(node.Content)
			}
			if index >= len(node.Content) {
				return nil, nil
			}
			node = node.Content[index]
		default:
			return nil, nil
		}
	}
	return node, nil
}

func delPathsOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("delPaths")
	// single RHS expression that returns an array of paths (array of arrays)

	pathArraysContext, err := d.GetMatchingNodes(context.ReadOnlyClone(), expressionNode.RHS)
	if err != nil {
		return Context{}, err
	}
	if pathArraysContext.MatchingNodes.Len() != 1 {
		return Context{}, fmt.Errorf("DELPATHS: expected single value but found %v", pathArraysContext.MatchingNodes.Len())
	}
	pathArraysNode := pathArraysContext.MatchingNodes.Front().Value.(*CandidateNode)

	if pathArraysNode.Tag != "!!seq" {
		return Context{}, fmt.Errorf("DELPATHS: expected a sequence of sequences, but found %v", pathArraysNode.Tag)
	}

	// Resolve every path before deleting anything. Deleting one path at a time
	// would shift array indices and remove the wrong elements.
	nodesToDelete := list.New()
	var pastEnd []pathFromNode
	alreadyMatched := make(map[*CandidateNode]bool)
	// eval-all collects the paths once per document, so they are often repeated
	resolvedPaths := make(map[string]bool)

	for i, child := range pathArraysNode.Content {

		if child.Tag != "!!seq" {
			return Context{}, fmt.Errorf("DELPATHS: expected entry [%v] to be a sequence, but its a %v. Note that delpaths takes an array of path arrays, e.g. [[\"a\", \"b\"]]", i, child.Tag)
		}
		childPath, err := getPathArrayFromNode("DELPATHS", child)

		if err != nil {
			return Context{}, err
		}

		pathKey := fmt.Sprintf("%#v", childPath)
		if resolvedPaths[pathKey] {
			continue
		}
		resolvedPaths[pathKey] = true

		startingNodes := withoutDocuments(context.MatchingNodes, alreadyMatched)
		matches, childPastEnd, err := resolvePathToDelete(d, context.ChildContext(startingNodes), childPath, alreadyMatched)
		if err != nil {
			return Context{}, err
		}
		nodesToDelete.PushBackList(matches)
		pastEnd = append(pastEnd, childPastEnd...)
	}

	// Looking up an index past the end of an array fills the array with nulls, so do
	// that last: otherwise negative indices would count back from the new end.
	for _, unresolved := range pastEnd {
		expression := createTraversalTree(unresolved.path, traversePreferences{}, false)
		matches, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(unresolved.node), expression)
		if err != nil {
			return Context{}, err
		}
		nodesToDelete.PushBackList(matches.MatchingNodes)
	}

	return deleteNodes(context, nodesToDelete)
}

type pathFromNode struct {
	node *CandidateNode
	path []interface{}
}

// resolvePathToDelete follows the path one element at a time, and adds the nodes it
// finds to alreadyMatched. It stops at nodes that an earlier path will delete: whatever
// is under them goes too, and following an alias from there would change its anchor.
// It also stops at arrays that are too short for the next index, and returns those
// with the rest of their path.
func resolvePathToDelete(d *dataTreeNavigator, context Context, path []interface{}, alreadyMatched map[*CandidateNode]bool) (*list.List, []pathFromNode, error) {
	current := context.ReadOnlyClone()
	var pastEnd []pathFromNode

	for i := range path {
		longEnough := list.New()
		for el := current.MatchingNodes.Front(); el != nil; el = el.Next() {
			node := el.Value.(*CandidateNode)
			if isPastEndOfArray(node, path[i]) {
				pastEnd = append(pastEnd, pathFromNode{node, path[i:]})
			} else {
				longEnough.PushBack(node)
			}
		}
		current.MatchingNodes = longEnough

		matches, err := d.GetMatchingNodes(current, createTraversalTree(path[i:i+1], traversePreferences{}, false))
		if err != nil {
			return nil, nil, err
		}

		remaining := list.New()
		for el := matches.MatchingNodes.Front(); el != nil; el = el.Next() {
			if !alreadyMatched[el.Value.(*CandidateNode)] {
				remaining.PushBack(el.Value)
			}
		}
		current.MatchingNodes = remaining
	}

	for el := current.MatchingNodes.Front(); el != nil; el = el.Next() {
		alreadyMatched[el.Value.(*CandidateNode)] = true
	}
	return current.MatchingNodes, pastEnd, nil
}

func isPastEndOfArray(node *CandidateNode, pathElement interface{}) bool {
	index, err := parseInt(fmt.Sprintf("%v", pathElement))
	if err != nil {
		return false
	}
	node, err = resolveAliasChain(node)
	return err == nil && node.Kind == SequenceNode && index >= len(node.Content)
}

func getPathOperator(_ *dataTreeNavigator, context Context, _ *ExpressionNode) (Context, error) {
	log.Debugf("GetPath")

	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		node := candidate.CreateReplacement(SequenceNode, "!!seq", "")

		path := candidate.GetPath()

		content := make([]*CandidateNode, len(path))
		for pathIndex := 0; pathIndex < len(path); pathIndex++ {
			path := path[pathIndex]
			content[pathIndex] = createPathNodeFor(path)
		}
		node.AddChildren(content)
		results.PushBack(node)
	}

	return context.ChildContext(results), nil
}
