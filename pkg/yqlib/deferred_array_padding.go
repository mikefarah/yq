package yqlib

import (
	"container/list"
	"math"
)

// deferredArrayPadding lets expressions read past the end of an array without padding it.
//
// Reaching an index past the end of an array pads the array with nulls, even when only
// reading, and that padding can be seen later on, e.g. in `select(.a[5] == null)`. Most of the
// time it is not seen though: `.a[5]` only returns the last null. So a read creates just the
// element it returns, and records how the array should have grown. The rest is added, and counts
// towards the limit, when something is about to look at the array:
//   - before an operator runs, according to its deferredPaddingUse. By default all of it is added,
//     and nothing is deferred while the operator runs, so anything that updates the document
//     works on the padded arrays.
//   - padding within the results of an evaluation is added at the end of it.
//   - nothing is deferred when something other than the printer gets the results, see
//     evaluateForPrinting. Library users can update the nodes they get, for example.
//
// Whatever is still deferred after that cannot be seen, and is dropped.
type deferredArrayPadding struct {
	arrays map[*CandidateNode]*deferredArray
	// the arrays, in the order they were first read, so that errors are predictable
	order     []*CandidateNode
	suspended bool
}

// deferredPaddingUse describes what deferred padding the handler of an operator may come across.
type deferredPaddingUse int

const (
	// The handler may use any array, e.g. through the parent of a node.
	usesAnyDeferredPadding deferredPaddingUse = iota
	// The handler only uses arrays within the nodes and variables of its context, other than by
	// evaluating expressions. It must not use the parent of a node.
	usesDeferredPaddingInInput
	// The handler does not use the content of nodes, or copy them, without adding the padding itself.
	ignoresDeferredPadding
)

type deferredArray struct {
	// the indices that made the array grow, in ascending order
	growth []int
	// the elements that were read, by index
	elements map[int]*CandidateNode
}

func (a *deferredArray) length() int {
	lastIndex := a.growth[len(a.growth)-1]
	if lastIndex == math.MaxInt {
		return math.MaxInt
	}
	return lastIndex + 1
}

// evaluateForPrinting evaluates the expression, deferring padding if the printer only looks at the
// results themselves. Split expressions are evaluated on the results, so they can reach the arrays
// the results came from (e.g. with parent), and so could an unknown printer.
func evaluateForPrinting(navigator DataTreeNavigator, matchingNodes *list.List, expressionNode *ExpressionNode, printer Printer) (Context, error) {
	if resultsPrinter, ok := printer.(*resultsPrinter); ok {
		if _, ok := resultsPrinter.printerWriter.(*singlePrinterWriter); ok {
			return evaluateDeferringPadding(navigator, matchingNodes, expressionNode)
		}
	}
	return navigator.GetMatchingNodes(newEvaluationContext(matchingNodes), expressionNode)
}

// evaluateDeferringPadding evaluates the expression with its own totals for the limits on
// resource use. Reads past the end of an array only count if their padding is visible.
func evaluateDeferringPadding(navigator DataTreeNavigator, matchingNodes *list.List, expressionNode *ExpressionNode) (Context, error) {
	context := newEvaluationContext(matchingNodes)
	context.arrayPadding.deferred = &deferredArrayPadding{arrays: map[*CandidateNode]*deferredArray{}}

	result, err := navigator.GetMatchingNodes(context, expressionNode)
	if err != nil {
		return Context{}, err
	}
	if err := context.arrayPadding.addWithinAll(result.MatchingNodes, map[*CandidateNode]bool{}); err != nil {
		return Context{}, err
	}
	return result, nil
}

func (b *arrayPaddingBudget) isDeferring() bool {
	return b != nil && b.deferred != nil && !b.deferred.suspended
}

func (b *arrayPaddingBudget) hasDeferred() bool {
	return b != nil && b.deferred != nil && len(b.deferred.arrays) > 0
}

// suspendDeferral adds all the deferred padding, and stops deferring until resume is called.
func (b *arrayPaddingBudget) suspendDeferral() (resume func(), err error) {
	if b.hasDeferred() {
		for _, array := range b.deferred.order {
			if err := b.addTo(array); err != nil {
				return nil, err
			}
		}
		b.deferred.order = nil
	}
	return b.stopDeferring(), nil
}

// suspendDeferralFor adds the deferred padding that an operator may use in this context, and
// stops deferring until resume is called.
func (b *arrayPaddingBudget) suspendDeferralFor(context Context, use deferredPaddingUse) (resume func(), err error) {
	if !b.hasDeferred() {
		return b.stopDeferring(), nil
	}
	// Variables often hold the whole document, which would take too long to search each time.
	if use == usesAnyDeferredPadding || !context.hasOnlyScalarVariables() {
		return b.suspendDeferral()
	}
	if err := b.addWithinAll(context.MatchingNodes, map[*CandidateNode]bool{}); err != nil {
		return nil, err
	}
	return b.stopDeferring(), nil
}

func (n *Context) hasOnlyScalarVariables() bool {
	for _, value := range n.Variables {
		for el := value.Front(); el != nil; el = el.Next() {
			if !hasOnlyScalars(el.Value.(*CandidateNode)) {
				return false
			}
		}
	}
	return true
}

func (b *arrayPaddingBudget) stopDeferring() (resume func()) {
	if !b.isDeferring() {
		return func() {}
	}
	b.deferred.suspended = true
	return func() { b.deferred.suspended = false }
}

func (b *arrayPaddingBudget) deferredFor(array *CandidateNode) *deferredArray {
	if !b.hasDeferred() {
		return nil
	}
	return b.deferred.arrays[array]
}

// arrayLength is the length of the array including any deferred padding.
func (b *arrayPaddingBudget) arrayLength(array *CandidateNode) int {
	if deferred := b.deferredFor(array); deferred != nil {
		return deferred.length()
	}
	return len(array.Content)
}

// arrayElement returns nil for deferred padding that has not been read.
func (b *arrayPaddingBudget) arrayElement(array *CandidateNode, index int) *CandidateNode {
	if index < len(array.Content) {
		return array.Content[index]
	}
	if deferred := b.deferredFor(array); deferred != nil {
		return deferred.elements[index]
	}
	return nil
}

// readElement returns the element at the index, which may be negative, deferring any padding
// needed to reach it.
func (b *arrayPaddingBudget) readElement(array *CandidateNode, index int) (*CandidateNode, error) {
	length := b.arrayLength(array)
	if index < 0 {
		if index+length < 0 {
			return nil, indexOutOfRangeError(index, length)
		}
		index += length
	}
	if element := b.arrayElement(array, index); element != nil {
		return element, nil
	}

	deferred := b.deferredFor(array)
	if deferred == nil {
		deferred = &deferredArray{elements: map[int]*CandidateNode{}}
		b.deferred.arrays[array] = deferred
		b.deferred.order = append(b.deferred.order, array)
	}
	if index >= length {
		deferred.growth = append(deferred.growth, index)
	}
	element := array.createArrayElement(createScalarNode(nil, "null"), index)
	deferred.elements[index] = element
	return element, nil
}

// addTo adds the deferred padding of this array, but not of anything within it.
func (b *arrayPaddingBudget) addTo(array *CandidateNode) error {
	deferred := b.deferredFor(array)
	if deferred == nil {
		return nil
	}
	delete(b.deferred.arrays, array)

	// grow one step at a time, as the limit applies to each of them
	for _, index := range deferred.growth {
		if err := checkArrayPadding(Context{arrayPadding: b}, index, len(array.Content)); err != nil {
			return err
		}
		for i := len(array.Content); i <= index; i++ {
			addArrayPaddingElement(array)
			if element := deferred.elements[i]; element != nil {
				array.Content[i] = element
			}
		}
	}
	return nil
}

// addBeforeCopying adds the deferred padding of everything that copying the node would copy,
// which includes its key.
func (b *arrayPaddingBudget) addBeforeCopying(node *CandidateNode) error {
	for ; node != nil; node = node.Key {
		if err := b.addWithin(node, nil); err != nil {
			return err
		}
	}
	return nil
}

// hasOnlyScalars is true when copying the node, or using its content, cannot involve an array.
func hasOnlyScalars(node *CandidateNode) bool {
	for ; node != nil; node = node.Key {
		if node.Kind != ScalarNode {
			return false
		}
	}
	return true
}

// addWithinAll adds the deferred padding of these nodes, their keys and everything in them.
func (b *arrayPaddingBudget) addWithinAll(nodes *list.List, visited map[*CandidateNode]bool) error {
	for el := nodes.Front(); el != nil; el = el.Next() {
		for node := el.Value.(*CandidateNode); node != nil; node = node.Key {
			if err := b.addWithin(node, visited); err != nil {
				return err
			}
		}
	}
	return nil
}

// addWithin adds the deferred padding of the node and everything in it. Aliases are only
// followed when given a map to keep track of the visited nodes.
func (b *arrayPaddingBudget) addWithin(node *CandidateNode, visited map[*CandidateNode]bool) error {
	if !b.hasDeferred() || node.Kind == ScalarNode {
		return nil
	}
	if visited != nil {
		if visited[node] {
			return nil
		}
		visited[node] = true
		if node.Alias != nil {
			if err := b.addWithin(node.Alias, visited); err != nil {
				return err
			}
		}
	}
	if err := b.addTo(node); err != nil {
		return err
	}
	for _, child := range node.Content {
		if err := b.addWithin(child, visited); err != nil {
			return err
		}
	}
	return nil
}
