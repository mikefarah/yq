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

		var sortableArray sortableNodeArray

		if candidate.CanVisitValues() {
			sortableArray = make(sortableNodeArray, 0)
			visitor := func(valueNode *CandidateNode) error {
				compareContext, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(valueNode), expressionNode.RHS)
				if err != nil {
					return err
				}
				for el := compareContext.MatchingNodes.Front(); el != nil; el = el.Next() {
					switch el.Value.(*CandidateNode).Kind {
					case MappingNode:
						return fmt.Errorf("maps not yet supported for comparison")
					case SequenceNode:
						return fmt.Errorf("arrays not yet supported for comparison")
					}
				}
				sortableNode := sortableNode{Node: valueNode, CompareContext: compareContext, dateTimeLayout: context.GetDateTimeLayout()}
				sortableArray = append(sortableArray, sortableNode)
				return nil
			}
			if err := candidate.VisitValues(visitor); err != nil {
				return context, err
			}
		} else {
			return context, fmt.Errorf("node at path [%v] is not an array or map (it's a %v)", candidate.GetNicePath(), candidate.Tag)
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

// parseNumberForSort only returns an integer for !!int values, floats are
// compared with float64 precision.
func parseNumberForSort(tag string, value string) (*big.Int, float64, bool) {
	if tag == "!!int" {
		if integer, ok := parseBigInt(value); ok {
			float, _ := new(big.Float).SetInt(integer).Float64()
			return integer, float, true
		}
	}

	switch strings.ToLower(value) {
	case ".inf", "+.inf":
		return nil, math.Inf(1), true
	case "-.inf":
		return nil, math.Inf(-1), true
	case ".nan":
		return nil, math.NaN(), true
	}

	// out of range values are still usable, ParseFloat returns them as +/-Inf
	float, err := strconv.ParseFloat(strings.ReplaceAll(value, "_", ""), 64)
	if err == nil || errors.Is(err, strconv.ErrRange) {
		return nil, float, true
	}

	if integer, ok := parseBigInt(value); ok {
		float, _ := new(big.Float).SetInt(integer).Float64()
		return nil, float, true
	}

	log.Warningf("Could not parse %v as a number for sort, sorting it after numbers instead: %v", value, err)
	return nil, 0, false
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
