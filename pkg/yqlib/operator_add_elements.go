package yqlib

import (
	"container/list"
	"fmt"
	"strings"
	"time"
)

// addElementsOperator is jq's `add`: it adds the elements of each array (or the values of each map) together.
func addElementsOperator(_ *dataTreeNavigator, context Context, _ *ExpressionNode) (Context, error) {
	log.Debugf("addElementsOperator")
	results := list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		container, err := resolveAliasChain(candidate)
		if err != nil {
			return Context{}, err
		}
		if !container.CanVisitValues() {
			return Context{}, fmt.Errorf("cannot add the elements of %v, can only operate on arrays and maps", container.Tag)
		}

		elements, err := splat(context.SingleReadonlyChildContext(container), traversePreferences{})
		if err != nil {
			return Context{}, err
		}

		sum, err := addElements(context, elements.MatchingNodes)
		if err != nil {
			return Context{}, err
		}
		if sum == nil {
			results.PushBack(candidate.CreateReplacement(ScalarNode, "!!null", "null"))
			continue
		}

		result := candidate.CopyAsReplacement(sum)
		// these belong to the first element rather than to the total
		result.Anchor = ""
		result.LeadingContent = ""
		result.HeadComment = ""
		result.LineComment = ""
		result.FootComment = ""
		results.PushBack(result)
	}

	return context.ChildContext(results), nil
}

// addElements gives the same result as adding the elements one by one with `+`, ignoring nulls.
// Doing that would copy the running total for every element, so large totals are built up in place.
func addElements(context Context, elements *list.List) (*CandidateNode, error) {
	var nodes []*CandidateNode
	for el := elements.Front(); el != nil; el = el.Next() {
		node, err := resolveAliasChain(el.Value.(*CandidateNode))
		if err != nil {
			return nil, err
		}
		if node.Tag != "!!null" {
			nodes = append(nodes, node)
		}
	}

	if len(nodes) == 0 {
		return nil, nil
	}

	switch nodes[0].Kind {
	case SequenceNode:
		return concatenateArrays(nodes), nil
	case MappingNode:
		return mergeMaps(nodes)
	default:
		return addScalarElements(context, nodes)
	}
}

func concatenateArrays(nodes []*CandidateNode) *CandidateNode {
	total := nodes[0].Copy()
	for _, node := range nodes[1:] {
		if len(total.Content) == 0 && node.Kind == SequenceNode {
			total.Style = node.Style
		}
		total.AddChildren(toNodes(node, total))
	}
	return total
}

func mergeMaps(nodes []*CandidateNode) (*CandidateNode, error) {
	// a map can have the same key more than once, e.g. `<<`, so keep the first map as it is
	total := nodes[0].Copy()
	scalarKeys := map[string]int{}
	for index := 0; index < len(total.Content)-1; index += 2 {
		if key := total.Content[index]; key.Kind == ScalarNode {
			lookup := scalarKeyLookup(key)
			if _, exists := scalarKeys[lookup]; !exists {
				scalarKeys[lookup] = index
			}
		}
	}

	for _, node := range nodes[1:] {
		if node.Kind != MappingNode {
			return nil, fmt.Errorf("%v (%v) cannot be added to a %v (%v)", node.Tag, node.GetNicePath(), total.Tag, total.GetNicePath())
		}
		if len(total.Content) == 0 {
			total.Style = node.Style
		}
		for index := 0; index < len(node.Content)-1; index += 2 {
			key, value := node.Content[index], node.Content[index+1]

			var existing int
			lookup := ""
			if key.Kind == ScalarNode {
				lookup = scalarKeyLookup(key)
				if found, ok := scalarKeys[lookup]; ok {
					existing = found
				} else {
					existing = -1
				}
			} else {
				existing = findKeyInMap(total, key)
			}

			if existing >= 0 {
				total.Content[existing+1] = total.Content[existing+1].CopyAsReplacement(value)
				continue
			}
			if key.Kind == ScalarNode {
				scalarKeys[lookup] = len(total.Content)
			}
			total.AddKeyValueChild(key, value)
		}
	}
	return total, nil
}

// scalarKeyLookup is the same for keys that recursiveNodeEqual considers equal
func scalarKeyLookup(key *CandidateNode) string {
	tag := key.guessTagFromCustomType()
	if tag == "!!null" {
		return tag
	}
	return tag + " " + key.Value
}

func addScalarElements(context Context, nodes []*CandidateNode) (*CandidateNode, error) {
	total := nodes[0].Copy()

	for index, node := range nodes[1:] {
		if isPlainString(context, total) {
			return joinScalars(total, nodes[index+1:])
		}
		var err error
		total, err = add(nil, context, total, node)
		if err != nil {
			return nil, err
		}
	}
	return total, nil
}

// isPlainString is false for strings that are a date in the format set by with_dtf, as those have durations added to them
func isPlainString(context Context, node *CandidateNode) bool {
	if node.Kind != ScalarNode || node.guessTagFromCustomType() != "!!str" {
		return false
	}
	if context.GetDateTimeLayout() == time.RFC3339 {
		return true
	}
	_, err := parseDateTime(context.GetDateTimeLayout(), node.Value)
	return err != nil
}

func joinScalars(total *CandidateNode, nodes []*CandidateNode) (*CandidateNode, error) {
	var value strings.Builder
	value.WriteString(total.Value)
	for _, node := range nodes {
		if node.Kind != ScalarNode {
			return nil, fmt.Errorf("%v (%v) cannot be added to a %v (%v)", node.Tag, node.GetNicePath(), total.Tag, total.GetNicePath())
		}
		value.WriteString(node.Value)
	}
	total.Value = value.String()
	return total, nil
}
