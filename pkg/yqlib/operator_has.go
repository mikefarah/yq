package yqlib

import (
	"container/list"
	"errors"
	"strconv"
)

func hasOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	log.Debugf("hasOperation")
	var results = list.New()

	rhs, err := d.GetMatchingNodes(context.ReadOnlyClone(), expressionNode.RHS)

	if err != nil {
		return Context{}, err
	}

	wanted := &CandidateNode{Kind: ScalarNode, Tag: "!!null", Value: "null"}
	if rhs.MatchingNodes.Len() != 0 {
		wanted = rhs.MatchingNodes.Front().Value.(*CandidateNode)
	}

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		candidateHasKey, err := hasKey(candidate, wanted, haveSameText)
		if err != nil {
			return Context{}, err
		}
		results.PushBack(createBooleanCandidate(candidate, candidateHasKey))
	}
	return context.ChildContext(results), nil
}

func haveSameText(lhs *CandidateNode, rhs *CandidateNode) bool {
	return lhs.Value == rhs.Value
}

func hasKey(candidate *CandidateNode, wanted *CandidateNode, isSameKey func(key *CandidateNode, wanted *CandidateNode) bool) (bool, error) {
	switch candidate.Kind {
	case MappingNode:
		for index := 0; index < len(candidate.Content); index = index + 2 {
			if isSameKey(candidate.Content[index], wanted) {
				return true, nil
			}
		}
	case SequenceNode:
		if wanted.Tag == "!!int" {
			_, number, err := parseInt64(wanted.Value)
			if errors.Is(err, strconv.ErrRange) {
				return false, nil
			} else if err != nil {
				return false, err
			}
			return number >= 0 && int64(len(candidate.Content)) > number, nil
		}
	}
	return false, nil
}
