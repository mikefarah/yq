package yqlib

import (
	"math/big"
	"strconv"
	"strings"
)

type nodePair struct {
	lhs *CandidateNode
	rhs *CandidateNode
}

// valueComparer remembers the results for aliased nodes, so that nested aliases don't take exponential time.
type valueComparer struct {
	aliasedResults map[nodePair]bool
}

// nodesHaveSameValue compares what nodes represent, like jq does: 1, 1.0 and 0x1 are the same, the order of map
// keys doesn't matter, aliases are followed, and styles and comments are ignored.
func nodesHaveSameValue(lhs *CandidateNode, rhs *CandidateNode) (bool, error) {
	comparer := valueComparer{}
	return comparer.equal(lhs, rhs)
}

func (c *valueComparer) equal(lhs *CandidateNode, rhs *CandidateNode) (bool, error) {
	aliased := lhs.Kind == AliasNode || rhs.Kind == AliasNode
	if aliased {
		var err error
		if lhs, err = resolveAliasChain(lhs); err != nil {
			return false, err
		}
		if rhs, err = resolveAliasChain(rhs); err != nil {
			return false, err
		}
	}

	if lhs.Kind != rhs.Kind {
		return false, nil
	}
	if lhs.Kind == ScalarNode {
		return scalarsHaveSameValue(lhs, rhs), nil
	}
	if len(lhs.Content) != len(rhs.Content) {
		return false, nil
	}
	if !aliased {
		return c.contentEqual(lhs, rhs)
	}

	pair := nodePair{lhs, rhs}
	if result, seen := c.aliasedResults[pair]; seen {
		return result, nil
	}
	if c.aliasedResults == nil {
		c.aliasedResults = map[nodePair]bool{}
	}
	// if comparing these leads back to them, then the rest of their content decides
	c.aliasedResults[pair] = true
	result, err := c.contentEqual(lhs, rhs)
	c.aliasedResults[pair] = result
	return result, err
}

func (c *valueComparer) contentEqual(lhs *CandidateNode, rhs *CandidateNode) (bool, error) {
	if lhs.Kind == MappingNode {
		return c.mapsEqual(lhs, rhs)
	}
	for index := range lhs.Content {
		equal, err := c.equal(lhs.Content[index], rhs.Content[index])
		if !equal || err != nil {
			return false, err
		}
	}
	return true, nil
}

func (c *valueComparer) mapsEqual(lhs *CandidateNode, rhs *CandidateNode) (bool, error) {
	matched := make([]bool, len(rhs.Content))
	for index := 0; index < len(lhs.Content); index += 2 {
		rhsIndex, err := c.findUnmatchedKey(rhs, lhs.Content[index], index, matched)
		if rhsIndex < 0 || err != nil {
			return false, err
		}
		matched[rhsIndex] = true
		equal, err := c.equal(lhs.Content[index+1], rhs.Content[rhsIndex+1])
		if !equal || err != nil {
			return false, err
		}
	}
	return true, nil
}

// findUnmatchedKey looks at the likely index first, as maps usually have their keys in the same order.
func (c *valueComparer) findUnmatchedKey(node *CandidateNode, key *CandidateNode, likelyIndex int, matched []bool) (int, error) {
	for offset := 0; offset < len(node.Content); offset += 2 {
		index := (likelyIndex + offset) % len(node.Content)
		if matched[index] {
			continue
		}
		equal, err := c.equal(node.Content[index], key)
		if err != nil {
			return -1, err
		}
		if equal {
			return index, nil
		}
	}
	return -1, nil
}

func scalarsHaveSameValue(lhs *CandidateNode, rhs *CandidateNode) bool {
	lhsTag := scalarValueTag(lhs)
	rhsTag := scalarValueTag(rhs)

	if isNumberTag(lhsTag) && isNumberTag(rhsTag) {
		return numbersHaveSameValue(lhs.Value, rhs.Value)
	}
	if lhsTag != rhsTag {
		return false
	}
	switch lhsTag {
	case "!!null":
		return true
	case "!!bool":
		return strings.EqualFold(lhs.Value, rhs.Value)
	}
	return lhs.Value == rhs.Value
}

func scalarValueTag(node *CandidateNode) string {
	tag := node.Tag
	if !strings.HasPrefix(tag, "!!") {
		if node.Style&(SingleQuotedStyle|DoubleQuotedStyle|LiteralStyle|FoldedStyle) != 0 {
			return "!!str"
		}
		tag = node.guessTagFromCustomType()
	}
	// The value of a custom tag can look like a map or fail to parse, but it's still a string.
	// Unquoted dates and << have their own tags in YAML documents, but are strings in expressions.
	switch tag {
	case "!!map", "!!seq", "!!timestamp", "!!merge":
		return "!!str"
	}
	if !strings.HasPrefix(tag, "!!") {
		return "!!str"
	}
	return tag
}

func isNumberTag(tag string) bool {
	return tag == "!!int" || tag == "!!float"
}

func numbersHaveSameValue(lhs string, rhs string) bool {
	_, lhsInt, lhsErr := parseInt64(lhs)
	_, rhsInt, rhsErr := parseInt64(rhs)
	if lhsErr == nil && rhsErr == nil {
		return lhsInt == rhsInt
	}

	lhsFloat, lhsErr := parseYamlFloat(lhs)
	rhsFloat, rhsErr := parseYamlFloat(rhs)
	if lhsErr != nil || rhsErr != nil {
		return lhs == rhs
	}
	if lhsFloat != rhsFloat {
		return false
	}
	// floats can't tell large integers apart
	lhsExact, lhsOk := parseExactNumber(lhs)
	rhsExact, rhsOk := parseExactNumber(rhs)
	return !lhsOk || !rhsOk || lhsExact.Cmp(rhsExact) == 0
}

// parseYamlFloat also handles integers, including hex and octal ones, and .inf and .nan
func parseYamlFloat(value string) (float64, error) {
	if _, integer, err := parseInt64(value); err == nil {
		return float64(integer), nil
	}
	value = strings.ToLower(strings.ReplaceAll(value, "_", ""))
	if strings.HasSuffix(value, ".inf") || strings.HasSuffix(value, ".nan") {
		value = strings.Replace(value, ".", "", 1)
	}
	return strconv.ParseFloat(value, 64)
}

// parseExactNumber leaves out numbers with an exponent, as a short one can take a lot of memory to represent exactly.
func parseExactNumber(value string) (*big.Rat, bool) {
	if _, integer, err := parseInt64(value); err == nil {
		return new(big.Rat).SetInt64(integer), true
	}
	if strings.ContainsAny(value, "eExXpP/") {
		return nil, false
	}
	return new(big.Rat).SetString(strings.ReplaceAll(value, "_", ""))
}
