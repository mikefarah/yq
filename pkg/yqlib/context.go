package yqlib

import (
	"container/list"
	"fmt"
	"log/slog"
	"time"
)

// Some operators evaluate a selection one node at a time. Keep the
// original group available to resolve comments shared by keys and values.
type nodeSelection struct {
	nodes        *list.List
	footComments map[*CandidateNode]*CandidateNode
}

type Context struct {
	MatchingNodes  *list.List
	Variables      map[string]*list.List
	DontAutoCreate bool
	datetimeLayout string
	arrayPadding   *arrayPaddingBudget   // limits padding across a whole file or evaluation
	aliasExpansion *aliasExpansionBudget // limits alias expansion across a whole evaluation
	inputSelection *nodeSelection
}

// newEvaluationContext starts a new evaluation, with its own totals for the limits on resource use.
func newEvaluationContext(matchingNodes *list.List) Context {
	return Context{
		MatchingNodes:  matchingNodes,
		arrayPadding:   newEvaluationArrayPaddingBudget(),
		aliasExpansion: &aliasExpansionBudget{},
	}
}

func (n Context) withInputSelection() Context {
	if n.MatchingNodes.Len() > 1 {
		n.inputSelection = &nodeSelection{nodes: n.MatchingNodes}
	}
	return n
}

func (n *Context) SingleReadonlyChildContext(candidate *CandidateNode) Context {
	list := list.New()
	list.PushBack(candidate)
	newContext := n.ChildContext(list)
	newContext.DontAutoCreate = true
	return newContext
}

func (n *Context) SingleChildContext(candidate *CandidateNode) Context {
	list := list.New()
	list.PushBack(candidate)
	return n.ChildContext(list)
}

func (n *Context) SetDateTimeLayout(newDateTimeLayout string) {
	n.datetimeLayout = newDateTimeLayout
}

func (n *Context) GetDateTimeLayout() string {
	if n.datetimeLayout != "" {
		return n.datetimeLayout
	}
	return time.RFC3339
}

func (n *Context) GetVariable(name string) *list.List {
	if n.Variables == nil {
		return nil
	}
	return n.Variables[name]
}

func (n *Context) SetVariable(name string, value *list.List) {
	if n.Variables == nil {
		n.Variables = make(map[string]*list.List)
	}
	n.Variables[name] = value
}

func (n *Context) ChildContext(results *list.List) Context {
	clone := Context{DontAutoCreate: n.DontAutoCreate, datetimeLayout: n.datetimeLayout, arrayPadding: n.arrayPadding, aliasExpansion: n.aliasExpansion}
	clone.inputSelection = n.inputSelection
	clone.Variables = make(map[string]*list.List)
	for variableKey, originalValueList := range n.Variables {

		variableCopyList := list.New()
		for el := originalValueList.Front(); el != nil; el = el.Next() {
			// note that we dont make a copy of the candidate node
			// this is so the 'ref' operator can work correctly.
			clonedNode := el.Value.(*CandidateNode)
			variableCopyList.PushBack(clonedNode)
		}

		clone.Variables[variableKey] = variableCopyList
	}

	clone.MatchingNodes = results
	return clone
}

func (n *Context) ToString() string {
	if !log.IsEnabledFor(slog.LevelDebug) {
		return ""
	}
	result := fmt.Sprintf("Context\nDontAutoCreate: %v\n", n.DontAutoCreate)
	return result + NodesToString(n.MatchingNodes)
}

func (n *Context) DeepClone() Context {

	clonedContent := list.New()
	for el := n.MatchingNodes.Front(); el != nil; el = el.Next() {
		clonedNode := el.Value.(*CandidateNode).Copy()
		clonedContent.PushBack(clonedNode)
	}

	return n.ChildContext(clonedContent)
}

func (n *Context) Clone() Context {
	return n.ChildContext(n.MatchingNodes)
}

func (n *Context) ReadOnlyClone() Context {
	clone := n.Clone()
	clone.DontAutoCreate = true
	return clone
}

func (n *Context) WritableClone() Context {
	clone := n.Clone()
	clone.DontAutoCreate = false
	return clone
}
