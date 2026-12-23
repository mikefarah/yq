package yqlib

import "strconv"

// The CandidateNode AddChild and AddKeyValueChild functions deep copy what they are
// given. As decoders build the tree from the leaves up, that would copy each subtree once
// per ancestor, taking quadratic time for deeply nested documents. Only use these for nodes
// that are not referenced anywhere else, so they can be attached directly.

func attachKeyValue(parent *CandidateNode, key *CandidateNode, value *CandidateNode) {
	key.SetParent(parent)
	key.IsMapKey = true

	value.SetParent(parent)
	value.Key = key

	parent.Content = append(parent.Content, key, value)
}

func attachSequenceItem(parent *CandidateNode, value *CandidateNode) {
	index := len(parent.Content)
	key := createScalarNode(index, strconv.Itoa(index))
	key.SetParent(parent)

	value.SetParent(parent)
	value.Key = key

	parent.Content = append(parent.Content, value)
}
