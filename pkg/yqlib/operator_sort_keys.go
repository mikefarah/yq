package yqlib

import (
	"fmt"
	"sort"
)

func sortKeysOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		rhs, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}

		for childEl := rhs.MatchingNodes.Front(); childEl != nil; childEl = childEl.Next() {
			node := childEl.Value.(*CandidateNode)
			if node.Kind == MappingNode {
				sortKeys(node)
			}
			if err != nil {
				return Context{}, err
			}
		}

	}
	return context, nil
}

func sortKeys(node *CandidateNode) {
	type entry struct{ key, value *CandidateNode }
	entries := make([]entry, len(node.Content)/2)
	for index := range entries {
		entries[index] = entry{node.Content[index*2], node.Content[index*2+1]}
	}
	// stable, so that entries with the same key string (duplicates, or keys that are maps or arrays) stay in order
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].key.Value < entries[j].key.Value
	})
	sortedContent := make([]*CandidateNode, 0, len(node.Content))
	for _, entry := range entries {
		sortedContent = append(sortedContent, entry.key, entry.value)
	}

	// re-arranging children, no need to update their parent
	// relationship
	node.Content = sortedContent
}

// sortAllKeys sorts the keys of every map in the node. It fails if an alias would then refer to another anchor, or no
// longer come after its own. anchorsBefore is the result of resolveAliases before anything was sorted.
func sortAllKeys(node *CandidateNode, anchorsBefore map[*CandidateNode]*CandidateNode) error {
	sortKeysRecursively(node)
	if len(anchorsBefore) == 0 {
		return nil
	}
	for alias, anchor := range resolveAliases(node) {
		if anchorBefore, existed := anchorsBefore[alias]; existed && anchorBefore != anchor {
			return fmt.Errorf("cannot sort keys, as alias *%v would refer to a different anchor or come before its own; expand the aliases first with explode(.)", alias.Value)
		}
	}
	return nil
}

func sortKeysRecursively(node *CandidateNode) {
	if node.Kind == MappingNode {
		sortKeys(node)
	}
	for _, child := range node.Content {
		sortKeysRecursively(child)
	}
}

// resolveAliases finds the anchored node that each alias refers to when the node is written out and read again.
// It is nil if the anchor isn't in the node.
func resolveAliases(node *CandidateNode) map[*CandidateNode]*CandidateNode {
	anchors := map[string]*CandidateNode{}
	aliases := map[*CandidateNode]*CandidateNode{}
	var visit func(node *CandidateNode)
	visit = func(node *CandidateNode) {
		if node.Kind == AliasNode {
			aliases[node] = anchors[node.Value]
			return
		}
		if node.Anchor != "" {
			anchors[node.Anchor] = node
		}
		for _, child := range node.Content {
			visit(child)
		}
	}
	visit(node)
	return aliases
}
