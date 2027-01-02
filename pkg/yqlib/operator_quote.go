package yqlib

import "container/list"

type quotePreferences struct {
	style Style
}

// quoteOperator returns copies of scalars with a different style. It quotes its argument, or the
// current nodes when it has none. Maps, arrays and merge keys are returned unchanged.
func quoteOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	operation := expressionNode.Operation
	log.Debugf("quoteOperator %v", operation.StringValue)

	nodes := context
	if expressionNode.RHS != nil {
		var err error
		nodes, err = d.GetMatchingNodes(context.ReadOnlyClone(), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}
	}

	style := operation.Preferences.(quotePreferences).style
	results := list.New()
	for el := nodes.MatchingNodes.Front(); el != nil; el = el.Next() {
		node := el.Value.(*CandidateNode)
		if node.Kind == MappingNode || node.Kind == SequenceNode {
			// return the node itself, as assigning a copy would replace its children, and lose later
			// updates to them, e.g. `(.m.b, .m) |= dq`
			results.PushBack(node)
			continue
		}
		if node.IsMapKey && node.Tag == "!!merge" {
			// a quoted << is an ordinary key, so the merge would be lost
			results.PushBack(node)
			continue
		}
		quoted := node.Copy()
		setStyle(quoted, style)
		quoted.overrideStyle = true
		results.PushBack(quoted)
	}
	return context.ChildContext(results), nil
}
