package yqlib

import (
	"container/list"
)

func mapValuesOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		//run expression against entries
		// splat toEntries and pipe it into Rhs
		splatted, err := splat(context.SingleChildContext(candidate), traversePreferences{})
		if err != nil {
			return Context{}, err
		}

		// evaluate every entry before mutating so the expression always sees the original parent
		replacements := make(map[*CandidateNode]*CandidateNode)
		for childEl := splatted.MatchingNodes.Front(); childEl != nil; childEl = childEl.Next() {
			child := childEl.Value.(*CandidateNode)

			rhs, err := d.GetMatchingNodes(splatted.SingleChildContext(child), expressionNode.RHS)
			if err != nil {
				return Context{}, err
			}

			if first := rhs.MatchingNodes.Front(); first != nil {
				replacements[child] = first.Value.(*CandidateNode)
			}
		}

		// iterate backwards so that array indices stay valid when deleting
		for childEl := splatted.MatchingNodes.Back(); childEl != nil; childEl = childEl.Prev() {
			child := childEl.Value.(*CandidateNode)

			// a replacement exists only if the expression returned a result for this entry,
			// so update it in place; otherwise fall through and filter the entry out
			if replacement, ok := replacements[child]; ok {
				child.UpdateFrom(replacement, assignPreferences{})
				continue
			}

			// like jq, entries that the expression returns nothing for are removed
			switch candidate.Kind {
			case MappingNode:
				for index := 1; index < len(candidate.Content); index += 2 {
					if candidate.Content[index] == child {
						candidate.Content = append(candidate.Content[:index-1], candidate.Content[index+1:]...)
						normaliseEmptyCollectionMapKeyComment(candidate)
						break
					}
				}
			case SequenceNode:
				deleteFromArray(candidate, child.Key.Value)
			}
		}
	}

	return context, nil
}

func mapOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		//run expression against entries
		// splat toEntries and pipe it into Rhs
		splatted, err := splat(context.SingleChildContext(candidate), traversePreferences{})
		if err != nil {
			return Context{}, err
		}
		if splatted.MatchingNodes.Len() == 0 {
			results.PushBack(candidate.Copy())
			continue
		}

		result, err := d.GetMatchingNodes(splatted, expressionNode.RHS)
		log.Debugf("expressionNode.Rhs %v", expressionNode.RHS.Operation.OperationType)
		log.Debugf("result %v", result)
		if err != nil {
			return Context{}, err
		}

		// items that did not change keep their source expression, as they do when updated in place
		itemsByKey := make(map[*CandidateNode]*CandidateNode, splatted.MatchingNodes.Len())
		for childEl := splatted.MatchingNodes.Front(); childEl != nil; childEl = childEl.Next() {
			child := childEl.Value.(*CandidateNode)
			itemsByKey[child.Key] = child
		}
		for resultEl := result.MatchingNodes.Front(); resultEl != nil; resultEl = resultEl.Next() {
			mapped := resultEl.Value.(*CandidateNode)
			if item := itemsByKey[mapped.Key]; mapped.Key != nil && item != nil && item.keepsRawExpression(mapped) {
				mapped.RawExpression = item.RawExpression
			}
		}

		selfExpression := &ExpressionNode{Operation: &Operation{OperationType: selfReferenceOpType}}
		collected, err := collectTogether(d, result, selfExpression)
		if err != nil {
			return Context{}, err
		}
		collected.Style = candidate.Style

		results.PushBack(collected)

	}

	return context.ChildContext(results), nil
}
