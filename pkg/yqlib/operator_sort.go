package yqlib

import (
	"cmp"
	"container/list"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
)

func sortOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	selfExpression := &ExpressionNode{Operation: &Operation{OperationType: selfReferenceOpType}}
	expressionNode.RHS = selfExpression
	return sortByOperator(d, context, expressionNode)
}

// context represents the current matching nodes in the expression pipeline
// expressionNode is your current expression (sort_by)
func sortByOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	results := list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		if !candidate.CanVisitValues() {
			return context, notAnArrayOrMapError(candidate)
		}

		sortableArray := make(sortableNodeArray, 0)
		visitor := func(valueNode *CandidateNode) error {
			compareContext, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(valueNode), expressionNode.RHS)
			if err != nil {
				return err
			}
			sortableNode := sortableNode{Node: valueNode, CompareContext: compareContext, dateTimeLayout: context.GetDateTimeLayout()}
			sortableArray = append(sortableArray, sortableNode)
			return nil
		}
		if err := candidate.VisitValues(visitor); err != nil {
			return context, err
		}

		sort.Stable(sortableArray)

		sortedList := candidate.CopyWithoutContent()
		switch candidate.Kind {
		case MappingNode:
			for _, sortedNode := range sortableArray {
				sortedList.AddKeyValueChild(sortedNode.Node.Key, sortedNode.Node)
			}
		case SequenceNode:
			for _, sortedNode := range sortableArray {
				sortedList.AddChild(sortedNode.Node)
			}
		}

		// convert array of value nodes back to map
		results.PushBack(sortedList)
	}
	return context.ChildContext(results), nil
}

type minOrMaxByPreferences struct {
	Max bool
}

func minOrMaxByOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	results := list.New()
	prefs := expressionNode.Operation.Preferences.(minOrMaxByPreferences)

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate, err := resolveAliasChain(el.Value.(*CandidateNode))
		if err != nil {
			return Context{}, err
		}

		if !candidate.CanVisitValues() {
			return Context{}, notAnArrayOrMapError(candidate)
		}

		// unlike sort_by, this includes the values of merged maps
		values, err := splat(context.SingleReadonlyChildContext(candidate), traversePreferences{})
		if err != nil {
			return Context{}, err
		}

		sortableArray := make(sortableNodeArray, 0, values.MatchingNodes.Len())
		for valueEl := values.MatchingNodes.Front(); valueEl != nil; valueEl = valueEl.Next() {
			value := valueEl.Value.(*CandidateNode)
			compareContext, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(value), expressionNode.RHS)
			if err != nil {
				return Context{}, err
			}
			for resultEl := compareContext.MatchingNodes.Front(); resultEl != nil; resultEl = resultEl.Next() {
				if resultEl.Value, err = resolveAliasChain(resultEl.Value.(*CandidateNode)); err != nil {
					return Context{}, err
				}
			}
			sortableArray = append(sortableArray, sortableNode{Node: value, CompareContext: compareContext, dateTimeLayout: context.GetDateTimeLayout()})
		}
		if len(sortableArray) == 0 {
			results.PushBack(createUnattachedNull(candidate))
			continue
		}

		// like jq, use the first of the smallest elements, but the last of the largest
		selected := 0
		for i := 1; i < len(sortableArray); i++ {
			if prefs.Max && !sortableArray.Less(i, selected) || !prefs.Max && sortableArray.Less(i, selected) {
				selected = i
			}
		}
		results.PushBack(sortableArray[selected].Node)
	}
	return context.ChildContext(results), nil
}

func notAnArrayOrMapError(candidate *CandidateNode) error {
	return fmt.Errorf("node at path [%v] is not an array or map (it's a %v)", candidate.GetNicePath(), candidate.Tag)
}

type sortableNode struct {
	Node           *CandidateNode
	CompareContext Context
	dateTimeLayout string
}

type sortableNodeArray []sortableNode

func (a sortableNodeArray) Len() int      { return len(a) }
func (a sortableNodeArray) Swap(i, j int) { a[i], a[j] = a[j], a[i] }

func (a sortableNodeArray) Less(i, j int) bool {
	lhsContext := a[i].CompareContext
	rhsContext := a[j].CompareContext

	rhsEl := rhsContext.MatchingNodes.Front()

	for lhsEl := lhsContext.MatchingNodes.Front(); lhsEl != nil && rhsEl != nil; lhsEl = lhsEl.Next() {
		lhs := lhsEl.Value.(*CandidateNode)
		rhs := rhsEl.Value.(*CandidateNode)

		result := a.compare(lhs, rhs, a[i].dateTimeLayout)

		if result < 0 {
			return true
		} else if result > 0 {
			return false
		}

		rhsEl = rhsEl.Next()
	}
	return lhsContext.MatchingNodes.Len() < rhsContext.MatchingNodes.Len()
}

func (a sortableNodeArray) compare(lhs *CandidateNode, rhs *CandidateNode, dateTimeLayout string) int {
	lhsTag := lhs.Tag
	rhsTag := rhs.Tag

	if !strings.HasPrefix(lhsTag, "!!") {
		// custom tag - we have to have a guess
		lhsTag = lhs.guessTagFromCustomType()
	}

	if !strings.HasPrefix(rhsTag, "!!") {
		// custom tag - we have to have a guess
		rhsTag = rhs.guessTagFromCustomType()
	}

	isDateTime := lhsTag == "!!timestamp" && rhsTag == "!!timestamp"
	layout := dateTimeLayout
	// if the lhs is a string, it might be a timestamp in a custom format.
	if lhsTag == "!!str" && layout != time.RFC3339 {
		_, errLhs := parseDateTime(layout, lhs.Value)
		_, errRhs := parseDateTime(layout, rhs.Value)
		isDateTime = errLhs == nil && errRhs == nil
	}

	if lhsTag == "!!null" && rhsTag != "!!null" {
		return -1
	} else if lhsTag != "!!null" && rhsTag == "!!null" {
		return 1
	} else if lhsTag == "!!bool" && rhsTag != "!!bool" {
		return -1
	} else if lhsTag != "!!bool" && rhsTag == "!!bool" {
		return 1
	} else if lhsTag == "!!bool" && rhsTag == "!!bool" {
		lhsTruthy := isTruthyNode(lhs)

		rhsTruthy := isTruthyNode(rhs)
		if lhsTruthy == rhsTruthy {
			return 0
		} else if lhsTruthy {
			return 1
		}
		return -1
	} else if isDateTime {
		lhsTime, err := parseDateTime(layout, lhs.Value)
		if err != nil {
			log.Warningf("Could not parse time %v with layout %v for sort, sorting by string instead: %v", lhs.Value, layout, err)
			return strings.Compare(lhs.Value, rhs.Value)
		}
		rhsTime, err := parseDateTime(layout, rhs.Value)
		if err != nil {
			log.Warningf("Could not parse time %v with layout %v for sort, sorting by string instead: %v", rhs.Value, layout, err)
			return strings.Compare(lhs.Value, rhs.Value)
		}
		if lhsTime.Equal(rhsTime) {
			return 0
		} else if lhsTime.Before(rhsTime) {
			return -1
		}

		return 1
	} else if (lhsTag == "!!int" || lhsTag == "!!float") && (rhsTag == "!!int" || rhsTag == "!!float") {
		return compareNumbersForSort(lhsTag, lhs.Value, rhsTag, rhs.Value)
	}

	return strings.Compare(lhs.Value, rhs.Value)
}

// compareNumbersForSort orders by value: NaN first, then numbers, then values
// that aren't numbers despite their tag (e.g. !!int foo), ordered as strings.
func compareNumbersForSort(lhsTag string, lhsValue string, rhsTag string, rhsValue string) int {
	if lhsTag == "!!int" && rhsTag == "!!int" {
		_, lhsNum, errLhs := parseInt64(lhsValue)
		_, rhsNum, errRhs := parseInt64(rhsValue)
		if errLhs == nil && errRhs == nil {
			return cmp.Compare(lhsNum, rhsNum)
		}
	}

	lhsInt, lhsFloat, lhsOk := parseNumberForSort(lhsTag, lhsValue)
	rhsInt, rhsFloat, rhsOk := parseNumberForSort(rhsTag, rhsValue)

	switch {
	case !lhsOk && !rhsOk:
		return strings.Compare(lhsValue, rhsValue)
	case !lhsOk:
		return 1
	case !rhsOk:
		return -1
	case lhsInt != nil && rhsInt != nil:
		return lhsInt.Cmp(rhsInt)
	}
	// cmp.Compare gives NaN a consistent position, unlike < and >
	return cmp.Compare(lhsFloat, rhsFloat)
}

func parseNumberForSort(tag string, value string) (*big.Int, float64, bool) {
	integer, float, err := parseNumber(tag, value)
	if err != nil {
		log.Warningf("Could not parse %v as a number for sort, sorting it after numbers instead: %v", value, err)
	}
	return integer, float, err == nil
}

// parseNumber only returns an integer for !!int values, floats have float64 precision.
func parseNumber(tag string, value string) (*big.Int, float64, error) {
	if tag == "!!int" {
		if integer, ok := parseBigInt(value); ok {
			float, _ := new(big.Float).SetInt(integer).Float64()
			return integer, float, nil
		}
	}

	switch strings.ToLower(value) {
	case ".inf", "+.inf":
		return nil, math.Inf(1), nil
	case "-.inf":
		return nil, math.Inf(-1), nil
	case ".nan":
		return nil, math.NaN(), nil
	}

	// out of range values are still usable, ParseFloat returns them as +/-Inf
	float, err := strconv.ParseFloat(strings.ReplaceAll(value, "_", ""), 64)
	if err == nil || errors.Is(err, strconv.ErrRange) {
		return nil, float, nil
	}

	if integer, ok := parseBigInt(value); ok {
		float, _ := new(big.Float).SetInt(integer).Float64()
		return nil, float, nil
	}

	return nil, 0, err
}

// parseBigInt handles integers that parseInt64 can't: those outside the int64
// range, and binary.
func parseBigInt(value string) (*big.Int, bool) {
	if _, num, err := parseInt64(value); err == nil {
		return big.NewInt(num), true
	}

	digits := strings.ReplaceAll(value, "_", "")
	sign := ""
	if strings.HasPrefix(digits, "+") || strings.HasPrefix(digits, "-") {
		sign, digits = digits[:1], digits[1:]
	}

	base := 10
	if len(digits) > 2 && digits[0] == '0' {
		switch digits[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 10 {
			digits = digits[2:]
		}
	}
	return new(big.Int).SetString(sign+digits, base)
}
