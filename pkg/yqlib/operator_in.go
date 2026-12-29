package yqlib

import (
	"container/list"
	"fmt"
)

// inOperator is the inverse of has: it checks if the matching nodes are keys of the given map, or indices
// of the given array.
func inOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("inOperation")
	if hasMultipleArguments(expressionNode.RHS) {
		return Context{}, fmt.Errorf("in_keys (in) takes a single expression, but it was given several separated by ';'")
	}
	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		collections, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}
		if collections.MatchingNodes.Len() == 0 {
			results.PushBack(createBooleanCandidate(candidate, false))
		}
		for collectionEl := collections.MatchingNodes.Front(); collectionEl != nil; collectionEl = collectionEl.Next() {
			result, err := isKeyOf(candidate, collectionEl.Value.(*CandidateNode))
			if err != nil {
				return Context{}, err
			}
			results.PushBack(createBooleanCandidate(candidate, result))
		}
	}
	return context.ChildContext(results), nil
}

func isKeyOf(key *CandidateNode, collection *CandidateNode) (bool, error) {
	key, err := resolveAliasChain(key)
	if err != nil || key.Kind != ScalarNode {
		return false, err
	}
	collection, err = resolveAliasChain(collection)
	if err != nil {
		return false, err
	}
	return hasKey(collection, key, isSameKeyForIn)
}

// isSameKeyForIn differs from has in that it follows aliases, and a missing value isn't the same as a "null" key.
func isSameKeyForIn(key *CandidateNode, wanted *CandidateNode) bool {
	key, err := resolveAliasChain(key)
	if err != nil || key.Kind != ScalarNode {
		return false
	}
	if key.Tag == "!!null" || wanted.Tag == "!!null" {
		return key.Tag == wanted.Tag
	}
	return haveSameText(key, wanted)
}

// inStreamOperator is jq's IN: it checks if the matching nodes equal any of the results of an expression.
func inStreamOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("inStreamOperation")
	if hasMultipleArguments(expressionNode.RHS) {
		return Context{}, fmt.Errorf("in_values (IN) takes a single expression, use ',' rather than ';' to separate values")
	}
	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		values, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}

		result := false
		for valueEl := values.MatchingNodes.Front(); valueEl != nil && !result; valueEl = valueEl.Next() {
			result, err = nodesHaveSameValue(candidate, valueEl.Value.(*CandidateNode))
			if err != nil {
				return Context{}, err
			}
		}
		results.PushBack(createBooleanCandidate(candidate, result))
	}
	return context.ChildContext(results), nil
}

// hasMultipleArguments also looks inside unions, as ',' and ';' have the same precedence.
func hasMultipleArguments(node *ExpressionNode) bool {
	if node == nil {
		return false
	}
	switch node.Operation.OperationType {
	case blockOpType:
		return true
	case unionOpType:
		return hasMultipleArguments(node.LHS) || hasMultipleArguments(node.RHS)
	}
	return false
}
