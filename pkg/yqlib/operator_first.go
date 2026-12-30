package yqlib

import "container/list"

type firstOrLastPreferences struct {
	Last bool
}

func firstOrLastOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	results := list.New()
	prefs := expressionNode.Operation.Preferences.(firstOrLastPreferences)

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate, err := resolveAliasChain(el.Value.(*CandidateNode))
		if err != nil {
			return Context{}, err
		}

		// If no RHS expression is provided, simply return the first (or last) entry in candidate.Content
		if expressionNode.RHS == nil {
			if len(candidate.Content) == 0 {
				continue
			}
			if !prefs.Last {
				results.PushBack(candidate.Content[0])
				continue
			}
			// includes the values of merged maps
			splatted, err := splat(context.SingleReadonlyChildContext(candidate), traversePreferences{})
			if err != nil {
				return Context{}, err
			}
			if last := splatted.MatchingNodes.Back(); last != nil {
				results.PushBack(last.Value)
			}
			continue
		}

		if !candidate.CanVisitValues() {
			// splatting would turn a null in the document into an array
			continue
		}

		match, err := firstOrLastMatch(d, context, candidate, expressionNode.RHS, prefs.Last)
		if err != nil {
			return Context{}, err
		}
		if match != nil {
			results.PushBack(match)
		}
	}
	return context.ChildContext(results), nil
}

func firstOrLastMatch(d *dataTreeNavigator, context Context, candidate *CandidateNode, expression *ExpressionNode, last bool) (*CandidateNode, error) {
	splatted, err := splat(context.SingleChildContext(candidate), traversePreferences{})
	if err != nil {
		return nil, err
	}

	el := splatted.MatchingNodes.Front()
	next := (*list.Element).Next
	if last {
		el = splatted.MatchingNodes.Back()
		next = (*list.Element).Prev
	}

	for ; el != nil; el = next(el) {
		splatCandidate := el.Value.(*CandidateNode)
		rhs, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(splatCandidate), expression)
		if err != nil {
			return nil, err
		}

		for resultEl := rhs.MatchingNodes.Front(); resultEl != nil; resultEl = resultEl.Next() {
			if isTruthyNode(resultEl.Value.(*CandidateNode)) {
				return splatCandidate, nil
			}
		}
	}
	return nil, nil
}
