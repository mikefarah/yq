package yqlib

import (
	"container/list"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type roundPreferences struct {
	Name  string
	Round func(float64) float64
}

func roundOperator(_ *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	prefs := expressionNode.Operation.Preferences.(roundPreferences)

	return mapNumbers(context, prefs.Name, func(node *CandidateNode, tag string, value float64) *CandidateNode {
		if tag == "!!int" || math.IsInf(value, 0) || math.IsNaN(value) {
			return node
		}

		rounded := prefs.Round(value)
		resultTag := "!!int"
		var resultValue string
		if rounded >= math.MinInt64 && rounded < math.MaxInt64 {
			resultValue = strconv.FormatInt(int64(rounded), 10)
		} else {
			// it doesn't fit in the integers that yq can work with
			resultTag = "!!float"
			resultValue = fmt.Sprintf("%v", rounded)
		}
		if !strings.HasPrefix(node.Tag, "!!") {
			resultTag = node.Tag
		}
		return node.CreateReplacement(ScalarNode, resultTag, resultValue)
	})
}

func absOperator(_ *dataTreeNavigator, context Context, _ *ExpressionNode) (Context, error) {
	return mapNumbers(context, "abs", func(node *CandidateNode, _ string, _ float64) *CandidateNode {
		// removing the sign keeps the number exact, and in the format it was written in
		value, isNegative := strings.CutPrefix(node.Value, "-")
		if !isNegative {
			return node
		}
		result := node.CreateReplacement(ScalarNode, node.Tag, value)
		result.Style = node.Style
		return result
	})
}

func mapNumbers(context Context, name string, calculate func(node *CandidateNode, tag string, value float64) *CandidateNode) (Context, error) {
	results := list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		node, err := resolveAliasChain(candidate)
		if err != nil {
			return Context{}, err
		}

		tag := node.Tag
		if node.Kind == ScalarNode {
			tag = node.guessTagFromCustomType()
		}
		if tag != "!!int" && tag != "!!float" {
			return Context{}, fmt.Errorf("cannot use %v on %v, can only operate on numbers", name, node.Tag)
		}
		_, value, err := parseNumber(tag, node.Value)
		if err != nil {
			return Context{}, fmt.Errorf("cannot use %v on [%v], it is not a valid number", name, node.Value)
		}

		result := calculate(node, tag, value)
		if result != node {
			copyDocumentDetails(candidate, result)
		}
		if node != candidate {
			result = copyAsReplacementWithoutComments(candidate, result)
		}
		results.PushBack(result)
	}

	return context.ChildContext(results), nil
}
