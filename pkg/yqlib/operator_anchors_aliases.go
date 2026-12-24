package yqlib

import (
	"container/list"
	"fmt"
)

type aliasExpansionSize struct {
	nodes         uint64
	expanded      uint64
	scalarBytes   uint64
	expandedBytes uint64
	hasAliases    bool
}

// aliasExpansionBudget tracks the alias expansion of a whole evaluation, or of printing its
// results, so that expanding many nodes one at a time cannot add up to a huge document.
type aliasExpansionBudget struct {
	usedNodes uint64
	usedBytes uint64
}

func (n *Context) aliasExpansionBudget() *aliasExpansionBudget {
	if n.aliasExpansion == nil {
		return &aliasExpansionBudget{}
	}
	return n.aliasExpansion
}

// checkAliasExpansion checks a node that is expanded on its own, rather than as part of an evaluation.
func checkAliasExpansion(node *CandidateNode) error {
	return (&aliasExpansionBudget{}).spend(node, make(map[*CandidateNode]bool))
}

// spend must be called before expanding the aliases within node. Only what the aliases add
// counts towards the total. Aliases in counted are free, and those within node are added to it.
func (b *aliasExpansionBudget) spend(node *CandidateNode, counted map[*CandidateNode]bool) error {
	limit := ConfiguredSecurityPreferences.EffectiveMaxAliasExpansionNodes()
	if limit < -1 {
		return fmt.Errorf("alias expansion limit must be -1 or greater")
	}
	byteLimit := ConfiguredSecurityPreferences.EffectiveMaxExpansionBytes()
	if byteLimit < -1 {
		return fmt.Errorf("expansion byte limit must be -1 or greater")
	}
	nodeCeiling := ^uint64(0)
	if limit >= 0 {
		nodeCeiling = uint64(limit) + 1
	}
	byteCeiling := ^uint64(0)
	if byteLimit >= 0 {
		byteCeiling = uint64(byteLimit) + 1
	}
	size, _, err := measureAliasExpansion(node, counted, nodeCeiling, byteCeiling)
	if err != nil {
		return err
	}
	if limit >= 0 && b.usedNodes+size.expanded > uint64(limit) {
		return fmt.Errorf("YAML alias expansion exceeds limit of %d nodes; use --max-alias-expansion-nodes=-1 to disable the limit (unsafe for untrusted input)", limit)
	}
	if byteLimit >= 0 && b.usedBytes+size.expandedBytes > uint64(byteLimit) {
		return fmt.Errorf("YAML alias expansion exceeds estimated scalar data limit of %d bytes; use --max-expansion-bytes=-1 to disable the limit (unsafe for untrusted input)", byteLimit)
	}
	// without a limit the sizes are not capped, so adding them up could overflow
	if limit >= 0 {
		b.usedNodes += size.expanded
	}
	if byteLimit >= 0 {
		b.usedBytes += size.expandedBytes
	}
	return nil
}

// measureAliasExpansion adds the aliases it measures to counted. Those already there do not
// add to the expanded nodes and bytes.
func measureAliasExpansion(node *CandidateNode, counted map[*CandidateNode]bool, nodeCeiling, byteCeiling uint64) (aliasExpansionSize, uint64, error) {
	add := func(first, second uint64, ceiling uint64) uint64 {
		if first >= ceiling || second > ceiling-first {
			return ceiling
		}
		return first + second
	}
	var measurements uint64
	var measurementCache map[*CandidateNode]aliasExpansionSize
	visiting := make(map[*CandidateNode]bool)
	var measure func(*CandidateNode, bool) (aliasExpansionSize, error)
	measure = func(current *CandidateNode, cacheMeasurements bool) (aliasExpansionSize, error) {
		if current == nil {
			return aliasExpansionSize{}, nil
		}
		if visiting[current] {
			return aliasExpansionSize{}, fmt.Errorf("cannot expand cyclic YAML alias")
		}
		if size, ok := measurementCache[current]; ok {
			return size, nil
		}
		measurements++
		visiting[current] = true
		size := aliasExpansionSize{nodes: 1}
		if current.Kind == ScalarNode {
			size.scalarBytes = uint64(len(current.Value))
		}
		if current.Kind == AliasNode && current.Alias != nil {
			target, err := measure(current.Alias, true)
			if err != nil {
				return size, err
			}
			size = aliasExpansionSize{
				nodes:         target.nodes,
				expanded:      min(target.nodes, nodeCeiling),
				scalarBytes:   target.scalarBytes,
				expandedBytes: target.scalarBytes,
				hasAliases:    true,
			}
			if !cacheMeasurements { // not within the target of another alias
				if counted[current] {
					size.expanded, size.expandedBytes = 0, 0
				}
				counted[current] = true
			}
		} else {
			for _, child := range current.Content {
				childSize, err := measure(child, cacheMeasurements)
				if err != nil {
					return size, err
				}
				size.nodes = add(size.nodes, childSize.nodes, ^uint64(0))
				size.expanded = add(size.expanded, childSize.expanded, nodeCeiling)
				size.scalarBytes = add(size.scalarBytes, childSize.scalarBytes, byteCeiling)
				size.expandedBytes = add(size.expandedBytes, childSize.expandedBytes, byteCeiling)
				size.hasAliases = size.hasAliases || childSize.hasAliases
			}
		}
		delete(visiting, current)
		if cacheMeasurements || size.hasAliases {
			if measurementCache == nil {
				measurementCache = make(map[*CandidateNode]aliasExpansionSize)
			}
			measurementCache[current] = size
		}
		return size, nil
	}
	size, err := measure(node, false)
	if err != nil {
		return aliasExpansionSize{}, measurements, err
	}
	return size, measurements, nil
}

func assignAliasOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	log.Debugf("AssignAlias operator!")

	aliasName := ""
	if !expressionNode.Operation.UpdateAssign {
		rhs, err := d.GetMatchingNodes(context.ReadOnlyClone(), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}
		if rhs.MatchingNodes.Front() != nil {
			aliasName = rhs.MatchingNodes.Front().Value.(*CandidateNode).Value
		}
	}

	lhs, err := d.GetMatchingNodes(context.WritableClone(), expressionNode.LHS)

	if err != nil {
		return Context{}, err
	}

	for el := lhs.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		log.Debugf("Setting aliasName : %v", candidate.GetKey())

		if expressionNode.Operation.UpdateAssign {
			rhs, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
			if err != nil {
				return Context{}, err
			}
			if rhs.MatchingNodes.Front() != nil {
				aliasName = rhs.MatchingNodes.Front().Value.(*CandidateNode).Value
			}
		}

		if aliasName != "" {
			candidate.Kind = AliasNode
			candidate.Value = aliasName
		}
	}
	return context, nil
}

func getAliasOperator(_ *dataTreeNavigator, context Context, _ *ExpressionNode) (Context, error) {
	log.Debugf("GetAlias operator!")
	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		result := candidate.CreateReplacement(ScalarNode, "!!str", candidate.Value)
		results.PushBack(result)
	}
	return context.ChildContext(results), nil
}

func assignAnchorOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	log.Debugf("AssignAnchor operator!")

	anchorName := ""
	if !expressionNode.Operation.UpdateAssign {
		rhs, err := d.GetMatchingNodes(context.ReadOnlyClone(), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}

		if rhs.MatchingNodes.Front() != nil {
			anchorName = rhs.MatchingNodes.Front().Value.(*CandidateNode).Value
		}
	}

	lhs, err := d.GetMatchingNodes(context.WritableClone(), expressionNode.LHS)

	if err != nil {
		return Context{}, err
	}

	for el := lhs.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		log.Debugf("Setting anchorName of : %v", candidate.GetKey())

		if expressionNode.Operation.UpdateAssign {
			rhs, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)
			if err != nil {
				return Context{}, err
			}

			if rhs.MatchingNodes.Front() != nil {
				anchorName = rhs.MatchingNodes.Front().Value.(*CandidateNode).Value
			}
		}

		candidate.Anchor = anchorName
	}
	return context, nil
}

func getAnchorOperator(_ *dataTreeNavigator, context Context, _ *ExpressionNode) (Context, error) {
	log.Debugf("GetAnchor operator!")
	var results = list.New()

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		anchor := candidate.Anchor
		result := candidate.CreateReplacement(ScalarNode, "!!str", anchor)
		results.PushBack(result)
	}
	return context.ChildContext(results), nil
}

func explodeOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debugf("ExplodeOperation")

	aliasExpansion := context.aliasExpansionBudget()

	// Matches can overlap: explode(..) matches the whole document and then each node within it,
	// including the aliases of merge keys that exploding the document has already replaced.
	counted := make(map[*CandidateNode]bool)

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		rhs, err := d.GetMatchingNodes(context.SingleChildContext(candidate), expressionNode.RHS)

		if err != nil {
			return Context{}, err
		}
		if expressionNode.RHS != nil {
			// the expression could have pointed an alias at something else
			counted = make(map[*CandidateNode]bool)
		}
		for childEl := rhs.MatchingNodes.Front(); childEl != nil; childEl = childEl.Next() {
			child := childEl.Value.(*CandidateNode)
			if err = aliasExpansion.spend(child, counted); err != nil {
				return Context{}, err
			}
			err = explodeNode(child, context)
			if err != nil {
				return Context{}, err
			}
		}

	}

	return context, nil
}

func fixedReconstructAliasedMap(node *CandidateNode) error {
	var newContent = []*CandidateNode{}

	for index := 0; index < len(node.Content); index = index + 2 {
		keyNode := node.Content[index]
		valueNode := node.Content[index+1]
		if keyNode.Tag != "!!merge" {
			// always add in plain nodes
			// explode both the key and value nodes
			if err := explodeNode(keyNode, Context{}); err != nil {
				return err
			}
			if err := explodeNode(valueNode, Context{}); err != nil {
				return err
			}
			newContent = append(newContent, keyNode, valueNode)
		} else {
			sequence := valueNode
			if sequence.Kind == AliasNode {
				sequence = sequence.Alias
			}
			if sequence == nil {
				// an alias that was assigned by name only
				continue
			}
			if sequence.Kind != SequenceNode {
				sequence = &CandidateNode{Content: []*CandidateNode{sequence}}
			}
			for index := 0; index < len(sequence.Content); index = index + 1 {
				// for merge anchors, we only set them if the key is not already in node or the newContent
				mergeNodeSeq := sequence.Content[index]
				usesAlias := valueNode.Kind == AliasNode || mergeNodeSeq.Kind == AliasNode
				if mergeNodeSeq.Kind == AliasNode {
					mergeNodeSeq = mergeNodeSeq.Alias
				}
				if mergeNodeSeq == nil {
					continue
				}
				if usesAlias {
					// leave the original as it is
					mergeNodeSeq = mergeNodeSeq.Copy()
				}
				if err := explodeNode(mergeNodeSeq, Context{}); err != nil {
					return err
				}
				if mergeNodeSeq.Kind != MappingNode && !usesAlias {
					return fmt.Errorf("can only use merge anchors with maps (!!map) or sequences (!!seq) of maps, but got %v; use --yaml-fix-merge-anchor-to-spec=false to ignore it", mergeNodeSeq.Tag)
				}
				if mergeNodeSeq.Kind != MappingNode {
					return fmt.Errorf("can only use merge anchors with maps (!!map) or sequences (!!seq) of maps, but got sequence containing %v", mergeNodeSeq.Tag)
				}
				itemsToAdd := mergeNodeSeq.FilterMapContentByKey(func(keyNode *CandidateNode) bool {
					return getContentValueByKey(node.Content, keyNode.Value) == nil &&
						getContentValueByKey(newContent, keyNode.Value) == nil
				})

				for index := 0; index < len(itemsToAdd); index = index + 2 {
					key, value := itemsToAdd[index], itemsToAdd[index+1]
					if !usesAlias {
						// an inline map can have an anchor that is used elsewhere
						key, value = key.Copy(), value.Copy()
					}
					key.Parent = node
					value.Parent = node
					value.Key = key
					newContent = append(newContent, key, value)
				}
			}
		}
	}
	node.Content = newContent
	return nil
}

func reconstructAliasedMap(node *CandidateNode, context Context) error {
	var newContent = list.New()
	// can I short cut here by prechecking if there's an anchor in the map?
	// no it needs to recurse in overrideEntry.

	for index := 0; index < len(node.Content); index = index + 2 {
		keyNode := node.Content[index]
		valueNode := node.Content[index+1]
		log.Debugf("traversing %v", keyNode.Value)
		if keyNode.Value != "<<" {
			err := overrideEntry(node, keyNode, valueNode, index, context.ChildContext(newContent))
			if err != nil {
				return err
			}
		} else {
			if valueNode.Kind == SequenceNode {
				log.Debugf("an alias merge list!")
				for index := len(valueNode.Content) - 1; index >= 0; index = index - 1 {
					aliasNode := valueNode.Content[index]
					err := applyAlias(node, aliasNode.Alias, index, context.ChildContext(newContent))
					if err != nil {
						return err
					}
				}
			} else {
				log.Debugf("an alias merge!")
				err := applyAlias(node, valueNode.Alias, index, context.ChildContext(newContent))
				if err != nil {
					return err
				}
			}
		}
	}
	node.Content = make([]*CandidateNode, 0)
	entries := make([]*CandidateNode, 0, newContent.Len())
	for newEl := newContent.Front(); newEl != nil; newEl = newEl.Next() {
		entries = append(entries, newEl.Value.(*CandidateNode))
	}
	for i := 0; i < len(entries); i += 2 {
		node.AddKeyValueChild(entries[i], entries[i+1])
	}
	return nil
}

func explodeNode(node *CandidateNode, context Context) error {
	log.Debugf("explodeNode -  %v", NodeToString(node))
	node.Anchor = ""
	switch node.Kind {
	case SequenceNode:
		for index, contentNode := range node.Content {
			log.Debugf("explodeNode -  index %v", index)
			errorInContent := explodeNode(contentNode, context)
			if errorInContent != nil {
				return errorInContent
			}
		}
		return nil
	case AliasNode:
		log.Debugf("explodeNode - an alias to %v", NodeToString(node.Alias))
		if node.Alias != nil {
			node.Kind = node.Alias.Kind
			node.Style = node.Alias.Style
			node.Tag = node.Alias.Tag
			node.AddChildren(node.Alias.Content)
			node.Value = node.Alias.Value
			node.Alias = nil
		}
		log.Debugf("now I'm %v", NodeToString(node))
		return nil
	case MappingNode:
		// //check the map has an alias in it
		hasAlias := false
		for index := 0; index < len(node.Content); index = index + 2 {
			keyNode := node.Content[index]
			if keyNode.Value == "<<" {
				hasAlias = true
				break
			}
		}

		if hasAlias {
			if ConfiguredYamlPreferences.FixMergeAnchorToSpec {
				return fixedReconstructAliasedMap(node)
			}
			// this is a slow op, which is why we want to check before running it.
			return reconstructAliasedMap(node, context)
		}
		// this map has no aliases, but it's kids might
		for index := 0; index < len(node.Content); index = index + 2 {
			keyNode := node.Content[index]
			valueNode := node.Content[index+1]
			err := explodeNode(keyNode, context)
			if err != nil {
				return err
			}
			err = explodeNode(valueNode, context)
			if err != nil {
				return err
			}
		}
		return nil
	default:
		return nil
	}
}

func applyAlias(node *CandidateNode, alias *CandidateNode, aliasIndex int, newContent Context) error {
	log.Debug("alias is nil ?")
	if alias == nil {
		return nil
	}
	log.Debugf("alias: %v", NodeToString(alias))
	if alias.Kind != MappingNode {
		return fmt.Errorf("can only use merge anchors with maps (!!map) or sequences (!!seq) of maps, but got sequence containing %v", alias.Tag)
	}
	for index := 0; index < len(alias.Content); index = index + 2 {
		keyNode := alias.Content[index]
		log.Debugf("applying alias key %v", keyNode.Value)
		valueNode := alias.Content[index+1]
		err := overrideEntry(node, keyNode, valueNode, aliasIndex, newContent)
		if err != nil {
			return err
		}
	}
	return nil
}

func overrideEntry(node *CandidateNode, key *CandidateNode, value *CandidateNode, startIndex int, newContent Context) error {

	err := explodeNode(value, newContent)

	if err != nil {
		return err
	}

	for newEl := newContent.MatchingNodes.Front(); newEl != nil; newEl = newEl.Next() {
		valueEl := newEl.Next() // move forward twice
		keyNode := newEl.Value.(*CandidateNode)
		log.Debugf("checking new content %v:%v", keyNode.Value, valueEl.Value.(*CandidateNode).Value)
		if keyNode.Value == key.Value && keyNode.Alias == nil && key.Alias == nil {
			log.Debugf("overridign new content")
			valueEl.Value = value
			return nil
		}
		newEl = valueEl // move forward twice
	}

	for index := startIndex + 2; index < len(node.Content); index = index + 2 {
		keyNode := node.Content[index]

		if keyNode.Value == key.Value && keyNode.Alias == nil {
			log.Debugf("content will be overridden at index %v", index)
			return nil
		}
	}

	err = explodeNode(key, newContent)
	if err != nil {
		return err
	}
	log.Debugf("adding %v:%v", key.Value, value.Value)
	newContent.MatchingNodes.PushBack(key)
	newContent.MatchingNodes.PushBack(value)
	return nil
}
